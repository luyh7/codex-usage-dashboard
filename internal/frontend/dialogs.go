package frontend

import (
	"context"
	"encoding/json"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func (c *screen) post(path string, body []byte, done func()) {
	go func() {
		err := c.request(context.Background(), path, body, nil)
		c.host.Post(func() {
			if err != nil {
				if path == "/api/remotes/import-file" && err.Error() == "current device requires confirmation" {
					c.pendingImport = body
					c.confirmImport.Set(true)
					return
				}
				c.status.Set(err.Error())
				return
			}
			if done != nil {
				done()
			}
			c.reload(false)
		})
	}()
}
func (c *screen) dialogs() {
	w := c.word
	ui.Dialog(c.confirmImport, func(box ui.Element) {
		box.Style(s.Gap(14), s.Width(min(float32(370), c.host.Size().Peek().Width-24)))
		ui.Text(w("导入本机快照？", "Import this device’s snapshot?")).Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text(w("如果本机仍保留这些日志，用量会重复计算。", "Usage will be counted twice if the same logs are still present locally."))
		ui.Row().Style(s.Justify(s.End), s.Gap(10)).Children(func() {
			action(w("取消", "Cancel"), false, func() { c.pendingImport = nil; c.confirmImport.Set(false) })
			action(w("确认导入", "Import anyway"), true, func() {
				data := c.pendingImport
				c.pendingImport = nil
				c.confirmImport.Set(false)
				c.post("/api/remotes/import-file?allow_current_device=true", data, nil)
			})
		})
	})
}
func (c *screen) mutate(op string, r Remote, label string) {
	data, _ := json.Marshal(map[string]any{"device_short_code": r.Code, "label": label, "confirm": op == "delete"})
	c.post("/api/remotes/"+op, data, nil)
}
func (c *screen) importData(b []byte) {
	c.post("/api/remotes/import-file", b, nil)
}
func (c *screen) exportURL(redact bool) string {
	path := c.base + "/api/export.json.gz"
	if redact {
		path += "?mode=redacted"
	}
	return path
}
