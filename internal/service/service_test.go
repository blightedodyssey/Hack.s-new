package service

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/procs"
)

// board is a window that shows what was typed into it, and who watches.
type board struct {
	term Terminal
	dir  string

	mu      sync.Mutex
	typed   string
	w, h    int
	watched []int
	drawn   int
}

func (b *board) Init() tea.Cmd { return nil }

func (b *board) Update(m tea.Msg) (tea.Model, tea.Cmd) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch m := m.(type) {
	case tea.KeyPressMsg:
		switch m.Text {
		case "q":
			return b, tea.Quit
		case "l":
			return b, b.term.Leave()
		case "c":
			return b, b.term.Copy(b.typed)
		}
		b.typed += m.Text
	case tea.PasteMsg:
		b.typed += m.Content
	case tea.WindowSizeMsg:
		b.w, b.h = m.Width, m.Height
	}
	return b, nil
}

func (b *board) View() tea.View {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.drawn++
	v := tea.NewView("typed:" + b.typed)
	v.AltScreen = true
	return v
}

func (b *board) Watched(pid int) tea.Cmd {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.watched = append(b.watched, pid)
	return nil
}

func (b *board) Status() Status {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Status{Dir: b.dir, AtWork: len(b.typed)}
}

func (b *board) Close() []string { return []string{"closed " + b.dir} }

func (b *board) read(f func() bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return f()
}

// boards is a service of such windows.
type boards struct {
	t      *testing.T
	socket string
	ended  chan error
	stop   context.CancelFunc

	mu   sync.Mutex
	made []*board
}

func serve(t *testing.T) *boards {
	t.Helper()
	// The path to a socket can only have some hundred bytes.
	dir, err := os.MkdirTemp("", "bl-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv(procs.Variable, "") // the tests can be run by an agent
	was := byTool
	byTool = func([]proc) bool { return false }
	t.Cleanup(func() { byTool = was })
	ctx, stop := context.WithCancel(context.Background())
	s := &boards{t: t, socket: filepath.Join(dir, "s.sock"), ended: make(chan error, 1), stop: stop}
	go func() {
		s.ended <- Serve(ctx, s.socket, "v1", func(o Open, term Terminal) (Window, error) {
			if o.Dir == "/broken" {
				return nil, errors.New("no window for that")
			}
			b := &board{term: term, dir: o.Dir}
			s.mu.Lock()
			s.made = append(s.made, b)
			s.mu.Unlock()
			return b, nil
		})
	}()
	t.Cleanup(func() {
		stop()
		select {
		case <-s.ended:
		case <-time.After(20 * time.Second):
			t.Error("the service does not end")
		}
	})
	// The socket's file is there before it listens, and a dial in between is
	// refused. So wait until one gets through, as reach does. The service
	// drops a line that says nothing.
	s.until("the socket", func() bool {
		l, err := dial(s.socket)
		if err == nil {
			_ = l.c.Close()
		}
		return err == nil
	})
	return s
}

func (s *boards) until(what string, ok func() bool) {
	s.t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			s.t.Fatal("waited for " + what)
		}
	}
}

func (s *boards) board(i int) *board {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.made[i]
}

// open connects like a program in a terminal would.
func (s *boards) open(o Open) *line {
	s.t.Helper()
	l, err := dial(s.socket)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = l.c.Close() })
	if o.Protocol == 0 {
		o.Protocol = protocol
	}
	if o.Version == "" {
		o.Version = "v1"
	}
	if err := l.send(message{Open: &o}); err != nil {
		s.t.Fatal(err)
	}
	return l
}

// next reads until there is a message that is wanted.
func (s *boards) next(l *line, what string, want func(message) bool) message {
	s.t.Helper()
	_ = l.c.SetReadDeadline(time.Now().Add(20 * time.Second))
	for {
		m, err := l.read()
		if err != nil {
			s.t.Fatalf("waited for %s: %v", what, err)
		}
		if want(m) {
			return m
		}
	}
}

func (s *boards) shows(l *line, text string) {
	s.t.Helper()
	s.next(l, text, func(m message) bool { return m.Frame != nil && m.Frame.Content == text })
}

func press(l *line, text string) {
	_ = l.send(message{Key: &tea.Key{Text: text, Code: []rune(text)[0]}})
}

func isGone(m message) bool { return m.Gone != nil }

// What is done in the terminal reaches the window, and the window stays when
// the terminal goes. The next one sees it as it is then.
func TestAWindowOutlivesWhoShowsIt(t *testing.T) {
	s := serve(t)
	first := s.open(Open{Dir: "/a", PID: 11})
	s.next(first, "the window", func(m message) bool { return m.OK })
	_ = first.send(message{Size: &size{80, 24}})
	press(first, "a")
	text := "b"
	_ = first.send(message{Paste: &text})
	s.shows(first, "typed:ab")
	b := s.board(0)
	if !b.read(func() bool { return b.w == 80 && b.h == 24 }) {
		t.Errorf("the size is %dx%d", b.w, b.h)
	}
	_ = first.c.Close()
	s.until("nobody to watch", func() bool { return b.read(func() bool { return slices.Equal(b.watched, []int{11, 0}) }) })

	// Nothing is drawn while nobody looks, so nothing counts as seen.
	drawn := 0
	b.read(func() bool { drawn = b.drawn; return true })
	list, running, err := Windows(s.socket)
	if err != nil || !running || len(list) != 1 || list[0].Dir != "/a" || list[0].AtWork != 2 || list[0].Watched {
		t.Fatalf("%+v %v %v", list, running, err)
	}
	if !b.read(func() bool { return b.drawn == drawn }) {
		t.Error("it was drawn with nobody there")
	}

	second := s.open(Open{Dir: "/a", PID: 12})
	s.shows(second, "typed:ab")
	s.mu.Lock()
	made := len(s.made)
	s.mu.Unlock()
	if made != 1 {
		t.Errorf("%d windows were made", made)
	}
}

// Only one terminal shows a window. Leaving keeps the window.
func TestTakingOverAndLeaving(t *testing.T) {
	s := serve(t)
	first := s.open(Open{Dir: "/a"})
	s.shows(first, "typed:")
	second := s.open(Open{Dir: "/a"})
	if m := s.next(first, "the end", isGone); m.Gone.Why == "" || m.Gone.Left {
		t.Errorf("told %+v", m.Gone)
	}
	s.shows(second, "typed:")
	press(second, "x")
	press(second, "c")
	s.next(second, "the clipboard", func(m message) bool { return m.Clip != nil && *m.Clip == "x" })
	press(second, "l")
	if m := s.next(second, "the end", isGone); !m.Gone.Left || m.Gone.Why != "" {
		t.Errorf("told %+v", m.Gone)
	}
	if list, _, _ := Windows(s.socket); len(list) != 1 {
		t.Errorf("left: %+v", list)
	}
}

// Each folder has a window of its own. When the last one ends, so does the
// service.
func TestTheServiceEndsWithItsLastWindow(t *testing.T) {
	s := serve(t)
	a := s.open(Open{Dir: "/a"})
	s.shows(a, "typed:")
	b := s.open(Open{Dir: "/b"})
	s.shows(b, "typed:")
	press(a, "q")
	if m := s.next(a, "the end", isGone); !slices.Equal(m.Gone.Lines, []string{"closed /a"}) || m.Gone.Left {
		t.Errorf("told %+v", m.Gone)
	}
	if list, running, _ := Windows(s.socket); !running || len(list) != 1 || list[0].Dir != "/b" {
		t.Errorf("after one ended: %+v", list)
	}
	press(b, "q")
	s.next(b, "the end", isGone)
	select {
	case err := <-s.ended:
		s.ended <- err
		if err != nil {
			t.Error(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the service goes on without a window")
	}
	if _, running, err := Windows(s.socket); running || err != nil {
		t.Errorf("running %v, %v", running, err)
	}
}

// Stopping ends every window and hands over what they had to say.
func TestStop(t *testing.T) {
	s := serve(t)
	a := s.open(Open{Dir: "/a"})
	s.shows(a, "typed:")
	_, lines, running, err := Stop(s.socket)
	if err != nil || !running || !slices.Equal(lines, []string{"closed /a"}) {
		t.Fatalf("%q %v %v", lines, running, err)
	}
	s.next(a, "the end", isGone)
}

// A service that ends by itself hangs up on whoever has just connected. When it
// never read the question, nothing runs any more, and that is no error. When it
// did read it, nobody knows what became of it, and that is one.
func TestAskedWhileItEnds(t *testing.T) {
	for _, read := range []bool{false, true} {
		socket := filepath.Join(t.TempDir(), "s")
		ln, err := net.Listen("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			if read {
				_, _ = newLine(c).read()
			}
			_ = ln.Close()
			_ = c.Close()
		}()
		_, _, running, err := Stop(socket)
		if running != read || (err != nil) != read {
			t.Errorf("it read the question: %v. Stop says that it runs: %v, and %v", read, running, err)
		}
	}
}

func TestWhatIsRefused(t *testing.T) {
	s := serve(t)
	old := s.open(Open{Dir: "/a", Version: "v0"})
	if m := s.next(old, "a no", isGone); !strings.Contains(m.Gone.Why, "service stop") {
		t.Errorf("told %q", m.Gone.Why)
	}
	a := s.open(Open{Dir: "/a"})
	s.shows(a, "typed:")
	bad := s.open(Open{Dir: "/broken"})
	if m := s.next(bad, "a no", isGone); m.Gone.Why != "no window for that" {
		t.Errorf("told %q", m.Gone.Why)
	}
	if err := Serve(context.Background(), s.socket, "v1", nil); !errors.Is(err, ErrRunning) {
		t.Errorf("a second service: %v", err)
	}
}

// While another program has the terminal, such as for a sign-in, nothing is
// taken. All is read all the same, and only the newest picture is kept.
func TestPicturesDoNotPileUp(t *testing.T) {
	in := newInbox()
	picture := func(s string) message { return message{Frame: &frame{Content: s}} }
	text := "copied"
	for _, m := range []tea.Msg{picture("1"), picture("2"), message{Clip: &text}, picture("3"), picture("4"), lost{}} {
		in.put(m)
	}
	var got []string
	for m, ok := in.take(); ok; m, ok = in.take() {
		switch m := m.(type) {
		case lost:
			got = append(got, "lost")
		case message:
			if m.Frame != nil {
				got = append(got, m.Frame.Content)
			} else {
				got = append(got, *m.Clip)
			}
		}
	}
	if want := []string{"2", "copied", "4", "lost"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A service that is stopped the moment it has made a window still ends.
func TestStopAtOnce(t *testing.T) {
	for range 20 {
		s := serve(t)
		l := s.open(Open{Dir: "/a"})
		s.next(l, "the window", func(m message) bool { return m.OK })
		s.stop()
		select {
		case err := <-s.ended:
			s.ended <- err
		case <-time.After(20 * time.Second):
			t.Fatal("it does not end")
		}
	}
}

// The start of the program sends a size of nothing, at a time of its own. It
// does not take the place of the size of the terminal that looks.
func TestASizeOfNothingIsNotASize(t *testing.T) {
	b := &board{}
	m := hosted{&host{w: b}}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.Update(tea.WindowSizeMsg{})
	if b.w != 80 || b.h != 24 {
		t.Errorf("the size is %dx%d", b.w, b.h)
	}
}
