package engine

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestV1SharingIdentities(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	path := filepath.Join(root, "export-redaction.key")
	key := make([]byte, 32)
	if err := os.WriteFile(path, key, 0600); err != nil {
		t.Fatal(err)
	}
	a := testEngine(t, root, home)
	a.Device.Code = "test-device"
	writeLog(t, home, "private-thread", logHeader("private-thread")+token(1, "gpt-5", firstAt), false)
	refresh(t, a)
	receiver := testEngine(t, t.TempDir(), t.TempDir())
	for i := 0; i < 2; i++ {
		var buf bytes.Buffer
		if err := a.Export(&buf, false, true); err != nil {
			t.Fatal(err)
		}
		var doc document
		if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if !doc.Redacted || doc.Device.Code != "shared-68ee385075f54d626bb488d2465cdec4" || len(doc.Snapshot.Sessions) != 1 {
			t.Fatalf("unexpected shared snapshot: %v", doc.Device)
		}
		s := doc.Snapshot.Sessions[0]
		if s.ID != s.Root || doc.Snapshot.Details[s.UID] == nil || bytes.Contains(buf.Bytes(), []byte(a.Device.Code)) || bytes.Contains(buf.Bytes(), []byte("private")) {
			t.Fatal("inconsistent redaction")
		}
		if err := receiver.Mutate("import", Mutation{}, &buf); err != nil {
			t.Fatal(err)
		}
		refresh(t, receiver)
		if got := selection(t, receiver, "period=all").summary; got.Count != 1 || got.Usage.Total != 110 {
			t.Fatalf("wrong usage after import %d: %+v", i, got)
		}
	}
	if err := os.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := a.Export(&buf, false, true); err == nil || buf.Len() != 0 {
		t.Fatal("exported with a damaged key")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "damaged" {
		t.Fatal("overwrote existing key")
	}
}
