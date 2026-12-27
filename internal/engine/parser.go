package engine

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func digest(s string) string { v := sha1.Sum([]byte(s)); return hex.EncodeToString(v[:8]) }
func instant(s string) int64 {
	t, e := time.Parse(time.RFC3339Nano, s)
	if e != nil {
		return 0
	}
	return t.UnixMicro()
}
func add(a []string, v string) []string {
	if v != "" && !slices.Contains(a, v) {
		return append(a, v)
	}
	return a
}
func clean(s string, n int) string {
	// Only a preview is retained. Avoid splitting an entire long response
	// into words and runes before truncating it.
	preview := make([]rune, 0, min(n, len(s)))
	for word := range strings.FieldsSeq(s) {
		if len(preview) > 0 && len(preview) < n {
			preview = append(preview, ' ')
		}
		for _, r := range word {
			if len(preview) == n {
				preview[n-1] = '…'
				return string(preview)
			}
			preview = append(preview, r)
		}
	}
	return string(preview)
}

func prompt(s string) string {
	s = strings.TrimSpace(s)
	for _, tag := range []string{"environment_context", "in-app-browser-context", "external_codex_apps_open_page"} {
		if strings.HasPrefix(s, "<"+tag) {
			if _, after, ok := strings.Cut(s, "</"+tag+">"); ok {
				s = strings.TrimSpace(after)
			}
		}
	}
	if strings.HasPrefix(s, "# AGENTS.md instructions for ") {
		return ""
	}
	return clean(strings.TrimPrefix(s, "## My request:"), 260)
}

type settings struct {
	Model  string
	Slug   string `json:"model_slug"`
	Tier   string `json:"service_tier"`
	Effort string
	Reason string `json:"reasoning_effort"`
	Cwd    string
	Mode   struct{ Settings struct{ Model string } } `json:"collaboration_mode"`
}

func (s settings) model() string { return cmp.Or(s.Model, s.Slug, s.Mode.Settings.Model) }

type relation struct {
	Parent string `json:"parent_thread_id"`
	Fork   string `json:"forked_from_id"`
	Path   string `json:"agent_path"`
	Nick   string `json:"agent_nickname"`
	Role   string `json:"agent_role"`
}

// Item bodies may contain screenshots or entire tool results. Only the kind
// affects timing. As before, an unknown item shape does not invalidate its row.
type itemKind string

func (k *itemKind) UnmarshalJSON(b []byte) error {
	var v struct{ Type string }
	if json.Unmarshal(b, &v) != nil {
		v.Type = ""
	}
	*k = itemKind(v.Type)
	return nil
}

type message struct {
	Started                               int64 `json:"started_at_ms"`
	Item                                  itemKind
	Usage                                 json.RawMessage
	Type, ID, Timestamp, Role, Name, Text string
	Message                               string
	Content                               json.RawMessage
	CLI                                   string `json:"cli_version"`
	LastMessage                           string `json:"last_agent_message"`
	Turn                                  string `json:"turn_id"`
	Root                                  string `json:"session_id"`
	Thread                                string `json:"thread_source"`
	Source                                json.RawMessage
	settings
	relation
	Settings settings `json:"thread_settings"`
	Duration int64    `json:"duration_ms"`
	First    int64    `json:"time_to_first_token_ms"`
	Info     *struct {
		settings
		Total      Usage `json:"total_token_usage"`
		Last       Usage `json:"last_token_usage"`
		Window     int64 `json:"model_context_window"`
		Request    int64 `json:"request_duration_ms"`
		Generation int64 `json:"generation_duration_ms"`
	}
}

func messageText(content json.RawMessage) string {
	var parts []struct{ Text string }
	if json.Unmarshal(content, &parts) != nil {
		var text string
		json.Unmarshal(content, &text)
		return text
	}
	if len(parts) == 1 {
		return parts[0].Text
	}
	var text strings.Builder
	for _, part := range parts {
		text.WriteString(part.Text)
		text.WriteByte('\n')
	}
	return text.String()
}

type tierChange struct {
	At   int64
	Tier string
}
type logFile struct {
	Timer requestTimer
	Detail
	TurnsSeen      map[string]bool
	Tiers          []tierChange
	Size, Modified int64
	Complete       bool
	Marker         string
}

type lineRecord struct {
	Timestamp, Type string
	Payload         message
}

func (f *logFile) consume(row *lineRecord, line []byte) error {
	*row = lineRecord{}
	if json.Unmarshal(line, row) != nil {
		if len(bytes.TrimSpace(line)) > 0 {
			f.ParseErrors++
		}
		return nil
	} // interrupted tails are retried on append
	p, t := &row.Payload, row.Timestamp
	f.Timer.observe(row)
	if t != "" {
		if f.Start == "" || t < f.Start {
			f.Start = t
		}
		if t > f.End {
			f.End = t
		}
	}
	if row.Type == "session_meta" && f.ID == "" {
		f.CLI = p.CLI
		f.ID = cmp.Or(p.ID, p.Root)
		f.Root = cmp.Or(p.Root, f.ID)
		f.Created = cmp.Or(p.Timestamp, t)
		var src struct {
			Subagent *struct {
				relation
				Spawn relation `json:"thread_spawn"`
			}
		}
		json.Unmarshal(p.Source, &src)
		a, b := relation{}, relation{}
		if src.Subagent != nil {
			a = src.Subagent.Spawn
			b = src.Subagent.relation
		}
		f.Parent = cmp.Or(p.Parent, a.Parent, b.Parent)
		f.Fork = cmp.Or(p.Fork, a.Fork, b.Fork)
		f.Nick = cmp.Or(p.Nick, a.Nick, b.Nick)
		f.Role = cmp.Or(p.relation.Role, a.Role, b.Role)
		f.AgentPath = cmp.Or(p.Path, a.Path, b.Path)
		f.Agent = src.Subagent != nil || f.Parent != "" || p.Thread == "subagent"
		if f.Agent && f.Parent == "" {
			f.Parent = f.Fork
			if f.Parent == "" && f.ID != f.Root {
				f.Parent = f.Root
			}
		}
	}
	if row.Type == "session_meta" || row.Type == "turn_context" || p.Type == "thread_settings_applied" || p.Type == "token_count" {
		s := p.Settings
		f.Cwd = cmp.Or(p.Cwd, s.Cwd, f.Cwd)
		f.Effort = cmp.Or(p.Effort, p.Reason, s.Reason, s.Effort, f.Effort)
		model, tier := cmp.Or(p.model(), s.model()), cmp.Or(p.Tier, s.Tier)
		if p.Info != nil {
			model = cmp.Or(p.Info.model(), model)
			tier = cmp.Or(p.Info.Tier, tier)
		}
		f.Model = cmp.Or(model, f.Model)
		if tier != "" && tier != f.Tier {
			f.Tier = tier
			f.Tiers = append(f.Tiers, tierChange{instant(t), tier})
		}
	}
	if p.Turn != "" {
		f.TurnsSeen[p.Turn] = true
	}
	switch p.Type {
	case "function_call", "custom_tool_call":
		f.Tools[cmp.Or(p.Name, p.Type)]++
	case "message":
		if p.Role == "user" && f.Prompt == "" {
			f.Prompt = prompt(messageText(p.Content))
		} else if p.Role == "assistant" {
			f.Answer = clean(messageText(p.Content), 260)
		}
	case "user_message", "user_input", "human_message":
		if f.Prompt == "" {
			f.Prompt = prompt(cmp.Or(p.Message, p.Text))
		}
	case "assistant_message", "agent_message":
		f.Answer = clean(p.Message, 320)
	case "task_complete":
		f.Tasks = append(f.Tasks, Task{Timestamp: t, Turn: p.Turn, Duration: p.Duration, First: p.First})
		if p.LastMessage != "" {
			f.Answer = clean(p.LastMessage, 320)
		}
	case "token_count":
		i := p.Info
		if ts := instant(t); i != nil && ts != 0 {
			if !i.Total.Valid() || !i.Last.Valid() {
				return errors.New("negative token counter")
			}
			n := len(f.Events)
			if n == 0 || f.Events[n-1].Total != i.Total {
				duration, generation := f.Timer.finish(ts/1000, i.Last)
				output := i.Last.Output
				if n > 0 {
					output = i.Total.Output - f.Events[n-1].Total.Output
				}
				if output > 0 && output == i.Last.Output && i.Request == 0 && i.Generation == 0 {
					i.Request, i.Generation = duration, generation
				}
			}
			f.Events = append(f.Events, Event{Timestamp: t, Time: ts, Model: f.Model, Tier: f.Tier, Total: i.Total, Last: i.Last, Window: i.Window, Duration: i.Request, Generation: i.Generation})
		}
	}
	return nil
}
func marker(file *os.File, n int64) string {
	var b [4096]byte
	h := sha1.New()
	for _, off := range []int64{0, max(0, n-4096)} {
		m, _ := file.ReadAt(b[:min(n-off, 4096)], off)
		h.Write(b[:m])
	}
	return string(h.Sum(nil))
}

var readers = sync.Pool{New: func() any { return bufio.NewReaderSize(nil, 64<<10) }}

// One parser per refresh worker. Reuse scratch space across its files, but
// don't keep decompression windows or large records in the idle dashboard.
type logParser struct {
	decoder *zstd.Decoder
	line    bytes.Buffer
	events  []Event
}

func (p *logParser) close() {
	if p.decoder != nil {
		p.decoder.Close()
	}
}

// For JSONL records spanning multiple reads, discard plain string fragments
// only in fields the index never reads. Keep the opening quote, so the next
// fragment can continue the same value. Escapes, control bytes and unfamiliar
// layouts go through the normal JSON decoder unchanged.
func trimBlob(b *bytes.Buffer, prior int) {
	line := b.Bytes()
	start := max(0, prior-1)
	i := bytes.LastIndexByte(line[start:], '"')
	if i < 0 {
		return
	}
	prefix := line[:start+i+1]
	if !bytes.HasSuffix(prefix, []byte(`"image_url":"`)) &&
		!bytes.HasSuffix(prefix, []byte(`"url":"`)) &&
		!bytes.HasSuffix(prefix, []byte(`"result":"`)) &&
		!bytes.HasSuffix(prefix, []byte(`"output":"`)) &&
		!bytes.HasSuffix(prefix, []byte(`"data":"`)) {
		return
	}
	for _, c := range line[len(prefix):] {
		if c < ' ' || c > '~' || c == '\\' {
			return
		}
	}
	b.Truncate(len(prefix))
}

func (p *logParser) readLine(r *bufio.Reader) ([]byte, error) {
	part, err := r.ReadSlice('\n')
	if err != bufio.ErrBufferFull {
		return part, err
	}
	p.line.Reset()
	// Count the original bytes even when skipping an embedded image.
	for n := 0; ; {
		if n < 32<<20 {
			prior := p.line.Len()
			p.line.Write(part)
			n += len(part)
			if err == bufio.ErrBufferFull {
				trimBlob(&p.line, prior)
			}
		}
		if err != bufio.ErrBufferFull {
			break
		}
		part, err = r.ReadSlice('\n')
	}
	line := p.line.Bytes()
	if p.line.Cap() > 512<<10 {
		p.line = bytes.Buffer{}
	}
	return line, err
}

func (p *logParser) parse(path, kind string, src Source, st os.FileInfo, prev *logFile) (*logFile, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	compressed := strings.HasSuffix(path, ".zst")
	f := &logFile{TurnsSeen: map[string]bool{}}
	f.Tools = map[string]int{}
	var off int64
	if !compressed && prev != nil && prev.Complete && prev.Size < st.Size() && marker(file, prev.Size) == prev.Marker {
		*f = *prev
		off = f.Size
		f.Tools = maps.Clone(f.Tools)
		f.TurnsSeen = maps.Clone(f.TurnsSeen)
		f.Events = slices.Clip(f.Events)
		f.Tasks = slices.Clip(f.Tasks)
		f.Tiers = slices.Clip(f.Tiers)
	}
	if off == 0 {
		// Image-heavy files can have very few events. Grow scratch space by
		// actual event count instead of reserving based on file size.
		f.Events = p.events[:0]
	}
	f.Size = st.Size()
	f.Modified = st.ModTime().UnixNano()
	f.Marker = marker(file, f.Size)
	var r io.Reader = io.NewSectionReader(file, off, f.Size-off)
	if compressed {
		if p.decoder == nil {
			p.decoder, err = zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(256<<20))
		} else {
			err = p.decoder.Reset(r)
		}
		if err != nil {
			return nil, err
		}
		r = p.decoder
	}
	reader := readers.Get().(*bufio.Reader)
	reader.Reset(r)
	defer func() { reader.Reset(nil); readers.Put(reader) }()
	var row lineRecord
	for {
		line, err := p.readLine(reader)
		if len(line) > 0 {
			f.Complete = line[len(line)-1] == '\n'
			if err := f.consume(&row, line); err != nil {
				return nil, err
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if off == 0 && cap(f.Events) <= 1024 {
		// Publish a right-sized copy and reuse only small buffers. A long
		// timeline can go directly into the index without another copy.
		p.events = f.Events[:0]
		f.Events = append([]Event(nil), f.Events...)
	}
	f.Source = kind
	f.Path = path
	f.EnvID = src.ID
	f.Env = src.Label
	f.Home = src.Home
	f.UID = digest(src.ID + ":" + strings.TrimSuffix(path, ".zst"))
	f.ID = cmp.Or(f.ID, f.UID)
	f.Root = cmp.Or(f.Root, f.ID)
	f.Updated = st.ModTime().UTC().Format(time.RFC3339Nano)
	f.Start = cmp.Or(f.Start, f.Created, f.Updated)
	f.Created = cmp.Or(f.Created, f.Start)
	f.End = cmp.Or(f.End, f.Updated)
	f.Key = cmp.Or(f.Cwd, f.ID)
	f.Project = filepath.Base(strings.TrimRight(strings.ReplaceAll(f.Cwd, "\\", "/"), "/"))
	if f.Project == "." {
		f.Project = ""
		f.Title = cmp.Or(f.Prompt, strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".zst"), ".jsonl"))
	} else {
		f.Title = cmp.Or(f.Prompt, f.Project)
	}
	if f.Agent {
		leaf := filepath.Base(f.AgentPath)
		if leaf == "." || strings.EqualFold(leaf, f.Nick) {
			leaf = ""
		}
		f.Title = cmp.Or(strings.Trim(strings.Join([]string{f.Nick, leaf}, " · "), " ·"), f.Title)
	}
	f.Turns = len(f.TurnsSeen)
	return f, nil
}
