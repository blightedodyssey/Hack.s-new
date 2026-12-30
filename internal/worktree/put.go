package worktree

import (
	"bytes"
	"cmp"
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
	return "nothing was written, because the changes don't fit these files as they are now: " + strings.Join(some(c.Files), ", ")
}

// Hidden means that a change takes files out of a folder that a sparse checkout leaves
// out there already, see Change.Fitting. Nothing was written.
type Hidden struct{ Files []string }

func (h Hidden) Error() string {
	return "a sparse checkout leaves out some of the files that would go away. Take them out with git: " + strings.Join(some(h.Files), ", ")
}

// some is the beginning of a long list, and how many more there are.
func some(list []string) []string {
	if len(list) <= 5 {
		return list
	}
	return append(list[:5:5], fmt.Sprintf("%d more", len(list)-5))
}

// Halfway means that writing failed and undoing it failed too. It says where
// the files as they were are.
type Halfway struct{ Err error }

func (h Halfway) Error() string { return h.Err.Error() }

// Put writes a change into the top folder of the project or of another copy,
// as edits that are not committed. It writes all of it or nothing. The
// staging area and the branches are not touched.
//
// Almost everything that can go wrong happens before a file of the person is
// touched: git works out the result, and every new file is written to a
// folder on the same disk. Then the files change places by renaming, and if
// one of them can't, those before it go back.
//
// While that happens, the files as they were are also a commit under
// refs/borderline/before-keep/. If the computer stops in the middle, this gets
// them back. CutOff.Error names the command for that.
//
// The error is a *Conflict when the change does not fit, and Halfway when the
// folder is not as it was. With every other error nothing was written.
func Put(dir string, c Change) error {
	if c.Empty() {
		return nil
	}
	_, err := deliver(dir, c)
	return err
}

// written is what putting a change somewhere did to the files there.
type written struct {
	files     int    // how many, or 0 when they were like that already
	was, then string // git trees with all files before and after it
}

// deliver is Put that says what it did.
func deliver(dir string, c Change) (written, error) {
	f, err := fit(dir, c)
	if err != nil {
		return written{}, err
	}
	return f.write()
}

// fitted is a change that fits into a folder, before anything is written there.
type fitted struct {
	repo   repo
	change Change
	before snapshot // of the folder
	was    string   // the same files as a tree, see asKept
	mine   string   // and that as a commit
	now    string   // the files with the change, as a tree
	deltas []delta  // between these two
	from   []string // see Change.MovedFrom
	to     []string
}

func fit(dir string, c Change) (f fitted, err error) {
	if err := checkVersion(); err != nil {
		return f, err
	}
	r, err := open(c.root)
	if err != nil {
		return f, err
	}
	if dir != c.root {
		if r, err = r.copyAt(dir); err != nil {
			return f, err
		}
		if err := r.whole(); err != nil {
			return f, err
		}
	}
	f = fitted{repo: r, change: c}
	if f.before, err = r.snapshot(f.like()); err != nil {
		return f, err
	}
	if c.Empty() {
		f.was, f.now = f.before.tree, f.before.tree
		return f, nil
	}
	if f.was, err = r.asKept(f.before.tree, c); err != nil {
		return f, err
	}
	head, err := r.resolve("HEAD")
	if err != nil {
		return f, err
	}
	if f.mine, err = r.commit(f.was, beforeSaid+dir, head); err != nil {
		return f, err
	}
	theirs, err := r.commit(c.To, "The changes")
	if err != nil {
		return f, err
	}
	with := r
	if c.back {
		with = r.takesOut()
	}
	if f.now, err = with.merge(c.From, f.mine, theirs); err != nil {
		return f, err
	}
	if f.deltas, err = r.diff(f.was, f.now); err != nil || len(f.deltas) == 0 {
		return f, err
	}
	if hidden, err := r.hidden(out(f.deltas)); err != nil || len(hidden) > 0 {
		return f, cmp.Or(err, error(Hidden{hidden}))
	}
	bad, err := r.elsewhere(f.deltas, c, f.was)
	if err != nil {
		return f, err
	}
	if bad = append(bad, r.inTheWay(f.deltas, f.before.nested)...); len(bad) > 0 {
		return f, &Conflict{bad}
	}
	f.from, f.to, err = r.moved(c, f.was, f.now)
	return f, err
}

func (f fitted) like() string { return cmp.Or(f.change.like, f.change.From) }

// goes is what it really does there. A file that both sides changed is put together
// from the two, so this can be a version that neither of them has. It has no patch.
func (f fitted) goes() Change {
	return Change{From: f.was, To: f.now, Files: named(f.deltas), MovedFrom: f.from, MovedTo: f.to, root: f.change.root, deltas: f.deltas}
}

func (f fitted) ask(allow func(Change) error) error {
	if len(f.deltas) == 0 {
		return nil
	}
	return allow(f.goes())
}

// goesOr is goes for a change that may not fit. Then nothing gets there, and all there
// is to see is the change itself.
func (f fitted) goesOr(c Change, err error) (Change, error) {
	if isConflict(err) {
		return c, nil
	}
	return f.goes(), err
}

// Into returns what the change would do in the project's folder now, without a
// patch, or the change itself when it doesn't fit there.
func (c Change) Into(dir string) (Change, error) {
	f, err := fit(dir, c)
	return f.goesOr(c, err)
}

// write puts it there. With an error, w says nothing.
func (f fitted) write() (w written, err error) {
	w = written{len(f.deltas), f.was, f.now}
	if len(f.deltas) == 0 {
		return w, nil
	}
	r := f.repo
	s, err := r.newSwap(f.deltas)
	if err != nil {
		return w, err
	}
	defer s.close()
	if err := s.unseen(r, f.was); err != nil {
		return w, err
	}
	if err := s.prepare(r, f.now); err != nil {
		return w, err
	}
	// Preparing can take a while, and the person can save a file meanwhile.
	after, err := r.snapshot(f.like())
	if err != nil {
		return w, err
	}
	edits, err := r.diff(f.before.tree, after.tree)
	if err != nil {
		return w, err
	}
	for _, e := range edits {
		if _, ok := s.was[e.path]; ok {
			return w, changedNow(e.path)
		}
	}
	writing.RLock()
	defer writing.RUnlock()
	ref := beforeKeep + strings.TrimPrefix(path.Base(s.stage), stagePrefix)
	if _, err := r.do("", "update-ref", ref, f.mine); err != nil {
		return w, err
	}
	err = s.all()
	if !s.keep {
		_, _ = r.do("", "update-ref", "-d", ref)
	}
	return w, err
}

// asKept returns the person's files, with those that are still as the last
// keep left them in the form they have in the agent's copy. A filter of the
// project can make git store another text for the same file, because in a copy
// it is off. That is not an edit of the person.
func (r repo) asKept(files string, c Change) (string, error) {
	theirs, err := r.diff(c.From, c.To)
	if err != nil {
		return "", err
	}
	changed := map[string]bool{}
	for _, d := range theirs {
		changed[d.path] = true
	}
	differ, err := r.diff(files, c.From)
	if err != nil {
		return "", err
	}
	// No filter changes a link, and reading one reads the file that it leads to.
	differ = slices.DeleteFunc(differ, func(d delta) bool { return !changed[d.path] || d.status != 'M' || d.old != d.new || d.new == link })
	if len(differ) == 0 {
		return files, nil
	}
	tmp, err := os.MkdirTemp("", "borderline-kept-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	var paths []string
	for _, d := range differ {
		paths = append(paths, d.path)
	}
	if err := r.write(tmp, c.From, paths); err != nil {
		return "", err
	}
	var fix strings.Builder
	for _, d := range differ {
		kept, errA := os.ReadFile(filepath.Join(tmp, d.path))
		now, errB := os.ReadFile(filepath.Join(r.dir, d.path))
		if errA == nil && errB == nil && bytes.Equal(kept, now) {
			fix.WriteString(d.after())
		}
	}
	if fix.Len() == 0 {
		return files, nil
	}
	return r.edited(files, fix.String())
}

// write puts files of a tree into an empty folder. git does it, so line
// endings and filters are those of the project. To git, the folder is an empty
// copy of the project, so it takes the rules from the .gitattributes in the
// tree. But a filter still starts in the project itself, because its program
// can be in there. It must be the one the person has now, and not one that is
// only on its way in. The index gets the one name that no file in a tree can
// have.
func (r repo) write(dir, tree string, files []string) error {
	programs, err := r.settings(`^filter\..*\.(smudge|process)$`)
	if err != nil {
		return err
	}
	for name, run := range programs {
		if run != "" {
			r = r.set(name, `export GIT_WORK_TREE="$BORDERLINE_PROJECT"; cd "$GIT_WORK_TREE" && `+run)
		}
	}
	r = r.with("GIT_INDEX_FILE="+filepath.Join(dir, ".git"), "GIT_WORK_TREE="+dir, "BORDERLINE_PROJECT="+r.dir)
	r.dir = dir
	if _, err := r.do("", "read-tree", tree); err != nil {
		return err
	}
	_, err = r.do(zeroed(files), "checkout-index", "-z", "--stdin")
	return err
}

// zeroed is a list of names the way git reads it.
func zeroed(names []string) string {
	var list strings.Builder
	for _, n := range names {
		list.WriteString(n + "\x00")
	}
	return list.String()
}

// takesOut makes merge fit for a change that takes something out. For files
// with merge=union, git keeps the lines of both sides. That can add lines, but
// never take any out.
func (r repo) takesOut() repo { return r.set("merge.union.driver", "false") }

// merge works out what the files are when both sides changed them, without
// touching a folder. It returns the tree. When something does not fit, the
// error is a *Conflict, and only the other files of the tree are any good.
func (r repo) merge(from, mine, theirs string) (string, error) {
	// A project can name programs for merging some files. One that always
	// takes its own side would drop the agent's work without a word, so with
	// these files it is a conflict when both sides changed them.
	drivers, err := r.settings(`^merge\..*\.driver$`)
	if err != nil {
		return "", err
	}
	for name := range drivers {
		r = r.set(name, "false")
	}
	out, err := r.do("", "merge-tree", "--write-tree", "-z", "--name-only", "--no-messages", "--merge-base="+from, mine, theirs)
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
	return tree, bad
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

// moved finds where git takes what the person changed in a file that the change
// renames: that file goes away, and one that comes holds more than the change has
// for it.
func (r repo) moved(c Change, mine, now string) (from, to []string, err error) {
	gone, come := out(c.deltas), []string{}
	for _, d := range c.deltas {
		if d.old == absent {
			come = append(come, d.path)
		}
	}
	if len(gone) == 0 || len(come) == 0 {
		return nil, nil, nil
	}
	edits, err := r.diff(c.From, mine)
	if err != nil {
		return nil, nil, err
	}
	more, err := r.diff(c.To, now)
	if err != nil {
		return nil, nil, err
	}
	for _, d := range edits {
		if d.new != absent && slices.Contains(gone, d.path) {
			from = append(from, d.path)
		}
	}
	for _, d := range more {
		if slices.Contains(come, d.path) {
			to = append(to, d.path)
		}
	}
	if len(from) == 0 || len(to) == 0 {
		return nil, nil, nil
	}
	return from, to, nil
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

const stagePrefix = ".borderline-keep-"

// swap puts prepared files into a folder. All names are below top, which the
// system does not let it leave, whatever links there are.
type swap struct {
	top   *os.Root
	in    string // the folder with the person's files
	stage string // a folder for the new files and the old ones
	ds    []delta
	was   map[string]fs.FileInfo // the files they replace, or nil
	put   map[string]fs.FileInfo // the new files that took their place
	undo  []func() error
	keep  bool   // the old files in stage are still needed
	free  func() // stage is locked until then, see CutOff
}

// stages returns where the folder for the files goes. It must be on the same
// disk as they are. So it is in git's own folder for the project, or beside the
// project when git's is on another disk. A copy has it beside it, in
// Border-line's own folder.
func (r repo) stages() string {
	if r.copy || !sameDisk(r.dir, r.gitDir) {
		return filepath.Dir(r.dir)
	}
	return r.gitDir
}

func sameDisk(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && x.Sys().(*syscall.Stat_t).Dev == y.Sys().(*syscall.Stat_t).Dev
}

// newSwap makes the folder for the files.
func (r repo) newSwap(ds []delta) (*swap, error) {
	s := &swap{ds: ds, was: map[string]fs.FileInfo{}, put: map[string]fs.FileInfo{}}
	dir, at := real(r.dir), real(r.stages())
	top := dir // or the closest folder that both are in
	for top != "/" && !within(at, []string{top}) {
		top = filepath.Dir(top)
	}
	stage, err := os.MkdirTemp(at, stagePrefix+"*")
	if err != nil {
		return nil, err
	}
	s.in, _ = filepath.Rel(top, dir)
	s.stage, _ = filepath.Rel(top, stage)
	if s.top, err = os.OpenRoot(top); err != nil {
		_ = os.Remove(stage)
		return nil, err
	}
	s.free = hold(stage, syscall.LOCK_EX)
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
	s.free()
	_ = s.top.Close()
}

func (s *swap) at(p string) string      { return path.Join(s.in, p) }
func (s *swap) newFile(p string) string { return path.Join(s.stage, "new", p) }
func (s *swap) oldFile(p string) string { return path.Join(s.stage, "old", p) }

// unseen refuses to replace a file that holds more than git sees. A filter of
// the project can leave things out, such as the results in a notebook, and
// then git has no copy of them and does not know that they are new. git-lfs
// leaves nothing out.
func (s *swap) unseen(r repo, tree string) error {
	var there []string
	for _, d := range s.ds {
		// A sparse checkout does not have every file.
		if fi := s.was[d.path]; fi != nil && fi.Mode().IsRegular() {
			there = append(there, d.path)
		}
	}
	if len(there) == 0 {
		return nil
	}
	out, err := r.do(zeroed(there), "check-attr", "-z", "--stdin", "filter")
	if err != nil {
		return err
	}
	nothing := []string{"unspecified", "unset", "set"}
	if strings.Contains(out, "\x00lfs\x00") {
		set, err := r.settings(filters)
		if err != nil {
			return err
		}
		if is, err := r.isLFS(set); err != nil {
			return err
		} else if is {
			nothing = append(nothing, "lfs")
		}
	}
	var filtered, by []string
	for f := strings.Split(out, "\x00"); len(f) > 3; f = f[3:] {
		if !slices.Contains(nothing, f[2]) {
			filtered, by = append(filtered, f[0]), append(by, f[2])
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	known := path.Join(s.stage, "known")
	if err := s.top.Mkdir(known, 0o700); err != nil {
		return err
	}
	if err := r.write(filepath.Join(s.top.Name(), known), tree, filtered); err != nil {
		return fmt.Errorf("the files could not be compared with those that git knows: %w", err)
	}
	even := strings.NewReplacer("\r\n", "\n")
	for i, p := range filtered {
		there, err := s.top.ReadFile(s.at(p))
		if err != nil {
			return because(p, err)
		}
		seen, err := s.top.ReadFile(path.Join(known, p))
		if err != nil {
			return because(p, err)
		}
		if even.Replace(string(there)) != even.Replace(string(seen)) {
			return fmt.Errorf("%s holds more than git sees, because the filter %q of the project leaves something out. That would be lost", p, by[i])
		}
	}
	return s.top.RemoveAll(known)
}

// prepare writes the new files.
func (s *swap) prepare(r repo, tree string) error {
	for _, d := range []string{"new", "old"} {
		if err := s.top.Mkdir(path.Join(s.stage, d), 0o700); err != nil {
			return err
		}
	}
	var files []string
	for _, d := range s.ds {
		if d.new != absent {
			files = append(files, d.path)
		}
	}
	if err := r.write(filepath.Join(s.top.Name(), s.stage, "new"), tree, files); err != nil {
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
			if r.copy && d.new == link {
				if err := r.turnLink(filepath.Join(s.top.Name(), s.newFile(d.path))); err != nil {
					return err
				}
			}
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
func (s *swap) all() error {
	err := s.run()
	if err == nil {
		return nil
	}
	back := s.back()
	if back == nil {
		return err
	}
	s.keep = true
	return Halfway{fmt.Errorf("%w. Not every file could be put back: %w. The old files are in %s",
		err, back, filepath.Join(s.top.Name(), s.stage, "old"))}
}

// run moves everything into place, step by step.
func (s *swap) run() error {
	for p, was := range s.was {
		if was != nil {
			if err := s.top.MkdirAll(path.Dir(s.oldFile(p)), 0o700); err != nil {
				return err
			}
		}
	}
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
	// A link that took the place of something can lead back to itself, also by way of
	// other links. Then what was there is not anywhere any more.
	for _, d := range s.ds {
		// Only where a file or a folder was. A new link that goes round takes nothing.
		took := d.old != absent && d.old != link ||
			slices.ContainsFunc(s.ds, func(x delta) bool { return x.new == absent && strings.HasPrefix(x.path, d.path+"/") })
		if d.new == link && took {
			if _, err := os.Stat(filepath.Join(s.top.Name(), s.at(d.path))); errors.Is(err, syscall.ELOOP) {
				return fmt.Errorf("%s would be a link that leads back to itself, so what is there now would be lost", d.path)
			}
		}
	}
	// A program that has an old file open can have written to it until now.
	for p, was := range s.was {
		if was != nil {
			if now, err := s.top.Lstat(s.oldFile(p)); err != nil || !alike(was, now) {
				return changedNow(p)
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

// step is told the number of each step. The tests stop Border-line in one.
var step = func(int) {}

// same makes sure that nothing happened to a file since it was looked at.
func (s *swap) same(p string) error {
	was := s.was[p]
	now, err := s.top.Lstat(s.at(p))
	if was == nil && (err != nil || now.IsDir()) || was != nil && err == nil && alike(was, now) {
		return nil
	}
	return changedNow(p)
}

// alike reports whether nobody has written to a file in between.
func alike(was, now fs.FileInfo) bool {
	return os.SameFile(was, now) && was.Mode() == now.Mode() && was.Size() == now.Size() && was.ModTime().Equal(now.ModTime())
}

// take moves a file out of the folder.
func (s *swap) take(p string) error {
	if err := s.same(p); err != nil {
		return err
	}
	if s.was[p] == nil {
		return nil // a sparse checkout does not have it
	}
	if err := s.top.Rename(s.at(p), s.oldFile(p)); err != nil {
		return err
	}
	s.done(func() error { return s.restore(p) })
	return nil
}

// place moves a new file into the folder.
func (s *swap) place(p string) error {
	if s.was[p] == nil {
		if err := s.mkdir(path.Dir(p)); err != nil {
			return err
		}
		s.clear(p)
	} else if s.top.Link(s.at(p), s.oldFile(p)) != nil {
		// Without a second name for the old file, there is a moment without it.
		if err := s.take(p); err != nil {
			return err
		}
		return s.move(p)
	}
	if err := s.same(p); err != nil {
		return err
	}
	return s.move(p)
}

func (s *swap) move(p string) error {
	fi, err := s.top.Lstat(s.newFile(p))
	if err != nil {
		return err
	}
	if err := s.top.Rename(s.newFile(p), s.at(p)); err != nil {
		return err
	}
	s.put[p] = fi
	s.done(func() error { return s.restore(p) })
	return nil
}

// restore puts back what was in the place of a file. Only a file that
// Border-line wrote gives way. What the person has saved over it since then
// stays.
func (s *swap) restore(p string) error {
	was, put := s.was[p], s.put[p]
	now, err := s.top.Lstat(s.at(p))
	switch {
	case err == nil && was != nil && os.SameFile(was, now):
		return nil // it is back already
	case err == nil && (put == nil || !alike(put, now)):
		return fmt.Errorf("%s was saved again meanwhile, so it stays as it is now", p)
	case was != nil:
		return s.top.Rename(s.oldFile(p), s.at(p))
	case err == nil:
		return s.top.Remove(s.at(p))
	case errors.Is(err, fs.ErrNotExist):
		return nil
	}
	return err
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
	s.done(func() error {
		err := s.top.Remove(s.at(p))
		if errors.Is(err, fs.ErrExist) || errors.Is(err, fs.ErrNotExist) {
			return nil // what is in it now is somebody else's
		}
		return err
	})
	return nil
}

// clear takes out empty folders that stand where a file belongs.
func (s *swap) clear(p string) {
	if fi, err := s.top.Lstat(s.at(p)); err != nil || !fi.IsDir() {
		return
	}
	list, _ := fs.ReadDir(s.top.FS(), s.at(p))
	for _, e := range list {
		s.clear(path.Join(p, e.Name()))
	}
	s.rmdir(p)
}

// rmdir takes out a folder if nothing is in it.
func (s *swap) rmdir(p string) bool {
	fi, err := s.top.Lstat(s.at(p))
	if err != nil || !fi.IsDir() || s.top.Remove(s.at(p)) != nil {
		return false
	}
	s.done(func() error {
		if err := s.top.Mkdir(s.at(p), 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		return s.top.Chmod(s.at(p), fi.Mode().Perm())
	})
	return true
}
