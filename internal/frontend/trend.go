package frontend

import (
	"math"
	"sort"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func upper(v int64) float64 {
	step := math.Pow(10, math.Floor(math.Log10(float64(max(1, v))/3)))
	return math.Ceil(float64(max(1, v))/3/step*2) * step * 1.5
}

type chartPoint struct {
	index int
	x, y  float32
}

func (c *screen) trend(d *Inspection, narrow bool) {
	w := c.word
	n := len(d.Times)
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MarginBottom(14)).Children(func() {
		heading(w("用量走势", "Usage trend"))
		spacer()
		ui.Box().Style(s.Width(13), s.Height(2), s.Background(mint))
		ui.Text(w("累计用量", "Cumulative")).Style(small, s.FontSize(11))
		ui.Box().Style(s.Width(7), s.Height(9), s.Background(s.Hex("#abe7d2")))
		ui.Text(w("分段用量", "Interval")).Style(small, s.FontSize(11))
	})
	if n == 0 {
		ui.Text(w("暂无用量记录", "No usage events")).Style(small, s.MarginBottom(18))
		return
	}
	height := 155
	if narrow {
		height = 122
	}
	positions := make([]float64, n)
	var peak int64
	first, err := time.Parse(time.RFC3339Nano, d.Times[0])
	last, err2 := time.Parse(time.RFC3339Nano, d.Times[n-1])
	span := last.Sub(first)
	valid := err == nil && err2 == nil && span > 0
	for i, ts := range d.Times {
		peak = max(peak, d.Totals[i])
		t, err := time.Parse(time.RFC3339Nano, ts)
		if !valid || err != nil || t.Before(first) || t.After(last) {
			valid = false
			continue
		}
		positions[i] = float64(t.Sub(first)) / float64(span)
		if i > 0 && positions[i] < positions[i-1] {
			valid = false
		}
	}
	if !valid {
		for i := range positions {
			positions[i] = float64(i+1) / float64(n)
		}
	}
	scale := upper(peak)
	ui.Row().Style(s.Gap(9), s.NoShrink(true), s.Height(height), s.Margin(4, 7, 0, 0)).Children(func() {
		ui.Column().Style(s.Width(50), s.Height(s.Fill), s.Justify(s.SpaceBetween), s.Margin(-7, 0)).Children(func() {
			for i := 3; i >= 0; i-- {
				ui.Text(compact(int64(math.Round(scale*float64(i)/3)))).Style(small, s.TextAlign(s.End), s.FontSize(11))
			}
		})
		active := ui.NewSignal(chartPoint{index: -1})
		plot := ui.Box().Style(flex, s.Height(s.Fill)).Focusable().Label(w("用量走势，左右键逐条查看", "Usage trend, use arrow keys to inspect"))
		reset := func() { active.Set(chartPoint{index: -1}); plot.Repaint() }
		selectPoint := func(i int, x, y float32) { active.Set(chartPoint{i, x, y}); plot.Repaint() }
		plot.OnPointerMove(func(x, y float32) {
			r := plot.Bounds()
			k := float64(x / max(1, r.W))
			i := min(n-1, sort.SearchFloat64s(positions, k))
			if i > 0 && k-positions[i-1] < positions[i]-k {
				i--
			}
			selectPoint(i, r.X+x, r.Y+y)
		}).OnHover(func(on bool) {
			if !on {
				reset()
			}
		}).OnFocus(func(on bool) {
			if !on {
				reset()
			} else if plot.FocusVisible() {
				r := plot.Bounds()
				selectPoint(n-1, r.X+r.W, r.Y)
			}
		}).OnScroll(func(ui.ScrollEvent) bool { reset(); return false }).OnClick(reset)
		plot.OnKey(func(e ui.KeyEvent) bool {
			i := active.Peek().index
			switch e.Key {
			case ui.KeyLeft:
				i = max(0, i-1)
			case ui.KeyRight:
				i = min(n-1, i+1)
			case ui.KeyHome:
				i = 0
			case ui.KeyEnd:
				i = n - 1
			case ui.KeyEscape:
				if i < 0 {
					return false
				}
				reset()
				return true
			default:
				return false
			}
			r := plot.Bounds()
			selectPoint(i, r.X+r.W*float32(positions[i]), r.Y+r.H*(1-float32(float64(d.Totals[i])/scale)))
			return true
		})
		ui.Watch(c.host.Size().Get, func(_, _ ui.Size) { reset() })
		plot.Draw(func(p *ui.Painter, r ui.Rect) {
			for i := range 4 {
				x, y := r.X+r.W*float32(i)/3, r.Y+r.H*float32(i)/3
				p.Line(x, r.Y, x, r.Y+r.H, 1, edge)
				p.Line(r.X, y, r.X+r.W, y, 1, edge)
			}
			var curve ui.Path
			curve.MoveTo(r.X, r.Y+r.H)
			step := max(1, int(math.Ceil(float64(n)/max(1, float64(r.W)))))
			for start := 0; start < n; start += step {
				i := min(start+step, n) - 1
				x := r.X + r.W*float32(positions[i])
				y := r.Y + r.H*(1-float32(float64(d.Totals[i])/scale))
				curve.LineTo(x, y)
				bar := max(float32(1), r.H*float32(float64(d.Deltas[i])/scale))
				width := min(float32(11), r.W/float32(n)*.7)
				p.Fill(ui.Rect{X: min(r.X+r.W-width, max(r.X, x-width/2)), Y: r.Y + r.H - bar, W: max(1, width), H: bar}, s.Hex("#a6e1cd"), 1)
			}
			area(p, &curve, r)
			if i := active.Peek().index; i >= 0 {
				x := r.X + r.W*float32(positions[i])
				y := r.Y + r.H*(1-float32(float64(d.Totals[i])/scale))
				p.Line(x, r.Y, x, r.Y+r.H, 1, s.Hex("#70c9aa"))
				p.Fill(ui.Rect{X: x - 5, Y: y - 5, W: 10, H: 10}, paper, 5)
				p.Fill(ui.Rect{X: x - 3.5, Y: y - 3.5, W: 7, H: 7}, mint, 4)
			}
		})
		ui.Show(func() bool { return active.Get().index >= 0 }, func() {
			ui.Overlay(func() {
				size := c.host.Size()
				tip := ui.Column().IgnoreInput(true).OverlayShortcut(0, ui.KeyEscape, reset).Style(tipStyle, s.Gap(4), s.Width(209), s.Position(s.Absolute), s.Left(func() float32 {
					v := active.Get()
					x := v.x + 14
					if x+209 > size.Get().Width-8 {
						x = v.x - 223
					}
					return max(8, min(size.Get().Width-217, x))
				}), s.Top(func() float32 {
					v := active.Get()
					y := v.y - 87
					if y < 8 {
						y = v.y + 14
					}
					return max(8, min(size.Get().Height-98, y))
				}))
				describeHint(func() string {
					i := max(0, active.Get().index)
					return c.at(d.Times[i], "2006-01-02 15:04:05") + " · " + w("累计用量 ", "Cumulative ") + grouped(d.Totals[i]) + " · " + w("分段用量 ", "Interval ") + grouped(d.Deltas[i])
				})
				tip.Children(func() {
					ui.Text(func() string { return c.at(d.Times[max(0, active.Get().index)], "2006-01-02 15:04:05") }).Style(small)
					for j, title := range []string{w("累计用量", "Cumulative"), w("分段用量", "Interval")} {
						ui.Row().Style(s.Align(s.Center)).Children(func() {
							ui.Text(title).Style(small, flex)
							ui.Text(func() string { return grouped([][]int64{d.Totals, d.Deltas}[j][max(0, active.Get().index)]) }).Style(s.FontWeight(s.Bold))
						})
					}
				})
			})
		})
	})
	ui.Row().Style(s.Margin(7, 5, 25, 59), s.Justify(s.SpaceBetween)).Children(func() {
		layout := "15:04"
		if span >= 24*time.Hour {
			layout = "01/02"
		} else if span < time.Minute {
			layout = "15:04:05"
		}
		count := min(4, n)
		if narrow {
			count = min(count, 3)
		}
		if !valid {
			count = min(count, 2)
		}
		for i := range count {
			ts := d.Times[0]
			if valid && count > 1 {
				ts = first.Add(span * time.Duration(i) / time.Duration(count-1)).Format(time.RFC3339Nano)
			} else if i > 0 {
				ts = d.Times[n-1]
			}
			ui.Text(c.at(ts, layout)).Style(small, s.FontSize(11))
		}
	})
}
