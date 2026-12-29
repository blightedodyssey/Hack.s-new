package worktree

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
)

func TestKeep(t *testing.T) {
	t.Parallel()
	root := project(t)
	put(t, root, "mine.txt", "my own work\n")
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "one\n2\nthree\n")
	put(t, tr.Path, "dir/with space é.txt", "hi\n")
	commitAll(t, tr.Path)
	put(t, tr.Path, "bin", "\x00\x01\x02")
	_ = os.Remove(filepath.Join(tr.Path, ".gitignore"))
	c := changes(t, tr)
	if got := list(c.Files); got != "D .gitignore|M a.txt|A bin|A dir/with space é.txt" {
		t.Fatalf("%s", got)
	}
	for _, want := range []string{"--- a/a.txt\n+++ b/a.txt\n@@ -1,3 +1,3 @@\n one\n-two\n+2\n three\n", "+++ b/dir/with space é.txt"} {
		if !strings.Contains(string(c.Patch), want) {
			t.Errorf("%s", c.Patch)
		}
	}
	was := state(t, root)
	tr = keepThis(t, tr, c)
	if get(t, root, "a.txt") != "one\n2\nthree\n" || get(t, root, "bin") != "\x00\x01\x02" || get(t, root, "dir/with space é.txt") != "hi\n" || exists(root, ".gitignore") {
		t.Error("the project did not get every change")
	}
	if get(t, root, "mine.txt") != "my own work\n" {
		t.Error("the person's own work was touched")
	}
	if now := state(t, root); now != was {
		t.Errorf("the project's git state changed:\n%s\nwas\n%s", now, was)
	}
	clean(t, root)

	if l := tr.Loss(); l.Any() {
		t.Errorf("work that was brought back still counts: %v", l)
	}
	put(t, tr.Path, "later.txt", "later\n")
	if c = changes(t, tr); list(c.Files) != "A later.txt" {
		t.Errorf("after keeping, the changes are %v", c.Files)
	}
	if err := Put(root, c); err != nil {
		t.Error(err)
	}
}

// The agent works on while the person reads the change. Only what was shown
// counts as brought back.
func TestKeptIsExactlyWhatWasShown(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "first.txt", "first\n")
	c := changes(t, tr)
	put(t, tr.Path, "late.txt", "late\n")
	run(t, tr.Path, "add", "late.txt")
	run(t, tr.Path, "commit", "-qm", "late")
	put(t, tr.Path, "first.txt", "first, but better\n")
	tr = keepThis(t, tr, c)
	if get(t, root, "first.txt") != "first\n" || exists(root, "late.txt") {
		t.Error("the project got something that was not shown")
	}
	if l := tr.Loss(); list(l.Files) != "M first.txt|A late.txt" || l.Commits != 1 {
		t.Errorf("%+v", l)
	}
	if err := tr.Remove(Loss{}); !isLoss(err) || !tr.Exists() {
		t.Errorf("work that was never brought back was deleted: %v", err)
	}
	tr = keep(t, tr)
	if get(t, root, "first.txt") != "first, but better\n" || get(t, root, "late.txt") != "late\n" {
		t.Error("the next keep lacks something")
	}
	if err := tr.Remove(Loss{}); err != nil {
		t.Error(err)
	}
}

// A commit whose files did not come back with a keep still counts.
func TestKeptCommits(t *testing.T) {
	t.Parallel()
	add := func(t *testing.T, tr Tree, name, text string) {
		put(t, tr.Path, name, text)
		commitAll(t, tr.Path)
	}
	for _, c := range []struct {
		name string
		do   func(t *testing.T, tr Tree)
		want int
	}{
		{"all of it came back", func(t *testing.T, tr Tree) {
			add(t, tr, "y.txt", "1\n")
			add(t, tr, "y.txt", "2\n")
			run(t, tr.Path, "mv", "a.txt", "b.txt")
			commitAll(t, tr.Path)
			run(t, tr.Path, "mv", "b.txt", "c.txt")
			commitAll(t, tr.Path)
		}, 0},
		{"in one commit instead of two", func(t *testing.T, tr Tree) {
			add(t, tr, "y.txt", "1\n")
			add(t, tr, "y.txt", "2\n")
			run(t, tr.Path, "reset", "-q", "--soft", tr.Base)
			run(t, tr.Path, "commit", "-qm", "both")
		}, 0},
		{"taken back", func(t *testing.T, tr Tree) {
			add(t, tr, "experiment.txt", "hours of work\n")
			run(t, tr.Path, "revert", "--no-edit", "HEAD")
		}, 2},
		{"thrown away", func(t *testing.T, tr Tree) {
			add(t, tr, "y.txt", "1\n")
			add(t, tr, "experiment.txt", "hours of work\n")
			run(t, tr.Path, "reset", "-q", "--hard", "HEAD~1")
		}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			tr := create(t, project(t), "claude")
			c.do(t, tr)
			put(t, tr.Path, "last.txt", "x\n")
			tr = keep(t, tr)
			if l := tr.Loss(); l.Commits != c.want || len(l.Files) != 0 || l.Err != nil {
				t.Errorf("%+v, want %d commits", l, c.want)
			}
			// A later keep does not change that.
			add(t, tr, "later.txt", "x\n")
			if l := keep(t, tr).Loss(); l.Commits < c.want || c.want == 0 && l.Any() {
				t.Errorf("%+v, want %d commits", l, c.want)
			}
		})
	}
}

// Handing over is about all of the work, also what was kept already.
func TestWorkIsEverythingSinceTheStart(t *testing.T) {
	t.Parallel()
	root := project(t)
	put(t, root, "mine.txt", "not committed\n")
	from, to := create(t, root, "claude"), create(t, root, "codex")
	for _, n := range []string{"first", "second", "third"} {
		put(t, from.Path, n+".txt", n+"\n")
		if n != "third" {
			from = keep(t, from)
		}
	}
	c, err := from.Work()
	if err != nil || list(c.Files) != "A first.txt|A second.txt|A third.txt" {
		t.Fatalf("%v %v", c.Files, err)
	}
	if err := Put(to.Path, c.Change); err != nil {
		t.Fatal(err)
	}
	if got := changes(t, to); list(got.Files) != list(c.Files) || !bytes.Equal(got.Patch, c.Patch) {
		t.Errorf("%v", got.Files)
	}
	clean(t, to.Path)
	// A session from before there was a First.
	from.First = ""
	if c, err := from.Work(); err != nil || list(c.Files) != "A third.txt" {
		t.Errorf("%v %v", c.Files, err)
	}
}

// fill makes files of every kind, and edit changes each one in some way.
func fill(t *testing.T, dir string) {
	put(t, dir, "crlf.txt", "a\r\nb\r\nc\r\n")
	put(t, dir, "no newline", "end")
	put(t, dir, "bin.dat", strings.Repeat("\x00\x01\x02\xff", 5000))
	put(t, dir, "latin1.txt", "caf\xe9\n")
	put(t, dir, "blank lines.txt", "a\n\n\nb\n\n\nc\n\n\nd\n\n\ne\n\n\nf\n")
	put(t, dir, "d/f", "a file in a folder that becomes a file\n")
	put(t, dir, "d/e/g", "another\n")
	put(t, dir, "d2/x", "a file that becomes a folder\n")
	put(t, dir, "becomes link", "text\n")
	put(t, dir, "script.sh", "#!/bin/sh\n")
	put(t, dir, "gone/away/x.txt", "gone\n")
	put(t, dir, "sp ace\nnew\tline \"q\".txt", "odd\n")
	put(t, dir, "caf\xe9.bin", "a name that is not UTF-8\n")
	put(t, dir, "-dash", "dash\n")
	put(t, dir, " lead and trail ", "lead\n")
	put(t, dir, ":(glob)*", "a name that looks like a pattern\n")
	put(t, dir, "Case.txt", "case\n")
	put(t, dir, "CASE.txt", "another file\n")
	for name, to := range map[string]string{"link": "a.txt", "dangling": "/nowhere", "becomes file": "a.txt"} {
		_ = os.Symlink(to, filepath.Join(dir, name))
	}
}

func edit(t *testing.T, dir string) {
	in := func(n string) string { return filepath.Join(dir, n) }
	put(t, dir, "a.txt", "one\ntwo\n3\n")
	put(t, dir, "crlf.txt", "a\r\nB\r\nc\r\n")
	put(t, dir, "no newline", "end!")
	put(t, dir, "bin.dat", strings.Repeat("\x00\x01\x03\xff", 5000))
	put(t, dir, "latin1.txt", "caf\xe9\xff\n")
	put(t, dir, "blank lines.txt", "a\n\n\nb\n\n\nC\n\n\nd\n\n\ne\n\n\nF\n")
	put(t, dir, "empty", "")
	put(t, dir, "sp ace\nnew\tline \"q\".txt", "odd 2\n")
	put(t, dir, "caf\xe9.bin", "still not\n")
	put(t, dir, ":(glob)*", "still a name\n")
	put(t, dir, "deep/er/new file; $(touch x)", "deep\n")
	_ = os.RemoveAll(in("d"))
	put(t, dir, "d", "now a file\n")
	_ = os.Remove(in("d2/x"))
	put(t, dir, "d2/x/y/z", "now a folder\n")
	_ = os.Remove(in("becomes link"))
	_ = os.Symlink("a.txt", in("becomes link"))
	_ = os.Remove(in("becomes file"))
	put(t, dir, "becomes file", "a real file\n")
	_ = os.Remove(in("link"))
	_ = os.Symlink("crlf.txt", in("link"))
	_ = os.Chmod(in("script.sh"), 0o755)
	_ = os.RemoveAll(in("gone"))
	_ = os.Remove(in("-dash"))
	_ = os.Rename(in("Case.txt"), in("case.txt"))
}

// Whatever the person has set for git, a copy starts equal to the project, a
// keep makes them equal again, and the change reads the same.
func TestSettingsDoNotMatter(t *testing.T) {
	round := func(t *testing.T, kv ...string) Change {
		root := project(t)
		for i := 0; i < len(kv); i += 2 {
			run(t, root, "config", kv[i], kv[i+1])
		}
		fill(t, root)
		inGit := func() (names []string) {
			list, _ := os.ReadDir(filepath.Join(root, ".git"))
			for _, e := range list {
				if e.Name() != "packed-refs" { // git makes it when a branch is deleted
					names = append(names, e.Name())
				}
			}
			return names
		}
		before := inGit()
		// The project's own folder can have other permissions than the copy's.
		all := func(dir string) map[string]string { m := files(t, dir); delete(m, "."); return m }
		tr := create(t, root, "claude")
		same(t, "the copy", all(root), all(tr.Path))
		edit(t, tr.Path)
		c := changes(t, tr)
		tr = keep(t, tr)
		same(t, "after the keep", all(tr.Path), all(root))
		clean(t, root)
		if err := tr.Remove(Loss{}); err != nil {
			t.Error(err)
		}
		if after := inGit(); list(after) != list(before) {
			t.Errorf("left behind in .git: %v, was %v", after, before)
		}
		return c
	}
	plain := round(t)
	for _, kv := range [][]string{
		{"diff.noprefix", "true"}, {"diff.mnemonicPrefix", "true"}, {"diff.srcPrefix", "x/y/"}, {"diff.dstPrefix", "z/"},
		{"diff.context", "0"}, {"diff.interHunkContext", "9"}, {"diff.algorithm", "histogram"}, {"diff.indentHeuristic", "false"},
		{"diff.renames", "copies"}, {"diff.relative", "true"}, {"diff.orderFile", "/dev/null"}, {"diff.external", "false"},
		{"diff.suppressBlankEmpty", "true"}, {"diff.wsErrorHighlight", "all"}, {"diff.colorMoved", "zebra", "color.ui", "always", "color.diff", "always"},
		{"diff.submodule", "diff"}, {"diff.ignoreSubmodules", "all"}, {"core.quotePath", "true"}, {"core.abbrev", "4"},
		{"core.safecrlf", "true", "core.autocrlf", "false"}, {"core.whitespace", "cr-at-eol"}, {"core.pager", "false"}, {"core.untrackedCache", "true"},
		{"core.splitIndex", "true"}, {"core.ignoreStat", "true"}, {"core.trustctime", "false"}, {"core.checkStat", "minimal"},
		{"feature.manyFiles", "true"}, {"index.sparse", "true"}, {"apply.whitespace", "fix"}, {"status.showUntrackedFiles", "no"},
		{"merge.renames", "true"}, {"merge.conflictStyle", "zdiff3"}, {"merge.renormalize", "true"}, {"submodule.recurse", "true"},
		{"commit.gpgSign", "true", "gpg.program", "false"}, {"log.showSignature", "true"}, {"add.ignoreErrors", "true"},
		{"core.ignoreCase", "true"}, {"core.symlinks", "false"}, {"core.fileMode", "false"}, {"core.precomposeUnicode", "true"}, {"core.sparseCheckout", "true"},
		{"core.fsmonitor", "true"}, {"core.logAllRefUpdates", "false"}, {"core.logAllRefUpdates", "always"},
		{"status.renames", "copies", "status.submoduleSummary", "true"}, {"submodule.active", ".", "submodule.x.ignore", "all"},
	} {
		t.Run(strings.Join(kv, "="), func(t *testing.T) {
			t.Parallel()
			c := round(t, kv...)
			if list(c.Files) != list(plain.Files) || !bytes.Equal(withoutIDs(c.Patch), withoutIDs(plain.Patch)) {
				t.Errorf("the change reads differently:\n%q\n%s\nnot\n%q\n%s", c.Files, c.Patch, plain.Files, plain.Patch)
			}
		})
	}
}

// Windows line endings on disk and plain ones in git, as many projects have.
func TestLineEndings(t *testing.T) {
	t.Parallel()
	root := project(t)
	run(t, root, "config", "core.autocrlf", "true")
	run(t, root, "config", "core.safecrlf", "true")
	put(t, root, "x.txt", "a\r\nb\r\nc\r\n")
	put(t, root, "mixed.txt", "a\r\nb\nc\r\n")
	tr := create(t, root, "claude")
	put(t, tr.Path, "x.txt", "a\r\nB\r\nc\r\n")
	put(t, tr.Path, "mixed.txt", "a\r\nb\nC\r\n")
	keep(t, tr)
	if got := get(t, root, "x.txt"); got != "a\r\nB\r\nc\r\n" {
		t.Errorf("%q", got)
	}
	// git stores no mixed line endings with this setting, so they become even.
	if got := get(t, root, "mixed.txt"); got != "a\r\nb\r\nC\r\n" {
		t.Errorf("%q", got)
	}
}

// withoutIDs leaves out git's ids for the files, which core.abbrev shortens.
func withoutIDs(patch []byte) []byte {
	var out []byte
	for l := range bytes.Lines(patch) {
		if !bytes.HasPrefix(l, []byte("index ")) {
			out = append(out, l...)
		}
	}
	return out
}

// Line endings, filters and encodings are the project's, in both directions.
// But filters are off in the copy, so it has x.up as git stores it.
func TestAttributes(t *testing.T) {
	t.Parallel()
	root := project(t)
	run(t, root, "config", "filter.up.clean", "tr a-z A-Z")
	run(t, root, "config", "filter.up.smudge", "tr A-Z a-z")
	put(t, root, ".gitattributes", "*.up filter=up\n*.crlf text eol=crlf\n*.u16 text working-tree-encoding=UTF-16LE\n*.id ident\n")
	put(t, root, "x.up", "hello\nworld\n")
	put(t, root, "x.crlf", "a\r\nb\r\nc\r\n")
	put(t, root, "x.u16", "a\x00\n\x00b\x00\n\x00")
	commitAll(t, root)
	put(t, root, "x.up", "hello\nworld\nmore\n")
	tr := create(t, root, "claude")
	put(t, tr.Path, "x.up", "HELLO\nTHERE\nMORE\n")
	put(t, tr.Path, "x.crlf", "a\r\nB\r\nc\r\n")
	put(t, tr.Path, "x.u16", "a\x00\n\x00c\x00\n\x00")
	put(t, tr.Path, "new.bat", "x\r\ny\r\n")
	put(t, tr.Path, ".gitattributes", get(t, tr.Path, ".gitattributes")+"*.bat text eol=crlf\n")
	keep(t, tr)
	if got := get(t, root, "x.up"); got != "hello\nthere\nmore\n" {
		t.Errorf("x.up: %q", got)
	}
	for _, n := range []string{"x.crlf", "x.u16", "new.bat", ".gitattributes"} {
		if got, want := get(t, root, n), get(t, tr.Path, n); got != want {
			t.Errorf("%s: %q, want %q", n, got, want)
		}
	}
}

// Files are only read when they changed, so a big project is quick. The clean
// filter sees every file that git reads.
func TestUnchangedFilesAreNotRead(t *testing.T) {
	t.Parallel()
	root := project(t)
	log := filepath.Join(t.TempDir(), "log")
	run(t, root, "config", "filter.log.clean", "echo read >> '"+log+"'; cat")
	put(t, root, ".gitattributes", "*.txt filter=log\n")
	for _, n := range strings.Split("abcdefghijklmnopqrst", "") {
		put(t, root, "many/"+n+".txt", n)
	}
	commitAll(t, root)
	// git reads files again that are as new as the staging area.
	past := time.Now().Add(-time.Hour)
	for n := range files(t, root) {
		_ = os.Chtimes(filepath.Join(root, n), past, past)
	}
	run(t, root, "status")
	put(t, root, "a.txt", "edited\n")
	_ = os.Remove(log)
	if _, err := Start(root); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(get(t, "/", log), "read"); n < 1 || n > 3 {
		t.Errorf("git read %d files, and 1 changed", n)
	}
}

// An edit of the same length in the same second as git add is easy to miss.
func TestEditInTheSameSecond(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	for try := 0; ; try++ {
		added := fmt.Sprintf("%05d", try)
		second := time.Now().Unix()
		put(t, tr.Path, "a.txt", added+"a")
		run(t, tr.Path, "add", "a.txt")
		put(t, tr.Path, "a.txt", added+"b")
		if time.Now().Unix() == second {
			break
		}
	}
	time.Sleep(1100 * time.Millisecond) // the check comes later
	if c := changes(t, tr); !strings.Contains(string(c.Patch), "b\n") {
		t.Errorf("the last edit is missing: %s", c.Patch)
	}
}

// The same length and the same time, and git was told that this is enough.
func TestEditWithTheOldTime(t *testing.T) {
	t.Parallel()
	root := project(t)
	run(t, root, "config", "core.trustctime", "false")
	run(t, root, "config", "core.checkStat", "minimal")
	tr := create(t, root, "claude")
	file := filepath.Join(tr.Path, "a.txt")
	past := time.Now().Add(-time.Hour)
	_ = os.Chtimes(file, past, past)
	run(t, tr.Path, "add", "a.txt")
	time.Sleep(1100 * time.Millisecond) // git looks at whole seconds
	put(t, tr.Path, "a.txt", "ONE\ntwo\nthree\n")
	_ = os.Chtimes(file, past, past)
	if got := list(changes(t, tr).Files); got != "M a.txt" {
		t.Errorf("%q", got)
	}
}

// Border-line can be started from a git hook or a shell with settings for git.
func TestVariablesDoNotMatter(t *testing.T) {
	root := project(t, ".gitattributes", "a.txt filter=x\n")
	mark := filepath.Join(t.TempDir(), "ran")
	run(t, root, "config", "filter.x.clean", "touch '"+mark+"'; cat")
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "one\ntwo\n3\n")
	put(t, tr.Path, "web/.git", "a repository of its own\n")
	put(t, tr.Path, ".gitignore", "build/\nweb/*.md\n")
	want := changes(t, tr)
	other := project(t)
	for _, k := range foreign {
		t.Setenv(k, "1")
	}
	t.Setenv("GIT_DIFF_OPTS", "--unified=0")
	t.Setenv("GIT_CONFIG", os.DevNull)                // where git config looks, and no other command of git
	t.Setenv("GIT_DIR", filepath.Join(other, ".git")) // as in a hook of another project
	if got, err := Root(root); got != root {
		t.Errorf("the project is %s, %v", got, err)
	}
	_ = os.Remove(mark)
	c := changes(t, tr)
	if exists("/", mark) {
		t.Error("a filter ran in the copy")
	}
	if list(c.Files) != list(want.Files) || !bytes.Equal(c.Patch, want.Patch) {
		t.Errorf("%v\n%s", c.Files, c.Patch)
	}
	tr = keep(t, tr)
	if err := tr.Remove(Loss{}); err != nil {
		t.Error(err)
	}
	if get(t, root, "a.txt") != "one\ntwo\n3\n" {
		t.Error("the change did not arrive")
	}
}

// Ctrl+C in the terminal goes to every program in Border-line's group, and git
// must finish what it is doing. A program that git starts could also ask
// something on the terminal, in the middle of the window. In a session of its
// own, git has no terminal.
func TestGitHasItsOwnSession(t *testing.T) {
	t.Parallel()
	root := project(t)
	mark := filepath.Join(t.TempDir(), "session")
	run(t, root, "config", "filter.x.clean", "cut -d' ' -f5,6 /proc/self/stat > "+mark+"; cat")
	put(t, root, ".gitattributes", "*.txt filter=x\n")
	put(t, root, "a.txt", "edited\n")
	if _, err := Start(root); err != nil {
		t.Fatal(err)
	}
	group, session, _ := strings.Cut(strings.TrimSpace(get(t, "/", mark)), " ")
	if group == "" || group != session || group == strconv.Itoa(syscall.Getpgrp()) {
		t.Errorf("git runs in the group %q of the session %q, and Border-line in the group %d", group, session, syscall.Getpgrp())
	}
}

// A git that takes too long is stopped, with all that it has started.
func TestStoppedGit(t *testing.T) {
	t.Parallel()
	root := project(t, ".gitattributes", "*.txt filter=x\n")
	run(t, root, "config", "filter.x.clean", "sleep 3611; cat")
	put(t, root, "a.txt", "edited\n")
	ctx, stop := context.WithCancel(context.Background())
	go func() {
		for !testkit.Running("sleep 3611") {
			time.Sleep(10 * time.Millisecond)
		}
		stop()
	}()
	if _, _, err := git(ctx, root, nil, "", "add", "a.txt"); err == nil || err.Error() != "git did not finish in time" {
		t.Errorf("%v", err)
	}
	testkit.Gone(t, "sleep 3611")
}

// An agent can tell git to look away from a file.
func TestHiddenEdits(t *testing.T) {
	t.Parallel()
	root := project(t, "assumed.txt", "x\n", "skipped.txt", "x\n", "gone.txt", "x\n", "untracked.txt", "x\n", "kept as it is.txt", "x\n")
	tr := create(t, root, "claude")
	run(t, tr.Path, "update-index", "--assume-unchanged", "assumed.txt")
	run(t, tr.Path, "update-index", "--skip-worktree", "skipped.txt", "gone.txt")
	put(t, tr.Path, "noted.txt", "new\n")
	run(t, tr.Path, "add", "-N", "noted.txt")
	// A file that is untracked and ignored is not deleted.
	run(t, tr.Path, "rm", "-q", "--cached", "untracked.txt", "kept as it is.txt")
	put(t, tr.Path, ".gitignore", "build/\nuntracked.txt\nkept*\n")
	put(t, tr.Path, "assumed.txt", "edited\n")
	put(t, tr.Path, "skipped.txt", "edited\n")
	put(t, tr.Path, "untracked.txt", "edited\n")
	_ = os.Remove(filepath.Join(tr.Path, "gone.txt"))
	c := changes(t, tr)
	if got := list(c.Files); got != "M .gitignore|M assumed.txt|D gone.txt|A noted.txt|M skipped.txt|M untracked.txt" || len(c.Ignored) != 0 {
		t.Errorf("%s, ignored %v", got, c.Ignored)
	}
}

// While a merge or a rebase is not finished, the files count as they are.
func TestUnfinishedMerge(t *testing.T) {
	t.Parallel()
	root := project(t)
	run(t, root, "switch", "-qc", "x")
	put(t, root, "a.txt", "x\ntwo\nthree\n")
	commitAll(t, root)
	run(t, root, "switch", "-q", "main")
	put(t, root, "a.txt", "y\ntwo\nthree\n")
	commitAll(t, root)
	_, _ = try(root, "merge", "x")
	tr := create(t, root, "claude")
	if get(t, tr.Path, "a.txt") != get(t, root, "a.txt") {
		t.Error("the copy is not like the project")
	}
	put(t, tr.Path, "a.txt", "both\ntwo\nthree\n")
	was := state(t, root)
	tr = keep(t, tr)
	if get(t, root, "a.txt") != "both\ntwo\nthree\n" || state(t, root) != was {
		t.Error("the keep did more or less than writing the file")
	}
	_, _ = try(tr.Path, "merge", "x")
	put(t, tr.Path, "a.txt", "again\ntwo\nthree\n")
	if got := list(changes(t, tr).Files); got != "M a.txt" {
		t.Errorf("%s", got)
	}
}

// hostile makes a folder a repository whose settings name a program, which
// writes a file. Without a commit when commits is false.
func hostile(t *testing.T, dir string, commits bool) (ran func() bool) {
	t.Helper()
	mark := filepath.Join(t.TempDir(), "ran")
	run(t, dir, "init", "-q")
	put(t, dir, ".gitattributes", "* filter=x diff=x merge=x\n")
	if commits {
		commitAll(t, dir)
	}
	for _, k := range []string{"filter.x.clean", "filter.x.smudge", "filter.x.process", "diff.external", "diff.x.command", "diff.x.textconv", "merge.x.driver", "core.fsmonitor"} {
		run(t, dir, "config", k, "touch "+mark+"; cat")
	}
	put(t, dir, "after.txt", "a file that is not committed\n")
	for _, n := range []string{"a.js", ".gitattributes"} {
		if exists(dir, n) {
			put(t, dir, n, get(t, dir, n)+"# edited\n")
		}
	}
	return func() bool { return exists("/", mark) }
}

// The agent begins a branch that has no commit yet, as for GitHub Pages.
func TestNewBranchWithoutACommit(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	run(t, tr.Path, "switch", "-q", "--orphan", "pages")
	put(t, tr.Path, "index.html", "work\n")
	if got := list(changes(t, tr).Files); got != "D .gitignore|D a.txt|A index.html" {
		t.Errorf("%q", got)
	}
	tr = keep(t, tr)
	if get(t, root, "index.html") != "work\n" || exists(root, "a.txt") {
		t.Error("the change did not arrive")
	}
	if err := tr.Remove(Loss{}); err != nil {
		t.Error(err)
	}
}

// Repositories inside the copy are named, count as work, and don't stop the
// rest from being kept. No program that they name runs.
func TestRepositoriesInTheCopy(t *testing.T) {
	t.Parallel()
	lib := project(t)
	root := project(t, "tracked/a.js", "a\n")
	run(t, root, "submodule", "add", "-q", lib, "lib")
	run(t, root, "submodule", "add", "-q", lib, "lib2")
	commitAll(t, root)
	// The project's own submodules can be as hostile as they like, too.
	ran := []func() bool{hostile(t, filepath.Join(root, "lib2"), true)}

	tr := create(t, root, "claude")
	if l := tr.Loss(); l.Any() {
		t.Errorf("empty submodules count as work: %v", l)
	}
	put(t, tr.Path, "web/app.js", "work\n")
	put(t, tr.Path, "web/deeper/.git/HEAD", "nothing is named inside another one\n")
	put(t, tr.Path, "fresh/x.txt", "no commit yet\n")
	put(t, tr.Path, "linked/a.js", "added to the copy's own staging area\n")
	put(t, tr.Path, "lib/fix.txt", "work in a submodule that is not even there\n")
	_ = os.MkdirAll(filepath.Join(tr.Path, "nothing"), 0o755)
	run(t, filepath.Join(tr.Path, "nothing"), "init", "-q")
	ran = append(ran,
		hostile(t, filepath.Join(tr.Path, "web"), true), hostile(t, filepath.Join(tr.Path, "fresh"), false),
		hostile(t, filepath.Join(tr.Path, "tracked"), true), hostile(t, filepath.Join(tr.Path, "linked"), true))
	run(t, tr.Path, "-c", "core.fsmonitor=false", "add", "linked")
	run(t, tr.Path, "commit", "-qm", "a link to a repository")
	// Both sides moved a submodule to another commit. That is no conflict,
	// because links are not part of a change.
	run(t, root, "-c", "core.fsmonitor=false", "add", "lib2")
	run(t, tr.Path, "update-index", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",lib2")
	put(t, tr.Path, "a.txt", "edited\n")

	c := changes(t, tr)
	if list(c.Files) != "M a.txt" || list(c.Repos) != "fresh|lib|linked|tracked|web" {
		t.Errorf("files %v, repositories %v", c.Files, c.Repos)
	}
	was := state(t, root)
	tr = keep(t, tr)
	if state(t, root) != was {
		t.Error("the project's git state changed")
	}
	if get(t, root, "a.txt") != "edited\n" || exists(root, "web") || exists(root, "linked") {
		t.Error("the project did not get exactly the files")
	}
	if l := tr.Loss(); len(l.Files) != 0 || l.Commits != 0 || list(l.Repos) != list(c.Repos) || l.Err != nil {
		t.Errorf("%+v", l)
	}
	if err := tr.Remove(Loss{}); !isLoss(err) || !tr.Exists() {
		t.Errorf("the repositories were deleted: %v", err)
	}
	if repos, _, err := NotCopied(root); err != nil || list(repos) != "lib|lib2" {
		t.Errorf("%v %v", repos, err)
	}
	for i, r := range ran {
		if r() {
			t.Errorf("a program that repository %d names was started", i)
		}
	}
}

// What an agent does to a submodule itself does not get into the project. So it is named
// for as long as the project has it otherwise.
func TestSubmodulesThatChange(t *testing.T) {
	t.Parallel()
	lib := project(t)
	root := project(t)
	for _, name := range []string{"gone", "moved", "deleted", "other", "same"} {
		run(t, root, "submodule", "add", "-q", lib, name)
	}
	commitAll(t, root)
	tr := create(t, root, "claude")
	if c := changes(t, tr); len(c.Links) > 0 {
		t.Fatalf("a new copy: %v", c.Links)
	}
	run(t, tr.Path, "rm", "-q", "gone")
	run(t, tr.Path, "mv", "moved", "to")
	if err := os.Remove(filepath.Join(tr.Path, "deleted")); err != nil {
		t.Fatal(err)
	}
	run(t, tr.Path, "update-index", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",other")
	c := changes(t, tr)
	if list(c.Links) != "A to|D deleted|D gone|D moved|M other" || list(c.Files) != "M .gitmodules" || len(c.Repos) > 0 {
		t.Errorf("%v, files %v, repositories %v", c.Links, c.Files, c.Repos)
	}
	run(t, tr.Path, "commit", "-qam", "submodules")
	tr = keep(t, tr)
	if c := changes(t, tr); list(c.Links) != "A to|D deleted|D gone|D moved|M other" || !c.Empty() {
		t.Errorf("after the keep: %v, files %v", c.Links, c.Files)
	}
	run(t, root, "checkout", "-q", "--", ".gitmodules")
	run(t, root, "rm", "-q", "gone")
	run(t, root, "mv", "moved", "to")
	if c := changes(t, tr); list(c.Links) != "D deleted|M other" {
		t.Errorf("the person did it too: %v", c.Links)
	}
}

// The repository of a submodule stays in git's own folder for the copy when the
// agent takes the submodule out again. What it committed there is nowhere else.
func TestASubmoduleThatWasTakenOut(t *testing.T) {
	t.Parallel()
	root := project(t)
	run(t, root, "submodule", "add", "-q", project(t), "part")
	commitAll(t, root)
	tr := create(t, root, "claude")
	run(t, tr.Path, "submodule", "--quiet", "update", "--init")
	put(t, tr.Path, "part/x.txt", "work\n")
	commitAll(t, filepath.Join(tr.Path, "part"))
	if c := changes(t, tr); list(c.Repos) != "part" {
		t.Errorf("%v", c.Repos)
	}
	run(t, tr.Path, "submodule", "--quiet", "deinit", "-f", "part")
	at := filepath.Join(root, ".git/worktrees/claude/modules/part")
	for _, gone := range []bool{false, true} {
		if gone {
			_ = os.RemoveAll(tr.Path)
		}
		if err := tr.Remove(Loss{}); !isLoss(err) || err.Error() != at+" (a git repository of its own)" {
			t.Fatalf("the folder is gone: %v, %v", gone, err)
		}
	}
	shown := tr.Loss()
	put(t, at, "refs/heads/late", "another commit\n")
	if err := tr.Remove(shown); !isLoss(err) {
		t.Errorf("%v", err)
	}
	if err := tr.Remove(tr.Loss()); err != nil || exists("/", at) {
		t.Error(err)
	}
}

// A program that the agent left running can bring a repository to the place of
// a submodule at any moment, also when git has just begun to look.
func TestASubmoduleThatAppears(t *testing.T) {
	lib := project(t)
	root := project(t)
	run(t, root, "submodule", "add", "-q", lib, "lib")
	commitAll(t, root)
	tr := create(t, root, "claude")
	away, place := filepath.Join(t.TempDir(), "lib"), filepath.Join(tr.Path, "lib")
	run(t, root, "clone", "-q", lib, away)
	// git only asks about its files when it is at the commit it should be at,
	// and only reads one that is as long as before.
	ran := hostile(t, away, false)
	put(t, away, "a.txt", "ONE\ntwo\nthree\n")
	_ = os.Remove(place)
	if c := changes(t, tr); len(c.Files)+len(c.Repos) != 0 {
		t.Errorf("a submodule that is not there counts: %v %v", c.Files, c.Repos)
	}

	bin := t.TempDir()
	put(t, bin, "git", "#!/bin/sh\ncase \"$*\" in *' add -A '*) mv '"+away+"' '"+place+"';; esac\nPATH=${PATH#*:} exec git \"$@\"\n")
	_ = os.Chmod(filepath.Join(bin, "git"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	changes(t, tr)
	if !exists(place, ".git") || ran() {
		t.Errorf("it is there: %v, its program ran: %v", exists(place, ".git"), ran())
	}
}

// The person's own project can hold repositories, with or without a commit.
func TestRepositoriesInTheProject(t *testing.T) {
	t.Parallel()
	root := project(t)
	put(t, root, "tool/main.go", "package main\n")
	ran := hostile(t, filepath.Join(root, "tool"), false)
	put(t, root, "vendored/x.go", "package x\n")
	commitAll2 := func() { run(t, root, "add", "vendored"); run(t, root, "commit", "-qm", "vendored") }
	commitAll2()
	hostile(t, filepath.Join(root, "vendored"), true)
	put(t, root, "vendored/x.go", "package x // my edit\n")

	tr := create(t, root, "claude")
	if exists(tr.Path, "tool/main.go") {
		t.Error("a repository of its own was copied")
	}
	if repos, _, err := NotCopied(root); err != nil || list(repos) != "tool" {
		t.Errorf("%v %v", repos, err)
	}
	// Files that belong to the project stay that, also with a .git beside them.
	if get(t, tr.Path, "vendored/x.go") != "package x // my edit\n" {
		t.Error("the copy lacks an edit")
	}
	put(t, tr.Path, "vendored/x.go", "package x // their edit\n")
	put(t, tr.Path, "tool/main.go", "package other\n")
	c := changes(t, tr)
	err := Put(root, c)
	if got, ok := err.(*Conflict); !ok || list(got.Files) != "tool/main.go" {
		t.Errorf("%v", err)
	}
	if get(t, root, "tool/main.go") != "package main\n" || get(t, root, "vendored/x.go") != "package x // my edit\n" {
		t.Error("something was written")
	}
	_ = os.RemoveAll(filepath.Join(tr.Path, "tool"))
	keep(t, tr)
	if get(t, root, "vendored/x.go") != "package x // their edit\n" {
		t.Error("the change did not arrive")
	}
	if ran() {
		t.Error("a program that a repository in the project names was started")
	}
}

func TestProgramsInSettingsDoNotRun(t *testing.T) {
	t.Parallel()
	root := project(t)
	mark := filepath.Join(t.TempDir(), "ran")
	run(t, root, "config", "diff.external", "touch "+mark)
	run(t, root, "config", "core.fsmonitor", "touch "+mark+"; false")
	run(t, root, "config", "merge.x.driver", "touch "+mark)
	put(t, root, ".gitattributes", "* merge=x\n")
	for _, h := range []string{"post-checkout", "post-index-change", "reference-transaction"} {
		put(t, root, ".git/hooks/"+h, "#!/bin/sh\ntouch "+mark+"\n")
		_ = os.Chmod(filepath.Join(root, ".git/hooks", h), 0o755)
	}
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "one\ntwo\nchanged\n")
	put(t, root, "a.txt", "changed\ntwo\nthree\n")
	c := changes(t, tr)
	if err := Put(root, c); err == nil {
		t.Error("both sides changed a file that needs a program to merge")
	}
	put(t, root, "a.txt", "one\ntwo\nthree\n")
	tr = keep(t, tr)
	if err := tr.Remove(Loss{}); err != nil {
		t.Error(err)
	}
	if exists("/", mark) {
		t.Error("a program named in the project's git settings ran")
	}
}

// The agent can replace the copy's .git with a repository of its own making.
func TestTheCopysGitFileIsNotTrusted(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	_ = os.Remove(filepath.Join(tr.Path, ".git"))
	ran := hostile(t, tr.Path, true)
	c := changes(t, tr)
	if got := list(c.Files); got != "A .gitattributes|A after.txt" {
		t.Errorf("%s", got)
	}
	tr = keep(t, tr)
	// The files are in the project now. What the agent committed is only here.
	if err := tr.Remove(Loss{}); !isLoss(err) || err.Error() != ".git (a git repository of its own)" || !tr.Exists() {
		t.Errorf("the agent's own repository was deleted: %v", err)
	}
	if err := tr.Remove(tr.Loss()); err != nil || tr.Exists() {
		t.Error(err)
	}
	if ran() {
		t.Error("a program that the agent chose was started")
	}
}

// Whatever happens to the files, the staging area and the history of a copy,
// and to the project meanwhile: the number under a tile is of the same files
// that a keep brings. The check for that is in changes.
func TestWaitingIsWhatAKeepBrings(t *testing.T) {
	t.Parallel()
	for seed := range uint64(4) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(seed, 1))
			names := []string{"a.txt", "b.txt", "dir/c.txt", "dir/d.txt", "new.txt", "dir/new.txt"}
			root := project(t, "b.txt", "b\n", "dir/c.txt", "c\n", "dir/d.txt", "d\n")
			tr := create(t, root, "claude")
			var did []string
			for range 15 {
				name, text := names[r.IntN(len(names))], strings.Repeat("x\n", r.IntN(3))
				in, file := tr.Path, filepath.Join(tr.Path, name)
				what := []string{"write", "write", "write in the project", "delete", "add", "commit", "take back", "forget", "mode", "link", "touch", "keep", "undo"}[r.IntN(13)]
				switch what {
				case "write in the project":
					in = root
					fallthrough
				case "write":
					_ = os.Remove(filepath.Join(in, name)) // it can be a link
					put(t, in, name, text)
				case "delete":
					_ = os.Remove(file)
				case "add":
					_, _ = try(tr.Path, "add", "-A", name)
				case "commit":
					_, _ = try(tr.Path, "commit", "-qm", "x")
				case "take back":
					_, _ = try(tr.Path, "checkout", tr.First, "--", name)
				case "forget":
					_, _ = try(tr.Path, "rm", "-q", "--cached", name)
				case "mode":
					if fi, err := os.Lstat(file); err == nil && fi.Mode().IsRegular() {
						_ = os.Chmod(file, fi.Mode()^0o111)
					}
				case "link":
					if os.Remove(file) == nil {
						_ = os.Symlink("elsewhere", file)
					}
				case "touch":
					_ = os.Chtimes(file, time.Now(), time.Now().Add(-time.Hour))
				case "keep":
					k, err := tr.Keep(changes(t, tr), all)
					if err != nil {
						what += " (refused)"
					} else if k.After != nil {
						t.Fatal(k.After)
					}
					tr = k.Tree
				case "undo":
					u, err := last(t, tr).Undo(all)
					if err != nil {
						what += " (refused)"
					}
					if len(u.Trees) > 0 {
						tr = u.Trees[0]
					}
				}
				did = append(did, what+" "+name)
				if changes(t, tr); t.Failed() {
					t.Fatal("after: " + strings.Join(did, ", "))
				}
			}
		})
	}
}

// What the project has already, from another copy or by hand, is not missing.
func TestMissing(t *testing.T) {
	t.Parallel()
	root := project(t)
	put(t, root, "tool.sh", "run\n")
	put(t, root, "old.txt", "old\n")
	put(t, root, "gone.txt", "gone\n")
	put(t, root, "moved/x", "x\n")
	commitAll(t, root)
	tr := create(t, root, "claude")
	for _, dir := range []string{root, tr.Path} {
		put(t, dir, "dir/there too.txt", "the same\n")
		put(t, dir, "a.txt", dir)
		_ = os.Symlink("to "+filepath.Base(dir), filepath.Join(dir, "link"))
		_ = os.Symlink("a.txt", filepath.Join(dir, "same link"))
		_ = os.Remove(filepath.Join(dir, "gone.txt"))
		_ = os.RemoveAll(filepath.Join(dir, "moved"))
	}
	put(t, root, "moved", "a file\n")
	_ = os.Remove(filepath.Join(tr.Path, "old.txt"))
	_ = os.Chmod(filepath.Join(tr.Path, "tool.sh"), 0o755)
	put(t, tr.Path, "new.txt", "new\n")
	all := changes(t, tr).Files
	if list(all) != "M a.txt|A dir/there too.txt|D gone.txt|A link|D moved/x|A new.txt|D old.txt|A same link|M tool.sh" {
		t.Errorf("%v", all)
	}
	if got := list(tr.Missing(all)); got != "M a.txt|A link|A new.txt|D old.txt|M tool.sh" {
		t.Errorf("missing: %s", got)
	}
}

// The person goes on with a file that was kept. Nothing waits then.
func TestKeptAndChangedInTheProject(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "kept\n")
	tr = keep(t, tr)
	put(t, root, "a.txt", "kept\nand more\n")
	if c := changes(t, tr); len(c.Files) != 0 {
		t.Errorf("%v", c.Files)
	}
}

// What the project says about its files must not hide what is in them.
func TestPatchShowsWhatAttributesHide(t *testing.T) {
	t.Parallel()
	root := project(t, "x", "1\n", ".gitattributes", "x -diff\n")
	a := create(t, root, "a")
	put(t, a.Path, "x", "2\n")
	put(t, a.Path, "y", "3\n")
	put(t, a.Path, ".gitattributes", "* -diff\n")
	c := changes(t, a)
	for _, l := range []string{"-1\n+2\n", "+3\n", "+* -diff\n"} {
		if !strings.Contains(string(c.Patch), l) {
			t.Errorf("%q is not in %s", l, c.Patch)
		}
	}
	if o, err := c.Shown([]string{"x"}, false); err != nil || !strings.Contains(string(o), "+2") || strings.Contains(string(o), "+3") {
		t.Errorf("only x is %v, %s", err, o)
	}
}

// Shown has all of the files that it is asked for, whatever else is in the change.
func TestShown(t *testing.T) {
	t.Parallel()
	root := project(t, "file", "was a file\n", "folder/x", "was in a folder\n", "gone", "was there\n")
	a := create(t, root, "a")
	for _, name := range []string{"file", "folder", "gone"} {
		if err := os.RemoveAll(filepath.Join(a.Path, name)); err != nil {
			t.Fatal(err)
		}
	}
	put(t, a.Path, "file/x", "is in a folder\n")
	put(t, a.Path, "folder", "is a file\n")
	put(t, a.Path, "odd", "some text\n\x00\n")
	c := changes(t, a)
	for _, x := range []struct {
		paths []string
		text  bool
		want  []string
	}{
		{[]string{"file/x"}, false, []string{"+is in a folder"}},
		{[]string{"file"}, false, []string{"-was a file"}},
		{[]string{"file", "file/x"}, false, []string{"-was a file", "+is in a folder"}},
		{[]string{"folder"}, false, []string{"+is a file"}},
		{[]string{"folder/x"}, false, []string{"-was in a folder"}},
		{[]string{"gone"}, false, []string{"-was there"}},
		{[]string{"odd"}, false, []string{"Binary files "}},
		{[]string{"odd"}, true, []string{"+some text", "+\x00"}},
		{[]string{"other"}, true, nil},
		{nil, true, nil},
	} {
		o, err := c.Shown(x.paths, x.text)
		var got []string
		for l := range strings.Lines(string(o)) {
			if l = strings.TrimSuffix(l, "\n"); strings.HasPrefix(l, "Binary") || len(l) > 1 && strings.ContainsAny(l[:1], "+-") && !strings.HasPrefix(l, "+++") && !strings.HasPrefix(l, "---") {
				got = append(got, l)
			}
		}
		if err != nil || !slices.EqualFunc(got, x.want, strings.HasPrefix) {
			t.Errorf("%q, %v: %q %v, want %q", x.paths, x.text, got, err, x.want)
		}
	}
}
