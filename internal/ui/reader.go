package ui

import (
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/pick"
)

// Important work gets a second reader from another company. It is a thread of
// its own that builds on the first, so the same yes covers it. It only reads:
// nothing that it changes is kept.

// readerFor is the thread that reads what w does, which is number after in the
// list, from 1 on. It is not one when no agent of another company is there.
func (a *App) readerFor(w crew.Wish, after int) (crew.Wish, bool) {
	agent, model, ok := a.reader2(w.Agent)
	if !ok {
		return crew.Wish{}, false
	}
	return crew.Wish{
		Title: "second read of " + w.Title, Kind: string(pick.Review), Agent: agent, Model: model, After: after, Effort: readTask(w.Agent).Effort(),
		Text: "Read what was changed for the task below and say what is wrong or missing. Change nothing.\n\nThe task was:" + "\n" + w.Text,
		Note: a.named(agent, model) + ".\nA second reader of another company, because this is important. It changes nothing.",
	}, true
}

// reader2 picks who reads the work of an agent.
func (a *App) reader2(writer string) (agent, model string, ok bool) {
	plans := map[string]pick.Plan{}
	for _, ag := range a.opt.Helpers {
		if ag.Key != writer {
			plans[ag.Key] = a.plan(ag)
		}
	}
	res, ok := pick.Choose(readTask(writer), plans)
	return res.Best.Agent, res.Best.Model, ok
}

// readTask is what a second read is: an important review that only reads.
func readTask(writer string) pick.Task {
	return pick.Task{Kind: pick.Review, Risk: pick.High, Writer: writer, ReadOnly: true}
}

// reads reports whether a tile's thread only reads.
func (a *App) reads(p *pane) bool {
	t, ok := a.crew.Task(a.number(p.who))
	return ok && a.leads() && onlyReads(t.Kind)
}

// sheetRead is the kind of a thread that reads an answer sheet, see grill.go.
const sheetRead = "sheet"

// snowVisit is the kind of one that brings one round of a Snowball, see snowball.go.
const snowVisit = "snow"

// onlyReads reports whether a thread of this kind changes nothing.
func onlyReads(kind string) bool {
	return kind == string(pick.Review) || kind == sheetRead || kind == snowVisit
}

// otherReaders gives the readers of a thread that another agent has now to one
// of another company than that.
func (a *App) otherReaders(who crew.Who, writer string) {
	for _, t := range a.crew.Tasks() {
		if t.Files != who || t.Kind != string(pick.Review) || t.Agent != writer {
			continue
		}
		if agent, model, ok := a.reader2(writer); ok {
			a.crew.Assign(t.N, agent, model)
		}
	}
}
