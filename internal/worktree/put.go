package worktree

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// Conflict means that a change does not fit the files as they are now.
// Nothing was written.
type Conflict struct {
	Files []string // where it does not fit
}

func (c Conflict) Error() string {
	list := c.Files
	if len(list) > 5 {
		list = append(list[:5:5], fmt.Sprintf("%d more", len(c.Files)-5))
	}
	return "nothing was written, because the changes don't fit these files as they are now: " + strings.Join(list, ", ")
}

// halfway means that writing failed and undoing it failed too.
type halfway struct{ error }

// Put writes a change into the top folder of the project or of another copy,
// as edits that are not committed. It writes all of it or nothing. The
// staging area and the branches are not touched.
//
// Almost everything that can go wrong happens before a file of the person is
// touched: git works out the result, and every new file is written to a
// folder beside it. Then the files change places by renaming, and if one of
// them can't, those before it go back.
//
// While that happens, the files as they were are also a commit under
// refs/harness/before-keep/. If the computer stops in the middle, this gets
// them back: git restore --source=<that ref> --worktree -- .
//
// The error is a *Conflict when the change does not fit. Every error says
// whether something was written.
func Put(dir string, c Change) error {
	if c.Empty() {
		return nil
	}
	err := replace(dir, c)
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*Conflict](err); ok {
		return err
	}
	if _, ok := errors.AsType[halfway](err); ok {
		return err
	}
	return fmt.Errorf("nothing was written: %w", err)
}

func replace(dir string, c Change) error {
	if err := checkVersion(); err != nil {
		return err
	}
	r, err := open(c.root)
	if err != nil {
		return err
	}
	if dir != c.root {
		if r, err = r.copyAt(dir); err != nil {
			return err
		}
	}
	before, err := r.snapshot(c.From)
	if err != nil {
		return err
	}
	head, err := r.resolve("HEAD")
	if err != nil {
		return err
	}
	mine, err := r.commit(before.tree, "The files before harness changed them", head)
	if err != nil {
		return err
	}
	theirs, err := r.commit(c.To, "The changes")
	if err != nil {
		return err
	}
	merged, err := r.merge(c.From, mine, theirs)
	if err != nil {
		return err
	}
	ds, err := r.diff(before.tree, merged)
	if err != nil || len(ds) == 0 {
		return err
	}
	bad, err := r.elsewhere(ds, c, before.tree)
	if err != nil {
		return err
	}
	if bad = append(bad, r.inTheWay(ds, before.nested)...); len(bad) > 0 {
		return &Conflict{bad}
	}

	s, err := r.newSwap(ds)
	if err != nil {
		return err
	}
	defer s.close()
	if err := s.prepare(r, merged); err != nil {
		return err
	}
	// Preparing can take a while, and the person can save a file meanwhile.
	after, err := r.snapshot(c.From)
	if err != nil {
		return err
	}
	edits, err := r.diff(before.tree, after.tree)
	if err != nil {
		return err
	}
	for _, e := range edits {
		if _, ok := s.was[e.path]; ok {
			return changedNow(e.path)
		}
	}
	ref := "refs/harness/before-keep/" + strings.TrimPrefix(path.Base(s.stage), stagePrefix)
	if _, err := r.do("", "update-ref", ref, mine); err != nil {
		return err
	}
	err = s.all(ref)
	if !s.keep {
		_, _ = r.do("", "update-ref", "-d", ref)
	}
	return err
}

// merge works out what the files are when both sides changed them, without
// touching a folder. It returns the tree, or a *Conflict.
func (r repo) merge(from, mine, theirs string) (string, error) {
	// A project can name programs for merging some files. One that always
	// takes its own side would drop the agent's work without a word, so with
	// these files it is a conflict when both sides changed them.
	names, err := r.ask("config", "-z", "--name-only", "--get-regexp", `^merge\..*\.driver$`)
	if err != nil && code(err) != 1 {
		return "", err
	}
	var args []string
	for name := range strings.SplitSeq(names, "\x00") {
		if name != "" {
			args = append(args, "-c", name+"=false")
		}
	}
	args = append(args, "merge-tree", "--write-tree", "-z", "--name-only", "--no-messages", "--merge-base="+from, mine, theirs)
	out, err := r.do("", args...)
	tree, rest, _ := strings.Cut(out, "\x00")
	if code(err) != 1 {
		return tree, err
	}
	bad := &Conflict{}
	for p := range strings.SplitSeq(rest, "\x00") {
		// git adds the commit to a name that is a file on one side and a
		// folder on the other.
		p = strings.TrimSuffix(strings.TrimSuffix(p, "~"+mine), "~"+theirs)
		if p != "" && !slices.Contains(bad.Files, p) {
			bad.Files = append(bad.Files, p)
		}
	}
	return "", bad
}

// elsewhere lists the files of a change that the person has renamed. git
// would write into the file with the new name, or into one that only looks
// like it. But only the files that were shown may be written.
func (r repo) elsewhere(ds []delta, c Change, mine string) ([]string, error) {
	theirs, err := r.diff(c.From, c.To)
	if err != nil {
		return nil, err
	}
	shown := map[string]bool{}
	for _, d := range theirs {
		shown[d.path] = d.new != absent
	}
	other := slices.DeleteFunc(slices.Clone(ds), func(d delta) bool { _, ok := shown[d.path]; return ok })
	if len(other) == 0 {
		return nil, nil
	}
	edits, err := r.diff(c.From, mine)
	if err != nil {
		return nil, err
	}
	var bad []string
	for _, d := range edits {
		if d.new == absent && shown[d.path] {
			bad = append(bad, d.path)
		}
	}
	if len(bad) == 0 { // not known to happen
		bad = append(bad, other[0].path)
	}
	return bad, nil
}

// inTheWay lists the new files that can't take their place, because something
// is there that git does not know, or a folder on the way is a link.
func (r repo) inTheWay(ds []delta, nested []string) []string {
	gone := map[string]bool{}
	for _, d := range ds {
		gone[d.path] = d.new == absent
	}
	// unknown reports whether a folder holds a file that is not deleted.
	unknown := func(dir string) bool {
		err := filepath.WalkDir(filepath.Join(r.dir, dir), func(p string, e fs.DirEntry, err error) error {
			rel, _ := filepath.Rel(r.dir, p)
			if err != nil || !e.IsDir() && !gone[rel] {
				return errors.New("in the way")
			}
			return nil
		})
		return err != nil
	}
	free := func(d delta) bool {
		if within(d.path, nested) || d.old == ownRepo || d.new == ownRepo {
			return false
		}
		if d.new == absent {
			return true
		}
		for p := range parents(d.path) {
			fi, err := os.Lstat(filepath.Join(r.dir, p))
			if err != nil || gone[p] {
				return true // the folder will be made
			}
			if !fi.IsDir() {
				return false
			}
		}
		fi, err := os.Lstat(filepath.Join(r.dir, d.path))
		if err != nil || d.old != absent {
			return true
		}
		return fi.IsDir() && !unknown(d.path)
	}
	var bad []string
	for _, d := range ds {
		if !free(d) {
			bad = append(bad, d.path)
		}
	}
	return bad
}

// parents returns the folders a path is in, from the top down.
func parents(p string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for i, c := range p {
			if c == '/' && !yield(p[:i]) {
				return
			}
		}
	}
}

const stagePrefix = ".harness-keep-"

// swap puts prepared files into a folder. All names are below top, which the
// system does not let it leave, whatever links there are.
type swap struct {
	top   *os.Root
	in    string // the folder with the person's files
	stage string // a folder for the new files and the old ones
	ds    []delta
	was   map[string]fs.FileInfo // the files they replace, or nil
	undo  []func() error
	keep  bool // the old files in stage are still needed
}

// newSwap makes the folder for the files. It must be on the same disk, so it
// is in .git, or for a folder that shares a repository, beside that folder.
func (r repo) newSwap(ds []delta) (*swap, error) {
	s := &swap{in: ".", ds: ds, was: map[string]fs.FileInfo{}}
	top, at := r.dir, filepath.Join(r.dir, ".git")
	if fi, err := os.Lstat(at); err != nil || !fi.IsDir() {
		top, at = filepath.Dir(r.dir), filepath.Dir(r.dir)
		s.in = filepath.Base(r.dir)
	}
	stage, err := os.MkdirTemp(at, stagePrefix+"*")
	if err != nil {
		return nil, err
	}
	s.stage, _ = filepath.Rel(top, stage)
	if s.top, err = os.OpenRoot(top); err != nil {
		_ = os.Remove(stage)
		return nil, err
	}
	for _, d := range ds {
		s.was[d.path] = nil
		if d.old == absent {
			continue
		}
		if fi, err := s.top.Lstat(s.at(d.path)); err == nil {
			s.was[d.path] = fi
		}
	}
	return s, nil
}

func (s *swap) close() {
	if !s.keep {
		_ = s.top.RemoveAll(s.stage)
	}
	_ = s.top.Close()
}

func (s *swap) at(p string) string      { return path.Join(s.in, p) }
func (s *swap) newFile(p string) string { return path.Join(s.stage, "new", p) }
func (s *swap) oldFile(p string) string { return path.Join(s.stage, "old", p) }

// prepare writes the new files. git does it, so line endings and filters are
// those of the project. To git, the folder for them is an empty copy of the
// project, so it takes the rules from the new .gitattributes.
func (s *swap) prepare(r repo, tree string) error {
	for _, d := range []string{"new", "old"} {
		if err := s.top.Mkdir(path.Join(s.stage, d), 0o700); err != nil {
			return err
		}
	}
	stage := filepath.Join(s.top.Name(), s.stage)
	r.dir = filepath.Join(stage, "new")
	r = r.with("GIT_INDEX_FILE="+filepath.Join(stage, "index"), "GIT_WORK_TREE="+r.dir)
	if _, err := r.do("", "read-tree", tree); err != nil {
		return err
	}
	list := ""
	for _, d := range s.ds {
		if d.new != absent {
			list += d.path + "\x00"
		}
	}
	if _, err := r.do(list, "checkout-index", "-z", "--stdin"); err != nil {
		// git does not say why.
		return fmt.Errorf("the new files could not be prepared, maybe because the disk is full: %w", err)
	}
	for _, d := range s.ds {
		if d.new == absent {
			continue
		}
		fi, err := s.top.Lstat(s.newFile(d.path))
		if err != nil {
			return err
		}
		if !fi.Mode().IsRegular() {
			continue
		}
		if err := s.settle(d); err != nil {
			return err
		}
	}
	return nil
}

// settle writes a new file to the disk for good, and gives it the
// permissions and the owner of the file it replaces.
func (s *swap) settle(d delta) error {
	name := s.newFile(d.path)
	f, err := s.top.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Sync(); err != nil {
		return err
	}
	was := s.was[d.path]
	if was == nil || !was.Mode().IsRegular() {
		return nil
	}
	mode := was.Mode().Perm()
	switch {
	case d.old == d.new:
	case d.new == program:
		mode |= mode & 0o444 >> 2 // whoever can read it can run it
	default:
		mode &^= 0o111
	}
	if st, ok := was.Sys().(*syscall.Stat_t); ok {
		// Only works for some owners. git would not even try.
		_ = f.Chown(int(st.Uid), int(st.Gid))
	}
	return f.Chmod(mode)
}

// all moves everything into place, or puts everything back.
func (s *swap) all(ref string) error {
	err := s.run()
	if err == nil {
		return nil
	}
	back := s.back()
	if back == nil {
		return err
	}
	s.keep = true
	return halfway{fmt.Errorf("%w. Not every file could be put back: %w. They are in %s, and in the commit %s",
		err, back, filepath.Join(s.top.Name(), s.stage, "old"), ref)}
}

// run moves everything into place, step by step.
func (s *swap) run() error {
	needed := map[string]bool{".": true}
	for _, d := range s.ds {
		if d.new != absent {
			for p := range parents(d.path) {
				needed[p] = true
			}
		}
	}
	for _, d := range s.ds {
		if d.new == absent {
			if err := s.take(d.path); err != nil {
				return because(d.path, err)
			}
			for p := path.Dir(d.path); !needed[p] && s.rmdir(p); p = path.Dir(p) {
			}
		}
	}
	for _, d := range s.ds {
		if d.new != absent {
			if err := s.place(d.path); err != nil {
				return because(d.path, err)
			}
		}
	}
	return nil
}

// because says why a file could not be replaced, without the names of the
// folders that only exist for a moment.
func because(p string, err error) error {
	why, ok := errors.AsType[syscall.Errno](err)
	switch {
	case !ok:
		return err
	case why == syscall.EXDEV:
		return fmt.Errorf("%s is on another disk than the project", p)
	}
	return fmt.Errorf("%s could not be replaced: %w", p, why)
}

func changedNow(p string) error { return fmt.Errorf("%s changed at this moment. Try again", p) }

// back undoes every step, the last one first.
func (s *swap) back() error {
	var failed []error
	for i := len(s.undo) - 1; i >= 0; i-- {
		failed = append(failed, s.undo[i]())
	}
	return errors.Join(failed...)
}

// done notes a step, with the way to undo it.
func (s *swap) done(undo func() error) {
	s.undo = append(s.undo, undo)
	step(len(s.undo))
}

// step is told the number of each step. The tests stop harness in one.
var step = func(int) {}

// same makes sure that nothing happened to a file since it was looked at.
func (s *swap) same(p string) error {
	was := s.was[p]
	now, err := s.top.Lstat(s.at(p))
	switch {
	case was == nil && (err != nil || now.IsDir()):
	case was != nil && err == nil && os.SameFile(was, now) && was.Mode() == now.Mode() &&
		was.Size() == now.Size() && was.ModTime().Equal(now.ModTime()):
	default:
		return changedNow(p)
	}
	return nil
}

// take moves a file out of the folder.
func (s *swap) take(p string) error {
	if err := s.same(p); err != nil {
		return err
	}
	if s.was[p] == nil {
		return nil // a sparse checkout does not have it
	}
	if err := s.top.MkdirAll(path.Dir(s.oldFile(p)), 0o700); err != nil {
		return err
	}
	if err := s.top.Rename(s.at(p), s.oldFile(p)); err != nil {
		return err
	}
	s.done(func() error { return s.top.Rename(s.oldFile(p), s.at(p)) })
	return nil
}

// place moves a new file into the folder.
func (s *swap) place(p string) error {
	if s.was[p] != nil {
		if err := s.top.MkdirAll(path.Dir(s.oldFile(p)), 0o700); err != nil {
			return err
		}
		if err := s.same(p); err != nil {
			return err
		}
		// With a second name for the old file, the new one takes its place in
		// one step, and there is no moment without it. Not every disk can.
		if s.top.Link(s.at(p), s.oldFile(p)) != nil {
			if err := s.top.Rename(s.at(p), s.oldFile(p)); err != nil {
				return err
			}
		}
		s.done(func() error { return s.top.Rename(s.oldFile(p), s.at(p)) })
		return s.top.Rename(s.newFile(p), s.at(p))
	}
	if err := s.mkdir(path.Dir(p)); err != nil {
		return err
	}
	s.rmdir(p) // an empty folder with the name of the file
	if err := s.same(p); err != nil {
		return err
	}
	if err := s.top.Rename(s.newFile(p), s.at(p)); err != nil {
		return err
	}
	s.done(func() error { return s.top.Remove(s.at(p)) })
	return nil
}

// mkdir makes a folder and those above it.
func (s *swap) mkdir(p string) error {
	if fi, err := s.top.Lstat(s.at(p)); err == nil && fi.IsDir() {
		return nil
	}
	if err := s.mkdir(path.Dir(p)); err != nil {
		return err
	}
	if err := s.top.Mkdir(s.at(p), 0o777); err != nil {
		return err
	}
	s.done(func() error { return s.top.Remove(s.at(p)) })
	return nil
}

// rmdir takes out a folder if nothing is in it.
func (s *swap) rmdir(p string) bool {
	fi, err := s.top.Lstat(s.at(p))
	if err != nil || !fi.IsDir() || s.top.Remove(s.at(p)) != nil {
		return false
	}
	s.done(func() error {
		if err := s.top.Mkdir(s.at(p), 0o700); err != nil {
			return err
		}
		return s.top.Chmod(s.at(p), fi.Mode().Perm())
	})
	return true
}
