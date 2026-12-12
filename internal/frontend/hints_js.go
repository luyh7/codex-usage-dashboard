package frontend

import (
	"github.com/egoist/mygo/ui"
	"syscall/js"
)

// MyGo paints one canvas, routing keyboard focus through its text area.
// Expose the same description to the two browser focus targets.
func describeHint(read func() string) {
	document := js.Global().Get("document")
	root := document.Call("getElementById", "mygo")
	tip := document.Call("createElement", "span")
	tip.Set("id", "usage-hint")
	tip.Call("setAttribute", "role", "tooltip")
	tip.Get("style").Set("cssText", "position:fixed;clip-path:inset(50%);width:1px;height:1px;overflow:hidden")
	tip.Set("textContent", read())
	root.Call("appendChild", tip)
	ui.Watch(read, func(label, old string) { tip.Set("textContent", label) })
	bind := func(on bool) {
		for _, tag := range []string{"canvas", "textarea"} {
			el := root.Call("querySelector", tag)
			if !el.Truthy() {
				continue
			}
			if on {
				el.Call("setAttribute", "aria-describedby", "usage-hint")
			} else {
				el.Call("removeAttribute", "aria-describedby")
			}
		}
	}
	bind(true)
	ui.OnCleanup(func() {
		tip.Call("remove")
		if !document.Call("getElementById", "usage-hint").Truthy() {
			bind(false)
		}
	})
}
