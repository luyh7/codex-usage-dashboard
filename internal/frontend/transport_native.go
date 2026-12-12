//go:build !js

package frontend

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func send(ctx context.Context, endpoint, method, token, typ string, body []byte, out any) error {
	req, e := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if e != nil {
		return e
	}
	if body != nil {
		req.Header.Set("Content-Type", typ)
		req.Header.Set("X-Codex-Write-Token", token)
	}
	r, e := http.DefaultClient.Do(req)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode == 204 {
		return nil
	}
	if r.StatusCode != 200 {
		var msg struct{ Error, Code string }
		json.NewDecoder(r.Body).Decode(&msg)
		if r.StatusCode == 503 && msg.Code == "index_loading" {
			return errIndexLoading
		}
		return errors.New(cmp.Or(msg.Error, r.Status))
	}
	if out == nil {
		_, e = io.Copy(io.Discard, r.Body)
		return e
	}
	if err := json.NewDecoder(r.Body).Decode(out); err != nil {
		return err
	}
	_, e = io.Copy(io.Discard, r.Body)
	return e
}
