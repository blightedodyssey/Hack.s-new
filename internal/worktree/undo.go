package worktree

import (
	"cmp"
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
	// Goes is what an undo would do in the project's folder now, see Change.Into.
	Goes Change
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
	f, err := fit(l.root, l.Change)
	if l.Goes, err = f.goesOr(l.Change, err); err != nil {
		return Last{}, err // a conflict is said when the person says yes
	}
	if l.Steps, err = l.steps(r, l.Goes.From, l.Goes.To); err != nil {
		return Last{}, err
	}
	l.Steps = slices.DeleteFunc(l.Steps, func(s Step) bool { return !slices.Contains(l.who, s.Was) })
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
// project again, which has these files before and after that.
//
// If nothing else was kept or taken back since, each copy counts from where it did
// before the keep. So it offers what it did then. Otherwise the person has seen more
// since, and only what goes or comes back now is decided again: by where the copy
// counted from before the keep, and by what it had after that.
//
// When git does not have that, it goes by what the copy began with and ever had. When an
// older keep was taken back meanwhile, both count: too much is offered then, but nothing is
// lost.
//
// There are also steps for copies that nobody named, see others.
func (l Last) steps(r repo, before, after string) (steps []Step, err error) {
	who := slices.Clone(l.who)
	others, err := l.who[0].others(r)
	if err != nil {
		return nil, err
	}
	for _, x := range others {
		if !slices.ContainsFunc(who, func(t Tree) bool { return t.name() == x.name() }) {
			who = append(who, x)
		}
	}
	kept, err := l.who[0].had(r)
	if err != nil {
		return nil, err
	}
	moves, err := r.moves(l.keep)
	if err != nil {
		return nil, err
	}
	now, last := slices.Clone(who), true // nothing came after this keep
	stand := 0                           // how many copies count from there or from something after it
	for i := range now {
		if now[i], err = now[i].counts(r); err != nil {
			return nil, err
		}
		t := now[i]
		if m, ok := moves[t.name()]; ok {
			last = last && (t.Base == m.to || t.Base == m.from) // the latter without a ref
			ok, err := r.passed(t, m.to)
			if err != nil {
				return nil, err
			}
			if ok {
				stand++
			}
		} else {
			last = last && t.Base == t.First
		}
	}
	for i, t := range now {
		if i > 0 && (t.First == "" || t.Path != "" && !t.Left()) {
			continue // there is no telling, or it is gone for good
		}
		had, err := t.had(r)
		if err != nil {
			return nil, err
		}
		had = givenBy(had, kept)
		m, ever := moves[t.name()], had
		at := slices.IndexFunc(had, func(h moment) bool { return h.files == m.had }) // not if it was made again
		since := append([]moment{{files: m.from}}, had[at+1:]...)

		from, tree, began, again := t.Base, t.Base, t.First, false
		switch {
		case last && at >= 0:
			from, tree, had, began = m.from, m.from, since, ""
		case i == 0:
			// The keep before this one is the last then. What counted before it still
			// does, and what counted since then only if it is there.
			from = l.keep.before
			if again, err = r.madeAgain(l.keep.id, t.Base); err != nil {
				return nil, err
			}
			if tree = from; again {
				tree = t.First
			}
			if tree, err = r.follow(tree, []moment{{files: t.Base}}, "", after, ""); err != nil {
				return nil, err
			}
		case at >= 0:
			ok, err := r.passed(t, m.from)
			if err != nil {
				return nil, err
			}
			if ok {
				had, began = since, m.from
			}
		}
		if tree, err = r.follow(tree, had, before, after, began); err != nil {
			return nil, err
		}
		if i > 0 && at >= 0 && stand < len(moves) {
			// An older keep was taken back since, or a copy is gone. So something can count
			// for this one because another one had taken it out, while nobody is against it
			// any more.
			if tree, err = r.follow(tree, ever, before, after, t.First); err != nil {
				return nil, err
			}
		}
		// All that counted as in the project, and does it still?
		still, err := r.follow(t.First, []moment{{files: from}}, "", tree, "")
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
		about += "\n\n" + byUndo
		if again { // and the undo after this one has to know that too
			about += "\n\n" + madeAgain
		}
		lost := i == 0 || len(left) > 0 || from != t.Base
		if from, err = r.counting(tree, about, from); err != nil {
			return nil, err
		}
		if i > 0 && from == t.Base {
			continue
		}
		t.Base = from
		steps = append(steps, Step{who[i], t, lost})
	}
	return steps, nil
}

// moves returns what a keep did to where the copies count from, by their names.
// There are none for a keep of the first versions.
func (r repo) moves(k lastKeep) (map[string]move, error) {
	out, err := r.ask("log", "-1", "--no-show-signature", "--format=%b", k.was, "--")
	list, _ := strings.CutPrefix(strings.TrimSpace(out), movedOn+"\n")
	moves := map[string]move{}
	for l := range strings.Lines(list) {
		if f := append(strings.Fields(l), k.id); len(f) > 3 {
			moves[f[0]] = move{f[0], f[1], f[2], f[3]}
		}
	}
	return moves, err
}

// passed reports whether a copy has counted from there.
func (r repo) passed(t Tree, start string) (bool, error) {
	out, err := r.ask("log", "--first-parent", "--no-show-signature", "--format=%H", t.First+".."+t.Base, "--")
	return start == t.First || slices.Contains(strings.Fields(out), start), err
}

// madeAgain reports whether the folder was made again between two starting points.
// Then the copy may no longer have what it kept before the first of them.
func (r repo) madeAgain(from, to string) (bool, error) {
	out, err := r.ask("log", "-1", "--first-parent", "--fixed-strings", "--grep="+madeAgain, "--no-show-signature", "--format=%H", from+".."+to, "--")
	return out != "", err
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

// byUndo comes below the message of each one that an undo made. What it lost can
// also be something that the copy began with.
const byUndo = "Because of an undo"

// start is a starting point that a copy had.
type start struct {
	files  string
	undone bool // an undo led to the next one
}

// starts returns those of a copy, the oldest first, if an undo is among them.
func (r repo) starts(t Tree) ([]start, error) {
	some, err := r.saying(t, byUndo)
	if err != nil || len(some) == 0 {
		return nil, err
	}
	out, err := r.ask("log", "--first-parent", "--reverse", "--no-show-signature", "--format=%H", t.First+".."+t.Base, "--")
	list := []start{{files: t.First}}
	for id := range strings.FieldsSeq(out) {
		list[len(list)-1].undone = slices.Contains(some, id)
		list = append(list, start{files: id})
	}
	return list, err
}

// saying lists the starting points of a copy with these words in their messages.
func (r repo) saying(t Tree, words string) ([]string, error) {
	if t.First == "" || t.First == t.Base {
		return nil, nil
	}
	out, err := r.ask("log", "--first-parent", "--fixed-strings", "--grep="+words, "--no-show-signature", "--format=%H", t.First+".."+t.Base, "--")
	return strings.Fields(out), err
}

// outAgain lists the commits of a copy if an undo for another agent has taken
// some of its work out of the project, and no keep has brought that back since.
// To git they still lead to the starting point. These are all of its commits:
// a file can have had another name when it was committed.
func (r repo) outAgain(t Tree, ends []string) ([]string, error) {
	lost, err := r.saying(t, leaves)
	if err != nil {
		return nil, err
	}
	know := reader{repo: r}
	for _, id := range lost {
		left, err := r.diff(id, id+"^")
		if err != nil {
			return nil, err
		}
		since, err := r.diff(id, t.Base)
		if err != nil {
			return nil, err
		}
		back := make([]bool, len(left))
		err = know.all(len(left), func(i int) {
			was := left[i]
			now := version{was.old, was.oldID}
			if at := slices.IndexFunc(since, func(s delta) bool { return s.path == was.path }); at >= 0 {
				now = version{since[at].new, since[at].newID}
			}
			back[i] = know.back(version{was.old, was.oldID}, version{was.new, was.newID}, now)
		})
		if err != nil {
			return nil, err
		}
		if slices.Contains(back, false) {
			return r.only(ends, []string{t.First})
		}
	}
	return nil, nil
}

// edited returns a tree with other files in some places, as git update-index
// takes them. Without a tree it begins with none.
func (r repo) edited(tree, entries string) (string, error) {
	r, done, err := r.staging()
	if err != nil {
		return "", err
	}
	defer done()
	if _, err := r.do("", "read-tree", cmp.Or(tree, "--empty")); err != nil {
		return "", err
	}
	if _, err := r.do(entries, "update-index", "-z", "--replace", "--index-info"); err != nil {
		return "", err
	}
	// A project can lack files that are not in its folder, see lacks.
	out, err := r.do("", "write-tree", "--missing-ok")
	return strings.TrimSpace(out), err
}

// Undone is what an undo did.
type Undone struct {
	Files int    // how many files changed in the project. The others were like that already
	Trees []Tree // the copies of the steps, as they count from now on
}

// Undo takes the last keep out of the project again, in the same way as Put:
// what the person changed since then stays, and if that does not fit, nothing
// is written. The error is that of Put. allow is as with Keep.
//
// Before the files move, the copies get their old starting points back, here
// and, by the caller, in the session. If the computer stops in between, the
// work counts as new. The other way round the work would be in no project, but
// count as kept, and be deleted with the copy.
func (l Last) Undo(allow func(Change) error) (Undone, error) {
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
	if err == nil {
		err = f.ask(allow)
	}
	if err != nil {
		return Undone{Trees: was}, err
	}
	steps, err := l.steps(r, f.was, f.now)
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
