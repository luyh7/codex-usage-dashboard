package frontend

import (
	"image"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/luyh7/codex-usage-dashboard/internal/model"
)

// Keep the export independent of the live list, query text and session metadata.
type shareCard struct {
	model.Totals
	period string
	en     bool
}

func (d shareCard) word(zh, en string) string {
	if d.en {
		return en
	}
	return zh
}

func newShareCard(summary *model.Summary, period model.Period, today time.Time, en bool) *shareCard {
	d := &shareCard{Totals: summary.Totals, en: en}
	// The API sorts the filtered daily totals in the selected display zone.
	// All time has no query bounds, so use the first and last recorded days.
	if days := summary.Days; period.Key == "all" && len(days) > 0 {
		period.Start, period.End = days[0].Date, days[len(days)-1].Date
	}
	d.period = d.periodLabel(period, today)
	return d
}

func (d shareCard) periodLabel(p model.Period, today time.Time) string {
	w := d.word
	start, end := parseDay(p.Start), parseDay(p.End)
	// Use the preset name even when several periods start on the same day.
	switch p.Key {
	case "today":
		return w("今天", "Today")
	case "week":
		return w("本周", "This week")
	case "month":
		if start.IsZero() {
			start = today
		}
		return calendarPeriodText(p.Key, start, end, today, d.en)
	case "7d":
		return w("近 7 天", "Last 7 days")
	case "30d":
		return w("近 1 个月", "Past month")
	}

	if start.IsZero() || end.IsZero() || end.Before(start) {
		if p.Key == "all" {
			return w("全部时间", "All time")
		}
		return ""
	}
	if p.Key != "all" && end == today && start == today.AddDate(0, 0, -6) {
		return w("近 7 天", "Last 7 days")
	}
	if label := calendarPeriodText(p.Key, start, end, today, d.en); label != "" {
		return label
	}
	if end == today {
		week, _ := preset(today, "week")
		month := monthStart(today)
		// Clamp the previous month's day before advancing to the inclusive start.
		// For example, March 31 follows February 28 or 29, never March 3.
		previousDay := min(today.Day(), month.AddDate(0, 0, -1).Day())
		switch start {
		case today:
			return w("今天", "Today")
		case week:
			return w("本周", "This week")
		case today.AddDate(0, 0, -29), month.AddDate(0, -1, previousDay):
			return w("近 1 个月", "Past month")
		}
	}
	if start == end {
		if end.AddDate(0, 0, 1) == today {
			return w("昨天", "Yesterday")
		}
		return start.Format("2006.01.02")
	}
	return dateRangeText(start, end, d.en)
}

type shareStat struct{ label, value string }

func (d shareCard) stats(showCost bool) [3]shareStat {
	first := shareStat{d.word("输出", "Output tokens"), compact(d.Usage.Output)}
	if showCost {
		first = shareStat{d.word("估算费用", "Estimated cost"), dollars(d.Cost)}
		if d.Known == 0 && d.Count > 0 {
			first.value = d.word("未知", "Unknown")
		} else if d.Known < d.Count {
			first.label = d.word("部分估算费用", "Partial estimate")
		}
	}
	return [3]shareStat{first, {d.word("会话数", "Sessions"), grouped(int64(d.Count))}, {d.word("缓存命中率", "Cache hit rate"), hit(d.Usage)}}
}

const shareWidth, shareHeight = 600, 400

// Render only on the UI thread, between frames. The preview and PNG use the
// same pixels regardless of window width or display scale.
func (d shareCard) render(showCost bool) *image.RGBA {
	return ui.Render(func() {
		ui.Box().Style(s.Width(shareWidth), s.Height(shareHeight)).Draw(func(p *ui.Painter, _ ui.Rect) {
			shareNightArt(p)
			c := cardPainter{p}
			c.Image(mark, ui.Rect{X: 32, Y: 30, W: 32, H: 32}, ui.Contain)
			c.text("Codex Usage Dashboard", 74, 46, 232, 17, s.Bold, paper)
			c.text(d.period, 32, 84, 302, 16, s.Medium, s.Hex("#c2d8ef"))
			c.text(compact(d.Usage.Total), 28, 154, 307, 74, s.Weight(800), paper)
			c.text("TOKENS", 34, 209, 270, 18, s.Bold, s.Hex("#91ffdd"))
			c.Fill(ui.Rect{X: 28, Y: 294, W: 544, H: 78}, s.Hex("#1a3258"), 14)
			for i, stat := range d.stats(showCost) {
				x := float32(48 + 180*i)
				if i > 0 {
					c.Line(x-22, 313, x-22, 353, 1, s.Hex("#365179"))
				}
				c.text(stat.label, x, 319, 142, 14, s.Medium, s.Hex("#bbd0ec"))
				c.text(stat.value, x, 344, 142, 25, s.Bold, paper)
			}
		})
	}, shareWidth, shareHeight, 2)
}

type cardPainter struct{ *ui.Painter }

// Fit large counts without truncation.
func (c cardPainter) text(value string, x, y, width, size float32, weight s.Weight, color s.Color) {
	style := s.Of(s.Font("Dashboard Latin, Dashboard Sans"), s.FontWeight(weight))
	line := ui.ShapeText(value, s.Of(style, s.FontSize(size)), 0)
	if line.Width > width {
		line = ui.ShapeText(value, s.Of(style, s.FontSize(size*width/line.Width)), 0)
	}
	c.Text(line, x, y-line.Height/2, color)
}
