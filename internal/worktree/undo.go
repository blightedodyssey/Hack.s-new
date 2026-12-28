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
	// Steps are the copies that count from somewhere else after this. The first
	// is the one that was asked for. The others have some of the same work. It
	// leaves the project, so there it has to count as new again.
	Steps []Step
	// Newer lists those of the files that are not in the agent's copy as they
	// were kept, because it went on. That version is nowhere after this.
	Newer []string
	keep  lastKeep
	who   []Tree // all copies, with this one as the first
}

// Step is a copy before and after an undo.
type Step struct {
	Was, Now Tree
	New      bool // some of its work counts as new again
}

// lastKeep is the last keep as git has it, with ids of commits. They are empty
// when there is none to take back.
type lastKeep struct {
	id     string // the starting point it made
	before string // the starting point before it
	was    string // the project before it
	then   string // the project after it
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
	return lastKeep{id: f[0], before: f[2], was: was, then: then, at: time.Unix(sec, 0)}, nil
}

// CanUndo reports whether there is a keep to take back.
func (t Tree) CanUndo() bool {
	r, err := open(t.Root)
	if err != nil {
		return false
	}
	if t, err = t.counts(r); err != nil {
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
	now, err := t.counts(r)
	if err != nil {
		return Last{}, err
	}
	k, err := r.lastKeep(now)
	if err != nil || k.id == "" {
		return Last{}, err
	}
	l := Last{Change: Change{root: t.Root, back: true, From: k.then}, At: k.at, keep: k, who: append([]Tree{t}, others...)}
	if l.To, err = r.resolve(k.was + "^{tree}"); err != nil {
		return Last{}, err
	}
	if err := l.list(r); err != nil {
		return Last{}, err
	}
	project := l.To
	switch f, err := fit(l.root, l.Change); {
	case err == nil:
		project = f.now
	case !isConflict(err): // that one is said when the person says yes
		return Last{}, err
	}
	if l.Steps, err = l.steps(r, project); err != nil {
		return Last{}, err
	}
	if l.Newer, err = now.newer(r, k.id, l.paths()); err != nil {
		return Last{}, err
	}
	return l, l.read(r)
}

func isConflict(err error) bool {
	_, ok := errors.AsType[*Conflict](err)
	return ok
}

// steps finds out where the copies count from when this keep is out of the
// project again, which has these files then.
func (l Last) steps(r repo, project string) (steps []Step, err error) {
	for i, t := range l.who {
		now, err := t.counts(r)
		if err != nil {
			return nil, err
		}
		if i > 0 && (now.First == "" || now.First == now.Base || !t.Left()) {
			continue // nothing of it was kept, there is no telling, or it is gone for good
		}
		files, err := now.without(r, l, project)
		if err != nil {
			return nil, err
		}
		from := now.Base
		if i == 0 {
			from = l.keep.before // so the keep before this one is the last
		}
		// All that counted as in the project, and does it still?
		still, err := r.shared(t.First, []string{from}, []string{files}, scope{})
		if err != nil {
			return nil, err
		}
		left, err := r.diff(still, from)
		if err != nil {
			return nil, err
		}
		about := moreIn
		if len(left) > 0 {
			about = leaves
		}
		if from, err = r.counting(files, about, from); err != nil {
			return nil, err
		}
		if i > 0 && from == now.Base {
			continue
		}
		now.Base = from
		steps = append(steps, Step{t, now, i == 0 || len(left) > 0})
	}
	return steps, nil
}

// without returns the files a copy counts from after this. In those that the keep
// had changed, it begins again with what the copy began with, and adds what the
// project still has of the rest. So nothing counts as in the project that is not
// there, whoever had brought it.
func (t Tree) without(r repo, l Last, project string) (string, error) {
	files, err := r.replace(t.Base, t.First, l.paths())
	if err != nil {
		return "", err
	}
	// What was there before the keep and is not now was taken out by the person. It
	// must not be offered again.
	return r.shared(files, []string{t.Base}, []string{l.To, project}, scope{only: l.paths()})
}

// replace returns a tree with some files as they are in another one.
func (r repo) replace(tree, with string, files []string) (string, error) {
	ds, err := r.diff(tree, with)
	if err != nil {
		return "", err
	}
	fix := ""
	for _, d := range ds {
		if slices.Contains(files, d.path) {
			fix += d.after()
		}
	}
	if fix == "" {
		return tree, nil
	}
	return r.edited(tree, fix)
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
	var was []Tree
	for _, s := range l.Steps {
		was = append(was, s.Was)
	}
	if l.Empty() {
		return Undone{Trees: was}, nil
	}
	noting.Lock()
	defer noting.Unlock()
	r, err := open(l.root)
	if err != nil {
		return Undone{Trees: was}, err
	}
	if err := l.stillTrue(r); err != nil {
		return Undone{Trees: was}, err
	}
	f, err := fit(l.root, l.Change)
	if err != nil {
		return Undone{Trees: was}, err
	}
	steps, err := l.steps(r, f.now)
	if err != nil {
		return Undone{Trees: was}, err
	}
	before, after, now := refs{}, refs{}, slices.Clone(was)
	for _, s := range steps {
		old, err := s.Was.counts(r)
		if err != nil {
			return Undone{Trees: was}, err
		}
		before[old.ref()], after[old.ref()] = old.Base, s.Now.Base
		if i := slices.Index(was, s.Was); i >= 0 {
			now[i] = s.Now
		}
	}
	if err := r.update(after); err != nil {
		return Undone{Trees: was}, err
	}
	w, err := f.write()
	_, half := errors.AsType[Halfway](err)
	switch {
	case err == nil:
		return Undone{w.files, now}, nil
	case half || r.update(before) != nil:
		return Undone{Trees: now}, err // to count as new is always safe
	}
	return Undone{Trees: was}, err
}

// stillTrue makes sure that it is still the last keep, and that the copy still
// has what it had when the person was asked. The agent can go on meanwhile, and
// what it changed is in Newer only if that was before.
func (l Last) stillTrue(r repo) error {
	t, err := l.who[0].counts(r)
	if err != nil {
		return err
	}
	if k, err := r.lastKeep(t); err != nil {
		return err
	} else if k.id != l.keep.id {
		return errors.New("other changes were put into your folder or taken out meanwhile. Look at it again")
	}
	newer, err := t.newer(r, l.keep.id, l.paths())
	if err != nil {
		return err
	}
	newer = slices.DeleteFunc(newer, func(p string) bool { return slices.Contains(l.Newer, p) })
	if len(newer) > 0 {
		return fmt.Errorf("the agent has just changed %q in its copy. Look at it again", newer)
	}
	return nil
}
