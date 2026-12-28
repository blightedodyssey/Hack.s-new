package worktree

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Last is how to take back the last keep. Its change is the keep the other
// way round.
type Last struct {
	Change
	At time.Time // of the keep
	// Steps are the copies that count from an earlier starting point after
	// this. The first is the one that was asked for. The others are those of
	// agents that made some of the same changes. That was kept too, and it
	// leaves the project as well, so there it has to count as new again.
	Steps []Step
	// Newer lists those of the files that are not in the agent's copy as they
	// were kept, because it went on. That version is nowhere after this.
	Newer []string
	kept  string // the starting point with that version
}

// Step is a copy before and after an undo.
type Step struct{ Was, Now Tree }

// lastKeep is the last keep as git has it, with ids of commits. They are empty
// when there is none to take back.
type lastKeep struct {
	id     string // the starting point it made
	before string // the starting point before it
	was    string // the project before it
	then   string // the project after it
	given  string // the copy's Given before it
	at     time.Time
}

// lastKeep finds it. A keep does not count when all of it was in the project
// already.
func (r repo) lastKeep(t Tree) (k lastKeep, err error) {
	if t.First == "" {
		return k, nil // Base can be a commit of the person
	}
	// Each keep is a commit on top of the one before, down to First.
	out, err := r.ask("log", "-1", "--first-parent", "--fixed-strings", "--grep="+undoes, "--no-show-signature",
		"--format=%H %ct %P%n%b", t.First+".."+t.Base, "--")
	if err != nil {
		return k, err
	}
	about, text, _ := strings.Cut(strings.TrimSpace(out), "\n")
	text, more, _ := strings.Cut(text, "\n")
	was, ok := strings.CutPrefix(text, undoes)
	f := strings.Fields(about)
	if !ok || len(f) < 4 || !slices.Contains(f[3:], was) {
		return k, nil
	}
	sec, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil {
		return k, err
	}
	then, err := r.resolve(was + "^")
	if err != nil {
		return k, err
	}
	k = lastKeep{id: f[0], before: f[2], was: was, then: then, at: time.Unix(sec, 0)}
	if given, ok := strings.CutPrefix(more, took); ok && slices.Contains(f[3:], given) {
		k.given = given
	}
	return k, nil
}

// CanUndo reports whether there is a keep to take back.
func (t Tree) CanUndo() bool {
	r, err := open(t.Root)
	if err != nil {
		return false
	}
	k, err := r.lastKeep(t)
	return err == nil && k.id != ""
}

// Last returns the last keep, or an empty one when there is nothing to take
// back. After an Undo it is the keep before that. The others are the copies of
// the other agents.
func (t Tree) Last(others ...Tree) (Last, error) {
	r, err := open(t.Root)
	if err != nil {
		return Last{}, err
	}
	k, err := r.lastKeep(t)
	if err != nil || k.id == "" {
		return Last{}, err
	}
	l := Last{Change: Change{root: t.Root, back: true, From: k.then}, At: k.at}
	if l.To, err = r.resolve(k.was + "^{tree}"); err != nil {
		return Last{}, err
	}
	if err := l.list(r); err != nil {
		return Last{}, err
	}
	now, err := r.beforeKeep(t, k)
	if err != nil {
		return Last{}, err
	}
	l.Steps, l.kept = []Step{{t, now}}, k.id
	for _, x := range others {
		now, err := r.after(x, l.Change)
		if err != nil {
			return Last{}, err
		}
		if now != x {
			l.Steps = append(l.Steps, Step{x, now})
		}
	}
	if l.Newer, err = t.newer(r, k.id, l.paths()); err != nil {
		return Last{}, err
	}
	return l, l.read(r)
}

// newer returns those of the files that are not in the copy as they were in a
// starting point.
func (t Tree) newer(r repo, base string, files []string) ([]string, error) {
	if !t.Exists() {
		return files, nil
	}
	r, err := r.copyAt(t.Path)
	if err != nil {
		return nil, err
	}
	s, err := r.snapshot(t.Base)
	if err != nil {
		return nil, err
	}
	ds, err := r.diff(base, s.tree)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(files, func(p string) bool {
		return !slices.ContainsFunc(ds, func(d delta) bool { return d.path == p })
	}), nil
}

// beforeKeep returns a copy as it counts without its last keep. An undo for
// another agent can have changed the starting point since then, because some of
// the work left the project. That can be work of an earlier keep, and it is
// still not there. So in those files, all of the agent's work counts as new.
func (r repo) beforeKeep(t Tree, k lastKeep) (Tree, error) {
	since, err := r.diff(k.id, t.Base)
	if err != nil {
		return t, err
	}
	own, err := r.diff(t.First, k.before)
	if err != nil {
		return t, err
	}
	t.Base = k.before
	if t.Given == "" { // else more was put into the copy since then
		t.Given = k.given
	}
	fix := ""
	for _, d := range own {
		if slices.ContainsFunc(since, func(s delta) bool { return s.path == d.path }) {
			fix += d.entry()
		}
	}
	return r.fixed(t, fix)
}

// after returns a copy as it counts after a change has left the project that
// its agent may have made too. Its new starting point does not have those
// parts. What the copy had from its beginning is not the agent's work, so
// that stays in it.
func (r repo) after(t Tree, c Change) (Tree, error) {
	if t.First == "" || t.First == t.Base || !t.Left() {
		return t, nil // nothing of it was kept, there is no telling, or it is gone for good
	}
	own, err := r.diff(t.First, t.Base)
	if err != nil {
		return t, err
	}
	leaving := c.paths()
	shared := func(d delta) bool { return slices.Contains(leaving, d.path) }
	if !slices.ContainsFunc(own, shared) {
		return t, nil
	}
	// merge puts what changed between two commits into a third one, file by
	// file. Where that is not clear, all of the agent's work in the file has
	// to count as new, which is always safe.
	var unclear []string
	with := r.takesOut().set("merge.renames", "false")
	merge := func(from, into, to string) string {
		if err != nil {
			return ""
		}
		var tree, id string
		tree, err = with.merge(from, into, to)
		if c, ok := errors.AsType[*Conflict](err); ok {
			unclear, err = append(unclear, c.Files...), nil
		}
		if err == nil {
			id, err = r.commit(tree, "A step in between")
		}
		return id
	}
	to, err := r.commit(c.To, "The files before a keep")
	base, first := merge(c.From, t.Base, to), merge(c.From, t.First, to)
	fixed := merge(first, base, t.First)
	if err != nil {
		return t, err
	}
	sure, err := r.diff(fixed, t.Base)
	if err != nil {
		return t, err
	}
	fix := ""
	for _, d := range sure {
		if shared(d) && !slices.Contains(unclear, d.path) {
			fix += d.entry()
		}
	}
	for _, d := range own {
		if shared(d) && slices.Contains(unclear, d.path) {
			fix += d.entry()
		}
	}
	return r.fixed(t, fix)
}

// leaves is the message of a starting point that lost files because of an undo.
const leaves = "Some of this is out of the project again"

// outAgain lists the commits of a copy if an undo for another agent has taken
// some of its work out of the project, and no keep has brought that back since.
// To git they still lead to the starting point. These are all of its commits:
// a file can have had another name when it was committed.
func (r repo) outAgain(t Tree, ends []string) ([]string, error) {
	if t.First == "" || t.First == t.Base {
		return nil, nil
	}
	out, err := r.ask("log", "--first-parent", "--fixed-strings", "--grep="+leaves, "--no-show-signature", "--format=%H", t.First+".."+t.Base, "--")
	if err != nil {
		return nil, err
	}
	for id := range strings.FieldsSeq(out) {
		left, err := r.diff(id+"^", id)
		if err != nil {
			return nil, err
		}
		since, err := r.diff(id, t.Base)
		if err != nil {
			return nil, err
		}
		for _, d := range left {
			if !slices.ContainsFunc(since, func(s delta) bool { return s.path == d.path }) {
				return r.only(ends, []string{t.First})
			}
		}
	}
	return nil, nil
}

// fixed returns a copy that counts from other files in some places.
func (r repo) fixed(t Tree, fix string) (Tree, error) {
	if fix == "" {
		return t, nil
	}
	tree, err := r.edited(t.Base, fix)
	if err != nil {
		return t, err
	}
	t.Base, err = r.commit(tree, leaves, t.Base)
	return t, err
}

// edited returns a tree with other files in some places, as git update-index
// takes them.
func (r repo) edited(tree, entries string) (string, error) {
	r, done, err := r.staging()
	if err != nil {
		return "", err
	}
	defer done()
	if _, err := r.do("", "read-tree", tree); err != nil {
		return "", err
	}
	if _, err := r.do(entries, "update-index", "-z", "--replace", "--index-info"); err != nil {
		return "", err
	}
	out, err := r.do("", "write-tree")
	return strings.TrimSpace(out), err
}

// Undone is what an undo did.
type Undone struct {
	Files int    // how many files changed in the project. The others were like that already
	Trees []Tree // the copies of the steps, as they count from now on
}

// Undo takes the last keep out of the project again, in the same way as Put:
// what the person changed since then stays, and if that does not fit, nothing
// is written. The error is that of Put.
//
// Before the files move, the copies get their old starting points back, here
// and, by the caller, in the session. If the computer stops in between, the
// work counts as new. The other way round the work would be in no project, but
// count as kept, and be deleted with the copy.
func (l Last) Undo() (Undone, error) {
	var was, now []Tree
	for _, s := range l.Steps {
		was, now = append(was, s.Was), append(now, s.Now)
	}
	if l.Empty() {
		return Undone{Trees: was}, nil
	}
	r, err := open(l.root)
	if err == nil {
		err = l.stillTrue(r)
	}
	if err == nil {
		err = r.countFrom(now)
	}
	if err != nil {
		return Undone{Trees: was}, err
	}
	w, err := deliver(l.root, l.Change)
	_, half := errors.AsType[Halfway](err)
	switch {
	case err == nil:
		return Undone{w.files, now}, nil
	case half || r.countFrom(was) != nil:
		return Undone{Trees: now}, err // to count as new is always safe
	}
	return Undone{Trees: was}, err
}

// stillTrue makes sure that the copy still has what it had when the person was
// asked. The agent can go on meanwhile, and what it changed is in Newer only if
// that was before.
func (l Last) stillTrue(r repo) error {
	newer, err := l.Steps[0].Was.newer(r, l.kept, l.paths())
	if err != nil {
		return err
	}
	newer = slices.DeleteFunc(newer, func(p string) bool { return slices.Contains(l.Newer, p) })
	if len(newer) > 0 {
		return fmt.Errorf("the agent has just changed %q in its copy. Look at it again", newer)
	}
	return nil
}

// countFrom makes git protect the starting points of these copies, all of
// them or none.
func (r repo) countFrom(trees []Tree) error {
	list := ""
	for _, t := range trees {
		given := t.Given
		if given == "" {
			given = strings.Repeat("0", len(t.Base)) // git deletes it
		}
		list += "update " + t.ref() + " " + t.Base + "\nupdate " + t.givenRef() + " " + given + "\n"
	}
	_, err := r.do(list, "update-ref", "--stdin")
	return err
}
