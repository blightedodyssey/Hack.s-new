package worktree

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func last(t *testing.T, tr Tree, others ...Tree) Last {
	t.Helper()
	l, err := tr.Last(others...)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// undo does what the window does when the person says yes.
func undo(t *testing.T, tr Tree, others ...Tree) Tree {
	t.Helper()
	l := last(t, tr, others...)
	if l.Empty() {
		t.Fatal("there is nothing to undo")
	}
	u, err := l.Undo(all)
	if err != nil {
		t.Fatal(err)
	}
	return u.Trees[0]
}

// counted returns the starting point that git protects.
func counted(t *testing.T, tr Tree) string {
	t.Helper()
	return strings.TrimSpace(run(t, tr.Root, "rev-parse", tr.ref()))
}

const nine = "1\n2\n3\n4\n5\n6\n7\n8\n9\n"

// work gives a project, a copy, and everything an agent can do in it.
func work(t *testing.T) (root string, tr Tree) {
	root = project(t, "text", nine, "old/file", "old\n", "tool", "x\n", "sub/link", "x\n")
	put(t, root, ".gitignore", "build/\n.env\n")
	commitAll(t, root)
	put(t, root, "text", nine+"not committed\n")
	put(t, root, "notes", "a new file of the person\n")
	tr = create(t, root, "claude")
	put(t, tr.Path, "text", strings.Replace(nine, "1", "one", 1)+"not committed\n")
	put(t, tr.Path, "dir/deep/new", "new\n")
	put(t, tr.Path, ".env", "THEIRS=1\n")
	run(t, tr.Path, "add", "-f", ".env")
	_ = os.RemoveAll(filepath.Join(tr.Path, "old"))
	_ = os.Chmod(filepath.Join(tr.Path, "tool"), 0o755)
	_ = os.Remove(filepath.Join(tr.Path, "sub/link"))
	_ = os.Symlink("../text", filepath.Join(tr.Path, "sub/link"))
	return root, tr
}

func TestUndoTakesTheKeepBack(t *testing.T) {
	root, tr := work(t)
	put(t, root, "text", nine+"not committed\nand more since the start\n")
	run(t, root, "add", "notes")
	before, was, shown := files(t, root), state(t, root), changes(t, tr)
	kept := keepThis(t, tr, shown)
	after := files(t, root)

	l := last(t, kept)
	if want := "D .env|D dir/deep/new|A old/file|T sub/link|M text|M tool"; list(l.Files) != want {
		t.Errorf("it offers %s, want %s", list(l.Files), want)
	}
	if !strings.Contains(string(l.Patch), "\n-one\n+1\n") {
		t.Errorf("%s", l.Patch)
	}
	if at := time.Since(l.At); at < -time.Minute || at > time.Hour {
		t.Errorf("the keep was at %v", l.At)
	}
	u, err := l.Undo(all)
	if err != nil {
		t.Fatal(err)
	}
	now := u.Trees[0]
	if u.Files != 6 || len(u.Trees) != 1 || len(l.Newer) != 0 {
		t.Errorf("%+v, changed in the copy since: %v", u, l.Newer)
	}
	same(t, "the project", before, files(t, root))
	clean(t, root)
	if state(t, root) != was {
		t.Error("the project's git state changed")
	}

	// The copy still has the work, and it counts as new again.
	if now != tr || counted(t, tr) != tr.Base {
		t.Errorf("the copy counts from %v, want %v", now, tr)
	}
	if again := changes(t, now); list(again.Files) != list(shown.Files) || again.To != shown.To {
		t.Errorf("%v is new, want %v", again.Files, shown.Files)
	}
	if err := now.Remove(Loss{}); err == nil {
		t.Error("the copy was deleted with the work in it")
	}
	keep(t, now)
	same(t, "the project after another keep", after, files(t, root))
}

// The person goes on after a keep. Their work stays, or nothing is written.
func TestUndoFitsOrDoesNothing(t *testing.T) {
	for _, c := range []struct {
		name   string
		person func(t *testing.T, root string)
		want   string // where it does not fit, or how many files change
	}{
		{"edited elsewhere", func(t *testing.T, root string) { put(t, root, "text", get(t, root, "text")+"mine\n") }, "6"},
		{"committed everything", func(t *testing.T, root string) { commitAll(t, root) }, "6"},
		{"took a part back", func(t *testing.T, root string) { put(t, root, "text", nine+"not committed\n") }, "5"},
		{"took all of it back", func(t *testing.T, root string) {
			put(t, root, "text", nine+"not committed\n")
			run(t, root, "checkout", "old", "tool", "sub")
			_ = os.RemoveAll(filepath.Join(root, "dir"))
			_ = os.Remove(filepath.Join(root, ".env"))
		}, "0"},
		{"edited the same line", func(t *testing.T, root string) {
			put(t, root, "text", strings.Replace(get(t, root, "text"), "one", "ONE", 1))
		}, "text"},
		{"edited a new file", func(t *testing.T, root string) { put(t, root, "dir/deep/new", "new\nmine\n") }, "dir/deep/new"},
		{"edited an ignored file", func(t *testing.T, root string) { put(t, root, ".env", "THEIRS=1\nMINE=1\n") }, ".env"},
		{"renamed a file", func(t *testing.T, root string) {
			_ = os.Rename(filepath.Join(root, "text"), filepath.Join(root, "renamed"))
		}, "text"},
		{"made a deleted file again", func(t *testing.T, root string) { put(t, root, "old/file", "mine\n") }, "old/file"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, tr := work(t)
			kept := keep(t, tr)
			c.person(t, root)
			before, was := files(t, root), state(t, root)
			u, err := last(t, kept).Undo(all)
			now := u.Trees[0]
			clean(t, root)
			if state(t, root) != was {
				t.Error("the project's git state changed")
			}
			if n, no := strconv.Atoi(c.want); no == nil {
				if err != nil || u.Files != n || now != tr || counted(t, tr) != tr.Base {
					t.Fatalf("%v, %d files changed, the copy counts from %v", err, u.Files, now)
				}
				text := get(t, root, "text")
				if !strings.HasPrefix(text, nine+"not committed\n") || strings.Contains(before["text"], "mine") != strings.Contains(text, "mine") ||
					exists(root, "dir") || exists(root, ".env") || get(t, root, "old/file") != "old\n" || get(t, root, "sub/link") != "x\n" {
					t.Errorf("not all of it was taken back: %v", files(t, root))
				}
				return
			}
			got, ok := errors.AsType[*Conflict](err)
			if !ok || list(got.Files) != c.want {
				t.Errorf("%v, want a conflict in %s", err, c.want)
			}
			same(t, "the project", before, files(t, root))
			// It still counts as kept, and can still be taken back.
			if now != kept || counted(t, tr) != kept.Base || last(t, now).Empty() {
				t.Errorf("the copy counts from %v, want %v", now, kept)
			}
		})
	}
}

// Another agent's work stays. Where it builds on this one, it has to go first.
func TestUndoOneAgentsWork(t *testing.T) {
	root := project(t, "text", nine)
	start := files(t, root)
	a, b := create(t, root, "claude"), create(t, root, "codex")
	put(t, a.Path, "text", strings.Replace(nine, "1", "one", 1))
	put(t, b.Path, "text", strings.Replace(nine, "9", "nine", 1))
	put(t, b.Path, "b", "b\n")
	a, b = keep(t, a), keep(t, b)
	a = undo(t, a)
	if get(t, root, "text") != strings.Replace(nine, "9", "nine", 1) || !exists(root, "b") {
		t.Errorf("%v", files(t, root))
	}
	a = keep(t, a)
	c := create(t, root, "antigravity")
	put(t, c.Path, "text", strings.Replace(get(t, root, "text"), "one", "uno", 1))
	c = keep(t, c)
	if _, err := last(t, a).Undo(all); err == nil {
		t.Error("the work of another agent was overwritten")
	}
	undo(t, c)
	undo(t, a)
	undo(t, b)
	same(t, "the project", start, files(t, root))
}

// Two agents made the same change, and both were kept. When one keep is taken
// back, the change is out of the project, so it must not count as kept for the
// other agent either. What only the other agent did stays kept.
func TestUndoWhatAnotherAgentDidToo(t *testing.T) {
	fix := func(s string) string { return strings.Replace(s, "1\n", "fixed\n", 1) }
	nineth := func(s string) string { return strings.Replace(s, "9\n", "nine\n", 1) }
	for _, c := range []struct {
		name  string
		b     func(t *testing.T, root string, a, b Tree) Tree
		again string // what counts as new for the other agent afterwards
	}{
		{"the same", func(t *testing.T, root string, a, b Tree) Tree {
			put(t, b.Path, "text", fix(nine))
			put(t, b.Path, "new", "new\n")
			return b
		}, "A new|M text"},
		{"the same and more in that file", func(t *testing.T, root string, a, b Tree) Tree {
			put(t, b.Path, "text", nineth(fix(nine)))
			return b
		}, "M text"},
		{"something else in that file", func(t *testing.T, root string, a, b Tree) Tree {
			put(t, b.Path, "text", nineth(nine))
			return b
		}, ""},
		{"only its own", func(t *testing.T, root string, a, b Tree) Tree { return b }, ""},
		{"it began with that work", func(t *testing.T, root string, a, b Tree) Tree {
			if err := b.Remove(b.Loss()); err != nil {
				t.Fatal(err)
			}
			b = create(t, root, "codex")
			put(t, b.Path, "text", nineth(fix(nine)))
			return b
		}, ""},
		{"it began with that work, and got it too", func(t *testing.T, root string, a, b Tree) Tree {
			if err := b.Remove(b.Loss()); err != nil {
				t.Fatal(err)
			}
			b = create(t, root, "codex")
			give(t, b, a)
			return b
		}, ""},
		// The person put one line of it into the project before the copy was
		// made, so the agent only did the rest.
		{"it began with a part of it", func(t *testing.T, root string, a, b Tree) Tree {
			if err := b.Remove(b.Loss()); err != nil {
				t.Fatal(err)
			}
			_ = os.Remove(filepath.Join(root, "new"))
			b = create(t, root, "codex")
			put(t, b.Path, "new", "new\n")
			return b
		}, "A new"},
		{"the new file, with more in it", func(t *testing.T, root string, a, b Tree) Tree {
			_ = os.Remove(filepath.Join(root, "new"))
			put(t, b.Path, "new", "new\n")
			b = keep(t, b)
			put(t, b.Path, "text", fix(nine)+"more\n")
			return b
		}, "A new|M text"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root := project(t, "text", nine)
			a, b := create(t, root, "claude"), create(t, root, "codex")
			put(t, a.Path, "text", fix(nine))
			put(t, a.Path, "new", "new\n")
			a = keep(t, a)
			b = c.b(t, root, a, b)
			put(t, b.Path, "own", "own\n")
			b = keep(t, b)

			l := last(t, a, b)
			u, err := l.Undo(all)
			if err != nil {
				t.Fatal(err)
			}
			if get(t, root, "own") != "own\n" || strings.Contains(get(t, root, "text"), "fixed") || exists(root, "new") {
				t.Errorf("%v", files(t, root))
			}
			now := b
			if len(u.Trees) == 2 {
				now = u.Trees[1]
			}
			if got := list(changes(t, now).Files); got != c.again || len(u.Trees) == 2 && l.Steps[1].New != (c.again != "") || counted(t, now) != now.Base {
				t.Fatalf("%q count as new, want %q", got, c.again)
			}
			if err := now.Remove(Loss{}); (err == nil) != (c.again == "") {
				t.Fatalf("deleting the other copy: %v", err)
			}
			if c.again == "" {
				return
			}
			// Its own last keep can still be taken back, and what counts as
			// new can be kept again.
			if got := last(t, now); !slices.Contains(got.Files, "D own") {
				t.Errorf("the last keep is %v", got.Files)
			}
			keep(t, now)
			for f := range strings.SplitSeq(c.again, "|") {
				if got, want := get(t, root, f[2:]), get(t, b.Path, f[2:]); got != want {
					t.Errorf("%s is %q, want %q", f[2:], got, want)
				}
			}
		})
	}
}

// Two agents make some of the same changes, 1 and 2 in one file and 3 in
// another. In whatever order they are kept and taken back, what counts as kept
// has to be in the project: a copy is deleted without a question when all of
// its work does.
func TestWhatCountsAsKeptIsInTheProject(t *testing.T) {
	text := func(done string) string {
		out := ""
		for _, n := range "12" {
			out += fmt.Sprintf("%c is done: %v\n", n, strings.ContainsRune(done, n)) + strings.Repeat(string(n)+"\n", 5)
		}
		return out
	}
	for _, steps := range []string{
		"a1 b1 a-keep b-keep b3 b-keep a-undo b-undo b-keep",
		"a1 b1 a-keep b-keep b2 b-keep a-undo b-undo b-keep",
		"a3 b3 a-keep b-keep b1 b-keep a-undo b-undo a-keep a-undo",
		"a1 b1 a-keep b-keep b2 b-keep b3 b-keep a-undo b-undo b-undo b-keep a-keep b-undo",
	} {
		t.Run(steps, func(t *testing.T) {
			t.Parallel()
			root := project(t, "text", text(""))
			names := []string{"a", "b"}
			trees, done := []Tree{create(t, root, "a"), create(t, root, "b")}, []string{"", ""}
			for step := range strings.FieldsSeq(steps) {
				i := slices.Index(names, step[:1])
				switch what := step[1:]; what {
				case "-keep":
					trees[i] = keep(t, trees[i])
				case "-undo":
					l := last(t, trees[i], trees[1-i])
					u, err := l.Undo(all)
					if err != nil || l.Empty() {
						t.Fatalf("%s: %+v, %v", step, l, err)
					}
					for n, s := range l.Steps {
						trees[slices.Index(trees, s.Was)] = u.Trees[n]
					}
				default:
					done[i] += what
					put(t, trees[i].Path, "text", text(done[i]))
					if what == "3" {
						put(t, trees[i].Path, "file", "3 is done: true\n")
					}
				}
				here := get(t, root, "text")
				if exists(root, "file") {
					here += get(t, root, "file")
				}
				for n, tr := range trees {
					for _, f := range []string{"text", "file"} {
						kept, _ := try(root, "show", tr.Base+":"+f)
						for l := range strings.Lines(kept) {
							if strings.HasSuffix(l, "true\n") && !strings.Contains(here, l) {
								t.Fatalf("after %s, %q counts as kept for %s and is not in the project", step, l, names[n])
							}
						}
					}
				}
			}
		})
	}
}

// What the undo takes out can be left in nothing but a commit of the other
// agent, because its folder is gone or it went back to an earlier commit. The
// copy must not be deleted without a question then.
func TestUndoLeavesACommitOfAnotherAgent(t *testing.T) {
	for _, c := range []struct {
		name          string
		before, after func(tr Tree) error // the undo
	}{
		{"the folder was gone", func(tr Tree) error { return os.RemoveAll(tr.Path) }, nil},
		{"the folder is gone now", nil, func(tr Tree) error { return os.RemoveAll(tr.Path) }},
		{"it went back", nil, func(tr Tree) error { _, err := try(tr.Path, "reset", "-q", "--hard", "HEAD~1"); return err }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root := project(t)
			a, b := create(t, root, "claude"), create(t, root, "codex")
			put(t, a.Path, "new", "new\n")
			for _, n := range []string{"own", "new"} {
				put(t, b.Path, n, n+"\n")
				commitAll(t, b.Path)
			}
			a, b = keep(t, a), keep(t, b)
			if c.before != nil && c.before(b) != nil {
				t.Fatal("before the undo")
			}
			if l := b.Loss(); l.Any() {
				t.Fatalf("%v would be lost before the undo", l)
			}
			u, err := last(t, a, b).Undo(all)
			if err != nil || len(u.Trees) != 2 {
				t.Fatalf("%+v, %v", u, err)
			}
			b = u.Trees[1]
			if c.after != nil && c.after(b) != nil {
				t.Fatal("after the undo")
			}
			// Both, though the file of one is still in the project.
			if l := b.Loss(); l.Commits != 2 || b.Remove(Loss{}) == nil {
				t.Fatalf("%v would be lost", l)
			}
			if b.Exists() {
				run(t, b.Path, "reset", "-q", "--hard", "ORIG_HEAD")
			} else if err := b.Again(); err != nil {
				t.Fatal(err)
			}
			if got := list(changes(t, b).Files); got != "A new" {
				t.Errorf("%q count as new", got)
			}
			b = keep(t, b)
			if l := b.Loss(); l.Any() {
				t.Errorf("%v would be lost after another keep", l)
			}
			// Nothing comes back of a copy that Border-line has deleted.
			if err := b.Remove(Loss{}); err != nil {
				t.Fatal(err)
			}
			a = keep(t, u.Trees[0])
			put(t, a.Path, "new", "newer\n")
			if l := last(t, keep(t, a), b); l.Empty() || len(l.Steps) != 1 {
				t.Errorf("%+v", l)
			}
		})
	}
}

// The other part of the file is still in the project, but the commit is not.
func TestUndoLeavesAPartOfACommit(t *testing.T) {
	middle := strings.Repeat("same\n", 20)
	root := project(t, "long", "first\n"+middle+"last\n")
	a, b := create(t, root, "claude"), create(t, root, "codex")
	put(t, a.Path, "long", "FIRST\n"+middle+"last\n")
	put(t, b.Path, "long", "FIRST\n"+middle+"LAST\n")
	commitAll(t, b.Path)
	a, b = keep(t, a), keep(t, b)
	u, err := last(t, a, b).Undo(all)
	if err != nil || len(u.Trees) != 2 {
		t.Fatalf("%+v, %v", u, err)
	}
	if got := get(t, root, "long"); got != "first\n"+middle+"LAST\n" {
		t.Fatalf("%q", got)
	}
	b = u.Trees[1]
	if err := os.RemoveAll(b.Path); err != nil {
		t.Fatal(err)
	}
	if l := b.Loss(); l.Commits != 1 || b.Remove(Loss{}) == nil {
		t.Errorf("%v would be lost", l)
	}
}

// A file that got another name after it was committed. What leaves the project
// has the new name, and the commit has the old one.
func TestUndoLeavesACommitWithAnotherName(t *testing.T) {
	root := project(t)
	a, b := create(t, root, "claude"), create(t, root, "codex")
	put(t, a.Path, "final", "work\n")
	put(t, b.Path, "draft", "work\n")
	commitAll(t, b.Path)
	if err := os.Rename(filepath.Join(b.Path, "draft"), filepath.Join(b.Path, "final")); err != nil {
		t.Fatal(err)
	}
	a, b = keep(t, a), keep(t, b)
	u, err := last(t, a, b).Undo(all)
	if err != nil || len(u.Trees) != 2 || exists(root, "final") {
		t.Fatalf("%+v, %v", u, err)
	}
	b = u.Trees[1]
	if err := os.RemoveAll(b.Path); err != nil {
		t.Fatal(err)
	}
	if l := b.Loss(); l.Commits != 1 || b.Remove(Loss{}) == nil {
		t.Errorf("%v would be lost", l)
	}
}

// What was kept before that keep is in the project when that one is out again,
// also if the person has changed something in the same file in between.
func TestUndoLeavesWhatWasKeptBefore(t *testing.T) {
	root := project(t)
	b := create(t, root, "codex")
	put(t, b.Path, "new", "new\n")
	put(t, b.Path, "own", "own\n")
	b = keep(t, b)
	put(t, root, "new", "new\nmine\n")
	a := create(t, root, "claude")
	put(t, a.Path, "new", "NEW\nmine\n")
	a = keep(t, a)
	u, err := last(t, a, b).Undo(all)
	if err != nil || len(u.Trees) != 1 {
		t.Fatalf("%+v, %v", u, err)
	}
	if got := changes(t, b).Files; len(got) > 0 || get(t, root, "new") != "new\nmine\n" {
		t.Errorf("%v count as new, and the project has %q", got, get(t, root, "new"))
	}
}

// The other agent began with the work, and what it made of it was kept.
func TestUndoWhatAnotherAgentWentOnWith(t *testing.T) {
	root := project(t, "text", nine)
	a := create(t, root, "claude")
	put(t, a.Path, "text", strings.Replace(nine, "1", "one", 1))
	a = keep(t, a)
	b := create(t, root, "codex")
	put(t, b.Path, "text", strings.Replace(nine, "1", "one, and better", 1))
	b = keep(t, b)
	_, err := last(t, a, b).Undo(all)
	if c, ok := errors.AsType[*Conflict](err); !ok || list(c.Files) != "text" {
		t.Error(err)
	}
	b = undo(t, b, a)
	undo(t, a, b)
	if get(t, root, "text") != nine {
		t.Errorf("%q", get(t, root, "text"))
	}
}

// When nothing was written, the other copies count from where they did.
func TestUndoThatDoesNotFitChangesNoCopy(t *testing.T) {
	root := project(t, "text", nine)
	a, b := create(t, root, "claude"), create(t, root, "codex")
	edited := strings.Replace(nine, "1", "one", 1)
	put(t, a.Path, "text", edited)
	put(t, b.Path, "text", edited)
	put(t, b.Path, "b", "b\n")
	a, b = keep(t, a), keep(t, b)
	put(t, root, "text", strings.Replace(nine, "1", "uno", 1))
	u, err := last(t, a, b).Undo(all)
	if err == nil || len(u.Trees) != 2 || u.Trees[0] != a || u.Trees[1] != b || counted(t, a) != a.Base || counted(t, b) != b.Base {
		t.Errorf("%+v, %v", u, err)
	}
}

// The agent goes on after the keep, so the version that was kept can be in
// the project alone.
func TestUndoSaysWhatTheCopyNoLongerHas(t *testing.T) {
	root, tr := work(t)
	put(t, root, "text", get(t, root, "text")+"mine\n") // so the project differs from the copy
	kept := keep(t, tr)
	if l := last(t, kept); len(l.Newer) != 0 {
		t.Errorf("%v changed since", l.Newer)
	}
	put(t, tr.Path, "text", "rewritten\n")
	put(t, tr.Path, "another", "x\n")
	_ = os.Remove(filepath.Join(tr.Path, "dir/deep/new"))
	if got := list(last(t, kept).Newer); got != "dir/deep/new|text" {
		t.Errorf("%s changed since", got)
	}
	if err := os.RemoveAll(tr.Path); err != nil {
		t.Fatal(err)
	}
	if l := last(t, kept); len(l.Newer) != len(l.Files) {
		t.Errorf("only %v are gone with the copy", l.Newer)
	}
}

// With merge=union git keeps the lines of both sides. That can't take a line
// out, so where only that would fit, nothing is written.
func TestUndoWithUnion(t *testing.T) {
	for name, person := range map[string]string{
		"a line beside it":   "- mine\n- agent\n- old\n",
		"the line is better": "- agent, and better\n- old\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := project(t, ".gitattributes", "LOG merge=union\n", "LOG", "- old\n", "code", "x\n")
			tr := create(t, root, "claude")
			put(t, tr.Path, "LOG", "- agent\n- old\n")
			put(t, tr.Path, "code", "y\n")
			put(t, root, "LOG", "- before\n- old\n")
			kept := keep(t, tr) // both lines, as union does it
			if get(t, root, "LOG") != "- before\n- agent\n- old\n" {
				t.Fatalf("%q", get(t, root, "LOG"))
			}
			put(t, root, "LOG", person)
			before := files(t, root)
			_, err := last(t, kept).Undo(all)
			if c, ok := errors.AsType[*Conflict](err); !ok || list(c.Files) != "LOG" {
				t.Errorf("%v", err)
			}
			same(t, "the project", before, files(t, root))
		})
	}
}

// It can't take a line out of what counts as kept for another agent either.
func TestUndoWithUnionForAnotherAgent(t *testing.T) {
	root := project(t, ".gitattributes", "LOG merge=union\n", "LOG", "- old\n")
	a, b := create(t, root, "claude"), create(t, root, "codex")
	put(t, a.Path, "LOG", "- agent\n- old\n")
	put(t, b.Path, "LOG", "- agent\n- more\n- old\n")
	a, b = keep(t, a), keep(t, b)
	put(t, root, "LOG", "- agent\n- old\n") // the person did not want the other line
	u, err := last(t, a, b).Undo(all)
	if err != nil || len(u.Trees) != 2 || get(t, root, "LOG") != "- old\n" {
		t.Fatalf("%+v, %v, %q", u, err, get(t, root, "LOG"))
	}
	if got := list(changes(t, u.Trees[1]).Files); got != "M LOG" {
		t.Errorf("%q count as new", got)
	}
}

// Each undo goes one keep further back, down to where the copy began.
func TestUndoStepByStep(t *testing.T) {
	root := project(t, "text", nine)
	tr := create(t, root, "claude")
	trees, folders := []Tree{tr}, []map[string]string{files(t, root)}
	for i := range 3 {
		put(t, tr.Path, "text", strings.Replace(get(t, tr.Path, "text"), strconv.Itoa(3*i+1), "edited", 1))
		put(t, tr.Path, fmt.Sprintf("new%d", i), "new\n")
		run(t, tr.Path, "add", "-A")
		run(t, tr.Path, "commit", "-qm", "the agent commits")
		tr = keep(t, tr)
		trees, folders = append(trees, tr), append(folders, files(t, root))
	}
	// The person did this one too, so the keep writes nothing. It is not what
	// an undo takes back.
	put(t, tr.Path, "too", "too\n")
	put(t, root, "too", "too\n")
	k, err := tr.Keep(changes(t, tr), all)
	if err != nil || k.After != nil || k.Files != 0 {
		t.Errorf("%+v, %v", k, err)
	}
	if n := len(changes(t, k.Tree).Files); n != 0 {
		t.Errorf("%d files still count as new", n)
	}
	_ = os.Remove(filepath.Join(root, "too"))
	tr = k.Tree
	for i := 2; i >= 0; i-- {
		tr = undo(t, tr)
		same(t, "the project", folders[i], files(t, root))
		if tr != trees[i] {
			t.Errorf("the copy counts from %v, want %v", tr, trees[i])
		}
	}
	if !last(t, tr).Empty() {
		t.Error("there is one more to undo")
	}
	if l := tr.Loss(); len(l.Files) != 5 || l.Commits != 3 {
		t.Errorf("%v would be lost", l)
	}
	keep(t, tr)
	if get(t, root, "text") != get(t, tr.Path, "text") || !exists(root, "new2") || !exists(root, "too") {
		t.Errorf("%v", files(t, root))
	}
}

func TestNothingToUndo(t *testing.T) {
	root := project(t)
	// Someone could write such a message themselves.
	id := strings.TrimSpace(run(t, root, "rev-parse", "HEAD"))
	run(t, root, "commit", "-q", "--allow-empty", "-m", "x\n\n"+undoes+id)
	tr := create(t, root, "claude")
	if !last(t, tr).Empty() {
		t.Error("a commit of the person can be undone")
	}
	put(t, tr.Path, "a.txt", "one\n2\nthree\n")
	put(t, root, "a.txt", "one\n2\nthree\n")
	if tr = keep(t, tr); !last(t, tr).Empty() {
		t.Error("work of the person can be undone")
	}
	if u, err := last(t, tr).Undo(all); err != nil || u.Files != 0 || tr.CanUndo() {
		t.Errorf("%v %v", u, err)
	}
	put(t, tr.Path, "a.txt", "one\n2\n3\n")
	if tr = keep(t, tr); last(t, tr).Empty() || !tr.CanUndo() {
		t.Error("the keep can't be undone")
	}
	// Such a session can't tell where the copy began.
	old := tr
	old.First = ""
	if !last(t, old).Empty() {
		t.Error("a session of the first version can undo")
	}
	// The copy itself is not needed.
	if err := os.RemoveAll(tr.Path); err != nil {
		t.Fatal(err)
	}
	undo(t, tr)
	if get(t, root, "a.txt") != "one\n2\nthree\n" {
		t.Error("the keep was not undone")
	}
}

// git deletes what nothing refers to. The files from before a keep have to
// survive that for as long as the copy is there, and not longer.
func TestCleanUpByGitKeepsTheUndo(t *testing.T) {
	root, tr := work(t)
	before := files(t, root)
	kept := keep(t, tr)
	was := last(t, kept).To
	tidy := func() { run(t, root, "gc", "-q", "--prune=now") }
	run(t, root, "config", "gc.reflogExpire", "now")
	run(t, root, "config", "gc.reflogExpireUnreachable", "now")
	tidy()
	undo(t, kept)
	same(t, "the project", before, files(t, root))
	kept = keep(t, tr)
	run(t, tr.Path, "commit", "-qam", "x") // it was kept, so this is no loss
	run(t, tr.Path, "reset", "-q", "--hard", tr.Base)
	if err := kept.Remove(kept.Loss()); err != nil {
		t.Fatal(err)
	}
	tidy()
	if _, err := try(root, "cat-file", "-e", was); err == nil {
		t.Error("the files from before the keep are still stored")
	}
}

// When writing fails, the project is as it was and the keep still counts.
func TestUndoIntoAFolderThatCannotBeWritten(t *testing.T) {
	asOwner(t, func(t *testing.T) {
		root := project(t, "a", "a\n", "locked/b", "b\n")
		tr := create(t, root, "claude")
		put(t, tr.Path, "a", "edited\n")
		put(t, tr.Path, "locked/b", "edited\n")
		kept := keep(t, tr)
		before, locked := files(t, root), filepath.Join(root, "locked")
		_ = os.Chmod(locked, 0o555)
		u, err := last(t, kept).Undo(all)
		now := u.Trees[0]
		_ = os.Chmod(locked, 0o755)
		if err == nil || !strings.HasPrefix(err.Error(), "locked/b could not be replaced") || now != kept || counted(t, tr) != kept.Base {
			t.Errorf("%v, the copy counts from %v", err, now)
		}
		same(t, "the project", before, files(t, root))
		clean(t, root)
		undo(t, kept)
	})
}

// When not even going back works, some of the work is out of the project. So
// all of it counts as new, also for the other copy that has it.
func TestUndoThatCannotGoBack(t *testing.T) {
	root := project(t, "a", "a\n", "z", "z\n")
	var kept, was []Tree
	for _, key := range []string{"claude", "codex"} {
		tr := create(t, root, key)
		put(t, tr.Path, "a", "edited\n")
		put(t, tr.Path, "z", "edited\n")
		was = append(was, tr)
	}
	for _, tr := range was {
		kept = append(kept, keep(t, tr))
	}
	defer func() { step = func(int) {} }()
	step = func(int) { // the first file has just changed back
		old, _ := filepath.Glob(filepath.Join(root, ".git", stagePrefix+"*/old/a"))
		if len(old) != 1 || os.Remove(old[0]) != nil {
			t.Error("the old file can't be taken away")
		}
		put(t, root, "z", "saved just now\n")
	}
	u, err := last(t, kept[0], kept[1]).Undo(all)
	if _, ok := errors.AsType[Halfway](err); !ok || len(u.Trees) != 2 {
		t.Fatalf("%+v, %v", u, err)
	}
	for i, tr := range u.Trees {
		if got := list(changes(t, tr).Files); got != "M a|M z" || counted(t, was[i]) != tr.Base {
			t.Errorf("%s: %q count as new", tr.Path, got)
		}
	}
	if get(t, root, "z") != "saved just now\n" {
		t.Errorf("%v", files(t, root))
	}
}

// Border-line is killed in one of the steps of an undo. The session has the old
// starting point by then, so the work counts as new and stays in the copy, and
// git has the files of the person as they were.
func TestUndoKilledInTheMiddle(t *testing.T) {
	const many = 40
	name := func(i int) string { return fmt.Sprintf("src/%02d.txt", i) }
	if s := os.Getenv("BORDERLINE_TEST_UNDO"); s != "" {
		var tr Tree
		if err := json.Unmarshal([]byte(s), &tr); err != nil {
			t.Fatal(err)
		}
		at, _ := strconv.Atoi(os.Getenv("BORDERLINE_TEST_STEP"))
		step = func(n int) {
			if n == at {
				_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
				select {}
			}
		}
		_, err := last(t, tr).Undo(all)
		t.Fatal(err)
	}
	for _, at := range []int{1, many / 2, many} {
		t.Run(strconv.Itoa(at), func(t *testing.T) {
			t.Parallel()
			root := project(t)
			for i := range many {
				put(t, root, name(i), nine)
			}
			commitAll(t, root)
			tr := create(t, root, "claude")
			for i := range many {
				put(t, tr.Path, name(i), strings.Replace(nine, "1", "one", 1))
			}
			shown := changes(t, tr)
			kept := keepThis(t, tr, shown)
			for i := range many {
				put(t, root, name(i), get(t, root, name(i))+"mine\n")
			}
			before, was := files(t, root), state(t, root)

			b, err := json.Marshal(kept)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestUndoKilledInTheMiddle$")
			cmd.Env = append(os.Environ(), "BORDERLINE_TEST_UNDO="+string(b), "BORDERLINE_TEST_STEP="+strconv.Itoa(at))
			out, err := cmd.CombinedOutput()
			if s, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || s.Signal() != syscall.SIGKILL {
				t.Fatalf("it was not killed: %v\n%s", err, out)
			}

			undone := 0
			for i := range many {
				switch get(t, root, name(i)) {
				case strings.Replace(nine, "1", "one", 1) + "mine\n":
				case nine + "mine\n":
					undone++
				default:
					t.Errorf("%s is %q", name(i), get(t, root, name(i)))
				}
			}
			if undone != at {
				t.Errorf("%d files are undone in step %d", undone, at)
			}
			if state(t, root) != was || counted(t, tr) != tr.Base {
				t.Error("the project's git state changed, or the work counts as kept")
			}
			if now := changes(t, tr); list(now.Files) != list(shown.Files) || tr.Remove(Loss{}) == nil {
				t.Errorf("only %v count as new", now.Files)
			}
			ref := strings.TrimSpace(run(t, root, "for-each-ref", "--format=%(refname)", "refs/borderline/before-keep"))
			run(t, root, "restore", "--source="+ref, "--worktree", "--", ".")
			same(t, "after getting the files back", before, files(t, root))
		})
	}
}

// A formatter goes over many files, and another agent has them with lines of its
// own. A git for each of them would take minutes. So many files need as many as a
// few do.
func TestUndoManyFiles(t *testing.T) {
	few, many := gitCalls(t, 5), gitCalls(t, 300)
	for i, what := range []string{"a keep", "an undo", "a hand-over"} {
		if few[i] == 0 || many[i] > few[i]+10 {
			t.Errorf("%s started git %d times with 5 files, and %d times with 300", what, few[i], many[i])
		}
	}
}

// gitCalls counts how often git starts for a keep, an undo and a hand-over of n
// files.
func gitCalls(t *testing.T, n int) (calls []int) {
	name := func(i int) string { return fmt.Sprintf("src/%04d", i) }
	var all []string
	for i := range n {
		all = append(all, name(i), "1\n2\n3\n4\n5\n6\n")
	}
	root := project(t, all...)
	a, b := create(t, root, "a"), create(t, root, "b")
	for i := range n {
		put(t, a.Path, name(i), fmt.Sprintf("1\na%d\n3\n4\n5\n6\n", i))
	}
	give(t, b, a)
	for i := range n {
		put(t, b.Path, name(i), fmt.Sprintf("1\na%d\n3\n4\n5\nb%d\n", i, i))
	}
	workOf(t, b)

	trace := filepath.Join(t.TempDir(), "trace")
	count := func(do func()) {
		t.Helper()
		_ = os.Remove(trace)
		t.Setenv("GIT_TRACE", trace)
		at := time.Now()
		do()
		took := time.Since(at)
		t.Setenv("GIT_TRACE", "0")
		out, _ := os.ReadFile(trace)
		calls = append(calls, strings.Count(string(out), "trace: built-in: git "))
		t.Logf("%d files: git started %d times in %v", n, calls[len(calls)-1], took.Round(time.Millisecond))
	}
	count(func() { a = keep(t, a) })
	if c := changes(t, b); len(c.Files) != n || strings.Contains(string(c.Patch), "+a") {
		t.Errorf("after the keep %d files of b are new, with\n%.300s", len(c.Files), c.Patch)
	}
	count(func() { a = undoOf(t, a, b)[0] })
	for _, tr := range []Tree{a, b} {
		if c := changes(t, tr); len(c.Files) != n || strings.Count(string(c.Patch), "\n+a") != n {
			t.Errorf("after the undo %d files of %s are new, with\n%.300s", len(c.Files), tr.Branch, c.Patch)
		}
	}
	count(func() { give(t, a, b) })
	return calls
}

// The last look before a keep and an undo gets what really changes, and with a no
// nothing does.
func TestTheLastLook(t *testing.T) {
	root := project(t, "a", "1\n", "b", "1\n")
	tr := create(t, root, "claude")
	put(t, tr.Path, "a", "2\n")
	put(t, tr.Path, "b", "2\n")
	put(t, root, "a", "2\n") // the person did the same
	var got []string
	no := errors.New("no")
	look := func(c Change) error { got = append(got, c.Files...); return no }
	try := func(what string, do func() error) {
		t.Helper()
		before, refs := files(t, root), run(t, root, "for-each-ref", "refs/borderline")
		got = nil
		if err := do(); !errors.Is(err, no) || list(got) != "M b" {
			t.Errorf("%s: %v after a look at %q", what, err, got)
		}
		same(t, what, before, files(t, root))
		if now := run(t, root, "for-each-ref", "refs/borderline"); now != refs {
			t.Errorf("%s: it was noted\n%s\n%s", what, refs, now)
		}
	}
	c := changes(t, tr)
	try("keep", func() error { _, err := tr.Keep(c, look); return err })
	tr = keepThis(t, tr, c)
	try("undo", func() error { _, err := last(t, tr).Undo(look); return err })
}
