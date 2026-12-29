package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// look is one step in which the orchestrator only looks at something.
func (b *orchestra) look(p *pane) {
	b.Helper()
	b.calls++
	id := fmt.Sprint("look", b.calls)
	b.say(p, provider.ToolStarted{ID: id, Title: "Read notes.txt"}, provider.ToolDone{ID: id, OK: true, Output: "one"})
}

// sent is what an agent was told, one line for each thing.
func (b *orchestra) sent(p *pane) (lines []string) {
	for _, l := range strings.Split(b.told(p), "\n") {
		for _, k := range []string{"send ", "interrupt", "This is from Border-line"} {
			if strings.HasPrefix(l, k) {
				lines = append(lines, l)
			}
		}
	}
	return lines
}

const (
	limitHit  = "Border-line ended your turn, because you have only looked at files so far."
	hasLooked = "Border-line cut in: It has only looked at files so far, and has given no work to a thread."
	goingOn   = "Let the orchestrator go on looking?"
	goesInNow = "Border-line ended this turn, so that your message goes in now."
)

// What the person writes to an orchestrator at work goes in at once. It is
// told that the earlier message still counts, and what others sent stays.
func TestTheOrchestratorHearsThePerson(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Look at the notes")
	b.say(o, provider.TurnStarted{}, provider.ToolStarted{ID: "x", Title: "Read notes.txt"})
	stops := strings.Count(b.told(o), "interrupt")
	b.ask("Give it to Codex")
	if n := strings.Count(b.told(o), "interrupt") - stops; n != 1 {
		t.Fatalf("%d stops were sent:\n%s", n, b.told(o))
	}
	hasNot(t, b.told(o), "Give it to Codex")
	b.ask("And be quick") // a second one needs no second stop
	b.say(o, provider.TurnEnded{Interrupted: true})
	if n := strings.Count(b.told(o), "interrupt") - stops; n != 1 {
		t.Fatalf("%d stops were sent:\n%s", n, b.told(o))
	}
	// Both go in together, so none of them waits for another turn.
	has(t, b.told(o), "Give it to Codex\n\nAnd be quick", "What they asked before still counts, unless this message changes it.")
	hasNot(t, b.told(o), "once more")
	b.reads(goesInNow)
	if s := b.screen(); strings.Contains(s, "Stopped.") || o.rest != active || o.state != working {
		t.Errorf("it rests (%v, %v):\n%s", o.rest, o.state, s)
	}
	if len(o.queue) != 0 {
		t.Errorf("%d in line", len(o.queue))
	}
}

// Claude Code can forget a prompt that is stopped before it has taken it in. So
// what a turn was about goes in once more, when nothing came of it yet.
func TestATurnThatHadHardlyBegun(t *testing.T) {
	cut := provider.TurnEnded{Interrupted: true}
	count := func(b *orchestra, s string) int { return strings.Count(b.told(b.orch), s) }
	report := func(t *testing.T) (*orchestra, *pane) {
		b := orchestraFor(t, 200, 58)
		b.ask("Improve the notes")
		b.say(b.orch, provider.TurnStarted{})
		t1 := b.start(b.orch, "Improve them", "haiku")
		b.turn(b.orch, "Started.")
		b.orch.leave("some news")
		b.turn(t1, "I made them better.")
		b.say(b.orch, provider.TurnStarted{})
		if count(b, "I made them better.") != 1 || count(b, "some news") != 1 {
			t.Fatalf("no report:\n%s", b.told(b.orch))
		}
		return b, b.orch
	}
	t.Run("messages", func(t *testing.T) {
		b := orchestraFor(t, 200, 58)
		o := b.orch
		b.ask("Look at the notes")
		b.ask("Give it to Codex")
		b.say(o, cut)
		has(t, b.told(o), "Look at the notes\n\nGive it to Codex", "is in here once more")
		b.ask("And be quick") // it goes on like that
		b.say(o, cut)
		has(t, b.told(o), "Look at the notes\n\nGive it to Codex\n\nAnd be quick")
		if n := count(b, "is in here once more"); n != 3 {
			// Once in the second prompt, and in the third with what went with the second.
			t.Errorf("said %d times", n)
		}
	})
	t.Run("a report", func(t *testing.T) {
		b, o := report(t)
		b.ask("What now?")
		b.say(o, cut)
		if count(b, "I made them better.") != 2 || count(b, "some news") != 2 || count(b, "What now?") != 1 || count(b, "That is all from Border-line.") != 1 {
			t.Errorf("it is not in there again:\n%s", b.told(o))
		}
	})
	t.Run("a report that was taken in", func(t *testing.T) {
		b, o := report(t)
		b.say(o, provider.Text{ID: "x", Delta: "Good"})
		b.ask("What now?")
		b.say(o, cut)
		if count(b, "I made them better.") != 1 || count(b, "some news") != 1 {
			t.Errorf("it is in there twice:\n%s", b.told(o))
		}
	})
	t.Run("a report, and Esc", func(t *testing.T) {
		b, o := report(t)
		b.goTo(o)
		b.keys("esc")
		b.say(o, cut, provider.TurnStarted{}, cut)
		b.ask("What now?")
		if count(b, "I made them better.") != 2 || count(b, "some news") != 2 {
			t.Errorf("it is not in there again, or twice:\n%s", b.told(o))
		}
	})
	t.Run("an answer that was sent back", func(t *testing.T) {
		b := orchestraFor(t, 200, 58)
		o := b.orch
		back := b.ask("Improve the notes")
		b.turn(o, announced)
		b.ask("Leave it")
		b.say(o, cut)
		if n := count(b, "Your last answer announces work"); n != 1 || back() != 1 {
			t.Errorf("it is sent back %d times:\n%s", n, b.told(o))
		}
		b.turn(o, announced) // the same with Esc
		b.keys("esc")
		b.say(o, cut)
		b.ask("Leave it")
		if n := count(b, "Your last answer announces work"); n != 2 || back() != 2 {
			t.Errorf("it is sent back %d times:\n%s", n, b.told(o))
		}
	})
}

// When the tool does not end the turn, the next message asks for it again.
func TestAskingAgainToEnd(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Look at the notes")
	b.say(o, provider.TurnStarted{}, provider.Text{ID: "x", Delta: "I"})
	b.ask("one")
	b.later(stopWait)
	b.ask("two")
	if n := strings.Count(b.told(o), "interrupt"); n != 2 {
		t.Errorf("%d stops", n)
	}
	b.say(o, provider.TurnEnded{Interrupted: true})
	has(t, b.told(o), "one\n\ntwo")
}

// What it wants to start while its turn ends is not done, because it would never
// hear of that.
func TestCallsWhileItIsCutOff(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	b.call(o, "start_threads", one("Improve them", "haiku"))
	b.answer(o, "s")
	b.ask("Stop, don't start anything else")
	n := len(b.panes)
	has(t, b.result(o, b.call(o, "start_threads", one("Improve more", "haiku"))), "Border-line did not do this")
	has(t, b.result(o, b.call(o, "message_thread", `{"thread":"t1","text":"more"}`)), "Border-line did not do this")
	has(t, b.result(o, b.call(o, "read_thread", `{}`)), "t1")
	if len(b.panes) != n {
		t.Error("a thread was started")
	}
}

// Only the orchestrator is cut off. Other agents may be in the middle of a change.
func TestOthersFinishFirst(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	t1 := b.start(o, "Improve them", "haiku")
	b.turn(o, "Started.")
	b.say(t1, provider.TurnStarted{})
	for _, p := range []*pane{t1, b.pane("codex")} {
		b.goTo(p)
		b.write("one")
		b.keys("enter")
		b.say(p, provider.TurnStarted{})
		b.write("two")
		b.keys("enter")
		if strings.Contains(b.told(p), "interrupt") || len(p.queue) == 0 {
			t.Errorf("%s: %d in line, told:\n%s", p.tag(), len(p.queue), b.told(p))
		}
		b.write("three") // and each of them gets a turn of its own
		b.keys("enter")
		waits := len(p.queue)
		b.say(p, provider.TurnEnded{})
		if len(p.queue) != waits-1 || strings.Contains(b.told(p), "three") {
			t.Errorf("%s: %d in line, before %d, told:\n%s", p.tag(), len(p.queue), waits, b.told(p))
		}
	}
}

// The turn can end by itself while the stop is on its way.
func TestTheTurnWasOver(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Look at the notes")
	b.say(o, provider.TurnStarted{})
	b.ask("Give it to Codex")
	b.say(o, provider.TextDone{ID: "x", Text: "They are fine."}, provider.TurnEnded{})
	has(t, b.told(o), "Give it to Codex")
	hasNot(t, b.told(o), "What they asked before still counts")
	if s := b.screen(); strings.Contains(s, goesInNow) || strings.Contains(s, "Stopped.") {
		t.Errorf("it says that something was ended:\n%s", s)
	}
	b.turn(o, "Fine.")
	if o.state != ready || (o.cut.turn || o.cut.stop) {
		t.Errorf("state %v, %+v", o.state, o.cut)
	}
}

// A message must not overtake the stop, or the stop would end its turn.
func TestTheStopGoesFirst(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	for _, e := range []provider.TurnEnded{{Interrupted: true}, {}} {
		b.ask("Look at the notes")
		b.say(o, provider.TurnStarted{})
		o.queue = append(o.queue, message{shown: "now", text: "Now this"})
		n := strings.Count(b.told(o), "Now this")
		stop := b.cutIn(o)
		b.say(o, e)
		if strings.Count(b.told(o), "Now this") != n {
			t.Fatalf("%+v: it was sent before the stop:\n%s", e, b.told(o))
		}
		b.run(stop)
		lines := b.sent(o)
		if strings.Count(b.told(o), "Now this") != n+1 || len(lines) < 2 || lines[len(lines)-2] != "interrupt" {
			t.Errorf("%+v: %q", e, lines)
		}
		b.turn(o, "Fine.")
	}
}

// Esc still means stop, also when Border-line is about to end the turn for a
// message. The message is back in the prompt then.
func TestEscAfterCuttingIn(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Look at the notes")
	b.say(o, provider.TurnStarted{})
	b.ask("Give it to Codex")
	b.keys("esc")
	b.say(o, provider.TurnEnded{Interrupted: true})
	hasNot(t, b.told(o), "Give it to Codex")
	b.reads("Stopped.")
	if b.edit.String() != "Give it to Codex" || o.rest == active || o.cut.turn || o.cut.stop {
		t.Errorf("prompt %q, rest %v, %+v", b.edit.String(), o.rest, o.cut)
	}
}

// Esc also holds when the turn ends by itself before the stop arrives, and for
// every key that stops.
func TestEscComesTooLate(t *testing.T) {
	for _, keys := range [][]string{{"esc"}, {"ctrl+]", "!"}} {
		for _, e := range []provider.TurnEnded{{}, {Interrupted: true}} {
			b := orchestraFor(t, 200, 58)
			o := b.orch
			b.ask("Look at the notes")
			b.say(o, provider.TurnStarted{})
			b.ask("Give it to Codex")
			b.keys(keys...)
			b.say(o, e)
			hasNot(t, b.told(o), "Give it to Codex")
			if b.edit.String() != "Give it to Codex" || len(o.queue) != 0 || o.state != ready {
				t.Errorf("%v, %+v: prompt %q, %d in line", keys, e, b.edit.String(), len(o.queue))
			}
		}
	}
}

// When the tool ends or can't be stopped, the message is not lost.
func TestCuttingInFails(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Look at the notes")
	b.say(o, provider.TurnStarted{})
	o.sess.(*puppet).refuse = fmt.Errorf("no luck")
	b.ask("Give it to Codex")
	b.reads("It could not be stopped: no luck")
	if len(o.queue) != 1 || (o.cut.turn || o.cut.stop) {
		t.Fatalf("%d in line, %+v", len(o.queue), o.cut)
	}
	o.sess.(*puppet).refuse = nil
	b.say(o, provider.TurnEnded{})
	has(t, b.told(o), "Give it to Codex")

	b.ask("And now this")
	late := cutMsg{p: o, gen: o.gen, err: fmt.Errorf("too late")}
	b.do(eventsMsg{p: o, gen: o.gen, sess: o.sess, events: []provider.Event{provider.TurnEnded{Err: "gone"}, provider.Exited{Err: "gone"}}})
	b.do(late)
	b.screen()
	if strings.Contains(b.last.Plain(o.box), "too late") {
		t.Error("a stop for the tool that ended counts for the next one")
	}
	if (o.cut.turn || o.cut.stop) || b.edit.String() != "And now this" {
		t.Errorf("%+v, prompt %q", o.cut, b.edit.String())
	}
}

// Words at an open card are a message as well, and not an answer to the card.
// The card belongs to the turn that ends for them, so it goes away, without a
// word about that.
func TestCuttingInWithAnOpenCard(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	id := b.call(o, "start_threads", one("Improve them", "haiku"))
	b.reads("Start 1 thread?")
	n := len(b.panes)
	b.ask("Give it to Codex")
	has(t, b.told(o), "interrupt")
	b.say(o, provider.Closed{ID: id}, provider.TurnEnded{Interrupted: true})
	has(t, b.told(o), "Give it to Codex")
	b.reads(goesInNow)
	if s := b.screen(); strings.Contains(s, "no longer needs an answer") || len(o.asks) != 0 || len(b.panes) != n {
		t.Errorf("%d questions, %d tiles, before %d:\n%s", len(o.asks), len(b.panes), n, s)
	}
}

// An orchestrator that only looks at files is told to hand out work after a
// few of them. After that the person decides.
func TestOnlyAQuickLook(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	for range maxLooks {
		b.look(o)
	}
	hasNot(t, b.told(o), "interrupt")
	b.look(o)
	if n := strings.Count(b.told(o), "interrupt"); n != 1 {
		t.Fatalf("%d stops after %d looks", n, maxLooks+1)
	}
	b.look(o) // it can still say so until it has stopped
	b.say(o, provider.TurnEnded{Interrupted: true})
	b.reads(hasLooked)
	has(t, b.told(o), limitHit, "- Codex: ready for threads", "Hand out the work now, or answer.")
	if s := b.screen(); strings.Contains(s, "Stopped.") || strings.Contains(s, goesInNow) {
		t.Errorf("it says more than that:\n%s", s)
	}

	b.say(o, provider.TurnStarted{})
	for range maxLooks + 1 {
		b.look(o)
	}
	b.say(o, provider.TurnEnded{Interrupted: true})
	b.reads(goingOn, "It still only looks at files, and has given no work to a thread.")
	if n := strings.Count(b.told(o), limitHit); n != 1 || o.state != ready {
		t.Fatalf("told %d times, state %v", n, o.state)
	}
	b.answer(o, "y")
	has(t, b.told(o), "the person lets you go on looking")
	b.say(o, provider.TurnStarted{})
	for range 3 * maxLooks {
		b.look(o)
	}
	b.later(time.Hour)
	b.look(o)
	if n := strings.Count(b.told(o), "interrupt"); n != 2 {
		t.Errorf("%d stops, although the person said yes", n)
	}
	b.turn(o, "They are fine.")

	// Each message of the person counts by itself. A no leaves it at that.
	b.ask("Improve the docs")
	for range 2 {
		b.say(o, provider.TurnStarted{})
		for range maxLooks + 1 {
			b.look(o)
		}
		b.say(o, provider.TurnEnded{Interrupted: true})
	}
	n := len(b.sent(o))
	b.answer(o, "n")
	if len(o.asks) != 0 || len(b.sent(o)) != n || o.state != ready || len(o.queue) != 0 {
		t.Errorf("after a no: %d questions, %d in line, %v", len(o.asks), len(o.queue), b.sent(o)[n:])
	}
}

// Slow looks count by the time they take.
func TestAQuickLookIsShort(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	b.later(time.Hour) // it may think first
	b.look(o)
	b.later(maxLooking - time.Second)
	b.look(o)
	hasNot(t, b.told(o), "interrupt")
	b.later(time.Second)
	b.look(o)
	has(t, b.told(o), "interrupt")
}

// Work that was handed out, Border-line's own tools, helpers, and turns that are
// not about a message of the person are no reason to cut in.
func TestLooksThatDoNotCount(t *testing.T) {
	many := func(b *orchestra, p *pane) {
		for range 2 * maxLooks {
			b.look(p)
		}
	}
	for name, do := range map[string]func(b *orchestra, o *pane){
		"Border-line's own tools": func(b *orchestra, o *pane) {
			for i := range 2 * maxLooks {
				b.say(o, provider.ToolStarted{ID: fmt.Sprint("own", i), Title: "Look at the threads", Own: "read_thread"})
			}
		},
		"steps of a helper": func(b *orchestra, o *pane) {
			for i := range 2 * maxLooks {
				b.say(o, provider.ToolStarted{ID: fmt.Sprint("sub", i), Title: "Read notes.txt", Nested: true})
			}
		},
		"a step that says more about itself": func(b *orchestra, o *pane) {
			for range 2 * maxLooks {
				b.say(o, provider.ToolStarted{ID: "same", Title: "Read notes.txt"})
			}
		},
		"after it started a thread": func(b *orchestra, o *pane) {
			b.start(o, "Improve them", "haiku")
			many(b, o)
		},
		"after a no to a thread": func(b *orchestra, o *pane) {
			b.call(o, "start_threads", one("Improve them", "haiku"))
			b.answer(o, "n")
			many(b, o)
		},
		"while a thread works": func(b *orchestra, o *pane) {
			t1 := b.start(o, "Improve them", "haiku")
			b.turn(o, "Started.")
			b.say(t1, provider.TurnStarted{})
			b.ask("How is it going?")
			b.say(o, provider.TurnStarted{})
			many(b, o)
		},
		"a report": func(b *orchestra, o *pane) {
			t1 := b.start(o, "Improve them", "haiku")
			b.turn(o, "Started.")
			b.turn(t1, "Done.")
			b.say(o, provider.TurnStarted{})
			many(b, o)
		},
		"another agent": func(b *orchestra, o *pane) {
			p := b.pane("codex")
			b.goTo(p)
			b.write("Improve the notes")
			b.keys("enter")
			b.say(p, provider.TurnStarted{})
			many(b, p)
			hasNot(b.T, b.told(p), "interrupt")
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := orchestraFor(t, 200, 58)
			b.ask("Improve the notes")
			b.say(b.orch, provider.TurnStarted{})
			do(b, b.orch)
			hasNot(t, b.told(b.orch), "interrupt")
		})
	}
}

// An empty promise that was sent back and then only looks was told already.
func TestLookingAfterAnEmptyPromise(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.turn(o, announced)
	b.say(o, provider.TurnStarted{})
	for range maxLooks + 1 {
		b.look(o)
	}
	b.say(o, provider.TurnEnded{Interrupted: true})
	b.reads(goingOn)
	hasNot(t, b.told(o), limitHit)
	// Writing something else is an answer too.
	b.ask("Never mind")
	if len(o.asks) != 0 {
		t.Error("the question is still open")
	}
}

// While a card is open, the person decides what happens next, and the time they
// take is not the orchestrator's.
func TestLooksAndAnOpenCard(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	for range maxLooks {
		b.look(o)
	}
	b.say(o, provider.Question{ID: "q", Items: []provider.QuestionItem{{ID: "1", Text: "Which notes?"}}})
	b.later(time.Hour)
	b.look(o)
	hasNot(t, b.told(o), "interrupt")
	b.answer(o, "All of them")
	for range maxLooks {
		b.look(o)
	}
	hasNot(t, b.told(o), "interrupt")
	b.look(o)
	has(t, b.told(o), "interrupt")
}

// After it was told to hand out work, an answer is as good, and its first empty
// promise is its first.
func TestAnswersAfterTheLooks(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	for _, c := range []struct {
		said string
		back int
	}{{"It reads notes.txt and writes a file.", 0}, {announced, 1}} {
		back := b.ask("How does the export work?")
		b.say(o, provider.TurnStarted{})
		for range maxLooks + 1 {
			b.look(o)
		}
		b.say(o, provider.TurnEnded{Interrupted: true})
		b.turn(o, c.said)
		if back() != c.back || len(o.asks) != 0 {
			t.Errorf("%q: sent back %d times, %d questions", c.said, back(), len(o.asks))
		}
		for _, e := range o.log {
			if strings.Contains(e.Text, "No thread was started.") {
				t.Errorf("%q: %q", c.said, e.Text)
			}
		}
	}
}

// A turn that the tool begins by itself is not about a message of the person,
// and after Esc there is nothing more to ask.
func TestLooksOutsideOfATurn(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Look at the notes")
	b.say(o, provider.TurnStarted{})
	b.look(o)
	b.say(o, provider.TurnEnded{})
	b.later(10 * time.Minute)
	b.say(o, provider.TurnStarted{})
	b.look(o)
	hasNot(t, b.told(o), "interrupt")
	b.say(o, provider.TurnEnded{})

	b.ask("Improve the notes")
	b.turn(o, announced)
	b.say(o, provider.TurnStarted{})
	for range maxLooks {
		b.look(o)
	}
	b.goTo(o)
	b.keys("esc")
	b.look(o)
	b.say(o, provider.TurnEnded{Interrupted: true})
	if len(o.asks) != 0 {
		t.Errorf("after Esc it asks %q", o.asks[0].approval.Question)
	}
}

// A report that came meanwhile goes in with the note, which has the last word.
func TestTheLooksAndAReport(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	t1 := b.start(o, "Improve them", "haiku")
	b.turn(o, "Started.")
	b.say(t1, provider.TurnStarted{})
	b.ask("What else is there?")
	b.say(o, provider.TurnStarted{})
	b.turn(t1, "I made them better.")
	for range maxLooks + 1 {
		b.look(o)
	}
	b.say(o, provider.TurnEnded{Interrupted: true})
	has(t, b.told(o), "I made them better.", limitHit, "Hand out the work now, or answer.")
	hasNot(t, b.told(o), "Go on with your work.")
}

// A message that could not go in at once gets another chance when it only looks.
func TestTheLooksAndAWaitingMessage(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	o.sess.(*puppet).refuse = fmt.Errorf("no luck")
	b.ask("Give it to Codex")
	o.sess.(*puppet).refuse = nil
	for range maxLooks + 1 {
		b.look(o)
	}
	b.say(o, provider.TurnEnded{Interrupted: true})
	has(t, b.told(o), "Give it to Codex")
	hasNot(t, b.told(o), limitHit)
}

// The note about its looks is not true any more when the stop did not work.
func TestTheLooksCanNotBeStopped(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	o.sess.(*puppet).refuse = fmt.Errorf("no luck")
	for range maxLooks + 1 {
		b.look(o)
	}
	o.sess.(*puppet).refuse = nil
	if b.turn(o, "They are fine."); len(o.queue) != 0 || strings.Contains(b.told(o), limitHit) {
		t.Errorf("%d in line:\n%s", len(o.queue), b.told(o))
	}
}

// What the person does while Border-line cuts in for its looks comes first.
func TestThePersonAndTheLooks(t *testing.T) {
	limit := func(t *testing.T) (*orchestra, *pane) {
		b := orchestraFor(t, 200, 58)
		b.ask("Improve the notes")
		b.say(b.orch, provider.TurnStarted{})
		for range maxLooks + 1 {
			b.look(b.orch)
		}
		return b, b.orch
	}
	t.Run("writes", func(t *testing.T) {
		b, o := limit(t)
		b.ask("Give it to Codex")
		b.say(o, provider.TurnEnded{Interrupted: true})
		has(t, b.told(o), "Give it to Codex")
		hasNot(t, b.told(o), limitHit)
		b.turn(o, "Fine.")
		hasNot(t, b.told(o), limitHit)
	})
	t.Run("writes when only the note is there", func(t *testing.T) {
		b, o := limit(t)
		b.say(o, provider.TurnEnded{Interrupted: true}, provider.TurnStarted{})
		b.ask("Give it to Codex")
		b.say(o, provider.TurnEnded{Interrupted: true})
		has(t, b.told(o), "Give it to Codex", "Border-line ended your turn, so that this message of the person reaches you at once.")
		hasNot(t, b.told(o), "in here once more") // the note was for that turn
		if n := strings.Count(b.told(o), limitHit); n != 1 {
			t.Errorf("the note is in there %d times", n)
		}
	})
	t.Run("stops", func(t *testing.T) {
		b, o := limit(t)
		b.keys("esc")
		b.say(o, provider.TurnEnded{Interrupted: true})
		b.reads("Stopped.")
		hasNot(t, b.told(o), limitHit)
		if len(o.queue) != 0 || len(o.untold) != 0 || o.state != ready {
			t.Errorf("%d in line, news %q, %v", len(o.queue), o.untold, o.state)
		}
	})
	t.Run("it was done by itself", func(t *testing.T) {
		b, o := limit(t)
		b.say(o, provider.TextDone{ID: "x", Text: "They are fine."}, provider.TurnEnded{})
		hasNot(t, b.told(o), limitHit)
		if len(o.queue) != 0 || o.state != ready {
			t.Errorf("%d in line, %v", len(o.queue), o.state)
		}
	})
}

// A stop that a tool lets pass is asked for again when it goes on.
func TestAStopThatWasNotHeard(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Look at the notes")
	b.say(o, provider.TurnStarted{})
	b.ask("Give it to Codex")
	b.look(o)
	if n := strings.Count(b.told(o), "interrupt"); n != 1 {
		t.Errorf("%d stops at once", n)
	}
	b.later(stopWait)
	b.look(o)
	if n := strings.Count(b.told(o), "interrupt"); n != 2 {
		t.Errorf("%d stops after it went on", n)
	}
	b.say(o, provider.TurnEnded{Interrupted: true})
	has(t, b.told(o), "Give it to Codex")
}

// What it looks at next to handing out work has time. Else Border-line would refuse
// the very thing that it wants.
func TestLooksNextToAStart(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	for range maxLooks {
		b.look(o)
	}
	b.say(o, provider.ToolStarted{ID: "start", Title: "Start 1 thread: Improve them", Own: "start_threads"})
	b.look(o)
	hasNot(t, b.told(o), "interrupt")
	b.call(o, "start_threads", one("Improve them", "haiku"))
	b.reads("Start 1 thread?")
	b.answer(o, "n")

	// To announce a start is not to do it.
	b.ask("Improve the docs")
	b.say(o, provider.TurnStarted{}, provider.ToolStarted{ID: "again", Title: "Start 1 thread: Improve them", Own: "start_threads"})
	for range maxLooks + 1 {
		b.look(o)
	}
	has(t, b.told(o), "interrupt")
}

// A thread's report that waits goes in when the orchestrator looks at files for
// too long a second time. A card would vanish with it.
func TestTheLooksAndAReportTheSecondTime(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	t1 := b.start(o, "Improve them", "haiku")
	b.turn(o, "Started.")
	b.say(t1, provider.TurnStarted{})
	b.ask("Improve the docs too")
	b.turn(o, announced)
	b.say(o, provider.TurnStarted{})
	b.turn(t1, "I made them better.")
	limit := func() {
		for range maxLooks + 1 {
			b.look(o)
		}
		b.say(o, provider.TurnEnded{Interrupted: true})
	}
	limit()
	if len(o.asks) != 0 {
		t.Errorf("it asks %q", o.asks[0].approval.Question)
	}
	has(t, b.told(o), "I made them better.", limitHit)
	b.say(o, provider.TurnStarted{})
	limit()
	b.reads(goingOn)
}

// What Border-line wants from the orchestrator ends when the person starts it again.
// After Esc, what threads sent waits for the person as well.
func TestStartingAgainWhileCuttingIn(t *testing.T) {
	for _, esc := range []bool{false, true} {
		b := orchestraFor(t, 200, 58)
		o := b.orch
		b.ask("Improve the notes")
		b.say(o, provider.TurnStarted{})
		t1 := b.start(o, "Improve them", "haiku")
		b.turn(o, "Started.")
		b.say(t1, provider.TurnStarted{})
		b.ask("What else is there?")
		b.say(o, provider.TurnStarted{})
		b.turn(t1, "I made them better.")
		for range maxLooks + 1 {
			b.look(o)
		}
		b.goTo(o)
		if esc {
			b.keys("esc")
		}
		was := o.sess
		b.keys("ctrl+]", "r")
		if o.sess == was {
			t.Fatalf("Esc %v: not started again, %v", esc, o.state)
		}
		b.ready(o)
		hasNot(t, b.told(o), limitHit)
		if went := strings.Contains(b.told(o), "I made them better."); went == esc {
			t.Errorf("Esc %v: the report went in: %v", esc, went)
		}
		b.ask("Go on")
		b.say(o, provider.TurnEnded{Interrupted: true})
		has(t, b.told(o), "I made them better.")
	}
}

// A report counts as heard only when something came of the prompt it was in,
// also when that had Border-line's own note or a message of the person in it.
func TestReportsThatWereCutOff(t *testing.T) {
	const report = "I made them better."
	for name, do := range map[string]func(b *orchestra, o *pane){
		"with the note, and the person writes": func(b *orchestra, o *pane) {
			b.ask("What now?")
			b.say(o, provider.TurnEnded{Interrupted: true})
			has(b.T, b.told(o), "what it was about is in here once more")
			if n := strings.Count(b.told(o), limitHit); n != 1 {
				b.Errorf("the note is in there %d times", n) // it only holds for that one turn
			}
		},
		"with the note, and Esc": func(b *orchestra, o *pane) {
			b.goTo(o)
			b.keys("esc")
			b.say(o, provider.TurnEnded{Interrupted: true})
			b.ask("What now?")
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := orchestraFor(t, 200, 58)
			o := b.orch
			b.ask("Improve the notes")
			b.say(o, provider.TurnStarted{})
			t1 := b.start(o, "Improve them", "haiku")
			b.turn(o, "Started.")
			b.say(t1, provider.TurnStarted{})
			b.ask("What else is there?")
			b.say(o, provider.TurnStarted{})
			b.turn(t1, report)
			for range maxLooks + 1 {
				b.look(o)
			}
			b.say(o, provider.TurnEnded{Interrupted: true}, provider.TurnStarted{})
			do(b, o)
			if n := strings.Count(b.told(o), report); n != 2 {
				t.Errorf("the report is in there %d times:\n%s", n, b.told(o))
			}
		})
	}

	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	t1 := b.start(o, "Improve them", "haiku")
	b.turn(o, "Started.")
	b.turn(t1, report)
	b.say(o, provider.TurnStarted{})
	b.ask("What now?")
	b.say(o, provider.TurnEnded{Interrupted: true}, provider.TurnStarted{})
	b.goTo(o)
	b.keys("esc")
	b.say(o, provider.TurnEnded{Interrupted: true})
	b.ask("Go on")
	if n := strings.Count(b.told(o), report); n != 3 {
		t.Errorf("after a message and Esc the report is in there %d times:\n%s", n, b.told(o))
	}
}

// The person's yes to more looks only counts for the turn it was about.
func TestAYesToLooksThatComesTooLate(t *testing.T) {
	const yes = "the person lets you go on looking"
	asked := func(t *testing.T) (*orchestra, *pane) {
		b := orchestraFor(t, 200, 58)
		b.ask("How do the notes work?")
		for i := range 2 {
			b.say(b.orch, provider.TurnStarted{})
			for range maxLooks + 1 {
				b.look(b.orch)
			}
			if i == 0 {
				b.say(b.orch, provider.TurnEnded{Interrupted: true})
			}
		}
		b.answer(b.orch, "y") // the tool has not stopped yet
		return b, b.orch
	}
	t.Run("it stops", func(t *testing.T) {
		b, o := asked(t)
		b.say(o, provider.TurnEnded{Interrupted: true})
		has(t, b.told(o), yes)
	})
	t.Run("it answers", func(t *testing.T) {
		b, o := asked(t)
		b.say(o, provider.TextDone{ID: "x", Text: "They are a list."}, provider.TurnEnded{})
		hasNot(t, b.told(o), yes)
		if o.state != ready || len(o.queue) != 0 {
			t.Errorf("%v, %d in line", o.state, len(o.queue))
		}
	})
	t.Run("the person says no to more messages", func(t *testing.T) {
		b, o := asked(t)
		b.between = maxAlone
		b.goOn()
		b.answer(o, "n")
		b.say(o, provider.TurnEnded{Interrupted: true})
		hasNot(t, b.told(o), yes)
	})
}

// Where the requests go is said once, at the start, and next to the model as
// long as it is so.
func TestRequestsThatGoElsewhere(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	detour := provider.Detour{To: "localhost:20128", From: "ANTHROPIC_BASE_URL in ~/.claude/settings.json"}
	for _, p := range []*pane{o, o, b.pane("claude")} {
		b.say(p, provider.Ready{Models: claudes, Model: "main", Detour: detour})
	}
	b.goTo(o)
	b.reads("What you write here goes to localhost:20128 and not straight to Anthropic, because of ANTHROPIC_BASE_URL in ~/.claude/settings.json. Border-line can't see what happens there. Another model may answer, and your plan may not be used.")
	says := func(p *pane) (n int) {
		for _, e := range p.log {
			n += strings.Count(e.Text, "What you write here goes to")
		}
		return n
	}
	if n := says(o); n != 1 {
		t.Errorf("it says so %d times", n)
	}
	b.reads("main, through localhost:20128")
	b.do(tea.WindowSizeMsg{Width: 200, Height: 26}) // the tiles are short now
	if b.parts(o).intro.H != 0 {
		t.Fatal("there is still room for the model's own line")
	}
	b.reads("main, through localhost:20128")
	b.do(tea.WindowSizeMsg{Width: 200, Height: 58})
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	b.call(o, "start_threads", one("Improve them", "haiku"))
	b.reads("Start 1 thread?", "Claude Code, haiku, through localhost:20128")
	b.answer(o, "y")
	t1 := b.pane("t1")
	if t1.detour != detour {
		t.Errorf("the thread knows %+v", t1.detour)
	}
	// The card said it already. Only something else is news.
	b.say(t1, provider.Ready{Models: claudes, Model: "haiku", Detour: detour})
	if n := says(t1); n != 0 {
		t.Errorf("the thread says it %d times more", n)
	}
	b.say(t1, provider.Ready{Models: claudes, Model: "haiku", Detour: provider.Detour{To: "localhost:1", From: "somewhere"}})
	if n := says(t1); n != 1 {
		t.Errorf("the thread says something new %d times", n)
	}
	// It may still be the plan that pays, so its limit holds as ever.
	b.say(o, provider.TurnEnded{})
	b.say(o, provider.Limits{Windows: []provider.Window{{Name: "5h", Used: 0.95}}})
	b.reads("5h 95%")
	b.goTo(o)
	b.call(o, "start_threads", one("Improve more", "haiku"))
	b.reads("Start 1 thread?", "95%")
	b.answer(o, "n")
	// Without it, nothing is said.
	b.say(o, provider.Ready{Models: claudes, Model: "main"})
	b.goTo(o)
	b.screen()
	if strings.Contains(b.last.Plain(o.box), "main, through") {
		t.Error("it is still there")
	}
}

// A model that is not one of the company that makes the tool is named as that.
func TestAForeignModel(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.say(o, provider.ModelChanged{Model: "main", Foreign: true})
	b.goTo(o)
	b.reads("main, not a model of Anthropic")
	b.say(o, provider.ModelChanged{Model: "claude-opus-9"})
	b.screen()
	if strings.Contains(b.last.Plain(o.box), "not a model of") {
		t.Error("it says so about Claude's own")
	}
}
