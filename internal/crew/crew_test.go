package crew

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// bench is a crew with the lead and one more tile, which the person has written to.
type bench struct {
	*Crew
	t *testing.T
}

var usual = Limits{Working: 3, Tasks: 12, Depth: 2, Alone: 30}

func start(t *testing.T, l Limits) *bench {
	b := &bench{New(l), t}
	for _, who := range []Who{Lead, "tile"} {
		b.Seat(who)
		b.Up(who, true)
		b.Write(who, "begin")
		b.give(who, "begin")
	}
	return b
}

// due writes down what is due, such as "give t1 task: a".
func (b *bench) due() string {
	var s []string
	for _, a := range b.Due() {
		switch {
		case a.Give:
			line := fmt.Sprintf("give %s %s: %s", a.To, a.Mail.Kind, a.Mail.Text)
			for _, m := range a.With {
				line += fmt.Sprintf(" + %s: %s", m.Kind, m.Text)
			}
			s = append(s, line)
		case a.Halt:
			s = append(s, "halt "+string(a.To))
		case a.Calm:
			s = append(s, "calm")
		case a.Ask != nil:
			s = append(s, "ask")
		}
	}
	return strings.Join(s, "\n")
}

func (b *bench) is(want ...string) {
	b.t.Helper()
	if got := b.due(); got != strings.Join(want, "\n") {
		b.t.Fatalf("due is\n%s\nand not\n%s", got, strings.Join(want, "\n"))
	}
}

// states writes down what the tasks are at.
func (b *bench) states(want ...State) {
	b.t.Helper()
	var got []State
	for _, t := range b.tasks {
		got = append(got, b.State(t.N))
	}
	if !slices.Equal(got, want) {
		b.t.Fatalf("the tasks are %q and not %q", got, want)
	}
}

// give hands over the message that is due with this text.
func (b *bench) give(to Who, text string) int {
	b.t.Helper()
	for _, a := range b.Due() {
		if a.Give && a.To == to && a.Mail.Text == text {
			turn, err := b.Begin(to, a.Mail.N)
			if err != nil {
				b.t.Fatal(err)
			}
			b.Took(turn)
			return turn
		}
	}
	b.t.Fatalf("%q for %s is not due, but\n%s", text, to, b.due())
	return 0
}

func (b *bench) turn(who Who) int { return b.party(who).Turn }

func (b *bench) ends(who Who, how How, text string) {
	b.t.Helper()
	if b.turn(who) == 0 {
		b.t.Fatalf("%s does not work", who)
	}
	b.Ended(b.turn(who), Outcome{how, text}, false)
}

// unclearOne finds the message of which nobody knows if it has arrived.
func (b *bench) unclearOne(text string) int {
	b.t.Helper()
	i := slices.IndexFunc(b.mail, func(m *Mail) bool { return m.Way == Unclear })
	if i < 0 || b.mail[i].Text != text {
		b.t.Fatalf("%q is not unclear", text)
	}
	return b.mail[i].N
}

func wishes(texts ...string) (list []Wish) {
	for _, s := range texts {
		list = append(list, Wish{Title: s, Text: s, Agent: "codex"})
	}
	return list
}

// hands has one give out tasks, and the person say yes.
func (b *bench) hands(who Who, texts ...string) {
	b.t.Helper()
	_, asked, err := b.Propose(b.turn(who), wishes(texts...), false)
	if err != nil || !asked {
		b.t.Fatalf("asked %v, %v", asked, err)
	}
	b.Yes(b.asks[len(b.asks)-1].N, false)
}

// again closes the window and opens it again. The tools come up.
func (b *bench) again() (back []string) {
	b.t.Helper()
	data, err := json.Marshal(b.Save())
	if err != nil {
		b.t.Fatal(err)
	}
	var s Saved
	if err := json.Unmarshal(data, &s); err != nil {
		b.t.Fatal(err)
	}
	c, list, err := Load(s, b.limits)
	if err != nil {
		b.t.Fatal(err)
	}
	b.Crew = c
	b.Up(Lead, true)
	b.Up("tile", true)
	for _, m := range list {
		back = append(back, m.Text)
	}
	return back
}

func TestAJob(t *testing.T) {
	b := start(t, usual)
	numbers, asked, err := b.Propose(b.turn(Lead), wishes("a", "b"), false)
	if !slices.Equal(numbers, []int{1, 2}) || !asked || err != nil {
		t.Fatal(numbers, asked, err)
	}
	b.is("ask")
	b.states(Proposed, Proposed)
	if !b.Yes(1, false) {
		t.Error("the agent does not wait for the answer")
	}
	b.is("give t1 task: a", "give t2 task: b")
	b.states(Ready, Ready)
	b.give("t1", "a")
	b.give("t2", "b")
	b.states(Working, Working)
	b.ends(Lead, Done, "handed out")
	b.is()
	b.ends("t1", Done, "a is done")
	b.is("give lead report: a is done")
	b.give(Lead, "a is done")
	b.ends("t2", Failed, "no more tokens")
	b.states(Finished, Broken)
	b.is() // the lead is busy
	b.ends(Lead, Done, "good")
	b.is("give lead report: no more tokens")
	if m := b.Due()[0].Mail; m.How != Failed || m.From != "t2" {
		t.Errorf("%+v", m)
	}
}

func TestWithoutAQuestion(t *testing.T) {
	b := start(t, usual)
	b.Propose(b.turn(Lead), wishes("a"), false)
	b.Yes(1, true)
	b.ends(Lead, Done, "")
	b.Write(Lead, "more")
	b.give(Lead, "more")
	if _, asked, _ := b.Propose(b.turn(Lead), wishes("b"), false); asked {
		t.Error("the person is asked, although they said that is not needed")
	}
	if _, asked, _ := b.Propose(b.turn(Lead), wishes("c"), true); !asked {
		t.Error("the person is not asked about something special")
	}
	if _, asked, _ := b.Propose(b.turn("tile"), wishes("d"), false); !asked {
		t.Error("what the person said to one counts for another")
	}

	// It ends with the conversation, also when the answer comes only then.
	b.Propose(b.turn(Lead), wishes("e"), true)
	b.Swap(Lead)
	b.is("halt lead", "ask", "ask", "ask", "give t1 task: a", "give t2 task: b")
	b.ends(Lead, Cut, "")
	b.Yes(4, true)
	b.Up(Lead, true)
	b.give(Lead, "more")
	if _, asked, _ := b.Propose(b.turn(Lead), wishes("f"), false); !asked {
		t.Error("the new lead has the yes of the old one")
	}

	// And with the window.
	b.Yes(b.asks[len(b.asks)-1].N, true)
	b.again()
	b.Write(Lead, "go on")
	b.give(Lead, "go on")
	if _, asked, _ := b.Propose(b.turn(Lead), wishes("g"), false); !asked {
		t.Error("the yes was saved")
	}
}

func TestRights(t *testing.T) {
	b := start(t, Limits{Working: 9, Tasks: 7, Depth: 2, Alone: 30})
	b.hands(Lead, "a", "b")
	b.hands("tile", "c")
	for _, s := range []string{"a", "b", "c"} {
		b.give(Who("t"+string(s[0]-'a'+'1')), s)
	}
	b.hands("t1", "a1")
	b.give("t4", "a1")
	wish := func(files Who) []Wish { return []Wish{{Title: "x", Text: "x", Agent: "pi", Files: files}} }
	for name, c := range map[string]struct {
		who  Who
		want []Wish
		why  string
	}{
		"one level too deep":      {"t4", wishes("x"), "Your thread can't start others."},
		"nothing":                 {Lead, nil, "Name at least one thread."},
		"too many":                {Lead, wishes("x", "y", "z", "u"), "One window can have 7 threads, and there are 4."},
		"no title":                {Lead, []Wish{{Text: "x", Agent: "pi"}}, "Thread 1 has no title, no task or no agent."},
		"no task":                 {Lead, append(wishes("x"), Wish{Title: "x", Text: " ", Agent: "pi"}), "Thread 2 has no title, no task or no agent."},
		"no agent":                {Lead, []Wish{{Title: "x", Text: "x"}}, "Thread 1 has no title, no task or no agent."},
		"files of another's task": {"tile", wish("t1"), "You have no such thread."},
		"files of another tile":   {"tile", wish(Lead), "You have no such thread."},
		"files of its maker":      {"t1", wish(Lead), "You have no such thread."},
		"files that change still": {Lead, wish("t2"), "t2 is not done yet. Wait for its report first."},
	} {
		if n, _, err := b.Propose(b.turn(c.who), c.want, false); n != nil || err == nil || err.Error() != c.why {
			t.Errorf("%s: %v, %v", name, n, err)
		}
	}
	for _, c := range []struct {
		from, to Who
		can      bool
	}{{Lead, "t3", true}, {Lead, "t4", true}, {"t1", "t4", true}, {"tile", "t1", false}, {"t1", "t2", false}, {"t4", "t1", false}, {"t1", "t1", false}, {Lead, "tile", false}, {Lead, "t9", false}} {
		_, err := b.Tell(b.turn(c.from), c.to, "x")
		if (err == nil) != c.can {
			t.Errorf("%s writes to %s: %v", c.from, c.to, err)
		}
		if !c.can && b.StopTask(b.turn(c.from), c.to) == nil {
			t.Errorf("%s stops %s", c.from, c.to)
		}
	}
	if _, err := b.Tell(b.turn(Lead), "t1", " "); err == nil {
		t.Error("nothing is a message")
	}
	b.ends("t2", Done, "")
	for _, files := range []Who{Person, Lead, "t2"} {
		if _, _, err := b.Propose(b.turn(Lead), wish(files), false); err != nil {
			t.Errorf("files of %q: %v", files, err)
		}
		b.No(b.asks[0].N)
	}
	// One that waits for its yes is not there yet.
	n, _, _ := b.Propose(b.turn(Lead), wishes("x"), false)
	if _, err := b.Tell(b.turn(Lead), named(n[0]), "x"); err == nil || b.Write(named(n[0]), "x") {
		t.Error("it can be written to before it may begin")
	}
	if b.GoOn(named(n[0])); b.State(n[0]) != Proposed {
		t.Error("it goes on before it may begin")
	}
	b.Hand(n[0], "pi", "")
	b.Stop(named(n[0]), true)
	if b.State(n[0]) != Proposed || b.Woke(named(n[0])) != 0 {
		t.Error("it did not stay a proposal")
	}
}

func TestLimits(t *testing.T) {
	b := start(t, Limits{Working: 1, Tasks: 12, Depth: 2, Alone: 30})
	b.hands(Lead, "a", "b")
	b.is("give t1 task: a")
	turn := b.give("t1", "a")
	b.is()

	// One that waits for the person keeps its place, one that is only finishing
	// does not. Otherwise its own task could never begin.
	b.Asks(turn, true)
	b.states(NeedsYou, Ready)
	b.is()
	b.Asks(turn, false)
	b.hands("t1", "a1")
	b.ends("t1", Done, "not yet")
	b.states(Finishing, Ready, Ready)
	b.is("give t2 task: b") // it has waited longer
	b.give("t2", "b")
	b.is()
	b.Write("t3", "hello") // what the person writes goes at once, after the task itself
	b.is("give t3 task: a1")
	b.give("t3", "a1")
	b.ends("t3", Done, "a1 is done")
	b.states(Finishing, Working, Ready) // it is not done before it has answered the person
	b.give("t3", "hello")
	b.ends("t3", Done, "hi")
	b.is()
	b.ends("t2", Done, "b is done")
	b.is("give t1 report: hi")
	b.give("t1", "hi")
	b.ends("t1", Done, "all of a is done")
	b.states(Finished, Finished, Finished)
	b.ends(Lead, Done, "")
	b.is("give lead report: b is done + report: all of a is done")

	b.Limit(Limits{Working: 2, Tasks: 12, Depth: 2, Alone: 30})
	b.Write(Lead, "more")
	b.give(Lead, "more")
	b.hands(Lead, "c", "d", "e")
	b.is("give t4 task: c", "give t5 task: d")
}

func TestReportsGoTogether(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a", "b", "c")
	b.give("t1", "a")
	b.give("t2", "b")
	b.give("t3", "c")
	b.ends("t1", Done, "a is done")
	b.ends("t2", Failed, "b broke")
	b.ends(Lead, Done, "")
	b.is("give lead report: a is done + report: b broke")
	b.give(Lead, "a is done")
	b.ends("t3", Done, "c is done")
	b.is()
	b.ends(Lead, Done, "")
	b.is("give lead report: c is done")
}

func TestAReportGoesAlongWithThePersonsWords(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a", "b")
	b.give("t1", "a")
	b.give("t2", "b")
	b.ends("t1", Done, "a is done")
	b.ends("t2", Done, "b is done")
	b.ends(Lead, Done, "")
	b.Write(Lead, "well?")
	b.is("give lead message: well? + report: a is done + report: b is done")
	b.give(Lead, "well?")
	b.ends(Lead, Done, "")
	b.is()
}

func TestFilesOfAnother(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "")
	b.Propose(b.turn(Lead), []Wish{{Title: "b", Text: "b", Agent: "pi", Files: "t1"}}, false)
	b.Tell(b.turn(Lead), "t1", "one more")
	b.Yes(b.asks[0].N, false)
	b.states(Ready, WaitsFor)
	b.is("give t1 message: one more")
	b.give("t1", "one more")
	b.is()
	b.Ended(b.turn("t1"), Outcome{Done, "now"}, true)
	b.states(Finishing, WaitsFor) // it is not known yet what it changed
	b.Counted("t1")
	b.is("give t2 task: b")
	b.give("t2", "b")

	// It has them now, whatever becomes of the first one.
	b.Tell(b.turn(Lead), "t1", "again")
	b.ends("t2", Done, "")
	b.Tell(b.turn(Lead), "t2", "go on")
	b.is("give t1 message: again", "give t2 message: go on")
}

func TestStops(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a", "b")
	b.give("t1", "a")
	b.hands("t1", "a1")
	b.give("t3", "a1")
	b.give("t2", "b")

	// An agent stops one, and what is below it.
	b.StopTask(b.turn(Lead), "t1")
	b.is("halt t1", "halt t3")
	b.ends("t1", Cut, "")
	b.ends("t3", Cut, "")
	b.states(Halted, Working, Halted)
	b.is()
	if asked, err := b.Tell(b.turn(Lead), "t1", "go on"); asked || err != nil {
		t.Error("what an agent stopped can go on when an agent says so")
	}
	b.states(Ready, Working, Halted)
	b.give("t1", "go on")

	// The person stops it.
	b.Stop("t1", false)
	b.ends("t1", Cut, "")
	b.is()
	b.states(Halted, Working, Halted)
	if b.StopTask(b.turn(Lead), "t1"); b.party("t1").Stopped != ByPerson {
		t.Error("an agent makes it one that an agent has stopped")
	}
	if asked, _ := b.Tell(b.turn(Lead), "t1", "go on, I say"); !asked {
		t.Error("an agent has it go on, although the person stopped it")
	}
	b.is("ask")
	b.states(Halted, Working, Halted)
	b.No(b.asks[0].N)
	b.is()
	b.Tell(b.turn(Lead), "t1", "please")
	b.Yes(b.asks[0].N, false)
	b.is("give t1 message: please")
	b.give("t1", "please")
	b.ends("t1", Done, "finally")

	b.Stop("t3", false) // an agent did already, but now only the person can say so
	if asked, _ := b.Tell(b.turn("tile"), "t3", "x"); asked {
		t.Error("another tile")
	}
	if asked, _ := b.Tell(b.turn(Lead), "t3", "x"); !asked {
		t.Error("nobody asks about t3")
	}
	b.No(b.asks[0].N)

	// Who waited hears of it with the next message, but is not woken for it.
	b.Stop("t2", false)
	b.ends("t2", Cut, "")
	b.ends(Lead, Done, "")
	b.give(Lead, "finally")
	b.ends(Lead, Done, "")
	b.is()
	b.Write("t2", "do it like this")
	b.give("t2", "do it like this")
	b.ends("t2", Done, "b is done")
	b.states(Finished, Finished, Halted)
	b.is("give lead report: b is done") // who waited before the stop hears of it
}

func TestWhoWaitsHearsOfAStop(t *testing.T) {
	b := start(t, usual)
	b.hands("tile", "a", "b")
	b.give("t1", "a")
	b.give("t2", "b")
	b.Tell(b.turn(Lead), "t1", "x")
	b.Stop("t1", false)
	b.StopTask(b.turn(Lead), "t2")
	b.ends("tile", Done, "")
	b.ends(Lead, Done, "")
	b.is("halt t1", "halt t2")
	b.Write("tile", "hm")
	b.Write(Lead, "hm")
	b.is("halt t1", "halt t2",
		"give tile message: hm + note: The person stopped t1. Ask them before you go on with that. + note: Another agent stopped t2.",
		"give lead message: hm + note: The person stopped t1. Ask them before you go on with that.")
}

func TestStopAll(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a", "b", "c")
	b.give("t1", "a")
	b.give("t2", "b")
	b.ends("t2", Done, "")
	b.Propose(b.turn(Lead), wishes("d"), false)
	b.Propose(b.turn("tile"), wishes("e"), false)
	b.Write(Lead, "and this")
	b.Write("t1", "and that")
	b.Write("tile", "yours")
	var back []string
	for _, m := range b.StopAll() {
		back = append(back, m.Text)
	}
	if !slices.Equal(back, []string{"and that", "and this"}) {
		t.Errorf("back came %q", back)
	}
	b.states(Working, Finished, Halted)
	b.is("halt lead", "halt t1")
	if _, _, err := b.Propose(b.turn("tile"), wishes("x"), false); err == nil {
		t.Error("the other tile still gives out work")
	}
	if _, err := b.Tell(b.turn(Lead), "t2", "x"); err == nil {
		t.Error("the lead still wakes a task")
	}
	b.ends(Lead, Cut, "")
	b.ends("t1", Cut, "")
	b.ends("tile", Done, "")
	b.is("give tile message: yours + note: You were stopped before the person answered whether you may start t5.")
	b.give("tile", "yours")

	// One that was done is only a word of the lead away, once the person has spoken
	// to that. The others need their yes.
	b.Write(Lead, "go on")
	b.give(Lead, "go on")
	for who, want := range map[Who]bool{"t1": true, "t2": false, "t3": true} {
		if asked, err := b.Tell(b.turn(Lead), who, "x"); asked != want || err != nil {
			t.Errorf("%s: asked %v, %v", who, asked, err)
		}
	}
}

func TestStopBelow(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.hands("t1", "a1")
	b.give("t2", "a1")
	b.Write("t2", "deep down")
	b.Stop(Lead, false)
	b.is("halt lead")
	if back := b.Stop(Lead, true); len(back) != 1 || back[0].Text != "deep down" {
		t.Errorf("back came %+v", back)
	}
	b.is("halt lead", "halt t1", "halt t2")
}

// A stop can come at any moment while something begins.
func TestAStopDuringAStart(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a", "b")

	b.Stop("t1", false) // before it goes out
	b.states(Halted, Ready)
	b.is("give t2 task: b")
	if _, err := b.Begin("t1", b.next("t1").N); err != ErrNotDue {
		t.Errorf("it begins: %v", err)
	}

	turn, _ := b.Begin("t2", b.next("t2").N) // and before the tool has got it
	b.Stop("t2", false)
	b.is("halt t2")
	b.Recalled(turn)
	b.states(Halted, Halted)
	b.is()
	b.GoOn("t2")
	b.is("give t2 task: b") // nothing of it is lost
	b.give("t2", "b")

	b.Write(Lead, "wait")
	b.ends(Lead, Done, "")
	turn, _ = b.Begin(Lead, b.next(Lead).N)
	b.Stop(Lead, false)
	if back := b.Recalled(turn); len(back) != 1 || back[0].Text != "wait" {
		t.Errorf("back came %+v", back)
	}
	if len(b.Recalled(turn)) != 0 {
		t.Error("it comes back twice")
	}
	b.is()
}

func TestCalm(t *testing.T) {
	b := start(t, Limits{Working: 3, Tasks: 12, Depth: 2, Alone: 2})
	b.hands(Lead, "a", "b", "c")
	b.is("give t1 task: a", "give t2 task: b", "calm")
	b.give("t1", "a")
	b.give("t2", "b")
	b.is("calm")
	b.ends(Lead, Done, "")
	b.ends("t1", Done, "a is done")

	// Nothing gets around it.
	b.Swap(Lead)
	b.Up(Lead, true)
	b.is("calm")
	b.Calm(true)
	b.is("give t3 task: c", "give lead report: a is done")
	b.give("t3", "c")
	b.give(Lead, "a is done")
	b.ends("t3", Done, "c is done")
	b.ends(Lead, Done, "")
	b.is("calm")
	b.Calm(false)
	b.is()
	b.ends("t2", Done, "b is done")
	b.is()
	b.Write(Lead, "what now?")
	b.is("give lead message: what now? + report: c is done + report: b is done")

	// It is saved, too.
	b.give(Lead, "what now?")
	b.Tell(b.turn(Lead), "t1", "x")
	b.Tell(b.turn(Lead), "t2", "y")
	b.give("t1", "x")
	b.give("t2", "y")
	b.again()
	if b.alone != 2 {
		t.Errorf("%d", b.alone)
	}
}

func TestAfterANoTheyWaitForAWord(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a", "b")
	b.Calm(false)
	b.states(Paused, Paused)
	b.is()
	b.ends(Lead, Done, "")
	b.Write(Lead, "go on")
	b.give(Lead, "go on")
	if asked, _ := b.Tell(b.turn(Lead), "t1", "you too"); asked {
		t.Error("the person had said yes to this one in this window")
	}
	b.is("give t1 task: a")
	if got := b.Open(); !slices.Equal(got, []Who{"t2"}) {
		t.Errorf("open are %v", got)
	}
}

func TestWhatThePersonWrote(t *testing.T) {
	b := start(t, usual)
	b.ends(Lead, Done, "")
	b.Write(Lead, "one")
	b.Write(Lead, "two")
	b.is("give lead message: one")
	b.give(Lead, "one")
	b.is()

	// They can take back what has not gone out.
	if back := b.TakeBack(Lead); len(back) != 1 || back[0].Text != "two" {
		t.Errorf("back came %+v", back)
	}
	b.ends(Lead, Done, "")
	b.is()

	// The tool does not take it. It is not tried again and again.
	b.Write(Lead, "three")
	turn, _ := b.Begin(Lead, b.next(Lead).N)
	b.Refused(turn, "")
	b.is()
	b.Up(Lead, true)
	turn = b.give(Lead, "three")

	// The tool ends, and had it for sure.
	b.Gone(turn, "")
	b.Up(Lead, true)
	b.is()
	b.GoOn(Lead)
	b.is("give lead go on: Go on where you were stopped.")
	b.give(Lead, "Go on where you were stopped.")
	b.ends(Lead, Done, "")

	// It ends, and nobody knows.
	for _, again := range []bool{false, true} {
		b.Write(Lead, "four")
		turn, _ = b.Begin(Lead, b.next(Lead).N)
		b.Gone(turn, "")
		b.Up(Lead, true)
		b.is()
		if b.Decide(b.unclearOne("four"), again); again {
			b.is("give lead message: four")
		} else {
			b.is()
		}
	}
}

func TestATaskThatDoesNotStart(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	turn, _ := b.Begin("t1", b.next("t1").N)
	b.Refused(turn, "no such tool")
	b.states(Broken)
	b.ends(Lead, Done, "")
	b.is("give lead report: no such tool")
	b.give(Lead, "no such tool")
	b.is()

	// The person writes to it, and it still does not start. That is not tried forever.
	b.Write("t1", "now?")
	b.is("give t1 task: a")
	turn, _ = b.Begin("t1", b.next("t1").N)
	b.Refused(turn, "still not")
	b.states(Broken)
	b.is()
	b.GoOn("t1")
	b.give("t1", "a")
	b.ends("t1", Done, "a is done")
	b.give("t1", "now?")
	b.ends("t1", Done, "yes")
	b.ends(Lead, Done, "")
	b.is("give lead report: still not + report: yes") // who heard that it did not start hears this too
}

func TestAFailedTurn(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.Tell(b.turn(Lead), "t1", "faster")
	b.Write("t1", "slower")
	b.ends("t1", Failed, "limit reached")
	b.is("give t1 message: slower") // the person's words are tried
	b.give("t1", "slower")
	b.ends("t1", Failed, "")
	b.states(Broken)
	b.is() // those of an agent would fail as well
	b.ends(Lead, Failed, "limit reached")
	b.is()
	if got := b.Open(); !slices.Equal(got, []Who{Lead}) {
		t.Errorf("open are %v", got)
	}
}

func TestSwap(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "a is done")
	b.Write(Lead, "later")
	b.Swap(Lead)
	b.is("halt lead")
	if _, _, err := b.Propose(b.turn(Lead), wishes("x"), false); err == nil {
		t.Error("the old one still gives out work")
	}
	b.ends(Lead, Cut, "")
	b.is() // the new tool is not up
	b.Up(Lead, true)

	// The new one gets all that the old one was not through with, the oldest first,
	// and no more.
	for _, s := range []string{"begin", "later"} {
		b.give(Lead, s)
		b.ends(Lead, Done, "")
	}
	b.is()
	if b.party(Lead).Talk != 2 {
		t.Error("it is the same conversation")
	}
}

func TestSwapAfterAStop(t *testing.T) {
	b := start(t, usual)
	b.Stop(Lead, false)
	b.ends(Lead, Cut, "")
	b.Swap(Lead)
	b.Up(Lead, true)
	b.is() // what was stopped does not begin again in the new one
	b.Write(Lead, "something else")
	b.is("give lead message: something else")

	// The same when they wrote something else before the swap.
	b.give(Lead, "something else")
	b.Stop(Lead, false)
	b.ends(Lead, Cut, "")
	b.Write(Lead, "third")
	b.give(Lead, "third")
	b.Swap(Lead)
	b.ends(Lead, Cut, "")
	b.Up(Lead, true)
	b.is("give lead message: third")
	b.give(Lead, "third")
	b.ends(Lead, Done, "")
	b.is()
}

func TestSwapWithAnUnclearMessage(t *testing.T) {
	b := start(t, usual)
	b.ends(Lead, Done, "")
	b.Write(Lead, "x")
	turn, _ := b.Begin(Lead, b.next(Lead).N)
	b.Gone(turn, "")
	b.Swap(Lead)
	b.Up(Lead, true)
	b.is() // the old one may have done it
	b.Decide(b.unclearOne("x"), true)
	b.is("give lead message: x")
}

func TestHand(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "a is done")
	b.Write("t1", "and more")
	b.give("t1", "and more")
	b.Hand(1, "claude", "opus")
	b.is("halt t1")
	b.ends("t1", Cut, "")
	if x := b.number(1); x.Agent != "claude" || x.Model != "opus" || x.Talk != 2 {
		t.Errorf("%+v", x)
	}
	b.is("give t1 task: a")
	b.give("t1", "a")
	b.ends("t1", Done, "a is done again")
	b.give("t1", "and more")

	// A stop that comes after it counts.
	b.Hand(1, "pi", "")
	b.Stop("t1", false)
	b.ends("t1", Cut, "")
	b.states(Halted)
	b.is()
	b.Hand(9, "pi", "")
}

func TestOldTurnsCountForNothing(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	old := b.give("t1", "a")
	b.Gone(old, "it crashed")
	b.GoOn("t1")
	b.give("t1", "Go on where you were stopped.")
	b.Ended(old, Outcome{Done, "old"}, false)
	b.Gone(old, "old")
	b.Refused(old, "old")
	b.Asks(old, true)
	b.states(Working)
	if _, _, err := b.Propose(old, wishes("x"), false); err == nil || err.Error() != "This turn is over, so nothing was done." {
		t.Error(err)
	}
	if _, err := b.Tell(old, "t1", "x"); err == nil {
		t.Error("an old turn writes")
	}
	if b.StopTask(old, "t1") == nil {
		t.Error("an old turn stops")
	}
}

func TestATurnByItself(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "the build runs")
	b.ends(Lead, Done, "")
	b.give(Lead, "the build runs")
	b.ends(Lead, Done, "")
	turn := b.Woke("t1")
	if turn == 0 || b.Woke("t1") != 0 {
		t.Error("it has no turn, or two")
	}
	b.states(Working)
	b.Ended(turn, Outcome{Done, "the build is done"}, false)
	b.is("give lead report: the build is done")

	b.Stop("t1", false)
	b.GoOn("t1")
	b.Hand(1, "pi", "")
	b.Stop("t1", false)
	b.Woke("t1")
	b.is("halt t1", "give lead report: the build is done + note: The person stopped t1. Ask them before you go on with that.")
	if b.Woke("nobody") != 0 {
		t.Error("nobody wakes")
	}
}

// What is due after the window was closed at any moment.
func TestClosing(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a", "b", "c", "d")
	b.give("t1", "a")
	b.give("t2", "b")
	b.ends("t2", Done, "b is done")
	b.hands("t1", "a1")
	b.ends("t1", Done, "not yet")
	turn, _ := b.Begin("t3", b.next("t3").N)
	b.Stop("t4", false)
	b.ends("tile", Done, "")
	b.Write("tile", "on its way")
	if _, err := b.Begin("tile", b.next("tile").N); err != nil {
		t.Fatal(err)
	}
	b.Write("tile", "not sent")
	b.Propose(b.turn(Lead), wishes("e"), false)
	b.states(Finishing, Finished, Working, Halted, Ready, Proposed)

	if back := b.again(); !slices.Equal(back, []string{"not sent"}) {
		t.Errorf("back came %q", back)
	}
	b.states(CutOff, Finished, CutOff, Halted, CutOff, Proposed)
	b.is("ask") // the question comes back, and nothing goes on by itself
	if got := b.Open(); !slices.Equal(got, []Who{Lead, "tile", "t1", "t3", "t5"}) {
		t.Errorf("open are %v", got)
	}
	b.Ended(turn, Outcome{Done, "old"}, false)
	b.states(CutOff, Finished, CutOff, Halted, CutOff, Proposed)

	if b.Yes(b.asks[0].N, false) {
		t.Error("nobody waits for this answer any more")
	}
	const lead = "give lead report: b is done + note: The person stopped t4. Ask them before you go on with that. + note: The person said yes: you may start t6."
	b.is(lead, "give t6 task: e")
	b.GoOn("t3")
	b.GoOn("t5")
	b.is("give t3 task: c", lead, "give t5 task: a1", "give t6 task: e")
	if n := b.give("t3", "c"); n <= turn {
		t.Errorf("turn %d comes after %d", n, turn)
	}
	b.give("t5", "a1")
	b.ends("t5", Done, "a1 is done")
	b.states(CutOff, Finished, Working, Halted, Finished, Ready)
	b.GoOn("t1")
	b.is(lead, "give t6 task: e", "give t1 report: a1 is done")

	// The person decides about what was on its way.
	b.unclearOne("on its way")

	// One that was not told to go on here needs a yes, whoever writes to it.
	b.give(Lead, "b is done")
	if asked, _ := b.Tell(b.turn(Lead), "t2", "x"); !asked {
		t.Error("it goes on without a yes in this window")
	}
}

func TestANoAfterClosing(t *testing.T) {
	b := start(t, usual)
	b.Propose(b.turn(Lead), wishes("a", "b"), false)
	b.again()
	b.No(1)
	b.states()
	b.Write(Lead, "hm")
	b.is("give lead message: hm + note: The person said no: don't start t1, t2. Ask them what they would like instead.")
	b.give(Lead, "hm")
	if n, _, _ := b.Propose(b.turn(Lead), wishes("c"), false); n[0] != 3 {
		t.Errorf("a number is used twice: %d", n)
	}
	if b.No(1) || b.Yes(1, true) {
		t.Error("it is answered twice")
	}
}

// Whatever is wrong with a file, the rest of the window opens.
func TestAFileThatDoesNotFit(t *testing.T) {
	good := func() Saved {
		b := start(t, usual)
		b.hands(Lead, "a", "b")
		b.give("t1", "a")
		b.hands("t1", "a1")
		b.Tell(b.turn(Lead), "t1", "x")
		b.Propose(b.turn(Lead), wishes("c"), false)
		b.Stop("t2", false)
		b.Tell(b.turn(Lead), "t2", "go on")
		b.Write(Lead, "mine")
		return b.Save()
	}
	if _, _, err := Load(good(), usual); err != nil {
		t.Fatal(err)
	}
	mail := func(s *Saved, k Kind) *Mail {
		return &s.Mail[slices.IndexFunc(s.Mail, func(m Mail) bool { return m.Kind == k })]
	}
	for name, spoil := range map[string]func(s *Saved){
		"a number below zero":       func(s *Saved) { s.Alone = -1 },
		"two of the same":           func(s *Saved) { s.Seats[1].Who = Lead },
		"nobody":                    func(s *Saved) { s.Seats[1].Who = "" },
		"no conversation":           func(s *Saved) { s.Seats[1].Talk = 0 },
		"a turn from the future":    func(s *Saved) { s.Seats[1].Turn = 99 },
		"a turn below zero":         func(s *Saved) { s.Seats[1].Turn = -1 },
		"one turn for two":          func(s *Saved) { s.Tasks[0].Turn = s.Seats[0].Turn },
		"stopped by whom":           func(s *Saved) { s.Seats[1].Stopped = "me" },
		"a task called lead":        func(s *Saved) { s.Tasks[0].Who = Lead },
		"a task with another name":  func(s *Saved) { s.Tasks[0].Who = "t9" },
		"a task from the future":    func(s *Saved) { s.Tasks[0].Who, s.Tasks[0].N = "t99", 99 },
		"tasks in another order":    func(s *Saved) { s.Tasks[0], s.Tasks[1] = s.Tasks[1], s.Tasks[0] },
		"given out by itself":       func(s *Saved) { s.Tasks[0].By = "t1" },
		"given out by a later one":  func(s *Saved) { s.Tasks[0].By = "t3" },
		"given out by nobody":       func(s *Saved) { s.Tasks[0].By = "" },
		"files of a later one":      func(s *Saved) { s.Tasks[0].Files = "t2" },
		"files of itself":           func(s *Saved) { s.Tasks[0].Files = "t1" },
		"ended how":                 func(s *Saved) { s.Tasks[0].Last.How = "well" },
		"waits for itself":          func(s *Saved) { s.Tasks[0].Waits = []Who{"t1"} },
		"waits for each other":      func(s *Saved) { s.Tasks[1].Waits = []Who{"t1"}; s.Tasks[0].Waits = []Who{"t2"} },
		"later for itself":          func(s *Saved) { s.Tasks[0].Later = []Who{"t1"} },
		"at work without a yes":     func(s *Saved) { s.Tasks[3].Turn = s.Turns; s.Seats[0].Turn = 0 },
		"files without a yes":       func(s *Saved) { s.Tasks[3].Has = true },
		"ended without a yes":       func(s *Saved) { s.Tasks[3].Last.How = Done },
		"waited for without a yes":  func(s *Saved) { s.Tasks[3].Waits = []Who{Lead} },
		"nobody asks":               func(s *Saved) { s.Asks = s.Asks[1:] },
		"a question by nobody":      func(s *Saved) { s.Asks[0].From = "t9" },
		"a question of another":     func(s *Saved) { s.Asks[0].From = "tile" },
		"a question about nothing":  func(s *Saved) { s.Asks[1].To = "" },
		"about both":                func(s *Saved) { s.Asks[0].To = "t1" },
		"about nobody":              func(s *Saved) { s.Asks[1].To = "t9" },
		"about one without a yes":   func(s *Saved) { s.Asks[1].To = "t4" },
		"about one that has a yes":  func(s *Saved) { s.Asks[0].Tasks[0] = 1 },
		"asked twice":               func(s *Saved) { s.Asks[0].Tasks = []int{4, 4} },
		"questions in no order":     func(s *Saved) { s.Asks[0].N = 9 },
		"a question from later":     func(s *Saved) { s.Asks[1].N = 99 },
		"messages in no order":      func(s *Saved) { s.Mail[0].N = 9 },
		"a message from later":      func(s *Saved) { s.Mail[len(s.Mail)-1].N = 99 },
		"a message to nobody":       func(s *Saved) { s.Mail[0].To = "t9" },
		"a message from nobody":     func(s *Saved) { mail(s, Assignment).From = "t9" },
		"a message without a yes":   func(s *Saved) { mail(s, Assignment).To = "t4" },
		"the app as an agent":       func(s *Saved) { mail(s, Assignment).App = true },
		"an unknown way":            func(s *Saved) { s.Mail[0].Way = "lost" },
		"unclear for an agent":      func(s *Saved) { mail(s, Assignment).Way = Unclear },
		"an unknown kind":           func(s *Saved) { s.Mail[0].Kind = "order" },
		"a report by the person":    func(s *Saved) { s.Mail[0].Kind = Report },
		"a note by an agent":        func(s *Saved) { mail(s, Assignment).Kind = Note },
		"another task":              func(s *Saved) { mail(s, Assignment).Text = "rm -rf" },
		"a task for a tile":         func(s *Saved) { mail(s, Assignment).To = "tile" },
		"a task twice":              func(s *Saved) { m := *mail(s, Assignment); m.N = 98; s.Mails = 98; s.Mail = append(s.Mail, m) },
		"sent, but not with a turn": func(s *Saved) { m := &s.Mail[len(s.Mail)-1]; m.Way = Sent },
		"sent with an old turn":     func(s *Saved) { m := &s.Mail[len(s.Mail)-1]; m.Way, m.Turn = Sent, s.Seats[1].Turn },
		"held by an agent":          func(s *Saved) { mail(s, Assignment).Held = true },
	} {
		s := good()
		spoil(&s)
		c, back, err := Load(s, usual)
		if err == nil {
			t.Errorf("%s: it opens", name)
			continue
		}
		if len(c.tasks)+len(c.seats)+len(c.mail) > 0 {
			t.Errorf("%s: a part is there", name)
		}
		if !strings.HasPrefix(err.Error(), "the saved tasks don't fit together: ") {
			t.Errorf("%s: %v", name, err)
		}
		if !slices.ContainsFunc(back, func(m Mail) bool { return m.Text == "mine" }) {
			t.Errorf("%s: what the person wrote is gone", name)
		}
	}
}

// What was saved is not changed by what happens afterwards.
func TestSaveSharesNothing(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.Propose(b.turn(Lead), wishes("b", "c"), false)
	s := b.Save()
	before := fmt.Sprintf("%+v", s)
	b.asks[0].Tasks[0] = 9
	b.tasks[0].Waits[0] = "x"
	b.give("t1", "a")
	b.StopAll()
	if got := fmt.Sprintf("%+v", s); got != before {
		t.Errorf("%s\nbecame\n%s", before, got)
	}
}
