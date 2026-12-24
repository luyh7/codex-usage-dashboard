package frontend

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestCalendarTotals(t *testing.T) {
	data := calendarTotals([]Day{
		{Date: "2023-12-31", Usage: Usage{Total: 31}},
		{Date: "2024-01-01", Usage: Usage{Total: 5}},
		{Date: "2024-02-01", Usage: Usage{Total: 1100}},
		{Date: "2024-02-29", Usage: Usage{Total: 200}},
		{Date: "2024-04-10", Usage: Usage{Total: 9}},
		{Date: "2024-04-11", Usage: Usage{Total: 100}},
		{Date: "2024-02-30", Usage: Usage{Total: 100}},
	}, parseDay("2024-04-10"))
	if data.earliest != parseDay("2023-12-31") {
		t.Fatal(data.earliest)
	}
	for key, want := range map[string]int64{
		"2023": 31, "2024": 1314, "2024-02": 1300, "2024-02-29": 200, "2024-03": 0, "2024-04": 9,
	} {
		if got := data.tokens[key]; got != want {
			t.Errorf("%s got %d, want %d", key, got, want)
		}
	}
	if total := data.rangeTotal(calendarRange{parseDay("2023-12-31"), parseDay("2024-02-29")}); total != 1336 {
		t.Fatal("range should include both ends and count each day once", total)
	}
	if short, full := data.value("2024-02"); short != "1.3K" || full != "1,300 tokens" {
		t.Fatal(short, full)
	}
	if short, full := data.value("2024-03"); short != "0" || full != "0 tokens" {
		t.Fatal(short, full)
	}
}

func TestCalendarPeriodPicker(t *testing.T) {
	today := parseDay("2025-04-07")
	data := calendarTotals([]Day{{Date: "2024-02-29", Usage: Usage{Total: 12345}}}, today)
	for _, width := range []int{320, 1200} {
		var c *screen
		var p *calendarPicker
		tt := ui.NewTester(func() {
			c = &screen{host: ui.Current(), lang: ui.NewSignal("en"), dates: ui.NewSignal(true), period: ui.NewSignal("today"),
				rangeInfo: ui.NewSignal(Period{Key: "today", Start: "2025-04-07", End: "2025-04-07"})}
			p = c.newCalendarPicker()
			p.today = today
			p.usage.Set(data)
			c.dateDraft = p
			ui.DynamicOn(c.host.Size().Get, func(size ui.Size) {
				ui.Row().Children(func() {
					ui.Box().Style(flex)
					c.calendarBox(ui.Button("Open"), size.Width <= 760)
				})
			})
		}, float32(width), 760)
		defer tt.Close()
		tt.SetReduceMotion(true)
		click := func(label string) {
			t.Helper()
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
		}
		check := func(view calendarView, a, b string, pending bool) {
			t.Helper()
			if p.view.Peek() != view || p.draft.Peek() != "custom" || p.start.Peek() != a || p.end.Peek() != b || p.anchor.Peek().date.IsZero() == pending {
				t.Fatalf("%dpx: view %d draft %s %s – %s anchor %v", width, p.view.Peek(), p.draft.Peek(), p.start.Peek(), p.end.Peek(), p.anchor.Peek())
			}
		}
		disabled := func(label string) {
			t.Helper()
			if info, ok := tt.AccessNamed(label); !ok || !info.Disabled {
				t.Fatalf("expected %q disabled, got %+v", label, info)
			}
		}
		click("Select month")
		disabled("2025-05")
		disabled("Next year")
		tt.Key(0, ui.KeyHome)
		tt.Key(0, ui.KeyDown)
		if !tt.Focused("Apr") {
			t.Fatal("Down should move a full row")
		}
		tt.Key(0, ui.KeyEnd)
		if !tt.Focused("Apr") {
			t.Fatal("End moved past the current month")
		}
		tt.Key(0, ui.KeyPageUp)
		if !tt.Focused("Apr") || !tt.HasText("12.35K") {
			t.Fatal(tt.Texts())
		}
		if p.view.Peek() != calendarMonths || p.draft.Peek() != "today" || p.start.Peek() != "2025/04/07" || p.end.Peek() != "2025/04/07" {
			t.Fatal("browsing changed the selection")
		}
		click("Feb")
		check(calendarMonths, "2024/02/01", "2024/02/29", true)
		if !tt.HasText("29 days") {
			t.Fatal(tt.Texts())
		}
		if err := tt.Hover("Apr"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !tt.HasText("Preview 3 months") {
			t.Fatal(tt.Texts())
		}
		check(calendarMonths, "2024/02/01", "2024/02/29", true)
		click("Apr")
		check(calendarMonths, "2024/02/01", "2024/04/30", false)
		click("Change start date")
		if !tt.Focused("Feb") {
			t.Fatal("start field should focus February on the current page")
		}
		tt.Key(0, ui.KeyRight)
		tt.Key(0, ui.KeyEnter)
		check(calendarMonths, "2024/03/01", "2024/04/30", false)
		click("Nov")
		click("Next year")
		click("Mar")
		check(calendarMonths, "2024/11/01", "2025/03/31", false)
		if !tt.HasText("Selected 5 months") {
			t.Fatal(tt.Texts())
		}
		click("Change start date")
		click("Feb")
		check(calendarMonths, "2024/02/01", "2025/03/31", false)
		click("Change end date")
		click("Apr")
		check(calendarMonths, "2024/02/01", "2025/04/07", false)
		click("Full year")
		check(calendarMonths, "2025/01/01", "2025/04/07", false)
		click("Select year")
		check(calendarYears, "2025/01/01", "2025/04/07", false)
		disabled("2026")
		disabled("Next 12 years")
		tt.Key(0, ui.KeyPageUp)
		if !tt.Focused("2013") {
			t.Fatal("Page Up should move back 12 years")
		}
		tt.Key(0, ui.KeyPageDown)
		tt.Key(0, ui.KeyEnter)
		check(calendarYears, "2025/01/01", "2025/04/07", true)
		tt.Key(0, ui.KeyLeft)
		if !tt.Focused("2024") {
			t.Fatal("expected last year to have focus")
		}
		tt.Key(0, ui.KeyEnter)
		check(calendarYears, "2024/01/01", "2025/04/07", false)
		tt.Resize(float32(1520-width), 760)
		tt.Frame()
		if c.dateDraft != p || !tt.HasText("Selected 2 years") {
			t.Fatal("resize lost the draft range", tt.Texts())
		}
		click("Month")
		check(calendarMonths, "2024/01/01", "2025/04/07", false)
		click("Apr")
		click("Feb")
		check(calendarMonths, "2024/02/01", "2024/04/30", false)
		click("Cancel")
		if c.dates.Peek() || c.dateDraft != nil || c.period.Peek() != "today" || c.params.Has("start") || c.params.Has("end") {
			t.Fatal("Cancel should discard the draft without changing the query")
		}
	}
}
