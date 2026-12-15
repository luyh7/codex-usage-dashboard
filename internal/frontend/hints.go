package frontend

import (
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MyGo normally opens the next tooltip immediately when crossing rows.
// Ignore that handoff as scrolling or resizing moves controls under a still pointer.
var pointerQuietUntil atomic.Int64

func quietPointerHints() {
	pointerQuietUntil.Store(time.Now().Add(60 * time.Millisecond).UnixNano())
}

// MyGo supplies the shared hover/focus lifecycle and a 6px gap with
// 4px window margins. The transparent padding brings those to 10 and 8.
func hintAt(target ui.Element, label string, side ui.Side) ui.Element {
	return hintContent(target, label, side, nil)
}

func hintContent(target ui.Element, label string, side ui.Side, draw func()) ui.Element {
	return bindHint(target, label, side, draw, label)
}

// Anchor the hint to the focusable button, even when only its text is clipped.
func hintIfTruncated(target ui.Element, label string) {
	cut := target.Truncated()
	bindHint(target, label, ui.SideTop, nil, func() string {
		if cut.Get() {
			return label
		}
		return ""
	})
}

func bindHint[T ui.StringValue](target ui.Element, label string, side ui.Side, draw func(), description T) ui.Element {
	var dismiss func()
	target.OnScroll(func(ui.ScrollEvent) bool {
		quietPointerHints()
		if dismiss != nil {
			dismiss()
		}
		return false
	})
	ui.TooltipBase(target, description, func(host ui.Element) {
		host.IgnoreInput(true).Style(s.Padding(4))
		size := ui.Current().Size()
		visible := ui.NewSignal(target.FocusVisible() || time.Now().UnixNano() >= pointerQuietUntil.Load())
		dismiss = func() { visible.Set(false) }
		ui.OnCleanup(func() { dismiss = nil })
		ui.Watch(size.Get, func(now, old ui.Size) {
			if old.Width > 0 {
				visible.Set(false)
			}
		})
		ui.Show(visible.Get, func() {
			describeHint(func() string { return label })
			if draw != nil {
				draw()
				return
			}
			if side == ui.SideRight {
				// The rail is always on the left. On small screens it becomes
				// ordinary toolbar buttons with the standard top/bottom placement.
				r := target.Bounds()
				ui.Overlay(func() {
					ui.Text(label).IgnoreInput(true).Style(tipStyle, s.Position(s.Absolute), s.Left(r.X+r.W+10), s.Top(r.Y+(r.H-36)/2))
				})
				return
			}
			ui.Text(label).Style(tipStyle, s.MaxWidth(min(float32(330), size.Peek().Width-16)))
		})
	})
	return target
}

// Keep the column width on the row. A stretched, right-aligned Text
// would center its tooltip over the entire cell, including the empty space.
func rightHintCell(value, label string, column s.Attr, style ...s.Attr) {
	ui.Row().Style(column, s.Justify(s.End), s.Align(s.Center)).Children(func() {
		text := ui.Text(value).Style(style...).Style(s.SingleLine(true), s.MinWidth(0), s.TextAlign(s.End))
		if label != "" {
			hintFor(text.Focusable(), label)
		}
	})
}

func hintFor(target ui.Element, label string) ui.Element { return hintAt(target, label, ui.SideTop) }
func railHint(target ui.Element, label string)           { hintAt(target, label, ui.SideRight) }
