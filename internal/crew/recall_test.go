package crew

import "testing"

func TestRefusalsDoNotAsk(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	turn := b.turn(Lead)
	for _, want := range [][]Wish{nil, wishes(" ")} {
		if ns, asked, err := b.Propose(turn, want, false); err == nil || asked || len(ns) != 0 {
			t.Fatal(ns, asked, err)
		}
	}
	if asked, err := b.Tell(turn, "t1", " "); err == nil || asked {
		t.Fatal(asked, err)
	}
	if len(b.Questions()) != 0 {
		t.Fatal(b.Questions())
	}
}
func TestWakeTransfersWatchers(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "done")
	if b.Woke("t1") == 0 {
		t.Fatal("did not wake")
	}
	task, _ := b.Task(1)
	if len(task.Later) != 0 || len(task.Waits) != 1 || task.Waits[0] != Lead {
		t.Fatal(task)
	}
}
func TestAgentStopDropsQueuedMessage(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	turn := b.turn(Lead)
	if asked, err := b.Tell(turn, "t1", "extra"); asked || err != nil {
		t.Fatal(asked, err)
	}
	if err := b.StopTask(turn, "t1"); err != nil {
		t.Fatal(err)
	}
	for _, m := range b.Mail("t1") {
		if m.Text == "extra" {
			t.Fatal(m)
		}
	}
}
func TestRecallLeavesOtherMailWaiting(t *testing.T) {
	b := start(t, usual)
	b.ends(Lead, Done, "")
	b.Note(Lead, "notice")
	id := b.Write(Lead, "first")
	turn, err := b.Begin(Lead, id, b.Due()[0].With...)
	if err != nil {
		t.Fatal(err)
	}
	next := b.Write(Lead, "second")
	back := b.Recalled(turn)
	if len(back) != 1 || back[0].N != id {
		t.Fatal(back)
	}
	mail := b.Mail(Lead)
	if len(mail) != 2 || mail[1].N != next {
		t.Fatal(mail)
	}
	for _, m := range mail {
		if m.Way != Waiting || m.Turn != 0 {
			t.Fatal(m)
		}
	}
}

func TestTakeBackOne(t *testing.T) {
	b := start(t, usual)
	first := b.Write(Lead, "same")
	second := b.Write(Lead, "same")
	b.Note(Lead, "note")
	mail := b.Mail(Lead)
	note := mail[len(mail)-1].N
	for _, id := range []int{0, note, mail[0].N} {
		if _, ok := b.TakeBackOne(id); ok {
			t.Fatal(id)
		}
	}
	if m, ok := b.TakeBackOne(second); !ok || m.N != second || m.Text != "same" {
		t.Fatal(m, ok)
	}
	if _, ok := b.TakeBackOne(second); ok {
		t.Fatal("returned twice")
	}
	b.ends(Lead, Done, "")
	turn, err := b.Begin(Lead, first, b.Due()[0].With...)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.TakeBackOne(first); ok {
		t.Fatal("in flight")
	}
	b.Gone(turn, "lost")
	if _, ok := b.TakeBackOne(first); ok {
		t.Fatal("uncertain")
	}
}

func TestStoppingLastChildReleasesParentReport(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "parent")
	b.give("t1", "parent")
	b.hands("t1", "child")
	b.ends("t1", Done, "parent done")
	if err := b.StopTask(b.turn(Lead), "t2"); err != nil {
		t.Fatal(err)
	}
	for _, m := range b.Mail(Lead) {
		if m.Kind == Report && m.From == "t1" && m.Text == "parent done" {
			return
		}
	}
	t.Fatal(b.Mail(Lead))
}

func TestWriteWhileSourceBusy(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "")
	b.Propose(b.turn(Lead), []Wish{{Title: "b", Text: "b", Agent: "pi", Files: "t1"}}, false)
	b.Yes(b.asks[0].N, false)
	b.Write("t1", "more")
	b.give("t1", "more")
	b.Write("t2", "extra")
	if b.State(2) != WaitsFor {
		t.Error(b.State(2))
	}
	if _, err := b.Begin("t2", b.next("t2").N); err != ErrNotDue {
		t.Fatal(err)
	}
	b.ends("t1", Done, "")
	b.give("t2", "b")
}

func TestChangedDelivery(t *testing.T) {
	c := New(usual)
	c.Seat(Lead)
	c.Up(Lead, true)
	c.Write(Lead, "A")
	a := c.Due()[0]
	c.Write(Lead, "B")
	if _, err := c.Begin(a.To, a.Mail.N, a.With...); err != ErrNotDue {
		t.Fatal(err)
	}
	a = c.Due()[0]
	if len(a.With) != 1 {
		t.Fatal(a)
	}
	if _, ok := c.TakeBackOne(a.With[0].N); !ok {
		t.Fatal(a)
	}
	if _, err := c.Begin(a.To, a.Mail.N, a.With...); err != ErrNotDue {
		t.Fatal(err)
	}
}

func TestSeatBeforeTask(t *testing.T) {
	b := start(t, usual)
	b.Seat("t1")
	b.Seat(Person)
	b.hands(Lead, "a")
	if _, _, err := Load(b.Save(), usual); err != nil {
		t.Fatal(err)
	}
}

func TestWokeCutOffResumesWithoutDuplicateReport(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "first done")
	b.ends(Lead, Done, "")
	b.give(Lead, "first done")
	b.ends(Lead, Done, "")

	// Reopening during a turn the tool started by itself leaves it cut off.
	// GoOn must tell it to continue instead of replaying the old report.
	if b.Woke("t1") == 0 {
		t.Fatal("did not wake")
	}
	b.again()
	if b.State(1) != CutOff {
		t.Fatalf("got %s, want cut off", b.State(1))
	}
	b.GoOn("t1")
	for _, m := range b.Mail(Lead) {
		if m.Kind == Report {
			t.Fatalf("replayed old report: %+v", m)
		}
	}
	b.give("t1", "Go on where you were stopped.")
	b.ends("t1", Done, "second done")
	b.GoOn(Lead)
	b.is("give lead report: second done")

	// Cutting off a self-started turn without closing also stays cut off.
	b.give(Lead, "second done")
	b.ends(Lead, Done, "")
	turn := b.Woke("t1")
	b.Ended(turn, Outcome{How: Cut}, false)
	if b.State(1) != CutOff {
		t.Fatalf("got %s, want cut off", b.State(1))
	}
	b.GoOn("t1")
	b.give("t1", "Go on where you were stopped.")
	b.ends("t1", Done, "third done")
	b.is("give lead report: third done")
}
