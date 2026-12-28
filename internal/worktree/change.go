package worktree

import (
	"bytes"
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Change is what an agent did in its copy.
type Change struct {
	Files []string // "M path", "A path", "D path", or "T path" when a file became a link
	Patch []byte   // the same, to read
	From  string   // the commit it is compared with
	To    string   // the exact files that were compared, as a git tree

	// These are not part of the change. Repos are folders that are git
	// repositories of their own and hold something, with a full path when git
	// keeps them in its own folder for the copy. Ignored are new files and
	// folders that git ignores, without those that tools rebuild. Unread are
	// folders that can't be read.
	Repos   []string
	Ignored []string
	Unread  []string

	root   string   // the project
	ends   []string // the copy's last commits at that moment
	deltas []delta  // Files, as git has them
}

// Empty reports whether no file changed.
func (c Change) Empty() bool { return len(c.Files) == 0 }

// Changes returns what is new since the last keep. It includes commits the
// agent made, edits it did not commit, and new files.
func (t Tree) Changes() (Change, error) { return t.since(t.Base) }

// Work returns everything since the copy was made.
func (t Tree) Work() (Change, error) { return t.since(cmp.Or(t.First, t.Base)) }

func (t Tree) since(from string) (Change, error) {
	r, err := t.open()
	if err != nil {
		return Change{}, err
	}
	c, err := t.compare(r, from)
	if err != nil || c.Empty() {
		return c, err
	}
	patch, err := r.ask("diff-tree", "-r", "-p", "--no-renames", "--no-ext-diff", "--no-textconv", "--no-color",
		"--src-prefix=a/", "--dst-prefix=b/", "--unified=3", "--inter-hunk-context=0", "--ignore-submodules=all", from, c.To)
	c.Patch = []byte(patch)
	return c, err
}

// compare looks at the copy as it is now. It leaves out the patch.
func (t Tree) compare(r repo, from string) (Change, error) {
	c := Change{From: from, root: t.Root}
	if err := r.whole(); err != nil {
		return c, err
	}
	// Read before the files, so a commit made meanwhile counts as new.
	var err error
	if c.ends, err = t.ends(r, true); err != nil {
		return c, err
	}
	s, err := r.snapshot(t.Base)
	if err != nil {
		return c, err
	}
	// It may have been deleted meanwhile, and be on its way again.
	if err := r.whole(); err != nil {
		return c, err
	}
	c.To, c.Repos, c.Ignored, c.Unread = s.tree, r.holding(s.nested), s.ignored, s.unread
	c.Repos = append(c.Repos, r.modules(c.Repos)...)
	if r.replaced() {
		c.Repos = append(c.Repos, ".git")
	}
	c.deltas, err = r.diff(from, s.tree)
	c.Files = named(c.deltas)
	return c, err
}

// named says each file as in Change.Files.
func named(ds []delta) (files []string) {
	for _, d := range ds {
		files = append(files, string(d.status)+" "+d.path)
	}
	return files
}

// whole gives an error for a copy that is not all there. The files it lacks
// were not deleted by the agent.
func (r repo) whole() error {
	if !isDir(r.dir) || lockedBy(r.gitDir) == unfinished {
		return errors.New("the copy is not complete")
	}
	return nil
}

// replaced reports whether the agent has put a repository of its own in the
// place of the .git file that belongs to the copy.
func (r repo) replaced() bool {
	if _, err := os.Lstat(filepath.Join(r.dir, ".git")); errors.Is(err, fs.ErrNotExist) {
		return false
	}
	want, err := os.Stat(r.gitDir)
	if err != nil {
		return true
	}
	is, err := os.Stat(gitFile(r.dir))
	return err != nil || !os.SameFile(want, is)
}

// holding returns those of the nested repositories that hold something.
func (r repo) holding(nested []string) []string {
	return slices.DeleteFunc(slices.Clone(nested), func(d string) bool { return !holds(filepath.Join(r.dir, d)) })
}

// modules returns the repositories that git keeps in its own folder for the
// copy: one for each submodule that the agent has fetched. It leaves out those
// that belong to one of the repositories in the copy. The others are of
// submodules that the agent has taken out again, and can hold its commits.
func (r repo) modules(inCopy []string) (found []string) {
	used := func(own string) bool {
		return slices.ContainsFunc(inCopy, func(d string) bool {
			x, errA := os.Stat(gitFile(filepath.Join(r.dir, d)))
			y, errB := os.Stat(own)
			return errA == nil && errB == nil && os.SameFile(x, y)
		})
	}
	_ = filepath.WalkDir(filepath.Join(r.gitDir, "modules"), func(p string, e fs.DirEntry, _ error) error {
		if _, lacks := os.Lstat(filepath.Join(p, "HEAD")); errors.Is(lacks, fs.ErrNotExist) || !e.IsDir() {
			return nil // one above them, because the name of a submodule can hold a slash
		}
		if !used(p) {
			found = append(found, p)
		}
		return fs.SkipDir
	})
	return found
}

// Kept notes that exactly this change has been brought back to the project.
// It returns the copy with its new starting point. Anything the agent did
// after the change was read still counts as new.
func (t Tree) Kept(c Change) (Tree, error) {
	r, err := open(t.Root)
	if err != nil {
		return t, err
	}
	// These commits don't count any more. Base among them keeps the whole chain
	// back to First.
	held := []string{t.Base}
	for _, end := range c.ends {
		ok, err := r.brought(c, end, held)
		if err != nil {
			return t, err
		}
		if ok {
			held = append(held, end)
		}
	}
	base, err := r.commit(c.To, "Brought back to the project", held...)
	if err != nil {
		return t, err
	}
	if _, err := r.do("", "update-ref", t.ref(), base); err != nil {
		return t, err
	}
	t.Base = base
	return t, nil
}

// Missing returns those of the changed files, named as in Change, that the
// project does not have like this yet. Work that was handed over can get there
// from another copy. So this is what a copy still holds for the person. When its
// folder is gone, nobody can compare them, and all count.
func (t Tree) Missing(files []string) []string {
	if !isDir(t.Path) {
		return files
	}
	return slices.DeleteFunc(slices.Clone(files), func(f string) bool {
		_, path, _ := strings.Cut(f, " ")
		return equal(filepath.Join(t.Root, path), filepath.Join(t.Path, path))
	})
}

// Waiting returns the same for the changes since the last keep, without storing
// anything in the project.
func (t Tree) Waiting() ([]string, error) {
	r, err := t.open()
	if err == nil {
		err = r.whole()
	}
	if err != nil {
		return nil, err
	}
	files, err := r.changed(t.Base)
	return t.Missing(files), err
}

// equal reports whether git would take two files for the same, or both are not
// there. Not knowing counts as a no.
func equal(a, b string) bool {
	x, errA := os.Lstat(a)
	y, errB := os.Lstat(b)
	if errA != nil || errB != nil {
		return errors.Is(errA, fs.ErrNotExist) && errors.Is(errB, fs.ErrNotExist)
	}
	const run = 0o100 // the only permission git knows
	switch {
	case x.Mode().Type() != y.Mode().Type():
		return false
	case x.Mode().Type() == fs.ModeSymlink:
		c, errA := os.Readlink(a)
		d, errB := os.Readlink(b)
		return errA == nil && errB == nil && c == d
	case !x.Mode().IsRegular(), x.Size() != y.Size(), x.Mode()&run != y.Mode()&run:
		return false
	}
	c, errA := os.ReadFile(a)
	d, errB := os.ReadFile(b)
	return errA == nil && errB == nil && bytes.Equal(c, d)
}

// brought reports whether there are commits that lead to this end and to no
// held one, and the change has all that was in them: each file as it was, or in
// a later version. A file that they added and took back again is in no change,
// so nobody has seen it.
func (r repo) brought(c Change, end string, held []string) (bool, error) {
	list, err := r.only([]string{end}, held)
	if err != nil || len(list) == 0 {
		return false, err
	}
	out, err := r.ask("ls-tree", "-r", "--object-only", c.To)
	if err != nil {
		return false, err
	}
	seen := map[string]bool{} // by git's id for a text, and by the name of a file
	for id := range strings.FieldsSeq(out) {
		seen[id] = true
	}
	for _, f := range c.Files {
		_, path, _ := strings.Cut(f, " ")
		seen[path] = true
	}
	ds, err := raw(r.do(strings.Join(list, "\n")+"\n", "diff-tree", "--stdin", "--root", "-m", "--no-commit-id",
		"-r", "-z", "--raw", "--no-abbrev", "--no-renames", "--ignore-submodules=all"))
	lost := func(d delta) bool { return d.new != absent && !seen[d.newID] && !seen[d.path] }
	return err == nil && !slices.ContainsFunc(ds, lost), err
}
