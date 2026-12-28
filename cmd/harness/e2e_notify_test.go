package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// A tool says in its own screen how it is doing. The tile shows it, and someone
// in another window gets a notification.
func TestNotifications(t *testing.T) {
	w := newWorld(t, "SSH_TTY=").project().config(allThree)
	bin := filepath.Join(w.home, "bin")
	w.program(filepath.Join(bin, "omarchy-notification-send"), `printf '%s|' "$@" >> "$FAKE_LOG/news"
echo >> "$FAKE_LOG/news"
echo 7`)
	w.first(bin)
	told := func(want string) {
		t.Helper()
		until(t, want, func() bool { return strings.HasSuffix(w.sent("news"), want+"|\n") })
	}

	s := w.open(200, 50)
	s.wait("Antigravity CLI (stand-in)", "its own CLI")
	s.leader("3")
	s.wait("You are typing in the tile")
	s.say("says state=working")
	s.wait("Antigravity is working")
	s.say("says state=blocked:kind=question")
	s.wait("Antigravity needs you")
	s.say("says state=working")
	s.wait("Antigravity is working")
	if n := w.sent("news"); n != "" {
		t.Errorf("the person is looking, and gets %q", n)
	}

	s.T.Focus(false)
	s.say("says state=blocked:kind=permission:message=secret")
	told("-p|--app-name|harness|-u|normal|Antigravity needs you|It asks for permission · my-app")
	s.say("says state=done")
	told("-r|7|-p|--app-name|harness|-u|normal|Antigravity is done|Its turn is over · my-app")
	s.gone("Antigravity needs you")
	s.leader("1")
	s.say("hello")
	told("|Claude is done|Its turn is over · my-app")
	s.T.Focus(true)
	if n := w.sent("news"); strings.Contains(n, "secret") {
		t.Errorf("what the tool works on is in a notification: %s", n)
	}
	s.quit()
}
