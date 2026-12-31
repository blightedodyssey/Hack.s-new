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
