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
	if p.asleep() || len(p.asks) > 0 || slices.ContainsFunc(p.queue, func(m message) bool { return m.from == nil }) {
		return nil // the person has the next word already
	}
	var names []string
	for _, t := range a.workers() {
		names = append(names, t.th.id, t.th.title)
	}
	kind := promise.In(p.answer(), names, a.waitsFor(p))
	if kind == promise.Asks && p.may {
		kind = promise.None // no card would come, so this question is the only one
	}
	switch {
	case kind != promise.None && again:
		on := "After a no it waits for your next message."
		if m := p.modelName(); m != "" {
			on += " It runs on " + m + ". " + a.leaderName() + " " + a.keyFor("model") + " changes the model, and another one may do better."
		}
		return a.asked(p, &ask{id: sendBackID, about: "send the orchestrator back", approval: &provider.Approval{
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

const sendBackID = "send back"

// gave notes that an agent gave work to a thread, or that the person said no
// to that. Either way it did what it could.
func (p *pane) gave() {
	p.did = true
	p.withdraw(sendBackID)
}

// withdraw takes back a question that harness itself asked.
func (p *pane) withdraw(ids ...string) {
	p.asks = slices.DeleteFunc(p.asks, func(k *ask) bool { return slices.Contains(ids, k.id) })
}

func (a *App) sendBack(p *pane) tea.Cmd {
	return a.pass(p, message{
		from: p, back: true,
		shown:  "harness sent this back:\nThe answer above announces work, but no thread was started.",
		others: a.reminder() + "\n\nYour last answer announces work, but you started no thread, and nothing goes on by itself when your turn is over. If the person only wants a plan or told you to wait, say so in one line and start nothing. Otherwise do now what you announced. Don't ask whether to start: harness asks the person where that is needed.",
		text:   "This is from harness, not from the person. Do now what you announced, or say in one line why not.",
	})
}

// answer is what an agent said at the end of its turn, after its last step.
func (p *pane) answer() string {
	var said []string
	for i := len(p.log) - 1; i >= p.logStart && i >= 0; i-- {
		switch e := p.log[i]; {
		case e.Kind == "text":
			said = append(said, e.Text)
		case e.Kind == "you", e.Kind == "from", e.Kind == "tool" && !e.Nested:
			i = 0
		}
	}
	slices.Reverse(said)
	return strings.Join(said, "\n\n")
}
