package frontend

import (
	"cmp"
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"net/url"
	"slices"
	"strings"
	"time"
)

type navigation struct {
	dir, device string
	initialized bool
	lastSearch  time.Time
	projects    map[string]bool
	groups      map[string]bool
}

func selections(data []byte) map[string]bool {
	var keys []string
	if json.Unmarshal(data, &keys) != nil || keys == nil {
		return nil
	}
	result := make(map[string]bool, len(keys))
	for _, key := range keys {
		result[key] = true
	}
	return result
}
func encodeSelections(set map[string]bool) []byte {
	keys := make([]string, 0, len(set))
	for key, v := range set {
		if v {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	data, _ := json.Marshal(keys)
	return data
}
func (c *screen) loadExpansion(device string) {
	if c.nav.device == device && c.nav.groups != nil {
		return
	}
	c.nav.device = device
	c.nav.projects = selections(c.readSetting("projects:" + device))
	c.nav.groups = selections(c.readSetting("agents:" + device))
	if c.nav.groups == nil {
		c.nav.groups = make(map[string]bool)
	}
}
func (c *screen) toggleProject(key string) {
	state := c.opened[key]
	if state == nil {
		return
	}
	if c.nav.projects == nil {
		c.nav.projects = map[string]bool{}
		for project, item := range c.opened {
			c.nav.projects[project] = item.open
		}
	}
	state.open = !state.open
	c.nav.projects[key] = state.open
	c.writeSetting("projects:"+c.nav.device, encodeSelections(c.nav.projects))
	c.rebuild()
	if state.open && !state.loaded {
		c.fetchGroup(key, state.all)
	}
}
func (c *screen) toggleAgents(key string) {
	c.nav.groups[key] = !c.nav.groups[key]
	c.writeSetting("agents:"+c.nav.device, encodeSelections(c.nav.groups))
	c.rebuild()
}

// Match fromUrl/saveUrl. Internal pagination, cursors, and revision tokens
// belong to the current response and must never become a shared link.
func (c *screen) link() string {
	q := url.Values{"period": {c.period.Peek()}, "sort": {c.sort.Peek()}}
	for _, key := range []string{"timezone", "search", "model", "source", "environment", "agents", "renderer"} {
		if v := c.params.Get(key); v != "" {
			q.Set(key, v)
		}
	}
	if c.period.Peek() == "custom" {
		q.Set("start", c.params.Get("start"))
		q.Set("end", c.params.Get("end"))
	}
	if c.selected != "" {
		q.Set("session", c.selected)
	}
	if c.mode.Peek() == "sessions" {
		q.Set("view", "sessions")
	}
	if c.settings.Peek() {
		q.Set("page", "settings")
	}
	if c.ascending.Peek() {
		q.Set("ascending", "true")
	}
	return "?" + q.Encode()
}
func (c *screen) persist(replace bool) {
	if c.nav.initialized {
		saveLink(c.link(), replace)
	}
}
func (c *screen) restore(raw string) {
	q, err := url.ParseQuery(strings.TrimPrefix(raw, "?"))
	if err != nil {
		return
	}
	c.nav.initialized = false
	c.sharing.Set(nil)
	c.dates.Set(false)
	c.filters.Set(false)
	c.showModels.Set(false)
	c.stopDetail()
	c.params = q
	c.preferences.Zone = cmp.Or(q.Get("timezone"), c.preferences.Zone)
	c.params.Set("timezone", c.preferences.Zone)
	c.search.Set(q.Get("search"))
	c.settings.Set(q.Get("page") == "settings")
	mode := "projects"
	if q.Get("view") == "sessions" {
		mode = "sessions"
	}
	c.mode.Set(mode)
	c.period.Set(cmp.Or(q.Get("period"), "today"))
	c.sort.Set(cmp.Or(q.Get("sort"), "updated"))
	c.ascending.Set(q.Get("ascending") == "true")
	c.selected = q.Get("session")
	c.pendingLink = c.selected
	c.chosen.Set(c.selected)
	if d := c.detail.Peek(); d != nil && d.UID != c.selected {
		c.detail.Set(nil)
	}
	c.reload(false)
	c.nav.initialized = true
	c.persist(true)
}
func (c *screen) watchNavigation() {
	c.listenHistory()
	ui.Watch(c.settings.Get, func(now, old bool) {
		if now != old {
			c.persist(false)
		}
	})
	ui.Watch(c.search.Get, func(now, old string) {
		if c.params.Get("search") == now {
			return
		}
		c.params.Set("search", now)
		c.reload(true)
	})
}
