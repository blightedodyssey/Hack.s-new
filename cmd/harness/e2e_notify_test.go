package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A tool says in its own screen how it is doing. The tile shows it, and someone
// in another window gets a notification.
func TestNotifications(t *testing.T) {
	w := newWorld(t, "SSH_TTY=").project().config(allThree)
	bin := filepath.Join(w.home, "bin")
	w.put(filepath.Join(bin, "omarchy-notification-send"), "#!/bin/sh\nprintf '%s|' \"$@\" >> \"$FAKE_LOG/news\"\necho >> \"$FAKE_LOG/news\"\necho 7\n")
	if err := os.Chmod(filepath.Join(bin, "omarchy-notification-send"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, e := range w.env {
		if path, ok := strings.CutPrefix(e, "PATH="); ok {
			w.env[i] = "PATH=" + bin + ":" + path
		}
	}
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
