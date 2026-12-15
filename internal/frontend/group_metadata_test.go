package frontend

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestGroupMetadata(t *testing.T) {
	root := &Session{Models: []string{"gpt-5.4", " gpt-5.5 "}, Model: "fallback", Effort: "xhigh", Activity: "2026-12-15T11:00:00+08:00"}
	child := &Session{Model: "gpt-5.4-mini", Effort: " medium ", Activity: "2026-12-15T03:00:00.002Z"}
	meta := summarizeGroup([]*Session{root, child, {Model: "gpt-5.5", Effort: "xhigh", Activity: "bad", Updated: "2026-12-16T06:00:00Z"}})
	if meta.activity != child.Activity || meta.models != "gpt-5.4, gpt-5.5, gpt-5.4-mini" || !meta.mixed || meta.efforts != "xhigh, medium" {
		t.Fatal(meta)
	}
	if got := summarizeGroup([]*Session{root, {Effort: "xhigh "}}); got.mixed || got.efforts != "xhigh" || got.activity != root.Activity {
		t.Fatal(got)
	}
	c := &screen{lang: ui.NewSignal("zh")}
	tt := ui.NewTester(func() { c.modelTag(meta.models, meta.efforts, meta.mixed, 110) }, 390, 180)
	defer tt.Close()
	if err := tt.Hover("混合"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasExactText(meta.efforts) {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasExactText(meta.efforts) {
		t.Fatal("effort hint not dismissed")
	}
}

func TestLocalizedDuration(t *testing.T) {
	c := &screen{lang: ui.NewSignal("zh")}
	for ms, want := range map[int64]string{-20: "0 秒", 0: "0 秒", 1250: "1.3 秒", 60000: "1 分钟", 90000: "1.5 分钟", 3600000: "1 小时", 5400000: "1.5 小时"} {
		if got := c.duration(ms); got != want {
			t.Errorf("%d ms: %s", ms, got)
		}
	}
	c.lang.Set("en")
	if c.duration(1250) != "1.3 sec" || c.duration(90000) != "1.5 min" || c.duration(3600000) != "1 hr" {
		t.Fatal("English duration")
	}
}

func TestNetworkIntervalInput(t *testing.T) {
	for value, want := range map[string]bool{"": false, "9": false, " 10 ": true, "86400": true, "86401": false, "12.3": false, "abc": false} {
		if _, ok := pollSeconds(value); ok != want {
			t.Errorf("interval %q accepted: %v", value, ok)
		}
	}
}
