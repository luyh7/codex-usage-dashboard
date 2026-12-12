package frontend

import (
	"github.com/egoist/mygo/ui"
	"syscall/js"
)

// Browser storage and history may be unavailable in a private or embedded
// context. Keep in-memory navigation working in that case.
func (c *screen) readSetting(key string) (value []byte) {
	defer func() { _ = recover() }()
	raw := js.Global().Get("localStorage").Call("getItem", "cousash:v2:"+key)
	if raw.Type() == js.TypeString {
		return []byte(raw.String())
	}
	return nil
}
func (c *screen) writeSetting(key string, data []byte) {
	defer func() { _ = recover() }()
	js.Global().Get("localStorage").Call("setItem", "cousash:v2:"+key, string(data))
}
func saveLink(query string, replace bool) {
	defer func() { _ = recover() }()
	loc := js.Global().Get("location")
	if loc.Get("search").String() == query {
		return
	}
	action := "pushState"
	if replace {
		action = "replaceState"
	}
	js.Global().Get("history").Call(action, nil, "", loc.Get("pathname").String()+query+loc.Get("hash").String())
}
func (c *screen) listenHistory() {
	fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		raw := js.Global().Get("location").Get("search").String()
		c.host.Post(func() { c.restore(raw) })
		return nil
	})
	js.Global().Call("addEventListener", "popstate", fn)
	ui.OnCleanup(func() { js.Global().Call("removeEventListener", "popstate", fn); fn.Release() })
}
