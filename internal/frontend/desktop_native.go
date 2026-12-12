//go:build !js

package frontend

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/luyh7/codex-usage-dashboard/internal/model"
	"github.com/luyh7/codex-usage-dashboard/internal/updates"
	"log"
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
		releases := ui.NewSignal(false)
		row := func(label string, last bool, draw func()) {
			line := ui.Row().Style(s.Align(s.Center), s.Gap(20), s.Padding(10, 0, 20), s.MinHeight(70))
			if !last {
				line.Style(s.BorderWidth(0, 0, 1, 0), s.BorderColor(edge))
			}
			line.Children(func() { ui.Text(label).Style(s.FontSize(14), s.NoShrink(true)); draw() })
		}
		row(w("关闭窗口", "Close window"), false, func() {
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
		row(w("登录时启动", "Start at login"), false, func() {
			spacer()
			login := ui.NewSignal(mygo.App.OpenAtLogin())
			ui.Checkbox(login, "").Label(w("登录时启动", "Start at login")).Disabled(os.Getenv("COUSASH_CONFIG_DIR") != "").OnChange(func() {
				if err := mygo.App.SetOpenAtLogin(login.Peek()); err != nil {
					message.Set(err.Error())
				}
				login.Set(mygo.App.OpenAtLogin())
			})
		})
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		busy := ui.NewSignal(false)
		available := ui.NewSignal[*updates.Release](nil)
		run := func() {
			if busy.Peek() {
				return
			}
			release := available.Peek()
			busy.Set(true)
			releases.Set(false)
			if release == nil {
				message.Set(w("正在检查更新…", "Checking for updates…"))
			} else {
				message.Set(w("正在下载更新…", "Downloading update…"))
			}
			go func() {
				var next *updates.Release
				var err error
				if release == nil {
					next, err = updates.Check(ctx)
				} else {
					last := -1
					err = release.Install(ctx, func(n, total int64) {
						if total <= 0 {
							return
						}
						percent := int(n * 100 / total)
						if percent == last {
							return
						}
						last = percent
						c.host.Post(func() {
							if ctx.Err() == nil {
								message.Set(fmt.Sprintf(w("正在下载更新 %d%%", "Downloading update %d%%"), percent))
							}
						})
					})
				}
				c.host.Post(func() {
					if release != nil && err == nil && runtime.GOOS != "linux" {
						mygo.App.Quit()
						return
					}
					if ctx.Err() != nil {
						return
					}
					busy.Set(false)
					available.Set(next)
					switch {
					case err != nil:
						log.Printf("desktop update: %v", err)
						message.Set(w("更新失败，请重试或从发布页下载。", "Update failed. Retry or download from Releases."))
						releases.Set(true)
					case release != nil:
						message.Set(w("安装完成，请重新启动应用。", "Installed. Restart the application."))
					case next != nil:
						message.Set(w("发现新版本 ", "New version ") + next.Version)
					default:
						message.Set(w("已是最新版本。", "You’re up to date."))
					}
				})
			}()
		}
		row(model.DashboardVersion, true, func() {
			spacer()
			ui.Dynamic(func() {
				label := w("检查更新", "Check for updates")
				if available.Get() != nil {
					label = w("下载并安装", "Download and install")
				}
				ui.Button(label).Style(control, s.Height(40)).Disabled(busy.Get).OnClick(run)
			})
		})
		ui.Dynamic(func() {
			if text := message.Get(); text != "" {
				ui.Text(text).Style(s.FontSize(13), s.TextColor(faded))
			}
		})
		ui.Show(releases.Get, func() {
			ui.Button(w("查看发布页", "View releases")).Style(control).OnClick(func() {
				if err := mygo.Shell.OpenExternal("https://github.com/luyh7/codex-usage-dashboard/releases"); err != nil {
					message.Set(err.Error())
				}
			})
		})
	})
}
