package engine

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

type object = map[string]any

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if value != nil {
		_ = json.NewEncoder(w).Encode(value)
	}
}
func fail(w http.ResponseWriter, err error) {
	code, status := "bad_request", 400
	if errors.Is(err, ErrStale) {
		code, status = "snapshot_stale", 409
	} else if errors.Is(err, ErrLoading) {
		code, status = "index_loading", 503
	} else if err.Error() == "session_filtered_out" || err.Error() == "details_missing" {
		code, status = err.Error(), 404
	}
	respond(w, status, object{"error": err.Error(), "code": code})
}
func pageOf[T any](v *view, q url.Values, group string, n int, get func(int) T) (Page[T], error) {
	p := Page[T]{Revision: v.rev, Total: n, Summary: v.summary}
	limit, e := strconv.Atoi(cmp.Or(q.Get("limit"), "100"))
	if e != nil || limit < 1 || limit > 100 {
		return p, errors.New("invalid limit")
	}
	bound := digest(fmt.Sprint(v.rev, ":", group, ":", limit))
	offset := cmp.Or(q.Get("offset"), "0")
	if c := q.Get("cursor"); c != "" {
		key, raw, ok := strings.Cut(c, ".")
		if !ok || key != bound {
			return p, ErrStale
		}
		offset = raw
	}
	start, e := strconv.Atoi(offset)
	if e != nil || start < 0 {
		return p, errors.New("invalid offset")
	}
	if start >= n {
		start = max(n-1, 0) / limit * limit
	}
	p.Offset = start
	p.Limit = limit
	p.Token = digest(bound + strconv.Itoa(start))
	if (group == "projects" || group == "sessions") && p.Token == q.Get("if_query_token") {
		return p, nil
	}
	if start > 0 {
		p.Previous = bound + "." + strconv.Itoa(max(0, start-limit))
	}
	end := min(n, start+limit)
	if end < n {
		p.Next = bound + "." + strconv.Itoa(end)
	}
	p.Items = make([]T, end-start)
	for i := range p.Items {
		p.Items[i] = get(start + i)
	}
	return p, nil
}
func listing[T any](w http.ResponseWriter, v *view, q url.Values, code string, p Page[T], err error) {
	if err != nil {
		fail(w, err)
		return
	}
	if p.Token == q.Get("if_query_token") {
		w.WriteHeader(204)
		return
	}
	result := Listing[T]{Page: p, Period: v.f.period, Created: v.pub.generated, Sources: v.pub.sources, Device: code, Remotes: v.pub.remotes, Facets: Summary{Models: v.modelOptions}}
	respond(w, 200, result)
}
func (a *Engine) read(w http.ResponseWriter, r *http.Request, build string) {
	path, q := r.URL.Path, r.URL.Query()
	switch path {
	case "/api/health":
		cfg := a.Preferences()
		respond(w, 200, object{"ok": true, "app": "codex-usage-dashboard", "implementation": "go", "ui": "mygo", "build_id": build, "source_sha256": build, "version": Version, "pid": os.Getpid(), "protocol_version": 1, "index": a.State(), "timezone": cfg.Zone, "codex_homes": cfg.Homes, "device_short_code": a.Device.Code})
		return
	case "/api/preferences", "/api/settings":
		respond(w, 200, a.Preferences())
		return
	case "/api/sources":
		counts := make(map[string]int)
		if pub := a.current.Load(); pub != nil {
			for _, d := range pub.local {
				counts[d.EnvID]++
			}
		}
		respond(w, 200, object{"sources": sources(a.Preferences()), "device": a.Device, "counts": counts})
		return
	case "/api/remotes":
		if pub := a.current.Load(); pub != nil {
			respond(w, 200, object{"remotes": pub.remotes})
			return
		}
		fail(w, ErrLoading)
		return
	case "/api/export/filename", "/api/export.json", "/api/export.json.gz":
		mode := q.Get("mode")
		if mode != "" && mode != "full" && mode != "redacted" {
			http.Error(w, "invalid export mode", http.StatusBadRequest)
			return
		}
		redacted := mode == "redacted"
		name := a.Device.ExportFilename(redacted)
		if path == "/api/export/filename" {
			respond(w, 200, object{"filename": name})
			return
		}
		if a.current.Load() == nil {
			fail(w, ErrLoading)
			return
		}
		zipped := strings.HasSuffix(path, "gz")
		ext := ".json"
		w.Header().Set("Content-Type", "application/json")
		if zipped {
			ext += ".gz"
			w.Header().Set("Content-Type", "application/gzip")
		}
		if !zipped {
			name = strings.TrimSuffix(name, ".gz")
		}
		disposition := fmt.Sprintf("attachment; filename=%q", name)
		if encoded := url.PathEscape(name); encoded != name {
			disposition = fmt.Sprintf("attachment; filename=\"cud-%s%s\"; filename*=UTF-8''%s", a.Device.Code, ext, encoded)
		}
		w.Header().Set("Content-Disposition", disposition)
		if err := a.Export(w, zipped, redacted); err != nil {
			panic(http.ErrAbortHandler)
		}
		return
	case "/api/revisions":
		flush, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "stream unavailable", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var last Status
		var beat int
		for {
			now := a.State()
			if now != last {
				b, _ := json.Marshal(now)
				fmt.Fprintf(w, "event: revision\ndata: %s\n\n", b)
				last = now
				flush.Flush()
			} else if beat%15 == 0 {
				fmt.Fprint(w, ": ping\n\n")
				flush.Flush()
			}
			beat++
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
			}
		}
	case "/api/daily-usage":
		q.Set("period", "all")
	case "/api/v2/projects", "/api/v2/sessions", "/api/summary":
	case "/api/v2/project-tasks", "/api/v2/session", "/api/v2/chart", "/api/v2/events":
		if q.Get("revision") == "" && q.Get("snapshot_token") == "" {
			fail(w, errors.New("revision required"))
			return
		}
	default:
		http.NotFound(w, r)
		return
	}
	v, err := a.query(r.Context(), q)
	if err != nil {
		fail(w, err)
		return
	}
	switch path {
	case "/api/v2/projects":
		p, e := pageOf(v, q, "projects", len(v.projects), func(i int) *Project { return &v.projects[i].Project })
		listing(w, v, q, a.Device.Code, p, e)
	case "/api/v2/sessions":
		p, e := pageOf(v, q, "sessions", len(v.sessions), func(i int) *Session { return v.sessions[i].session })
		listing(w, v, q, a.Device.Code, p, e)
	case "/api/v2/project-tasks":
		key := q.Get("project")
		project := v.byProject[key]
		if project == nil {
			fail(w, ErrStale)
			return
		}
		groups := v.tasks(project)
		p, e := pageOf(v, q, "tasks:"+key, len(groups), func(i int) *Group { return &groups[i].row })
		if e != nil {
			fail(w, e)
			return
		}
		p.Summary = Summary{Totals: project.Totals}
		respond(w, 200, p)
	case "/api/daily-usage":
		respond(w, 200, object{"daily_usage": v.days, "generated_at": v.pub.generated})
	case "/api/summary":
		respond(w, 200, v.summary)
	default:
		id := q.Get("id")
		if path == "/api/v2/session" && q.Get("timeline") == "info" {
			data, err := v.information(id)
			if err != nil {
				fail(w, err)
				return
			}
			respond(w, 200, data)
			return
		}
		if path == "/api/v2/session" && q.Get("timeline") == "compact" {
			d, err := v.inspection(id)
			if err != nil {
				fail(w, err)
				return
			}
			respond(w, 200, d)
			return
		}
		d, e := v.detail(id)
		if e != nil {
			fail(w, e)
			return
		}
		switch path {
		case "/api/v2/session":
			if q.Get("timeline") != "true" {
				d.Events = nil
			}
			respond(w, 200, struct {
				*Detail
				Revision string `json:"revision"`
			}{d, v.rev})
		case "/api/v2/events":
			p, e := pageOf(v, q, "events:"+id, len(d.Events), func(i int) Event { return d.Events[len(d.Events)-1-i] })
			if e != nil {
				fail(w, e)
				return
			}
			respond(w, 200, object{"id": id, "revision": v.rev, "events": p.Items, "total": p.Total, "offset": p.Offset, "limit": p.Limit, "next_cursor": p.Next, "previous_cursor": p.Previous})
		case "/api/v2/chart":
			respond(w, 200, object{"id": id, "revision": v.rev, "timeline": d.Events})
		}
	}
}
func (a *Engine) write(r *http.Request) error {
	switch r.URL.Path {
	case "/api/settings", "/api/preferences", "/api/sources":
		cfg := a.Preferences()
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			return err
		}
		if err := a.Save(cfg); err != nil {
			return err
		}
	case "/api/refresh":
		return a.Refresh(true)
	case "/api/remotes/import", "/api/remotes/import-file", "/api/remotes/delete", "/api/remotes/rename":
		var m Mutation
		var raw io.Reader
		op := strings.TrimPrefix(r.URL.Path, "/api/remotes/")
		if op == "import-file" {
			op = "import"
			m.Label = r.URL.Query().Get("label")
			m.Allow = r.URL.Query().Get("allow_current_device") == "true"
			raw = r.Body
		} else {
			var data struct {
				Mutation
				Snapshot json.RawMessage `json:"snapshot"`
			}
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
				return err
			}
			m = data.Mutation
			raw = bytes.NewReader(data.Snapshot)
		}
		if err := a.Mutate(op, m, raw); err != nil {
			return err
		}
	default:
		return errors.New("unsupported action")
	}
	return a.Refresh(false)
}

const Version = DashboardVersion

func (a *Engine) Handler(addr, build string, assets http.Handler) http.Handler {
	var secret [32]byte
	rand.Read(secret[:])
	token := hex.EncodeToString(secret[:])
	_, port, _ := net.SplitHostPort(addr)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		origin, site := r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site")
		if (r.Host != addr && r.Host != "localhost:"+port) || len(r.Header.Values("Origin")) > 1 || origin != "" && origin != "http://"+r.Host || site != "" && site != "same-origin" && site != "none" {
			http.Error(w, "untrusted request", 403)
			return
		}
		if r.Method == "GET" || r.Method == "HEAD" {
			if r.URL.Path == "/api/security/token" {
				respond(w, 200, object{"token": token})
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/") {
				a.read(w, r, build)
				return
			}
			assets.ServeHTTP(w, r)
			return
		}
		if r.Method != "POST" || r.Header.Get("X-Codex-Write-Token") != token {
			http.Error(w, "forbidden", 403)
			return
		}
		content, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
		maxSize := int64(1 << 20)
		if strings.HasPrefix(r.URL.Path, "/api/remotes/import") {
			maxSize = 512 << 20
		}
		if content != "application/json" && !(r.URL.Path == "/api/remotes/import-file" && content == "application/octet-stream") {
			http.Error(w, "invalid content type", 415)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxSize)
		if err := a.write(r); err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, object{"ok": true})
	})
}
