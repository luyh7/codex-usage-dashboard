package frontend

import "syscall/js"

func (c *screen) desktopUpdates() func()                        { return nil }
func (c *screen) desktopCard(card func(string, func(), func())) {}
func (c *screen) chooseSources([]string) ([]string, error)      { return nil, nil }
func (c *screen) export(redact bool, name string) {
	a := js.Global().Get("document").Call("createElement", "a")
	a.Set("href", c.exportURL(redact))
	a.Set("download", name)
	a.Call("click")
}
func (c *screen) importFile() {
	input := js.Global().Get("document").Call("createElement", "input")
	input.Set("type", "file")
	input.Set("accept", ".gz,.json")
	var change, finish js.Func
	change = js.FuncOf(func(js.Value, []js.Value) any {
		defer change.Release()
		files := input.Get("files")
		if files.Length() == 0 {
			return nil
		}
		file := files.Index(0)
		finish = js.FuncOf(func(_ js.Value, args []js.Value) any {
			defer finish.Release()
			buf := js.Global().Get("Uint8Array").New(args[0])
			b := make([]byte, buf.Length())
			js.CopyBytesToGo(b, buf)
			c.host.Post(func() { c.importData(b) })
			return nil
		})
		file.Call("arrayBuffer").Call("then", finish)
		return nil
	})
	input.Set("onchange", change)
	input.Call("click")
}
