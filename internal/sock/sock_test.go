package sock

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hangUp(*Socket, net.Conn) {}

// place gives the test a folder for sockets of its own. A path to a socket has
// to be short.
func place(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "sock")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	t.Setenv("XDG_RUNTIME_DIR", d)
	return filepath.Join(d, "borderline", "sources")
}

func open(t *testing.T, id string) *Socket {
	t.Helper()
	s, err := Open("sources", id, 1, hangUp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestSockets(t *testing.T) {
	dir := place(t)
	a, b := open(t, "a"), open(t, "b")
	// What a killed window leaves: a socket that nobody listens on.
	dead := filepath.Join(dir, filepath.Base(strings.Replace(a.Path, "-a-", "-dead-", 1)))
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
	if want := []string{other, a.Path, b.Path, c.Path}; fmt.Sprint(left) != fmt.Sprint(want) {
		t.Fatalf("there is %v, want %v", left, want)
	}
	if hidden, _ := filepath.Glob(filepath.Join(dir, ".*")); len(hidden) > 0 {
		t.Fatal("left behind:", hidden)
	}
	for path, want := range map[string]fs.FileMode{filepath.Dir(dir): fs.ModeDir | 0o700, dir: fs.ModeDir | 0o700, a.Path: fs.ModeSocket | 0o600} {
		if fi, err := os.Stat(path); err != nil || fi.Mode() != want {
			t.Errorf("%s has the rights %v, want %v (%v)", path, fi.Mode(), want, err)
		}
	}
}

func TestNowhere(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")
	if _, err := Open("sources", "a", 1, hangUp); !errors.Is(err, ErrNowhere) {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(t.TempDir(), "gone"))
	if _, err := Open("sources", "a", 1, hangUp); !errors.Is(err, ErrNowhere) {
		t.Fatal(err)
	}
	dir := place(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open("sources", "a", 1, hangUp); err == nil {
		t.Fatal("others could look into this folder")
	}
}
