package worktree

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Edit is a file of the person's folder that has changed.
type Edit struct {
	Name           string
	Added, Removed int  // lines
	Lines          bool // they were counted. Without git, and for what is no text, nobody can
}

// The most that Edits looks at. More than that is not one person's day.
const (
	maxEdits   = 2000
	maxCounted = 1 << 20 // of a new file
	maxWalked  = 50000
)

// Edits says which files of the project differ from a commit that Start made, and
// by how many lines. It changes nothing in the project and stores nothing.
// Without a commit, as in a folder without git, it names the files that were
// written since a moment.
func Edits(root, base string, since time.Time) ([]Edit, error) {
	if base == "" {
		return touched(root, since)
	}
	if !commitID.MatchString(base) {
		return nil, errors.New("this is no commit")
	}
	r, err := open(root)
	if err != nil {
		return nil, err
	}
	head, err := r.resolve("HEAD")
	if err != nil {
		return nil, err
	}
	r, done, err := r.staging()
	if err != nil {
		return nil, err
	}
	defer done()
	for _, like := range []string{head, base} {
		if _, _, err := r.align(like); err != nil {
			return nil, err
		}
	}
	files, err := r.tracked()
	if err != nil {
		return nil, err
	}
	nested, unread, others, err := r.nested(files)
	if err != nil {
		return nil, err
	}
	out, err := r.ask("diff", "--numstat", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "--ignore-submodules=all", base, "--")
	if err != nil {
		return nil, err
	}
	var list []Edit
	counts := func(name string) bool {
		return len(list) < maxEdits && !within(name, nested) && !within(name, unread)
	}
	for l := range strings.SplitSeq(out, "\x00") {
		f := strings.SplitN(l, "\t", 3)
		if len(f) != 3 {
			continue
		}
		e := Edit{Name: f[2], Lines: f[0] != "-"}
		e.Added, _ = strconv.Atoi(f[0])
		e.Removed, _ = strconv.Atoi(f[1])
		if e.Lines && e.Added+e.Removed == 0 {
			continue // only its permissions
		}
		if counts(e.Name) {
			list = append(list, e)
		}
	}
	for _, name := range others {
		if !counts(name) {
			continue // and it isn't read either
		}
		e := Edit{Name: name}
		e.Added, e.Lines = countLines(filepath.Join(r.dir, name))
		list = append(list, e)
	}
	slices.SortFunc(list, func(a, b Edit) int { return strings.Compare(a.Name, b.Name) })
	return list, nil
}

// countLines counts those of a new file, if it is a text and not too long.
func countLines(at string) (n int, ok bool) {
	fi, err := os.Lstat(at)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxCounted {
		return 0, false
	}
	b, err := os.ReadFile(at)
	if err != nil || bytes.IndexByte(b, 0) >= 0 {
		return 0, false
	}
	n = bytes.Count(b, []byte("\n"))
	if len(b) > 0 && b[len(b)-1] != '\n' {
		n++
	}
	return n, true
}

// touched names the files below a folder that were written since a moment. It
// leaves out hidden folders, and those that tools fill.
func touched(root string, since time.Time) (list []Edit, err error) {
	seen := 0
	err = filepath.WalkDir(root, func(at string, d fs.DirEntry, err error) error {
		if err != nil {
			if at == root {
				return err
			}
			return nil // it can't be read, or is gone again
		}
		if seen++; seen > maxWalked || len(list) >= maxEdits {
			return fs.SkipAll
		}
		if d.IsDir() {
			if at != root && (strings.HasPrefix(d.Name(), ".") || slices.Contains(madeFolders, d.Name())) {
				return fs.SkipDir
			}
			return nil
		}
		if fi, err := d.Info(); err == nil && fi.Mode().IsRegular() && fi.ModTime().After(since) {
			name, _ := filepath.Rel(root, at)
			list = append(list, Edit{Name: name})
		}
		return nil
	})
	return list, err
}
