package claude

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
	"sync"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// work is what Claude Code is busy with. It is busy while it runs a turn, and
// while a prompt still waits for one. Claude Code also starts turns by
// itself, such as when a command in the background has ended.
type work struct {
	// The lock is held while events are sent, so that the window gets the
	// beginning and the end in the right order. ID may never take it, because
	// the window takes no events while it waits for that.
	mu      sync.Mutex
	running bool
	turns   int      // how many have begun
	lost    int64    // messages that were lost before this one began
	prompts []string // ids of the prompts that no turn has answered yet
}

func (w *work) busy() bool { return w.running || len(w.prompts) > 0 }

func (w *work) forget(prompts []string) {
	w.prompts = slices.DeleteFunc(w.prompts, func(id string) bool { return slices.Contains(prompts, id) })
}

// change changes what Claude Code is busy with. The window hears about it when
// that makes Claude Code start or stop working, so it gets one end for each
// beginning. change reports whether end was sent.
func (s *Session) change(do func(*work), end provider.TurnEnded) bool {
	s.work.mu.Lock()
	defer s.work.mu.Unlock()
	was := s.work.busy()
	do(&s.work)
	is := s.work.busy()
	if is && !was {
		s.p.Emit(provider.TurnStarted{})
	}
	if was && !is {
		s.halting.Store(false)
		s.p.Emit(end)
	}
	return was && !is
}

// Send gives Claude Code a prompt. The prompt has an id, so the result can name
// it. Claude Code reads the files that a prompt names with @ and adds them,
// without a question. It only looks for names in the last part, so what others
// wrote is a part of its own before that.
func (s *Session) Send(text, others string) error {
	var content any = text
	if others != "" {
		content = []any{map[string]any{"type": "text", "text": others}, map[string]any{"type": "text", "text": text}}
	}
	id := NewID()
	s.tasks.stopping(false)
	s.halting.Store(false)
	s.change(func(w *work) { w.prompts = append(w.prompts, id) }, provider.TurnEnded{})
	err := s.p.Write(map[string]any{"type": "user", "uuid": id, "message": map[string]any{"role": "user", "content": content}})
	if err != nil {
		s.change(func(w *work) { w.forget([]string{id}) }, provider.TurnEnded{Err: err.Error()})
	}
	return err
}

// Interrupt stops the turn with all that it started, helpers in the
// background, and prompts that Claude Code has not begun with. When Claude Code
// works on nothing, it stops what earlier turns have left running, such as a
// server. It is always sent, because Claude Code may have started something a
// moment ago.
func (s *Session) Interrupt() error {
	s.work.mu.Lock()
	busy := s.work.busy()
	turn, left := s.work.turns, slices.Clone(s.work.prompts)
	s.halting.Store(busy)
	s.work.mu.Unlock()
	s.mu.Lock()
	for id, p := range s.pending {
		p.stopped = true
		s.pending[id] = p
	}
	s.mu.Unlock()
	for _, id := range s.tasks.stop(busy) {
		s.endTask(id)
	}
	return s.interrupt(turn, left, false)
}

// interrupt asks Claude Code to stop this turn, and to leave out these prompts. When
// it was asked before, there can be new ones, and those stay.
func (s *Session) interrupt(turn int, left []string, again bool) error {
	return s.ask(map[string]any{"subtype": "interrupt", "cancel_queued": !again}, func(r reply) {
		if r.Error != "" {
			s.p.Emit(provider.Notice{Text: "Claude Code did not stop: " + r.Error, Bad: true})
			return
		}
		var v struct {
			Cancelled []string `json:"cancelled"`
		}
		_ = json.Unmarshal(r.Response, &v)
		// No result will come for these. A turn that runs still sends one.
		s.change(func(w *work) { w.forget(v.Cancelled) }, provider.TurnEnded{Interrupted: true})
		// A result could have left out one of the others, or got lost itself.
		// Without this, the tile would work on it for ever. But when something got
		// lost, Claude Code can also just need longer. So it is asked once more.
		s.later(func() {
			runs := false
			s.change(func(w *work) {
				w.forget(left)
				runs = w.running && w.turns == turn && s.p.Lost() != w.lost
				w.running = w.running && !(runs && again)
			}, provider.TurnEnded{Interrupted: true})
			switch {
			case runs && !again:
				_ = s.interrupt(turn, left, true)
			case runs:
				s.p.Emit(provider.Notice{Text: "Claude Code did not say that it stopped, and a part of what it said got lost. It may still work on something.", Bad: true})
			}
		})
	})
}

func (s *Session) began() {
	s.tasks.turn()
	s.change(func(w *work) { w.running, w.turns, w.lost = true, w.turns+1, s.p.Lost() }, provider.TurnEnded{})
}

// result ends a turn. It names the prompts that the turn answered. A turn that
// Claude Code started by itself can answer one too, when the prompt arrived in
// the middle of it. If it did not, Claude Code goes on with the prompt next.
func (s *Session) result(raw json.RawMessage) {
	var r struct {
		Subtype string   `json:"subtype"`
		IsError bool     `json:"is_error"`
		Result  string   `json:"result"`
		Errors  []string `json:"errors"`
		Reason  string   `json:"terminal_reason"`
		Prompts []string `json:"user_message_uuids"`
		Origin  struct {
			Kind string `json:"kind"`
		} `json:"origin"`
	}
	_ = json.Unmarshal(raw, &r)
	end := provider.TurnEnded{Interrupted: strings.HasPrefix(r.Reason, "aborted")}
	if !end.Interrupted && (r.IsError || r.Subtype != "success") {
		if r.Result == s.said {
			r.Result = "" // it only repeats the last message
		}
		subtype := strings.ReplaceAll(strings.TrimPrefix(strings.TrimPrefix(r.Subtype, "success"), "error_"), "_", " ")
		end.Err = cmp.Or(r.Result, strings.Join(r.Errors, "\n"), s.failure, subtype)
	}
	say := "" // what the end does not tell
	if end.Err == "" && !end.Interrupted {
		say = s.failure
	}
	s.text, s.said, s.failure = "", "", ""
	ended := s.change(func(w *work) {
		w.running = false
		if r.Prompts == nil && r.Origin.Kind == "" {
			w.prompts = nil // this one does not say, so it was the person's
			return
		}
		w.forget(r.Prompts)
	}, end)
	if !ended && end.Err != "" {
		say = end.Err
	}
	if say != "" {
		s.p.Emit(provider.Notice{Text: say, Bad: true})
	}
}

func (s *Session) ended(err string) {
	s.change(func(w *work) { w.running, w.prompts = false, nil }, provider.TurnEnded{Err: "Claude Code stopped"})
	s.p.Emit(provider.Exited{Err: err})
}
