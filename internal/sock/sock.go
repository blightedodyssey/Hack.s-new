// Package sock makes the sockets through which programs on the desktop reach a
// window. Only programs of the same person can connect. What they can say is up
// to the packages that use this.
package sock

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/brand"
)

// ErrNowhere means that this computer has no folder for sockets, because
// nobody is signed in to a desktop.
var ErrNowhere = errors.New("there is no folder for sockets (XDG_RUNTIME_DIR)")

// Patience is how long to wait for a program that says nothing or takes
// nothing.
const Patience = 2 * time.Second

// Socket is one socket of a window.
type Socket struct {
	Path string

	most    int
	serve   func(*Socket, net.Conn)
	done    chan struct{}
	socket  *net.UnixListener
	serving sync.WaitGroup

	mu     sync.Mutex
	open   map[net.Conn]bool
	closed bool
}

// ours reports whether a file belongs to the person who runs this.
func ours(fi fs.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

// folder returns the folder for one kind of socket. The one above it belongs to
// the service of the desktop's bar.
func folder(kind string) (string, error) {
	d := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(d) {
		return "", ErrNowhere
	}
	// Root would make a folder in there that the person could not use.
	if st, err := os.Stat(d); err != nil || !ours(st) {
		return "", ErrNowhere // the variable is from another person, or from a desktop that has gone
	}
	d = filepath.Join(d, "borderline")
	for _, dir := range []string{d, filepath.Join(d, kind)} {
		if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		fi, err := os.Lstat(dir)
		if err != nil {
			return "", err
		}
		if !fi.IsDir() || !ours(fi) || fi.Mode().Perm()&0o077 != 0 {
			return "", fmt.Errorf("%s is not a folder that only you can use", dir)
		}
	}
	return filepath.Join(d, kind), nil
}

// Open makes a socket of one kind for the window with this session. serve runs
// for each connection, for at most so many at a time.
func Open(kind, id string, most int, serve func(*Socket, net.Conn)) (*Socket, error) {
	dir, err := folder(kind)
	if err != nil {
		return nil, err
	}
	sweep(dir)
	// No other window ever has the same name, also not a later one with this
	// session. So sweep in another window can't mistake it for a dead one.
	name := fmt.Sprintf("%s-%s-%d", brand.Name, id, os.Getpid())
	s := &Socket{Path: filepath.Join(dir, name+".sock"), most: most, serve: serve, done: make(chan struct{}), open: map[net.Conn]bool{}}
	// It gets its name only when it answers, so nobody finds one that doesn't.
	// The path to a socket can only have some hundred bytes, and this one is
	// the longer of the two. So one that is too long fails right here.
	early := filepath.Join(dir, "."+name+".sock")
	if s.socket, err = net.ListenUnix("unix", &net.UnixAddr{Name: early, Net: "unix"}); err != nil {
		return nil, err
	}
	s.socket.SetUnlinkOnClose(false) // it has another name by then
	if err = os.Chmod(early, 0o600); err == nil {
		err = os.Rename(early, s.Path)
	}
	if err != nil {
		_ = s.socket.Close()
		_ = os.Remove(early)
		return nil, err
	}
	s.serving.Go(s.accept)
	return s, nil
}

// sweep removes the sockets of windows that were killed. Nothing listens on
// those any more.
func sweep(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, brand.Name+"-*.sock"))
	for _, path := range old {
		c, err := net.DialTimeout("unix", path, Patience)
		if err == nil {
			_ = c.Close()
		} else if errors.Is(err, syscall.ECONNREFUSED) {
			_ = os.Remove(path)
		}
	}
}

// Go runs f for a connection, beside its serve. Close waits for it.
func (s *Socket) Go(f func()) { s.serving.Go(f) }

// Done is closed once Close has taken the socket away.
func (s *Socket) Done() <-chan struct{} { return s.done }

// Close takes the socket away and hangs up on everybody.
func (s *Socket) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	// First of all, so that somebody who looks again finds nothing.
	_ = os.Remove(s.Path)
	_ = s.socket.Close()
	close(s.done)
	for c := range s.open {
		_ = c.Close()
	}
	s.mu.Unlock()
	s.serving.Wait()
}

func (s *Socket) accept() {
	for {
		c, err := s.socket.AcceptUnix()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(100 * time.Millisecond) // too many open files, for example
			continue
		}
		s.mu.Lock()
		ok := !s.closed && len(s.open) < s.most && mine(c)
		if ok {
			s.open[c] = true
		}
		s.mu.Unlock()
		if !ok {
			_ = c.Close()
			continue
		}
		s.serving.Go(func() {
			s.serve(s, c)
			s.mu.Lock()
			delete(s.open, c)
			s.mu.Unlock()
			_ = c.Close()
		})
	}
}

// mine reports whether the other side is a program of the same person.
func mine(c *net.UnixConn) bool {
	raw, err := c.SyscallConn()
	if err != nil {
		return false
	}
	ok := false
	err = raw.Control(func(fd uintptr) {
		who, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		ok = err == nil && int(who.Uid) == os.Getuid()
	})
	return err == nil && ok
}
