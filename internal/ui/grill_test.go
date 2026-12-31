package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/grill"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

const plan = "an app that waters my plants"

// grilled is a leader's window in which the person has said yes to grilling a plan.
func grilled(t *testing.T) *led {
	t.Helper()
	l := leader(t)
	l.startsAgain()
	l.write(plan)
	l.lights()
	if l.theGrill() == nil || l.dialog != nil || !l.edit.Empty() {
		t.Fatal("it did not begin")
	}
	l.back()
	return l
}

// lights goes from the box with the modes to the yes.
func (l *led) lights() {
	l.Helper()
	l.keys("ctrl+]", "j")
	l.pick("Grill")
	l.shows("Grill this plan?", plan, "Nothing is built and no file changes before you say yes")
	l.pick("Light the grill")
}

// startsAgain lets the lead's tool be started again, as another puppet.
func (l *led) startsAgain() {
	p := l.panes[0]
	p.command = "/bin/true"
	p.Start = func(provider.Options) (provider.Session, error) { return &puppet{id: "lead"}, nil }
}

// reads goes down to the end of what is open.
func (l *led) reads() {
	l.Helper()
	for range 10 {
		l.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
}

// back has the lead's tool up again, after it was started with other tools.
func (l *led) back() {
	l.Helper()
	if p := l.panes[0]; p.state == starting {
		l.event(0, provider.Ready{})
	}
}

func (l *led) calls(tool, args string) string {
	l.Helper()
	l.event(0, provider.Call{ID: "c", Tool: tool, Args: json.RawMessage(args)})
	return l.heard()
}

// heard is what the lead was told last.
func (l *led) heard() string {
	did := l.lead().did
	return did[len(did)-1]
}

func (l *led) lead() *puppet { return l.tileOf(crew.Lead).sess.(*puppet) }

func (l *led) ends() { l.Helper(); l.event(0, provider.TurnEnded{}) }

const settled = `{"what":"An app that waters plants.","things":[{"about":"who","answer":"me"},{"about":"does","answer":"waters"},{"about":"does not","answer":"feed"},` +
	`{"about":"loss","answer":"a plant"},{"about":"goes wrong","answer":"decision 1"},{"about":"needs","answer":"a pump"},{"about":"done","answer":"one week alone"}]}`

func hole(n string) string {
	return `{"hole":` + n + `,"question":"And if the wifi dies?","choices":[{"label":"Water anyway"},{"label":"Wait","about":"until it is back"}],"pick":2,"why":"Too much water kills."}`
}

// asksAbout puts these holes on the list and asks about the first.
func (l *led) asksAbout(names ...string) {
	l.Helper()
	var add []map[string]string
	for _, n := range names {
		add = append(add, map[string]string{"hole": n, "about": "goes wrong"})
	}
	b, _ := json.Marshal(map[string]any{"add": add})
	l.calls(grill.ChangeHoles, string(b))
	l.calls(grill.AskPerson, hole("1"))
	l.ends()
}

// From a messy idea to a sheet that is handed on, with answers of every kind.
func TestGrillAllTheWay(t *testing.T) {
	l := grilled(t)
	if got := l.lead().told(); !strings.Contains(got, "wants their plan grilled") || !strings.HasSuffix(got, plan) {
		t.Fatal(got)
	}
	l.asksAbout("no wifi", "empty tank", "too much sun", "the price")
	l.shows("4 holes left", "Hole 1: And if the wifi dies?", "The agent would take this one: Too much water kills.", "You pick", "Not in this version", "Explain", "You should know this", "Stop here", "○ 2 empty tank", "· Who it's for", "Border-line · Grill", "Still raw in the middle.")

	l.answers("1")
	if got := l.heard(); !strings.Contains(got, "1. no wifi (goes wrong): the person decided: Water anyway.") || !strings.HasSuffix(got, "Hole 1: I take choice 1.") {
		t.Fatal(got)
	}
	l.shows("3 holes left")
	for _, x := range []struct{ hole, answer, says, count string }{
		{"2", "3", "Hole 2: you pick. Your choice 2 counts, as yours.", "2 holes left"},
		{"3", "5", "Hole 3: explain it in simpler words, with an example. Then ask me again.", "2 holes left"},
		{"3", "6", "Hole 3: you should know this. Look it up, or drop it.", "2 holes left"},
	} {
		l.calls(grill.AskPerson, hole(x.hole))
		l.ends()
		l.answers(x.answer)
		if got := l.heard(); !strings.HasSuffix(got, x.says) {
			t.Fatal(got)
		}
		l.shows(x.count)
	}
	if got := l.calls(grill.AskPerson, hole("3")); !strings.Contains(got, "false The person said that you should know hole 3.") {
		t.Fatal(got)
	}
	l.calls(grill.ChangeHoles, `{"close":[{"hole":3,"how":"found","answer":"it has a roof","why":"README.md says so"}]}`)
	l.shows("Hole 3, too much sun, was closed by Claude Code: README.md says so")
	l.calls(grill.AskPerson, hole("4"))
	l.ends()
	l.answers("at most ten euros")
	if got := l.heard(); !strings.HasSuffix(got, "Hole 4: at most ten euros") {
		t.Fatal(got)
	}
	if got := l.calls(grill.DoneAsking, `{}`); !strings.Contains(got, "false It is not whole yet: 7 of the seven things not settled") {
		t.Fatal(got)
	}
	l.calls(grill.SettleThings, settled)
	l.shows("No holes left")

	// Nobody of another company is here, so the same tool reads it afresh.
	l.calls(grill.DoneAsking, `{}`)
	l.ends()
	if len(l.panes) != 2 || len(l.helpers) == 0 {
		t.Fatalf("%d tiles", len(l.panes))
	}
	l.event(1, provider.Ready{})
	reader := l.panes[1].sess.(*puppet)
	if got := reader.told(); !strings.Contains(got, "only look for holes") || !strings.Contains(got, "Decision 4. And if the wifi dies?\n  at most ten euros") {
		t.Fatal(got)
	}
	l.event(1, provider.Approval{ID: "w", Question: "Write?", Files: []string{"a.txt"}})
	if got := reader.told(); !strings.HasSuffix(got, "approve w 0") {
		t.Fatal(got)
	}
	l.event(1, provider.Call{ID: "r", Tool: grill.ReportHoles, Args: json.RawMessage(`{"holes":[{"hole":"a leak","about":"loss"}]}`)})
	l.event(1, provider.TurnEnded{})
	if got := l.heard(); !strings.Contains(got, "5. a leak (loss): OPEN. The second agent found it") {
		t.Fatal(got)
	}
	l.shows("1 hole left")
	l.calls(grill.AskPerson, hole("5"))
	l.ends()
	l.answers("4")
	l.calls(grill.DoneAsking, `{}`)
	l.ends()
	l.shows("The answer sheet", "What it is", "Yes, give it to Claude Code to split into work")
	l.later(time.Second)
	l.reads()
	page := l.theGrill().Sheet().Markdown()
	for _, want := range []string{"## My decisions\n\n- Decision 1. And if the wifi dies?\n  Water anyway\n- Decision 4.", "Decision 2. And if the wifi dies?\n  Wait\n  Why: Too much water kills.", "## Not in this version\n\n- Decision 5.", "in a fresh conversation. It found 1 hole."} {
		if !strings.Contains(page, want) {
			t.Errorf("no %q in\n%s", want, page)
		}
	}
	l.keys("2", "enter")
	if got := l.heard(); !strings.Contains(got, "you can give out work again") || !strings.Contains(got, page) || !strings.HasSuffix(got, "I say yes to the answer sheet. Split it into work.") {
		t.Fatal(got)
	}
	if l.theGrill() != nil || l.modes.on != "" {
		t.Error("it is still being grilled")
	}
	// The sheet is kept, and can be read while the work goes on.
	l.keys("ctrl+]", "j")
	l.pick("Go on with Grill")
	l.shows("The answer sheet, as you gave it on", "Decision 1.")
	l.pick("Close")
	if l.theGrill() != nil {
		t.Error("looking at the sheet has the plan grilled again")
	}
	l.asks("pump")
	l.shows("Start this thread?")
	if got := l.calls(grill.ChangeHoles, `{}`); !strings.Contains(got, "false The mode Grill is not on.") {
		t.Error(got)
	}
}

// Nothing is built and no file changes before the yes to the sheet.
func TestGrillBuildsNothing(t *testing.T) {
	l := grilled(t)
	if got := l.calls(startThreads, `{"threads":[{"title":"x","task":"y"}]}`); !strings.Contains(got, "false Not before the person has said yes to the answer sheet.") || len(l.crew.Tasks()) != 0 {
		t.Error(got)
	}
	l.event(0, provider.Approval{ID: "w", Question: "Write?", Files: []string{"a.txt"}})
	if got := l.heard(); got != "approve w 0" || len(l.asking0()) != 0 {
		t.Error(got)
	}
	l.event(0, provider.Approval{ID: "x", Question: "Write?", Subject: ".git/config", Writes: true})
	if got := l.heard(); got != "approve x 0" || len(l.asking0()) != 0 {
		t.Error("a change to a file that is more than that:", got)
	}
	// A command asks as always.
	l.event(0, approval("run", "ls"))
	l.shows("Run this command?")
	l.answers("n")
	l.keep(l.panes[0])
	l.shows("Nothing goes into your folder from here")
	for _, key := range []string{"o", "v"} {
		l.keys("ctrl+]", key)
		l.shows("Claude Code asks first and stays in the built-in view")
		if l.dialog != nil || l.panes[0].cli {
			t.Error("it can work without asking")
		}
	}
}

func TestGrillClash(t *testing.T) {
	l := grilled(t)
	l.asksAbout("no wifi", "empty tank")
	l.answers("1")
	l.calls(grill.AskPerson, hole("2"))
	l.ends()
	l.answers("2")
	l.calls(grill.WhichOne, `{"one":1,"other":2,"why":"One waters, one waits."}`)
	l.ends()
	l.shows("Two of your answers clash: One waters, one waits. Which one holds?", "1 Water anyway", "2 Wait")
	l.answers("2")
	if got := l.heard(); !strings.HasSuffix(got, "My answer to hole 2 holds. Hole 1 is open again.") || !strings.Contains(got, "1. no wifi (goes wrong): OPEN.") {
		t.Error(got)
	}
	l.shows("1 hole left")
}

// The person has had enough. The sheet does not pretend to be finished, and the
// agent does nothing more by itself.
func TestGrillStopsEarly(t *testing.T) {
	l := grilled(t)
	l.asksAbout("no wifi", "empty tank", "the price")
	before := l.lead().told()
	l.answers("7")
	l.shows("The answer sheet: 3 holes still open", "Not finished: 3 holes still open")
	if l.lead().told() != before {
		t.Error("the agent went on")
	}
	l.hides("read it once more")
	l.keys("esc")
	l.shows("The answer sheet is ready. It is not finished: 3 holes still open", "Keep grilling")
	l.answers("2")
	if got := l.heard(); !strings.Contains(got, "send") || !strings.HasSuffix(got, "Keep grilling. Look for holes that are still in it.") {
		t.Error(got)
	}
}

// An agent that stops without a question does not leave the person with nothing.
func TestGrillGoesOn(t *testing.T) {
	l := grilled(t)
	l.ends()
	l.shows("The agent stopped, and it is not done", "Go on?", "Stop here")
	l.answers("1")
	if got := l.heard(); !strings.HasSuffix(got, "Go on.") {
		t.Error(got)
	}
	l.hides("Go on?")
	l.event(0, provider.TurnEnded{Err: "the limit is used up"})
	l.shows("Go on?")
	// A stop does not take away Border-line's own question.
	l.keys("esc")
	l.answers("look at the README first")
	if got := l.heard(); !strings.HasSuffix(got, "look at the README first") {
		t.Error(got)
	}
}

// When the second read comes to nothing, the sheet says so.
func TestGrillWithoutASecondReader(t *testing.T) {
	l := grilled(t)
	l.asksAbout("no wifi")
	l.answers("1")
	l.calls(grill.SettleThings, settled)
	l.calls(grill.DoneAsking, `{}`)
	l.ends()
	l.event(1, provider.Ready{})
	before := l.lead().told()
	l.event(1, provider.TurnEnded{Err: "the limit is used up"})
	l.shows("The answer sheet", "Yes, give it to")
	if page := l.theGrill().Sheet().Markdown(); !strings.Contains(page, "Not read by a second agent.") {
		t.Error(page)
	}
	if l.lead().told() != before {
		t.Error("the agent went on:", l.heard())
	}
	l.keys("esc")
	l.hides("is stuck")
}

// The list, the answers and the open question come back, and nothing goes on by
// itself.
func TestGrillComesBack(t *testing.T) {
	l := grilled(t)
	l.asksAbout("no wifi", "empty tank")
	l.answers("at most ten euros")
	l.calls(grill.AskPerson, hole("2"))
	l.ends()
	n := l.again()
	n.startsAgain()
	n.shows("1 hole left", "Hole 2: And if the wifi dies?", "● 1 no wifi")
	if got := n.lead().told(); strings.Contains(got, "send") {
		t.Fatal(got)
	}
	n.answers("1")
	n.back()
	got := n.lead().told()
	if !strings.Contains(got, "wants their plan grilled") || !strings.Contains(got, "the person decided: at most ten euros.") || !strings.HasSuffix(got, "Hole 2: I take choice 1.") {
		t.Fatal(got)
	}
}

func TestGrillSavesTheSheet(t *testing.T) {
	l := grilled(t)
	l.asksAbout("no wifi")
	l.answers("7")
	if err := os.WriteFile(filepath.Join(l.dir, "answer-sheet.md"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	save := func() {
		t.Helper()
		l.later(time.Second)
		l.reads()
		l.keys("3", "enter")
		l.shows("Put answer-sheet-2.md into ~/project?")
		l.later(time.Second)
		l.reads()
	}
	save()
	l.keys("enter")
	if _, err := os.Stat(filepath.Join(l.dir, "answer-sheet-2.md")); err == nil {
		t.Fatal("it is there without a yes")
	}
	l.answers("1") // looks at the sheet again
	save()
	l.keys("2", "enter")
	got, _ := os.ReadFile(filepath.Join(l.dir, "answer-sheet-2.md"))
	if string(got) != l.theGrill().Sheet().Markdown() {
		t.Errorf("%s", got)
	}
	if got, _ := os.ReadFile(filepath.Join(l.dir, "answer-sheet.md")); string(got) != "mine" {
		t.Errorf("%s", got)
	}
}

// In auto a file would change without a question. So the lead asks first as long as
// it is grilled, and goes back to auto after that.
func TestGrillInAuto(t *testing.T) {
	l := leader(t)
	l.startsAgain()
	p := l.panes[0]
	p.mode = provider.Auto
	first := l.lead()
	l.write(plan)
	l.lights()
	if p.state != starting || strings.Contains(first.told(), plan) {
		t.Fatal("it got the plan in auto")
	}
	l.back()
	if got := l.heard(); p.mode != provider.Ask || !strings.HasSuffix(got, plan) {
		t.Fatal(p.mode, got)
	}
	l.asksAbout("no wifi")

	// While it is paused the lead works as before, and nothing asks.
	l.keys("ctrl+]", "j")
	l.pick("Pause Grill")
	l.back()
	if p.mode != provider.Auto || len(l.asking0()) != 0 {
		t.Error(p.mode, len(l.asking0()))
	}
	l.hides("1 hole left")
	l.keys("ctrl+]", "j")
	l.pick("Go on with Grill")
	l.back()
	if p.mode != provider.Ask {
		t.Error("it went on in auto")
	}
	l.shows("1 hole left", "Hole 1: And if the wifi dies?")

	l.keys("ctrl+]", "j")
	l.pick("End Grill")
	l.back()
	if l.theGrill() != nil || p.mode != provider.Auto || len(l.asking0()) != 0 {
		t.Error(p.mode, len(l.asking0()))
	}
}

// The box with the modes can end the questions too.
func TestGrillStopsFromTheBox(t *testing.T) {
	l := grilled(t)
	l.asksAbout("no wifi")
	l.keys("ctrl+]", "j")
	l.pick("Stop the questions")
	l.shows("The answer sheet: 1 hole still open")
}

func TestGrillDoesNotBegin(t *testing.T) {
	l := leader(t)
	l.write(plan)
	l.keys("ctrl+]", "j")
	l.pick("Grill")
	l.pick("Not now")
	if l.theGrill() != nil || l.edit.String() != plan {
		t.Error("it began, or the plan is gone")
	}
}

// Without a plan in the prompt there is a box to write it in. What the lead
// suggests is shown as the lead's words.
func TestGrillAsksForThePlan(t *testing.T) {
	l := leader(t)
	l.keys("ctrl+]", "j")
	l.pick("Grill")
	l.shows("Which plan?", "What do you want to build?")
	l.do(tea.PasteMsg{Content: plan})
	l.keys("enter")
	l.shows("Grill this plan?", plan)
	l.startsAgain()
	l.pick("Light the grill")
	l.back()
	if got := l.heard(); !strings.HasSuffix(got, plan) {
		t.Error(got)
	}

	l = leader(t)
	l.says("grill me")
	l.calls(startMode, `{"mode":"grill","job":"`+plan+`","reason":"It has holes."}`)
	l.ends()
	l.shows("Claude Code wrote this down as your plan:", plan, "It has holes.")
	l.startsAgain()
	l.pick("Light the grill")
	l.back()
	if got := l.heard(); l.theGrill() == nil || !strings.HasSuffix(got, "Grill the plan that you wrote down for me.") || !strings.Contains(got, "as the agent that asks wrote it down") {
		t.Error(got)
	}
}

// A yes for the whole session was given to the tool as it ran then. So it is
// started again before it hears of the plan.
func TestGrillStartsTheToolAgain(t *testing.T) {
	l := leader(t)
	l.startsAgain()
	first := l.lead()
	l.write(plan)
	l.lights()
	if strings.Contains(first.told(), plan) || l.panes[0].state != starting {
		t.Error("the tool from before goes on")
	}
}

// What was begun while it was paused has to be over before it goes on.
func TestGrillWaitsForOtherWork(t *testing.T) {
	l := grilled(t)
	l.asksAbout("no wifi")
	l.keys("ctrl+]", "j")
	l.pick("Pause Grill")
	l.says("build something")
	l.keys("ctrl+]", "j")
	l.pick("Go on with Grill")
	if l.theGrill() != nil {
		t.Fatal("it goes on while the lead works")
	}
	l.asks("pump")
	l.answers("y")
	l.ends()
	l.keys("ctrl+]", "j")
	l.pick("Go on with Grill")
	l.shows("Threads are still at work.")
	if l.theGrill() != nil {
		t.Fatal("it goes on while a thread builds")
	}
}

// The lead can begin threads after the start box has opened.
func TestGrillStartBoxStays(t *testing.T) {
	l := leader(t)
	l.write(plan)
	l.keys("ctrl+]", "j")
	l.pick("Grill")
	l.crew.Give([]crew.Wish{{Title: "x", Text: "y", Agent: "claude"}})
	l.pick("Light the grill")
	l.shows("Grill this plan?")
	if l.theGrill() != nil {
		t.Error("it began while a thread builds")
	}
}

// The person asks back instead of answering, and can take back any answer.
func TestGrillAnswersAgain(t *testing.T) {
	l := grilled(t)
	l.asksAbout("no wifi", "empty tank")
	l.answers("what do you mean by that?")
	if got := l.calls(grill.AskPerson, hole("1")); !strings.Contains(got, "true The person is asked.") {
		t.Fatal(got)
	}
	l.ends()
	l.shows("2 holes left", "Before, the answer was: what do you mean by that?")
	l.answers("1")
	if got := l.calls(grill.AskPerson, hole("1")); !strings.Contains(got, "false Hole 1 is closed already.") {
		t.Fatal("the agent asks again about what the person chose:", got)
	}
	l.ends()
	l.keys("ctrl+]", "j")
	l.pick("Answer a hole again")
	l.pick("Hole 1, no wifi")
	if got := l.heard(); !strings.HasSuffix(got, "I want to answer hole 1 again. Ask me about it now.") || !strings.Contains(got, "1. no wifi (goes wrong): OPEN.") || !strings.Contains(got, plan) {
		t.Fatal(got)
	}
	l.shows("2 holes left")
}

// Stopping also stops the second reader.
func TestGrillStopsTheReader(t *testing.T) {
	l := grilled(t)
	l.asksAbout("no wifi")
	l.answers("1")
	l.calls(grill.SettleThings, settled)
	l.calls(grill.DoneAsking, `{}`)
	l.ends()
	l.event(1, provider.Ready{})
	reader := l.panes[1].sess.(*puppet)
	l.keys("ctrl+]", "j")
	l.pick("Stop the questions")
	if got := reader.told(); !strings.Contains(got, "interrupt") {
		t.Error(got)
	}
	l.shows("Not read by a second agent.")
}

// In a small window the list is one row, and the question can still be answered.
func TestGrillInASmallWindow(t *testing.T) {
	l := grilled(t)
	l.w, l.h = 80, 24
	l.relayout()
	l.asksAbout("no wifi", "empty tank")
	l.shows("2 holes left", "Hole 1:")
	l.later(time.Second)
	l.reads()
	l.answers("1")
	l.shows("1 hole left: empty tank")
}
