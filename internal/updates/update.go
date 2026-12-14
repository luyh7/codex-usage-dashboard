// Package updates reads the same signed release feed as the 1.1 desktop client.
package updates

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"aead.dev/minisign"
	"github.com/luyh7/codex-usage-dashboard/internal/model"
)

const (
	Base       = "https://github.com/luyh7/codex-usage-dashboard/releases/"
	Feed       = Base + "latest/download/latest.json"
	PublicKey  = "RWSrpoXxTd3NHuSQnXLwWPuiYE/X5ntkGmsUVFHJtFmtCBZiU5O9TAw1"
	maxPackage = 128 << 20
)

type Asset struct {
	URL       string `json:"url"`
	Signature string `json:"signature"`
}
type Manifest struct {
	Version   string           `json:"version"`
	Notes     string           `json:"notes"`
	Date      time.Time        `json:"pub_date"`
	Platforms map[string]Asset `json:"platforms"`
}
type Release struct {
	Version string
	Notes   string
	asset   Asset
	file    string
}

// Keys are Tauri target names. Keep them stable across both clients.
func Targets(version string) map[string]string {
	prefix := "cousash-" + version + "-"
	return map[string]string{
		"windows-x86_64": prefix + "windows-x64-setup.exe",
		"darwin-aarch64": prefix + "macos-arm64.app.tar.gz",
		"darwin-x86_64":  prefix + "macos-x64.app.tar.gz",
		"linux-x86_64":   prefix + "linux-x64.deb",
	}
}

func target() string {
	return runtime.GOOS + "-" + map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
}
func version(s string) ([]uint64, error) {
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return nil, errors.New("invalid release version")
	}
	var nums []uint64
	for _, p := range parts {
		n, err := strconv.ParseUint(p, 10, 32)
		if err != nil || strconv.FormatUint(n, 10) != p {
			return nil, errors.New("invalid release number")
		}
		nums = append(nums, n)
	}
	return nums, nil
}

func (m Manifest) newer(current, platform string) (*Release, error) {
	a, err := version(m.Version)
	if err != nil {
		return nil, err
	}
	b, err := version(current)
	if err != nil {
		return nil, err
	}
	if slices.Compare(a, b) <= 0 {
		return nil, nil
	}
	file := Targets(m.Version)[platform]
	item := m.Platforms[platform]
	if file == "" || item.URL != Base+"download/v"+m.Version+"/"+file || item.Signature == "" {
		return nil, errors.New("missing or invalid platform update")
	}
	return &Release{Version: m.Version, Notes: m.Notes, asset: item, file: file}, nil
}

var client = &http.Client{
	Timeout: 5 * time.Minute,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		host := req.URL.Hostname()
		if len(via) > 8 || req.URL.Scheme != "https" || (host != "github.com" && !strings.HasSuffix(host, ".githubusercontent.com")) {
			return errors.New("unexpected update redirect")
		}
		return nil
	},
}

func get(ctx context.Context, url string, limit int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 || res.ContentLength > limit {
		res.Body.Close()
		return nil, fmt.Errorf("unexpected update response (%d)", res.StatusCode)
	}
	return res, nil
}

func Check(ctx context.Context) (*Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	const max = 1 << 20
	res, err := get(ctx, Feed, max)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil {
		return nil, err
	}
	var m Manifest
	if len(data) > max || json.Unmarshal(data, &m) != nil {
		return nil, errors.New("invalid release manifest")
	}
	return m.newer(model.DashboardVersion, target())
}

// Verify the prehashed signature and its authenticated filename and version.
// A valid signature from another platform or an older build cannot be reused.
func Verify(reader *minisign.Reader, signature, file, v string) error {
	var key minisign.PublicKey
	if err := key.UnmarshalText([]byte(PublicKey)); err != nil {
		return err
	}
	return verify(reader, key, signature, file, v)
}
func verify(reader *minisign.Reader, key minisign.PublicKey, signature, file, v string) error {
	sig, err := base64.StdEncoding.DecodeString(signature)
	var packet minisign.Signature
	if err != nil || packet.UnmarshalText(sig) != nil || packet.Algorithm != minisign.HashEdDSA || !reader.Verify(key, sig) {
		return errors.New("invalid update signature")
	}
	fields := strings.Split(packet.TrustedComment, "\t")
	if len(fields) != 3 || fields[1] != "file:"+file || fields[2] != "version:"+v {
		return errors.New("update identity mismatch")
	}
	return nil
}

type progressWriter struct {
	io.Writer
	total, written int64
	report         func(int64, int64)
}

func (w *progressWriter) Write(b []byte) (int, error) {
	n, err := w.Writer.Write(b)
	w.written += int64(n)
	if w.report != nil {
		w.report(w.written, w.total)
	}
	return n, err
}

func (r *Release) Install(ctx context.Context, progress func(int64, int64)) error {
	res, err := get(ctx, r.asset.URL, maxPackage)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	dir, err := os.MkdirTemp("", "cud-update-*")
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()
	path := filepath.Join(dir, r.file)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	reader := minisign.NewReader(io.LimitReader(res.Body, maxPackage+1))
	n, err := io.Copy(&progressWriter{Writer: f, total: res.ContentLength, report: progress}, reader)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n == 0 || n > maxPackage || (res.ContentLength >= 0 && n != res.ContentLength) {
		return errors.New("invalid update size")
	}
	if err := Verify(reader, r.asset.Signature, r.file, r.Version); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err = install(ctx, path, r.Version)
	keep = err == nil && runtime.GOOS == "windows"
	return err
}
