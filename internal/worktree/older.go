package worktree

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Older is a version of the project from before a copy was made.
type Older struct {
	ID    string // a commit
	Title string
	At    time.Time
}

// mostOlder is how far back anybody looks.
const mostOlder = 100_000

// Older returns the versions that the copy comes from, the newest first. That one is
// what the copy began with. Of a merge it follows the side that it went into.
func (t Tree) Older() ([]Older, error) {
	r, err := listing(t.Root)
	if err != nil {
		return nil, err
	}
	out, err := r.ask("log", "--first-parent", "--max-count="+strconv.Itoa(mostOlder), "-z", "--format=%H%x1f%ct%x1f%s", cmp.Or(t.First, t.Base), "--")
	if err != nil {
		return nil, err
	}
	var list []Older
	for l := range strings.SplitSeq(out, "\x00") {
		f := strings.SplitN(l, "\x1f", 3)
		if len(f) != 3 {
			continue
		}
		at, _ := strconv.ParseInt(f[1], 10, 64)
		list = append(list, Older{ID: strings.TrimSpace(f[0]), Title: f[2], At: time.Unix(at, 0)})
	}
	return list, nil
}

// step is the change from one version of the copy to another one, see Version.
func (t Tree) step(r repo, from, to string) (Change, error) {
	c := Change{To: to, root: t.Root}
	var err error
	if c.From, err = r.commit(from, "A version of a copy"); err != nil {
		return c, err
	}
	return c, c.list(r)
}

// Step returns the change from one version of the copy to another one, with the text.
func (t Tree) Step(from, to string) (Change, error) {
	r, err := listing(t.Root)
	if err != nil {
		return Change{}, err
	}
	c, err := t.step(r, from, to)
	if err == nil {
		err = c.read(r)
	}
	return c, err
}

// Added are the files that were not there before the change, and Others the ones that
// it has changed or taken away.
func (c Change) Added() (added, others []string) {
	for _, d := range c.deltas {
		if d.old == absent {
			added = append(added, d.path)
		} else {
			others = append(others, d.path)
		}
	}
	return added, others
}

// GoBack makes the files of the copy those of an earlier version, or of a commit. now is the one that
// they have to be until then. What git ignores stays as it is.
func (t Tree) GoBack(now, to string) error {
	is, err := t.Version()
	if err != nil {
		return err
	}
	r, err := open(t.Root)
	if err != nil {
		return err
	}
	out, err := r.ask("rev-parse", "--verify", to+"^{tree}") // to can be a commit
	if err != nil {
		return err
	}
	switch to = strings.TrimSpace(out); is {
	case to:
		return nil
	case now:
	default:
		return errors.New("the files of the copy have changed meanwhile")
	}
	counts, err := t.counts(r)
	if err != nil {
		return err
	}
	c, err := t.step(r, now, to)
	if err != nil {
		return err
	}
	if c.like, err = counts.like(r, c.From); err != nil {
		return err
	}
	if err := Put(t.Path, c); err != nil {
		return err
	}
	if is, err = t.Version(); err == nil && is != to {
		err = errors.New("the files of the copy are not as they were before")
	}
	return err
}

// Export writes an older version of the project into an empty folder, with what has
// changed from the version from to the version with on top. The folder is no git
// project, and has nothing that git ignores. Links that lead into the project by a
// full path lead into the folder.
func (t Tree) Export(id, from, with, dir string) error {
	r, err := t.open()
	if err != nil {
		return err
	}
	ds, err := r.diff(from, with)
	if err != nil {
		return err
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) > 0 {
		return errors.Join(err, fmt.Errorf("the folder %s is not empty", dir))
	}
	index := filepath.Join(dir, ".git") // the one name that no file in a tree can have
	r = r.with("GIT_INDEX_FILE="+index, "GIT_WORK_TREE="+dir)
	r.dir = dir
	if _, err := r.do("", "read-tree", id); err != nil {
		return err
	}
	var fix strings.Builder
	for _, d := range ds {
		fix.WriteString(d.after())
	}
	if fix.Len() > 0 {
		if _, err := r.do(fix.String(), "update-index", "-z", "--replace", "--index-info"); err != nil {
			return err
		}
	}
	if _, err := r.do("", "checkout-index", "--all"); err != nil {
		return err
	}
	if err := r.turnLinks(); err != nil {
		return err
	}
	return os.Remove(index)
}

// DeleteExport deletes such a folder with all in it, also what can't be written to.
func DeleteExport(dir string) error { return deleteAll(dir) }
