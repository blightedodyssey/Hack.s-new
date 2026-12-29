// Package edit writes a change to a file that belongs to the person. Whoever
// made the change shows it first. The old file is kept, and nothing is
// written over a newer version.
package edit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
)

// Edit is a change to one of the person's own files, to show before making.
type Edit struct {
	Path    string
	Added   string // the lines that go in
	Removed string // the lines that go out
	Result  []byte
	Old     []byte
	Perm    os.FileMode // for a file that does not exist yet; 0 means 0644
	// Before runs just before the file is written and Done right after it, if
	// they are set. If Before fails, the file stays as it is.
	Before, Done func() error
}

// Follow follows links to the file they lead to, which may not exist yet. A
// link into a dotfiles folder has to stay a link.
func Follow(path string) (string, error) {
	for range 40 {
		if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
			path = filepath.Join(dir, filepath.Base(path))
		}
		to, err := os.Readlink(path)
		if err != nil {
			return path, nil // not a link
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(path), to)
		}
		path = to
	}
	return "", fmt.Errorf("%s is a link that leads in a circle", path)
}

// Apply writes an edit and keeps a copy of the old file next to it. It
// refuses if the file changed since the edit was shown.
func (e *Edit) Apply() (backup string, err error) {
	err = config.Locked(func() error {
		backup, err = e.apply()
		return err
	})
	return backup, err
}

func (e *Edit) apply() (backup string, err error) {
	path, err := Follow(e.Path)
	if err != nil {
		return "", err
	}
	now, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if string(now) != string(e.Old) {
		return "", fmt.Errorf("%s changed in the meantime, so I left it alone", e.Path)
	}
	if e.Before != nil {
		if err := e.Before(); err != nil {
			return "", err
		}
	}
	perm := e.Perm
	if perm == 0 {
		perm = 0o644
	}
	if fi, err := os.Stat(path); err == nil {
		perm = fi.Mode().Perm()
		if backup, err = keep(path, now, perm); err != nil {
			return "", err
		}
	}
	if err := config.WriteFile(path, e.Result, perm); err != nil || e.Done == nil {
		return backup, err
	}
	if err := e.Done(); err != nil {
		return backup, fmt.Errorf("%s was changed, but then: %w", config.Short(e.Path), err)
	}
	return backup, nil
}

// keep writes a backup under a name that nothing has yet.
func keep(path string, data []byte, perm os.FileMode) (string, error) {
	base := fmt.Sprintf("%s.%s-backup-%s", path, brand.Name, time.Now().Format("20060102-150405"))
	for n, to := 2, base; ; n, to = n+1, fmt.Sprintf("%s-%d", base, n) {
		f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if err = errors.Join(err, f.Close()); err != nil {
			return "", errors.Join(err, os.Remove(to)) // half a backup is none
		}
		return to, nil
	}
}
