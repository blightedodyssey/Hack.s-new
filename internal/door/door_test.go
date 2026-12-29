package door

import (
	"bufio"
	"errors"
	"fmt"
	"io"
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
	began := time.Now()
	got := ask(t, path, look, fmt.Sprintf(show, "2.codex.3"), look, fmt.Sprintf(show, "9.claude.1"))
	want := `{"protocol":"borderline.door.v1","kind":"here","tile":"1.claude.1","window":"0xab"}
{"protocol":"borderline.door.v1","kind":"here","tile":"2.codex.3","window":"0xab","busy":true}
{"protocol":"borderline.door.v1","kind":"here","tile":"2.codex.3","window":"0xab"}
{"protocol":"borderline.door.v1","kind":"no","why":"gone"}`
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if time.Since(began) < breath {
		t.Error("somebody who asks again and again is not slowed down")
	}
}

// Too late is when whoever asked can have given up.
func TestLate(t *testing.T) {
	d, path := open(t)
	go func() {
		c, err := net.Dial("unix", path)
		if err == nil {
			fmt.Fprintln(c, look)
			<-t.Context().Done()
			_ = c.Close()
		}
	}()
	r, _ := d.Next()
	if now := r.At; r.Late(now.Add(sock.Patience)) || !r.Late(now.Add(sock.Patience+1)) {
		t.Fatal("it is late at the wrong time")
	}
}

// A window that does something else for long is busy, whether it has heard the
// request or not.
func TestWindowIsAway(t *testing.T) {
	defer func(was time.Duration) { limit = was }(limit)
	limit = 50 * time.Millisecond
	d, path := open(t)
	const busy = `{"protocol":"borderline.door.v1","kind":"no","why":"busy"}`
	if got := ask(t, path, look); got != busy {
		t.Fatal("unheard:", got)
	}
	heard := make(chan Request, 1)
	go func() { r, _ := d.Next(); heard <- r }()
	if got := ask(t, path, look); got != busy {
		t.Fatal("unanswered:", got)
	}
	r := <-heard
	r.Is(Here{}) // Too late, and this holds up nobody.
	d.Close()
}

// Somebody who says nothing keeps others out only for a moment.
func TestSilentCallers(t *testing.T) {
	d, path := open(t)
	go func() {
		for r, ok := d.Next(); ok; r, ok = d.Next() {
			r.Is(Here{})
		}
	}()
	var silent []net.Conn
	for range maxCallers + 1 {
		c, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(20 * time.Second))
		silent = append(silent, c)
	}
	hangsUp := func(c net.Conn) {
		t.Helper()
		if _, err := c.Read(make([]byte, 1)); err != io.EOF {
			t.Fatal("nobody hung up:", err)
		}
	}
	hangsUp(silent[maxCallers]) // the one too many, at once
	_ = silent[0].SetDeadline(time.Now().Add(20 * time.Millisecond))
	if _, err := silent[0].Read(make([]byte, 1)); err == io.EOF {
		t.Fatal("it did not come at once")
	}
	for _, c := range silent[1:maxCallers] {
		hangsUp(c)
	}
	for limit := time.Now().Add(20 * time.Second); ask(t, path, look) != `{"protocol":"borderline.door.v1","kind":"here"}`; {
		if time.Now().After(limit) {
			t.Fatal("the door stays shut")
		}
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
		look + `}garbage`:            "that is not a request",
		look + `]{"kind":"approve"}`: "that is not a request",
		`show`:                       "that is not a request",
		``:                           "that is not a request",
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

// A window that closes does not wait for somebody that it has not heard yet.
func TestCloseUnheard(t *testing.T) {
	defer func(was time.Duration) { limit = was }(limit)
	limit = time.Hour
	d, path := open(t)
	got, closed := make(chan string, 1), make(chan struct{})
	go func() { got <- ask(t, path, look) }()
	time.Sleep(50 * time.Millisecond) // until it has asked, most likely
	go func() { d.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(20 * time.Second):
		t.Fatal("the window does not close")
	}
	if s := <-got; s != "" {
		t.Fatal("it says", s)
	}
}

// A window that closes hangs up on somebody who waits for an answer, and does
// not wait for them. Its name is gone by then.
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
