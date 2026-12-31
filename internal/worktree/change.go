package worktree

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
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
	// Links are the submodules that the agent has taken out, added, or moved to another
	// commit, with a letter as in Files. The project does not have them like that yet.
	// Those in Repos are not among them.
	Links []string
	// MovedFrom are files that go away although the person has changed them, because
	// the change renames them. What they changed goes into MovedTo. Only a change that
	// says what it would do in a folder has these, see Into.
	MovedFrom []string
	MovedTo   []string

	root   string   // the project
	ends   []string // the copy's last commits at that moment
	deltas []delta  // Files, as git has them
	back   bool     // it takes out what an earlier change put there
	like   string   // for a folder it goes into, see snapshot. Without one, From is
}

// Empty reports whether no file changed.
func (c Change) Empty() bool { return len(c.Files) == 0 }

// paths returns the names of the files, without the letters.
func (c Change) paths() []string {
	var list []string
	for _, f := range c.Files {
		_, p, _ := strings.Cut(f, " ")
		list = append(list, p)
	}
	return list
}

// Changes returns what is new since the last keep. It includes commits the
// agent made, edits it did not commit, and new files. Work of other agents that
// came into the copy is in it too, as far as the project does not have that.
func (t Tree) Changes() (Change, error) {
	r, err := t.open()
	if err != nil {
		return Change{}, err
	}
	if t, err = t.counts(r); err != nil {
		return Change{}, err
	}
	c, err := t.compare(r, t.Base)
	if err != nil {
		return c, err
	}
	return c, c.read(r)
}

// Without returns the change without some of its files. They stay as they are
// where it goes, and are still new in the copy it comes from.
func (c Change) Without(paths []string) (Change, error) {
	r, err := open(c.root)
	if err == nil {
		c, err = c.without(r, paths)
	}
	if err == nil {
		c.Patch = nil
		err = c.read(r)
	}
	return c, err
}

// Shown is the patch of nothing but these files, for a person who decides about
// them. text shows also those that git takes for no text.
//
// A file can become a folder, and then the change can't be without the one but with
// the other. So both sides hold nothing else than these files.
func (c Change) Shown(paths []string, text bool) ([]byte, error) {
	r, err := open(c.root)
	if err != nil {
		return nil, err
	}
	want := setOf(paths)
	var before, after strings.Builder
	for _, d := range c.deltas {
		if want[d.path] {
			before.WriteString(d.entry())
			after.WriteString(d.after())
		}
	}
	if before.Len() == 0 {
		return nil, nil
	}
	from, err := r.edited("", before.String())
	if err != nil {
		return nil, err
	}
	to, err := r.edited("", after.String())
	if err != nil {
		return nil, err
	}
	return r.patch(from, to, text)
}

func setOf(paths []string) map[string]bool {
	all := make(map[string]bool, len(paths))
	for _, p := range paths {
		all[p] = true
	}
	return all
}

func (c Change) without(r repo, paths []string) (Change, error) {
	out := setOf(paths)
	var stay strings.Builder
	for _, d := range c.deltas {
		if out[d.path] {
			stay.WriteString(d.entry())
		}
	}
	if stay.Len() == 0 {
		return c, nil
	}
	var err error
	if c.To, err = r.edited(c.To, stay.String()); err != nil {
		return c, err
	}
	return c, c.list(r)
}

// Paths returns the names of the files, without the letters.
func (c Change) Paths() []string { return c.paths() }

func (c Change) at(path string) delta {
	for _, d := range c.deltas {
		if d.path == path {
			return d
		}
	}
	return delta{}
}

// Version tells what a change does to a file from everything else it can do. What
// was there before belongs to it: a person who has seen what changes has not seen
// what was the same.
func (c Change) Version(path string) string {
	d := c.at(path)
	return d.old + " " + d.oldID + " " + d.new + " " + d.newID
}

// IsLink reports whether a file is a link after the change. Text is what it leads
// to then.
func (c Change) IsLink(path string) bool { return c.at(path).new == link }

// IsProgram reports whether a file can be run by its name after the change.
func (c Change) IsProgram(path string) bool { return c.at(path).new == program }

// Text returns a file as it is after the change, or nothing if it is not there.
func (c Change) Text(path string) ([]byte, error) {
	d := c.at(path)
	if d.new == "" || d.new == absent || d.new == ownRepo {
		return nil, nil
	}
	r, err := open(c.root)
	if err != nil {
		return nil, err
	}
	out, err := r.ask("cat-file", "blob", d.newID)
	return []byte(out), err
}

// Before returns a file as it was before the change, or nothing if it was not there.
func (c Change) Before(path string) ([]byte, error) {
	d := c.at(path)
	if d.old == "" || d.old == absent || d.old == ownRepo {
		return nil, nil
	}
	r, err := open(c.root)
	if err != nil {
		return nil, err
	}
	out, err := r.ask("cat-file", "blob", d.oldID)
	return append([]byte{}, out...), err
}

// Fitting returns the change without what can't get into a folder, and names that as in
// Files. A sparse checkout can leave files out of the folder that the change takes out of
// the project. git still has them there, and only git can take them out of that. What came
// in their place in the copy can't get there either. All that stays new in the copy.
func (c Change) Fitting(dir string) (Change, []string, error) {
	hidden, err := c.hidden(dir)
	if err != nil || len(hidden) == 0 {
		return c, nil, err
	}
	rest, err := c.Without(hidden)
	return rest, rest.lacks(c), err
}

func (c Change) hidden(dir string) ([]string, error) {
	r, err := listing(dir)
	if err != nil {
		return nil, err
	}
	return r.hidden(out(c.deltas))
}

// lacks returns the files of another change that this one doesn't have.
func (c Change) lacks(all Change) []string {
	return slices.DeleteFunc(slices.Clone(all.Files), func(f string) bool { return slices.Contains(c.Files, f) })
}

// out returns the files that go away.
func out(ds []delta) (paths []string) {
	for _, d := range ds {
		if d.new == absent {
			paths = append(paths, d.path)
		}
	}
	return paths
}

// list fills in the files.
func (c *Change) list(r repo) (err error) {
	c.deltas, err = r.diff(c.From, c.To)
	c.Files = named(c.deltas)
	return err
}

// read fills in the patch.
func (c *Change) read(r repo) (err error) {
	if !c.Empty() {
		c.Patch, err = r.patch(c.From, c.To, false)
	}
	return err
}

// patch is what changes between two trees. A .gitattributes in the project can say
// that git shall not show what is in a file. The person decides by this patch, so git
// reads it in a place that has none.
func (r repo) patch(from, to string, text bool) ([]byte, error) {
	r.dir = r.common
	r = r.with("GIT_DIR="+r.common, "GIT_WORK_TREE="+r.common, "GIT_INDEX_FILE="+filepath.Join(r.common, "no-index"))
	args := []string{"diff-tree", "-r", "-p", "--no-renames", "--no-ext-diff", "--no-textconv", "--no-color",
		"--src-prefix=a/", "--dst-prefix=b/", "--unified=3", "--inter-hunk-context=0", "--ignore-submodules=all"}
	if text {
		args = append(args, "--text")
	}
	out, err := r.ask(append(args, "--end-of-options", from, to)...)
	return []byte(out), err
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
	like, err := t.like(r)
	if err != nil {
		return c, err
	}
	s, err := r.snapshot(like)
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
	if c.Links, err = t.links(r, s.links, c.Repos); err != nil {
		return c, err
	}
	return c, c.list(r)
}

// links names those that the project does not have like this, without some folders.
func (t Tree) links(copy repo, ds []delta, without []string) ([]string, error) {
	if len(ds) == 0 {
		return nil, nil
	}
	r, err := open(t.Root)
	if err != nil {
		return nil, err
	}
	files, err := r.tracked()
	if err != nil {
		return nil, err
	}
	there := map[string]string{}
	for _, f := range files {
		if f.mode == ownRepo {
			there[f.path] = f.line
		}
	}
	// What the agent has from the person's own commits, after a merge, is not its work,
	// also when the project has gone on since.
	merged, err := r.lastMerged(copy)
	if err != nil {
		return nil, err
	}
	ds = slices.DeleteFunc(ds, func(d delta) bool {
		same := func(line string) bool {
			return d.new != ownRepo && line == "" || d.new == ownRepo && strings.HasPrefix(line, d.new+" "+d.newID+" ")
		}
		return slices.Contains(without, d.path) || same(there[d.path]) || merged != nil && same(merged[d.path])
	})
	return slices.Compact(slices.Sorted(slices.Values(named(ds)))), nil
}

// lastMerged returns the links to submodules, as git lists them, in the last commit that a
// copy has in common with the project, or nil if there is none.
func (r repo) lastMerged(copy repo) (map[string]string, error) {
	mine, err := r.resolve("HEAD")
	if err != nil || mine == "" {
		return nil, err
	}
	theirs, err := copy.resolve("HEAD")
	if err != nil || theirs == "" {
		return nil, err
	}
	common, err := r.ask("merge-base", mine, theirs)
	if code(err) == 1 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	all, err := r.ask("ls-tree", "-r", "-z", "--format=%(objectmode) %(objectname) 0%x09%(path)", strings.TrimSpace(common))
	links := map[string]string{}
	for line := range strings.SplitSeq(all, "\x00") {
		if _, path, ok := strings.Cut(line, "\t"); ok && strings.HasPrefix(line, ownRepo) {
			links[path] = line
		}
	}
	return links, err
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

// Missing returns those of the changed files, named as in Change, that the
// project does not have like this yet. Work that was handed over can get there
// from another copy. So this is what a copy still holds for the person. When its
// folder is gone, nobody can compare them, and all count.
func (t Tree) Missing(files []string) []string {
	if !isDir(t.Path) {
		return files
	}
	var gone []string // from both folders
	left := slices.DeleteFunc(slices.Clone(files), func(f string) bool {
		_, path, _ := strings.Cut(f, " ")
		same := equal(t.Root, t.Path, path)
		if _, err := lstat(t.Root, path); same && err != nil {
			gone = append(gone, path)
			return false
		}
		return same
	})
	if len(gone) == 0 {
		return left
	}
	hidden, err := repo{dir: t.Root}.hidden(gone)
	return slices.DeleteFunc(left, func(f string) bool {
		return err == nil && slices.Contains(gone, f[2:]) && !slices.Contains(hidden, f[2:])
	})
}

// Waiting returns those of the files that Changes lists and the project does
// not have like this, without storing the agent's files in the project.
func (t Tree) Waiting() ([]string, error) {
	r, err := t.open()
	if err == nil {
		err = r.whole()
	}
	if err != nil {
		return nil, err
	}
	if t, err = t.counts(r); err != nil {
		return nil, err
	}
	like, err := t.like(r)
	if err != nil {
		return nil, err
	}
	files, err := r.changed(t.Base, like)
	return t.Missing(files), err
}

// lstat is os.Lstat of a file in a folder, as git sees it: what is below a link is
// not in the folder, wherever the link leads.
func lstat(dir, path string) (fs.FileInfo, error) {
	for p := range parents(path) {
		if fi, err := os.Lstat(filepath.Join(dir, p)); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return nil, fs.ErrNotExist
		}
	}
	return os.Lstat(filepath.Join(dir, path))
}

// equal reports whether git would take a file for the same in the project and in a
// copy, or it is in neither. Not knowing counts as a no.
func equal(root, copy, path string) bool {
	x, errA := lstat(root, path)
	y, errB := lstat(copy, path)
	a, b := filepath.Join(root, path), filepath.Join(copy, path)
	if errA != nil || errB != nil {
		// There is also none where its folder is a file.
		none := func(err error) bool { return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) }
		return none(errA) && none(errB)
	}
	const run = 0o100 // the only permission git knows
	switch {
	case x.Mode().Type() != y.Mode().Type():
		return false
	case x.Mode().Type() == fs.ModeSymlink:
		c, errA := os.Readlink(a)
		d, errB := os.Readlink(b)
		in, ok := turned(c, root, copy)
		return errA == nil && errB == nil && (c == d || ok && in == d)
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
