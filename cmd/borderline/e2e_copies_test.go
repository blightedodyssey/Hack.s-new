package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// These tests are about the agents' copies and the person's folder: no work
// is lost, nothing is written that was not asked for, and the window says
// where everything is.

const (
	where = "Each agent has its own copy of ~/code/my-app"
	first = "one\ntwo\n"
	after = first + "A line from Claude Code\n"
)

// copies returns the folders of the agents' copies.
func (w *world) copies() []string {
	out, _ := filepath.Glob(filepath.Join(w.home, ".local/share/borderline/worktrees/*/*/*"))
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
	return w.git(w.app, "branch", "--list", "--format=%(refname:short)", "borderline/*")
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
	for x := s.Text(); !strings.Contains(x, "1 file not in your folder yet") || !strings.Contains(x, "is told to ask first · 1 file in its copy"); x = s.Text() {
		if time.Now().After(end) {
			t.Fatalf("the file of the CLI tile is not counted:\n%s", s.Text())
		}
		time.Sleep(50 * time.Millisecond)
	}
	end2 := s.quit()
	if strings.Count(end2, "that you have not put into your folder") != 2 || !strings.Contains(end2, "Open this again with: borderline resume ") {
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
	s.wait("Put Claude Code's changes into ~/code/my-app?", "A first.txt")
	w.put(filepath.Join(w.copyOf("claude"), "second.txt"), "late\n")
	s.answer("2")
	s.wait("Put 1 file into ~/code/my-app, not committed.", "1 file not in your folder yet")
	if w.read(filepath.Join(w.app, "first.txt")) == "" || w.exists(filepath.Join(w.app, "second.txt")) {
		t.Fatal("the folder does not hold exactly what was shown")
	}
	end := s.quit()
	if !strings.Contains(end, "Claude Code has ") || w.read(filepath.Join(w.copyOf("claude"), "second.txt")) != "late\n" {
		t.Errorf("the later file is not safe:\n%s", end)
	}
}

// A keep can be taken back, while the agent goes on. What the person did in
// the meantime stays.
func TestUndo(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.leader("x")
	s.wait("There is no change of Claude Code's that Border-line can take back out.")
	s.Press("esc")
	s.say("write new.txt")
	s.wait("I wrote new.txt")
	s.settled()
	keep := func() {
		s.leader("k")
		s.wait("Put 1 file there")
		s.answer("2")
		s.wait("Put 1 file into ~/code/my-app, not committed. Ctrl+] x takes that back out.")
	}
	keep()
	written := w.read(filepath.Join(w.app, "new.txt"))
	w.put(filepath.Join(w.app, "notes.txt"), first+"my own line\n")
	s.say("slow")
	s.wait("Working on it.")
	s.leader("x")
	s.wait("Take Claude Code's last changes out of ~/code/my-app?", "D new.txt", "You put them there 1 minute ago.")
	s.answer("1")
	s.gone("last changes out of ~/code/my-app?")
	w.is("new.txt", written)
	s.leader("x")
	s.wait("Change 1 file back")
	s.answer("2")
	s.wait("Took Claude Code's last changes back out of ~/code/my-app, 1 file.")
	if w.exists(filepath.Join(w.app, "new.txt")) || w.read(filepath.Join(w.copyOf("claude"), "new.txt")) != written {
		t.Error("the file is not in the copy alone")
	}
	w.is("notes.txt", first+"my own line\n")
	s.leader("x")
	s.wait("There is no change of Claude Code's that Border-line can take back out.")
	s.Press("esc")
	s.leader("s")
	s.settled()
	s.wait("1 file not in your folder yet") // so it counts as new again

	// Where the person changed the same, nothing is written.
	keep()
	w.put(filepath.Join(w.app, "new.txt"), "mine\n")
	s.leader("x")
	s.wait("Change 1 file back")
	s.answer("2")
	s.wait("Nothing was written. See Claude Code's tile.", "Otherwise edit the file")
	w.is("new.txt", "mine\n")
	w.put(filepath.Join(w.app, "new.txt"), written)
	s.leader("u")
	s.wait("can't take it out any more")
	s.Press("esc")
	s.leader("x")
	s.wait("Change 1 file back")
	s.answer("2")
	s.wait("1 file not in your folder yet")
	if end := s.quit(); !strings.Contains(end, "Claude Code has 1 changed file that you have not put into your folder") {
		t.Errorf("%s", end)
	}
	s = w.run(200, 50, "resume")
	s.startTools("123")
	s.wait("ready", "1 file not in your folder yet")
	keep()
	w.is("new.txt", written)
	s.quitAfterKeep()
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
	s.answer("2")
	s.wait("Nothing was written, because notes.txt also changed in your folder")
	s.wait("Two ways to go on", "still in its copy", "~/.local/share/borderline/worktrees/my-app-")
	w.is("notes.txt", mine)
	if got := w.git(w.app, "status", "--porcelain"); got != " M notes.txt\n" {
		t.Errorf("status %q", got)
	}
	// A fresh copy says what goes with the old one, and only then does it.
	s.leader("u")
	s.wait("Start Claude Code from your folder as it is now?", "This would be deleted for good")
	s.answer("")
	s.gone("Start Claude Code from")
	if got := w.read(filepath.Join(w.copyOf("claude"), "notes.txt")); got != after {
		t.Fatalf("the copy is %q", got)
	}
	s.leader("u")
	s.wait("Delete that and make a fresh copy")
	s.answer("2")
	s.wait("Claude Code has a fresh copy of your folder.")
	if got := w.read(filepath.Join(w.copyOf("claude"), "notes.txt")); got != mine {
		t.Fatalf("the copy is %q", got)
	}
	s.say("edit")
	s.wait("Make this edit?")
	s.answer("y")
	s.settled()
	s.leader("k")
	s.wait("Put 1 file there")
	s.answer("2")
	s.wait("Put 1 file into ~/code/my-app")
	w.is("notes.txt", mine+"A line from Claude Code\n")
	s.quitAfterKeep()
}

// After Claude Code's work was kept, it can still be handed over, files
// included.
func TestHandOffAfterKeep(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("write new.txt")
	s.wait("I wrote new.txt")
	s.settled()
	s.leader("k")
	s.wait("Put 1 file there")
	s.answer("2")
	s.wait("Put 1 file into")
	s.leader("h")
	s.wait("Hand Claude Code's work to")
	s.Press("enter")
	s.wait("⤷ Claude Code's work, 1 file")
	s.say("go on")
	s.wait("› go on")
	until(t, "the file in Codex's copy", func() bool { return w.exists(filepath.Join(w.copyOf("codex"), "new.txt")) })
	s.settled()
	s.quitAfterKeep()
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
	s.Press("esc")
	if end := s.quit(); !strings.Contains(end, "Claude Code has ") {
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
	if end := s.quit(); !strings.Contains(end, "Claude Code has ") {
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
	s.answer("2")
	s.wait("Put 1 file into")
	if w.read(filepath.Join(sub, "here.txt")) == "" {
		t.Error("the file is not in the subfolder")
	}
	s.quitAfterKeep()
}

// Where there can be no copies, one agent works in the folder, the others
// wait, and each case gives its own reason.
func TestWhyThereAreNoCopies(t *testing.T) {
	t.Run("no commit", func(t *testing.T) {
		w := newWorld(t)
		w.git(w.app, "init", "-q")
		w.put(filepath.Join(w.app, "a.txt"), "mine\n")
		s := w.trust(200, 50)
		s.wait("Make the first commit of this project?", "~/code/my-app has")
		s.answer("1")
		s.startTools("1")
		s.wait("Claude Code works directly in ~/code/my-app", "This git project has no commit yet", "waiting for you")
		s.never("This is not a git project")
		// What the tile promises is there after the first commit.
		w.git(w.app, "commit", "-q", "--allow-empty", "-m", "first")
		s.leader("2")
		s.Press("enter")
		s.wait("Claude Code works directly in ~/code/my-app, the others in copies of it")
		s.settled()
		s.say("write b.txt")
		s.wait("I wrote b.txt", "1 file not in your folder yet")
		if w.read(filepath.Join(w.app, "b.txt")) != "" || w.read(filepath.Join(w.copyOf("codex"), "b.txt")) == "" {
			t.Error("Codex worked in the person's folder")
		}
		s.quit()
	})
	t.Run("the first commit", func(t *testing.T) {
		w := newWorld(t)
		w.git(w.app, "init", "-q")
		w.put(filepath.Join(w.app, "a.txt"), "mine\n")
		s := w.trust(200, 50)
		s.wait("Make the first commit of this project?", "~/code/my-app has")
		s.answer("2")
		s.startTools("1")
		s.wait("ready", "Each agent has its own copy of ~/code/my-app")
		s.say("write b.txt")
		s.wait("I wrote b.txt", "1 file not in your folder yet")
		if w.read(filepath.Join(w.copyOf("claude"), "a.txt")) != "mine\n" {
			t.Error("the person's file is not in the copy")
		}
		if got := w.git(w.app, "ls-tree", "-r", "HEAD"); got != "" {
			t.Errorf("in the commit is %q", got)
		}
		if got := strings.TrimSpace(w.git(w.app, "status", "--porcelain")); got != "?? a.txt" {
			t.Errorf("git status says %q", got)
		}
		s.settled()
		s.leader("k")
		s.wait("A b.txt", "Put 1 file there")
		s.answer("2")
		s.wait("Put 1 file into")
		if w.read(filepath.Join(w.app, "b.txt")) == "" {
			t.Error("the agent's file is not in the folder")
		}
		s.quitAfterKeep()
	})
	t.Run("ignored folder", func(t *testing.T) {
		w := newWorld(t).project()
		w.put(filepath.Join(w.app, ".gitignore"), "build/\n")
		w.put(filepath.Join(w.app, "build", "x"), "x")
		s := w.trust(200, 50, filepath.Join(w.app, "build"))
		s.startTools("1")
		s.wait("Claude Code works directly in ~/code/my-app/build", "git ignores this folder", "waiting for you")
		s.quit()
	})
	t.Run("a failure", func(t *testing.T) {
		w := newWorld(t).project()
		w.put(filepath.Join(w.home, ".local/share/borderline/worktrees"), "in the way")
		s := w.trust(260, 50) // the long path is there twice, and what follows is to stay in one row
		s.wait("The copy could not be made: ", "Enter tries again and asks first")
		s.leader("z")
		// The reason before it names a path of any length, so it can go over two
		// rows.
		until(t, "the word on the folder", func() bool {
			text := strings.ReplaceAll(s.Text(), "│", " ")
			return strings.Contains(strings.Join(strings.Fields(text), " "), "It would work directly in your folder.")
		})
		s.never("had a copy before")
		time.Sleep(300 * time.Millisecond)
		if got := w.sent("codex.args") + w.sent("agy.args") + strings.ReplaceAll(w.sent("claude.args"), "auth status\n", ""); got != "" {
			t.Errorf("agents started in the folder without asking: %s", got)
		}
		s.Press("enter") // the person can still say yes
		s.wait("Let Claude Code work directly in your folder?")
		s.answer("2")
		s.wait("Claude Code works directly in ~/code/my-app")
		s.quit()
	})
}

// A program that git starts can want to ask something, such as ssh when git-lfs
// has to fetch a file. There is nobody to ask, so what it says then is the
// reason why there is no copy.
func TestGitDoesNotAskInTheWindow(t *testing.T) {
	w := newWorld(t, "GIT_CONFIG_NOSYSTEM=1")
	w.put(filepath.Join(w.app, ".gitattributes"), "*.big filter=lfs\n")
	w.put(filepath.Join(w.app, "a.big"), "x\n")
	w.project()
	ssh := filepath.Join(w.home, "bin", "git-lfs")
	w.program(ssh, "[ $1 = version ] && echo git-lfs/3.8.1 && exit\n[ $1 = clean ] && exec cat\nprintf 'Enter passphrase: ' > /dev/tty && read x < /dev/tty && exec cat\necho 'Permission denied (publickey).' >&2\nexit 1")
	w.first(filepath.Dir(ssh))
	w.git(w.app, "config", "filter.lfs.clean", "git-lfs clean -- %f")
	w.git(w.app, "config", "filter.lfs.smudge", "git-lfs smudge -- %f")
	w.git(w.app, "config", "filter.lfs.required", "true")
	s := w.trust(200, 50, ".")
	s.wait("Enter tries again and asks first")
	s.leader("z")
	s.wait("The copy could not be made: "+ssh, "Permission denied (publickey).")
	if strings.Contains(w.output(), "Enter passphrase") {
		t.Error("the question is in the window")
	}
	s.quit()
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
	s.startTools("123")
	s.wait("ready", where, "1 file not in your folder yet")
	s.quit()
}

// wrapGit runs a line of shell before every git command.
func (w *world) wrapGit(line string) {
	w.t.Helper()
	dir := filepath.Join(w.home, "wrapped")
	w.program(filepath.Join(dir, "git"), line+"\nPATH=${PATH#*:} exec git \"$@\"")
	w.first(dir)
}

// When there is no copy for one agent, the others work in theirs.
func TestOneCopyCannotBeMade(t *testing.T) {
	w := newWorld(t).project()
	w.wrapGit("case \"$*\" in *'worktree add'*/claude\\ /*) echo 'fatal: the disk is full' >&2; exit 128;; esac")
	s := w.trust(200, 50, ".")
	s.startTools("2")
	s.wait("ready", "Enter tries again and asks first")
	s.leader("2")
	s.say("write b.txt")
	s.wait("I wrote b.txt", "1 file not in your folder yet")
	s.leader("1")
	s.leader("z")
	s.wait("The copy could not be made: fatal: the disk is full. It would work directly in your folder.")
	s.quit()
}

// What an agent runs in a container can leave files of another user. They stay
// when the copy is deleted, and that is all there is to say about them. Here a
// disk is in the copy, which even root can't delete.
func TestFilesThatCannotBeDeleted(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50, ".")
	s.wait("ready", where)
	s.say("write mine.txt")
	s.wait("I wrote mine.txt")
	s.quit()
	if err := os.MkdirAll(filepath.Join(w.copyOf("claude"), "node_modules", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	disks, all := filepath.Join(w.home, "disks"), "PATH='"+os.Getenv("PATH")+"' "
	w.program(disks, "for d in $("+all+"find \"$HOME/.local/share/borderline/worktrees\" -path '*/node_modules/x'); do "+all+"mount -t tmpfs tmpfs \"$d\" || exit; done\nexec "+w.binary+" \"$@\"")
	w.binary = filepath.Join(w.home, "with-disks")
	w.program(w.binary, "exec \"$("+all+"command -v unshare)\" --user --map-root-user --mount "+disks+" \"$@\"")
	if out := w.command("version"); !strings.HasPrefix(out, "borderline") {
		testkit.Skip(t, "this system does not allow a disk of one's own: %s", out)
	}
	s = w.run(200, 50, "resume")
	s.startTools("123")
	s.wait("ready", "1 file not in your folder yet")
	s.leader("k")
	s.wait("Put 1 file there")
	s.answer("2")
	s.wait("Put 1 file into ~/code/my-app")
	said := "Some files of a deleted copy can't be deleted (device or resource busy). Nothing in them is needed any more: ~/.local/share/borderline/worktrees/my-app-"
	out := s.quitAfterKeep()
	w.contains("quit", out, said, "borderline resume ")
	w.contains("clean", w.command("clean"), said)
	if strings.Contains(out, "was kept") || w.branches() != "" {
		t.Errorf("the copy is still there: %s", out)
	}
	s = w.run(200, 50, "resume")
	s.startTools("123")
	s.wait("ready", where)
	s.never("Enter tries again and asks first")
	s.quit()
	w.binary = binary
	w.contains("clean without the disk", w.command("clean"), "Nothing is left over")
	if left, _ := filepath.Glob(filepath.Join(w.home, ".local/share/borderline/worktrees/*")); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
}

// Everything that is made for a session is found again by clean, also when
// the window went away in the middle.
func TestQuitWhileCopiesAreMade(t *testing.T) {
	w := newWorld(t).project()
	w.wrapGit("case \"$*\" in *'worktree add'*) sleep 0.4;; esac")
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		s := w.run(200, 50, ".")
		s.Wait(time.Second, "Do you trust this folder?")
		if strings.Contains(s.Text(), "Do you trust") {
			s.answer("2")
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

// onRead is a person who does something before they answer.
type onRead func()

func (do onRead) Read(b []byte) (int, error) { do(); return copy(b, "y\n"), nil }

// A yes is for what the list showed, and not for what came in since.
func TestCleanDeletesWhatWasShown(t *testing.T) {
	w := newWorld(t).project()
	base, err := worktree.Start(w.app)
	if err != nil {
		t.Fatal(err)
	}
	copy, err := worktree.Planned(w.app, base, w.home, "20261227-120000-abcd", "claude").Create()
	if err != nil {
		t.Fatal(err)
	}
	late := filepath.Join(copy.Path, "late.txt")
	w.put(filepath.Join(copy.Path, "first.txt"), "work\n")
	var out strings.Builder
	in := bufio.NewReader(onRead(func() { w.put(late, "late\n") }))
	if tidy(in, &out, copy, "about") || w.read(late) != "late\n" || !strings.Contains(out.String(), "Left alone, because it changed after you were asked.") {
		t.Errorf("%s", out.String())
	}
	out.Reset()
	if !tidy(in, &out, copy, "about") || w.exists(copy.Path) || !strings.Contains(out.String(), "A late.txt") {
		t.Errorf("%s", out.String())
	}
}

// An answer that was typed before the question was there does not count.
func TestCleanTakesNoEarlyAnswer(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50, ".")
	s.wait("ready", "Each agent")
	w.put(filepath.Join(w.copyOf("claude"), "one.txt"), "work\n")
	w.put(filepath.Join(w.copyOf("codex"), "two.txt"), "work\n")
	s.quit()
	s = w.run(200, 50, "clean")
	s.wait("Delete this work for good? [y/N]")
	s.Paste("y\ny\n") // both at once
	s.wait("Deleted: ", "one.txt", "two.txt")
	s.Type("n")
	s.Press("enter")
	s.ended()
	if got := w.copies(); len(got) != 1 {
		t.Errorf("left: %v\n%s", got, s.Text())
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

// Two windows with one agent each share the folder. Each of them says so.
func TestTwoWindowsInOneFolder(t *testing.T) {
	const warning = "Another window also has an agent working directly in this folder."
	w := newWorld(t).project()
	first := w.open(200, 50, "antigravity", ".")
	first.wait("Antigravity CLI (stand-in)")
	until(t, "the session of an unused window", func() bool { return strings.Contains(w.command("sessions"), "(open)") })
	second := w.run(200, 50, "claude", ".")
	second.startTools("1")
	second.wait("ready", warning)
	first.never(warning)
	first.say("hello")
	first.wait("You said: hello", warning)
	first.answer("") // closes the box, and does not reach the tool
	first.gone(warning)
	if n := strings.Count(first.Text(), "You said:"); n != 1 {
		t.Errorf("the tool got %d lines", n)
	}
	second.quit()
	// Nothing was said there, so there is nothing to come back to.
	if out := w.command("sessions"); strings.Count(out, "\n") != 1 {
		t.Errorf("%s", out)
	}
	first.quit()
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
	s.answer("2")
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
	s.startTools("123")
	s.wait("› slow", " --no-server --continue")
	until(t, "Claude Code to start with its conversation", func() bool { return strings.Contains(w.sent("claude.args"), "--resume ") })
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
	if out := w.commandIn("\n\n", "clean"); !strings.Contains(out, "resume "+id+" <new folder>") || !strings.Contains(out, "Delete it anyway, for good?") {
		t.Errorf("%s", out)
	}
	s = w.run(200, 50, "resume", id, at)
	s.wait("Do you trust this folder?", "~/code/elsewhere") // it is another folder now
	s.answer("2")
	s.startTools("123")
	s.wait("ready", "Each agent has its own copy of ~/code/elsewhere", "1 file not in your folder yet")
	s.leader("k")
	s.wait("Put 1 file there")
	s.answer("2")
	s.wait("Put 1 file into ~/code/elsewhere")
	w.is("mine.txt", w.read(filepath.Join(w.copyOf("claude"), "mine.txt")))
	s.quitAfterKeep()
}
