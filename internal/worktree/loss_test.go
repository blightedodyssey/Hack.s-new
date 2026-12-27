package worktree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemove(t *testing.T) {
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "x.txt", "x\n")
	if err := tr.Remove(false); !isLoss(err) || err.Error() != "1 changed file" || !tr.Exists() {
		t.Fatalf("a copy with changes was removed: %v", err)
	}
	_ = os.Remove(filepath.Join(tr.Path, "x.txt"))
	run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "only a commit")
	if err := tr.Remove(false); !isLoss(err) || err.Error() != "1 commit" {
		t.Fatalf("a copy with a commit was removed: %v", err)
	}
	tr = keep(t, tr)
	if err := tr.Remove(false); err != nil || tr.Exists() {
		t.Fatalf("not removed: %v", err)
	}
	if out := run(t, root, "for-each-ref"); strings.Contains(out, "harness") {
		t.Errorf("something was left behind:\n%s", out)
	}
	if out := run(t, root, "worktree", "list"); strings.Count(out, "\n") != 1 {
		t.Errorf("%s", out)
	}
	// Removing twice, or after the folder was deleted by hand, is fine.
	tr = create(t, root, "chatgpt")
	_ = os.RemoveAll(tr.Path)
	for range 2 {
		if err := tr.Remove(false); err != nil {
			t.Error(err)
		}
	}
	// But commits on the branch must survive that.
	tr = create(t, root, "chatgpt")
	run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "work")
	_ = os.RemoveAll(tr.Path)
	if err := tr.Remove(false); !isLoss(err) {
		t.Errorf("a branch with commits was deleted: %v", err)
	}
	if err := tr.Remove(true); err != nil {
		t.Error(err)
	}
	// With the project gone there is only the folder left to delete.
	tr = create(t, root, "chatgpt")
	_ = os.RemoveAll(root)
	if err := tr.Remove(false); !isLoss(err) {
		t.Errorf("%v", err)
	}
	if err := tr.Remove(true); err != nil || tr.Exists() {
		t.Error(err)
	}
}

func TestLossSaysWhat(t *testing.T) {
	for want, l := range map[string]Loss{
		"nothing":                            {},
		"1 commit":                           {Commits: 1},
		"3 changed files, 1 commit and .env": {Files: []string{"M a", "M b", "D c"}, Commits: 1, Ignored: []string{".env"}},
		"web (a git repository of its own), a, b, c and 2 more ignored files":     {Repos: []string{"web"}, Ignored: strings.Split("abcde", "")},
		"2 commits and something that could not be checked: git is not installed": {Commits: 2, Err: errorText("git is not installed")},
	} {
		if got := l.Error(); got != want || l.Any() != (want != "nothing") {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

type errorText string

func (e errorText) Error() string { return string(e) }

func TestIgnoredFilesCount(t *testing.T) {
	root := project(t, "used/x", "x", "forced.log", "x")
	put(t, root, ".gitignore", "build/\nnode_modules/\n__pycache__/\n*.pyc\n.env\nnotes/\n*.local.md\n*.log\nempty/\n")
	run(t, root, "add", "-f", "forced.log")
	commitAll(t, root)
	tr := create(t, root, "claude")
	for _, n := range []string{"build/out", "node_modules/a/index.js", "used/node_modules/b.js", "used/__pycache__/x.pyc", "x.pyc"} {
		put(t, tr.Path, n, "a tool makes this again\n")
	}
	_ = os.MkdirAll(filepath.Join(tr.Path, "empty"), 0o755)
	if l := tr.Loss(); l.Any() {
		t.Errorf("what tools make again counts as work: %v", l)
	}
	put(t, tr.Path, ".env", "WORK=1\n")
	put(t, tr.Path, "notes/plan.md", "hours of work\n")
	put(t, tr.Path, "used/plan.local.md", "hours of work\n")
	c := changes(t, tr)
	if !c.Empty() || list(c.Ignored) != ".env|notes/|used/plan.local.md" {
		t.Errorf("%v %v", c.Files, c.Ignored)
	}
	if err := tr.Remove(false); !isLoss(err) || err.Error() != ".env, notes/ and used/plan.local.md" || !tr.Exists() {
		t.Errorf("%v", err)
	}
}

// Every commit that would go away with the copy counts, wherever the agent is.
func TestCommitsCount(t *testing.T) {
	work := func(t *testing.T, tr Tree) {
		put(t, tr.Path, "work.txt", "work\n")
		commitAll(t, tr.Path)
	}
	for _, c := range []struct {
		name string
		do   func(t *testing.T, root string, tr Tree)
		want int
	}{
		{"nothing", func(t *testing.T, root string, tr Tree) {}, 0},
		{"left its branch", func(t *testing.T, root string, tr Tree) {
			work(t, tr)
			run(t, tr.Path, "switch", "-q", "-c", "other", "main")
		}, 1},
		{"left a commit on no branch", func(t *testing.T, root string, tr Tree) {
			run(t, tr.Path, "switch", "-q", "--detach")
			work(t, tr)
			run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "another")
			run(t, tr.Path, "switch", "-q", tr.Branch)
		}, 2},
		{"is on no branch", func(t *testing.T, root string, tr Tree) {
			run(t, tr.Path, "switch", "-q", "--detach")
			work(t, tr)
			_ = os.RemoveAll(tr.Path) // git still knows
		}, 1},
		{"was taken off git's list", func(t *testing.T, root string, tr Tree) {
			work(t, tr)
			_ = os.RemoveAll(tr.Path)
			run(t, root, "worktree", "prune")
		}, 1},
		{"is on a branch that stays", func(t *testing.T, root string, tr Tree) {
			run(t, tr.Path, "switch", "-q", "-c", "other")
			work(t, tr)
		}, 0},
		{"merged by the person", func(t *testing.T, root string, tr Tree) {
			work(t, tr)
			run(t, root, "merge", "-q", tr.Branch)
			run(t, tr.Path, "switch", "-q", "--detach", "main")
		}, 0},
		{"in another copy, which can go away too", func(t *testing.T, root string, tr Tree) {
			work(t, tr)
			other := create(t, root, "chatgpt")
			run(t, other.Path, "merge", "-q", tr.Branch)
			run(t, tr.Path, "reset", "-q", "--hard", tr.Branch)
			_ = os.Remove(filepath.Join(tr.Path, "work.txt"))
		}, 1},
		{"said better", func(t *testing.T, root string, tr Tree) {
			run(t, tr.Path, "switch", "-q", "-c", "other")
			work(t, tr)
			run(t, tr.Path, "commit", "-q", "--amend", "-m", "better")
		}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := project(t)
			tr := create(t, root, "claude")
			c.do(t, root, tr)
			if l := tr.Loss(); l.Commits != c.want || l.Err != nil {
				t.Errorf("%+v, want %d commits", l, c.want)
			}
		})
	}
}

func TestNotSureIsALoss(t *testing.T) {
	root := project(t)
	for name, spoil := range map[string]func(*Tree){
		"no such commit": func(tr *Tree) { tr.Base = strings.Repeat("0", 40) },
		"no commit":      func(tr *Tree) { tr.Base = "" },
		"not a copy":     func(tr *Tree) { run(t, root, "worktree", "remove", tr.Path); put(t, tr.Path, "x", "x") },
		"no project":     func(tr *Tree) { tr.Root = t.TempDir() },
		"broken index":   func(tr *Tree) { put(t, root, ".git/worktrees/claude/index", "garbage") },
	} {
		tr := create(t, root, "claude")
		real := tr
		spoil(&tr)
		if l := tr.Loss(); l.Err == nil || !l.Any() {
			t.Errorf("%s: %+v", name, l)
		}
		if err := tr.Remove(false); !isLoss(err) || !tr.Exists() {
			t.Errorf("%s: removed, %v", name, err)
		}
		if err := real.Remove(true); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The folder is gone, and with it git's knowledge of what is new.
func TestABranchStaysWhenNotSure(t *testing.T) {
	root := project(t)
	tr := create(t, root, "claude")
	run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "work")
	_ = os.RemoveAll(tr.Path)
	tr.Base = strings.Repeat("0", 40)
	if err := tr.Remove(false); !isLoss(err) {
		t.Errorf("%v", err)
	}
	run(t, root, "rev-parse", "--verify", "refs/heads/"+tr.Branch)
}

// A damaged session file must not delete a branch or a folder of the person.
func TestOnlyWhatHarnessMade(t *testing.T) {
	root := project(t, "docs/x", "x")
	run(t, root, "switch", "-qc", "feature")
	run(t, root, "commit", "-q", "--allow-empty", "-m", "the person's work")
	run(t, root, "switch", "-q", "main")
	mine := filepath.Join(t.TempDir(), "my worktree")
	run(t, root, "worktree", "add", "-q", "-b", "mine", mine)
	tr := create(t, root, "claude")
	for _, bad := range []Tree{
		{Root: root, Path: tr.Path, Branch: "feature", Base: tr.Base},
		{Root: root, Path: tr.Path, Branch: "feature", Base: "nonsense"},
		{Root: root, Path: filepath.Join(filepath.Dir(tr.Path), "gone"), Branch: "feature"},
		{Root: root, Path: filepath.Join(root, "docs"), Branch: tr.Branch, Base: tr.Base},
		{Root: root, Path: mine, Branch: "mine", Base: tr.Base},
		{Root: root, Path: tr.Path + "/../../../../../x/worktrees/p/" + session + "/claude", Branch: tr.Branch},
		{Root: root, Path: "", Branch: tr.Branch},
		{},
	} {
		for _, force := range []bool{false, true} {
			if err := bad.Remove(force); err == nil {
				t.Errorf("%+v was removed", bad)
			}
		}
	}
	for _, n := range []string{"docs/x", "a.txt"} {
		if !exists(root, n) {
			t.Errorf("%s is gone", n)
		}
	}
	if out := run(t, root, "branch"); !strings.Contains(out, "feature") || !strings.Contains(out, "mine") || !exists(mine, "a.txt") {
		t.Errorf("%s", out)
	}
	// The person looks at the agent's branch in their own folder.
	run(t, tr.Path, "switch", "-q", "--detach")
	run(t, root, "switch", "-q", tr.Branch)
	if err := tr.Remove(false); err != nil || tr.Exists() {
		t.Error(err)
	}
	run(t, root, "rev-parse", "--verify", "HEAD")
}

// The person has a second folder of this project on a drive that is not
// plugged in now.
func TestCopiesOfThePersonStay(t *testing.T) {
	root := project(t)
	drive := filepath.Join(t.TempDir(), "drive")
	run(t, root, "worktree", "add", "-q", "--detach", drive)
	put(t, drive, "a.txt", "staged on the drive\n")
	run(t, drive, "add", "a.txt")
	if err := os.Rename(drive, drive+"-away"); err != nil {
		t.Fatal(err)
	}
	tr := create(t, root, "claude")
	for range 2 { // once when harness ends, once when it opens again
		if err := tr.Remove(false); err != nil {
			t.Error(err)
		}
	}
	if err := os.Rename(drive+"-away", drive); err != nil {
		t.Fatal(err)
	}
	if out := run(t, drive, "status", "--porcelain"); out != "M  a.txt\n" {
		t.Errorf("%s", out)
	}
}

// The commits that a keep needs stay, whatever the agent and git do.
func TestCleanUpByGit(t *testing.T) {
	root := project(t)
	put(t, root, "a.txt", "the person's edit\n")
	tr := create(t, root, "claude")
	collect := func() {
		run(t, root, "reflog", "expire", "--expire=now", "--expire-unreachable=now", "--all")
		run(t, root, "gc", "-q", "--prune=now")
	}
	for _, n := range []string{"b.txt", "c.txt"} {
		put(t, tr.Path, n, "work\n")
		run(t, tr.Path, "add", "-A")
		run(t, tr.Path, "commit", "-q", "--amend", "-m", "the agent rewrites its branch")
		collect()
		tr = keep(t, tr)
		collect()
	}
	if c, err := tr.Work(); err != nil || list(c.Files) != "A b.txt|A c.txt" {
		t.Errorf("%v %v", c.Files, err)
	}
	if err := tr.Remove(false); err != nil {
		t.Error(err)
	}
}

// Tools leave folders behind that can't be written, such as Go's modules.
func TestRemoveReadOnlyFolders(t *testing.T) {
	asOwner(t, func(t *testing.T) {
		root := project(t)
		tr := create(t, root, "claude")
		put(t, tr.Path, "build/mod/x", "x")
		_ = os.Chmod(filepath.Join(tr.Path, "build/mod"), 0o555)
		if err := tr.Remove(false); err != nil || tr.Exists() {
			t.Errorf("%v", err)
		}
	})
}
