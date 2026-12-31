package crew

import (
	"slices"
	"strings"
	"testing"
)

// The person's yes in a mode begins its tasks at once. Nobody else hears of them,
// and the lead can't write to them or stop them.
func TestTasksOfAMode(t *testing.T) {
	b := start(t, Limits{Working: 1, Tasks: 1, Depth: 1, Alone: 30})
	got := b.Give([]Wish{{Title: "left", Text: "a", Agent: "claude", Mode: "showdown", Apart: true}, {Title: "right", Text: "a", Agent: "codex", Mode: "showdown", Apart: true}})
	if !slices.Equal(got, []int{1, 2}) {
		t.Fatal(got)
	}
	b.is("give t1 task: a")
	if err := b.StopTask(b.turn(Lead), "t1"); err == nil {
		t.Error("the lead can stop it")
	}
	if _, err := b.Tell(b.turn(Lead), "t1", "hi"); err == nil {
		t.Error("the lead can write to it")
	}
	b.give("t1", "a")
	b.ends("t1", Done, "well")
	b.states(Finished, Ready)
	b.is("give t2 task: a")
	b.give("t2", "a")
	b.ends("t2", Failed, "no")
	b.states(Finished, Broken)
	if m := b.Mail(Lead); slices.ContainsFunc(m, func(m Mail) bool { return m.Kind == Report }) {
		t.Errorf("the lead got a report: %+v", m)
	}

	saved := b.Save()
	c, _, err := Load(saved, b.limits)
	if err != nil {
		t.Fatal(err)
	}
	if x, _ := c.Task(1); !x.Apart || x.Mode != "showdown" || c.State(1) != Finished {
		t.Errorf("%+v", x)
	}
	saved.Tasks[0].Mode = ""
	if _, _, err := Load(saved, b.limits); err == nil || !strings.Contains(err.Error(), "no task of a mode") {
		t.Error(err)
	}
}

// Agents can't set their own tasks apart.
func TestOnlyAModeSetsApart(t *testing.T) {
	b := start(t, usual)
	if _, _, err := b.Propose(b.turn(Lead), []Wish{{Title: "a", Text: "a", Agent: "claude", Apart: true}}, false); err != nil {
		t.Fatal(err)
	}
	if x, _ := b.Task(1); x.Apart {
		t.Error("it is apart")
	}
}

// A task that is parked with its question gives its place to the next one, and
// needs none to go on.
func TestAParkedTaskGivesItsPlace(t *testing.T) {
	b := start(t, Limits{Working: 1, Tasks: 1, Depth: 1, Alone: 30})
	b.ends("tile", Done, "")
	b.Give([]Wish{{Title: "a", Text: "a", Agent: "claude", Mode: "night-shift", Apart: true}, {Title: "b", Text: "b", Agent: "claude", Mode: "night-shift", Apart: true}})
	b.give("t1", "a")
	b.is()
	b.Park("t1", true)
	b.is("give t2 task: b")
	b.give("t2", "b")
	b.Park("t1", false)
	b.ends("t2", Failed, "no")
	b.is()
	b.ends("t1", Done, "well")
	b.states(Finished, Broken)

	// Its tests failed, although its turn ended well. So it can be tried again.
	if !b.Retry(1, "codex", "") {
		t.Error("no second try")
	}
}

// What a mode began takes nothing from the threads that the lead can have.
func TestTasksOfAModeDontCount(t *testing.T) {
	b := start(t, Limits{Working: 1, Tasks: 1, Depth: 1, Alone: 30})
	b.Give([]Wish{{Title: "a", Text: "a", Agent: "claude", Mode: "night-shift", Apart: true}, {Title: "b", Text: "b", Agent: "claude", Mode: "night-shift", Apart: true}})
	if _, _, err := b.Propose(b.turn(Lead), []Wish{{Title: "c", Text: "c", Agent: "claude"}}, true); err != nil {
		t.Error(err)
	}
	if _, _, err := b.Propose(b.turn(Lead), []Wish{{Title: "d", Text: "d", Agent: "claude"}}, true); err == nil {
		t.Error("it can have more than its own limit")
	}
}
