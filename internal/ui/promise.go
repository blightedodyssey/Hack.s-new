package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/promise"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// promised sees to it that the orchestrator does what it announces. A turn that
// starts nothing and only says so leaves the person waiting for nothing. So
// harness sends such an answer back, where the person can see it. Once is
// enough: after that, again is true and the person decides.
func (a *App) promised(p *pane, again bool) tea.Cmd {
	if p.asleep() || len(p.asks) > 0 || len(p.queue) > 0 {
		return nil // the person has the next word, or it gets another turn already
	}
	var names []string
	for _, t := range a.workers() {
		names = append(names, t.th.id, t.th.title)
	}
	// When no card stands in between, being sent back for nothing could start
	// threads that nobody wants.
	kind := promise.In(p.answer(), names, p.may || a.waitsFor(p))
	if kind == promise.Asks && p.may {
		kind = promise.None // no card would come, so this question is the only one
	}
	switch {
	case kind != promise.None && again:
		on := "After a no, harness leaves it at that. " + a.leaderName() + " " + a.keyFor("model") + " shows the model it runs on. Another one may do better."
		a.asked(p, &ask{id: lastTurnID, about: "send the orchestrator back", approval: &provider.Approval{
			Question: "Send the orchestrator back once more?",
			Subject:  "It announced work again, but started no thread.", Reason: on,
		}, done: func(d provider.Decision) tea.Cmd {
			if d == provider.Deny {
				return nil
			}
			a.alone = 0
			return a.sendBack(p)
		}})
	case kind != promise.None:
		return a.sendBack(p)
	case again:
		p.say("No thread was started.")
	}
	return nil
}

// lastTurnID marks what harness itself asks about the orchestrator's last turn.
const lastTurnID = "last turn"

// moveOn takes back what harness wanted to do about an earlier turn, because
// there is something newer.
func (p *pane) moveOn() {
	p.asks = slices.DeleteFunc(p.asks, func(k *ask) bool { return k.id == lastTurnID })
	p.queue = slices.DeleteFunc(p.queue, func(m message) bool { return m.back })
}

// leaveIt says no to questions that harness itself asks, because the person did
// something that means no. It reports whether there was one.
func (a *App) leaveIt(p *pane, ids ...string) (tea.Cmd, bool) {
	var cmds []tea.Cmd
	for _, k := range slices.Clone(p.asks) {
		if slices.Contains(ids, k.id) {
			cmds = append(cmds, a.decide(p, k, provider.Deny))
		}
	}
	return tea.Batch(cmds...), len(cmds) > 0
}

func (a *App) sendBack(p *pane) tea.Cmd {
	return a.pass(p, message{
		from: p, back: true,
		shown:  "harness sent this back:\nThe answer above announces work, but no thread was started.",
		others: a.reminder() + "\n\nYour last answer announces work, but you started no thread, and nothing goes on by itself when your turn is over. If the person only wants a plan or told you to wait, say so in one line and start nothing. Otherwise do now what you announced. Don't ask whether to start: harness asks the person where that is needed.",
		text:   "This is from harness, not from the person. Do now what you announced, or say in one line why not.",
	})
}

// answer is what an agent said last in its turn, after its last step if it said
// something there.
func (p *pane) answer() string {
	var said []string
	for i := len(p.log) - 1; i >= p.logStart && i >= 0; i-- {
		switch e := p.log[i]; {
		case e.Kind == "text":
			said = append(said, e.Text)
		case e.Kind == "you", e.Kind == "from", e.Kind == "tool" && !e.Nested && len(said) > 0:
			i = 0
		}
	}
	slices.Reverse(said)
	return strings.Join(said, "\n\n")
}
