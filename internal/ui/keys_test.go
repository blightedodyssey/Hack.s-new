package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

// The keys with Alt that Border-line takes are free everywhere else. The lists are
// from Omarchy 4.6.3 (Hyprland, tmux, Herdr), and from the documentation and the
// source of the tools on 2026-12-28.
func TestDirectKeys(t *testing.T) {
	taken := map[string]string{
		"Omarchy":            "tab space esc enter up down left right 1 2 3 4 5 6 7 8 9",
		"the prompt":         "b f left right backspace enter",
		"Claude Code":        "p o t w y b f d up down",
		"Codex":              "r , . b f d up down left right enter backspace delete",
		"Antigravity":        "j s x v [ ] enter", // and m, which it gets
		"Border-line itself": "0",
		"another of ours":    "",
	}
	ours := []string{}
	for k, act := range direct {
		ours = append(ours, k)
		if !slices.ContainsFunc(actions, func(x action) bool { return x.name == act }) {
			t.Errorf("Alt+%s does %q, which is no action", k, act)
		}
	}
	for _, ag := range agents.All {
		if len(ag.Letter) != 1 || slices.Contains(ours, ag.Letter) {
			t.Errorf("%s has the letter %q", ag.Name, ag.Letter)
		}
		ours = append(ours, ag.Letter)
	}
	for who, keys := range taken {
		for _, k := range strings.Fields(keys) {
			if slices.Contains(ours, k) {
				t.Errorf("Alt+%s belongs to %s", k, who)
			}
		}
	}
}

// One key goes where the person wants to be, from anywhere.
func TestAltGoesThere(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	t1 := b.start(o, "Notes", "sonnet")
	b.shows("t1 Notes  Alt+C", "Codex  Alt+G", "Antigravity  Alt+A", "Orchestrator  Alt+0", "Alt +   K all actions   Q quit")
	at := func(want *pane, keys ...string) {
		t.Helper()
		if b.keys(keys...); b.App.pane() != want {
			t.Fatalf("%v goes to %s and not to %s", keys, b.App.pane().Name, want.Name)
		}
	}
	at(b.pane("codex"), "alt+g")
	at(b.pane("antigravity"), "alt+a")
	b.App.front[b.App.slot(t1)] = t1
	at(t1, "alt+c")
	at(b.pane("claude"), "alt+c")
	at(o, "alt+0")
	at(o, "ctrl+]", "alt+0") // also when somebody is used to the leader
	b.say(t1, provider.Approval{ID: "1", Question: "Run this?", Subject: "ls"})
	b.shows("t1 needs you · Alt+N")
	at(t1, "alt+n")
	b.keys("alt+z")
	if !b.zoom {
		t.Error("no zoom")
	}
	b.keys("alt+z", "alt+e")
	b.shows("All ›")
	b.keys("esc", "alt+l")
	b.shows("Threads", "started by the")
	b.keys("alt+0") // a question is open, so this is not for the window
	b.shows("started by the")
	b.keys("esc", "alt+0", "alt+m")
	b.shows("Who leads, and on which model?")
	b.keys("esc", "alt+g", "alt+m")
	b.shows("Model for Codex")
	b.keys("esc", "alt+q")
	b.shows("Quit now?", "Claude Code t1 waits for your answer.")
	if s := b.told(o) + b.edit.String(); strings.Contains(s, "send") {
		t.Errorf("a key was typed somewhere: %q", s)
	}
}

// Everything can be found by its name, with the key that does the same.
func TestTheListOfActions(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	b.goTo(b.pane("claude"))
	b.keys("alt+k")
	b.shows("What do you want to do?", "Go to the next one that needs you", "Alt+N", "Go to Codex", "Alt+G", "Stop what Claude Code is doing", "Ctrl+] s", "Put the changes of Claude Code into your folder")
	find := func(text, first string) {
		t.Helper()
		for !b.dialog.text.Empty() {
			b.keys("backspace")
		}
		b.write(text)
		if d := b.dialog; len(d.items) == 0 || !strings.HasPrefix(d.items[0].label, first) {
			t.Fatalf("%q finds first %+v", text, d.items)
		}
	}
	find("swap", "Choose who orchestrates")
	find("save", "Put the changes of Claude Code")
	find("stop", "Stop what Claude Code is doing") // and only then what stops all
	find("stop all", "Stop the orchestrator and all threads")
	find("model", "Choose who orchestrates")
	b.keys("enter")
	b.shows("Who leads, and on which model?")
	b.keys("esc", "alt+k")
	find("codex", "Go to Codex")
	b.keys("enter")
	if b.App.pane().Key != "codex" {
		t.Errorf("it goes to %s", b.App.pane().Name)
	}
	b.keys("alt+k", "alt+0") // the keys that the list shows work in it
	if b.dialog != nil || b.App.pane() != b.orch {
		t.Error("the key does nothing while the list is open")
	}
	// What makes no sense for the orchestrator is not in its list.
	b.keys("alt+k")
	for _, c := range b.dialog.items {
		if c.value == "keep" || c.value == "view" || c.value == "model" {
			t.Errorf("the list has %q", c.label)
		}
	}
}

// Every row of the list does something, or says why not.
func TestEveryActionWorks(t *testing.T) {
	for _, tag := range []string{"orchestrator", "claude", "antigravity", "t1"} {
		b := orchestraFor(t, 200, 58)
		b.start(b.orch, "Notes", "sonnet")
		p := b.pane(tag)
		b.goTo(p)
		b.showActions()
		for _, c := range b.dialog.items {
			b.goTo(p)
			b.showActions()
			b.flashText = ""
			i := slices.IndexFunc(b.dialog.items, func(x choice) bool { return x.value == c.value })
			if i < 0 { // it was for the view that the tile no longer has
				continue
			}
			before := b.screen()
			b.run(b.choose(i))
			if b.screen() == before {
				t.Errorf("%s: %q does nothing", tag, c.label)
			}
			b.dialog, b.all = nil, false
		}
	}
}

// The person's own leader stays what it is, also when it is one of these.
func TestALeaderWithAlt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	c := config.Default(agents.Rules())
	c.Leader, c.Keys = "alt+k", map[string]string{"zoom": "alt+z"}
	a, err := New(Options{Dir: t.TempDir(), Agents: agents.All, Config: c, Theme: theme.Warm()})
	if err != nil {
		t.Fatal(err)
	}
	a.key(press("alt+k"))
	if !a.leader || a.dialog != nil {
		t.Fatal("it is not the leader any more")
	}
	if a.key(press("alt+z")); !a.zoom {
		t.Error("the key after the leader does nothing")
	}
	if got := a.press("actions"); got != "Alt+K space" {
		t.Errorf("the hint is %q", got)
	}
	if got := a.press("waiting"); got != "Alt+N" {
		t.Errorf("the hint is %q", got)
	}
}

// The first row says when closing cuts nothing off, and quitting names what it
// would.
func TestSafeToClose(t *testing.T) {
	const safe = "nothing is running, safe to close"
	b := orchestraFor(t, 200, 40)
	o := b.orch
	b.hides(safe) // nobody has asked for anything yet
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	b.shows("1 not done, don't close yet")
	t1 := b.start(o, "Notes", "sonnet")
	b.say(o, provider.TurnEnded{})
	b.shows("1 not done, don't close yet")
	b.goTo(o)
	b.keys("alt+q")
	b.shows("Quit now?", "Claude Code t1 is still working.")
	b.keys("esc")
	b.say(t1, provider.TextDone{ID: "1", Text: "Done."}, provider.TurnEnded{})
	b.shows("1 not done, don't close yet") // the orchestrator reads the report
	b.turn(o, "All is well.")
	b.shows(safe)
	if b.askQuit(); b.dialog != nil {
		t.Error("quitting asks although nothing would be cut off")
	}

	// Threads that wait for room count too.
	for range maxWorking + 1 {
		b.start(o, "More", "haiku")
	}
	b.shows("4 not done, don't close yet")
	b.keys("alt+q")
	b.shows("t5 “More” has not reported back.")
}

// Border-line only says that it's safe when it knows. A tool's own CLI can work, or
// wait for a yes, without a word to Border-line.
func TestNotSafeToClose(t *testing.T) {
	const safe = "safe to close"
	begin := func() *orchestra {
		b := orchestraFor(t, 200, 40)
		b.ask("Improve the notes")
		return b
	}
	quits := func(b *orchestra) bool {
		b.askQuit()
		defer func() { b.dialog = nil }()
		return b.dialog == nil
	}

	b := begin()
	b.turn(b.orch, "Done.")
	b.shows(safe)
	c := b.pane("claude")
	tile, err := term.Start(term.Options{Cmd: exec.Command("/bin/sh", "-c", "exec sleep 60"), W: 60, H: 10, Changed: func() {}})
	if err != nil {
		t.Fatal(err)
	}
	defer tile.Close(0)
	c.cli, c.tile, c.state, c.used = true, tile, ready, true
	b.do(tickMsg{})
	b.shows(safe) // only in an earlier window
	c.lastKey = time.Now()
	b.do(tickMsg{})
	b.shows("look at Claude Code before you close")
	if !quits(b) {
		t.Error("quitting asks each time")
	}
	b.pane("codex").state = working
	b.askQuit()
	b.shows("Codex is still working.", "Border-line can't see if Claude Code is done in its own CLI.")
	b.dialog, b.pane("codex").state = nil, ready
	for state, want := range map[string]string{term.Done: safe, term.Working: "1 not done, don't close yet"} {
		c.report = term.Status{State: state, Turn: state == term.Working}
		b.do(tickMsg{})
		b.shows(want)
		if quits(b) != (want == safe) {
			t.Errorf("%s: whether quitting asks", state)
		}
	}

	// The last report was not read, because the plan was used up.
	b = begin()
	b.say(b.orch, provider.TurnStarted{})
	t1 := b.start(b.orch, "Notes", "sonnet")
	b.say(b.orch, provider.TurnEnded{Err: "You've hit your limit"})
	b.turn(t1, "Did it.")
	b.shows("nothing is running, but 1 message waits")
	if !quits(b) {
		t.Error("quitting asks although nothing would be cut off")
	}

	// The new orchestrator could not start, and the message still waits.
	b = begin()
	b.say(b.orch, provider.TurnStarted{})
	b.leads("gpt mini")
	b.say(b.orch, provider.Exited{Err: "broken"})
	b.shows("nothing is running, but 1 message waits")

	// A report came while it worked, and then its tool ended.
	b = begin()
	b.say(b.orch, provider.TurnStarted{})
	b.turn(b.start(b.orch, "Notes", "sonnet"), "Did it.")
	b.shows("1 not done, don't close yet")
	b.say(b.orch, provider.Exited{Err: "killed"})
	b.shows("nothing is running, but 1 message waits")

	// The person stopped a thread before it began with its task. It keeps that.
	b = begin()
	b.say(b.orch, provider.TurnStarted{})
	b.call(b.orch, "start_threads", one("Notes", "sonnet"))
	b.answer(b.orch, "y")
	b.shows("2 not done, don't close yet")
	b.keys("ctrl+]", "!")
	b.say(b.orch, provider.TurnEnded{Interrupted: true})
	b.shows(safe)

	// The conversation would be gone.
	b = begin()
	_ = b.saver.wait()
	sessions := filepath.Join(config.DataDir(), "sessions")
	if err := os.RemoveAll(sessions); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessions, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	b.turn(b.orch, "Done.")
	_ = b.saver.wait()
	b.do(tickMsg{})
	b.shows("this session can't be saved")
	b.askQuit()
	b.shows("This session could not be saved, so it can't be opened again as it is now")
}
