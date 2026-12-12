package frontend

import (
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
	"testing"
)

func TestRefreshOfUnchangedProject(t *testing.T) {
	c := &screen{
		projects: []Project{{Key: "project", Label: "project"}},
		lang:     ui.NewSignal("zh"), mode: ui.NewSignal("projects"), rows: ui.NewSignalFunc([]item{}, nil),
	}
	build := func(quiet, same bool) []item {
		c.resetProjects(quiet, same)
		c.rebuild()
		return c.rows.Peek()
	}
	first := build(false, false)
	old := c.opened["project"]
	if len(first) != 2 || first[0].pending != old || first[1].Action != "loading" {
		t.Fatal(first)
	}
	// A second query with an identical header and placeholder must be
	// distinguishable by the keyed list even if the first fetch was cancelled.
	again := build(false, false)
	if first[0] == again[0] || first[1] == again[1] || again[0].pending != c.opened["project"] {
		t.Fatal("mount never retriggers")
	}
	state := c.opened["project"]
	state.loaded = true
	state.groups = []Group{{Sessions: []*Session{{UID: "session", Title: "title"}}}}
	state.total = 1
	stable := build(true, true)
	if len(stable) != 2 || stable[0].pending != nil || stable[1].Action != "detail" {
		t.Fatal(stable)
	}
	refreshed := build(true, false)
	if len(refreshed) != 2 || refreshed[1].Action != "detail" || refreshed[1].pending != c.opened["project"] || refreshed[0].pending == nil {
		t.Fatal(refreshed)
	}
	c.opened["project"].failed = true
	c.rebuild()
	if rows := c.rows.Peek(); len(rows) != 3 || rows[2].Action != "retry" || rows[0].pending != nil {
		t.Fatal(rows)
	}
	filtered := build(false, false)
	if len(filtered) != 2 || filtered[1].Action != "loading" || filtered[0].pending == nil {
		t.Fatal("previous results leaked into new query")
	}
}

func TestSlowGroupDoesNotCompeteWithPolling(t *testing.T) {
	st := &projectState{open: true, queued: true}
	c := &screen{opened: map[string]*projectState{"project": st}}
	if !c.loadingGroups() {
		t.Fatal("poll before queued request")
	}
	st.queued, st.busy = false, true
	if !c.loadingGroups() {
		t.Fatal("poll could cancel an in-flight request")
	}
	st.open = false
	if c.loadingGroups() {
		t.Fatal("collapsed project blocked a poll")
	}
	st.open = true
	cancelled := false
	st.stop = func() { cancelled = true }
	c.stopProjects()
	if c.loadingGroups() || !cancelled {
		t.Fatal("manual navigation must still cancel pending loads")
	}
}
