package engine

import (
	"encoding/json"
	"strings"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

// The checkpoint includes the in-flight request, even when a scan ends
// between the first output and the next changed token count.
type requestTimer struct {
	Boundary, Previous, Start, OutputEnd, ToolEnd int64
	FirstStart, FirstEnd, UsageEnd                int64
	Recorded                                      Usage
}

func (r *requestTimer) observe(row *lineRecord) {
	p := &row.Payload
	if p.Type == "token_count" {
		return
	}
	at := instant(row.Timestamp) / 1000
	if at <= 0 {
		return
	}
	switch row.Type {
	case "turn_context":
		r.Boundary = max(r.Boundary, at)
	case "token_usage_record":
		var u Usage
		if len(p.Usage) > 0 && p.Usage[0] == '{' && json.Unmarshal(p.Usage, &u) == nil {
			r.UsageEnd, r.Recorded = at, u
		}
	case "event_msg":
		switch p.Type {
		case "task_started", "turn_aborted", "task_complete":
			*r = requestTimer{Boundary: max(r.Boundary, at), Previous: r.Previous}
		case "user_message", "user_input", "human_message":
			r.Boundary = max(r.Boundary, at)
		case "item_completed":
			var item struct{ Type string }
			if json.Unmarshal(p.Item, &item) == nil && (item.Type == "AgentMessage" || item.Type == "Reasoning") && r.output(at) && p.Started > 0 && p.Started <= at && at-p.Started <= 3600000 && (r.FirstStart == 0 || r.FirstStart > p.Started) {
				r.FirstStart = p.Started
			}
		}
	case "response_item":
		switch {
		case strings.HasSuffix(p.Type, "_output"):
			r.Boundary = max(r.Boundary, at)
			if r.OutputEnd != 0 {
				r.ToolEnd = at
			}
		case p.Type == "message" && p.Role != "assistant":
			r.Boundary = max(r.Boundary, at)
		case p.Type == "message", p.Type == "reasoning", strings.HasSuffix(p.Type, "_call"):
			r.output(at)
		}
	}
}

func (r *requestTimer) output(at int64) bool {
	// Older logs can flush the previous response just after token_count.
	if r.Start == 0 && at >= r.Previous && at-r.Previous <= 100 {
		return false
	}
	if r.OutputEnd == 0 {
		if r.Boundary <= at {
			r.Start = r.Boundary
		}
		r.FirstEnd = at
	}
	r.OutputEnd, r.ToolEnd = at, 0
	return true
}

func (r *requestTimer) finish(at int64, u Usage) (int64, int64) {
	v := *r
	*r = requestTimer{Boundary: max(v.Boundary, at), Previous: at}
	end := at
	if v.UsageEnd != 0 && v.Recorded.Input == u.Input && v.Recorded.Cached == u.Cached && v.Recorded.Output == u.Output {
		end = v.UsageEnd
	} else if v.ToolEnd != 0 && at >= v.ToolEnd && at-v.ToolEnd <= 100 {
		// A delayed count after a tool result includes time spent waiting for the tool.
		end = v.OutputEnd
	}
	duration := end - v.Start
	if v.Start == 0 || v.OutputEnd == 0 || duration < 100 || duration > 3600000 {
		return 0, 0
	}
	if v.FirstStart >= v.Start && v.FirstStart <= v.FirstEnd {
		if end <= v.FirstStart {
			return 0, 0
		}
		return duration, end - v.FirstStart
	}
	return duration, 0
}
