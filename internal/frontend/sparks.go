package frontend

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
	"math"
	"strings"
	"time"
)

// Match AnimatedValue and MetricRing. Only the fractional progress is
// float32. Never lose precision by animating the actual token counters.
type metricMotion struct {
	progress      *ui.Animated
	entry, panels *ui.Animated
	started       bool
	previewMS     float32
	from, to      [5]float64
}

// The entrance belongs to the window. Rebuilding cards for a new query,
// a resize or an index refresh must not restart the first paint.
const curveMS = 650

var cardEase = ui.CubicBezier(.25, .1, .25, 1)

func (m *metricMotion) init(models *ui.Signal[bool]) {
	m.progress = ui.NewAnimated(1, ui.Animation{Duration: 450 * time.Millisecond})
	m.entry = ui.NewAnimated(0, ui.Animation{Duration: curveMS * time.Millisecond, Ease: ui.Linear})
	m.panels = ui.NewAnimated(0, ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.Linear})
	ui.Watch(models.Get, func(show, was bool) {
		if show != was {
			m.startPanels(show, 0)
		}
	})
}

func (m *metricMotion) startPanels(models bool, elapsed float32) {
	// Three 230ms cards staggered by 25ms, or the 260ms model breakdown.
	duration := float32(280)
	if models {
		duration = 260
	}
	m.panels.Jump(min(elapsed, duration))
	if elapsed < duration {
		m.panels.Animate(duration, ui.Animation{Duration: time.Duration((duration - elapsed) * float32(time.Millisecond)), Ease: ui.Linear})
	}
}

func (m *metricMotion) costEntry() s.Attr {
	return s.Dynamic(func() s.Attr {
		k := cardEase(min(1, (m.previewMS+m.entry.Get()*curveMS)/400))
		return s.Of(s.Opacity(k), s.Y(8*(1-k)))
	})
}

func (m *metricMotion) panelEntry(index int) s.Attr {
	return s.Dynamic(func() s.Attr {
		k := ui.EaseOut(min(1, max(0, (m.panels.Get()-float32(index-1)*25)/230)))
		return s.Of(s.Opacity(k), s.X(-12*(1-k)))
	})
}

func (m *metricMotion) modelEntry() s.Attr {
	return s.Dynamic(func() s.Attr {
		k := ui.EaseOut(min(1, m.panels.Get()/260))
		return s.Of(s.Opacity(k), s.X(20*(1-k)))
	})
}

func (m *metricMotion) paintCost(p *ui.Painter, days []Day, chart ui.Rect) {
	k := m.entry.Peek()
	paint := func() { area(p, costLine(days, chart), chart) }
	if k >= 1 || p.ReduceMotion() {
		paint()
		return
	}
	// Draw is cached. Reading the clock alone does not invalidate it after
	// the shorter card fade stops changing the style.
	p.AnimationFrame()
	if k > 0 {
		// Reveal the stroke and fill together, including the ends of the stroke.
		p.Clip(ui.Rect{X: chart.X - 2, Y: chart.Y - 2, W: (chart.W + 4) * k, H: chart.H + 4}, 0, paint)
	}
}

func (m *metricMotion) update(sum Summary) {
	if !m.started {
		m.started = true
		m.previewMS = previewElapsed()
		m.entry.Set(1)
		m.startPanels(false, m.previewMS)
	}
	next := [5]float64{sum.Cost, float64(sum.Usage.Total), float64(sum.Count), sum.Usage.Hit(), float64(sum.Main) / float64(max(1, sum.Count))}
	if next == m.to {
		return
	}
	if m.to[2] == 0 || next[2] == 0 {
		m.from = next
		m.to = next
		m.progress.Jump(1)
		return
	}
	for i := range next {
		m.from[i] = m.at(i, m.progress.Peek())
	}
	m.to = next
	m.progress.Jump(0)
	m.progress.Set(1)
}
func (m *metricMotion) at(i int, k float32) float64 {
	if k >= 1 {
		return m.to[i]
	}
	return m.from[i] + float64(k)*(m.to[i]-m.from[i])
}
func (m *metricMotion) value(i int) float64 { return m.at(i, m.progress.Get()) }

func priceText(v float64) string {
	raw := fmt.Sprintf("%.6f", v)
	i := strings.IndexByte(raw, '.')
	return "$" + raw[:i+3] + strings.TrimRight(raw[i+3:], "0")
}

// MetricSpark uses a harmonic mean of adjacent slopes. Zero intervals
// get horizontal tangents so the cumulative curve cannot overshoot.
func costLine(days []Day, r ui.Rect) *ui.Path {
	var line ui.Path
	var sum float64
	for _, d := range days {
		sum += d.Cost
	}
	line.MoveTo(r.X, r.Y+r.H)
	dx := r.W / float32(max(1, len(days)))
	amount := func(i int) float32 {
		if i < 0 || i >= len(days) || sum <= 0 {
			return 0
		}
		return r.H * float32(days[i].Cost/sum)
	}
	tangent := func(i int) float32 {
		a, b := amount(i-1), amount(i)
		if i == 0 {
			return b
		}
		if i == len(days) {
			return a
		}
		if a*b <= 0 {
			return 0
		}
		return 2 * a * b / (a + b)
	}
	y := r.Y + r.H
	for i := range days {
		x := r.X + float32(i)*dx
		next := y - amount(i)
		line.CubeTo(x+dx/3, y-tangent(i)/3, x+2*dx/3, next+tangent(i+1)/3, x+dx, next)
		y = next
	}
	return &line
}
func modelColor(name string) s.Color {
	colors := []string{"#159174", "#4b82bf", "#a080bd", "#cb9a44", "#5ba6a3", "#bd7288"}
	for j, k := range []string{"gpt-6.1-sol", "gpt-6-astra", "gpt-6-sol", "gpt-6-luna", "gpt-5.6-sol", "gpt-5.6-luna"} {
		if strings.EqualFold(k, name) {
			return s.Hex(colors[j])
		}
	}
	if name == "unknown" {
		return s.Hex("#9ca9a5")
	}
	var hash uint32
	for _, ch := range name {
		hash = hash*31 + uint32(ch)
	}
	return s.Hex(colors[hash%uint32(len(colors))])
}

// The original border's arc length represents each model's cost share.
// Request frames only while the border is actually visible.
func modelBorder(p *ui.Painter, r ui.Rect, rows []ModelTotal) {
	if len(rows) == 0 {
		return
	}
	x, y, right, bottom := r.X+2, r.Y+2, r.X+r.W-2, r.Y+r.H-2
	const radius = 14
	var edge ui.Path
	edge.MoveTo(x+radius, y).LineTo(right-radius, y).QuadTo(right, y, right, y+radius).
		LineTo(right, bottom-radius).QuadTo(right, bottom, right-radius, bottom).
		LineTo(x+radius, bottom).QuadTo(x, bottom, x, bottom-radius).
		LineTo(x, y+radius).QuadTo(x, y, x+radius, y).Close().Cap(ui.ButtCap)
	var period float32
	if !p.ReduceMotion() {
		period = float32(p.Now().UnixMilli()%5000) / 5000
		p.AnimationFrameRate(30)
	}
	total := float64(0)
	for _, row := range rows {
		total += row.Cost
	}
	usage := total == 0
	if usage {
		for _, row := range rows {
			total += float64(row.Usage.Total)
		}
	}
	if total <= 0 {
		return
	}
	for _, row := range rows {
		v := row.Cost
		if usage {
			v = float64(row.Usage.Total)
		}
		if v <= 0 {
			continue
		}
		span := float32(v / total)
		for _, start := range []float32{period - 1, period} {
			a, b := max(0, start), min(1, start+span)
			if b > a {
				edge.Trim(a, b)
				p.StrokePath(&edge, 2.5, modelColor(row.Model))
			}
		}
		period += span
	}
}

func metricInterval(d Day, day string) string {
	if len(d.Date) == 5 && d.Date[2] == ':' {
		t, _ := time.Parse("15:04", d.Date)
		return fmt.Sprintf("%s %s – %02d:00", day, d.Date, t.Hour()+1)
	}
	if d.End != "" && d.End != d.Date {
		return d.Date + " – " + d.End
	}
	return d.Date
}

// The chart uses one tab stop. Keyboard inspection follows the selected
// data point. Pointer inspection follows the pointer and flips at the edge.
func metricHint(el ui.Element, n int, describe func(int) string) *ui.Signal[int] {
	active := ui.NewSignal(-1)
	pos := ui.NewSignal(ui.Point{})
	size := ui.Current().Size()
	reset := func() { active.Set(-1); el.Repaint() }
	show := func(i int, x, y float32) { pos.Set(ui.Point{X: x, Y: y}); active.Set(i); el.Repaint() }
	at := func(i int) { r := el.Bounds(); show(i, r.X+r.W*(float32(i)+.5)/float32(n), r.Y+r.H*.5) }
	el.Focusable().OnPointerMove(func(x, y float32) {
		r := el.Bounds()
		show(max(0, min(n-1, int(float32(n)*x/max(r.W, 1)))), r.X+x, r.Y+y)
	}).
		OnHover(func(on bool) {
			if !on {
				reset()
			}
		}).OnFocus(func(on bool) {
		if !on {
			reset()
		} else if el.FocusVisible() {
			at(n - 1)
		}
	}).
		OnScroll(func(ui.ScrollEvent) bool { reset(); return false }).OnClick(reset).OnKey(func(e ui.KeyEvent) bool {
		switch e.Key {
		case ui.KeyLeft:
			at(max(active.Peek()-1, 0))
		case ui.KeyRight:
			at(min(n-1, active.Peek()+1))
		case ui.KeyHome:
			at(0)
		case ui.KeyEnd:
			at(n - 1)
		default:
			return false
		}
		return true
	})
	ui.Watch(size.Get, func(_, _ ui.Size) { reset() })
	ui.Show(func() bool { return active.Get() >= 0 }, func() {
		ui.Overlay(func() {
			label := func() string { return describe(max(0, active.Get())) }
			describeHint(label)
			ui.Text(label).IgnoreInput(true).OverlayShortcut(0, ui.KeyEscape, reset).Style(tipStyle, s.Position(s.Absolute), s.Width(216), s.Left(func() float32 {
				pt := pos.Get()
				x := pt.X + 14
				if x+216 > size.Get().Width-8 {
					x = pt.X - 230
				}
				return max(8, min(x, size.Get().Width-224))
			}), s.Top(func() float32 {
				y := pos.Get().Y - 94
				if y < 8 {
					y = pos.Get().Y + 14
				}
				return max(8, min(y, size.Get().Height-96))
			}))
		})
	})
	return active
}

func (c *screen) dailyBars(days []Day, date string, h int) {
	if len(days) == 0 {
		return
	}
	var peak int64
	for _, d := range days {
		peak = max(peak, d.Usage.Total)
	}
	label := c.word("每日用量", "Daily usage")
	if len(days[0].Date) == 5 {
		label = c.word("每小时用量", "Hourly usage")
	} else if days[0].End != "" {
		label = c.word("区间用量", "Interval usage")
	}
	el := ui.Box().Label(label).Style(s.Height(h), s.NoShrink(true))
	hot := metricHint(el, len(days), func(i int) string {
		d := days[i]
		return fmt.Sprintf("%s\n%s    %s tokens", metricInterval(d, date), label, compact(d.Usage.Total))
	})
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		dx := r.W / float32(len(days))
		w := min(float32(22), dx*.6)
		for i, d := range days {
			if d.Usage.Total <= 0 {
				continue
			}
			hh := r.H * float32(d.Usage.Total) / float32(peak)
			color := s.Hex("#a0dfc9")
			if i == len(days)-1 || hot.Peek() == i {
				color = mint
			}
			x := r.X + dx*(float32(i)+.5) - w/2
			if hot.Peek() == i {
				hh *= 1.1
				p.Fill(ui.Rect{X: x - 3, Y: r.Y + r.H - hh - 3, W: w + 6, H: hh + 6}, s.Hex("#def5ec"), 4)
			}
			p.Fill(ui.Rect{X: x, Y: r.Y + r.H - hh, W: w, H: hh}, color, min(3, w/2))
		}
	})
}

func ringDiameter(m viewport) int {
	n := min(76, max(52, int(math.Round(float64(m.width)*.04))))
	if !m.dual {
		n = 48
	}
	if m.phone {
		n = 36
		if m.width < 370 {
			n = 28
		}
	}
	return n
}
func (c *screen) ring(kind int, sum Summary, m viewport) {
	n := ringDiameter(m)
	el := ui.Box().Style(s.Width(n), s.Height(n), s.NoShrink(true))
	front, back := mint, lilac
	label := fmt.Sprintf("%s\n%s    %s · %s\n%s    %s · %s", c.word("会话构成", "Session mix"), c.word("主会话", "Main"), grouped(int64(sum.Main)), percent(100*c.motion.to[4]), c.word("子代理", "Agents"), grouped(int64(sum.Agents)), percent(100*(1-c.motion.to[4])))
	if kind == 3 {
		front = hitColor(sum.Usage)
		back = s.Hex("#e1efed")
		if sum.Usage.Hit() < 50 {
			back = s.Hex("#f7e8e6")
		} else if sum.Usage.Hit() < 80 {
			back = s.Hex("#f3ece0")
		}
		label = fmt.Sprintf("%s · %s\n%s    %s tokens\n%s    %s tokens", c.word("缓存命中率", "Cache hit"), hit(sum.Usage), c.word("缓存输入", "Cached"), grouped(sum.Usage.Cached), c.word("输入", "Input"), grouped(sum.Usage.Input))
	}
	hot := metricHint(el.Label(label), 1, func(int) string { return label })
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if !c.motion.progress.Settled() && !p.ReduceMotion() {
			p.AnimationFrame()
		}
		ratio := c.motion.value(4)
		if kind == 3 {
			ratio = c.motion.value(3) / 100
		}
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		stroke, radius := r.W*6/44, r.W*17/44
		if hot.Get() >= 0 {
			stroke *= 1.2
			radius *= 1.07
		}
		var base ui.Path
		base.Circle(cx, cy, radius)
		if sum.Count == 0 {
			p.StrokePath(&base, stroke, edge)
			return
		}
		p.StrokePath(&base, stroke, back)
		if ratio >= 1 {
			p.StrokePath(&base, stroke, front)
			return
		}
		if ratio <= 0 {
			return
		}
		var path ui.Path
		path.Cap(ui.ButtCap).MoveTo(cx, cy-radius)
		for i := 1; i <= 72; i++ {
			a := math.Pi * 2 * ratio * float64(i) / 72
			path.LineTo(cx+radius*float32(math.Sin(a)), cy-radius*float32(math.Cos(a)))
		}
		p.StrokePath(&path, stroke, front)
	})
}
