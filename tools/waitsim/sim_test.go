package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestOddCases(t *testing.T) {
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if w := c.play(""); w.broken != "" {
				t.Errorf("%s\n%s", w.broken, strings.Join(w.log, "\n"))
			}
		})
	}
}

func TestRandomWorlds(t *testing.T) {
	if s := many(1, 1000, ""); s.bad > 0 {
		t.Errorf("%s\nrun it with -seed to see what happens", s)
	}
}

// A simulation that notices nothing would prove nothing.
func TestEveryRuleIsNeeded(t *testing.T) {
	if n := breakAll(os.Stdout, 100); n > 0 {
		t.Errorf("%d rules can be switched off without anyone noticing", n)
	}
}

func TestNoTwoTasksWaitForEachOther(t *testing.T) {
	b := newBook("claude", Clock{})
	if err := b.Add(Task{ID: "A", After: []string{"B"}}); err == nil {
		t.Error("a task can wait for one that does not exist yet")
	}
	if err := b.Add(Task{ID: "A"}); err != nil {
		t.Error(err)
	}
	if err := b.Add(Task{ID: "A"}); err == nil {
		t.Error("two tasks have the same name")
	}
}

// The person can start a task without the one that did not get done.
func TestGoOnWithoutTheFirst(t *testing.T) {
	b := newBook("claude", Clock{})
	_ = b.Add(Task{ID: "A", Plans: []string{"claude"}})
	_ = b.Add(Task{ID: "B", Plans: []string{"claude"}, After: []string{"A"}})
	b.Tick(Clock{1, 1, 1})
	b.Look("claude", 1, Free, 0, false, Clock{1, 1, 1})
	b.Tick(Clock{1, 1, 1})
	b.Stop("A")
	b.Tick(Clock{2, 2, 2})
	if s := b.task("B").State; s != Paused {
		t.Fatalf("B is %s", s)
	}
	b.GoOn("B")
	do := b.Tick(Clock{3, 3, 3})
	if !slices.ContainsFunc(do, func(a Action) bool { return a.Do == "start" && a.Task == "B" }) {
		t.Errorf("B did not start: %v", do)
	}
}

// Messages that come too late change nothing.
func TestLateMessages(t *testing.T) {
	b := newBook("claude", Clock{})
	_ = b.Add(Task{ID: "A", Plans: []string{"claude"}})
	b.Tick(Clock{1, 1, 1})
	b.Look("claude", 1, Free, 0, false, Clock{1, 1, 1})
	b.Tick(Clock{1, 1, 1})
	b.Began("A", 1)
	b.Stop("A")
	b.Hit("A", 1, "claude", 100, Clock{2, 2, 2})
	b.Ended("A", 1, "")
	b.Look("claude", 1, Free, 0, false, Clock{3, 3, 3})
	b.Reported(0, true, "", 0, Clock{3, 3, 3})
	if s := b.task("A").State; s != Stopped {
		t.Errorf("a stopped task is %s after a late message", s)
	}
}

// A question is only about what is known. The first refusal had no time, the
// second one has.
func TestANewTimeEndsTheQuestion(t *testing.T) {
	b, at := started(t, "A", "B")
	b.Hit("A", 1, "claude", noTime, at(50))
	do := b.Tick(at(50))
	b.Look("claude", do[0].Number, Maybe, noTime, false, at(51))
	if g := b.gate("claude"); g.Asks != asksTime {
		t.Fatalf("it asks %q", g.Asks)
	}
	b.Hit("B", 1, "claude", 300, at(52))
	if g := b.gate("claude"); g.Asks != "" || g.Until != 302 {
		t.Errorf("it still asks %q, and waits until %d", g.Asks, g.Until)
	}
}

// The answer to a look that was given up is not the answer to the next one.
func TestLateLook(t *testing.T) {
	b, at := started(t, "A")
	b.Hit("A", 1, "claude", 100, at(50))
	old := b.Tick(at(102))[0].Number
	b.Tick(at(108))
	do := b.Tick(at(114))
	if len(do) != 1 || do[0].Do != "look" || do[0].Number == old {
		t.Fatalf("no second look: %v", do)
	}
	b.Look("claude", old, Free, 0, false, at(115))
	if do := b.Tick(at(115)); len(do) > 0 {
		t.Errorf("the old answer counted: %v", do)
	}
}

// Only the question about a long wait allows a long wait.
func TestAnotherYesIsNoYesToALongWait(t *testing.T) {
	b, at := started(t, "A")
	b.Hit("A", 1, "claude", noTime, at(50))
	b.Look("claude", b.Tick(at(50))[0].Number, Maybe, noTime, false, at(51))
	b.Yes("claude", at(52))
	n := b.Tick(at(52))[0].Number
	b.Hit("A", n, "claude", 6000, at(54))
	if g := b.gate("claude"); g.Asks != asksFar {
		t.Errorf("it asks %q", g.Asks)
	}
}

// One yes in a new window also answers what a plan had asked before.
func TestOneYesForEverything(t *testing.T) {
	b, at := started(t, "A")
	b.Hit("A", 1, "claude", noTime, at(50))
	b.Look("claude", b.Tick(at(50))[0].Number, Maybe, noTime, false, at(51))
	b.Reopen(at(60))
	b.Resume(at(61))
	if do := b.Tick(at(61)); len(do) != 1 || do[0].Do != "look" {
		t.Errorf("it does %v and asks %q", do, b.gate("claude").Asks)
	}
}

// started is a book in which these tasks work and have an answer.
func started(t *testing.T, ids ...string) (*Book, func(int) Clock) {
	at := func(m int) Clock { return Clock{m, m, m} }
	b := newBook("codex", at(0))
	for _, id := range ids {
		if err := b.Add(Task{ID: id, Plans: []string{"claude"}, Group: "g"}); err != nil {
			t.Fatal(err)
		}
	}
	b.Look("claude", b.Tick(at(1))[0].Number, Free, 0, false, at(1))
	for _, a := range b.Tick(at(1)) {
		b.Answered(a.Task, a.Number)
	}
	return b, at
}
