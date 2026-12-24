package frontend

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

// The API already groups days in the display timezone. Index all three
// resolutions once so changing the visible page needs no new request.
type calendarUsage struct {
	tokens   map[string]int64
	earliest time.Time
	status   string
}

func calendarTotals(days []Day, today time.Time) *calendarUsage {
	u := &calendarUsage{tokens: make(map[string]int64), earliest: today}
	for _, d := range days {
		day := parseDay(d.Date)
		if day.IsZero() || day.After(today) {
			continue
		}
		if day.Before(u.earliest) {
			u.earliest = day
		}
		key := day.Format(time.DateOnly)
		u.tokens[key] += d.Usage.Total
		u.tokens[key[:7]] += d.Usage.Total
		u.tokens[key[:4]] += d.Usage.Total
	}
	return u
}

func (u *calendarUsage) value(key string) (short, full string) {
	if u.status != "" {
		return "—", u.status
	}
	n := u.tokens[key]
	return compact(n), grouped(n) + " tokens"
}

type calendarView int

const (
	calendarDays calendarView = iota
	calendarMonths
	calendarYears
)

func monthStart(d time.Time) time.Time {
	return d.AddDate(0, 0, 1-d.Day())
}

func (v calendarView) pageStart(d time.Time) time.Time {
	switch v {
	case calendarYears:
		return time.Date(d.Year()/12*12, 1, 1, 0, 0, 0, 0, time.UTC)
	case calendarMonths:
		return time.Date(d.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	default:
		return monthStart(d)
	}
}

// Month and year grids each show twelve periods, in four rows of three.
func (v calendarView) shift(d time.Time, n int) time.Time {
	if v == calendarYears {
		return d.AddDate(n, 0, 0)
	}
	return d.AddDate(0, n, 0)
}

func (v calendarView) span(d, today time.Time) (start, end time.Time) {
	if v == calendarDays {
		return d, d
	}
	start = monthStart(d)
	if v == calendarYears {
		start = start.AddDate(0, 1-int(start.Month()), 0)
	}
	end = v.shift(start, 1).AddDate(0, 0, -1)
	if end.After(today) {
		end = today
	}
	return start, end
}

// When editing a single endpoint, keep the opposite end fixed.
type calendarAnchor struct {
	date      time.Time
	editStart bool
}

type calendarPicker struct {
	usage             *ui.Signal[*calendarUsage]
	today             time.Time
	month             *ui.Signal[time.Time]
	view              *ui.Signal[calendarView]
	draft, start, end *ui.Signal[string]
	anchor            *ui.Signal[calendarAnchor]
	cells             map[time.Time]ui.Element
	focusAfterMove    time.Time
	keyboard          bool
}

func (p *calendarPicker) show(view calendarView, date time.Time, keyboard bool) {
	p.focusAfterMove, p.keyboard = date, keyboard
	p.month.Set(monthStart(date))
	p.view.Set(view)
}

// Do not show a new hint under a stationary pointer when one grid
// replaces another. Enable pointer hints once the grid has been laid out.
func calendarCellHints(keyboard bool) func(ui.Element, string) {
	ready := ui.NewSignal(keyboard)
	if !keyboard {
		ui.OnFrame(func(ui.Frame) bool {
			ui.Current().Post(func() { ready.Set(true) })
			return false
		})
	}
	return func(b ui.Element, label string) {
		bindHint(b, label, ui.SideTop, nil, func() string {
			if ready.Get() {
				return label
			}
			return ""
		})
	}
}

func (p *calendarPicker) focusCell(b ui.Element, date time.Time) {
	if date == p.focusAfterMove {
		b.AutoFocus(ui.FocusOptions{FocusVisible: p.keyboard})
		p.focusAfterMove = time.Time{}
	}
}

type calendarRange struct {
	start, end time.Time
}

func (v calendarView) interval(a, b, today time.Time) calendarRange {
	a, b = orderedDays(a, b)
	start, _ := v.span(a, today)
	_, end := v.span(b, today)
	return calendarRange{start, end}
}

// One click is a complete period. A second click extends it in either
// direction, even when the two endpoints are on different pages.
func (p *calendarPicker) pick(date time.Time) {
	view := p.view.Peek()
	if view != calendarDays && date.After(p.today) {
		return
	}
	first := p.anchor.Peek().date
	if first.IsZero() {
		first = date
		p.anchor.Set(calendarAnchor{date: date})
	} else {
		p.anchor.Set(calendarAnchor{})
	}
	r := view.interval(first, date, p.today)
	p.draft.Set("custom")
	p.start.Set(dayText(r.start))
	p.end.Set(dayText(r.end))
	if view != calendarDays {
		p.month.Set(monthStart(date))
	}
}

// Changing the level of detail or paging never changes the dates being applied.
func (p *calendarPicker) switchView(view calendarView, keyboard bool) {
	if p.view.Peek() == view {
		return
	}
	p.anchor.Set(calendarAnchor{})
	date := p.month.Peek()
	if date.After(p.today) {
		date = p.today
	}
	date, _ = view.span(date, p.today)
	p.show(view, date, keyboard)
}

// Let the user correct just one bound, including across pages.
func (p *calendarPicker) editEndpoint(start bool, keyboard bool) {
	other, target := parseDay(p.start.Peek()), parseDay(p.end.Peek())
	if start {
		other, target = target, other
	}
	if other.IsZero() || target.IsZero() || other.After(p.today) || target.After(p.today) {
		return
	}
	p.anchor.Set(calendarAnchor{date: other, editStart: start})
	view := p.view.Peek()
	date, _ := view.span(target, p.today)
	if cell, ok := p.cells[date]; ok {
		cell.Focus(ui.FocusOptions{FocusVisible: keyboard})
	} else {
		p.show(view, date, keyboard)
	}
}

func (c *screen) periodField(p *calendarPicker, start bool, value *ui.Signal[string]) {
	w := c.word
	label := w("调整结束日期", "Change end date")
	if start {
		label = w("调整开始日期", "Change start date")
	}
	active := func() bool {
		a := p.anchor.Get()
		return !a.date.IsZero() && a.editStart == start
	}
	b := ui.ButtonBase().Label(label).Checked(active).Style(control, s.Width(s.Fill), s.Height(41), s.Gap(6), s.Padding(0, 8),
		s.Checked(s.Background(highlight), s.BorderColor(mint)), s.FocusVisible(s.BorderColor(green)))
	b.Children(func() {
		icon("calendar", 16, green)
		ui.Text(value).Style(flex, s.FontSize(13), s.SingleLine(true))
		if c.host.Size().Peek().Width >= 375 {
			icon("up", 12, faded)
		}
	})
	hintFor(b, label).OnClick(func() { p.editEndpoint(start, b.FocusVisible()) })
}

func (c *screen) calendarHeading(p *calendarPicker, phone bool) {
	w := c.word
	title := w("选择日期范围", "Choose date range")
	pad, tabWidth := 18, 65
	if phone {
		title = w("日期范围", "Dates")
		pad, tabWidth = 12, 43
	}
	ui.Row().Style(s.Height(60), s.NoShrink(true), s.Padding(0, float32(pad)), s.Gap(8), s.Align(s.Center), s.BorderColor(edge), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		if !phone {
			icon("calendar", 20, green)
		}
		ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold), flex, s.SingleLine(true))
		ui.Row().Style(s.Background(s.Hex("#eef4f6")), s.Padding(3), s.Radius(10), s.Gap(2), s.Align(s.Center)).Children(func() {
			for i, label := range []string{w("按日", "Day"), w("按月", "Month"), w("按年", "Year")} {
				view := calendarView(i)
				active := func() bool { return p.view.Get() == view }
				width := tabWidth
				if phone && c.lang.Peek() == "en" && view == calendarMonths {
					width = 54
				}
				b := ui.Button(label).Checked(active).Style(control, s.Width(width), s.Padding(0, 2), s.Height(30), s.Radius(8),
					s.FontWeight(s.Semibold), s.FontSize(12), s.BorderColor(s.Transparent), s.Background(s.Transparent), s.TextColor(faded),
					s.Checked(s.Background(paper), s.TextColor(green), s.BorderColor(s.Hex("#c6e4d9")), s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(18, 70, 62, .09)})),
					s.Hover(s.Background(highlight), s.BorderColor(s.Hex("#a6dfc6"))), s.Pressed(s.Background(rangePeak)), s.FocusVisible(s.BorderColor(mint)))
				b.OnClick(func() { p.switchView(view, b.FocusVisible()) })
			}
		})
		if phone {
			iconButton("close", w("取消", "Cancel"), 27, func() { c.dates.Set(false) })
		}
	})
}

func (c *screen) calendarNav(p *calendarPicker, view calendarView, phone bool) {
	w := c.word
	prev, next := w("上个月", "Previous month"), w("下个月", "Next month")
	step := 1
	switch view {
	case calendarMonths:
		prev, next = w("上一年", "Previous year"), w("下一年", "Next year")
		step = 12
	case calendarYears:
		prev, next = w("前 12 年", "Previous 12 years"), w("后 12 年", "Next 12 years")
		step = 12
	}
	move := func(delta int) {
		p.month.Set(view.shift(view.pageStart(p.month.Peek()), delta*step))
	}
	gap, pad := 8, 10
	if phone {
		gap, pad = 4, 4
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(float32(gap)), s.Height(36)).Children(func() {
		iconButton("left", prev, 32, func() { move(-1) })
		open := func(target calendarView, label, format string) {
			b := ui.ButtonBase().Label(label).Style(control, s.Height(35), s.Padding(0, float32(pad)), s.Gap(3), s.FontWeight(s.Semibold))
			b.Children(func() {
				ui.Text(func() string { return p.month.Get().Format(format) })
				icon("down", 12, faded)
			})
			hintFor(b, label).OnClick(func() { p.switchView(target, b.FocusVisible()) })
		}
		if view == calendarYears {
			ui.Text(func() string {
				first := view.pageStart(p.month.Get()).Year()
				return fmt.Sprintf("%d – %d", first, first+11)
			}).Style(s.FontWeight(s.Semibold), s.FontSize(14), s.Padding(0, 6))
		} else {
			open(calendarYears, w("选择年份", "Select year"), w("2006年", "2006"))
			if view == calendarDays {
				open(calendarMonths, w("选择月份", "Select month"), w("1月", "Jan"))
			}
		}
		iconButton("chevron", next, 32, func() { move(1) }).Disabled(func() bool {
			return view != calendarDays && view.shift(view.pageStart(p.month.Get()), step).After(p.today)
		})
		spacer()
		navStyle := s.Of(control, s.Height(31), s.Padding(0, 6), s.FontSize(12), s.TextColor(green))
		switch view {
		case calendarDays:
			ui.Button(w("回到今天", "Today")).Style(navStyle).OnClick(func() { p.month.Set(monthStart(p.today)) })
		case calendarMonths:
			ui.Button(w("选择全年", "Full year")).Style(navStyle, s.Background(highlight), s.BorderColor(s.Hex("#b7e8d4"))).OnClick(func() {
				a, b := calendarYears.span(p.month.Peek(), p.today)
				p.anchor.Set(calendarAnchor{})
				p.draft.Set("custom")
				p.start.Set(dayText(a))
				p.end.Set(dayText(b))
			})
		case calendarYears:
			ui.Button(w("回到今年", "This year")).Style(navStyle).OnClick(func() { p.month.Set(monthStart(p.today)) })
		}
	})
}

func (v calendarView) movePeriod(date, today time.Time, key ui.Key) (time.Time, bool) {
	step := 0
	switch key {
	case ui.KeyLeft:
		step = -1
	case ui.KeyRight:
		step = 1
	case ui.KeyUp:
		step = -3
	case ui.KeyDown:
		step = 3
	case ui.KeyPageUp:
		step = -12
	case ui.KeyPageDown:
		step = 12
	case ui.KeyHome:
		return v.pageStart(date), true
	case ui.KeyEnd:
		date, step = v.pageStart(date), 11
	default:
		return date, false
	}
	next := v.shift(date, step)
	if next.After(today) {
		next, _ = v.span(today, today)
	}
	return next, true
}

func (v calendarView) count(r calendarRange, today time.Time) int {
	if r.start.IsZero() || r.end.Before(r.start) || v.interval(r.start, r.end, today) != r {
		return 0
	}
	years := r.end.Year() - r.start.Year()
	if v == calendarYears {
		return years + 1
	}
	return years*12 + int(r.end.Month()-r.start.Month()) + 1
}

// Page totals and range totals use the same display dates. The latter
// may include periods outside the visible year or twelve-year page.
func (u *calendarUsage) rangeTotal(r calendarRange) int64 {
	from, to := r.start.Format(time.DateOnly), r.end.Format(time.DateOnly)
	var total int64
	for key, n := range u.tokens {
		if len(key) == len(time.DateOnly) && key >= from && key <= to {
			total += n
		}
	}
	return total
}

func (c *screen) calendarPeriods(p *calendarPicker, data *calendarUsage, phone bool) {
	w := c.word
	view, month := p.view.Get(), p.month.Peek()
	page := view.pageStart(month)
	key, name := "2006-01", w("1月", "Jan")
	if view == calendarYears {
		key, name = "2006", w("2006年", "2006")
	}
	height := 66
	if phone {
		height = 54
	}
	var peak int64
	for i := range 12 {
		peak = max(peak, data.tokens[view.shift(page, i).Format(key)])
	}

	// The preview belongs only to this page. Moving off a cell restores the
	// last clicked range. The footer inputs and Apply always use the draft.
	preview := ui.NewSignal(time.Time{})
	draft := ui.NewMemo(func() calendarRange { return calendarRange{parseDay(p.start.Get()), parseDay(p.end.Get())} })
	shown := ui.NewMemo(func() calendarRange {
		if first, next := p.anchor.Get().date, preview.Get(); !first.IsZero() && !next.IsZero() {
			return view.interval(first, next, p.today)
		}
		return draft.Get()
	})
	cellHint := calendarCellHints(p.keyboard)
	cells := make(map[time.Time]ui.Element, 12)
	p.cells = cells
	cell := func(date time.Time, col int) {
		id := date.Format(key)
		amount, detail := data.value(id)
		label := id + "  ·  " + detail
		future := date.After(p.today)
		if future {
			amount, label = "—", id
		}
		_, last := view.span(date, p.today)
		selection := func(r calendarRange) daySelection {
			if future || date.Before(r.start) || last.After(r.end) || r.start.IsZero() {
				return daySelection{}
			}
			return daySelection{inRange: true, first: date == r.start, last: last == r.end}
		}
		state := ui.NewMemo(func() daySelection { return selection(shown.Get()) })
		b := ui.ButtonBase().Label(label).Disabled(future).Checked(func() bool { return selection(draft.Get()).inRange }).
			TabStop(id == month.Format(key)).
			Style(flex, s.Height(height), s.Padding(0, 14, 8), s.Radius(11), s.FocusVisible(s.BorderWidth(2), s.BorderColor(green)))
		inkColor := func() s.Color {
			if future {
				return s.Hex("#a1afbd")
			}
			if state.Get().endpoint() {
				return paper
			}
			if state.Get().inRange {
				return green
			}
			return ink
		}
		valueColor := func() s.Color {
			if future || state.Get().endpoint() {
				return inkColor()
			}
			if data.tokens[id] == 0 {
				return faded
			}
			return green
		}
		if phone {
			b.Style(s.Direction(s.Vertical), s.Padding(0, 4, 6), s.Gap(1))
		}
		b.Children(func() {
			ui.Text(date.Format(name)).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(inkColor), s.SingleLine(true))
			if !phone {
				spacer()
			}
			ui.Text(amount).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(valueColor), s.SingleLine(true))
		})
		ui.Watch(state.Get, func(_, _ daySelection) { b.Repaint() })
		b.Draw(func(paint *ui.Painter, r ui.Rect) {
			paintPeriod(paint, r, state.Peek(), col, data.tokens[id], peak, phone)
		})
		if future {
			return
		}
		cells[date] = b
		p.focusCell(b, date)
		cellHint(b, label)
		inspect := func(on bool) {
			if on && !p.anchor.Peek().date.IsZero() {
				preview.Set(date)
			} else if preview.Peek() == date {
				preview.Set(time.Time{})
			}
		}
		b.OnHover(inspect).OnFocus(func(on bool) { inspect(on && b.FocusVisible()) })
		b.OnClick(func() { preview.Set(time.Time{}); p.pick(date) }).OnKey(func(e ui.KeyEvent) bool {
			next, ok := view.movePeriod(date, p.today, e.Key)
			if !ok {
				return false
			}
			if target, visible := cells[next]; visible {
				target.Focus(ui.FocusOptions{FocusVisible: true})
			} else {
				p.show(view, next, true)
			}
			return true
		})
	}
	ui.Column().Style(s.Gap(8), s.Padding(14, 0, 0), s.NoShrink(true)).Children(func() {
		for row := range 4 {
			ui.Row().Style(s.Height(height), s.NoShrink(true)).Children(func() {
				for col := range 3 {
					cell(view.shift(page, row*3+col), col)
				}
			})
		}
	})
	ui.Row().Style(s.Height(49), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Text(func() string {
			n := view.count(shown.Get(), p.today)
			if n == 0 {
				if view == calendarYears {
					return w("选择起止年份", "Choose years")
				}
				return w("选择起止月份", "Choose months")
			}
			if a := p.anchor.Get(); !a.date.IsZero() && shown.Get() == draft.Get() {
				if a.editStart {
					return w("选择新的起点", "Pick a new start")
				}
				if n > 1 {
					return w("选择新的终点", "Pick a new end")
				}
				if phone {
					return w("可继续选终点", "Pick end or apply")
				}
				if view == calendarYears {
					return w("已选 1 年，可继续选终点", "One year selected · Pick end or apply")
				}
				return w("已选 1 个月，可继续选终点", "One month selected · Pick end or apply")
			}
			prefix := w("已选", "Selected")
			if shown.Get() != draft.Get() {
				prefix = w("预览", "Preview")
			}
			unit := w("个月", "months")
			if view == calendarYears {
				unit = w("年", "years")
			}
			if n == 1 {
				unit = strings.TrimSuffix(unit, "s")
			}
			return fmt.Sprintf("%s %d %s", prefix, n, unit)
		}).Style(small, flex, s.TextColor(green), s.FontWeight(s.Medium))
		ui.Dynamic(func() {
			r := shown.Get()
			if view.count(r, p.today) == 0 {
				if view == calendarYears {
					ui.Text(w("每年用量 · tokens", "Yearly tokens")).Style(small)
					return
				}
				short, full := data.value(page.Format("2006"))
				hintFor(ui.Text(w("全年 ", "Year ")+short+" tokens").Style(small).Focusable(), full)
				return
			}
			if data.status != "" {
				ui.Text(data.status).Style(small)
				return
			}
			n := data.rangeTotal(r)
			hintFor(ui.Text(w("合计 ", "Total ")+compact(n)+" tokens").Style(small, s.TextColor(ink), s.FontWeight(s.Semibold)).Focusable(), grouped(n)+" tokens")
		})
	})
}

func paintPeriod(p *ui.Painter, r ui.Rect, sel daySelection, col int, n, peak int64, phone bool) {
	base, outline := paper, edge
	track, bar := edge, mint
	if sel.inRange {
		base, outline = highlight, s.Hex("#bae9d6")
		// Inset the connecting band so the ends of each row stay rounded.
		band := r
		band.Y += 7
		band.H -= 14
		if col == 0 || sel.first {
			band.X += r.W / 2
			band.W -= r.W / 2
		}
		if col == 2 || sel.last {
			band.W -= r.W / 2
		}
		if band.W > 0 {
			p.Fill(band, rangeBase, 0)
		}
	}
	if p.Disabled() {
		base, outline = wash, hair
	} else if sel.endpoint() {
		base, outline = s.Hex("#00865f"), s.Hex("#00865f")
		track, bar = s.RGBA(255, 255, 255, .29), paper
		if p.Hovered() {
			base = green
		}
		if p.Pressed() {
			base = s.Hex("#003e30")
		}
	} else if p.Hovered() || p.Pressed() {
		base, outline = s.Hex("#f0fcf6"), mint
		if p.Pressed() {
			base = rangePeak
		}
	}
	r.X += 3
	r.W -= 6
	p.Fill(r, outline, 10)
	r.X++
	r.Y++
	r.W -= 2
	r.H -= 2
	p.Fill(r, base, 9)
	if p.Disabled() || peak == 0 {
		return
	}
	inset := float32(11)
	if phone {
		inset = 8
	}
	r.X += inset
	r.W -= 2 * inset
	r.Y += r.H - 14
	r.H = 4
	if phone {
		r.Y += 6
		r.H = 3
	}
	p.Fill(r, track, 2)
	if n > 0 {
		r.W = max(2, r.W*float32(n)/float32(peak))
		p.Fill(r, bar, 2)
	}
}
