package worktree

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A link that leads into the project by a full path would lead there from a copy
// too, and the agent would change the person's files through it. So in a copy it
// leads into the copy. In the project, and in what git stores of the copy, it is
// as it was written.

// turned returns where a link leads in one folder, when it leads into another one
// by a full path. That folder can go by another name there.
func turned(to, from, into string) (string, bool) {
	if !filepath.IsAbs(to) {
		return "", false
	}
	top, err := os.Stat(from)
	if err != nil {
		return "", false
	}
	rest := "."
	for at := filepath.Clean(to); ; at = filepath.Dir(at) {
		if fi, err := os.Stat(at); err == nil && os.SameFile(top, fi) {
			return filepath.Join(into, rest), true
		}
		if at == "/" {
			return "", false
		}
		rest = filepath.Join(filepath.Base(at), rest)
	}
}

// turnLink turns a link that git has written for a copy.
func (r repo) turnLink(at string) error {
	to, err := os.Readlink(at)
	if err != nil {
		return err
	}
	in, ok := turned(to, r.home, r.dir)
	if !ok {
		return nil
	}
	if err := os.Remove(at); err != nil {
		return err
	}
	return os.Symlink(in, at)
}

// turnLinks turns all links of a copy that git has just filled, and has the
// agent's git leave those alone. Otherwise it would name them as changed, and
// could write the person's paths back.
func (r repo) turnLinks() error {
	files, err := r.tracked()
	if err != nil {
		return err
	}
	var kept []string
	for _, f := range files {
		if f.mode != link {
			continue
		}
		at := filepath.Join(r.dir, f.path)
		to, err := os.Readlink(at)
		if errors.Is(err, fs.ErrNotExist) {
			// A copy that is made again still has it as one to leave alone.
			to, err = r.ask("cat-file", "blob", strings.Fields(f.line)[1])
		}
		if err != nil {
			continue // the agent has put something else there
		}
		in, ok := turned(to, r.home, r.dir)
		if !ok {
			continue
		}
		if err := os.Remove(at); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(at), 0o777); err != nil {
			return err
		}
		if err := os.Symlink(in, at); err != nil {
			return err
		}
		kept = append(kept, f.path)
	}
	if len(kept) == 0 {
		return nil
	}
	_, err = r.do(zeroed(kept), "update-index", "-z", "--skip-worktree", "--stdin")
	return err
}

// moveLinks leads the turned links of a copy to where it is now.
func (r repo) moveLinks(old string) error {
	files, err := r.tracked()
	if err != nil {
		return err
	}
	for _, f := range files {
		if f.mode != link {
			continue
		}
		at := filepath.Join(r.dir, f.path)
		to, err := os.Readlink(at)
		rest, ok := strings.CutPrefix(to, old)
		if err != nil || !ok || rest != "" && rest[0] != '/' {
			continue
		}
		if err := os.Remove(at); err != nil {
			return err
		}
		if err := os.Symlink(r.dir+rest, at); err != nil {
			return err
		}
	}
	return nil
}

// turnedFrom reports whether a link of a copy is the one of a commit, only turned.
// It returns git's id for that one.
func (r repo) turnedFrom(commit, path, now string) (id string, ok bool, err error) {
	out, err := r.ask("ls-tree", "-z", commit, "--", path)
	f := strings.Fields(out)
	if err != nil || len(f) < 3 || f[0] != link {
		return "", false, err
	}
	was, err := r.ask("cat-file", "blob", f[2])
	if err != nil {
		return "", false, err
	}
	in, ok := turned(was, r.home, r.dir)
	return f[2], ok && in == now, nil
}

// turnBack stores the links of a copy that lead into it as the project would have
// them. One that the agent has made so leads into the project there, because the
// copy goes away.
func (r repo) turnBack(like string) error {
	files, err := r.tracked()
	if err != nil {
		return err
	}
	var fix strings.Builder
	for _, f := range files {
		if f.mode != link {
			continue
		}
		now, err := os.Readlink(filepath.Join(r.dir, f.path))
		if err != nil {
			continue
		}
		out, ok := turned(now, r.dir, r.home)
		if !ok {
			continue
		}
		id, same, err := r.turnedFrom(like, f.path, now)
		if err != nil {
			return err
		}
		if !same {
			if id, err = r.do(out, "hash-object", "-w", "--stdin"); err != nil {
				return err
			}
		}
		fix.WriteString(link + " " + strings.TrimSpace(id) + "\t" + f.path + "\x00")
	}
	if fix.Len() == 0 {
		return nil
	}
	_, err = r.do(fix.String(), "update-index", "-z", "--replace", "--index-info")
	return err
}

// onlyTurned drops the links of a copy that only differ from a commit because
// they were turned.
func (r repo) onlyTurned(commit string, ds []delta) []delta {
	return slices.DeleteFunc(ds, func(d delta) bool {
		now, err := os.Readlink(filepath.Join(r.dir, d.path))
		if _, ok := turned(now, r.dir, r.home); err != nil || !ok {
			return false
		}
		_, same, err := r.turnedFrom(commit, d.path, now)
		return err == nil && same
	})
}
