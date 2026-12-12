package frontend

import (
	"testing"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestUsageSpeedLabels(t *testing.T) {
	total := Totals{Usage: Usage{Total: 108883209}, Speed: Speed{Count: 2, Output: 1400, Duration: 30000}}
	if got := usageHint(total); got != "46.7 tok/s" {
		t.Fatal(got)
	}
	if got := speedLabel(Speed{}); got != "—" {
		t.Fatal(got)
	}
}
