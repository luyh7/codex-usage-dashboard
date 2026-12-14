//go:build !js

package frontend

import (
	"encoding/json"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"runtime"
)

func updateLocal(dir, file, key string, value any) error {
	path := filepath.Join(dir, file)
	fields := map[string]json.RawMessage{}
	if b, err := os.ReadFile(path); err == nil {
		if err = json.Unmarshal(b, &fields); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	fields[key] = data
	data, err = json.Marshal(fields)
	if err != nil {
		return err
	}
	return saveLocal(path, data)
}

const windowSettings = "desktop-settings.json"

var trayAvailable, hideOnClose bool

// Only Windows has the optional keep-in-tray close behavior.
func EnableTrayClose(win *mygo.Window, dir string) {
	if runtime.GOOS != "windows" {
		return
	}
	trayAvailable = true
	var cfg struct {
		Hide bool `json:"hide_on_close"`
	}
	b, _ := os.ReadFile(filepath.Join(dir, windowSettings))
	_ = json.Unmarshal(b, &cfg)
	hideOnClose = cfg.Hide
	quitting := false
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })
	mygo.App.OnQuitCanceled(func() { quitting = false })
	win.OnClose(func(e *mygo.CloseEvent) {
		if hideOnClose && !quitting {
			e.PreventDefault()
			win.Hide()
		}
	})
}

func (c *screen) desktopCard(card func(string, func(), func())) {
	w := c.word
	card(w("客户端", "Desktop"), nil, func() {
		message := ui.NewSignal("")
		row := func(label string, draw func()) {
			line := ui.Row().Style(s.Align(s.Center), s.Gap(20), s.Padding(10, 0, 20), s.MinHeight(70))
			line.Style(s.BorderWidth(0, 0, 1, 0), s.BorderColor(edge))
			line.Children(func() { ui.Text(label).Style(s.FontSize(14), s.NoShrink(true)); draw() })
		}
		row(w("关闭窗口", "Close window"), func() {
			labels := []string{w("系统默认", "System default")}
			if trayAvailable {
				labels = []string{w("退出应用", "Quit"), w("保留在托盘", "Keep in tray")}
			}
			value := labels[0]
			if trayAvailable && hideOnClose {
				value = labels[1]
			}
			choice := ui.NewSignal(value)
			ui.Select(choice, labels).Label(w("关闭窗口", "Close window")).Style(control, flex, s.NoShrink(false), s.Height(40)).OnChange(func() {
				if !trayAvailable {
					return
				}
				next := choice.Peek() == labels[1]
				if err := updateLocal(c.nav.dir, windowSettings, "hide_on_close", next); err != nil {
					message.Set(err.Error())
					choice.Set(value)
					return
				}
				value = choice.Peek()
				hideOnClose = next
			})
		})
		row(w("登录时启动", "Start at login"), func() {
			spacer()
			login := ui.NewSignal(mygo.App.OpenAtLogin())
			ui.Checkbox(login, "").Label(w("登录时启动", "Start at login")).Disabled(os.Getenv("COUSASH_CONFIG_DIR") != "").OnChange(func() {
				if err := mygo.App.SetOpenAtLogin(login.Peek()); err != nil {
					message.Set(err.Error())
				}
				login.Set(mygo.App.OpenAtLogin())
			})
		})
		c.updateControls()
		ui.Dynamic(func() {
			if text := message.Get(); text != "" {
				ui.Text(text).Style(s.FontSize(13), s.TextColor(faded))
			}
		})
	})
}
