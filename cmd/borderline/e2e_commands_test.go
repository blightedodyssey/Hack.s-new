package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/config"
)

// Help, and looking after sessions, work whatever is wrong with the settings.
func TestBrokenSettings(t *testing.T) {
	w := newWorld(t).project().config("[tools.claude]\nmode = \"aks\"\n")
	for args, want := range map[string]string{
		"help":           "side by side",
		"--help":         "side by side",
		"version":        "borderline ",
		"sessions":       "No saved sessions.",
		"clean":          "Nothing is left over.",
		"clean --help":   "side by side",
		"claude --help":  "side by side",
		"login -h":       "side by side",
		"clean --force":  "takes nothing after it",
		"sessions x":     "takes nothing after it",
		"status --watch": "takes nothing after it",
		"status":         "aks",
		".":              "aks",
	} {
		if out := w.command(strings.Fields(args)...); !strings.Contains(out, want) {
			t.Errorf("%q: %s", args, out)
		}
	}
}

// Without a settings file, every agent of the usual ones has a tile.
func TestNoSettings(t *testing.T) {
	w := newWorld(t).project()
	if err := os.Remove(filepath.Join(w.home, ".config", "borderline", "config.toml")); err != nil {
		t.Fatal(err)
	}
	s := w.open(300, 50)
	s.wait("ready", "Each agent")
	n := 0
	for _, ag := range agents.All {
		if ag.Default {
			w.copyOf(ag.Key)
			n++
		}
	}
	if got := w.copies(); len(got) != n {
		t.Errorf("copies: %v", got)
	}
	s.quit()
}

// The settings may be written like the documents write them.
func TestLeaderAsWritten(t *testing.T) {
	w := newWorld(t).project().config("leader = \"Ctrl+G\"\n[keys]\nzoom = \"F\"\n")
	s := w.trust(200, 50, "claude", ".")
	s.wait("asleep")
	s.Press("ctrl+g", "r")
	s.wait("ready", "Ctrl+G then")
	s.Press("ctrl+g", "?")
	s.wait("Press Ctrl+G, let go, then:")
	s.Press("esc")
	s.settled()
	s.quitting("ctrl+g")
	s.ended()
}

// A key that can never be pressed stops the start, with a word on which.
func TestDeadKeys(t *testing.T) {
	for text, want := range map[string]string{
		"leader = \"ctl+x\"\n":         "ctl+x",
		"[keys]\nzoom = \"shfit+z\"\n": "shfit+z",
		"[keys]\nzoom = \"k\"\n":       "keep",
	} {
		w := newWorldIn(t).project().config(text)
		if out := w.run(200, 50, ".").ended(); !strings.Contains(out, want) {
			t.Errorf("%s: %s", text, out)
		}
	}
}

// One sign-in that fails does not keep the others from being offered.
func TestLoginGoesOn(t *testing.T) {
	w := newWorld(t, "FAKE_SIGNED_OUT=1").project()
	bad := filepath.Join(w.home, "bad-claude")
	w.program(bad, "exit 1")
	w.config("[tools.claude]\ncommand = \"" + bad + "\"\n[tools.antigravity]\ncommand = \"/nowhere/agy\"\n")
	cmd := exec.Command(binary, "login")
	cmd.Dir, cmd.Env = w.app, w.env
	b, err := cmd.CombinedOutput()
	out := string(b)
	if err == nil {
		t.Error("it ends as if all had worked")
	}
	for _, want := range []string{"did not finish", "Codex: opening its own sign-in", "Signing in with the stand-in", "Antigravity: not installed", "did not work for Claude Code"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in: %s", want, out)
		}
	}
	if strings.Contains(out, "borderline antigravity") {
		t.Errorf("it points to a tool that is not installed: %s", out)
	}
}

// Asked for by name, an agent is not passed over: a script has to notice.
func TestLoginOfOneThatCannot(t *testing.T) {
	person(t, "agy")
	for key, want := range map[string]string{"claude": "Claude Code: not installed. Install", "antigravity": "Antigravity: Sign in in a terminal, with the sign-in kept in a file: AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 agy"} {
		err := sign(config.Default(agents.Rules()), "login", []string{key})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", key, err)
		}
	}
}

// Ctrl+C ends the sign-in that has the terminal, and nothing else.
func TestLoginGoesOnAfterCtrlC(t *testing.T) {
	w := newWorld(t, "FAKE_SIGNED_OUT=1").project()
	waits := filepath.Join(w.home, "claude-waits")
	w.put(waits, "#!/bin/bash\n[ \"$2\" = status ] && exit 1\necho Waiting for the browser\nexec sleep 1000\n")
	if err := os.Chmod(waits, 0o755); err != nil {
		t.Fatal(err)
	}
	w.config("[tools.claude]\ncommand = \"" + waits + "\"\n")
	s := w.run(120, 40, "login")
	s.wait("Waiting for the browser")
	s.Press("ctrl+c")
	s.wait("claude did not finish", "Codex: opening its own sign-in")
	s.ended()
}

// Border-line can get the same Ctrl+C later than the tool, which has ended by
// then. It must not count for the next agent.
func TestCtrlCThatComesLate(t *testing.T) {
	w := newWorld(t).project()
	claude, codex := filepath.Join(w.home, "claude-ends"), filepath.Join(w.home, "codex-waits")
	w.program(claude, `cd "$FAKE_LOG"
[ "$2" = status ] && exit 1
: >opened
(until [ -e next ]; do sleep 0.01; done; kill -INT $PPID; : >late) &
exit 1`)
	w.program(codex, `cd "$FAKE_LOG"
if [ "$2" = status ]; then
	[ -e opened ] || exit 1
	: >next
	exec sleep 600
fi
: >next
until [ -e late ]; do sleep 0.01; done`)
	w.config("[tools.claude]\ncommand = \"" + claude + "\"\n[tools.codex]\ncommand = \"" + codex + "\"\n")
	s := w.run(120, 40, "login")
	s.wait("claude did not finish", "Codex: opening its own sign-in", "did not work for Claude Code")
	s.ended()
	s.never("cut short")
}

// It can also come while the tool is still asked whether it is signed in. Then
// there is no answer, and the sign-in must not open all the same.
func TestCtrlCBeforeTheSignIn(t *testing.T) {
	w := newWorld(t, "FAKE_SIGNED_OUT=1").project()
	slow := filepath.Join(w.home, "slow-claude")
	w.program(slow, `trap '' INT
echo "$2" >> "$FAKE_LOG/asked"
exec sleep 600`)
	w.config("[tools.claude]\ncommand = \"" + slow + "\"\n")
	s := w.run(120, 40, "login")
	until(t, "the question to the tool", func() bool { return w.sent("asked") != "" })
	s.Press("ctrl+c")
	s.wait("Claude Code: the question was cut short", "Codex: opening its own sign-in")
	s.ended()
	if got := w.sent("asked"); got != "status\n" {
		t.Errorf("Claude Code was started for %q", got)
	}
	w.noneLeft()
}

// Names of files and folders can hold codes for the terminal. An agent can
// choose them, and they are also printed when no window is open.
func TestHostileNames(t *testing.T) {
	w := newWorld(t)
	w.app = filepath.Join(w.home, "code", "my\x1b]0;owned\a-app")
	w.project()
	w.put(filepath.Join(w.app, ".gitignore"), "*.x\n")
	s := w.open(200, 50)
	s.wait("ready", "Each agent has its own copy of ~/code/my-app")
	w.put(filepath.Join(w.copyOf("codex"), "\x1b]52;c;ZXZpbA==\a\x1b]0;owned\a\u202ename.x"), "work\n")
	s.quit()
	out := w.output()
	if !strings.Contains(out, "Codex has name.x that you have not put into your folder: ~/") {
		t.Errorf("%q", out[strings.LastIndex(out, "Saving"):])
	}
	out += w.command("sessions") + w.commandIn("n\n", "clean")
	id := strings.Fields(w.command("sessions"))[0]
	if err := os.Rename(w.app, filepath.Join(w.home, "moved")); err != nil {
		t.Fatal(err)
	}
	w.app = w.home
	out += w.command("resume", id) + w.command("no\x1b]0;owned\a")
	for _, want := range []string{"  ~/code/my-app  ", "  name.x  (git ignores it)\n", "is gone: " + w.home + "/code/my-app\n", "no is not a folder"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q was not printed", want)
		}
	}
	for _, bad := range []string{"\x1b]52;", "\x1b]0;owned", "\u202e"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q reached the terminal", bad)
		}
	}
}

// A session from a newer version can have an agent this one does not know.
// It is said, and its part of the session is kept.
func TestUnknownAgentIsKept(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("hello")
	s.wait("You said: hello")
	s.quit()
	file, _ := filepath.Glob(filepath.Join(w.home, ".local/share/borderline/sessions/*.json"))
	if len(file) != 1 {
		t.Fatalf("%v", file)
	}
	text := strings.Replace(w.read(file[0]), `"provider":"codex"`, `"provider":"goose"`, 1)
	if !strings.Contains(text, "goose") {
		t.Fatalf("%s", text)
	}
	w.put(file[0], text)
	s = w.run(200, 50, "resume")
	s.wait("You said: hello", "goose")
	s.say("more")
	s.wait("You said: more")
	s.quit()
	if !strings.Contains(w.read(file[0]), `"goose"`) {
		t.Error("the unknown agent's part is gone")
	}
	// One that can't be read at all is named.
	w.put(file[0], "{ half")
	for _, c := range []string{"sessions", "clean"} {
		if out := w.command(c); !strings.Contains(out, "Can't be read: ") {
			t.Errorf("%s: %s", c, out)
		}
	}
	if w.read(file[0]) != "{ half" {
		t.Error("the unreadable session was touched")
	}
	// It may be the one that the person wants, when they open the last one.
	w.put(file[0], "")
	if out := w.command("resume"); !strings.Contains(out, "there is a session that can't be read, and it may be the one of this folder; borderline sessions names it") {
		t.Errorf("%s", out)
	}
	w.put(file[0], "{ half")
	s = w.run(200, 50)
	s.startTools("123")
	s.wait("ready")
	s.say("another one")
	s.wait("You said: another one")
	s.quit()
	if err := os.Chtimes(file[0], time.Time{}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	s = w.run(200, 50, "resume")
	s.wait("You said: another one", "A newer session can't be read")
	s.quit()
}
