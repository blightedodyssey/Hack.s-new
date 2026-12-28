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
	b.reads("Send the orchestrator back once more?", "It announced work again, but started no thread.", "Ctrl+] m changes the model")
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
	b.turn(o, "I've started one thread for this.")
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
	b.turn(o, "I'll start the review when it has answered.")
	if back() != 1 || len(o.asks) != 0 {
		t.Fatal("it was sent back although it wrote to a thread")
	}

	// Nor after a no.
	back = b.ask("Do more")
	b.say(o, provider.TurnStarted{})
	b.call(o, "start_threads", one("More", "haiku"))
	b.answer(o, "n")
	b.turn(o, "Okay. Then I'll do it with one thread.")
	if back() != 0 {
		t.Error("it was sent back after the person said no")
	}
}

// Where the person has the next word, harness keeps out of it.
func TestNotSentBack(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	c := b.pane("claude")
	for name, end := range map[string]func(){
		"a question":        func() { b.turn(o, "Which file do you mean? I'll start a thread then.") },
		"a plain answer":    func() { b.turn(o, "They are fine.") },
		"a stop":            func() { b.keys("esc"); b.turnEnds(o, provider.TurnEnded{Interrupted: true}) },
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
		if o.state == working {
			b.turn(o, "Fine.")
		}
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
