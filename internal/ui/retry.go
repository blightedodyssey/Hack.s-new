package ui

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/pick"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// A helper that is stuck gets one more try by another agent. After that the
// person is asked.

// redealMsg has the window look once more at what is due.
type redealMsg struct{}

// retries gives the threads that failed to another agent, or asks about them.
func (a *App) retries() (cmds []tea.Cmd) {
	lead := a.tileOf(crew.Lead)
	if lead == nil {
		return nil
	}
	for _, t := range a.crew.Tasks() {
		if t.Apart || t.Kind == sheetRead || a.crew.State(t.N) != crew.Broken {
			continue
		}
		if !t.Tried {
			if agent, model, ok := a.another(t); ok {
				cmds = append(cmds, a.handOn(lead, t, agent, model))
				continue
			}
		}
		a.askAboutStuck(lead, t)
	}
	return cmds
}

// another picks an agent for a thread that is not the one that failed at it, and
// for a review not the one whose work it is.
func (a *App) another(t crew.Task) (agent, model string, ok bool) {
	not := []string{t.Agent}
	kind := pick.Kind(t.Kind)
	if kind == "" {
		kind = pick.SmallChange
	}
	if from, found := a.crew.Task(a.number(t.Files)); found && kind == pick.Review {
		not = append(not, from.Agent)
	}
	plans := map[string]pick.Plan{}
	for _, ag := range a.opt.Helpers {
		if !slices.Contains(not, ag.Key) {
			plans[ag.Key] = a.plan(ag)
		}
	}
	res, ok := pick.Choose(pick.Task{Kind: kind, ReadOnly: kind == pick.Review}, plans)
	return res.Best.Agent, res.Best.Model, ok
}

// handOn gives the thread to an agent in a new tile. The old one is put aside
// with what it has made.
func (a *App) handOn(lead *pane, t crew.Task, agent, model string) tea.Cmd {
	old := a.tileOf(t.Who)
	why := canvas.Truncate(textsafe.Line(t.Stuck), 200)
	if !a.crew.Retry(t.N, agent, model) {
		return nil
	}
	delete(a.stuckOn, t.N)
	a.otherReaders(t.Who, agent)
	lead.say("Thread " + string(t.Who) + ", " + t.Title + ", failed: " + why + ". It is tried once more, by " + a.named(agent, model) + ".")
	a.save()
	if old == nil {
		return nil
	}
	// It is a tile of its own now, and no longer the one of the thread.
	old.asks, old.checking, old.based = nil, nil, false
	a.seat(old)
	if old != a.pane() && slices.Contains(a.panes, old) {
		return a.putAside(old, a.pane())
	}
	return nil
}

// askAboutStuck puts it before the person once for each failure.
func (a *App) askAboutStuck(lead *pane, t crew.Task) {
	if a.stuckOn[t.N] == t.Stuck {
		return
	}
	if a.stuckOn == nil {
		a.stuckOn = map[int]string{}
	}
	a.stuckOn[t.N] = t.Stuck
	lead.asks = slices.DeleteFunc(lead.asks, func(k *ask) bool { return k.stuck == t.N })
	k := &ask{id: "stuck " + strconv.Itoa(t.N), stuck: t.N, approval: &provider.Approval{
		Question: "Thread " + string(t.Who) + " is stuck. Try it once more?",
		Subject:  t.Title + "\n" + t.Stuck,
	}}
	a.asked(lead, k)
	k.stopped = false
}

// tryAgain is the person's answer to that.
func (a *App) tryAgain(p *pane, k *ask, d provider.Decision) tea.Cmd {
	p.answered(k)
	t, ok := a.crew.Task(k.stuck)
	if !ok || a.crew.State(t.N) != crew.Broken {
		return nil
	}
	if d == provider.Deny {
		p.say("Thread " + string(t.Who) + " stays as it is.")
		return nil
	}
	agent, model, other := a.another(t)
	if !other {
		agent, model = t.Agent, t.Model
	}
	return a.handOn(p, t, agent, model)
}
