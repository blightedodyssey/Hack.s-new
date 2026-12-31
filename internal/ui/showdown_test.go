package ui

import (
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
	"github.com/blightedodyssey/hack.s/internal/config"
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
	b.keys("ctrl+]", "d")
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
	b.says(left.Name+" wins this Showdown.", "with keep and undo as always")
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

// says fails unless the open box says all of this, however it is wrapped.
func (b *bench) says(text ...string) {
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

// Quit in the middle: after the window was opened again, the fight comes
// back. The one that was working was stopped by the quit, the other one waits,
// and nobody gets words before the person says to go on.
func TestShowdownComesBack(t *testing.T) {
	b := arena(t)
	b.challenge("Rename it")
	b.up(showdown.Left)
	b.do(eventsMsg{p: b.corner(showdown.Left), gen: b.corner(showdown.Left).gen, sess: b.corner(showdown.Left).sess, events: []provider.Event{provider.TurnStarted{}}})
	saved := b.snapshot()
	if saved.Showdown == nil || saved.Showdown.Fighters[0].State != showdown.Working {
		t.Fatalf("not saved: %+v", saved.Showdown)
	}
	if err := saved.Save(); err != nil {
		t.Fatal(err)
	}
	s, err := session.Load(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: s})
	if err != nil {
		t.Fatal(err)
	}
	c := &bench{T: t, App: a, time: b.time}
	a.clock = func() time.Time { return c.time }
	a.after = b.App.after
	c.do(tea.WindowSizeMsg{Width: 200, Height: 60})
	c.run(a.begin())
	t.Cleanup(func() { _ = a.saver.wait() })
	c.shows("The Showdown came back", "stopped: The window closed while it worked.", "waits for you to go on", "Go on")
	right := c.corner(showdown.Right)
	if right.sess != nil {
		t.Fatal("the right one started before the person said so")
	}
	c.pickLabel("Go on")
	right = c.corner(showdown.Right)
	if len(right.waits()) == 0 && (right.sess == nil || !strings.Contains(right.sess.(*puppet).told(), "Rename it")) {
		t.Fatalf("the right one did not get the job: %v %v", right.state, right.waits())
	}
	if right.sess == nil || right.state == starting {
		c.up(showdown.Right)
	}
	c.works(showdown.Right, "r.txt", "Renamed.", "", false)
	c.shows("Both are done.", "Right wins")
	c.shows("Stopped: The window closed")
}

// With the mode off, Border-line is as it was: no key, nothing in the list of
// keys, and a Showdown in a session is left as it is.
func TestShowdownOff(t *testing.T) {
	cfg := config.Default(agents.Rules())
	cfg.Modes = nil
	keys, err := bindings(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for k, name := range keys {
		if name == "showdown" {
			t.Fatalf("%s is on %s", name, k)
		}
	}
	if !slices.EqualFunc(offered(cfg), actions, func(a, b action) bool { return a == b }) {
		t.Error("the keys are not those of before")
	}
	b := window(t, 200, 60, 2)
	b.cfg.Modes, b.pack = nil, nil
	b.App.keys = keys
	b.keys("ctrl+]", "d")
	b.shows("Nothing is on that key.")
	if b.duel != nil {
		t.Fatal("a Showdown began")
	}
	b.keys("ctrl+]", "?")
	b.hides("Showdown")
	if b.snapshot().Showdown != nil {
		t.Error("the session has a Showdown")
	}
}

// With the mode on, the key is in the list of keys.
func TestShowdownKeyIsListed(t *testing.T) {
	b := window(t, 200, 60, 2)
	b.keys("ctrl+]", "?")
	b.shows("Start a Showdown: two agents do the same job, you pick the winner")
}
