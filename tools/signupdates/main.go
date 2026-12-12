// Offline signing and public verification of the desktop feed. No secret goes to CI.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"aead.dev/minisign"
	"github.com/luyh7/codex-usage-dashboard/internal/model"
	"github.com/luyh7/codex-usage-dashboard/internal/updates"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func read(path string) []byte { data, err := os.ReadFile(path); must(err); return data }
func signer() minisign.PrivateKey {
	home, err := os.UserHomeDir()
	must(err)
	root := filepath.Join(home, ".config", "codex-usage-dashboard-release")
	keyData, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(read(filepath.Join(root, "updater.key")))))
	if err != nil {
		log.Fatal("Invalid signing key encoding")
	}
	password := strings.TrimRight(string(read(filepath.Join(root, "updater.password"))), "\r\n")
	key, err := minisign.DecryptKey(password, keyData)
	must(err)
	var public minisign.PublicKey
	must(public.UnmarshalText([]byte(updates.PublicKey)))
	if !key.Public().(minisign.PublicKey).Equal(public) {
		log.Fatal("Signing key does not match 1.x")
	}
	return key
}

func main() {
	checkKey := flag.Bool("check-key", false, "confirm the local signing key matches the embedded public key")
	verify := flag.Bool("verify", false, "verify an already signed release without using a private key")
	flag.Parse()
	if *checkKey {
		_ = signer()
		fmt.Println("Signing key matches the 1.x update key")
		return
	}
	if flag.NArg() != 1 {
		log.Fatal("usage: go run ./tools/signupdates [-verify] DIRECTORY")
	}
	dir := flag.Arg(0)
	path := func(name string) string { return filepath.Join(dir, name) }
	v := model.DashboardVersion
	var manifest struct {
		Version   string `json:"version"`
		Commit    string `json:"commit"`
		Platforms map[string]struct {
			Desktop struct{ File, SHA256 string }
			Update  struct{ File, SHA256 string }
		}
	}
	must(json.Unmarshal(read(path("manifest.json")), &manifest))
	if manifest.Version != v || len(manifest.Platforms) != 4 {
		log.Fatal("Wrong candidate version or incomplete platform set")
	}
	if sha := os.Getenv("GITHUB_SHA"); sha != "" && sha != manifest.Commit {
		log.Fatal("Candidate does not match release commit")
	}
	feed := updates.Manifest{Version: v, Notes: string(read("docs/releases/v" + v + ".md")), Date: time.Now().UTC().Truncate(time.Second), Platforms: map[string]updates.Asset{}}
	var private minisign.PrivateKey
	if *verify {
		must(json.Unmarshal(read(path("latest.json")), &feed))
		if feed.Version != v || len(feed.Platforms) != 4 || feed.Date.IsZero() {
			log.Fatal("Wrong feed version or incomplete platform set")
		}
	} else {
		private = signer()
	}
	signed := map[string][]byte{}
	for key, file := range updates.Targets(v) {
		platform := map[string]string{"darwin-aarch64": "darwin-arm64", "darwin-x86_64": "darwin-x64", "windows-x86_64": "windows-x64", "linux-x86_64": "linux-x64"}[key]
		entry := manifest.Platforms[platform]
		asset := entry.Desktop
		if strings.HasPrefix(key, "darwin-") {
			asset = entry.Update
		}
		if asset.File != file {
			log.Fatalf("Unexpected file for %s", platform)
		}
		data := read(path(file))
		if len(data) == 0 || fmt.Sprintf("%x", sha256.Sum256(data)) != asset.SHA256 {
			log.Fatalf("Checksum mismatch for %s", file)
		}
		reader := minisign.NewReader(bytes.NewReader(data))
		_, err := io.Copy(io.Discard, reader)
		must(err)
		url := updates.Base + "download/v" + v + "/" + file
		if !*verify {
			comment := fmt.Sprintf("timestamp:%d\tfile:%s\tversion:%s", feed.Date.Unix(), file, v)
			sig := base64.StdEncoding.EncodeToString(reader.SignWithComments(private, comment, "signature from tauri secret key"))
			feed.Platforms[key] = updates.Asset{URL: url, Signature: sig}
			signed[file+".sig"] = []byte(sig + "\n")
		}
		a := feed.Platforms[key]
		if a.URL != url || (*verify && strings.TrimSpace(string(read(path(file+".sig")))) != a.Signature) {
			log.Fatalf("Inconsistent update for %s", file)
		}
		must(updates.Verify(reader, a.Signature, file, v))
		fmt.Println("Verified", file)
	}
	if *verify {
		return
	}
	data, err := json.MarshalIndent(feed, "", "  ")
	must(err)
	signed["latest.json"] = append(data, '\n')
	var sums []string
	for _, line := range strings.Split(string(read(path("SHA256SUMS"))), "\n") {
		_, name, ok := strings.Cut(line, "  ")
		if _, replaced := signed[name]; ok && !replaced {
			sums = append(sums, line)
		}
	}
	for name, data := range signed {
		must(os.WriteFile(path(name), data, 0644))
		sums = append(sums, fmt.Sprintf("%x  %s", sha256.Sum256(data), name))
	}
	sort.Strings(sums)
	must(os.WriteFile(path("SHA256SUMS"), []byte(strings.Join(sums, "\n")+"\n"), 0644))
}
