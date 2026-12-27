package worktree

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
)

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
	if _, err := Root(empty); err != ErrNoCommit {
		t.Errorf("no commit: %v", err)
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

func TestPlannedIsWhatCreateMakes(t *testing.T) {
	for _, branch := range []string{"", "harness"} {
		root := project(t)
		if branch != "" {
			run(t, root, "branch", branch)
		}
		base, err := Start(root)
		if err != nil {
			t.Fatal(err)
		}
		// git follows links in the name of the folder, so harness has to.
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
		if err := tr.Remove(false); err != nil {
			t.Error(err)
		}
		if out := run(t, root, "for-each-ref", "refs/heads"); strings.Contains(out, session) || branch != "" && !strings.Contains(out, "refs/heads/harness\n") {
			t.Errorf("%s", out)
		}
	}
}

func TestCreateLeavesNothingBehind(t *testing.T) {
	root := project(t, "big.bin", strings.Repeat("x", 1<<20))
	run(t, root, "config", "filter.broken.clean", "cat")
	run(t, root, "config", "filter.broken.smudge", "false")
	run(t, root, "config", "filter.broken.required", "true")
	put(t, root, ".gitattributes", "*.bin filter=broken\n")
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
	run(t, root, "config", "filter.broken.smudge", "cat")
	if _, err := Create(root, base, data, session, "claude"); err != nil {
		t.Errorf("the next try does not work: %v", err)
	}
}

// git was killed while it made a copy. No agent may start in half a copy.
func TestHalfMadeCopy(t *testing.T) {
	root := project(t, "b.txt", "b\n")
	put(t, root, "mine.txt", "not committed\n")
	tr := create(t, root, "claude")
	put(t, root, ".git/worktrees/claude/locked", unfinished)
	_ = os.Remove(filepath.Join(tr.Path, "b.txt"))
	if tr.Exists() {
		t.Error("half a copy counts as a copy")
	}
	data := filepath.Join(tr.Path, "../../../..")
	again, err := Create(root, tr.Base, data, session, "claude")
	if err != nil || again.Path != tr.Path || get(t, again.Path, "b.txt") != "b\n" {
		t.Fatalf("%+v %v", again, err)
	}
	// A lock of the person holds, even after a yes.
	run(t, root, "worktree", "lock", "--reason", "don't touch", again.Path)
	if err := again.Remove(true); err == nil || !again.Exists() {
		t.Errorf("a locked copy was removed: %v", err)
	}
}

func TestSubmodulesAndOddNames(t *testing.T) {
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
	if err := tr.Remove(false); err != nil {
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
	if err := moved.Remove(true); err != nil {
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

func TestStrays(t *testing.T) {
	root := project(t)
	put(t, root, "mine.txt", "not committed\n")
	base, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	if got := Strays(data, nil); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	var trees []Tree
	for _, n := range []string{"claude", "chatgpt", "antigravity"} {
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

	got := Strays(data, trees[:1])
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if got[0].Path != forged || got[0].Root != "" || !got[0].Loss().Any() {
		t.Errorf("a folder that can't be trusted: %+v", got[0])
	}
	want := trees[1]
	want.First = ""
	if got[1] != want {
		t.Errorf("%+v, want %+v", got[1], want)
	}
	if l := got[1].Loss(); list(l.Files) != "A lost.txt" || l.Commits != 0 || l.Err != nil {
		t.Errorf("%+v", l)
	}
	for _, s := range got {
		if err := s.Remove(true); err != nil || s.Exists() {
			t.Errorf("%s: %v", s.Path, err)
		}
	}
	if got := Strays(data, nil); len(got) != 1 {
		t.Errorf("%+v", got)
	}
}

// Removing a copy also removes the folders above it when they are empty. A copy
// that is being made at that moment needs them.
func TestTheFolderStaysForTheNextCopy(t *testing.T) {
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
	go func() { done <- a.Remove(false) }()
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

// Three tiles make and remove their copies at the same time.
func TestAtTheSameTime(t *testing.T) {
	root := project(t)
	put(t, root, "mine.txt", "not committed\n")
	base, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	var wg sync.WaitGroup
	for _, n := range []string{"claude", "chatgpt", "antigravity"} {
		wg.Go(func() {
			for range 3 {
				tr, err := Create(root, base, data, session, n)
				if err == nil {
					err = tr.Remove(false)
				}
				if err != nil {
					t.Errorf("%s: %v", n, err)
				}
			}
		})
	}
	wg.Wait()
	if out := run(t, root, "for-each-ref") + run(t, root, "worktree", "list"); strings.Contains(out, "harness") {
		t.Errorf("left behind:\n%s", out)
	}
}

func isLoss(err error) bool {
	_, ok := errors.AsType[*Loss](err)
	return ok
}
