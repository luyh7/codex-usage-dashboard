package frontend

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/luyh7/codex-usage-dashboard/internal/model"
	"testing"
)

func TestBreakdownOnePriceTarget(t *testing.T) {
	for _, writes := range []int64{0, 50} {
		c := screen{lang: ui.NewSignal("zh")}
		d := &model.Inspection{}
		d.Usage.Write = writes
		parts := c.charges(d)
		tt := ui.NewTester(func() {
			ui.Column().Style(s.Width(480)).Children(func() { c.breakdown(d, parts, false) })
		}, 480, 280)
		rect, ok := tt.Find("计价区间")
		if !ok || rect.H != float32(28*len(parts)) {
			t.Fatalf("expected one full-height price target: %v", rect)
		}
		for _, y := range []float32{14, 28, rect.H - 14} {
			tt.MoveTo(ui.Point{X: rect.X + 12, Y: rect.Y + y})
			img := tt.Image()
			for i := range parts {
				p := img.RGBAAt(int(rect.X)+5, int(rect.Y)+14+28*i)
				if p.R != 237 || p.G != 248 || p.B != 243 {
					t.Fatalf("hover y=%v left row %d unlit: %v", y, i, p)
				}
			}
		}
	}
}
