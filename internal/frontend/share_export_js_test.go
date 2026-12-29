package frontend

import (
	"bytes"
	"syscall/js"
	"testing"
)

func TestShareBlob(t *testing.T) {
	data := []byte("\x89PNG\r\n\x1a\n\x00\xFF")
	blob := shareBlob(data)
	if got := blob.Get("type").String(); got != "image/png" {
		t.Fatalf("clipboard MIME type %q", got)
	}
	buf, err := await(t.Context(), blob.Call("arrayBuffer"), js.Undefined())
	if err != nil {
		t.Fatal(err)
	}
	got := make([]byte, buf.Get("byteLength").Int())
	js.CopyBytesToGo(got, js.Global().Get("Uint8Array").New(buf))
	if !bytes.Equal(got, data) {
		t.Fatalf("blob contained % x, want % x", got, data)
	}
}
