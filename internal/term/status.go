package term

import (
	"maps"
	"slices"
	"strings"
	"sync"
)

// Status is what a tool says about itself, in the way that terminals show in
// a tab: the Program Status Protocol, OSC 7501. Border-line only listens. A
// tool that asks first whether the terminal knows this gets no answer.
type Status struct {
	State string // Working, Blocked, Idle, Done or Failed, or "" when it said nothing
	Kind  string // with Blocked: "permission", "question", "auth", or "" when it does not say
	// Turn is on while the tool works, and when it waits for the person in the
	// middle of that. What it asks when it starts, such as whether to update,
	// is no turn.
	Turn bool
}

// What a tool can say it is.
const (
	Working = "working"
	Blocked = "blocked" // it waits for the person
	Failed  = "error"
	Done    = "done"
	Idle    = "idle"
)

// states begins with what matters most, when several parts of a tool report.
var states = []string{Blocked, Working, Failed, Done, Idle}

var kinds = []string{"permission", "question", "auth"}

const (
	maxReports = 32
	maxReport  = 64 << 10 // bytes; a title and a message fit in many times
	maxID      = 256
)

// reports holds the latest word of each part of a tool.
type reports struct {
	mu sync.Mutex
	by map[string]Status
}

// hear takes in one report, such as "7501;state=blocked:app=codex:kind=permission".
// It can also hold text about the work, which is ignored: that comes from the
// agent, and the state is all that is needed.
func (r *reports) hear(data []byte) bool {
	if len(data) > maxReport {
		return true
	}
	_, text, _ := strings.Cut(string(data), ";")
	said := map[string]string{}
	for f := range strings.SplitSeq(text, ":") {
		k, v, _ := strings.Cut(f, "=")
		if _, ok := said[k]; !ok {
			said[k] = v
		}
	}
	// The clone does not keep the rest of the report in memory.
	id := strings.Clone(said["id"])
	r.mu.Lock()
	defer r.mu.Unlock()
	switch state := said["state"]; {
	case state == "clear": // that part and what belongs to it, or everything
		maps.DeleteFunc(r.by, func(k string, _ Status) bool { return id == "" || k == id || strings.HasPrefix(k, id+"/") })
	case !slices.Contains(states, state) || len(id) > maxID:
	default:
		was, known := r.by[id]
		if !known && !r.room(id != "") {
			break
		}
		// strings.Clone, because this is a piece of the report as well.
		s := Status{State: strings.Clone(state), Turn: state == Working || state == Blocked && was.Turn}
		if i := slices.Index(kinds, said["kind"]); state == Blocked && i >= 0 {
			s.Kind = kinds[i]
		}
		r.by[id] = s
	}
	return true
}

// room makes room for the report of one more part of a tool. Parts that have
// ended give up their place. What the tool says as a whole always has one.
func (r *reports) room(part bool) bool {
	if r.by == nil {
		r.by = map[string]Status{}
	}
	if len(r.by) >= maxReports {
		maps.DeleteFunc(r.by, func(_ string, s Status) bool { return s.State != Working && s.State != Blocked })
	}
	return len(r.by) < maxReports || !part
}

// now is the status of the tool as a whole.
func (r *reports) now() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	turn := false
	for _, s := range r.by {
		turn = turn || s.Turn
	}
	for _, state := range states {
		best := Status{}
		for _, s := range r.by {
			// The order in a map changes, so of two kinds always the same one.
			if s.State == state && (best.State == "" || s.Kind > best.Kind) {
				best = s
			}
		}
		if best.State != "" {
			best.Turn = turn
			return best
		}
	}
	return Status{}
}

// Status is what the tool last said about itself.
func (t *Tile) Status() Status { return t.reports.now() }
