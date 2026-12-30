// Package feed offers what the tiles of a window do to the panel in the
// desktop's bar. It can only be read: whatever a reader sends, no agent and no
// tile hears of it. Border-line works the same when nobody reads.
//
// Each window has a socket of its own in $XDG_RUNTIME_DIR/borderline/sources.
// Any program that speaks this language can put one there, and the panel's
// service finds it by itself. The language is that of the service,
// borderline.ipc.v1: one JSON object on each line. A reader says hello, and
// then asks for the state once (get_snapshot) or for the state now and after
// every change (watch).
package feed

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/brand"
)

// Card is what one tile does.
type Card struct {
	ID      string `json:"id"` // unique in this window
	Project string `json:"project_id"`
	Agent   string `json:"agent_name"`
	State   string `json:"state"`
	Summary string `json:"summary"` // the reason, in the app's words
	// Approval is on when the agent itself asked for permission. A tile that
	// waits for something else is only blocked.
	Approval bool `json:"trusted_structured_approval"`
}

// What a tile can do, in the words of the panel's service.
const (
	Idle    = "idle"
	Working = "working"
	Blocked = "blocked" // it waits for the person
	Done    = "done"
	Unknown = "unknown"
)

// ErrNowhere means that this computer has no folder for sockets, because
// nobody is signed in to a desktop.
var ErrNowhere = errors.New("there is no folder for sockets (XDG_RUNTIME_DIR)")

const (
	protocol   = "borderline.ipc.v1"
	maxRequest = 1 << 10 // bytes; a request has two short words
	maxReaders = 16
	// breath is the shortest time between two states for one reader. An agent
	// that changes its mind a thousand times a second must not keep the bar busy.
	breath = 100 * time.Millisecond
)

// patience is for a reader that says nothing, or takes nothing.
var patience = 2 * time.Second

type (
	request struct {
		Protocol string `json:"protocol"`
		Kind     string `json:"kind"`
	}
	hello struct {
		request
		ReadOnly bool `json:"read_only"`
	}
	refusal struct {
		request
		Error string `json:"error"`
	}
	snapshot struct {
		request
		Epoch uint64 `json:"epoch"`
		Stale bool   `json:"stale"`
		Items []Card `json:"items"`
	}
)

// Feed is the socket of one window.
type Feed struct {
	path    string
	socket  *net.UnixListener
	readers sync.WaitGroup

	mu      sync.Mutex
	cards   []Card
	epoch   uint64
	changed chan struct{} // closed at the next change
	open    map[net.Conn]bool
	closed  bool
}

// ours reports whether a file belongs to the person who runs this.
func ours(fi fs.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

func folder() (string, error) {
	d := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(d) {
		return "", ErrNowhere
	}
	// Root would make a folder in there that the person could not use.
	if st, err := os.Stat(d); err != nil || !ours(st) {
		return "", ErrNowhere // the variable is from another person, or from a desktop that has gone
	}
	d = filepath.Join(d, "borderline") // the service's own folder
	for _, dir := range []string{d, filepath.Join(d, "sources")} {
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
	return filepath.Join(d, "sources"), nil
}

// Folder makes the folder for Border-line's sockets, which only the person can
// use, and returns it.
func Folder() (string, error) {
	d, err := folder()
	if err != nil {
		return "", err
	}
	return filepath.Dir(d), nil
}

// Open makes the socket of a window. The id is that of its session.
func Open(id string) (*Feed, error) {
	dir, err := folder()
	if err != nil {
		return nil, err
	}
	sweep(dir)
	// No other window ever has the same name, also not a later one with this
	// session. So sweep in another window can't mistake it for a dead one.
	name := fmt.Sprintf("%s-%s-%d", brand.Name, id, os.Getpid())
	f := &Feed{path: filepath.Join(dir, name+".sock"), changed: make(chan struct{}), open: map[net.Conn]bool{}}
	// It gets its name only when it answers, so nobody finds one that doesn't.
	// The path to a socket can only have some hundred bytes, and this one is
	// the longer of the two. So one that is too long fails right here.
	early := filepath.Join(dir, "."+name+".sock")
	if f.socket, err = net.ListenUnix("unix", &net.UnixAddr{Name: early, Net: "unix"}); err != nil {
		return nil, err
	}
	f.socket.SetUnlinkOnClose(false) // it has another name by then
	if err = os.Chmod(early, 0o600); err == nil {
		err = os.Rename(early, f.path)
	}
	if err != nil {
		_ = f.socket.Close()
		_ = os.Remove(early)
		return nil, err
	}
	f.readers.Go(f.accept)
	return f, nil
}

// sweep removes the sockets of windows that were killed. Nothing listens on
// those any more.
func sweep(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, brand.Name+"-*.sock"))
	for _, path := range old {
		c, err := net.DialTimeout("unix", path, patience)
		if err == nil {
			_ = c.Close()
		} else if errors.Is(err, syscall.ECONNREFUSED) {
			_ = os.Remove(path)
		}
	}
}

// Show says what the tiles do now. It never waits for a reader.
func (f *Feed) Show(cards []Card) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed || slices.Equal(cards, f.cards) {
		return
	}
	f.cards = slices.Clone(cards)
	f.epoch++
	close(f.changed)
	f.changed = make(chan struct{})
}

// Close takes the socket away and hangs up on every reader.
func (f *Feed) Close() {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return
	}
	f.closed = true
	// First of all, so that a reader who looks again finds nothing.
	_ = os.Remove(f.path)
	_ = f.socket.Close()
	for c := range f.open {
		_ = c.Close()
	}
	f.mu.Unlock()
	f.readers.Wait()
}

func (f *Feed) now() (snapshot, <-chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := f.cards
	if items == nil {
		items = []Card{} // a reader expects a list
	}
	return snapshot{request: request{protocol, "queue_snapshot"}, Epoch: f.epoch, Items: items}, f.changed
}

func (f *Feed) accept() {
	for {
		c, err := f.socket.AcceptUnix()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(breath) // too many open files, for example
			continue
		}
		f.mu.Lock()
		ok := !f.closed && len(f.open) < maxReaders && Mine(c)
		if ok {
			f.open[c] = true
		}
		f.mu.Unlock()
		if !ok {
			_ = c.Close()
			continue
		}
		f.readers.Go(func() {
			f.serve(c)
			f.mu.Lock()
			delete(f.open, c)
			f.mu.Unlock()
			_ = c.Close()
		})
	}
}

// Mine reports whether the other end of a socket is a program of the same person.
func Mine(c *net.UnixConn) bool {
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

func (f *Feed) serve(c net.Conn) {
	r := bufio.NewReaderSize(c, maxRequest)
	for asked := 0; ; asked++ {
		_ = c.SetReadDeadline(time.Now().Add(patience))
		kind, err := read(r)
		if err == nil && asked == 0 && kind != "hello" {
			err = errors.New("say hello first")
		}
		if err != nil {
			_ = write(c, refusal{request{protocol, "error"}, err.Error()})
			return
		}
		if asked > 2 { // Whoever asks again and again gets it slowly.
			time.Sleep(breath)
		}
		switch kind {
		case "hello":
			err = write(c, hello{request{protocol, "hello_ack"}, true})
		case "get_snapshot":
			now, _ := f.now()
			err = write(c, now)
		case "watch":
			f.watch(c, r)
			return
		}
		if err != nil {
			return
		}
	}
}

// watch sends the state now and after every change, until the reader hangs up.
// Meanwhile it can ask for the state, which shows that the window still answers.
func (f *Feed) watch(c net.Conn, r *bufio.Reader) {
	_ = c.SetReadDeadline(time.Time{})
	asked, gone, over := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer close(over)
	f.readers.Go(func() {
		defer close(gone)
		for {
			if kind, err := read(r); err != nil || kind != "get_snapshot" {
				return
			}
			select {
			case asked <- struct{}{}:
			case <-over:
				return
			}
		}
	})
	for {
		now, changed := f.now()
		if write(c, now) != nil {
			return
		}
		time.Sleep(breath)
		select {
		case <-changed:
		case <-asked:
		case <-gone:
			return
		}
	}
}

// read returns what a reader asks for.
func read(r *bufio.Reader) (string, error) {
	line, err := r.ReadSlice('\n')
	if err != nil {
		return "", err
	}
	var q request
	d := json.NewDecoder(bytes.NewReader(line))
	d.DisallowUnknownFields()
	if err := d.Decode(&q); err != nil || d.More() {
		return "", errors.New("that is not a request")
	}
	switch {
	case q.Protocol != protocol:
		return "", errors.New("only " + protocol + " is spoken here")
	case !slices.Contains([]string{"hello", "get_snapshot", "watch"}, q.Kind):
		return "", errors.New("this can only be read, not " + fmt.Sprintf("%.40q", q.Kind))
	}
	return q.Kind, nil
}

func write(c net.Conn, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_ = c.SetWriteDeadline(time.Now().Add(patience))
	_, err = c.Write(append(b, '\n'))
	return err
}
