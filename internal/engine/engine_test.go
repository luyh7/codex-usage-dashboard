package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func logHeader(id string) string {
	return fmt.Sprintf(`{"timestamp":"2026-07-10T15:00:00Z","type":"session_meta","payload":{"id":%q,"cwd":"/private/project","model":"gpt-5"}}
{"timestamp":"2026-07-10T15:01:00Z","type":"event_msg","payload":{"type":"user_message","message":"private prompt"}}
`, id)
}
func token(n int, model, at string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{"model":%q,"total_token_usage":{"input_tokens":%d,"cached_input_tokens":%d,"output_tokens":%d,"total_tokens":%d}}}}
`, at, model, n*100, n*20, n*10, n*110)
}
func writeLog(t testing.TB, home, id, data string, compressed bool) string {
	t.Helper()
	path := filepath.Join(home, "sessions", "rollout-"+id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	b := []byte(data)
	if compressed {
		path += ".zst"
		enc, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
		if err != nil {
			t.Fatal(err)
		}
		b = enc.EncodeAll(b, nil)
		enc.Close()
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func refresh(t testing.TB, a *Engine) {
	t.Helper()
	if err := a.Refresh(false); err != nil {
		t.Fatal(err)
	}
}
func selection(t *testing.T, a *Engine, raw string) *view {
	t.Helper()
	q, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	v, err := a.query(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

const firstAt = "2026-07-10T15:59:00Z"
const nextAt = "2026-07-10T16:01:00Z"

func TestPersistAppendTailTruncateAndFilter(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	first := logHeader("main") + token(1, "gpt-5", firstAt)
	path := writeLog(t, home, "main", first, false)
	writeLog(t, home, "other", logHeader("other")+token(2, "gpt-5", firstAt), true)
	a := testEngine(t, root, home)
	refresh(t, a)
	all := selection(t, a, "period=all")
	if all.summary.Usage.Total != 330 || len(all.sessions) != 2 {
		t.Fatal(all.summary)
	}
	v := a.State().Revision
	refresh(t, a)
	if a.State().Revision != v {
		t.Fatal("unchanged revisions must be stable")
	}
	a = testEngine(t, root, home)
	refresh(t, a)
	add := func(s string) {
		f, e := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.WriteString(s); e != nil {
			t.Fatal(e)
		}
		f.Close()
		refresh(t, a)
	}
	step := token(3, "gpt-5.4", nextAt)
	add(step[:20])
	if n := selection(t, a, "period=all").summary.Usage.Total; n != 330 {
		t.Fatal(n)
	}
	add(step[20:])
	if n := selection(t, a, "period=all").summary.Usage.Total; n != 550 {
		t.Fatal(n)
	}
	day := selection(t, a, "period=custom&start=2026-07-11&end=2026-07-11&model=gpt-5.4")
	if day.summary.Usage.Total != 220 || day.summary.Count != 1 {
		t.Fatal(day.summary)
	}
	d, e := day.detail(day.sessions[0].session.UID)
	if e != nil || len(d.Events) != 1 || d.Events[0].Total.Total != 220 {
		t.Fatal(d, e)
	}
	if n := selection(t, a, "period=custom&start=2026-07-11&timezone=UTC").summary.Count; n != 0 {
		t.Fatal(n)
	}
	add(token(4, "gpt-5.4", "2026-07-10T16:03:00Z"))
	if n := selection(t, a, "period=all").summary.Usage.Total; n != 660 {
		t.Fatal(n)
	}
	writeLog(t, home, "main", first, false)
	refresh(t, a)
	if n := selection(t, a, "period=all").summary.Usage.Total; n != 330 {
		t.Fatal(n)
	}
	if day.summary.Usage.Total != 220 || all.summary.Usage.Total != 330 {
		t.Fatal("changed a published view")
	}
}

func TestSnapshotRoundtrip(t *testing.T) {
	home := t.TempDir()
	a := testEngine(t, t.TempDir(), home)
	writeLog(t, home, "main", logHeader("main")+token(1, "gpt-5", firstAt), false)
	refresh(t, a)
	var raw, zipped, redacted bytes.Buffer
	for _, s := range []struct {
		dst         *bytes.Buffer
		zip, redact bool
	}{{&raw, false, false}, {&zipped, true, false}, {&redacted, false, true}} {
		if e := a.Export(s.dst, s.zip, s.redact); e != nil {
			t.Fatal(e)
		}
	}
	if strings.Contains(redacted.String(), "private") || strings.Contains(redacted.String(), home) {
		t.Fatal("private text in redaction")
	}
	b := testEngine(t, t.TempDir(), t.TempDir())
	if err := b.Mutate("import", Mutation{}, bytes.NewReader(raw.Bytes())); err == nil {
		t.Fatal("missing explicit same-device confirmation")
	}
	b.Device.Code = "test-second"
	if err := b.Mutate("import", Mutation{Label: "Original"}, &zipped); err != nil {
		t.Fatal(err)
	}
	refresh(t, b)
	if n := selection(t, b, "period=all").summary.Usage.Total; n != 110 {
		t.Fatal(n)
	}
	old := b.current.Load().records[0].d
	writeLog(t, b.Preferences().Homes[0], "new", logHeader("new")+token(2, "gpt-5", firstAt), false)
	refresh(t, b)
	if b.current.Load().records[1].d != old {
		t.Fatal("unmodified snapshot reparsed")
	}
	data := strings.ReplaceAll(raw.String(), `"title":`, `"unknown_field":17,"title":`)
	data = strings.ReplaceAll(data, oldID(a), "changed-uid")
	if err := b.Mutate("import", Mutation{}, strings.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	refresh(t, b)
	if n := selection(t, b, "period=all").summary.Usage.Total; n != 330 {
		t.Fatal("duplicate", n)
	}
	path := filepath.Join(b.Root, "remotes", a.Device.Code+".json")
	before, e := os.ReadFile(path)
	if e != nil || !bytes.Contains(before, []byte("unknown_field")) || !bytes.Contains(before, []byte("Original")) {
		t.Fatal(e, "lost snapshot metadata")
	}
	if err := b.Mutate("import", Mutation{}, strings.NewReader(data+"garbage")); err == nil {
		t.Fatal("accepted trailing input")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("failed import changed archive")
	}
	if b.Mutate("delete", Mutation{Code: a.Device.Code}, nil) == nil {
		t.Fatal("deleted without confirmation")
	}
	if e := b.Mutate("delete", Mutation{Code: a.Device.Code, Confirm: true}, nil); e != nil {
		t.Fatal(e)
	}
}
func oldID(a *Engine) string { return a.current.Load().local[0].UID }

func TestHTTPRevisionAndIsolation(t *testing.T) {
	const addr = "127.0.0.1:3456"
	home := t.TempDir()
	a := testEngine(t, t.TempDir(), home)
	for _, id := range []string{"a", "b"} {
		writeLog(t, home, id, logHeader(id)+token(1, "gpt-5", firstAt), false)
	}
	refresh(t, a)
	h := a.Handler(addr, "test", http.NotFoundHandler())
	run := func(path, method, origin, token string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+addr+path, strings.NewReader("{}"))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Codex-Write-Token", token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	run("/api/security/token", "GET", "http://example.invalid", "", 403)
	run("/api/refresh", "POST", "", "", 403)
	var auth struct{ Token string }
	if e := json.Unmarshal(run("/api/security/token", "GET", "", "", 200), &auth); e != nil {
		t.Fatal(e)
	}
	run("/api/refresh", "POST", "http://"+addr, auth.Token, 200)
	path := "/api/v2/sessions?period=all&limit=1"
	var res Listing[Session]
	if e := json.Unmarshal(run(path, "GET", "", "", 200), &res); e != nil {
		t.Fatal(e)
	}
	p := res.Page
	if p.Next == "" || len(p.Items) != 1 || p.Total != 2 || p.Summary.Usage.Total != 220 {
		t.Fatal(p)
	}
	run(path+"&if_query_token="+p.Token, "GET", "", "", 204)
	run(path+"&revision="+p.Revision+"&cursor="+p.Next, "GET", "", "", 200)
	run(path+"&revision="+p.Revision+"&model=gpt-5.4", "GET", "", "", 409)
	run(path+"&revision=missing", "GET", "", "", 409)
	run("/api/v2/projects?period=all&limit=1&cursor="+p.Next, "GET", "", "", 409)
	run("/api/v2/session?snapshot_token="+p.Revision+"&id="+p.Items[0].UID, "GET", "", "", 200)
}

func TestRaceRefresh(t *testing.T) {
	home := t.TempDir()
	a := testEngine(t, t.TempDir(), home)
	writeLog(t, home, "a", logHeader("a")+token(1, "gpt-5", firstAt), false)
	refresh(t, a)
	var group sync.WaitGroup
	for i := range 6 {
		group.Go(func() {
			for j := range 20 {
				v, err := a.query(context.Background(), url.Values{"period": {"all"}, "search": {fmt.Sprint(i, j)}})
				if err != nil && !errors.Is(err, ErrStale) {
					t.Error(err)
				}
				if v != nil {
					_ = v.summary.Count
				}
			}
		})
	}
	for range 3 {
		if e := a.Refresh(true); e != nil {
			t.Fatal(e)
		}
	}
	group.Wait()
}
func TestRecentPricing(t *testing.T) {
	p := testEngine(t, t.TempDir(), t.TempDir()).price
	u := Usage{Input: 1000, Output: 100, Total: 1100}
	ts := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC).UnixMicro()
	normal, ok := p.quote("gpt-6.3-astra", "", ts, u)
	if !ok {
		t.Fatal("missing price")
	}
	batch, ok := p.quote("gpt-6.3-astra", "batch", ts, u)
	if !ok || batch.total() != normal.total()/2 {
		t.Fatal(batch)
	}
	if _, ok := p.quote("gpt-6.3-astra", "flex", ts, u); ok {
		t.Fatal("unsupported tier")
	}
	if _, ok := p.quote("unknown", "", ts, u); ok {
		t.Fatal("invented price")
	}
}
