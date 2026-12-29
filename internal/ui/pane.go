package ui

import (
	"context"
	"errors"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/theme"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

type state int

const (
	idle      state = iota // the folder is not open yet
	parked                 // a thread that has not started yet, or not again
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
	number    int // among the tiles with the same tool, from 1 on
	role      role
	th        *thread // what is special about a thread, or nil
	may       bool    // the person lets it start threads without another question
	rest      rest    // the person stopped it, or keeps it from waking others
	did       bool    // it gave work to a thread in this turn, or the person said no to that
	sentBack  bool    // this turn is about its own last answer, see promised
	looks     looks   // before it hands out work
	cut       cutting
	sent      message  // what this turn is about
	took      bool     // it has begun to work on that
	open      bool     // it has not finished with that: the turn runs, or was cut short
	went      []string // what it was told with that, see untold
	topic     message  // like sent, but not Border-line's own word about an answer
	toldSince []string // what it was told since that went out, by Border-line and by other agents
	untold    []string // what it should hear with its next message
	asksLater bool     // the settings of its tools have changed, but another box is open
	look      theme.Pane
	colors    palette
	command   string // the tool, as set in the settings file

	cli     bool // shows the tool's own screen
	state   state
	why     string    // one line about the state, when there is more to say
	login   bool      // its sign-in is about to open, or open
	note    string    // what the tool waits for while it works
	since   time.Time // the current work, or loading, began
	stopAt  time.Time // the person asked it to stop
	halting bool      // the turn that was told to stop still runs, and what it asks takes no yes
	word    int
	dir     string
	tree    *worktree.Tree // the copy it works in, or nil when it works in the person's folder
	old     *worktree.Tree // a copy the session remembers but that can't be used now
	lost    bool           // the session has a copy or a conversation of it that can't be read
	direct  bool           // the person wants it to work in their folder itself

	files                int  // in the copy that are not in the person's folder yet
	counting, countAgain bool // see count
	moving               bool // files are on their way into the copy or the person's folder, or out of that
	listening            bool // see whenQuiet

	// gen counts starts. Messages from an earlier start are ignored.
	gen int

	// ending is closed when all that ran in this tile before has ended.
	ending chan struct{}

	// Built-in view.
	sess     provider.Session
	wasReady bool
	id       string // the conversation to resume
	newID    bool   // id was only just made up for the tool's own screen
	latest   bool   // the newest conversation in the folder is not known by id
	mode     provider.Mode
	chosen   provider.Mode // what the person chose, until the tool works like that
	want     string        // the model the person chose, or "" for the tool's default
	model    string        // the model in use
	foreign  string        // a model that is not one of the company that makes the tool
	wanted   string        // want and model before the last choice, in case it is refused
	had      string
	choosing time.Time // when that was, until the tool has answered
	models   []provider.Model
	detour   provider.Detour // where its requests go, if not to the company that makes it
	log      []*entry
	logStart int // where the running session's entries begin
	long     bool
	scroll   int
	rows     int // height of the log when it was last drawn, rowsW cells wide
	rowsW    int
	queue    []message
	unsent   []string // messages that went back to the person, who can't see them now
	asks     []*ask
	gift     *gift              // work handed over, sent with the next prompt
	giving   *giving            // the last message, which can still be on its way
	hush     context.CancelFunc // ends what the tool was asked, or nil. See ask
	decides  *again             // the question that it waits for, see askAgain
	coming   *coming            // a start the window has not heard of yet
	behind   []provider.Task    // what the tool goes on with although no turn runs
	renew    string             // why the tool has to start again when its turn is over
	once     map[string]bool    // notices that come with every start, and were shown
	over     ending             // how the last turn ended, until the next one, see offer

	context   *provider.Context // how full the conversation is, once the tool said so
	limits    []provider.Window
	limitsAt  time.Time
	limitsOld bool // from a record that was already old

	// Its own screen.
	tile    *term.Tile
	used    bool // the person pressed Enter in it
	bell    bool
	opened  time.Time
	lastOut time.Time // when it last drew something by itself
	lastKey time.Time
	report  term.Status // what the tool says about itself, if it does

	// See tell.
	news     *omarchy.Notice // to be shown next
	newsAsks bool            // it is about an open question
	telling  bool            // one is on its way
	rang     bool            // that was told since the person was last here
	late     bool            // the turn is over, and only an open question kept that from being told
	told     string          // the id of the last one

	box, body canvas.Rect // where it was drawn; body is empty when hidden
}

func (p *pane) palette() palette { return p.colors }

// usable reports whether the tile takes messages, now or in a moment.
func (p *pane) usable() bool {
	return p.state == parked || p.state == waiting || p.state == starting || p.state == ready || p.state == working
}

// needsYou reports whether the agent waits for the person.
func (p *pane) needsYou() bool {
	return len(p.asks) > 0 || p.bell || p.report.State == term.Blocked || p.decides.open()
}

// atWork reports whether the agent says that it is in a turn.
func (p *pane) atWork() bool { return p.state == working || p.report.State == term.Working }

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

// start runs the tool in the tile's current view, once it is known which
// conversations here are those of other tiles.
func (a *App) start(p *pane) tea.Cmd {
	if p.role == worker && (p.tree == nil || p.dir != p.tree.Path && !strings.HasPrefix(p.dir, p.tree.Path+"/")) {
		return a.prepare(p) // it only works in its copy
	}
	first := a.learn(p)
	if len(first) == 0 {
		return a.startNow(p)
	}
	p.gen++
	p.loading()
	gen := p.gen
	return tea.Sequence(append(first, func() tea.Msg { return restartMsg{p, gen, true} })...)
}

func (a *App) startNow(p *pane) tea.Cmd {
	p.gen++
	p.cutOff()
	p.why, p.over, p.bell, p.listening, p.login, p.choosing = "", ending{}, false, false, false, time.Time{}
	p.logStart = len(p.log)
	p.mode, p.chosen = p.nextMode(), "" // a new process begins with it
	if p.role != member {
		p.mode = provider.Ask
	}
	if _, err := exec.LookPath(p.command); err != nil {
		a.notStarted(p, p.Missing)
		p.state = missing
		return nil
	}
	if !a.mayStart(p) {
		return nil
	}
	shared := a.shared(p)
	if p.cli {
		return a.startCLI(p, shared)
	}
	if p.latest && p.id == "" && !a.alone(p) {
		a.newTalk(p, whichOne)
	}
	p.loading()
	p.wasReady = false
	o := provider.Options{
		Command: p.command, Dir: p.dir, Env: a.env, Model: p.want, Mode: p.mode, Resume: p.id, Latest: p.latest && p.id == "",
		Servers: shared, Limited: a.trust.Limited, Projects: a.cfg.Projects, Tools: a.tools(p), Apart: a.orch != nil, Alone: p.role == worker,
	}
	if p.role == planner {
		o.Brief = a.brief()
	}
	gen, begin, c := p.gen, p.Start, &coming{}
	p.coming = c
	return a.errands.do(func() tea.Msg {
		s, err := c.start(func() (provider.Session, error) { return begin(o) })
		return startedMsg{p: p, gen: gen, sess: s, err: err}
	})
}

// coming is a tool that is being started. Until the window hears of it, only
// this can end it.
type coming struct {
	mu   sync.Mutex // held while it starts
	over bool
	sess provider.Session
}

func (c *coming) start(begin func() (provider.Session, error)) (provider.Session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.over {
		return nil, nil
	}
	s, err := begin()
	if err == nil {
		c.sess = s
	}
	return s, err
}

// stop waits for a start that has begun and ends the tool. One that has not
// begun does nothing any more.
func (c *coming) stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.over = true
	if c.sess != nil {
		c.sess.Close()
	}
}

// shared are the shared MCP servers for a tile. They are looked up in the
// person's folder and not in the agent's copy of it, and at every start, so a
// restart is all it takes after a change.
func (a *App) shared(p *pane) []mcp.Server {
	if p.Shared != nil || p.role == planner {
		return nil // it has them in its own settings, or only plans
	}
	var on []mcp.Server
	var missing []string
	if list, err := mcp.Load(); err != nil {
		missing = []string{p.Name + " starts without the shared MCP servers. " + err.Error()}
	} else {
		on, missing = list.For(a.dir, a.env)
	}
	for _, m := range missing {
		p.sayOnce(m)
		a.cover(p, m)
	}
	return on
}

func (a *App) startCLI(p *pane, shared []mcp.Server) tea.Cmd {
	if p.newID && !p.used {
		p.id = "" // nothing was ever said in it
	}
	switch {
	case !p.used || p.NewID != nil && p.id != "":
	case !a.alone(p) && p.id == "":
		a.newTalk(p, whichOne)
	case p.Last != nil && a.alone(p):
		return a.lookUp(p)
	}
	return a.runCLI(p, shared)
}

// runCLI is startCLI once the conversation is known.
func (a *App) runCLI(p *pane, shared []mcp.Server) tea.Cmd {
	c := agents.CLI{Resume: p.id, Model: p.want, Mode: p.mode, Used: p.used, Servers: shared, Dir: p.dir, Limited: a.trust.Limited, Projects: a.cfg.Projects, Command: p.command}
	p.newID = false
	if p.id == "" && p.NewID != nil {
		p.id, p.newID = p.NewID(), true
		c.New = p.id
	}
	cmd := exec.Command(p.command, slices.Concat(p.Told, p.Args(c))...)
	env, removed := p.Environ(a.env, a.cfg.UseAPIKeys)
	if len(removed) > 0 {
		s := a.withoutKeys(p, removed)
		p.sayOnce(s)
		a.cover(p, s)
	}
	cmd.Dir, cmd.Env = p.dir, env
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
		a.notStarted(p, err.Error())
		return nil
	}
	p.tile, p.state, p.opened, p.lastKey = t, ready, a.clock(), time.Time{}
	t.Focus(a.focused && a.pane() == p && !a.all)
	return waitTile(p, p.gen, sig)
}

// atOnce is how long a tool may take to say that it doesn't know an option.
const atOnce = 5 * time.Second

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

// loading begins the wait for a new process. What the last one said no longer
// counts, also while it is still closing.
func (p *pane) loading() {
	p.state, p.since, p.note = starting, time.Now(), ""
	p.context, p.report, p.over = nil, term.Status{}, ending{}
}

// cutOff puts down in the log what was going on when the tool ended.
func (p *pane) cutOff() {
	p.behind = nil
	p.endSteps(true)
	if len(p.asks) > 0 {
		p.say("The open question was not answered.")
	}
	p.asks, p.note, p.renew, p.late, p.halting, p.cut = nil, "", "", false, false, cutting{}
}

// endSteps marks steps the tool never finished, but not those it said it goes
// on with. The steps of a helper go on when only the main turn has ended.
func (p *pane) endSteps(all bool) {
	for _, t := range p.log[min(p.logStart, len(p.log)):] {
		goesOn := slices.ContainsFunc(p.behind, func(x provider.Task) bool { return x.Step == t.id })
		if t.State == "running" && !goesOn && (all || !t.Nested) {
			t.State = "failed"
			t.changed()
		}
	}
}

// stop ends whatever runs in the tile. The command it returns only waits for
// that: also when the window closes before the command runs, Close knows of
// what is still ending.
func (a *App) stop(p *pane) tea.Cmd {
	a.keepID(p)
	p.gen++
	p.cutOff()
	if p.role == worker {
		p.th.halt = false
		if p.state == working {
			p.th.turns++
			p.th.failed = "it was ended in the middle of its work"
		}
	}
	if p.hush != nil {
		p.hush()
	}
	if p.giving != nil {
		p.giving.stop()
		p.giving = nil // what becomes of it says nothing about the next session
	}
	s, t, c, before := p.sess, p.tile, p.coming, p.ending
	p.sess, p.tile, p.coming = nil, nil, nil
	done := make(chan struct{})
	p.ending = done
	a.ending.Go(func() {
		defer close(done)
		if s != nil {
			s.Close()
		}
		if t != nil {
			t.Close(1500 * time.Millisecond)
		}
		if c != nil {
			c.stop()
		}
		// What was stopped a moment ago can still run. Two of the same tool must
		// not have the same conversation open.
		if before != nil {
			<-before
		}
	})
	return func() tea.Msg {
		<-done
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
	p.coming = nil
	if errors.Is(m.err, provider.ErrSignedOut) {
		p.state = signedOut
		return nil
	}
	if m.err != nil {
		a.notStarted(p, m.err.Error())
		return nil
	}
	p.sess = m.sess
	return waitEvents(p, p.gen, m.sess)
}

// notStarted notes that a tool is of no use as it came up.
func (a *App) notStarted(p *pane, why string) {
	p.state, p.why, p.over = ended, why, ending{why: notUp}
	a.tellGone(p, notUp)
}

func (a *App) onEvents(m eventsMsg) tea.Cmd {
	p := m.p
	if m.gen != p.gen {
		if m.closed {
			return nil
		}
		return waitEvents(p, m.gen, m.sess) // drain it, so it can end
	}
	var cmds []tea.Cmd
	for _, e := range m.events {
		if m.gen != p.gen {
			break // one of them started the tool again
		}
		if c := a.event(p, e); c != nil {
			cmds = append(cmds, c)
		}
	}
	switch {
	case !m.closed:
		cmds = append(cmds, waitEvents(p, m.gen, m.sess))
	case m.gen == p.gen && p.sess != nil: // it ended without a word
		cmds = append(cmds, a.exited(p, ""))
	}
	a.renew()
	if a.keepID(p) {
		a.save() // so that a crash of this computer can't lose it
	} else if p.state == working {
		cmds = append(cmds, a.saveSoon())
	}
	return tea.Batch(cmds...)
}

func (a *App) event(p *pane, e provider.Event) tea.Cmd {
	switch e.(type) {
	case provider.Text, provider.TextDone, provider.ToolStarted, provider.Approval, provider.Call, provider.Question:
		p.took = true
	}
	switch e.(type) {
	case provider.Limits, provider.Context: // they say nothing about the work
	default:
		p.note = ""
	}
	switch e := e.(type) {
	case provider.Status:
		p.note = textsafe.Line(e.Text)
	case provider.Ready:
		p.wasReady, p.latest = true, false
		said := p.role == worker && p.detour == e.Detour // in the tile it comes from, and on the card
		p.models, p.detour = e.Models, e.Detour
		if e.Model != "" {
			p.model = e.Model
		}
		if p.detour.To != "" && !said {
			p.sayOnce("What you write here goes to " + p.detour.To + " and not straight to " + p.Maker + ", because of " + p.detour.From + ". Border-line can't see what happens there. Another model may answer, and your plan may not be used.")
		}
		if p.state == starting {
			p.state = ready
			return a.next(p)
		}
	case provider.SignedOut:
		p.cutOff()
		p.state, p.why = signedOut, textsafe.Line(e.Reason)
		a.tell(p, true, "needs you", "It is signed out")
	case provider.TurnStarted:
		again := p.state != working && p.role != member && (p.rest == stopped || p.th != nil && p.th.off)
		p.begin()
		if again { // such as because a command in the background has ended
			p.say(p.Name + " began again by itself after it was stopped, so Border-line stops it again.")
			if p.th != nil {
				p.th.halt = p.rest != stopped
			}
			p.stopAt = time.Now()
			return a.sendStop(p)
		}
	case provider.TurnEnded:
		return a.turnEnded(p, e)
	case provider.Behind:
		p.behind = e.Tasks
	case provider.Renew:
		p.renew = e.Why
		if p.state != working {
			return a.startedAgain(p)
		}
	case provider.Text:
		t := p.find("text", e.ID)
		if t == nil {
			t = p.add("text", e.ID, "")
		}
		t.Text = capped(t.Text, e.Delta)
		t.streaming = true
		t.changed()
	case provider.TextDone:
		if e.Text == "" {
			p.drop("text", e.ID)
			break
		}
		t := p.find("text", e.ID)
		if t == nil {
			t = p.add("text", e.ID, "")
		}
		t.Text = capped("", e.Text)
		t.streaming = false
		t.changed()
	case provider.ToolStarted:
		t := p.find("tool", e.ID)
		if t == nil {
			t = p.add("tool", e.ID, "")
		}
		again := t.State != ""
		t.Text, t.Diff, t.Nested, t.State, t.Output = e.Title, e.Diff, e.Nested, "running", ""
		t.changed()
		switch {
		case again || e.Nested:
		case e.Own == "":
			return a.looksAt(p)
		case e.Own == "start_threads" || e.Own == "message_thread":
			p.looks.n = 0 // it is about to hand out work, so what it looks at besides has time
		}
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
	case provider.Call:
		return a.called(p, e)
	case provider.Question:
		return a.asked(p, &ask{id: e.ID, question: &e})
	case provider.Forgot:
		a.startOver(p)
	case provider.Lost:
		a.lost(p, "It said: "+e.Why)
	case provider.Closed:
		n := len(p.asks)
		p.asks = slices.DeleteFunc(p.asks, func(k *ask) bool { return k.id == e.ID })
		if len(p.asks) != n && p.stopAt.IsZero() && !p.cut.turn { // else it is clear why
			p.say(p.Name + " no longer needs an answer.")
		}
		if len(p.asks) == 0 {
			a.tellLate(p)
		}
	case provider.Limits:
		for _, x := range a.panes { // the limits are those of the plan
			if x == p || a.orch != nil && x.Key == p.Key {
				x.limits, x.limitsAt, x.limitsOld = e.Windows, a.clock(), false
			}
		}
	case provider.Context:
		p.context = &e
	case provider.Notice:
		switch {
		case e.Bad:
			p.fail(e.Text)
			if p.state == starting {
				a.notStarted(p, textsafe.Line(e.Text))
			}
		case e.Once:
			p.sayOnce(e.Text)
		case e.Text != "":
			p.say(e.Text)
		}
	case provider.ModeChanged:
		if p.nextMode() == provider.Ask {
			p.chosen = provider.Ask // also when the tool goes to auto by itself
		}
		p.mode = e.Mode
		if p.role != member && e.Mode != provider.Ask {
			p.fail(p.Name + " was no longer in the mode that asks first, so Border-line starts it again.")
			return a.again(p)
		}
		if e.Mode == p.chosen || e.Refused != "" {
			p.chosen = ""
		}
		if e.Refused != "" {
			p.fail(p.Name + " stayed in " + string(e.Mode) + " mode: " + textsafe.Line(e.Refused))
		}
	case provider.ModelChanged:
		if e.Foreign {
			p.foreign = e.Model
		}
		return a.modelChanged(p, e)
	case provider.Lacks:
		return a.lacks(p, e.Why)
	case provider.Exited:
		return a.exited(p, e.Err)
	}
	return nil
}

func (p *pane) begin() {
	if p.state != working {
		p.since = time.Now()
		p.word = (p.word + 1 + int(p.since.UnixNano()/1e6)%7) % len(words)
		p.moveOn()
	}
	p.state, p.stopAt, p.late, p.over = working, time.Time{}, false, ending{}
}

// busy reports whether the agent seems to be in the middle of something. For
// a tool's own screen that is a guess from whether it is drawing, unless the
// tool says it.
func (p *pane) busy() bool {
	if p.report.State != "" {
		return p.report.Turn
	}
	if p.cli {
		return p.tile != nil && p.state != ended && !p.lastKey.IsZero() &&
			time.Since(p.lastOut) < 2*time.Second && p.lastOut.Sub(p.lastKey) > time.Second
	}
	return p.state == working
}

// unfinished says what would be cut off if the tool ended now, or "".
func (p *pane) unfinished() string {
	switch {
	case len(p.asks) > 0, p.busy() && p.needsYou():
		return p.Name + " waits for your answer."
	case p.busy():
		return p.Name + " is still working."
	case len(p.behind) > 0:
		return p.Name + " still runs " + p.running() + "."
	}
	return ""
}

// inTheMiddle says what would be cut off, and what the person can do first.
func (p *pane) inTheMiddle(first string) string {
	if p.needsYou() {
		first = "Answer it first."
	}
	return p.unfinished() + " " + first
}

// running names what goes on without a turn, in a few words.
func (p *pane) running() string {
	var out []string
	for _, x := range p.behind {
		out = append(out, canvas.Truncate(textsafe.Line(x.What), 40))
	}
	if n := len(out); n > 2 {
		return out[0] + " and " + strconv.Itoa(n-1) + " more"
	}
	return and(out)
}

// startedAgain starts the tool again for the reason it gave.
func (a *App) startedAgain(p *pane) tea.Cmd {
	p.say(p.renew)
	a.tellLate(p) // the new start drops the question
	return a.again(p)
}

func (a *App) turnEnded(p *pane, e provider.TurnEnded) tea.Cmd {
	// Open questions stay: a helper that works in the background may wait for
	// an answer. The adapter says when one is no longer needed.
	p.endSteps(e.Interrupted)
	p.halting = false
	p.dropStopped()
	if p.state == working {
		p.state = ready
	}
	halted := false // by another agent
	if th := p.th; th != nil {
		th.turns++
		th.last, th.failed = time.Since(p.since), e.Err
		if e.Interrupted {
			th.failed = wasStopped
		}
		th.wait(th.later...)
		th.later, halted, th.halt = nil, th.halt, false
	}
	// What waits goes in now, unless the person has stopped it meanwhile.
	wasCut := p.cut.turn && e.Interrupted && p.stopAt.IsZero()
	if p.cut.turn && !e.Interrupted {
		p.moveOn() // it was done by itself
	}
	p.cut.turn, p.looks = false, looks{}
	p.open = e.Err != "" || wasCut
	if e.Interrupted && !wasCut && !p.took {
		// It may not know of this at all.
		p.untold, p.took = slices.Concat(p.went, p.untold), true
		if p.sent.others != "" {
			p.leave(p.sent.others)
		}
	}
	if !wasCut && (e.Interrupted || e.Err != "") {
		// What other agents sent waits with the rest, for the same reasons.
		for _, m := range p.takeBack() {
			if !m.back {
				p.leave(m.others)
			}
		}
	}
	did, again := p.did, p.sentBack
	p.did, p.sentBack = false, false
	var rest tea.Cmd
	switch {
	case wasCut:
		if len(p.queue) > 0 && p.queue[0].from == nil {
			p.say("Border-line ended this turn, so that your message goes in now.")
			why := "Border-line ended your turn, so that this message of the person reaches you at once. What they asked before still counts, unless this message changes it."
			if !p.took && p.resend() {
				why += " The turn had hardly begun, so what it was about is in here once more."
			}
			p.leave(why)
		}
	case e.Interrupted:
		p.say("Stopped.")
		a.unqueue(p)
		if !halted {
			a.rests(p)
		}
		if p.role != member && len(p.behind) > 0 {
			rest = a.sendStop(p) // the first stop was for the turn, this one is for what earlier turns left running
		}
	case e.Err != "" && p.state != signedOut:
		p.fail(e.Err)
		if p.role != worker {
			p.rest = max(p.rest, finishing) // each report would fail as well
		}
		// What waited may build on this turn. And when a limit is used up,
		// each of the messages would fail as well.
		a.unqueue(p)
	case !p.stopAt.IsZero(): // too late for this turn, but it holds for what would follow
		a.unqueue(p)
		if !halted {
			a.rests(p)
		}
	case p.role == planner && !did && p.state == ready:
		rest = a.promised(p, again)
	}
	a.save()
	if p.over = (ending{}); !e.Interrupted {
		p.over = a.howEnded(p, e.Err != "")
	}
	if p.state != ready {
		return tea.Batch(rest, a.count(p))
	}
	switch {
	case e.Interrupted && !wasCut, len(p.queue) > 0:
	case e.Err == "" && len(p.asks) > 0:
		p.late = true // it is not done, it needs the person
	default:
		a.tellEnd(p, e.Err != "")
	}
	switch {
	case p.renew != "":
		return tea.Batch(rest, a.count(p), a.startedAgain(p))
	case len(p.queue) > 0:
		return tea.Batch(rest, a.count(p), a.next(p))
	}
	return tea.Batch(rest, a.count(p))
}

// unqueue puts messages that were not sent back in the prompt, or where Up
// finds them. Those of other agents stay.
func (a *App) unqueue(p *pane) {
	var text []string
	var lost []*gift
	apart := p.gift != nil // what waited has nothing to do with that work
	p.queue = slices.DeleteFunc(p.queue, func(m message) bool {
		if m.from != nil {
			return false
		}
		text = append(text, m.text)
		if m.others != "" { // a report that goes with it
			p.leave(m.others)
		}
		if p.gift == nil {
			p.gift = m.gift
		} else {
			lost = append(lost, m.gift)
		}
		return true
	})
	if len(text) == 0 {
		return
	}
	if s := noLonger(lost...); s != "" {
		p.say(s)
	}
	a.giveBack(p, strings.Join(text, "\n\n"), apart)
}

// noLonger says that work was taken off a message, if there is any.
func noLonger(work ...*gift) string {
	var whose []string
	for _, g := range work {
		if g != nil && !slices.Contains(whose, g.name+"'s") {
			whose = append(whose, g.name+"'s")
		}
	}
	if len(whose) == 0 {
		return ""
	}
	return and(whose) + " work is no longer attached. Hand it over again if it should go along with your next message."
}

// giveBack puts text into the prompt, or where Up finds it. That is also for text
// that has to stay apart from what the prompt holds.
func (a *App) giveBack(p *pane, all string, apart bool) {
	if !slices.Contains(a.everyone(), p) { // its tile was closed for good meanwhile
		p, apart = a.pane(), true // the agent that is here now must not get it with an Enter
	}
	// While a question is open, Enter would take it for the answer.
	if a.pane() == p && !a.all && a.edit.Empty() && !a.edit.secret && len(p.asks) == 0 && !apart {
		a.edit.Set(all)
		a.begins(nil)
		a.flash("Your waiting message is back in the prompt.")
		return
	}
	a.edit.Remember(all)
	p.unsent = append(p.unsent, all)
	const back = "The waiting message was not sent. Press Up in the prompt to get it back."
	if n := len(p.log); n == 0 || p.log[n-1].Text != back {
		p.say(back)
	}
}

// message is a prompt: what the log shows, and what the agent gets.
type message struct {
	shown, text string
	others      string // what other agents wrote, see provider.Session.Send
	note        string // what Border-line adds for this one prompt, and never sends again
	gift        *gift
	from        *pane    // the agent that sent it, or nil for the person
	task        bool     // the first message to a thread
	report      bool     // what a thread did
	back        bool     // Border-line sends the orchestrator back to work
	looked      bool     // and that because it only looked at files, not for its answer
	free        bool     // the person lets it look at files as long as it likes
	asks        int      // how many entries of the person in the log it stands for, once it is sent
	news        []string // what Border-line tells the agent with it, see untold
	along       string   // what goes along with text: news, others and note
	undecided   bool     // the person has to say first what of that work goes along
	entry       *entry   // in the log, once it is on its way
}

// holds reports whether the first message that waits needs a decision about this
// work.
func (p *pane) holds(g *gift) bool {
	return len(p.queue) > 0 && p.queue[0].undecided && p.queue[0].gift == g
}

// next sends a message that waited for the agent to be ready.
func (a *App) next(p *pane) tea.Cmd {
	if len(p.queue) == 0 || p.state != ready || p.sess == nil || p.cut.stop {
		return nil
	}
	m := p.queue[0]
	if m.undecided || m.from != nil && !a.room(p) || m.gift != nil && a.halfway() {
		return nil // decided, tend or sendLate does it
	}
	p.queue = p.queue[1:]
	for len(p.queue) > 0 && m.goesWith(p.queue[0], p.role) {
		// Reports that came while it was busy go together. So does what the
		// person wrote to the orchestrator, which should not wait for a turn.
		x := p.queue[0]
		m.shown += "\n\n" + x.shown
		m.others = strings.TrimSpace(m.others + "\n\n" + x.others)
		switch {
		case m.from == nil:
			m.text += "\n\n" + x.text
		case x.back:
			m.text, m.note, m.back, m.looked, m.free = x.text, x.note, true, x.looked, x.free
		}
		p.queue = p.queue[1:]
	}
	return a.send(p, m)
}

// goesWith reports whether next can go to an agent in the same prompt.
func (m message) goesWith(next message, to role) bool {
	return m.gift == nil && next.gift == nil && (m.from == nil) == (next.from == nil) && (m.from != nil || to == planner)
}

// sendLate sends what waited for other files to be at their place.
func (a *App) sendLate() tea.Cmd {
	var cmds []tea.Cmd
	later := a.later
	a.later = nil
	for _, m := range later {
		cmds = append(cmds, a.onGift(m)) // or it waits on
	}
	for _, p := range a.panes {
		if len(p.queue) > 0 && p.queue[0].gift != nil && !a.halfway() {
			cmds = append(cmds, a.next(p))
		}
	}
	return tea.Batch(cmds...)
}

// send gives the agent a prompt now.
func (a *App) send(p *pane, m message) tea.Cmd {
	if m.from != nil {
		m.entry = p.add("from", "", m.shown)
		a.between++
	} else {
		m.entry = p.add("you", "", m.shown)
		p.rest = active
		m.asks++
	}
	p.did, p.sentBack = false, m.back && !m.looked
	p.looks = looks{on: p.role == planner && (m.from == nil || m.back) && !m.free, again: m.back}
	if p.role == worker {
		p.th.begun, p.th.later = true, nil
		p.th.off = p.th.off && m.from != nil
	}
	m.along = m.others
	if len(p.untold) > 0 {
		news := "What happened since your last message, from Border-line:\n\n" + strings.Join(p.untold, "\n\n")
		m.along = strings.TrimSpace(news + "\n\n" + m.along)
	}
	if p.role == planner && m.from == nil {
		m.along = strings.TrimSpace(a.reminder() + "\n\n" + m.along)
	}
	m.along = strings.TrimSpace(m.along + "\n\n" + m.note)
	m.news, p.untold = p.untold, nil
	p.sent, p.went, p.took, p.open, p.asksLater = m, m.news, false, true, false
	if !m.back {
		p.topic, p.toldSince = m, nil
	}
	p.toldSince = slices.Concat(p.toldSince, m.with(p.went))
	p.scroll, p.halting = 0, false
	p.dropStopped()
	p.begin()
	a.save()
	return a.deliver(p, m)
}

// deliver brings the prompt to the agent, unless the settings of its tools have
// changed. Then the person decides first.
func (a *App) deliver(p *pane, m message) tea.Cmd {
	s, g, gen, trust := p.sess, m.gift, p.gen, a.trust
	now := &giving{ended: make(chan struct{})}
	p.giving = now
	unseen, look, dir := a.unseen(p, m, now), a.newFiles(p.dir), p.dir
	if g == nil {
		return a.errands.do(func() tea.Msg {
			defer close(now.ended)
			if msg := unseen(); msg != nil {
				return msg
			}
			if !now.finish() {
				return notGivenMsg{p, now, m, false, nil}
			}
			if err := s.Send(m.text, m.along); err != nil {
				return notGivenMsg{p, now, m, false, err}
			}
			return nil
		})
	}
	var to *worktree.Tree
	if p.tree != nil && !g.change.Empty() {
		t := *p.tree
		to = &t
	}
	return a.bring(p, to, func() tea.Msg {
		defer close(now.ended)
		if now.stopped() {
			return notGivenMsg{p, now, m, false, nil}
		}
		if msg := unseen(); msg != nil {
			return msg
		}
		var went worktree.Change
		placed, why, err := g.place(to, func(t worktree.Tree, w worktree.Work, ok func(worktree.Change) error) error {
			return a.putIn(t, w, func(c worktree.Change) error { went = c; return ok(c) })
		})
		var agreed []toolfiles.File
		if placed {
			agreed = a.comeWith(trust, went, slices.Collect(maps.Keys(g.yes)), to.Path, dir, look)
			list, err := look()
			list = slices.DeleteFunc(list, func(f toolfiles.File) bool {
				return slices.ContainsFunc(agreed, func(x toolfiles.File) bool { return x.Name == f.Name && x.Hash == f.Hash })
			})
			if len(list) > 0 || err != nil {
				return agreedMsg{dir, agreed, changedMsg{p, gen, now, m, list, err}}
			}
		}
		if err != nil || !now.finish() {
			return notGivenMsg{p, now, m, placed, err}
		}
		if err := s.Send(m.text, strings.TrimSpace(m.along+"\n\n"+g.words(placed))); err != nil {
			return notGivenMsg{p, now, m, placed, err}
		}
		switch {
		case placed:
			return agreedMsg{dir, agreed, noteMsg{p, g.name + "'s files are in " + p.Name + "'s copy now.", false}}
		case why != "":
			return noteMsg{p, p.Name + " got " + g.name + "'s changes as text, because " + why + ".", false}
		}
		return nil
	})
}

// bring runs f, which puts files into an agent's copy, if there is one to put
// them into. Until that is done, nothing else can change what a copy counts
// from.
func (a *App) bring(p *pane, to *worktree.Tree, f func() tea.Msg) tea.Cmd {
	if to == nil {
		return a.errands.do(f)
	}
	p.moving = true
	return a.errands.do(func() tea.Msg { return placedMsg{p, f()} })
}

// placedMsg comes when files are no longer on their way into an agent's copy.
type placedMsg struct {
	p    *pane
	then tea.Msg // what came of it
}

// giving is a message on its way to an agent, while the settings of its tools
// are looked at and the files that go with it are put into the agent's copy.
// Until that is done there is no turn that the tool could stop. So a stop is
// noted here, and either the message or the stop comes first.
type giving struct {
	over  atomic.Int32
	ended chan struct{} // closed when the message is with the tool, or won't be
}

const (
	givingSent = iota + 1
	givingStopped
)

func (g *giving) finish() bool  { return g.over.CompareAndSwap(0, givingSent) }
func (g *giving) stop() bool    { return g.over.CompareAndSwap(0, givingStopped) }
func (g *giving) stopped() bool { return g.over.Load() == givingStopped }

// notGivenMsg says that an agent did not get a message with files. The person
// stopped it, its files are only partly there, or the tool has ended.
type notGivenMsg struct {
	p      *pane
	now    *giving
	m      message
	placed bool // its files are in the copy already
	err    error
}

func (m notGivenMsg) said() string {
	return m.p.Name + " did not get " + m.m.whose() + ": " + m.err.Error()
}

// whose names a message that an agent did not get.
func (m message) whose() string {
	if m.from == nil {
		return "your message"
	}
	return "the message from " + m.from.title()
}

// missed says for a notification that an agent did not get a message. The title of
// a thread is never in it, because an agent wrote that.
func (m message) missed() string {
	if m.from == nil {
		return notGot
	}
	return "It did not get a message from another agent"
}

func (a *App) onNotGiven(m notGivenMsg) tea.Cmd {
	p := m.p
	ask, ok := errors.AsType[unasked](m.err)
	if ok && m.now.stopped() {
		ok, m.err = false, nil
	}
	if ok {
		what := "Your message"
		if m.m.from != nil {
			what = upper(m.m.whose())
		}
		p.say(what + " waits, because " + m.m.gift.name + "'s work has files that set up a tool. You decide about these first.")
	} else if m.err != nil {
		p.fail(m.said())
		p.over = ending{why: m.m.missed()}
		a.tell(p, true, "needs you", p.over.why)
	} else {
		p.say("Stopped before " + p.Name + " got this.")
	}
	if m.placed {
		p.say(m.m.gift.name + "'s files are in " + p.Name + "'s copy already.")
	}
	still := p.giving == m.now // nothing has started it again since
	a.takeBack(m)
	switch {
	case ok:
		return tea.Batch(a.count(p), a.askTools(giftMsg{to: p, wait: m.m.gift, gift: *m.m.gift, tools: ask.setUp}))
	case m.err != nil && m.m.from != nil:
		return tea.Batch(a.count(p), a.givesUp(p, m.said()))
	case m.err == nil && still:
		// It was stopped before there was a turn, so no end of one says so.
		if p.th != nil {
			p.th.failed = wasStopped
		}
		if p.th == nil || !p.th.halt {
			a.rests(p)
		} else {
			p.th.halt = false
		}
	}
	return a.count(p)
}

// givesUp tells whoever waits for a thread that it can't begin with its task.
// The task stays, for when someone writes to it.
func (a *App) givesUp(t *pane, why string) tea.Cmd {
	th := t.th
	th.turns++
	th.failed, th.line = why, false
	cmd := a.report(t)
	th.off = true
	return cmd
}

// takeBack puts such a message back into the prompt, or in front of those that
// wait when it is one of another agent, or when the person has to decide about its
// work first.
func (a *App) takeBack(m notGivenMsg) {
	p := m.p
	_, ok := errors.AsType[unasked](m.err)
	m.m.undecided = ok
	still := p.giving == m.now
	if still || p.giving == nil {
		p.open, p.sent = false, message{}
		p.toldSince = p.toldSince[:max(0, len(p.toldSince)-len(m.m.with(m.m.news)))]
	}
	p.untold = slices.Concat(m.m.news, p.untold)
	if ok || m.m.from != nil {
		p.forget(m.m.entry) // it stands with those that wait
	} else if m.m.entry != nil {
		m.m.entry.State = notGiven
	}
	if m.m.task {
		p.th.begun = false
	}
	p.queue = append([]message{m.m}, p.queue...)
	if !ok {
		a.unqueue(p)
	}
	if still {
		p.giving = nil // there is nothing left to stop
		if p.state == working {
			p.state = ready
		}
	}
	a.save()
}

// noSession reports whether the tool said the conversation does not exist.
func (p *pane) noSession(said string) bool {
	return p.Gone != "" && p.id != "" && strings.Contains(said, p.Gone)
}

func (a *App) exited(p *pane, why string) tea.Cmd {
	why = strings.TrimSpace(textsafe.Clean(why))
	p.cutOff()
	if p.th != nil {
		p.th.halt = false
	}
	a.keepID(p)
	p.sess = nil
	if p.state == signedOut {
		return nil
	}
	if !p.wasReady && p.noSession(why) {
		a.lost(p, "")
		return a.start(p)
	}
	p.state, p.why = ended, why
	a.save()
	a.tellGone(p, "Its tool has ended")
	return a.count(p)
}

func (a *App) onTile(m tileMsg) tea.Cmd {
	p := m.p
	if m.gen != p.gen || p.tile == nil {
		return nil
	}
	p.lastOut = time.Now()
	cmds := []tea.Cmd{a.reported(p, p.tile.Status())}
	// A tool that says how it is doing rings as well, but the bell says less.
	if p.tile.TakeBell() && p.report.State == "" && !(a.focused && a.pane() == p) {
		p.bell = true
		if !p.rang { // some ring all the time
			a.tell(p, true, "needs you", "It rang")
			p.rang = !a.focused
		}
	}
	if p.tree != nil && !p.listening && !p.lastKey.IsZero() {
		p.listening = true
		cmds = append(cmds, a.whenQuiet(p, quiet))
	}
	if p.tile.Exited() {
		code := p.tile.ExitCode()
		p.state, p.report, p.bell = ended, term.Status{}, false
		a.tell(p, true, "has stopped", "Its tool has ended")
		if code != 0 {
			p.why = "It ended with code " + strconv.Itoa(code) + "."
			if p.noSession(p.tile.Text()) {
				p.id = ""
				p.why = "It could not find the earlier conversation. The next start is a new one."
			} else if len(p.Told) > 0 && a.clock().Sub(p.opened) < atOnce {
				a.cover(p, p.Name+" ended at once. If it says that it doesn't know an option, its version doesn't fit what Border-line starts it with: "+
					strings.Join(p.Told, " ")+". Update it. If that doesn't help, mode = \"own\" under [tools."+p.Key+"] in Border-line's settings leaves these out. Then it may do more without asking you.")
			}
		}
		a.save()
		return tea.Batch(append(cmds, a.count(p))...)
	}
	return tea.Batch(append(cmds, waitTile(p, m.gen, m.sig))...)
}
