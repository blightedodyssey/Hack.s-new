package worktree

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func workOf(t *testing.T, tr Tree) Work {
	t.Helper()
	w, err := tr.Work()
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func give(t *testing.T, to, from Tree) {
	t.Helper()
	if err := to.Give(workOf(t, from), all); err != nil {
		t.Fatal(err)
	}
}

// refused makes sure that nothing of a copy gets into the project, because of
// these files.
func refused(t *testing.T, tr Tree, inTheWay string) {
	t.Helper()
	before := files(t, tr.Root)
	k, err := tr.Keep(changes(t, tr), all)
	if c, ok := errors.AsType[*Conflict](err); !ok || list(c.Files) != inTheWay || k.Tree != tr {
		t.Errorf("want %q in the way: %v", inTheWay, err)
	}
	same(t, "the project", before, files(t, tr.Root))
}

// One agent builds on the work of another and takes part of it back. Whoever
// the person keeps first, the last copy still has what would make the folder
// the same.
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
		give(t, b, a)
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
		if left := run(t, root, "for-each-ref", "--format=%(refname)", b.ref(), b.hadRef()); left != "" {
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
	t.Run("the second one first", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		const last = "1\n2\n3\n4\n5\ngood\n7\n8\n9\nmore\n"
		put(t, b.Path, "code.txt", last)
		b = keep(t, b)
		if w, _ := b.Waiting(); len(w) > 0 {
			t.Errorf("waiting: %v", w)
		}
		// What the second one took out was never in the folder. Only the first one
		// still has it, so that is still offered.
		if w, _ := a.Waiting(); list(w) != "M code.txt|A junk.txt" {
			t.Errorf("waiting: %v", w)
		}
		if l := a.Loss(); list(l.Files) != "M code.txt|A junk.txt" {
			t.Errorf("nobody has these versions but the first one, and yet: %v", l.Files)
		}
		keep(t, a)
		if get(t, root, "code.txt") != "1\nMISTAKE\n3\n4\n5\ngood\n7\n8\n9\nmore\n" || !exists(root, "junk.txt") {
			t.Errorf("junk.txt %v, code.txt %q", exists(root, "junk.txt"), get(t, root, "code.txt"))
		}
		// And now it is a change of the second one to take it out.
		if w, _ := b.Waiting(); list(w) != "M code.txt|D junk.txt" {
			t.Errorf("waiting: %v", w)
		}
		keep(t, b)
		if get(t, root, "code.txt") != last || exists(root, "junk.txt") {
			t.Errorf("junk.txt %v, code.txt %q", exists(root, "junk.txt"), get(t, root, "code.txt"))
		}
	})
	t.Run("a version of the person", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		put(t, b.Path, "code.txt", began)
		put(t, b.Path, "new.txt", "new\n")
		keep(t, a)
		put(t, root, "junk.txt", "junk\nmine\n")
		put(t, root, "code.txt", "1\nMISTAKES\n3\n4\n5\n6\n7\n8\n9\n")
		refused(t, b, "code.txt|junk.txt")
		if l := b.Loss(); list(l.Files) != "M code.txt|D junk.txt|A new.txt" {
			t.Errorf("would be lost: %v", l.Files)
		}
		// It fits again when they take out their own part.
		put(t, root, "junk.txt", "junk\n")
		put(t, root, "code.txt", first+"mine\n")
		b = keep(t, b)
		if get(t, root, "code.txt") != began+"mine\n" || exists(root, "junk.txt") || !exists(root, "new.txt") || b.Loss().Any() {
			t.Errorf("%v", files(t, root))
		}
	})
	t.Run("never in the folder", func(t *testing.T) {
		t.Parallel()
		root, _, b := setUp(t)
		put(t, b.Path, "code.txt", began)
		for _, mine := range []string{began + "mine\n", "1\nmine\n3\n4\n5\n6\n7\n8\n9\n"} {
			put(t, root, "code.txt", mine)
			if c := changes(t, b); !c.Empty() || b.Loss().Any() {
				t.Errorf("the second agent has nothing for the folder, and yet: %v, %v", c.Files, b.Loss())
			}
		}
	})
	// git would find the file under its new name and write there. The first
	// agent's copy is gone, so the second one has the only version of its work.
	t.Run("a file the person renamed", func(t *testing.T) {
		t.Parallel()
		root := project(t, "code.txt", began, "x.txt", "x\n")
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "code.txt", began+"more\n")
		give(t, b, a)
		if err := a.Remove(a.Loss()); err != nil {
			t.Fatal(err)
		}
		put(t, b.Path, "x.txt", "y\n")
		if err := os.Rename(filepath.Join(root, "code.txt"), filepath.Join(root, "code2.txt")); err != nil {
			t.Fatal(err)
		}
		refused(t, b, "code.txt")
		if l := b.Loss(); list(l.Files) != "M code.txt|M x.txt" {
			t.Errorf("would be lost: %v", l.Files)
		}
	})
	// Then nothing of the second agent is missing in the folder.
	t.Run("the same by hand", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		const last = "1\n2\n3\n4\n5\ngood\n7\n8\n9\nmore\n"
		put(t, b.Path, "code.txt", last)
		keep(t, a)
		put(t, root, "code.txt", last)
		_ = os.Remove(filepath.Join(root, "junk.txt"))
		c := changes(t, b)
		if w := b.Missing(c.Files); len(w)+len(b.Missing(b.Loss().Files)) > 0 {
			t.Errorf("waiting: %v, would be lost: %v", w, b.Loss())
		}
	})
	t.Run("another version of it", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		put(t, b.Path, "code.txt", "1\nMISTAKE\n3\n4\n5\n6\n7\n8\n9\n")
		put(t, a.Path, "code.txt", strings.Replace(first, "MISTAKE", "fixed", 1))
		give(t, b, a)
		const last = "1\nfixed\n3\n4\n5\n6\n7\n8\n9\n"
		if get(t, b.Path, "code.txt") != last || exists(b.Path, "junk.txt") {
			t.Errorf("only the new part should come: %q", get(t, b.Path, "code.txt"))
		}
		if w, _ := b.Waiting(); list(w) != "M code.txt" {
			t.Errorf("waiting: %v", w)
		}
		keep(t, a)
		if w, _ := b.Waiting(); list(w) != "M code.txt|D junk.txt" {
			t.Errorf("waiting: %v", w)
		}
		keep(t, b)
		if get(t, root, "code.txt") != last || exists(root, "junk.txt") {
			t.Error("what the second agent took back is still there")
		}
	})
	t.Run("another version of what is not there", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		was := run(t, root, "rev-parse", b.hadRef())
		put(t, a.Path, "junk.txt", "better\n")
		if err := b.Give(workOf(t, a), all); err == nil || exists(b.Path, "junk.txt") {
			t.Errorf("%v", err)
		}
		if now := run(t, root, "rev-parse", b.hadRef()); now != was {
			t.Error("it is noted all the same")
		}
	})
	t.Run("more of it before an undo", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		other := create(t, root, "other")
		put(t, other.Path, "other.txt", "other\n")
		keep(t, a)
		b = keep(t, b)
		give(t, b, other)
		b = undo(t, b)
		if w, _ := b.Waiting(); list(w) != "M code.txt|D junk.txt|A other.txt" {
			t.Errorf("waiting: %v", w)
		}
		_ = os.Remove(filepath.Join(b.Path, "other.txt"))
		keep(t, other)
		b = keep(t, b)
		if exists(root, "other.txt") {
			t.Error("other.txt is still there")
		}
		done(t, root, b)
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
		a = keep(t, a)
		if w, _ := b.Waiting(); list(w) != "M code.txt|D junk.txt" {
			t.Errorf("waiting: %v", w)
		}
		b = keep(t, b)
		if get(t, root, "code.txt") != began || exists(root, "junk.txt") {
			t.Error("the first agent's work is still there")
		}
		if l := b.Loss(); l.Any() {
			t.Errorf("would be lost: %v", l)
		}
		a = undo(t, a, b)
		if w, _ := b.Waiting(); len(w) > 0 {
			t.Errorf("nothing is new for the folder, and yet: %v", w)
		}
		keep(t, a)
		if w, _ := b.Waiting(); list(w) != "M code.txt|D junk.txt" {
			t.Errorf("the first agent's work came back, waiting: %v", w)
		}
	})
	// The last version of the work is the one that can still get into the folder.
	t.Run("another version before an undo", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		put(t, b.Path, "code.txt", began)
		a = keep(t, a)
		b = keep(t, b)
		put(t, a.Path, "code.txt", first+"last\n")
		give(t, b, a)
		if get(t, b.Path, "code.txt") != began+"last\n" {
			t.Fatalf("%q", get(t, b.Path, "code.txt"))
		}
		put(t, b.Path, "code.txt", began)
		b = undo(t, b)
		keep(t, a)
		if w, _ := b.Waiting(); get(t, root, "code.txt") != first+"last\n" || list(w) != "M code.txt|D junk.txt" {
			t.Errorf("waiting: %v, the folder has %q", w, get(t, root, "code.txt"))
		}
	})
	t.Run("not noted", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "junk.txt", "junk\n")
		put(t, root, ".git/"+b.hadRef()+".lock", "") // of a git that was killed
		err := b.Give(workOf(t, a), all)
		if _, ok := errors.AsType[Halfway](err); !ok || !exists(b.Path, "junk.txt") {
			t.Errorf("the files are there: %v, and it says %v", exists(b.Path, "junk.txt"), err)
		}
	})
	t.Run("twice", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		other := create(t, root, "other")
		put(t, other.Path, "other.txt", "other\n")
		give(t, b, other)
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
		b = undo(t, keep(t, b))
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
	t.Run("the folder made again", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		_ = os.RemoveAll(b.Path) // with the work of both, which was not committed
		if err := b.Again(); err != nil {
			t.Fatal(err)
		}
		keep(t, a)
		if w, err := b.Waiting(); err != nil || len(w) > 0 || b.Loss().Any() {
			t.Errorf("it counts as taken back: %v, %v, %v", w, b.Loss(), err)
		}
		if get(t, root, "code.txt") != first {
			t.Error("the first agent's work is gone")
		}
	})
	// An undo takes out a keep that was there before the work of the other
	// agent. That work must not lead back to it, or what the agent committed
	// before the keep counts as kept with the next one.
	t.Run("after a keep that is taken back", func(t *testing.T) {
		t.Parallel()
		root := project(t, "code.txt", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, b.Path, "gone.txt", "work\n")
		commitAll(t, b.Path)
		b = keep(t, b)
		put(t, a.Path, "junk.txt", "junk\n")
		give(t, b, a)
		b = undo(t, b)
		run(t, b.Path, "reset", "-q", "--hard", "HEAD~1")
		put(t, b.Path, "other.txt", "x\n")
		b = keep(t, b)
		if l := b.Loss(); l.Commits != 1 || exists(root, "gone.txt") {
			t.Errorf("would be lost: %v", l)
		}
	})
	t.Run("an undo after git has tidied up", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		b = keep(t, b)
		run(t, root, "gc", "-q", "--prune=now")
		b = undo(t, b)
		keep(t, a)
		if w, err := b.Waiting(); err != nil || list(w) != "M code.txt|D junk.txt" {
			t.Errorf("waiting: %v %v", w, err)
		}
	})
	t.Run("does not fit", func(t *testing.T) {
		t.Parallel()
		root, a, b := setUp(t)
		was := run(t, root, "rev-parse", b.hadRef())
		put(t, a.Path, "code.txt", "1\nMISTAKE\n3\n4\n5\nbetter\n7\n8\n9\n")
		if err := b.Give(workOf(t, a), all); err == nil || get(t, b.Path, "code.txt") != second {
			t.Errorf("%v", err)
		}
		if now := run(t, root, "rev-parse", b.hadRef()); now != was {
			t.Error("it is noted all the same")
		}
	})
	t.Run("with a filter", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x.nb", "cell\n", ".gitattributes", "*.nb filter=strip\n")
		run(t, root, "config", "filter.strip.clean", "sed 's/ *$//'")
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x.nb", "cell\nwrong  \n")
		give(t, b, a)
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

// What the person and more than one agent do in the same files.
func TestGiveAmongOthers(t *testing.T) {
	t.Parallel()
	text := func(two, six, ten string) string {
		return "1\n" + two + "\n3\n4\n5\n" + six + "\n7\n8\n9\n" + ten + "\n"
	}
	began := text("2", "6", "10")
	drop := func(t *testing.T, dir string, files ...string) {
		t.Helper()
		for _, f := range files {
			if err := os.RemoveAll(filepath.Join(dir, f)); err != nil {
				t.Fatal(err)
			}
		}
	}
	// check says what is new, and keeps it.
	check := func(t *testing.T, tr Tree, files string) Tree {
		t.Helper()
		c := changes(t, tr)
		if list(tr.Missing(c.Files)) != files {
			t.Errorf("new are %q", tr.Missing(c.Files))
		}
		return keepThis(t, tr, c)
	}

	t.Run("a folder became a file", func(t *testing.T) {
		t.Parallel()
		root := project(t, "dir/x", "x\n")
		a, b := create(t, root, "a"), create(t, root, "b")
		drop(t, a.Path, "dir")
		put(t, a.Path, "dir", "a file\n")
		give(t, b, a)
		put(t, b.Path, "new.txt", "new\n")
		put(t, root, "dir/mine", "mine\n")
		refused(t, b, "dir")
	})
	t.Run("a file where a folder comes", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "notes/a.md", "a\n")
		give(t, b, a)
		put(t, root, "notes", "mine\n")
		refused(t, b, "notes")
	})
	t.Run("another name", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		drop(t, a.Path, "x")
		put(t, a.Path, "y", began)
		give(t, b, a)
		drop(t, b.Path, "y")
		put(t, root, "x", text("mine", "6", "10"))
		put(t, root, "y", "mine\n")
		refused(t, b, "x")
	})
	t.Run("an edit where the agent did nothing", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "new.txt", "new\n")
		give(t, b, a)
		put(t, b.Path, "other.txt", "other\n")
		keep(t, a)
		put(t, root, "new.txt", "newer\n")
		b = check(t, b, "A other.txt")
		check(t, b, "")
		if l := b.Loss(); l.Any() {
			t.Errorf("the first agent's work was kept, and would be lost: %v", l)
		}
		if get(t, root, "new.txt") != "newer\n" || get(t, root, "other.txt") != "other\n" {
			t.Errorf("%q, %q", get(t, root, "new.txt"), get(t, root, "other.txt"))
		}
	})
	t.Run("one place is the person's", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "A", "10"))
		give(t, b, a)
		put(t, b.Path, "x", text("2", "A", "B"))
		keep(t, a)
		put(t, root, "x", text("mine", "A", "10"))
		refused(t, b, "x")
		put(t, root, "x", "mine\n"+text("A", "A", "10"))
		check(t, b, "M x")
		if got := get(t, root, "x"); got != "mine\n"+text("2", "A", "B") {
			t.Errorf("%q", got)
		}
	})
	t.Run("another version, with the line of a third one", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b, c := create(t, root, "a"), create(t, root, "b"), create(t, root, "c")
		put(t, c.Path, "x", text("2", "6", "C"))
		give(t, b, c)
		put(t, a.Path, "x", text("A", "6", "10"))
		give(t, b, a)
		put(t, b.Path, "x", text("2", "6", "10"))
		put(t, a.Path, "x", text("A", "AA", "10"))
		give(t, b, a)
		keep(t, c)
		if w, _ := b.Waiting(); list(w) != "M x" {
			t.Errorf("waiting: %v", w)
		}
		keep(t, b)
		if got := get(t, root, "x"); got != text("2", "AA", "10") {
			t.Errorf("%q", got)
		}
	})
	t.Run("another version, with an edit of the person", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		b := create(t, root, "b")
		put(t, root, "x", text("2", "mine", "10"))
		commitAll(t, root)
		a := create(t, root, "a")
		for _, v := range []string{text("A", "mine", "10"), text("A", "mine", "A")} {
			put(t, a.Path, "x", v)
			give(t, b, a)
			put(t, b.Path, "x", began)
		}
		keep(t, a)
		keep(t, b)
		if got := get(t, root, "x"); got != text("2", "mine", "10") {
			t.Errorf("%q", got)
		}
	})
	t.Run("one place changed and one taken back", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "A", "10"))
		give(t, b, a)
		put(t, b.Path, "x", text("B", "6", "10"))
		b = keep(t, b)
		// The first one still has what the folder does not have, and it would go into
		// the same place.
		if w, err := a.Waiting(); err != nil || list(w) != "M x" {
			t.Errorf("waiting: %v %v", w, err)
		}
		refused(t, a, "x")
		give(t, a, b)
		if w, err := a.Waiting(); err != nil || len(w) > 0 || get(t, a.Path, "x") != text("B", "6", "10") {
			t.Errorf("both have the same now, and yet waiting: %v %v", w, err)
		}
		check(t, b, "")
	})
	t.Run("out and in again", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "6", "10"))
		put(t, a.Path, "junk", "junk\n")
		give(t, b, a)
		put(t, b.Path, "x", text("2", "6", "B"))
		drop(t, b.Path, "junk")
		a = keep(t, a)
		b = keep(t, b)
		a = undo(t, a, b)
		keep(t, a)
		if get(t, root, "x") != text("A", "6", "B") || !exists(root, "junk") {
			t.Fatalf("%q", get(t, root, "x"))
		}
		check(t, b, "D junk|M x")
		if get(t, root, "x") != text("2", "6", "B") || exists(root, "junk") {
			t.Errorf("%q", get(t, root, "x"))
		}
	})
	// The project ignores it, and the first agent has added it all the same.
	t.Run("an ignored file", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b, c, d := create(t, root, "a"), create(t, root, "b"), create(t, root, "c"), create(t, root, "d")
		put(t, a.Path, "build/x", "x\n")
		run(t, a.Path, "add", "-f", "build/x")
		for _, to := range []Tree{b, c, d} {
			give(t, to, a)
		}
		keep(t, a)
		check(t, b, "")
		drop(t, c.Path, "build")
		check(t, c, "D build/x")
		if exists(root, "build/x") {
			t.Error("it is still there")
		}
		// It is out for all who have it, until somebody puts it there again.
		if w, err := d.Waiting(); err != nil || len(w) > 0 {
			t.Errorf("waiting: %v %v", w, err)
		}
		check(t, d, "")
	})
	t.Run("nothing of it in the folder", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "new.txt", "new\n")
		give(t, b, a)
		check(t, b, "A new.txt")
		if l := a.Loss(); l.Any() {
			t.Errorf("the second agent has brought it, and would be lost: %v", l)
		}
	})
	t.Run("its own commit, and the folder made again", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "junk", "junk\n")
		put(t, a.Path, "lost", "lost\n")
		give(t, b, a)
		run(t, b.Path, "add", "junk")
		run(t, b.Path, "commit", "-qm", "with the work of another one")
		drop(t, b.Path, ".")
		if err := b.Again(); err != nil {
			t.Fatal(err)
		}
		drop(t, b.Path, "junk")
		keep(t, a)
		check(t, b, "D junk")
		if exists(root, "junk") || !exists(root, "lost") {
			t.Errorf("junk %v, lost %v", exists(root, "junk"), exists(root, "lost"))
		}
	})
	t.Run("made again and taken back", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "junk", "junk\n")
		give(t, b, a)
		a, b = keep(t, a), keep(t, b)
		put(t, b.Path, "own", "own\n")
		b = keep(t, b)
		drop(t, b.Path, ".")
		if err := b.Again(); err != nil {
			t.Fatal(err)
		}
		// The copy has only what git still had of it, and the person is told.
		if l := last(t, b); list(l.Newer) != "own" {
			t.Errorf("nobody says that %v is nowhere after this", l.Newer)
		}
		check(t, undo(t, b), "")
		if !exists(root, "junk") {
			t.Error("the first agent's work is gone")
		}
	})
	t.Run("an undo that does not fit", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "6", "10"))
		give(t, b, a)
		put(t, b.Path, "x", text("2", "6", "B"))
		b = keep(t, b)
		was := run(t, root, "rev-parse", b.hadRef())
		put(t, root, "x", text("2", "6", "mine"))
		if _, err := last(t, b).Undo(all); err == nil {
			t.Fatal("it fits")
		}
		if now := run(t, root, "rev-parse", b.hadRef()); now != was {
			t.Error("the note is another one")
		}
	})
	t.Run("a commit with it, and no folder any more", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "6", "10"))
		give(t, b, a)
		if err := a.Remove(a.Loss()); err != nil {
			t.Fatal(err)
		}
		put(t, b.Path, "x", text("A", "6", "B"))
		commitAll(t, b.Path)
		put(t, root, "x", text("mine", "6", "10"))
		refused(t, b, "x")
		drop(t, b.Path, ".")
		if err := b.Remove(Loss{}); !isLoss(err) || err.Error() != "1 commit" {
			t.Errorf("the only place with the first agent's work was deleted: %v", err)
		}
	})
	t.Run("gone from the folder while the person is asked", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "new.txt", "new\n")
		give(t, b, a)
		put(t, b.Path, "own.txt", "own\n")
		a = keep(t, a)
		c := changes(t, b)
		if err := a.Remove(Loss{}); err != nil {
			t.Fatal(err)
		}
		drop(t, root, "new.txt") // it was there, and the person does not want it
		b = keepThis(t, b, c)
		if l := b.Loss(); l.Any() || list(c.Files) != "A own.txt" {
			t.Errorf("%v, and would be lost: %v", c.Files, l)
		}
	})
	t.Run("out of the folder while the person is asked", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "new.txt", "new\n")
		give(t, b, a)
		put(t, b.Path, "own.txt", "own\n")
		a = keep(t, a)
		c := changes(t, b)
		undo(t, a, b)
		if k, err := b.Keep(c, all); err == nil || k.Tree != b || exists(root, "own.txt") {
			t.Errorf("new.txt would count as kept: %v", err)
		}
		check(t, b, "A new.txt|A own.txt")
	})
	t.Run("in the folder only since the person is asked", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "6", "10"))
		give(t, b, a)
		put(t, b.Path, "own.txt", "own\n")
		put(t, root, "x", text("mine", "6", "10"))
		c := changes(t, b)
		put(t, root, "x", text("A", "6", "10"))
		b = keepThis(t, b, c)
		if err := b.Remove(Loss{}); err != nil {
			t.Error(err)
		}
	})
	t.Run("there and back", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "6", "10"))
		give(t, b, a)
		put(t, b.Path, "review", "good\n")
		w, err := b.Work()
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Give(w, all); err != nil {
			t.Fatal(err)
		}
		if c := changes(t, a); list(c.Files) != "A review|M x" {
			t.Errorf("its own work counts as that of another one: %v", c.Files)
		}
	})
	t.Run("made again, and then an undo", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, b.Path, "own", "own\n")
		b = keep(t, b)
		put(t, a.Path, "junk", "junk\n")
		give(t, b, a)
		drop(t, b.Path, ".") // and with it the only copy of the first agent's work here
		if err := b.Again(); err != nil {
			t.Fatal(err)
		}
		b = undo(t, b)
		keep(t, a)
		check(t, b, "")
		if !exists(root, "junk") {
			t.Error("the first agent's work is gone")
		}
	})
	t.Run("a keep that wrote nothing, and an undo of the one before", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, b.Path, "own", "own\n")
		b = keep(t, b)
		put(t, a.Path, "junk", "junk\n")
		give(t, b, a)
		keep(t, a)
		put(t, b.Path, "x", text("B", "6", "10"))
		put(t, root, "x", text("B", "6", "mine"))
		b = undo(t, keepThis(t, b, changes(t, b)))
		drop(t, b.Path, "junk")
		check(t, b, "D junk|A own") // x of the second one is in the folder
	})
	t.Run("an undo that brings a commit back", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "junk", "junk\n")
		commitAll(t, a.Path)
		give(t, b, a)
		drop(t, b.Path, "junk")
		a = keep(t, a)
		b = keep(t, b)
		undo(t, b, a)
		if err := a.Remove(Loss{}); err != nil || !exists(root, "junk") {
			t.Errorf("it is in the folder again, and %v would be lost", err)
		}
	})
	// The folder has all of it, so nothing waits, and the next version fits too.
	t.Run("better in the same place", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "6", "10"))
		give(t, b, a)
		put(t, b.Path, "x", text("A, better", "6", "10"))
		commitAll(t, b.Path)
		keep(t, a)
		put(t, root, "x", text("A", "6", "mine"))
		b = check(t, b, "M x")
		if w, _ := b.Waiting(); len(w) > 0 || b.Loss().Any() {
			t.Errorf("waiting: %v, and would be lost: %v", w, b.Loss())
		}
		put(t, b.Path, "x", text("A, best", "6", "10"))
		b = check(t, b, "M x")
		if got := get(t, root, "x"); got != text("A, best", "6", "mine") {
			t.Errorf("%q", got)
		}
	})
	t.Run("kept with a filter", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x.nb", began, ".gitattributes", "*.nb filter=strip\n")
		run(t, root, "config", "filter.strip.clean", "sed 's/ *$//'")
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x.nb", text("A  ", "6", "10"))
		give(t, b, a)
		put(t, b.Path, "x.nb", text("A  ", "6", "B  "))
		keep(t, a)
		b = check(t, b, "M x.nb")
		if l := b.Loss(); l.Any() {
			t.Errorf("the folder has it, and would be lost: %v", l)
		}
	})
	t.Run("the folder made again after a keep with it", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "6", "10"))
		put(t, a.Path, "new.txt", "new\n")
		give(t, b, a)
		put(t, b.Path, "x", text("A", "6", "B"))
		b = keep(t, b)
		if l := last(t, b); len(l.Newer) > 0 {
			t.Errorf("nobody touched the copy, and it does not have %v any more", l.Newer)
		}
		drop(t, b.Path, ".")
		if err := b.Again(); err != nil {
			t.Fatal(err)
		}
		if get(t, b.Path, "x") != began || exists(b.Path, "new.txt") || b.Loss().Any() {
			t.Errorf("%v, and would be lost: %v", files(t, b.Path), b.Loss())
		}
		check(t, b, "")
		if get(t, root, "x") != text("A", "6", "B") || !exists(root, "new.txt") {
			t.Error("it looks as if the agent had taken it out")
		}
	})
	// The commit has work that left the folder with an undo.
	t.Run("a commit that was out again", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "6", "10"))
		give(t, b, a)
		commitAll(t, b.Path)
		a = keep(t, a)
		b = keep(t, b) // which writes nothing
		u, err := last(t, a, b).Undo(all)
		if err != nil || len(u.Trees) != 2 {
			t.Fatal(u.Trees, err)
		}
		a, b = u.Trees[0], u.Trees[1]
		if err := a.Remove(a.Loss()); err != nil {
			t.Fatal(err)
		}
		if w, err := b.Waiting(); err != nil || list(w) != "M x" {
			t.Errorf("waiting: %v %v", w, err)
		}
		drop(t, b.Path, ".")
		if err := b.Remove(Loss{}); !isLoss(err) || err.Error() != "1 commit" {
			t.Errorf("the only place with the first agent's work was deleted: %v", err)
		}
	})
	t.Run("its own work, in the way of an undo for another one", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "junk", "junk\n")
		give(t, b, a)
		drop(t, b.Path, "junk")
		put(t, a.Path, "same", "same\n")
		put(t, b.Path, "same", "same\n")
		b = keep(t, b)
		drop(t, root, "same") // the person does not want it, and keeps it again
		a = keep(t, a)
		// The second one kept it before, so with this it is out for both.
		u, err := last(t, a, b).Undo(all)
		if err != nil || exists(root, "same") {
			t.Fatal(u.Trees, err)
		}
		a = u.Trees[0]
		keep(t, a)
		if !exists(root, "same") {
			t.Error("the work is not in the folder")
		}
		check(t, b, "D junk") // now there is something to take out
	})
	t.Run("an ignored file of the project, out and in again", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		put(t, root, "build/x", "x\n")
		run(t, root, "add", "-f", "build/x")
		run(t, root, "commit", "-qm", "all the same")
		a, b := create(t, root, "a"), create(t, root, "b")
		drop(t, a.Path, "build")
		give(t, b, a)
		commitAll(t, b.Path)
		put(t, b.Path, "build/x", "x\n")
		check(t, b, "")
		if !exists(root, "build/x") {
			t.Error("it is gone")
		}
	})
	t.Run("the same as the person", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "6", "10"))
		give(t, b, a)
		put(t, b.Path, "x", text("both", "6", "10"))
		put(t, root, "x", text("both", "6", "10"))
		b = check(t, b, "")
		if err := b.Remove(Loss{}); err != nil {
			t.Error(err)
		}
	})
	t.Run("three versions of one place", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("A", "6", "10"))
		give(t, b, a)
		put(t, b.Path, "x", text("B", "6", "10"))
		put(t, root, "x", text("mine", "6", "10"))
		refused(t, b, "x")
	})
	// git has another text for the file in the person's folder than for the
	// same one in a copy. That is no version of the person.
	t.Run("with a filter, after a keep", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x.nb", "1\n2\n3\n", ".gitattributes", "*.nb filter=strip\n")
		run(t, root, "config", "filter.strip.clean", "sed 's/ *$//'")
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x.nb", "1\nboth  \n3\n")
		give(t, b, a)
		a, b = keep(t, a), keep(t, b)
		put(t, a.Path, "x.nb", "A\nboth  \n3\n")
		give(t, b, a)
		check(t, b, "M x.nb")
	})
	t.Run("a new copy of the same name", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "junk", "junk\n")
		give(t, b, a)
		note := strings.TrimSpace(run(t, root, "rev-parse", b.hadRef()))
		if err := b.Remove(b.Loss()); err != nil {
			t.Fatal(err)
		}
		run(t, root, "update-ref", b.hadRef(), note) // as if that had been cut off
		b = create(t, root, "b")
		keep(t, a)
		check(t, b, "")
	})
	t.Run("a new file that goes on in the folder", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "n", began)
		give(t, b, a)
		a = keep(t, a)
		put(t, a.Path, "n", text("A", "6", "10"))
		keep(t, a)
		put(t, b.Path, "n", text("2", "6", "B"))
		b = check(t, b, "M n")
		if got := get(t, root, "n"); got != text("A", "6", "B") {
			t.Fatalf("%q", got)
		}
		if w, err := b.Waiting(); err != nil || len(w) > 0 {
			t.Errorf("all of it is in the folder, and waiting: %v %v", w, err)
		}
		put(t, b.Path, "n", text("2", "6", "B, better"))
		put(t, b.Path, "other", "b\n")
		check(t, b, "M n|A other")
	})
	t.Run("another name for a file that both have changed", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, b.Path, "x", text("2", "6", "B"))
		run(t, a.Path, "mv", "x", "y")
		give(t, b, a)
		if get(t, b.Path, "y") != text("2", "6", "B") {
			t.Fatal("git did not follow the name")
		}
		keep(t, a)
		check(t, b, "M y")
		if got := get(t, root, "y"); got != text("2", "6", "B") {
			t.Errorf("%q", got)
		}
	})
	t.Run("taken out after an undo, and then in the folder again", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("MISTAKE", "6", "10"))
		put(t, a.Path, "junk", "junk\n")
		give(t, b, a)
		put(t, b.Path, "own", "own\n")
		a, b = keep(t, a), keep(t, b)
		u, err := last(t, a, b).Undo(all)
		if err != nil || len(u.Trees) != 2 {
			t.Fatal(u, err)
		}
		a, b = u.Trees[0], u.Trees[1]
		put(t, b.Path, "x", began)
		drop(t, b.Path, "junk")
		keep(t, a)
		if err := b.Remove(Loss{}); !isLoss(err) {
			t.Fatalf("what it took out is in the folder, and nobody says so: %v", err)
		}
		check(t, b, "D junk|M x")
		if exists(root, "junk") || get(t, root, "x") != began {
			t.Error("it is still in the folder")
		}
	})
	t.Run("an undo of the first in a file that the person has changed", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "n", began)
		give(t, b, a)
		a = keep(t, a)
		put(t, b.Path, "n", text("2", "6", "B"))
		b = keep(t, b)
		put(t, root, "n", text("2", "mine", "B"))
		put(t, a.Path, "n", text("A", "6", "10"))
		a = keep(t, a)
		if u, err := last(t, a, b).Undo(all); err != nil || len(u.Trees) != 1 {
			t.Fatal(u, err)
		}
		if w, err := b.Waiting(); err != nil || len(w) > 0 {
			t.Errorf("all of it is in the folder, and waiting: %v %v", w, err)
		}
		check(t, b, "")
	})
	t.Run("the folder made again after a part of a commit was taken back", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a := create(t, root, "a")
		put(t, a.Path, "x", text("A", "6", "10"))
		put(t, a.Path, "n", "n\n")
		commitAll(t, a.Path)
		a = keep(t, a)
		run(t, a.Path, "reset", "-q", "HEAD~1")
		run(t, a.Path, "add", "n")
		run(t, a.Path, "commit", "-qm", "only n")
		drop(t, a.Path, ".")
		if err := a.Again(); err != nil {
			t.Fatal(err)
		}
		check(t, a, "") // x is not in the commit, and nobody took it out
	})
	t.Run("a commit that counts again, without the session", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "x", text("both", "6", "10"))
		put(t, b.Path, "x", text("both", "6", "10"))
		commitAll(t, b.Path)
		put(t, b.Path, "own", "own\n")
		a, b = keep(t, a), keep(t, b)
		if _, err := last(t, a, b).Undo(all); err != nil {
			t.Fatal(err)
		}
		put(t, b.Path, "x", began)
		found := Strays(filepath.Dir(b.top()), "*", nil)
		if len(found) != 1 {
			t.Fatal(found)
		}
		if err := found[0].Remove(Loss{}); !isLoss(err) || err.Error() != "1 commit" {
			t.Errorf("the commit was deleted without a question: %v", err)
		}
	})
	t.Run("a later version of the second one, and other work of the first", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "n", began)
		give(t, b, a)
		put(t, b.Path, "n", text("2", "6", "B"))
		keep(t, b)
		put(t, a.Path, "z", "z\n")
		// The first one still has its own version, which is nowhere else. The later
		// one has to go there before anything of it fits.
		refused(t, a, "n")
		give(t, a, b)
		check(t, a, "A z")
	})
	t.Run("handed over while the person is asked", func(t *testing.T) {
		t.Parallel()
		root := project(t, "x", began)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, b.Path, "x", text("b", "6", "10"))
		c := changes(t, b)
		put(t, a.Path, "x", text("2", "6", "a"))
		give(t, b, a)
		b = keepThis(t, b, c)
		a = check(t, a, "M x")
		put(t, a.Path, "x", began)
		check(t, a, "M x")
		if got := get(t, root, "x"); got != text("b", "6", "10") {
			t.Errorf("%q", got)
		}
		check(t, b, "M x") // b still has what a took out
	})
	t.Run("handed back without a part", func(t *testing.T) {
		t.Parallel()
		root := project(t)
		a, b := create(t, root, "a"), create(t, root, "b")
		put(t, a.Path, "junk", "junk\n")
		put(t, a.Path, "good", "good\n")
		give(t, b, a)
		drop(t, b.Path, "junk")
		put(t, b.Path, "review", "junk is not needed\n")
		give(t, a, b)
		if exists(a.Path, "junk") || !exists(a.Path, "good") || !exists(a.Path, "review") {
			t.Errorf("%v", files(t, a.Path))
		}
	})
}
