package engine

import (
	_ "embed"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

//go:embed prices-v1.json
var priceTable []byte

func DefaultPrices() (*Pricing, error) { return Prices(priceTable) }

type rates struct {
	Input  float64
	Cached float64  `json:"cached_input"`
	Write  *float64 `json:"cache_write_input"`
	Output float64
}
type schedule struct {
	At    int64
	Rates map[string]rates
}

func (s *schedule) UnmarshalJSON(p []byte) error {
	var a [2]json.RawMessage
	if err := json.Unmarshal(p, &a); err != nil {
		return err
	}
	s.At = math.MinInt64
	if string(a[0]) != "null" {
		var t time.Time
		if err := json.Unmarshal(a[0], &t); err != nil {
			return err
		}
		s.At = t.UnixMicro()
	}
	return json.Unmarshal(a[1], &s.Rates)
}

type Pricing struct {
	Schedules       []schedule
	Aliases         map[string]string
	Fast, Ultrafast map[string]float64
	Batch           map[string]float64 `json:"batch_only"`
	Flex            map[string]float64 `json:"batch_flex"`
	Promo           struct {
		Until      time.Time
		Multiplier float64
		Models     []string
	} `json:"ultrafast_promotion"`
	Families []struct {
		Short, Long map[string]rates
		Threshold   int64
		Schedules   []schedule
	}
}

func Prices(b []byte) (*Pricing, error) {
	var p Pricing
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	if len(p.Schedules) == 0 {
		return nil, errors.New("missing price table")
	}
	return &p, nil
}
func money(x float64) float64 {
	if x == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', 6, 64), 64)
	return v
}
func pick(r []schedule, t int64) schedule {
	for i := len(r) - 1; i >= 0; i-- {
		if t >= r[i].At || t == 0 {
			return r[i]
		}
	}
	return r[0]
}

// Accumulate input, cache reads, cache writes and output separately.
// This preserves the legacy six-decimal result around halfway cases.
type costParts [4]float64

func (p *costParts) add(b costParts) {
	for i, x := range b {
		p[i] += x
	}
}
func (p costParts) total() float64 {
	var sum, correction float64
	for _, v := range p {
		next := sum + v
		if math.Abs(sum) >= math.Abs(v) {
			correction += (sum - next) + v
		} else {
			correction += (v - next) + sum
		}
		sum = next
	}
	return sum + correction
}

// Rates for a run of events can be reused until a pricing boundary.
// Compare all family thresholds conservatively, including model aliases.
func (p *Pricing) sameBand(a, b *Event) bool {
	if a.Model != b.Model || a.Tier != b.Tier {
		return false
	}
	if a.Time != b.Time {
		until := p.Promo.Until.UnixMicro()
		if (a.Time < until) != (b.Time < until) || pick(p.Schedules, a.Time).At != pick(p.Schedules, b.Time).At {
			return false
		}
	}
	if a.Last.Input != b.Last.Input {
		for i := range p.Families {
			n := p.Families[i].Threshold
			if (a.Last.Input > n) != (b.Last.Input > n) {
				return false
			}
		}
	}
	return true
}

func (p *Pricing) band(model, tier string, t int64, u Usage) RateBand {
	band := RateBand{Model: model, Tier: tier}
	name := strings.ToLower(strings.TrimSpace(model))
	name = name[strings.LastIndex(name, "/")+1:]
	if key := p.Aliases[name]; key != "" {
		name = key
	}
	s := pick(p.Schedules, t)
	price, ok := s.Rates[name]
	for !ok {
		i := strings.LastIndexByte(name, '-')
		if i < 0 {
			return band
		}
		name = name[:i]
		price, ok = s.Rates[name]
	}
	for _, family := range p.Families {
		if _, found := family.Short[name]; !found || u.Input <= family.Threshold {
			continue
		}
		long := family.Long
		if len(family.Schedules) > 0 {
			long = pick(family.Schedules, s.At).Rates
		}
		if r, found := long[name]; found {
			price = r
			band.Long = true
		}
		break
	}
	factor := 1.0
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "fast", "priority":
		factor, ok = p.Fast[name]
	case "ultrafast":
		factor, ok = p.Ultrafast[name]
		if ok && t < p.Promo.Until.UnixMicro() && slices.Contains(p.Promo.Models, name) {
			factor = p.Promo.Multiplier
		}
	case "batch", "flex":
		if v, found := p.Batch[name]; found {
			if strings.EqualFold(tier, "flex") {
				return band
			}
			factor = v
		} else if v, found := p.Flex[name]; found {
			factor = v
		}
	}
	band.Known = ok
	band.Rates = [4]float64{price.Input * factor, price.Cached * factor, price.Input * factor, price.Output * factor}
	if price.Write != nil {
		band.Write = true
		band.Rates[2] = *price.Write * factor
	}
	return band
}

func (p *Pricing) quote(model, tier string, t int64, u Usage) (costParts, bool) {
	band := p.band(model, tier, t, u)
	cached := min(u.Input, u.Cached)
	other := u.Input - cached
	var write float64
	if band.Write {
		n := min(other, u.Write)
		other -= n
		write = float64(n) * band.Rates[2] / 1e6
	}
	// Reasoning is already part of output.
	return costParts{float64(other) * band.Rates[0] / 1e6, float64(cached) * band.Rates[1] / 1e6, write, float64(u.Output) * band.Rates[3] / 1e6}, band.Known
}
