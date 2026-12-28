package worktree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// One agent builds on the work of another and takes part of it back. Whoever
// the person keeps first, the folder ends up as in the last copy.
func TestGiveAndTakeBack(t *testing.T) {
	t.Parallel()
	const (
		began  = "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
		first  = "1\nMISTAKE\n3\n4\n5\ngood\n7\n8\n9\n"
		second = "1\n2\n3\n4\n5\nvery good\n7\n8\n9\nmore\n"
	)
	setUp := func(t *testing.T) (root string, a, b Tree) {
		root = project(t, "code.txt", began)
		a = create(t, root, "a")
		put(t, a.Path, "code.txt", first)
		put(t, a.Path, "junk.txt", "junk\n")
		b = create(t, root, "b")
		b, err := b.Give(changes(t, a))
		if err != nil {
			t.Fatal(err)
		}
		if get(t, b.Path, "code.txt") != first || !exists(b.Path, "junk.txt") {
			t.Fatal("the work is not in the copy")
		}
		put(t, b.Path, "code.txt", second)
		_ = os.Remove(filepath.Join(b.Path, "junk.txt"))
		return root, a, b
	}
	done := func(t *testing.T, root string, b Tree) {
		t.Helper()
		if get(t, root, "code.txt") != second || exists(root, "junk.txt") {
			t.Errorf("junk.txt %v, code.txt %q", exists(root, "junk.txt"), get(t, root, "code.txt"))
		}
		if w, err := b.Waiting(); err != nil || len(w) > 0 {
			t.Errorf("still waiting: %v, %v", w, err)
		}
		if err := b.Remove(Loss{}); err != nil {
			t.Error(err)
		}
		if left := run(t, root, "for-each-ref", "--format=%(refname)", b.ref(), "refs/harness/given"); left != "" {
			t.Errorf("left over: %s", left)
		}
	}

	t.Run("both, in order", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		if w, _ := b.Waiting(); list(w) != "M code.txt" {
			t.Errorf("before, waiting: %v", w)
		}
		keep(t, a)
		if w, _ := b.Waiting(); list(w) != "M code.txt|D junk.txt" {
			t.Errorf("waiting: %v", w)
		}
		if err := b.Remove(Loss{}); err == nil {
			t.Fatal("what was taken back does not count as work")
		}
		c := changes(t, b)
		if list(c.Files) != "M code.txt|D junk.txt" || string(c.Patch) == "" {
			t.Errorf("%v\n%s", c.Files, c.Patch)
		}
		done(t, root, keep(t, b))
	})
	t.Run("only the second", func(t *testing.T) {
		t.Parallel()
		root, _, b := setUp(t)
		if c := changes(t, b); list(c.Files) != "M code.txt" {
			t.Errorf("%v", c.Files)
		}
		done(t, root, keep(t, b))
	})
	t.Run("after an edit of the person", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		keep(t, a)
		put(t, root, "code.txt", "mine\n"+first)
		keep(t, b)
		if get(t, root, "code.txt") != "mine\n"+second || exists(root, "junk.txt") {
			t.Errorf("junk.txt %v, code.txt %q", exists(root, "junk.txt"), get(t, root, "code.txt"))
		}
	})
	t.Run("everything taken back", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		put(t, b.Path, "code.txt", began)
		if w, _ := b.Waiting(); len(w) > 0 || len(changes(t, b).Files) > 0 {
			t.Errorf("nothing is new for the folder, and yet: %v", w)
		}
		keep(t, a)
		if w, _ := b.Waiting(); list(w) != "M code.txt|D junk.txt" {
			t.Errorf("waiting: %v", w)
		}
		b = keep(t, b)
		if get(t, root, "code.txt") != began || exists(root, "junk.txt") {
			t.Error("the first agent's work is still there")
		}
		if err := b.Remove(Loss{}); err != nil {
			t.Error(err)
		}
	})
	t.Run("twice", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		other := create(t, root, "other")
		put(t, other.Path, "other.txt", "other\n")
		b, err := b.Give(changes(t, other))
		if err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(filepath.Join(b.Path, "other.txt"))
		keep(t, a)
		if w, _ := b.Waiting(); list(w) != "M code.txt|D junk.txt" {
			t.Errorf("waiting: %v", w)
		}
		keep(t, other)
		b = keep(t, b)
		if exists(root, "other.txt") {
			t.Error("other.txt is still there")
		}
		done(t, root, b)
	})
	t.Run("both, out again and back in", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		start := files(t, root)
		a = keep(t, a)
		afterA := files(t, root)
		given := b.Given
		b = keep(t, b)
		if b = undo(t, b); b.Given != given || strings.TrimSpace(run(t, root, "rev-parse", b.givenRef())) != given {
			t.Errorf("it is not known any more what the copy got from the other agent: %q, want %q", b.Given, given)
		}
		same(t, "the project without the second work", afterA, files(t, root))
		if w, _ := b.Waiting(); list(w) != "M code.txt|D junk.txt" {
			t.Errorf("waiting: %v", w)
		}
		if err := b.Remove(Loss{}); err == nil {
			t.Fatal("what was taken back does not count as work")
		}
		a = undo(t, a)
		same(t, "the project without both", start, files(t, root))
		if w, _ := b.Waiting(); list(w) != "M code.txt" {
			t.Errorf("without the first work, waiting: %v", w)
		}
		keep(t, a)
		done(t, root, keep(t, b))
	})
	t.Run("only the second, out again", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		start := files(t, root)
		b = undo(t, keep(t, b))
		same(t, "the project", start, files(t, root))
		keep(t, a)
		done(t, root, keep(t, b))
	})
	// A commit of an agent whose work was taken back is in no project, also when
	// the copy got the work of another one in between.
	t.Run("after a keep that is taken back", func(t *testing.T) {
		t.Parallel()
		root := project(t, "code.txt", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "junk.txt", "junk\n")
		put(t, b.Path, "mine.txt", "only here\n")
		run(t, b.Path, "add", ".")
		run(t, b.Path, "commit", "-qm", "Mine")
		b = keep(t, b)
		b, err := b.Give(changes(t, a))
		if err != nil {
			t.Fatal(err)
		}
		b = undo(t, b)
		run(t, b.Path, "reset", "-q", "--hard", "HEAD~1")
		put(t, b.Path, "other.txt", "other\n")
		b = keep(t, b)
		if exists(root, "mine.txt") {
			t.Fatal("the test is wrong: the commit is in the project")
		}
		if l := b.Loss(); l.Commits != 1 || b.Remove(Loss{}) == nil {
			t.Errorf("the commit does not count as work: %v", l)
		}
	})
	t.Run("does not fit", func(t *testing.T) {
		t.Parallel()
		_, a, b := setUp(t)
		put(t, a.Path, "code.txt", "1\nMISTAKES\n3\n4\n5\n6\n7\n8\n9\n")
		now, err := b.Give(changes(t, a))
		if err == nil || now != b || get(t, b.Path, "code.txt") != second {
			t.Errorf("%v", err)
		}
		if at := strings.TrimSpace(run(t, b.Root, "rev-parse", b.givenRef())); at != b.Given {
			t.Errorf("the note is %q now", at)
		}
	})
	t.Run("with a filter", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x.nb", "cell\n", ".gitattributes", "*.nb filter=strip\n")
		run(t, root, "config", "filter.strip.clean", "sed 's/ *$//'")
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x.nb", "cell\nwrong  \n")
		b, err := b.Give(changes(t, a))
		if err != nil {
			t.Fatal(err)
		}
		put(t, b.Path, "x.nb", "cell\n")
		keep(t, a)
		if w, _ := b.Waiting(); list(w) != "M x.nb" {
			t.Errorf("waiting: %v", w)
		}
		keep(t, b)
		if got := get(t, root, "x.nb"); got != "cell\n" {
			t.Errorf("%q", got)
		}
	})
}
