package ui

import (
	"encoding/json"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// starts has the lead ask for one thread and the person say yes. It returns the
// helper's tile.
func (l *led) starts(thread string, shown ...string) *pane {
	l.Helper()
	l.says("do it")
	l.event(0, provider.Call{ID: "c1", Tool: startThreads, Args: json.RawMessage(`{"threads":[` + thread + `]}`)})
	l.event(0, provider.TurnEnded{})
	l.shows(shown...)
	l.answers("y")
	p := l.tileOf("t1")
	if p == nil {
		l.Fatal("no tile for t1")
	}
	return p
}

// Each helper thinks as much as its task's size and weight say, and the plan
// shows it before the yes. The lead's own tile is not told anything.
func TestAHelperThinksAsItsTaskSays(t *testing.T) {
	for _, tc := range []struct{ thread, shown, effort string }{
		{`{"title":"x","task":"x","kind":"tests","size":"small"}`, "Reasoning: low.", "low"},
		{`{"title":"x","task":"x","kind":"tests"}`, "Reasoning: medium.", "medium"},
		{`{"title":"x","task":"x","kind":"tests","size":"large"}`, "Reasoning: high.", "high"},
		{`{"title":"x","task":"x","kind":"tests","size":"small","important":true}`, "Reasoning: high.", "high"},
		// Another agent than the pick thinks as the task says, too.
		{`{"title":"x","task":"x","kind":"tests","size":"large","agent":"claude","reason":"it knows this"}`, "Reasoning: high.", "high"},
	} {
		l := picking(t)
		p := l.starts(tc.thread, tc.shown)
		if p.effort != tc.effort {
			t.Errorf("%s: %s thinks at %q, want %q", tc.thread, p.Key, p.effort, tc.effort)
		}
		if lead := l.panes[0]; lead.effort != "" {
			t.Errorf("the lead's own tile was told %q", lead.effort)
		}
	}
}

// The lead may ask for ultracode. Only Claude Code gets it, and the plan says
// what it costs. Another agent thinks as the task says, and the plan says why.
func TestUltracodeOnlyForClaudeCode(t *testing.T) {
	l := picking(t)
	p := l.starts(`{"title":"x","task":"x","kind":"large change","size":"large","ultracode":true,"agent":"claude","reason":"a big change"}`,
		"Reasoning: ultracode, at xhigh.", "much more of your plan")
	if p.Key != "claude" || p.effort != provider.Ultracode {
		t.Fatalf("%s thinks at %q", p.Key, p.effort)
	}

	l = picking(t)
	p = l.starts(`{"title":"x","task":"x","kind":"tests","size":"large","ultracode":true}`,
		"Reasoning: high.", "which only Claude Code has")
	if p.Key != "codex" || p.effort != "high" {
		t.Fatalf("%s thinks at %q", p.Key, p.effort)
	}
}

// Antigravity only takes a level where it offers that choice, and the plan says
// so. Here it can't start without a copy of its own, so another agent gets the
// thread, at the same level.
func TestThePlanSaysWhereALevelMayNotBeTaken(t *testing.T) {
	l := picking(t)
	p := l.starts(`{"title":"x","task":"x","kind":"web research","agent":"antigravity","reason":"it searches well"}`,
		"Reasoning: medium, if Antigravity offers that choice.")
	if p.effort != "medium" {
		t.Fatalf("%s thinks at %q", p.Key, p.effort)
	}
}

// What each agent is told, also for a task that was saved before tasks had a
// level: then only Codex gets medium, as before.
func TestEffortOf(t *testing.T) {
	find := func(key string) agents.Agent {
		ag, ok := agents.Find(key)
		if !ok {
			t.Fatal(key)
		}
		return ag
	}
	claude, codex, agy := find("claude"), find("codex"), find("antigravity")
	none := agents.Agent{Key: "other"}
	for _, tc := range []struct {
		ag   agents.Agent
		task crew.Task
		want string
	}{
		{claude, crew.Task{Effort: "low"}, "low"},
		{claude, crew.Task{Effort: "high", Ultracode: true}, provider.Ultracode},
		{codex, crew.Task{Effort: "high", Ultracode: true}, "high"},
		{agy, crew.Task{Effort: "medium", Ultracode: true}, "medium"},
		{none, crew.Task{Effort: "high", Ultracode: true}, ""},
		{codex, crew.Task{}, "medium"},
		{claude, crew.Task{}, ""},
		{agy, crew.Task{}, ""},
	} {
		if got := effortOf(tc.ag, tc.task); got != tc.want {
			t.Errorf("%s, %+v: %q, want %q", tc.ag.Key, tc.task, got, tc.want)
		}
	}
}
