package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestInspectionUsesFilteredEventsAndDefersMetadata(t *testing.T) {
	home := t.TempDir()
	a := testEngine(t, t.TempDir(), home)
	header := strings.Replace(logHeader("main"), `"cwd"`, `"cli_version":"0.test","cwd"`, 1)
	answer := `{"timestamp":"2026-07-10T16:02:00Z","type":"event_msg","payload":{"type":"agent_message","message":"private reply"}}` + "\n"
	writeLog(t, home, "main", header+token(1, "gpt-5", firstAt)+strings.Replace(token(4, "gpt-5.4", nextAt), `"output_tokens"`, `"reasoning_output_tokens":12,"output_tokens"`, 1)+answer, false)
	refresh(t, a)
	v := selection(t, a, "period=all&model=gpt-5.4")
	if len(v.sessions) != 1 {
		t.Fatalf("got %d sessions", len(v.sessions))
	}
	id := v.sessions[0].session.UID
	d, err := v.inspection(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Deltas) != 1 || d.Deltas[0] != 330 || d.Usage.Total != 330 {
		t.Fatalf("filtered timeline: %v, %+v", d.Deltas, d.Usage)
	}
	if len(d.Prices) != 1 || d.Prices[0].Model != "gpt-5.4" || d.Prices[0].Usage != d.Usage || !d.Prices[0].Known || d.Prices[0].Rates[3] <= 0 || math.Abs(d.ReasonCost-12*d.Prices[0].Rates[3]/1e6) > 1e-12 || d.ReasonCost <= 0 {
		t.Fatalf("invalid filtered unit price or reasoning share: %+v", d.Prices)
	}
	var sum float64
	for _, value := range d.Costs {
		sum += value
	}
	if d.Cost == nil || sum <= 0 || math.Abs(sum-*d.Cost) > 1e-10 || d.Costs[0] <= 0 || d.Costs[1] <= 0 || d.Costs[3] <= 0 {
		t.Fatalf("price components: %v, total %v", d.Costs, d.Cost)
	}
	b, err := json.Marshal(d)
	// Session titles may be derived from the first prompt. The compact
	// response must not include the separate message or metadata fields.
	if err != nil || bytes.Contains(b, []byte(`"first_user_prompt"`)) || bytes.Contains(b, []byte("private reply")) || bytes.Contains(b, []byte(`"cli_version"`)) {
		t.Fatal("unexpected prompt in chart or invalid JSON", err)
	}
	more, err := v.information(id)
	if err != nil {
		t.Fatal(err)
	}
	if more.Prompt != "private prompt" || more.Answer != "private reply" || more.CLI != "0.test" || len(more.Models) != 1 || more.Models[0].Usage != d.Usage || math.Abs(more.Models[0].Cost-sum) > 1e-10 {
		t.Fatalf("inconsistent details: %+v", more)
	}
}

func TestSameBandHonorsAllPricingBoundaries(t *testing.T) {
	p := Pricing{Schedules: []schedule{{At: 1}, {At: 200}}}
	p.Promo.Until = time.UnixMicro(100)
	if err := json.Unmarshal([]byte(`{"families":[{"threshold":1000}]}`), &p); err != nil {
		t.Fatal(err)
	}
	base := Event{Model: "test", Tier: "ultrafast", Time: 90, Last: Usage{Input: 1000}}
	e := base
	e.Time = 99
	e.Last.Input = 123
	if !p.sameBand(&base, &e) {
		t.Fatal("same tier and range")
	}
	for _, change := range []func(*Event){
		func(e *Event) { e.Model = "other" },
		func(e *Event) { e.Tier = "fast" },
		func(e *Event) { e.Time = 100 },
		func(e *Event) { e.Last.Input = 1001 },
	} {
		next := base
		change(&next)
		if p.sameBand(&base, &next) {
			t.Errorf("missed price boundary: %+v", next)
		}
	}
	e.Time = 199
	base.Time = 200
	if p.sameBand(&base, &e) {
		t.Fatal("missed price schedule")
	}
}
