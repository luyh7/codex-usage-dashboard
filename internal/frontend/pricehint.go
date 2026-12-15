package frontend

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
	"strings"
)

func (c *screen) priceHint(target ui.Element, d *Inspection, parts []charge) {
	w := c.word
	if len(d.Prices) == 0 {
		hintFor(target, w("缺少计价数据", "No pricing information"))
		return
	}
	note := w("推理费用已包含在输出中。", "Reasoning is included in output.")
	var label strings.Builder
	for _, part := range parts {
		value := "—"
		if d.Cost != nil {
			value = priceText(part.amount)
		}
		fmt.Fprintf(&label, "%s %s %s · ", part.name, grouped(part.tokens), value)
	}
	label.WriteString(note)
	hintContent(target, label.String(), ui.SideTop, func() {
		size := ui.Current().Size().Peek()
		width := min(size.Width-16, float32(322))
		// Keep a hover card inside the viewport. Longer rate histories are
		// available one at a time under More information.
		r := target.Bounds()
		// Allow a second line for the tier and long-context tags.
		const header = 72 + 24 + 5
		limit := max(1, int(max(r.Y, size.Height-r.Y-r.H)-58)/(header+26*len(parts)))
		ui.Column().Style(tipStyle, s.Width(width), s.Gap(8)).Children(func() {
			for i, g := range d.Prices {
				if i == limit {
					ui.Text(fmt.Sprintf(w("另有 %d 组单价，详见更多信息", "%d more under More information"), len(d.Prices)-i)).Style(small)
					break
				}
				c.priceTable(g, d.Effort)
			}
			ui.Text(note).Style(s.FontSize(10), s.TextColor(faded))
		})
	})
}
func (c *screen) priceTable(g PriceGroup, effort string) {
	w := c.word
	rows := c.charges(&Inspection{Session: Session{Usage: g.Usage}, PricedWrites: g.PricedWrites, ReasonCost: g.ReasonCost, Costs: g.Costs})
	ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Wrap(true)).Children(func() {
		c.sessionTags(&Session{Model: g.Model, Effort: effort, Tier: g.Tier}, 200)
		if g.Long {
			tag(w("长上下文", "Long context"), highlight, green, 91)
		}
	})
	ui.Row().Style(s.PaddingBottom(6), s.BorderColor(edge), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		for i, name := range []string{w("类别", "Category"), "Tokens", w("单价 / 1M", "Rate / 1M"), w("费用", "Cost")} {
			el := ui.Text(name).Style(small, flex, s.FontSize(10))
			if i > 0 {
				el.Style(s.TextAlign(s.End))
			} else {
				el.Style(s.Grow(1.25))
			}
		}
	})
	for index, row := range rows {
		j := index
		if index >= len(rows)-2 {
			j = 3
		}
		amount, rate := "—", "—"
		if g.Known {
			amount, rate = dollars(row.amount), dollars(g.Rates[j])
		}
		col := s.Hex("#264b40")
		if row.nested {
			col = s.Hex("#819286")
		}
		ui.Row().Style(s.Height(18), s.Align(s.Center)).Children(func() {
			ui.Row().Style(flex, s.Grow(1.25), s.Align(s.Center), s.Gap(4)).Children(func() {
				if !row.nested {
					dot(row.color)
				} else {
					ui.Text("└").Style(s.FontSize(11), s.TextColor(col))
				}
				ui.Text(row.name).Style(s.FontSize(11), s.TextColor(col), s.SingleLine(true))
			})
			for i, v := range []string{grouped(row.tokens), rate, amount} {
				t := ui.Text(v).Style(flex, s.FontSize(11), s.TextColor(col), s.TextAlign(s.End), s.SingleLine(true))
				if i == 2 && !row.nested {
					t.Style(s.FontWeight(s.Bold))
				}
			}
		})
	}
}
