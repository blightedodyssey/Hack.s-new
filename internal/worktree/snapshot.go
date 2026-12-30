package worktree

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// snapshot is the files of a folder at one moment.
type snapshot struct {
	tree    string   // git's id for them
	nested  []string // folders left out, because each is a git repository of its own
	unread  []string // folders left out, because they can't be read
	ignored []string // what git ignores and is not in the tree, for copies only
	links   []delta  // links to repositories that are not as they are in the tree, for copies only
}

// snapshot stores the files as a git tree. It works on a copy of the staging
// area, so the real one stays as it is, and git only reads files that
// changed. Files that git ignores are left out, unless they were added all
// the same, or are part of like: a commit the folder came from.
func (r repo) snapshot(like string) (snapshot, error) {
	var s snapshot
	r, done, err := r.staging()
	if err != nil {
		return s, err
	}
	defer done()
	files, links, err := r.align(like)
	if err != nil {
		return s, err
	}
	if s.nested, s.unread, _, err = r.nested(files); err != nil {
		return s, err
	}
	// git would start programs that a nested repository names in its
	// settings, so it must not look at them.
	what := ".\x00"
	for _, n := range s.nested {
		what += ":(top,exclude,literal)" + n + "\x00"
	}
	if _, err := r.do(what, "add", "-A", "--sparse", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
		return s, err
	}
	if r.copy {
		if err := r.turnBack(like); err != nil {
			return s, err
		}
	}
	out, err := r.do("", "write-tree")
	if err != nil {
		return s, err
	}
	s.tree = strings.TrimSpace(out)
	if r.copy {
		s.links = append(links, r.linksGone(files)...)
		err = r.ignored(&s, files)
	}
	return s, err
}

// linksGone returns the submodules whose folder is not there any more. In a copy there
// is one for each, even though it is empty.
func (r repo) linksGone(files []entry) (gone []delta) {
	for _, f := range files {
		if f.mode != ownRepo || strings.ToUpper(f.flag) == "S" {
			continue
		}
		if _, err := os.Lstat(filepath.Join(r.dir, f.path)); errors.Is(err, fs.ErrNotExist) {
			gone = append(gone, delta{status: 'D', path: f.path, old: ownRepo, new: absent})
		}
	}
	return gone
}

// changed names the files that differ from a commit, as Change does. It stores
// nothing in the project. After every turn somebody asks for it, and git would
// keep each version of each file for weeks. like is as in snapshot.
func (r repo) changed(from, like string) ([]string, error) {
	r, done, err := r.staging()
	if err != nil {
		return nil, err
	}
	defer done()
	files, _, err := r.align(like)
	if err == nil && from != like { // it can have a file where like has a folder
		files, _, err = r.align(from)
	}
	if err != nil {
		return nil, err
	}
	nested, unread, others, err := r.nested(files)
	if err != nil {
		return nil, err
	}
	compare := func() ([]delta, error) {
		// Otherwise a file with a new date and nothing else counts as changed.
		if _, err := r.do("", "update-index", "-q", "--unmerged", "--refresh"); err != nil {
			return nil, err
		}
		return raw(r.ask("diff-index", "-z", "--raw", "--no-abbrev", "--no-renames", "--ignore-submodules=all", from))
	}
	ds, err := compare()
	if err != nil {
		return nil, err
	}
	// git compares a file only with the staging area. One that differs from
	// that gets an id of zeros, and can still be as it is in the commit. So
	// look again, with the commit's version of it in the staging area.
	var again strings.Builder
	for _, d := range ds {
		if d.status != 'D' && d.old != absent && strings.Trim(d.newID, "0") == "" {
			again.WriteString(d.old + " " + d.oldID + "\t" + d.path + "\x00")
		}
	}
	if again.Len() > 0 {
		if _, err := r.do(again.String(), "update-index", "-z", "--replace", "--index-info"); err != nil {
			return nil, err
		}
		if ds, err = compare(); err != nil {
			return nil, err
		}
	}
	for _, p := range others {
		ds = append(ds, delta{status: 'A', path: p})
	}
	if r.copy {
		ds = r.onlyTurned(from, ds)
	}
	names := map[string]string{}
	for _, d := range ds {
		if !within(d.path, nested) && !within(d.path, unread) && d.status != 'U' { // which has a second line, as M
			names[d.path] = string(d.status) + " " + d.path
		}
	}
	return slices.SortedFunc(maps.Values(names), func(a, b string) int { return strings.Compare(a[2:], b[2:]) }), nil
}

const stagingPrefix = "borderline-index-"

// staging makes git work on a copy of the staging area.
func (r repo) staging() (repo, func(), error) {
	// A Border-line that was killed could not take away its own.
	old, _ := filepath.Glob(filepath.Join(os.TempDir(), stagingPrefix+"*"))
	for _, dir := range old {
		if fi, err := os.Lstat(dir); err == nil && fi.IsDir() && time.Since(fi.ModTime()) > 24*time.Hour {
			_ = os.RemoveAll(dir)
		}
	}
	tmp, err := os.MkdirTemp("", stagingPrefix+"*")
	if err != nil {
		return r, nil, err
	}
	done := func() { _ = os.RemoveAll(tmp) }
	index := filepath.Join(tmp, "index")
	if err := copyIndex(filepath.Join(r.gitDir, "index"), index); err != nil {
		done()
		return r, nil, err
	}
	return r.with("GIT_INDEX_FILE=" + index), done, nil
}

func copyIndex(from, to string) error {
	in, err := os.Open(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // git starts with an empty one
	}
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	b, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	if err := os.WriteFile(to, b, 0o600); err != nil {
		return err
	}
	// git compares the time of the index with the time of a file to notice an
	// edit made in the same moment. So the copy needs the time of the original.
	return os.Chtimes(to, fi.ModTime(), fi.ModTime())
}

// align makes the index ready for git add: it knows every file of like, its
// links to other repositories are those of like, and no flag hides a file.
// It returns what is in the index then, and which links were others before.
func (r repo) align(like string) (files []entry, links []delta, err error) {
	ds, err := raw(r.ask("diff-index", "--cached", "-z", "--raw", "--no-abbrev", "--no-renames", like))
	if err != nil {
		return nil, nil, err
	}
	var fix strings.Builder
	for _, d := range ds {
		if d.old == ownRepo || d.new == ownRepo {
			links = append(links, d)
		}
		if d.status == 'D' || d.new == ownRepo {
			fix.WriteString(d.entry())
		}
	}
	if fix.Len() > 0 {
		if _, err := r.do(fix.String(), "update-index", "-z", "--replace", "--index-info"); err != nil {
			return nil, nil, err
		}
	}
	if files, err = r.tracked(); err != nil {
		return nil, nil, err
	}
	var assumed, skipped []string
	var unknown strings.Builder
	for _, f := range files {
		if strings.ToLower(f.flag) == f.flag {
			assumed = append(assumed, f.path)
		}
		if strings.ToUpper(f.flag) == "S" {
			skipped = append(skipped, f.path)
		} else {
			unknown.WriteString(f.line + "\x00")
		}
	}
	if r.filtered && unknown.Len() > 0 {
		// What the agent has added went through the filters, and can be less than
		// the file holds. Written like this, the index has no time and size of a
		// file, so git doesn't take one for unchanged without reading it.
		if _, err := r.do(unknown.String(), "update-index", "-z", "--index-info"); err != nil {
			return nil, nil, err
		}
	}
	if len(skipped) > 0 {
		// With a sparse checkout, a file that is not on disk is not deleted.
		sparse, err := r.sparse()
		if err != nil {
			return nil, nil, err
		}
		if sparse {
			skipped = slices.DeleteFunc(skipped, func(p string) bool {
				_, err := os.Lstat(filepath.Join(r.dir, p))
				return err != nil
			})
		}
	}
	for flag, paths := range map[string][]string{"--no-assume-unchanged": assumed, "--no-skip-worktree": skipped} {
		if len(paths) == 0 {
			continue
		}
		if _, err := r.do(strings.Join(paths, "\x00")+"\x00", "update-index", "-z", flag, "--stdin"); err != nil {
			return nil, nil, err
		}
	}
	return files, links, nil
}

func (r repo) sparse() (bool, error) {
	out, err := r.ask("config", "--type=bool", "--get", "core.sparseCheckout")
	if code(err) == 1 {
		err = nil // it is not set
	}
	return strings.TrimSpace(out) == "true", err
}

// hidden returns those of the files that are in the project all the same, although they
// are not in the folder, because a sparse checkout leaves them out.
func (r repo) hidden(paths []string) ([]string, error) {
	paths = slices.DeleteFunc(slices.Clone(paths), func(p string) bool {
		_, err := os.Lstat(filepath.Join(r.dir, p))
		return err == nil
	})
	if len(paths) == 0 {
		return nil, nil
	}
	files, err := r.tracked()
	if err != nil {
		return nil, err
	}
	sparse, err := r.sparse()
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, f := range files {
		// Without a sparse checkout, a link can be marked so by turnLinks.
		out[f.path] = strings.ToUpper(f.flag) == "S" && (sparse || f.mode != link)
	}
	return slices.DeleteFunc(paths, func(p string) bool { return !out[p] }), nil
}

// entry is a file in the index.
type entry struct {
	flag string // H, or S for skip-worktree, in small letters for assume-unchanged
	mode string
	path string
	line string // as update-index takes it
}

func (r repo) tracked() ([]entry, error) {
	out, err := r.ask("ls-files", "-s", "-v", "-z")
	if err != nil {
		return nil, err
	}
	var list []entry
	for l := range strings.SplitSeq(out, "\x00") {
		about, p, _ := strings.Cut(l, "\t")
		if f := strings.Fields(about); len(f) == 4 {
			list = append(list, entry{flag: f[0], mode: f[1], path: p, line: strings.Join(f[1:], " ") + "\t" + p})
		}
	}
	return list, nil
}

// nested finds the folders below the top that are repositories of their own,
// without asking git about them. Nothing is reported inside another one. It
// also returns the folders that can't be read, and the files that are new.
func (r repo) nested(files []entry) (found, unread, others []string, err error) {
	out, unread, err := r.look("ls-files", "-o", "--exclude-standard", "-z")
	if err != nil {
		return nil, nil, nil, err
	}
	dirs := map[string]bool{".": true}
	// visit looks at each folder above a file once. To git, a folder with
	// tracked files stays part of the project when it gets a .git. In a copy
	// that .git is the agent's doing and may hold work. And git takes tracked
	// files for unchanged when it may not look at them.
	visit := func(p string) {
		for d := path.Dir(p); !dirs[d]; d = path.Dir(d) {
			dirs[d] = true
			_, err := os.Lstat(filepath.Join(r.dir, d, ".git"))
			if err == nil && r.copy {
				found = append(found, d)
			}
			if errors.Is(err, fs.ErrPermission) {
				unread = append(unread, d)
			}
		}
	}
	for _, f := range files {
		// Also when nothing is there: a program that the agent left running
		// can put a repository there before git looks.
		if f.mode == ownRepo {
			found = append(found, f.path)
		}
		visit(f.path)
	}
	for p := range strings.SplitSeq(out, "\x00") {
		// git names a folder only when it does not look inside.
		if d, ok := strings.CutSuffix(p, "/"); ok {
			found = append(found, d)
		} else if p != "" {
			others = append(others, p)
		}
		visit(p)
	}
	return outermost(found), outermost(unread), others, nil
}

// outermost leaves out the folders that are in another one.
func outermost(dirs []string) (top []string) {
	slices.Sort(dirs)
	for _, d := range dirs {
		if !within(d, top) {
			top = append(top, d)
		}
	}
	return top
}

// within reports whether p is one of the folders, or in one of them.
func within(p string, dirs []string) bool {
	return slices.ContainsFunc(dirs, func(d string) bool { return p == d || strings.HasPrefix(p, d+"/") })
}

// holds reports whether there is anything in a nested repository: a file, or
// something git has stored for it. It says yes when it can't tell.
func holds(dir string) bool {
	any := false
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if p == dir && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		inGit := rel == ".git" || strings.HasPrefix(rel, ".git/")
		if err != nil || !e.IsDir() && (!inGit || strings.HasPrefix(rel, ".git/objects/")) {
			any = true
			return fs.SkipAll
		}
		return nil
	})
	return any
}

// ignored adds the files and folders that git ignores and that are not in the
// index, which holds files. A folder that is ignored as a whole ends with a
// slash.
func (r repo) ignored(s *snapshot, files []entry) error {
	own := map[string]bool{}
	for _, f := range files {
		// These two only keep an empty folder there.
		if name := path.Base(f.path); name != ".gitkeep" && name != ".gitignore" {
			for d := range parents(f.path) {
				own[d] = true
			}
		}
	}
	out, unread, err := r.look("ls-files", "-o", "-i", "--exclude-standard", "--directory", "--no-empty-directory", "-z")
	for p := range strings.SplitSeq(out, "\x00") {
		if p != "" && !within(strings.TrimSuffix(p, "/"), s.nested) && !rebuildable(p, own) {
			s.ignored = append(s.ignored, p)
		}
	}
	for _, p := range unread {
		if !within(p, s.unread) && !rebuildable(p+"/", own) {
			s.unread = append(s.unread, p)
		}
	}
	slices.Sort(s.unread) // git warns in the order in which the disk lists folders
	return err
}

// Tools make these again by themselves. docs/settings.md has the same lists.
var (
	madeFolders = []string{"node_modules", "target", "dist", "build", "out", ".next", ".nuxt", ".svelte-kit", ".turbo", ".parcel-cache",
		".venv", "venv", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".tox", ".gradle", ".cache"}
	madeEndings = []string{".pyc", ".o", ".class", ".tsbuildinfo"}
	madeFiles   = []string{".DS_Store", ".eslintcache"}
)

// rebuildable reports whether a path is something tools make again by
// themselves. The names are only looked at for what git ignores already. own
// are the folders with files of the project. One of those is not only a tool's,
// whatever its name is.
func rebuildable(p string, own map[string]bool) bool {
	for dir := range parents(p) {
		if !own[dir] && slices.Contains(madeFolders, path.Base(dir)) {
			return true
		}
	}
	name := p[strings.LastIndex(p, "/")+1:]
	return slices.Contains(madeEndings, path.Ext(name)) || slices.Contains(madeFiles, name)
}
