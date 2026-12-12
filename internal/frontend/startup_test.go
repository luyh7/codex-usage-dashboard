//go:build !js

package frontend

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestStartupAnimationWhileIndexLoads(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/settings" {
			w.Write([]byte(`{"language":"zh"}`))
			return
		}
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"code":"index_loading","error":"index loading"}`))
			return
		}
		w.Write([]byte(`{"page":{"revision":"ready","total":0}}`))
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tt := ui.NewTester(func() { start(ctx, srv.URL, "", "") }, 1370, 870)
	defer tt.Close()
	before := bytes.Clone(tt.Image().Pix)
	tt.Advance(180 * time.Millisecond)
	if bytes.Equal(before, tt.Image().Pix) {
		t.Fatal("no startup animation")
	}
	// Drive the UI clock until the 503 has been handled and its retry dispatched.
	// The real three-second background poll should never be needed.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if _, empty := tt.Find("没有匹配的会话"); empty {
			if attempts.Load() < 2 {
				t.Fatal("empty results visible before index was ready")
			}
			if _, loading := tt.Find("正在读取用量…"); loading {
				t.Fatal("startup indicator still mounted")
			}
			return
		}
		if _, ok := tt.Find("index loading"); ok {
			t.Fatal("raw 503 visible")
		}
		if _, ok := tt.Find("正在读取用量…"); !ok {
			t.Fatal("loading indicator missing")
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("index loading did not transition to the completed empty page")
}

func TestRefreshKeepsProjectFooter(t *testing.T) {
	c := &screen{projects: []Project{{Key: "p"}}, lang: ui.NewSignal("zh"), mode: ui.NewSignal("projects"), rows: ui.NewSignalFunc([]item{}, nil)}
	c.resetProjects(false, false)
	st := c.opened["p"]
	st.total, st.loaded = 6, true
	for i := range 6 {
		st.groups = append(st.groups, Group{Sessions: []*Session{{UID: string(rune('a' + i))}}})
	}
	for _, all := range []bool{false, true} {
		st = c.opened["p"]
		st.all, st.loaded, st.busy = all, true, false
		c.rebuild()
		before := c.rows.Peek()
		footer := before[len(before)-1]
		if !all && footer.Title != "展开剩余 1 个会话组" || all && footer.Action != "less" {
			t.Fatalf("wrong initial footer: %v", footer.Title)
		}
		c.resetProjects(true, false)
		st = c.opened["p"]
		st.busy, st.allRequested = true, all
		c.rebuild()
		after := c.rows.Peek()
		if len(after) != len(before) || after[len(after)-1].Title != footer.Title {
			t.Fatalf("footer changed on refresh: %d -> %d rows", len(before), len(after))
		}
	}
}
