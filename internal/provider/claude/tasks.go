package claude

import (
	"encoding/json"
	"slices"
	"sync"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// tasks are the commands and helpers that Claude Code has in the background.
// They go on when the turn ends. A stop ends helpers, but no commands: those
// have to be ended one by one.
type tasks struct {
	mu     sync.Mutex
	now    []string // the ids of all that run
	before []string // those from before this turn
	halt   bool     // the person pressed stop and sent nothing since
}

// turn notes that a turn begins. What runs already is not part of it.
func (t *tasks) turn() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.before = t.now
}

func (t *tasks) stopping(yes bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.halt = yes
}

// stop returns what a stop has to end: what this turn started, or else all.
func (t *tasks) stop(turn bool) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.halt = true
	if !turn {
		t.before = nil
	}
	return t.stray()
}

// stray lists what goes on although this turn was stopped.
func (t *tasks) stray() []string {
	return slices.DeleteFunc(slices.Clone(t.now), func(id string) bool { return slices.Contains(t.before, id) })
}

// goesOn reads the list of all that is in the background. Claude Code sends
// it whenever that changes.
func (s *Session) goesOn(raw json.RawMessage) {
	var v struct {
		Tasks []struct {
			ID      string `json:"task_id"`
			Type    string `json:"task_type"`
			About   string `json:"description"`
			Ambient bool   `json:"ambient"` // no work, only a watcher
		} `json:"tasks"`
	}
	_ = json.Unmarshal(raw, &v)
	var ids []string
	var ev provider.Behind
	for _, x := range v.Tasks {
		if x.Ambient {
			continue
		}
		what := x.About
		if x.Type == "local_agent" {
			what = "a helper (" + what + ")"
		}
		ids = append(ids, x.ID)
		ev.Tasks = append(ev.Tasks, provider.Task{What: what})
	}
	s.p.Emit(ev)
	s.tasks.mu.Lock()
	known := s.tasks.now
	s.tasks.now = ids
	var late []string // it began while the stop was on its way
	if s.tasks.halt {
		late = slices.DeleteFunc(s.tasks.stray(), func(id string) bool { return slices.Contains(known, id) })
	}
	s.tasks.mu.Unlock()
	for _, id := range late {
		s.endTask(id)
	}
}

func (s *Session) endTask(id string) {
	_ = s.ask(map[string]any{"subtype": "stop_task", "task_id": id}, func(r reply) {
		if r.Error != "" {
			s.p.Emit(provider.Notice{Text: "Claude Code did not end what runs in the background: " + r.Error, Bad: true})
		}
	})
}
