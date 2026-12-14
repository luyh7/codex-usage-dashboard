//go:build !js

package frontend

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestDashboardRefreshScroll(t *testing.T) {
	var models []ModelTotal
	for i := range 15 {
		models = append(models, ModelTotal{Model: fmt.Sprintf("model%02d", i)})
	}
	// Trigger the same quiet fetch as the poller without waiting three seconds.
	var revision atomic.Int32
	var reloadedFirstPage atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		enc := json.NewEncoder(w)
		q := r.URL.Query()
		rev := q.Get("snapshot_token")
		switch r.URL.Path {
		case "/api/settings":
			enc.Encode(Preferences{Language: "en"})
		case "/api/v2/sessions":
			token := fmt.Sprint(revision.Add(1))
			enc.Encode(Listing[Session]{Page: Page[Session]{Revision: token, Token: token, Summary: Summary{Models: models}}})
		case "/api/v2/session":
			if q.Get("timeline") == "info" {
				enc.Encode(Information{Prompt: "prompt" + rev, Answer: "answer"})
				return
			}
			n := 100
			if rev == "4" {
				n++
			}
			enc.Encode(Inspection{
				Session:  Session{UID: q.Get("id"), Title: q.Get("id") + rev},
				Revision: rev, Times: make([]string, n), EventModels: make([]string, n),
				Deltas: make([]int64, n), Totals: make([]int64, n),
			})
		case "/api/v2/events":
			offset, _ := strconv.Atoi(q.Get("offset"))
			if rev == "4" && offset == 0 {
				reloadedFirstPage.Store(true)
			}
			page := eventPage{Offset: offset}
			for i := range 50 {
				page.Events = append(page.Events, Event{Model: fmt.Sprintf("event%d-v%s", offset+i, rev)})
			}
			enc.Encode(page)
		}
	}))
	defer srv.Close()
	var c *screen
	tt := ui.NewTester(func() { c = start(context.Background(), srv.URL, "?view=sessions&session=first", "") }, 1370, 700)
	defer tt.Close()
	tt.SetReduceMotion(true)
	wait := func(name string) {
		t.Helper()
		for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
			tt.Frame()
			if tt.HasExactText(name) {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("%q did not appear", name)
	}
	y := func(name string) float32 {
		t.Helper()
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("missing %q", name)
		}
		return r.Y
	}
	check := func(name string, want float32) {
		t.Helper()
		if got := y(name); got != want {
			t.Errorf("%s moved from %v to %v", name, want, got)
		}
	}
	wait("first1")
	c.showModels.Set(true)
	tt.Advance(time.Second)
	top, modelTop := y("More information"), y("model09")
	tt.Scroll(ui.Point{X: 1120, Y: 150}, 0, 160)
	tt.Scroll(ui.Point{X: 1200, Y: 590}, 0, 700)
	before, modelBefore := y("More information"), y("model09")
	if before >= top || modelBefore >= modelTop {
		t.Fatalf("scroll failed: detail %v -> %v, models %v -> %v", top, before, modelTop, modelBefore)
	}
	c.fetch(true, false)
	wait("first2")
	check("More information", before)
	check("model09", modelBefore)

	tt.Scroll(ui.Point{X: 1200, Y: 590}, 0, 700)
	if err := tt.Click("More information"); err != nil {
		t.Fatal(err)
	}
	wait("prompt2")
	tt.Advance(time.Second)
	tt.Scroll(ui.Point{X: 1200, Y: 590}, 0, 70)
	info := y("Session information")
	c.fetch(true, false)
	wait("first3")
	check("Session information", info)
	wait("prompt3")
	check("Session information", info)
	// Bring the other disclosure back into the center of the panel.
	tt.Scroll(ui.Point{X: 1200, Y: 590}, 0, y("Usage events")-480)
	if err := tt.Click("Usage events"); err != nil {
		t.Fatal(err)
	}
	wait("event0-v3")
	tt.Advance(time.Second)
	// Read past the first page. The next revision prepends one event.
	tt.Scroll(ui.Point{X: 1200, Y: 550}, 0, 43*56)
	wait("event57-v3")
	eventY := y("event57-v3")
	c.fetch(true, false)
	wait("first4")
	wait("event58-v4")
	check("event58-v4", eventY)
	if reloadedFirstPage.Load() {
		t.Error("refresh unnecessarily replayed pages above the viewport")
	}
	c.openDetail("second")
	wait("second4")
	check("More information", top)
	if tt.HasText("event58-v4") || tt.HasText("Session information") {
		t.Error("new session inherited expanded section")
	}
}
