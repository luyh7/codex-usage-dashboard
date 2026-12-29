package frontend

import (
	"bytes"
	"image/png"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (c *screen) shareButton() {
	label := c.word("分享", "Share")
	ui.Button("").Label(label).Style(control, s.Height(40), s.Background(highlight), s.BorderColor(s.Hex("#bce9d7")), s.TextColor(green)).
		Disabled(func() bool {
			// Reload clears the query token until the new totals arrive.
			c.draftFilter.Get()
			return c.summary.Get().Count == 0 || c.token == ""
		}).OnClick(func() {
		c.sharing.Set(newShareCard(c.summary.Peek(), c.rangeInfo.Peek(), c.calendarToday(), c.lang.Peek() == "en"))
	}).Children(func() {
		icon("share", 18, green)
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold))
	})
}

func (c *screen) shareDialog(card *shareCard, box ui.Element) {
	w := card.word
	showCost := ui.NewSignal(true)
	image := ui.NewSignal[*ui.Bitmap](nil)
	message := ui.NewSignal("")
	busy := ui.NewSignal(false)
	var data []byte
	ui.Watch(showCost.Get, func(visible, _ bool) {
		// ui.Render uses the shared text system. Schedule it outside the current frame.
		active := true
		ui.OnCleanup(func() { active = false })
		image.Set(nil)
		message.Set("")
		c.host.Post(func() {
			if !active {
				return
			}
			img := card.render(visible)
			buf := new(bytes.Buffer)
			encoder := png.Encoder{CompressionLevel: png.BestSpeed}
			if err := encoder.Encode(buf, img); err != nil {
				message.Set(w("生成图片失败", "Could not create image"))
				return
			}
			data = buf.Bytes()
			image.Set(ui.NewBitmap(img))
		})
	})
	title := w("分享用量", "Share usage")
	size := c.host.Size()
	box.Label(title).Style(panel, s.MinWidth(0), s.MaxWidth(604), s.Padding(0), s.Gap(0), s.Width(func() float32 { return min(604, size.Get().Width-48) }))
	ui.DynamicOn(size.Get, func(v ui.Size) {
		narrow := v.Width < 510
		pad, gap := 20, 14
		if narrow || v.Height < 530 {
			pad, gap = 12, 9
		}
		width := int(min(604, v.Width-48)) - 2*pad - 2
		available := int(v.Height) - 48 - 2*pad - 3*gap - (32 + 21 + 38 + 2)
		height := max(36, min(available, width*shareHeight/shareWidth))
		ui.Column().Style(s.Padding(pad), s.Gap(gap)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Height(32)).Children(func() {
				ui.Text(title).Style(s.FontSize(19), s.FontWeight(s.Bold), flex)
				iconButton("close", w("关闭", "Close"), 30, func() { c.sharing.Set(nil) })
			})
			ui.Box().Style(s.Height(height), s.Align(s.Center), s.Justify(s.Center), s.Radius(12), s.Background(wash)).Children(func() {
				ui.DynamicOn(image.Get, func(b *ui.Bitmap) {
					if b == nil {
						ui.Show(func() bool { return message.Get() == "" }, func() {
							ui.Spinner().Style(s.Width(24), s.Height(24))
						})
						return
					}
					ui.Image(b).Label(w("用量分享图", "Usage card")).Style(s.Width(height*shareWidth/shareHeight), s.Height(height), s.Radius(12))
				})
			})
			ui.Row().Style(s.Height(21), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Checkbox(showCost, w("显示费用", "Show cost")).Style(s.FontSize(13)).Disabled(busy.Get)
				ui.Text(func() string {
					if msg := message.Get(); msg != "" {
						return msg
					}
					return w("仅含时段和汇总数据", "Period and totals only")
				}).Style(small, s.FontSize(11), flex, s.TextAlign(s.End))
			})
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				disabled := func() bool { return image.Get() == nil || busy.Get() }
				begin := func() {
					busy.Set(true)
					message.Set("")
				}
				if canCopySharePNG() {
					shareAction("copy", w("复制图片", "Copy image"), control, ink).Disabled(disabled).OnClick(func() {
						begin()
						c.copySharePNG(data, func(err error) {
							busy.Set(false)
							if err != nil {
								message.Set(w("复制失败，请保存图片", "Copy failed. Try saving."))
								return
							}
							message.Set(w("图片已复制", "Image copied"))
						})
					})
				}
				shareAction("import", w("保存图片", "Save image"), selected, paper).Disabled(disabled).OnClick(func() {
					begin()
					c.saveSharePNG(data, "codex-night.png", func(saved bool, err error) {
						busy.Set(false)
						if err != nil {
							message.Set(w("保存失败，请重试", "Could not save image"))
							return
						}
						if saved {
							message.Set(w("已导出 PNG", "PNG exported"))
						}
					})
				})
			})
		})
	})
}

func shareAction(key, label string, style s.Attr, color s.Color) ui.Element {
	return ui.Button("").Label(label).Style(style, flex, s.Justify(s.Center), s.Padding(0, 4)).Children(func() {
		icon(key, 17, color)
		ui.Text(label).Style(s.FontWeight(s.Semibold), s.FontSize(13))
	})
}
