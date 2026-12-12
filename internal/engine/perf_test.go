package engine

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func BenchmarkLogRefresh(b *testing.B) {
	for _, op := range []string{"cold", "idle", "append", "appendIndexed"} {
		b.Run(op, func(b *testing.B) {
			home, root := b.TempDir(), b.TempDir()
			a := testEngine(b, root, home)
			var lines strings.Builder
			for n := 1; n <= 80; n++ {
				lines.WriteString(token(n, "gpt-5", firstAt))
			}
			for i := range 160 {
				id := fmt.Sprint(i)
				writeLog(b, home, id, logHeader(id)+lines.String(), false)
			}
			if op == "appendIndexed" {
				var titles strings.Builder
				for i := range 10000 {
					fmt.Fprintf(&titles, "{\"id\":\"%d\",\"thread_name\":\"task %d\"}\n", i, i)
				}
				if err := os.WriteFile(filepath.Join(home, "session_index.jsonl"), []byte(titles.String()), 0600); err != nil {
					b.Fatal(err)
				}
			}
			if op != "cold" {
				refresh(b, a)
			}
			f, e := os.OpenFile(filepath.Join(home, "sessions", "rollout-0.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
			if e != nil {
				b.Fatal(e)
			}
			defer f.Close()
			n := 80
			b.ReportAllocs()
			for b.Loop() {
				switch op {
				case "append", "appendIndexed":
					n++
					if _, err := f.WriteString(token(n, "gpt-5", nextAt)); err != nil {
						b.Fatal(err)
					}
				case "cold":
					a.files = make(map[string]*logFile)
				}
				refreshForced := op == "cold"
				if err := a.Refresh(refreshForced); err != nil {
					b.Fatal(err)
				}
				if len(a.current.Load().local) != 160 {
					b.Fatal("lost rows")
				}
			}
		})
	}
}

// Rebuild an uncached projection, independent of disk I/O and HTTP.
func BenchmarkProjection(b *testing.B) {
	price := testEngine(b, b.TempDir(), b.TempDir()).price
	pub := &publication{}
	for i := range 10000 {
		id := fmt.Sprint(i)
		model := []string{"gpt-5", "gpt-5.4"}[i%2]
		u := Usage{Input: 100, Cached: 30, Output: 10, Total: 110}
		d := &Detail{Session: Session{ID: id, UID: id, Key: fmt.Sprint(i / 20), Title: id, Usage: u, Model: model, Count: 1}, SessionData: SessionData{Events: []Event{{Timestamp: firstAt, Model: model, Last: u, Total: u}}}}
		price.price(d)
		pub.include(d, true)
	}
	for _, name := range []string{"all", "filtered", "one"} {
		b.Run(name, func(b *testing.B) {
			q := url.Values{"period": {"all"}, "sort": {"updated"}}
			want := 10000
			switch name {
			case "one":
				q.Set("search", "9998")
				want = 1
			case "filtered":
				q.Set("model", "gpt-5")
				q.Set("period", "custom")
				q.Set("start", "2026-07-10")
				want = 5000
			}
			zone, err := time.LoadLocation("Asia/Shanghai")
			if err != nil {
				b.Fatal(err)
			}
			f, err := filterAt(q, zone, time.Now())
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				v := &view{pub: pub, f: f, byProject: map[string]*project{}}
				if err := v.build(b.Context()); err != nil {
					b.Fatal(err)
				}
				if v.summary.Count != want || v.summary.Usage.Total != int64(want*110) {
					b.Fatal(v.summary.Count)
				}
			}
		})
	}
}
