package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// ErrOpen means that another window has the session.
var ErrOpen = errors.New("this session is open in another window")

// Held is the right to use a session. Only one window has it at a time.
type Held struct{ file *os.File }

func lockPath(id string) string { return filepath.Join(folder(), id+".lock") }

// aMoment is how long Lock waits before it tries again.
var aMoment = 20 * time.Millisecond

// Lock takes a session for this window, or returns ErrOpen. The system lets
// go of the lock when Border-line ends, also after a crash.
func Lock(id string) (*Held, error) {
	if !okID.MatchString(id) {
		return nil, errID
	}
	if err := os.MkdirAll(folder(), 0o700); err != nil {
		return nil, err
	}
	for try := 1; ; try++ {
		f, err := os.OpenFile(lockPath(id), os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return nil, err
		}
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		// Two that look don't keep each other out, but a window does.
		looks := errors.Is(err, syscall.EWOULDBLOCK) && syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) == nil
		if err == nil && current(f, id) {
			return &Held{f}, nil
		}
		f.Close()
		switch {
		case err == nil:
			// Another window deleted the session, and this file with it, after
			// it was opened here. Its lock is worth nothing.
		case looks && try < 10:
			// Somebody is only looking, see Open. That takes no time.
			time.Sleep(aMoment)
		case errors.Is(err, syscall.EWOULDBLOCK):
			return nil, ErrOpen
		case !errors.Is(err, syscall.EINTR):
			return nil, fmt.Errorf("the session could not be locked: %w", err)
		}
	}
}

// current reports whether the locked file is still the one that others open.
func current(f *os.File, id string) bool {
	mine, err := f.Stat()
	if err != nil {
		return false
	}
	now, err := os.Stat(lockPath(id))
	return err == nil && os.SameFile(mine, now)
}

// Open reports whether a window has the session open. It only looks: it does
// not make the file, and two that look at once are not in each other's way. Who
// wants to take the session just then tries again.
func Open(id string) bool {
	f, err := os.Open(lockPath(id))
	if err != nil {
		return false
	}
	defer f.Close()
	return errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB), syscall.EWOULDBLOCK)
}

// Release lets another window open the session.
func (h *Held) Release() {
	if h != nil {
		_ = h.file.Close()
	}
}
