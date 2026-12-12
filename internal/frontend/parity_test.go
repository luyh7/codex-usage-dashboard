package frontend

import (
	"github.com/egoist/mygo/ui"
	. "github.com/luyh7/codex-usage-dashboard/internal/model"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCalendarRowsAndLongRanges(t *testing.T) {
	for text, want := range map[string]int{"2021-02-01": 4, "2026-12-01": 5, "2026-03-01": 6} {
		if got := monthWeeks(parseDay(text)); got != want {
			t.Errorf("%s: %d", text, got)
		}
	}
	data := []Day{{Date: "2026-01-01", Cost: 1, Usage: Usage{Total: 31}}, {Date: "2026-03-16", Cost: 3, Usage: Usage{Total: 61}}}
	chart := buckets(data, Period{Start: data[0].Date, End: data[1].Date})
	last := chart[len(chart)-1]
	if len(chart) != 25 || chart[0].End != "2026-01-03" || last.End != "2026-03-16" || last.Usage.Total != 61 || chart[0].Cost+last.Cost != 4 {
		t.Fatal(chart)
	}
}
func TestPriceAndCountPrecision(t *testing.T) {
	if dollars(.0006) != "$0.0006" || dollars(.000001) != "$0.000001" || dollars(1234.567) != "$1,234.57" || priceText(3.125) != "$3.125" || compact(1000000) != "1.00M" || compact(31200) != "31.2K" || percent(40) != "40%" {
		t.Fatal("display formatting changed")
	}
}
func TestExpansionPersistence(t *testing.T) {
	if selections(nil) != nil || selections([]byte("invalid")) != nil || selections([]byte("[]")) == nil {
		t.Fatal("first visit and explicitly collapsed should differ")
	}
	input := map[string]bool{"/project b": true, "/中文": true, "hidden": false}
	if got := selections(encodeSelections(input)); len(got) != 2 || !got["/中文"] || !got["/project b"] {
		t.Fatal(got)
	}
}
func TestLinkRetainsUserSelectionOnly(t *testing.T) {
	c := &screen{selected: "session 1", mode: ui.NewSignal("sessions"), ascending: ui.NewSignal(true), sort: ui.NewSignal("cost"), period: ui.NewSignal("custom"), settings: ui.NewSignal(false), params: url.Values{
		"timezone": {"Asia/Shanghai"}, "search": {"a+b"}, "start": {"2026-10-04"}, "end": {"2026-10-05"}, "model": {toggleChoice("甲", true, "a,b")}, "revision": {"old"}, "cursor": {"old"}, "offset": {"100"},
	}}
	q, err := url.ParseQuery(strings.TrimPrefix(c.link(), "?"))
	if err != nil || q.Get("view") != "sessions" || q.Get("session") != c.selected || q.Get("ascending") != "true" || q.Get("start") == "" || q.Get("timezone") != "Asia/Shanghai" || q.Get("search") != "a+b" || !slices.Equal(choices(q.Get("model")), []string{"甲", "a,b"}) || q.Has("revision") || q.Has("offset") || q.Has("cursor") {
		t.Fatal(q, err)
	}
	c.period.Set("today")
	if strings.Contains(c.link(), "start=") {
		t.Fatal(c.link())
	}
}
func TestLocalizedZone(t *testing.T) {
	_, zones, value := zoneOptions("zh", "Asia/Shanghai", time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC))
	if value != "上海 (UTC+08:00)" || zones[value] != "Asia/Shanghai" {
		t.Fatal(value, zones[value])
	}
}

func TestZoneWithNoLocalizedNames(t *testing.T) {
	_, zones, label := zoneOptions("en", "Africa/Asmara", time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC))
	if zones[label] != "Africa/Asmara" {
		t.Fatal(label, zones[label])
	}
}
