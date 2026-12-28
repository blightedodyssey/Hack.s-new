package worktree

import (
	"os"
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
	if c.Dir != now || !strings.Contains(c.Error(), "Putting changes into "+now+" was cut off") {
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

// While a keep runs, nothing is said about it, and harness does not end in
// the middle of it.
func TestRunningKeep(t *testing.T) {
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "new.txt", "new\n")
	defer func() { step = func(int) {} }()
	steps := 0
	step = func(int) {
		steps++
		if cut, err := CutOffs(root); len(cut) != 0 || err != nil {
			t.Errorf("%+v %v", cut, err)
		}
		if writing.TryLock() {
			t.Error("harness could end now")
		}
	}
	keep(t, tr)
	if steps == 0 {
		t.Error("no step was seen")
	}
	if !writing.TryLock() {
		t.Error("harness can't end after the keep")
	}
	writing.Unlock()
}

// Before the first file changes there is nothing to get back, only a folder
// to clean up.
func TestCutOffBeforeTheFirstFile(t *testing.T) {
	t.Parallel()
	root := project(t)
	put(t, root, ".git/"+stagePrefix+"1/new/a.txt", "x\n")
	c := half(t, root)
	if c.Ref != "" || c.Dir != root {
		t.Errorf("%+v", c)
	}
	if err := c.Remove(); err != nil {
		t.Error(err)
	}
	clean(t, root)
}

// A hand-off writes into another copy. When it is cut off, that copy counts as
// work, and what it leaves goes away with it.
func TestCutOffHandOff(t *testing.T) {
	t.Parallel()
	root := project(t, "b.txt", "b\n")
	from, to := create(t, root, "claude"), create(t, root, "chatgpt")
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
