package frontend

import (
	"context"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
	"net/url"
	"time"
)

func (c *screen) project(key string) *projectState {
	st := &projectState{key: key, open: c.nav.projects[key] || c.nav.projects == nil}
	c.opened[key] = st
	return st
}

// Reuse content only for background updates of the same query. The
// rows stay readable until the new revision's group request succeeds.
func (c *screen) resetProjects(quiet, sameRevision bool) {
	previous := c.opened
	c.opened = make(map[string]*projectState, len(c.projects))
	for _, p := range c.projects {
		st := c.project(p.Key)
		if old := previous[p.Key]; quiet && old != nil {
			st.open, st.all = old.open, old.all
			st.groups, st.total = old.groups, old.total
			st.loaded = sameRevision && old.loaded
			st.failed = sameRevision && old.failed
		}
	}
}

// A changed revision cancels its predecessor's group requests. Skip
// automatic polls while a group is loading, otherwise requests slower
// than the poll interval can be cancelled on every index update.
func (c *screen) loadingGroups() bool {
	for _, st := range c.opened {
		if st.open && (st.busy || st.queued) {
			return true
		}
	}
	return false
}

func (c *screen) stopProjects() {
	if c.cancelPage != nil {
		c.cancelPage()
		c.cancelPage = nil
	}
	c.moreBusy = false
	for _, st := range c.opened {
		if st.stop != nil {
			st.stop()
			st.stop = nil
			st.busy = false
		}
	}
}

// Each mounted project requests the five-group preview. A long offscreen
// project costs only its summary until the virtual list reaches it.
func (c *screen) ensureGroup(st *projectState) {
	if st.queued || st.busy || st.loaded || st.failed || !st.open {
		return
	}
	st.queued = true
	c.host.Post(func() {
		st.queued = false
		if st == c.opened[st.key] && st.open && !st.loaded && !st.failed {
			c.fetchGroup(st.key, st.all)
		}
	})
}
func (c *screen) fetchGroup(key string, all bool) {
	st := c.opened[key]
	if st == nil || !st.open {
		return
	}
	if st.busy {
		// An explicit expansion takes priority over an automatic preview.
		if !all || st.loaded || st.allRequested {
			return
		}
		st.stop()
	}
	if st.loaded && (!all || len(st.groups) == st.total) {
		if all {
			st.all = true
			c.rebuild()
		}
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), 60*time.Second)
	st.stop = stop
	st.busy = true
	st.allRequested = all
	wasFailed := st.failed
	st.failed = false
	if st.loaded || wasFailed || all && !st.all {
		c.rebuild()
	}
	limit := "5"
	if all {
		limit = "100"
	}
	query := url.Values{"revision": {c.rev}, "project": {key}, "limit": {limit}}
	rev := c.rev
	go func() {
		var items []Group
		var page Page[Group]
		var err error
		for {
			page = Page[Group]{}
			err = c.request(ctx, "/api/v2/project-tasks?"+query.Encode(), nil, &page)
			if err != nil {
				break
			}
			items = append(items, page.Items...)
			if !all || page.Next == "" || page.Next == query.Get("cursor") {
				break
			}
			query.Set("cursor", page.Next)
		}
		c.host.Post(func() {
			defer stop()
			if st != c.opened[key] || rev != c.rev || ctx.Err() == context.Canceled {
				return
			}
			st.stop = nil
			st.busy = false
			if err != nil {
				st.failed = true
				c.status.Set(err.Error())
			} else {
				st.groups = items
				st.total = page.Total
				st.all = all && st.allRequested
				st.loaded = true
			}
			c.rebuild()
		})
	}()
}

// Projects scroll continuously. Flat sessions retain their explicit pager.
func (c *screen) fetchMoreProjects() {
	if c.moreBusy || c.nextProjects == "" || c.mode.Peek() != "projects" || c.busy {
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	c.cancelPage = stop
	c.moreBusy = true
	cursor, revision := c.nextProjects, c.rev
	q := url.Values{"revision": {revision}, "cursor": {cursor}, "limit": {"30"}}
	go func() {
		var res Listing[Project]
		err := c.request(ctx, "/api/v2/projects?"+q.Encode(), nil, &res)
		c.host.Post(func() {
			defer stop()
			if revision != c.rev || cursor != c.nextProjects || ctx.Err() == context.Canceled {
				return
			}
			c.moreBusy = false
			c.cancelPage = nil
			if err != nil {
				c.status.Set(err.Error())
				return
			}
			c.nextProjects = res.Page.Next
			for _, p := range res.Page.Items {
				c.project(p.Key)
			}
			c.projects = append(c.projects, res.Page.Items...)
			c.rebuild()
		})
	}()
}
