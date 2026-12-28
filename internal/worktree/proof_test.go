package worktree

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each of these fails on 43bfa83 and says what is wrong. Copy the file into
// internal/worktree to run it.

const toNine = "1\n2\n3\n4\n5\n6\n7\n8\n9\n"

func line(t *testing.T, dir, name, n, word string) {
	t.Helper()
	put(t, dir, name, strings.Replace("\n"+get(t, dir, name), "\n"+n+"\n", "\n"+word+"\n", 1)[1:])
}

func undoOf(t *testing.T, tr Tree, others ...Tree) []Tree {
	t.Helper()
	l, err := tr.Last(others...)
	if err != nil {
		t.Fatal(err)
	}
	u, err := l.Undo()
	if err != nil {
		t.Fatal(err)
	}
	return u.Trees
}

// b's work is collected for c, then a's keep is undone, then c gets it and is
// kept. a's work is in no project, and its copy goes without a word.
func TestProofGiftFromBeforeAnUndo(t *testing.T) {
	root := project(t, "x", toNine)
	a := create(t, root, "a")
	line(t, a.Path, "x", "5", "a1")
	a = keep(t, a)
	b, c := create(t, root, "b"), create(t, root, "c") // both begin with a1
	give(t, b, a)
	line(t, b.Path, "x", "1", "b2")
	gift := workOf(t, b) // waits in the prompt, or in the queue of a busy agent
	a = undoOf(t, a, b, c)[0]
	if err := c.Give(gift); err != nil {
		t.Fatal(err)
	}
	c = keep(t, c)
	if strings.Contains(get(t, root, "x"), "a1") {
		t.Fatal("a1 is in the project")
	}
	if ch := changes(t, a); ch.Empty() {
		t.Error("a1 is not in the project, and is not offered")
	}
	if err := a.Remove(Loss{}); err == nil {
		t.Error("a was deleted without a question, with a1 in it")
	}
}

// a's work is kept. b gets a fresh copy, then a's work, and hands its own to c. c
// touches nothing. Its keep takes a's work out of the project.
func TestProofAKeepTakesOutWhatNobodyTookOut(t *testing.T) {
	root := project(t, "x", toNine)
	a, c := create(t, root, "a"), create(t, root, "c")
	line(t, a.Path, "x", "5", "a1")
	a = keep(t, a)
	b := create(t, root, "b") // begins with a1
	give(t, b, a)
	put(t, b.Path, "own", "b2\n")
	give(t, c, b)
	ch := changes(t, c)
	if list(ch.Files) != "A own" {
		t.Errorf("c has only got b's file, and offers %q:\n%s", ch.Files, ch.Patch)
	}
	keepThis(t, c, ch)
	if !strings.Contains(get(t, root, "x"), "a1") {
		t.Errorf("after c's keep a1 is not in the project any more")
	}
}

// The same when git still collects b's work while the undo runs. These are the
// steps of Work, with the undo in between.
func TestProofUndoWhileWorkIsCollected(t *testing.T) {
	root := project(t, "x", toNine)
	a := create(t, root, "a")
	line(t, a.Path, "x", "5", "a1")
	a = keep(t, a)
	b := create(t, root, "b")
	give(t, b, a)
	line(t, b.Path, "x", "1", "b2")

	gift := workOf(t, b)
	a = undoOf(t, a, b)[0]
	_ = gift

	b = keep(t, b)
	if err := a.Remove(Loss{}); err == nil {
		t.Errorf("a was deleted without a question. The project has %q", get(t, root, "x"))
	}
}

// c never had a1 and nobody took it out. All the same a1 is not offered any more.
func TestProofUndoneWorkIsNotOfferedAgain(t *testing.T) {
	root := project(t, "x", toNine)
	a, c := create(t, root, "a"), create(t, root, "c")
	line(t, a.Path, "x", "5", "a1")
	a = keep(t, a)
	b := create(t, root, "b") // begins with a1
	give(t, b, a)
	put(t, b.Path, "own", "b2\n")
	give(t, c, b)
	if strings.Contains(get(t, c.Path, "x"), "a1") {
		t.Fatal("c has it")
	}
	a = undoOf(t, a, b, c)[0]
	if ch := changes(t, a); list(ch.Files) != "M x" {
		t.Fatalf("after the undo: %q", ch.Files)
	}
	c = keep(t, c)
	if ch := changes(t, a); list(ch.Files) != "M x" {
		t.Errorf("c's keep brought only \"own\", and now a offers %q. The project has a1: %v. Loss: %v",
			ch.Files, strings.Contains(get(t, root, "x"), "a1"), a.Loss().Files)
	}
}

// b2 stays in the project, but b has a new copy by now. c takes b2 out, and that
// is not offered.
func TestProofTakenOutAfterAnUndoAndAFreshCopy(t *testing.T) {
	root := project(t, "x", toNine)
	a, b, c := create(t, root, "a"), create(t, root, "b"), create(t, root, "c")
	line(t, a.Path, "x", "5", "a1")
	give(t, b, a)
	put(t, b.Path, "own", "b2\n")
	a, b = keep(t, a), keep(t, b)
	give(t, c, b)
	if err := b.Remove(b.Loss()); err != nil {
		t.Fatal(err)
	}
	b = create(t, root, "b")
	if err := os.Remove(filepath.Join(c.Path, "own")); err != nil {
		t.Fatal(err)
	}
	if ch := changes(t, c); list(ch.Files) != "D own" {
		t.Fatalf("before the undo: %q", ch.Files)
	}
	undoOf(t, a, b, c)
	if ch := changes(t, c); !strings.Contains(list(ch.Files), "D own") {
		t.Errorf("own is in the project: %v, c took it out, and offers %q", exists(root, "own"), ch.Files)
	}
}

// The session file is gone, so clean finds the copies by itself. The only copy
// that has n says nothing about it.
func TestProofStrayWithWorkThatWasNeverIn(t *testing.T) {
	root := project(t)
	a, b, c := create(t, root, "a"), create(t, root, "b"), create(t, root, "c")
	put(t, a.Path, "n", "a1\n")
	give(t, b, a)
	give(t, c, a)
	_ = os.Remove(filepath.Join(b.Path, "n"))
	put(t, b.Path, "b", "b\n")
	put(t, c.Path, "c", "c\n")
	b, c = keep(t, b), keep(t, c)
	if l := c.Loss(); list(l.Files) != "A n" {
		t.Fatalf("with the session: %q", l.Files)
	}
	found := Strays(filepath.Dir(c.top()), "*", nil)
	for _, s := range found {
		if s.Path != c.Path {
			continue
		}
		if err := s.Remove(Loss{}); err == nil {
			t.Errorf("c was deleted without a question. n was in it, and in the project: %v", exists(root, "n"))
		}
	}
}

// The folder of a is gone, but git still has what was handed over of it. Again
// would bring it back. Loss says that there is nothing, so the window makes a new
// copy instead.
func TestProofHandedOverAndTheFolderGone(t *testing.T) {
	for _, first := range []string{"again", "loss"} {
		root := project(t)
		a := create(t, root, "a")
		put(t, a.Path, "n", "a1\n")
		workOf(t, a)
		_ = os.RemoveAll(a.Path)
		if first == "again" {
			if err := a.Again(); err != nil || !exists(a.Path, "n") {
				t.Fatalf("Again: %v", err)
			}
			continue
		}
		if l := a.Loss(); !l.Any() {
			t.Error("Again would bring n back, and Loss says that nothing is there")
		}
	}
}

// olderKeep notes a keep as the version before this one did (429d6c7, keep.go).
func olderKeep(t *testing.T, tr Tree, c Change) Tree {
	t.Helper()
	r, err := open(tr.Root)
	if err != nil {
		t.Fatal(err)
	}
	w, err := deliver(tr.Root, c)
	if err != nil {
		t.Fatal(err)
	}
	then, _ := r.commit(w.then, "The files after a keep")
	was, _ := r.commit(w.was, "The files before a keep", then)
	tr.Base, err = r.commit(c.To, "Brought back to the project\n\nThe files before that: "+was, append(append([]string{tr.Base}, c.ends...), was)...)
	if err != nil {
		t.Fatal(err)
	}
	run(t, tr.Root, "update-ref", tr.ref(), tr.Base)
	run(t, tr.Root, "update-ref", "-d", tr.hadRef())
	return tr
}

func TestProofSessionOfTheVersionBefore(t *testing.T) {
	root := project(t)
	a := create(t, root, "a")
	put(t, a.Path, "n", "a1\n")
	commitAll(t, a.Path)
	a = olderKeep(t, a, changes(t, a))
	put(t, a.Path, "later", "a2\n")
	commitAll(t, a.Path)
	if _, err := a.Last(); err != nil {
		t.Errorf("undo: %v", err)
	}
	_ = os.RemoveAll(a.Path)
	if err := a.Again(); err != nil {
		t.Errorf("the folder made again: %v. Is it there: %v", err, a.Exists())
	}

	// An undo for another agent had left this as the starting point (undo.go
	// there, "fixed").
	b := create(t, root, "b")
	put(t, b.Path, "m", "b1\n")
	b = olderKeep(t, b, changes(t, b))
	r, _ := open(root)
	b.Base, _ = r.commit(b.First, "Some of this is out of the project again", b.Base)
	run(t, root, "update-ref", b.ref(), b.Base)
	if _, err := b.Changes(); err != nil {
		t.Errorf("changes: %v", err)
	}
	if _, err := b.Work(); err != nil {
		t.Errorf("work: %v", err)
	}
}

// git writes and reads the notes of a point with the encoding that the person has
// set, and the name of the file in them is another one then.
func TestProofNamesInAnotherEncoding(t *testing.T) {
	root := project(t)
	run(t, root, "config", "i18n.commitEncoding", "ISO-8859-1")
	a, b, c := create(t, root, "a"), create(t, root, "b"), create(t, root, "c")
	put(t, a.Path, "ü", "a1\n")
	give(t, b, a)
	give(t, c, a)
	_ = os.Remove(filepath.Join(b.Path, "ü"))
	put(t, b.Path, "b", "b\n")
	put(t, c.Path, "c", "c\n")
	keep(t, b)
	c = keep(t, c)
	for _, tr := range []Tree{a, c} {
		if err := tr.Remove(Loss{}); err == nil {
			t.Errorf("%s was deleted without a question. ü was in it, and in the project: %v", tr.Branch, exists(root, "ü"))
		}
	}
}

// The names of files that were never in the project go to git as one argument,
// and Linux allows 128 KiB for one.
func TestProofManyFilesThatWereNeverIn(t *testing.T) {
	root := project(t)
	a, b, c := create(t, root, "a"), create(t, root, "b"), create(t, root, "c")
	for i := range 3000 {
		put(t, a.Path, fmt.Sprintf("vendor/github.com/someone/something/file-%04d.go", i), "x\n")
	}
	give(t, b, a)
	give(t, c, a)
	_ = os.RemoveAll(filepath.Join(b.Path, "vendor"))
	put(t, b.Path, "b", "b\n")
	put(t, c.Path, "c", "c\n")
	keep(t, b)
	k, err := c.Keep(changes(t, c))
	if err != nil || k.After != nil {
		t.Errorf("%v, after it: %.200v. c is in the project: %v", err, k.After, exists(root, "c"))
	}
}
