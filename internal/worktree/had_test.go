package worktree

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const toNine = "1\n2\n3\n4\n5\n6\n7\n8\n9\n"

// line changes the line that has this number.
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
	u, err := l.Undo(all)
	if err != nil {
		t.Fatal(err)
	}
	return u.Trees
}

// b's work is collected for c, then a's keep is taken back, and only then c gets
// it and is kept.
func TestGiveWorkFromBeforeAnUndo(t *testing.T) {
	root := project(t, "x", toNine)
	a := create(t, root, "a")
	line(t, a.Path, "x", "5", "a1")
	a = keep(t, a)
	b, c := create(t, root, "b"), create(t, root, "c") // both begin with a1
	give(t, b, a)
	line(t, b.Path, "x", "1", "b2")
	gift := workOf(t, b) // waits in the prompt, or in the queue of a busy agent
	a = undoOf(t, a, b, c)[0]
	if err := c.Give(gift, all); err != nil {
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

// a's work is kept. b gets a fresh copy, then a's work, and hands its own to c,
// which touches nothing. So c's keep must not take a's work out of the project.
func TestGiveTakesNothingOut(t *testing.T) {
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

// An undo while b's work, which has a's in it, is on its way.
func TestGiveUndoWhileWorkIsCollected(t *testing.T) {
	root := project(t, "x", toNine)
	a := create(t, root, "a")
	line(t, a.Path, "x", "5", "a1")
	a = keep(t, a)
	b := create(t, root, "b")
	give(t, b, a)
	line(t, b.Path, "x", "1", "b2")

	workOf(t, b)
	a = undoOf(t, a, b)[0]
	keep(t, b)
	if err := a.Remove(Loss{}); err == nil {
		t.Errorf("a was deleted without a question. The project has %q", get(t, root, "x"))
	}
}

// c never had a1. So its keep says nothing about that, and a still offers it.
func TestGiveAfterAnUndo(t *testing.T) {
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

// b's file stays in the project, but b has a new copy by now. When c takes it
// out, that is a change to offer.
func TestGiveAFreshCopyAfterThat(t *testing.T) {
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

// The session file is gone, so clean finds the copies by itself, and says the
// same as with the session.
func TestStrayWithWorkOfAnotherAgent(t *testing.T) {
	root := project(t)
	a, b, c := create(t, root, "a"), create(t, root, "b"), create(t, root, "c")
	put(t, a.Path, "n", "a1\n")
	give(t, b, a)
	give(t, c, a)
	_ = os.Remove(filepath.Join(b.Path, "n"))
	put(t, b.Path, "b", "b\n")
	put(t, c.Path, "c", "c\n")
	keep(t, b)
	for _, s := range Strays(filepath.Dir(c.top()), "*", []Tree{a, b}) {
		if l := s.Loss(); list(l.Files) != "A c|A n" || s.Remove(Loss{}) == nil {
			t.Errorf("%s: %q would be lost, and n is in the project: %v", s.Branch, l.Files, exists(root, "n"))
		}
	}
	keep(t, c)
	if !exists(root, "n") {
		t.Error("the project does not have all that c had")
	}
}

// olderKeep notes a keep as Border-line did before it kept track of what a copy
// had.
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

func TestSessionWithoutWhatACopyHad(t *testing.T) {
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

	// An undo for another agent had left this as the starting point.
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

// git writes and reads messages with the encoding that the person has set.
func TestGiveWithAnotherEncoding(t *testing.T) {
	root := project(t)
	run(t, root, "config", "i18n.commitEncoding", "ISO-8859-1")
	run(t, root, "config", "i18n.logOutputEncoding", "UTF-16")
	a, b := create(t, root, "a"), create(t, root, "b")
	put(t, a.Path, "ü", "ä\n")
	give(t, b, a)
	a = keep(t, a)
	_ = os.Remove(filepath.Join(b.Path, "ü"))
	if c := changes(t, b); list(c.Files) != "D ü" {
		t.Errorf("%q", c.Files)
	}
	if u, err := last(t, a, b).Undo(all); err != nil || exists(root, "ü") {
		t.Errorf("%+v %v", u, err)
	}
}

// Linux allows 128 KiB for one argument, and names of files must not get there.
func TestGiveManyFiles(t *testing.T) {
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
	k, err := c.Keep(changes(t, c), all)
	if err != nil || k.After != nil {
		t.Errorf("%v, after it: %.200v. c is in the project: %v", err, k.After, exists(root, "c"))
	}
}

// A line goes to another agent, which takes it out and hands that back. Then the
// first one writes it again. Now it is new for the other one, although both had
// it once.
func TestGiveTheSameLineAgain(t *testing.T) {
	t.Parallel()
	root := project(t, "x", toNine)
	a, b := create(t, root, "a"), create(t, root, "b")
	line(t, a.Path, "x", "5", "same")
	give(t, b, a)
	line(t, b.Path, "x", "same", "5")
	give(t, a, b)
	if get(t, a.Path, "x") != toNine {
		t.Fatalf("what the other one took out is still there: %q", get(t, a.Path, "x"))
	}
	line(t, a.Path, "x", "5", "same")
	give(t, b, a)
	if get(t, b.Path, "x") != get(t, a.Path, "x") {
		t.Errorf("it did not come: %q", get(t, b.Path, "x"))
	}
}

// Two agents work on one line in turn.
func TestGiveToAndFro(t *testing.T) {
	t.Parallel()
	root := project(t, "x", toNine)
	a, b := create(t, root, "a"), create(t, root, "b")
	was := "5"
	for _, now := range []string{"one", "two", "three", "four"} {
		line(t, a.Path, "x", was, now)
		put(t, a.Path, "new", now+"\n")
		give(t, b, a)
		if get(t, b.Path, "x") != get(t, a.Path, "x") || get(t, b.Path, "new") != now+"\n" {
			t.Fatalf("%s did not come", now)
		}
		a, b, was = b, a, now
	}
}

// The other copy began with a part of the work, because that was kept before.
func TestGiveToALaterCopy(t *testing.T) {
	t.Parallel()
	root := project(t, "x", toNine)
	a := create(t, root, "a")
	line(t, a.Path, "x", "5", "one")
	a = keep(t, a)
	line(t, a.Path, "x", "one", "two")
	b := create(t, root, "b")
	give(t, b, a)
	if get(t, b.Path, "x") != get(t, a.Path, "x") {
		t.Errorf("%q", get(t, b.Path, "x"))
	}
}

// An agent that did nothing has nothing to offer, whatever the other one does with
// its work after a hand-over, or without one.
func TestGiveToAnAgentThatDoesNothing(t *testing.T) {
	t.Parallel()
	runs := func(t *testing.T, a Tree, mode os.FileMode) {
		if err := os.Chmod(filepath.Join(a.Path, "new"), mode); err != nil {
			t.Fatal(err)
		}
	}
	for name, work := range map[string]func(t *testing.T, a, b *Tree){
		"an empty new file": func(t *testing.T, a, b *Tree) {
			put(t, a.Path, "new", "")
			*a = keep(t, *a)
		},
		"a new file that can be run later": func(t *testing.T, a, b *Tree) {
			put(t, a.Path, "new", "one\n")
			give(t, *b, *a)
			runs(t, *a, 0o755)
			*a = keep(t, *a)
		},
		"it can no longer be run, and then an undo": func(t *testing.T, a, b *Tree) {
			put(t, a.Path, "new", "one\n")
			runs(t, *a, 0o755)
			*a = keep(t, *a)
			runs(t, *a, 0o644)
			give(t, *b, *a)
			*a = undoOf(t, keep(t, *a), *b)[0]
		},
		"taken out and put back": func(t *testing.T, a, b *Tree) {
			line(t, a.Path, "x", "3", "3\none")
			put(t, a.Path, "new", "one\n")
			give(t, *b, *a)
			line(t, a.Path, "x", "one\n4", "4")
			_ = os.Remove(filepath.Join(a.Path, "new"))
			give(t, *b, *a)
			same(t, "it has not got everything", files(t, a.Path), files(t, b.Path))
			line(t, a.Path, "x", "3", "3\none")
			put(t, a.Path, "new", "one\n")
			*a = keep(t, *a)
		},
		"another name and back": func(t *testing.T, a, b *Tree) {
			put(t, a.Path, "new", "one\n")
			give(t, *b, *a)
			_ = os.Rename(filepath.Join(a.Path, "new"), filepath.Join(a.Path, "other"))
			give(t, *b, *a)
			same(t, "it has not got everything", files(t, a.Path), files(t, b.Path))
			*a = keep(t, *a)
			_ = os.Rename(filepath.Join(a.Path, "other"), filepath.Join(a.Path, "new"))
			*a = keep(t, *a)
		},
		"a line that moves, and back": func(t *testing.T, a, b *Tree) {
			line(t, a.Path, "x", "1", "1\none")
			give(t, *b, *a)
			line(t, a.Path, "x", "one\n2", "2")
			line(t, a.Path, "x", "8", "8\none")
			give(t, *b, *a)
			same(t, "it has not got everything", files(t, a.Path), files(t, b.Path))
			*a = keep(t, *a)
			line(t, a.Path, "x", "one\n9", "9")
			line(t, a.Path, "x", "1", "1\none")
			*a = keep(t, *a)
		},
		"a last line that loses its end, and more after it": func(t *testing.T, a, b *Tree) {
			put(t, a.Path, "x", strings.TrimSuffix(toNine, "\n"))
			give(t, *b, *a)
			*a = keep(t, *a)
			put(t, a.Path, "x", toNine+"ten")
			*a = keep(t, *a)
		},
		"back to an older line": func(t *testing.T, a, b *Tree) {
			line(t, a.Path, "x", "3", "one")
			give(t, *b, *a)
			line(t, a.Path, "x", "one", "two")
			give(t, *b, *a)
			*a = keep(t, *a)
			line(t, a.Path, "x", "two", "one")
			*a = keep(t, *a)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := project(t, "x", toNine)
			a, b := create(t, root, "a"), create(t, root, "b")
			work(t, &a, &b)
			if c := changes(t, b); len(c.Files) > 0 {
				t.Errorf("it offers %q\n%s", c.Files, c.Patch)
			}
			before := files(t, root)
			keep(t, b)
			same(t, "its keep changed the project", before, files(t, root))
		})
	}
}

// What an agent takes out of its own work again also goes from the copy that got
// it, unless that agent has changed it since.
func TestGiveWhatIsTakenOut(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		other func(t *testing.T, root string, a, b, c Tree) // what happens before
		want  string                                        // is still there
	}{
		"at once": {other: func(*testing.T, string, Tree, Tree, Tree) {}},
		"after work of its own": {other: func(t *testing.T, _ string, _, b, _ Tree) {
			put(t, b.Path, "own", "b\n")
			line(t, b.Path, "x", "9", "9\nb")
		}},
		"after work of a third one": {other: func(t *testing.T, _ string, _, b, c Tree) {
			put(t, c.Path, "own", "c\n")
			line(t, c.Path, "x", "9", "9\nc")
			give(t, b, c)
		}},
		"after a keep": {other: func(t *testing.T, _ string, a, _, _ Tree) { keep(t, a) }},
		"it was changed": {other: func(t *testing.T, _ string, _, b, _ Tree) {
			put(t, b.Path, "new", "one\ntwo\n")
			line(t, b.Path, "x", "one", "two")
		}, want: "new two"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := project(t, "x", toNine)
			from, to, third := create(t, root, "a"), create(t, root, "b"), create(t, root, "c")
			put(t, from.Path, "new", "one\n")
			line(t, from.Path, "x", "3", "3\none")
			give(t, to, from)
			c.other(t, root, from, to, third)
			_ = os.Remove(filepath.Join(from.Path, "new"))
			put(t, from.Path, "x", toNine)
			w, err := from.Work()
			if err != nil {
				t.Fatal(err)
			}
			err = to.Give(w, func(Change) error { return nil })
			if _, clash := errors.AsType[*Conflict](err); err != nil && !(clash && c.want != "") {
				t.Fatal(err)
			}
			var got []string
			if files(t, to.Path)["new"] != "" {
				got = append(got, "new")
			}
			x, err := os.ReadFile(filepath.Join(to.Path, "x"))
			if err != nil {
				t.Fatal(err)
			}
			for l := range strings.FieldsSeq(string(x)) {
				if l == "one" || l == "two" {
					got = append(got, l)
				}
			}
			if s := strings.Join(got, " "); s != c.want {
				t.Errorf("the other copy still has %q, not %q", s, c.want)
			}
		})
	}
}

// What makes a file one that can be run is work too. The other agent left it out.
func TestGiveAFileThatCanBeRun(t *testing.T) {
	t.Parallel()
	root := project(t)
	a, b := create(t, root, "a"), create(t, root, "b")
	put(t, b.Path, "new", "one\n")
	if err := os.Chmod(filepath.Join(b.Path, "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	give(t, a, b)
	if err := os.Chmod(filepath.Join(a.Path, "new"), 0o644); err != nil {
		t.Fatal(err)
	}
	keep(t, a)
	if c := changes(t, b); len(c.Files) != 1 || !b.Loss().Any() {
		t.Errorf("it offers only %q", c.Files)
	}
	keep(t, b)
	if fi, err := os.Stat(filepath.Join(root, "new")); err != nil || fi.Mode()&0o111 == 0 {
		t.Errorf("it can't be run in the project: %v, %v", fi, err)
	}
}

// Both agents go on with a new file after it was handed over. Both versions don't
// fit into the project, but the second agent can put them together.
func TestGiveIsTheWayOut(t *testing.T) {
	t.Parallel()
	root := project(t)
	a, b := create(t, root, "a"), create(t, root, "b")
	put(t, a.Path, "n", toNine)
	give(t, b, a)
	line(t, a.Path, "n", "2", "two")
	line(t, b.Path, "n", "8", "eight")
	keep(t, a)
	refused(t, b, "n")
	give(t, b, a)
	b = keep(t, b)
	if got := get(t, root, "n"); got != "1\ntwo\n3\n4\n5\n6\n7\neight\n9\n" {
		t.Errorf("%q", got)
	}
	if l := b.Loss(); l.Any() {
		t.Errorf("%v would be lost", l)
	}
}

// A file without lines that several agents work on.
func TestGiveWithoutLines(t *testing.T) {
	t.Parallel()
	for name, was := range map[string]string{"new": "", "old": "\x00old"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := project(t)
			if was != "" {
				root = project(t, "pic", was)
			}
			a, b, c := create(t, root, "a"), create(t, root, "b"), create(t, root, "c")
			put(t, a.Path, "pic", "\x00one")
			give(t, b, a)
			put(t, b.Path, "pic", "\x00two, by b")
			give(t, c, b)
			keep(t, a)
			for _, tr := range []Tree{b, c} {
				want := "M pic"
				if was == "" && tr == c { // which never had the first one
					want = "A pic"
				}
				if w, err := tr.Waiting(); err != nil || list(w) != want {
					t.Errorf("%s: waiting: %v %v", tr.Branch, w, err)
				}
				if err := tr.Remove(Loss{}); !isLoss(err) {
					t.Errorf("%s: deleted without a question: %v", tr.Branch, err)
				}
			}
			b = keep(t, b)
			if w, err := c.Waiting(); err != nil || len(w) > 0 || get(t, root, "pic") != "\x00two, by b" {
				t.Errorf("waiting: %v %v", w, err)
			}
		})
	}
}

// A file that git ignores comes from one agent, and then something else from
// another one.
func TestGiveAnIgnoredFileAndMore(t *testing.T) {
	t.Parallel()
	root := project(t, "x", toNine)
	a, b, c := create(t, root, "a"), create(t, root, "b"), create(t, root, "c")
	put(t, a.Path, "build/x", "by a\n")
	run(t, a.Path, "add", "-f", "build/x")
	give(t, b, a)
	put(t, b.Path, "build/x", "by a\nand b\n")
	line(t, c.Path, "x", "1", "one")
	give(t, b, c)
	if w, err := b.Waiting(); err != nil || list(w) != "A build/x|M x" {
		t.Errorf("waiting: %v %v", w, err)
	}
	put(t, a.Path, "build/x", "by a\n") // the same again, and nothing is in the way
	give(t, b, a)
	b = keep(t, b)
	if get(t, root, "build/x") != "by a\nand b\n" {
		t.Errorf("%q", get(t, root, "build/x"))
	}
}

// What one agent has taken out of the project, and the person has seen that, does
// not come back with the next work of the others who still have it.
func TestOutForAll(t *testing.T) {
	t.Parallel()
	root := project(t, "x", toNine)
	a, b, c := create(t, root, "a"), create(t, root, "b"), create(t, root, "c")
	line(t, a.Path, "x", "5", "MISTAKE")
	put(t, a.Path, "junk", "junk\n")
	give(t, b, a)
	give(t, c, a)
	a = keep(t, a)
	line(t, b.Path, "x", "MISTAKE", "5")
	if err := os.Remove(filepath.Join(b.Path, "junk")); err != nil {
		t.Fatal(err)
	}
	b = keep(t, b)
	for _, tr := range []Tree{a, c} {
		put(t, tr.Path, "own "+filepath.Base(tr.Path), "own\n")
		if w, err := tr.Waiting(); err != nil || list(w) != "A own "+filepath.Base(tr.Path) {
			t.Errorf("waiting: %v %v", w, err)
		}
		keep(t, tr)
	}
	if get(t, root, "x") != toNine || exists(root, "junk") {
		t.Errorf("it came back: %q", get(t, root, "x"))
	}
	// With that undone it is in the project again, for all.
	undo(t, b, a, c)
	if w, err := c.Waiting(); err != nil || len(w) > 0 || !exists(root, "junk") {
		t.Errorf("waiting: %v %v", w, err)
	}
}

// The undo of another keep in the same file changes nothing for an agent whose
// work stays. When it takes that out itself, that is a change to offer.
func TestTakeOutAfterAnUndoOfAnotherOne(t *testing.T) {
	t.Parallel()
	root := project(t, "x", toNine)
	a, b := create(t, root, "a"), create(t, root, "b")
	line(t, a.Path, "x", "1", "one")
	line(t, b.Path, "x", "5", "five")
	a, b = keep(t, a), keep(t, b)
	undo(t, b, a)
	if w, err := a.Waiting(); err != nil || len(w) > 0 {
		t.Errorf("waiting: %v %v", w, err)
	}
	line(t, a.Path, "x", "one", "1")
	keep(t, a)
	if get(t, root, "x") != toNine {
		t.Errorf("%q", get(t, root, "x"))
	}
}

// Two agents have written a line of the other one by themselves.
func TestGiveWithALineOfBoth(t *testing.T) {
	t.Parallel()
	root := project(t, "x", toNine)
	a, b := create(t, root, "a"), create(t, root, "b")
	line(t, a.Path, "x", "3", "3\nlock\ncount++")
	line(t, b.Path, "x", "3", "3\ncount++\ntell")
	before := get(t, b.Path, "x")
	err := b.Give(workOf(t, a), all)
	now := get(t, b.Path, "x")
	if err != nil && now != before {
		t.Errorf("refused, and yet it is %q", now)
	}
	if err == nil && (!strings.Contains(now, "lock\n") || !strings.Contains(now, "count++\n") || !strings.Contains(now, "tell\n")) {
		t.Errorf("a line is gone: %q", now)
	}
}

// An undo has taken work out of the project that one agent now only has in a
// commit. The next keep in the same file does not bring it back.
func TestOnlyInACommitAfterAnUndo(t *testing.T) {
	t.Parallel()
	root := project(t, "x", toNine)
	a, b, c := create(t, root, "a"), create(t, root, "b"), create(t, root, "c")
	line(t, b.Path, "x", "1", "one")
	commitAll(t, b.Path)
	give(t, a, b)
	a = keep(t, a)
	line(t, b.Path, "x", "9", "nine")
	b = keep(t, b)
	line(t, b.Path, "x", "one", "1")
	a = undo(t, a, b, c)
	line(t, c.Path, "x", "5", "five")
	give(t, b, c)
	keep(t, c)
	if l := b.Loss(); l.Commits != 1 {
		t.Errorf("the only place with that work would be lost: %v", l)
	}
	// Now it is back.
	line(t, b.Path, "x", "1", "one")
	keep(t, b)
	if l := b.Loss(); l.Any() {
		t.Errorf("%v would be lost", l)
	}
}

// Some files of a change don't go along.
func TestWithoutSomeFiles(t *testing.T) {
	t.Parallel()
	root := project(t, "x", toNine, "tool/old", "old\n", "gone", "gone\n")
	a, b := create(t, root, "a"), create(t, root, "b")
	line(t, a.Path, "x", "5", "five")
	put(t, a.Path, "tool/new", "new\n")
	put(t, a.Path, "tool/old", "changed\n")
	if err := os.Remove(filepath.Join(a.Path, "gone")); err != nil {
		t.Fatal(err)
	}
	commitAll(t, a.Path)
	stay := []string{"tool/new", "tool/old", "gone", "no such file"}

	w, err := workOf(t, a).Without(stay)
	if err != nil || list(w.Files) != "M x" || strings.Contains(string(w.Patch), "tool") {
		t.Fatalf("%v %v %s", w.Files, err, w.Patch)
	}
	if err := b.Give(w, all); err != nil {
		t.Fatal(err)
	}
	if get(t, b.Path, "x") != get(t, a.Path, "x") || exists(b.Path, "tool/new") || get(t, b.Path, "tool/old") != "old\n" || !exists(b.Path, "gone") {
		t.Errorf("%v", files(t, b.Path))
	}

	c, err := changes(t, a).Without(stay)
	if err != nil || list(c.Files) != "M x" || strings.Contains(string(c.Patch), "tool") {
		t.Fatalf("%v %v %s", c.Files, err, c.Patch)
	}
	if text, err := changes(t, a).Text("tool/new"); err != nil || string(text) != "new\n" {
		t.Errorf("%q %v", text, err)
	}
	a = keepThis(t, a, c)
	if get(t, root, "x") != get(t, a.Path, "x") || exists(root, "tool/new") || get(t, root, "tool/old") != "old\n" || !exists(root, "gone") {
		t.Errorf("%v", files(t, root))
	}
	if got := list(changes(t, a).Files); got != "D gone|A tool/new|M tool/old" {
		t.Errorf("still new: %q", got)
	}
	if l := a.Loss(); l.Commits != 1 {
		t.Errorf("the commit has them, and yet: %v", l)
	}
	if w, err := b.Waiting(); err != nil || len(w) > 0 {
		t.Errorf("waiting: %v %v", w, err)
	}
	// Now all of it goes, and then the other one has it too.
	give(t, b, a)
	if get(t, b.Path, "tool/old") != "changed\n" || !exists(b.Path, "tool/new") || exists(b.Path, "gone") {
		t.Errorf("%v", files(t, b.Path))
	}
	keep(t, a)
	if l := a.Loss(); l.Any() {
		t.Errorf("%v would be lost", l)
	}
}

// An undo for one copy also counts for one that the window does not know of.
func TestUndoForACopyThatNobodyNames(t *testing.T) {
	t.Parallel()
	root := project(t, "x", toNine)
	a, b := create(t, root, "a"), create(t, root, "b")
	line(t, a.Path, "x", "1", "one")
	give(t, b, a)
	line(t, b.Path, "x", "9", "nine")
	give(t, a, b)
	a = keep(t, a)
	if l := b.Loss(); l.Any() {
		t.Errorf("all of it is in the project, and yet: %v", l)
	}
	l := last(t, a)
	if len(l.Steps) != 1 || l.Steps[0].Was != a {
		t.Errorf("steps: %v", l.Steps)
	}
	if u, err := l.Undo(all); err != nil || len(u.Trees) != 1 {
		t.Fatal(u, err)
	}
	if l := b.Loss(); list(l.Files) != "M x" {
		t.Errorf("it is in no project any more, and yet: %v", l)
	}
}
