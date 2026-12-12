package frontend

import (
	"encoding/json"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/luyh7/codex-usage-dashboard/internal/model"
)

type modelPeriod struct{ key, start, end, zone string }

// nil means that the new interval has not loaded yet. A non-nil empty
// list is an authoritative response and clears any selection.
func sameModels(a, b []string) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

func (c *screen) prepareModelOptions() {
	dates := modelPeriod{c.period.Peek(), c.params.Get("start"), c.params.Get("end"), c.params.Get("timezone")}
	if c.modelDates != dates {
		c.modelDates = dates
		c.models.Set(nil)
	}
}

func (c *screen) updateModelOptions(rows []model.ModelTotal) bool {
	options := make([]string, 0, len(rows))
	for _, row := range rows {
		options = append(options, row.Model)
	}
	c.models.Set(options)
	raw := c.params.Get("model")
	next := modelsInPeriod(raw, options)
	if next == raw {
		return false
	}
	if next == "" {
		c.params.Del("model")
	} else {
		c.params.Set("model", next)
	}
	return true
}

type filterOption struct{ value, label string }
type filterGroup struct {
	key, title string
	multiple   bool
	options    []filterOption
}

func (c *screen) filterGroups() []filterGroup {
	w := c.word
	all := filterOption{"", w("全部", "All")}
	groups := []filterGroup{
		{"environment", w("环境", "Environment"), true, []filterOption{{"", w("全部环境", "All environments")}}},
		{"source", w("状态", "Source"), false, []filterOption{all, {"active", w("活跃", "Active")}, {"archived", w("已归档", "Archived")}}},
		{"agents", w("代理", "Agent"), false, []filterOption{all, {"main", w("主会话", "Main thread")}, {"agents", w("仅子代理", "Subagents only")}}},
		{"model", w("模型", "Models"), true, []filterOption{{"", w("全部模型", "All models")}}},
	}
	for _, src := range c.sources {
		groups[0].options = append(groups[0].options, filterOption{src.ID, src.Label})
	}
	for _, model := range c.models.Peek() {
		groups[3].options = append(groups[3].options, filterOption{model, model})
	}
	for i, g := range groups {
		if g.key == "model" {
			continue
		}
		for _, v := range choices(c.params.Get(g.key)) {
			if !slices.ContainsFunc(g.options, func(o filterOption) bool { return o.value == v }) {
				groups[i].options = append(groups[i].options, filterOption{v, v})
			}
		}
	}
	return groups
}
func choices(raw string) []string {
	if raw == "" {
		return nil
	}
	var selected []string
	if json.Unmarshal([]byte(raw), &selected) != nil {
		return []string{raw}
	}
	return selected
}
func toggleChoice(raw string, multi bool, value string) string {
	if !multi || value == "" {
		return value
	}
	old := choices(raw)
	if i := slices.Index(old, value); i >= 0 {
		old = slices.Delete(old, i, i+1)
	} else {
		old = append(old, value)
	}
	return encodeChoices(old)
}
func modelsInPeriod(raw string, available []string) string {
	selected := choices(raw)
	kept := slices.DeleteFunc(selected, func(model string) bool { return !slices.Contains(available, model) })
	if len(kept) == len(selected) {
		return raw
	}
	return encodeChoices(kept)
}
func encodeChoices(selected []string) string {
	if len(selected) == 0 {
		return ""
	}
	if len(selected) == 1 {
		return selected[0]
	}
	b, _ := json.Marshal(selected)
	return string(b)
}
func (c *screen) chips() {
	ui.Dynamic(func() {
		c.draftFilter.Get()
		c.summary.Get()
		groups := c.filterGroups()
		if c.params.Get("search") == "" && !slices.ContainsFunc(groups, func(g filterGroup) bool { return c.params.Get(g.key) != "" }) {
			return
		}
		ui.Row().Style(s.MarginTop(10), s.Gap(6), s.PaddingLeft(func() float32 {
			if c.host.Size().Peek().Width > 1000 {
				return 146
			}
			return 0
		}()), s.Wrap(true), s.NoShrink(true)).Children(func() {
			if q := c.params.Get("search"); q != "" {
				ui.Button("").Label(c.word("清除搜索", "Clear search")).Style(control, s.Height(27), s.Background(highlight)).OnClick(func() { c.search.Set("") }).Children(func() {
					ui.Text(c.word("搜索：", "Search: ")+q).Style(small, s.MaxWidth(150)).TooltipTruncated()
					icon("close", 12, green)
				})
			}
			for _, g := range groups {
				raw := c.params.Get(g.key)
				for _, v := range choices(raw) {
					label := v
					for _, o := range g.options {
						if o.value == v {
							label = o.label
							break
						}
					}
					ui.Button("").Style(control, s.Height(27), s.Padding(0, 8), s.Background(highlight), s.BorderColor(s.Hex("#c4e8db")), s.Gap(6)).
						Label(c.word("移除筛选 ", "Remove filter ") + label).
						OnClick(func() {
							c.params.Set(g.key, toggleChoice(raw, g.multiple, v))
							if !g.multiple {
								c.params.Del(g.key)
							}
							c.reload(false)
						}).
						Children(func() {
							ui.Text(g.title+"："+label).Style(small, s.TextColor(green), s.MaxWidth(180)).TooltipTruncated()
							icon("close", 12, green)
						})
				}
			}
			ui.Button(c.word("清除全部", "Clear all")).Style(control, s.Height(27), s.BorderWidth(0), s.FontSize(12)).OnClick(func() {
				for _, g := range groups {
					c.params.Del(g.key)
				}
				c.params.Del("search")
				c.search.Set("")
				c.reload(false)
			})
		})
	})
}
func (c *screen) filterPanel(anchor ui.Element, phone bool) {
	w := c.word
	content := func(box ui.Element) {
		size := c.host.Size().Peek()
		limit := size.Height - anchor.Bounds().Y - anchor.Bounds().H - 22
		height := func() float32 {
			if phone || len(c.models.Get()) > 3 || len(c.sources) > 3 {
				return min(float32(475), limit)
			}
			return min(float32(383), limit)
		}
		box.Style(panel, s.Width(min(float32(460), size.Width-24)), s.Height(height), s.Padding(0), s.Gap(0))
		values := map[string]*ui.Signal[string]{}
		for _, g := range c.filterGroups() {
			values[g.key] = ui.NewSignal(c.params.Get(g.key))
		}
		// An open panel may receive new options while the user is editing.
		// Keep its drafts separate from the applied filters.
		ui.WatchFunc(c.models.Get, func(options, _ []string) {
			if options != nil {
				v := values["model"]
				v.Set(modelsInPeriod(v.Peek(), options))
			}
		}, sameModels)
		ui.ScrollView().Style(fillY).Children(func() {
			ui.Column().Style(s.Gap(9), s.Padding(17, 18, 6), s.NoShrink(true)).Children(func() {
				ui.Dynamic(func() {
					c.models.Get()
					for _, g := range c.filterGroups() {
						draft := values[g.key]
						ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
							ui.Text(g.title).Style(s.FontSize(12), s.FontWeight(s.Bold))
							if g.multiple {
								ui.Text(w("可多选", "Multiple")).Style(small, s.FontSize(11))
							}
							if g.key == "environment" {
								spacer()
								iconButton("close", w("关闭", "Close"), 18, func() { c.filters.Set(false) }).Style(s.BorderWidth(0))
							}
						})
						ui.Row().Style(s.Gap(6), s.Wrap(true), s.MarginBottom(7)).Children(func() {
							for _, o := range g.options {
								on := func() bool {
									raw := draft.Get()
									return raw == "" && o.value == "" || slices.Contains(choices(raw), o.value)
								}
								option := ui.Button("").Label(o.label).Style(control, s.Height(32), s.FontSize(12), s.FontWeight(s.Regular), s.Padding(0, 10), s.Gap(4), s.Background(func() s.Color {
									if on() {
										return highlight
									}
									return paper
								}), s.TextColor(func() s.Color {
									if on() {
										return green
									}
									return faded
								}), s.BorderColor(func() s.Color {
									if on() {
										return s.Hex("#a8e1ce")
									}
									return edge
								})).
									OnClick(func() { draft.Set(toggleChoice(draft.Peek(), g.multiple, o.value)) }).Children(func() {
									ui.Show(on, func() { icon("check", 14, green) })
									ui.Text(o.label).Style(s.MaxWidth(200), s.SingleLine(true))
								})
								hintIfTruncated(option, o.label)
							}
						})
					}
				})
			})
		})
		ui.Row().Style(s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.Padding(12, 18), s.Gap(12), s.Justify(s.End), s.BorderColor(edge), s.NoShrink(true)).Children(func() {
			ui.Button(w("清除筛选", "Clear filters")).Style(control, s.Height(32), s.FontSize(12)).Disabled(func() bool {
				for _, draft := range values {
					if draft.Get() != "" {
						return false
					}
				}
				return true
			}).OnClick(func() {
				for _, v := range values {
					v.Set("")
				}
			})
			ui.Button(w("确定", "Apply")).Style(selected, s.Height(32), s.Width(72), s.FontSize(12)).OnClick(func() {
				changed := false
				for k, v := range values {
					if c.params.Get(k) == v.Peek() {
						continue
					}
					changed = true
					if x := v.Peek(); x != "" {
						c.params.Set(k, x)
					} else {
						c.params.Del(k)
					}
				}
				c.filters.Set(false)
				if changed {
					c.reload(false)
				}
			})
		})
	}
	ui.Popover(anchor, c.filters, content, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 8, EdgeMargin: 12})
}
