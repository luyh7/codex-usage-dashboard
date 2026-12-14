//go:build !js

package frontend

import (
	"context"
	"fmt"
	"log"
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/luyh7/codex-usage-dashboard/internal/model"
	"github.com/luyh7/codex-usage-dashboard/internal/updates"
)

type updateDialog struct {
	available    *ui.Signal[*updates.Release]
	busy, failed *ui.Signal[bool]
	progress     *ui.Signal[int] // Negative until the server reports the download size.
	message      *ui.Signal[string]
	run          func()
}

func (c *screen) desktopUpdates() func() {
	return c.updatePanel(updates.Check, (*updates.Release).Install)
}

// The window owns the dialog and the download. Settings cards are rebuilt
// on resize and must not cancel an installation or start a second one.
func (c *screen) updatePanel(
	check func(context.Context) (*updates.Release, error),
	install func(*updates.Release, context.Context, func(int64, int64)) error,
) func() {
	w := c.word
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	u := &updateDialog{
		available: ui.NewSignal[*updates.Release](nil),
		busy:      ui.NewSignal(false),
		progress:  ui.NewSignal(-1),
		message:   ui.NewSignal(""),
		failed:    ui.NewSignal(false),
	}
	u.run = func() {
		if u.busy.Peek() {
			return
		}
		release := u.available.Peek()
		u.busy.Set(true)
		u.failed.Set(false)
		u.progress.Set(-1)
		u.message.Set("")
		if release == nil {
			u.message.Set(w("正在检查更新…", "Checking for updates…"))
		}
		go func() {
			var next *updates.Release
			var err error
			if release == nil {
				next, err = check(ctx)
			} else {
				last := -1
				err = install(release, ctx, func(n, total int64) {
					if total <= 0 {
						return
					}
					percent := int(min(100, max(0, n*100/total)))
					if percent == last {
						return
					}
					last = percent
					c.host.Post(func() {
						if ctx.Err() == nil {
							u.progress.Set(percent)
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
				u.busy.Set(false)
				u.message.Set("")
				switch {
				case err != nil:
					log.Printf("desktop update: %v", err)
					u.failed.Set(true)
					if release == nil {
						u.message.Set(w("检查更新失败，请重试。", "Could not check for updates. Try again."))
					}
				case release != nil:
					u.available.Set(nil)
					u.message.Set(w("安装完成，请重新启动应用。", "Installed. Restart the application."))
				case next != nil:
					if c.settings.Peek() {
						u.available.Set(next)
					}
				default:
					u.message.Set(w("已是最新版本。", "You’re up to date."))
				}
			})
		}()
	}
	var trigger ui.Element
	ui.Watch(u.available.Get, func(now, prev *updates.Release) {
		if now == nil && prev != nil {
			// Escape and outside clicks request dismissal through the signal.
			if u.busy.Peek() {
				u.available.Set(prev)
			} else {
				u.failed.Set(false)
				// The trigger lost focus when it was disabled during the check.
				c.host.Post(func() { trigger.Focus(ui.FocusOptions{PreventScroll: true}) })
			}
		}
	})
	ui.DialogFor(u.available, func(release *updates.Release, box ui.Element) {
		c.showUpdate(u, release, box)
	})
	return func() {
		ui.Row().Style(s.Align(s.Center), s.Padding(10, 0, 20), s.MinHeight(70)).Children(func() {
			ui.Text(model.DashboardVersion).Style(s.FontSize(14))
			spacer()
			trigger = ui.Button(w("检查更新", "Check for updates")).Style(control, s.Height(40)).Disabled(u.busy.Get).OnClick(u.run)
		})
		ui.Dynamic(func() {
			if text := u.message.Get(); text != "" {
				ui.Text(text).Style(s.FontSize(13), s.TextColor(faded))
			}
		})
		ui.Show(func() bool { return u.failed.Get() && u.available.Get() == nil }, func() { c.releaseButton(u) })
	}
}

func (c *screen) releaseButton(u *updateDialog) {
	w := c.word
	ui.Button(w("查看发布页", "View releases")).Style(control).OnClick(func() {
		if err := mygo.Shell.OpenExternal(updates.Base); err != nil {
			u.message.Set(err.Error())
		}
	})
}

func (c *screen) showUpdate(u *updateDialog, release *updates.Release, box ui.Element) {
	w := c.word
	dismiss := func() {
		if !u.busy.Peek() {
			u.available.Set(nil)
		}
	}
	title := w("发现新版本", "A new version is available")
	size := c.host.Size()
	box.Label(title).Style(panel, s.Radius(18), s.Padding(0), s.Gap(0), s.MinWidth(0), s.Dynamic(func() s.Attr {
		v := size.Get()
		return s.Of(s.Width(min(500, v.Width-24)), s.MaxHeight(max(0, v.Height-48)))
	}))
	ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Padding(18, 22), s.Background(highlight), s.Radius(17, 17, 0, 0), s.Gap(8)).Children(func() {
		ui.Text(title).Style(flex, s.FontSize(21), s.FontWeight(s.Bold), s.TextColor(ink))
		iconButton("close", w("关闭", "Close"), 32, dismiss).Disabled(u.busy.Get)
	})
	ui.ScrollView().Style(s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		c.updateBody(release)
	})
	c.updateFooter(u, dismiss)
}

func (c *screen) updateFooter(u *updateDialog, dismiss func()) {
	w := c.word
	ui.Column().Style(s.NoShrink(true), s.Gap(14), s.Padding(16, 22, 20), s.BorderWidth(1, 0, 0, 0), s.BorderColor(hair)).Children(func() {
		ui.Dynamic(func() {
			switch {
			case u.busy.Get():
				c.updateProgress(u.progress)
			case u.failed.Get():
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(w("更新失败，请重试。", "Update failed. Try again.")).Style(flex, s.FontSize(13), s.TextColor(amber))
					c.releaseButton(u)
				})
			default:
				text := w("更新完成后，应用将自动重启。", "The app will restart after the update.")
				if runtime.GOOS == "linux" {
					text = w("安装完成后，请重新启动应用。", "Restart the app after installation.")
				}
				ui.Text(text).Style(s.FontSize(12), s.TextColor(faded))
			}
		})
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Button(func() string {
				if u.failed.Get() {
					return w("重试", "Retry")
				}
				return w("下载并安装", "Download and install")
			}).Style(selected, flex, s.NoShrink(false), s.Height(42), s.Padding(0, 6), s.FocusVisible(s.BorderColor(green), s.BorderWidth(2))).Disabled(u.busy.Get).OnClick(u.run)
			ui.Button(w("稍后再说", "Later")).Style(control, s.Height(42), s.MinWidth(88)).Disabled(u.busy.Get).OnClick(dismiss)
		})
	})
}

func (c *screen) updateProgress(progress *ui.Signal[int]) {
	w := c.word
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			ui.Text(func() string {
				if progress.Get() == 100 {
					return w("正在校验并安装…", "Verifying and installing…")
				}
				return w("正在下载更新…", "Downloading update…")
			}).Style(small)
			spacer()
			ui.Text(func() string {
				if p := progress.Get(); p >= 0 {
					return fmt.Sprintf("%d%%", p)
				}
				return ""
			}).Style(small, s.TextColor(green))
		})
		ui.ProgressBar(func() float64 { return float64(progress.Get()) / 100 }).Label(w("更新进度", "Update progress")).Style(s.Height(8), s.Radius(4), s.TextColor(mint), s.Background(edge))
	})
}

func (c *screen) updateBody(release *updates.Release) {
	w := c.word
	notes := updateNotes(release.Notes, c.lang.Peek())
	ui.Column().Style(s.NoShrink(true), s.Gap(18), s.Padding(20, 22, 12)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
			ui.Box().Style(s.Background(highlight), s.Radius(12), s.Padding(10)).Children(func() { icon("import", 22, mint) })
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text(w("可更新至", "Update to")).Style(small)
				ui.Text("v"+release.Version).Style(s.FontWeight(s.Bold), s.FontSize(18), s.TextColor(green))
			})
			spacer()
			ui.Text(w("当前版本 ", "Current ")+"v"+model.DashboardVersion).Style(small, s.Background(wash), s.Padding(6, 9), s.Radius(7))
		})
		ui.Column().Style(s.Gap(10)).Children(func() {
			heading(w("版本内容", "Release notes"))
			if len(notes) == 0 {
				ui.Text(w("暂无版本说明", "No release notes available")).Style(small)
			}
			for _, note := range notes {
				ui.Row().Style(s.Gap(10), s.Align(s.Start), s.NoShrink(true)).Children(func() {
					label, bg, fg := w("更新", "Change"), wash, faded
					switch note.kind {
					case "fixed":
						label, bg, fg = w("修复", "Fixed"), s.Hex("#edf4ff"), s.Hex("#3968ae")
					case "added":
						label, bg, fg = w("新增", "Added"), highlight, green
					case "improved":
						label, bg, fg = w("优化", "Improved"), highlight, blue
					}
					ui.Text(label).Style(small, s.TextColor(fg), s.Background(bg), s.Padding(3, 6), s.Radius(5), s.NoShrink(true))
					ui.Text(note.text).Style(flex, s.FontSize(13), s.TextColor(ink), s.Padding(2, 0))
				})
			}
		})
	})
}
