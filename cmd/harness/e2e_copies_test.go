package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// These tests are about the agents' copies and the person's folder: no work
// is lost, nothing is written that was not asked for, and the window says
// where everything is.

const (
	where = "Each agent has its own copy of ~/code/my-app"
	first = "one\ntwo\n"
	after = first + "A line from Claude\n"
)

// copies returns the folders of the agents' copies.
func (w *world) copies() []string {
	out, _ := filepath.Glob(filepath.Join(w.home, ".local/share/harness/worktrees/*/*/*"))
	return out
}

func (w *world) copyOf(agent string) string {
	w.t.Helper()
	for _, c := range w.copies() {
		if filepath.Base(c) == agent {
			return c
		}
	}
	w.t.Fatalf("%s has no copy in %v", agent, w.copies())
	return ""
}

func (w *world) exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// is fails unless the person's file holds this text.
func (w *world) is(name, want string) {
	w.t.Helper()
	if got := w.read(filepath.Join(w.app, name)); got != want {
		w.t.Fatalf("%s holds %q, want %q", name, got, want)
	}
}

func (w *world) branches() string {
	return w.git(w.app, "branch", "--list", "--format=%(refname:short)", "harness/*")
}

func TestCopiesAreSaid(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	if n := len(w.copies()); n != 3 {
		t.Fatalf("%d copies", n)
	}
	s.leader("?")
	s.wait("What an agent changes stays in its copy")
	s.Press("esc")
	s.say("write new.txt")
	s.wait("I wrote new.txt", "1 file not in your folder yet · Ctrl+] k")
	s.settled()
	// What a tool's own CLI changed is found too, without a word from it.
	w.put(filepath.Join(w.copyOf("antigravity"), "from-agy.txt"), "x\n")
	s.leader("3")
	s.say("hello")
	s.wait("You said: hello")
	end := time.Now().Add(soon)
	for strings.Count(s.Text(), "1 file not in your folder yet") != 2 {
		if time.Now().After(end) {
			t.Fatalf("the file of the CLI tile is not counted:\n%s", s.Text())
		}
		time.Sleep(50 * time.Millisecond)
	}
	end2 := s.quit()
	if strings.Count(end2, "that you have not put into your folder") != 2 || !strings.Contains(end2, "Open this again with: harness resume ") {
		t.Errorf("%s", end2)
	}
	if n := len(w.copies()); n != 2 {
		t.Errorf("%d copies are kept, want the 2 with work", n)
	}
	w.is("new.txt", "")
}

// Whatever comes into the copy after the list was shown stays new.
func TestKeepTakesWhatWasShown(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("write first.txt")
	s.wait("I wrote first.txt")
	s.settled()
	s.leader("k")
	s.wait("Put Claude's changes into ~/code/my-app?", "A first.txt")
	w.put(filepath.Join(w.copyOf("claude"), "second.txt"), "late\n")
	s.Press("1")
	s.wait("Put 1 file into ~/code/my-app, not committed.", "1 file not in your folder yet")
	if w.read(filepath.Join(w.app, "first.txt")) == "" || w.exists(filepath.Join(w.app, "second.txt")) {
		t.Fatal("the folder does not hold exactly what was shown")
	}
	end := s.quit()
	if !strings.Contains(end, "Claude has ") || w.read(filepath.Join(w.copyOf("claude"), "second.txt")) != "late\n" {
		t.Errorf("the later file is not safe:\n%s", end)
	}
}

// When the person changed the same lines, nothing is written, and there are
// two ways on that work.
func TestKeepConflict(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50, ".")
	s.wait("ready", where)
	s.say("edit")
	s.wait("Make this edit?")
	s.answer("y")
	s.wait("I added a line to notes.txt")
	s.settled()
	s.leader("z") // one line for each sentence
	mine := "one\ntwo\nmy own line\n"
	w.put(filepath.Join(w.app, "notes.txt"), mine)
	s.leader("k")
	s.wait("Put 1 file there")
	s.Press("1")
	s.wait("Nothing was written, because notes.txt changed in your folder too")
	s.wait("Two ways to go on", "still in its copy", "~/.local/share/harness/worktrees/my-app-")
	w.is("notes.txt", mine)
	if got := w.git(w.app, "status", "--porcelain"); got != " M notes.txt\n" {
		t.Errorf("status %q", got)
	}
	// A fresh copy says what goes with the old one, and only then does it.
	s.leader("u")
	s.wait("Start Claude from your folder as it is now?", "This would be deleted for good")
	s.Press("enter")
	s.gone("Start Claude from")
	if got := w.read(filepath.Join(w.copyOf("claude"), "notes.txt")); got != after {
		t.Fatalf("the copy is %q", got)
	}
	s.leader("u")
	s.wait("Delete that and make a fresh copy")
	s.Press("2")
	s.wait("Claude has a fresh copy of your folder.")
	if got := w.read(filepath.Join(w.copyOf("claude"), "notes.txt")); got != mine {
		t.Fatalf("the copy is %q", got)
	}
	s.say("edit")
	s.wait("Make this edit?")
	s.answer("y")
	s.settled()
	s.leader("k")
	s.wait("Put 1 file there")
	s.Press("1")
	s.wait("Put 1 file into ~/code/my-app")
	w.is("notes.txt", mine+"A line from Claude\n")
	s.quit()
}

// After Claude's work was kept, it can still be handed over, files included.
func TestHandOffAfterKeep(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("write new.txt")
	s.wait("I wrote new.txt")
	s.settled()
	s.leader("k")
	s.wait("Put 1 file there")
	s.Press("1")
	s.wait("Put 1 file into")
	s.leader("h")
	s.wait("Hand Claude's work to")
	s.Press("enter")
	s.wait("⤷ Claude's work, 1 file")
	s.say("go on")
	s.wait("› go on")
	until(t, "the file in ChatGPT's copy", func() bool { return w.exists(filepath.Join(w.copyOf("chatgpt"), "new.txt")) })
	s.settled()
	s.quit()
}

// Files git does not track are not brought back, so they are named, and the
// copy stays.
func TestIgnoredFilesAreNamed(t *testing.T) {
	w := newWorld(t).project()
	w.put(filepath.Join(w.app, ".gitignore"), ".env\n")
	w.git(w.app, "add", "-A")
	w.git(w.app, "commit", "-qm", "ignore")
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("write .env")
	s.wait("I wrote .env")
	s.settled()
	s.leader("z")
	s.leader("k")
	s.wait("git ignores .env, so that stays in the copy.")
	if end := s.quit(); !strings.Contains(end, "Claude has ") {
		t.Errorf("%s", end)
	}
	if w.read(filepath.Join(w.copyOf("claude"), ".env")) == "" {
		t.Error("the file is gone")
	}
	if out := w.commandIn("n\n", "clean"); !strings.Contains(out, ".env  (git ignores it)") || !strings.Contains(out, "Delete this work for good?") {
		t.Errorf("%s", out)
	}
	if w.read(filepath.Join(w.copyOf("claude"), ".env")) == "" {
		t.Error("the file is gone after a no")
	}
}

// Commits are work too, on whatever branch the agent made them.
func TestCommitsAreKept(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	at := w.copyOf("claude")
	w.git(at, "checkout", "-qb", "other")
	w.put(filepath.Join(at, "deep.txt"), "work\n")
	w.git(at, "add", "-A")
	w.git(at, "commit", "-qm", "work")
	if end := s.quit(); !strings.Contains(end, "Claude has ") {
		t.Errorf("%s", end)
	}
	if w.read(filepath.Join(at, "deep.txt")) != "work\n" {
		t.Error("committed work is gone")
	}
}

// In a subfolder of a project, also one git doesn't know yet, the agents work
// in the same subfolder of their copy.
func TestSubfolder(t *testing.T) {
	w := newWorld(t).project()
	sub := filepath.Join(w.app, "part")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	s := w.open(200, 50, sub)
	s.wait("ready", "Each agent has its own copy of ~/code/my-app/part")
	s.say("write here.txt")
	s.wait("I wrote here.txt")
	s.settled()
	s.leader("k")
	s.wait("A part/here.txt", "Put 1 file there")
	s.Press("1")
	s.wait("Put 1 file into")
	if w.read(filepath.Join(sub, "here.txt")) == "" {
		t.Error("the file is not in the subfolder")
	}
	s.quit()
}

// Where there can be no copies, one agent works in the folder, the others
// wait, and each case gives its own reason.
func TestWhyThereAreNoCopies(t *testing.T) {
	t.Run("no commit", func(t *testing.T) {
		w := newWorld(t)
		w.git(w.app, "init", "-q")
		s := w.open(200, 50)
		s.wait("Claude works directly in ~/code/my-app", "This git project has no commit yet", "waiting for you")
		s.never("This is not a git project")
		s.quit()
	})
	t.Run("ignored folder", func(t *testing.T) {
		w := newWorld(t).project()
		w.put(filepath.Join(w.app, ".gitignore"), "build/\n")
		w.put(filepath.Join(w.app, "build", "x"), "x")
		s := w.open(200, 50, filepath.Join(w.app, "build"))
		s.wait("Claude works directly in ~/code/my-app/build", "git ignores this folder", "waiting for you")
		s.quit()
	})
	t.Run("a failure", func(t *testing.T) {
		w := newWorld(t).project()
		w.put(filepath.Join(w.home, ".local/share/harness/worktrees"), "in the way")
		s := w.open(200, 50)
		s.wait("The copy could not be made: ", "Enter starts it anyway")
		s.leader("z")
		s.wait("It would work directly in your folder.")
		s.never("had a copy before")
		time.Sleep(300 * time.Millisecond)
		if got := w.sent("codex.args") + w.sent("agy.args") + strings.ReplaceAll(w.sent("claude.args"), "auth status\n", ""); got != "" {
			t.Errorf("agents started in the folder without asking: %s", got)
		}
		s.Press("enter") // the person can still say yes
		s.wait("Claude works directly in ~/code/my-app")
		s.quit()
	})
}

// A session that is opened again where no copies can be made does not let
// three agents loose in the person's folder.
func TestResumeWithoutCopies(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("write mine.txt")
	s.wait("I wrote mine.txt")
	s.quit()
	kept := w.copyOf("claude")
	if err := os.Rename(filepath.Join(w.app, ".git"), filepath.Join(w.home, "git-away")); err != nil {
		t.Fatal(err)
	}
	args := w.sent("codex.args") + w.sent("agy.args")
	s = w.run(200, 50, "resume")
	s.wait("waiting for you", "This is not a git project")
	time.Sleep(300 * time.Millisecond)
	if now := w.sent("codex.args") + w.sent("agy.args"); now != args {
		t.Errorf("agents started in the folder without asking: %s", strings.TrimPrefix(now, args))
	}
	s.quit()
	if err := os.Rename(filepath.Join(w.home, "git-away"), filepath.Join(w.app, ".git")); err != nil {
		t.Fatal(err)
	}
	if w.read(filepath.Join(kept, "mine.txt")) == "" {
		t.Fatal("the work is gone")
	}
	s = w.run(200, 50, "resume")
	s.wait("ready", where, "1 file not in your folder yet")
	s.quit()
}

// Everything that is made for a session is found again by clean, also when
// the window went away in the middle.
func TestQuitWhileCopiesAreMade(t *testing.T) {
	w := newWorld(t).project()
	slow := filepath.Join(w.home, "slow")
	w.put(filepath.Join(slow, "git"), "#!/bin/sh\ncase \"$*\" in *'worktree add'*) sleep 0.4;; esac\nPATH=${PATH#*:} exec git \"$@\"\n")
	if err := os.Chmod(filepath.Join(slow, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, e := range w.env {
		if strings.HasPrefix(e, "PATH=") {
			w.env[i] = "PATH=" + slow + ":" + e[5:]
		}
	}
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		s := w.run(200, 50, ".")
		s.Wait(time.Second, "Do you trust this folder?")
		if strings.Contains(s.Text(), "Do you trust") {
			s.Press("enter")
		}
		until(t, "the first copy", func() bool { return len(w.copies()) > 0 })
		_ = s.cmd.Process.Signal(sig)
		s.ended()
		w.noneLeft() // a git that was running finishes what it began
		w.commandIn("y\ny\ny\n", "clean")
		if c, b := w.copies(), w.branches(); len(c) > 0 || strings.TrimSpace(b) != "" {
			t.Errorf("after %v, clean left %v and the branches %q", sig, c, b)
		}
	}
}

// A copy whose folder is gone still has a branch, and maybe commits on it.
func TestCleanFindsBranches(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	_ = s.cmd.Process.Signal(syscall.SIGKILL)
	s.ended()
	w.noneLeft()
	at := w.copyOf("claude")
	w.put(filepath.Join(at, "deep.txt"), "work\n")
	w.git(at, "add", "-A")
	w.git(at, "commit", "-qm", "work")
	for _, c := range w.copies() {
		if err := os.RemoveAll(c); err != nil {
			t.Fatal(err)
		}
	}
	out := w.commandIn("n\n", "clean")
	if !strings.Contains(out, "commits: 1") || strings.Count(w.branches(), "\n") != 1 {
		t.Errorf("after a no the branches are %q:\n%s", w.branches(), out)
	}
	if out = w.commandIn("y\n", "clean"); w.branches() != "" {
		t.Errorf("left %q:\n%s", w.branches(), out)
	}
}

// Nobody else touches a session while its window is open.
func TestOpenSessionIsLeftAlone(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("write new.txt")
	s.wait("I wrote new.txt")
	if out := w.commandIn("y\ny\ny\ny\n", "clean"); !strings.Contains(out, "Left alone: the session") {
		t.Errorf("%s", out)
	}
	if n := len(w.copies()); n != 3 {
		t.Fatalf("clean left %d of 3 copies of an open window", n)
	}
	if out := w.command("sessions"); !strings.Contains(out, "(open)") {
		t.Errorf("%s", out)
	}
	second := w.run(200, 50, "resume")
	if out := second.ended(); !strings.Contains(out, "is open in another window") {
		t.Errorf("%s", out)
	}
	s.say("still here")
	s.wait("You said: still here")
	s.quit()
	if out := w.command("sessions"); strings.Contains(out, "(open)") {
		t.Errorf("%s", out)
	}
}

// Closing takes a moment. Ctrl+C or a closed terminal in that time does not
// lose what was said.
func TestInterruptedClosing(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("words to keep")
	s.wait("You said: words to keep")
	s.say("stuck") // it takes a while to end
	s.wait("I am stuck now.")
	s.leader("q")
	s.wait("Stop and quit")
	s.Press("2")
	s.wait("Saving and tidying up")
	_ = s.cmd.Process.Signal(syscall.SIGINT)
	_ = s.cmd.Process.Signal(syscall.SIGHUP)
	_ = s.cmd.Process.Signal(syscall.SIGTERM)
	if out := s.ended(); !strings.Contains(out, "Open this again with") {
		t.Errorf("%s", out)
	}
	w.noneLeft()
	s = w.run(200, 50, "resume")
	s.wait("You said: words to keep")
	s.quit()
}

// The power can go at any time, also in the first turn.
func TestCrashInTheFirstTurn(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("slow")
	s.wait("working")
	s.leader("3")
	s.say("hello agy")
	s.wait("You said: hello agy")
	time.Sleep(400 * time.Millisecond)
	_ = s.cmd.Process.Kill()
	s.ended()
	for _, pid := range w.left() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	s = w.run(200, 50, "resume")
	s.wait("› slow", "args: --continue")
	if a := w.sent("claude.args"); !strings.Contains(a, "--resume ") {
		t.Errorf("Claude started without its conversation: %s", a)
	}
	s.quit()
}

func TestMovedProject(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("write mine.txt")
	s.wait("I wrote mine.txt")
	s.quit()
	id := strings.Fields(w.command("sessions"))[0]
	at := filepath.Join(w.home, "code", "elsewhere")
	if err := os.Rename(w.app, at); err != nil {
		t.Fatal(err)
	}
	w.app = at
	if out := w.command("resume", id); !strings.Contains(out, "is gone") || !strings.Contains(out, "resume "+id+" <new folder>") || !strings.Contains(out, "is still here: ") {
		t.Errorf("%s", out)
	}
	if out := w.commandIn("y\ny\n", "clean"); !strings.Contains(out, "Left alone") {
		t.Errorf("%s", out)
	}
	s = w.run(200, 50, "resume", id, at)
	s.wait("Do you trust this folder?", "~/code/elsewhere") // it is another folder now
	s.Press("1")
	s.wait("ready", "Each agent has its own copy of ~/code/elsewhere", "1 file not in your folder yet")
	s.leader("k")
	s.wait("Put 1 file there")
	s.Press("1")
	s.wait("Put 1 file into ~/code/elsewhere")
	w.is("mine.txt", w.read(filepath.Join(w.copyOf("claude"), "mine.txt")))
	s.quit()
}
