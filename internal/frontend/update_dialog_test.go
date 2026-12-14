//go:build !js

package frontend

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/luyh7/codex-usage-dashboard/internal/model"
	"github.com/luyh7/codex-usage-dashboard/internal/updates"
)

func TestUpdateNotes(t *testing.T) {
	raw := `# 2.1.0
## 下载 · Downloads
- [安装包](https://example.org)
## 更新 · Changes
- 修复**滚动**问题。<br>Fixed **scrolling**.
- 新增[快捷键](https://example.org)。<br />Added shortcuts.
## 优化 · Improvements
- 显示速度<br>Rendering
## 升级须知 · Upgrade notes
- other
`
	for lang, want := range map[string][]updateNote{
		"zh": {{"fixed", "滚动问题。"}, {"added", "快捷键。"}, {"improved", "显示速度"}},
		"en": {{"fixed", "scrolling."}, {"added", "shortcuts."}, {"improved", "Rendering"}},
	} {
		if got := updateNotes(raw, lang); !slices.Equal(got, want) {
			t.Fatalf("%s: %+v", lang, got)
		}
	}
	if len(updateNotes(" ", "zh")) != 0 || !slices.Equal(updateNotes("Plain text", "en"), []updateNote{{text: "Plain text"}}) {
		t.Fatal("missing or plain notes")
	}
}

func waitUpdateText(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		tt.Frame()
		if tt.HasExactText(label) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("missing %q in %v", label, tt.Texts())
}

func TestUpdateDialog(t *testing.T) {
	release := &updates.Release{Version: "3.1.0", Notes: strings.Repeat("- 修复滚动问题。<br>Fixed scrolling.\n", 14)}
	var installs atomic.Int32
	fail := make(chan struct{})
	knownSize := make(chan struct{})
	tt := ui.NewTester(func() {
		c := &screen{host: ui.Current(), settings: ui.NewSignal(true), lang: ui.NewSignal("en")}
		draw := c.updatePanel(func(context.Context) (*updates.Release, error) { return release, nil },
			func(got *updates.Release, ctx context.Context, report func(int64, int64)) error {
				if got != release {
					t.Error("wrong release")
				}
				installs.Add(1)
				report(2, -1)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-knownSize:
				}
				report(3, 8)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-fail:
					return errors.New("test download failure")
				}
			})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(draw)
	}, 800, 620)
	defer tt.Close()
	tt.SetReduceMotion(true)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	open := func() {
		t.Helper()
		click("Check for updates")
		waitUpdateText(t, tt, "A new version is available")
		for _, label := range []string{"Current v" + model.DashboardVersion, "v3.1.0", "scrolling.", "Download and install", "Later"} {
			if !tt.HasExactText(label) {
				t.Fatalf("missing %q", label)
			}
		}
	}
	open()
	click("Later")
	tt.Frame()
	if !tt.Focused("Check for updates") {
		t.Error("dismissal lost keyboard focus")
	}
	if tt.HasText("A new version is available") || installs.Load() != 0 {
		t.Fatal("Later must only dismiss")
	}
	open()
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("A new version is available") || installs.Load() != 0 {
		t.Fatal("Escape must only dismiss")
	}
	open()
	click("Download and install")
	waitUpdateText(t, tt, "Downloading update…")
	if bar, ok := tt.AccessByRole(ui.RoleProgress, "Update progress"); !ok || bar.Now >= 0 || tt.HasExactText("0%") {
		t.Fatalf("expected indeterminate progress, got %+v", bar)
	}
	close(knownSize)
	waitUpdateText(t, tt, "37%")
	tt.Resize(330, 380)
	if box, ok := tt.Find("A new version is available"); !ok || box.Y < 8 || box.Y+box.H > 372 {
		t.Errorf("dialog outside window: %v", box)
	}
	tt.Key(0, ui.KeyEscape)
	tt.ClickAt(ui.Point{X: 3, Y: 3})
	if bar, ok := tt.AccessByRole(ui.RoleProgress, "Update progress"); !ok || bar.Now != 0.37 || bar.Offscreen {
		t.Fatalf("missing progress after resize or dismissal: %+v", bar)
	}
	for _, label := range []string{"Close", "Download and install", "Later"} {
		if item, ok := tt.AccessNamed(label); !ok || item.Offscreen || !item.Disabled {
			t.Errorf("bad busy control: %+v", item)
		}
	}
	close(fail)
	waitUpdateText(t, tt, "Retry")
	click("Retry")
	waitUpdateText(t, tt, "Update failed. Try again.")
	if installs.Load() != 2 {
		t.Fatal("retry must reuse the available update")
	}
	click("Close")
	if tt.HasText("View releases") || tt.HasText("A new version is available") {
		t.Fatal("close did not dismiss")
	}
}

func TestUpdateCheckResults(t *testing.T) {
	var checks atomic.Int32
	tt := ui.NewTester(func() {
		c := &screen{host: ui.Current(), settings: ui.NewSignal(true), lang: ui.NewSignal("zh")}
		controls := c.updatePanel(func(context.Context) (*updates.Release, error) {
			switch checks.Add(1) {
			case 1:
				return nil, errors.New("test check failure")
			case 2:
				return nil, nil
			default:
				return &updates.Release{Version: "3.0.0"}, nil
			}
		}, nil)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(controls)
	}, 380, 420)
	defer tt.Close()
	for _, want := range []string{"检查更新失败，请重试。", "已是最新版本。", "暂无版本说明"} {
		if err := tt.Click("检查更新"); err != nil {
			t.Fatal(err)
		}
		waitUpdateText(t, tt, want)
		if tt.HasExactText("发现新版本") != (checks.Load() == 3) || tt.HasExactText("查看发布页") != (checks.Load() == 1) {
			t.Fatal(tt.Texts())
		}
	}
	tt.ClickAt(ui.Point{X: 3, Y: 3})
	if tt.HasText("发现新版本") {
		t.Fatal("outside click did not dismiss")
	}
}
