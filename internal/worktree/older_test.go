package worktree

import (
	"os"
	"path/filepath"
	"testing"
)

// The project has four versions and changes that are not committed.
func olderProject(t *testing.T) (root string, tr Tree) {
	root = project(t, "calc", "1\n", "keep", "k\n")
	for _, v := range []string{"2\n", "3\n"} {
		put(t, root, "calc", v)
		commitAll(t, root)
	}
	if err := os.Symlink(filepath.Join(root, "keep"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	commitAll(t, root)
	put(t, root, "calc", "mine\n")
	return root, create(t, root, "claude")
}

func TestOlderVersions(t *testing.T) {
	root, tr := olderProject(t)
	was := state(t, root)
	list, err := tr.Older()
	if err != nil || len(list) != 5 || list[0].ID != tr.First {
		t.Fatalf("%v %+v", err, list)
	}
	put(t, tr.Path, "test", "new\n")
	put(t, tr.Path, "keep", "k and the test\n")
	on, err := tr.Version()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"mine\n", "3\n", "3\n", "2\n", "1\n"} {
		dir := t.TempDir()
		if err := tr.Export(list[i].ID, tr.First, on, dir); err != nil {
			t.Fatal(err)
		}
		if get(t, dir, "calc") != want || get(t, dir, "test") != "new\n" || get(t, dir, "keep") != "k and the test\n" || exists(dir, ".git") {
			t.Errorf("version %d: %v", i, files(t, dir))
		}
		if i < 2 {
			if to, err := os.Readlink(filepath.Join(dir, "link")); err != nil || to != filepath.Join(dir, "keep") {
				t.Errorf("the link leads to %q, %v", to, err)
			}
		}
		if tr.Export(list[i].ID, tr.First, on, dir) == nil {
			t.Error("it wrote into a folder with files")
		}
	}
	if state(t, root) != was {
		t.Error("the project has changed")
	}
	if now, _ := tr.Version(); now != on {
		t.Error("the copy has changed")
	}
}

func TestGoBack(t *testing.T) {
	root, tr := olderProject(t)
	was := state(t, root)
	put(t, tr.Path, "test", "new\n")
	on, err := tr.Version()
	if err != nil {
		t.Fatal(err)
	}
	put(t, tr.Path, "calc", "off\n")
	put(t, tr.Path, "extra", "x\n")
	_ = os.Remove(filepath.Join(tr.Path, "keep"))
	_ = os.Remove(filepath.Join(tr.Path, "link"))
	off, err := tr.Version()
	if err != nil {
		t.Fatal(err)
	}
	c, err := tr.Step(on, off)
	if err != nil || len(c.Files) != 4 || len(c.Patch) == 0 {
		t.Fatalf("%v %+v", err, c.Files)
	}
	if tr.GoBack(on, on) == nil {
		t.Error("it did not notice that the files are others")
	}
	if err := tr.GoBack(off, on); err != nil {
		t.Fatal(err)
	}
	if now, _ := tr.Version(); now != on || get(t, tr.Path, "calc") != "mine\n" || exists(tr.Path, "extra") {
		t.Errorf("%v", files(t, tr.Path))
	}
	if to, _ := os.Readlink(filepath.Join(tr.Path, "link")); to != filepath.Join(tr.Path, "keep") {
		t.Errorf("the link leads to %q", to)
	}
	if err := tr.GoBack(on, on); err != nil || state(t, root) != was {
		t.Error(err)
	}
}
