package frontend

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestDisplayBuckets(t *testing.T) {
	daily := buckets([]Day{{Date: "2026-12-31", Cost: 1}, {Date: "2027-01-02", Cost: 2}}, Period{Start: "2026-12-30", End: "2027-01-03"})
	if len(daily) != 5 || daily[0].Cost != 0 || daily[1].Cost != 1 || daily[2].Date != "2027-01-01" || daily[2].Cost != 0 || daily[3].Cost != 2 || daily[4].Cost != 0 {
		t.Fatalf("empty days lost: %v", daily)
	}
	hourly := buckets([]Day{{Date: "2026-12-12T01:00:00+08:00", Cost: 5}}, Period{Start: "2026-12-12", End: "2026-12-12"})
	if len(hourly) != 24 || hourly[1].Date != "01:00" || hourly[1].Cost != 5 || hourly[23].Cost != 0 {
		t.Fatalf("wrong local hour: %v", hourly)
	}
	for _, n := range []int64{0, 1, 7, 1200, 5_319_500, 2_147_483_650} {
		if top := upper(n); top <= 0 || top < float64(n) {
			t.Errorf("y axis %v for %d", top, n)
		}
	}
}
func TestToolbarRangeLabel(t *testing.T) {
	today := parseDay("2026-12-29")
	c := &screen{lang: ui.NewSignal("zh")}
	for _, tc := range []struct{ start, end, zh, en string }{
		{"2026-01-01", "2026-12-29", "2026年", "2026"},
		{"2026-12-01", "2026-12-29", "2026年12月", "December 2026"},
		{"2026-10-01", "2026-12-29", "2026年10月至12月", "October – December 2026"},
		{"2005-01-01", "2026-12-29", "2005年至2026年", "2005 – 2026"},
		{"2025-01-01", "2025-12-31", "2025年", "2025"},
		{"2025-12-01", "2026-01-31", "2025年12月至2026年1月", "December 2025 – January 2026"},
		{"2024-02-01", "2024-02-29", "2024年2月", "February 2024"},
		{"2024-02-01", "2024-02-28", "2024年2月1日至28日", "Feb 1–28, 2024"},
		{"2026-01-01", "2026-12-28", "2026年1月1日至12月28日", "Jan 1 – Dec 28, 2026"},
		{"2026-11-01", "2026-11-08", "2026年11月1日至8日", "Nov 1–8, 2026"},
		{"2026-11-08", "2026-11-08", "2026年11月8日", "Nov 8, 2026"},
		{"2026-10-29", "2026-11-08", "2026年10月29日至11月8日", "Oct 29 – Nov 8, 2026"},
		{"2025-11-01", "2026-11-08", "2025年11月1日至2026年11月8日", "Nov 1, 2025 – Nov 8, 2026"},
	} {
		p := Period{Key: "custom", Start: tc.start, End: tc.end}
		for lang, want := range map[string]string{"zh": tc.zh, "en": tc.en} {
			c.lang.Set(lang)
			if got := c.rangeLabel(p, today); got != want {
				t.Errorf("%s %+v: got %q, want %q", lang, p, got, want)
			}
		}
	}
}

func TestCalendarPresets(t *testing.T) {
	for _, tc := range []struct{ date, key, start, end string }{
		{"2024/02/07", "month", "2024/02/01", "2024/02/07"},
		{"2024-03-01", "30d", "2024/02/01", "2024/03/01"},
		{"2026-01-01", "week", "2025/12/29", "2026/01/01"},
		{"2026-01-04", "week", "2025/12/29", "2026/01/04"},
		{"2026-03-09", "7d", "2026/03/03", "2026/03/09"},
		{"2026-03-09", "all", "", ""},
	} {
		a, b := preset(parseDay(tc.date), tc.key)
		if dayText(a) != tc.start || dayText(b) != tc.end {
			t.Errorf("preset %q: %s %s", tc.key, dayText(a), dayText(b))
		}
		if x, y := orderedDays(b, a); x != a || y != b {
			t.Error("reversed range")
		}
	}
	if !parseDay("2026/02/29").IsZero() {
		t.Fatal("invalid day accepted")
	}
}
func TestFilterChips(t *testing.T) {
	a, b := "a, b", "模型 / 2"
	s := toggleChoice(a, true, b)
	if !slices.Equal(choices(s), []string{a, b}) {
		t.Fatal(s)
	}
	s = toggleChoice(s, true, a)
	if !slices.Equal(choices(s), []string{b}) || toggleChoice(s, true, b) != "" || toggleChoice(s, false, a) != a {
		t.Fatal(s)
	}
}
func TestChargeRowsAndSpeed(t *testing.T) {
	c := &screen{lang: ui.NewSignal("zh")}
	u := Usage{Input: 500, Cached: 150, Write: 10, Output: 60, Reason: 25, Total: 560}
	d := &Inspection{Session: Session{Usage: u}, PricedWrites: 10, ReasonCost: 1.25, Costs: [4]float64{1, 2, 3, 4}}
	rows := c.charges(d)
	var n int64
	var amount float64
	for _, r := range rows {
		if !r.nested {
			n += r.tokens
			amount += r.amount
		}
	}
	if n != 560 || amount != 10 || rows[0].tokens != 340 || !rows[4].nested || rows[4].tokens != 25 || rows[4].amount != 1.25 {
		t.Fatalf("double-counted usage: %+v", rows)
	}
	e := Event{Generation: 1500, Duration: 3000, Last: u}
	var v Speed
	v.AddEvent(&e)
	if speedText(v) != "40" || v.First != 1 {
		t.Fatal(v)
	}
	e.Generation = 0
	v.AddEvent(&e)
	if speedText(v) != "26.7" || v.Count != 2 || v.First != 1 {
		t.Fatal(v)
	}
	e.Duration = 100
	v.AddEvent(&e)
	if v.Count != 2 {
		t.Fatal("spurious speed")
	}
}

func TestCalendarKeys(t *testing.T) {
	for key, want := range map[ui.Key]string{
		ui.KeyPageUp: "2023/12/01", ui.KeyPageDown: "2024/02/01", ui.KeyHome: "2024/01/29", ui.KeyEnd: "2024/02/04", ui.KeyRight: "2024/02/01",
	} {
		d, ok := moveDay(parseDay("2024/01/31"), key)
		if !ok || dayText(d) != want {
			t.Errorf("%v: %s", key, dayText(d))
		}
	}
}
