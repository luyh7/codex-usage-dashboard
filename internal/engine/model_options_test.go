package engine

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestModelOptionsByUsageDate(t *testing.T) {
	home := t.TempDir()
	a := testEngine(t, t.TempDir(), home)
	// One session changes model across midnight in Shanghai. Repeated
	// events count as one session and a zero increment adds no model.
	writeLog(t, home, "mixed", logHeader("mixed")+token(1, "gpt-5", firstAt)+token(2, "gpt-5.4", nextAt)+token(3, "gpt-5.4", "2026-07-10T16:02:00Z")+token(3, "unused", "2026-07-10T16:03:00Z"), false)
	writeLog(t, home, "other", logHeader("other")+token(1, "gpt-5.5", nextAt), false)
	refresh(t, a)
	const addr = "127.0.0.1:3456"
	h := a.Handler(addr, "test", http.NotFoundHandler())
	read := func(path string, want ...string) Listing[json.RawMessage] {
		t.Helper()
		req := httptest.NewRequest("GET", "http://"+addr+"/api/v2/"+path, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var res Listing[json.RawMessage]
		if err := json.Unmarshal(w.Body.Bytes(), &res); w.Code != 200 || err != nil {
			t.Fatal(w.Code, w.Body.String(), err)
		}
		var got []string
		for _, m := range res.Facets.Models {
			got = append(got, m.Model)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: got %v, want %v", path, got, want)
		}
		return res
	}
	const day = "period=custom&start=2026-07-11"
	// Start directly on a filtered page, without a cached date-only result.
	first := read("sessions?"+day+"&limit=1&search=mixed&model=gpt-5.4", "gpt-5.4", "gpt-5.5")
	if first.Page.Total != 1 || first.Page.Summary.Usage.Total != 220 || len(first.Page.Summary.Models) != 1 || first.Facets.Models[0].Count != 1 {
		t.Fatal(first)
	}
	read("projects?"+day+"&model=gpt-5", "gpt-5.4", "gpt-5.5")
	read("sessions?"+day+"&limit=1", "gpt-5.4", "gpt-5.5")
	read("projects?period=custom&start=2026-07-10", "gpt-5")
	read("projects?period=custom&start=2026-07-10&end=2026-07-11", "gpt-5", "gpt-5.4", "gpt-5.5")
	read("projects?" + day + "&timezone=UTC")
	read("sessions?period=custom&start=2026-07-10&timezone=UTC", "gpt-5", "gpt-5.4", "gpt-5.5")
	read("projects?period=custom&start=2026-07-12")
	writeLog(t, home, "added", logHeader("added")+token(1, "gpt-5.2", nextAt), false)
	refresh(t, a)
	read("projects?"+day+"&source=archived", "gpt-5.2", "gpt-5.4", "gpt-5.5")
}
