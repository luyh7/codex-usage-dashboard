package frontend

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/luyh7/codex-usage-dashboard/internal/model"
	"testing"
	"time"
)

func TestCalendarRangeContinuous(t *testing.T) {
	if rangeColor(0) != rangeBase || rangeColor(.35) != rangePeak || rangeColor(.55) != rangeBase {
		t.Fatal("range highlight has lost its color stops")
	}
	prev := rangeColor(-1)
	for i := -999; i <= 1000; i++ {
		col := rangeColor(float32(i) / 1000)
		for _, delta := range []int{int(col.R) - int(prev.R), int(col.G) - int(prev.G), int(col.B) - int(prev.B)} {
			if delta < -1 || delta > 1 {
				t.Fatalf("range color jumped at %d/1000 from %v to %v", i, prev, col)
			}
		}
		prev = col
	}
}

func TestCalendarDateBackground(t *testing.T) {
	date := parseDay("2026-12-08")
	start, end := ui.NewSignal(date), ui.NewSignal(date)
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Width(76), s.Height(55)).Children(func() {
			calendarDayButton(55, 1, func() daySelection { return selectionOn(date, start.Get(), end.Get()) }).OnClick(func() {})
		})
	}, 76, 55)
	tt.SetReduceMotion(true)
	// The two pixels just outside the inset shape should change only
	// toward the selected interval, even if the pointer never comes back.
	check := func(left, center, right s.Color) {
		t.Helper()
		img := tt.Image()
		for _, p := range []struct {
			x, y int
			want s.Color
		}{
			{3, 27, left}, {38, 27, center}, {73, 27, right}, {38, 1, paper}, {38, 53, paper}, {7, 4, left},
		} {
			got := img.RGBAAt(p.x, p.y)
			if got.R != p.want.R || got.G != p.want.G || got.B != p.want.B {
				t.Fatalf("at %d,%d got %v want %v", p.x, p.y, got, p.want)
			}
		}
	}
	check(paper, mint, paper)
	end.Set(date.AddDate(0, 0, 2))
	tt.Frame()
	check(paper, mint, rangeBase)
	end.Set(date)
	start.Set(date.AddDate(0, 0, -2))
	tt.Frame()
	check(rangeBase, mint, paper)
	end.Set(date.AddDate(0, 0, 2))
	tt.Frame()
	check(rangeBase, rangeBase, rangeBase)
	pt := ui.Point{X: 38, Y: 27}
	tt.MoveTo(pt)
	check(rangeBase, green, rangeBase)
	tt.PressButton(pt, 0, 1)
	check(rangeBase, s.Hex("#004b39"), rangeBase)
	tt.ReleaseButton(pt, 0)
	start.Set(date.AddDate(0, 0, 1))
	tt.Frame()
	check(paper, green, paper)
	tt.MoveTo(ui.Point{X: 90, Y: 27})
	check(paper, paper, paper)
}

func TestModelRowsFitWithoutClipping(t *testing.T) {
	for _, w := range []int{320, 390, 600, 820, 1100, 1350, 1472, 1536} {
		for _, h := range []int{600, 737, 789, 824, 844, 870, 959, 960} {
			m := viewport{width: w, height: h, phone: w <= 760, dual: w > 1100}
			hero := min(192, max(144, h/5))
			if !m.dual {
				hero = 108
			}
			if m.phone {
				hero = 94
			}
			for _, n := range []int{1, 5, 6, 11} {
				g := modelGridFor(m, hero, n)
				occupied := g.card*g.visible + g.gap*(g.visible-1)
				if g.card < 67 || g.visible < 1 || occupied > g.height || (m.dual && (g.height != hero || g.visible != 2)) {
					t.Fatalf("%dx%d with %d models: %+v occupies %d", w, h, n, g, occupied)
				}
			}
		}
	}
}

func TestMetricEntranceAndRefresh(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		var m metricMotion
		models := ui.NewSignal(false)
		tt := ui.NewTester(func() { m.init(models) }, 360, 240)
		tt.SetReduceMotion(reduce)
		sum := model.Summary{Totals: model.Totals{Count: 3, Cost: 54.03}}
		m.update(sum)
		tt.Advance(309 * time.Millisecond)
		k := m.entry.Peek()
		if reduce && k != 1 || !reduce && (k < .48 || k > .52) || m.value(0) != 54.03 || m.panels.Peek() != 280 {
			t.Fatalf("reduce=%v at 325ms: curve=%v panels=%v cost=%v", reduce, k, m.panels.Peek(), m.value(0))
		}
		tt.Advance(350 * time.Millisecond)
		sum.Cost = 99
		m.update(sum)
		tt.Advance(100 * time.Millisecond)
		if m.entry.Peek() != 1 || m.panels.Peek() != 280 || !reduce && !(m.value(0) > 54.03 && m.value(0) < 99) || reduce && m.value(0) != 99 {
			t.Fatalf("unexpected replay or jump on refresh: %v %v %v", m.entry.Peek(), m.panels.Peek(), m.value(0))
		}
		models.Set(true)
		tt.Advance(100 * time.Millisecond)
		if m.entry.Peek() != 1 || !reduce && m.panels.Peek() >= 260 || reduce && m.panels.Peek() != 260 {
			t.Fatalf("model toggle: %v %v", m.entry.Peek(), m.panels.Peek())
		}
		tt.Advance(450 * time.Millisecond)
		if tt.Animating() || m.value(0) != 99 || m.panels.Peek() != 260 {
			t.Fatal("animations should be at rest")
		}
	}
}

// Inspect actual painted pixels. A clock can finish even if the renderer
// cached the first partial frame and never drew the rest of the path.
func TestCostCurveReachesRightEdge(t *testing.T) {
	var m metricMotion
	days := []model.Day{{Cost: 4}, {Cost: 6}}
	tt := ui.NewTester(func() {
		m.init(ui.NewSignal(false))
		m.update(model.Summary{Totals: model.Totals{Count: 2, Cost: 10}})
		ui.Box().Style(s.Width(220), s.Height(100), s.Background(s.Hex("#ffffff")), m.costEntry()).Draw(func(p *ui.Painter, r ui.Rect) {
			m.paintCost(p, days, ui.Rect{X: r.X + 10, Y: r.Y + 10, W: 200, H: 80})
		})
	}, 220, 100)
	rightmost := func() int {
		img := tt.Image()
		for x := img.Bounds().Max.X - 1; x >= 0; x-- {
			for y := 0; y < img.Bounds().Max.Y; y++ {
				col := img.RGBAAt(x, y)
				if int(col.G)-int(col.R) > 65 {
					return x
				}
			}
		}
		return -1
	}
	tt.Advance(309 * time.Millisecond)
	if x := rightmost(); x < 102 || x > 118 {
		t.Fatalf("halfway through the reveal, x=%d", x)
	}
	tt.Advance(380 * time.Millisecond)
	if x := rightmost(); x < 208 || tt.FrameRequested() {
		t.Fatalf("curve did not finish at rest, x=%d", x)
	}
	m.update(model.Summary{Totals: model.Totals{Count: 2, Cost: 12}})
	tt.Frame()
	if x := rightmost(); x < 208 {
		t.Fatalf("refresh restarted curve, x=%d", x)
	}
}
