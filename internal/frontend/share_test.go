package frontend

import (
	"bytes"
	"image"
	"net/url"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestSharePeriodLabels(t *testing.T) {
	today := parseDay("2026-12-29")
	for _, tc := range []struct{ key, start, end, zh, en string }{
		{"today", "", "", "今天", "Today"},
		{"week", "", "", "本周", "This week"},
		{"month", "", "", "2026 年 12 月", "December 2026"},
		{"7d", "", "", "近 7 天", "Last 7 days"},
		{"30d", "", "", "近 1 个月", "Past month"},
		{"custom", "2026-12-23", "2026-12-29", "近 7 天", "Last 7 days"},
		{"custom", "2026-11-30", "2026-12-29", "近 1 个月", "Past month"},
		{"custom", "2026-10-01", "2026-12-29", "2026 年 10 月至 12 月", "October – December 2026"},
		{"custom", "2025-12-01", "2026-12-29", "2025 年 12 月至 2026 年 12 月", "December 2025 – December 2026"},
		{"custom", "2026-10-01", "2026-12-28", "2026 年 10 月 1 日至 12 月 28 日", "Oct 1 – Dec 28, 2026"},
		{"custom", "2026-10-02", "2026-12-29", "2026 年 10 月 2 日至 12 月 29 日", "Oct 2 – Dec 29, 2026"},
		{"custom", "2026-12-01", "2026-12-29", "2026 年 12 月", "December 2026"},
		{"custom", "2026-01-01", "2026-12-29", "2026 年", "2026"},
		{"custom", "2005-01-01", "2026-12-29", "2005 年至 2026 年", "2005 – 2026"},
		{"custom", "2005-01-01", "2026-12-28", "2005 年 1 月 1 日至 2026 年 12 月 28 日", "Jan 1, 2005 – Dec 28, 2026"},
		{"custom", "2026-12-28", "2026-12-29", "本周", "This week"},
		{"custom", "2026-12-21", "2026-12-27", "2026 年 12 月 21 日至 27 日", "Dec 21–27, 2026"},
		{"custom", "2025-12-29", "2026-01-04", "2025 年 12 月 29 日至 2026 年 1 月 4 日", "Dec 29, 2025 – Jan 4, 2026"},
		{"custom", "2026-09-01", "2026-10-31", "2026 年 9 月至 10 月", "September – October 2026"},
		{"custom", "2026-10-01", "2026-10-31", "2026 年 10 月", "October 2026"},
		{"custom", "2025-12-01", "2026-01-31", "2025 年 12 月至 2026 年 1 月", "December 2025 – January 2026"},
		{"custom", "2025-01-01", "2026-12-31", "2025 年至 2026 年", "2025 – 2026"},
		{"custom", "2026-11-01", "2026-11-08", "2026 年 11 月 1 日至 8 日", "Nov 1–8, 2026"},
		{"custom", "2026-11-01", "2026-11-30", "2026 年 11 月", "November 2026"},
		{"custom", "2024-02-01", "2024-02-29", "2024 年 2 月", "February 2024"},
		{"custom", "2025-01-01", "2025-12-31", "2025 年", "2025"},
		{"custom", "2024-01-01", "2024-12-31", "2024 年", "2024"},
		{"custom", "2024-02-01", "2024-02-28", "2024 年 2 月 1 日至 28 日", "Feb 1–28, 2024"},
		{"custom", "2026-12-13", "2026-12-13", "2026.12.13", "2026.12.13"},
	} {
		p := model.Period{Key: tc.key, Start: tc.start, End: tc.end}
		for en, want := range map[bool]string{false: tc.zh, true: tc.en} {
			if got := (shareCard{en: en}).periodLabel(p, today); got != want {
				t.Errorf("%+v: got %q, want %q", p, got, want)
			}
		}
	}
}

func TestShareAllTimeUsesRecordedYears(t *testing.T) {
	today := parseDay("2026-12-29")
	for _, tc := range []struct{ first, last, zh, en string }{
		{"2024-11-13", "2024-12-31", "2024 年", "2024"},
		{"2023-12-31", "2025-01-01", "2023 年至 2025 年", "2023 – 2025"},
	} {
		summary := &model.Summary{Days: []model.Day{{Date: tc.first}, {Date: tc.last}}}
		for en, want := range map[bool]string{false: tc.zh, true: tc.en} {
			card := newShareCard(summary, model.Period{Key: "all"}, today, en)
			if card.period != want {
				t.Errorf("%s to %s: got %q, want %q", tc.first, tc.last, card.period, want)
			}
		}
	}
}

func TestShareRollingMonth(t *testing.T) {
	for _, tc := range []struct{ start, end, want string }{
		{"2026-07-16", "2026-08-15", "近 1 个月"},
		{"2026-07-17", "2026-08-15", "近 1 个月"},
		{"2026-03-04", "2026-03-31", "2026 年 3 月 4 日至 31 日"},
	} {
		p := model.Period{Key: "custom", Start: tc.start, End: tc.end}
		if got := (shareCard{}).periodLabel(p, parseDay(tc.end)); got != tc.want {
			t.Errorf("%+v: got %q, want %q", p, got, tc.want)
		}
	}
}

func TestShareCardTotals(t *testing.T) {
	period := model.Period{Start: "2026-12-31", End: "2027-01-01"}
	d := newShareCard(&model.Summary{Totals: model.Totals{Count: 2, Cost: .00125}}, period, parseDay("2027-01-15"), true)
	if d.period != "Dec 31, 2026 – Jan 1, 2027" {
		t.Fatal(d.period)
	}
	for known, want := range []shareStat{{"Estimated cost", "Unknown"}, {"Partial estimate", "$0.00125"}, {"Estimated cost", "$0.00125"}} {
		d.Known = known
		stats := d.stats(true)
		if stats[0] != want || stats[2].value != "—" {
			t.Fatal(stats)
		}
	}
	if got := newShareCard(&model.Summary{Totals: d.Totals}, model.Period{Key: "all"}, parseDay("2027-01-15"), false).period; got != "全部时间" {
		t.Fatal(got)
	}
}

func TestShareHiddenCostDoesNotAffectPixels(t *testing.T) {
	d := newShareCard(&model.Summary{Totals: model.Totals{Count: 2, Known: 1, Cost: 68.10, Usage: model.Usage{Total: 1_234_567, Output: 89_000}}}, model.Period{Key: "all"}, parseDay("2027-01-15"), true)
	other := *d
	other.Cost, other.Known = 1000, 2
	hidden := d.render(false)
	if hidden.Bounds().Size() != image.Pt(1200, 800) || !hidden.Opaque() {
		t.Fatalf("invalid bounds or background %v", hidden.Bounds())
	}
	if !bytes.Equal(hidden.Pix, other.render(false).Pix) {
		t.Fatal("hidden price changed the image")
	}
	if bytes.Equal(hidden.Pix, d.render(true).Pix) {
		t.Fatal("showing the price did not change the image")
	}
}

func TestShareUsesLoadedSnapshot(t *testing.T) {
	c := &screen{
		params: url.Values{"search": {"private text"}},
		lang:   ui.NewSignal("en"), draftFilter: ui.NewSignal(0),
		summary:   ui.NewSignal(&model.Summary{Totals: model.Totals{Count: 3, Known: 3, Cost: 55}}),
		rangeInfo: ui.NewSignal(model.Period{Key: "7d", Start: "2026-12-23", End: "2026-12-29"}),
		sharing:   ui.NewSignal[*shareCard](nil),
	}
	tt := ui.NewTester(func() {
		c.host = ui.Current()
		c.shareButton()
		ui.DialogFor(c.sharing, c.shareDialog)
	}, 810, 700)
	defer tt.Close()
	tt.Click("Share")
	if c.sharing.Peek() != nil {
		t.Fatal("shared stale totals while query pending")
	}
	c.token = "ready"
	c.summary.Set(&model.Summary{Totals: c.summary.Peek().Totals})
	tt.Frame()
	if err := tt.Click("Share"); err != nil {
		t.Fatal(err)
	}
	c.summary.Set(&model.Summary{})
	c.rangeInfo.Set(model.Period{Key: "all"})
	tt.Resize(320, 568)
	tt.Frame()
	if d := c.sharing.Peek(); d == nil || d.period != "Last 7 days" || d.Cost != 55 {
		t.Fatalf("snapshot changed: %+v", d)
	}
	if err := tt.Click("Show cost"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if r, ok := tt.Find("Save image"); !ok || r.X+r.W > 320 || r.Y+r.H > 568 {
		t.Fatal("save outside screen", r)
	}
	tt.Key(0, ui.KeyEscape)
	if c.sharing.Peek() != nil {
		t.Fatal("Escape did not close share dialog")
	}
}
