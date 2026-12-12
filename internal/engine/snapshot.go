package engine

import (
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

const schema = "cousash.remote-snapshot"

type document struct {
	Redacted bool   `json:"redacted,omitempty"`
	Schema   string `json:"schema"`
	Version  int    `json:"version"`
	Device   Device `json:"device"`
	Exported string `json:"exported_at"`
	Imported string `json:"imported_at,omitempty"`
	Snapshot struct {
		Generated string             `json:"generated_at"`
		Summary   Summary            `json:"summary"`
		Sessions  []Session          `json:"sessions"`
		Details   map[string]*Detail `json:"details_by_uid"`
		Sources   []Source           `json:"codex_sources"`
		Daily     []Day              `json:"daily_usage"`
	} `json:"snapshot"`
}

var codePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,96}$`)

func (d *document) validate() error {
	if d.Schema != schema || d.Version != 1 || !codePattern.MatchString(d.Device.Code) || d.Snapshot.Sessions == nil || d.Snapshot.Details == nil {
		return errors.New("invalid v1 snapshot")
	}
	ids := map[string]bool{}
	for _, s := range d.Snapshot.Sessions {
		if s.UID == "" || ids[s.UID] || !s.Usage.Valid() {
			return errors.New("invalid session identity or counter")
		}
		ids[s.UID] = true
		if detail := d.Snapshot.Details[s.UID]; detail != nil {
			for _, e := range detail.Events {
				if !e.Total.Valid() || !e.Last.Valid() {
					return errors.New("invalid snapshot counter")
				}
			}
		}
	}
	return nil
}
func (a *Engine) loadRemote(pub *publication, path string) error {
	var index remoteIndex
	if err := index.load(path); err != nil {
		return fmt.Errorf("snapshot %s: %w", filepath.Base(path), err)
	}
	meta := index.device
	label := cmp.Or(meta.Label, meta.Code)
	src := Source{ID: "remote-" + meta.Code, Label: label, Remote: true, Home: "remote:" + meta.Code}
	pub.sources = append(pub.sources, src)
	pub.remotes = append(pub.remotes, Remote{Code: meta.Code, Label: label, Count: len(index.rows), Imported: index.imported, Usage: index.usage})
	pub.records = make([]entry, 0, len(index.rows))
	for _, d := range index.rows {
		extra := index.extra[d.UID]
		present := extra != nil
		if present {
			d.SessionData = *extra
		}
		d.UID = digest(meta.Code + ":" + d.UID)
		d.Env = label
		d.EnvID = src.ID
		d.Home = src.Home
		d.RemoteCode = meta.Code
		d.Remote = true
		d.Key = cmp.Or(d.Key, d.Cwd, d.Project, d.ID)
		d.Root = cmp.Or(d.Root, d.ID)
		if len(d.Events) > 0 {
			var prev Usage
			for i, e := range d.Events {
				if !e.Total.Valid() || !e.Last.Valid() {
					return errors.New("invalid snapshot counter")
				}
				v, reset := delta(e.Total, prev)
				if (i == 0 || reset) && (e.Last != (Usage{})) && e.Total.Sub(e.Last).Add(e.Last) == e.Total && (i == 0 || requestOK(e.Last)) {
					v = e.Last
				}
				prev = e.Total
				d.Events[i].Last = v
			}
			a.price.price(d)
		}
		pub.include(d, present)
	}
	return nil
}
func (a *Engine) Export(w io.Writer, zipped, redact bool) error {
	pub := a.current.Load()
	if pub == nil {
		return errors.New("index not ready")
	}
	doc := document{Schema: schema, Version: 1, Device: a.Device, Exported: time.Now().UTC().Format(time.RFC3339Nano)}
	d := &doc.Snapshot
	d.Generated = pub.generated
	d.Details = map[string]*Detail{}
	d.Sessions = []Session{}
	var key redactionKey
	if redact {
		var err error
		key, err = loadRedactionKey(a.Root)
		if err != nil {
			return err
		}
		doc.Redacted = true
		doc.Device = Device{Code: key.id("shared", a.Device.Code), Label: "Shared statistics"}
		d.Sources = []Source{}
	} else {
		for _, src := range pub.sources {
			if !src.Remote {
				d.Sources = append(d.Sources, src)
			}
		}
	}
	for _, row := range pub.local {
		v := *row
		if redact {
			v = key.share(row)
		}
		d.Summary.Include(&v.Session)
		d.Sessions = append(d.Sessions, v.Session)
		d.Details[v.UID] = &v
	}
	if zipped {
		z := gzip.NewWriter(w)
		if e := json.NewEncoder(z).Encode(doc); e != nil {
			return e
		}
		return z.Close()
	}
	return json.NewEncoder(w).Encode(doc)
}

type Mutation struct {
	Code    string `json:"device_short_code"`
	Label   string `json:"label"`
	Confirm bool   `json:"confirm"`
	Allow   bool   `json:"allow_current_device"`
}

func (a *Engine) Mutate(op string, m Mutation, body io.Reader) error {
	a.writer.Lock()
	defer a.writer.Unlock()
	var doc document
	var incoming []byte
	if op == "import" {
		b := bufio.NewReader(body)
		head, _ := b.Peek(2)
		var r io.Reader = b
		if string(head) == "\x1f\x8b" {
			z, e := gzip.NewReader(b)
			if e != nil {
				return e
			}
			defer z.Close()
			r = z
		}
		const limit = 512 << 20
		var err error
		incoming, err = io.ReadAll(io.LimitReader(r, limit+1))
		if err != nil {
			return err
		}
		if len(incoming) > limit {
			return errors.New("snapshot too large")
		}
		dec := json.NewDecoder(bytes.NewReader(incoming))
		if err := dec.Decode(&doc); err != nil {
			return err
		}
		if dec.Decode(new(any)) != io.EOF {
			return errors.New("trailing data")
		}
		if err := doc.validate(); err != nil {
			return err
		}
		m.Code = doc.Device.Code
		if m.Code == a.Device.Code && !m.Allow {
			return errors.New("current device requires confirmation")
		}
		if m.Label != "" {
			doc.Device.Label = m.Label
		}
		if doc.Device.Label == "" {
			doc.Device.Label = m.Code
		}
		doc.Imported = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if !codePattern.MatchString(m.Code) {
		return errors.New("invalid device")
	}
	dir := filepath.Join(a.Root, "remotes")
	path := filepath.Join(dir, m.Code+".json")
	if op == "delete" {
		if !m.Confirm {
			return errors.New("confirmation required")
		}
		return os.Remove(path)
	}
	if op == "rename" {
		if strings.TrimSpace(m.Label) == "" {
			return errors.New("missing label")
		}
		// Preserve all fields in snapshots from other versions.
		var raw map[string]json.RawMessage
		if err := readJSON(path, &raw); err != nil {
			return err
		}
		var device map[string]any
		if err := json.Unmarshal(raw["device"], &device); err != nil || device == nil {
			return errors.New("invalid device")
		}
		device["label"] = m.Label
		raw["device"], _ = json.Marshal(device)
		return atomicFile(path, func(w io.Writer) error { return json.NewEncoder(w).Encode(raw) })
	}
	if op != "import" {
		return errors.New("unknown operation")
	}
	return a.mergeSnapshot(path, incoming, &doc, m.Label)
}

// Keep the raw session and detail JSON, including fields from other releases.
// A newer record replaces the same logical session even if its UID changed.
func (a *Engine) mergeSnapshot(path string, incoming []byte, doc *document, label string) error {
	type raw = json.RawMessage
	type obj = map[string]raw
	var envelope, snapshot, device obj
	var rows []raw
	details := obj{}
	seen := map[string]bool{}
	var summary Summary
	merge := func(data []byte, d *document, latest bool) error {
		var top, body obj
		var list []raw
		var full obj
		if err := json.Unmarshal(data, &top); err != nil {
			return err
		}
		if err := json.Unmarshal(top["snapshot"], &body); err != nil {
			return err
		}
		if err := json.Unmarshal(body["sessions"], &list); err != nil {
			return err
		}
		if err := json.Unmarshal(body["details_by_uid"], &full); err != nil {
			return err
		}
		if latest {
			envelope = top
			snapshot = body
			if err := json.Unmarshal(top["device"], &device); err != nil {
				return err
			}
		}
		for i, s := range d.Snapshot.Sessions {
			key := cmp.Or(s.ID, s.UID)
			if seen[key] {
				continue
			}
			seen[key] = true
			if _, ok := details[s.UID]; ok {
				return errors.New("conflicting session UID")
			}
			rows = append(rows, list[i])
			if value := full[s.UID]; len(value) > 0 && !bytes.Equal(value, []byte("null")) {
				details[s.UID] = value
			}
			summary.Include(&s)
			if !summary.Usage.Valid() {
				return errors.New("snapshot token overflow")
			}
		}
		return nil
	}
	rows = []raw{}
	if err := merge(incoming, doc, true); err != nil {
		return err
	}
	if data, err := os.ReadFile(path); err == nil {
		var old document
		if err := json.Unmarshal(data, &old); err != nil {
			return err
		}
		if err := old.validate(); err != nil {
			return err
		}
		if old.Device.Code != doc.Device.Code {
			return errors.New("device mismatch")
		}
		if err := merge(data, &old, false); err != nil {
			return err
		}
		label = cmp.Or(label, old.Device.Label)
	} else if !os.IsNotExist(err) {
		return err
	}
	device["label"], _ = json.Marshal(clean(cmp.Or(label, doc.Device.Label), 120))
	envelope["imported_at"], _ = json.Marshal(doc.Imported)
	envelope["device"], _ = json.Marshal(device)
	snapshot["sessions"], _ = json.Marshal(rows)
	snapshot["details_by_uid"], _ = json.Marshal(details)
	snapshot["summary"], _ = json.Marshal(summary)
	// Derived daily totals from the incoming document alone would be stale.
	delete(snapshot, "daily_usage")
	envelope["snapshot"], _ = json.Marshal(snapshot)
	return atomicFile(path, func(w io.Writer) error { return json.NewEncoder(w).Encode(envelope) })
}

// Once prints the legacy summary shape. It includes imported devices and never
// includes the session transcripts used by explicit snapshot exports.
func (a *Engine) Once(w io.Writer) error {
	v, e := a.query(context.Background(), url.Values{"period": {"all"}, "sort": {"updated"}})
	if e != nil {
		return e
	}
	rows := make([]*Session, 0, len(v.sessions))
	for _, r := range v.sessions {
		rows = append(rows, r.session)
	}
	return json.NewEncoder(w).Encode(object{"generated_at": v.pub.generated, "codex_home": strings.Join(a.Preferences().Homes, ", "), "codex_sources": v.pub.sources, "summary": v.summary, "sessions": rows})
}
func (a *Engine) PrintSummary(w io.Writer) {
	var t Totals
	for _, s := range a.current.Load().records {
		t.Include(&s.d.Session)
	}
	fmt.Fprintf(w, "Sessions: %d\nTotal tokens: %d\nEstimated cost: $%.6f\n", t.Count, t.Usage.Total, t.Cost)
}
