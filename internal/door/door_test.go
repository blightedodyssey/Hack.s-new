package door

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/sock"
)

// open makes a door in a folder of its own. A path to a socket has to be short.
func open(t *testing.T) (*Door, string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "door")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	d, err := Open("a")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	all, _ := filepath.Glob(filepath.Join(dir, "borderline", "doors", "*.sock"))
	if len(all) != 1 {
		t.Fatal("there is not one socket, but", all)
	}
	return d, all[0]
}

// ask sends lines on one connection and returns all that comes back.
func ask(t *testing.T, path string, lines ...string) string {
	t.Helper()
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := c.Write([]byte(strings.Join(lines, "\n") + "\n")); err != nil {
		t.Fatal(err)
	}
	_ = c.(*net.UnixConn).CloseWrite()
	var got []string
	r := bufio.NewScanner(c)
	for r.Scan() {
		got = append(got, r.Text())
	}
	if errors.Is(r.Err(), os.ErrDeadlineExceeded) {
		t.Fatal("nothing came")
	}
	return strings.Join(got, "\n")
}

const (
	look = `{"protocol":"borderline.door.v1","kind":"look"}`
	show = `{"protocol":"borderline.door.v1","kind":"show","tile":%q}`
)

func TestLookAndShow(t *testing.T) {
	d, path := open(t)
	go func() {
		at := "1.claude.1"
		for {
			r, ok := d.Next()
			switch {
			case !ok:
				return
			case r.Show == "9.claude.1":
				r.Not(Gone)
				continue
			case r.Show != "":
				at = r.Show
			}
			r.Is(Here{Tile: at, Window: "0xab", Busy: r.Show != ""})
		}
	}()
	got := ask(t, path, look, fmt.Sprintf(show, "2.codex.3"), look, fmt.Sprintf(show, "9.claude.1"))
	want := `{"protocol":"borderline.door.v1","kind":"here","tile":"1.claude.1","window":"0xab"}
{"protocol":"borderline.door.v1","kind":"here","tile":"2.codex.3","window":"0xab","busy":true}
{"protocol":"borderline.door.v1","kind":"here","tile":"2.codex.3","window":"0xab"}
{"protocol":"borderline.door.v1","kind":"no","why":"gone"}`
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

// There is no word for anything but looking and going to a tile, and the window
// never hears of one that somebody tries.
func TestNothingElse(t *testing.T) {
	d, path := open(t)
	heard := make(chan struct{})
	go func() {
		if _, ok := d.Next(); ok {
			t.Error("the window was asked something")
		}
		close(heard)
	}()
	const only = "this door only knows look, and show with a tile, not "
	for line, why := range map[string]string{
		`{"protocol":"borderline.door.v1","kind":"approve","tile":"1.claude.1"}`:               only + `\"approve\"`,
		`{"protocol":"borderline.door.v1","kind":"type","tile":"1.claude.1"}`:                  only + `\"type\"`,
		`{"protocol":"borderline.door.v1","kind":"show","tile":"1.claude.1","text":"yes"}`:     "that is not a request",
		`{"protocol":"borderline.door.v1","kind":"show","tile":"1.claude.1"}{"kind":"answer"}`: "that is not a request",
		`{"protocol":"borderline.door.v1","kind":"look","tile":"1.claude.1"}`:                  only + `\"look\"`,
		`{"protocol":"borderline.door.v1","kind":"show"}`:                                      only + `\"show\"`,
		`{"protocol":"borderline.door.v1","kind":"show","tile":""}`:                            only + `\"show\"`,
		`{"protocol":"borderline.ipc.v1","kind":"look"}`:                                       "only borderline.door.v1 is spoken here",
		`{"protocol":"borderline.door.v1","kind":["show"]}`:                                    "that is not a request",
		`show`: "that is not a request",
		``:     "that is not a request",
	} {
		// It hangs up after that, so a second line gets no answer.
		if got, want := ask(t, path, line, look), `{"protocol":"borderline.door.v1","kind":"no","why":"`+why+`"}`; got != want {
			t.Errorf("%s\ngot  %s\nwant %s", line, got, want)
		}
	}
	if got := ask(t, path, strings.Repeat(" ", 2*maxRequest)+look); got != "" {
		t.Errorf("a line that is too long got %s", got)
	}
	d.Close()
	<-heard
}

// A window that closes hangs up on somebody who waits for an answer, and does
// not wait for them.
func TestClose(t *testing.T) {
	d, path := open(t)
	for _, taken := range []bool{false, true} {
		got := make(chan string)
		go func() { got <- ask(t, path, look) }()
		if taken { // the window has heard it, and closes instead of an answer
			r, ok := d.Next()
			if !ok {
				t.Fatal("the door is closed")
			}
			d.Close()
			r.Is(Here{})
			if s := <-got; s != "" {
				t.Fatal("it says", s)
			}
			break
		}
		r, _ := d.Next()
		r.Not(Busy)
		<-got
	}
	if _, ok := d.Next(); ok {
		t.Fatal("somebody is still at the door")
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("the socket is still there", err)
	}
	d.Close()
}

func TestNowhere(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")
	if d, err := Open("a"); d != nil || !errors.Is(err, sock.ErrNowhere) {
		t.Fatal(d, err)
	}
}
