// Package frontend is compiled both to the MyGo native renderer and to WebAssembly.
package frontend

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

var errIndexLoading = errors.New("index loading")

type item struct {
	ID, Title, Key, Action, Activity, Env string
	Level, agentDepth                     int
	Open, Last, EndGroup, Disabled        bool
	Session                               *Session
	Total                                 Totals
	group                                 groupMetadata
	pending                               *projectState
}
type projectState struct {
	key                       string
	queued, failed            bool
	groups                    []Group
	total                     int
	busy                      bool
	open                      bool
	loaded, all, allRequested bool
	stop                      context.CancelFunc
}
type screen struct {
	updateControls                   func()
	nav                              navigation
	pendingLink                      string
	nextProjects                     string
	moreBusy                         bool
	cancelPage                       context.CancelFunc
	detailError                      *ui.Signal[string]
	motion                           metricMotion
	list                             *ui.ListElement[item, string]
	device                           string
	location                         *time.Location
	rangeInfo                        *ui.Signal[Period]
	dateDraft                        *calendarPicker
	appliedView                      calendarView
	chosen                           *ui.Signal[string]
	showModels                       *ui.Signal[bool]
	draftFilter                      *ui.Signal[int]
	host                             *ui.Context
	base                             string
	params                           url.Values
	preferences                      Preferences
	version                          int
	rev, token, generated            string
	cancel, cancelDetail             context.CancelFunc
	detailVersion                    int
	search                           *ui.Signal[string]
	rows                             *ui.Signal[[]item]
	startup                          *ui.Signal[bool]
	summary                          *ui.Signal[*Summary]
	detail                           *ui.Signal[*Inspection]
	pendingImport                    []byte
	confirmImport                    *ui.Signal[bool]
	sharing                          *ui.Signal[*shareCard]
	settings, filters, dates         *ui.Signal[bool]
	lang, status, mode, period, sort *ui.Signal[string]
	ascending                        *ui.Signal[bool]
	total, offset                    *ui.Signal[int]
	projects                         []Project
	sessions                         []Session
	opened                           map[string]*projectState

	models     *ui.Signal[[]string]
	modelDates modelPeriod
	sources    []Source
	remotes    []Remote
	selected   string
	busy       bool
}

func Run(ctx context.Context, base, params, dir string, setup ...func(*mygo.Window)) error {
	mygo.App.WhenReady(func() {
		registerFonts()
		win := mygo.NewWindow(mygo.WindowOptions{Title: "Codex Usage Dashboard", Width: 1370, Height: 870, Content: ui.View(func() { start(ctx, base, params, dir) })})
		for _, initWindow := range setup {
			initWindow(win)
		}
		go func() { <-ctx.Done(); mygo.App.Quit() }()
	})
	mygo.App.OnWindowAllClosed(func() { mygo.App.Quit() })
	return mygo.App.Run()
}
func start(parent context.Context, base, params, dir string) *screen {
	q, _ := url.ParseQuery(strings.TrimPrefix(params, "?"))
	c := &screen{rangeInfo: ui.NewSignal(Period{}), chosen: ui.NewSignal(""), showModels: ui.NewSignal(false), draftFilter: ui.NewSignal(0), base: base, host: ui.Current(), params: q, search: ui.NewSignal(q.Get("search")), rows: ui.NewSignalFunc([]item{}, nil), summary: ui.NewSignal(&Summary{}), detail: ui.NewSignal[*Inspection](nil),
		lang: ui.NewSignal("zh"), status: ui.NewSignal("正在读取用量…"), mode: ui.NewSignal(cmp.Or(q.Get("view"), "projects")), period: ui.NewSignal(cmp.Or(q.Get("period"), "today")), sort: ui.NewSignal(cmp.Or(q.Get("sort"), "updated")), ascending: ui.NewSignal(q.Get("ascending") == "true"),
		confirmImport: ui.NewSignal(false), settings: ui.NewSignal(false), filters: ui.NewSignal(false), dates: ui.NewSignal(false), total: ui.NewSignal(0), offset: ui.NewSignal(0), nav: navigation{dir: dir}, detailError: ui.NewSignal(""), opened: map[string]*projectState{}}
	if c.mode.Peek() != "sessions" {
		c.mode.Set("projects")
	}
	ctx, stop := context.WithCancel(parent)
	ui.OnCleanup(func() {
		stop()
		c.stopProjects()
		c.stopDetail()
		if c.cancel != nil {
			c.cancel()
		}
	})
	c.models = ui.NewSignalFunc([]string(nil), sameModels)
	c.startup = ui.NewSignal(true)
	c.sharing = ui.NewSignal[*shareCard](nil)
	c.motion.init(c.showModels)
	c.updateControls = c.desktopUpdates()
	c.layout()
	c.watchNavigation()
	go func() {
		var pref Preferences
		err := c.request(ctx, "/api/settings", nil, &pref)
		c.host.Post(func() {
			if err != nil {
				reveal()
				c.startup.Set(false)
				c.status.Set(err.Error())
				return
			}
			c.preferences = pref
			c.lang.Set(pref.Language)
			c.restore(params)
		})
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				c.host.Post(func() {
					if !c.busy && !c.moreBusy && !c.settings.Peek() && !c.loadingGroups() {
						c.fetch(true, false)
					}
				})
			}
		}
	}()
	return c
}
func (c *screen) request(ctx context.Context, path string, body []byte, out any) error {
	method := "GET"
	var auth struct{ Token string }
	if body != nil {
		method = "POST"
		if e := c.request(ctx, "/api/security/token", nil, &auth); e != nil {
			return e
		}
	}
	typ := "application/json"
	if strings.HasPrefix(path, "/api/remotes/import-file") {
		typ = "application/octet-stream"
	}
	return send(ctx, c.base+path, method, auth.Token, typ, body, out)
}
func (c *screen) reload(delay bool) {
	c.prepareModelOptions()
	c.offset.Set(0)
	c.token = ""
	c.draftFilter.Set(c.draftFilter.Peek() + 1)
	c.stopDetail()
	c.stopProjects()
	replace := delay && time.Since(c.nav.lastSearch) < time.Second
	if delay {
		c.nav.lastSearch = time.Now()
	} else {
		c.nav.lastSearch = time.Time{}
	}
	c.persist(replace)
	c.fetch(false, delay && c.params.Get("search") != "")
}
func (c *screen) fetch(quiet, delay bool) {
	if c.cancel != nil {
		c.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	c.cancel = cancel
	c.busy = true
	c.version++
	seq := c.version
	mode := c.mode.Peek()
	for _, bad := range []string{"snapshot_token", "revision", "cursor", "if_query_token", "session", "view", "page"} {
		c.params.Del(bad)
	}
	c.params.Set("period", c.period.Peek())
	c.params.Set("sort", c.sort.Peek())
	c.params.Set("ascending", strconv.FormatBool(c.ascending.Peek()))
	c.params.Set("offset", strconv.Itoa(c.offset.Peek()))
	c.params.Set("limit", "100")
	if mode == "projects" {
		c.params.Set("limit", "30")
	}
	path := "/api/v2/" + mode + "?" + c.params.Encode()
	quiet = quiet && c.token != ""
	keep := 0
	if quiet && mode == "projects" {
		keep = len(c.projects)
	}
	if quiet {
		path += "&if_query_token=" + c.token
	}
	go func() {
		defer cancel()
		if delay {
			select {
			case <-ctx.Done():
				return
			case <-time.After(55 * time.Millisecond):
			}
		}
		if mode == "projects" {
			fetchPage(c, ctx, path, seq, quiet, keep, func(rows []Project) { c.projects = rows; c.sessions = nil })
		} else {
			fetchPage(c, ctx, path, seq, quiet, 0, func(rows []Session) { c.sessions = rows; c.projects = nil })
		}
	}()
}

// Decode directly into the selected page type. Do not decode every row twice.
func fetchPage[T any](c *screen, ctx context.Context, path string, seq int, quiet bool, keep int, accept func([]T)) {
	var result Listing[T]
	err := c.request(ctx, path, nil, &result)
	// A background refresh must cover the pages already in the scroll area.
	for err == nil && result.Page.Next != "" && len(result.Page.Items) < keep {
		prior := &result.Page
		q := url.Values{"revision": {prior.Revision}, "cursor": {prior.Next}, "limit": {strconv.Itoa(prior.Limit)}}
		var more Listing[T]
		err = c.request(ctx, "/api/v2/projects?"+q.Encode(), nil, &more)
		if err != nil {
			break
		}
		if more.Page.Revision != prior.Revision || more.Page.Offset != len(prior.Items) || len(more.Page.Items) == 0 {
			err = fmt.Errorf("invalid project page")
			break
		}
		prior.Items = append(prior.Items, more.Page.Items...)
		prior.Next = more.Page.Next
	}
	c.host.Post(func() {
		if seq != c.version {
			return
		}
		c.busy = false
		if errors.Is(err, errIndexLoading) {
			// Keep the first frame animated while the log index is warming up.
			// A later navigation or poll supersedes this retry.
			reveal()
			c.host.After(400*time.Millisecond, func() {
				if seq == c.version {
					c.fetch(quiet, false)
				}
			})
			return
		}
		if err != nil {
			reveal()
			c.startup.Set(false)
			c.status.Set(err.Error())
			return
		}
		page := result.Page
		if page.Revision == "" {
			c.status.Set(c.at(c.generated, "15:04:05"))
			return
		}
		// Re-query before displaying results if the date change invalidated a
		// filter. Replace this history entry so Back returns to the original dates.
		if c.updateModelOptions(result.Facets.Models) {
			c.offset.Set(0)
			c.token = ""
			c.draftFilter.Set(c.draftFilter.Peek() + 1)
			c.persist(true)
			c.fetch(false, false)
			return
		}
		c.stopProjects()
		c.nextProjects = page.Next
		sameRevision := c.rev == page.Revision
		c.rev = page.Revision
		c.token = page.Token
		c.generated = result.Created
		accept(page.Items)
		c.rangeInfo.Set(result.Period)
		c.motion.update(page.Summary)
		c.startup.Set(false)
		c.summary.Set(&page.Summary)
		c.total.Set(page.Total)
		c.offset.Set(page.Offset)
		c.sources = result.Sources
		c.remotes = result.Remotes
		c.device = result.Device
		c.status.Set(c.at(c.generated, "15:04:05"))
		c.loadExpansion(result.Device)
		c.resetProjects(quiet, sameRevision)
		c.rebuild()
		reveal()
		if c.selected != "" {
			c.openDetail(c.selected)
		}
	})
}
func (c *screen) at(t, layout string) string {
	x, e := time.Parse(time.RFC3339Nano, t)
	if e != nil {
		return "—"
	}
	if c.location == nil || c.location.String() != c.preferences.Zone {
		c.location, e = time.LoadLocation(c.preferences.Zone)
		if e != nil {
			c.location = time.Local
		}
	}
	return x.In(c.location).Format(layout)
}
func (c *screen) stopDetail() {
	c.detailVersion++
	if c.cancelDetail != nil {
		c.cancelDetail()
		c.cancelDetail = nil
	}
}

func (c *screen) closeDetail() {
	c.stopDetail()
	c.selected = ""
	c.chosen.Set("")
	c.detail.Set(nil)
	c.pendingLink = ""
	c.detailError.Set("")
	c.persist(false)
}

func (c *screen) openDetail(id string) {
	c.stopDetail()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	c.cancelDetail = cancel
	rev, seq := c.rev, c.detailVersion
	if c.selected != id {
		c.detail.Set(nil)
	}
	c.selected = id
	c.detailError.Set("")
	c.chosen.Set(id)
	c.persist(false)
	go func() {
		defer cancel()
		var d Inspection
		err := c.request(ctx, "/api/v2/session?timeline=compact&id="+url.QueryEscape(id)+"&snapshot_token="+rev, nil, &d)
		if n := len(d.Times); err == nil && (d.Revision != rev || d.UID != id || len(d.EventModels) != n || len(d.Deltas) != n || len(d.Totals) != n) {
			err = fmt.Errorf("invalid timeline response")
		}
		c.host.Post(func() {
			if seq != c.detailVersion || c.selected != id || c.rev != rev {
				return
			}
			if err != nil {
				if err.Error() == "session_filtered_out" || err.Error() == "session_not_found" {
					c.selected = ""
					c.chosen.Set("")
					c.detail.Set(nil)
					c.pendingLink = ""
					c.persist(true)
				} else {
					msg := err.Error()
					if msg == "details_missing" {
						msg = c.word("此快照没有会话详情。", "This snapshot does not include session details.")
					}
					c.detail.Set(nil)
					c.detailError.Set(msg)
				}
				return
			}
			if c.pendingLink == d.UID {
				c.pendingLink = ""
				if st := c.opened[d.Key]; st != nil && (c.nav.projects == nil || c.nav.projects[d.Key]) {
					st.open = true
					if d.Agent || d.HasAgents {
						c.nav.groups[d.EnvID+":"+cmp.Or(d.Root, d.ID)] = true
					}
					c.rebuild()
					c.fetchGroup(d.Key, false)
				}
			}
			c.detail.Set(&d)
		})
	}()
}
func (c *screen) act(r item) {
	switch r.Action {
	case "project":
		c.toggleProject(r.Key)
	case "more":
		c.fetchGroup(r.Key, true)
	case "retry":
		if st := c.opened[r.Key]; st != nil {
			c.fetchGroup(r.Key, st.all || st.loaded)
		}
	case "less":
		if st := c.opened[r.Key]; st != nil {
			st.all, st.allRequested = false, false
			c.rebuild()
			for i, v := range c.rows.Peek() {
				if v.Action == "project" && v.Key == r.Key {
					c.host.Post(func() {
						if c.list != nil {
							c.list.ScrollTo(i, style.Start)
						}
					})
					break
				}
			}
		}
	case "children":
		c.toggleAgents(r.Key)
	case "projects":
		c.fetchMoreProjects()
	case "detail":
		c.openDetail(r.Key)
	}
}

// Keep the keyed list rows comparable and leave the main session intact.
type groupMetadata struct {
	models, efforts, activity string
	mixed                     bool
	tiers                     [2]string
}

func summarizeGroup(sessions []*Session) groupMetadata {
	var models, efforts []string
	var latest time.Time
	var group groupMetadata
	add := func(values *[]string, text string) {
		if v := strings.TrimSpace(text); v != "" && !slices.Contains(*values, v) {
			*values = append(*values, v)
		}
	}
	for _, row := range sessions {
		if len(row.Models) == 0 {
			add(&models, row.Model)
		} else {
			for _, name := range row.Models {
				add(&models, name)
			}
		}
		add(&efforts, row.Effort)
		if t, err := time.Parse(time.RFC3339Nano, row.Activity); err == nil && t.After(latest) {
			latest, group.activity = t, row.Activity
		}
		if label := serviceTierLabel(row.Tier); label != "" && label != group.tiers[0] {
			if group.tiers[0] == "" {
				group.tiers[0] = label
			} else {
				group.tiers[1] = label
			}
		}
	}
	group.models = strings.Join(models, ", ")
	group.efforts = strings.Join(efforts, ", ")
	group.mixed = len(efforts) > 1
	return group
}

// The main session and its direct agents share a column. Follow only
// visible parents in this group, regardless of the current sort order.
func nestedAgentDepth(row *Session, byID map[string]*Session) int {
	if !row.Agent {
		return 0
	}
	// Four parent links already reach the desktop limit of three extra steps.
	seen := [5]*Session{row}
	depth := 0
	for row.Parent != "" && depth < len(seen)-1 {
		parent := byID[row.Parent]
		if parent == nil {
			break
		}
		if slices.Contains(seen[:depth+1], parent) {
			return 0
		}
		depth++
		seen[depth] = parent
		row = parent
	}
	return max(0, depth-1)
}

func (c *screen) rebuild() {
	rows := make([]item, 0, len(c.sessions)+len(c.projects))
	add := func(s *Session, level, depth int, last, tail bool) {
		var t Totals
		t.Include(s)
		rows = append(rows, item{ID: "s" + s.UID, Title: cmp.Or(s.Title, s.ID), Key: s.UID, Action: "detail", Level: level, agentDepth: depth, Session: s, Activity: cmp.Or(s.Activity, s.Updated), Last: last, EndGroup: tail, Total: t})
	}
	for i := range c.sessions {
		add(&c.sessions[i], 0, 0, false, false)
	}
	for _, p := range c.projects {
		first := len(rows)
		st := c.opened[p.Key]
		open := st != nil && st.open
		rows = append(rows, item{ID: "p" + p.Key, Key: p.Key, Title: p.Label, Action: "project", Open: open, Total: p.Totals, Activity: p.Updated, Env: strings.Join(p.Environments, " · ")})
		if !open {
			continue
		}
		groups := st.groups
		if !st.all && len(groups) > 5 {
			groups = groups[:5]
		}
		for i, g := range groups {
			if len(g.Sessions) == 0 {
				continue
			}
			last := i == len(groups)-1
			if len(g.Sessions) == 1 {
				add(g.Sessions[0], 1, 0, last, false)
				continue
			}
			k := g.ID
			root := g.Sessions[0]
			meta := summarizeGroup(g.Sessions)
			rows = append(rows, item{ID: "g" + k, Key: k, Title: cmp.Or(root.Title, root.ID), Action: "children", Level: 1, Open: c.nav.groups[k], Total: g.Summary, Activity: meta.activity, Session: root, group: meta, Last: last})
			if c.nav.groups[k] {
				byID := make(map[string]*Session, len(g.Sessions))
				for _, s := range g.Sessions {
					byID[s.ID] = s
				}
				for j, s := range g.Sessions {
					add(s, 2, nestedAgentDepth(s, byID), last, j == len(g.Sessions)-1)
				}
			}
		}
		if st.failed {
			rows = append(rows, item{ID: "retry" + p.Key, Key: p.Key, Action: "retry", Title: c.word("加载失败，点击重试", "Failed to load. Retry")})
		} else if st.total > 5 {
			// The cached groups and their footer belong to the same snapshot.
			// A background refresh must keep both mounted until replacement.
			action, title := "more", fmt.Sprintf(c.word("展开剩余 %s 个会话组", "Show %s more session groups"), grouped(int64(st.total-5)))
			if st.all {
				action = "less"
				title = c.word("收起到 5 个会话组", "Show only 5 session groups")
			}
			expanding := st.busy && st.allRequested && !st.all
			if expanding {
				title = c.word("正在加载…", "Loading…")
			}
			rows = append(rows, item{ID: "m" + p.Key, Key: p.Key, Action: action, Title: title, Disabled: expanding})
		} else if !st.loaded && len(st.groups) == 0 {
			rows = append(rows, item{ID: "loading" + p.Key, Key: p.Key, Action: "loading", Title: c.word("正在加载…", "Loading…")})
		}
		// MyGo keeps equal rows mounted. Associate pending rows with the
		// request's owner so even an unchanged header or an offscreen
		// header with visible children can start the new request.
		if !st.loaded && !st.failed {
			for i := first; i < len(rows); i++ {
				rows[i].pending = st
			}
		}
	}
	if c.mode.Peek() == "projects" && c.nextProjects != "" {
		rows = append(rows, item{ID: "next:" + c.nextProjects, Action: "projects", Title: c.word("加载更多项目", "Load more projects")})
	}
	c.rows.Set(rows)
}
