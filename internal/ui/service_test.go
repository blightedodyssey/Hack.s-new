package ui

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// elsewhere stands in for the background service.
type elsewhere struct {
	did []string
}

func (e *elsewhere) note(s string) tea.Cmd {
	return func() tea.Msg { e.did = append(e.did, s); return nil }
}
func (e *elsewhere) Copy(s string) tea.Cmd { return e.note("copy " + s) }
func (e *elsewhere) Ring() tea.Cmd         { return e.note("ring") }
func (e *elsewhere) Leave() tea.Cmd        { return e.note("leave") }
func (e *elsewhere) Run(*exec.Cmd, tea.ExecCallback) tea.Cmd {
	return e.note("run")
}

// comesBack is the person closing what shows the window, and opening it again.
func (b *bench) comesBack() {
	b.Helper()
	b.do(watchedMsg(0))
	b.later(time.Minute)
	b.do(watchedMsg(7))
}

// What was typed before the person left is no answer when they are back, also
// though the question was in front of them then.
func TestAYesDoesNotOutliveTheViewer(t *testing.T) {
	b := window(t, 120, 40, 2)
	b.opt.Host = &elsewhere{}
	b.event(0, approval("1", "rm notes.txt"))
	b.later(time.Second)
	b.write("y")
	b.comesBack()
	b.keys("enter")
	if got := b.agent(0).told(); got != "" {
		t.Fatalf("an answer from before counted: %q", got)
	}
	// Seen again, and typed anew, it counts.
	b.later(time.Second)
	b.keys("backspace")
	b.later(time.Second)
	b.write("y")
	b.keys("enter")
	if got := b.agent(0).told(); got != "approve 1 1" {
		t.Errorf("told %q", got)
	}
}

// Rows that were read by whoever looked before have to be read again.
func TestWhoComesBackReadsAllAgain(t *testing.T) {
	b := window(t, 80, 20, 2)
	b.opt.Host = &elsewhere{}
	b.event(0, approval("1", strings.TrimSpace(strings.Repeat("echo one of many lines\n", 60))))
	for range 20 {
		b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	if k := b.panes[0].ask(); !k.gate.Seen() {
		t.Fatal("not all of it was seen")
	}
	b.comesBack()
	if k := b.panes[0].ask(); k.gate.Seen() || k.scroll != 0 {
		t.Errorf("it still counts as read, from row %d", k.scroll)
	}
}

// While something runs, quitting offers to leave it running.
func TestQuitOffersToLeave(t *testing.T) {
	b := window(t, 120, 40, 2)
	e := &elsewhere{}
	b.opt.Host = e
	b.panes[0].state = working
	b.run(b.askQuit())
	b.shows("Leave it running", "Stop and quit")
	b.later(time.Second)
	b.keys("down", "enter")
	if len(e.did) != 1 || e.did[0] != "leave" {
		t.Errorf("did %q", e.did)
	}
}

// In a small window there is no room for that question, and the second Ctrl+C
// leaves instead of stopping what runs.
func TestSmallWindowLeaves(t *testing.T) {
	b := window(t, 20, 6, 2)
	e := &elsewhere{}
	b.opt.Host = e
	b.panes[0].state = working
	b.keys("ctrl+c")
	if !strings.Contains(b.flashText, "All goes on") {
		t.Errorf("said %q", b.flashText)
	}
	b.keys("ctrl+c")
	if len(e.did) != 1 || e.did[0] != "leave" {
		t.Errorf("did %q", e.did)
	}
}
