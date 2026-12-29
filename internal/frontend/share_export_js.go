package frontend

import (
	"context"
	"errors"
	"syscall/js"
	"time"
)

func shareBlob(data []byte) js.Value {
	buf := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(buf, data)
	return js.Global().Get("Blob").New([]any{buf}, map[string]any{"type": "image/png"})
}

// Some browser policies throw immediately instead of returning a rejected promise.
func catchShareError(done func(error)) {
	if v := recover(); v != nil {
		if err, ok := v.(js.Error); ok {
			done(err)
			return
		}
		panic(v)
	}
}

func (c *screen) saveSharePNG(data []byte, name string, done func(bool, error)) {
	defer catchShareError(func(err error) { done(false, err) })
	url := js.Global().Get("URL")
	href := url.Call("createObjectURL", shareBlob(data))
	// Allow the browser's download to start before releasing the image.
	time.AfterFunc(time.Minute, func() { url.Call("revokeObjectURL", href) })
	a := js.Global().Get("document").Call("createElement", "a")
	a.Set("href", href)
	a.Set("download", name)
	a.Call("click")
	done(true, nil)
}

func canCopySharePNG() bool {
	clipboard := js.Global().Get("navigator").Get("clipboard")
	item := js.Global().Get("ClipboardItem")
	if !clipboard.Truthy() || clipboard.Get("write").Type() != js.TypeFunction || item.Type() != js.TypeFunction {
		return false
	}
	return item.Get("supports").Type() != js.TypeFunction || item.Call("supports", "image/png").Bool()
}

func (c *screen) copySharePNG(data []byte, done func(error)) {
	defer catchShareError(done)
	if !canCopySharePNG() {
		done(errors.New("PNG clipboard unavailable"))
		return
	}
	// Start the write during the user gesture. Only wait for its result asynchronously.
	item := js.Global().Get("ClipboardItem").New(map[string]any{"image/png": shareBlob(data)})
	promise := js.Global().Get("navigator").Get("clipboard").Call("write", []any{item})
	go func() {
		_, err := await(context.Background(), promise, js.Undefined())
		c.host.Post(func() { done(err) })
	}()
}
