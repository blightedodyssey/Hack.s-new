package ui

import (
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/pick"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// wished is what the agent that leads says about a task. The app picks the
// agent and the model for it from the list (internal/pick).
type wished struct {
	Title, Task, Kind, Size string
	Important               bool
	Ultracode               bool   // the lead finds it worth Claude Code's ultracode
	Agent, Reason           string // only if it disagrees with the pick
	BuildsOn                string `json:"builds_on"`
}

var sizes = map[string]pick.Level{"small": pick.Low, "": pick.Medium, "medium": pick.Medium, "large": pick.High}

var kinds = []pick.Kind{
	pick.PlanWork, pick.SmallChange, pick.LargeChange, pick.Tests, pick.Review,
	pick.CodeQuestions, pick.WebResearch, pick.Documents, pick.Pictures, pick.TextSorting,
}

// wish makes a task for the crew out of what the lead wants. lead does it when
// there is no other to pick from.
func (a *App) wish(lead *pane, w wished) (crew.Wish, error) {
	out := crew.Wish{Title: textsafe.Line(w.Title), Text: w.Task, Agent: lead.Key, Model: lead.want}
	kind := pick.Kind(w.Kind)
	if kind == "" {
		kind = pick.SmallChange
	}
	size, known := sizes[w.Size]
	if !known || !slices.Contains(kinds, kind) {
		return out, crew.Refusal("There is no such kind or size of a task.")
	}
	out.Kind = string(kind)
	t := pick.Task{Kind: kind, Size: size, ReadOnly: kind == pick.Review}
	if w.Important {
		t.Risk = pick.High
	}
	out.Effort, out.Ultracode = t.Effort(), w.Ultracode
	plans := map[string]pick.Plan{}
	for _, ag := range a.opt.Helpers {
		plans[ag.Key] = a.plan(ag)
	}
	res, ok := pick.Choose(t, plans)
	if w.Agent != "" && w.Agent != res.Best.Agent {
		i := slices.IndexFunc(a.opt.Helpers, func(ag agents.Agent) bool { return ag.Key == w.Agent })
		reason := textsafe.Line(w.Reason)
		switch {
		case i < 0:
			return out, crew.Refusal("There is no agent " + w.Agent + " here.")
		case reason == "":
			return out, crew.Refusal("Say why you want another agent than the pick: give a reason.")
		case t.ReadOnly && a.opt.Helpers[i].NoReview:
			return out, crew.Refusal(a.opt.Helpers[i].Name + " can't review, because it can't be kept from writing.")
		}
		out.Agent, out.Model = w.Agent, ""
		out.Note = a.named(w.Agent, "") + ", not the pick, " + a.named(res.Best.Agent, res.Best.Model) + ". The agent that leads says: " + reason
		return out, nil
	}
	if !ok {
		return out, nil
	}
	out.Agent, out.Model = res.Best.Agent, res.Best.Model
	out.Note = a.named(res.Best.Agent, res.Best.Model)
	if res.Other.Agent != "" {
		out.Note += ". Else: " + a.named(res.Other.Agent, res.Other.Model)
	}
	out.Note += ".\n" + res.Why
	return out, nil
}

// named says which agent with which model is meant.
func (a *App) named(key, model string) string {
	name := key
	if ag, ok := a.knows(key); ok {
		name = ag.Name
	}
	if model != "" {
		name += " with " + model
	}
	return name
}

// plan is what is left of an agent's plan, as far as Omarchy knows.
func (a *App) plan(ag agents.Agent) pick.Plan {
	u, ok := a.used[ag.Key]
	if !ok || u.Stale {
		return pick.Plan{}
	}
	most := 0.0
	for _, w := range u.Windows {
		most = max(most, w.Used)
	}
	return pick.Plan{Left: uint64((1 - most) * 1000), Size: 1000, Known: true}
}

// offers reports whether the tool of a tile lists this model. A name that it
// does not know could make every turn fail.
func (p *pane) offers(model string) bool {
	for _, m := range p.models {
		if strings.EqualFold(m.ID, model) {
			return true
		}
	}
	return false
}
