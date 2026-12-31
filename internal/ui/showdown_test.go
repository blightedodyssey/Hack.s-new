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

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/showdown"
)

// These tests play a Showdown in the window with stand-ins for the tools: they
// start, get their words and say what they did as the test tells them, in
// real copies of a git project.

// arena is a window with Claude Code and Codex in a git project, whose tools
// start as stand-ins.
func arena(t *testing.T) *bench {
	t.Helper()
	b := copies(t, 200, 60, 2)
	for _, name := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), name), []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for i := range b.opt.Agents {
		b.opt.Agents[i].Start = func(provider.Options) (provider.Session, error) { return &puppet{}, nil }
	}
	return b
}

// challenge starts a Showdown with the suggested fighters and agrees to it.
func (b *bench) challenge(job string) {
	b.Helper()
	b.keys("ctrl+]", "j")
	b.pickLabel("Showdown")
	b.shows("The job for both fighters")
	b.write(job)
	b.keys("enter")
	b.shows("Showdown: who fights on the left?", "The job: "+job, "Suggested for this kind of work.")
	b.keys("enter")
	b.shows("Showdown: who fights on the right?")
	b.keys("enter")
	b.shows("Start the Showdown?", "The job, word for word for both:", job, "This uses about double the usage", "Only you pick the winner.", "Start both")
	b.later(answer.Pause)
	b.keys("2", "enter")
	b.shows("VS", "Same job. Same start. You decide.")
	b.keys("enter")
}

// corner is the tile of a side.
func (b *bench) corner(s showdown.Side) *pane {
	b.Helper()
	p := b.fighterOf(s)
	if p == nil {
		b.Fatalf("no tile for the %s", s)
	}
	return p
}

// up has a fighter's stand-in say that it is ready, and returns what it got.
func (b *bench) up(s showdown.Side) *puppet {
	b.Helper()
	p := b.corner(s)
	if p.sess == nil {
		b.Fatalf("%s did not start: %v %q", p.Name, p.state, p.why)
	}
	b.do(eventsMsg{p: p, gen: p.gen, sess: p.sess, events: []provider.Event{provider.Ready{}}})
	return p.sess.(*puppet)
}

// works has a fighter change a file in its copy, run a test if test is not
// "", and end its turn with these words.
func (b *bench) works(s showdown.Side, file, said, test string, passed bool) {
	b.Helper()
	p := b.corner(s)
	if file != "" {
		b.put(p.tree.Path, file, said+"\n")
	}
	ev := []provider.Event{provider.TurnStarted{}}
	id := fmt.Sprint(len(p.log))
	if test != "" {
		ev = append(ev, provider.ToolStarted{ID: "t" + id, Title: test}, provider.ToolDone{ID: "t" + id, OK: passed})
	}
	ev = append(ev, provider.TextDone{ID: "m" + id, Text: said}, provider.TurnEnded{})
	b.stands(90 * time.Second)
	b.do(eventsMsg{p: p, gen: p.gen, sess: p.sess, events: ev})
}

func (b *bench) sent(s showdown.Side) string { return b.corner(s).sess.(*puppet).told() }

// The whole way: start, both work one after the other, the first result stays
// hidden, the person picks, the winner's work goes into the folder through the
// usual box, the loser's tile is closed with its copy, and undo takes it back.
func TestShowdownTheWholeWay(t *testing.T) {
	b := arena(t)
	b.challenge("Add a greeting")
	f := b.duel.fight
	if f == nil || f.Together {
		t.Fatalf("%+v", f)
	}
	if f.Fighters[0].Agent == f.Fighters[1].Agent {
		t.Errorf("the default is two different tools: %+v", f.Fighters)
	}
	left, right := b.corner(showdown.Left), b.corner(showdown.Right)
	for _, p := range []*pane{left, right} {
		if p.tree == nil || p.tree.Path == b.dir || !p.fighter {
			t.Fatalf("%s has no copy of its own: %+v", p.Name, p.tree)
		}
	}
	if left.tree.Path == right.tree.Path {
		t.Fatal("both work in the same copy")
	}
	b.up(showdown.Left)
	if got := b.sent(showdown.Left); got != "send Add a greeting" {
		t.Fatalf("the left one got %q", got)
	}
	// One after the other: the right one waits for its turn.
	if right.sess != nil {
		b.up(showdown.Right)
		if got := b.sent(showdown.Right); got != "" {
			t.Fatalf("the right one got %q before its turn", got)
		}
	}
	b.shows("Showdown: "+left.Name+" works · "+right.Name+" waits for its turn", "Waits for its turn. It gets the same job")
	// Nothing else gets to a fighter.
	b.setFocus(b.focused, b.index(left))
	b.write("and be quick")
	b.keys("enter")
	b.shows(left.Name + " is in the Showdown, so it gets only the same words")
	if got := b.sent(showdown.Left); strings.Contains(got, "be quick") {
		t.Fatalf("%q", got)
	}
	b.keys("ctrl+c")
	b.works(showdown.Left, "hello.txt", "I added hello.txt and its test.", "go test ./...", true)
	b.shows("Showdown · Left · done, hidden", "Done. Its result stays hidden")
	if !b.duel.fight.Hidden(showdown.Left) {
		t.Fatal("not hidden")
	}
	b.hides("I added hello.txt")
	// Now the right one gets exactly the same words.
	if right.sess == nil || right.state == starting {
		b.up(showdown.Right)
	}
	if got := b.sent(showdown.Right); got != "send Add a greeting" {
		t.Fatalf("the right one got %q", got)
	}
	b.works(showdown.Right, "hi.txt", "I wrote hi.txt.", "", false)
	b.shows("Both are done. Look at the two, then pick.",
		"Left: "+left.Name, "Right: "+right.Name, "I added hello.txt and its test.", "I wrote hi.txt.",
		"Files changed: 1", "Lines: +1 −0", "Time: 1m 30s", "Tests passed: go test ./...", "Tests: it ran none",
		"The difference: Only "+left.Name+" ran tests.", "Left wins: "+left.Name, "Neither", "Rematch")
	b.hides("hidden until")
	if f.Stage != showdown.Judging {
		t.Fatal(f.Stage)
	}
	// The full changes of either one can be read.
	b.pickLabel("Show all of " + right.Name + "'s changes")
	b.shows(right.Name+"'s changes", "A hi.txt")
	b.keys("enter")
	b.shows("Both are done.")
	b.pickLabel("Left wins: " + left.Name)
	b.boxSays(left.Name+" wins this Showdown.", "with keep and undo as always")
	b.keys("enter")
	b.shows("Put " + left.Name + "'s changes into")
	if b.has("hello.txt") {
		t.Fatal("written before the yes")
	}
	b.agree()
	if !b.has("hello.txt") || b.has("hi.txt") {
		t.Fatal("not only the winner's work is in the folder")
	}
	if b.duel != nil {
		t.Errorf("the fight goes on: %+v", b.duel.fight)
	}
	// The loser's copy stays until its tile is closed, with the usual box.
	b.shows("Close " + right.Name + "'s tile?")
	if _, err := os.Stat(right.tree.Path); err != nil {
		t.Fatal("the loser's copy is gone before the yes")
	}
	gone := right.tree.Path
	b.later(answer.Pause)
	b.pickLabel("Delete that and close it for good")
	if slices.Contains(b.panes, right) {
		t.Fatal("the loser's tile is still there")
	}
	if _, err := os.Stat(gone); err == nil {
		t.Error("the loser's copy is still there")
	}
	// Undo, as always.
	b.setFocus(b.focused, b.index(left))
	b.yes("x")
	if b.has("hello.txt") {
		t.Error("undo did not take the winner's work back out")
	}
}

// boxSays fails unless the open box says all of this, however it is wrapped.
func (b *bench) boxSays(text ...string) {
	b.Helper()
	if b.dialog == nil {
		b.Fatalf("no box:\n%s", b.screen())
	}
	var all []string
	for _, l := range b.dialog.body(80) {
		var row string
		for _, s := range l {
			row += s.Text
		}
		all = append(all, strings.TrimSpace(row))
	}
	got := strings.Join(strings.Fields(strings.Join(all, " ")), " ")
	for _, x := range text {
		if !strings.Contains(got, x) {
			b.Fatalf("the box does not say %q:\n%s", x, got)
		}
	}
}

// pickLabel marks the choice of the open box with this label and takes it.
func (b *bench) pickLabel(label string) {
	b.Helper()
	if b.dialog == nil {
		b.Fatalf("no box for %q:\n%s", label, b.screen())
	}
	i := slices.IndexFunc(b.dialog.items, func(c choice) bool { return c.label == label })
	if i < 0 {
		b.Fatalf("no %q in %v", label, b.dialog.items)
	}
	b.later(answer.Pause)
	b.dialog.sel = i
	b.dialog.gate.Shown(b.time, 1000, 1, 0, 1) // its body was there
	b.keys("enter")
}

// One fails: it says so honestly, can't win, and the other one can.
func TestShowdownOneFails(t *testing.T) {
	b := arena(t)
	b.challenge("Fix the bug")
	b.up(showdown.Left)
	left := b.corner(showdown.Left)
	b.do(eventsMsg{p: left, gen: left.gen, sess: left.sess, events: []provider.Event{provider.TurnStarted{}, provider.TurnEnded{Err: "The limit is used up."}}})
	right := b.corner(showdown.Right)
	if right.state == starting || right.sess == nil {
		b.up(showdown.Right)
	}
	b.works(showdown.Right, "fix.txt", "Fixed it.", "", false)
	b.shows("Failed: The limit is used up.", left.Name+" did not finish.", "Right wins: "+right.Name, "Rematch")
	for _, c := range b.dialog.items {
		if strings.HasPrefix(c.label, "Left wins") {
			t.Fatal("the one that failed can win")
		}
	}
	b.pickLabel("Right wins: " + right.Name)
	b.keys("enter")
	b.agree()
	if !b.has("fix.txt") {
		t.Fatal("the other one's work is not in the folder")
	}
}

// A stop counts as a stop, and neither wins: nothing goes into the folder,
// and both tiles stay with their copies.
func TestShowdownStopAndNeither(t *testing.T) {
	b := arena(t)
	b.challenge("Tidy up")
	b.up(showdown.Left)
	left := b.corner(showdown.Left)
	b.do(eventsMsg{p: left, gen: left.gen, sess: left.sess, events: []provider.Event{provider.TurnStarted{}}})
	b.setFocus(b.focused, b.index(left))
	b.keys("esc")
	b.do(eventsMsg{p: left, gen: left.gen, sess: left.sess, events: []provider.Event{provider.TurnEnded{Interrupted: true}}})
	if x := b.duel.fight.Fighters[showdown.Left]; x.State != showdown.Stopped || x.Why != "You stopped it." {
		t.Fatalf("%+v", x)
	}
	if b.corner(showdown.Right).sess == nil || b.corner(showdown.Right).state == starting {
		b.up(showdown.Right)
	}
	b.works(showdown.Right, "tidy.txt", "Tidied.", "", false)
	b.shows("Stopped: You stopped it.")
	b.pickLabel("Neither")
	b.shows("Neither won. Both copies stay as they are.")
	if b.duel != nil || b.has("tidy.txt") {
		t.Fatal("something went into the folder, or the fight goes on")
	}
	right := b.fighterOfName(t, "tidy.txt")
	if right == nil {
		t.Fatal("the copy with the work is gone")
	}
}

// fighterOfName finds the tile whose copy holds a file.
func (b *bench) fighterOfName(t *testing.T, file string) *pane {
	for _, p := range b.panes {
		if p.tree != nil {
			if _, err := os.Stat(filepath.Join(p.tree.Path, file)); err == nil {
				return p
			}
		}
	}
	return nil
}

// A rematch gives both the same one more sentence, in the same order as
// before, and the result comes again.
func TestShowdownRematch(t *testing.T) {
	b := arena(t)
	b.challenge("Write a poem file")
	b.up(showdown.Left)
	b.works(showdown.Left, "a.txt", "One.", "", false)
	if p := b.corner(showdown.Right); p.sess == nil || p.state == starting {
		b.up(showdown.Right)
	}
	b.works(showdown.Right, "b.txt", "Two.", "", false)
	b.pickLabel("Rematch")
	b.shows("Type one more sentence for both")
	b.write("Make it rhyme.")
	b.keys("enter")
	b.shows("Rematch, round 2. One more sentence for both: Make it rhyme.")
	b.keys("enter")
	if got := b.sent(showdown.Left); got != "send Write a poem file\nsend Make it rhyme." {
		t.Fatalf("left %q", got)
	}
	if got := b.sent(showdown.Right); strings.Contains(got, "rhyme") {
		t.Fatalf("the right one got its words before its turn: %q", got)
	}
	b.works(showdown.Left, "", "Now it rhymes.", "", false)
	if got := b.sent(showdown.Right); got != "send Write a poem file\nsend Make it rhyme." {
		t.Fatalf("right %q", got)
	}
	b.works(showdown.Right, "", "Rhymes too.", "", false)
	b.shows("Now it rhymes.", "Rhymes too.", "Left wins")
}

// opened opens the saved session of this window in a new one.
func (b *bench) opened() *bench {
	b.Helper()
	saved := b.snapshot()
	if err := saved.Save(); err != nil {
		b.Fatal(err)
	}
	s, err := session.Load(saved.ID)
	if err != nil {
		b.Fatal(err)
	}
	a, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.opt.Theme, Session: s})
	if err != nil {
		b.Fatal(err)
	}
	c := &bench{T: b.T, App: a, time: b.time}
	a.clock = func() time.Time { return c.time }
	a.after = b.App.after
	c.do(tea.WindowSizeMsg{Width: 200, Height: 60})
	c.run(a.begin())
	b.Cleanup(func() { _ = a.saver.wait() })
	return c
}

// ready has a fighter's stand-in say so, if it has not yet.
func (b *bench) ready(s showdown.Side) {
	b.Helper()
	if p := b.corner(s); p.sess == nil || p.state == starting {
		b.up(s)
	}
}

// Quit in the middle: the fight comes back after the window was opened again, as
// helpers do. Nobody gets words before the person says so. The one that worked goes
// on where it was, and the other one still gets its turn.
func TestShowdownComesBack(t *testing.T) {
	b := arena(t)
	b.challenge("Rename it")
	b.up(showdown.Left)
	b.do(eventsMsg{p: b.corner(showdown.Left), gen: b.corner(showdown.Left).gen, sess: b.corner(showdown.Left).sess, events: []provider.Event{provider.TurnStarted{}}})
	c := b.opened()
	if c.modes.on != "showdown" {
		t.Fatalf("%q", c.modes.on)
	}
	c.shows("The Showdown came back", "waits for you to go on", "Go on")
	if c.corner(showdown.Left).sess != nil || c.corner(showdown.Right).sess != nil {
		t.Fatal("one started before the person said so")
	}
	c.pickLabel("Go on")
	c.ready(showdown.Left)
	if got := c.sent(showdown.Left); got != "send "+goOn {
		t.Fatalf("%q", got)
	}
	c.works(showdown.Left, "l.txt", "Renamed left.", "", false)
	c.ready(showdown.Right)
	if got := c.sent(showdown.Right); got != "send Rename it" {
		t.Fatalf("%q", got)
	}
	c.works(showdown.Right, "r.txt", "Renamed.", "", false)
	c.shows("Both are done.", "Left wins", "Right wins")

	// The pick is still open after one more time.
	d := c.opened()
	d.pickLabel("Go on to the result")
	d.shows("Both are done.", "Renamed left.", "Renamed.")

	// And with modes switched off, nothing of it is lost or shown.
	d.cfg.Modes = "off"
	e := d.opened()
	if e.duel != nil || len(e.saveModes().Kept) != 1 {
		t.Errorf("%+v", e.saveModes())
	}
}

// Paused, a fighter stops and still gets no other words. It goes on where it was.
func TestShowdownPaused(t *testing.T) {
	b := arena(t)
	b.challenge("Rename it")
	b.up(showdown.Left)
	left := b.corner(showdown.Left)
	b.keys("ctrl+]", "j")
	b.pickLabel("Pause Showdown")
	if got := b.sent(showdown.Left); !strings.HasSuffix(got, "interrupt") {
		t.Fatalf("%q", got)
	}
	b.shows("Showdown is paused")
	b.keys("ctrl+]", "j")
	b.pickLabel("Go on with Showdown") // before the stop is through
	if got := b.sent(showdown.Left); strings.Contains(got, goOn) {
		t.Fatal("it got words while it was being stopped")
	}
	b.do(eventsMsg{p: left, gen: left.gen, sess: left.sess, events: []provider.Event{provider.TurnEnded{Interrupted: true}}})
	if got := b.sent(showdown.Left); !strings.HasSuffix(got, "send "+goOn) {
		t.Fatalf("%q", got)
	}
	b.keys("ctrl+]", "j")
	b.pickLabel("End Showdown")
	if b.duel != nil || b.modes.on != "" || b.corner0(left) == nil {
		t.Error("it goes on")
	}
}

func (b *bench) corner0(p *pane) *pane {
	if slices.Contains(b.everyone(), p) {
		return p
	}
	return nil
}

// In the window of an agent that leads, the person asks in words. The lead opens
// the box and can name two fighters. They hear only the job.
func TestShowdownWithALead(t *testing.T) {
	l := gitLeader(t)
	l.opt.Agents[0].Start = func(provider.Options) (provider.Session, error) { return &puppet{}, nil }
	codex, _ := agents.Find("codex")
	codex.Start = l.opt.Agents[0].Start
	l.opt.Helpers = []agents.Agent{l.opt.Agents[0], codex}
	tool := l.cfg.Tools["codex"]
	tool.Command = "/bin/true"
	l.cfg.Tools["codex"] = tool
	l.says("have a showdown over a greeting")
	l.event(0, provider.Call{ID: "c1", Tool: startMode, Args: json.RawMessage(`{"mode":"showdown","job":"Add a greeting","agents":["codex","claude"],"reason":"they differ"}`)})
	l.event(0, provider.TurnEnded{})
	l.shows("who fights on the left?", "Add a greeting", "The agent that leads says: they differ", "Suggested by the agent that leads.")
	l.keys("enter")
	l.shows("who fights on the left?") // an Enter on its way to the prompt picks nothing
	l.later(answer.Pause)
	l.keys("enter")
	l.later(answer.Pause)
	l.keys("enter")
	l.pickLabel("Start both")
	l.keys("enter")
	if x := l.duel.fight.Fighters; x[0].Agent != "codex" || x[1].Agent != "claude" {
		t.Fatalf("%+v", x)
	}
	l.ready(showdown.Left)
	if got := l.sent(showdown.Left); got != "send Add a greeting" {
		t.Fatalf("%q", got)
	}
	l.works(showdown.Left, "a.txt", "One.", "", false)
	l.ready(showdown.Right)
	if got := l.sent(showdown.Right); got != "send Add a greeting" {
		t.Fatalf("%q", got)
	}
	l.works(showdown.Right, "b.txt", "Two.", "", false)
	l.shows("Both are done.")
	l.pickLabel("Right wins: " + l.corner(showdown.Right).Name)
	l.keys("enter")
	l.agree()
	if !l.has("b.txt") || l.has("a.txt") || l.modes.on != "" {
		t.Error("not only the winner's work is there, or the mode is still on")
	}
	if got := l.agent(0).told(); strings.Contains(got, "One.") || strings.Contains(got, "Report") {
		t.Errorf("the lead heard of it: %s", got)
	}
}

// The result does not come over what the person types.
func TestTheResultWaitsForTheTyping(t *testing.T) {
	b := arena(t)
	b.challenge("Rename it")
	b.up(showdown.Left)
	b.works(showdown.Left, "a.txt", "One.", "", false)
	b.ready(showdown.Right)
	b.write("hm")
	b.works(showdown.Right, "b.txt", "Two.", "", false)
	b.shows("Showdown: pick the winner")
	if b.dialog != nil {
		t.Fatal("a box came over it")
	}
	b.keys("ctrl+c")
	b.shows("Both are done.")
}

// halfFought is a Showdown whose left one is done, and whose right one works.
func halfFought(t *testing.T) *bench {
	b := arena(t)
	b.challenge("Add a greeting")
	b.up(showdown.Left)
	b.works(showdown.Left, "a.txt", "The secret way.", "", false)
	b.ready(showdown.Right)
	return b
}

// No key gets around the rules, also not while the fight is paused.
func TestShowdownKeysKeepItFair(t *testing.T) {
	b := halfFought(t)
	left, right := b.corner(showdown.Left), b.corner(showdown.Right)
	try := func(p *pane, keys ...string) {
		t.Helper()
		b.setFocus(b.focused, b.index(p))
		for _, k := range keys {
			b.keys("ctrl+]", k)
			b.shows(p.Name + " is in the Showdown, so that has to wait")
			if b.dialog != nil {
				t.Fatalf("%s opened a box:\n%s", k, b.screen())
			}
		}
	}
	all := []string{"k", "h", "y", "n", "u", "x", "v", "m"}
	try(left, all...)
	b.keys("ctrl+]", "j")
	b.pickLabel("Pause Showdown")
	try(left, all...)
	// Another agent's work can't go to a fighter either.
	b.setFocus(b.focused, 0)
	b.keys("ctrl+]", "h")
	if b.dialog == nil || len(b.dialog.items) != 1 || b.dialog.items[0].label == left.Name || b.dialog.items[0].label == right.Name {
		t.Errorf("%+v", b.dialog)
	}
}

// Of the two, only the winner's work can go into the folder.
func TestShowdownOnlyTheWinnerIsKept(t *testing.T) {
	b := halfFought(t)
	b.works(showdown.Right, "b.txt", "Two.", "", false)
	left, right := b.corner(showdown.Left), b.corner(showdown.Right)
	b.pickLabel("Left wins: " + left.Name)
	b.keys("enter")
	b.shows("Put " + left.Name + "'s changes into")
	b.keys("esc")
	b.setFocus(b.focused, b.index(right))
	b.keys("ctrl+]", "k")
	b.shows(right.Name + " is in the Showdown, so that has to wait")
	// The pick can be taken back.
	b.keys("ctrl+]", "j")
	b.pickLabel(backToPick)
	b.shows("Both are done.")
	b.pickLabel("Right wins: " + right.Name)
	b.keys("enter")
	b.agree()
	if !b.has("b.txt") || b.has("a.txt") {
		t.Error("not only the winner's work is there")
	}
}

// The job does not answer a question that an agent has open.
func TestShowdownJobIsNoAnswer(t *testing.T) {
	b := arena(t)
	b.run(b.use(b.panes[0]))
	b.event(0, provider.Ready{})
	b.event(0, provider.Question{ID: "q1", Items: []provider.QuestionItem{{ID: "q", Text: "Which name?"}}})
	b.keys("ctrl+]", "j")
	b.pickLabel("Showdown")
	b.later(time.Minute)
	b.write("Add a greeting")
	b.later(time.Minute)
	b.keys("enter")
	b.shows("who fights on the left?", "The job: Add a greeting")
	if got := b.agent(0).told(); strings.Contains(got, "greeting") {
		t.Errorf("the agent got it: %q", got)
	}
}

// A tool that has ended before its turn is started again. One that ends in its turn
// has failed.
func TestShowdownToolEnds(t *testing.T) {
	b := arena(t)
	b.challenge("Add a greeting")
	b.up(showdown.Left)
	b.ready(showdown.Right)
	right := b.corner(showdown.Right)
	ends := func() { b.do(eventsMsg{p: right, gen: right.gen, sess: right.sess, closed: true}) }
	ends()
	if right.state != ended {
		t.Fatal(right.state)
	}
	b.works(showdown.Left, "a.txt", "One.", "", false)
	b.up(showdown.Right)
	if got := b.sent(showdown.Right); got != "send Add a greeting" {
		t.Fatalf("%v %q", right.state, got)
	}
	ends()
	b.shows("Failed: ", "Left wins")
	b.pickLabel("Rematch")
	b.write("Again.")
	b.keys("enter")
	b.keys("enter")
	b.works(showdown.Left, "", "Two.", "", false)
	b.up(showdown.Right)
	if got := b.sent(showdown.Right); !strings.HasSuffix(got, "send Again.") {
		t.Fatalf("%v %q", right.state, got)
	}
}

// A winner without changes, or without a tile, does not leave the fight hanging.
func TestShowdownNothingWon(t *testing.T) {
	b := arena(t)
	b.challenge("Look at it")
	b.up(showdown.Left)
	b.works(showdown.Left, "", "All is well.", "", false)
	b.ready(showdown.Right)
	b.works(showdown.Right, "b.txt", "Two.", "", false)
	left := b.corner(showdown.Left)
	b.pickLabel("Left wins: " + left.Name)
	b.keys("enter")
	b.shows(left.Name + " has nothing new for your folder.")
	b.pickLabel(backToPick)
	b.shows("Both are done.")
	b.pickLabel("Left wins: " + left.Name)
	b.keys("enter")
	b.pickLabel("End the Showdown")
	if b.duel != nil || b.modes.on != "" {
		t.Error("it goes on")
	}
}

// After the window closed, both still have the copies that they began with.
func TestShowdownKeepsTheSameStart(t *testing.T) {
	b := arena(t)
	b.challenge("Add a greeting")
	b.up(showdown.Left)
	paths := []string{b.corner(showdown.Left).tree.Path, b.corner(showdown.Right).tree.Path}
	said := strings.Join(b.Close(), "\n")
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			t.Error("a copy is gone")
		}
	}
	if !strings.Contains(said, "The Showdown is not over") {
		t.Error(said)
	}
}
