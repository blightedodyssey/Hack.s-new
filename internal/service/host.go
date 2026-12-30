package service

import (
	"errors"
	"io"
	"os/exec"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Terminal is what a window has instead of a terminal of its own.
type Terminal interface {
	// Copy puts text on the clipboard of whoever shows the window.
	Copy(text string) tea.Cmd
	// Ring rings their bell.
	Ring() tea.Cmd
	// Run gives their terminal to a command, and then calls done.
	Run(cmd *exec.Cmd, done tea.ExecCallback) tea.Cmd
	// Leave closes what shows the window. All in it goes on.
	Leave() tea.Cmd
}

// biggest is more cells in one direction than any screen has.
const biggest = 2000

// pace is the shortest time between two pictures of a window.
const pace = 8 * time.Millisecond

var errNobody = errors.New("nobody is looking at this window, so there is no terminal for it")

// host runs one window.
type host struct {
	s    *server
	w    Window
	prog *tea.Program
	done chan struct{} // closed when the window has ended
	said []string      // what it had to say then. Read it after done

	mu     sync.Mutex
	viewer *viewer // who shows it, or nil
	over   bool
	runs   map[int]chan error // commands that the viewer runs
	lastID int
}

// viewer is one program that shows a window.
type viewer struct {
	l      *line
	frames chan frame // the newest picture that did not go out yet
	stop   chan struct{}
	once   sync.Once
}

// end says why nothing more comes, and hangs up.
func (v *viewer) end(last *message) {
	v.once.Do(func() {
		close(v.stop)
		if last != nil {
			_ = v.l.send(*last)
		}
		_ = v.l.c.Close()
	})
}

func (v *viewer) draw() {
	var last frame
	for {
		select {
		case <-v.stop:
			return
		case f := <-v.frames:
			if f == last {
				continue
			}
			last = f
			if v.l.send(message{Frame: &f}) != nil {
				_ = v.l.c.Close() // whoever reads from it finds out
				return
			}
			time.Sleep(pace)
		}
	}
}

func newHost(s *server) *host {
	return &host{s: s, done: make(chan struct{}), runs: map[int]chan error{}}
}

type (
	watchedMsg int // the program that shows the window now, or 0
	statusMsg  chan<- Status
)

// hosted is the window as Bubble Tea runs it.
type hosted struct{ h *host }

func (m hosted) Init() tea.Cmd { return m.h.w.Init() }

func (m hosted) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case watchedMsg:
		return m, m.h.w.Watched(int(msg))
	case statusMsg:
		msg <- m.h.w.Status()
		return m, nil
	case tea.WindowSizeMsg:
		// Bubble Tea sends the size of the terminal that it does not have here,
		// whenever it gets to it, also after that of the one who looks.
		if msg.Width == 0 || msg.Height == 0 {
			return m, nil
		}
	}
	_, cmd := m.h.w.Update(msg)
	return m, cmd
}

// View sends the picture to whoever looks. Nothing is drawn while nobody does,
// so nothing counts as seen then.
func (m hosted) View() tea.View {
	if v := m.h.current(); v != nil {
		f := toFrame(m.h.w.View())
		select {
		case <-v.frames: // an older one, which nobody needs now
		default:
		}
		v.frames <- f // only this writes to it, so there is room
	}
	return tea.View{}
}

func (h *host) start(w Window) {
	h.w = w
	h.prog = tea.NewProgram(hosted{h},
		tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler())
}

// run keeps the window going until it ends.
func (h *host) run() {
	defer close(h.done)
	_, err := h.prog.Run()
	h.mu.Lock()
	v := h.viewer
	h.viewer, h.over = nil, true
	h.forget()
	h.mu.Unlock()
	h.said = h.w.Close()
	if err != nil {
		h.said = append(h.said, "The window stopped because of an error. The service's log says more. "+err.Error())
	}
	if v != nil {
		v.end(&message{Gone: &gone{Lines: h.said}})
	}
	h.s.remove(h)
}

func (h *host) current() *viewer {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.viewer
}

func (h *host) status() (Status, bool) {
	reply := make(chan Status, 1)
	go h.prog.Send(statusMsg(reply))
	select {
	case s := <-reply:
		s.Watched = h.current() != nil
		return s, true
	case <-h.done:
		return Status{}, false
	}
}

// attach makes l the one that shows the window, instead of who did before. It
// returns nil when the window has ended.
func (h *host) attach(l *line, pid int) *viewer {
	v := &viewer{l: l, frames: make(chan frame, 1), stop: make(chan struct{})}
	h.mu.Lock()
	if h.over {
		h.mu.Unlock()
		return nil
	}
	old := h.viewer
	h.viewer = v
	h.forget()
	h.mu.Unlock()
	if old != nil {
		old.end(&message{Gone: &gone{Why: "The window is shown somewhere else now."}})
	}
	go v.draw()
	h.prog.Send(watchedMsg(pid))
	return v
}

// drop takes note that v shows nothing any more.
func (h *host) drop(v *viewer, last *message) {
	h.mu.Lock()
	was := h.viewer == v
	if was {
		h.viewer = nil
		h.forget()
	}
	h.mu.Unlock()
	v.end(last)
	if was {
		h.prog.Send(watchedMsg(0))
	}
}

// forget gives up on what the viewer was to run. h.mu is held.
func (h *host) forget() {
	for id, ch := range h.runs {
		delete(h.runs, id)
		ch <- errNobody
	}
}

// listen hands what the person does to the window, until v hangs up.
func (h *host) listen(v *viewer) {
	defer h.drop(v, nil)
	for {
		m, err := v.l.read()
		if err != nil || h.current() != v {
			return
		}
		switch {
		case m.Key != nil:
			h.prog.Send(tea.KeyPressMsg(*m.Key))
		case m.Paste != nil:
			h.prog.Send(tea.PasteMsg{Content: *m.Paste})
		case m.Mouse != nil:
			switch m.Mouse.Kind {
			case "click":
				h.prog.Send(tea.MouseClickMsg(m.Mouse.At))
			case "release":
				h.prog.Send(tea.MouseReleaseMsg(m.Mouse.At))
			case "wheel":
				h.prog.Send(tea.MouseWheelMsg(m.Mouse.At))
			case "motion":
				h.prog.Send(tea.MouseMotionMsg(m.Mouse.At))
			}
		case m.Size != nil:
			if w, ht := m.Size.W, m.Size.H; w > 0 && ht > 0 && w <= biggest && ht <= biggest {
				h.prog.Send(tea.WindowSizeMsg{Width: w, Height: ht})
			}
		case m.Focus != nil && *m.Focus:
			h.prog.Send(tea.FocusMsg{})
		case m.Focus != nil:
			h.prog.Send(tea.BlurMsg{})
		case m.Ran != nil:
			h.mu.Lock()
			ch := h.runs[m.Ran.ID]
			delete(h.runs, m.Ran.ID)
			h.mu.Unlock()
			if ch != nil {
				var err error
				if m.Ran.Err != "" {
					err = errors.New(m.Ran.Err)
				}
				ch <- err
			}
		}
	}
}

func (h *host) tell(m message) tea.Cmd {
	return func() tea.Msg {
		if v := h.current(); v != nil {
			_ = v.l.send(m)
		}
		return nil
	}
}

func (h *host) Copy(text string) tea.Cmd { return h.tell(message{Clip: &text}) }

func (h *host) Ring() tea.Cmd { return h.tell(message{Bell: true}) }

func (h *host) Run(cmd *exec.Cmd, done tea.ExecCallback) tea.Cmd {
	return func() tea.Msg {
		ch := make(chan error, 1)
		h.mu.Lock()
		v := h.viewer
		if v == nil {
			h.mu.Unlock()
			return done(errNobody)
		}
		h.lastID++
		id := h.lastID
		h.runs[id] = ch
		h.mu.Unlock()
		if err := v.l.send(message{Run: &run{ID: id, Path: cmd.Path, Args: cmd.Args, Dir: cmd.Dir, Env: cmd.Env}}); err != nil {
			h.mu.Lock()
			delete(h.runs, id)
			h.mu.Unlock()
			return done(err)
		}
		return done(<-ch)
	}
}

func (h *host) Leave() tea.Cmd {
	return func() tea.Msg {
		if v := h.current(); v != nil {
			h.drop(v, &message{Gone: &gone{Left: true}})
		}
		return nil
	}
}
