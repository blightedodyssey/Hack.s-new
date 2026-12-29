package worktree

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// Loss is what would be gone for good if a copy were deleted.
type Loss struct {
	Files   []string // as in Change, since the last keep
	Commits int      // that no other branch holds
	Repos   []string // folders that are git repositories of their own
	Links   []string // submodules, as in Change
	Ignored []string // files and folders that git ignores
	Unread  []string // folders that can't be read
	Err     error    // set when not all of this could be found out

	// each names every single thing among these together with what is in it,
	// so that a later look can tell what is new.
	each map[string]bool
}

// Any reports whether something would be lost. Not knowing counts as a yes.
func (l Loss) Any() bool {
	return len(l.Files) > 0 || l.Commits > 0 || len(l.Repos) > 0 || len(l.Links) > 0 || len(l.Ignored) > 0 || len(l.Unread) > 0 || l.Err != nil
}

// more reports whether anything would be lost that is not in shown.
func (l Loss) more(shown Loss) bool {
	if l.Err != nil && shown.Err == nil {
		return true
	}
	for x := range l.each {
		if !shown.each[x] {
			return true
		}
	}
	return false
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
			parts = append(parts, textsafe.Line(n)+about)
		}
		count(max(0, len(list)-most), more)
	}
	count(len(l.Files), "changed file")
	count(l.Commits, "commit")
	count(len(l.Links), "changed submodule")
	names(l.Repos, " (a git repository of its own)", "more such folder")
	names(l.Ignored, "", "more ignored file")
	names(l.Unread, " (can't be read)", "more such folder")
	if l.Err != nil {
		parts = append(parts, "something that could not be checked: "+textsafe.Line(l.Err.Error()))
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
	if !isDir(t.Path) && isDir(t.aside()) {
		return Loss{} // the decision fell before its removal began
	}
	if t.Root == "" {
		return Loss{Err: errors.New("Border-line does not know which project it belongs to")}
	}
	r, err := open(t.Root)
	if err != nil {
		return Loss{Err: err}
	}
	if t.Base == "" {
		return Loss{Err: errors.New("an agent made this folder, not Border-line, so there is nothing to compare it with")}
	}
	if t, err = t.counts(r); err != nil {
		return Loss{Err: err}
	}
	l := Loss{each: map[string]bool{}}
	var deltas []delta
	c, err := r.copyAt(t.Path)
	known := err == nil
	switch {
	case known && lockedBy(c.gitDir) == unfinished && !c.hasIndex():
		// git was stopped while it made this copy, so no agent has seen it.
	case known && isDir(t.Path) && lockedBy(c.gitDir) != unfinished:
		var change Change
		change, l.Err = t.compare(c, t.Base)
		l.Files, l.Repos, l.Links, l.Ignored, l.Unread = change.Files, change.Repos, change.Links, change.Ignored, change.Unread
		deltas = change.deltas
	case known: // its folder is gone, or Again did not get to its end
		deltas, l.Err = c.from(t.Root).staged(t.Base)
		l.Files, l.Repos = named(deltas), c.modules(nil)
	case isDir(t.Path) || err != ErrUnknown:
		return Loss{Err: err}
	}
	for _, d := range deltas {
		l.each[d.new+" "+d.newID+" "+d.path] = true
	}
	// The person is told of these. Another file is in the project too, and is
	// new to them when it leaves that.
	for _, f := range t.Missing(l.Files) {
		l.each["only here: "+f] = true
	}
	for _, s := range l.Links {
		l.each["submodule: "+s] = true
	}
	for _, p := range slices.Concat(l.Repos, l.Ignored, l.Unread) {
		t.look(p, l.each)
	}
	if !known {
		c = r
	}
	commits, err := t.commits(c.from(t.Root), known)
	if l.Err == nil {
		l.Err = err
	}
	l.Commits = len(commits)
	for _, id := range commits {
		l.each[id] = true
	}
	if cut, err := t.cutOffs(r); err != nil || len(cut) > 0 {
		l.Err = cmp.Or(l.Err, err, errors.New("putting another agent's work into it was cut off, so files can be missing"))
	}
	return l
}

// from is for what git can say without the folder of the copy, which can be
// gone, and the folders above it too.
func (r repo) from(root string) repo {
	r = r.with("GIT_WORK_TREE=" + root)
	r.dir = root
	return r
}

// staged lists what the agent has staged and not committed. A keep leaves the
// staging area as it was, so what only differs from the last keep is not new.
func (r repo) staged(base string) ([]delta, error) {
	differ := func(from string) ([]delta, error) {
		return raw(r.ask("diff-index", "--cached", "-z", "--raw", "--no-abbrev", "--no-renames", "--ignore-submodules=all", from))
	}
	ds, err := differ(base)
	if err != nil {
		return nil, err
	}
	head, err := r.resolve("HEAD")
	if err != nil || head == "" {
		return ds, err
	}
	since, err := differ(head)
	staged := map[string]bool{}
	for _, d := range since {
		staged[d.path] = true
	}
	return slices.DeleteFunc(ds, func(d delta) bool { return !staged[d.path] }), err
}

// cutOffs returns what is left of hand-offs to this copy.
func (t Tree) cutOffs(project repo) ([]CutOff, error) {
	all, err := project.cutOffs()
	return slices.DeleteFunc(all, func(c CutOff) bool { return !c.In(t.Path) }), err
}

// look notes every file in a folder of the copy, or a single one. git does not
// have what is in them, and reading them can take long. But the time that the
// system notes for a change can't be set back.
func (t Tree) look(name string, each map[string]bool) {
	_ = filepath.WalkDir(seenFrom(t.Path, name), func(p string, _ fs.DirEntry, err error) error {
		about := p
		if fi, _ := os.Lstat(p); fi != nil && !fi.IsDir() {
			st := fi.Sys().(*syscall.Stat_t)
			about = fmt.Sprint(p, " ", st.Ino, st.Size, st.Ctim)
		}
		if err != nil {
			about = err.Error()
		}
		each[about] = true
		return nil
	})
}

// commits lists the commits that would go away with the copy.
func (t Tree) commits(r repo, known bool) ([]string, error) {
	ends, err := t.ends(r, known)
	if err != nil || len(ends) == 0 {
		return nil, err
	}
	ids, err := r.only(ends, []string{t.Base})
	if err != nil {
		return nil, err
	}
	again, err := r.outAgain(t, ends)
	return slices.Compact(slices.Sorted(slices.Values(append(ids, again...)))), err
}

// ends returns the last commits of the copy: on its branch, where it is now,
// and where it was before it went somewhere else.
func (t Tree) ends(r repo, known bool) ([]string, error) {
	branch, err := r.resolve("refs/heads/" + t.Branch)
	if err != nil {
		return nil, err
	}
	ends := []string{branch}
	if known {
		head, err := r.resolve("HEAD")
		if err != nil {
			return nil, err
		}
		left, err := r.leftBehind(head)
		if err != nil {
			return nil, err
		}
		ends = append(append(ends, head), left...)
	}
	return slices.DeleteFunc(ends, func(id string) bool { return id == "" }), nil
}

// only lists the commits that lead to these ends. It leaves out those that
// lead to the held ones too, or that are on a branch that stays.
func (r repo) only(ends, held []string) ([]string, error) {
	args := append([]string{"rev-list"}, ends...)
	args = append(append(args, "--not"), held...)
	// The branches of other copies can go away at the same moment.
	for _, p := range prefixes {
		args = append(args, "--exclude="+p+"/*")
	}
	args = append(args, "--branches", "--tags", "--remotes")
	out, err := r.ask(args...)
	return strings.Fields(out), err
}

// leftBehind returns the commits the copy was on before it switched to
// another branch or commit, or was reset. Those on no branch are only in this
// list. What the agent itself replaced, by amending or a rebase, does not
// count. On a new branch without a commit there is no head, and the copy has
// left the last one too.
func (r repo) leftBehind(head string) ([]string, error) {
	var out string
	var err error
	if head == "" {
		out, err = r.wasAt()
	} else {
		out, err = r.ask("log", "--walk-reflogs", "--no-show-signature", "--format=%H %gs", "HEAD", "--")
	}
	if err != nil {
		return nil, err
	}
	// The newest comes first, so the line after a move is where it was before.
	// git does not note the move to a new branch, only its first commit.
	var ids []string
	moved := head == ""
	for l := range strings.Lines(out) {
		id, what, _ := strings.Cut(l, " ")
		if moved {
			ids = append(ids, id)
		}
		moved = strings.HasPrefix(what, "checkout:") || strings.HasPrefix(what, "reset:") || strings.HasPrefix(what, "commit (initial):")
	}
	return ids, nil
}

// wasAt gives the same as git log, which says nothing while there is no head:
// where the copy has been, and what the agent did to get there.
func (r repo) wasAt() (string, error) {
	b, err := os.ReadFile(filepath.Join(r.gitDir, "logs", "HEAD"))
	var lines []string
	for l := range strings.Lines(string(b)) {
		about, what, _ := strings.Cut(l, "\t")
		if ids := strings.Fields(about); len(ids) > 1 {
			lines = append(lines, ids[1]+" "+strings.TrimSpace(what)+"\n")
		}
	}
	slices.Reverse(lines)
	return strings.Join(lines, ""), err
}

// Remove deletes the copy and its branch, if that loses nothing but what the
// person was shown and said yes to. An empty Loss stands for nothing at all.
// When there is more now, the error is the *Loss.
func (t Tree) Remove(shown Loss) error {
	if !t.made() {
		return fmt.Errorf("%s with the branch %q is not a copy that Border-line made, so it stays", t.Path, t.Branch)
	}
	if l := t.Loss(); l.more(shown) {
		return &l
	}
	return t.discard(false)
}

// Park deletes the copy's folder and branch when nothing would be lost, but
// keeps its git refs so a resumed session can still undo its last keep.
func (t Tree) Park() error {
	if !t.made() {
		return fmt.Errorf("%s with the branch %q is not a copy that Border-line made, so it stays", t.Path, t.Branch)
	}
	if l := t.Loss(); l.Any() {
		return &l
	}
	return t.discard(true)
}

// made reports whether the names are those that Planned gives. A damaged
// session file must not lead to deleting anything else.
func (t Tree) made() bool {
	session, name := filepath.Split(copyName(t.Path))
	return name != "" && slices.ContainsFunc(prefixes, func(p string) bool { return t.Branch == p+"/"+filepath.Base(session)+"/"+name })
}

// discard deletes the copy without another question. With keepUndo, the refs
// that record past keeps stay so the copy can be reopened for undo later.
func (t Tree) discard(keepUndo bool) error {
	if !isProject(t.Root) {
		// It is gone, and its branches with it.
		if err := t.setAside(); err != nil {
			return err
		}
		return t.removeFolder()
	}
	r, err := open(t.Root)
	if err != nil {
		return err
	}
	c, err := r.copyAt(t.Path)
	known := err == nil
	if !known && err != ErrUnknown {
		return err
	}
	if why := lockedBy(c.gitDir); known && why != "" && why != unfinished {
		return fmt.Errorf("the copy at %s was locked with git worktree lock: %s", t.Path, why)
	}
	if err := t.setAside(); err != nil {
		return err
	}
	cut, err := t.cutOffs(r)
	for _, c := range cut {
		err = cmp.Or(err, c.Remove())
	}
	if err != nil {
		return err
	}
	at := ""
	if known {
		at = linked(c.gitDir)
	}
	if err := t.forget(r, at, keepUndo); err != nil {
		return err
	}
	return t.removeFolder()
}

// forget takes the copy out of git's list, and deletes its branch. at is where
// the list has the copy, or "" when it does not.
func (t Tree) forget(r repo, at string, keepUndo bool) error {
	defer r.list()()
	if at != "" {
		// Twice, because git locks a copy until it is finished. This takes out
		// only this one. git worktree prune would also take out copies of the
		// person that are on a drive that is not plugged in.
		if _, err := r.do("", "worktree", "remove", "--force", "--force", at); err != nil {
			return err
		}
	}
	if !keepUndo {
		if err := r.update(refs{t.ref(): "", t.hadRef(): ""}); err != nil {
			return err
		}
	}
	where, err := r.ask("for-each-ref", "--format=%(worktreepath)", "refs/heads/"+t.Branch)
	if err != nil {
		return err
	}
	if where == "\n" { // or there is no such branch, or the person has it open somewhere
		if _, err := r.do("", "branch", "-D", t.Branch); err != nil {
			return err
		}
	}
	return nil
}

// aside is the name of the copy's folder while it is deleted.
func (t Tree) aside() string { return t.Path + asideEnd }

const asideEnd = ".being-deleted"

// setAside takes the name from the copy's folder before its first file goes.
// Deleting can take a while, and Border-line can be stopped in the middle. What
// is left then must not count as a copy in which the agent deleted files.
func (t Tree) setAside() error {
	if !isDir(t.Path) {
		return nil
	}
	if err := t.deleteAside(); err != nil { // from an earlier time
		return err
	}
	return os.Rename(t.Path, t.aside())
}

// deleteAside deletes what was set aside. Some files can't be deleted, such as
// those of another user that a container made. They are rubbish and no copy, so
// they get a name of their own that is never in the way of a new one.
func (t Tree) deleteAside() error {
	err := deleteAll(t.aside())
	if err == nil {
		return nil
	}
	rubbish, errName := os.MkdirTemp(filepath.Dir(t.Path), rubbishPrefix+"*")
	if errName == nil && syscall.Rename(t.aside(), rubbish) == nil {
		return nil
	}
	_ = os.Remove(rubbish)
	return err
}

const rubbishPrefix = ".borderline-deleted-"

// Rubbish tries again to delete what stayed of deleted copies of a session, or
// of all with "*". It returns a sentence about each folder that still can't be
// deleted.
func Rubbish(data, session string) []string {
	top := filepath.Join(real(data), "worktrees")
	dirs, _ := fs.Glob(os.DirFS(top), "*/"+session+"/"+rubbishPrefix+"*")
	var left []string
	for _, d := range dirs {
		dir := filepath.Join(top, d)
		if err := deleteAll(dir); err != nil {
			if e, ok := errors.AsType[*fs.PathError](err); ok {
				err = e.Err // without the name of a single file
			}
			left = append(left, fmt.Sprintf("Some files of a deleted copy can't be deleted (%v). Nothing in them is needed any more: %s", err, config.Short(dir)))
			continue
		}
		clearAbove(dir)
	}
	return left
}

// deleteAll deletes a folder, also when a tool has made some folders in it
// read-only.
func deleteAll(dir string) error {
	if os.RemoveAll(dir) == nil {
		return nil
	}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, _ error) error {
		if d != nil && d.IsDir() {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
	return os.RemoveAll(dir)
}

// removeFolder deletes what was set aside, and the folders above it.
func (t Tree) removeFolder() error {
	err := t.deleteAside()
	clearAbove(t.Path)
	return err
}

// clearAbove deletes the folders of the session and the project that a copy
// was in, when nothing else is in them. A hand-off that was cut off can have
// left its own folder there.
func clearAbove(copy string) {
	session := filepath.Dir(copy)
	project := filepath.Dir(session)
	defer hold(filepath.Dir(project), syscall.LOCK_EX)()
	stages, _ := filepath.Glob(filepath.Join(session, stagePrefix+"*"))
	if all, _ := os.ReadDir(session); len(all) == len(stages) {
		_ = os.RemoveAll(session)
	}
	_ = os.Remove(project)
}
