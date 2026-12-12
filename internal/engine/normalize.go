package engine

import (
	"cmp"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
	_ "github.com/ncruces/go-sqlite3/driver"
)

var override = regexp.MustCompile(`thread_settings:\s*ThreadSettingsOverrides\s*\{[^{}]*?\bservice_tier:\s*Some\((None|Some\("(priority|fast|ultrafast|standard|default)"\))\)`)

// Old or unavailable Codex runtime databases are optional. Never create a database in the log directory.
func tiers(home string) map[string][]tierChange {
	path := filepath.Join(home, "logs_2.sqlite")
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	// SQLite decodes the filename after parsing the authority. Preserve the
	// native path so a Windows drive or UNC share cannot become a URI host.
	dsn := "file:" + url.PathEscape(path) + "?mode=ro&_pragma=busy_timeout(75)"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil
	}
	defer db.Close()
	rows, err := db.Query("SELECT thread_id,ts,ts_nanos,feedback_log_body FROM logs WHERE target='codex_core::session::handlers' AND feedback_log_body LIKE '%thread_settings: ThreadSettingsOverrides%' AND feedback_log_body LIKE '%service_tier:%' ORDER BY ts,ts_nanos,id")
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string][]tierChange{}
	for rows.Next() {
		var id, body string
		var sec, ns int64
		if rows.Scan(&id, &sec, &ns, &body) != nil || !strings.Contains(body, "Submission sub=Submission {") {
			continue
		}
		if match := override.FindStringSubmatch(body); match != nil {
			out[id] = append(out[id], tierChange{time.Unix(sec, ns).UnixMicro(), cmp.Or(match[2], "default")})
		}
	}
	if rows.Err() != nil {
		return nil
	}
	return out
}

func merge(raw []*logFile, changes map[string][]tierChange) map[string]*logFile {
	slices.SortFunc(raw, func(a, b *logFile) int { return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.Path, b.Path)) })
	byID := make(map[string]*logFile, len(raw))
	for _, part := range raw {
		f := byID[part.ID]
		if f == nil {
			v := *part
			v.Events = slices.Clip(part.Events)
			v.Tasks = slices.Clone(part.Tasks)
			v.Tiers = slices.Clone(part.Tiers)
			byID[part.ID] = &v
			continue
		}
		f.Path = part.Path
		f.CLI = cmp.Or(part.CLI, f.CLI)
		f.ParseErrors += part.ParseErrors
		f.End = max(f.End, part.End)
		f.Updated = max(f.Updated, part.Updated)
		f.Model = cmp.Or(part.Model, f.Model)
		f.Tier = cmp.Or(part.Tier, f.Tier)
		f.Answer = cmp.Or(part.Answer, f.Answer)
		if f.Prompt == "" && part.Prompt != "" {
			f.Prompt = part.Prompt
			f.Title = part.Title
		}
		if part.Source == "active" {
			f.Source = "active"
		}
		f.Events = append(f.Events, part.Events...)
		f.Tasks = append(f.Tasks, part.Tasks...)
		f.Tiers = append(f.Tiers, part.Tiers...)
		seen := map[Event]bool{}
		f.Events = slices.DeleteFunc(f.Events, func(v Event) bool { dup := seen[v]; seen[v] = true; return dup })
		f.Tasks = slices.Compact(f.Tasks)
	}
	for _, f := range byID {
		order := func(a, b Event) int { return cmp.Compare(a.Time, b.Time) }
		if !slices.IsSortedFunc(f.Events, order) {
			f.Events = slices.Clone(f.Events)
			slices.SortStableFunc(f.Events, order)
		} else if len(changes[f.ID]) > 0 {
			f.Events = slices.Clone(f.Events)
		}
		if len(changes[f.ID]) > 0 {
			f.Tiers = append(f.Tiers, changes[f.ID]...)
			slices.SortStableFunc(f.Tiers, func(a, b tierChange) int { return cmp.Compare(a.At, b.At) })
			for i, e := range f.Events {
				if v := tierAt(f, e.Time); v != "" {
					f.Events[i].Tier = v
				}
			}
		}
	}
	return byID
}
func tierAt(f *logFile, t int64) string {
	for i := len(f.Tiers) - 1; i >= 0; i-- {
		if f.Tiers[i].At <= t {
			return f.Tiers[i].Tier
		}
	}
	return ""
}

// Match the longest inherited prefix against any contiguous parent subsequence.
func prefix(child, parent []Event) int {
	if len(child) == 0 {
		return 0
	}
	equal := func(a, b Event) bool { return a.Total == b.Total && a.Last == b.Last }
	fail := make([]int, len(child))
	advance := func(k int, e Event) int {
		for k > 0 && !equal(child[k], e) {
			k = fail[k-1]
		}
		if equal(child[k], e) {
			k++
		}
		return k
	}
	for i := 1; i < len(child); i++ {
		fail[i] = advance(fail[i-1], child[i])
	}
	best, k := 0, 0
	for _, e := range parent {
		k = advance(k, e)
		best = max(best, k)
		if k == len(child) {
			break
		}
	}
	return best
}
func delta(total, prev Usage) (Usage, bool) {
	reset := total.Total < prev.Total || total.Total == 0 && prev.Total == 0 && (total.Input < prev.Input || total.Output < prev.Output || total.Cached < prev.Cached || total.Write < prev.Write)
	if reset {
		return total, true
	}
	return total.Sub(prev), false
}
func requestOK(u Usage) bool {
	return u.Valid() && u.Total == u.Input+u.Output && u.Cached <= u.Input && u.Write <= u.Input && u.Reason <= u.Output
}
func (p *Pricing) normalize(f *logFile, byID map[string]*logFile) (*Detail, error) {
	d := f.Detail
	d.Resolved = true
	d.Events = slices.Clone(f.Events)
	var prev Usage
	if len(d.Events) > 0 {
		d.BranchUsage = d.Events[len(d.Events)-1].Total
	}
	child := d.Agent || d.Fork != ""
	inheritedTier := ""
	if child {
		parent := byID[cmp.Or(d.Fork, d.Parent)]
		var before Usage
		if parent != nil {
			fork := instant(d.Created)
			n := len(parent.Events)
			for n > 0 && parent.Events[n-1].Time > fork && fork != 0 {
				n--
			}
			if n > 0 {
				before = parent.Events[n-1].Total
			}
			inheritedTier = tierAt(parent, fork)
			if d.Agent {
				d.Root = parent.Root
			}
			d.Skipped = prefix(d.Events, parent.Events[:n])
		}
		if d.Skipped > 0 {
			prev = d.Events[d.Skipped-1].Total
			d.Events = d.Events[d.Skipped:]
		} else if d.Fork != "" && len(d.Events) > 0 {
			first := d.Events[0]
			diff, _ := delta(first.Total, before)
			if parent == nil {
				d.Resolved = false
			} else if before != (Usage{}) && first.Total != first.Last {
				if diff == first.Last {
					prev = before
				} else {
					d.Resolved = false
				}
			}
		}
		d.Inherited = prev
		if !d.Resolved {
			d.Events = nil
			return &d, nil
		}
	}
	for i, e := range d.Events {
		v, reset := delta(e.Total, prev)
		if !child && (i == 0 || reset) && e.Last != (Usage{}) && e.Total.Sub(e.Last).Add(e.Last) == e.Total && (i == 0 || requestOK(e.Last)) {
			v = e.Last
		}
		prev = e.Total
		d.Usage = d.Usage.Add(v)
		if !d.Usage.Valid() {
			return nil, errors.New("token overflow")
		}
		e.Last = v
		e.Total = d.Usage
		e.Tier = cmp.Or(e.Tier, inheritedTier)
		e.Model = cmp.Or(e.Model, d.Model)
		d.Events[i] = e
		d.Last = v
	}
	if !child {
		d.BranchUsage = d.Usage
	}
	d.Count = len(d.Events)
	d.Completed = len(d.Tasks)
	if d.Turns == 0 {
		d.Turns = cmp.Or(d.Completed, d.Count)
	}
	for _, task := range d.Tasks {
		d.Duration += task.Duration
	}
	p.price(&d)
	return &d, nil
}
func (p *Pricing) price(d *Detail) {
	d.Speed = Speed{}
	var cost costParts
	known := true
	for i := range d.Events {
		e := &d.Events[i]
		if e.Time == 0 {
			e.Time = instant(e.Timestamp)
		}
		e.Model = cmp.Or(e.Model, d.Model)
		d.Models = add(d.Models, e.Model)
		if e.Last == (Usage{}) {
			continue
		}
		d.Speed.AddEvent(e)
		d.Activity = e.Timestamp
		d.Model = e.Model
		d.Tier = cmp.Or(e.Tier, d.Tier)
		v, ok := p.quote(e.Model, e.Tier, e.Time, e.Last)
		e.Components = v
		e.Price = v.total()
		e.Unknown = !ok
		cost.add(v)
		known = known && ok
	}
	if len(d.Events) == 0 {
		cost, known = p.quote(d.Model, d.Tier, instant(d.End), d.Usage)
	}
	d.Hit = d.Usage.Hit()
	d.Known = known
	d.Cost = nil
	if known {
		value := money(cost.total())
		d.Cost = &value
	}
}
