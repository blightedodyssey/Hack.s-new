package ui

import (
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/theme"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

type state int

const (
	idle      state = iota // the folder is not open yet
	waiting                // for the copies of the project
	held                   // for the person, because it would share a folder
	starting               // the tool is loading
	ready                  // for a prompt
	working                // on a prompt
	signedOut              // the person has to sign in
	missing                // the tool is not installed
	ended                  // the tool stopped
)

// pane is one tile.
type pane struct {
	agents.Agent
	look    theme.Pane
	colors  palette
	command string // the tool, as set in the settings file

	cli    bool // shows the tool's own screen
	state  state
	why    string    // one line about the state, when there is more to say
	since  time.Time // the current work began
	stopAt time.Time // the person asked it to stop
	word   int
	dir    string
	tree   *worktree.Tree

	// gen counts starts. Messages from an earlier start are ignored.
	gen int

	// Built-in view.
	sess     provider.Session
	wasReady bool
	id       string // the conversation to resume
	newID    bool   // id was only just made up for the tool's own screen
	latest   bool   // the newest conversation in the folder is not known by id
	mode     provider.Mode
	want     string // the model the person chose, or "" for the tool's default
	model    string // the model in use
	models   []provider.Model
	log      []*entry
	logStart int // where the running session's entries begin
	long     bool
	scroll   int
	queue    []message
	asks     []*ask
	gift     *gift // work handed over, sent with the next prompt

	limits   []provider.Window
	limitsAt time.Time

	// Its own screen.
	tile    *term.Tile
	used    bool // the person pressed Enter in it
	bell    bool
	lastOut time.Time // when it last drew something by itself
	lastKey time.Time

	box, body canvas.Rect // where it was drawn; body is empty when hidden
}

func (p *pane) palette() palette { return p.colors }

// usable reports whether the tile takes messages, now or in a moment.
func (p *pane) usable() bool {
	return p.state == waiting || p.state == starting || p.state == ready || p.state == working
}

// needsYou reports whether the agent waits for the person.
func (p *pane) needsYou() bool { return len(p.asks) > 0 || p.bell }

type (
	startedMsg struct {
		p    *pane
		gen  int
		sess provider.Session
		err  error
	}
	eventsMsg struct {
		p      *pane
		gen    int
		sess   provider.Session
		events []provider.Event
		closed bool
	}
	tileMsg struct {
		p   *pane
		gen int
		sig chan struct{}
	}
	// noteMsg is a message for the person about one tile.
	noteMsg struct {
		p    *pane
		text string
		bad  bool
	}
)

// start runs the tool in the tile's current view.
func (a *App) start(p *pane) tea.Cmd {
	p.gen++
	p.asks, p.why, p.bell = nil, "", false
	p.logStart = len(p.log)
	if _, err := exec.LookPath(p.command); err != nil {
		p.state, p.why = missing, p.Missing
		return nil
	}
	if p.cli {
		return a.startCLI(p)
	}
	p.state, p.wasReady = starting, false
	o := provider.Options{
		Command: p.command, Dir: p.dir, Env: a.env, Model: p.want, Mode: p.mode, Resume: p.id, Latest: p.latest && p.id == "",
	}
	gen, begin := p.gen, p.Start
	return func() tea.Msg {
		s, err := begin(o)
		return startedMsg{p: p, gen: gen, sess: s, err: err}
	}
}

func (a *App) startCLI(p *pane) tea.Cmd {
	if p.newID && !p.used {
		p.id = "" // nothing was ever said in it
	}
	c := agents.CLI{Resume: p.id, Model: p.want, Mode: p.mode, Used: p.used}
	p.newID = false
	if p.id == "" && p.NewID != nil {
		p.id, p.newID = p.NewID(), true
		c.New = p.id
	}
	cmd := exec.Command(p.command, p.Args(c)...)
	cmd.Dir, cmd.Env = p.dir, a.env
	sig := make(chan struct{}, 1)
	w, h := p.body.W, p.body.H
	if w == 0 || h == 0 {
		w, h = 80, 24
	}
	t, err := term.Start(term.Options{
		Cmd: cmd, W: w, H: h, Fg: p.look.Text, Bg: p.look.Bg, ANSI: p.look.ANSI,
		Changed: func() {
			select {
			case sig <- struct{}{}:
			default:
			}
		},
	})
	if err != nil {
		p.state, p.why = ended, err.Error()
		return nil
	}
	p.tile, p.state, p.lastKey = t, ready, time.Time{}
	t.Focus(a.focused && a.pane() == p && !a.all)
	return waitTile(p, p.gen, sig)
}

func waitTile(p *pane, gen int, sig chan struct{}) tea.Cmd {
	return func() tea.Msg {
		<-sig
		return tileMsg{p, gen, sig}
	}
}

// batch is how long to collect events before drawing them.
const batch = 25 * time.Millisecond

func waitEvents(p *pane, gen int, s provider.Session) tea.Cmd {
	return func() tea.Msg {
		m := eventsMsg{p: p, gen: gen, sess: s}
		e, ok := <-s.Events()
		if !ok {
			m.closed = true
			return m
		}
		m.events = append(m.events, e)
		end := time.After(batch)
		for len(m.events) < 2000 {
			select {
			case e, ok := <-s.Events():
				if !ok {
					m.closed = true
					return m
				}
				m.events = append(m.events, e)
			case <-end:
				return m
			}
		}
		return m
	}
}

// stop ends whatever runs in the tile, in the background.
func (p *pane) stop() tea.Cmd {
	p.gen++
	s, t := p.sess, p.tile
	p.sess, p.tile, p.asks = nil, nil, nil
	return func() tea.Msg {
		if s != nil {
			s.Close()
		}
		if t != nil {
			t.Close(1500 * time.Millisecond)
		}
		return nil
	}
}

func (a *App) onStarted(m startedMsg) tea.Cmd {
	p := m.p
	if m.gen != p.gen {
		if m.sess != nil {
			return func() tea.Msg { m.sess.Close(); return nil }
		}
		return nil
	}
	if errors.Is(m.err, provider.ErrSignedOut) {
		p.state = signedOut
		return nil
	}
	if m.err != nil {
		p.state, p.why = ended, m.err.Error()
		return nil
	}
	p.sess = m.sess
	return waitEvents(p, p.gen, m.sess)
}

func (a *App) onEvents(m eventsMsg) tea.Cmd {
	p := m.p
	if m.gen != p.gen {
		if m.closed {
			return nil
		}
		return waitEvents(p, m.gen, m.sess) // drain it, so it can end
	}
	w := p.logWidth()
	before := 0
	if p.scroll > 0 {
		before = p.height(w)
	}
	var cmds []tea.Cmd
	for _, e := range m.events {
		if c := a.event(p, e); c != nil {
			cmds = append(cmds, c)
		}
	}
	if p.scroll > 0 { // keep what the person is reading in place
		p.scroll = max(0, p.scroll+p.height(w)-before)
	}
	if !m.closed && m.gen == p.gen {
		cmds = append(cmds, waitEvents(p, m.gen, m.sess))
	}
	return tea.Batch(cmds...)
}

func (a *App) event(p *pane, e provider.Event) tea.Cmd {
	switch e := e.(type) {
	case provider.Ready:
		p.wasReady, p.latest = true, false
		p.models = e.Models
		if e.Model != "" {
			p.model = e.Model
		}
		if p.state == starting {
			p.state = ready
			return a.next(p)
		}
	case provider.SignedOut:
		p.state, p.why = signedOut, textsafe.Line(e.Reason)
		p.asks = nil
	case provider.TurnStarted:
		p.begin()
	case provider.TurnEnded:
		return a.turnEnded(p, e)
	case provider.Text:
		t := p.find("text", e.ID)
		if t == nil {
			t = p.add("text", e.ID, "")
		}
		t.Text += e.Delta
		t.changed()
	case provider.TextDone:
		t := p.find("text", e.ID)
		if t == nil {
			t = p.add("text", e.ID, "")
		}
		t.Text = e.Text
		t.changed()
	case provider.ToolStarted:
		t := p.find("tool", e.ID)
		if t == nil {
			t = p.add("tool", e.ID, "")
		}
		t.Text, t.Diff, t.Nested, t.State, t.Output = e.Title, e.Diff, e.Nested, "running", ""
		t.changed()
	case provider.ToolOutput:
		if t := p.find("tool", e.ID); t != nil {
			t.Output = tail(t.Output+e.Delta, maxOutput)
			t.changed()
		}
	case provider.ToolDone:
		if t := p.find("tool", e.ID); t != nil {
			t.State = "ok"
			if !e.OK {
				t.State = "failed"
			}
			if e.Output != "" {
				t.Output = tail(e.Output, maxOutput)
			}
			if e.Diff != "" {
				t.Diff = e.Diff
			}
			if t.Diff != "" && e.OK {
				t.Output = "" // "the file was updated" says nothing new
			}
			t.changed()
		}
	case provider.Approval:
		return a.asked(p, &ask{id: e.ID, approval: &e})
	case provider.Question:
		return a.asked(p, &ask{id: e.ID, question: &e})
	case provider.Closed:
		n := len(p.asks)
		p.asks = slices.DeleteFunc(p.asks, func(k *ask) bool { return k.id == e.ID })
		if len(p.asks) != n && p.state == working {
			p.say(p.Name + " no longer needs an answer.")
		}
	case provider.Limits:
		p.limits, p.limitsAt = e.Windows, time.Now()
	case provider.Notice:
		if e.Bad {
			p.fail(e.Text)
			if p.state == starting {
				p.state, p.why = ended, textsafe.Line(e.Text)
			}
		} else if e.Text != "" {
			p.say(e.Text)
		}
	case provider.ModeChanged:
		p.mode = e.Mode
		if e.Refused != "" {
			p.fail(p.Name + " stayed in " + string(e.Mode) + " mode: " + textsafe.Line(e.Refused))
		}
	case provider.ModelChanged:
		p.model = e.Model
	case provider.Exited:
		return a.exited(p, e.Err)
	}
	return nil
}

func (p *pane) begin() {
	if p.state != working {
		p.since = time.Now()
		p.word = (p.word + 1 + int(p.since.UnixNano()/1e6)%7) % len(words)
	}
	p.state, p.stopAt = working, time.Time{}
}

// busy reports whether the agent seems to be in the middle of something. For
// a tool's own screen that is a guess from whether it is drawing.
func (p *pane) busy() bool {
	if p.cli {
		return p.tile != nil && p.state != ended && !p.lastKey.IsZero() &&
			time.Since(p.lastOut) < 2*time.Second && p.lastOut.Sub(p.lastKey) > time.Second
	}
	return p.state == working
}

func (a *App) turnEnded(p *pane, e provider.TurnEnded) tea.Cmd {
	for _, t := range p.log[min(p.logStart, len(p.log)):] {
		if t.State == "running" {
			t.State = "failed"
			t.changed()
		}
	}
	p.asks = nil
	if p.state == working {
		p.state = ready
	}
	switch {
	case e.Interrupted:
		p.say("Stopped.")
		a.unqueue(p)
	case e.Err != "" && p.state != signedOut:
		p.fail(e.Err)
	}
	a.save()
	if e.Interrupted || p.state != ready {
		return nil
	}
	if !a.focused && len(p.queue) == 0 {
		return tea.Batch(a.next(p), ring())
	}
	return a.next(p)
}

// unqueue puts messages that were not sent back in the prompt.
func (a *App) unqueue(p *pane) {
	if len(p.queue) == 0 {
		return
	}
	var text []string
	for _, m := range p.queue {
		text = append(text, m.shown)
		if m.gift != nil {
			p.gift = m.gift
		}
	}
	p.queue = nil
	all := strings.Join(text, "\n\n")
	if a.pane() == p && a.edit.Empty() {
		a.edit.Set(all)
		a.flash("Your waiting message is back in the prompt.")
		return
	}
	a.edit.Remember(all)
	p.say("The waiting message was not sent. Press Up in the prompt to get it back.")
}

func ring() tea.Cmd { return tea.Raw("\a") }

// message is a prompt: what the log shows, and what the agent gets.
type message struct {
	shown, text string
	gift        *gift
}

// next sends a message that waited for the agent to be ready.
func (a *App) next(p *pane) tea.Cmd {
	if len(p.queue) == 0 || p.state != ready || p.sess == nil {
		return nil
	}
	m := p.queue[0]
	p.queue = p.queue[1:]
	return a.send(p, m)
}

// send gives the agent a prompt now.
func (a *App) send(p *pane, m message) tea.Cmd {
	p.add("you", "", m.shown)
	p.scroll = 0
	p.begin()
	a.unsaved = true
	s := p.sess
	return func() tea.Msg {
		if err := s.Send(m.text); err != nil {
			return noteMsg{p, "This was not sent: " + err.Error(), true}
		}
		return nil
	}
}

// noSession reports whether the tool said the conversation does not exist.
func (p *pane) noSession(said string) bool {
	return p.Gone != "" && p.id != "" && strings.Contains(said, p.Gone)
}

func (a *App) exited(p *pane, why string) tea.Cmd {
	why = strings.TrimSpace(textsafe.Clean(why))
	p.sess, p.asks = nil, nil
	if p.state == signedOut {
		return nil
	}
	if !p.wasReady && p.noSession(why) {
		p.id = ""
		p.say(p.Name + " could not find the earlier conversation, so this is a new one.")
		return a.start(p)
	}
	p.state, p.why = ended, why
	a.save()
	return nil
}

func (a *App) onTile(m tileMsg) tea.Cmd {
	p := m.p
	if m.gen != p.gen || p.tile == nil {
		return nil
	}
	p.lastOut = time.Now()
	if p.tile.TakeBell() && !(a.focused && a.pane() == p) && !p.bell {
		p.bell = true
		if !a.focused {
			return tea.Batch(ring(), waitTile(p, m.gen, m.sig))
		}
	}
	if p.tile.Exited() {
		code := p.tile.ExitCode()
		p.state = ended
		if code != 0 {
			p.why = "It ended with code " + strconv.Itoa(code) + "."
			if p.noSession(p.tile.Text()) {
				p.id = ""
				p.why = "It could not find the earlier conversation. The next start is a new one."
			}
		}
		a.save()
		return nil
	}
	return waitTile(p, m.gen, m.sig)
}

// logWidth is the width the log was last laid out at.
func (p *pane) logWidth() int { return max(8, p.body.W) }
