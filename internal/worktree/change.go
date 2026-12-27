package worktree

import (
	"cmp"
	"path/filepath"
	"slices"
)

// Change is what an agent did in its copy.
type Change struct {
	Files []string // "M path", "A path", "D path", or "T path" when a file became a link
	Patch []byte   // the same, to read
	From  string   // the commit it is compared with
	To    string   // the exact files that were compared, as a git tree

	// Repos and Ignored are not part of the change. Repos are folders that
	// are git repositories of their own and hold something. Ignored are new
	// files and folders that git ignores, without those that tools rebuild.
	Repos   []string
	Ignored []string

	root string // the project
	head string // the copy's last commit at that moment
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
	// Read before the files, so a commit made meanwhile counts as new.
	var err error
	if c.head, err = r.resolve("HEAD"); err != nil {
		return c, err
	}
	s, err := r.snapshot(t.Base)
	if err != nil {
		return c, err
	}
	c.To, c.Repos, c.Ignored = s.tree, r.holding(s.nested), s.ignored
	ds, err := r.diff(from, s.tree)
	for _, d := range ds {
		c.Files = append(c.Files, string(d.status)+" "+d.path)
	}
	return c, err
}

// holding returns those of the nested repositories that hold something.
func (r repo) holding(nested []string) []string {
	return slices.DeleteFunc(slices.Clone(nested), func(d string) bool { return !holds(filepath.Join(r.dir, d)) })
}

// Kept notes that exactly this change has been brought back to the project.
// It returns the copy with its new starting point. Anything the agent did
// after the change was read still counts as new.
func (t Tree) Kept(c Change) (Tree, error) {
	r, err := open(t.Root)
	if err != nil {
		return t, err
	}
	// Base as a parent keeps the whole chain back to First.
	base, err := r.commit(c.To, "Brought back to the project", t.Base, c.head)
	if err != nil {
		return t, err
	}
	if _, err := r.do("", "update-ref", t.ref(), base); err != nil {
		return t, err
	}
	t.Base = base
	return t, nil
}
