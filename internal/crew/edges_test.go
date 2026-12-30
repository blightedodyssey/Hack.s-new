package crew

import "testing"

// A second turn does not end the wait for the changes of the first.
func TestASecondTurnKeepsTheCount(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.ends(Lead, Done, "")
	b.give("t1", "a")
	b.Ended(b.turn("t1"), Outcome{Done, "a is done"}, true)
	b.states(Finishing)
	b.Woke("t1") // a command that it left running is done
	b.Ended(b.turn("t1"), Outcome{Done, "nothing more"}, false)
	if s := b.State(1); s != Finishing {
		t.Errorf("t1 is %s before its changes are counted", s)
	}
	b.is() // and the lead hears nothing yet
	b.Counted("t1")
	b.is("give lead report: nothing more")
}

// Each turn whose changes are not known yet needs its own Counted.
func TestEveryTurnIsCounted(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.ends(Lead, Done, "")
	b.give("t1", "a")
	b.Ended(b.turn("t1"), Outcome{Done, "a is done"}, true)
	b.Woke("t1")
	b.Ended(b.turn("t1"), Outcome{Done, "and the build"}, true)
	b.Counted("t1")
	b.states(Finishing) // the second turn is not counted yet
	b.is()
	b.Counted("t1")
	b.is("give lead report: and the build")
	b.Counted("t1") // one too many changes nothing
	b.states(Finished)
}

// A task that is done and has lost its conversation does not do its task again
// by itself.
func TestALostConversationDoesNotRepeatTheTask(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "a is done")
	b.ends(Lead, Done, "")
	b.give(Lead, "a is done")
	b.ends(Lead, Done, "")
	b.states(Finished)
	b.Lost("t1")
	b.is()
	b.states(Finished)
}

// A stop by the person takes back the yes to start tasks without a question.
func TestAStopTakesBackTheFreeHand(t *testing.T) {
	b := start(t, usual)
	b.Propose(b.turn(Lead), wishes("a"), false)
	b.Yes(b.asks[0].N, true) // and from now on without a question
	b.ends(Lead, Done, "")
	b.Stop(Lead, false)
	b.Write(Lead, "what now?")
	b.give(Lead, "what now?")
	if _, asked, _ := b.Propose(b.turn(Lead), wishes("b"), false); !asked {
		t.Error("the person stopped the lead, and it still starts tasks without a question")
	}
}

// A no to more messages takes back the free hand too.
func TestANoToMoreMessagesTakesBackTheFreeHand(t *testing.T) {
	b := start(t, usual)
	b.Propose(b.turn(Lead), wishes("a"), false)
	b.Yes(b.asks[0].N, true)
	b.ends(Lead, Done, "")
	b.Calm(false)
	b.Write(Lead, "what now?")
	b.give(Lead, "what now?")
	if _, asked, _ := b.Propose(b.turn(Lead), wishes("b"), false); !asked {
		t.Error("after a no to more messages the lead starts tasks without a question")
	}
}

// Border-line's own line to go on never reaches a task that waits for the
// person's yes, and what is saved can always be read again.
func TestAPromptForAProposedTask(t *testing.T) {
	b := start(t, usual)
	b.Propose(b.turn(Lead), wishes("a"), true)
	b.Prompt("t1", "You said that you would do it.")
	if len(b.Mail("t1")) > 0 {
		t.Errorf("t1 has %+v before the yes", b.Mail("t1"))
	}
	c, _, err := Load(b.Save(), usual)
	if err != nil || len(c.Tasks()) != 1 {
		t.Errorf("the window opens with %d tasks: %v", len(c.Tasks()), err)
	}
}
