package worktree

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Give puts the work of another agent into this copy, as Put does, and returns
// the copy with a note of it. Without that note, a file that this agent puts
// back as it was before that work would look like one it never touched. When
// the person then kept the work of both, the first version would stay in their
// folder, and nobody would say so.
func (t Tree) Give(c Change) (Tree, error) {
	if c.Empty() {
		return t, nil
	}
	r, err := open(t.Root)
	if err != nil {
		return t, err
	}
	// Only that work, without what this agent has done itself.
	before := cmp.Or(t.Given, t.Base)
	theirs, err := r.commit(c.To, "The changes")
	if err != nil {
		return t, err
	}
	files, err := r.merge(c.From, before, theirs)
	if err != nil {
		return t, err
	}
	given, err := r.commit(files, "The work of other agents in this copy", before)
	if err != nil {
		return t, err
	}
	if _, err := r.do("", "update-ref", t.givenRef(), given); err != nil {
		return t, err
	}
	if err := Put(t.Path, c); err != nil {
		if t.Given == "" {
			_, _ = r.do("", "update-ref", "-d", t.givenRef())
		} else {
			_, _ = r.do("", "update-ref", t.givenRef(), t.Given)
		}
		return t, err
	}
	t.Given = given
	return t, nil
}

func (t Tree) givenRef() string {
	return strings.Replace(t.ref(), "/base/", "/given/", 1)
}

// start returns the commit that the work in this copy is compared with. That
// is Base. But the files that other agents' work changed count from that work
// on when the person's folder has it too: then what was taken back of it is a
// change, and what is still there is none.
func (t Tree) start() (string, error) {
	if t.Given == "" {
		return t.Base, nil
	}
	r, err := open(t.Root)
	if err != nil {
		return "", err
	}
	given, err := r.diff(t.Base, t.Given)
	if err != nil {
		return "", err
	}
	now, err := r.snapshot(t.Base)
	if err != nil {
		return "", err
	}
	files, err := r.asKept(now.tree, Change{From: t.Given, To: t.Base})
	if err != nil {
		return "", err
	}
	mine, err := r.commit(files, "The person's files", t.Base)
	if err != nil {
		return "", err
	}
	// Where putting that work into the folder changes nothing, it is there.
	merged, bad, err := r.mergeTree(t.Base, mine, t.Given)
	if err != nil {
		return "", err
	}
	lacks, err := r.diff(files, merged)
	if err != nil {
		return "", err
	}
	there := slices.DeleteFunc(given, func(d delta) bool {
		return slices.Contains(bad, d.path) || slices.ContainsFunc(lacks, func(l delta) bool { return l.path == d.path })
	})
	if len(there) == 0 {
		return t.Base, nil
	}
	fix := ""
	for _, d := range there {
		fix += d.new + " " + d.newID + "\t" + d.path + "\x00"
	}
	tmp, err := os.MkdirTemp("", stagingPrefix+"*") // staging takes away what a killed harness left
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	r = r.with("GIT_INDEX_FILE=" + filepath.Join(tmp, "index"))
	if _, err := r.do("", "read-tree", t.Base); err != nil {
		return "", err
	}
	if _, err := r.do(fix, "update-index", "-z", "--index-info"); err != nil {
		return "", err
	}
	tree, err := r.do("", "write-tree")
	if err != nil {
		return "", err
	}
	return r.commit(strings.TrimSpace(tree), "What both the project and the copy began with", t.Base)
}

// takenBack picks, from the files that differ from Given, those that other
// agents' work had changed and that are not in the list already, because this
// agent has put them back as they are in Base. The project may have that work.
func (t Tree) takenBack(r repo, differ, listed []string) ([]string, error) {
	given, err := r.diff(t.Base, t.Given)
	if err != nil {
		return nil, err
	}
	name := func(f string) string { _, path, _ := strings.Cut(f, " "); return path }
	has := map[string]bool{}
	for _, f := range listed {
		has[name(f)] = true
	}
	return t.Missing(slices.DeleteFunc(slices.Clone(differ), func(f string) bool {
		return has[name(f)] || !slices.ContainsFunc(given, func(d delta) bool { return d.path == name(f) })
	})), nil
}
