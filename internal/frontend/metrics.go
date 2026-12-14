package frontend

import (
	"cmp"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
	"math"
	"slices"
	"time"
)

// Include silent hours and days. A cumulative curve must stay flat across
// gaps and a partial day must leave room for the hours that have yet to pass.
func buckets(rows []Day, period Period) []Day {
	if len(rows) == 0 {
		return nil
	}
	if period.Start != "" && period.Start == period.End {
		result := make([]Day, 24)
		for i := range result {
			result[i].Date = fmt.Sprintf("%02d:00", i)
		}
		for _, row := range rows {
			t, err := time.Parse(time.RFC3339, row.Date)
			if err != nil {
				continue
			}
			row.Date = result[t.Hour()].Date
			result[t.Hour()] = row
		}
		return result
	}
	lo, hi := period.Start, period.End
	if lo == "" {
		lo = rows[0].Date
		hi = rows[len(rows)-1].Date
	}
	a, err := time.Parse(time.DateOnly, lo)
	b, err2 := time.Parse(time.DateOnly, hi)
	if err != nil || err2 != nil || b.Before(a) {
		return rows
	}
	count := int(b.Unix()-a.Unix())/86400 + 1
	size := (count + 27) / 28
	out := make([]Day, (count+size-1)/size)
	for j := range out {
		out[j].Date = a.AddDate(0, 0, j*size).Format(time.DateOnly)
		if size > 1 {
			out[j].End = a.AddDate(0, 0, min(count, (j+1)*size)-1).Format(time.DateOnly)
		}
	}
	for _, day := range rows {
		if day.Date < lo || day.Date > hi {
			continue
		}
		stamp, err := time.Parse(time.DateOnly, day.Date)
		if err != nil {
			continue
		}
		bucket := &out[(stamp.Unix()-a.Unix())/86400/int64(size)]
		bucket.Cost += day.Cost
		bucket.Usage = bucket.Usage.Add(day.Usage)
		bucket.Count += day.Count
	}
	return out
}

func metricSize(m viewport) (height, gap int) {
	if m.phone {
		return 94, 8
	}
	if !m.dual {
		return 108, 10
	}
	return min(192, max(144, m.height/5)), 14
}

func (c *screen) metrics(sum Summary, m viewport, expanded bool, scroll *ui.ScrollState) {
	w := c.word
	period := c.rangeInfo.Get()
	days := buckets(sum.Days, period)
	models := slices.Clone(sum.Models)
	slices.SortStableFunc(models, func(a, b ModelTotal) int { return cmp.Or(cmp.Compare(b.Cost, a.Cost), cmp.Compare(a.Model, b.Model)) })
	expanded = expanded && len(models) > 0
	h, gutter := metricSize(m)
	pad, top, bottom, num, hero := 24, 20, 20, 36, 72
	space := m.width - 123
	if !m.full {
		pad, num, hero, space = 18, 32, 62, m.width-112
	}
	if !m.dual {
		top, bottom, num, hero = 12, 9, 28, 44
	}
	if m.phone {
		pad, top, bottom, num, hero, space = 13, 11, 9, 26, 34, m.width-24
	}
	if m.phone && m.width < 370 {
		pad = 9
	}
	if m.height < 740 && m.dual {
		top, bottom = 14, 14
	}
	size := float32(space-3*gutter) / 4.91
	if !m.dual {
		size = float32(space-gutter) / 2.4
	}
	costWidth := size * 1.9
	if !m.dual {
		costWidth = size * 1.4
	}
	if expanded && m.dual {
		costWidth = float32(space-12) * .398
	} else if expanded {
		costWidth = float32(space)
	}
	amount := cost(sum.Totals)
	matchWidth := .62
	if m.phone {
		matchWidth = 1
	}
	hero = min(hero, int((float64(costWidth)-2*float64(pad))*matchWidth*1.65/float64(max(1, len(amount)))))
	costCard := func() {
		label := w("按模型查看用量与费用", "Usage and cost by model")
		if expanded {
			label = w("返回用量概览", "Back to usage overview")
		}
		a := ui.Button("").Label(label).Disabled(len(models) == 0).OnClick(func() { c.showModels.Set(!expanded) }).
			Style(c.motion.costEntry(), s.Width(costWidth), s.Height(h), s.NoShrink(true), s.Radius(16), s.BorderWidth(0), s.Justify(s.Start), s.Align(s.Start), s.Padding(float32(top+1), float32(pad+1))).
			Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillGradient(r, ui.LinearGradient{From: s.Hex("#f0fbf6"), To: s.Hex("#e7f8f0"), Angle: 110}, 16)
				if !m.phone && len(days) > 0 && sum.Cost > 0 {
					height := min(85, r.H*.5)
					chart := ui.Rect{X: r.X + r.W*.52 - 10, Y: r.Y + r.H - float32(bottom) - 6 - height, W: r.W*.48 - 16, H: height}
					c.motion.paintCost(p, days, chart)
				}
				if expanded || p.Hovered() {
					modelBorder(p, r, models)
				}
			})
		a.Children(func() {
			sz, gap := 17, 14
			if !m.dual {
				sz, gap = 12, 8
			}
			ui.Column().Style(s.Gap(gap)).Children(func() {
				ui.Text(w("估算费用", "Estimated cost")).Style(s.FontSize(sz), s.TextColor(s.Hex("#063d31")), s.FontWeight(s.Bold))
				ui.Text(func() string {
					if sum.Known == 0 && sum.Count > 0 {
						return w("未知", "Unknown")
					}
					return dollars(c.motion.value(0))
				}).Style(s.FontSize(hero), s.TextColor(s.Hex("#004b39")), s.FontWeight(s.Weight(800)), s.SingleLine(true))
			})
			if sum.Known < sum.Count {
				ui.Text(w("部分估算", "Partial")).Style(small, s.FontSize(10))
			}
		})
	}
	regular := func(kind int) {
		weight := []float32{0, 1, .98, 1.03}[kind]
		panelStyle := s.Of(panel, c.motion.panelEntry(kind), s.Height(h), s.Padding(float32(top), float32(pad), float32(bottom)))
		if !m.dual && kind == 2 {
			panelStyle = s.Of(panelStyle, s.Width(size*1.4))
		} else {
			panelStyle = s.Of(panelStyle, flex, s.Grow(weight))
		}
		ui.Column().Style(panelStyle).Children(func() {
			sz, gap := 15, 14
			if !m.dual {
				sz, gap = 12, 7
			}
			if h <= 156 && m.dual {
				gap = 8
			}
			title := []string{"", w("总用量", "Total usage"), w("会话数", "Sessions"), w("缓存命中率", "Cache hit rate")}[kind]
			if kind == 1 {
				if m.phone && m.width < 450 {
					title = w("总用量", "Usage")
				}
				c.breakdownMenu(title, sum.Usage, sum.Speed, sz, int(size)-2*pad-2)
			} else {
				ui.Text(title).Style(s.FontSize(sz), s.TextColor(ink), s.SingleLine(true), s.FontWeight(s.Medium))
			}
			padding := 6
			if kind == 3 && m.phone {
				padding = 2
			}
			ui.Row().Style(s.Gap(padding), s.MarginTop(gap), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				fs := num
				format := func() string {
					n := c.motion.value(kind)
					switch kind {
					case 1:
						return compact(int64(math.Round(n)))
					case 2:
						return grouped(int64(math.Round(n)))
					default:
						if sum.Usage.Input == 0 {
							return "—"
						}
						return percent(n)
					}
				}
				if m.dual && size < 225 {
					fs = min(fs, 29)
				}
				if m.phone && m.width < 370 {
					fs = 22
				}
				if kind == 3 {
					// Both gaps, the card border and the ring share this row with a
					// percentage of up to five characters (including the decimal).
					space := int(size) - 2*(pad+padding+1) - ringDiameter(m)
					fs = min(fs, max(13, int(float64(space)/3.3)))
				}
				if kind == 2 && len(grouped(int64(sum.Count))) > 5 {
					fs = fs * 5 / len(grouped(int64(sum.Count)))
				}
				number := ui.Text(format).Style(s.FontSize(fs), s.FontWeight(s.Bold), s.TextColor(s.Hex("#082e34")), s.SingleLine(true))
				if kind == 1 {
					hintFor(number.Focusable(), grouped(sum.Usage.Total))
					if size > 234 || !m.dual && !m.phone {
						ui.Text("tokens").Style(s.FontSize(13), s.MarginTop(12))
					}
				} else {
					spacer()
					c.ring(kind, sum, m)
				}
			})
			spacer()
			if kind == 1 {
				if m.phone {
					ui.Text("tokens").Style(s.FontSize(11))
				} else {
					barHeight := min(40, h-top-bottom-num-gap-32)
					if !m.dual {
						barHeight = 23
					}
					c.dailyBars(days, period.Start, max(14, barHeight))
				}
			} else if kind == 2 {
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
					for i, title := range []string{w("主会话", "Main"), w("子代理", "Agents")} {
						if i > 0 {
							spacer()
						}
						dot([]s.Color{mint, lilac}[i])
						ui.Text(title).Style(small, s.FontSize(10))
						ui.Text(grouped(int64([]int{sum.Main, sum.Agents}[i]))).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Hex("#082e34")))
					}
				})
			} else if m.dual {
				ui.Text(fmt.Sprintf(w("缓存 %s / 输入 %s", "Cached %s / In %s"), compact(sum.Usage.Cached), compact(sum.Usage.Input))).Style(small, s.FontSize(10)).TooltipTruncated()
			}
		})
	}
	row := func(content func()) { ui.Row().Style(s.Height(h), s.Gap(gutter), s.NoShrink(true)).Children(content) }
	if !m.dual {
		row(func() {
			costCard()
			if !expanded {
				regular(1)
			}
		})
		ui.Box().Style(s.Height(gutter), s.NoShrink(true))
		if expanded {
			c.modelCards(models, modelGridFor(m, h, len(models)), scroll)
		} else {
			row(func() { regular(2); regular(3) })
		}
	} else {
		row(func() {
			costCard()
			if expanded {
				c.modelCards(models, modelGridFor(m, h, len(models)), scroll)
			} else {
				regular(1)
				regular(2)
				regular(3)
			}
		})
	}
}

func (c *screen) breakdownMenu(label string, u Usage, speed Speed, sz, available int) {
	w := c.word
	open := ui.NewSignal(false)
	var anchor ui.Element
	ui.Row().Style(s.Align(s.Center), s.NoShrink(true)).Children(func() {
		tps := speedLabel(speed)
		font := min(12, sz-1)
		// Keep both the speed and its unit visible on small cards.
		compact := available < 60+len([]rune(tps))*7
		if compact {
			font = 10
		}
		anchor = ui.Button("").Label(label).Style(control, s.Height(sz+5), s.Padding(0), s.BorderWidth(0), s.Gap(7)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			ui.Text(label).Style(s.FontSize(sz), s.FontWeight(s.Medium))
			if !compact {
				icon("down", 13, faded)
			}
		})
		spacer()
		hintFor(ui.Text(tps).Focusable().Style(small, s.FontWeight(s.Medium), s.FontSize(font), s.NoShrink(true)), c.speedHint(speed))
	})
	ui.Popover(anchor, open, func(box ui.Element) {
		box.Style(panel, s.Width(232), s.Padding(15), s.Gap(14))
		for i, name := range []string{w("输入", "Input"), w("缓存输入", "Cached input"), w("缓存写入", "Cache writes"), w("输出", "Output"), w("其中推理", "Reasoning")} {
			ui.Row().Style(s.Gap(10)).Children(func() {
				ui.Text(name).Style(small, flex)
				ui.Text(grouped([]int64{u.Input, u.Cached, u.Write, u.Output, u.Reason}[i])).Style(s.FontWeight(s.Semibold), s.FontSize(12))
			})
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 10, EdgeMargin: 9})
}

type modelGrid struct {
	cols, gap, height, card, visible int
	stacked, beside                  bool
}

// Subtract the gap before dividing. Rounding each card independently
// can place the last border just outside the scroll viewport.
func modelGridFor(m viewport, hero, n int) modelGrid {
	g := modelGrid{cols: 3, gap: 10, height: hero, visible: 2}
	if m.dual {
		g.beside = true
		g.card = (hero - g.gap) / 2
		return g
	}
	// In the stacked layout reserve room for the filters and the list.
	// Scroll by whole rows instead of cutting off part of the next row.
	reserved := 350
	if m.phone {
		reserved = 466
	}
	if m.width <= 600 {
		g.cols, g.gap, g.stacked = 2, 8, true
	}
	rows := (n + g.cols - 1) / g.cols
	available := max(84, m.height-hero-reserved)
	g.visible = max(1, min(rows, 3, (available+g.gap)/(76+g.gap)))
	g.card = min(84, (available+g.gap)/g.visible-g.gap)
	g.height = g.card*g.visible + g.gap*(g.visible-1)
	return g
}

func (c *screen) modelCards(rows []ModelTotal, g modelGrid, scroll *ui.ScrollState) {
	var frame ui.Element
	if len(rows) > g.cols*g.visible {
		frame = ui.ScrollView().TrackScroll(scroll)
	} else {
		frame = ui.Column()
	}
	frame.Style(c.motion.modelEntry(), s.Height(g.height), s.NoShrink(true), s.MinWidth(0))
	if g.beside {
		frame.Style(flex)
	}
	frame.Children(func() {
		ui.Column().Style(s.Gap(g.gap), s.NoShrink(true)).Children(func() {
			for j := 0; j < len(rows); j += g.cols {
				ui.Row().Style(s.Height(g.card), s.Gap(g.gap), s.NoShrink(true)).Children(func() {
					for i := range g.cols {
						if i+j >= len(rows) {
							spacer()
							continue
						}
						row := rows[i+j]
						price := dollars(row.Cost)
						if !row.Complete {
							if row.Cost == 0 {
								price = c.word("未知", "Unknown")
							} else {
								price += " *"
							}
						}
						pad, gap, font := float32(7), 6, 22
						if g.stacked {
							pad, gap, font = 5, 3, 19
						}
						ui.Column().Style(panel, flex, s.Height(g.card), s.Radius(12), s.Padding(pad, 10), s.Justify(s.Center), s.Gap(gap)).Children(func() {
							ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
								dot(modelColor(row.Model))
								ui.Text(row.Model).Style(small, flex, s.FontWeight(s.Medium)).TooltipTruncated()
							})
							values := ui.Row().Style(s.Gap(6), s.Align(s.Center))
							if g.stacked {
								values.Style(s.Direction(s.Vertical), s.Align(s.Start), s.Gap(1))
							}
							values.Children(func() {
								hintFor(ui.Text(price).Style(s.FontSize(font), s.SingleLine(true), s.FontWeight(s.Bold), s.TextColor(s.Hex("#082e34"))), priceText(row.Cost))
								if !g.stacked {
									spacer()
								}
								hintFor(ui.Text(compact(row.Usage.Total)).Style(s.FontSize(12), s.SingleLine(true)), grouped(row.Usage.Total)+" tokens")
							})
						})
					}
				})
			}
		})
	})
}

func area(p *ui.Painter, line *ui.Path, r ui.Rect) {
	p.StrokePath(line, 2.3, mint)
	line.LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close()
	p.FillPathGradient(line, ui.LinearGradient{From: s.RGBA(0, 166, 111, .22), To: s.RGBA(0, 166, 111, .01), Angle: 180})
}
func dot(col s.Color) {
	ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(col), s.NoShrink(true))
}
