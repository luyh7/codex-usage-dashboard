package frontend

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestGroupTierTags(t *testing.T) {
	root := &Session{UID: "main", Tier: "standard"}
	agent := &Session{UID: "agent", Tier: " Priority ", Agent: true}
	group := Group{ID: "g", Sessions: []*Session{root, agent, {Tier: "fast"}, {Tier: " ULTRAFAST "}}}
	c := &screen{
		projects: []Project{{Key: "p"}},
		opened:   map[string]*projectState{"p": {open: true, loaded: true, groups: []Group{group}}},
		lang:     ui.NewSignal("en"), mode: ui.NewSignal("projects"), rows: ui.NewSignalFunc([]item{}, nil),
	}
	c.rebuild()
	rows := c.rows.Peek()
	if len(rows) != 2 || rows[1].group.tiers != [2]string{"Fast", "Ultrafast"} {
		t.Fatalf("collapsed group: %+v", rows)
	}
	for _, width := range []float32{390, 760} {
		tt := ui.NewTester(func() {
			c.host = ui.Current()
			c.sessionRow(rows[1], false, width == 390, [3]int{55, 61, 46}, 62, 6)
		}, width, 150)
		fast, ok := tt.Find("Fast")
		ultra, both := tt.Find("Ultrafast")
		if !ok || !both || ultra.X <= fast.X+fast.W || ultra.X+ultra.W > width-162 {
			t.Errorf("group tags at width %.0f: Fast %v, Ultrafast %v", width, fast, ultra)
		}
		tt.Close()
	}
	c.nav.groups = map[string]bool{"g": true}
	agent.Tier = "ultrafast"
	c.rebuild()
	rows = c.rows.Peek()
	if rows[1].group.tiers != [2]string{"Ultrafast", "Fast"} || rows[2].Session.Tier != "standard" || rows[3].Session.Tier != "ultrafast" {
		t.Fatalf("expanded group after refresh: %+v", rows)
	}
	if got := summarizeGroup([]*Session{{Tier: "FAST"}, {Tier: "priority"}, {Tier: "flex"}, {}}).tiers; got != [2]string{"Fast", ""} {
		t.Fatal(got)
	}
}

func TestServiceTierTags(t *testing.T) {
	c := &screen{lang: ui.NewSignal("en")}
	d := &Inspection{Session: Session{Model: "gpt-5.4", Effort: "high", Tier: "ultrafast"}}
	for _, narrow := range []bool{false, true} {
		var width, height float32 = 600, 43
		if narrow {
			width, height = 340, 171
		}
		tt := ui.NewTester(func() {
			c.eventRow(d, &Event{Tier: "priority"}, narrow, height, []string{"Tokens", "Input", "Cached", "Output", "Reason", "tok/s"})
		}, width, height)
		fast, ok := tt.Find("Fast")
		model, hasModel := tt.Find(d.Model)
		if !ok || !hasModel || fast.X <= model.X+model.W || fast.X+fast.W > width || tt.HasExactText("Ultrafast") {
			t.Errorf("event uses its own tier: model %v, Fast %v, texts %q", model, fast, tt.Texts())
		}
		tt.Close()
	}
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Gap(5)).Children(func() { c.sessionTags(&d.Session, 196) })
		c.priceTable(PriceGroup{RateBand: RateBand{Model: d.Model, Tier: "fast", Long: true}}, d.Effort)
	}, 330, 320)
	defer tt.Close()
	if !tt.HasExactText("Ultrafast") || !tt.HasExactText("Fast") || !tt.HasExactText("Long context") {
		t.Fatal(tt.Texts())
	}
}
