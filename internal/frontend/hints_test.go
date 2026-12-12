package frontend

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestHintCenteredOnVisibleValue(t *testing.T) {
	for _, column := range []s.Attr{s.Width(100), flex} {
		tt := ui.NewTester(func() {
			ui.Row().Style(s.Padding(90, 80), s.Align(s.Center)).Children(func() {
				rightHintCell("$9", "$9.000000", column, s.FontSize(14))
			})
		}, 380, 240)
		value, ok := tt.Find("$9")
		if !ok || value.W >= 90 {
			t.Fatalf("value occupies the whole column: %v", value)
		}
		tt.Hover("$9")
		tt.Advance(time.Second)
		hint, ok := tt.Find("$9.000000")
		dx := hint.X + hint.W/2 - (value.X + value.W/2)
		if !ok || dx < -1 || dx > 1 || hint.Y+hint.H > value.Y-9 {
			t.Fatalf("value %v, hint %v", value, hint)
		}
		tt.Key(0, ui.KeyEscape)
		if tt.HasText("$9.000000") {
			t.Fatal("hint still open after Escape")
		}
	}
}
