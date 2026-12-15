package frontend

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

// Go's IANA zone list with CLDR names for display cities.
// Copyright © 2015-2024 Unicode, Inc. See ../assets/UNICODE-LICENSE.txt.
//
//go:embed zones.txt
var zoneNames string

// Only build these labels on the settings screen. Compute offsets at the
// same instant so the list stays consistent across a DST transition.
func zoneOptions(language, current string, at time.Time) ([]string, map[string]string, string) {
	var options []string
	zones := map[string]string{}
	selected := ""
	for line := range strings.SplitSeq(zoneNames, "\n") {
		name, aliases, _ := strings.Cut(strings.TrimSuffix(line, "\r"), "\t")
		if name == "" {
			continue
		}
		zh, en, _ := strings.Cut(aliases, "\t")
		city := zh
		if language == "en" {
			city = en
		}
		if city == "" {
			city = strings.ReplaceAll(name[strings.LastIndex(name, "/")+1:], "_", " ")
		}
		loc, err := time.LoadLocation(name)
		if err != nil {
			continue
		}
		_, offset := at.In(loc).Zone()
		sign := "+"
		if offset < 0 {
			sign = "-"
			offset = -offset
		}
		label := fmt.Sprintf("%s (UTC%s%02d:%02d)", city, sign, offset/3600, offset/60%60)
		if _, used := zones[label]; used {
			label += " · " + name
		}
		zones[label] = name
		options = append(options, label)
		if name == current {
			selected = label
		}
	}
	if selected == "" {
		selected = current
		options = append(options, current)
		zones[current] = current
	}
	return options, zones, selected
}

type inventory struct {
	Sources []LogSource    `json:"sources"`
	Device  Device         `json:"device"`
	Counts  map[string]int `json:"counts"`
}

func pollSeconds(value string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	return n, err == nil && n >= MinNetworkPollSeconds && n <= MaxNetworkPollSeconds
}

func (c *screen) networkPolling(source LogSource, busy *ui.Signal[bool], save func(string, any)) {
	w := c.word
	title := w("网络盘检查间隔", "Network drive interval")
	text := ui.NewSignal(strconv.Itoa(source.PollSeconds))
	apply := func() {
		n, valid := pollSeconds(text.Peek())
		if valid && n != source.PollSeconds && !busy.Peek() {
			// The settings endpoint merges this path into the current map.
			save("source_polling", map[string]map[string]int{source.Home: {"poll_interval_secs": n}})
		}
	}
	ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
		ui.Text(title).Style(small)
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(text).OnSubmit(apply).ReadOnly(busy.Get).Label(title+" · "+source.Path).Style(s.Width(78), s.Height(32), s.Background(paper), s.FontSize(13))
			ui.Text(w("秒", "sec")).Style(small)
			ui.Button(w("保存", "Save")).Style(control, s.Height(32), s.Padding(0, 10), s.FontSize(12)).Disabled(func() bool {
				n, valid := pollSeconds(text.Get())
				return busy.Get() || !valid || n == source.PollSeconds
			}).OnClick(apply)
		})
	})
	ui.Show(func() bool { _, valid := pollSeconds(text.Get()); return !valid }, func() {
		ui.Text(fmt.Sprintf(w("请输入 %d 到 %d 之间的整数", "Enter a whole number from %d to %d"), MinNetworkPollSeconds, MaxNetworkPollSeconds)).Style(s.FontSize(12), s.TextColor(s.Hex("#b64c4c")))
	})
}

func (c *screen) preferencesPage(m viewport) {
	w := c.word
	cfg := c.preferences
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	devices := ui.NewSignal[*inventory](nil)
	go func() {
		var data inventory
		err := c.request(ctx, "/api/sources", nil, &data)
		c.host.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				c.status.Set(err.Error())
				return
			}
			devices.Set(&data)
		})
	}()
	busy := ui.NewSignal(false)
	lang := ui.NewSignal(map[string]string{"zh": "中文", "en": "English"}[cfg.Language])
	options, zones, selectedZone := zoneOptions(cfg.Language, cfg.Zone, time.Now())
	zone := ui.NewSignal(selectedZone)
	// Submit only the changed key so a language switch cannot overwrite
	// another client's log paths. Keep the page open on both success and error.
	save := func(key string, v any) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		b, _ := json.Marshal(map[string]any{key: v})
		go func() {
			deadline, done := context.WithTimeout(context.Background(), 30*time.Second)
			defer done()
			var pref Preferences
			err := c.request(deadline, "/api/settings", b, nil)
			if err == nil {
				err = c.request(deadline, "/api/settings", nil, &pref)
			}
			c.host.Post(func() {
				if ctx.Err() == nil {
					busy.Set(false)
				}
				if err != nil {
					c.status.Set(err.Error())
					if ctx.Err() == nil {
						lang.Set(map[string]string{"zh": "中文", "en": "English"}[cfg.Language])
						zone.Set(selectedZone)
					}
					return
				}
				if key != "timezone" {
					pref.Zone = c.preferences.Zone
				}
				c.preferences = pref
				c.params.Set("timezone", pref.Zone)
				c.lang.Set(pref.Language)
				c.reload(false)
			})
		}()
	}
	pad, outer, gap := 32, 28, 24
	if m.phone {
		pad, outer, gap = 16, 12, 16
	}
	card := func(title string, button func(), content func()) {
		ui.Column().Style(panel, s.Width(s.Fill), s.Padding(float32(pad-4), float32(pad)), s.Gap(16), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(18), flex)
				if button != nil {
					button()
				}
			})
			content()
		})
	}
	general := func() {
		card(w("通用", "General"), nil, func() {
			for i, label := range []string{w("语言", "Language"), w("显示时区", "Time zone")} {
				width := 98
				if m.phone {
					width = 69
				}
				line := ui.Row().Style(s.Gap(10), s.Align(s.Center))
				if i == 0 {
					line.Style(s.Padding(18, 0, 20), s.BorderWidth(0, 0, 1, 0), s.BorderColor(edge))
				}
				line.Children(func() {
					ui.Text(label).Style(s.FontSize(14), s.Width(width))
					field := s.Of(control, flex, s.Height(40), s.NoShrink(false))
					if i == 0 {
						ui.Select(lang, []string{"中文", "English"}).Label(label).Style(field).Disabled(busy.Get).OnChange(func() {
							value := "zh"
							if lang.Peek() == "English" {
								value = "en"
							}
							if value != cfg.Language {
								save("language", value)
							}
						})
					} else {
						ui.Combobox(zone, options).Label(label).Style(field).Disabled(busy.Get).OnChange(func() {
							if value := zones[zone.Peek()]; value != "" && value != cfg.Zone {
								save("timezone", value)
							}
						})
					}
				})
			}
		})
	}

	logs := func() {
		card(w("Codex 日志来源", "Codex log sources"), nil, func() {
			paths := cfg.Homes
			for i, path := range paths {
				ui.Column().Style(s.Gap(7)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
						ui.Text(path).Style(flex, s.FontSize(14))
						ui.Button(w("移除", "Remove")).Style(control).Disabled(func() bool { return busy.Get() || len(paths) == 1 }).OnClick(func() { save("codex_homes", slices.Delete(slices.Clone(paths), i, i+1)) })
					})
					ui.Dynamic(func() {
						if data := devices.Get(); data != nil {
							for _, source := range data.Sources {
								if source.Path != path {
									continue
								}
								if data.Counts[source.ID] == 0 {
									ui.Text(w("此文件夹尚无 Codex 日志", "No Codex logs in this folder")).Style(small)
								}
								if source.Network {
									c.networkPolling(source, busy, save)
								}
								break
							}
						}
					})
				})
			}
			path := ui.NewSignal("")
			entering := ui.NewSignal(false)
			add := func(extra []string) {
				updated := slices.Clone(paths)
				for _, dir := range extra {
					dir = strings.TrimSpace(dir)
					if dir != "" && len(updated) < 32 && !slices.Contains(updated, dir) {
						updated = append(updated, dir)
					}
				}
				if len(updated) > len(paths) {
					save("codex_homes", updated)
				}
			}
			ui.Show(entering.Get, func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					accept := func() { add([]string{path.Peek()}) }
					ui.TextInput(path).OnSubmit(accept).Placeholder(w("文件夹完整路径", "Full path")).Label(w("来源路径", "Folder path")).AutoFocus().Style(flex, s.Height(39), s.Background(paper))
					ui.Button(w("添加", "Add")).Style(selected).Disabled(func() bool { return busy.Get() || strings.TrimSpace(path.Get()) == "" }).OnClick(accept)
					iconButton("close", w("取消", "Cancel"), 32, func() { entering.Set(false) })
				})
			})
			ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Button(w("添加文件夹", "Add folder")).Style(control).Disabled(func() bool { return busy.Get() || entering.Get() || len(paths) >= 32 }).OnClick(func() {
					if runtime.GOOS == "js" {
						entering.Set(true)
						return
					}
					chosen, err := c.chooseSources(paths)
					if err != nil {
						c.status.Set(err.Error())
						return
					}
					add(chosen)
				})
				ui.Button(w("恢复自动发现", "Discover automatically")).Style(control).Disabled(busy.Get).OnClick(func() { save("codex_homes", []string{}) })
				ui.Button(w("刷新索引", "Refresh index")).Style(control).Disabled(busy.Get).OnClick(func() { c.post("/api/refresh", []byte("{}"), nil) })
			})
		})
	}
	snapshots := func() {
		card(w("设备数据", "Device data"), func() {
			label := w("导入快照", "Import")
			ui.Button("").Label(label).Style(selected, s.Padding(0, 12)).OnClick(c.importFile).Children(func() { icon("import", 16, paper); ui.Text(label) })
		}, func() { c.deviceRows(devices, m.phone) })
	}
	ui.Column().Style(flex, s.Height(s.Fill), s.Padding(float32(outer), float32(outer), 0), s.Gap(gap)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Height(50), s.NoShrink(true), s.Gap(10)).Children(func() {
			if m.phone {
				iconButton("left", w("返回概览", "Overview"), 36, func() { c.settings.Set(false) })
			}
			ui.Text(w("设置", "Settings")).Style(s.FontSize(22), s.FontWeight(s.Bold), flex)
		})
		ui.ScrollView().Style(fillY).Children(func() {
			stack := s.Of(s.Gap(gap), s.NoShrink(true), s.PaddingBottom(20))
			if m.stacked {
				ui.Column().Style(stack).Children(func() { general(); c.desktopCard(card); logs(); snapshots() })
			} else {
				ui.Row().Style(stack, s.Align(s.Start)).Children(func() {
					if runtime.GOOS == "js" {
						ui.Column().Style(flex, s.Gap(gap)).Children(func() { general(); snapshots() })
						ui.Column().Style(flex, s.Gap(gap)).Children(logs)
					} else {
						ui.Column().Style(flex, s.Gap(gap)).Children(func() { general(); logs() })
						ui.Column().Style(flex, s.Gap(gap)).Children(func() { c.desktopCard(card); snapshots() })
					}
				})
			}
		})
		ui.Row().Style(s.Align(s.Center), s.Height(36), s.NoShrink(true), s.Gap(6)).Children(func() {
			icon("shield", 14, faded)
			ui.Text(func() string {
				if busy.Get() {
					return w("正在保存…", "Saving…")
				}
				if value := c.status.Get(); len(value) > 8 {
					return value
				}
				return w("只读本地日志 · 按 OpenAI 模型公开 API 价格估算，不代表实际账单。", "Read-only logs · Estimates use public OpenAI API prices and may differ from your bill.")
			}).Style(small, flex).TooltipTruncated()
		})
	})
}

func (c *screen) deviceRows(devices *ui.Signal[*inventory], phone bool) {
	w := c.word
	style := s.Of(control, s.Padding(0, 12), s.Background(s.Hex("#eaf9f3")), s.TextColor(green), s.BorderColor(s.Hex("#b6ded0")))
	row := func(label, kind, code string, count int, remote bool, buttons func()) {
		box := ui.Row().Style(s.Gap(9), s.PaddingTop(18), s.BorderWidth(1, 0, 0, 0), s.BorderColor(edge), s.Align(s.Center))
		if phone {
			box.Style(s.Direction(s.Vertical), s.Align(s.Stretch))
		}
		box.Children(func() {
			info := ui.Column().Style(s.Gap(5))
			if !phone {
				info.Style(flex)
			}
			info.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
					ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Bold), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
					if remote {
						tag(kind, wash, faded, 110)
					} else {
						tag(kind, highlight, green, 110)
					}
				})
				ui.Text(code + " · " + grouped(int64(count)) + w(" 个会话", " sessions")).Style(small).TooltipTruncated()
			})
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(buttons)
		})
	}
	ui.Dynamic(func() {
		data := devices.Get()
		if data == nil {
			return
		}
		n := 0
		for _, count := range data.Counts {
			n += count
		}
		row(cmp.Or(data.Device.Host, data.Device.Label, c.device), w("本机", "Local"), data.Device.Code, n, false, func() {
			for i, label := range []string{w("完整导出", "Full export"), w("脱敏导出", "Redacted")} {
				glyph := "export"
				if i == 1 {
					glyph = "shield"
				}
				b := ui.Button("").Label(label).Style(style).OnClick(func() { c.export(i == 1, data.Device.ExportFilename(i == 1)) }).Children(func() { icon(glyph, 15, green); ui.Text(label) })
				if i == 0 {
					hintFor(b, w("完整快照可能包含会话内容和本机路径。", "Full snapshots can include session text and local paths."))
				}
			}
		})
	})
	for _, r := range c.remotes {
		name := ui.NewSignal(r.Label)
		edit := ui.NewSignal("")
		row(r.Label, w("外部导入", "Imported"), r.Code, r.Count, true, func() {
			for i, label := range []string{w("改名", "Rename"), w("删除", "Delete")} {
				ui.Button(label).Style(style).OnClick(func() { edit.Set([]string{"rename", "delete"}[i]) })
			}
		})
		ui.Dynamic(func() {
			op := edit.Get()
			if op == "" {
				return
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				if op == "rename" {
					ui.TextInput(name).Label(w("设备名称", "Device name")).AutoFocus().Style(flex, s.Height(38), s.Background(paper))
				} else {
					ui.Text(w("删除此设备的快照？", "Delete this snapshot?")).Style(flex, s.FontSize(13), s.TextColor(s.Hex("#b64c4c")))
				}
				ui.Button(w("取消", "Cancel")).Style(control).OnClick(func() { name.Set(r.Label); edit.Set("") })
				ui.Button(w("确认", "Confirm")).Style(selected).Disabled(func() bool { return op == "rename" && (name.Get() == r.Label || strings.TrimSpace(name.Get()) == "") }).OnClick(func() { c.mutate(op, r, strings.TrimSpace(name.Peek())) })
			})
		})
	}
}
