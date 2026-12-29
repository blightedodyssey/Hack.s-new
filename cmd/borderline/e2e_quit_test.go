package main

import (
	"strings"
	"testing"
)

// Quitting after a keep removes the copy that Ctrl+] x needs, so it asks first.
// With work that is not in the folder the copy stays and nothing is asked.
func TestQuitWarnsBeforeUndoLost(t *testing.T) {
	t.Run("clean copy", func(t *testing.T) {
		w := newWorld(t).project()
		s := w.open(200, 50)
		s.wait("ready", where)
		s.say("write c1.txt")
		s.wait("I wrote c1.txt")
		s.settled()
		s.leader("k")
		s.wait("Put 1 file there")
		s.answer("2")
		s.wait("not committed. Ctrl+] x takes that back out.")

		s.leader("q")
		s.wait("Quit now?", "What you kept from Claude Code stays in your folder", "after you quit.", "Quit")
		s.choose("Stay")
		s.gone("Quit now?")
		s.never("Open this again")
		if n := w.running("claude"); n != 1 {
			t.Errorf("%d Claude Code processes after Stay, want 1", n)
		}

		s.leader("q")
		s.wait("Quit now?", "stays in your folder", "after you quit.", "Quit")
		s.choose("Quit")
		if out := s.ended(); !strings.Contains(out, "Open this again with: borderline resume") {
			t.Errorf("the last screen is:\n%s", out)
		}
		w.noneLeft()
	})

	t.Run("copy stays for work in it", func(t *testing.T) {
		w := newWorld(t).project()
		s := w.open(200, 50)
		s.wait("ready", where)
		s.say("write c1.txt")
		s.wait("I wrote c1.txt")
		s.settled()
		s.leader("k")
		s.wait("Put 1 file there")
		s.answer("2")
		s.wait("not committed. Ctrl+] x takes that back out.")
		s.say("write wip.txt")
		s.wait("I wrote wip.txt")
		s.settled()
		s.leader("q")
		s.wait("Quit now?", "Claude Code has 1 file not in your folder yet.", "Quit")
		s.never("after you quit.")
		s.answer("2")
		if out := s.ended(); !strings.Contains(out, "Open this again with: borderline resume") {
			t.Errorf("the last screen is:\n%s", out)
		}
		w.noneLeft()
	})
}
