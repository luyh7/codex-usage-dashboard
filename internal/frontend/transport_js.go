package frontend

import (
	"context"
	"encoding/json"
	"errors"
	"syscall/js"
)

// The browser already provides HTTP and TLS. Use its Fetch implementation,
// leaving the Go networking stack out of the WebAssembly download.
func await(ctx context.Context, promise, abort js.Value) (js.Value, error) {
	type result struct {
		value js.Value
		err   error
	}
	done := make(chan result, 1)
	resolve := js.FuncOf(func(_ js.Value, a []js.Value) any { done <- result{value: a[0]}; return nil })
	reject := js.FuncOf(func(_ js.Value, a []js.Value) any { done <- result{err: errors.New(a[0].String())}; return nil })
	defer resolve.Release()
	defer reject.Release()
	promise.Call("then", resolve, reject)
	select {
	case r := <-done:
		return r.value, r.err
	case <-ctx.Done():
		abort.Call("abort")
		<-done
		return js.Undefined(), ctx.Err()
	}
}
func send(ctx context.Context, endpoint, method, token, typ string, body []byte, out any) error {
	abort := js.Global().Get("AbortController").New()
	options := map[string]any{"method": method, "signal": abort.Get("signal"), "mode": "same-origin"}
	if body != nil {
		data := js.Global().Get("Uint8Array").New(len(body))
		js.CopyBytesToJS(data, body)
		options["body"] = data
		options["headers"] = map[string]any{"Content-Type": typ, "X-Codex-Write-Token": token}
	}
	r, err := await(ctx, js.Global().Call("fetch", endpoint, options), abort)
	if err != nil {
		return err
	}
	code := r.Get("status").Int()
	if code == 204 {
		return nil
	}
	buf, err := await(ctx, r.Call("arrayBuffer"), abort)
	if err != nil {
		return err
	}
	raw := js.Global().Get("Uint8Array").New(buf)
	b := make([]byte, raw.Length())
	js.CopyBytesToGo(b, raw)
	if code != 200 {
		var msg struct{ Error, Code string }
		if json.Unmarshal(b, &msg) == nil && msg.Error != "" {
			if code == 503 && msg.Code == "index_loading" {
				return errIndexLoading
			}
			return errors.New(msg.Error)
		}
		return errors.New(r.Get("statusText").String())
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

// Continue the HTML preview's current entrance when the Go renderer
// takes over. A slow WebAssembly load leaves the cards at rest.
func previewElapsed() float32 {
	card := js.Global().Get("document").Call("querySelector", "#loading section div")
	if !card.Truthy() {
		return 0
	}
	if card.Get("getAnimations").Type() == js.TypeFunction {
		animations := card.Call("getAnimations")
		if animations.Length() > 0 {
			if t := animations.Index(0).Get("currentTime"); t.Type() == js.TypeNumber {
				return float32(t.Float())
			}
		}
	}
	return 400
}

func reveal() {
	root := js.Global().Get("document").Call("getElementById", "loading")
	if root.Truthy() {
		root.Call("remove")
	}
}
