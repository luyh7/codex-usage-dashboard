package frontend

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func choiceMenu(anchor ui.Element, keys, labels []string, current func() string, choose func(string)) {
	open := ui.NewSignal(false)
	anchor.OnClick(func() { open.Set(!open.Peek()) })
	ui.Popover(anchor, open, func(box ui.Element) {
		box.Style(panel, s.Width(146), s.Padding(5), s.Gap(2), s.Radius(12), s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(19, 48, 69, .12)}))
		buttons := make([]ui.Element, len(keys))
		for i, key := range keys {
			on := key == current()
			bg, fg := paper, ink
			if on {
				bg, fg = highlight, green
			}
			b := ui.Button("").Label(labels[i]).Style(control, s.Width(s.Fill), s.Height(33), s.Padding(0, 10), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Radius(7), s.Background(bg), s.Hover(s.Background(s.Hex("#f1f8f6")), s.BorderColor(s.Transparent)), s.FocusVisible(s.BorderColor(mint))).OnClick(func() { open.Set(false); choose(key) }).Children(func() {
				ui.Text(labels[i]).Style(s.FontSize(13), s.TextColor(fg), s.FontWeight(s.Medium))
				spacer()
				if on {
					icon("check", 15, green)
				}
			})
			buttons[i] = b
			if on {
				b.AutoFocus(ui.FocusOptions{FocusVisible: false})
			}
			b.OnKey(func(e ui.KeyEvent) bool {
				next := i
				switch e.Key {
				case ui.KeyDown:
					next = (i + 1) % len(keys)
				case ui.KeyUp:
					next = (i + len(keys) - 1) % len(keys)
				case ui.KeyHome:
					next = 0
				case ui.KeyEnd:
					next = len(keys) - 1
				default:
					return false
				}
				buttons[next].Focus(ui.FocusOptions{FocusVisible: true})
				return true
			})
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 5, EdgeMargin: 8})
}
