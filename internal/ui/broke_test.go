package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// These tests play the mode Broke with stand-ins for the tools, in a git project
// with real copies.

// poor is a window whose stand-ins are kept, also those of earlier starts.
type poor struct {
	*bench
	all   []*puppet
	began []provider.Options
}

var twoModels = []provider.Model{{ID: "large", Name: "Large"}, {ID: "little", Name: "Little"}}

func purse(t *testing.T, n int) *poor {
	t.Helper()
	b := &poor{bench: copies(t, 170, 60, n)}
	for _, name := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), name), []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for i := range b.panes {
		b.all = append(b.all, b.agent(i))
		b.panes[i].models, b.panes[i].want, b.panes[i].model = twoModels, "large", "large"
		b.panes[i].Start = b.starts
	}
	for i := range b.opt.Agents {
		b.opt.Agents[i].Start = b.starts
	}
	return b
}

func (b *poor) starts(o provider.Options) (provider.Session, error) {
	s := &puppet{id: fmt.Sprint("talk", len(b.all))}
	b.all, b.began = append(b.all, s), append(b.began, o)
	return s, nil
}

// sent is everything that any stand-in was ever sent.
func (b *poor) sent() (n int) {
	for _, s := range b.all {
		for _, l := range strings.Split(s.told(), "\n") {
			if strings.HasPrefix(l, "send ") {
				n++
			}
		}
	}
	return n
}

func (b *poor) comesUp(i int) {
	b.Helper()
	if b.panes[i].state != starting || b.panes[i].sess == nil {
		b.Fatalf("%s is not starting: %v", b.panes[i].Name, b.panes[i].state)
	}
	b.event(i, provider.Ready{Models: twoModels, Model: b.panes[i].want})
}

// uses has a tool report how much is used.
func (b *poor) uses(i int, used float64, resets time.Time) {
	b.Helper()
	b.later(time.Second)
	b.event(i, provider.Limits{Windows: []provider.Window{{Name: "5h", Used: used, Resets: resets}}})
}

func (b *poor) begins(how string) {
	b.Helper()
	b.keys("ctrl+]", "j")
	b.pickLabel("Broke")
	if b.dialog != nil && b.dialog.title == "Which small model should Broke use?" {
		b.shows("lists these models")
		b.pickLabel("Little")
	}
	b.shows("Turn on Broke?")
	b.pickLabel(how)
}

func (b *poor) mode() *broke { return b.modes.begun[brokeKey].(*broke) }

func (b *poor) stage(want int) {
	b.Helper()
	if m := b.mode(); m.Stage != want {
		b.Fatalf("it is at %s and not at %s\n%s", stageNames[m.Stage], stageNames[want], b.screen())
	}
	b.shows(coins[want] + " " + stageNames[want])
}

func (b *poor) says(text string) {
	b.Helper()
	b.write(text)
	b.keys("enter")
}

// chooses takes something from the box with the modes.
func (b *poor) chooses(label string) {
	b.Helper()
	b.keys("ctrl+]", "j")
	b.pickLabel(label)
}

// looks has the window look at the folder once more.
func (b *poor) looks() {
	b.Helper()
	m := b.mode()
	b.run(m.lookAgain(m.look))
}

func (b *poor) done(i int, said string) {
	b.Helper()
	b.event(i, provider.TextDone{ID: fmt.Sprint(len(b.panes[i].log)), Text: said})
	b.event(i, provider.TurnEnded{})
}

// All four stages by the numbers that the tool reports, and back.
func TestBrokeTheWholeWay(t *testing.T) {
	b := purse(t, 1)
	resets := b.time.Add(3 * time.Hour)
	b.uses(0, 0.42, resets)
	b.begins("Start")
	if o := b.began[0]; o.Model != "little" || o.Effort != "low" || o.Resume == "" {
		t.Fatalf("%+v", o)
	}
	b.comesUp(0)
	b.stage(pocket)
	b.shows("Border-line · Broke", "5h 42% used, resets ")

	// A job in Pocket money, with the number before and after it.
	b.says("fix the typo")
	if got := b.agent(0).told(); !strings.Contains(got, "the mode Broke is on") || !strings.HasSuffix(got, "fix the typo") {
		t.Fatal(got)
	}
	b.put(b.panes[0].tree.Path, "text", "1\n2\n3\nfour\n")
	b.done(0, "Done.")
	b.uses(0, 0.47, resets)
	b.shows("5h limit: 42% before, 47% after. Other programs on the same plan count too.")
	b.yes("k")
	b.shows("takes that back out.")

	// The next one offers a new conversation.
	b.uses(0, 0.76, resets)
	b.stage(counting)
	b.says("rewrite it all")
	b.shows("Is this a new job?")
	b.pickLabel("New job, new conversation")
	b.comesUp(0)
	if got := b.agent(0).told(); !strings.Contains(got, "the mode Broke is on") || !strings.Contains(got, "offer a smaller version") || !strings.HasSuffix(got, "rewrite it all") {
		t.Fatal(got)
	}
	if o := b.began[1]; o.Resume != "" || o.Model != "little" {
		t.Errorf("%+v", o)
	}
	b.done(0, "That is a big job. A smaller one?")

	// The last coin takes a second Enter, and one that came too fast is none.
	b.uses(0, 0.91, resets)
	b.stage(lastCoin)
	was := b.sent()
	b.says("the smaller one")
	b.shows("This may be the last one. Press Enter again to send it.")
	b.keys("enter")
	if b.sent() != was {
		t.Fatal("one Enter was enough")
	}
	b.later(answer.Pause)
	b.keys("enter")
	if b.sent() != was+1 {
		t.Fatal("two were not")
	}

	// It is used up in the middle. The turn gets to its end first.
	b.put(b.panes[0].tree.Path, "text", "1\n2\n3\nfour\nfive\n")
	b.uses(0, 1, resets)
	b.stage(lastCoin)
	b.event(0, provider.TurnEnded{Err: "The limit is reached."})
	b.stage(nobot)
	b.later(2 * time.Second)
	b.shows("FIRST ONE BACK", "Claude Code, "+clockTime(resets, b.time), "Not done: the smaller one", "Claude Code: 1 file not in your folder yet", "BY HAND")
	was = b.sent()

	b.says("are you there?")
	b.shows("We're on strike. Kept your note.", "1 note kept for the agents")
	b.put(b.dir, "text", "1\n2\n3\nfour\nmine\nmine too\n")
	b.put(b.dir, "notes", "by hand\n")
	b.looks()
	b.shows("2 files, +3 −0", "text  +2 −0", "It used the semicolon. Voluntarily.")

	// It begins again. Nothing goes on before the person says so.
	b.later(3*time.Hour + time.Minute)
	b.looks()
	b.shows("The bots are back. Reluctantly.", "Nothing starts by itself.")
	b.stage(nobot)
	if b.sent() != was {
		t.Fatal("something went out in NOBOT")
	}
	b.pickLabel("Go back to Pocket money")
	b.stage(pocket)
	b.shows("Start Claude Code from your folder as it is now?")
	b.pickLabel("Delete that and make a fresh copy")
	if got, err := os.ReadFile(filepath.Join(b.panes[0].tree.Path, "notes")); err != nil || string(got) != "by hand\n" {
		t.Errorf("the fresh copy lacks it: %q %v", got, err)
	}
	if b.sent() != was {
		t.Error("the note went out by itself")
	}
	b.chooses("Take back a note")
	if b.edit.String() != "are you there?" {
		t.Error(b.edit.String())
	}
	b.edit.Clear()

	// And after the mode everything is as it was.
	b.chooses("End Broke")
	if p := b.panes[0]; p.want != "large" || p.effort != "" || b.modes.on != "" {
		t.Errorf("%q %q %q", p.want, p.effort, b.modes.on)
	}
}

// Nothing goes to any agent in NOBOT, whoever wants to send it.
func TestNothingGoesOutInNobot(t *testing.T) {
	b := purse(t, 2)
	b.setFocus(true, 1)
	b.says("a long job")
	b.says("and then this") // it waits
	b.setFocus(true, 0)
	b.says("mine")
	b.done(0, "ok")
	b.uses(0, 0.5, b.time.Add(time.Hour))
	b.begins("Start and keep this conversation")
	b.comesUp(0)
	b.chooses("Go to NOBOT")
	b.shows("Still at work: Codex.")
	b.pickLabel("Let them finish")
	was := b.sent()
	b.stage(nobot)
	if strings.Contains(b.agent(1).told(), "interrupt") {
		t.Error("it was stopped")
	}
	b.done(1, "finished")
	b.says("one")
	b.setFocus(true, 1)
	b.says("two")
	b.keys("ctrl+]", "a")
	b.shows("Broke works with one agent, so there is nobody else to write to.")
	b.run(b.give(b.panes[1], message{shown: "three", text: "three"}))
	b.setFocus(true, 0)
	b.panes[0].queue(message{shown: "four", text: "four"})
	b.run(b.App.next(b.panes[0]))
	b.run(b.deliver(b.panes[0], message{shown: "five", text: "five"}))
	b.later(time.Minute)
	b.looks()
	if n := len(b.mode().Notes); n != 4 || !strings.Contains(b.edit.String(), "four\n\nfive") && !strings.Contains(b.edit.String(), "five\n\nfour") { // with the one that waited
		t.Errorf("%d notes: %+v", n, b.mode().Notes)
	}
	b.edit.Clear()
	// A turn that a tool begins by itself is stopped.
	b.event(1, provider.TurnStarted{})
	if !strings.HasSuffix(b.agent(1).told(), "interrupt") {
		t.Errorf("it goes on: %s", b.agent(1).told())
	}
	b.event(1, provider.TurnEnded{Interrupted: true})
	// Neither does closing the window and opening it again.
	n := &poor{bench: (&led{bench: b.bench}).again().bench, all: b.all}
	for _, p := range n.panes {
		p.sess, p.state, p.Start = nil, asleep, n.starts
	}
	if m := n.mode(); m.Stage != nobot || len(m.Notes) != 4 || n.play() != play(m) {
		t.Fatalf("%+v", m)
	}
	n.says("six")
	n.looks()
	if n.panes[0].state != asleep {
		t.Errorf("a tool was started: %v", n.panes[0].state)
	}
	if got := n.sent(); got != was {
		t.Errorf("%d messages went out in NOBOT", got-was)
	}
	n.shows("5 notes kept for the agents", "nobody knows")
}

// The agent that leads gets no reports, and its helpers no tasks.
func TestNobotHoldsWhatAgentsWrite(t *testing.T) {
	l := leader(t)
	l.panes[0].models, l.panes[0].want = twoModels, "little"
	l.cfg.Broke = map[string]string{"claude": "little"}
	l.says("write the docs")
	l.asks("docs", "tests")
	l.answers("y")
	l.event(1, provider.Ready{})
	helper := l.helpers[0]
	l.keys("ctrl+]", "j")
	l.pick("Broke")
	l.shows("Turn on Broke?", "Still at work, and Broke doesn't stop it: ")
	l.pickLabel("Start with NOBOT")
	lead := l.agent(0)
	was, his := lead.told(), helper.told()
	l.event(1, provider.TextDone{ID: "x", Text: "Written."})
	l.event(1, provider.TurnEnded{})
	l.later(time.Minute)
	l.do(redealMsg{})
	if lead.told() != was || strings.Count(helper.told(), "send ") != strings.Count(his, "send ") || len(l.helpers) != 1 {
		t.Errorf("the lead got %q, %d helpers", strings.TrimPrefix(lead.told(), was), len(l.helpers))
	}
	if l.crew.State(2) != crew.Ready {
		t.Error(l.crew.State(2))
	}
}

// While Broke is on, the agent that leads does the work itself.
func TestBrokeGivesOutNothing(t *testing.T) {
	l := leader(t)
	l.panes[0].models, l.panes[0].Start, l.panes[0].command = twoModels, l.opt.Agents[0].Start, "/bin/true"
	l.cfg.Broke = map[string]string{"claude": "little"}
	l.keys("ctrl+]", "j")
	l.pick("Broke")
	l.pickLabel("Start")
	l.event(0, provider.Ready{Models: twoModels})
	l.says("write the docs")
	lead := l.helpers[0] // its new start
	if got := lead.told(); !strings.Contains(got, "does not hold now: do the work yourself") {
		t.Fatal(got)
	}
	l.event(0, provider.Call{ID: "c1", Tool: startThreads, Args: json.RawMessage(`{"threads":[{"title":"a","task":"b"}]}`)})
	if got := lead.told(); !strings.Contains(got, "result c1 false The mode Broke is on") || len(l.crew.Tasks()) != 0 {
		t.Error(got)
	}
}

// Stopping them is the other way into NOBOT.
func TestNobotByHandStops(t *testing.T) {
	b := purse(t, 1)
	b.begins("Start")
	b.comesUp(0)
	b.says("a long job")
	b.chooses("Go to NOBOT")
	b.pickLabel("Stop them")
	if got := b.agent(0).told(); !strings.HasSuffix(got, "interrupt") {
		t.Fatal(got)
	}
	b.event(0, provider.TurnEnded{Interrupted: true})
	b.shows("Not done: a long job", "nobody knows", "A note for the agents.")
	b.chooses("Go back to Pocket money")
	b.stage(pocket)
}

// It starts at the stage of the numbers, and no tile asks for a message that
// would go nowhere.
func TestBrokeStartsWhereTheNumbersAre(t *testing.T) {
	b := purse(t, 2)
	b.uses(0, 0.93, b.time.Add(time.Hour))
	b.begins("Start")
	b.comesUp(0)
	b.stage(lastCoin)
	b.shows("Broke: Last coin.")
	b.hides("Broke: Pocket money.")
	b.panes[1].state = asleep
	b.shows("Type a message to start Codex")
	b.chooses("Go to NOBOT")
	b.hides("Type a message to start Codex")
}

// A number that nobody knows moves nothing, and neither does an old one. The
// person can.
func TestBrokeNeverGuesses(t *testing.T) {
	b := purse(t, 1)
	b.keys("ctrl+]", "j")
	b.pickLabel("Broke")
	b.pickLabel("Little")
	b.shows("Claude Code has not said how much is used.")
	b.pickLabel("Start")
	b.comesUp(0)
	b.stage(pocket)
	b.shows("usage unknown")
	b.chooses("Go to Last coin")
	b.stage(lastCoin)
	b.chooses("Go by the numbers again")
	b.stage(pocket)

	p := b.panes[0]
	p.limits, p.limitsAt, p.limitsOld = []provider.Window{{Name: "7d", Used: 1, Resets: b.time.Add(48 * time.Hour)}}, b.time.Add(-7*time.Hour), false
	b.do(redealMsg{})
	b.stage(pocket)
	b.shows("7d 100% used (7 hours ago)")
}

// The time is over, but the tool still refuses.
func TestTheLimitDoesNotComeBack(t *testing.T) {
	b := purse(t, 1)
	resets := b.time.Add(time.Hour)
	b.uses(0, 1, resets)
	b.begins("Start")
	b.stage(nobot) // before its tool has even started again
	b.later(2 * time.Hour)
	b.uses(0, 1, resets) // read after that time
	b.shows("waiting for the next number", "nobody knows")
	b.chooses("Go back to Pocket money")
	b.shows("still says that its limit is used up. Broke waits for its next number.")
	b.stage(nobot)
	b.uses(0, 0.01, b.time.Add(5*time.Hour))
	b.shows("The bots are back. Reluctantly.")
	b.pickLabel("Go back to Pocket money")
	b.comesUp(0)
	if b.panes[0].want != "little" {
		t.Error("it has no small model")
	}
}

// Another agent with something left is offered first, and never taken by itself.
func TestBrokeOffersAnotherAgent(t *testing.T) {
	b := purse(t, 2)
	b.uses(1, 0.2, b.time.Add(time.Hour))
	b.begins("Start")
	b.comesUp(0)
	b.uses(0, 1, b.time.Add(time.Hour))
	b.stage(nobot)
	b.shows("Claude Code is used up. Go on with Codex?")
	b.pickLabel("Go on with Codex")
	b.pickLabel("Little")
	b.pickLabel("Start")
	b.stage(pocket)
	if b.panes[0].want != "large" || b.panes[1].want != "little" || b.pane() != b.panes[1] {
		t.Errorf("%q %q", b.panes[0].want, b.panes[1].want)
	}
	b.setFocus(true, 0)
	was := b.sent()
	b.says("psst")
	b.shows("Broke works with one agent, Codex.")
	if b.sent() != was {
		t.Error("the other one got it")
	}
}

// After two failures there is no third try without a word of the person.
func TestTheSmallModelFailsTwice(t *testing.T) {
	b := purse(t, 1)
	b.begins("Start")
	b.comesUp(0)
	for i := range 2 {
		b.says("do it")
		if i > 0 {
			b.pickLabel("It belongs to the last one")
		}
		b.event(0, provider.TurnEnded{Err: "It broke."})
		b.edit.Clear()
	}
	b.shows("It failed twice. What now?")
	b.pickLabel("Leave it for now")
	was := b.sent()
	b.says("do it")
	b.shows("It failed twice. What now?")
	b.pickLabel("Use a bigger model")
	b.pickLabel("Large")
	b.keys("enter")
	if got := b.agent(0).told(); b.sent() != was+1 || !strings.Contains(got, "model large") {
		t.Error(got)
	}
	b.event(0, provider.ModelChanged{Model: "large", For: "large", Answer: true})
	if err := config.Choose(func(c *config.Choices) {
		if c.Models["claude"] != "" || c.Broke["claude"] != "little" {
			t.Errorf("%+v", c)
		}
	}); err != nil {
		t.Error(err)
	}
}

// Without git there are only the names of the files.
func TestNobotWithoutGit(t *testing.T) {
	b := &poor{bench: window(t, 170, 60, 1)}
	b.panes[0].models = twoModels
	b.cfg.Broke = map[string]string{"claude": "little"}
	b.begins("Start with NOBOT")
	b.put(b.dir, "mine", "x\n")
	at := b.time.Add(time.Minute)
	if err := os.Chtimes(filepath.Join(b.dir, "mine"), at, at); err != nil {
		t.Fatal(err)
	}
	b.looks()
	b.shows("1 file", "  mine")
	b.hides("+0")
	b.hides("%s")
}

// What a keep brings is not the person's own work.
func TestAKeepIsNotByHand(t *testing.T) {
	b := purse(t, 1)
	b.begins("Start with NOBOT")
	b.put(b.dir, "mine", "x\n")
	b.looks()
	b.put(b.panes[0].tree.Path, "theirs", "1\n2\n")
	b.yes("k")
	b.looks()
	b.shows("1 file, +1 −0")
	b.put(b.dir, "mine", "x\ny\n")
	b.looks()
	b.shows("1 file, +2 −0")
	b.hides("theirs  +")
}

// Each bubble comes once before one comes again, at most one a minute, and none
// when the person wants none.
func TestBubbles(t *testing.T) {
	b := purse(t, 1)
	b.begins("Start with NOBOT")
	m, all := b.mode(), modes.Find(brokeKey).Lines("saved")
	if all < 60 {
		t.Errorf("only %d lines", all)
	}
	var said []string
	for i := range all {
		b.put(b.dir, "mine", strings.Repeat("x\n", i+1))
		b.looks()
		if slices.Contains(said, m.bubble) {
			t.Fatalf("%q came twice", m.bubble)
		}
		said = append(said, m.bubble)
		b.put(b.dir, "mine", strings.Repeat("y\n", i+1))
		b.looks()
		if m.bubble != said[i] {
			t.Fatal("two in a minute")
		}
		b.later(bubbleEvery)
	}
	b.chooses("No more bubbles")
	b.put(b.dir, "mine", "z\n")
	b.looks()
	if m.bubble != "" {
		t.Error(m.bubble)
	}
}

// The board fits every size, and an agent's words in it are safe to show.
func TestTheBoardFits(t *testing.T) {
	b := purse(t, 1)
	b.begins("Start with NOBOT")
	m := b.mode()
	m.Undone, m.Job = true, "a\x1b[31mb"
	b.put(b.dir, "mine\x1b[2J", "x\n")
	b.looks()
	for w := 1; w < 60; w += 3 {
		for h := 1; h < 50; h += 3 {
			rows := m.board(b.panes[0], w, h)
			if len(rows) > h {
				t.Fatalf("%d rows for %d", len(rows), h)
			}
			for _, r := range rows {
				for _, s := range r {
					if strings.ContainsRune(s.Text, '\x1b') {
						t.Fatalf("%q", s.Text)
					}
				}
				if r.Width() > w {
					t.Fatalf("%d cells for %d", r.Width(), w)
				}
			}
		}
	}
}

// A window without the mode hears of it once when little is left, and nothing else
// is different.
func TestBrokeIsOfferedOnce(t *testing.T) {
	b := purse(t, 1)
	b.uses(0, 0.74, b.time.Add(time.Hour))
	b.hides("The mode Broke gets more")
	b.uses(0, 0.76, b.time.Add(time.Hour))
	b.uses(0, 0.8, b.time.Add(time.Hour))
	n := 0
	for _, e := range b.panes[0].log {
		if strings.Contains(e.Text, "The mode Broke gets more") {
			n++
		}
	}
	if n != 1 || b.modes.on != "" {
		t.Errorf("%d times, %q is on", n, b.modes.on)
	}
}

// What a session file says is checked.
func TestADamagedBroke(t *testing.T) {
	b := purse(t, 1)
	for _, s := range []string{`{"Tile":"claude","Stage":9}`, `{"Tile":"claude","Base":"--output=x"}`, `{"Tile":"gone"}`, `[]`} {
		if (&broke{a: b.App}).load(json.RawMessage(s)) == nil {
			t.Error(s)
		}
	}
}

// The first message waits for the choice of the small model, and goes out also
// when the person leaves the model as it is.
func TestTheFirstMessageGetsThrough(t *testing.T) {
	for _, esc := range []bool{false, true} {
		b := purse(t, 1)
		p := b.panes[0]
		p.models, p.state, p.sess = nil, asleep, nil
		b.begins("Start")
		b.says("the job")
		b.comesUp(0)
		b.shows("Which small model should Broke use?")
		if b.sent() != 0 {
			t.Fatal("it went out before the choice")
		}
		if esc {
			b.keys("esc")
		} else {
			b.pickLabel("Leave its model as it is")
		}
		if b.sent() != 1 || len(p.waits()) != 0 {
			t.Errorf("esc %v: %d sent, %d wait", esc, b.sent(), len(p.waits()))
		}
	}
}

// What waits behind the last job does not go out at a used up limit.
func TestTheQueueStopsAtTheLimit(t *testing.T) {
	b := purse(t, 1)
	b.begins("Start")
	b.comesUp(0)
	for _, s := range []string{"one", "two", "three"} {
		b.says(s)
	}
	b.uses(0, 1, b.time.Add(time.Hour))
	b.done(0, "One is done.")
	b.stage(nobot)
	if b.sent() != 1 || len(b.mode().Notes) != 2 {
		t.Errorf("%d sent, notes %v", b.sent(), b.mode().Notes)
	}
}

// Ending Broke cuts off no turn. The model from before comes back after it.
func TestLeavingBrokeCutsNothingOff(t *testing.T) {
	b := purse(t, 1)
	b.begins("Start")
	b.comesUp(0)
	b.says("a long job")
	b.chooses("End Broke")
	p := b.panes[0]
	if p.state != working || len(b.began) != 1 {
		t.Fatalf("it was cut off: %v, %d starts", p.state, len(b.began))
	}
	b.says("and one more")
	b.done(0, "Done.")
	if len(b.began) != 2 || b.began[1].Model != "large" || b.sent() != 1 {
		t.Fatalf("%d starts, %d sent", len(b.began), b.sent())
	}
	b.comesUp(0)
	if b.sent() != 2 || p.want != "large" {
		t.Errorf("%d sent, model %q", b.sent(), p.want)
	}
}

// Who works when the person comes back to the strike may end that.
func TestComingBackToNobotStopsNobody(t *testing.T) {
	b := purse(t, 2)
	b.begins("Start with NOBOT")
	b.chooses("Pause Broke")
	b.keys("ctrl+]", "2")
	b.says("a job for Codex")
	if b.panes[1].state != working {
		t.Fatal(b.panes[1].state)
	}
	b.chooses("Go on with Broke")
	b.stage(nobot)
	if got := b.agent(1).told(); strings.Contains(got, "interrupt") {
		t.Error(got)
	}
}

// The tool can refuse the bigger model. The one from before comes back all the same.
func TestARefusedBiggerModel(t *testing.T) {
	b := purse(t, 1)
	b.begins("Start")
	b.comesUp(0)
	m, p := b.mode(), b.panes[0]
	m.biggerModel(p)
	b.pickLabel("Large")
	b.event(0, provider.ModelChanged{Model: "little", For: "large", Answer: true, Refused: "Not on this plan."})
	if p.want != "little" {
		t.Fatal(p.want)
	}
	b.chooses("End Broke")
	if p.want != "large" {
		t.Errorf("it stays at %q", p.want)
	}
}

// A helper that goes on behind a turn is at work too. Once it was told to stop,
// a yes to its question would set it going again.
func TestNobotStopsWhatRunsBehind(t *testing.T) {
	b := purse(t, 1)
	b.begins("Start")
	b.comesUp(0)
	b.says("a job")
	b.event(0, provider.Behind{Tasks: []provider.Task{{What: "a helper"}}})
	b.done(0, "It goes on.")
	b.chooses("Go to NOBOT")
	b.shows("Still at work: Claude Code.")
	b.pickLabel("Stop them")
	b.event(0, provider.Approval{ID: "a1", Question: "Run this command?", Subject: "make docs"})
	b.later(time.Minute)
	b.says("y")
	if got := b.agent(0).told(); strings.Contains(got, "approve") || strings.Count(got, "interrupt") != 1 {
		t.Error(got)
	}
}
