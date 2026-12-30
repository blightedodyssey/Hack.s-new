package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// These tests are about what is left when something went wrong: a keep that was
// cut off, a project or a copy that is gone, and folders nobody knows.

// killed quits by a kill, so nothing is tidied up.
func (s screen) killed() {
	s.w.t.Helper()
	_ = s.cmd.Process.Signal(syscall.SIGKILL)
	s.ended()
	s.w.noneLeft()
}

func (w *world) contains(what, text string, want ...string) {
	w.t.Helper()
	for _, x := range want {
		if !strings.Contains(text, x) {
			w.t.Errorf("%s: no %q in:\n%s", what, x, text)
		}
	}
}

// The system ends the agents of a Border-line that was killed, but not what
// they had started. The next Border-line that has the session does.
func TestWhatAKillLeavesRunning(t *testing.T) {
	w := newWorld(t).project()
	kill := func(s screen, times int) {
		s.wait("ready")
		s.say("serve")
		until(t, "the session to be saved", func() bool { return strings.Count(w.saved(), "The server runs.") == times })
		_ = s.cmd.Process.Signal(syscall.SIGKILL)
		s.ended()
		until(t, "only the server to run", func() bool { return len(w.left()) == 1 && w.commands() == 1 })
	}
	kill(w.open(200, 50), 1)
	s := w.run(200, 50, "resume")
	s.startTools("1")
	s.wait("ready", "Something that an agent had started was", "the last time, so it was ended.")
	if w.commands() != 0 {
		t.Error("the server still runs")
	}
	kill(s, 2)
	w.contains("clean", w.command("clean"), "Ended what an agent had left running: the session ", " in ~/code/my-app")
	w.noneLeft()
}

// Until the person has put the folder right, every place says that a keep was
// cut off there, and nobody advises to delete the agent's copy.
func TestCutOffKeep(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50, ".")
	s.wait("ready", where)
	s.say("edit")
	s.wait("Make this edit?")
	s.answer("y")
	s.wait("I added a line to notes.txt")
	s.settled()
	// What a keep leaves when it is killed.
	old := strings.TrimSpace(w.git(w.app, "commit-tree", "HEAD^{tree}", "-m", "x"))
	w.git(w.app, "update-ref", "refs/borderline/before-keep/7", old)
	w.put(filepath.Join(w.app, ".git/.borderline-keep-7/old/x"), "x")
	mine := "one\ntwo\nhalf\n"
	w.put(filepath.Join(w.app, "notes.txt"), mine)

	said := "Changing files in ~/code/my-app was cut off"
	command := "git restore --overlay --source=refs/borderline/before-keep/7 --worktree -- :/"
	s.leader("z")
	s.leader("k")
	s.wait("Put Claude Code's changes into", "M notes.txt", said, command)
	s.answer("2")
	s.wait("Nothing was written, because notes.txt also changed", "don't give Claude Code a fresh copy")
	s.never("Two ways to go on")
	w.is("notes.txt", mine)
	s.quit()

	id := strings.Fields(w.command("sessions"))[0]
	for _, args := range [][]string{{"claude"}, {}} { // one agent would build on these files, more get copies of them
		s = w.run(200, 50, args...)
		s.startTools("1")
		s.wait("ready")
		s.leader("z")
		s.wait(said, command, "borderline clean takes this message away")
		s.quit()
	}
	w.contains("clean", w.commandIn("\n\n", "clean"), said, command, "Delete the files as they were for good")
	// A new file of the person's stays, also when git knows of it.
	w.put(filepath.Join(w.app, "new.txt"), "mine\n")
	w.git(w.app, "add", "new.txt")
	w.git(w.app, strings.Fields(command)[1:]...)
	w.is("notes.txt", first)
	w.is("new.txt", "mine\n")
	w.git(w.app, "rm", "-q", "-f", "new.txt")
	w.contains("clean", w.commandIn("y\n\n", "clean"), "Removed what was left of changing files in ~/code/my-app")
	if out := w.command("clean"); strings.Contains(out, "cut off") || w.exists(filepath.Join(w.app, ".git/.borderline-keep-7")) {
		t.Errorf("%s", out)
	}
	s = w.run(200, 50, "resume", id)
	s.startTools("1")
	s.wait("ready │")
	s.leader("k")
	s.wait("Put 1 file there")
	s.answer("2")
	s.wait("Put 1 file into ~/code/my-app")
	w.is("notes.txt", after)
	s.quitAfterKeep()
}

// Pressing Ctrl+C three times leaves at once, but not in the middle of a keep.
func TestLeaveWhileFilesArrive(t *testing.T) {
	w := newWorld(t).project()
	busy, goOn := filepath.Join(w.home, "busy"), filepath.Join(w.home, "go-on")
	w.wrapGit("case \"$*\" in *'update-ref refs/borderline/before-keep'*) : > " + busy + "; while [ ! -e " + goOn + " ]; do sleep 0.05; done;; esac")
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("write new.txt")
	s.wait("I wrote new.txt")
	s.settled()
	s.leader("k")
	s.wait("Put 1 file there")
	s.answer("2")
	s.until("the keep", func() bool { return w.exists(busy) })
	s.leader("q")
	s.wait("Quit now?", "stays in your folder", "after you quit.")
	s.answer("2")
	s.wait("Saving and tidying up")
	for range 10 { // more than three, because signals that come together count as one
		_ = s.cmd.Process.Signal(syscall.SIGINT)
		time.Sleep(20 * time.Millisecond)
	}
	w.put(goOn, "")
	s.ended()
	if w.read(filepath.Join(w.app, "new.txt")) == "" {
		t.Error("the file did not arrive")
	}
	if left := w.git(w.app, "for-each-ref", "refs/borderline/before-keep"); left != "" {
		t.Errorf("the keep was cut off: %s", left)
	}
}

// The project was renamed, and another one has its name now.
func TestAnotherProjectInItsPlace(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("write mine.txt")
	s.wait("I wrote mine.txt")
	s.quit()
	id := strings.Fields(w.command("sessions"))[0]
	at := w.app + "-old"
	if err := os.Rename(w.app, at); err != nil {
		t.Fatal(err)
	}
	w.git(w.home, "clone", "-q", at, w.app)
	started := w.sent("claude.args")
	w.contains("resume", w.run(200, 50, "resume").ended(), "another one has its name now: ~/code/my-app", "borderline resume "+id+" <new folder>", "is still here: ")
	w.contains("clean", w.commandIn("\n", "clean"), "borderline resume "+id+" <new folder>", "Delete it anyway, for good?")
	if w.sent("claude.args") != started {
		t.Error("the agent was started")
	}
	w.contains("the old name", w.command("resume", id, w.home), "don't belong to ~")
	s = w.run(200, 50, "resume", id, at)
	s.wait("Do you trust this folder?")
	s.answer("2")
	s.startTools("1")
	s.wait("ready", "Each agent has its own copy of ~/code/my-app-old", "1 file not in your folder yet")
	s.quit()
	// While the project is there, another folder is a mistake.
	w.contains("resume", w.command("resume", id, w.app), "the project of this session is still there", "~/code/my-app-old")
}

// The person moved Border-line's folder to a disk with more room and left a
// link. The copies are still those of the session, and new ones work as before.
func TestDataFolderBehindALink(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50, ".")
	s.wait("ready", where)
	s.say("write mine.txt")
	s.wait("I wrote mine.txt")
	s.quit()
	data, big := filepath.Join(w.home, ".local/share/borderline"), filepath.Join(w.home, "big")
	if err := errors.Join(os.Rename(data, big), os.Symlink(big, data)); err != nil {
		t.Fatal(err)
	}
	if out := w.commandIn("n\ny\n", "clean"); strings.Contains(out, "belongs to no saved session") || len(w.copies()) != 1 {
		t.Errorf("clean took the copy of a session for nobody's:\n%s", out)
	}
	s = w.run(200, 50, "resume")
	s.startTools("1")
	s.wait("ready", where, "1 file not in your folder yet")
	w.put(filepath.Join(w.copyOf("codex"), "other.txt"), "work\n")
	s.leader("2")
	s.leader("k")
	s.wait("Put 1 file there")
	s.answer("2")
	s.wait("Put 1 file into ~/code/my-app")
	w.is("other.txt", "work\n")
	if out := s.quitAfterKeep(); strings.Contains(out, "made a folder itself") || len(w.copies()) != 1 {
		t.Errorf("quit took the copy of a session for nobody's:\n%s", out)
	}
}

// The person has another name on a new computer, and brought the home folder
// along.
func TestRenamedHome(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50, ".")
	s.wait("ready", where)
	s.say("write mine.txt")
	s.wait("I wrote mine.txt")
	s.quit()
	id := strings.Fields(w.command("sessions"))[0]
	was := w.home
	w.home = was + "-renamed"
	if err := os.Rename(was, w.home); err != nil {
		t.Fatal(err)
	}
	for i := range w.env {
		w.env[i] = strings.ReplaceAll(w.env[i], was, w.home)
	}
	w.app, w.log = filepath.Join(w.home, "code", "my-app"), filepath.Join(w.home, "log")
	w.contains("resume", w.command("resume", id), "borderline resume "+id+" <new folder>", "The copy of claude is still here: ~/.local/share/borderline/worktrees/")
	s = w.run(200, 50, "resume", id, w.app)
	s.wait("Do you trust this folder?")
	s.answer("2")
	s.startTools("1")
	s.wait("ready", where, "1 file not in your folder yet")
	s.leader("k")
	s.wait("Put 1 file there")
	s.answer("2")
	s.wait("Put 1 file into ~/code/my-app")
	if out := s.quitAfterKeep(); strings.Contains(out, "made a folder itself") || len(w.copies()) != 0 {
		t.Errorf("%v is left:\n%s", w.copies(), out)
	}
}

// A session that a newer Border-line saved still has its copies, although this
// one can't read which they are.
func TestCleanWithASessionItCannotRead(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50, ".")
	s.wait("ready", where)
	s.say("write mine.txt")
	s.wait("I wrote mine.txt")
	s.quit()
	file := filepath.Join(w.home, ".local/share/borderline/sessions", strings.Fields(w.command("sessions"))[0]+".json")
	for _, by := range []struct{ field, with, why string }{
		{`{"version":`, `{"version":9`, "it was saved by a newer version of Border-line"},
		{`"tiles":[{`, `"tiles":[{"role":"thread",`, "another version of Border-line saved it, with something that this one would lose"},
	} {
		mine := w.read(file)
		other := strings.Replace(mine, by.field, by.with, 1)
		w.put(file, other)
		id := strings.TrimSuffix(filepath.Base(file), ".json")
		for _, args := range [][]string{{"resume", id}, {"resume"}} {
			w.contains("resume", w.command(args...), "the session "+id+" can't be opened: "+by.why)
		}
		out := w.commandIn("y\ny\n", "clean")
		w.contains("clean", out, by.why, "Left alone, because its session can't be read: ~/.local/share/borderline/worktrees/my-app-")
		if len(w.copies()) != 1 || strings.Contains(out, "for good") || w.read(file) != other {
			t.Errorf("%s", out)
		}
		w.put(file, mine)
	}
	// Without the session they belong to nobody.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if out := w.commandIn("y\n", "clean"); len(w.copies()) != 0 {
		t.Errorf("%s", out)
	}
}

// Somebody deleted the folder of a copy. What the agent committed or staged
// comes back, and the other agents don't wait for it.
func TestFolderOfACopyIsDeleted(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50, ".")
	s.wait("ready", where)
	at := w.copyOf("claude")
	w.put(filepath.Join(at, "deep.txt"), "work\n")
	w.git(at, "add", "-A")
	w.git(at, "commit", "-qm", "work")
	w.put(filepath.Join(at, "staged.txt"), "work\n")
	w.git(at, "add", "staged.txt")
	if err := os.RemoveAll(at); err != nil {
		t.Fatal(err)
	}
	branch := strings.TrimSpace(w.git(w.app, "branch", "--list", "--format=%(refname:short)", "borderline/*/claude"))
	s.leader("z")
	s.leader("k")
	s.wait("the folder of this copy is gone", branch)
	s.Press("esc")
	s.quitting("ctrl+]")
	w.contains("quit", s.ended(), "Claude Code has 1 changed file and 1 commit", "the branch "+branch+" in ~/code/my-app")
	w.contains("clean", w.commandIn("\n", "clean"), "the branch "+branch, "A staged.txt", "commits: 1", "Delete this work for good?")
	s = w.run(200, 50, "resume")
	s.startTools("1")
	s.wait("ready", where, "The folder of Claude Code's copy was gone. It was made again", "from what git still had of it.", "2 files not in your folder yet")
	s.never("waiting for you")
	if w.read(filepath.Join(at, "deep.txt")) != "work\n" || w.read(filepath.Join(at, "staged.txt")) != "work\n" {
		t.Error("the work is not back")
	}
	s.quit()
}

// When it can't come back, only its own tile waits, and the branch is named.
func TestCopyThatCannotComeBack(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50, ".")
	s.wait("ready", where)
	at := w.copyOf("claude")
	w.git(at, "commit", "-qm", "work", "--allow-empty")
	s.killed()
	if err := os.RemoveAll(at); err != nil {
		t.Fatal(err)
	}
	w.put(at, "in the way")
	s = w.run(200, 50, "resume")
	s.wait("waiting for you", "Its copy could not be made again")
	s.startTools("2")
	s.wait("Codex", "ready")
	branch := strings.TrimSpace(w.git(w.app, "branch", "--list", "--format=%(refname:short)", "borderline/*/claude"))
	s.quitting("ctrl+]")
	w.contains("quit", s.ended(), "Claude Code has 1 commit", "the branch "+branch)
}

// With the project gone nobody knows what is in a copy. It is only deleted
// after a yes to just that.
func TestCleanWithoutTheProject(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	s.say("write mine.txt")
	s.wait("I wrote mine.txt")
	s.quit()
	if err := os.RemoveAll(w.app); err != nil {
		t.Fatal(err)
	}
	w.app = w.home
	out := w.commandIn("\n", "clean")
	w.contains("clean", out, "Border-line can't tell all that is in it: there is no git project in ~/code/my-app any more", "Delete it anyway, for good? [y/N]")
	if len(w.copies()) != 1 {
		t.Fatal("the copy is gone without a yes")
	}
	w.commandIn("y\n", "clean")
	if c := w.copies(); len(c) != 0 {
		t.Errorf("left: %v", c)
	}
}

// An agent makes a copy itself. It is named at the end, and clean says whose
// it is.
func TestFolderOfAnAgent(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready", where)
	at := w.copyOf("claude")
	w.git(at, "worktree", "add", "-q", "../feature")
	w.put(filepath.Join(filepath.Dir(at), "feature", "x.txt"), "work\n")
	hasNot(t, w.command("status"), "Copies") // it is in use, and clean leaves it alone
	w.contains("quit", s.quit(), "An agent made a folder itself", "/feature")
	out := w.commandIn("\n", "clean")
	w.contains("clean", out, "/feature", "an agent made this folder, not Border-line", "Delete it anyway, for good?")
	if strings.Contains(out, "fatal") || w.read(filepath.Join(filepath.Dir(at), "feature", "x.txt")) != "work\n" {
		t.Errorf("%s", out)
	}
}
