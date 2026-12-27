package worktree

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// snapshot is the files of a folder at one moment.
type snapshot struct {
	tree    string   // git's id for them
	nested  []string // folders left out, because each is a git repository of its own
	ignored []string // what git ignores and is not in the tree, for copies only
}

// snapshot stores the files as a git tree. It works on a copy of the staging
// area, so the real one stays as it is, and git only reads files that
// changed. Files that git ignores are left out, unless they were added all
// the same, or are part of like: a commit the folder came from.
func (r repo) snapshot(like string) (snapshot, error) {
	var s snapshot
	tmp, err := os.MkdirTemp("", "harness-index-*")
	if err != nil {
		return s, err
	}
	defer os.RemoveAll(tmp)
	index := filepath.Join(tmp, "index")
	if err := copyIndex(filepath.Join(r.gitDir, "index"), index); err != nil {
		return s, err
	}
	r = r.with("GIT_INDEX_FILE=" + index)
	files, err := r.align(like)
	if err != nil {
		return s, err
	}
	if s.nested, err = r.nested(files); err != nil {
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
	out, err := r.do("", "write-tree")
	if err != nil {
		return s, err
	}
	s.tree = strings.TrimSpace(out)
	if r.copy {
		s.ignored, err = r.ignored(s.nested)
	}
	return s, err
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
// It returns what is in the index then.
func (r repo) align(like string) ([]entry, error) {
	ds, err := raw(r.ask("diff-index", "--cached", "-z", "--raw", "--no-abbrev", "--no-renames", like))
	if err != nil {
		return nil, err
	}
	fix := ""
	for _, d := range ds {
		if d.status == 'D' || d.new == ownRepo {
			// Without an old file this takes the entry out.
			fix += d.old + " " + d.oldID + "\t" + d.path + "\x00"
		}
	}
	if fix != "" {
		if _, err := r.do(fix, "update-index", "-z", "--replace", "--index-info"); err != nil {
			return nil, err
		}
	}
	files, err := r.tracked()
	if err != nil {
		return nil, err
	}
	var assumed, skipped []string
	for _, f := range files {
		if strings.ToLower(f.flag) == f.flag {
			assumed = append(assumed, f.path)
		}
		if strings.ToUpper(f.flag) == "S" {
			skipped = append(skipped, f.path)
		}
	}
	if len(skipped) > 0 {
		// With a sparse checkout, a file that is not on disk is not deleted.
		out, err := r.ask("config", "--type=bool", "--get", "core.sparseCheckout")
		if err != nil && code(err) != 1 {
			return nil, err
		}
		if strings.TrimSpace(out) == "true" {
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
			return nil, err
		}
	}
	return files, nil
}

// entry is a file in the index.
type entry struct {
	flag string // H, or S for skip-worktree, in small letters for assume-unchanged
	mode string
	path string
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
			list = append(list, entry{flag: f[0], mode: f[1], path: p})
		}
	}
	return list, nil
}

// nested finds the folders below the top that are repositories of their own,
// without asking git about them. Nothing is reported inside another one.
func (r repo) nested(files []entry) ([]string, error) {
	out, err := r.ask("ls-files", "-o", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	var found []string
	dirs := map[string]bool{".": true}
	// visit looks at each folder above a file once. To git, a folder with
	// tracked files stays part of the project when it gets a .git. In a copy
	// that .git is the agent's doing and may hold work.
	visit := func(p string) {
		for d := path.Dir(p); r.copy && !dirs[d]; d = path.Dir(d) {
			dirs[d] = true
			if _, err := os.Lstat(filepath.Join(r.dir, d, ".git")); err == nil {
				found = append(found, d)
			}
		}
	}
	for _, f := range files {
		if f.mode == ownRepo && isDir(filepath.Join(r.dir, f.path)) {
			found = append(found, f.path)
		}
		visit(f.path)
	}
	for p := range strings.SplitSeq(out, "\x00") {
		// git names a folder only when it does not look inside.
		if d, ok := strings.CutSuffix(p, "/"); ok {
			found = append(found, d)
		}
		visit(p)
	}
	slices.Sort(found)
	var top []string
	for _, f := range found {
		if !within(f, top) {
			top = append(top, f)
		}
	}
	return top, nil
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

// ignored lists files and folders that git ignores and that are not in the
// index. A folder that is ignored as a whole ends with a slash.
func (r repo) ignored(nested []string) ([]string, error) {
	out, err := r.ask("ls-files", "-o", "-i", "--exclude-standard", "--directory", "--no-empty-directory", "-z")
	if err != nil {
		return nil, err
	}
	var list []string
	for p := range strings.SplitSeq(out, "\x00") {
		if p != "" && !within(strings.TrimSuffix(p, "/"), nested) && !rebuildable(p) {
			list = append(list, p)
		}
	}
	return list, nil
}

// rebuildable reports whether a path is something tools make again by
// themselves. The names are only looked at for what git ignores already.
func rebuildable(p string) bool {
	parts := strings.Split(p, "/")
	for _, dir := range parts[:len(parts)-1] {
		switch dir {
		case "node_modules", "target", "dist", "build", "out", ".next", ".nuxt", ".svelte-kit", ".turbo", ".parcel-cache",
			".venv", "venv", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".tox", ".gradle", ".cache":
			return true
		}
	}
	switch name := parts[len(parts)-1]; path.Ext(name) {
	case ".pyc", ".o", ".class", ".tsbuildinfo":
		return true
	default:
		return name == ".DS_Store" || name == ".eslintcache"
	}
}
