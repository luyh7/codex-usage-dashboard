package engine

import (
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func testEngine(t testing.TB, root, home string) *Engine {
	t.Helper()
	p, e := DefaultPrices()
	if e != nil {
		t.Fatal(e)
	}
	a, e := New(root, p, []string{home}, "Asia/Shanghai")
	if e != nil {
		t.Fatal(e)
	}
	return a
}

func TestLegacyRollouts(t *testing.T) {
	paths, e := filepath.Glob("testdata/compatibility/*.json")
	if e != nil || len(paths) < 13 {
		t.Fatal("missing compatibility corpus", e)
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			var f struct {
				Files [][]struct {
					Path string
					Data []byte `json:"bytes_base64"`
					SQL  string `json:"sqlite_sql"`
				}
				Expected json.RawMessage
			}
			if e := readJSON(path, &f); e != nil {
				t.Fatal(e)
			}
			home := t.TempDir()
			for _, file := range f.Files[0] {
				rel := file.Path
				if filepath.Dir(rel) == "." && file.SQL == "" {
					rel = filepath.Join("sessions", rel)
				}
				dest := filepath.Join(home, rel)
				if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
					t.Fatal(err)
				}
				if file.SQL != "" {
					db, e := sql.Open("sqlite3", dest)
					if e != nil {
						t.Fatal(e)
					}
					if _, e := db.Exec(file.SQL); e != nil {
						t.Fatal(e)
					}
					if e := db.Close(); e != nil {
						t.Fatal(e)
					}
				} else if e := os.WriteFile(dest, file.Data, 0600); e != nil {
					t.Fatal(e)
				}
			}
			var want struct{ Sessions []Session }
			if f.Expected[0] == '[' {
				var rows []Session
				if e := json.Unmarshal(f.Expected, &rows); e != nil {
					t.Fatal(e)
				}
				want.Sessions = rows[:1]
			} else if e := json.Unmarshal(f.Expected, &want); e != nil {
				t.Fatal(e)
			}
			a := testEngine(t, t.TempDir(), home)
			if e := a.Refresh(false); e != nil {
				t.Fatal(e)
			}
			got := map[string]*Detail{}
			for _, d := range a.current.Load().local {
				got[d.ID] = d
			}
			if len(got) != len(want.Sessions) {
				t.Errorf("got %d want %d", len(got), len(want.Sessions))
			}
			for _, s := range want.Sessions {
				d := got[s.ID]
				if d == nil {
					t.Errorf("missing %s", s.ID)
					continue
				}
				if d.Usage != s.Usage {
					t.Errorf("%s counters %+v want %+v", s.ID, d.Usage, s.Usage)
				}
				if (d.Cost == nil) != (s.Cost == nil) || math.Abs(price(&d.Session)-price(&s)) > 0.000000001 {
					t.Errorf("%s cost %v (%t) want %v (%t)", s.ID, price(&d.Session), d.Known, price(&s), s.Known)
				}
				if d.Root != s.Root || d.Agent != s.Agent || d.Source != s.Source || d.Title != s.Title || d.Tier != s.Tier {
					t.Errorf("%s root/agent/source/title/tier %q %t %q %q %q want %q %t %q %q %q", s.ID, d.Root, d.Agent, d.Source, d.Title, d.Tier, s.Root, s.Agent, s.Source, s.Title, s.Tier)
				}
			}
		})
	}
}

func TestImportV1PriceSegments(t *testing.T) {
	a := testEngine(t, t.TempDir(), t.TempDir())
	file, err := os.Open("testdata/remote-old-price-segments.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := a.Mutate("import", Mutation{}, file); err != nil {
		t.Fatal(err)
	}
	refresh(t, a)
	v := selection(t, a, "period=all")
	if len(v.sessions) != 1 || v.summary.Usage.Total != 100 || math.Abs(v.summary.Cost-0.000125) > 1e-9 {
		t.Fatalf("expected today's price table applied to saved events: %+v", v.summary)
	}
	d, err := v.detail(v.sessions[0].session.UID)
	if err != nil || len(d.Events) != 1 || d.Events[0].Last.Total != 100 {
		t.Fatalf("missing event after import: %v", err)
	}
}
