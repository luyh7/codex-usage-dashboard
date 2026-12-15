package frontend

import (
	"cmp"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
	"math"
)

type charge struct {
	name   string
	tokens int64
	amount float64
	color  s.Color
	nested bool
}

func (c *screen) charges(d *Inspection) []charge {
	w, u := c.word, d.Usage
	rows := []charge{
		{w("输入", "Input"), max(0, u.Input-u.Cached-d.PricedWrites), d.Costs[0], s.Hex("#559ee8"), false},
		{w("缓存输入", "Cached input"), u.Cached, d.Costs[1], s.Hex("#38b387"), false},
	}
	if u.Write > 0 || d.Costs[2] > 0 {
		rows = append(rows, charge{w("缓存写入", "Cache writes"), u.Write, d.Costs[2], s.Hex("#e6b676"), false})
	}
	return append(rows, charge{w("输出", "Output"), u.Output, d.Costs[3], s.Hex("#e77976"), false}, charge{w("其中推理", "Reasoning"), u.Reason, d.ReasonCost, s.Hex("#f7b3ae"), true})
}
func heading(label string) {
	ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(ink), s.NoShrink(true))
}
func (c *screen) inspector(narrow bool) {
	w := c.word
	pad := 22
	if narrow {
		pad = 14
	}
	ui.Column().Style(panel, flex, s.MinHeight(0), s.Height(s.Fill), s.PaddingTop(float32(pad-7)), s.Gap(9)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Padding(0, float32(pad)), s.NoShrink(true)).Children(func() {
			ui.DynamicOn(c.detail.Get, func(d *Inspection) {
				if d == nil {
					return
				}
				ui.Text(cmp.Or(d.Title, d.ID)).Style(s.FontSize(18), s.FontWeight(s.Bold), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
				c.roleTag(&d.Session)
			})
			spacer()
			iconButton("close", w("关闭详情", "Close details"), 29, c.closeDetail)
		})
		scroll := ui.ScrollView().Style(fillY, s.Width(s.Fill), s.Padding(3, float32(pad), 12))
		scroll.Children(func() {
			ui.Column().Style(s.NoShrink(true), s.Gap(0)).Children(func() {
				ui.DynamicOn(c.detail.Get, func(d *Inspection) {
					if d == nil {
						return
					}
					parts := c.charges(d)
					ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Wrap(true)).Children(func() {
						c.archiveTag(d.Source, c.host.Size().Peek().Width <= 760)
						if d.Project != "" {
							project := ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(2, 7), s.MinHeight(24), s.Background(wash), s.BorderWidth(1), s.BorderColor(edge), s.Radius(6), s.MinWidth(0), s.MaxWidth(s.Percent(100))).Children(func() {
								icon("folder", 14, faded)
								ui.Text(d.Project).Style(small, s.MinWidth(0))
							})
							hintIfTruncated(project, d.Project)
						}
						c.sessionTags(&d.Session, 196)
						if d.Env != "" && (d.Remote || len(c.sources) > 1) {
							tag(d.Env, s.Hex("#f0f6ff"), s.Hex("#3968ae"), 125)
						}
					})
					ui.Text(w("估算费用", "Estimated cost")).Style(s.FontSize(13), s.MarginTop(14), s.TextColor(ink))
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Height(58)).Children(func() {
						price := "—"
						tip := w("暂无该模型的公开价格", "No public price for this model")
						if d.Cost != nil {
							price = dollars(*d.Cost)
							tip = priceText(*d.Cost)
						}
						fs := min(48, 340/max(1, len(price)))
						num := 24
						if narrow {
							fs = min(35, 231/max(1, len(price)))
							num = 19
						}
						hintFor(ui.Text(price).Style(s.FontSize(fs), s.FontWeight(s.Bold), s.TextColor(green), s.SingleLine(true)), tip)
						spacer()
						hintFor(ui.Text(compact(d.Usage.Total)).Style(s.FontSize(num), s.TextColor(green), s.FontWeight(s.Semibold), s.SingleLine(true)), grouped(d.Usage.Total)+" tokens")
						ui.Text("tokens").Style(small, s.FontSize(11), s.MarginTop(8))
					})
					if d.Agent && c.mode.Peek() == "projects" {
						ui.Text(w("当前详情仅显示此子代理用量。", "Only this subagent’s usage is shown.")).Style(small)
					} else if d.HasAgents && c.mode.Peek() == "projects" {
						ui.Text(w("当前详情仅显示主会话自身用量。", "Only the main thread’s own usage is shown.")).Style(small)
					}
					if d.Skipped > 0 {
						ui.Text(fmt.Sprintf(w("已排除继承的 %d 条用量记录", "Excluded %d inherited events"), d.Skipped)).Style(small)
					}
					if d.Agent && !d.Resolved && d.Fork != "" {
						ui.Text(w("未找到完整的父会话记录，继承用量可能不准确。", "Missing parent history may affect inherited usage.")).Style(s.FontSize(12), s.TextColor(amber))
					}
					c.breakdown(d, parts, narrow)
					c.trend(d, narrow)
					c.composition(d, parts)
				})
				c.disclosures(scroll)
			})
		})
	})
}

func (c *screen) breakdown(d *Inspection, parts []charge, narrow bool) {
	maxTokens := int64(1)
	for _, row := range parts {
		maxTokens = max(maxTokens, row.tokens)
	}
	height, gap, font := 28, 10, 12
	if narrow {
		gap = 6
		if c.host.Size().Peek().Width <= 480 {
			height, font = 26, 11
		}
	}
	ui.Row().Style(s.Margin(20, 0, 24), s.Gap(max(0, gap-8)), s.NoShrink(true)).Children(func() {
		ui.Column().Style(flex).Children(func() {
			for _, row := range parts {
				color := faded
				fs := font
				if row.nested {
					color = s.Hex("#82998e")
					fs = 11
				}
				ui.Row().Style(s.Height(height), s.Gap(gap), s.Align(s.Center)).Children(func() {
					left := 0
					if row.nested {
						left = 14
					}
					width := 60
					if c.lang.Peek() == "en" {
						width = 86
					}
					ui.Box().Style(s.Width(width), s.PaddingLeft(float32(left)), s.Justify(s.Center)).Draw(func(p *ui.Painter, r ui.Rect) {
						if row.nested {
							p.Line(r.X+4, r.Y-10, r.X+4, r.Y+r.H/2, 1, s.Hex("#bbd4c7"))
							p.Line(r.X+4, r.Y+r.H/2, r.X+11, r.Y+r.H/2, 1, s.Hex("#bbd4c7"))
						}
					}).Children(func() { ui.Text(row.name).Style(s.FontSize(fs), s.TextColor(color), s.SingleLine(true)) })
					bh := 6
					if row.nested {
						bh = 4
					}
					ui.Box().Style(flex, s.Height(bh), s.Radius(4), s.Background(s.Hex("#edf1ef"))).Draw(func(p *ui.Painter, r ui.Rect) {
						if row.tokens > 0 {
							r.W = max(2, r.W*float32(row.tokens)/float32(maxTokens))
							p.Fill(r, row.color, 3)
						}
					})
					ui.Text(grouped(row.tokens)).Style(s.FontSize(fs), s.TextColor(color), s.Width(78), s.TextAlign(s.End), s.SingleLine(true)).TooltipTruncated()
				})
			}
		})
		// One target spans every price, including the space between amounts.
		hover := s.Background(s.Hex("#edf8f3"))
		prices := ui.ButtonBase().Label(c.word("计价区间", "Pricing segments")).Style(
			s.Direction(s.Vertical), s.Align(s.Stretch), s.Padding(0, 8), s.MinWidth(61), s.Radius(6), s.Cursor(s.CursorHelp),
			s.Hover(hover), s.FocusVisible(hover), s.Pressed(s.Background(s.Hex("#def5ec"))))
		prices.Children(func() {
			for _, row := range parts {
				price := "—"
				if d.Cost != nil && len(d.Times) > 0 {
					price = dollars(row.amount)
				}
				color, weight, fs := green, s.Semibold, font
				if row.nested {
					color, weight, fs = s.Hex("#819286"), s.Regular, 11
				}
				ui.Row().Style(s.Height(height), s.Justify(s.End), s.Align(s.Center)).Children(func() {
					ui.Text(price).Style(s.FontSize(fs), s.FontWeight(weight), s.TextColor(color), s.SingleLine(true))
				})
			}
		})
		c.priceHint(prices, d, parts)
	})
}

func (c *screen) composition(d *Inspection, parts []charge) {
	heading(c.word("费用构成", "Cost breakdown"))
	var total float64
	var shown []charge
	for _, row := range parts {
		if !row.nested && row.amount > 0 {
			total += row.amount
			shown = append(shown, row)
		}
	}
	if total <= 0 || d.Cost == nil {
		ui.Text(c.word("暂无可分项的费用", "No cost breakdown available")).Style(small, s.Margin(12, 0, 20))
		return
	}
	ui.Box().Style(s.Height(15), s.Margin(12, 0), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 8, func() {
			x := r.X
			for _, row := range shown {
				width := r.W * float32(row.amount/total)
				p.Fill(ui.Rect{X: x, Y: r.Y, W: width, H: r.H}, row.color, 0)
				x += width
			}
		})
	})
	ui.Row().Style(s.Gap(12), s.Align(s.Start), s.NoShrink(true), s.MarginBottom(21)).Children(func() {
		for i, row := range shown {
			if i > 0 {
				ui.Box().Style(s.Width(1), s.Height(42), s.Background(edge))
			}
			ui.Column().Style(flex, s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() { dot(row.color); ui.Text(row.name).Style(small).TooltipTruncated() })
				ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Wrap(true)).Children(func() {
					hintFor(ui.Text(dollars(row.amount)).Style(s.FontWeight(s.Bold), s.FontSize(15)), fmt.Sprintf("$%.6f", row.amount))
					ui.Text(fmt.Sprintf("%.0f%%", math.Round(100*row.amount/total))).Style(small)
				})
			})
		}
	})
}
