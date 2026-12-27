package term

import (
	"slices"
	"strings"
	"sync"
)

// Status is what a tool says about itself, in the way that terminals show in
// a tab: the Program Status Protocol, OSC 7501. harness only listens. A tool
// that asks first whether the terminal knows this gets no answer.
type Status struct {
	State string // Working, Blocked, Idle, Done or Failed, or "" when it said nothing
	Kind  string // with Blocked: "permission", "question", "auth", or "" when it does not say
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

const maxReports = 32

// reports holds the latest word of each part of a tool.
type reports struct {
	mu sync.Mutex
	by map[string]Status
}

// hear takes in one report, such as "7501;state=blocked:app=codex:kind=permission".
// It can also hold text about the work, which is ignored: that comes from the
// agent, and the state is all that is needed.
func (r *reports) hear(data []byte) bool {
	_, text, _ := strings.Cut(string(data), ";")
	said := map[string]string{}
	for f := range strings.SplitSeq(text, ":") {
		k, v, _ := strings.Cut(f, "=")
		if _, ok := said[k]; !ok {
			said[k] = v
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	id, one := said["id"]
	switch state := said["state"]; {
	case state == "clear" && one:
		delete(r.by, id)
	case state == "clear":
		r.by = nil
	case !slices.Contains(states, state):
	default:
		if r.by == nil {
			r.by = map[string]Status{}
		}
		if _, known := r.by[id]; !known && len(r.by) >= maxReports {
			break
		}
		s := Status{State: state}
		if k := said["kind"]; state == Blocked && slices.Contains([]string{"permission", "question", "auth"}, k) {
			s.Kind = k
		}
		r.by[id] = s
	}
	return true
}

// now is the status of the tool as a whole.
func (r *reports) now() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, state := range states {
		best := Status{}
		for _, s := range r.by {
			// The order in a map changes, so of two kinds always the same one.
			if s.State == state && (best.State == "" || s.Kind > best.Kind) {
				best = s
			}
		}
		if best.State != "" {
			return best
		}
	}
	return Status{}
}

// Status is what the tool last said about itself.
func (t *Tile) Status() Status { return t.reports.now() }
