//go:build js && wasm

package main

import (
	"context"
	"net/url"
	"strings"
	"syscall/js"

	"github.com/luyh7/codex-usage-dashboard/internal/frontend"
)

// Reserve the application's canvas as a 2D drawing surface before MyGo
// selects its backend. MyGo then uses its built-in rasterizer and copies
// only dirty regions. Limit the one-shot hook to this app's mount nodes:
// page-wide canvas APIs and dependency source files are left untouched.
func onFirstChild(parent js.Value, init func(js.Value)) {
	var once js.Func
	once = js.FuncOf(func(this js.Value, args []js.Value) any {
		this.Delete("appendChild")
		defer once.Release()
		child := this.Call("appendChild", args[0])
		init(child)
		return child
	})
	parent.Set("appendChild", once)
}

func main() {
	loc := js.Global().Get("location")
	q, _ := url.ParseQuery(strings.TrimPrefix(loc.Get("search").String(), "?"))
	if q.Get("renderer") != "webgl" {
		mount := js.Global().Get("document").Call("getElementById", "mygo")
		onFirstChild(mount, func(win js.Value) {
			if !win.Get("classList").Call("contains", "mygo-window").Bool() {
				return
			}
			onFirstChild(win, func(canvas js.Value) {
				if canvas.Get("tagName").String() == "CANVAS" {
					canvas.Call("getContext", "2d")
				}
			})
		})
	}
	if err := frontend.Run(context.Background(), loc.Get("origin").String(), loc.Get("search").String(), ""); err != nil {
		panic(err)
	}
}
