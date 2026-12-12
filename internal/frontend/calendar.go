package frontend

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

// A single 5.6 s gradient spans the whole week.
// Sample at shared cell edges so it travels continuously across the grid,
// including the half-width bands underneath the selected endpoints.
var rangeBase = s.Hex("#dff7ec")
var rangePeak = s.Hex("#bfe8d2")

func rangeColor(x float32) s.Color {
	if x < 0 {
		x++
	}
	if x >= 1 {
		x--
	}
	switch {
	case x <= .15 || x >= .55:
		return rangeBase
	case x < .35:
		return rangeBase.Mix(rangePeak, (x-.15)/.20)
	default:
		return rangePeak.Mix(rangeBase, (x-.35)/.20)
	}
}
func paintRange(p *ui.Painter, r ui.Rect, col int, first, last bool) {
	left, right := float32(col), float32(col+1)
	if first {
		r.X += r.W / 2
		r.W /= 2
		left += .5
	}
	if last {
		r.W /= 2
		right -= .5
	}
	if p.ReduceMotion() {
		p.Fill(r, rangeBase, 0)
		return
	}
	const period = 5600
	phase := float32(p.Now().UnixMilli()%period) / period
	p.FillGradient(r, ui.LinearGradient{Angle: 90, From: rangeColor(left/7 - phase), To: rangeColor(right/7 - phase)}, 0)
	p.AnimationFrameRate(30)
}

type daySelection struct {
	inRange, first, last bool
}

func (d daySelection) endpoint() bool { return d.first || d.last }

func selectionOn(day, start, end time.Time) daySelection {
	if start.IsZero() || end.IsZero() || day.Before(start) || day.After(end) {
		return daySelection{}
	}
	return daySelection{inRange: true, first: day == start, last: day == end}
}

func calendarDayButton(height, col int, selection func() daySelection) ui.Element {
	// Only the inset shape changes on hover and press. Keep the grid lines
	// and margins independent of the rectangular button's hit area.
	b := ui.ButtonBase().Style(flex, s.Height(height), s.Background(paper), s.BorderWidth(.5), s.BorderColor(hair),
		s.FocusVisible(s.BorderWidth(1.5), s.BorderColor(mint)))
	// Draw is cached. A single day becoming a range endpoint keeps the
	// same text and foreground, but needs a new connection to its neighbour.
	ui.Watch(selection, func(_, _ daySelection) { b.Repaint() })
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		day := selection()
		hover := p.Hovered()
		if !day.inRange && !hover {
			return
		}
		r.Y += 3
		r.H -= 6
		if day.inRange && !(day.first && day.last) {
			paintRange(p, r, col, day.first, day.last)
		}
		if day.endpoint() || hover {
			inset := min(float32(7), r.W*.08)
			r.X += inset
			r.W -= inset * 2
			color := mint
			if hover {
				color = green
				if p.Pressed() {
					color = s.Hex("#004b39")
				}
			}
			p.Fill(r, color, 10)
		}
	})
}

// Calendar days are wall dates. Convert today from the chosen time zone
// once, then use UTC civil dates for arithmetic across DST transitions.
func preset(today time.Time, key string) (time.Time, time.Time) {
	switch key {
	case "7d":
		return today.AddDate(0, 0, -6), today
	case "30d":
		return today.AddDate(0, 0, -29), today
	case "week":
		first := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
		return first, today
	case "month":
		first := today.AddDate(0, 0, 1-today.Day())
		return first, today
	case "all":
		return time.Time{}, time.Time{}
	}
	return today, today
}
func parseDay(text string) time.Time {
	day, _ := time.Parse(time.DateOnly, strings.ReplaceAll(strings.TrimSpace(text), "/", "-"))
	return day
}
func dayText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006/01/02")
}
func orderedDays(a, b time.Time) (time.Time, time.Time) {
	if a.After(b) {
		return b, a
	}
	return a, b
}

// Arrow keys move the date under focus without changing the draft.
func moveDay(day time.Time, key ui.Key) (time.Time, bool) {
	delta := 0
	switch key {
	case ui.KeyLeft:
		delta = -1
	case ui.KeyRight:
		delta = 1
	case ui.KeyUp:
		delta = -7
	case ui.KeyDown:
		delta = 7
	case ui.KeyHome:
		delta = -(int(day.Weekday()) + 6) % 7
	case ui.KeyEnd:
		delta = 6 - (int(day.Weekday())+6)%7
	case ui.KeyPageUp:
		return day.AddDate(0, -1, 1-day.Day()), true
	case ui.KeyPageDown:
		return day.AddDate(0, 1, 1-day.Day()), true
	default:
		return day, false
	}
	return day.AddDate(0, 0, delta), true
}

func (c *screen) calendarBox(anchor ui.Element, phone bool) {
	ui.DialogBase(c.dates, func(back, box ui.Element) {
		bounds := c.host.Size().Peek()
		back.Style(s.Background(s.RGBA(20, 52, 52, .20)))
		if !phone {
			r := anchor.Bounds()
			top := min(r.Y+r.H+8, max(float32(12), bounds.Height-560))
			back.Style(s.Justify(s.Start), s.Align(s.End), s.Padding(top, max(float32(12), bounds.Width-r.X-r.W), 0, 0))
		}
		c.calendar(box, phone)
	})
}
func monthWeeks(start time.Time) int {
	offset := (int(start.Weekday()) + 6) % 7
	count := start.AddDate(0, 1, -1).Day()
	return (offset + count + 6) / 7
}
func (c *screen) calendar(box ui.Element, phone bool) {
	w := c.word
	loc, err := time.LoadLocation(c.preferences.Zone)
	if err != nil {
		loc = time.Local
	}
	today := parseDay(time.Now().In(loc).Format(time.DateOnly))
	period := c.rangeInfo.Peek()
	from, to := parseDay(period.Start), parseDay(period.End)
	if period.Key == "" {
		period.Key = c.period.Peek()
		from, to = preset(today, period.Key)
	}
	if from.IsZero() {
		from = today
	}
	if to.IsZero() {
		to = from
	}
	visible := from
	daily := ui.NewSignalFunc(map[string]Day{}, nil)
	month := ui.NewSignal(visible.AddDate(0, 0, 1-visible.Day()))
	draft := ui.NewSignal(period.Key)
	start, end := ui.NewSignal(dayText(from)), ui.NewSignal(dayText(to))
	startDay := ui.NewMemo(func() time.Time { return parseDay(start.Get()) })
	endDay := ui.NewMemo(func() time.Time { return parseDay(end.Get()) })
	var first time.Time
	focusAfterMove := visible
	choose := func(key string) {
		first = time.Time{}
		draft.Set(key)
		if key == "custom" {
			return
		}
		a, b := preset(today, key)
		if key == "all" {
			a, b = today, today
			for date := range daily.Peek() {
				if v := parseDay(date); !v.IsZero() && v.Before(a) {
					a = v
				}
			}
		}
		start.Set(dayText(a))
		end.Set(dayText(b))
		if !a.IsZero() {
			month.Set(a.AddDate(0, 0, 1-a.Day()))
		}
	}
	valid := func() bool {
		a, b := startDay.Get(), endDay.Get()
		return !a.IsZero() && !b.IsZero() && !b.Before(a)
	}
	apply := func() {
		if !valid() {
			return
		}
		key := draft.Peek()
		a, b := parseDay(start.Peek()), parseDay(end.Peek())
		if key == "custom" {
			c.params.Set("start", a.Format(time.DateOnly))
			c.params.Set("end", b.Format(time.DateOnly))
		} else {
			c.params.Del("start")
			c.params.Del("end")
		}
		c.dates.Set(false)
		c.period.Set(key)
		c.reload(false)
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	ui.OnCleanup(stop)
	params := url.Values{"timezone": {c.preferences.Zone}}
	go func() {
		var response struct {
			Days []Day `json:"daily_usage"`
		}
		if c.request(ctx, "/api/daily-usage?"+params.Encode(), nil, &response) != nil {
			return
		}
		byDate := map[string]Day{}
		for _, d := range response.Days {
			byDate[d.Date] = d
		}
		c.host.Post(func() {
			if ctx.Err() == nil {
				daily.Set(byDate)
			}
		})
	}()
	bounds := c.host.Size().Peek()
	width := min(float32(712), bounds.Width-24)
	dayHeight := 55
	if phone {
		dayHeight = 43
	}
	height := func() float32 {
		weeks := monthWeeks(month.Get())
		if phone {
			return min(float32(395+dayHeight*weeks), bounds.Height-24)
		}
		return min(float32(298+dayHeight*weeks), max(float32(180), bounds.Height-96))
	}
	box.Style(panel, s.Width(width), s.Height(height), s.Padding(0), s.Gap(0), s.Shadow(s.BoxShadow{Y: 9, Blur: 28, Color: s.RGBA(19, 48, 69, .14)}))
	ui.Row().Style(s.Height(56), s.NoShrink(true), s.Padding(0, 20), s.Align(s.Center), s.BorderColor(edge), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Text(w("选择日期范围", "Choose date range")).Style(s.FontSize(17), s.FontWeight(s.Bold), flex)
		if phone {
			iconButton("close", w("取消", "Cancel"), 27, func() { c.dates.Set(false) })
		}
	})
	shortcuts := func() {
		ui.Dynamic(func() {
			for i, key := range []string{"today", "7d", "week", "month", "30d", "all", "custom"} {
				label := []string{w("今天", "Today"), w("近 7 天", "7d"), w("本周", "Week"), w("本月", "Month"), w("近 30 天", "30d"), w("全部", "All"), w("自定义", "Custom")}[i]
				st := s.Of(control, s.BorderWidth(0), s.Justify(s.Start))
				if phone {
					if key == "custom" && c.lang.Peek() == "en" {
						label = "…"
					}
					if key == "30d" {
						label = w("30 天", "30d")
					}
					if key == "7d" {
						label = w("7 天", "7d")
					}
					st = s.Of(st, flex, s.Justify(s.Center), s.Height(32), s.Padding(0, 2), s.FontSize(12))
				}
				if key == draft.Get() {
					st = s.Of(st, s.Background(highlight), s.TextColor(green), s.FontWeight(s.Bold))
				}
				ui.Button(label).OnClick(func() { choose(key) }).Style(st)
			}

		})
	}
	ui.ScrollView().Style(fillY).Children(func() {
		if phone {
			ui.Row().Style(s.Padding(8, 6, 0), s.Gap(3), s.NoShrink(true)).Children(shortcuts)
		}
		ui.Row().Style(s.NoShrink(true), s.Align(s.Stretch)).Children(func() {
			if !phone {
				ui.Column().Style(s.Width(144), s.Gap(4), s.Padding(13, 10), s.BorderWidth(0, 0, 0, 1), s.BorderColor(edge)).Children(shortcuts)
			}
			ui.Column().Style(flex, s.Padding(14), s.Gap(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(36)).Children(func() {
					iconButton("left", w("上个月", "Previous month"), 32, func() { month.Set(month.Peek().AddDate(0, -1, 0)) })
					ui.Button(func() string { return month.Get().Format("2006") }).Label(w("选择年份", "Year")).Style(control, s.Height(35), s.Padding(0, 10), s.FontWeight(s.Semibold)).PopoverMenuButton(func(menu *ui.Menu) {
						current := month.Peek()
						for year := current.Year() + 1; year >= current.Year()-9; year-- {
							menu.Item(fmt.Sprint(year)).Radio(year == current.Year()).OnClick(func() { month.Set(current.AddDate(year-current.Year(), 0, 0)) })
						}
					})
					ui.Button(func() string { return month.Get().Format(w("1月", "Jan")) }).Label(w("选择月份", "Month")).Style(control, s.Height(35), s.Padding(0, 10), s.FontWeight(s.Semibold)).PopoverMenuButton(func(menu *ui.Menu) {
						current := month.Peek()
						for i := range 12 {
							next := current.AddDate(0, i+1-int(current.Month()), 0)
							menu.Item(next.Format(w("1月", "Jan"))).Radio(next == current).OnClick(func() { month.Set(next) })
						}
					})
					iconButton("chevron", w("下个月", "Next month"), 32, func() { month.Set(month.Peek().AddDate(0, 1, 0)) })
					spacer()
					ui.Button(w("回到今天", "Today")).Style(control, s.Height(30), s.Padding(0, 6), s.BorderWidth(0), s.TextColor(green), s.FontSize(12)).OnClick(func() { month.Set(today.AddDate(0, 0, 1-today.Day())) })
				})
				ui.Row().Style(s.Height(40), s.Align(s.Center)).Children(func() {
					for i, day := range []string{"一", "二", "三", "四", "五", "六", "日"} {
						ui.Text(w(day, []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"}[i])).Style(small, flex, s.TextAlign(s.Center))
					}
				})
				ui.Dynamic(func() {
					m := month.Get()
					data := daily.Get()
					var cells [42]ui.Element
					grid := m.AddDate(0, 0, -(int(m.Weekday())+6)%7)
					var monthly, yearly int64
					for key, d := range data {
						if strings.HasPrefix(key, m.Format("2006-")) {
							yearly += d.Usage.Total
						}
						if strings.HasPrefix(key, m.Format("2006-01")) {
							monthly += d.Usage.Total
						}
					}
					for row := range monthWeeks(m) {
						ui.Row().Style(s.Height(dayHeight), s.NoShrink(true)).Children(func() {
							for col := range 7 {
								day := grid.AddDate(0, 0, 7*row+col)
								key := day.Format(time.DateOnly)
								amount := data[key].Usage.Total
								selection := func() daySelection { return selectionOn(day, startDay.Get(), endDay.Get()) }
								label := key + "  ·  " + grouped(amount) + " tokens"
								hovered := ui.NewSignal(false)
								b := calendarDayButton(dayHeight, col, selection).Label(label).
									TabStop(day == visible || day == m && (visible.Month() != m.Month() || visible.Year() != m.Year())).
									OnHover(func(on bool) { hovered.Set(on) })
								hintFor(b, label)
								cells[7*row+col] = b
								if day == focusAfterMove {
									b.AutoFocus(ui.FocusOptions{FocusVisible: day != visible})
									focusAfterMove = time.Time{}
								}
								b.OnKey(func(e ui.KeyEvent) bool {
									next, ok := moveDay(day, e.Key)
									if !ok {
										return false
									}
									if next.Month() == m.Month() && next.Year() == m.Year() {
										cells[int(next.Sub(grid).Hours()/24)].Focus(ui.FocusOptions{FocusVisible: true})
									} else {
										focusAfterMove = next
										month.Set(next.AddDate(0, 0, 1-next.Day()))
									}
									return true
								})
								b.OnClick(func() {
									draft.Set("custom")
									if first.IsZero() {
										first = day
										start.Set(dayText(day))
										end.Set(dayText(day))
									} else {
										a, z := orderedDays(first, day)
										start.Set(dayText(a))
										end.Set(dayText(z))
										first = time.Time{}
									}
								}).Children(func() {
									ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
										ui.Text(fmt.Sprint(day.Day())).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(func() s.Color {
											if selection().endpoint() || hovered.Get() {
												return paper
											}
											if day.Month() != m.Month() {
												return s.Hex("#9aafc6")
											}
											if selection().inRange || day == today {
												return green
											}
											return ink
										}))
										text := ""
										if amount > 0 {
											text = compact(amount)
										}
										ui.Text(text).Style(s.FontSize(10), s.Height(13), s.TextColor(func() s.Color {
											if selection().endpoint() || hovered.Get() {
												return paper
											}
											return green
										}), s.SingleLine(true))
									})
								})
							}
						})
					}
					ui.Row().Style(s.Align(s.Center), s.Height(46), s.Gap(9)).Children(func() {
						ui.Text(w("每日用量 · tokens", "Daily usage · tokens")).Style(small, flex)
						hintFor(ui.Text(w("本月 ", "Month ")+compact(monthly)).Style(small), grouped(monthly)+" tokens")
						ui.Box().Style(s.Width(1), s.Height(14), s.Background(edge))
						hintFor(ui.Text(w("本年 ", "Year ")+compact(yearly)).Style(small), grouped(yearly)+" tokens")
					})
				})
			})
		})
	})
	ui.Row().Style(s.BorderColor(edge), s.BorderWidth(1, 0, 0, 0), s.Padding(14, 18), s.Gap(10), s.NoShrink(true), s.Align(s.End)).Children(func() {
		for i, value := range []*ui.Signal[string]{start, end} {
			label := []string{w("开始日期", "Start date"), w("结束日期", "End date")}[i]
			ui.Column().Style(flex, s.Gap(4)).Children(func() {
				ui.Text(label).Style(small)
				ui.Row().Style(s.Height(41), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(edge), s.Radius(9), s.Padding(0, 9), s.Gap(7), s.FocusWithin(s.BorderColor(mint))).Children(func() {
					icon("calendar", 17, faded)
					ui.TextInput(value).Placeholder("YYYY/MM/DD").OnSubmit(apply).Label(label).OnChange(func() {
						draft.Set("custom")
						first = time.Time{}
						if t := parseDay(start.Peek()); !t.IsZero() {
							month.Set(t.AddDate(0, 0, 1-t.Day()))
						}
					}).Style(flex, s.Height(36), s.Padding(0), s.FontSize(13), s.Background(s.Transparent), s.BorderWidth(0))
				})
			})
		}
		if !phone {
			c.dateActions(valid, apply, start, end)
		}
	})
	if phone {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Justify(s.End), s.Padding(0, 14, 10), s.NoShrink(true)).Children(func() { c.dateActions(valid, apply, start, end) })
	}
}
func (c *screen) dateActions(valid func() bool, apply func(), start, end *ui.Signal[string]) {
	w := c.word
	ui.Text(func() string {
		a, b := parseDay(start.Get()), parseDay(end.Get())
		if !valid() {
			return w("日期无效", "Invalid dates")
		}
		if a.IsZero() {
			return w("全部日期", "All dates")
		}
		return fmt.Sprintf(w("已选 %d 天", "%d days"), int(b.Sub(a).Hours()/24)+1)
	}).Style(small, s.Width(87), s.TextAlign(s.Center), s.MarginBottom(9))
	ui.Button(w("取消", "Cancel")).Style(control, s.Height(41)).OnClick(func() { c.dates.Set(false) })
	ui.Button(w("应用日期", "Apply")).Style(selected, s.Height(41)).Disabled(func() bool { return !valid() }).OnClick(apply)
}
