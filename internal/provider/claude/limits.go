package claude

import (
	"encoding/json"
	"math"
	"sort"
	"time"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// usage reads limits from either message that carries them.
func (s *Session) usage(raw json.RawMessage) {
	type win struct {
		Utilization *float64        `json:"utilization"`
		ResetsAt    json.RawMessage `json:"resetsAt"`
		ResetsAt2   json.RawMessage `json:"resets_at"`
	}
	type windows struct {
		Five  *win `json:"five_hour"`
		Seven *win `json:"seven_day"`
	}
	var v struct {
		Unified windows `json:"unifiedWindows"` // 0 to 1
		Limits  windows `json:"rate_limits"`    // 0 to 100
	}
	if json.Unmarshal(raw, &v) != nil {
		return
	}
	s.mu.Lock()
	read := func(set windows, scale float64) {
		for name, w := range map[string]*win{"5h": set.Five, "7d": set.Seven} {
			if w == nil || w.Utilization == nil {
				continue
			}
			at := w.ResetsAt
			if len(at) == 0 {
				at = w.ResetsAt2
			}
			s.windows[name] = provider.Window{Name: name, Used: clamp(*w.Utilization / scale), Resets: parseTime(at)}
		}
	}
	read(v.Unified, 1)
	read(v.Limits, 100)
	var out []provider.Window
	for _, w := range s.windows {
		out = append(out, w)
	}
	s.mu.Unlock()
	if len(out) == 0 {
		return
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	s.p.Emit(provider.Limits{Windows: out})
}

// askContext asks how full the conversation is. A summary is an estimate that
// Claude Code makes by itself. The full answer would send dozens of requests
// to count tokens. A version that can't tell is no reason to complain.
func (s *Session) askContext() {
	_ = s.ask(map[string]any{"subtype": "get_context_usage", "detail": "summary"}, func(r reply) {
		var v struct {
			Percentage *float64 `json:"percentage"`
		}
		if r.Error == "" && json.Unmarshal(r.Response, &v) == nil && v.Percentage != nil {
			s.p.Emit(provider.Context{Used: clamp(*v.Percentage / 100)})
		}
	})
}

func clamp(f float64) float64 {
	if math.IsNaN(f) {
		return 0
	}
	return math.Min(1, math.Max(0, f))
}

func parseTime(raw json.RawMessage) time.Time {
	var n float64
	if json.Unmarshal(raw, &n) == nil && n > 0 {
		if n > 1e12 {
			n /= 1000
		}
		return time.Unix(int64(n), 0)
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		if t, err := time.Parse(time.RFC3339, str); err == nil {
			return t
		}
	}
	return time.Time{}
}
