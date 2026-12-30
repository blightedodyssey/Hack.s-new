// Package service keeps windows running in the background. The service runs
// each window as it is, only without a terminal. A program in a terminal shows
// one: it draws what the service sends, and sends back what the person does.
// So closing that terminal stops nothing.
//
// It knows nothing of what a window does. It only carries it.
//
// Both ends run as the same person, over a socket that only they can use.
package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"slices"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/feed"
	"github.com/blightedodyssey/hack.s/internal/procs"
)

// Window is what the service keeps running. All its methods are called one
// after the other, like Update.
type Window interface {
	tea.Model
	// Watched says that the program with this number shows the window from now
	// on, or with 0 that nobody does.
	Watched(pid int) tea.Cmd
	Status() Status
	// Close ends all of the window, and returns what the person should know.
	Close() []string
}

// Status is what a window is at.
type Status struct {
	Dir     string `json:"dir"` // of its project, or "" while it asks which one
	Session string `json:"session,omitempty"`
	AtWork  int    `json:"at_work"`
	NeedYou int    `json:"need_you"`
	Watched bool   `json:"watched"`
}

// Open asks for a window.
type Open struct {
	Protocol int    `json:"protocol"`
	Version  string `json:"version"`
	Dir      string `json:"dir"`
	Session  string `json:"session,omitempty"` // the saved one to open, or ""
	Lead     string `json:"lead,omitempty"`    // the agent that is to lead a new one
	PID      int    `json:"pid"`
}

// Opener makes the window that somebody asked for.
type Opener func(Open, Terminal) (Window, error)

// ErrRunning means that there is a service already.
var ErrRunning = errors.New("the service is running already")

// lonely is how long a new service waits for somebody to ask it for a window.
var lonely = 30 * time.Second

type server struct {
	version string
	open    Opener
	socket  string
	ln      *net.UnixListener

	making  sync.Mutex // one window is looked for, or made, at a time
	answers sync.WaitGroup

	mu    sync.Mutex
	hosts []*host
	over  bool
	done  chan struct{} // closed when there is nothing left to keep running
	kin   []proc        // the programs that started it, see byAgent
}

// Serve keeps windows running until the last one has ended, or until ctx ends,
// which ends them all. version is that of the program.
func Serve(ctx context.Context, socket, version string, open Opener) error {
	// A service that an agent started would take that agent for the person.
	if os.Getenv(procs.Variable) != "" {
		return errors.New(notForAgents)
	}
	living, over := context.WithCancel(ctx)
	defer over()
	if err := adopt(living); err != nil {
		return fmt.Errorf("the service could not be set up: %w", err)
	}
	// Nor one that a tool started with the mark taken away: its own programs
	// would be among those that started the service.
	kin := lineage()
	if byTool(kin) {
		return errors.New(notForAgents)
	}
	lock, err := os.OpenFile(socket+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return ErrRunning
		}
		return fmt.Errorf("the service could not lock its socket: %w", err)
	}
	// Whoever holds the lock made it, so this one is left over from a service
	// that was killed.
	if err := os.Remove(socket); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s := &server{version: version, open: open, socket: socket, done: make(chan struct{}), kin: kin}
	if s.ln, err = net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"}); err != nil {
		return err
	}
	if err := os.Chmod(socket, 0o600); err != nil {
		s.finish()
		return err
	}
	go s.accept()
	alone := time.AfterFunc(lonely, func() {
		s.making.Lock()
		defer s.making.Unlock()
		if len(s.all()) == 0 {
			s.finish()
		}
	})
	defer alone.Stop()
	select {
	case <-s.done:
	case <-ctx.Done():
		s.stop()
		<-s.done
	}
	s.answers.Wait()
	return nil
}

// finish takes the socket away. Whoever asks after that starts a new service.
func (s *server) finish() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.over {
		return
	}
	s.over = true
	_ = s.ln.Close() // which also removes the socket
	close(s.done)
}

func (s *server) all() []*host {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.hosts)
}

func (s *server) ending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.over
}

// remove forgets a window that has ended. Without one the service ends too.
func (s *server) remove(h *host) {
	s.mu.Lock()
	s.hosts = slices.DeleteFunc(s.hosts, func(x *host) bool { return x == h })
	none := len(s.hosts) == 0
	s.mu.Unlock()
	if none {
		s.finish()
	}
}

func (s *server) accept() {
	for {
		c, err := s.ln.AcceptUnix()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(100 * time.Millisecond) // too many open files, for example
			continue
		}
		if !feed.Mine(c) {
			_ = c.Close()
			continue
		}
		pid := pidOf(c)
		go s.serve(newLine(c), pid == 0 || byAgent(pid, s.kin))
	}
}

func (s *server) serve(l *line, agent bool) {
	defer l.c.Close()
	_ = l.c.SetReadDeadline(time.Now().Add(patience))
	m, err := l.read()
	if err != nil {
		return
	}
	_ = l.c.SetReadDeadline(time.Time{})
	if agent {
		_ = l.send(message{Gone: &gone{Why: notForAgents}})
		return
	}
	switch {
	case m.Status:
		s.answers.Add(1)
		defer s.answers.Done()
		list := s.windows()
		_ = l.send(message{Windows: &list})
	case m.Stop:
		s.answers.Add(1)
		defer s.answers.Done()
		list := s.windows()
		lines := s.stop()
		_ = l.send(message{Windows: &list, Gone: &gone{Lines: lines}})
	case m.Open != nil:
		s.show(l, *m.Open)
	}
}

// show has l show a window, for as long as it stays connected.
func (s *server) show(l *line, o Open) {
	if o.Protocol != protocol || o.Version != s.version {
		_ = l.send(message{Gone: &gone{Why: fmt.Sprintf("The service that runs is of another version (%s). End it with \"borderline service stop\", which stops its agents, and open the window again.", s.version)}})
		return
	}
	h, err := s.window(o)
	if errors.Is(err, errOver) {
		_ = l.send(message{Retry: true})
		return
	}
	if err != nil {
		_ = l.send(message{Gone: &gone{Why: err.Error()}})
		if len(s.all()) == 0 {
			s.finish()
		}
		return
	}
	if err := l.send(message{OK: true}); err != nil {
		return
	}
	v := h.attach(l, o.PID)
	if v == nil { // it ended just now
		_ = l.send(message{Gone: &gone{Why: "The window has just ended. Open it again."}})
		return
	}
	h.listen(v)
}

var errOver = errors.New("the service is ending")

// window returns the window that o asks for, and makes it if there is none.
func (s *server) window(o Open) (*host, error) {
	s.making.Lock()
	defer s.making.Unlock()
	if s.ending() {
		return nil, errOver
	}
	all := s.all()
	for _, h := range all {
		st, ok := h.status()
		switch {
		case !ok: // it is ending, and has let go of its session when that is over
			<-h.done
		case o.Session != "" && st.Session == o.Session,
			o.Session == "" && o.Dir != "" && st.Dir == o.Dir,
			// Asked from the home folder, the only window is the one that is meant.
			o.Session == "" && o.Dir == "" && len(all) == 1:
			return h, nil
		}
	}
	if s.ending() {
		return nil, errOver
	}
	h := newHost(s)
	w, err := s.open(o, h)
	if err != nil {
		return nil, err
	}
	h.start(w)
	s.mu.Lock()
	s.hosts = append(s.hosts, h)
	s.mu.Unlock()
	go h.run()
	return h, nil
}

func (s *server) windows() []Status {
	list := []Status{}
	for _, h := range s.all() {
		if st, ok := h.status(); ok {
			list = append(list, st)
		}
	}
	return list
}

// stop ends every window, and returns what the person should know.
func (s *server) stop() (lines []string) {
	s.making.Lock()
	defer s.making.Unlock()
	all := s.all()
	for _, h := range all {
		// Quit does nothing for a program that has not begun yet. This waits
		// for it to begin.
		go h.prog.Send(tea.Quit())
	}
	for _, h := range all {
		<-h.done
		lines = append(lines, h.said...)
	}
	s.finish()
	return lines
}
