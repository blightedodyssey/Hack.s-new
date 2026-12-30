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
			turn, err := b.Begin(to, a.Mail.N, a.With...)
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
	if _, err := b.Tell(b.turn(Lead), named(n[0]), "x"); err == nil || b.Write(named(n[0]), "x") != 0 {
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
	turn, _ = b.Begin(Lead, b.next(Lead).N, b.Due()[0].With...)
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
	for _, who := range []Who{Lead, "tile"} {
		b.ends(who, Done, "")
		b.Write(who, "one")
		b.Write(who, "two")
	}
	// The lead gets all at once. For the others each is a piece of work.
	b.is("give lead message: one + message: two", "give tile message: one")
	b.give(Lead, "one")
	b.give("tile", "one")
	b.is()
	b.ends(Lead, Done, "")
	b.is()

	// They can take back what has not gone out.
	if back := b.TakeBack("tile"); len(back) != 1 || back[0].Text != "two" {
		t.Errorf("back came %+v", back)
	}
	b.ends("tile", Done, "")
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

	// The new one gets all that the old one was not through with, and no more.
	b.is("give lead message: begin + report: a is done + message: later")
	b.give(Lead, "begin")
	b.ends(Lead, Done, "")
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

	// It gets well by itself, after a failure and in a new window.
	for name, breaks := range map[string]func(b *bench){
		"a failure": func(b *bench) { b.ends("t1", Failed, "no more credit") },
		"a close":   func(b *bench) { b.again() },
	} {
		b := start(t, usual)
		b.hands(Lead, "a")
		b.give("t1", "a")
		breaks(b)
		b.Woke("t1")
		b.ends("t1", Done, "all is well")
		if b.State(1) != Finished || len(b.Open()) > 0 && b.Open()[0] != Lead {
			t.Errorf("after %s: it is %s", name, b.State(1))
		}
		if !b.has(Lead, func(m *Mail) bool { return m.Kind == Report && m.Text == "all is well" }) {
			t.Errorf("after %s: the lead does not hear of it", name)
		}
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

// How deep a task lies is not in the file. It is known again anyway.
func TestDepthAfterClosing(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.hands("t1", "a1")
	b.again()
	b.GoOn("t2")
	b.give("t2", "a1")
	if _, _, err := b.Propose(b.turn("t2"), wishes("x"), false); err == nil {
		t.Error("it starts others")
	}
}

// Nothing that counts in one window only goes over to the next, however the crew
// gets there.
func TestNoYesIsSaved(t *testing.T) {
	b := start(t, usual)
	b.Propose(b.turn(Lead), wishes("a"), false)
	b.Yes(1, true)
	b.give("t1", "a")
	b.Asks(b.turn("t1"), true)
	b.Ended(b.turn(Lead), Outcome{Done, ""}, true)
	c, _, err := Load(b.Save(), usual)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range c.everyone() {
		if p.agreed || p.awake || p.always || p.up || p.asks || p.counts > 0 {
			t.Errorf("%+v", p)
		}
	}
}

// A task goes to another agent also in a window in which it has not worked yet. The
// line to go on is for the old one, and so is how it ended there.
func TestHandAfterClosing(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Failed, "no more credit")
	b.again()
	b.GoOn("t1")
	b.is("give t1 go on: Go on where you were stopped.")
	b.Hand(1, "pi", "")
	b.is("give t1 task: a")
	if last := b.number(1).Last; last != (Outcome{}) {
		t.Errorf("it has %+v from another agent", last)
	}
	b.give("t1", "a")
	b.ends("t1", Done, "")
	b.is()

	b.again()
	b.Hand(1, "codex", "")
	b.is("give t1 task: a")
}

func TestGoOnForNobody(t *testing.T) {
	b := start(t, usual)
	b.Propose(b.turn(Lead), wishes("a"), false)
	before := fmt.Sprintf("%+v", b.Save())
	b.GoOn("t9")
	b.GoOn("t1")
	b.GoOn(Lead) // it works
	if got := fmt.Sprintf("%+v", b.Save()); got != before {
		t.Errorf("%s\nbecame\n%s", before, got)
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
		"a task before the first":   func(s *Saved) { s.Tasks[1].Who, s.Tasks[1].N = "t0", 0 },
		"more tasks than made":      func(s *Saved) { s.Made-- },
		"two messages as one":       func(s *Saved) { s.Mail[1].N = s.Mail[0].N },
		"two questions as one":      func(s *Saved) { s.Asks[1].N = s.Asks[0].N },
		"about a task that is not":  func(s *Saved) { s.Asks[0].Tasks[0] = 9 },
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
		"thinks how":                func(s *Saved) { s.Tasks[0].Effort = "--resume x" },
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
		// All that the person wrote and that no agent has for sure.
		lost := slices.ContainsFunc(s.Mail, func(m Mail) bool { return m.Way == "lost" })
		if n := len(back); n == 0 || back[n-1].Text != "mine" || (n == 2) != lost {
			t.Errorf("%s: back comes %+v", name, back)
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

// Whatever the person does, agents may go on by themselves again.
func TestEveryWordOfThePersonCounts(t *testing.T) {
	for name, does := range map[string]func(b *bench){
		"writes": func(b *bench) { b.Write("t1", "x") },
		"yes":    func(b *bench) { b.Yes(b.asks[0].N, false) },
		"no":     func(b *bench) { b.No(b.asks[0].N) },
		"go on":  func(b *bench) { b.GoOn("tile") },
		"hands":  func(b *bench) { b.Hand(1, "codex", "") },
	} {
		b := start(t, Limits{Working: 3, Tasks: 12, Depth: 2, Alone: 1})
		b.hands(Lead, "a")
		b.Propose(b.turn(Lead), wishes("b"), false)
		b.ends("tile", Cut, "")
		b.give("t1", "a")
		b.ends("t1", Done, "")
		if b.alone != 1 {
			t.Fatal(b.alone)
		}
		if does(b); b.alone != 0 {
			t.Errorf("%s: %d", name, b.alone)
		}
	}
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "")
	b.Write("t1", "x")
	b.Begin("t1", b.next("t1").N)
	b.again()
	b.alone = 1
	if b.Decide(b.unclearOne("x"), true); b.alone != 0 {
		t.Errorf("a decision: %d", b.alone)
	}
}

func TestOnlyWhatIsDueBegins(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a", "b")
	one, two := b.next("t1").N, b.next("t2").N
	for to, n := range map[Who]int{"t1": two, "t2": one, Lead: one, "t9": one} {
		if _, err := b.Begin(to, n); err != ErrNotDue {
			t.Errorf("%s gets message %d: %v", to, n, err)
		}
	}
}

func TestExactlyAsManyAsAllowed(t *testing.T) {
	b := start(t, Limits{Working: 3, Tasks: 2, Depth: 1, Alone: 30})
	b.hands(Lead, "a", "b")
	if _, asked, err := b.Propose(b.turn(Lead), wishes("c"), false); err == nil || asked {
		t.Errorf("asked %v, %v", asked, err)
	}
}

// One takes files along only when nobody works on them any more.
func TestFilesOfOneThatWorks(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.hands("t1", "a1")
	b.ends("t1", Done, "")
	again := []Wish{{Title: "b", Text: "b", Agent: "pi", Files: "t1"}}
	if _, _, err := b.Propose(b.turn(Lead), again, false); err == nil {
		t.Error("its own task still works")
	}
	b.give("t2", "a1")
	b.ends("t2", Done, "")
	b.give("t1", "")
	b.ends("t1", Done, "")
	b.Write("t1", "x")
	b.give("t1", "x")
	if _, _, err := b.Propose(b.turn(Lead), again, false); err == nil {
		t.Error("it works for the person")
	}
	b.ends("t1", Done, "")
	if _, _, err := b.Propose(b.turn(Lead), again, false); err != nil {
		t.Error(err)
	}
}

// What the person has talked about with a task itself is not reported to others.
func TestAfterAWordWithThePerson(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "a is done")
	b.ends(Lead, Done, "")
	b.give(Lead, "a is done")
	b.ends(Lead, Done, "")
	b.Write("t1", "and now?")
	b.give("t1", "and now?")
	b.ends("t1", Done, "well")
	b.is()
	b.Woke("t1")
	b.ends("t1", Done, "still well")
	b.is()
}

// A stop in the moment of a start takes back only what was about to go out there.
func TestRecallOfOne(t *testing.T) {
	b := start(t, usual)
	b.ends(Lead, Done, "")
	b.ends("tile", Done, "")
	b.Write(Lead, "x")
	b.Write("tile", "y")
	one, _ := b.Begin(Lead, b.next(Lead).N)
	two, _ := b.Begin("tile", b.next("tile").N)
	if back := b.Recalled(one); len(back) != 1 || back[0].Text != "x" {
		t.Errorf("back came %+v", back)
	}
	b.Write(Lead, "z") // its tool still runs
	b.is("give lead message: z")
	b.Took(two)
	b.ends("tile", Done, "")
	b.is("give lead message: z")

	b.hands2(Lead, "z", "a")
	turn, _ := b.Begin("t1", b.next("t1").N)
	b.Recalled(turn)
	b.states(Ready) // it did not fail
}

// hands2 gives one a message and has it give out tasks.
func (b *bench) hands2(who Who, message string, texts ...string) {
	b.t.Helper()
	b.give(who, message)
	b.hands(who, texts...)
}

func TestAToolThatEnds(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a", "b")
	b.give("t1", "a")
	b.give("t2", "b")
	b.Write("t1", "are you there?")
	b.Gone(b.turn("t1"), "it crashed")
	b.Gone(b.turn("t2"), "")
	b.is("give t1 message: are you there?") // that is tried again
	b.Gone(b.turn(Lead), "")
	b.Write(Lead, "and you?")
	b.is("give t1 message: are you there?") // the lead's tool has to start again first
	b.Up(Lead, true)
	b.is("give t1 message: are you there?", "give lead message: and you? + report: It ended.")
}

// What an agent wanted before a stop does not come after it.
func TestAStopTakesAwayWhatWaited(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a", "b")
	b.give("t1", "a")
	b.Tell(b.turn(Lead), "t1", "faster")
	b.StopTask(b.turn(Lead), "t1")
	b.Tell(b.turn(Lead), "t1", "slower")
	b.ends("t1", Done, "")
	b.is("give t2 task: b", "give t1 message: slower")

	// Also one that the tool had not got yet. What it had is not forgotten.
	b.give("t1", "slower")
	b.ends("t1", Done, "")
	b.Tell(b.turn(Lead), "t1", "one more")
	turn, _ := b.Begin("t1", b.next("t1").N)
	b.StopTask(b.turn(Lead), "t1")
	b.Recalled(turn)
	b.GoOn("t1")
	b.is("give t2 task: b")
	b.Tell(b.turn(Lead), "t1", "that")
	b.give("t1", "that")
	b.StopTask(b.turn(Lead), "t1")
	b.ends("t1", Cut, "")
	b.is("give t2 task: b")
	b.GoOn("t1")
	b.is("give t2 task: b", "give t1 go on: Go on where you were stopped.")

	// Nor does that, when the person stops it once more.
	b.Stop("t1", false)
	b.Write("t1", "tell me")
	b.give("t1", "tell me")
	b.ends("t1", Done, "")
	b.is("give t2 task: b")
	b = start(t, usual)
	b.ends(Lead, Cut, "")
	b.GoOn(Lead)
	b.is("give lead go on: Go on where you were stopped.")
	b.Stop(Lead, false)
	b.Write(Lead, "tell me")
	b.give(Lead, "tell me")
	b.ends(Lead, Done, "")
	b.is()
}

// A question goes away with the one that asked it.
func TestAStopTakesBackTheQuestion(t *testing.T) {
	for _, stop := range []func(b *bench){
		func(b *bench) { b.StopTask(b.turn(Lead), "t1") }, func(b *bench) { b.Stop("t1", false) }, func(b *bench) { b.Stop(Lead, true) },
	} {
		b := start(t, usual)
		b.hands(Lead, "a")
		b.give("t1", "a")
		b.Propose(b.turn("t1"), wishes("c"), false)
		if stop(b); len(b.asks) != 0 || len(b.tasks) != 1 {
			t.Errorf("%d questions, %d tasks", len(b.asks), len(b.tasks))
		}
	}
	b := start(t, usual)
	b.Propose(b.turn(Lead), wishes("c"), false)
	if b.Stop(Lead, false); len(b.asks) != 0 || len(b.tasks) != 0 {
		t.Errorf("%d questions, %d tasks", len(b.asks), len(b.tasks))
	}
}

// Who had a report of a failure gets one when the task goes on after a stop, too.
func TestAStopAfterAFailure(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Failed, "no more tokens")
	b.ends(Lead, Done, "")
	b.give(Lead, "no more tokens")
	b.ends(Lead, Done, "")
	b.Stop("t1", false)
	b.GoOn("t1")
	b.give("t1", "Go on where you were stopped.")
	b.ends("t1", Done, "a is done")
	b.is("give lead report: a is done")
}

// Each unclear message has an answer of its own.
func TestTwoUnclearMessages(t *testing.T) {
	b := start(t, Limits{Working: 1, Tasks: 12, Depth: 2, Alone: 30})
	b.hands(Lead, "a", "b", "c")
	for _, s := range []string{"a", "b"} {
		who := Who(map[string]string{"a": "t1", "b": "t2"}[s])
		b.give(who, s)
		b.ends(who, Done, s+" is done")
		b.Write(who, "x"+s)
	}
	b.Begin("t1", b.next("t1").N)
	b.Begin("t2", b.next("t2").N)
	b.again()
	b.is()
	b.GoOn("t3")
	b.give("t3", "c")
	b.GoOn("t1")
	b.GoOn("t2")
	b.states(NeedsYou, NeedsYou, Working)
	n := map[string]int{}
	for _, m := range b.mail {
		if m.Way == Unclear {
			n[m.Text] = m.N
		}
	}
	b.Decide(n["xb"], false)
	b.states(NeedsYou, Finished, Working)
	b.Decide(n["xa"], true)
	b.is("give t1 message: xa") // it is the person's, so it needs no room
	b.Decide(99, true)
	b.is("give t1 message: xa")
}

// After closing, a word of an agent needs a yes, and after that it goes out.
func TestAYesToGoOnAfterClosing(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "")
	b.again()
	b.Write(Lead, "x")
	b.give(Lead, "x")
	if asked, err := b.Tell(b.turn(Lead), "t1", "more"); !asked || err != nil {
		t.Fatal(asked, err)
	}
	b.Yes(b.asks[0].N, false)
	b.is("give t1 message: more")

	// So does one to a task that the person stopped together with another.
	b.give("t1", "more")
	b.hands("t1", "a1")
	b.Stop("t1", true)
	b.ends("t1", Cut, "")
	if asked, _ := b.Tell(b.turn(Lead), "t2", "go"); !asked {
		t.Error("nobody was asked about t2")
	}
}

// Only an agent with a tile can get another conversation like this.
func TestATaskHasNoSwap(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.Swap("t1")
	b.Swap("t9")
	b.is()
}

// The answer goes to the one that asked, as long as its turn runs.
func TestTwoThatAsk(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.Propose(b.turn(Lead), wishes("b"), false)
	b.Propose(b.turn("t1"), wishes("c"), false)
	b.ends(Lead, Done, "")
	if b.Yes(b.asks[0].N, false) {
		t.Error("the lead does not wait any more")
	}
	if !b.No(b.asks[0].N) {
		t.Error("t1 still waits")
	}
	b.is("give t2 task: b")
	b.Write(Lead, "x")
	b.is("give t2 task: b", "give lead message: x + note: The person said yes: you may start t2.")
}

// A task is not done while something of it is open, and reports at once when that
// is no longer so.
func TestWhatKeepsATaskFromReporting(t *testing.T) {
	ask := func(b *bench) {
		b.Propose(b.turn("t1"), wishes("c"), false)
		b.ends("t1", Done, "a is done")
	}
	const done = "give lead report: a is done"
	for name, c := range map[string]struct {
		opens, closes func(b *bench)
		state         State
		want          string
	}{
		"a question":                 {ask, func(b *bench) { b.No(b.asks[0].N) }, NeedsYou, done},
		"a question, and a stop":     {ask, func(b *bench) { b.Stop("t1", false) }, NeedsYou, done},
		"a task that an agent stops": {func(b *bench) { b.hands("t1", "c"); b.give("t2", "c"); b.ends("t1", Done, "a is done") }, func(b *bench) { b.StopTask(b.turn(Lead), "t2"); b.ends("t2", Cut, ""); b.ends(Lead, Done, "") }, Finishing, done},
		"a task that they stop":      {func(b *bench) { b.hands("t1", "c"); b.give("t2", "c"); b.ends("t1", Done, "a is done") }, func(b *bench) { b.Stop("t2", false); b.ends("t2", Cut, ""); b.ends(Lead, Done, "") }, Finishing, done},
	} {
		b := start(t, usual)
		b.hands(Lead, "a")
		b.give("t1", "a")
		c.opens(b)
		if got := b.State(1); got != c.state {
			t.Errorf("%s: it is %s", name, got)
		}
		b.ends(Lead, Done, "")
		if b.due() == done {
			t.Errorf("%s: it has reported already", name)
		}
		b.Write(Lead, "x")
		b.give(Lead, "x")
		c.closes(b)
		if b.turn(Lead) != 0 {
			b.ends(Lead, Done, "")
		}
		if got := b.due(); got != c.want {
			t.Errorf("%s: due is %s", name, got)
		}
	}
}

func TestWhatTheWindowShows(t *testing.T) {
	b := start(t, usual)
	if _, ok := b.Task(1); ok || len(b.Tasks()) > 0 || b.Party("t1").Who != "" || b.Rests("t1") || b.Free("t1") || b.Limits() != usual {
		t.Error("there is no task yet")
	}
	b.hands(Lead, "a", "b")
	b.give("t1", "a")
	b.Propose(b.turn("t1"), wishes("a1"), false)
	b.Propose(b.turn(Lead), wishes("c"), false)
	b.Yes(b.Questions()[1].N, true)
	one, _ := b.Task(1)
	if list := b.Tasks(); one.Text != "a" || len(list) != 4 || list[1].Text != "b" || b.Party("t1").Turn != b.turn("t1") {
		t.Errorf("%+v, %+v", one, list)
	}
	if got := b.Awaits(Lead); !slices.Equal(got, []int{1, 2, 4}) || len(b.Awaits("t1")) > 0 {
		t.Errorf("the lead waits for %v", got)
	}
	if !b.Free(Lead) || b.Free("t1") {
		t.Error("who may give out tasks is wrong")
	}
	if got := b.Mail("t2"); len(got) != 1 || got[0].Text != "b" || got[0].Way != Waiting {
		t.Errorf("t2 has %+v", got)
	}

	// Nothing changes by what the window does with it.
	one.Waits[0], b.Questions()[0].Tasks[0], b.Mail("t2")[0].Text, b.Tasks()[1].Waits[0] = "x", 9, "x", "x"
	if q := b.Questions(); !slices.Equal(b.Awaits(Lead), []int{1, 2, 4}) || q[0].Tasks[0] != 3 || b.Mail("t2")[0].Text != "b" {
		t.Error("it was no copy")
	}

	// After a no to more messages they wait.
	b.Calm(false)
	b.ends("t1", Failed, "")
	b.ends(Lead, Done, "")
	if !b.Rests(Lead) || b.Rests("t1") || b.Rests("tile") {
		t.Errorf("who rests is wrong: %v, %v, %v", b.Rests(Lead), b.Rests("t1"), b.Rests("tile"))
	}
	if three, _ := b.Task(3); three.Depth() != 2 {
		t.Errorf("%+v", three)
	}
}

// Border-line can have an agent go on that announced something and did not do it.
func TestPrompt(t *testing.T) {
	b := start(t, usual)
	b.Prompt(Lead, "you said so")
	b.Prompt(Lead, "really")
	b.Prompt("t9", "x")
	b.ends(Lead, Done, "")
	b.is("give lead go on: really")
	b.Write(Lead, "something else") // takes its place
	b.is("give lead message: something else")
	b.give(Lead, "something else")
	b.ends(Lead, Done, "")
	b.is()

	// After a stop nothing goes on by itself, also not what waited before it.
	b.Prompt(Lead, "you said so")
	b.Stop(Lead, false)
	b.Prompt(Lead, "really")
	b.is()
	b.Write(Lead, "hm")
	b.is("give lead message: hm")

	// It is one of the messages that go on without the person.
	b = start(t, Limits{Working: 1, Tasks: 1, Depth: 1, Alone: 1})
	for i := range 2 {
		b.ends(Lead, Done, "")
		if b.Prompt(Lead, "go"); i == 0 {
			b.give(Lead, "go")
		}
	}
	b.is("calm")
}

func TestABeginningWithoutTheOldConversation(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.Yes(b.wants(Lead, "b"), true)
	b.Write(Lead, "later")
	b.Fresh(Lead) // it works
	if b.party(Lead).New || b.party(Lead).Talk != 1 {
		t.Error("it was thrown out of its work")
	}
	b.ends(Lead, Cut, "")
	b.TakeBack(Lead)
	b.Write(Lead, "and this")
	b.Fresh(Lead)
	b.Up(Lead, true)
	if b.party(Lead).Talk != 2 || b.Free(Lead) {
		t.Error("the new conversation has what was allowed in the old one")
	}
	b.is("give t1 task: a", "give t2 task: b", "give lead message: and this")
	b.TakeBack(Lead)
	b.is("give t1 task: a", "give t2 task: b") // what was cut short is not known any more
	if len(b.Open()) > 0 {
		t.Error("there is something to go on with")
	}
	b.give("t1", "a")
	b.ends("t1", Done, "a is done")
	b.is("give t2 task: b", "give lead report: a is done")

	b.Fresh("t1")
	if b.party("t1").Talk != 1 {
		t.Error("a task has no other conversation to begin")
	}
}

// wants has one ask for a task, and returns the number of the question.
func (b *bench) wants(who Who, text string) int {
	b.t.Helper()
	if _, _, err := b.Propose(b.turn(who), wishes(text), true); err != nil {
		b.t.Fatal(err)
	}
	return b.asks[len(b.asks)-1].N
}

func TestAConversationThatIsGone(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "a is done")
	b.ends(Lead, Done, "")
	b.give(Lead, "a is done")
	b.ends(Lead, Done, "")

	// The tool says so when it is to get the next message.
	b.Write("t1", "and more")
	turn, err := b.Begin("t1", b.next("t1").N)
	if err != nil {
		t.Fatal(err)
	}
	b.Unsent(turn)
	b.is("give t1 message: and more")
	b.Lost("t1")
	b.Lost("t7")
	if p := b.party("t1"); p.Talk != 2 {
		t.Errorf("%+v", p)
	}
	b.is("give t1 task: a") // it knows nothing of its task any more
	b.give("t1", "a")
	b.ends("t1", Done, "again")
	b.is("give t1 message: and more")

	// Whoever was stopped stays so.
	b.Stop(Lead, false)
	b.Lost(Lead)
	b.Up(Lead, true)
	b.Swap("tile") // it works, so the new one begins later
	if b.party(Lead).Stopped != ByPerson || b.party(Lead).Talk != 2 || b.party("tile").Talk != 1 {
		t.Errorf("%+v", b.party(Lead))
	}
}

// A task that was stopped has to go on with nothing that agents wanted, also when
// another conversation had it already.
func TestAStopAndANewConversation(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "")
	b.Tell(b.turn(Lead), "t1", "and this")
	b.give("t1", "and this")
	b.Stop("t1", false)
	b.Lost("t1")
	b.ends("t1", Cut, "")
	b.Write("t1", "only that")
	for _, s := range []string{"a", "only that"} {
		b.give("t1", s)
		b.ends("t1", Done, "")
	}
	if b.next("t1") != nil {
		t.Errorf("%+v is left", *b.next("t1"))
	}
}

func TestANoteWakesNobody(t *testing.T) {
	b := start(t, usual)
	b.Propose(b.turn(Lead), wishes("a"), false)
	b.Note("t1", "x") // nobody has said yes to it
	b.Note("t5", "x")
	b.ends(Lead, Done, "")
	b.Note(Lead, "the files are gone")
	b.is("ask")
	b.Write(Lead, "hm")
	b.is("ask", "give lead message: hm + note: the files are gone")
	if len(b.Mail("t1"))+len(b.Mail("t5")) > 0 {
		t.Error("nobody can get it")
	}
}

func TestWhoHears(t *testing.T) {
	b := start(t, usual)
	hears := func(want ...bool) {
		t.Helper()
		if got := []bool{b.Hears(Lead), b.Hears("t1"), b.Hears("t2")}; !slices.Equal(got, want) {
			t.Errorf("who hears is %v and not %v", got, want)
		}
	}
	b.hands(Lead, "a")
	b.Propose(b.turn(Lead), wishes("b"), true)
	hears(true, true, false)
	b.Yes(b.asks[0].N, false)
	b.give("t1", "a")
	b.give("t2", "b")
	b.ends("t2", Failed, "")
	b.Stop("t1", false)
	hears(true, false, false)
	b.GoOn("t1")
	b.GoOn("t2")
	b.ends(Lead, Failed, "")
	hears(false, false, true) // t1 is still being stopped
	b.Swap(Lead)
	hears(true, false, true)
	b.again()
	hears(false, false, false)
	b.GoOn(Lead)
	b.GoOn("t2")
	hears(true, false, true)
}

// After a no to more messages, another tool alone changes nothing.
func TestSwapOfOneThatRests(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends(Lead, Done, "")
	b.Calm(false)
	b.ends("t1", Done, "a is done")
	b.Swap(Lead)
	b.Up(Lead, true)
	b.is()
	b.Fresh(Lead)
	b.Up(Lead, true)
	b.is()
	b.Write(Lead, "hm")
	b.is("give lead message: hm + report: a is done")
}

// Handing a task over (or swapping the lead) while a tool-started turn is cut
// short must not leave the new conversation stuck in "cut off".
func TestHandDuringSelfStartedTurn(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "")
	b.Woke("t1")
	b.Hand(1, "pi", "")
	b.ends("t1", Cut, "")
	if got := b.State(1); got != Ready {
		t.Fatalf("State(1) = %q, want %q", got, Ready)
	}
	b.is("give t1 task: a")
}

// GoOn must not send a prompt before the person decides about an Unclear message.
func TestGoOnWaitsForUnclearMessage(t *testing.T) {
	b := start(t, usual)
	b.ends(Lead, Done, "")
	b.Write(Lead, "hello")
	if _, err := b.Begin(Lead, b.next(Lead).N); err != nil {
		t.Fatal(err)
	}
	b.again()
	b.unclearOne("hello")
	b.GoOn(Lead)
	b.is()
}

// One yes covers a plan in which one thread builds on another. It waits until
// that one is done, also over a restart, and a stop or a failure is not done.
func TestAThreadThatBuildsOnAnother(t *testing.T) {
	limits := Limits{Working: 2, Tasks: 7, Depth: 1, Alone: 20}
	for _, bad := range []int{-1, 1, 2, 3} {
		b := start(t, limits)
		want := wishes("a", "b")
		want[0].After = bad
		if _, _, err := b.Propose(b.turn(Lead), want, false); err == nil {
			t.Error(bad, "was taken")
		}
	}
	for _, how := range []How{Done, Failed} {
		b := start(t, limits)
		want := wishes("a", "b")
		want[1].After = 1
		if _, _, err := b.Propose(b.turn(Lead), want, false); err != nil {
			t.Fatal(err)
		}
		b.Yes(1, false)
		b.ends(Lead, Done, "")
		if got := b.tasks[1]; got.Files != "t1" || !got.Needs {
			t.Fatalf("%+v", got)
		}
		b.is("give t1 task: a")
		b.give("t1", "a")
		b.is()
		back, _, err := Load(b.Save(), limits)
		if err != nil || !back.number(2).Needs || back.ripe(back.number(2)) {
			t.Fatal(err)
		}
		b.ends("t1", how, "")
		if got := b.ripe(b.number(2)); got != (how == Done) {
			t.Errorf("after %s, b is ripe: %v", how, got)
		}
	}
}

// A task that failed goes to another agent. Who waits for it is not told of the
// failure that another try makes good, and gets the report of that one.
func TestRetry(t *testing.T) {
	limits := Limits{Working: 1, Tasks: 7, Depth: 1, Alone: 20}
	b := start(t, limits)
	b.hands(Lead, "a")
	b.ends(Lead, Done, "")
	if b.Retry(1, "claude", "") {
		t.Fatal("it has not failed")
	}
	b.give("t1", "a")
	b.ends("t1", Failed, "no quota")
	b.states(Broken)
	if !b.Retry(1, "claude", "m") {
		t.Fatal("no retry")
	}
	got := b.tasks[0]
	if got.Agent != "claude" || got.Model != "m" || !got.Tried || got.Has {
		t.Fatalf("%+v", got)
	}
	b.is("give t1 task: a")
	b.give("t1", "a")
	b.ends("t1", Done, "made it")
	b.is("give lead report: made it")
	back, _, err := Load(b.Save(), limits)
	if err != nil || !back.number(1).Tried {
		t.Fatal(err)
	}
}

// After closing, the yes to a task is also one for its report. Whoever waits for it
// gets that, and nothing else that was cut off goes on because of it.
func TestAYesToATaskIsAlsoForItsReport(t *testing.T) {
	// closed has two tasks at work and a lead that is through, when the window closes.
	closed := func() *bench {
		b := start(t, usual)
		b.hands(Lead, "a", "b")
		b.give("t1", "a")
		b.give("t2", "b")
		b.ends(Lead, Done, "handed out")
		return b
	}
	goesOn := func(b *bench, who Who) {
		t.Helper()
		b.GoOn(who)
		b.give(who, "Go on where you were stopped.")
	}

	b := closed()
	b.again()
	goesOn(b, "t1")
	b.is()
	b.ends("t1", Done, "a is done")
	b.states(Finished, CutOff)
	b.is("give lead report: a is done") // and t2 still waits for its own yes
	b.give(Lead, "a is done")
	if asked, _ := b.Tell(b.turn(Lead), "t2", "go"); !asked {
		t.Error("the lead lets t2 go on without the person")
	}
	if _, asked, _ := b.Propose(b.turn(Lead), wishes("c"), false); !asked {
		t.Error("the lead gives out work without the person")
	}

	// So is what the person writes to the task instead.
	b = closed()
	b.again()
	b.Write("t1", "go on")
	b.give("t1", "go on")
	b.ends("t1", Failed, "no more tokens")
	b.is("give lead report: no more tokens")

	// A no to one keeps nobody else from hearing.
	b = closed()
	b.again()
	b.Stop("t2", false)
	goesOn(b, "t1")
	b.ends("t1", Done, "a is done")
	b.is("give lead report: a is done + note: The person stopped t2. Ask them before you go on with that.")

	// A lead with something of its own to go on with has a yes of its own: when a report
	// from before did not reach it, when its turn was cut off, or when that failed.
	for name, leaves := range map[string]func(b *bench){
		"a report": func(b *bench) { b.ends("t2", Done, "b is done") },
		"a turn": func(b *bench) {
			b.Write(Lead, "and?")
			b.give(Lead, "and?")
		},
		"a failure": func(b *bench) {
			b.Write(Lead, "and?")
			b.give(Lead, "and?")
			b.ends(Lead, Failed, "no more tokens")
		},
	} {
		b := closed()
		leaves(b)
		b.again()
		if !slices.Contains(b.Open(), Lead) {
			t.Fatalf("%s: the person is not asked about the lead", name)
		}
		goesOn(b, "t1")
		b.ends("t1", Done, "a is done")
		if got := b.due(); got != "" {
			t.Errorf("%s: without a yes to the lead, due is\n%s", name, got)
		}
		b.GoOn(Lead)
		if got := b.due(); !strings.HasPrefix(got, "give lead ") || !strings.Contains(got, "report: a is done") {
			t.Errorf("%s: after the yes, due is\n%s", name, got)
		}
	}

	// One that the person had stopped waits for their word.
	b = closed()
	b.Stop(Lead, false)
	b.again()
	goesOn(b, "t1")
	b.ends("t1", Done, "a is done")
	b.is()
	if !b.Rests(Lead) {
		t.Error("the lead may go on, although the person stopped it")
	}
	b.Write(Lead, "and?")
	b.is("give lead message: and? + report: a is done")
}

// The same for one that a task gave out. Each on the way up has a yes of its own,
// because each was in the middle of its work.
func TestAYesToATaskOfATask(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.hands("t1", "a1")
	b.ends("t1", Done, "wait for a1")
	b.give("t2", "a1")
	b.ends(Lead, Done, "")
	b.again()
	b.GoOn("t2")
	b.give("t2", "Go on where you were stopped.")
	b.ends("t2", Done, "a1 is done")
	b.states(CutOff, Finished)
	b.is()
	b.GoOn("t1")
	b.give("t1", "a1 is done")
	b.ends("t1", Done, "a is done")
	b.is("give lead report: a is done")
}

// After a no to more messages, a report wakes nobody. That is so in a window that was
// opened again, and also when the person writes to the task and not to who waits for it.
func TestAReportAfterANoToMoreMessages(t *testing.T) {
	for _, again := range []bool{false, true} {
		b := start(t, usual)
		b.hands(Lead, "a")
		b.give("t1", "a")
		b.ends(Lead, Done, "")
		if again {
			b.again()
			b.GoOn("t1")
			b.give("t1", "Go on where you were stopped.")
		}
		b.Calm(false)
		b.Write("t1", "faster")
		b.ends("t1", Done, "")
		b.give("t1", "faster")
		b.ends("t1", Done, "a is done")
		b.is()
		b.Write(Lead, "and?")
		b.is("give lead message: and? + report: a is done")
	}
}

// A task keeps how much its agent is to think when the window opens again.
func TestATaskKeepsItsLevel(t *testing.T) {
	b := start(t, usual)
	_, asked, err := b.Propose(b.turn(Lead), []Wish{{Title: "a", Text: "a", Agent: "claude", Effort: "high", Ultracode: true}, {Title: "b", Text: "b", Agent: "codex"}}, false)
	if err != nil || !asked {
		t.Fatal(asked, err)
	}
	b.again()
	one, _ := b.Task(1)
	two, _ := b.Task(2)
	if one.Effort != "high" || !one.Ultracode || two.Effort != "" || two.Ultracode {
		t.Fatalf("%+v\n%+v", one, two)
	}
}
