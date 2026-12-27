package engine

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestReusedSessionAndCheckpointRecovery(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	var paths []string
	for i := range 8 {
		id := fmt.Sprint(i)
		paths = append(paths, writeLog(t, home, id, logHeader(id)+token(1, "gpt-5", firstAt), false))
	}
	a := testEngine(t, root, home)
	refresh(t, a)
	first := a.current.Load()
	base := a.disk.path
	read := func(path string) []byte {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	put := func(path string, data []byte) {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	original := read(base)
	put(paths[0], append(read(paths[0]), token(2, "gpt-5", nextAt)...))
	refresh(t, a)
	now := a.current.Load()
	if first.local[0].Usage.Total != 110 || now.local[0].Usage.Total != 220 || now.local[2] != first.local[2] {
		t.Fatal("did not preserve the previous publication or reuse an unchanged session")
	}
	patch := base + ".delta"
	if !bytes.Equal(read(base), original) || len(read(patch)) >= len(original) {
		t.Fatal("expected just a small patch")
	}
	restart := func() {
		a = testEngine(t, root, home)
		refresh(t, a)
		if got := selection(t, a, "period=all").summary.Usage.Total; got != 990 {
			t.Fatal(got)
		}
	}
	restart()
	if len(a.disk.changed) != 1 {
		t.Fatal("patch did not survive restart")
	}
	for _, path := range []string{patch, base} {
		b := read(path)
		b[len(b)-5] ^= 1
		put(path, b)
		if _, rows := readRecords(path); rows != nil {
			t.Fatal("corruption not detected")
		}
		restart()
	}
	put(filepath.Join(home, "session_index.jsonl"), []byte(`{"id":"1","thread_name":"new title"}`))
	refresh(t, a)
	if a.current.Load().local[1].Title != "new title" || first.local[1].Title == "new title" {
		t.Fatal("title change not reflected or old session mutated")
	}
	if err := os.Remove(paths[1]); err != nil {
		t.Fatal(err)
	}
	refresh(t, a)
	if _, err := os.Stat(patch); !os.IsNotExist(err) {
		t.Fatal("stale patch after deletion")
	}
	a = testEngine(t, root, home)
	refresh(t, a)
	if got := selection(t, a, "period=all").summary.Usage.Total; got != 880 {
		t.Fatal(got)
	}
}

func TestRemoteIndexFieldOrderAndValidation(t *testing.T) {
	a := testEngine(t, t.TempDir(), t.TempDir())
	path := filepath.Join(t.TempDir(), "doc.json")
	row := `{"uid":"id","session_id":"s","title":"current"}`
	check := func(rows, extra, suffix string, valid bool) {
		data := fmt.Sprintf(`{"snapshot":{"details_by_uid":%s,"sessions":[%s]},"device":{"short_code":"remote"},"version":1,"schema":"%s"}%s`, extra, rows, schema, suffix)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		var pub publication
		err := a.loadRemote(&pub, path)
		if (err == nil) != valid {
			t.Fatalf("%s -> %v", data, err)
		}
		if valid && (len(pub.records) != 1 || !pub.records[0].hasDetail || pub.records[0].d.Title != "current" || pub.records[0].d.Prompt != "ok") {
			t.Fatal("incorrect join")
		}
	}
	check(row, `{"id":{"title":"stale","first_user_prompt":"ok"}}`, "", true)
	check(row, `{"id":{"timeline":[{"last_token_usage":{"total_tokens":-1}}]}}`, "", false)
	check(row+","+row, "{}", "", false)
	check(row, "{}", "{}", false)
	check(row, "null", "", false)
}

func TestParallelLazyGroups(t *testing.T) {
	home := t.TempDir()
	a := testEngine(t, t.TempDir(), home)
	for _, id := range []string{"a", "b", "c"} {
		writeLog(t, home, id, logHeader(id)+token(1, "gpt-5", firstAt), false)
	}
	refresh(t, a)
	v := selection(t, a, "period=all")
	p := v.projects[0]
	if p.groups != nil {
		t.Fatal("eager groups")
	}
	var readers sync.WaitGroup
	for range 24 {
		readers.Go(func() {
			groups := v.tasks(p)
			if len(groups) != 3 {
				t.Errorf("got %d groups", len(groups))
				return
			}
			for _, g := range groups {
				if d, err := v.detail(g.row.Sessions[0].UID); err != nil || d.Usage.Total != 110 {
					t.Error("wrong detail")
				}
			}
		})
	}
	readers.Wait()
}

func TestInspectionMatchesCompleteDetail(t *testing.T) {
	home := t.TempDir()
	a := testEngine(t, t.TempDir(), home)
	writeLog(t, home, "m", logHeader("m")+token(1, "gpt-5", firstAt)+token(4, "gpt-5.4", nextAt)+token(9, "gpt-5", nextAt), false)
	refresh(t, a)
	for _, q := range []string{"period=all", "period=all&model=gpt-5", "period=custom&start=2026-07-11&end=2026-07-11"} {
		v := selection(t, a, q)
		uid := v.sessions[0].session.UID
		d, err := v.detail(uid)
		if err != nil {
			t.Fatal(err)
		}
		x, err := v.inspection(uid)
		if err != nil {
			t.Fatal(err)
		}
		if x.UID != uid || x.Revision != v.rev || x.Usage != d.Usage || len(x.Times) != len(d.Events) || len(x.Totals) != len(d.Events) {
			t.Fatal("wrong selection", q)
		}
		for i, e := range d.Events {
			if x.Times[i] != e.Timestamp || x.EventModels[i] != e.Model || x.Deltas[i] != e.Last.Total || x.Totals[i] != e.Total.Total {
				t.Fatal(q, i)
			}
		}
		if x.Totals[len(x.Totals)-1] != d.Usage.Total {
			t.Fatal(q, x.Totals)
		}
		if _, err := v.inspection("unknown"); err == nil {
			t.Fatal("missing record accepted")
		}
	}
}

func TestTierCacheTracksWALAndDeletion(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Codex #1 %2F 测试")
	a := testEngine(t, t.TempDir(), home)
	writeLog(t, home, "s", logHeader("s")+token(1, "gpt-5", firstAt), false)
	dbPath := filepath.Join(home, "logs_2.sqlite")
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec("PRAGMA journal_mode=WAL")
	exec("CREATE TABLE logs(id INTEGER PRIMARY KEY,thread_id TEXT,ts INT,ts_nanos INT,target TEXT,feedback_log_body TEXT)")
	refresh(t, a)
	previous := a.current.Load().local[0]
	exec(`INSERT INTO logs VALUES(1,'s',1,0,'codex_core::session::handlers','Submission sub=Submission { thread_settings: ThreadSettingsOverrides { service_tier: Some(Some("priority")) }')`)
	refresh(t, a)
	if a.current.Load().local[0].Events[0].Tier != "priority" || previous.Events[0].Tier == "priority" {
		t.Fatal("WAL override was missed or mutated old event")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dbPath); err != nil {
		t.Fatal(err)
	}
	refresh(t, a)
	if a.current.Load().local[0].Events[0].Tier != previous.Events[0].Tier {
		t.Fatal("deleted billing override still used")
	}
}

func TestReuseMergedParentAndChildUntilInputsChange(t *testing.T) {
	home := t.TempDir()
	a := testEngine(t, t.TempDir(), home)
	// A resumed session can have both a compressed and a plain rollout.
	first := logHeader("parent") + token(1, "gpt-5", firstAt)
	writeLog(t, home, "base", first, true)
	tail := writeLog(t, home, "resume", first+token(2, "gpt-5", nextAt), false)
	child := `{"timestamp":"2026-07-11T00:00:00Z","type":"session_meta","payload":{"id":"child","parent_thread_id":"parent"}}
` + token(2, "gpt-5", nextAt) + token(3, "gpt-5", nextAt)
	writeLog(t, home, "child", child, false)
	refresh(t, a)
	initial := a.current.Load().local
	if len(initial) != 2 || initial[0].Usage.Total != 110 || initial[1].Usage.Total != 220 {
		t.Fatal("wrong initial usage after merging and subtracting inherited events")
	}
	writeLog(t, home, "unrelated", logHeader("unrelated"), false)
	refresh(t, a)
	next := a.current.Load().local
	if next[0] != initial[0] || next[1] != initial[1] {
		t.Error("unrelated update rebuilt the parent or child timeline")
	}
	if err := os.Remove(tail); err != nil {
		t.Fatal(err)
	}
	refresh(t, a)
	after := a.current.Load().local
	if after[0].Usage.Total != 330 || after[1].Usage.Total != 110 || initial[0].Usage.Total != 110 || initial[1].Usage.Total != 220 {
		t.Fatal("parent change left stale child usage or mutated the previous publication")
	}
}
