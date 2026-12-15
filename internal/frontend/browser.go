package frontend

import (
	"cmp"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
	"strings"
	"time"
)

func (c *screen) relative(t string) string {
	stamp, err := time.Parse(time.RFC3339Nano, t)
	if err != nil {
		return ""
	}
	age := time.Since(stamp)
	if age < time.Minute {
		return c.word("刚刚", "Just now")
	}
	for _, u := range []struct {
		stop, step time.Duration
		unit       string
	}{
		{time.Hour, time.Minute, c.word("分钟", "min")}, {48 * time.Hour, time.Hour, c.word("小时", "h")},
		{30 * 24 * time.Hour, 24 * time.Hour, c.word("天", "d")}, {365 * 24 * time.Hour, 30 * 24 * time.Hour, c.word("个月", "mo")},
	} {
		if age < u.stop {
			return fmt.Sprintf("%d %s", age/u.step, u.unit)
		}
	}
	return fmt.Sprintf("%d %s", age/(365*24*time.Hour), c.word("年", "y"))
}
func (c *screen) timestamp(t string) {
	hintFor(ui.Text(c.relative(t)).Style(small, s.FontSize(11), s.NoShrink(true)), c.at(t, "2006-01-02 15:04:05"))
}
func tag(text string, bg, fg s.Color, limit int) {
	tagText(text, bg, fg, limit).TooltipTruncated()
}
func tagText(text string, bg, fg s.Color, limit int) ui.Element {
	return ui.Text(text).Style(small, s.FontSize(11), s.Padding(2, 6), s.Radius(5), s.MaxWidth(limit), s.Background(bg), s.TextColor(fg))
}
func (c *screen) archiveTag(source string, phone bool) {
	if source != "archived" {
		return
	}
	font, pad, h := 11, 6, 20
	if phone {
		font, pad, h = 9, 4, 18
	}
	ui.Row().Style(s.NoShrink(true), s.Height(h), s.Align(s.Center), s.Padding(0, float32(pad)), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Hex("#e3b887")), s.Background(s.Hex("#fff6ec"))).Children(func() {
		ui.Text(c.word("归档", "Archived")).Style(small, s.FontSize(font), s.TextColor(s.Hex("#b85f18")))
	})
}
func serviceTierLabel(tier string) string {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "priority", "fast":
		return "Fast"
	case "ultrafast":
		return "Ultrafast"
	}
	return ""
}

func serviceTierTag(label string) {
	if label == "" {
		return
	}
	font, pad, h := 11, 6, 24
	if ui.Current().Size().Peek().Width <= 760 {
		font, pad, h = 10, 4, 22
	}
	fg := s.Hex("#95600b")
	ui.Row().Style(s.NoShrink(true), s.Height(h), s.Align(s.Center), s.Gap(3), s.Padding(2, float32(pad)), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Hex("#eadbb9")), s.Background(s.Hex("#fff7e6"))).Children(func() {
		icon("lightning", 12, fg)
		ui.Text(label).Style(small, s.FontSize(font), s.TextColor(fg))
	})
}

func (c *screen) sessionTags(row *Session, limit int) {
	c.modelTag(cmp.Or(strings.Join(row.Models, ", "), row.Model), row.Effort, false, limit)
	serviceTierTag(serviceTierLabel(row.Tier))
}

func (c *screen) modelTag(models, efforts string, mixed bool, limit int) {
	ui.Row().Style(s.Align(s.Center), s.Background(wash), s.Radius(6), s.BorderWidth(1), s.BorderColor(edge), s.Padding(2, 3, 2, 7), s.Height(24), s.Gap(6), s.MaxWidth(limit)).Children(func() {
		label := cmp.Or(models, c.word("未知", "Unknown"))
		model := ui.Text(label).Style(small, s.FontSize(11), s.MinWidth(0))
		hintIfTruncated(model.Focusable(), label)
		if mixed {
			hintFor(tagText(c.word("混合", "Mixed"), edge, faded, 63).Style(s.NoShrink(true)).Focusable(), efforts)
		} else {
			tagText(cmp.Or(efforts, c.word("未知", "Unknown")), edge, faded, 63).Style(s.NoShrink(true)).TooltipTruncated()
		}
	})
}
func (c *screen) roleTag(r *Session) {
	if r.Agent {
		tag(c.word("子代理", "Subagent"), s.Hex("#f1eefa"), s.Hex("#6b5b94"), 83)
	} else {
		tag(c.word("主会话", "Main thread"), edge, faded, 92)
	}
}
func (c *screen) sortControl(narrow bool) {
	w := c.word
	keys := []string{"updated", "cost", "tokens", "title"}
	labels := []string{w("最近更新", "Updated"), w("估算费用", "Cost"), w("用量", "Tokens"), w("名称", "Name")}
	ui.Row().Style(s.Height(37), s.Align(s.Center), s.Radius(9), s.BorderColor(edge), s.BorderWidth(1)).Children(func() {
		ui.Dynamic(func() {
			glyph, hint := "sort-descending", w("降序排列", "Descending")
			if c.ascending.Get() {
				glyph, hint = "sort-ascending", w("升序排列", "Ascending")
			}
			hintFor(ui.Button("").Label(hint), hint).Style(control, s.Width(32), s.Height(34), s.Padding(0), s.BorderWidth(0)).OnClick(func() { c.ascending.Set(!c.ascending.Peek()); c.reload(false) }).Children(func() { icon(glyph, 18, ink) })
		})
		sortButton := ui.Button("").Label(w("排序方式", "Sort by")).Style(control, s.Height(34), s.Padding(0, 7, 0, 2), s.Gap(4), s.BorderWidth(0)).Children(func() {
			ui.Text(func() string {
				for i, key := range keys {
					if c.sort.Get() == key {
						return labels[i]
					}
				}
				return labels[0]
			}).Style(s.Width(func() int {
				if narrow {
					return 55
				}
				return 74
			}()), s.FontSize(12), s.SingleLine(true))
			icon("down", 14, faded)
		})
		choiceMenu(sortButton, keys, labels, c.sort.Peek, func(key string) {
			if c.sort.Peek() != key {
				c.sort.Set(key)
				c.reload(false)
			}
		})
	})
}

func (c *screen) scrollTop() {
	if c.list != nil && len(c.rows.Peek()) > 0 {
		c.list.ScrollTo(0, s.Start)
	}
}
func (c *screen) browser(m viewport) {
	narrow, wide := m.phone, m.dual
	w := c.word
	pad, h, weight := 12, 62, 1.116
	if narrow {
		pad = 7
		h = 56
	}
	if !wide {
		weight = 1
	}
	ui.Column().Style(panel, flex, s.Grow(float32(weight)), s.MinHeight(0), s.Height(s.Fill), s.Padding(0, float32(pad), 9)).Children(func() {
		title := func() {
			sz := 18
			if narrow {
				sz = 16
			}
			ui.Text(w("会话用量", "Usage")).Style(s.FontSize(sz), s.FontWeight(s.Bold), s.TextColor(s.Hex("#08151f")), s.SingleLine(true), s.NoShrink(true))
			ui.Text(func() string {
				f := w("%s 个项目", "%s projects")
				if c.mode.Get() == "sessions" {
					f = w("%s 个会话", "%s sessions")
				}
				return fmt.Sprintf(f, grouped(int64(c.total.Get())))
			}).Style(small, s.FontSize(11), flex)
		}
		actions := func() {
			if m.width >= 1290 || !wide && !narrow {
				dot(mint)
				ui.Text(func() string { return w("已更新 ", "Updated ") + c.status.Get() }).Style(small, s.FontSize(11), s.MaxWidth(110)).TooltipTruncated()
			}
			c.sortControl(narrow)
			if narrow {
				spacer()
			}
			ui.Row().Style(panel, s.Radius(9), s.Height(37), s.Padding(3), s.Background(wash), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Dynamic(func() {
					for i, key := range []string{"projects", "sessions"} {
						label := []string{w("按项目", "Projects"), w("按会话", "Sessions")}[i]
						padding := 13
						if narrow || m.width < 1250 {
							padding = 8
						}
						st := s.Of(control, s.Padding(0, float32(padding)), s.Height(29), s.BorderWidth(0), s.Radius(6), s.FontSize(12), s.Background(wash), s.TextColor(faded))
						if key == c.mode.Get() {
							st = s.Of(st, s.Background(paper), s.FontWeight(s.Bold), s.TextColor(green), s.Shadow(s.BoxShadow{Blur: 4, Y: 1, Color: s.RGBA(0, 20, 50, .10)}))
						}
						ui.Button(label).Style(st).OnClick(func() {
							if c.mode.Peek() != key {
								c.scrollTop()
								c.mode.Set(key)
								c.reload(false)
							}
						})
					}
				})
			})
		}
		if narrow {
			ui.Row().Style(s.Gap(8), s.Height(46), s.Padding(0, 6), s.Align(s.Center), s.NoShrink(true)).Children(title)
			ui.Row().Style(s.Gap(6), s.Height(47), s.Padding(0, 6, 10), s.Align(s.Center), s.NoShrink(true)).Children(actions)
		} else {
			ui.Row().Style(s.Gap(10), s.Height(64), s.Align(s.Center), s.Padding(16, 10, 10), s.NoShrink(true)).Children(func() { title(); actions() })
		}
		widths := [3]int{96, 100, 74}
		if wide && m.width < 1280 {
			widths = [3]int{79, 79, 63}
		}
		if narrow {
			widths = [3]int{55, 61, 46}
			if m.width < 370 {
				widths = [3]int{51, 53, 40}
			}
		}
		margin := 16
		if narrow {
			margin = 6
		}
		ui.Row().Style(s.Height(30), s.NoShrink(true), s.Align(s.Center), s.Padding(0, float32(margin))).Children(func() {
			ui.Text(w("会话", "Session")).Style(small, flex, s.FontSize(11))
			usage := w("用量（tokens）", "Usage (tokens)")
			if narrow {
				usage = w("总用量", "Tokens")
			}
			for i, label := range []string{usage, w("估算费用", "Est. cost"), w("缓存命中", "Cache hit")} {
				if widths[i] == 0 {
					continue
				}
				if i == 2 {
					if narrow {
						label = w("命中率", "Hit")
						if m.width >= 385 {
							label = w("缓存命中", "Hit")
						}
					}
					ui.Text(label).Style(small, s.Width(widths[i]), s.FontSize(11), s.TextAlign(s.End))
					continue
				}
				key := []string{"tokens", "cost"}[i]
				ui.Button(func() string {
					if c.sort.Get() != key {
						return label
					}
					if c.ascending.Get() {
						return label + " ↑"
					}
					return label + " ↓"
				}).Style(control, small, s.FontSize(11), s.Width(widths[i]), s.Height(26), s.Justify(s.End), s.Padding(0), s.BorderWidth(0)).OnClick(func() {
					if c.sort.Peek() == key {
						c.ascending.Set(!c.ascending.Peek())
					} else {
						c.sort.Set(key)
						c.ascending.Set(false)
					}
					c.reload(false)
				})
			}
		})
		ui.Show(func() bool { return len(c.rows.Get()) == 0 }, func() {
			ui.Column().Style(fillY, s.Gap(13), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				icon("search", 28, faded)
				ui.Text(w("没有匹配的会话", "No matching sessions")).Style(s.FontWeight(s.Bold))
				ui.Text(c.status).Style(small)
				action(w("查看日志来源", "Log sources"), false, func() { c.settings.Set(true) })
			})
		}, func() {
			chosen := ui.NewSignal("")
			c.list = ui.List(c.rows, func(r item) string { return r.ID }, func(r item, _ ui.ListRow) {
				if r.pending != nil {
					c.ensureGroup(r.pending)
				}
				if r.Action == "projects" {
					c.host.Post(c.fetchMoreProjects)
				}
				if r.Action == "loading" {
					ui.Text(r.Title).Style(small, s.Height(34), s.Padding(7, 24))
					return
				}
				if r.Action == "projects" || r.Action == "more" || r.Action == "less" || r.Action == "retry" {
					ui.Row().Style(s.Width(s.Fill), s.Height(h), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Button(r.Title).Style(control, small).Disabled(r.Disabled).OnClick(func() { c.act(r) })
					})
					return
				}
				if r.Action == "project" {
					h := 56
					if narrow {
						h = 48
					}
					c.sessionRow(r, false, narrow, widths, h, margin)
					return
				}
				ui.DynamicOn(func() bool { return r.Action == "detail" && c.chosen.Get() == r.Key }, func(active bool) { c.sessionRow(r, active, narrow, widths, h, margin) })
			}).EstimatedRowHeight(float32(h)).RowStyle(s.Padding(0)).Select(chosen).OnActivate(c.act).RowLabel(func(r item) string { return r.Title }).Label(w("会话列表", "Sessions")).Style(fillY)
		})
		ui.Show(func() bool { return c.mode.Get() == "sessions" && c.total.Get() > 100 }, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(5, 7, 0), s.NoShrink(true)).Children(func() {
				ui.Text(func() string {
					return fmt.Sprintf("%d – %d  /  %d", c.offset.Get()+1, min(c.offset.Get()+100, c.total.Get()), c.total.Get())
				}).Style(small, flex)
				for _, step := range []int{-100, 100} {
					name, label := "left", w("上一页", "Previous page")
					if step > 0 {
						name, label = "chevron", w("下一页", "Next page")
					}
					iconButton(name, label, 31, func() { c.scrollTop(); c.offset.Set(c.offset.Peek() + step); c.fetch(false, false) }).Disabled(func() bool { return c.offset.Get()+step < 0 || c.offset.Get()+step >= c.total.Get() })
				}
			})
		})
	})
}
func (c *screen) sessionRow(r item, active, narrow bool, widths [3]int, h, margin int) {
	w := c.word
	project, group := r.Action == "project", r.Action == "children"
	step, extra := 32, 12*r.agentDepth
	if narrow {
		step, extra = 12, 5*min(r.agentDepth, 2)
	}
	indent := step*r.Level + extra
	// Leave room for the title when the two dashboard panels are just visible.
	width := c.host.Size().Peek().Width
	compactAgent := extra > 0 && width > 1100 && width < 1280
	bg := paper
	if project && r.Open {
		bg = s.Hex("#fafcfe")
	}
	if active {
		bg = highlight
	}
	ui.Button("").Label(r.Title).OnClick(func() { c.act(r) }).Style(control, s.Width(s.Fill), s.Height(s.Auto), s.MinHeight(h), s.Padding(5, float32(margin), 5, float32(indent+margin-3)), s.Radius(9), s.Gap(0), s.Justify(s.Start), s.BorderWidth(0), s.Background(bg), s.Pressed(s.Background(s.Hex("#dcf4ed")))).
		Draw(func(p *ui.Painter, rect ui.Rect) {
			x, y := rect.X, rect.Y+rect.H/2
			start := x + float32(indent)
			trunk := x + float32(step+margin-5)
			if narrow {
				trunk = x + float32(step)
			}
			wire := s.Hex("#d0e1ee")
			p.Line(start+5, rect.Y+rect.H-1, x+rect.W-7, rect.Y+rect.H-1, 1, hair)
			if active {
				p.Fill(ui.Rect{X: rect.X, Y: rect.Y + 1, W: 4, H: rect.H - 2}, mint, 2)
			}
			if project && r.Open {
				p.Line(trunk, y+11, trunk, rect.Y+rect.H, 1, wire)
			}
			if r.Level > 0 {
				if !r.Last {
					p.Line(trunk, rect.Y, trunk, rect.Y+rect.H, 1, wire)
				}
				if r.Level == 1 || !r.Last {
					if r.Level == 1 && !group {
						branch(p, trunk, rect, wire, 12)
					} else if r.Level == 1 {
						p.Line(trunk, rect.Y, trunk, y-8, 1, wire)
					}
				}
				if group && r.Open {
					p.Line(trunk+float32(step), y+11, trunk+float32(step), rect.Y+rect.H, 1, wire)
				}
				if r.Level == 2 {
					x := trunk + float32(step)
					length := 12
					if narrow {
						length = 8
					}
					branch(p, x, rect, wire, float32(length+extra))
					if !r.EndGroup {
						p.Line(x, y-8, x, rect.Y+rect.H, 1, wire)
					}
				}
			}
		}).Children(func() {
		if project || group {
			arrow := "chevron"
			if r.Open {
				arrow = "down"
			}
			icon(arrow, 14, faded)
		} else if r.Level > 0 {
			if !narrow {
				gap(14)
			} else if r.Level == 2 {
				gap(8)
			}
		}
		if !narrow || project || width >= 385 {
			gap(3)
			if project {
				icon("folder", 18, green)
			} else {
				icon("message", 18, faded)
			}
			gap(9)
		}
		ui.Column().Style(flex, s.Gap(4)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				fs := 14
				weight := s.Regular
				if project {
					fs = 15
					weight = s.Bold
				}
				if active || group {
					weight = s.Semibold
				}
				if narrow {
					fs = 12
					if project {
						fs = 13
					}
				}
				if !project && r.Level > 0 {
					c.archiveTag(r.Session.Source, narrow)
				}
				ui.Text(r.Title).Style(flex, s.FontSize(fs), s.FontWeight(weight), s.TextColor(s.Hex("#08151f")), s.SingleLine(true)).TooltipTruncated()
				if project && r.Env != "" && (len(c.sources) > 1 || len(c.remotes) > 0) && (!narrow || width >= 385) {
					limit := 103
					if narrow {
						limit = 75
					}
					tag(r.Env, s.Hex("#f0f6ff"), s.Hex("#3968ae"), limit)
				}
				if !narrow && !project && !compactAgent {
					if r.Level == 2 {
						c.roleTag(r.Session)
					}
					c.timestamp(r.Activity)
				}
			})
			if group {
				ui.Text(fmt.Sprintf(w("主会话 + %d 子代理", "Main + %d agents"), r.Total.Agents)).Style(small, s.FontSize(11))
				if narrow && r.Activity != "" {
					c.timestamp(r.Activity)
				}
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Wrap(r.Level > 0)).Children(func() {
				switch {
				case project:
					ui.Text(fmt.Sprintf(w("%s 个会话", "%s sessions"), grouped(int64(r.Total.Count)))).Style(small, s.FontSize(11))
					if !narrow || width >= 385 {
						c.timestamp(r.Activity)
					}
				case group:
					c.modelTag(r.group.models, r.group.efforts, r.group.mixed, 244)
					if r.group.tiers[0] != "" {
						ui.Row().Style(s.Gap(5), s.Wrap(true)).Children(func() {
							for _, label := range r.group.tiers {
								serviceTierTag(label)
							}
						})
					}
				default:
					if r.Level == 0 {
						if !narrow && (len(c.sources) > 1 || r.Session.Remote) {
							tag(r.Session.Env, s.Hex("#f0f6ff"), s.Hex("#3968ae"), 83)
						}
						c.archiveTag(r.Session.Source, narrow)
						ui.Text(r.Session.Project).Style(small, flex).TooltipTruncated()
						if r.Session.Agent {
							c.roleTag(r.Session)
						}
					} else {
						if (narrow || compactAgent) && r.Level == 2 {
							c.roleTag(r.Session)
						}
						if compactAgent {
							c.timestamp(r.Activity)
						}
						c.sessionTags(r.Session, 198)
					}
				}
			})
		})
		tips := [3]string{usageHint(r.Total), fmt.Sprintf("$%.6f", r.Total.Cost), fmt.Sprintf("%s %s / %s %s", w("缓存", "Cached"), grouped(r.Total.Usage.Cached), w("输入", "In"), grouped(r.Total.Usage.Input))}
		if r.Total.Known < r.Total.Count {
			tips[1] = w("部分会话没有可用价格", "Some sessions are unpriced")
		}
		for i, v := range []string{compact(r.Total.Usage.Total), cost(r.Total), hit(r.Total.Usage)} {
			if widths[i] == 0 {
				continue
			}
			sz := 13
			if narrow {
				sz = 10
			}
			if i == 1 && !narrow {
				sz = 14
			}
			if len(v) > 8 && narrow {
				sz = 10
			}
			weight := s.Medium
			if i == 1 {
				weight = s.Bold
			}
			rightHintCell(v, tips[i], s.Width(widths[i]), s.FontSize(sz), s.FontWeight(weight), s.TextColor([]s.Color{ink, green, hitColor(r.Total.Usage)}[i]))
		}
	})
}
func branch(p *ui.Painter, x float32, r ui.Rect, col s.Color, length float32) {
	y := r.Y + r.H/2
	var line ui.Path
	line.MoveTo(x, r.Y).LineTo(x, y-8).QuadTo(x, y, x+8, y).LineTo(x+length, y)
	p.StrokePath(&line, 1, col)
}
