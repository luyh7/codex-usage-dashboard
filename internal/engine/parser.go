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
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		v := []rune(s)
		if len(v) > n {
			return string(v[:n-1]) + "…"
		}
	}
	return s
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
type message struct {
	Started                               int64 `json:"started_at_ms"`
	Item                                  json.RawMessage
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
		var parts []struct{ Text string }
		var body string
		if json.Unmarshal(p.Content, &parts) == nil {
			for _, part := range parts {
				body += part.Text + "\n"
			}
		} else {
			json.Unmarshal(p.Content, &body)
		}
		if p.Role == "user" && f.Prompt == "" {
			f.Prompt = prompt(body)
		} else if p.Role == "assistant" {
			f.Answer = clean(body, 260)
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
			if f.Events == nil {
				// Scale the initial reservation to the log, with a small cap for
				// prompt-heavy sessions. Empty logs never allocate an event slice.
				f.Events = make([]Event, 0, min(128, 1+f.Size/int64(len(line))))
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

func parse(path, kind string, src Source, st os.FileInfo, prev *logFile) (*logFile, error) {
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
	f.Size = st.Size()
	f.Modified = st.ModTime().UnixNano()
	f.Marker = marker(file, f.Size)
	var r io.Reader = io.NewSectionReader(file, off, f.Size-off)
	if compressed {
		z, err := zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(256<<20))
		if err != nil {
			return nil, err
		}
		defer z.Close()
		r = z
	}
	reader := readers.Get().(*bufio.Reader)
	reader.Reset(r)
	defer func() { reader.Reset(nil); readers.Put(reader) }()
	var row lineRecord
	for {
		line, err := reader.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			tmp := bytes.Clone(line)
			for err == bufio.ErrBufferFull {
				line, err = reader.ReadSlice('\n')
				if len(tmp) < 32<<20 {
					tmp = append(tmp, line...)
				}
			}
			line = tmp
		}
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
