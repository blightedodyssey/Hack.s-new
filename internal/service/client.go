package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/feed"
)

// Socket is where the service of one data folder listens. A program with
// another one, such as one that is being tried with an empty home folder, gets
// a service of its own.
func Socket(data string) (string, error) {
	dir, err := feed.Folder()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(data))
	return filepath.Join(dir, "window-"+hex.EncodeToString(sum[:4])+".sock"), nil
}

// bigLog is when the service's log is begun anew.
const bigLog = 1 << 20

// Start runs a service of its own, which goes on when this program and its
// terminal are gone. What it prints goes into log.
func Start(log string, path string, args ...string) error {
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if fi, err := os.Stat(log); err == nil && fi.Size() > bigLog {
		flags |= os.O_TRUNC
	}
	if err := os.MkdirAll(filepath.Dir(log), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(log, flags, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := exec.Command(path, args...)
	cmd.Stdout, cmd.Stderr = f, f
	cmd.Dir, _ = os.UserHomeDir()
	// A session of its own, so that closing the terminal does not end it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func dial(socket string) (*line, error) {
	c, err := net.DialTimeout("unix", socket, patience)
	if err != nil {
		return nil, err
	}
	u, ok := c.(*net.UnixConn)
	if !ok || !feed.Mine(u) {
		_ = c.Close()
		return nil, errors.New("the service's socket belongs to another user")
	}
	return newLine(c), nil
}

// reach connects to the service, and starts one when there is none.
func reach(socket string, start func() error) (*line, error) {
	if l, err := dial(socket); err == nil {
		return l, nil
	}
	if err := start(); err != nil {
		return nil, fmt.Errorf("the service could not be started: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	for {
		l, err := dial(socket)
		if err == nil {
			return l, nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("the service was started, but does not answer: %w", err)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Windows asks what the service's windows are at. running is false when there
// is no service.
func Windows(socket string) (list []Status, running bool, err error) {
	list, _, running, err = ask(socket, message{Status: true})
	return list, running, err
}

// Stop ends the service and all its windows. It returns what they were at, and
// what the person should know.
func Stop(socket string) (list []Status, lines []string, running bool, err error) {
	return ask(socket, message{Stop: true})
}

// ask asks the service once more when it hung up without having read m. That is
// what happens when it ends just then, and the next try finds no service.
func ask(socket string, m message) (list []Status, lines []string, running bool, err error) {
	for try := 0; ; try++ {
		list, lines, running, err = askOnce(socket, m)
		if try == 3 || !unread(err) {
			return list, lines, running, err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// unread reports whether the other end hung up before it had read what was sent
// to it. Had it read that, the connection would end with io.EOF, and nobody
// could tell what became of it.
func unread(err error) bool {
	return errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)
}

func askOnce(socket string, m message) (list []Status, lines []string, running bool, err error) {
	l, err := dial(socket)
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, os.ErrNotExist) {
		return nil, nil, false, nil
	}
	if err != nil {
		return nil, nil, false, err
	}
	defer l.c.Close()
	if err := l.send(m); err != nil {
		return nil, nil, true, err
	}
	// Ending a window can take long, when it has to look through copies.
	r, err := l.read()
	if err != nil {
		return nil, nil, true, err
	}
	if r.Windows != nil {
		list = *r.Windows
	}
	if r.Gone != nil {
		if r.Gone.Why != "" {
			return nil, nil, true, errors.New(r.Gone.Why)
		}
		lines = r.Gone.Lines
	}
	return list, lines, true, nil
}

// Result is how showing a window came to an end.
type Result struct {
	Left  bool     // the window goes on without this terminal
	Lines []string // what the person should know
}

// Attach shows a window of the service in this terminal, until the window ends
// or the person leaves it. start starts the service when there is none.
func Attach(socket string, o Open, start func() error) (Result, error) {
	o.Protocol, o.PID = protocol, os.Getpid()
	var l *line
	for try := 0; ; try++ {
		var err error
		if l, err = reach(socket, start); err != nil {
			return Result{}, err
		}
		err = l.send(message{Open: &o})
		var r message
		if err == nil {
			r, err = l.read()
		}
		switch {
		case err == nil && r.OK:
		case err == nil && r.Gone != nil:
			l.c.Close()
			return Result{}, errors.New(r.Gone.Why)
		case try < 3: // this one was just ending
			l.c.Close()
			time.Sleep(100 * time.Millisecond)
			continue
		default:
			l.c.Close()
			return Result{}, errors.Join(errors.New("the service does not answer"), err)
		}
		break
	}
	defer l.c.Close()
	// As often as a window of its own draws, see fps in cmd/borderline. The
	// service sends a picture at most every 8 ms.
	p := tea.NewProgram(&show{l: l}, tea.WithFPS(120))
	in := newInbox()
	go in.fill(l)
	quit := make(chan struct{})
	defer close(quit)
	go in.empty(p.Send, quit)
	end, err := p.Run()
	s, ok := end.(*show)
	if !ok {
		return Result{}, err
	}
	switch {
	case s.gone != nil && s.gone.Why != "": // shown somewhere else now, for example
		return Result{Left: true, Lines: []string{s.gone.Why}}, err
	case s.gone != nil:
		return Result{Left: s.gone.Left, Lines: s.gone.Lines}, err
	case s.lost:
		return Result{}, errors.New("the service is gone. Open the window again to see what was cut off")
	}
	return Result{Left: true}, err // ended by a signal, so the window goes on
}

// inbox holds what came from the service until the program in the terminal
// takes it. It takes nothing while another program has the terminal, such as
// for a sign-in. The service must not have to wait for that, or it would hang
// up. So everything is read at once, and of the pictures only the newest one
// is kept.
type inbox struct {
	mu    sync.Mutex
	held  []tea.Msg
	ready chan struct{}
}

func newInbox() *inbox { return &inbox{ready: make(chan struct{}, 1)} }

func (in *inbox) put(m tea.Msg) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if x, ok := m.(message); ok && x.Frame != nil && len(in.held) > 0 {
		if last, ok := in.held[len(in.held)-1].(message); ok && last.Frame != nil {
			in.held[len(in.held)-1] = m
			return
		}
	}
	in.held = append(in.held, m)
	select {
	case in.ready <- struct{}{}:
	default:
	}
}

func (in *inbox) take() (tea.Msg, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if len(in.held) == 0 {
		return nil, false
	}
	m := in.held[0]
	in.held = in.held[1:]
	return m, true
}

// fill reads all that the service sends, until it says that nothing more comes.
func (in *inbox) fill(l *line) {
	for {
		m, err := l.read()
		if err != nil {
			in.put(lost{})
			return
		}
		in.put(m)
		if m.Gone != nil {
			return
		}
	}
}

func (in *inbox) empty(send func(tea.Msg), quit <-chan struct{}) {
	for {
		select {
		case <-quit:
			return
		case <-in.ready:
		}
		for m, ok := in.take(); ok; m, ok = in.take() {
			send(m)
		}
	}
}

// show is the program in the terminal: it draws what the service sends, and
// sends what the person does.
type show struct {
	l    *line
	view tea.View
	seen bool // the person has a picture of the window in front of them
	gone *gone
	lost bool
}

type (
	lost     struct{}
	finished ran
)

func (s *show) Init() tea.Cmd { return nil }

func (s *show) View() tea.View {
	if !s.seen {
		v := tea.NewView("")
		v.AltScreen = true
		return v
	}
	return s.view
}

func (s *show) send(m message) tea.Cmd {
	if s.l.send(m) != nil {
		s.lost = true
		return tea.Quit
	}
	return nil
}

func (s *show) Update(m tea.Msg) (tea.Model, tea.Cmd) {
	switch m := m.(type) {
	case message:
		switch {
		case m.Frame != nil:
			s.view, s.seen = m.Frame.view(), true
		case m.Clip != nil:
			return s, tea.SetClipboard(*m.Clip)
		case m.Bell:
			return s, tea.Raw("\a")
		case m.Run != nil:
			r := *m.Run
			cmd := &exec.Cmd{Path: r.Path, Args: r.Args, Dir: r.Dir, Env: r.Env}
			return s, tea.ExecProcess(cmd, func(err error) tea.Msg {
				f := finished{ID: r.ID}
				if err != nil {
					f.Err = err.Error()
				}
				return f
			})
		case m.Gone != nil:
			s.gone = m.Gone
			return s, tea.Quit
		}
	case lost:
		if s.gone == nil {
			s.lost = true
		}
		return s, tea.Quit
	case finished:
		return s, s.send(message{Ran: (*ran)(&m)})
	case tea.WindowSizeMsg:
		return s, s.send(message{Size: &size{m.Width, m.Height}})
	case tea.FocusMsg:
		on := true
		return s, s.send(message{Focus: &on})
	case tea.BlurMsg:
		off := false
		return s, s.send(message{Focus: &off})
	}
	// Keys and clicks only count once there is something to see.
	if !s.seen {
		return s, nil
	}
	var at *mouse
	switch m := m.(type) {
	case tea.KeyPressMsg:
		k := tea.Key(m)
		return s, s.send(message{Key: &k})
	case tea.PasteMsg:
		return s, s.send(message{Paste: &m.Content})
	case tea.MouseClickMsg:
		at = &mouse{"click", tea.Mouse(m)}
	case tea.MouseReleaseMsg:
		at = &mouse{"release", tea.Mouse(m)}
	case tea.MouseWheelMsg:
		at = &mouse{"wheel", tea.Mouse(m)}
	case tea.MouseMotionMsg:
		at = &mouse{"motion", tea.Mouse(m)}
	}
	if at != nil {
		return s, s.send(message{Mouse: at})
	}
	return s, nil
}
