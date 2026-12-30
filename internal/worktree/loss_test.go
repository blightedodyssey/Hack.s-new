package worktree

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestRemove(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "x.txt", "x\n")
	if err := tr.Remove(Loss{}); !isLoss(err) || err.Error() != "1 changed file" || !tr.Exists() {
		t.Fatalf("a copy with changes was removed: %v", err)
	}
	_ = os.Remove(filepath.Join(tr.Path, "x.txt"))
	run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "only a commit")
	if err := tr.Remove(Loss{}); !isLoss(err) || err.Error() != "1 commit" {
		t.Fatalf("a copy with a commit was removed: %v", err)
	}
	tr = keep(t, tr)
	if err := tr.Remove(Loss{}); err != nil || tr.Exists() {
		t.Fatalf("not removed: %v", err)
	}
	if out := run(t, root, "for-each-ref"); strings.Contains(out, "borderline") {
		t.Errorf("something was left behind:\n%s", out)
	}
	if out := run(t, root, "worktree", "list"); strings.Count(out, "\n") != 1 {
		t.Errorf("%s", out)
	}
	// Removing twice, or after the folder was deleted by hand, is fine.
	tr = create(t, root, "codex")
	_ = os.RemoveAll(tr.Path)
	for range 2 {
		if err := tr.Remove(Loss{}); err != nil {
			t.Error(err)
		}
	}
	// But commits on the branch must survive that.
	tr = create(t, root, "codex")
	run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "work")
	_ = os.RemoveAll(tr.Path)
	if err := tr.Remove(Loss{}); !isLoss(err) {
		t.Errorf("a branch with commits was deleted: %v", err)
	}
	if err := tr.Remove(tr.Loss()); err != nil {
		t.Error(err)
	}
	// With the project gone there is only the folder left to delete, also when
	// another folder has its name.
	for i, tr := range []Tree{create(t, root, "codex"), create(t, root, "antigravity")} {
		_ = os.RemoveAll(root + []string{"/.git", ""}[i])
		if err := tr.Remove(Loss{}); !isLoss(err) || !strings.Contains(err.Error(), "there is no git project in "+root+" any more") {
			t.Errorf("%v", err)
		}
		if err := tr.Remove(tr.Loss()); err != nil || tr.Exists() {
			t.Error(err)
		}
	}
}

// The person said yes to deleting what they were shown. An agent or its tools
// can go on working until then, and what came in since stays.
func TestRemoveOnlyWhatWasShown(t *testing.T) {
	t.Parallel()
	work := func(t *testing.T) Tree {
		root := project(t, ".gitignore", ".env\nnotes/\n", "b.txt", "b\n")
		tr := create(t, root, "claude")
		put(t, tr.Path, "a.txt", "one\n2\nthree\n")
		put(t, tr.Path, "new.txt", "new\n")
		put(t, tr.Path, "done.txt", "done\n")
		run(t, tr.Path, "add", "done.txt")
		run(t, tr.Path, "commit", "-qm", "work")
		put(t, tr.Path, ".env", "WORK=1\n")
		put(t, tr.Path, "notes/plan.md", "plan\n")
		run(t, tr.Path, "init", "-q", "web")
		put(t, tr.Path, "web/app.js", "app\n")
		return tr
	}
	for name, c := range map[string]struct {
		since func(t *testing.T, tr Tree)
		stays bool
	}{
		"nothing": {func(t *testing.T, tr Tree) {}, false},
		"less": {func(t *testing.T, tr Tree) {
			for _, n := range []string{"new.txt", ".env", "notes/plan.md", "web/app.js"} {
				_ = os.Remove(filepath.Join(tr.Path, n))
			}
			put(t, tr.Path, "a.txt", "one\ntwo\nthree\n")
		}, false},
		"another file":              {func(t *testing.T, tr Tree) { put(t, tr.Path, "late.txt", "late\n") }, true},
		"another edit":              {func(t *testing.T, tr Tree) { put(t, tr.Path, "a.txt", "one\n2\n333333\n") }, true},
		"a file was deleted":        {func(t *testing.T, tr Tree) { _ = os.Remove(filepath.Join(tr.Path, "b.txt")) }, true},
		"another commit":            {func(t *testing.T, tr Tree) { run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "late") }, true},
		"the commit was replaced":   {func(t *testing.T, tr Tree) { run(t, tr.Path, "commit", "-q", "--amend", "-m", "better") }, true},
		"another ignored file":      {func(t *testing.T, tr Tree) { put(t, tr.Path, "notes/late.md", "late\n") }, true},
		"an edit of an ignored one": {func(t *testing.T, tr Tree) { put(t, tr.Path, ".env", "WORK=12\n") }, true},
		"a file in a repository":    {func(t *testing.T, tr Tree) { put(t, tr.Path, "web/late.js", "late\n") }, true},
		"another repository":        {func(t *testing.T, tr Tree) { run(t, tr.Path, "init", "-q", "api"); put(t, tr.Path, "api/x", "x") }, true},
		"no way to look any more":   {func(t *testing.T, tr Tree) { put(t, tr.Root, ".git/worktrees/claude/index", "garbage") }, true},
	} {
		t.Run(name, func(t *testing.T) {
			tr := work(t)
			shown := tr.Loss()
			if len(shown.Files) != 3 || shown.Commits != 1 || list(shown.Repos) != "web" || list(shown.Ignored) != ".env|notes/" || shown.Err != nil {
				t.Fatalf("%+v", shown)
			}
			c.since(t, tr)
			if err := tr.Remove(shown); isLoss(err) != c.stays || tr.Exists() != c.stays {
				t.Errorf("%v, it exists: %v", err, tr.Exists())
			}
		})
	}
}

func TestLossSaysWhat(t *testing.T) {
	t.Parallel()
	for want, l := range map[string]Loss{
		"nothing":                            {},
		"1 commit":                           {Commits: 1},
		"3 changed files, 1 commit and .env": {Files: []string{"M a", "M b", "D c"}, Commits: 1, Ignored: []string{".env"}},
		"web (a git repository of its own), a, b, c and 2 more ignored files": {Repos: []string{"web"}, Ignored: strings.Split("abcde", "")},
		"a and b (can't be read)": {Ignored: []string{"a"}, Unread: []string{"b"}},
		"2 commits and something that could not be checked: git is not installed": {Commits: 2, Err: errorText("git is not installed")},
		// Names come from an agent, and this is also printed in the terminal.
		"a (a git repository of its own) and b": {Repos: []string{"a\x1b]52;c;x\a"}, Ignored: []string{"\u202eb\x1b[2K"}},
	} {
		if got := l.Error(); got != want || l.Any() != (want != "nothing") {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

type errorText string

func (e errorText) Error() string { return string(e) }

func TestIgnoredFilesCount(t *testing.T) {
	t.Parallel()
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
	if err := tr.Remove(Loss{}); !isLoss(err) || err.Error() != ".env, notes/ and used/plan.local.md" || !tr.Exists() {
		t.Errorf("%v", err)
	}
}

// A folder can have the name of one that tools make, and be the project's own.
func TestIgnoredFilesBesideTheProjects(t *testing.T) {
	t.Parallel()
	root := project(t, "build/config.yml", "x\n", "dist/.gitkeep", "", "used/out/.gitignore", "*\n!.gitignore\n")
	put(t, root, ".gitignore", "build/*\n!build/config.yml\ndist/*\n!dist/.gitkeep\n")
	commitAll(t, root)
	tr := create(t, root, "claude")
	for _, n := range []string{"build/release.sh", "build/deep/x", "build/node_modules/a.js", "build/a.o", "dist/app.js", "used/out/app.js"} {
		put(t, tr.Path, n, "x\n")
	}
	if l := tr.Loss(); list(l.Ignored) != "build/deep/|build/release.sh" {
		t.Errorf("%v", l.Ignored)
	}
}

// What can't be read may be work. git goes on as if it was not there.
func TestFoldersThatCannotBeRead(t *testing.T) {
	t.Parallel()
	asOwner(t, func(t *testing.T) {
		root := project(t, "half/tracked", "x\n", "half/below/tracked", "x\n", "names only/tracked", "x\n", "build/config.yml", "x\n")
		put(t, root, ".gitignore", "notes/\nnode_modules/\nbuild/*\n!build/config.yml\n")
		commitAll(t, root)
		mine := filepath.Join(root, "mine/data")
		put(t, mine, "x", "x\n")
		_ = os.Chmod(mine, 0)
		defer os.Chmod(mine, 0o755)
		tr := create(t, root, "claude") // it is no reason to have no copies
		if repos, unread, err := NotCopied(root); len(repos) != 0 || list(unread) != "mine/data" || err != nil {
			t.Errorf("the copies lack %v and %v, %v", repos, unread, err)
		}
		if l := tr.Loss(); l.Any() {
			t.Errorf("%v", l)
		}
		put(t, tr.Path, "names only/tracked", "hours of work\n")
		_ = os.Chmod(filepath.Join(tr.Path, "names only"), 0o444)
		names := []string{"half", "new\nline", "notes/deep", "used/node_modules", "build/ours"}
		for _, n := range names {
			put(t, tr.Path, n+"/plan.txt", "hours of work\n")
		}
		put(t, tr.Path, "a.txt", "edited\n")
		for _, mode := range []os.FileMode{0, 0o300} {
			for _, n := range names {
				_ = os.Chmod(filepath.Join(tr.Path, n), mode)
			}
			if c := changes(t, tr); list(c.Files) != "M a.txt" || list(c.Unread) != "build/ours|half|names only|new\nline|notes/deep" {
				t.Errorf("%v: files %v, can't be read %v", mode, c.Files, c.Unread)
			}
			if err := tr.Remove(Loss{}); !isLoss(err) || !strings.HasPrefix(err.Error(), "1 changed file, build/ours (can't be read), ") || !tr.Exists() {
				t.Errorf("%v: %v", mode, err)
			}
		}
		if err := tr.Remove(tr.Loss()); err != nil || tr.Left() {
			t.Error(err)
		}
	})
}

// Every commit that would go away with the copy counts, wherever the agent is.
func TestCommitsCount(t *testing.T) {
	t.Parallel()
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
		{"threw it away", func(t *testing.T, root string, tr Tree) {
			work(t, tr)
			run(t, tr.Path, "reset", "-q", "--hard", "main")
		}, 1},
		{"left one for a new branch without a commit", func(t *testing.T, root string, tr Tree) {
			run(t, tr.Path, "switch", "-q", "--detach")
			work(t, tr)
			run(t, tr.Path, "switch", "-q", "--orphan", "pages")
		}, 1},
		{"left one for a new branch with a commit of its own", func(t *testing.T, root string, tr Tree) {
			run(t, tr.Path, "switch", "-q", "--detach")
			work(t, tr)
			run(t, tr.Path, "switch", "-q", "--orphan", "pages")
			run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "the first one there")
		}, 1},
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
			other := create(t, root, "codex")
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

// Somebody deleted the folder of a copy. git still has what the agent staged,
// and Again brings it back, so it is work.
func TestStagedWorkCounts(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "work.txt", "work\n")
	run(t, tr.Path, "add", "work.txt")
	_ = os.RemoveAll(tr.Path)
	if err := tr.Remove(Loss{}); !isLoss(err) || err.Error() != "1 changed file" {
		t.Fatalf("staged work was deleted: %v", err)
	}
	if missing := tr.Missing(tr.Loss().Files); list(missing) != "A work.txt" {
		t.Errorf("%v are not in the project yet", missing)
	}
	if err := tr.Again(); err != nil {
		t.Fatal(err)
	}
	put(t, tr.Path, "more.txt", "more\n")
	tr = keep(t, tr)
	// A keep leaves the staging area of the copy as it was.
	_ = os.RemoveAll(tr.Path)
	if l := tr.Loss(); l.Any() {
		t.Errorf("after the keep, %v would be lost", l)
	}
	if err := tr.Remove(tr.Loss()); err != nil {
		t.Error(err)
	}
}

// What is in the project too is not mentioned to the person. It can leave the
// project before the answer, and then only the copy has it.
func TestRemoveWhatHasLeftTheProject(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "new.txt", "work\n")
	put(t, root, "new.txt", "work\n")
	l := tr.Loss()
	if m := tr.Missing(l.Files); list(l.Files) != "A new.txt" || len(m) > 0 {
		t.Fatal(l.Files, m)
	}
	if err := os.Remove(filepath.Join(root, "new.txt")); err != nil {
		t.Fatal(err)
	}
	if err := tr.Remove(l); !isLoss(err) || !tr.Exists() {
		t.Errorf("deleted, and nobody was told: %v", err)
	}
	if err := tr.Remove(tr.Loss()); err != nil {
		t.Error(err)
	}
}

// git was told to keep no list of where a folder has been.
func TestCommitsCountWithoutReflog(t *testing.T) {
	t.Parallel()
	root := project(t)
	run(t, root, "config", "core.logAllRefUpdates", "false")
	made, again := create(t, root, "claude"), create(t, root, "codex")
	_ = os.RemoveAll(again.Path)
	run(t, root, "worktree", "prune")
	if err := again.Again(); err != nil {
		t.Fatal(err)
	}
	for _, tr := range []Tree{made, again} {
		run(t, tr.Path, "switch", "-q", "--detach")
		run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "work")
		run(t, tr.Path, "switch", "-q", tr.Branch)
		if l := tr.Loss(); l.Commits != 1 {
			t.Errorf("%s: %v, want 1 commit", tr.Branch, l)
		}
	}
}

func TestNotSureIsALoss(t *testing.T) {
	t.Parallel()
	root := project(t)
	for name, spoil := range map[string]func(*Tree){
		"no such commit": func(tr *Tree) {
			run(t, root, "update-ref", "-d", tr.ref()) // or that one is right
			tr.Base = strings.Repeat("0", 40)
		},
		"no commit":    func(tr *Tree) { tr.Base = "" },
		"not a copy":   func(tr *Tree) { run(t, root, "worktree", "remove", tr.Path); put(t, tr.Path, "x", "x") },
		"no project":   func(tr *Tree) { tr.Root = t.TempDir() },
		"broken index": func(tr *Tree) { put(t, root, ".git/worktrees/claude/index", "garbage") },
	} {
		tr := create(t, root, "claude")
		real := tr
		spoil(&tr)
		if l := tr.Loss(); l.Err == nil || !l.Any() {
			t.Errorf("%s: %+v", name, l)
		}
		if err := tr.Remove(Loss{}); !isLoss(err) || !tr.Exists() {
			t.Errorf("%s: removed, %v", name, err)
		}
		if err := real.Remove(real.Loss()); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The folder is gone, and with it git's knowledge of what is new.
func TestABranchStaysWhenNotSure(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "work")
	_ = os.RemoveAll(tr.Path)
	tr.Base = strings.Repeat("0", 40)
	if err := tr.Remove(Loss{}); !isLoss(err) {
		t.Errorf("%v", err)
	}
	run(t, root, "rev-parse", "--verify", "refs/heads/"+tr.Branch)
}

// A damaged session file must not delete a branch or a folder of the person.
func TestOnlyWhatBorderlineMade(t *testing.T) {
	t.Parallel()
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
		for _, shown := range []Loss{{}, bad.Loss()} {
			if err := bad.Remove(shown); err == nil {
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
	if err := tr.Remove(Loss{}); err != nil || tr.Exists() {
		t.Error(err)
	}
	run(t, root, "rev-parse", "--verify", "HEAD")
}

// Border-line can be stopped while it deletes a copy. What is left is no copy
// with deleted files, and the next one who comes along finishes the removal.
func TestRemovalThatWasCutOff(t *testing.T) {
	t.Parallel()
	root := project(t, "b.txt", "b\n")
	tr := create(t, root, "claude")
	put(t, tr.Path, "x.txt", "x\n")
	commitAll(t, tr.Path)
	data := strings.Split(tr.Path, "/worktrees/")[0]
	cut := func() {
		t.Helper()
		if err := tr.setAside(); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(filepath.Join(tr.aside(), "b.txt"))
		if tr.Exists() || !tr.Left() || tr.Loss().Any() {
			t.Errorf("exists %v, left %v, loss %v", tr.Exists(), tr.Left(), tr.Loss())
		}
		if c, err := tr.Changes(); err == nil || !c.Empty() {
			t.Errorf("%v %v", c.Files, err)
		}
	}
	cut()
	again, err := Create(root, tr.First, data, session, "claude")
	if err != nil || again != tr || get(t, tr.Path, "b.txt") != "b\n" || exists(tr.Path, "x.txt") || tr.Loss().Any() {
		t.Fatalf("not made again: %+v %v", again, err)
	}
	// Also when no session knows of it.
	cut()
	strays := Strays(data, "*", nil)
	if len(strays) != 1 || strays[0].Path != tr.Path || strays[0].Root != root {
		t.Fatalf("%+v", strays)
	}
	if err := strays[0].Remove(Loss{}); err != nil || tr.Left() || len(Strays(data, "*", nil)) != 0 {
		t.Errorf("not finished: %v", err)
	}
	if out := run(t, root, "for-each-ref"); strings.Contains(out, "borderline") {
		t.Errorf("left behind:\n%s", out)
	}
}

// Whoever looks while a copy is deleted sees all of it, or none.
func TestCopyIsNeverHalfThere(t *testing.T) {
	t.Parallel()
	var files []string
	for i := range 1000 {
		files = append(files, fmt.Sprintf("f%d.txt", i), "x")
	}
	tr := create(t, project(t, files...), "claude")
	all, _ := os.ReadDir(tr.Path)
	done := make(chan error)
	go func() { done <- tr.Remove(Loss{}) }()
	for {
		if now, _ := os.ReadDir(tr.Path); len(now) < len(all) && tr.Exists() {
			t.Errorf("a copy with %d of %d files", len(now), len(all))
			<-done
			return
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
			return
		default:
		}
	}
}

// The person has a second folder of this project on a drive that is not
// plugged in now.
func TestCopiesOfThePersonStay(t *testing.T) {
	t.Parallel()
	root := project(t)
	drive := filepath.Join(t.TempDir(), "drive")
	run(t, root, "worktree", "add", "-q", "--detach", drive)
	put(t, drive, "a.txt", "staged on the drive\n")
	run(t, drive, "add", "a.txt")
	if err := os.Rename(drive, drive+"-away"); err != nil {
		t.Fatal(err)
	}
	tr := create(t, root, "claude")
	for range 2 { // once when Border-line ends, once when it opens again
		if err := tr.Remove(Loss{}); err != nil {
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
	t.Parallel()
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
	if err := tr.Remove(Loss{}); err != nil {
		t.Error(err)
	}
}

// Tools leave folders behind that can't be written, such as Go's modules.
func TestRemoveReadOnlyFolders(t *testing.T) {
	t.Parallel()
	asOwner(t, func(t *testing.T) {
		root := project(t)
		tr := create(t, root, "claude")
		put(t, tr.Path, "build/mod/x", "x")
		_ = os.Chmod(filepath.Join(tr.Path, "build/mod"), 0o555)
		if err := tr.Remove(Loss{}); err != nil || tr.Exists() {
			t.Errorf("%v", err)
		}
	})
}

// A container that an agent ran can leave files of another user, which nobody
// but that user can delete. A disk in the copy is as stubborn, also for root.
func TestFilesThatCannotBeDeleted(t *testing.T) {
	t.Parallel()
	if !ownDisks(t) {
		return
	}
	root := project(t)
	tr := create(t, root, "claude")
	data := strings.Split(tr.Path, "/worktrees/")[0]
	stubborn := filepath.Join("node_modules", "x")
	for range 2 {
		put(t, tr.Path, "node_modules/x/y", "y")
		put(t, tr.Path, "mine.txt", "x")
		mount(t, filepath.Join(tr.Path, stubborn))
		if err := tr.Remove(tr.Loss()); err != nil || tr.Left() {
			t.Fatalf("%v, still there: %v", err, tr.Left())
		}
		if _, err := Create(root, tr.First, data, session, "claude"); err != nil || exists(tr.Path, "mine.txt") || tr.Loss().Any() {
			t.Fatalf("not made again: %v, %v", err, tr.Loss())
		}
	}
	if err := tr.Remove(Loss{}); err != nil {
		t.Fatal(err)
	}
	if got := Strays(data, "*", nil); len(got) != 0 {
		t.Errorf("they count as copies: %+v", got)
	}
	said := Rubbish(data, session)
	if len(said) != 2 || !strings.HasPrefix(said[0], "Some files of a deleted copy can't be deleted (device or resource busy). Nothing in them is needed any more: "+filepath.Dir(tr.Path)) {
		t.Errorf("%q", said)
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(tr.Path), "*", stubborn))
	for _, d := range left {
		if err := syscall.Unmount(d, 0); err != nil {
			t.Fatal(err)
		}
	}
	if said := Rubbish(data, "*"); len(left) != 2 || len(said) != 0 || exists(data, "worktrees/"+filepath.Base(filepath.Dir(filepath.Dir(tr.Path)))) {
		t.Errorf("%q, %q", left, said)
	}
}

// The person has to be able to look up what is deleted without a question.
func TestWhatToolsMakeAgainIsInTheSettings(t *testing.T) {
	doc, err := os.ReadFile("../../docs/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	_, part, _ := strings.Cut(string(doc), "\n## What goes with a copy\n")
	part, _, _ = strings.Cut(part, "\n## ")
	want := "- Folders: `" + strings.Join(madeFolders, "`, `") + "`\n- Files: `*" + strings.Join(madeEndings, "`, `*") + "`, `" + strings.Join(madeFiles, "`, `") + "`\n"
	if !strings.Contains(part, want) {
		t.Errorf("docs/settings.md has to say:\n%s", want)
	}
}

// What the agent has only staged is work too, also when the files are back as they
// were. It goes with the copy, so that takes a yes.
func TestOnlyStaged(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "staged work\n")
	put(t, tr.Path, "new.txt", "staged new file\n")
	run(t, tr.Path, "add", "a.txt", "new.txt")
	put(t, tr.Path, "a.txt", "one\ntwo\nthree\n")
	if err := os.Remove(filepath.Join(tr.Path, "new.txt")); err != nil {
		t.Fatal(err)
	}
	if c := changes(t, tr); !c.Empty() {
		t.Fatalf("the files have the changes %q", c.Files)
	}
	l := tr.Loss()
	if !l.Any() || l.Error() != "2 staged versions" {
		t.Errorf("it would lose %q", l.Error())
	}
	if err := tr.Remove(Loss{}); err == nil {
		t.Fatal("the copy was removed without a yes")
	}
	// A yes only holds for what was staged then.
	put(t, tr.Path, "more.txt", "staged later\n")
	run(t, tr.Path, "add", "more.txt")
	if err := os.Remove(filepath.Join(tr.Path, "more.txt")); err != nil {
		t.Fatal(err)
	}
	if err := tr.Remove(l); err == nil {
		t.Fatal("the yes held for what was staged after it")
	}
	if err := tr.Remove(tr.Loss()); err != nil {
		t.Fatal(err)
	}
}

// What was staged and then kept is in the project, and nothing is left to lose.
func TestStagedAndKept(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "staged and kept\n")
	run(t, tr.Path, "add", "a.txt")
	tr = keep(t, tr)
	if l := tr.Loss(); l.Any() {
		t.Errorf("it would lose %q", l.Error())
	}
}
