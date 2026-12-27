package worktree

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestKeep(t *testing.T) {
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
	if err := Put(root, c); err != nil {
		t.Fatal(err)
	}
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

	tr, err := tr.Kept(c)
	if err != nil {
		t.Fatal(err)
	}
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
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "first.txt", "first\n")
	c := changes(t, tr)
	put(t, tr.Path, "late.txt", "late\n")
	run(t, tr.Path, "add", "late.txt")
	run(t, tr.Path, "commit", "-qm", "late")
	put(t, tr.Path, "first.txt", "first, but better\n")
	if err := Put(root, c); err != nil {
		t.Fatal(err)
	}
	tr, err := tr.Kept(c)
	if err != nil {
		t.Fatal(err)
	}
	if get(t, root, "first.txt") != "first\n" || exists(root, "late.txt") {
		t.Error("the project got something that was not shown")
	}
	if l := tr.Loss(); list(l.Files) != "M first.txt|A late.txt" || l.Commits != 1 {
		t.Errorf("%+v", l)
	}
	if err := tr.Remove(false); !isLoss(err) || !tr.Exists() {
		t.Errorf("work that was never brought back was deleted: %v", err)
	}
	tr = keep(t, tr)
	if get(t, root, "first.txt") != "first, but better\n" || get(t, root, "late.txt") != "late\n" {
		t.Error("the next keep lacks something")
	}
	if err := tr.Remove(false); err != nil {
		t.Error(err)
	}
}

// Handing over is about all of the work, also what was kept already.
func TestWorkIsEverythingSinceTheStart(t *testing.T) {
	root := project(t)
	put(t, root, "mine.txt", "not committed\n")
	from, to := create(t, root, "claude"), create(t, root, "chatgpt")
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
	if err := Put(to.Path, c); err != nil {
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
		if err := tr.Remove(false); err != nil {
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
func TestAttributes(t *testing.T) {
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
	put(t, tr.Path, "x.up", "hello\nthere\nmore\n")
	put(t, tr.Path, "x.crlf", "a\r\nB\r\nc\r\n")
	put(t, tr.Path, "x.u16", "a\x00\n\x00c\x00\n\x00")
	put(t, tr.Path, "new.bat", "x\r\ny\r\n")
	put(t, tr.Path, ".gitattributes", get(t, tr.Path, ".gitattributes")+"*.bat text eol=crlf\n")
	keep(t, tr)
	for _, n := range []string{"x.up", "x.crlf", "x.u16", "new.bat", ".gitattributes"} {
		if got, want := get(t, root, n), get(t, tr.Path, n); got != want {
			t.Errorf("%s: %q, want %q", n, got, want)
		}
	}
}

// Files are only read when they changed, so a big project is quick. The clean
// filter sees every file that git reads.
func TestUnchangedFilesAreNotRead(t *testing.T) {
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

// harness can be started from a git hook or a shell with settings for git.
func TestVariablesDoNotMatter(t *testing.T) {
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "one\ntwo\n3\n")
	put(t, tr.Path, "web/.git", "a repository of its own\n")
	put(t, tr.Path, ".gitignore", "build/\nweb/*.md\n")
	want := changes(t, tr)
	for _, k := range foreign {
		t.Setenv(k, "1")
	}
	t.Setenv("GIT_DIFF_OPTS", "--unified=0")
	c := changes(t, tr)
	if list(c.Files) != list(want.Files) || !bytes.Equal(c.Patch, want.Patch) {
		t.Errorf("%v\n%s", c.Files, c.Patch)
	}
	tr = keep(t, tr)
	if err := tr.Remove(false); err != nil {
		t.Error(err)
	}
	if get(t, root, "a.txt") != "one\ntwo\n3\n" {
		t.Error("the change did not arrive")
	}
}

// Ctrl+C in the terminal goes to every program in harness's group. git must
// finish what it is doing.
func TestGitHasItsOwnGroup(t *testing.T) {
	root := project(t)
	mark := filepath.Join(t.TempDir(), "group")
	run(t, root, "config", "filter.x.clean", "cut -d' ' -f5 /proc/self/stat > "+mark+"; cat")
	put(t, root, ".gitattributes", "*.txt filter=x\n")
	put(t, root, "a.txt", "edited\n")
	if _, err := Start(root); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(get(t, "/", mark)); got == "" || got == strconv.Itoa(syscall.Getpgrp()) {
		t.Errorf("git runs in group %q, the same as harness", got)
	}
}

// An agent can tell git to look away from a file.
func TestHiddenEdits(t *testing.T) {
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

// Repositories inside the copy are named, count as work, and don't stop the
// rest from being kept. No program that they name runs.
func TestRepositoriesInTheCopy(t *testing.T) {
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
	if err := tr.Remove(false); !isLoss(err) || !tr.Exists() {
		t.Errorf("the repositories were deleted: %v", err)
	}
	if repos, err := Repos(root); err != nil || list(repos) != "lib|lib2" {
		t.Errorf("%v %v", repos, err)
	}
	for i, r := range ran {
		if r() {
			t.Errorf("a program that repository %d names was started", i)
		}
	}
}

// The person's own project can hold repositories, with or without a commit.
func TestRepositoriesInTheProject(t *testing.T) {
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
	if repos, err := Repos(root); err != nil || list(repos) != "tool" {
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
	if err := tr.Remove(false); err != nil {
		t.Error(err)
	}
	if exists("/", mark) {
		t.Error("a program named in the project's git settings ran")
	}
}

// The agent can replace the copy's .git with a repository of its own making.
func TestTheCopysGitFileIsNotTrusted(t *testing.T) {
	root := project(t)
	tr := create(t, root, "claude")
	_ = os.Remove(filepath.Join(tr.Path, ".git"))
	ran := hostile(t, tr.Path, true)
	c := changes(t, tr)
	if got := list(c.Files); got != "A .gitattributes|A after.txt" {
		t.Errorf("%s", got)
	}
	tr = keep(t, tr)
	if err := tr.Remove(false); err != nil || tr.Exists() {
		t.Error(err)
	}
	if ran() {
		t.Error("a program that the agent chose was started")
	}
}
