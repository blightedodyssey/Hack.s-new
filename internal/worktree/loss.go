package worktree

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// Loss is what would be gone for good if a copy were deleted.
type Loss struct {
	Files   []string // as in Change, since the last keep
	Commits int      // that no other branch holds
	Repos   []string // folders that are git repositories of their own
	Ignored []string // files and folders that git ignores
	Err     error    // set when not all of this could be found out
}

// Any reports whether something would be lost. Not knowing counts as a yes.
func (l Loss) Any() bool {
	return len(l.Files) > 0 || l.Commits > 0 || len(l.Repos) > 0 || len(l.Ignored) > 0 || l.Err != nil
}

// Error says what would be lost, such as "3 changed files, 1 commit and .env".
func (l Loss) Error() string {
	var parts []string
	count := func(n int, what string) {
		if n > 1 {
			what += "s"
		}
		if n > 0 {
			parts = append(parts, strconv.Itoa(n)+" "+what)
		}
	}
	names := func(list []string, about, more string) {
		const most = 3
		for _, n := range list[:min(most, len(list))] {
			parts = append(parts, n+about)
		}
		count(max(0, len(list)-most), more)
	}
	count(len(l.Files), "changed file")
	count(l.Commits, "commit")
	names(l.Repos, " (a git repository of its own)", "more such folder")
	names(l.Ignored, "", "more ignored file")
	if l.Err != nil {
		parts = append(parts, "something that could not be checked: "+l.Err.Error())
	}
	if len(parts) == 0 {
		return "nothing"
	}
	last := len(parts) - 1
	if last == 0 {
		return parts[0]
	}
	return strings.Join(parts[:last], ", ") + " and " + parts[last]
}

// Loss finds out what would be lost if the copy went away now.
func (t Tree) Loss() Loss {
	r, err := open(t.Root)
	if err != nil {
		return Loss{Err: err}
	}
	var l Loss
	c, err := r.copyAt(t.Path)
	known := err == nil
	switch {
	case known && lockedBy(c.gitDir) == unfinished:
		// git was stopped while it made this copy, so no agent has seen it.
	case known && isDir(t.Path):
		var change Change
		change, l.Err = t.compare(c, t.Base)
		l.Files, l.Repos, l.Ignored = change.Files, change.Repos, change.Ignored
	case isDir(t.Path):
		return Loss{Err: err}
	}
	if !known {
		c = r
	}
	// The copy's folder can be gone, and the folders above it.
	c = c.with("GIT_WORK_TREE=" + t.Root)
	c.dir = t.Root
	if l.Commits, err = t.commits(c, known); l.Err == nil {
		l.Err = err
	}
	return l
}

// commits counts the commits that would go away with the copy: on its branch,
// where it is now, and where it was before it switched to something else.
func (t Tree) commits(r repo, known bool) (int, error) {
	branch, err := r.resolve("refs/heads/" + t.Branch)
	if err != nil {
		return 0, err
	}
	ends := []string{branch}
	if known {
		head, err := r.resolve("HEAD")
		if err != nil {
			return 0, err
		}
		left, err := r.leftBehind()
		if err != nil {
			return 0, err
		}
		ends = append(append(ends, head), left...)
	}
	ends = slices.DeleteFunc(ends, func(id string) bool { return id == "" })
	if len(ends) == 0 {
		return 0, nil
	}
	args := append([]string{"rev-list", "--count"}, ends...)
	args = append(args, "--not", t.Base)
	// The branches of other copies can go away at the same moment.
	for _, p := range prefixes {
		args = append(args, "--exclude="+p+"/*")
	}
	args = append(args, "--branches", "--tags", "--remotes")
	out, err := r.ask(args...)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

// leftBehind returns the commits the copy was on before it switched to
// another branch or commit. Those on no branch are only in this list. What
// the agent itself replaced, by amending or a rebase, does not count.
func (r repo) leftBehind() ([]string, error) {
	// The newest comes first, so the line after a switch is where it was before.
	out, err := r.ask("log", "--walk-reflogs", "--no-show-signature", "--format=%H %gs", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	var ids []string
	switched := false
	for l := range strings.Lines(out) {
		id, what, _ := strings.Cut(l, " ")
		if switched {
			ids = append(ids, id)
		}
		switched = strings.HasPrefix(what, "checkout:")
	}
	return ids, nil
}

// Remove deletes the copy and its branch. Unless force is set it refuses when
// anything would be lost, and the error is the *Loss.
func (t Tree) Remove(force bool) error {
	if !t.made() {
		return fmt.Errorf("%s with the branch %q is not a copy that harness made, so it stays", t.Path, t.Branch)
	}
	if !force {
		if l := t.Loss(); l.Any() {
			return &l
		}
	}
	return t.discard()
}

// made reports whether the names are those that Planned gives. A damaged
// session file must not lead to deleting anything else.
func (t Tree) made() bool {
	parts := strings.Split(t.Path, "/")
	n := len(parts)
	if n < 5 || filepath.Clean(t.Path) != t.Path || !filepath.IsAbs(t.Path) || parts[n-4] != "worktrees" {
		return false
	}
	return slices.ContainsFunc(prefixes, func(p string) bool { return t.Branch == p+"/"+parts[n-2]+"/"+parts[n-1] })
}

// discard deletes the copy without another question.
func (t Tree) discard() error {
	r, err := open(t.Root)
	if err != nil && isDir(t.Root) {
		return err
	}
	if err != nil {
		// The project is gone, and its branches with it.
		return t.removeFolder()
	}
	c, err := r.copyAt(t.Path)
	known := err == nil
	if why := lockedBy(c.gitDir); known && why != "" && why != unfinished {
		return fmt.Errorf("the copy at %s was locked with git worktree lock: %s", t.Path, why)
	}
	if err := t.removeFolder(); err != nil {
		return err
	}
	if known {
		// Twice, because git locks a copy until it is finished. This takes out
		// only this one. git worktree prune would also take out copies of the
		// person that are on a drive that is not plugged in.
		if _, err := r.do("", "worktree", "remove", "--force", "--force", t.Path); err != nil {
			return err
		}
	}
	if _, err := r.do("", "update-ref", "-d", t.ref()); err != nil {
		return err
	}
	where, err := r.ask("for-each-ref", "--format=%(worktreepath)", "refs/heads/"+t.Branch)
	if err != nil || where != "\n" {
		// There is no such branch, or the person has it open somewhere.
		return err
	}
	_, err = r.do("", "branch", "-D", t.Branch)
	return err
}

// removeFolder deletes the copy's files, also when a tool has made some
// folders read-only.
func (t Tree) removeFolder() error {
	err := os.RemoveAll(t.Path)
	if err != nil {
		_ = filepath.WalkDir(t.Path, func(p string, d fs.DirEntry, _ error) error {
			if d != nil && d.IsDir() {
				_ = os.Chmod(p, 0o700)
			}
			return nil
		})
		err = os.RemoveAll(t.Path)
	}
	// The folders of the session and the project, when they are empty.
	defer hold(t.top(), syscall.LOCK_EX)()
	_ = os.Remove(filepath.Dir(t.Path))
	_ = os.Remove(filepath.Dir(filepath.Dir(t.Path)))
	return err
}
