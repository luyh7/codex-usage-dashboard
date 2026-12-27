package engine

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/luyh7/codex-usage-dashboard/internal/model"
)

func imageLog(id string) string {
	// An image can occur both in the response and in a completed item.
	blob := strings.Repeat("A", 2<<20)
	return logHeader(id) + fmt.Sprintf(`{"timestamp":"%s","type":"response_item","payload":{"type":"function_call_output","output":[{"image_url":"data:image/png;base64,%s"}],"turn_id":"t1"}}
{"timestamp":"%s","type":"event_msg","payload":{"item":{"result":"%s","type":"AgentMessage"},"type":"item_completed","started_at_ms":%d,"turn_id":"t2"}}
`, firstAt, blob, nextAt, blob, instant(firstAt)/1000+1000) + token(1, "gpt-5", nextAt)
}

func TestImageLogIndex(t *testing.T) {
	for _, compressed := range []bool{false, true} {
		home := t.TempDir()
		path := writeLog(t, home, "image", imageLog("image"), compressed)
		a := testEngine(t, t.TempDir(), home)
		refresh(t, a)
		f := a.files[path]
		if f.ParseErrors != 0 || !f.Complete || f.Turns != 2 || len(f.Events) != 1 || f.Events[0].Total.Total != 110 {
			t.Fatal("lost usage or metadata after an embedded image")
		}
		if cap(f.Events) > 8 {
			t.Errorf("one usage record reserved space for %d events", cap(f.Events))
		}
	}
}

func BenchmarkImageLogRefresh(b *testing.B) {
	home := b.TempDir()
	a := testEngine(b, b.TempDir(), home)
	for i := range 8 {
		id := fmt.Sprint(i)
		writeLog(b, home, id, imageLog(id), true)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := a.Refresh(true); err != nil {
			b.Fatal(err)
		}
		if len(a.current.Load().local) != 8 {
			b.Fatal("lost image logs")
		}
	}
}

func TestLogLineFragments(t *testing.T) {
	var parser logParser
	blob := strings.Repeat("x", 8192)
	// Split the field name, colon and opening quote at different offsets.
	for _, key := range []string{"image_url", "url", "result", "output", "data"} {
		for size := 16; size <= 48; size++ {
			raw := fmt.Sprintf(`{"payload":{"%s":"%s","turn_id":"kept"}}`, key, blob) + "\n"
			reader := bufio.NewReaderSize(strings.NewReader(raw+"{}\n"), size)
			line, err := parser.readLine(reader)
			var row lineRecord
			if err != nil || len(line) > 128 || json.Unmarshal(line, &row) != nil || row.Payload.Turn != "kept" {
				t.Fatalf("field %s, block %d: length %d, err %v", key, size, len(line), err)
			}
			if next, err := parser.readLine(reader); err != nil || string(next) != "{}\n" {
				t.Fatalf("lost next record after %s", key)
			}
		}
	}
	// A quoted JSON example in a real message is part of the preview.
	raw := `{"payload":{"message":"example \"result\":\"` + blob + `\""}}`
	line, err := parser.readLine(bufio.NewReaderSize(strings.NewReader(raw), 64))
	if err != io.EOF || string(line) != raw || !json.Valid(line) {
		t.Fatal("changed escaped text or lost the unterminated last line")
	}
	for _, bad := range []string{"\x01", `\q`, `\u0x00`} {
		raw := `{"output":"` + blob + bad + blob + `"}` + "\n"
		line, err := parser.readLine(bufio.NewReaderSize(strings.NewReader(raw), 64))
		if err != nil || json.Valid(line) {
			t.Fatal("skipping a large string masked invalid JSON")
		}
	}
}

func TestParserScratchIsPrivate(t *testing.T) {
	var parser logParser
	defer parser.close()
	home := t.TempDir()
	var logs []*logFile
	for i, compressed := range []bool{true, true, false} {
		id := fmt.Sprint(i)
		path := writeLog(t, home, id, logHeader(id)+token(i+1, "gpt-5", firstAt), compressed)
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.parse(path, "active", model.Source{}, st, nil)
		if err != nil {
			t.Fatal(err)
		}
		logs = append(logs, f)
	}
	for i, f := range logs {
		if len(f.Events) != 1 || f.Events[0].Total.Total != int64(i+1)*110 {
			t.Fatalf("parser reuse altered log %d", i)
		}
	}
}

func TestPreviewTruncation(t *testing.T) {
	for _, input := range []string{"", "  一 二  三  ", "😀一二三四", "ab  \t cd  ", "abc\u3000de", strings.Repeat("中 ", 10000)} {
		for n := 1; n <= 7; n++ {
			want := []rune(strings.Join(strings.Fields(input), " "))
			if len(want) > n {
				want = append(want[:n-1], '…')
			}
			if got := clean(input, n); got != string(want) {
				t.Fatalf("limit %d: got %q, want %q", n, got, string(want))
			}
		}
	}
}
