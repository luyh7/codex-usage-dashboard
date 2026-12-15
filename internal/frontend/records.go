package frontend

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func (c *screen) disclosures(scroll ui.Element) {
	w := c.word
	open := ui.NewSignal("")
	for i, key := range []string{"events", "info"} {
		title := []string{w("用量事件", "Usage events"), w("更多信息", "More information")}[i]
		var header ui.Element
		header = ui.Button("").Label(title).Style(control, s.Width(s.Fill), s.Height(47), s.Justify(s.Start), s.Padding(0, 5), s.BorderWidth(1, 0, 0, 0), s.Radius(0)).
			OnClick(func() {
				if open.Peek() == key {
					open.Set("")
				} else {
					open.Set(key)
				}
			}).Children(func() {
			icon([]string{"events", "info"}[i], 19, faded)
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold))
			if i == 0 {
				ui.Text(func() string {
					if d := c.detail.Get(); d != nil {
						return grouped(int64(len(d.Times)))
					}
					return ""
				}).Style(small)
			}
			spacer()
			ui.Dynamic(func() {
				name := "chevron"
				if open.Get() == key {
					name = "down"
				}
				icon(name, 16, faded)
			})
		})
		ui.Show(func() bool { return open.Get() == key }, func() {
			r := scroll.Bounds()
			if key == "info" {
				ui.Column().Style(s.MinHeight(max(130, r.H-63)), s.NoShrink(true)).Children(c.information)
			} else {
				ui.Column().Style(s.Height(max(120, r.H-112)), s.NoShrink(true)).Children(func() { c.events(r.W < 570) })
			}
			header.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start, NearestContainer: true, Animation: &ui.Animation{Duration: 220 * time.Millisecond}})
		})
	}
}

func sessionQuery(d *Inspection) string {
	return url.Values{"snapshot_token": {d.Revision}, "id": {d.UID}}.Encode()
}

const eventPageSize = 50
const eventModelWidth = 184

type eventPage struct {
	Events []Event `json:"events"`
	Offset int     `json:"offset"`
	err    string
}

// A snapshot owns its page requests. Rows in view share a request, even
// when the reader is hundreds of pages past the newest event.
type eventSource struct {
	detail *Inspection
	ctx    context.Context
	pages  map[int]*ui.Signal[*eventPage]
}

func (c *screen) loadEventPage(src *eventSource, offset int, data *ui.Signal[*eventPage]) {
	data.Set(nil)
	path := "/api/v2/events?" + sessionQuery(src.detail) + "&limit=" + strconv.Itoa(eventPageSize) + "&offset=" + strconv.Itoa(offset)
	go func() {
		ctx, stop := context.WithTimeout(src.ctx, 15*time.Second)
		defer stop()
		var page eventPage
		err := c.request(ctx, path, nil, &page)
		c.host.Post(func() {
			if src.ctx.Err() != nil {
				return
			}
			if err != nil {
				page.err = err.Error()
			} else if page.Offset != offset || len(page.Events) != min(eventPageSize, len(src.detail.Times)-offset) {
				page.err = c.word("记录已变更，请重试", "Events changed. Retry.")
			}
			data.Set(&page)
		})
	}()
}

func (c *screen) events(narrow bool) {
	w := c.word
	rows := ui.NewSignalFunc([]int(nil), nil)
	source := ui.NewSignal[*eventSource](nil)
	ui.Watch(c.detail.Get, func(d, _ *Inspection) {
		if d == nil {
			return
		}
		ctx, stop := context.WithCancel(context.Background())
		ui.OnCleanup(stop)
		source.Set(&eventSource{detail: d, ctx: ctx, pages: make(map[int]*ui.Signal[*eventPage])})
		// The compact timeline is chronological, but event pages are newest
		// first. Key by chronological index so new arrivals keep the same row.
		if n := len(d.Times); n != len(rows.Peek()) {
			indices := make([]int, n)
			for i := range indices {
				indices[i] = n - 1 - i
			}
			rows.Set(indices)
		}
	})
	titles := []string{"Tokens", w("输入", "Input"), w("缓存", "Cached"), w("输出", "Output"), w("推理", "Reason"), "tok/s"}
	if !narrow {
		ui.Row().Style(s.Height(48), s.Align(s.Center), s.NoShrink(true), s.Padding(0, 9), s.BorderColor(edge), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(w("最近更新", "Updated")).Style(small, s.Width(76))
			ui.Text(w("模型", "Model")).Style(small, s.Width(eventModelWidth))
			for i, t := range titles {
				label := ""
				if i == 5 {
					label = w("每秒生成的输出 token 数", "Output tokens per second")
				}
				rightHintCell(t, label, flex, small, s.FontSize(11))
			}
		})
	}
	height := float32(43)
	if narrow {
		height = 171
	}
	ui.List(rows, func(i int) int { return i }, func(i int, _ ui.ListRow) {
		// Keep this row readable until its replacement arrives.
		var last *Event
		ui.Dynamic(func() {
			src := source.Get()
			j := len(src.detail.Times) - 1 - i
			if j < 0 {
				return
			}
			offset := j / eventPageSize * eventPageSize
			data := src.pages[offset]
			if data == nil {
				data = ui.NewSignal[*eventPage](nil)
				src.pages[offset] = data
				c.loadEventPage(src, offset, data)
			}
			page := data.Get()
			if page != nil && page.err != "" {
				ui.Row().Style(s.Align(s.Center)).Children(func() {
					ui.Text(page.err).Style(small, flex)
					action(w("重试", "Retry"), false, func() {
						c.loadEventPage(src, offset, data)
					})
				})
				return
			}
			if page != nil {
				last = &page.Events[j-offset]
			}
			if last == nil {
				ui.Text(w("正在读取…", "Loading…")).Style(small, s.Padding(10))
				return
			}
			c.eventRow(src.detail, last, narrow, height, titles)
		})
	}).RowHeight(height).RowStyle(s.Padding(0)).Label(w("用量事件", "Usage events")).Style(fillY)
	ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { ui.Text(w("暂无记录", "No events")).Style(small) })
}

func (c *screen) eventRow(d *Inspection, e *Event, narrow bool, height float32, titles []string) {
	var speed Speed
	speed.AddEvent(e)
	values := [5]int64{e.Last.Total, e.Last.Input, e.Last.Cached, e.Last.Output, e.Last.Reason}
	model := func() { c.sessionTags(&Session{Model: cmp.Or(e.Model, d.Model), Effort: d.Effort, Tier: e.Tier}, 120) }
	number := func(i int) {
		var value, label string
		if i == 5 {
			value, label = speedText(speed), c.speedHint(speed)
		} else {
			value, label = compact(values[i]), grouped(values[i])+" tokens"
		}
		if narrow {
			hintFor(ui.Text(value).Focusable().Style(s.FontSize(12), s.SingleLine(true), s.AlignSelf(s.Start)), label)
		} else {
			rightHintCell(value, label, flex, s.FontSize(12))
		}
	}
	style := s.Of(s.Height(height), s.BorderColor(hair), s.BorderWidth(0, 0, 1, 0))
	if narrow {
		ui.Column().Style(style, s.Padding(14, 12), s.Gap(15)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() { model(); spacer(); c.timestamp(e.Timestamp) })
			for j := range 2 {
				ui.Row().Children(func() {
					for k := range 3 {
						i := j*3 + k
						ui.Column().Style(flex, s.Gap(7)).Children(func() { ui.Text(titles[i]).Style(small, s.FontSize(11)); number(i) })
					}
				})
			}
		})
	} else {
		ui.Row().Style(style, s.Padding(0, 9), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Width(76)).Children(func() { c.timestamp(e.Timestamp) })
			ui.Row().Style(s.Width(eventModelWidth), s.Gap(5), s.Align(s.Center)).Children(model)
			for i := range titles {
				number(i)
			}
		})
	}
}

func speedText(v Speed) string {
	if v.Count == 0 || v.Duration <= 0 || v.Output <= 0 {
		return "—"
	}
	n := float64(v.Output) * 1000 / float64(v.Duration)
	if n < .1 {
		return strconv.FormatFloat(n, 'g', 2, 64)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", n), ".0")
}
func speedLabel(speed Speed) string {
	value := speedText(speed)
	if value == "—" {
		return value
	}
	return "≈" + value + " tok/s"
}

func usageHint(t Totals) string {
	return strings.TrimPrefix(speedLabel(t.Speed), "≈")
}

func (c *screen) speedHint(speed Speed) string {
	if speed.Count == 0 {
		return c.word("没有可用于估算 TPS 的请求计时记录。", "No eligible request timings for TPS.")
	}
	return fmt.Sprintf(c.word("估算 TPS 为总输出除以总计时时长，包含推理。有效请求 %d 条，其中 %d 条从首个 token 开始计时，其余使用完整请求耗时。", "Estimated TPS is output divided by timed duration, including reasoning. Of %d eligible requests, %d use time from the first token. Others use the full request duration."), speed.Count, speed.First)
}

func (c *screen) information() {
	w := c.word
	// Keep the previous response visible while the next snapshot loads so
	// a short loading placeholder cannot clamp a long scroll position.
	type result struct {
		detail *Inspection
		info   Information
	}
	data := ui.NewAsync(c.detail.Get, func(parent context.Context, d *Inspection) (*result, error) {
		if d == nil {
			return nil, nil
		}
		ctx, cancel := context.WithTimeout(parent, 15*time.Second)
		defer cancel()
		r := &result{detail: d}
		err := c.request(ctx, "/api/v2/session?timeline=info&"+sessionQuery(d), nil, &r.info)
		return r, err
	})
	ui.Errored(func(err error, _ func()) { ui.Text(err.Error()).Style(small, s.Margin(10, 0)) }, func() {
		ui.Loading(func() { ui.Text(w("正在读取…", "Loading…")).Style(small, s.Margin(10, 0)) }, func() {
			ui.DynamicOn(data.Get, func(r *result) {
				if r == nil {
					return
				}
				c.informationRows(r.detail, &r.info)
			})
		})
	})
}

func (c *screen) duration(ms int64) string {
	unit, label := int64(1000), c.word("秒", "sec")
	switch {
	case ms >= 3600000:
		unit, label = 3600000, c.word("小时", "hr")
	case ms >= 60000:
		unit, label = 60000, c.word("分钟", "min")
	}
	value := math.Round(float64(max(0, ms))*10/float64(unit)) / 10
	return strconv.FormatFloat(value, 'f', -1, 64) + " " + label
}

func (c *screen) informationRows(d *Inspection, info *Information) {
	w := c.word
	ui.Column().Style(s.Gap(12), s.Padding(4, 2, 14)).Children(func() {
		for i, msg := range []string{info.Prompt, info.Answer} {
			if msg == "" {
				continue
			}
			heading([]string{w("首条提问", "First prompt"), w("最后回复", "Last response")}[i])
			ui.Text(msg).Style(s.FontSize(13), s.TextColor(faded), s.Padding(10), s.Background(wash), s.Radius(9))
		}
		if len(d.Prices) > 0 {
			heading(w("计价模型", "Model pricing"))
			for _, group := range d.Prices {
				ui.Column().Style(s.Background(wash), s.Padding(12), s.Gap(8), s.Radius(10)).Children(func() { c.priceTable(group, d.Effort) })
			}
		}
		if len(info.Tools) > 0 {
			heading(w("工具调用", "Tool calls"))
			ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
				for _, name := range slices.Sorted(maps.Keys(info.Tools)) {
					tag(fmt.Sprintf("%s × %d", name, info.Tools[name]), wash, ink, 210)
				}
			})
		}
		heading(w("会话信息", "Session information"))
		for _, field := range [][2]string{
			{w("会话 ID", "Session ID"), d.ID}, {w("日志路径", "Log path"), d.Path}, {w("项目", "Project"), d.Cwd}, {w("分支", "Branch"), d.Branch},
			{w("开始", "Started"), c.at(d.Start, "2006-01-02 15:04:05")}, {w("更新", "Updated"), c.at(d.End, "2006-01-02 15:04:05")},
			{w("耗时", "Duration"), c.duration(d.Duration)}, {w("完成轮次", "Turns"), fmt.Sprintf("%d / %d", d.Completed, d.Turns)},
			{w("环境", "Environment"), d.Env}, {w("模型", "Model"), d.Model}, {w("推理强度", "Effort"), d.Effort},
			{"CLI", info.CLI}, {w("解析错误", "Parse errors"), fmt.Sprint(info.ParseErrors)},
		} {
			label, value := field[0], field[1]
			if value == "" {
				continue
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(label).Style(small, s.Width(85))
				ui.Text(value).Style(flex, s.FontSize(12)).TooltipTruncated()
				if value == d.Path || value == d.ID || value == d.Cwd {
					copied := ui.NewSignal(false)
					ui.Dynamic(func() {
						glyph, hint := "copy", w("复制", "Copy")
						if copied.Get() {
							glyph = "check"
							hint = w("已复制", "Copied")
						}
						iconButton(glyph, hint, 26, func() { c.host.WriteClipboard(value); copied.Set(true) })
					})
				}
			})
		}
		if d.Tier != "" {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(w("服务等级", "Service tier")).Style(small, s.Width(85))
				if label := serviceTierLabel(d.Tier); label != "" {
					serviceTierTag(label)
				} else {
					ui.Text(d.Tier).Style(flex, s.FontSize(12)).TooltipTruncated()
				}
			})
		}
	})
}
