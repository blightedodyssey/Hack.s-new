package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
)

// news stands in for Omarchy's notifications. Each one becomes a line. told
// waits until the last one ends like this.
func (w *world) news() (told func(want string)) {
	bin := filepath.Join(w.home, "bin")
	w.program(filepath.Join(bin, "omarchy-notification-send"), `printf '%s|' "$@" >> "$FAKE_LOG/news"
echo >> "$FAKE_LOG/news"
echo 7`)
	w.first(bin)
	return func(want string) {
		w.t.Helper()
		until(w.t, want, func() bool { return strings.HasSuffix(w.sent("news"), want+"|\n") })
	}
}

// A tool says in its own screen how it is doing. The tile shows it, and someone
// in another window gets a notification.
func TestNotifications(t *testing.T) {
	w := newWorld(t, "SSH_TTY=").project().config(allThree)
	told := w.news()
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

	away := func(does, want string) {
		t.Helper()
		s.say("away " + does)
		s.wait("You said: away " + does[:min(30, len(does))]) // more could go on in the next line
		s.T.Focus(false)
		told(want)
		s.T.Focus(true)
	}
	away("says state=blocked:kind=permission:message=secret", "-p|--app-name|Border-line|-u|normal|Antigravity needs you|It asks for permission · my-app")
	away("says state=done", "-r|7|-p|--app-name|Border-line|-u|normal|Antigravity is done|Its turn is over · my-app")
	s.gone("Antigravity needs you")
	s.leader("1")
	s.say("wait " + filepath.Join(w.log, "go"))
	s.wait("I wait for it.")
	s.leader("3")
	away("write "+filepath.Join(w.log, "go"), "|Claude Code is done|Its turn is over · my-app")
	if n := w.sent("news"); strings.Contains(n, "secret") {
		t.Errorf("what the tool works on is in a notification: %s", n)
	}
	s.leave()
}

// What a tool said about itself ends with the tool, and with its view.
func TestReportsEnd(t *testing.T) {
	w := newWorld(t, "SSH_TTY=").project().config("tiles = [\"claude\", \"antigravity\"]\n[tools.claude]\nview = \"cli\"\n")
	told := w.news()
	s := w.trust(200, 50)
	s.startTools("12")
	s.wait("Claude Code (stand-in)", "Antigravity CLI (stand-in)", "You are typing in the tile")
	typed := func(text string) {
		t.Helper()
		s.say(text)
		s.wait("You said: " + text)
	}

	// The built-in view knows by itself when a turn is on.
	typed("says state=idle")
	s.wait("ready")
	s.leader("v")
	s.wait("built-in view", "Claude Code ›")
	s.say("slow")
	s.wait("Working on it.")
	s.leader("v")
	s.wait("Claude Code is still working. Stop it first: Ctrl+] s.")
	s.Press("esc")
	s.wait("Stopped.")
	s.leader("v")
	s.wait("Claude Code (stand-in)", "its own CLI")

	// One that starts again has not said anything yet.
	typed("says state=working")
	s.wait("working │")
	s.leader("r")
	s.gone("You said: says state=working")
	s.wait("Claude Code (stand-in)", "its own CLI")

	// Whoever says how it is doing rings as well. That is no news.
	away := func(does, want string) {
		t.Helper()
		typed("away " + does)
		s.T.Focus(false)
		told(want)
		s.T.Focus(true)
	}
	away("bell", "|Claude Code needs you|It rang · my-app")
	typed("says state=working")
	away("bell and says state=blocked", "|Claude Code needs you|It waits for you · my-app")
	if n := strings.Count(w.sent("news"), "It rang"); n != 1 {
		t.Errorf("it rang %d times:\n%s", n, w.sent("news"))
	}
	typed("says state=working")
	s.wait("working │")
	away("break", "|Claude Code has stopped|Its tool has ended · my-app")
	s.wait("stopped")
	s.gone("working │")
	s.leader("q")
	s.ended() // nothing is going on any more, so there is no question
	w.noneLeft()
}

// Of a tool in its own CLI often only the bell counts. While the person is away
// it is told once, also if the tile already needed them before they left. And
// they are away from the start of a sign-in until they do something here: the
// terminal says nothing about the focus while a sign-in has it.
func TestNewsOfABell(t *testing.T) {
	w := newWorld(t, "SSH_TTY=").project()
	told := w.news()
	w.program(filepath.Join(w.home, "codex"), `export FAKE_SIGNED_OUT=1
if [ "$*" = login ]; then
	echo "The browser is open."
	until [ -e "$FAKE_LOG/go" ]; do sleep 0.05; done
fi
exec '`+filepath.Join(faketest.Tools(t), "codex")+`' "$@"`)
	w.program(filepath.Join(w.home, "agy"), `for n in 1 2 3 4; do
	until [ -e "$FAKE_LOG/ring $n" ]; do sleep 0.05; done
	printf '\a'
	echo "Ring $n."
	echo "$n" >> "$FAKE_LOG/rang"
done
until [ -e "$FAKE_LOG/end" ]; do sleep 0.05; done`)
	// The fourth tile is the stand-in of OpenCode. The window tells the tile
	// that has the keyboard when the focus has gone, once it has taken in the
	// terminal's word. Nothing else shows that, and a ring that came before
	// would come while the person is still here.
	w.config("tiles = [\"claude\", \"codex\", \"antigravity\", \"opencode\"]\n[tools.codex]\ncommand = \"~/codex\"\n[tools.antigravity]\ncommand = \"~/agy\"\n")
	gone := filepath.Join(w.log, "focus gone")
	do := func(name string) { w.put(filepath.Join(w.log, name), "") }
	rang := func(n int) {
		t.Helper()
		told("|Antigravity needs you|It rang · my-app")
		if got := strings.Count(w.sent("news"), "\n"); got != n {
			t.Errorf("%d notifications, want %d:\n%s", got, n, w.sent("news"))
		}
	}
	s := w.open(200, 50)
	s.wait("Enter opens Codex's own sign-in", "its own CLI")
	// Keys go out before the window has read them: open moves through the
	// tiles, Antigravity's among them. A ring while Antigravity still has the
	// keyboard is rightly no news. So it rings once the fourth tile's tool has
	// begun, which it only does with the keyboard.
	s.leader("4")
	s.leader("r")
	s.wait("OpenCode (stand-in)")
	s.say("away write " + gone)
	s.wait("You said: away write")
	do("ring 1")
	s.wait("Ring 1.", "Antigravity needs you")
	s.T.Focus(false)
	until(t, "the window to take in that the focus has gone", func() bool { _, err := os.Stat(gone); return err == nil })
	do("ring 2")
	rang(1)
	do("ring 3")
	s.wait("Ring 3.")
	s.T.Focus(true)

	// Keys come after the focus, in the same order.
	s.leader("2")
	s.wait("Codex › Enter signs in to Codex")
	s.Press("enter")
	s.wait("The browser is open.")
	do("ring 4")
	until(t, "the fourth ring", func() bool { return strings.HasSuffix(w.sent("rang"), "4\n") })
	do("go")
	s.wait("GPT-5.6 Codex", "Ring 4.")
	rang(2)
	do("end")
	told("|Antigravity has stopped|Its tool has ended · my-app")
	s.T.Focus(true)
	s.leave()
	w.noneLeft()
}
