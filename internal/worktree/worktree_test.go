package worktree

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
)

// The first commit that Border-line makes is empty, and nothing else changes. The
// copies have the files all the same.
func TestBegin(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			run(t, dir, "init", "-q", "-b", "mine", "--object-format="+format)
			put(t, dir, "staged", "1\n")
			put(t, dir, "sub/new", "2\n")
			put(t, dir, ".env", "a password\n")
			put(t, dir, ".git/hooks/reference-transaction", "#!/bin/sh\ntouch "+dir+"/hooked\n")
			if err := os.Chmod(filepath.Join(dir, ".git/hooks/reference-transaction"), 0o755); err != nil {
				t.Fatal(err)
			}
			run(t, dir, "-c", "core.hooksPath=/dev/null", "add", "staged")
			status := run(t, dir, "status", "--porcelain")
			if err := Begin(filepath.Join(dir, "sub")); err != nil {
				t.Fatal(err)
			}
			if got := run(t, dir, "log", "--all", "--format=%D|%an|%s", "--stat"); strings.TrimSpace(got) != "HEAD -> mine|Border-line|Empty first commit, so that agents can have copies" {
				t.Errorf("the log is %q", got)
			}
			if got := run(t, dir, "status", "--porcelain"); got != status {
				t.Errorf("git status was %q and is %q", status, got)
			}
			if _, err := os.Lstat(filepath.Join(dir, "hooked")); err == nil {
				t.Error("a hook of the project ran")
			}
			head := run(t, dir, "rev-parse", "HEAD")
			if err := Begin(dir); err != nil || run(t, dir, "rev-parse", "HEAD") != head {
				t.Errorf("there is a second one: %v", err)
			}
			base, err := Start(dir)
			if err != nil {
				t.Fatal(err)
			}
			tr, err := Create(dir, base, t.TempDir(), session, "a")
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"staged", "sub/new", ".env"} {
				if b, err := os.ReadFile(filepath.Join(tr.Path, name)); err != nil || len(b) == 0 {
					t.Errorf("%s is not in the copy: %v", name, err)
				}
			}
		})
	}
	if err := Begin(t.TempDir()); err != ErrNoRepo {
		t.Errorf("without a project: %v", err)
	}

	// Two windows can ask at the same time, and get two answers.
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	said := make(chan error)
	for range 4 {
		go func() { said <- Begin(dir) }()
	}
	for range 4 {
		if err := <-said; err != nil {
			t.Errorf("another one was faster: %v", err)
		}
	}
	if got := strings.TrimSpace(run(t, dir, "rev-list", "--count", "HEAD")); got != "1" {
		t.Errorf("there are %s commits", got)
	}
}

// An empty commit would be wrong where git has others: on a new branch, in a project
// that was only fetched, or where the last one got lost.
func TestBeginOnlyInANewProject(t *testing.T) {
	for name, make := range map[string]func(dir string){
		"a new branch": func(dir string) { run(t, dir, "checkout", "-q", "--orphan", "new") },
		"only fetched": func(dir string) {
			run(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
			run(t, dir, "update-ref", "-d", "HEAD")
			_ = os.RemoveAll(filepath.Join(dir, ".git", "logs"))
		},
		"a lost one": func(dir string) { run(t, dir, "update-ref", "-d", "HEAD") },
	} {
		dir := project(t, "x", "x")
		make(dir)
		if got, err := Root(dir); err != ErrNewBranch || got != dir {
			t.Errorf("%s: %q %v", name, got, err)
		}
		if err := Begin(dir); err != ErrNewBranch {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := try(dir, "rev-parse", "--verify", "-q", "HEAD"); err == nil {
			t.Errorf("%s: there is a commit now", name)
		}
	}
}

func TestTakesHome(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	put(t, home, "code/app/x", "x")
	put(t, home, ".ssh/id", "a key")
	run(t, home, "init", "-q")
	run(t, filepath.Join(home, "code/app"), "init", "-q")
	takes := func(dir string, want bool) {
		t.Helper()
		if got := TakesHome(dir); got != want {
			t.Errorf("%s: %v", dir, got)
		}
	}
	takes(home, true)
	takes(filepath.Join(home, "code/app"), false)
	// Also a link to it, a folder that it is in, and a home folder that is a link.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(home, link); err != nil {
		t.Fatal(err)
	}
	takes(link, true)
	takes(filepath.Dir(home), true)
	t.Setenv("HOME", link)
	takes(home, true)
	takes(link, true)
	takes(filepath.Join(home, "code/app"), false)
}

func TestRoot(t *testing.T) {
	if _, err := Root(t.TempDir()); err != ErrNoRepo {
		t.Errorf("no repository: %v", err)
	}
	dir := project(t, "sub/x", "x")
	if got, err := Root(filepath.Join(dir, "sub")); got != dir || err != nil {
		t.Errorf("%q %v", got, err)
	}
	empty := t.TempDir()
	run(t, empty, "init", "-q")
	if got, err := Root(empty); err != ErrNoCommit || filepath.Base(got) != filepath.Base(empty) {
		t.Errorf("no commit: %q %v", got, err)
	}
	bare := t.TempDir()
	run(t, bare, "init", "-q", "--bare")
	if _, err := Root(bare); err != ErrNoRepo {
		t.Errorf("a repository without files: %v", err)
	}
	broken := t.TempDir()
	put(t, broken, ".git", "gitdir: /nowhere/at/all\n")
	if _, err := Root(broken); err == nil || err == ErrNoRepo || err == ErrNoCommit {
		t.Errorf("a broken repository: %v", err)
	}
	t.Run("another owner", func(t *testing.T) {
		t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
		if _, err := Root(dir); err == nil || !strings.Contains(err.Error(), "belongs to another user") || !strings.Contains(err.Error(), "run: git config --global --add safe.directory "+dir) {
			t.Errorf("%v", err)
		}
	})
	t.Run("no git", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if _, err := Root(dir); err == nil || !strings.Contains(err.Error(), "git is not installed") {
			t.Errorf("%v", err)
		}
	})
	t.Run("old git", func(t *testing.T) {
		oldGit(t)
		if _, err := Root(dir); err == nil || !strings.Contains(err.Error(), "need git 2.40 or newer, and this is 2.39") {
			t.Errorf("%v", err)
		}
	})
}

// oldGit puts a git first that says it is an old one.
func oldGit(t *testing.T) {
	bin := t.TempDir()
	put(t, bin, "git", "#!/bin/sh\necho git version 2.39.5\n")
	_ = os.Chmod(filepath.Join(bin, "git"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

func TestIgnored(t *testing.T) {
	t.Parallel()
	root := project(t, "src/x", "x")
	put(t, root, "build/deep/x", "x")
	for dir, want := range map[string]bool{"": false, "src": false, "build": true, "build/deep": true} {
		if got := Ignored(root, filepath.Join(root, dir)); got != want {
			t.Errorf("%q: %v", dir, got)
		}
	}
}

// A copy starts with the files as they are, whatever the settings and the
// staging area say about them.
func TestCopySeesUncommittedWork(t *testing.T) {
	t.Parallel()
	root := project(t, "assumed.txt", "old\n", "skipped.txt", "old\n", "untracked.txt", "old\n", "gone.txt", "old\n")
	run(t, root, "config", "status.showUntrackedFiles", "no")
	put(t, root, "new.txt", "new\n")
	tr := create(t, root, "first")
	if get(t, tr.Path, "new.txt") != "new\n" {
		t.Error("the copy lacks a new file")
	}

	put(t, root, "a.txt", "one\ntwo\nthree\nfour\n")
	put(t, root, "staged.txt", "staged\n")
	put(t, root, "forced.log", "ignored, but added\n")
	put(t, root, "noted.txt", "only noted for later\n")
	put(t, root, "build/out", "big")
	put(t, root, ".gitignore", "build/\n*.log\nuntracked.txt\n")
	run(t, root, "add", "-f", "staged.txt", "forced.log")
	run(t, root, "add", "-N", "noted.txt")
	run(t, root, "rm", "-q", "--cached", "untracked.txt")
	run(t, root, "update-index", "--assume-unchanged", "assumed.txt")
	run(t, root, "update-index", "--skip-worktree", "skipped.txt")
	for _, n := range []string{"staged.txt", "forced.log", "untracked.txt", "assumed.txt", "skipped.txt"} {
		put(t, root, n, "edited\n")
	}
	_ = os.Remove(filepath.Join(root, "gone.txt"))
	before, was := files(t, root), state(t, root)
	tr = create(t, root, "claude")
	want := files(t, root)
	delete(want, "build")
	delete(want, "build/out")
	want["."] = files(t, tr.Path)["."]
	same(t, "the copy", want, files(t, tr.Path))
	same(t, "the project", before, files(t, root))
	if now := state(t, root); now != was {
		t.Errorf("the project's git state changed:\n%s\nwas\n%s", now, was)
	}
	if l := tr.Loss(); l.Any() {
		t.Errorf("a fresh copy counts as changed: %v", l)
	}
}

func TestStartWithoutEdits(t *testing.T) {
	t.Parallel()
	root := project(t)
	if base, err := Start(root); err != nil || base != strings.TrimSpace(run(t, root, "rev-parse", "HEAD")) {
		t.Errorf("%s %v", base, err)
	}
	// What can't be read is not left out without a word.
	if err := os.WriteFile(filepath.Join(root, ".git/index"), []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	put(t, root, "a.txt", "edited\n")
	if _, err := Start(root); err == nil {
		t.Error("nobody was told that the edits are missing")
	}
}

// A sparse checkout leaves files out on purpose. They are not deleted.
func TestSparseCheckout(t *testing.T) {
	t.Parallel()
	root := project(t, "in/a.txt", "a\n", "out/b.txt", "b\n")
	run(t, root, "sparse-checkout", "set", "in")
	put(t, root, "in/a.txt", "mine\n")
	tr := create(t, root, "claude")
	if l := tr.Loss(); l.Any() {
		t.Errorf("a fresh copy counts as changed: %v", l)
	}
	put(t, tr.Path, "in/a.txt", "theirs\n")
	put(t, tr.Path, "out/b.txt", "theirs\n")
	put(t, tr.Path, "out/new.txt", "new\n")
	if got := list(changes(t, tr).Files); got != "M in/a.txt|M out/b.txt|A out/new.txt" {
		t.Errorf("%s", got)
	}
	keep(t, tr)
	if get(t, root, "in/a.txt") != "theirs\n" || get(t, root, "out/b.txt") != "theirs\n" || get(t, root, "out/new.txt") != "new\n" {
		t.Error("the project did not get every change")
	}
}

// To take out a file that the folder doesn't show, somebody has to tell git. Until then
// the project has it, so it counts as work that is only in the copy.
func TestSparseCheckoutLosesNothing(t *testing.T) {
	t.Parallel()
	root := project(t, "in/a.txt", "a\n", "in/c.txt", "c\n", "out/b.txt", "b\n")
	run(t, root, "sparse-checkout", "set", "in")
	tr := create(t, root, "claude")
	run(t, tr.Path, "sparse-checkout", "disable")
	run(t, tr.Path, "rm", "-q", "in/c.txt", "out/b.txt")
	c := changes(t, tr)
	if got := list(tr.Missing(c.Files)); got != "D in/c.txt|D out/b.txt" {
		t.Errorf("missing: %s", got)
	}
	if w, err := tr.Waiting(); err != nil || list(w) != "D in/c.txt|D out/b.txt" {
		t.Errorf("waiting: %v %v", w, err)
	}
	was := state(t, root)
	_, err := tr.Keep(c, all)
	if h, ok := errors.AsType[Hidden](err); !ok || list(h.Files) != "out/b.txt" || !exists(root, "in/c.txt") {
		t.Fatalf("it went there: %v", err)
	}
	rest, hidden, err := c.Fitting(root)
	if err != nil || list(hidden) != "D out/b.txt" || list(rest.Files) != "D in/c.txt" {
		t.Fatalf("hidden: %v %v, the rest: %v", hidden, err, rest.Files)
	}
	k, err := tr.Keep(rest, all)
	if err != nil || k.After != nil || exists(root, "in/c.txt") || state(t, root) != was {
		t.Fatalf("%v %v", err, k.After)
	}
	tr = k.Tree
	if w, err := tr.Waiting(); err != nil || list(w) != "D out/b.txt" {
		t.Errorf("waiting after the keep: %v %v", w, err)
	}
	if l := tr.Loss(); list(l.Files) != "D out/b.txt" {
		t.Errorf("a loss of %v", l)
	}
	run(t, root, "rm", "-q", "--sparse", "out/b.txt")
	if w, err := tr.Waiting(); err != nil || len(w) > 0 {
		t.Errorf("waiting although it is gone: %v %v", w, err)
	}
	if _, hidden, err := changes(t, tr).Fitting(root); err != nil || len(hidden) > 0 {
		t.Errorf("hidden although it is gone: %v %v", hidden, err)
	}
}

// The other copies leave out what the project leaves out. The rest of the work gets there,
// and what came in the place of a file that is left out stays with it.
func TestSparseHandOver(t *testing.T) {
	t.Parallel()
	root := project(t, "in/a.txt", "a\n", "out/b.txt", "b\n")
	run(t, root, "sparse-checkout", "set", "in")
	a, b := create(t, root, "claude"), create(t, root, "codex")
	run(t, a.Path, "rm", "-q", "--sparse", "out/b.txt")
	put(t, a.Path, "in/a.txt", "a1\n")
	put(t, a.Path, "out", "a file\n")
	w, err := a.Work()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Gets(w); err == nil {
		t.Error("all of it goes there")
	}
	rest, hidden, err := w.Fitting(b.Path)
	if err != nil || list(rest.Files) != "M in/a.txt" || list(hidden) != "A out|D out/b.txt" {
		t.Fatalf("%v, the rest %v, not there %v", err, rest.Files, hidden)
	}
	if err := b.Give(rest, all); err != nil || get(t, b.Path, "in/a.txt") != "a1\n" {
		t.Fatal(err)
	}
	if c := changes(t, b); list(c.Files) != "M in/a.txt" {
		t.Errorf("the other one offers %v", c.Files)
	}
	if c := changes(t, a); list(c.Files) != "M in/a.txt|A out|D out/b.txt" {
		t.Errorf("the first one offers %v", c.Files)
	}
}

// What an agent got by merging the person's commits is not its work, also when the
// submodule has moved on in the project since.
func TestSubmodulesAfterAMerge(t *testing.T) {
	t.Parallel()
	root := project(t)
	run(t, root, "submodule", "add", "-q", project(t), "lib")
	commitAll(t, root)
	tr := create(t, root, "claude")
	move := func(dir, digit string) {
		run(t, dir, "update-index", "--cacheinfo", "160000,"+strings.Repeat(digit, 40)+",lib")
	}
	move(root, "1")
	run(t, root, "commit", "-qm", "moved")
	run(t, tr.Path, "merge", "-q", strings.TrimSpace(run(t, root, "rev-parse", "HEAD")))
	move(root, "2")
	run(t, root, "commit", "-qm", "moved again")
	if c := changes(t, tr); len(c.Links) > 0 {
		t.Errorf("it counts as the agent's: %v", c.Links)
	}
	move(tr.Path, "3")
	if c, l := changes(t, tr), tr.Loss(); list(c.Links) != "M lib" || list(l.Links) != "M lib" || !strings.Contains(l.Error(), "1 changed submodule") {
		t.Errorf("%v, and what would be lost is %v", c.Links, l)
	}
}

func TestPlannedIsWhatCreateMakes(t *testing.T) {
	t.Parallel()
	for _, branch := range []string{"", "borderline"} {
		root := project(t)
		if branch != "" {
			run(t, root, "branch", branch)
		}
		base, err := Start(root)
		if err != nil {
			t.Fatal(err)
		}
		// git follows links in the name of the folder, so Border-line has to.
		data, there := t.TempDir(), filepath.Join(t.TempDir(), "data")
		if err := os.Symlink(data, there); err != nil {
			t.Fatal(err)
		}
		plan := Planned(root, base, there, session, "claude")
		if plan.Exists() {
			t.Error("nothing was made yet")
		}
		tr, err := Create(root, base, there, session, "claude")
		if err != nil || tr != plan || !tr.Exists() || tr.First != base {
			t.Fatalf("%+v, planned %+v: %v", tr, plan, err)
		}
		if _, err := Create(root, base, there, session, "claude"); err == nil {
			t.Error("a copy that exists was made again")
		}
		// The person can use the name of the branch.
		if out := run(t, root, "rev-parse", tr.Branch); strings.Contains(out, "ambiguous") {
			t.Errorf("%s", out)
		}
		if err := tr.Remove(Loss{}); err != nil {
			t.Error(err)
		}
		if out := run(t, root, "for-each-ref", "refs/heads"); strings.Contains(out, session) || branch != "" && !strings.Contains(out, "refs/heads/borderline\n") {
			t.Errorf("%s", out)
		}
	}
}

func TestCreateLeavesNothingBehind(t *testing.T) {
	// git-lfs is the only filter that is on in a copy.
	works := filepath.Join(t.TempDir(), "works")
	standIn(t, newLFS, "[ $1 = clean ] || [ -e '"+works+"' ] && cat")
	root := project(t, "big.bin", strings.Repeat("x", 1<<20))
	run(t, root, "config", "filter.lfs.clean", "git-lfs clean -- %f")
	run(t, root, "config", "filter.lfs.smudge", "git-lfs smudge -- %f")
	run(t, root, "config", "filter.lfs.required", "true")
	put(t, root, ".gitattributes", "*.bin filter=lfs\n")
	base, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	if _, err := Create(root, base, data, session, "claude"); err == nil {
		t.Fatal("the copy should have failed")
	}
	if out := run(t, root, "for-each-ref") + run(t, root, "worktree", "list"); strings.Contains(out, session) {
		t.Errorf("left behind:\n%s", out)
	}
	if left, _ := filepath.Glob(filepath.Join(data, "worktrees/*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	put(t, "/", works, "")
	if _, err := Create(root, base, data, session, "claude"); err != nil {
		t.Errorf("the next try does not work: %v", err)
	}
}

// Newer versions of git can write the way to the project as a relative one.
func TestRelativeGitFile(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	own := filepath.Join(root, ".git/worktrees/claude")
	rel, err := filepath.Rel(tr.Path, own)
	if err != nil {
		t.Fatal(err)
	}
	put(t, tr.Path, ".git", "gitdir: "+rel+"\n")
	if l := tr.Loss(); l.Any() || !tr.Exists() {
		t.Errorf("%v", l)
	}
	put(t, own, "locked", unfinished)
	if tr.Exists() {
		t.Error("half a copy counts as a copy")
	}
}

// git was killed while it made a copy. No agent may start in half a copy.
func TestHalfMadeCopy(t *testing.T) {
	t.Parallel()
	root := project(t, "b.txt", "b\n")
	put(t, root, "mine.txt", "not committed\n")
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "theirs\n")
	work := changes(t, tr)
	put(t, root, ".git/worktrees/claude/locked", unfinished)
	_ = os.Remove(filepath.Join(tr.Path, "b.txt"))
	if tr.Exists() {
		t.Error("half a copy counts as a copy")
	}
	// What is missing in it is no work, and nothing is put into it.
	for what, look := range map[string]func() (Change, error){"changes": tr.Changes, "work": func() (Change, error) { w, err := tr.Work(); return w.Change, err }} {
		if c, err := look(); err == nil || !c.Empty() {
			t.Errorf("the %s of half a copy: %v, %v", what, c.Files, err)
		}
	}
	if err := Put(tr.Path, work); err == nil {
		t.Error("something was put into half a copy")
	}
	data := filepath.Join(tr.Path, "../../../..")
	again, err := Create(root, tr.Base, data, session, "claude")
	if err != nil || again.Path != tr.Path || get(t, again.Path, "b.txt") != "b\n" {
		t.Fatalf("%+v %v", again, err)
	}
	// A lock of the person holds, even after a yes.
	run(t, root, "worktree", "lock", "--reason", "don't touch", again.Path)
	if err := again.Remove(again.Loss()); err == nil || !again.Exists() {
		t.Errorf("a locked copy was removed: %v", err)
	}
}

func TestSubmodulesAndOddNames(t *testing.T) {
	t.Parallel()
	// The project can be a second folder of a repository, or hold spaces.
	main := project(t)
	root := filepath.Join(t.TempDir(), "with space é")
	run(t, main, "worktree", "add", "-q", "-b", "second", root)
	put(t, root, "mine.txt", "mine\n")
	tr := create(t, root, "claude")
	put(t, tr.Path, "theirs.txt", "theirs\n")
	tr = keep(t, tr)
	if get(t, root, "theirs.txt") != "theirs\n" || exists(main, "theirs.txt") {
		t.Error("the change did not go to the project")
	}
	clean(t, root)
	if err := tr.Remove(Loss{}); err != nil {
		t.Error(err)
	}
	// JSON can't hold this name, so the session would never find the copy.
	latin := filepath.Join(t.TempDir(), "caf\xe9")
	if err := os.Mkdir(latin, 0o755); err != nil {
		testkit.Skip(t, "this disk only takes UTF-8 names")
	}
	run(t, latin, "init", "-q")
	run(t, latin, "commit", "-q", "--allow-empty", "-m", "x")
	base, err := Start(latin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Create(latin, base, t.TempDir(), session, "claude"); err == nil || !strings.Contains(err.Error(), "Rename it") {
		t.Errorf("%v", err)
	}
}

func TestMoved(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "x.txt", "x\n")
	other := project(t)
	create(t, other, "claude")
	if _, err := tr.Moved(other); err == nil {
		t.Error("a copy was connected to another project")
	}
	if out := run(t, other, "worktree", "list"); strings.Contains(out, tr.Path) {
		t.Errorf("the other project was changed:\n%s", out)
	}
	now := root + "-renamed"
	if err := os.Rename(root, now); err != nil {
		t.Fatal(err)
	}
	if l := tr.Loss(); l.Err == nil {
		t.Error("the project is gone, so nothing is sure")
	}
	moved, err := tr.Moved(now)
	if err != nil || moved.Root != now {
		t.Fatalf("%+v %v", moved, err)
	}
	if got := run(t, moved.Path, "status", "--porcelain"); got != "?? x.txt\n" {
		t.Errorf("git does not work in the copy: %s", got)
	}
	keep(t, moved)
	if get(t, now, "x.txt") != "x\n" {
		t.Error("the change did not arrive")
	}
	// A copy that was removed is made again in the same folder.
	if err := moved.Remove(moved.Loss()); err != nil {
		t.Fatal(err)
	}
	tr.Root = root
	if moved, err = tr.Moved(now); err != nil || moved.Root != now {
		t.Fatalf("%+v %v", moved, err)
	}
	data := strings.Split(tr.Path, "/worktrees/")[0]
	again, err := Planned(now, moved.Base, data, session, "claude").InPlaceOf(moved).Create()
	if err != nil || again.Path != tr.Path {
		t.Errorf("made again at %s, not %s (%v)", again.Path, tr.Path, err)
	}
	odd := Tree{Path: "/home/me/other"}
	if p := Planned(now, moved.Base, data, session, "claude"); p.InPlaceOf(odd) != p {
		t.Error("a damaged session file decides where a copy is made")
	}
}

// The person has another name on a new computer. The copies came along with the
// home folder, but a session and git still have the old place.
func TestRenamedHome(t *testing.T) {
	t.Parallel()
	was, now := filepath.Join(t.TempDir(), "old"), filepath.Join(t.TempDir(), "new")
	root, data := filepath.Join(was, "app"), filepath.Join(was, "data")
	if err := errors.Join(os.Mkdir(was, 0o755), os.Rename(project(t), root)); err != nil {
		t.Fatal(err)
	}
	base, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	var trees []Tree
	for _, name := range []string{"claude", "codex"} {
		tr, err := Create(root, base, data, session, name)
		if err != nil {
			t.Fatal(err)
		}
		put(t, tr.Path, name+".txt", "x\n")
		trees = append(trees, tr)
	}
	cutOff(t, trees[1].Path, trees[0], 1)
	if err := os.Rename(was, now); err != nil {
		t.Fatal(err)
	}
	root, data = filepath.Join(now, "app"), filepath.Join(now, "data")
	for i, tr := range trees {
		if tr, err = tr.In(data); err == nil {
			tr, err = tr.Moved(root)
		}
		if err != nil || !strings.HasPrefix(tr.Path, data+"/worktrees/") {
			t.Fatalf("%+v, %v", tr, err)
		}
		trees[i] = tr
	}
	if c := changes(t, trees[0]); list(c.Files) != "A claude.txt" {
		t.Errorf("%v", c.Files)
	}
	if l := trees[1].Loss(); l.Err == nil || !strings.Contains(l.Err.Error(), "was cut off") {
		t.Errorf("%v", l)
	}
	if out := run(t, root, "worktree", "list"); strings.Contains(out, was) || strings.Contains(out, "prunable") || strings.Count(out, "\n") != 3 {
		t.Errorf("git looks in the old place:\n%s", out)
	}
	if got := Strays(data, "*", trees); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

// The copies took too much room, so the person moved them to another disk and
// left a link. Then one place has two names, and git knows the other one.
func TestCopiesBehindALink(t *testing.T) {
	t.Parallel()
	for _, moved := range []string{"", "worktrees"} {
		root, data := project(t), filepath.Join(t.TempDir(), "borderline")
		base, err := Start(root)
		if err != nil {
			t.Fatal(err)
		}
		tr, err := Create(root, base, data, session, "claude")
		if err != nil {
			t.Fatal(err)
		}
		put(t, tr.Path, "x.txt", "x\n")
		place, big := filepath.Join(data, moved), filepath.Join(t.TempDir(), "big")
		if err := errors.Join(os.Rename(place, big), os.Symlink(big, place)); err != nil {
			t.Fatal(err)
		}
		check := func(when string) {
			t.Helper()
			if got := Strays(data, "*", []Tree{tr}); len(got) != 0 {
				t.Errorf("%s, a copy of a session counts as nobody's: %+v", when, got)
			}
			if at, err := tr.In(data); err != nil || at != tr {
				t.Errorf("%s: %+v, %v", when, at, err)
			}
			if err := tr.Known(); err != nil || list(changes(t, tr).Files) != "A x.txt" {
				t.Errorf("%s: %v, %v", when, err, tr.Loss())
			}
		}
		check("after the move")
		if err := tr.Remove(tr.Loss()); err != nil {
			t.Fatal(err)
		}
		if tr, err = Planned(root, base, data, session, "claude").InPlaceOf(tr).Create(); err != nil {
			t.Fatal(err)
		}
		put(t, tr.Path, "x.txt", "x\n")
		check("made again")
		// The folders above it are gone too, so git can't look for the place.
		if err := os.RemoveAll(filepath.Dir(tr.Path)); err != nil {
			t.Fatal(err)
		}
		if err := tr.Remove(Loss{}); err != nil || tr.Left() {
			t.Error(err)
		}
	}
}

func TestStrays(t *testing.T) {
	t.Parallel()
	root := project(t)
	put(t, root, "mine.txt", "not committed\n")
	base, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	if got := Strays(data, "*", nil); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	var trees []Tree
	for _, n := range []string{"claude", "codex", "antigravity"} {
		tr, err := Create(root, base, data, session, n)
		if err != nil {
			t.Fatal(err)
		}
		trees = append(trees, tr)
	}
	put(t, trees[1].Path, "lost.txt", "work\n")
	// An agent can point its copy at a repository whose settings name programs.
	forged := trees[2].Path
	run(t, t.TempDir(), "init", "-q", "--bare", filepath.Join(forged, "fake"))
	put(t, forged, ".git", "gitdir: "+forged+"/fake\n")
	put(t, forged, "fake/commondir", ".\n")

	got := Strays(data, "*", trees[:1])
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if got[0].Path != forged || got[0].Root != "" || !got[0].Loss().Any() {
		t.Errorf("a folder that can't be trusted: %+v", got[0])
	}
	if got[1] != trees[1] {
		t.Errorf("%+v, want %+v", got[1], trees[1])
	}
	if l := got[1].Loss(); list(l.Files) != "A lost.txt" || l.Commits != 0 || l.Err != nil {
		t.Errorf("%+v", l)
	}
	for _, s := range got {
		if err := s.Remove(s.Loss()); err != nil || s.Exists() {
			t.Errorf("%s: %v", s.Path, err)
		}
	}
	if got := Strays(data, "*", nil); len(got) != 1 {
		t.Errorf("%+v", got)
	}
}

// Removing a copy also removes the folders above it when they are empty. A copy
// that is being made at that moment needs them.
func TestTheFolderStaysForTheNextCopy(t *testing.T) {
	t.Parallel()
	var files []string // enough of them that making a copy takes a moment
	for i := range 500 {
		files = append(files, fmt.Sprintf("f%d.txt", i), "x")
	}
	root, data := project(t, files...), t.TempDir()
	base, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Create(root, base, data, session, "claude")
	if err != nil {
		t.Fatal(err)
	}
	above := filepath.Dir(a.Path)
	shows := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(30 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("waited for %s", what)
			}
		}
	}

	release := hold(a.top(), syscall.LOCK_SH) // as while a copy is made
	done := make(chan error, 1)
	go func() { done <- a.Remove(Loss{}) }()
	shows("the copy to go", func() bool { return !isDir(a.Path) })
	time.Sleep(50 * time.Millisecond)
	if !isDir(above) {
		t.Error("the folder was taken away from a copy that is being made")
	}
	release()
	if err := <-done; err != nil || isDir(above) {
		t.Errorf("the empty folder stayed: %v", err)
	}

	// While git makes a copy, nobody else gets hold of the folders.
	go func() {
		_, err := a.Create()
		done <- err
	}()
	top, err := os.Open(a.top())
	if err != nil {
		t.Fatal(err)
	}
	defer top.Close()
	making := func() bool { return lockedBy(gitFile(a.Path)) == unfinished }
	for ; ; time.Sleep(time.Millisecond) {
		select {
		case err := <-done:
			if err != nil || !a.Exists() {
				t.Errorf("no copy: %v", err)
			}
			return
		default:
		}
		if !making() {
			continue
		}
		if syscall.Flock(int(top.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			if making() {
				t.Error("the folders can be removed while a copy is made")
			}
			_ = syscall.Flock(int(top.Fd()), syscall.LOCK_UN)
		}
	}
}

// What is left of a copy can be its folder, its branch or only the commit it
// began from. Old sessions name many copies that are gone, so git is not
// asked about each of them.
func TestLeft(t *testing.T) {
	root := project(t, "x", "x")
	all := []Tree{create(t, root, "whole"), create(t, root, "branch"), create(t, root, "base"), create(t, root, "gone")}
	for _, tr := range all[1:] {
		run(t, root, "worktree", "remove", "--force", tr.Path)
	}
	run(t, root, "update-ref", "-d", all[1].ref())
	run(t, root, "branch", "-D", all[2].Branch)
	if err := all[3].Remove(Loss{}); err != nil {
		t.Fatal(err)
	}
	nowhere := Tree{Root: filepath.Join(root, "no"), Path: filepath.Join(root, "no", "copy"), Branch: all[0].Branch}
	log := countGit(t)
	got := Left(append(slices.Clone(all), nowhere, all[3], all[3]))
	if !slices.Equal(got, all[:3]) {
		t.Errorf("%v", got)
	}
	if n := strings.Count(get(t, filepath.Dir(log), filepath.Base(log)), "\n"); n > 8 {
		t.Errorf("git ran %d times", n)
	}
	for i, tr := range all {
		if tr.Left() != (i < 3) {
			t.Errorf("%d: %v", i, tr.Left())
		}
	}
}

// countGit puts a git first that writes a line for each time it runs. It
// returns the file with the lines.
func countGit(t *testing.T) string {
	bin := t.TempDir()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(bin, "log")
	put(t, bin, "log", "")
	put(t, bin, "git", "#!/bin/sh\necho \"$*\" >> '"+log+"'\nexec '"+git+"' \"$@\"\n")
	_ = os.Chmod(filepath.Join(bin, "git"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	return log
}

// Three tiles make and remove their copies at the same time.
func TestAtTheSameTime(t *testing.T) {
	t.Parallel()
	root := project(t)
	put(t, root, "mine.txt", "not committed\n")
	base, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	var wg sync.WaitGroup
	for _, n := range []string{"claude", "codex", "antigravity"} {
		wg.Go(func() {
			for range 3 {
				tr, err := Create(root, base, data, session, n)
				if err == nil {
					err = tr.Remove(Loss{})
				}
				if err != nil {
					t.Errorf("%s: %v", n, err)
				}
			}
		})
	}
	wg.Wait()
	if out := run(t, root, "for-each-ref") + run(t, root, "worktree", "list"); strings.Contains(out, "borderline") {
		t.Errorf("left behind:\n%s", out)
	}
}

// The test above rarely meets the moment in which git trips over an entry of
// its list that goes away. So this looks at each command that reads the list.
func TestGitsListIsHeld(t *testing.T) {
	git, err := exec.LookPath("git")
	if err == nil {
		_, err = exec.LookPath("flock")
	}
	if err != nil {
		t.Fatal(err)
	}
	root, bin := project(t), t.TempDir()
	// flock gets a lock here that nobody holds, or that is not held alone.
	put(t, bin, "git", `#!/bin/sh
case " $* " in
*" worktree "* | *" branch "* | *worktreepath*) flock --nonblock --shared '`+root+`/.git' true && echo "not held: $*" >>'`+bin+`/log' ;;
*) exec '`+git+`' "$@" ;;
esac
echo looked >>'`+bin+`/log'
exec '`+git+`' "$@"
`)
	_ = os.Chmod(filepath.Join(bin, "git"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	tr := create(t, root, "claude")
	_ = os.RemoveAll(tr.Path)
	if out, err := exec.Command(git, "-C", root, "worktree", "prune").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := tr.Again(); err != nil {
		t.Fatal(err)
	}
	if err := tr.Remove(Loss{}); err != nil {
		t.Fatal(err)
	}
	// A copy is made twice and removed once, and its branch is deleted.
	// Border-line looks for the branch in the list then, and before the first
	// time.
	if log := get(t, bin, "log"); strings.Contains(log, "not held") || strings.Count(log, "looked\n") != 6 {
		t.Error(log)
	}
}

// git was stopped before the copy was all there, or it could not go on. Until
// it is, the copy counts as one without a folder: what is in git is work.
func TestAgainThatFails(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "staged", "work\n")
	run(t, tr.Path, "add", "staged")
	if err := os.RemoveAll(tr.Path); err != nil {
		t.Fatal(err)
	}
	lock := ".git/" + tr.hadRef() + ".lock"
	put(t, root, lock, "")
	if err := tr.Again(); err == nil || tr.Exists() {
		t.Fatalf("%v, and it exists: %v", err, tr.Exists())
	}
	if err := os.Remove(filepath.Join(root, lock)); err != nil {
		t.Fatal(err)
	}
	if err := tr.Remove(Loss{}); !isLoss(err) || err.Error() != "1 changed file" {
		t.Fatalf("staged work was deleted: %v", err)
	}
	if err := tr.Again(); err != nil || !tr.Exists() || get(t, tr.Path, "staged") != "work\n" {
		t.Errorf("%v, %v", err, files(t, tr.Path))
	}
	if l := tr.Loss(); list(l.Files) != "A staged" {
		t.Error(l)
	}
}

// Border-line and its git were killed while they made the folder of a copy
// again, before any file was written. The files come the next time, and don't
// count as deleted.
func TestAgainAfterACutOff(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "work.txt", "work\n")
	commitAll(t, tr.Path)
	_ = os.RemoveAll(tr.Path)
	run(t, root, "worktree", "prune")
	run(t, root, "worktree", "add", "--no-checkout", "--lock", "--reason="+unfinished, tr.Path, tr.Branch)
	put(t, strings.TrimSpace(run(t, tr.Path, "rev-parse", "--git-dir")), "index.lock", "")
	if tr.Exists() {
		t.Error("a copy without files counts as a copy")
	}
	if err := tr.Again(); err != nil || !tr.Exists() || get(t, tr.Path, "work.txt") != "work\n" {
		t.Fatalf("%v, %v", err, files(t, tr.Path))
	}
	if s := run(t, tr.Path, "status", "--porcelain"); s != "" {
		t.Error(s)
	}
}

// They were killed a moment earlier, before the file that leads to the project
// was in the folder.
func TestAnEmptyFolderIsNoCopy(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "work.txt", "work\n")
	commitAll(t, tr.Path)
	own := strings.TrimSpace(run(t, tr.Path, "rev-parse", "--git-dir"))
	_ = os.RemoveAll(tr.Path)
	put(t, own, "locked", unfinished)
	put(t, tr.Path, ".git", "")
	_ = os.Remove(filepath.Join(tr.Path, ".git"))
	if tr.Exists() {
		t.Error("an empty folder counts as a copy")
	}
	if err := tr.Again(); err != nil || !tr.Exists() || get(t, tr.Path, "work.txt") != "work\n" {
		t.Fatalf("%v, %v", err, files(t, tr.Path))
	}
	// An agent can delete that file too. Its work still counts.
	put(t, tr.Path, "more.txt", "more\n")
	_ = os.Remove(filepath.Join(tr.Path, ".git"))
	if !tr.Exists() || !tr.Loss().Any() {
		t.Error("the copy does not count without its .git file")
	}
	run(t, root, "worktree", "prune")
	if !tr.Exists() {
		t.Error("the copy does not count after git has tidied up")
	}
	// And they can be killed before git's list has the folder.
	_ = os.RemoveAll(tr.Path)
	if err := os.Mkdir(tr.Path, 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, root, ".git/worktrees/claude/locked", unfinished)
	if tr.Exists() {
		t.Error("an empty folder that git does not know counts as a copy")
	}
	if err := tr.Again(); err != nil || !tr.Exists() || get(t, tr.Path, "work.txt") != "work\n" {
		t.Fatalf("%v, %v", err, files(t, tr.Path))
	}
}

func isLoss(err error) bool {
	_, ok := errors.AsType[*Loss](err)
	return ok
}

// Somebody deleted the folder of a copy. What the agent committed is not
// lost: every message names the branch, and the copy can be made again.
func TestFolderOfACopyIsGone(t *testing.T) {
	t.Parallel()
	for name, pruned := range map[string]bool{"git still knows": false, "git has tidied up": true} {
		t.Run(name, func(t *testing.T) {
			root := project(t)
			tr := create(t, root, "claude")
			put(t, tr.Path, "work.txt", "work\n")
			commitAll(t, tr.Path)
			_ = os.RemoveAll(filepath.Dir(tr.Path))
			if pruned {
				run(t, root, "worktree", "prune")
			}
			if _, err := tr.Changes(); err == nil || !strings.Contains(err.Error(), "folder of this copy is gone") || !strings.Contains(err.Error(), tr.Branch) {
				t.Errorf("%v", err)
			}
			if at := tr.Where(); !strings.Contains(at, "the branch "+tr.Branch+" in "+root) {
				t.Error(at)
			}
			if err := tr.Again(); err != nil || !tr.Exists() || tr.Where() != tr.Path {
				t.Fatalf("%v, %s", err, tr.Where())
			}
			put(t, tr.Path, "more.txt", "more\n")
			keep(t, tr)
			if get(t, root, "work.txt") != "work\n" || get(t, root, "more.txt") != "more\n" {
				t.Error("the work did not arrive")
			}
		})
	}
	t.Run("not on its branch", func(t *testing.T) {
		tr := create(t, project(t), "claude")
		run(t, tr.Path, "switch", "-q", "--detach")
		put(t, tr.Path, "work.txt", "work\n")
		commitAll(t, tr.Path)
		put(t, tr.Path, "added.txt", "added\n")
		run(t, tr.Path, "add", "added.txt")
		_ = os.RemoveAll(tr.Path)
		if err := tr.Again(); err != nil {
			t.Fatal(err)
		}
		if c := changes(t, tr); list(c.Files) != "A added.txt|A work.txt" || tr.Loss().Commits != 1 {
			t.Errorf("%v, %v", c.Files, tr.Loss())
		}
	})
}

// Another project can stand where the copy's own one was.
func TestKnown(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	if err := tr.Known(); err != nil {
		t.Error(err)
	}
	other := tr
	other.Root = project(t)
	if err := other.Known(); !errors.Is(err, ErrUnknown) {
		t.Errorf("%v", err)
	}
	_ = os.RemoveAll(tr.Path)
	if err := other.Known(); err != nil {
		t.Errorf("there is no copy to ask about: %v", err)
	}
}

// Agents can make copies too, and they land beside those of Border-line.
func TestStrayOfAnAgent(t *testing.T) {
	t.Parallel()
	root := project(t)
	data := t.TempDir()
	tr, err := Planned(root, strings.TrimSpace(run(t, root, "rev-parse", "HEAD")), data, session, "claude").Create()
	if err != nil {
		t.Fatal(err)
	}
	run(t, tr.Path, "worktree", "add", "-q", "../feature")
	put(t, tr.Path, "../feature/work.txt", "work\n")
	if got := Strays(data, "20261227-120000-zzzz", nil); len(got) != 0 {
		t.Errorf("of another session: %+v", got)
	}
	got := Strays(data, session, []Tree{tr})
	if len(got) != 1 || filepath.Base(got[0].Path) != "feature" {
		t.Fatalf("%+v", got)
	}
	if err := got[0].Remove(Loss{}); !isLoss(err) || !strings.Contains(err.Error(), "an agent made this folder") || strings.Contains(err.Error(), "fatal") {
		t.Errorf("%v", err)
	}
	if err := got[0].Remove(got[0].Loss()); err != nil || got[0].Exists() {
		t.Errorf("%v", err)
	}
	run(t, root, "rev-parse", "--verify", "refs/heads/feature")
}

// The repository of a submodule is in the one of the project around it.
func TestStrayOfASubmodule(t *testing.T) {
	t.Parallel()
	outer := project(t)
	run(t, outer, "submodule", "add", "-q", project(t), "part")
	root := filepath.Join(outer, "part")
	data := t.TempDir()
	tr, err := Planned(root, strings.TrimSpace(run(t, root, "rev-parse", "HEAD")), data, session, "claude").Create()
	if err != nil {
		t.Fatal(err)
	}
	got := Strays(data, "*", nil)
	if len(got) != 1 || got[0].Root != root {
		t.Fatalf("%+v", got)
	}
	if err := got[0].Remove(Loss{}); err != nil || tr.Exists() {
		t.Errorf("%v", err)
	}
}

// A home folder is never copied, whatever git holds of it or ignores there.
func TestTakesHomeWhateverGitHolds(t *testing.T) {
	const commit = "-c user.name=t -c user.email=t@localhost commit -q --allow-empty -m start"
	for name, c := range map[string]struct {
		ignore string
		git    []string
	}{
		"all staged":                   {git: []string{"add ."}},
		"a commit, then all staged":    {git: []string{commit, "add ."}},
		"everything committed":         {git: []string{"add .", commit}},
		"all but one file ignored":     {ignore: "*\n", git: []string{commit}},
		"nothing new, the key ignored": {ignore: ".ssh/\n", git: []string{"add .", commit}},
	} {
		home, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("HOME", home)
		put(t, home, ".ssh/id", "a key")
		put(t, home, ".gitignore", c.ignore)
		run(t, home, "init", "-q")
		for _, args := range c.git {
			run(t, home, strings.Fields(args)...)
		}
		if !TakesHome(home) {
			t.Errorf("%s: it is copied", name)
		}
	}
}

// The window asks before it makes a copy. Making one does not count on that,
// also not for a copy from before whose folder is gone.
func TestNoCopyOfTheHomeFolderIsMade(t *testing.T) {
	root := project(t, ".ssh/id", "a key")
	data := t.TempDir()
	base := strings.TrimSpace(run(t, root, "rev-parse", "HEAD"))
	old, err := Create(root, base, data, session, "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(old.Path); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	if err := old.Again(); err != ErrHome {
		t.Errorf("again: %v", err)
	}
	if _, err := Create(root, base, data, session, "b"); err != ErrHome {
		t.Errorf("a new one: %v", err)
	}
	for _, name := range []string{old.Path, filepath.Join(filepath.Dir(old.Path), "b")} {
		if _, err := os.Lstat(name); err == nil {
			t.Errorf("%s is there", name)
		}
	}
}

// A link of the project that leads into it by a full path leads into the copy there.
// So the agent does not change the person's files through it, and in the person's
// folder the link stays as they wrote it.
func TestFullPathLinkLeadsIntoTheCopy(t *testing.T) {
	t.Parallel()
	root := project(t, "shared/conf.txt", "original\n")
	// Also by another name of the project's folder, and to the whole of it.
	other := filepath.Join(t.TempDir(), "other-name")
	links := map[string]string{
		"web":        filepath.Join(root, "shared"),
		"deep/again": filepath.Join(other, "shared"),
		"top":        root,
		"out":        filepath.Dir(root),
	}
	if err := os.Symlink(root, other); err != nil {
		t.Fatal(err)
	}
	_ = os.Mkdir(filepath.Join(root, "deep"), 0o755)
	for name, to := range links {
		if err := os.Symlink(to, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	commitAll(t, root)
	as := func(dir string) {
		t.Helper()
		for name, to := range links {
			if got, err := os.Readlink(filepath.Join(dir, name)); got != to {
				t.Errorf("%s leads to %q, %v, want %q", name, got, err, to)
			}
		}
	}
	// write writes through all of them, and the person's files must not notice.
	write := func(tr Tree) {
		t.Helper()
		for _, name := range []string{"web/conf.txt", "deep/again/conf.txt", "top/shared/conf.txt"} {
			put(t, tr.Path, name, "from the agent, through "+name+"\n")
			if got := get(t, root, "shared/conf.txt"); got != "original\n" {
				t.Fatalf("writing %s in the copy made the person's file %q", name, got)
			}
		}
	}
	tr := create(t, root, "claude")
	nothing := func(what string) {
		t.Helper()
		if c := changes(t, tr); !c.Empty() {
			t.Errorf("%s has the changes %q", what, c.Files)
		}
		if out := run(t, tr.Path, "status", "--short"); out != "" {
			t.Errorf("git says about %s: %s", what, out)
		}
		if l := tr.Loss(); l.Any() {
			t.Errorf("%s would lose %v", what, l.Error())
		}
	}
	nothing("a new copy")
	if to, _ := os.Readlink(filepath.Join(tr.Path, "out")); to != filepath.Dir(root) {
		t.Errorf("a link that leads out of the project leads to %q", to)
	}
	// What the agent's git does must not bring the person's paths back.
	for _, args := range [][]string{{"checkout", "--", "."}, {"reset", "--hard", "-q"}, {"stash", "-q"}} {
		run(t, tr.Path, args...)
		write(tr)
		run(t, tr.Path, "checkout", "--", ".")
	}
	write(tr)
	if got := list(changes(t, tr).Files); got != "M shared/conf.txt" {
		t.Errorf("the changes are %q", got)
	}
	tr = keep(t, tr)
	if got := get(t, root, "shared/conf.txt"); got != "from the agent, through top/shared/conf.txt\n" {
		t.Errorf("the person has %q", got)
	}
	as(root)

	// Another agent gets the work, and its links lead into its own copy.
	second := create(t, root, "codex")
	w, err := tr.Work()
	if err == nil {
		err = second.Give(w, all)
	}
	if err != nil {
		t.Fatal(err)
	}
	put(t, second.Path, "web/conf.txt", "from the second\n")
	if got := get(t, second.Path, "shared/conf.txt"); got != "from the second\n" {
		t.Errorf("the second copy has %q", got)
	}

	// A copy that is made again.
	if err := os.RemoveAll(tr.Path); err != nil {
		t.Fatal(err)
	}
	if err := tr.Again(); err != nil {
		t.Fatal(err)
	}
	put(t, tr.Path, "web/conf.txt", "again\n")
	put(t, tr.Path, "deep/again/more.txt", "again\n")
	if exists(root, "shared/more.txt") {
		t.Error("the copy that was made again writes into the person's folder")
	}
}

// A link that the agent makes by a full path into its own copy is one into the
// project there, because the copy goes away.
func TestFullPathLinkIntoTheCopy(t *testing.T) {
	t.Parallel()
	root := project(t, "src/a.txt", "alpha\n")
	tr := create(t, root, "claude")
	if err := os.Rename(filepath.Join(tr.Path, "src"), filepath.Join(tr.Path, "lib")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(tr.Path, "lib"), filepath.Join(tr.Path, "src")); err != nil {
		t.Fatal(err)
	}
	second := create(t, root, "codex")
	w, err := tr.Work()
	if err == nil {
		err = second.Give(w, all)
	}
	if err != nil {
		t.Fatal(err)
	}
	if to, _ := os.Readlink(filepath.Join(second.Path, "src")); to != filepath.Join(second.Path, "lib") {
		t.Errorf("in the second copy src leads to %q", to)
	}
	tr = keep(t, tr)
	if to, _ := os.Readlink(filepath.Join(root, "src")); to != filepath.Join(root, "lib") {
		t.Errorf("src leads to %q", to)
	}
	if left := tr.Missing(changes(t, tr).Files); len(left) != 0 {
		t.Errorf("after the keep %q are still missing", left)
	}
	undo(t, tr)
	if got := get(t, root, "src/a.txt"); got != "alpha\n" || exists(root, "lib") {
		t.Errorf("after the undo src/a.txt is %q", got)
	}
}

// A link that was turned is marked as one that git leaves alone. That is not a
// sparse checkout, so one that is taken out is taken out.
func TestTurnedLinkIsNotHidden(t *testing.T) {
	t.Parallel()
	root := project(t, "shared/conf.txt", "original\n")
	if err := os.Symlink(filepath.Join(root, "shared"), filepath.Join(root, "web")); err != nil {
		t.Fatal(err)
	}
	commitAll(t, root)
	first, second := create(t, root, "claude"), create(t, root, "codex")
	for _, tr := range []Tree{first, second} {
		if err := os.Remove(filepath.Join(tr.Path, "web")); err != nil {
			t.Fatal(err)
		}
	}
	w, err := first.Work()
	if err != nil {
		t.Fatal(err)
	}
	if _, left, err := w.Fitting(second.Path); err != nil || len(left) != 0 {
		t.Errorf("a sparse checkout is said to leave out %q, %v", left, err)
	}
}

// The turned links of a copy go along when Border-line's data folder gets another
// place.
func TestTurnedLinkAfterAMove(t *testing.T) {
	t.Parallel()
	root := project(t, "shared/conf.txt", "original\n")
	if err := os.Symlink(filepath.Join(root, "shared"), filepath.Join(root, "web")); err != nil {
		t.Fatal(err)
	}
	commitAll(t, root)
	base, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := filepath.EvalSymlinks(t.TempDir())
	tr, err := Create(root, base, data, session, "claude")
	if err != nil {
		t.Fatal(err)
	}
	now := data + "-moved"
	if err := os.Rename(data, now); err != nil {
		t.Fatal(err)
	}
	if tr, err = tr.In(now); err != nil {
		t.Fatal(err)
	}
	if c := changes(t, tr); !c.Empty() {
		t.Errorf("the moved copy has the changes %q", c.Files)
	}
	put(t, tr.Path, "web/conf.txt", "agent\n")
	if got := get(t, tr.Path, "shared/conf.txt"); got != "agent\n" || get(t, root, "shared/conf.txt") != "original\n" {
		t.Errorf("the copy has %q", got)
	}
}
