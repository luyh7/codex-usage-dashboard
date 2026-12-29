package frontend

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
	"math"
	"strconv"
	"strings"
	"time"
)

var (
	ink       = s.Hex("#16263f")
	green     = s.Hex("#00583f")
	mint      = s.Hex("#00a469")
	blue      = s.Hex("#15817e")
	faded     = s.Hex("#617593")
	edge      = s.Hex("#e3ecf4")
	hair      = s.Hex("#e9f0f7")
	paper     = s.Hex("#ffffff")
	wash      = s.Hex("#f6fafc")
	highlight = s.Hex("#e8faf2")
	lilac     = s.Hex("#a799d0")
	amber     = s.Hex("#a66b12")
	small     = s.Of(s.TextColor(faded), s.FontWeight(s.Regular), s.FontSize(12), s.SingleLine(true))
	flex      = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0))
	fillY     = s.Of(s.Grow(1), s.Basis(0), s.MinHeight(0))
	panel     = s.Of(s.Background(paper), s.BorderColor(edge), s.BorderWidth(1), s.Radius(16))
	states    = s.Of(s.Hover(s.Background(s.Hex("#f3faf7")), s.BorderColor(s.Hex("#acdcca"))), s.FocusVisible(s.BorderColor(mint)), s.Pressed(s.Background(s.Hex("#d4f2e6"))), s.Disabled(s.Background(wash), s.TextColor(s.Hex("#a4b5c5")), s.BorderColor(hair)))
	control   = s.Of(s.Height(38), s.Radius(9), s.Padding(0, 13), s.FontSize(13), s.FontWeight(s.Medium), s.NoShrink(true), s.Gap(8), s.BorderWidth(1), s.BorderColor(edge), s.Background(paper), s.TextColor(ink), states)
	selected  = s.Of(control, s.Background(mint), s.TextColor(paper), s.BorderColor(mint), s.Hover(s.Background(s.Hex("#009565")), s.BorderColor(green)), s.Pressed(s.Background(green)), s.Disabled(s.Background(s.Hex("#a8cabc")), s.BorderColor(s.Transparent)))
	tipStyle  = s.Of(s.Background(s.Hex("#fbfefc")), s.BorderWidth(1), s.BorderColor(s.Hex("#d8e8e1")), s.Padding(9, 12), s.Radius(9), s.TextColor(s.Hex("#264b40")), s.FontSize(12), s.FontWeight(s.Regular), s.MaxWidth(330), s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(20, 63, 48, .10)}))
)

func (c *screen) word(zh, en string) string {
	if c.lang.Peek() == "en" {
		return en
	}
	return zh
}
func compact(n int64) string {
	for _, u := range []struct {
		base int64
		tag  string
	}{{1e9, "B"}, {1e6, "M"}, {1e3, "K"}} {
		if n >= u.base {
			s := fmt.Sprintf("%.2f", math.Round(float64(n)*100/float64(u.base))/100)
			if u.base == 1000 {
				s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
			}
			return s + u.tag
		}
	}
	return strconv.FormatInt(n, 10)
}
func dollars(c float64) string {
	if c > 0 && c < .0099995 {
		return priceText(c)
	}
	x := math.Round(c * 100)
	return fmt.Sprintf("$%s.%02d", grouped(int64(x)/100), int64(x)%100)
}
func percent(value float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", math.Round(value*10)/10), ".0") + "%"
}
func cost(t Totals) string {
	if t.Known == 0 && t.Count > 0 {
		return "—"
	}
	v := dollars(t.Cost)
	if t.Known < t.Count {
		return v + " *"
	}
	return v
}
func hit(u Usage) string {
	if u.Input == 0 {
		return "—"
	}
	return percent(min(100., max(0., u.Hit())))
}
func action(label string, active bool, click func()) {
	style := control
	if active {
		style = selected
	}
	ui.Button(label).Style(style).OnClick(click)
}

func grouped(n int64) string {
	str := strconv.FormatInt(n, 10)
	for i := len(str) - 3; i > 0; i -= 3 {
		str = str[:i] + "," + str[i:]
	}
	return str
}
func hitColor(u Usage) s.Color {
	if u.Input <= 0 {
		return faded
	}
	if u.Hit() < 50 {
		return s.Hex("#be4b3d")
	}
	if u.Hit() < 80 {
		return amber
	}
	if u.Hit() >= 95 {
		return s.Hex("#008557")
	}
	return blue
}

type viewport struct {
	phone, dual, stacked, full, short bool
	width, height                     int
	language                          string
}

func (c *screen) layout() {
	theme := *ui.LightTheme()
	theme.TooltipDelay = -1 // Open on hover without the default 600 ms delay.
	theme.Font = "Dashboard Latin, Dashboard Sans, Noto Sans CJK SC, PingFang SC, Microsoft YaHei, sans-serif"
	theme.Accent = mint
	theme.AccentHover = green
	theme.AccentPressed = ink
	theme.Text = ink
	theme.Border = edge
	c.host.SetTheme(&theme)
	c.host.SetTooltipStyle(tipStyle)
	size := c.host.Size()
	// Resizing remounts hover targets before their own size watchers can run.
	ui.Watch(size.Get, func(_, old ui.Size) {
		if old.Width > 0 {
			quietPointerHints()
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		switch {
		case !c.settings.Peek() && c.showModels.Peek():
			c.showModels.Set(false)
		case c.selected != "" && !c.settings.Peek():
			c.closeDetail()
		case c.settings.Peek():
			c.settings.Set(false)
		}
	})
	ui.DynamicOn(func() viewport {
		v := size.Get()
		return viewport{phone: v.Width <= 760, dual: v.Width > 1100, stacked: v.Width <= 1000, full: v.Width > 1400, short: v.Height < 650, width: int(v.Width), height: int(v.Height), language: c.lang.Get()}
	}, func(m viewport) {
		root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(wash), s.TextColor(ink))
		if !m.phone {
			root.Style(s.Direction(s.Horizontal))
		}
		root.Children(func() {
			c.rail(m.phone)
			ui.Box().Style(flex, s.Align(s.Stretch)).Children(func() {
				ui.Show(c.settings.Get, func() { ui.DynamicOn(c.summary.Get, func(_ *Summary) { c.preferencesPage(m) }) }, func() { c.dashboard(m) })
			})
		})
	})
	c.dialogs()
	ui.DialogFor(c.sharing, c.shareDialog)
}
func (c *screen) loadingDashboard(m viewport, space int) {
	// Match the metric grid so the list stays in place when the first page arrives.
	h, gap := metricSize(m)
	card := func(weight float32, hero bool) {
		bg, tint := paper, hair
		if hero {
			bg, tint = highlight, s.Hex("#cdeee1")
		}
		ui.Column().Style(panel, flex, s.Grow(weight), s.Padding(16), s.Background(bg), s.Gap(14)).Children(func() {
			for i, w := range []int{54, 84} {
				ui.Box().Style(s.Width(w), s.MaxWidth(s.Fill), s.Height(11+10*i), s.Radius(5), s.Background(tint))
			}
		})
	}
	row := func(draw func()) {
		ui.Row().Style(s.Height(h), s.NoShrink(true), s.Gap(gap), s.Align(s.Stretch)).Children(draw)
	}
	if m.dual {
		row(func() { card(1.9, true); card(1, false); card(.98, false); card(1.03, false) })
	} else {
		row(func() { card(1.4, true); card(1, false) })
		ui.Box().Style(s.Height(gap), s.NoShrink(true))
		row(func() { card(1.4, false); card(1, false) })
	}
	label := c.word("正在读取用量…", "Loading usage…")
	ui.Column().Style(panel, fillY, s.MarginTop(space), s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
		ui.Spinner().Label(label).Style(s.Width(32), s.Height(32), s.TextColor(mint))
		ui.Text(label).Style(small, s.FontSize(14))
	})
}

func (c *screen) dashboard(m viewport) {
	top, left, right, space := 26, 28, 23, 20
	if !m.full {
		top, left, right = 22, 20, 20
	}
	if m.phone {
		top, left, right, space = 12, 12, 12, 12
	}
	if m.short {
		top, space = 10, 10
	}
	ui.Column().Style(fillY, s.Padding(float32(top), float32(right), 0, float32(left))).Children(func() {
		c.toolbar(m)
		c.chips()
		gapTop := 16
		if m.phone || m.short {
			gapTop = 12
		}
		ui.Box().Style(s.Height(gapTop), s.NoShrink(true))
		ui.Show(c.startup.Get, func() {
			c.loadingDashboard(m, space)
		}, func() {
			ui.DynamicOn(c.showModels.Get, func(expanded bool) {
				modelScroll := ui.NewScrollState()
				ui.Dynamic(func() { c.metrics(*c.summary.Get(), m, expanded, modelScroll) })
			})
			ui.Row().Style(fillY, s.Align(s.Stretch), s.MarginTop(space), s.Gap(14)).Children(func() {
				c.browser(m)
				if m.dual {
					c.detailPanel(m)
				}
			})
		})
		ui.Row().Style(s.Height(36), s.NoShrink(true), s.Gap(6), s.Align(s.Center)).Children(func() {
			icon("shield", 14, faded)
			ui.Text(c.word("只读本地日志 · 按 OpenAI 模型公开 API 价格估算，不代表实际账单。", "Read-only logs · Estimates use public OpenAI API prices and may differ from your bill.")).Style(small, s.FontSize(func() int {
				if m.phone {
					return 9
				}
				return 11
			}()), flex).TooltipTruncated()
		})
		if !m.dual {
			open := ui.NewSignal(c.detail.Peek() != nil)
			ui.Watch(c.detail.Get, func(d, prev *Inspection) { open.Set(d != nil) })
			ui.Watch(open.Get, func(on, prev bool) {
				if !on && c.detail.Peek() != nil {
					c.closeDetail()
				}
			})
			ui.DialogBase(open, func(back, box ui.Element) {
				back.Style(s.Background(s.RGBA(24, 55, 73, .26)))
				box.Style(s.Width(min(670, m.width-24)), s.Height(m.height-24), s.Padding(0), s.Radius(16))
				c.detailPanel(m)
			})
		}
	})
}

// Replacing the session resets its scroll and disclosures. A newer snapshot
// of that same session only updates the contents inside the panel.
func (c *screen) detailPanel(m viewport) {
	ui.DynamicOn(func() string {
		if d := c.detail.Get(); d != nil {
			return d.UID
		}
		return ""
	}, func(id string) {
		if id != "" {
			c.inspector(m.phone)
		} else if m.dual {
			c.emptyDetail()
		}
	})
}

func (c *screen) emptyDetail() {
	ui.Column().Style(panel, flex, s.Align(s.Center), s.Justify(s.Center), s.Gap(22), s.Height(s.Fill)).Children(func() {
		ui.Box().Style(s.Width(78), s.Height(78), s.Radius(26), s.Background(highlight), s.Align(s.Center), s.Justify(s.Center)).Children(func() { icon("message", 36, s.Hex("#62978a")) })
		ui.Text(func() string {
			if msg := c.detailError.Get(); msg != "" {
				return msg
			}
			return c.word("选择一个会话", "Select a session")
		}).Style(s.FontSize(18), s.FontWeight(s.Bold))
	})
}

func (c *screen) rail(phone bool) {
	rail := ui.Box().Style(s.Width(72), s.PaddingTop(26), s.Gap(8), s.Align(s.Center), s.NoShrink(true), s.Background(s.Hex("#fbfdfe")), s.BorderColor(edge), s.BorderWidth(0, 1, 0, 0))
	n, logo, space := 44, 40, 18
	if phone {
		n, logo, space = 40, 32, 16
		rail.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(53), s.Padding(6, 16), s.Gap(4), s.BorderWidth(0, 0, 1, 0))
	}
	rail.Children(func() {
		img := ui.Image(mark).Style(s.Width(logo), s.Height(logo))
		if phone {
			img.Style(s.MarginRight(space))
		} else {
			img.Style(s.MarginBottom(space))
		}
		for i, key := range []string{"overview", "settings"} {
			label := []string{c.word("概览", "Overview"), c.word("设置", "Settings")}[i]
			ui.Dynamic(func() {
				active := (i == 1) == c.settings.Get()
				color, bg := faded, s.Transparent
				if active {
					color = green
					bg = s.Hex("#def5ec")
				}
				b := ui.Button("").Label(label).Style(control, s.Width(n), s.Height(n), s.Radius(12), s.Background(bg), s.Padding(0), s.BorderColor(s.Transparent), s.Justify(s.Center)).OnClick(func() {
					if i == 0 && !c.settings.Peek() {
						c.closeDetail()
						if c.mode.Peek() != "projects" {
							c.mode.Set("projects")
							c.reload(false)
						}
						c.scrollTop()
					} else {
						c.settings.Set(i == 1)
					}
				}).Children(func() { icon(key, 21, color) })
				if phone {
					hintFor(b, label)
				} else {
					railHint(b, label)
				}
			})
		}
	})
}
func (c *screen) toolbar(m viewport) {
	w := c.word
	logo := func() {
		if m.phone {
			ui.Image(wordmark).Style(s.Width(99), s.Height(42), s.NoShrink(true))
		} else {
			ui.Image(wordmark).Style(s.Width(118), s.Height(50), s.NoShrink(true), s.MarginRight(18))
		}
	}
	if m.stacked {
		ui.Row().Style(s.Align(s.Center), s.NoShrink(true)).Children(func() {
			logo()
			spacer()
			c.shareButton()
		})
		ui.Box().Style(s.Height(12), s.NoShrink(true))
	}
	h := 50
	if m.stacked {
		h = 40
	}
	if m.phone {
		h = 38
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Height(h), s.NoShrink(true)).Children(func() {
		if !m.stacked {
			logo()
		}
		search := ui.Row().Style(flex, s.Grow(4), s.Align(s.Center), s.Height(min(h, 40)), s.Background(paper), s.BorderWidth(1), s.BorderColor(edge), s.Radius(10), s.Padding(0, 11), s.Gap(6), s.FocusWithin(s.BorderColor(mint)), s.Hover(s.BorderColor(s.Hex("#b1dace"))))
		if !m.phone {
			search.Style(s.MaxWidth(320))
		}
		search.Children(func() {
			icon("search", 19, faded)
			placeholder := w("搜索项目或会话", "Search projects or sessions")
			if !m.stacked && !m.dual {
				placeholder = w("搜索", "Search")
			}
			input := ui.TextInput(c.search).Placeholder(placeholder).Label(w("搜索", "Search")).Style(flex, s.FontSize(13), s.Height(34), s.Padding(0, 3), s.Background(s.Transparent), s.BorderWidth(0))
			ui.Show(func() bool { return c.search.Get() != "" }, func() {
				iconButton("close", w("清除搜索", "Clear search"), 24, func() { c.search.Set(""); input.Focus() })
			})
		})
		count := func() int {
			c.draftFilter.Get()
			n := 0
			for _, k := range []string{"environment", "source", "agents", "model"} {
				n += len(choices(c.params.Get(k)))
			}
			return n
		}
		b := ui.Button("").Label(w("筛选", "Filters")).Style(control, s.Height(min(h, 40)), s.Padding(0, 12), s.Background(func() s.Color {
			if c.filters.Get() || count() > 0 {
				return highlight
			}
			return paper
		})).OnClick(func() { c.filters.Set(!c.filters.Peek()) }).Children(func() {
			icon("filter", 18, ink)
			ui.Text(w("筛选", "Filters")).Style(s.FontSize(13))
			ui.Dynamic(func() {
				if n := count(); n > 0 {
					tag(strconv.Itoa(n), green, paper, 38)
				}
			})
			ui.Dynamic(func() {
				key := "down"
				if c.filters.Get() {
					key = "up"
				}
				icon(key, 13, faded)
			})
		})
		c.filterPanel(b, m.phone)
		if !m.phone {
			spacer()
			c.periodButtons(m)
			if !m.stacked {
				c.shareButton()
			}
		}
	})
	if m.phone {
		ui.Box().Style(s.Height(10), s.NoShrink(true))
		c.periodButtons(m)
	}
}

func iconButton(key, label string, size int, click func()) ui.Element {
	return hintFor(ui.Button("").Label(label), label).Style(control, s.Height(size), s.Width(size), s.Padding(0), s.Justify(s.Center)).OnClick(click).Children(func() { icon(key, 16, faded) })
}
func (c *screen) rangeLabel(p Period, today time.Time) string {
	if p.Key == "all" {
		return c.word("全部", "All")
	}
	a, e := time.Parse(time.DateOnly, p.Start)
	b, err := time.Parse(time.DateOnly, p.End)
	if e != nil || err != nil {
		return c.word("日期范围", "Date range")
	}
	en := c.lang.Peek() == "en"
	label := calendarPeriodText(p.Key, a, b, today, en)
	if label == "" {
		label = dateRangeText(a, b, en)
	}
	if !en {
		// Keep the toolbar's compact Chinese typography on narrow screens.
		label = strings.ReplaceAll(label, " ", "")
	}
	return label
}
func (c *screen) periodButtons(m viewport) {
	w := c.word
	keys := []string{"today", "7d", "week", "month", "30d", "all", "custom"}
	text := []string{w("今天", "Today"), w("近 7 天", "Last 7 days"), w("本周", "This week"), w("本月", "This month"), w("近 30 天", "Last 30 days"), w("全部", "All"), w("自定义", "Custom")}
	choose := func(key string) {
		if key == "custom" {
			c.dates.Set(true)
			return
		}
		c.dates.Set(false)
		c.period.Set(key)
		c.params.Del("start")
		c.params.Del("end")
		c.reload(false)
	}
	h := 40
	if m.phone {
		h = 36
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Height(h), s.NoShrink(true)).Children(func() {
		if m.width < 1250 || m.language == "en" && m.width < 1480 {
			periodButton := ui.Button("").Label(w("统计周期", "Period")).Style(control, s.Height(h), s.Width(105), s.Padding(0, 10)).Children(func() {
				ui.Text(func() string {
					for i, k := range keys {
						if c.period.Get() == k {
							return text[i]
						}
					}
					return text[0]
				}).Style(flex, s.FontSize(12), s.SingleLine(true))
				icon("down", 13, faded)
			})
			choiceMenu(periodButton, keys, text, c.period.Peek, choose)
		} else {
			ui.Row().Style(panel, s.Height(h), s.Radius(10), s.Padding(3), s.Align(s.Center), s.Gap(2)).Children(func() {
				ui.Dynamic(func() {
					for i, key := range keys[:4] {
						st := control
						if c.period.Get() == key {
							st = selected
						}
						ui.Button(text[i]).Style(st, s.BorderWidth(0), s.Height(32), s.FontSize(12), s.Padding(0, 12), s.Radius(7)).OnClick(func() { choose(key) })
					}
				})
			})
		}
		style := s.Of(control, s.Height(h), s.Width(294), s.Padding(0, 14), s.Gap(12))
		if m.phone {
			style = s.Of(style, flex, s.Padding(0, 8), s.Gap(6))
		} else if !m.full {
			style = s.Of(style, s.Width(260), s.Padding(0, 8), s.Gap(6))
		}
		ui.DynamicOn(c.rangeInfo.Get, func(period Period) {
			label := c.rangeLabel(period, c.calendarToday())
			calendar := ui.Button("").Label(w("选择日期范围", "Choose date range")).Style(style).OnClick(func() { c.dates.Set(!c.dates.Peek()) }).Children(func() {
				icon("calendar", 18, ink)
				ui.Text(label).Style(flex, s.SingleLine(true), s.FontSize(12))
				icon("down", 15, faded)
			})
			hintIfTruncated(calendar, label)
			c.calendarBox(calendar, m.phone)
		})
	})
}
