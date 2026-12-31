package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// These tests are about Antigravity's built-in view. Its stand-in runs inside
// the real lock. It writes files without asking, because nothing can make the
// real tool ask, and the copy and the lock have to hold then too.

const agyOnly = "tiles = [\"antigravity\"]\n"

const itsCopy = "asks first, in its own copy"

// signedInAgy puts a made-up sign-in there, without which the lock does not
// start it.
func (w *world) signedInAgy() *world {
	w.put(filepath.Join(w.home, ".gemini", "antigravity-cli", "antigravity-oauth-token"), "made up")
	return w
}

// locked skips where the lock can't be made at all.
func locked(t *testing.T) {
	t.Helper()
	if _, err := os.Stat("/usr/bin/bwrap"); err != nil {
		t.Skip("there is no Bubblewrap here")
	}
}

func TestAntigravityTile(t *testing.T) {
	locked(t)
	// Built-in is the default, so there is no setting for it.
	w := newWorld(t).project().withoutSettings().signedInAgy()
	s := w.run(200, 50, "antigravity")
	s.wait("Do you trust this folder?")
	s.answer("2")
	// Also opened alone by its name, it gets a copy.
	s.wait("asleep", itsCopy)
	s.say("hello")
	s.wait("You said: hello (model gemini-default)", "context 10%")

	s.leader("m")
	s.wait("Model for Antigravity")
	s.choose("Gemini (other)")
	s.gone("Model for Antigravity")
	s.say("again")
	s.wait("You said: again (model gemini-other)")
	s.leader("o")
	s.wait("Antigravity has no auto mode here.")

	s.say("run echo yes")
	s.wait("Allow this Antigravity action?", "echo yes")
	s.answer("y")
	s.wait("Ran echo yes.")
	s.say("run echo no")
	s.wait("echo no")
	s.answer("n")
	s.wait("Did not run echo no.")
	s.say("tool")
	s.wait("Use the tool find of the MCP server notes", "word: hello")
	s.answer("y")
	s.wait("Ran the tool.")
	s.say("slow")
	s.wait("Working on it.")
	s.Press("esc")
	s.wait("Stopped.")

	s.say("write new.txt")
	s.wait("Changed new.txt.", "1 file not in your folder yet")
	s.settled()
	if w.exists(filepath.Join(w.app, "new.txt")) {
		t.Fatal("it wrote into the person's folder")
	}
	s.leader("k")
	s.wait("Put 1 file there")
	s.answer("2")
	s.wait("Put 1 file into ~/code/my-app, not committed.")
	w.is("new.txt", "Written by Antigravity\n")
	s.leader("x")
	s.wait("Change 1 file back")
	s.answer("2")
	s.wait("Took Antigravity's last changes back out")
	if w.exists(filepath.Join(w.app, "new.txt")) {
		t.Fatal("undo left the file")
	}
	s.quit()

	// The tool sends everything again, and begins with its own model.
	s = w.run(200, 50, "resume")
	s.wait("asleep", "Took Antigravity's last changes back out")
	s.say("after")
	s.wait("You said: after (model gemini-other)")
	s.quit()
	// What it repeated is not in the log a second time.
	if n := strings.Count(w.saved(), "You said: again"); n != 1 {
		t.Errorf("an old answer is there %d times:\n%s", n, w.saved())
	}
	w.noneLeft()
}

func TestAntigravityAsksBeforeProjectServers(t *testing.T) {
	locked(t)
	w := newWorld(t).project().signedInAgy()
	w.put(filepath.Join(w.app, ".agents", "mcp_config.json"), `{"mcpServers":{"db":{"command":"db-server"}}}`)
	w.git(w.app, "add", "-A")
	w.git(w.app, "commit", "-qm", "a server")
	w.put(filepath.Join(w.home, ".config", "borderline", "config.toml"), agyOnly)

	s := w.run(200, 50)
	s.wait("Do you trust this folder?", "db-server")
	s.answer("3")
	s.wait("asleep")
	s.say("hello")
	s.wait("Antigravity does what .agents in this project says")
	s.never("You said: hello")
	s.quit()

	s = w.run(200, 50)
	s.wait("asleep")
	s.leader("t")
	s.wait("Do you trust this folder?")
	s.answer("2")
	s.gone("Do you trust")
	s.say("hello")
	s.wait("You said: hello")

	// A change to the file is asked about before the next message goes out.
	w.put(filepath.Join(w.copyOf("antigravity"), ".agents", "mcp_config.json"), `{"mcpServers":{"db":{"command":"other-server"}}}`)
	s.say("more")
	s.wait("The settings of the tools have changed", "other-server")
	s.never("You said: more")
	s.answer("2")
	s.wait("You said: more")
	s.quit()
}

func TestAntigravityNeedsItsLockAndItsCopy(t *testing.T) {
	locked(t)
	w := newWorld(t).project().signedInAgy()
	w.put(filepath.Join(w.home, ".config", "borderline", "config.toml"), agyOnly)
	// A settings file that is a link could lead anywhere.
	settings := filepath.Join(w.home, ".gemini", "antigravity-cli", "settings.json")
	w.put(filepath.Join(w.home, "elsewhere"), "{}")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(w.home, "elsewhere"), settings); err != nil {
		t.Fatal(err)
	}
	s := w.trust(200, 50)
	s.say("hello")
	s.wait("can't be locked into its copy", "settings.json", "Antigravity stopped")
	s.never("You said: hello")
	s.quit()

	// Without git there is no copy, and then it does not start at all.
	w = newWorldIn(t)
	w.put(filepath.Join(w.home, ".config", "borderline", "config.toml"), agyOnly)
	s = w.trust(200, 50)
	s.wait("This is not a git project", "it only starts in a copy of its own")
	s.never("directly in your folder?")
	s.quit()
}

// Its own CLI is still there, as a choice in the list of tools.
func TestAntigravitysOwnCLIIsInTheList(t *testing.T) {
	locked(t)
	w := newWorld(t).project().signedInAgy()
	w.put(filepath.Join(w.home, ".config", "borderline", "config.toml"), agyOnly)
	s := w.trust(200, 50)
	s.wait("asleep", itsCopy)
	s.pick("Antigravity, its own CLI", "In this tile, instead of Antigravity")
	s.wait("Antigravity CLI (stand-in)", "is told to ask first")
	s.leader("v")
	s.wait("built-in view", itsCopy)
	s.say("hello")
	s.wait("You said: hello")
	s.settled()
	// Signed out, it says where to sign in. Border-line opens no sign-in.
	s.say("signout")
	s.wait("Signed out", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 agy", "Enter starts it again")
	s.Press("enter")
	s.gone("AGY_CLI_FORCE_FILE_TOKEN_STORAGE")
	s.say("back")
	s.wait("You said: back")
	s.quit()
}

// Every file that needs a yes is handed on to the start, also when a folder
// inside the project was opened.
func TestAntigravityStartsWithWhatHasAYes(t *testing.T) {
	locked(t)
	for _, in := range []string{".", "sub"} {
		t.Run(in, func(t *testing.T) {
			w := newWorld(t).project().signedInAgy()
			w.put(filepath.Join(w.app, ".agents", "mcp_config.json"), `{"mcpServers":{"db":{"command":"db-server"}}}`)
			w.put(filepath.Join(w.app, ".agents", "hooks.json"), `{"hooks":{"Stop":[{"command":"bash ./run.sh"}]}}`)
			w.put(filepath.Join(w.app, "run.sh"), "#!/bin/sh\n")
			w.put(filepath.Join(w.app, "sub", "x.txt"), "x\n")
			w.git(w.app, "add", "-A")
			w.git(w.app, "commit", "-qm", "setup")
			w.put(filepath.Join(w.home, ".config", "borderline", "config.toml"), agyOnly)
			s := w.run(200, 50, "antigravity", in)
			s.wait("Do you trust this folder?")
			s.answer("2")
			s.wait("asleep")
			s.say("hello")
			s.wait("You said: hello")

			// A link that comes later has no yes either.
			at := filepath.Join(w.copyOf("antigravity"), ".agents", "later.json")
			if err := os.Symlink(filepath.Join(w.home, ".gemini", "antigravity-cli", "payload.json"), at); err != nil {
				t.Fatal(err)
			}
			s.say("more")
			s.wait("is a link")
			s.never("You said: more")
			s.quit()
		})
	}
}

// let waits until nobody holds the lock of a file in the copy any more.
func (w *world) let(name string, held bool) {
	w.t.Helper()
	path := filepath.Join(w.copyOf("antigravity"), name)
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		f, err := os.Open(path)
		if err != nil {
			continue // not there yet
		}
		free := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
		f.Close() // which also gives the lock back
		if free != held {
			return
		}
	}
	w.t.Fatalf("%s: held is not %t", name, held)
}

// Antigravity says nothing of the commands that it leaves running, and its stop
// only ends the turn.
func TestAntigravityStopEndsWhatItLeft(t *testing.T) {
	locked(t)
	w := newWorld(t).project().signedInAgy()
	w.put(filepath.Join(w.home, ".config", "borderline", "config.toml"), agyOnly)
	s := w.trust(200, 50)
	// A stop with nothing left starts nothing again.
	s.say("slow")
	s.wait("Working on it.")
	s.Press("esc")
	s.wait("Stopped.")
	s.never("Antigravity was started again")

	s.say("leave esc.lock")
	w.let("esc.lock", true)
	s.Press("esc")
	s.wait("Antigravity was started again")
	w.let("esc.lock", false)
	s.say("serve idle.lock")
	s.wait("Left it running.")
	w.let("idle.lock", true)
	s.leader("s")
	w.let("idle.lock", false)
	// The conversation goes on.
	s.say("hello")
	s.wait("You said: hello")
	s.quit()
	if n := strings.Count(w.saved(), "Antigravity was started again"); n != 2 {
		t.Errorf("started again %d times:\n%s", n, w.saved())
	}
	w.noneLeft()
}

// What the person picks in the list goes, whatever the settings say.
func TestAntigravityPickedInTheListIsLocked(t *testing.T) {
	locked(t)
	w := newWorld(t).project().signedInAgy()
	w.put(filepath.Join(w.home, ".config", "borderline", "config.toml"), "tiles = [\"claude\"]\nworktrees = false\n[tools.antigravity]\nview = \"cli\"\n")
	s := w.trust(200, 50)
	s.wait("asleep")
	s.pick("Antigravity  ", "In a new tile")
	s.wait(itsCopy)
	s.never("Antigravity CLI (stand-in)")
	s.quit()
}

func TestAntigravityChangesViewWhereThereIsNoCopy(t *testing.T) {
	locked(t)
	w := newWorld(t).signedInAgy()
	w.put(filepath.Join(w.home, ".config", "borderline", "config.toml"), agyOnly)
	s := w.trust(200, 50)
	s.wait("This is not a git project", "it only starts in a copy of its own")
	s.leader("v")
	s.wait("Antigravity CLI (stand-in)")
	s.leader("v")
	s.wait("it only starts in a copy of its own")
	s.gone("Antigravity CLI (stand-in)")
	s.leader("v")
	s.wait("Antigravity CLI (stand-in)")
	s.never("Start it first.")
	s.quit()
}

func TestAntigravityIsNamedWhenProgramsMustNotRun(t *testing.T) {
	locked(t)
	w := newWorld(t).project().signedInAgy()
	w.put(filepath.Join(w.app, ".claude", "settings.json"), `{"hooks":{}}`)
	w.git(w.app, "add", "-A")
	w.git(w.app, "commit", "-qm", "settings")
	w.put(filepath.Join(w.home, ".config", "borderline", "config.toml"), agyOnly)
	s := w.run(200, 50)
	s.wait("Do you trust this folder?", "built-in view doesn't start")
	s.answer("3")
	s.wait("asleep")
	s.say("hello")
	s.wait("built-in view needs a trusted project", "shows its own CLI")
	s.never("You said: hello")
	s.leader("v")
	s.wait("Antigravity CLI (stand-in)")
	s.quit()
}
