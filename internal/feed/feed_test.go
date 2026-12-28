package feed

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// place gives the test a folder for sockets of its own. A path to a socket has
// to be short.
func place(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "feed")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	t.Setenv("XDG_RUNTIME_DIR", d)
	return filepath.Join(d, "borderline", "sources")
}

func open(t *testing.T, id string) *Feed {
	t.Helper()
	f, err := Open(id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	return f
}

type reader struct {
	*testing.T
	*net.UnixConn
	lines *bufio.Scanner
}

func dial(t *testing.T, f *Feed) *reader {
	t.Helper()
	c, err := net.Dial("unix", f.path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	return &reader{t, c.(*net.UnixConn), bufio.NewScanner(c)}
}

func (r *reader) send(line string) {
	r.Helper()
	if _, err := r.Write([]byte(line + "\n")); err != nil {
		r.Fatal(err)
	}
}

func (r *reader) ask(kind string) {
	r.Helper()
	r.send(fmt.Sprintf(`{"protocol":"borderline.ipc.v1","kind":%q}`, kind))
}

// next is the next line, or "" at the end.
func (r *reader) next() string {
	r.Helper()
	if !r.lines.Scan() {
		if err := r.lines.Err(); errors.Is(err, os.ErrDeadlineExceeded) {
			r.Fatal("nothing came")
		}
		return ""
	}
	return r.lines.Text()
}

func (r *reader) says(want string) {
	r.Helper()
	if got := r.next(); got != want {
		r.Fatalf("got  %s\nwant %s", got, want)
	}
}

const ack = `{"protocol":"borderline.ipc.v1","kind":"hello_ack","read_only":true}`

func state(epoch int, items string) string {
	return fmt.Sprintf(`{"protocol":"borderline.ipc.v1","kind":"queue_snapshot","epoch":%d,"stale":false,"items":[%s]}`, epoch, items)
}

const card = `{"id":"1.claude.1","project_id":"site","agent_name":"Claude","state":"%s","summary":"%s","trusted_structured_approval":%t}`

func TestState(t *testing.T) {
	place(t)
	f := open(t, "a")
	r := dial(t, f)
	r.ask("hello")
	r.says(ack)
	r.ask("get_snapshot")
	r.says(state(0, ""))
	c := Card{ID: "1.claude.1", Project: "site", Agent: "Claude", State: Working}
	f.Show([]Card{c})
	r.ask("get_snapshot")
	r.says(state(1, fmt.Sprintf(card, "working", "", false)))
	f.Show([]Card{c}) // nothing new
	r.ask("watch")
	r.says(state(1, fmt.Sprintf(card, "working", "", false)))
	c.State, c.Summary, c.Approval = Blocked, "It asks for permission", true
	f.Show([]Card{c})
	r.says(state(2, fmt.Sprintf(card, "blocked", "It asks for permission", true)))
	r.ask("get_snapshot") // whether anybody is still there
	r.says(state(2, fmt.Sprintf(card, "blocked", "It asks for permission", true)))
	f.Show(nil)
	r.says(state(3, ""))
	f.Close()
	r.says("")
	if _, err := os.Stat(f.path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("the socket is still there", err)
	}
	f.Show([]Card{c}) // a window says things until its very end
	f.Close()
}

// A reader that is slow or gone never holds up the window, and always ends
// with the last state.
func TestManyChanges(t *testing.T) {
	place(t)
	f := open(t, "a")
	r := dial(t, f)
	r.ask("hello")
	r.says(ack)
	r.ask("watch")
	r.says(state(0, ""))
	long := strings.Repeat("x", 4000)
	for i := range 5000 {
		f.Show([]Card{{ID: fmt.Sprint(i), Summary: long}})
	}
	seen := 0
	for last := ""; last != "4999"; seen++ {
		var s snapshot
		if err := json.Unmarshal([]byte(r.next()), &s); err != nil {
			t.Fatal(err)
		}
		last = s.Items[0].ID
	}
	if seen > 100 {
		t.Fatalf("the reader got %d states, so nothing was left out", seen)
	}
}

// Nobody can do anything here but read.
func waits(t *testing.T, d time.Duration) {
	was := patience
	t.Cleanup(func() { patience = was })
	patience = d
}

var huge = []Card{{ID: "1", Summary: strings.Repeat("x", 4<<20)}} // more than a socket holds

// Nobody waits for a reader that takes nothing, least of all the window.
func TestStuckReader(t *testing.T) {
	waits(t, time.Hour)
	place(t)
	f := open(t, "a")
	f.Show(huge)
	r := dial(t, f)
	r.ask("hello")
	r.ask("watch")
	if _, err := r.Read(make([]byte, len(ack)+2)); err != nil { // so the feed is about to send all of that, or does already
		t.Fatal(err)
	}
	if _, err := r.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		for i := range 3 {
			f.Show([]Card{{ID: fmt.Sprint(i)}})
		}
		f.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		_ = r.Close()
		t.Fatal("it waits for the reader")
	}
}

// Such a reader is cut off, and so is one that says nothing.
func TestSilentReaders(t *testing.T) {
	waits(t, 50*time.Millisecond)
	place(t)
	f := open(t, "a")
	f.Show(huge)
	dial(t, f) // says nothing
	r := dial(t, f)
	r.ask("hello")
	r.ask("watch") // takes nothing
	b := make([]byte, len(ack)+2)
	if _, err := r.Read(b); err != nil {
		t.Fatal(err)
	}
	for range 400 {
		f.mu.Lock()
		n := len(f.open)
		f.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("somebody is still there")
}

func TestOnlyReading(t *testing.T) {
	place(t)
	f := open(t, "a")
	const no = `{"protocol":"borderline.ipc.v1","kind":"error","error":%q}`
	for name, x := range map[string]struct{ send, want string }{
		"no hello":        {`{"protocol":"borderline.ipc.v1","kind":"get_snapshot"}`, "say hello first"},
		"another version": {`{"protocol":"borderline.ipc.v2","kind":"hello"}`, "only borderline.ipc.v1 is spoken here"},
		"an approval":     {`{"protocol":"borderline.ipc.v1","kind":"approve"}`, `this can only be read, not "approve"`},
		"more in it":      {`{"protocol":"borderline.ipc.v1","kind":"hello","id":"1"}`, "that is not a request"},
		"two at once":     {`{"protocol":"borderline.ipc.v1","kind":"hello"}{}`, "that is not a request"},
		"not JSON":        {"y", "that is not a request"},
		"too long":        {strings.Repeat(" ", 2*maxRequest), "bufio: buffer full"},
	} {
		t.Run(name, func(t *testing.T) {
			r := dial(t, f)
			r.send(x.send)
			r.says(fmt.Sprintf(no, x.want))
			r.says("")
		})
	}
	t.Run("while it watches", func(t *testing.T) {
		r := dial(t, f)
		r.ask("hello")
		r.says(ack)
		r.ask("watch")
		r.says(state(0, ""))
		r.ask("approve")
		r.says("")
	})
	r := dial(t, f)
	r.ask("hello")
	r.says(ack)
}

func TestTooManyReaders(t *testing.T) {
	place(t)
	f := open(t, "a")
	var all []*reader
	for range maxReaders {
		r := dial(t, f)
		r.ask("hello")
		r.says(ack)
		r.ask("watch")
		r.says(state(0, ""))
		all = append(all, r)
	}
	dial(t, f).says("")
	_ = all[0].Close()
	for limit := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		r := dial(t, f)
		_, _ = r.Write([]byte(`{"protocol":"borderline.ipc.v1","kind":"hello"}` + "\n"))
		if r.next() == ack {
			return
		}
		if time.Now().After(limit) {
			t.Fatal("a reader that has gone still counts")
		}
	}
}

func TestSockets(t *testing.T) {
	dir := place(t)
	a, b := open(t, "a"), open(t, "b")
	// What a killed window leaves: a socket that nobody listens on.
	dead := filepath.Join(dir, filepath.Base(strings.Replace(a.path, "-a-", "-dead-", 1)))
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: dead, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	l.SetUnlinkOnClose(false)
	_ = l.Close()
	other := filepath.Join(dir, "another.sock")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c := open(t, "c")
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if want := []string{other, a.path, b.path, c.path}; fmt.Sprint(left) != fmt.Sprint(want) {
		t.Fatalf("there is %v, want %v", left, want)
	}
	if hidden, _ := filepath.Glob(filepath.Join(dir, ".*")); len(hidden) > 0 {
		t.Fatal("left behind:", hidden)
	}
	for path, want := range map[string]fs.FileMode{filepath.Dir(dir): fs.ModeDir | 0o700, dir: fs.ModeDir | 0o700, a.path: fs.ModeSocket | 0o600} {
		if fi, err := os.Stat(path); err != nil || fi.Mode() != want {
			t.Errorf("%s has the rights %v, want %v (%v)", path, fi.Mode(), want, err)
		}
	}
}

// The path to a socket can be too long. Then Open says so, and never makes one
// that nobody can connect to.
func TestLongPath(t *testing.T) {
	place(t)
	top := os.Getenv("XDG_RUNTIME_DIR")
	opened, failed := 0, 0
	for n := 1; n < 80; n++ {
		dir := filepath.Join(top, strings.Repeat("x", n))
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XDG_RUNTIME_DIR", dir)
		f, err := Open("a")
		if err != nil {
			failed++
			continue
		}
		opened++
		dial(t, f)
		f.Close()
	}
	if opened == 0 || failed == 0 {
		t.Fatalf("%d opened and %d failed", opened, failed)
	}
}

// Whoever asks again and again gets it slowly.
func TestManyRequests(t *testing.T) {
	place(t)
	f := open(t, "a")
	r := dial(t, f)
	began := time.Now()
	for range 5 {
		r.ask("hello")
		r.says(ack)
	}
	if d := time.Since(began); d < 2*breath {
		t.Fatalf("five answers took only %v", d)
	}
}

func TestNowhere(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")
	if _, err := Open("a"); !errors.Is(err, ErrNowhere) {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(t.TempDir(), "gone"))
	if _, err := Open("a"); !errors.Is(err, ErrNowhere) {
		t.Fatal(err)
	}
	if os.Getuid() == 0 { // the variable of another person, as sudo -E keeps it
		dir := t.TempDir()
		if err := os.Chown(dir, 1000, 1000); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XDG_RUNTIME_DIR", dir)
		if _, err := Open("a"); !errors.Is(err, ErrNowhere) {
			t.Fatal(err)
		}
		if left, _ := os.ReadDir(dir); len(left) > 0 {
			t.Fatal("root made", left)
		}
	}
	dir := place(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open("a"); err == nil {
		t.Fatal("others could look into this folder")
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := errors.Join(os.Chmod(filepath.Dir(dir), 0o700), os.Chmod(other, 0o700), os.Symlink(other, dir)); err != nil {
		t.Fatal(err)
	}
	if _, err := Open("a"); err == nil {
		t.Fatal("it follows a link")
	}
}
