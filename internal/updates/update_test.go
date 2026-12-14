package updates

import (
	"aead.dev/minisign"
	"bytes"
	"encoding/base64"
	"io"
	"testing"
)

func TestFeed(t *testing.T) {
	key := "darwin-aarch64"
	m := Manifest{Version: "2.10.0", Notes: "Release notes", Platforms: map[string]Asset{key: {URL: Base + "download/v2.10.0/" + Targets("2.10.0")[key], Signature: "test"}}}
	for _, v := range []string{"1.1.5", "2.9.10"} {
		if r, err := m.newer(v, key); err != nil || r == nil || r.Notes != m.Notes {
			t.Fatal(v, r, err)
		}
	}
	for _, v := range []string{"2.10.0", "3.0.0"} {
		if r, err := m.newer(v, key); err != nil || r != nil {
			t.Fatal(v, r, err)
		}
	}
	if _, err := m.newer("2.0.0", "windows-x86_64"); err == nil {
		t.Fatal("missing target")
	}
	m.Platforms[key] = Asset{URL: "https://example.org/installer", Signature: "test"}
	if _, err := m.newer("2.0.0", key); err == nil {
		t.Fatal("untrusted installer")
	}
	for _, v := range []string{"2.0", "2.0.0-dev", "1.2.3/../4", "2.01.0", "9.9.99999999999"} {
		if _, err := version(v); err == nil {
			t.Fatal(v)
		}
	}
}

func TestSignedIdentity(t *testing.T) {
	public, private, err := minisign.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	read := func(s string) *minisign.Reader {
		r := minisign.NewReader(bytes.NewBufferString(s))
		if _, err := io.Copy(io.Discard, r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	sig := base64.StdEncoding.EncodeToString(read("bundle").SignWithComments(private, "timestamp:1\tfile:update.exe\tversion:2.0.0", "signature from tauri secret key"))
	if err := verify(read("bundle"), public, sig, "update.exe", "2.0.0"); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][3]string{{"changed", "update.exe", "2.0.0"}, {"bundle", "other", "2.0.0"}, {"bundle", "update.exe", "2.1.0"}} {
		if verify(read(c[0]), public, sig, c[1], c[2]) == nil {
			t.Fatal("accepted", c)
		}
	}
	if Verify(read("bundle"), sig, "update.exe", "2.0.0") == nil {
		t.Fatal("wrong key accepted")
	}
}
