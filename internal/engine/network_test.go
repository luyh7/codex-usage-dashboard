package engine

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"runtime"
	"testing"
	"time"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestNetworkPaths(t *testing.T) {
	for path, want := range map[string]bool{`\\server\share`: true, "//server/share/path": true, `\\?\unc\host\share`: true, `\\.\device`: false, `\\?\C:\local`: false, "//host": false, "/local": false} {
		if uncShare(path) != want {
			t.Errorf("UNC %q", path)
		}
	}
	if !networkFilesystem("nfs4") || !networkFilesystem("fuse.sshfs") || networkFilesystem("ext4") {
		t.Fatal("network filesystem classification")
	}
}

func TestNetworkPolling(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("double-slash alias for a local fixture is Unix only")
	}
	root, local, share, other := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	a := testEngine(t, root, local)
	// On Unix //host/share is a convenient local alias for /host/share.
	cfg := a.Preferences()
	cfg.Homes = []string{local, "/" + share, "/" + other}
	cfg.Poll = map[string]map[string]int{other: {"poll_interval_secs": 5}, local: {"poll_interval_secs": 60}}
	if err := a.Save(cfg); err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		w := httptest.NewRecorder()
		a.read(w, httptest.NewRequest("GET", "/api/sources", nil), "")
		var result struct{ Sources []LogSource }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		s := result.Sources
		if len(s) != 3 || s[0].Network || s[0].PollSeconds != 0 || !s[1].Network || s[1].PollSeconds != want || s[2].PollSeconds != 10 {
			t.Fatal(s)
		}
	}
	check(30)
	update := func(n int) error {
		data, _ := json.Marshal(map[string]any{"source_polling": map[string]any{share: map[string]int{"poll_interval_secs": n}}})
		return a.write(httptest.NewRequest("POST", "/api/settings", bytes.NewReader(data)))
	}
	if err := update(86401); err == nil {
		t.Fatal("accepted more than a day")
	}
	if err := update(45); err != nil {
		t.Fatal(err)
	}
	check(45)
	price := a.price
	a, err := New(root, price, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	check(45)
	path := writeLog(t, share, "one", logHeader("one")+token(1, "gpt-5", firstAt), false)
	refresh(t, a)
	before := a.current.Load()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	refresh(t, a)
	if a.current.Load() != before {
		t.Fatal("premature network scan")
	}
	writeLog(t, local, "two", logHeader("two")+token(1, "gpt-5", firstAt), false)
	refresh(t, a)
	if len(a.current.Load().local) != 2 {
		t.Fatal("local update lost cached network rows")
	}
	// Advance only one share. An unchanged scan must reset its deadline too.
	scan := a.networkScans[share]
	scan.checked = scan.checked.Add(-46 * time.Second)
	a.networkScans[share] = scan
	if a.nextCheck() != 0 {
		t.Fatal("network deadline missed")
	}
	refresh(t, a)
	if len(a.current.Load().local) != 1 {
		t.Fatal("network deletion missed")
	}
	before = a.current.Load()
	scan = a.networkScans[share]
	scan.checked = scan.checked.Add(-46 * time.Second)
	a.networkScans[share] = scan
	refresh(t, a)
	if a.current.Load() != before || a.nextCheck() <= 0 {
		t.Fatal("unchanged network scan published or not rescheduled")
	}
	writeLog(t, other, "three", logHeader("three")+token(1, "gpt-5", firstAt), false)
	if err := a.Refresh(true); err != nil || len(a.current.Load().local) != 2 {
		t.Fatal("manual refresh must bypass interval", err)
	}
}
