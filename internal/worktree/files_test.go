package worktree

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The ids are those of what is in the folder now, committed or not. They stay the same
// as long as the files do. A copy says which files it has changed.
func TestFiles(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run(t, dir, "init", "-q")
	put(t, dir, ".gitignore", "skip\n")
	put(t, dir, "a b", "1\n")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", "x")
	put(t, dir, "sub/new", "2\n")
	put(t, dir, "skip", "3\n")
	files := func() map[string]string {
		t.Helper()
		f, err := Files(dir)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	one, two := files(), files()
	if len(one) != 3 || one["a b"] == "" || one["sub/new"] == "" || one["a b"] != two["a b"] {
		t.Fatal(one, two)
	}
	first, _ := Now(dir)
	if again, err := Now(dir); err != nil || again != first {
		t.Errorf("%s and %s: %v", first, again, err)
	}
	put(t, dir, "a b", "4\n")
	if files()["a b"] == one["a b"] {
		t.Error("a change doesn't show")
	}

	base, err := Start(dir)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := Create(dir, base, t.TempDir(), session, "a")
	if err != nil {
		t.Fatal(err)
	}
	put(t, tree.Path, "sub/new", "5\n")
	put(t, tree.Path, "more", "6\n")
	got, err := tree.Touched()
	slices.Sort(got)
	if err != nil || !slices.Equal(got, []string{"more", "sub/new"}) {
		t.Error(got, err)
	}
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	if f, err := Files(dir); err == nil {
		t.Error("no project, and files all the same:", f)
	}
}
