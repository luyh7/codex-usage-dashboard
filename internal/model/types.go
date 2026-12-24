// Package model defines the shared desktop, browser and HTTP data contract.
package model

const DashboardVersion = "2.0.5"

type Usage struct {
	Input  int64 `json:"input_tokens"`
	Cached int64 `json:"cached_input_tokens"`
	Write  int64 `json:"cache_write_tokens"`
	Output int64 `json:"output_tokens"`
	Reason int64 `json:"reasoning_output_tokens"`
	Total  int64 `json:"total_tokens"`
}

func (a Usage) Add(b Usage) Usage {
	return Usage{a.Input + b.Input, a.Cached + b.Cached, a.Write + b.Write, a.Output + b.Output, a.Reason + b.Reason, a.Total + b.Total}
}
func (a Usage) Sub(b Usage) Usage {
	return Usage{max(0, a.Input-b.Input), max(0, a.Cached-b.Cached), max(0, a.Write-b.Write), max(0, a.Output-b.Output), max(0, a.Reason-b.Reason), max(0, a.Total-b.Total)}
}
func (a Usage) Valid() bool { return min(a.Input, a.Cached, a.Write, a.Output, a.Reason, a.Total) >= 0 }
func (a Usage) Hit() float64 {
	if a.Input == 0 {
		return 0
	}
	return 100 * float64(a.Cached) / float64(a.Input)
}

type Event struct {
	Timestamp  string     `json:"timestamp"`
	Model      string     `json:"model"`
	Tier       string     `json:"service_tier"`
	Total      Usage      `json:"total_token_usage"`
	Last       Usage      `json:"last_token_usage"`
	Window     int64      `json:"model_context_window,omitempty"`
	Duration   int64      `json:"request_duration_ms,omitempty"`
	Generation int64      `json:"generation_duration_ms,omitempty"`
	Time       int64      `json:"-"`
	Components [4]float64 `json:"-"`
	Price      float64    `json:"-"`
	Unknown    bool       `json:"-"`
}
type Task struct {
	Timestamp string `json:"timestamp"`
	Turn      string `json:"turn_id"`
	Duration  int64  `json:"duration_ms"`
	First     int64  `json:"time_to_first_token_ms"`
}
type Session struct {
	Speed       Speed    `json:"estimated_speed"`
	UID         string   `json:"uid"`
	ID          string   `json:"session_id"`
	Root        string   `json:"root_session_id"`
	Parent      string   `json:"parent_thread_id"`
	Fork        string   `json:"forked_from_id"`
	Agent       bool     `json:"is_subagent"`
	Nick        string   `json:"agent_nickname"`
	Role        string   `json:"agent_role"`
	AgentPath   string   `json:"agent_path"`
	Title       string   `json:"title"`
	Source      string   `json:"source"`
	Env         string   `json:"environment"`
	EnvID       string   `json:"environment_id"`
	Remote      bool     `json:"is_remote"`
	RemoteCode  string   `json:"remote_device_short_code,omitempty"`
	Home        string   `json:"codex_home"`
	Path        string   `json:"path"`
	Cwd         string   `json:"cwd"`
	Project     string   `json:"project"`
	Key         string   `json:"project_root"`
	Branch      string   `json:"project_branch,omitempty"`
	Created     string   `json:"created_at"`
	Start       string   `json:"start_at"`
	End         string   `json:"end_at"`
	Updated     string   `json:"updated_at"`
	Activity    string   `json:"last_usage_at"`
	Model       string   `json:"model"`
	Models      []string `json:"models"`
	Tier        string   `json:"service_tier"`
	Effort      string   `json:"effort"`
	Usage       Usage    `json:"total_token_usage"`
	Last        Usage    `json:"last_token_usage"`
	BranchUsage Usage    `json:"branch_total_token_usage"`
	Inherited   Usage    `json:"inherited_token_usage"`
	Skipped     int      `json:"inherited_token_event_count"`
	Resolved    bool     `json:"fork_usage_resolved"`
	Cost        *float64 `json:"estimated_cost_usd"`
	Known       bool     `json:"price_model_known"`
	Hit         float64  `json:"cached_input_percent"`
	Count       int      `json:"token_event_count"`
	Turns       int      `json:"turn_count"`
	Completed   int      `json:"completed_turn_count"`
	Duration    int64    `json:"duration_ms_total"`
}
type Detail struct {
	Session
	SessionData
}

// RateBand identifies a distinct price for one model and service tier.
// Values are per million tokens, with tier multipliers already applied.
type RateBand struct {
	Model string     `json:"model"`
	Tier  string     `json:"tier,omitempty"`
	Rates [4]float64 `json:"rates"`
	Long  bool       `json:"long_context,omitempty"`
	Write bool       `json:"prices_writes,omitempty"`
	Known bool       `json:"known"`
}
type PriceGroup struct {
	RateBand
	Usage        Usage      `json:"usage"`
	Costs        [4]float64 `json:"costs"`
	ReasonCost   float64    `json:"reason_cost"`
	PricedWrites int64      `json:"priced_writes"`
}

// Inspection contains just the columns used by the interactive timeline.
// Defer event records and message metadata until a section is expanded.
type Inspection struct {
	Session
	Revision    string   `json:"revision"`
	Times       []string `json:"times"`
	EventModels []string `json:"event_models"`
	Deltas      []int64  `json:"deltas"`
	Totals      []int64  `json:"totals"`
	// Uncached input, cache reads, separately priced writes, and output.
	Costs        [4]float64   `json:"costs"`
	PricedWrites int64        `json:"priced_writes"`
	ReasonCost   float64      `json:"reason_cost"`
	Prices       []PriceGroup `json:"price_groups,omitempty"`
	HasAgents    bool         `json:"has_subagents,omitempty"`
}

// Information is fetched only when the user expands More information.
// The session title may already contain an excerpt of the first prompt.
type Information struct {
	Prompt      string         `json:"first_user_prompt"`
	Answer      string         `json:"last_agent_preview"`
	Tools       map[string]int `json:"tool_counts"`
	Models      []ModelTotal   `json:"models"`
	CLI         string         `json:"cli_version,omitempty"`
	ParseErrors int            `json:"parse_errors"`
}

type SessionData struct {
	CLI         string `json:"cli_version,omitempty"`
	ParseErrors int    `json:"parse_errors,omitempty"`

	Prompt string         `json:"first_user_prompt"`
	Answer string         `json:"last_agent_preview"`
	Tools  map[string]int `json:"tool_counts"`
	Events []Event        `json:"timeline"`
	Tasks  []Task         `json:"tasks"`
}
type ModelTotal struct {
	Model    string  `json:"model"`
	Count    int     `json:"sessions"`
	Usage    Usage   `json:"usage"`
	Cost     float64 `json:"estimated_cost_usd"`
	Complete bool    `json:"cost_complete"`
}
type Day struct {
	End   string  `json:"end,omitempty"`
	Date  string  `json:"date"`
	Usage Usage   `json:"usage"`
	Cost  float64 `json:"estimated_cost_usd"`
	Count int     `json:"session_count"`
}
type Totals struct {
	Speed    Speed   `json:"speed"`
	Count    int     `json:"session_count"`
	Main     int     `json:"main_count"`
	Agents   int     `json:"agent_count"`
	Active   int     `json:"active_count"`
	Archived int     `json:"archived_count"`
	Usage    Usage   `json:"usage"`
	Cost     float64 `json:"estimated_cost_usd"`
	Known    int     `json:"estimated_cost_known_count"`
}

func (t *Totals) Include(s *Session) {
	t.Speed.Output += s.Speed.Output
	t.Speed.Duration += s.Speed.Duration
	t.Speed.Count += s.Speed.Count
	t.Speed.First += s.Speed.First
	t.Count++
	if s.Agent {
		t.Agents++
	} else {
		t.Main++
	}
	if s.Source == "archived" {
		t.Archived++
	} else {
		t.Active++
	}
	t.Usage = t.Usage.Add(s.Usage)
	if s.Cost != nil {
		t.Cost += *s.Cost
		t.Known++
	}
}

// Speed uses duration-weighted output. Prefer generation time when
// available and reject intervals outside the original display thresholds.
type Speed struct {
	Output   int64 `json:"output_tokens"`
	Duration int64 `json:"duration_ms"`
	Count    int   `json:"request_count"`
	First    int   `json:"first_token_request_count"`
}

func (s *Speed) AddEvent(e *Event) {
	ms, low := e.Generation, int64(100)
	if ms == 0 {
		ms, low = e.Duration, 1000
	}
	if e.Last.Output <= 0 || ms < low || ms > 3600000 {
		return
	}
	if e.Generation != 0 {
		s.First++
	}
	s.Count++
	s.Output += e.Last.Output
	s.Duration += ms
}

type Summary struct {
	Totals
	Models    []ModelTotal `json:"by_model"`
	Breakdown []ModelTotal `json:"model_breakdown"`
	Days      []Day        `json:"by_day"`
}
type Project struct {
	Key          string   `json:"key"`
	Label        string   `json:"label"`
	Updated      string   `json:"updated_at"`
	Environments []string `json:"environments"`
	Totals
}
type Group struct {
	ID       string     `json:"identity"`
	Sessions []*Session `json:"sessions"`
	Summary  Totals     `json:"summary"`
}
type Page[T any] struct {
	Token    string  `json:"query_token"`
	Revision string  `json:"revision"`
	Total    int     `json:"total"`
	Limit    int     `json:"limit"`
	Offset   int     `json:"offset"`
	Next     string  `json:"next_cursor,omitempty"`
	Previous string  `json:"previous_cursor,omitempty"`
	Summary  Summary `json:"summary"`
	Items    []T     `json:"items"`
}
type Source struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Home   string `json:"codex_home"`
	Remote bool   `json:"is_remote"`
}

const (
	MinNetworkPollSeconds     = 10
	DefaultNetworkPollSeconds = 30
	MaxNetworkPollSeconds     = 86400
)

// LogSource adds local settings to a source without exporting them in snapshots.
type LogSource struct {
	Source
	Path        string `json:"path"`
	Network     bool   `json:"network"`
	PollSeconds int    `json:"poll_interval_secs,omitempty"`
}

type Device struct {
	Code     string `json:"short_code"`
	Label    string `json:"label"`
	Host     string `json:"hostname,omitempty"`
	Platform string `json:"platform,omitempty"`
}
type Remote struct {
	Code     string `json:"device_short_code"`
	Label    string `json:"label"`
	Count    int    `json:"session_count"`
	Imported string `json:"imported_at"`
	Usage    Usage  `json:"usage"`
}
type Period struct {
	Key   string `json:"key"`
	Start string `json:"start_date"`
	End   string `json:"end_date"`
}
type Listing[T any] struct {
	Page    Page[T]  `json:"page"`
	Period  Period   `json:"period"`
	Created string   `json:"generated_at"`
	Sources []Source `json:"codex_sources"`
	Remotes []Remote `json:"remotes"`
	Device  string   `json:"current_device_short_code"`
	Facets  Summary  `json:"facets"`
}
type Preferences struct {
	Schema   int                       `json:"schema_version"`
	Language string                    `json:"language"`
	Zone     string                    `json:"timezone,omitempty"`
	Homes    []string                  `json:"codex_homes"`
	Poll     map[string]map[string]int `json:"source_polling,omitempty"`
}
