package frontend

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func (c *screen) disclosures(d *Inspection, scroll ui.Element) {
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
				ui.Text(grouped(int64(len(d.Times)))).Style(small)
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
				ui.Column().Style(s.MinHeight(max(130, r.H-63)), s.NoShrink(true)).Children(func() { c.information(d) })
			} else {
				ui.Column().Style(s.Height(max(120, r.H-112)), s.NoShrink(true)).Children(func() { c.events(d, r.W < 535) })
			}
			header.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start, NearestContainer: true, Animation: &ui.Animation{Duration: 220 * time.Millisecond}})
		})
	}
}

// Fetch only the expanded section. Closing it or changing sessions cancels
// the pending page, so a late response cannot overwrite another selection.
func section[T any](c *screen, path string, show func(*T)) {
	value := ui.NewSignal[*T](nil)
	failed := ui.NewSignal("")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	ui.OnCleanup(cancel)
	go func() {
		var result T
		err := c.request(ctx, path, nil, &result)
		c.host.Post(func() {
			if ctx.Err() == context.Canceled {
				return
			}
			if err != nil {
				failed.Set(err.Error())
				return
			}
			value.Set(&result)
		})
	}()
	ui.Dynamic(func() {
		if data := value.Get(); data != nil {
			show(data)
			return
		}
		msg := failed.Get()
		if msg == "" {
			msg = c.word("正在读取…", "Loading…")
		}
		ui.Text(msg).Style(small, s.Margin(10, 0))
	})
}
func sessionQuery(d *Inspection) string {
	return url.Values{"snapshot_token": {d.Revision}, "id": {d.UID}}.Encode()
}

type eventPage struct {
	Events []Event `json:"events"`
	Next   string  `json:"next_cursor"`
	Offset int     `json:"offset"`
}
type eventItem struct {
	n     int
	event *Event
}

func (c *screen) events(d *Inspection, narrow bool) {
	w := c.word
	rows := ui.NewSignalFunc([]eventItem{{n: -1}}, nil)
	ctx, stop := context.WithCancel(context.Background())
	ui.OnCleanup(stop)
	cursor := ""
	busy := false
	retry := ui.NewSignal("")
	load := func() {
		if busy || ctx.Err() != nil || len(rows.Peek()) == 0 || rows.Peek()[len(rows.Peek())-1].event != nil {
			return
		}
		busy = true
		retry.Set("")
		path := "/api/v2/events?" + sessionQuery(d) + "&limit=50&cursor=" + url.QueryEscape(cursor)
		go func() {
			var page eventPage
			deadline, done := context.WithTimeout(ctx, 15*time.Second)
			defer done()
			err := c.request(deadline, path, nil, &page)
			c.host.Post(func() {
				if ctx.Err() != nil {
					return
				}
				busy = false
				if err != nil {
					retry.Set(err.Error())
					return
				}
				items := rows.Peek()
				if page.Offset != len(items)-1 || page.Next != "" && (len(page.Events) == 0 || page.Next == cursor) {
					retry.Set(w("记录已变更，请重试", "Events changed. Retry."))
					return
				}
				items = items[:len(items)-1]
				for i := range page.Events {
					items = append(items, eventItem{len(items), &page.Events[i]})
				}
				cursor = page.Next
				if cursor != "" {
					items = append(items, eventItem{n: -len(items) - 1})
				}
				rows.Set(items)
			})
		}()
	}
	titles := []string{"Tokens", w("输入", "Input"), w("缓存", "Cached"), w("输出", "Output"), w("推理", "Reason"), "tok/s"}
	if !narrow {
		ui.Row().Style(s.Height(48), s.Align(s.Center), s.NoShrink(true), s.Padding(0, 9), s.BorderColor(edge), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(w("最近更新", "Updated")).Style(small, s.Width(76))
			ui.Text(w("模型", "Model")).Style(small, s.Width(120))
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
	ui.List(rows, func(v eventItem) int { return v.n }, func(v eventItem, _ ui.ListRow) {
		if v.event == nil {
			c.host.Post(load)
			ui.Dynamic(func() {
				if msg := retry.Get(); msg != "" {
					ui.Row().Style(s.Align(s.Center)).Children(func() {
						ui.Text(msg).Style(small, flex)
						action(w("重试", "Retry"), false, load)
					})
				} else {
					ui.Text(w("正在读取…", "Loading…")).Style(small, s.Padding(10))
				}
			})
			return
		}
		e := v.event
		var speed Speed
		speed.AddEvent(e)
		values := [5]int64{e.Last.Total, e.Last.Input, e.Last.Cached, e.Last.Output, e.Last.Reason}
		model := func() { c.modelTag(&Session{Model: cmp.Or(e.Model, d.Model), Effort: d.Effort, Tier: e.Tier}, 120) }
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
				ui.Row().Style(s.Align(s.Center)).Children(func() { model(); spacer(); c.timestamp(e.Timestamp) })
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
				ui.Row().Style(s.Width(120)).Children(model)
				for i := range titles {
					number(i)
				}
			})
		}
	}).EstimatedRowHeight(height).RowStyle(s.Padding(0)).Label(w("用量事件", "Usage events")).Style(fillY)
	ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { ui.Text(w("暂无记录", "No events")).Style(small) })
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

func (c *screen) information(d *Inspection) {
	w := c.word
	section(c, "/api/v2/session?timeline=info&"+sessionQuery(d), func(info *Information) {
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
				{w("耗时", "Duration"), (time.Duration(d.Duration) * time.Millisecond).String()}, {w("完成轮次", "Turns"), fmt.Sprintf("%d / %d", d.Completed, d.Turns)},
				{w("环境", "Environment"), d.Env}, {w("模型", "Model"), d.Model}, {w("推理强度", "Effort"), d.Effort}, {w("服务等级", "Service tier"), d.Tier},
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
		})
	})
}
