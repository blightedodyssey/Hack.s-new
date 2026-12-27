package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
)

// Yes to an edit for the session once let Claude delete files unasked too.
func TestClaudeStillAsksAfterYesForTheSession(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(120, 40, "claude")
	s.wait("ready")
	s.say("edit")
	s.wait("Make this edit?", "edits and new files in this")
	s.answer("s")
	s.settled()
	s.say("run rm notes.txt")
	s.wait("rm notes.txt")
	s.answer("n")
	s.wait("I did not run it")
	s.quit()
}

// Claude goes on by itself when a command in the background has ended. The
// person has to be able to stop that.
func TestClaudeWorksByItself(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(120, 40, "claude")
	s.wait("ready")
	s.say("background 1m")
	s.wait("I am looking at it.", "is working")
	s.Press("esc")
	s.settled()
	until(t, "the request to stop", func() bool { return strings.Contains(w.sent("claude.in"), `"subtype":"interrupt"`) })
	s.say("hello")
	s.wait("You said: hello")
	s.quit()
}

// A sign-in check that hangs was once left behind.
func TestClaudeSignInCheckIsEnded(t *testing.T) {
	w := newWorld(t).project()
	command := filepath.Join(w.home, "claude")
	w.put(command, `#!/bin/sh
if [ "$1 $2" = "auth status" ]; then
	trap '' TERM HUP INT
	echo hanging > "$FAKE_LOG/check"
	while :; do sleep 0.2; done
fi
exec '`+filepath.Join(faketest.Tools(t), "claude")+`' "$@"
`)
	if err := os.Chmod(command, 0o755); err != nil {
		t.Fatal(err)
	}
	w.config("[tools.claude]\ncommand = \"" + command + "\"\n")
	s := w.open(120, 40, "claude")
	until(t, "the check", func() bool { return w.sent("check") != "" })
	s.quit()
	w.noneLeft()
}
