package worktree

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Work that goes from one copy to another
//
// Each copy counts from a starting point, see Tree.Base. When an agent gets work
// of another one, and the person keeps that from the other one, it is in the
// project. From then on it is not new in this copy either, and when this agent
// takes a part of it out again, that is a change to offer.
//
// So each copy remembers what it had: its files at each moment when work went to
// another copy or came from one. After a keep, the starting points of the other
// copies move on by what they had and the project has now. Only contents decide,
// line by line, and never who did what in which order. What does not match
// exactly counts as new, which is always safe: the person sees it, and it is not
// deleted without a question.

// The refs of a copy.
//
//	refs/borderline/base/SESSION/NAME  its starting point, and through that First
//	refs/borderline/had/SESSION/NAME   what it had, the newest first
//
// git's ref decides where a copy counts from, and not the session file. A keep of
// one copy can move all of them on, and the refs change together.
const (
	baseRefs = "refs/borderline/base/"
	hadRefs  = "refs/borderline/had/"
)

// name is that of the session and that of the agent.
func (t Tree) name() string {
	_, name, _ := strings.Cut(t.Branch, "/")
	return name
}

// ref protects the starting point from git's clean-up. It must not end like the
// branch, or git takes one for the other.
func (t Tree) ref() string { return baseRefs + t.name() }

func (t Tree) hadRef() string { return hadRefs + t.name() }

// refs is a list of refs to change, all of them or none. An empty id deletes one.
type refs map[string]string

func (r repo) update(list refs) error {
	text := ""
	for name, id := range list {
		if id == "" {
			text += "delete " + name + "\n"
		} else {
			text += "update " + name + " " + id + "\n"
		}
	}
	if text == "" {
		return nil
	}
	_, err := r.do(text, "update-ref", "--stdin")
	return err
}

// noting is held while anything here is read to be changed, and while a keep or an
// undo moves files. No other window has the copies of this session.
var noting sync.Mutex

// counts returns the copy with the starting point that git has for it.
func (t Tree) counts(r repo) (Tree, error) {
	id, err := r.resolve(t.ref())
	if id != "" {
		t.Base = id
	}
	return t, err
}

// had returns what the copy had, the oldest first.
func (t Tree) had(r repo) ([]moment, error) {
	id, err := r.resolve(t.hadRef())
	if err != nil {
		return nil, err
	}
	if id == "" { // a session of the first versions
		return []moment{{files: cmp.Or(t.First, t.Base)}}, nil
	}
	out, err := r.ask("log", "--first-parent", "--reverse", "--no-show-signature", "-z", "--format=%H %B", id, "--")
	if err != nil {
		return nil, err
	}
	var all []moment
	for about := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
		id, about, _ := strings.Cut(strings.TrimSpace(about), " ")
		at, given, _ := strings.Cut(strings.TrimPrefix(about, hadSaid), "\n\n"+wasGiven)
		m := moment{files: id}
		if m.at, err = strconv.ParseInt(at, 10, 64); err == nil && given != "" {
			m.given, err = strconv.ParseInt(given, 10, 64)
		}
		if err != nil {
			return nil, err
		}
		all = append(all, m)
	}
	return all, nil
}

// hadSaid is what the message of such a commit says, before the time. The time of
// a commit itself has only seconds.
const hadSaid = "What a copy had at "

// wasGiven comes below that when these files are what a hand-over made of those of
// the moment before. It is followed by the time when the other copy had that.
const wasGiven = "After a hand-over from "

// has makes a note of the files that the copy has now, for its ref.
func (t Tree) has(r repo, list ...moment) (string, error) {
	id, err := r.resolve(t.hadRef())
	if id == "" { // a session of the first versions
		list = append([]moment{{files: cmp.Or(t.First, t.Base)}}, list...)
	}
	if err != nil {
		return "", err
	}
	return r.note(id, list...)
}

// note adds such moments to those before. One without a time is now.
func (r repo) note(before string, list ...moment) (id string, err error) {
	id = before
	for _, m := range list {
		about := hadSaid + strconv.FormatInt(cmp.Or(m.at, time.Now().UnixNano()), 10)
		if m.given > 0 {
			about += "\n\n" + wasGiven + strconv.FormatInt(m.given, 10)
		}
		if id, err = r.commit(m.files, about, id); err != nil {
			return "", err
		}
	}
	return id, nil
}

// others returns the other copies of the session, as git knows them, without their
// folders. A window can know less of them, for example when it does not trust what
// its session file says about one.
func (t Tree) others(r repo) (list []Tree, err error) {
	session, _, _ := strings.Cut(t.name(), "/")
	out, err := r.ask("for-each-ref", "--format=%(refname)", hadRefs+session+"/")
	for ref := range strings.FieldsSeq(out) {
		x := Tree{Root: t.Root, Branch: "/" + strings.TrimPrefix(ref, hadRefs)}
		if x.name() == t.name() {
			continue
		}
		if x, err = x.counts(r); err != nil {
			return nil, err
		}
		if x.Base != "" {
			x.First = r.first(x.Base)
			list = append(list, x)
		}
	}
	return list, err
}

// move is what a keep changed about where a copy counts from.
type move struct {
	name string
	from string // the starting point before that
	had  string // the last moment that the copy had by then
	to   string // the starting point after it
}

// movesOn finds the starting points that move on after a keep of this copy. The
// project has more now of what the other copies of the session had, also those
// whose folder is gone.
//
// Only what the keep has changed there counts. What the person changes by hand
// must not lead to a change that nobody made.
func (t Tree) movesOn(r repo, w written) (moves []move, err error) {
	others, err := t.others(r)
	if err != nil {
		return nil, err
	}
	mine, err := t.had(r)
	if err != nil {
		return nil, err
	}
	for _, x := range others {
		had, err := x.had(r)
		if err != nil {
			return nil, err
		}
		out, err := r.starts(x)
		if err != nil {
			return nil, err
		}
		to, err := r.onTo(x.Base, givenBy(had, mine), w.then, w.was, out...)
		if err != nil {
			return nil, err
		}
		moves = append(moves, move{x.name(), x.Base, had[len(had)-1].files, to})
	}
	return moves, nil
}

// givenBy returns what a copy had, with the hand-overs marked that came from the
// copy which had by. What that one puts into the project can be something that it
// had taken back since. What another one puts there is no such second thought.
func givenBy(had, by []moment) []moment {
	had = slices.Clone(had)
	for i, m := range had {
		if !slices.ContainsFunc(by, func(b moment) bool { return b.at == m.given }) {
			had[i].given = 0
		}
	}
	return had
}

// onTo returns a starting point with what a copy had and the project has.
func (r repo) onTo(base string, had []moment, project, before string, out ...start) (string, error) {
	files, err := r.follow(base, had, before, project, "", out...)
	if err != nil {
		return "", err
	}
	return r.counting(files, moreIn, base)
}

// moreIn is the message of a starting point that has moved on without a keep of
// its own copy.
const moreIn = "More of this is in the project"

// first finds what a copy began with, from its starting point.
func (r repo) first(base string) string {
	if base == "" {
		return ""
	}
	args := []string{"log", "-1", "--first-parent", "--no-show-signature", "--format=%H", "--fixed-strings", "--invert-grep"}
	for _, ours := range []string{broughtBack, moreIn, leaves, madeAgain} {
		args = append(args, "--grep="+ours)
	}
	id, _ := r.ask(append(args, base, "--")...)
	return strings.TrimSpace(id)
}

// counting returns a commit with these files after a starting point, or that one
// when it has the same.
func (r repo) counting(files, about, base string) (string, error) {
	if ds, err := r.diff(base, files); err != nil || len(ds) == 0 {
		return base, err
	}
	return r.commit(files, about, base)
}

// like returns the files that a snapshot has to look at even if git ignores them:
// those of the starting point, those that ever came with the work of other agents,
// and those of more.
func (t Tree) like(r repo, more ...string) (string, error) {
	id, err := r.resolve(t.hadRef())
	if err != nil {
		return t.Base, err
	}
	var came []delta
	if id != "" {
		came, err = raw(r.ask("log", "-z", "--raw", "--no-abbrev", "--no-renames", "--ignore-submodules=all",
			"--diff-filter=A", "--first-parent", "--no-show-signature", "--format=", id, "--"))
	}
	for _, tree := range more {
		if err != nil {
			break
		}
		var ds []delta
		ds, err = r.diff(t.Base, tree)
		came = append(came, ds...)
	}
	came = slices.DeleteFunc(came, func(d delta) bool { return d.old != absent })
	if err != nil || len(came) == 0 {
		return t.Base, err
	}
	have, err := r.ask("ls-tree", "-r", "-z", "--name-only", t.Base)
	if err != nil {
		return t.Base, err
	}
	known := map[string]bool{}
	for f := range strings.SplitSeq(have, "\x00") {
		known[f] = true
	}
	var add strings.Builder
	for _, d := range came {
		if !known[d.path] {
			known[d.path] = true
			add.WriteString(d.after())
		}
	}
	if add.Len() == 0 {
		return t.Base, nil
	}
	return r.edited(t.Base, add.String())
}
