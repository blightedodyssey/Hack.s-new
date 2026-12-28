package main

import (
	"strings"
	"testing"
)

// The tile may not say that Codex asks first while it works on in auto.
func TestCodexAsksFirstWhenItIsTrue(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("What shall we grow?", "5h 31%")
	s.leader("2")
	s.wait("Codex ›")
	s.leader("o")
	s.wait("Let Codex work without asking you?")
	s.Press("2", "enter")
	s.wait("built-in view · auto")
	s.say("slow")
	s.wait("Working on it.", "Esc stops")
	s.leader("o")
	s.wait("keeps working in auto until this turn ends", "built-in view · auto")
	s.Press("esc")
	s.gone("built-in view · auto")
	s.say("run go test ./auth")
	s.wait("Run this command?", "/bin/bash -lc 'go test ./auth'", "without its sandbox", "y yes", "then Enter")
	s.answer("n")
	s.wait("I did not run it.")
	in := w.sent("codex.in")
	if strings.Count(in, `"turn/start"`) != 2 || strings.Count(in, `"turn/interrupt"`) != 1 {
		t.Errorf("%s", in)
	}
	s.quit()
}

// What Codex begins by itself is work that can be seen and stopped.
func TestCodexGoesOnByItself(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("What shall we grow?", "5h 31%")
	s.leader("2")
	s.wait("Codex ›")
	s.say("background")
	s.wait("I will go on in the background.", "Working on it.", "Esc stops")
	s.Press("esc")
	s.wait("Stopped.")
	s.quit()
}
