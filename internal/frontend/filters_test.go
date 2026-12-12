package frontend

import (
	"net/url"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestModelChoicesFollowPeriod(t *testing.T) {
	available := []string{"gpt-5.4", "gpt-5.5"}
	selected := toggleChoice("gpt-5", true, "gpt-5.4")
	if got := modelsInPeriod(selected, available); got != "gpt-5.4" {
		t.Fatal(got)
	}
	if got := modelsInPeriod(selected, nil); got != "" {
		t.Fatal(got)
	}
	if got := modelsInPeriod("gpt-5", available); got != "" {
		t.Fatal(got)
	}
	both := toggleChoice("gpt-5.5", true, "gpt-5.4")
	if got := modelsInPeriod(both, available); got != both {
		t.Fatalf("changed a valid selection: %s", got)
	}
	c := screen{params: url.Values{"model": {selected}}, lang: ui.NewSignal("zh"), models: ui.NewSignalFunc(available, sameModels)}
	for _, g := range c.filterGroups() {
		if g.key == "model" {
			var got []string
			for _, o := range g.options {
				got = append(got, o.value)
			}
			if !slices.Equal(got, []string{"", "gpt-5.4", "gpt-5.5"}) {
				t.Fatalf("stale model reappeared: %v", got)
			}
			return
		}
	}
	t.Fatal("missing model filter")
}

func TestPendingModelOptions(t *testing.T) {
	c := screen{period: ui.NewSignal("custom"), params: url.Values{"model": {"gpt-5"}, "start": {"2026-07-11"}}, models: ui.NewSignalFunc([]string(nil), sameModels)}
	c.prepareModelOptions()
	if c.updateModelOptions([]model.ModelTotal{{Model: "gpt-5"}}) {
		t.Fatal("lost a valid selection")
	}
	c.params.Set("search", "example")
	c.prepareModelOptions()
	if len(c.models.Peek()) != 1 {
		t.Fatal("unrelated filter cleared options")
	}
	c.params.Set("start", "2026-07-10")
	c.prepareModelOptions()
	if c.models.Peek() != nil || c.params.Get("model") != "gpt-5" {
		t.Fatal("previous dates leaked or selection cleared before response")
	}
	if !c.updateModelOptions(nil) || c.models.Peek() == nil || c.params.Has("model") {
		t.Fatal("empty range retained a filter")
	}
	if c.updateModelOptions(nil) {
		t.Fatal("empty response would trigger another reload")
	}
}
