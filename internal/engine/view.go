package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

var ErrStale = errors.New("snapshot stale")
var ErrLoading = errors.New("index loading")

type filter struct {
	period                       Period
	zone                         *time.Location
	start, end                   int64
	models, env                  []string
	search, source, agents, sort string
	asc                          bool
}

func values(s string) []string {
	if s == "" {
		return nil
	}
	var v []string
	if strings.HasPrefix(s, "[") && json.Unmarshal([]byte(s), &v) == nil {
		return v
	}
	return []string{s}
}
func filterAt(q url.Values, loc *time.Location, now time.Time) (filter, error) {
	var err error
	f := filter{models: values(q.Get("model")), env: values(q.Get("environment")), search: strings.ToLower(strings.TrimSpace(q.Get("search"))), source: q.Get("source"), agents: q.Get("agents"), sort: q.Get("sort"), asc: q.Get("ascending") == "true"}
	f.zone = loc
	t := now.In(loc)
	end := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	start := end
	f.period.Key = cmp.Or(q.Get("period"), "today")
	switch f.period.Key {
	case "all":
		return f, nil
	case "today":
	case "week":
		start = end.AddDate(0, 0, -(int(end.Weekday())+6)%7)
	case "month":
		start = end.AddDate(0, 0, 1-end.Day())
	case "7d":
		start = end.AddDate(0, 0, -6)
	case "30d":
		start = end.AddDate(0, 0, -29)
	case "custom":
		start, err = time.ParseInLocation(time.DateOnly, q.Get("start"), loc)
		if err != nil {
			return f, err
		}
		end, err = time.ParseInLocation(time.DateOnly, cmp.Or(q.Get("end"), q.Get("start")), loc)
		if err != nil {
			return f, err
		}
		if start.After(end) {
			start, end = end, start
		}
	default:
		return f, errors.New("invalid period")
	}
	f.period.Start = start.Format(time.DateOnly)
	f.period.End = end.Format(time.DateOnly)
	f.start = start.UnixMicro()
	f.end = min(now.UnixMicro()+1, end.AddDate(0, 0, 1).UnixMicro())
	return f, nil
}
func (f *filter) inPeriod(e *Event) bool {
	return f.end == 0 || e.Time >= f.start && e.Time < f.end
}
func (f *filter) matchesModel(name string) bool {
	return len(f.models) == 0 || slices.Contains(f.models, cmp.Or(name, "unknown"))
}
func (f *filter) match(e *Event) bool {
	return f.inPeriod(e) && f.matchesModel(e.Model)
}

type picked struct {
	session *Session
	entry   *entry
	at      int64
}
type group struct {
	row   Group
	at    int64
	title string
}
type project struct {
	Project
	members []int
	once    sync.Once
	groups  []*group
	at      int64
}
type view struct {
	price        *Pricing
	rev          string
	pub          *publication
	f            filter
	sessions     []picked
	idOnce       sync.Once
	byID         map[string]int
	projects     []*project
	byProject    map[string]*project
	summary      Summary
	modelOptions []ModelTotal
	days         []Day
}
type viewCache struct {
	mu    sync.Mutex
	items []*view
}

// Never hold the cache lock during projection, grouping, or sorting.
// Only the rows affected by date/model filtering need a private summary.
func (a *Engine) query(ctx context.Context, q url.Values) (*view, error) {
	pub := a.current.Load()
	if pub == nil {
		return nil, ErrLoading
	}
	rev := cmp.Or(q.Get("snapshot_token"), q.Get("revision"))
	if other := q.Get("revision"); other != "" && other != rev {
		return nil, ErrStale
	}
	loc := a.zone.Load()
	name := cmp.Or(q.Get("timezone"), a.prefs.Load().Zone)
	if loc == nil || loc.String() != name {
		var err error
		loc, err = time.LoadLocation(name)
		if err != nil {
			return nil, err
		}
		a.zone.Store(loc)
	}
	f, err := filterAt(q, loc, time.Now())
	if err != nil {
		return nil, err
	}
	identity := func(p *publication) string {
		return digest(strings.Join([]string{p.revision, f.period.Key, f.period.Start, f.period.End, f.zone.String(), f.search, f.source, f.sort, f.agents, q.Get("model"), q.Get("environment"), q.Get("ascending")}, "\x00"))
	}
	if rev == "" {
		rev = identity(pub)
	}
	// Model choices depend only on the snapshot and the local date interval.
	// Share these immutable rows between searches, sort orders and selections.
	var options []ModelTotal
	if f.end == 0 {
		options = pub.models
	}
	cache := &a.cache
	cache.mu.Lock()
	for _, v := range cache.items {
		if options == nil && v.pub == pub && v.f.period == f.period && v.f.zone.String() == f.zone.String() {
			options = v.modelOptions
		}
		if v.rev == rev {
			cache.mu.Unlock()
			if (q.Has("period") || q.Has("model") || q.Has("search") || q.Has("environment")) && v.rev != identity(v.pub) {
				return nil, ErrStale
			}
			return v, nil
		}
	}
	cache.mu.Unlock()
	if q.Get("snapshot_token") != "" || q.Get("revision") != "" {
		return nil, ErrStale
	}
	v := &view{price: a.price, pub: pub, rev: rev, f: f, modelOptions: options, byProject: make(map[string]*project)}
	if err := v.build(ctx); err != nil {
		return nil, err
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if a.current.Load() != pub {
		return nil, ErrStale
	}
	for _, existing := range cache.items {
		if existing.rev == rev {
			return existing, nil
		}
	}
	cache.items = append(cache.items, v)
	// Bound the number of retained heavy selections as well as tiny ones.
	rows := 0
	for i := len(cache.items) - 1; i >= 0; i-- {
		rows += len(cache.items[i].sessions)
		if len(cache.items)-i > 8 || rows > 80000 && i < len(cache.items)-1 {
			clear(cache.items[:i+1])
			cache.items = cache.items[i+1:]
			break
		}
	}
	return v, nil
}
func (f filter) compare(nameA, nameB string, tA, tB int64, nA, nB int64, cA, cB float64) int {
	var order int
	switch f.sort {
	case "title":
		order = cmp.Compare(nameA, nameB)
	case "updated":
		order = cmp.Compare(tA, tB)
	case "cost":
		order = cmp.Compare(cA, cB)
	default:
		order = cmp.Compare(nA, nB)
	}
	if !f.asc {
		return -order
	}
	return order
}
func price(s *Session) float64 {
	if s.Cost != nil {
		return *s.Cost
	}
	return 0
}
func (v *view) build(ctx context.Context) error {
	f := v.f
	type bucket struct {
		ModelTotal
		seen int
	}
	models := map[string]*bucket{}
	type timeBucket struct {
		Day
		seen int
	}
	// Format each distinct local date/hour once. Retain the display time zone,
	// including DST, even when events arrive interleaved across sessions.
	type interval struct {
		y    int
		m    time.Month
		d, h int
	}
	days := map[interval]*timeBucket{}
	daily := map[interval]*timeBucket{}
	var current *timeBucket
	var dailyTotal *timeBucket
	var lastInstant int64
	unfilteredRows := f.search == "" && f.source == "" && len(f.env) == 0 && f.agents == ""
	// A filtered deep link may be the first query for this period. In that case
	// collect the choices before filtering, during the same event traversal.
	var available map[string]*bucket
	if f.end != 0 && v.modelOptions == nil && (!unfilteredRows || len(f.models) > 0) {
		available = make(map[string]*bucket)
	}
	if unfilteredRows {
		v.sessions = make([]picked, 0, len(v.pub.records))
	}
	hour := f.end != 0 && f.period.Start == f.period.End
	addModel := func(totals map[string]*bucket, i int, name string, u Usage, c float64, known bool) {
		name = cmp.Or(name, "unknown")
		m := totals[name]
		if m == nil {
			m = &bucket{ModelTotal: ModelTotal{Model: name, Complete: true}, seen: -1}
			totals[name] = m
		}
		if m.seen != i {
			m.Count++
			m.seen = i
		}
		m.Usage = m.Usage.Add(u)
		m.Cost += c
		m.Complete = m.Complete && known
	}
	for i := range v.pub.records {
		if i%128 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		r := &v.pub.records[i]
		d := r.d
		excluded := f.search != "" && !strings.Contains(r.search, f.search) || f.source != "" && f.source != d.Source || len(f.env) > 0 && !slices.Contains(f.env, d.EnvID) || f.agents == "main" && d.Agent || f.agents == "agents" && !d.Agent
		if excluded && available == nil {
			continue
		}
		s := &d.Session
		var activity int64
		if len(d.Events) == 0 {
			if f.end != 0 || len(f.models) > 0 && (len(d.Models) > 1 || !slices.Contains(f.models, cmp.Or(d.Model, "unknown"))) {
				continue
			}
			addModel(models, i, s.Model, s.Usage, price(s), s.Known)
			activity = instant(s.Activity)
		} else {
			var total Usage
			var speed Speed
			var cost costParts
			known := true
			count := 0
			var last *Event
			for j := range d.Events {
				e := &d.Events[j]
				if !f.inPeriod(e) || e.Last == (Usage{}) {
					continue
				}
				if available != nil {
					addModel(available, i, e.Model, e.Last, e.Price, !e.Unknown)
				}
				if excluded || !f.matchesModel(e.Model) {
					continue
				}
				total = total.Add(e.Last)
				speed.AddEvent(e)
				cost.add(e.Components)
				known = known && !e.Unknown
				last = e
				count++
				activity = e.Time
				addModel(models, i, e.Model, e.Last, e.Price, !e.Unknown)
				if current == nil || e.Time != lastInstant {
					lastInstant = e.Time
					t := time.UnixMicro(e.Time).In(f.zone)
					y, m, day := t.Date()
					key := interval{y: y, m: m, d: day}
					if hour {
						dailyTotal = daily[key]
						if dailyTotal == nil {
							dailyTotal = &timeBucket{Day: Day{Date: t.Format(time.DateOnly)}}
							daily[key] = dailyTotal
						}
						key.h = t.Hour()
					}
					current = days[key]
					if current == nil {
						var label string
						if hour {
							label = time.Date(y, m, day, key.h, 0, 0, 0, f.zone).Format(time.RFC3339)
						} else {
							label = t.Format(time.DateOnly)
						}
						current = &timeBucket{Day: Day{Date: label}}
						days[key] = current
					}
				}
				current.Usage = current.Usage.Add(e.Last)
				current.Cost += e.Price
				if current.seen != i+1 {
					current.Count++
					current.seen = i + 1
				}
				if hour {
					dailyTotal.Usage = dailyTotal.Usage.Add(e.Last)
					dailyTotal.Cost += e.Price
					if dailyTotal.seen != i+1 {
						dailyTotal.Count++
						dailyTotal.seen = i + 1
					}
				}
			}
			if f.end != 0 || len(f.models) > 0 {
				if count == 0 {
					continue
				}
				if count != len(d.Events) || total != s.Usage {
					clone := *s
					s = &clone
					s.Usage = total
					s.Speed = speed
					s.Last = last.Last
					s.Activity = last.Timestamp
					s.Model = last.Model
					s.Count = count
					s.Known = known
					s.Hit = total.Hit()
					s.Cost = nil
					if known {
						x := money(cost.total())
						s.Cost = &x
					}
				}
			}
		}
		v.summary.Include(s)
		if !v.summary.Usage.Valid() {
			return errors.New("aggregate token overflow")
		}
		v.sessions = append(v.sessions, picked{s, r, activity})
	}
	v.summary.Cost = money(v.summary.Cost)
	for _, m := range models {
		m.Cost = money(m.Cost)
		v.summary.Models = append(v.summary.Models, m.ModelTotal)
	}
	slices.SortFunc(v.summary.Models, func(a, b ModelTotal) int {
		return cmp.Or(cmp.Compare(b.Usage.Total, a.Usage.Total), cmp.Compare(a.Model, b.Model))
	})
	v.summary.Breakdown = v.summary.Models
	if f.end != 0 && v.modelOptions == nil {
		if available == nil {
			available = models
		}
		v.modelOptions = make([]ModelTotal, 0, len(available))
		for _, m := range available {
			row := m.ModelTotal
			row.Cost = money(row.Cost)
			v.modelOptions = append(v.modelOptions, row)
		}
		slices.SortFunc(v.modelOptions, func(a, b ModelTotal) int { return cmp.Compare(a.Model, b.Model) })
	}
	collect := func(buckets map[interval]*timeBucket) []Day {
		out := make([]Day, 0, len(buckets))
		for _, d := range buckets {
			out = append(out, d.Day)
		}
		slices.SortFunc(out, func(a, b Day) int { return cmp.Compare(a.Date, b.Date) })
		return out
	}
	v.summary.Days = collect(days)
	v.days = v.summary.Days
	if hour {
		v.days = collect(daily)
	}
	slices.SortStableFunc(v.sessions, func(a, b picked) int {
		x, y := a.session, b.session
		return f.compare(x.Title, y.Title, a.at, b.at, x.Usage.Total, y.Usage.Total, price(x), price(y))
	})
	for i, item := range v.sessions {
		s := item.session
		p := v.byProject[s.Key]
		if p == nil {
			p = &project{Project: Project{Key: s.Key, Label: cmp.Or(s.Project, s.Key)}}
			v.byProject[s.Key] = p
			v.projects = append(v.projects, p)
		}
		p.Include(s)
		p.Environments = add(p.Environments, s.Env)
		if item.at >= p.at {
			p.at = item.at
			p.Updated = s.Activity
		}
		p.members = append(p.members, i)
	}
	slices.SortStableFunc(v.projects, func(a, b *project) int {
		return f.compare(a.Label, b.Label, a.at, b.at, a.Usage.Total, b.Usage.Total, a.Cost, b.Cost)
	})
	return nil
}

// A project page needs totals but no task tree. Materialize only projects
// the user expands. All readers of the same revision share the result.
func (v *view) tasks(p *project) []*group {
	p.once.Do(func() {
		f := v.f
		type identity struct{ env, root string }
		groupIndex := make(map[identity]*group, len(p.members))
		for _, index := range p.members {
			item := v.sessions[index]
			s := item.session
			id := identity{s.EnvID, cmp.Or(s.Root, s.ID)}
			g := groupIndex[id]
			if g == nil {
				g = &group{row: Group{ID: s.EnvID + ":" + id.root}, title: s.Title}
				groupIndex[id] = g
				p.groups = append(p.groups, g)
			}
			g.at = max(g.at, item.at)
			g.row.Summary.Include(s)
			g.row.Sessions = append(g.row.Sessions, s)
			if !s.Agent {
				g.title = s.Title
				list := g.row.Sessions
				list[0], list[len(list)-1] = s, list[0]
			}
		}
		slices.SortStableFunc(p.groups, func(a, b *group) int {
			x, y := a.row.Summary, b.row.Summary
			return f.compare(a.title, b.title, a.at, b.at, x.Usage.Total, y.Usage.Total, x.Cost, y.Cost)
		})
	})
	return p.groups
}

func (v *view) lookup(uid string) (*picked, error) {
	v.idOnce.Do(func() {
		v.byID = make(map[string]int, len(v.sessions))
		for i, item := range v.sessions {
			v.byID[item.session.UID] = i
		}
	})
	i, ok := v.byID[uid]
	if !ok {
		return nil, errors.New("session_filtered_out")
	}
	r := &v.sessions[i]
	if !r.entry.hasDetail {
		return nil, errors.New("details_missing")
	}
	return r, nil
}

func (v *view) scopedTimeline() bool { return v.f.end != 0 || len(v.f.models) > 0 }

// For a filtered view, both wire formats must show the running total
// within the selection, even when it begins partway through a session.
func (v *view) timeline(r *picked, emit func(*Event, Usage)) {
	var sum Usage
	scoped := v.scopedTimeline()
	for i := range r.entry.d.Events {
		e := &r.entry.d.Events[i]
		if !scoped {
			emit(e, e.Total)
			continue
		}
		if v.f.match(e) {
			sum = sum.Add(e.Last)
			emit(e, sum)
		}
	}
}

func (v *view) inspection(uid string) (*Inspection, error) {
	r, err := v.lookup(uid)
	if err != nil {
		return nil, err
	}
	n := max(0, min(r.session.Count, len(r.entry.d.Events)))
	d := &Inspection{Session: *r.session, Revision: v.rev, Times: make([]string, 0, n), EventModels: make([]string, 0, n), Deltas: make([]int64, 0, n), Totals: make([]int64, 0, n)}
	if p := v.byProject[d.Key]; !d.Agent && p != nil && p.Agents > 0 {
		d.HasAgents = slices.ContainsFunc(p.members, func(i int) bool {
			a := v.sessions[i].session
			return a.Agent && a.EnvID == d.EnvID && a.Root == cmp.Or(d.Root, d.ID)
		})
	}
	// Retain one row per distinct rate, not a second copy of the events.
	groups := make(map[RateBand]int)
	var previous *Event
	var g *PriceGroup
	v.timeline(r, func(e *Event, total Usage) {
		if e.Last != (Usage{}) {
			if previous == nil || !v.price.sameBand(previous, e) {
				band := v.price.band(e.Model, e.Tier, e.Time, e.Last)
				i, found := groups[band]
				if !found {
					i = len(d.Prices)
					groups[band] = i
					d.Prices = append(d.Prices, PriceGroup{RateBand: band})
				}
				g = &d.Prices[i]
				previous = e
			}
			g.Usage = g.Usage.Add(e.Last)
			for j, part := range e.Components {
				d.Costs[j] += part
				g.Costs[j] += part
			}
			if g.Write && g.Known {
				n := min(e.Last.Write, max(0, e.Last.Input-e.Last.Cached))
				d.PricedWrites += n
				g.PricedWrites += n
			}
			// Reasoning is a subset of output. Never add it to total cost.
			if e.Last.Output > 0 {
				reason := e.Components[3] * float64(min(e.Last.Output, e.Last.Reason)) / float64(e.Last.Output)
				d.ReasonCost += reason
				g.ReasonCost += reason
			}
		}
		d.Times = append(d.Times, e.Timestamp)
		d.EventModels = append(d.EventModels, e.Model)
		d.Deltas = append(d.Deltas, e.Last.Total)
		d.Totals = append(d.Totals, total.Total)
	})
	return d, nil
}

func (v *view) information(uid string) (*Information, error) {
	r, err := v.lookup(uid)
	if err != nil {
		return nil, err
	}
	d := r.entry.d
	info := &Information{Prompt: d.Prompt, Answer: d.Answer, Tools: d.Tools, CLI: d.CLI, ParseErrors: d.ParseErrors}
	byModel := map[string]int{}
	v.timeline(r, func(e *Event, _ Usage) {
		if e.Last == (Usage{}) {
			return
		}
		name := e.Model
		if e.Tier != "" && e.Tier != "default" && e.Tier != "standard" {
			name += " · " + e.Tier
		}
		j, ok := byModel[name]
		if !ok {
			j = len(info.Models)
			byModel[name] = j
			info.Models = append(info.Models, ModelTotal{Model: name, Complete: true})
		}
		m := &info.Models[j]
		m.Usage = m.Usage.Add(e.Last)
		m.Cost += e.Price
		m.Complete = m.Complete && !e.Unknown
	})
	return info, nil
}

func (v *view) detail(uid string) (*Detail, error) {
	r, err := v.lookup(uid)
	if err != nil {
		return nil, err
	}
	d := *r.entry.d
	d.Session = *r.session
	if v.scopedTimeline() {
		d.Events = nil
		v.timeline(r, func(e *Event, total Usage) {
			row := *e
			row.Total = total
			d.Events = append(d.Events, row)
		})
	}
	return &d, nil
}

// Preview shares the first query with the interactive client.
func (a *Engine) Preview(ctx context.Context, q url.Values) *Listing[Project] {
	q.Del("snapshot_token")
	q.Del("revision")
	q.Del("cursor")
	q.Set("sort", cmp.Or(q.Get("sort"), "updated"))
	q.Set("ascending", cmp.Or(q.Get("ascending"), "false"))
	q.Set("limit", "8")
	v, err := a.query(ctx, q)
	if err != nil {
		return nil
	}
	p, err := pageOf(v, q, "projects", len(v.projects), func(i int) Project { return v.projects[i].Project })
	if err != nil {
		return nil
	}
	if q.Get("view") == "sessions" {
		p.Items = nil
	}
	return &Listing[Project]{Page: p}
}
