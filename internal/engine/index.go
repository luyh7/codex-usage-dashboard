// Package engine owns the mutable reader. Queries read immutable publications.
package engine

import (
	"bufio"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	_ "time/tzdata"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

type entry struct {
	d         *Detail
	search    string
	hasDetail bool
}
type publication struct {
	revision  string
	generated string
	records   []entry
	local     []*Detail
	sources   []Source
	remotes   []Remote
	models    []ModelTotal
}

func (s *publication) include(d *Detail, hasDetail bool) {
	s.records = append(s.records, entry{d, strings.ToLower(strings.Join([]string{d.ID, d.Title, d.Project, d.Key, d.Path, d.Env, d.Branch, strings.Join(d.Models, " ")}, " ")), hasDetail})
}

type Status struct {
	Phase    string `json:"phase"`
	Revision uint64 `json:"revision"`
	Error    string `json:"error,omitempty"`
}
type configuration struct {
	Preferences
	sources []LogSource
}

type networkScan struct {
	checked   time.Time
	signature []byte
}

type Engine struct {
	Root         string
	Device       Device
	price        *Pricing
	writer       sync.Mutex
	current      atomic.Pointer[publication]
	status       atomic.Pointer[Status]
	prefs        atomic.Pointer[configuration]
	networkScans map[string]networkScan
	zone         atomic.Pointer[time.Location]
	files        map[string]*logFile
	signature    string
	version      uint64
	cache        viewCache
	localCache   map[*logFile]cachedSession
	metadata     map[string]metadata
	disk         checkpoint
	remoteCache  map[string]*publication
}

func ConfigDir() string {
	if root := os.Getenv("COUSASH_CONFIG_DIR"); root != "" {
		return root
	}
	root, err := os.UserConfigDir()
	if err != nil {
		root, _ = os.UserHomeDir()
	}
	return filepath.Join(root, "cousash")
}
func device(root string) Device {
	hostname, _ := os.Hostname()
	prefix, identity := machineIdentity()
	if identity == "" {
		var seed struct{ Seed string }
		readJSON(filepath.Join(root, "device-seed.json"), &seed)
		identity = cmp.Or(seed.Seed, hostname)
	}
	sum := sha256.Sum256([]byte(prefix + ":" + strings.TrimSpace(identity)))
	return Device{Code: fmt.Sprintf("%s-%x", prefix, sum[:4]), Label: hostname, Host: hostname, Platform: runtime.GOOS}
}
func atomicFile(path string, write func(io.Writer) error) error {
	return replaceFile(path, true, write)
}
func replaceFile(path string, durable bool, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".dashboard-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	b := bufio.NewWriterSize(f, 128<<10)
	if err = write(b); err == nil {
		err = b.Flush()
	}
	if err == nil && durable {
		err = f.Sync()
	}
	if ce := f.Close(); err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func readJSON(path string, data any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(f).Decode(data)
}
func systemZone() string {
	if path, err := filepath.EvalSymlinks("/etc/localtime"); err == nil {
		if _, zone, found := strings.Cut(path, "/zoneinfo/"); found {
			if _, err := time.LoadLocation(zone); err == nil {
				return zone
			}
		}
	}
	return "Local"
}
func defaults() []string {
	if h := os.Getenv("CODEX_HOME"); h != "" {
		return []string{h}
	}
	h, _ := os.UserHomeDir()
	return []string{filepath.Join(h, ".codex")}
}
func New(root string, p *Pricing, homes []string, zone string) (*Engine, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	var cfg Preferences
	if err := readJSON(filepath.Join(root, "preferences.json"), &cfg); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if len(homes) > 0 {
		cfg.Homes = homes
	}
	if len(cfg.Homes) == 0 {
		cfg.Homes = defaults()
	}
	if cfg.Schema > 1 {
		return nil, fmt.Errorf("unsupported settings schema %d", cfg.Schema)
	}
	cfg.Schema = 1
	cfg.Zone = cmp.Or(zone, cfg.Zone, os.Getenv("TZ"), systemZone())
	cfg.Language = cmp.Or(cfg.Language, "zh")
	if _, err := time.LoadLocation(cfg.Zone); err != nil {
		return nil, err
	}
	a := &Engine{Root: root, price: p, Device: device(root)}
	a.prefs.Store(&configuration{cfg, sources(cfg)})
	a.status.Store(&Status{Phase: "loading"})
	return a, nil
}
func (a *Engine) Preferences() Preferences {
	v := a.prefs.Load().Preferences
	v.Homes = slices.Clone(v.Homes)
	v.Poll = maps.Clone(v.Poll)
	for k, p := range v.Poll {
		v.Poll[k] = maps.Clone(p)
	}
	return v
}
func (a *Engine) State() Status { return *a.status.Load() }
func (a *Engine) Save(cfg Preferences) error {
	if cfg.Schema > 1 || cfg.Zone == "" {
		return fmt.Errorf("invalid settings")
	}
	if _, err := time.LoadLocation(cfg.Zone); err != nil {
		return err
	}
	if cfg.Language != "en" && cfg.Language != "zh" {
		return fmt.Errorf("invalid language")
	}
	if len(cfg.Homes) > 32 {
		return fmt.Errorf("too many sources")
	}
	if len(cfg.Poll) > 32 {
		return fmt.Errorf("too many polling intervals")
	}
	for path, policy := range cfg.Poll {
		if !filepath.IsAbs(path) {
			return fmt.Errorf("absolute polling paths required")
		}
		if n, ok := policy["poll_interval_secs"]; ok && (n < 0 || n > MaxNetworkPollSeconds) {
			return fmt.Errorf("invalid polling interval")
		}
	}
	for _, h := range cfg.Homes {
		if !filepath.IsAbs(h) {
			return fmt.Errorf("absolute paths required")
		}
	}
	if len(cfg.Homes) == 0 {
		cfg.Homes = defaults()
	}
	cfg.Schema = 1
	a.writer.Lock()
	defer a.writer.Unlock()
	persist := cfg
	if persist.Zone == "Local" {
		persist.Zone = ""
	}
	if err := atomicFile(filepath.Join(a.Root, "preferences.json"), func(w io.Writer) error { return json.NewEncoder(w).Encode(persist) }); err != nil {
		return err
	}
	a.prefs.Store(&configuration{cfg, sources(cfg)})
	a.signature = ""
	return nil
}
func sources(cfg Preferences) []LogSource {
	used := map[string]bool{}
	var list []LogSource
	for _, raw := range cfg.Homes {
		h := raw
		if strings.HasPrefix(h, "~/") {
			home, _ := os.UserHomeDir()
			h = filepath.Join(home, h[2:])
		}
		path, err := filepath.Abs(h)
		if err != nil || used[path] {
			continue
		}
		used[path] = true
		label := map[string]string{"darwin": "macOS", "windows": "Windows", "linux": "Linux"}[runtime.GOOS]
		if strings.HasPrefix(strings.ToLower(h), `\\wsl`) || os.Getenv("WSL_DISTRO_NAME") != "" {
			label = "WSL"
		}
		name := label
		id := strings.ToLower(label)
		for i := 2; used[id]; i++ {
			id = strings.ToLower(fmt.Sprintf("%s-%d", label, i))
			name = fmt.Sprintf("%s %d", label, i)
		}
		used[id] = true
		source := LogSource{Source: Source{ID: id, Label: name, Home: path}, Path: raw, Network: uncShare(raw) || networkPath(path)}
		if source.Network {
			n, ok := cfg.Poll[path]["poll_interval_secs"]
			if !ok {
				n, ok = cfg.Poll[raw]["poll_interval_secs"]
			}
			if !ok {
				n = DefaultNetworkPollSeconds
			}
			source.PollSeconds = min(MaxNetworkPollSeconds, max(MinNetworkPollSeconds, n))
		}
		list = append(list, source)
	}
	return list
}

// Wake for a network deadline even if it falls between local index checks.
func (a *Engine) nextCheck() time.Duration {
	a.writer.Lock()
	defer a.writer.Unlock()
	wait := 2 * time.Second
	for _, src := range a.prefs.Load().sources {
		if scan, ok := a.networkScans[src.Home]; src.Network && ok {
			wait = min(wait, time.Until(scan.checked.Add(time.Duration(src.PollSeconds)*time.Second)))
		}
	}
	return max(0, wait)
}

func (a *Engine) Run(ctx context.Context) {
	for {
		wait := 2 * time.Second
		if err := a.Refresh(false); err == nil {
			wait = a.nextCheck()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
func (a *Engine) Refresh(force bool) (err error) {
	a.writer.Lock()
	defer a.writer.Unlock()
	defer func() {
		if err != nil {
			a.status.Store(&Status{Phase: "error", Error: err.Error(), Revision: a.version})
		}
	}()
	configured := a.prefs.Load().sources
	src := make([]Source, len(configured))
	for i, source := range configured {
		src[i] = source.Source
	}
	cachePath := filepath.Join(a.Root, "go-index-v2", digest(fmt.Sprint(src))+".gob")
	if a.files == nil || cachePath != a.disk.path {
		a.files = a.disk.restore(cachePath)
		a.networkScans = nil
		a.signature = ""
	}
	next := make(map[string]*logFile, len(a.files))
	hash := sha256.New()
	type item struct {
		path, kind string
		src        Source
		info       fs.FileInfo
	}
	var work []item
	aux := make(map[string]metadata, len(src))
	scans := make(map[string]networkScan)
	now := time.Now()
	for i, s := range src {
		source := configured[i]
		fingerprint := hash
		if source.Network {
			previous, ok := a.networkScans[s.Home]
			if !force && ok && now.Sub(previous.checked) < time.Duration(source.PollSeconds)*time.Second {
				// A local update must retain the network rows without touching
				// the share, even for title and service-tier metadata.
				scans[s.Home] = previous
				hash.Write(previous.signature)
				for path, file := range a.files {
					if file.EnvID == s.ID {
						next[path] = file
					}
				}
				continue
			}
			fingerprint = sha256.New()
		}
		m := metadata{index: stampOf(s.Home, "session_index.jsonl"), db: stampOf(s.Home, "logs_2.sqlite"), wal: stampOf(s.Home, "logs_2.sqlite-wal")}
		aux[s.Home] = m
		fmt.Fprint(fingerprint, s, m.index, m.db, m.wal)
		for _, dir := range []string{"sessions", "archived_sessions"} {
			kind := "active"
			if dir == "archived_sessions" {
				kind = "archived"
			}
			err := filepath.WalkDir(filepath.Join(s.Home, dir), func(path string, d fs.DirEntry, e error) error {
				if os.IsNotExist(e) {
					return nil
				}
				if e != nil {
					return e
				}
				if d.IsDir() || !d.Type().IsRegular() || !strings.HasPrefix(d.Name(), "rollout-") || (!strings.HasSuffix(path, ".jsonl") && !strings.HasSuffix(path, ".jsonl.zst")) {
					return nil
				}
				st, e := d.Info()
				if e != nil {
					return e
				}
				fmt.Fprint(fingerprint, path, st.Size(), st.ModTime().UnixNano())
				prev := a.files[path]
				if !force && prev != nil && prev.EnvID == s.ID && prev.Size == st.Size() && prev.Modified == st.ModTime().UnixNano() {
					next[path] = prev
				} else {
					work = append(work, item{path, kind, s, st})
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		if source.Network {
			scan := networkScan{now, fingerprint.Sum(nil)}
			scans[s.Home] = scan
			hash.Write(scan.signature)
		}
	}
	remoteSig := map[string]string{}
	paths, _ := filepath.Glob(filepath.Join(a.Root, "remotes", "*.json"))
	for _, path := range paths {
		if st, err := os.Stat(path); err == nil {
			key := fmt.Sprint(path, ":", st.Size(), ":", st.ModTime().UnixNano())
			remoteSig[path] = key
			fmt.Fprint(hash, key)
		}
	}
	sig := string(hash.Sum(nil))
	if !force && a.signature == sig && a.current.Load() != nil {
		a.networkScans = scans
		a.status.Store(&Status{Phase: "ready", Revision: a.version})
		return nil
	}
	var lock sync.Mutex
	var failed error
	var workers sync.WaitGroup
	var cursor atomic.Uint64
	for range min(6, runtime.GOMAXPROCS(0), len(work)) {
		workers.Go(func() {
			var parser logParser
			defer parser.close()
			for {
				idx := int(cursor.Add(1) - 1)
				if idx >= len(work) {
					return
				}
				w := work[idx]
				prev := a.files[w.path]
				if force || prev != nil && prev.EnvID != w.src.ID {
					prev = nil
				}
				file, err := parser.parse(w.path, w.kind, w.src, w.info, prev)
				lock.Lock()
				if err != nil {
					failed = err
				} else {
					next[w.path] = file
				}
				lock.Unlock()
			}
		})
	}
	workers.Wait()
	if failed != nil {
		return failed
	}
	pub := &publication{generated: time.Now().UTC().Format(time.RFC3339Nano), sources: src, local: make([]*Detail, 0, len(next)), records: make([]entry, 0, len(next))}
	keep := make(map[*logFile]cachedSession, len(next))
	for _, s := range src {
		var group []*logFile
		for _, f := range next {
			if f.EnvID == s.ID {
				group = append(group, f)
			}
		}
		if len(group) == 0 {
			continue
		}
		m, scanned := aux[s.Home]
		if scanned {
			m.read(s.Home, a.metadata[s.Home], force)
		} else {
			m = a.metadata[s.Home]
		}
		aux[s.Home] = m
		if err := a.addLocal(pub, m, group, keep); err != nil {
			return err
		}
	}
	a.metadata = aux
	a.localCache = keep
	// A local append must not decode every imported snapshot again.
	remotes := make(map[string]*publication, len(paths))
	for _, path := range paths {
		key := remoteSig[path]
		group := a.remoteCache[key]
		if force || group == nil {
			group = &publication{}
			if err = a.loadRemote(group, path); err != nil {
				return err
			}
		}
		remotes[key] = group
		pub.sources = append(pub.sources, group.sources...)
		pub.remotes = append(pub.remotes, group.remotes...)
		pub.records = append(pub.records, group.records...)
	}
	a.remoteCache = remotes
	models := map[string]int{}
	for _, rec := range pub.records {
		list := rec.d.Models
		if len(list) == 0 {
			list = []string{rec.d.Model}
		}
		for _, m := range list {
			if m != "" {
				models[m]++
			}
		}
	}
	for _, m := range slices.Sorted(maps.Keys(models)) {
		pub.models = append(pub.models, ModelTotal{Model: m, Count: models[m]})
	}
	a.version++
	pub.revision = digest(sig + pub.generated)
	a.cache.mu.Lock()
	previous := a.current.Swap(pub)
	// Keep the preceding snapshot for requests already in flight.
	a.cache.items = slices.DeleteFunc(a.cache.items, func(v *view) bool { return v.pub != previous })
	a.cache.mu.Unlock()
	a.status.Store(&Status{Phase: "ready", Revision: a.version})
	if len(work) > 0 || len(next) != len(a.files) {
		// The cache can always be reconstructed from source logs.
		if err := a.disk.save(a.files, next, pub.revision, force); err != nil {
			log.Printf("could not persist rebuildable index: %v", err)
		}
	}
	a.networkScans = scans
	a.signature = sig
	a.files = next
	return nil
}
func readTitles(home string) map[string]string {
	titles := map[string]string{}
	f, e := os.Open(filepath.Join(home, "session_index.jsonl"))
	if e != nil {
		return nil
	}
	defer f.Close()
	r := bufio.NewScanner(f)
	for r.Scan() {
		var v struct {
			ID   string
			Name string `json:"thread_name"`
		}
		if json.Unmarshal(r.Bytes(), &v) == nil && v.Name != "" {
			titles[v.ID] = clean(v.Name, 260)
		}
	}
	if r.Err() != nil {
		return nil
	}
	return titles
}
