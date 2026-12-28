package ui

import (
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

const announced = "I'll start two threads now."

// ask lets the person write to the orchestrator, and reports how often harness
// has sent its answer back since.
func (b *orchestra) ask(text string) (back func() int) {
	b.Helper()
	b.goTo(b.orch)
	b.write(text)
	b.keys("enter")
	n := strings.Count(b.told(b.orch), "Do now what you announced")
	return func() int { return strings.Count(b.told(b.orch), "Do now what you announced") - n }
}

// An answer that only announces work goes back once, where the person can see
// it. After that the person decides.
func TestAnEmptyPromise(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	back := b.ask("Improve the notes")
	b.turn(o, announced)
	if back() != 1 || o.state != working {
		t.Fatalf("sent back %d times:\n%s", back(), b.told(o))
	}
	b.reads("harness sent this back:", "The answer above announces work, but no thread was started.")
	has(t, b.told(o), "Your last answer announces work", "- ChatGPT: ready for threads", "This is from harness, not from the person.")
	b.turn(o, "Yes! "+announced)
	b.reads("Send the orchestrator back once more?", "It announced work again, but started no thread.", "Ctrl+] m shows the model")
	if back() != 1 || o.state != ready {
		t.Fatalf("sent back %d times without a word from the person", back())
	}
	b.answer(o, "y")
	if back() != 2 || len(o.asks) != 0 {
		t.Fatalf("sent back %d times after a yes", back())
	}
	b.turn(o, announced)
	b.answer(o, "n")
	if back() != 2 || o.state != ready || len(o.asks) != 0 {
		t.Fatalf("sent back %d times after a no", back())
	}
	// Each message of the person counts by itself.
	back = b.ask("And now?")
	b.turn(o, "On it.")
	if back() != 1 {
		t.Error("the next empty promise went unnoticed")
	}
	b.turn(o, "You only wanted a plan, so I started nothing.")
	b.reads("No thread was started.")
	if len(o.asks) != 0 || o.state != ready {
		t.Error("harness asked although it explained itself")
	}
}

// What it does is what counts, and not how it talks about it.
func TestAPromiseThatIsKept(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	back := b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	t1 := b.start(o, "Improve them", "haiku")
	b.turn(o, announced)
	if back() != 0 || o.state != ready {
		t.Fatal("it was sent back although it started a thread")
	}
	// While that works, only what is about more threads counts.
	b.ask("How is it going?")
	b.turn(o, "It is running. I'll look at the result next.")
	if back() != 0 {
		t.Fatal("it was sent back for what it does later")
	}
	b.turn(t1, "Done.")
	b.turn(o, "t1 is done. I'll have ChatGPT review it.")
	if back() != 1 {
		t.Fatal("an empty promise after a report went unnoticed")
	}
	b.say(o, provider.TurnStarted{})
	b.call(o, "message_thread", `{"thread":"t1","text":"Say more."}`)
	b.turn(o, announced)
	if back() != 1 || len(o.asks) != 0 {
		t.Fatal("it was sent back although it wrote to a thread")
	}

	b.turn(t1, "More.")
	b.turn(o, "It said more.")

	// Nor after a no, to new threads or to one that the person has stopped.
	back = b.ask("Do more")
	b.say(o, provider.TurnStarted{})
	b.call(o, "start_threads", one("More", "haiku"))
	b.answer(o, "n")
	b.turn(o, announced)
	if back() != 0 || len(o.queue) != 0 {
		t.Error("it was sent back after the person said no")
	}
	b.goTo(t1)
	b.write("Wait")
	b.keys("enter")
	b.keys("esc")
	b.say(t1, provider.TurnEnded{Interrupted: true})
	back = b.ask("Go on")
	b.say(o, provider.TurnStarted{})
	b.call(o, "message_thread", `{"thread":"t1","text":"Go on."}`)
	b.answer(o, "n")
	b.turn(o, announced)
	if back() != 0 || len(o.queue) != 0 {
		t.Error("it was sent back after the person said that t1 stays as it is")
	}
}

// Where the person has the next word, harness keeps out of it.
func TestNotSentBack(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	c := b.pane("claude")
	for name, end := range map[string]func(){
		"a question":     func() { b.turn(o, "Which file do you mean? I'll start a thread then.") },
		"a plain answer": func() { b.turn(o, "They are fine.") },
		"a stop":         func() { b.keys("esc"); b.turnEnds(o, provider.TurnEnded{Interrupted: true}) },
		"a late stop": func() {
			b.say(o, provider.TurnStarted{}, provider.TextDone{ID: "late", Text: announced})
			b.keys("esc")
			b.say(o, provider.TurnEnded{})
		},
		"an error":          func() { b.turnEnds(o, provider.TurnEnded{Err: "Overloaded"}) },
		"a waiting message": func() { b.write("Wait"); b.keys("enter"); b.turnEnds(o, provider.TurnEnded{}) },
		"another agent":     func() { b.turn(o, "Fine."); b.turn(c, announced) },
		"all stopped":       func() { b.haltAll(); b.turnEnds(o, provider.TurnEnded{}) },
	} {
		back := b.ask("Look at the notes")
		end()
		if back() != 0 || strings.Contains(b.told(c), "Do now what you announced") {
			t.Errorf("%s: it was sent back", name)
		}
		for range 2 { // what still waits would come now
			if o.state != working {
				b.ask("And?")
			}
			b.turn(o, "Fine.")
		}
		if back() != 0 {
			t.Errorf("%s: it was sent back later", name)
		}
	}
}

// Once there is something newer, harness leaves the earlier answer alone.
func TestAnOlderAnswer(t *testing.T) {
	twice := func(b *orchestra) {
		b.turn(b.orch, announced)
		b.turn(b.orch, announced)
		if len(b.orch.asks) != 1 {
			b.Fatalf("%d questions are open", len(b.orch.asks))
		}
	}
	writes := func(b *orchestra, text string) {
		b.goTo(b.orch)
		b.write(text)
		b.keys("enter")
	}
	// It has a thread at work, and announces another one twice.
	another := func(b *orchestra) *pane {
		b.say(b.orch, provider.TurnStarted{})
		t1 := b.start(b.orch, "Improve them", "haiku")
		b.turn(b.orch, "Started.")
		b.ask("And the docs?")
		twice(b)
		return t1
	}
	for name, c := range map[string]struct {
		do   func(b *orchestra)
		back int
	}{
		"the person writes": {func(b *orchestra) {
			twice(b)
			writes(b, "What do the notes say?")
			b.turn(b.orch, "One line.")
		}, 1},
		"the person writes, and it announces work again": {func(b *orchestra) {
			twice(b)
			writes(b, "Then do the docs")
			b.turn(b.orch, announced)
			b.turn(b.orch, "I only planned.")
		}, 2},
		"the person agrees in words": {func(b *orchestra) {
			twice(b)
			writes(b, "Yes, go")
			b.start(b.orch, "Docs", "haiku") // its card is the first one
			b.turn(b.orch, "Started one thread.")
		}, 1},
		"Esc": {func(b *orchestra) {
			twice(b)
			b.keys("esc")
			b.reads("You said no: send the orchestrator back")
			if b.keys("ctrl+]", "n"); b.orch.state != starting {
				t.Errorf("no new conversation: %s", b.flashText)
			}
			b.ready(b.orch)
		}, 1},
		"a stop while a thread works": {func(b *orchestra) {
			another(b)
			b.keys("ctrl+]", "s")
			if len(b.orch.asks) != 0 {
				t.Error("the question is still there after a stop")
			}
			writes(b, "What do the notes say?")
			b.turn(b.orch, "One line.")
		}, 1},
		"a stop of everything": {func(b *orchestra) {
			another(b)
			b.keys("ctrl+]", "!")
		}, 1},
		"a report": {func(b *orchestra) {
			b.turn(another(b), "Done.")
			b.turn(b.orch, "t1 is done.")
		}, 1},
		"a report in line": {func(b *orchestra) {
			b.say(b.orch, provider.TurnStarted{})
			t1 := b.start(b.orch, "Improve them", "haiku")
			b.turn(b.orch, "Started.")
			b.ask("How is it going?")
			b.turn(t1, "Done.")
			b.turn(b.orch, "It is running. I'll start a review next.")
			b.turn(b.orch, "It is done.")
		}, 0},
		"a report that waits for the person": {func(b *orchestra) {
			b.say(b.orch, provider.TurnStarted{})
			t1 := b.start(b.orch, "Improve them", "haiku")
			b.turn(b.orch, "Started.")
			b.ask("And the docs?")
			b.turn(b.orch, announced)
			b.alone = maxAlone
			b.turn(t1, "Done.")
			b.turn(b.orch, announced)
			b.reads("Let the agents go on by themselves?")
			b.answer(b.orch, "y")
			b.turn(b.orch, "It is done.")
		}, 1},
		"words about a thread that is there": {func(b *orchestra) {
			b.say(b.orch, provider.TurnStarted{})
			t1 := b.start(b.orch, "Improve the docs", "haiku")
			b.turn(b.orch, "Started.")
			b.turn(t1, "Done.")
			b.turn(b.orch, "I started “Improve the docs” for this, and it worked.")
			b.ask("And t1?")
			b.turn(b.orch, "I started t1 for this, and it worked.")
		}, 0},
		"the limit": {func(b *orchestra) {
			b.alone = maxAlone
			b.turn(b.orch, announced)
			writes(b, "Something else")
			b.turn(b.orch, "Fine.")
			if len(b.orch.asks) == 1 {
				b.answer(b.orch, "y")
			}
		}, 0},
		"a no to going on by themselves": {func(b *orchestra) {
			b.say(b.orch, provider.TurnStarted{})
			b.goOn() // for a message between two others
			b.answer(b.orch, "n")
			b.turn(b.orch, announced)
		}, 0},
		"a question whether they may go on": {func(b *orchestra) {
			b.say(b.orch, provider.TurnStarted{})
			b.goOn()
			b.turn(b.orch, announced)
			b.answer(b.orch, "y")
		}, 0},
		"a new start of the tool": {func(b *orchestra) {
			b.say(b.orch, provider.TurnStarted{}, provider.TextDone{ID: "x", Text: announced}, provider.Renew{Why: "It starts again."}, provider.TurnEnded{})
			writes(b, "Never mind")
			b.ready(b.orch)
			b.turn(b.orch, "Okay.")
		}, 0},
	} {
		b := orchestraFor(t, 200, 58)
		back := b.ask("Improve the notes")
		n := strings.Count(b.told(b.orch), "Do now what you announced")
		s := b.orch.sess
		c.do(b)
		got := strings.Count(s.(*puppet).told(), "Do now what you announced") - n
		if s != b.orch.sess {
			got += back() + n
		}
		if got != c.back || len(b.orch.asks) != 0 || len(b.orch.queue) != 0 {
			t.Errorf("%s: sent back %d times, want %d; %d questions, %d in line", name, got, c.back, len(b.orch.asks), len(b.orch.queue))
		}
	}
}

// After a stop that came too late for the turn, reports don't wake it either.
func TestALateStopHolds(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	t1 := b.start(o, "Improve them", "haiku")
	b.goTo(o)
	b.keys("esc")
	b.say(o, provider.TurnEnded{})
	b.turn(t1, "Done.")
	if o.state == working {
		t.Fatal("the report woke it")
	}
	b.ask("What now?")
	has(t, b.told(o), "A report from t1")
}

// When the person lets it start threads without a card, only an answer that
// says it in so many words goes back. A summary must not start any.
func TestWithoutACardInBetween(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	b.call(o, "start_threads", one("Improve them", "haiku"))
	b.answer(o, "s")
	t1 := b.pane("t1")
	b.ready(t1)
	b.turn(o, "Started.")
	b.turn(t1, "Done.")
	b.turn(o, "It is done.")
	back := b.ask("And?")
	b.turn(o, "Thread 1: the notes are better now. It is worth keeping.\n\nNext I'd look at the docs.")
	if back() != 0 {
		t.Error("a summary was sent back")
	}
	b.ask("Do the docs")
	b.turn(o, "On it.")
	if back() != 0 {
		t.Error("it was sent back for what may be no promise")
	}
	b.ask("With a thread")
	b.turn(o, "I'll start a thread for the docs.")
	if back() != 1 {
		t.Error("an empty promise went unnoticed")
	}
}

// Some say what they do before a last step, and nothing after it.
func TestAPromiseBeforeTheLastStep(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	back := b.ask("Improve the notes")
	b.say(b.orch, provider.TurnStarted{}, provider.TextDone{ID: "x", Text: announced},
		provider.ToolStarted{ID: "y", Title: "Look at the threads"}, provider.ToolDone{ID: "y", OK: true}, provider.TurnEnded{})
	if back() != 1 {
		t.Error("it went unnoticed")
	}
}

// turnEnds ends a turn in which the orchestrator only announced something.
func (b *orchestra) turnEnds(p *pane, e provider.TurnEnded) {
	b.Helper()
	b.say(p, provider.TurnStarted{}, provider.TextDone{ID: "words", Text: announced}, e)
}

// A question whether to start only delays the card that asks the same. But
// when no card would come, it is the only question there is.
func TestAskingWhetherToStart(t *testing.T) {
	const ask = "Thread 1: the notes, on Haiku\nThread 2: the docs, on ChatGPT\n\nStart when?"
	b := orchestraFor(t, 200, 58)
	back := b.ask("Improve the notes")
	b.turn(b.orch, ask)
	if back() != 1 {
		t.Error("it was not sent back")
	}
	b.turn(b.orch, "I'm waiting for your word.")
	b.orch.may = true
	back = b.ask("Improve the notes")
	b.turn(b.orch, ask)
	if back() != 0 {
		t.Error("harness answered a question that is the person's")
	}
}

// Sending back counts as a message between agents, so it can't go on for
// ever. After a no to the agents going on, it is dropped.
func TestSendingBackHasTheSameLimit(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	back := b.ask("Improve the notes")
	b.alone = maxAlone
	b.turn(o, announced)
	b.reads("Let the agents go on by themselves?")
	if back() != 0 {
		t.Fatal("it was sent back past the limit")
	}
	b.answer(o, "n")
	if back() != 0 || len(o.queue) != 0 || len(o.untold) != 0 {
		t.Errorf("it still waits: %d in line, news %q", len(o.queue), o.untold)
	}
}
