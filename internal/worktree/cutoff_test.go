package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// half returns the only thing that was cut off.
func half(t *testing.T, root string) CutOff {
	t.Helper()
	cut, err := CutOffs(root)
	if err != nil || len(cut) != 1 {
		t.Fatalf("%+v %v", cut, err)
	}
	return cut[0]
}

func TestCutOffKeep(t *testing.T) {
	t.Parallel()
	root := project(t, "b.txt", "b\n", "c.txt", "c\n")
	put(t, root, "b.txt", "b\nnot committed\n")
	tr := create(t, root, "claude")
	for _, n := range []string{"a.txt", "b.txt", "c.txt"} {
		_ = os.Remove(filepath.Join(tr.Path, n))
	}
	put(t, tr.Path, "pkg/new.txt", "new\n")
	before := files(t, root)
	if cut, err := CutOffs(root); len(cut) != 0 || err != nil {
		t.Fatalf("%+v %v", cut, err)
	}
	cutOff(t, root, tr, 2)

	// It is found from the project, also when that has moved since.
	now := root + "-renamed"
	if err := os.Rename(root, now); err != nil {
		t.Fatal(err)
	}
	c := half(t, now)
	if c.Dir != now || !strings.Contains(c.Error(), "Changing files in "+now+" was cut off") {
		t.Errorf("%+v: %v", c, c)
	}
	_, command, _ := strings.Cut(c.Error(), "\ngit ")
	run(t, now, strings.Fields(command)...)
	same(t, "after the command it names", before, files(t, now))
	if err := c.Remove(); err != nil {
		t.Fatal(err)
	}
	clean(t, now)
}

// While a keep runs, nothing is said about it, and Border-line does not end in
// the middle of it.
func TestRunningKeep(t *testing.T) {
	main := project(t)
	roots := []string{main, second(t, main)}
	defer func() { step = func(int) {} }()
	steps := 0
	step = func(int) {
		steps++
		for _, root := range roots {
			if cut, err := CutOffs(root); len(cut) != 0 || err != nil {
				t.Errorf("%+v %v", cut, err)
			}
		}
		if writing.TryLock() {
			t.Error("Border-line could end now")
		}
	}
	for i, root := range roots {
		steps = 0
		tr := create(t, root, []string{"claude", "codex"}[i])
		put(t, tr.Path, "new.txt", "new\n")
		keep(t, tr)
		if steps == 0 {
			t.Error("no step was seen")
		}
	}
	if !writing.TryLock() {
		t.Error("Border-line can't end after the keep")
	}
	writing.Unlock()
}

// begin prepares a keep. Then kill does what the system does when Border-line
// is killed.
func begin(t *testing.T, root string) (s *swap, kill func()) {
	t.Helper()
	r, err := open(root)
	if err == nil {
		s, err = r.newSwap(nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return s, func() { s.free(); _ = s.top.Close() }
}

// Before the first file changes there is nothing to get back, only a folder
// to clean up.
func TestCutOffBeforeTheFirstFile(t *testing.T) {
	t.Parallel()
	main := project(t)
	for _, root := range []string{main, second(t, main)} {
		_, kill := begin(t, root)
		if cut, err := CutOffs(root); len(cut) != 0 || err != nil {
			t.Errorf("it still runs: %+v %v", cut, err)
		}
		kill()
		c := half(t, root)
		if c.Ref != "" || c.Dir != root {
			t.Errorf("%+v", c)
		}
		if err := c.Remove(); err != nil {
			t.Error(err)
		}
		clean(t, root)
	}
}

// The project is a second folder of a repository, and nobody can write to the
// folder above it.
func TestCutOffInASecondFolder(t *testing.T) {
	t.Parallel()
	asOwner(t, func(t *testing.T) {
		main := project(t)
		root := second(t, main)
		tr := create(t, root, "claude")
		put(t, tr.Path, "a.txt", "theirs\n")
		put(t, tr.Path, "b.txt", "theirs\n")
		_ = os.Chmod(filepath.Dir(root), 0o555)
		defer os.Chmod(filepath.Dir(root), 0o755)
		cutOff(t, root, tr, 1)
		for _, from := range []string{main, root} {
			if c := half(t, from); c.Dir != root || c.Ref == "" || !isDir(c.stage) {
				t.Errorf("from %s: %+v", from, c)
			}
		}
		if err := half(t, main).Remove(); err != nil {
			t.Error(err)
		}
		keep(t, tr)
		if get(t, root, "a.txt") != "theirs\n" || get(t, root, "b.txt") != "theirs\n" {
			t.Error("the change did not arrive")
		}
		clean(t, root)
	})
}

// When git's own folder is on another disk, the files are prepared beside the
// project. What a keep into another project has left there is not ours.
func TestCutOffOnAnotherDisk(t *testing.T) {
	t.Parallel()
	if !ownDisks(t) {
		return
	}
	disk := t.TempDir()
	mount(t, disk)
	root := filepath.Join(disk, "second")
	run(t, project(t), "worktree", "add", "-q", "--detach", root)
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "theirs\n")
	keep(t, tr)
	if get(t, root, "a.txt") != "theirs\n" {
		t.Error("the change did not arrive")
	}
	s, kill := begin(t, root)
	kill()
	theirs := stagePrefix + "1/old/a.txt"
	put(t, disk, theirs, "of another project\n")
	if err := half(t, root).Remove(); err != nil || isDir(filepath.Join(disk, s.stage)) || !exists(disk, theirs) {
		t.Errorf("%v, the folder beside the project holds %v", err, files(t, disk))
	}
}

// A hand-off writes into another copy. When it is cut off, that copy counts as
// work, and what it leaves goes away with it.
func TestCutOffHandOff(t *testing.T) {
	t.Parallel()
	root := project(t, "b.txt", "b\n")
	from, to := create(t, root, "claude"), create(t, root, "codex")
	put(t, from.Path, "new.txt", "new\n")
	put(t, from.Path, "b.txt", "B\n")
	cutOff(t, to.Path, from, 1)
	c := half(t, root)
	if c.Dir != to.Path {
		t.Errorf("%+v", c)
	}
	run(t, to.Path, "restore", "--source="+c.Ref, "--worktree", "--", ".")
	_ = os.Remove(filepath.Join(to.Path, "new.txt"))
	if l := to.Loss(); l.Err == nil || !strings.Contains(l.Err.Error(), "was cut off") {
		t.Errorf("%+v", l)
	}
	if l := from.Loss(); l.Err != nil {
		t.Errorf("the other copy: %+v", l)
	}
	if got := Strays(filepath.Join(to.top(), ".."), "*", []Tree{to}); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if err := to.Remove(to.Loss()); err != nil {
		t.Fatal(err)
	}
	clean(t, root)
	if isDir(filepath.Dir(to.Path)) {
		t.Error("the folder of the session is still there")
	}
}

// Where a file and a folder have changed places, git would delete what is there now,
// with all that is in it, to put back what was there. The command leaves that alone,
// and says how to get the old one.
func TestCutOffKeepSwappedFileAndFolder(t *testing.T) {
	t.Parallel()
	for what, c := range map[string]struct {
		was, name, now string // the file of the project, what is left alone, and a file there
	}{
		"a folder for a file": {"it's notes", "it's notes", "it's notes/one.md"},
		"a file for a folder": {"dir/a.txt", "dir", "dir"},
	} {
		t.Run(what, func(t *testing.T) {
			root := project(t, c.was, "as it was\n", "b.txt", "b\n")
			tr := create(t, root, "claude")
			if err := os.RemoveAll(filepath.Join(tr.Path, c.name)); err != nil {
				t.Fatal(err)
			}
			put(t, tr.Path, c.now, "from the agent\n")
			put(t, tr.Path, "b.txt", "b of the agent\n")
			cutOff(t, root, tr, 4)

			// Written after the crash, where the keep has put something else.
			mine := c.now
			if c.name != c.now {
				mine = c.name + "/mine.txt"
			}
			put(t, root, mine, "written after the crash\n")
			cut := half(t, root)
			said, command, _ := strings.Cut(cut.Error(), "\ngit ")
			if !strings.Contains(said, "leaves what is there now") || !strings.Contains(said, c.name) {
				t.Errorf("it says %q", said)
			}
			restore := func(command string) {
				t.Helper()
				cmd := exec.Command("sh", "-c", "git "+command)
				cmd.Dir = root
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", command, err, out)
				}
			}
			restore(command)
			if got := get(t, root, mine); got != "written after the crash\n" {
				t.Errorf("%s is %q after the command", mine, got)
			}
			if !exists(root, c.now) || get(t, root, "b.txt") != "b\n" {
				t.Errorf("after the command b.txt is %q", get(t, root, "b.txt"))
			}

			// What it says about the old one works.
			if err := os.Rename(filepath.Join(root, c.name), filepath.Join(t.TempDir(), "aside")); err != nil {
				t.Fatal(err)
			}
			before, _, _ := strings.Cut(command, " -- ")
			restore(before + " -- '" + strings.ReplaceAll(c.name, "'", `'\''`) + "'")
			if got := get(t, root, c.was); got != "as it was\n" {
				t.Errorf("%s is %q", c.was, got)
			}
		})
	}
}
