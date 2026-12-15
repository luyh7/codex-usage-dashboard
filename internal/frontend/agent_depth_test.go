package frontend

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestNestedAgentRows(t *testing.T) {
	members := []*Session{
		{ID: "main"}, {ID: "b", Parent: "a", Agent: true}, {ID: "a", Parent: "main", Agent: true},
		{ID: "c", Parent: "b", Agent: true}, {ID: "d", Parent: "c", Agent: true}, {ID: "e", Parent: "d", Agent: true},
		{ID: "orphan", Parent: "missing", Agent: true}, {ID: "cycle1", Parent: "cycle2", Agent: true}, {ID: "cycle2", Parent: "cycle1", Agent: true},
	}
	for i, row := range members {
		row.UID = row.ID
		row.Model = "model-" + row.ID
		row.Usage.Total = int64(100 + i)
	}
	c := &screen{
		projects: []Project{{Key: "p"}},
		opened:   map[string]*projectState{"p": {open: true, loaded: true, groups: []Group{{ID: "g", Sessions: members}}}},
		lang:     ui.NewSignal("zh"), mode: ui.NewSignal("projects"), rows: ui.NewSignalFunc([]item{}, nil),
		nav: navigation{groups: map[string]bool{"g": true}},
	}
	c.rebuild()
	rows := c.rows.Peek()[2:]
	for i, want := range []int{0, 1, 0, 2, 3, 3, 0, 0, 0} {
		r := rows[i]
		if r.agentDepth != want || r.Level != 2 || r.Session != members[i] || r.EndGroup != (i == len(members)-1) {
			t.Fatalf("row %s depth %d, want %d", r.Key, r.agentDepth, want)
		}
	}
	order := []int{2, 1, 3, 4, 5}
	for _, narrow := range []bool{false, true} {
		tt := ui.NewTester(func() {
			c.host = ui.Current()
			ui.Column().Children(func() {
				for _, i := range order {
					c.sessionRow(rows[i], false, narrow, [3]int{55, 61, 46}, 62, 6)
				}
			})
		}, 680, 580)
		start, _ := tt.Find("model-a")
		firstUsage, _ := tt.Find(compact(members[order[0]].Usage.Total))
		for i, index := range order {
			name := members[index].ID
			want := 12 * min(i, 3)
			if narrow {
				want = 5 * min(i, 2)
			}
			rect, ok := tt.Find("model-" + name)
			usage, found := tt.Find(compact(members[index].Usage.Total))
			if !ok || math.Abs(float64(rect.X-start.X)-float64(want)) > 0.5 {
				t.Errorf("narrow=%t agent %s: got indent %.2f, want %d", narrow, name, rect.X-start.X, want)
			}
			if !found || math.Abs(float64(usage.X+usage.W-firstUsage.X-firstUsage.W)) > 0.5 {
				t.Errorf("narrow=%t agent %s: usage column shifted from %v to %v", narrow, name, firstUsage, usage)
			}
		}
		tt.Close()
	}
	members[1].Parent = "main"
	c.rebuild()
	if c.rows.Peek()[3].agentDepth != 0 || c.rows.Peek()[5].agentDepth != 1 {
		t.Fatal("stale depth after refresh")
	}
}
