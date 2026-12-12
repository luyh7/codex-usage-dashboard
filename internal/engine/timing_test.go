package engine

import (
	"fmt"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
	"os"
	"strings"
	"testing"
)

func TestRequestSpeedAcrossScansAndFilters(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	started := instant(firstAt)/1000 - 2000
	prefix := logHeader("speed") + fmt.Sprintf(`{"timestamp":"%s","type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage"},"started_at_ms":%d}}
`, firstAt, started)
	path := writeLog(t, home, "speed", prefix, false)
	a := testEngine(t, root, home)
	refresh(t, a)
	a = testEngine(t, root, home)
	refresh(t, a)
	count := func(n int, model, at string) string {
		return strings.Replace(token(n, model, at), `"model"`, `"last_token_usage":{"input_tokens":100,"output_tokens":10,"total_tokens":110},"model"`, 1)
	}
	first := count(1, "gpt-5", firstAt)
	more := first + first + `{"timestamp":"2026-07-10T16:00:56Z","type":"turn_context","payload":{"model":"gpt-5.4"}}
{"timestamp":"2026-07-10T16:00:59Z","type":"response_item","payload":{"type":"message","role":"assistant"}}
` + count(2, "gpt-5.4", nextAt)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString(more)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	refresh(t, a)
	for query, want := range map[string]Speed{
		"period=all":             {Output: 20, Duration: 6000, Count: 2, First: 1},
		"period=all&model=gpt-5": {Output: 10, Duration: 2000, Count: 1, First: 1},
		"period=custom&start=2026-07-11&end=2026-07-11": {Output: 10, Duration: 4000, Count: 1},
	} {
		v := selection(t, a, query)
		if v.summary.Speed != want {
			t.Fatalf("%s summary %+v, want %+v", query, v.summary.Speed, want)
		}
		p := v.projects[0]
		g := v.tasks(p)[0].row
		if p.Speed != want || g.Summary.Speed != want || g.Sessions[0].Speed != want {
			t.Fatalf("%s inconsistent speeds: %+v %+v %+v", query, p.Speed, g.Summary.Speed, g.Sessions[0].Speed)
		}
	}
}

func TestTimerExcludesToolWait(t *testing.T) {
	u := Usage{Output: 20}
	r := requestTimer{Start: 1000, OutputEnd: 3500, ToolEnd: 9900, Recorded: u, UsageEnd: 4000}
	if ms, _ := r.finish(10000, u); ms != 3000 {
		t.Fatal(ms)
	}
	r = requestTimer{Start: 1000, OutputEnd: 3500, ToolEnd: 9900, Recorded: Usage{Output: 10}, UsageEnd: 4000}
	if ms, _ := r.finish(10000, u); ms != 2500 {
		t.Fatal(ms)
	}
	if r.output(10050) {
		t.Fatal("late item from previous response")
	}
	if ms, _ := r.finish(13000, u); ms != 0 {
		t.Fatal("timed a request without output")
	}
}
