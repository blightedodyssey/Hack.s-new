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
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/theme"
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
	role      role
	th        *thread // what is special about a thread, or nil
	slot      int     // its place on the screen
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
	topic     message  // like sent, but not harness's own word about an answer
	toldSince []string // what it was told since that went out, by harness and by other agents
	untold    []string // what it should hear with its next message

	look    theme.Pane
	colors  palette
	command string // the tool, as set in the settings file

	cli    bool // shows the tool's own screen
	state  state
	why    string    // one line about the state, when there is more to say
	note   string    // what the tool waits for while it works
	since  time.Time // the current work, or loading, began
	stopAt time.Time // the person asked it to stop
	word   int
	dir    string
	tree   *worktree.Tree // the copy it works in, or nil when it works in the person's folder
	old    *worktree.Tree // a copy the session remembers but that can't be used now
	failed bool           // the tile says that its copy could not be made

	files                int  // in the copy that are not in the person's folder yet
	counting, countAgain bool // see count
	moving               bool // files are on their way into the person's folder, or out of it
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
	models   []provider.Model
	detour   provider.Detour // where its requests go, if not to the company that makes it
	log      []*entry
	logStart int // where the running session's entries begin
	long     bool
	scroll   int
	rows     int // height of the log when it was last drawn, rowsW cells wide
	rowsW    int
	queue    []message
	asks     []*ask
	gift     *gift           // work handed over, sent with the next prompt
	behind   []provider.Task // what the tool goes on with although no turn runs
	renew    string          // why the tool has to start again when its turn is over
	once     map[string]bool // notices that come with every start, and were shown

	context   *provider.Context // how full the conversation is, once the tool said so
	limits    []provider.Window
	limitsAt  time.Time
	limitsOld bool // from a record that was already old

	// Its own screen.
	tile    *term.Tile
	used    bool // the person pressed Enter in it
	bell    bool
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
	return len(p.asks) > 0 || p.bell || p.report.State == term.Blocked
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
	// placedMsg says what came of another agent's work for a tile. tree is its
	// copy with that work, or nil if nothing was to go there.
	placedMsg struct {
		note noteMsg
		tree *worktree.Tree
	}
)

// start runs the tool in the tile's current view.
func (a *App) start(p *pane) tea.Cmd {
	if p.role == worker && (p.tree == nil || p.dir != p.tree.Path && !strings.HasPrefix(p.dir, p.tree.Path+"/")) {
		return a.prepare(p) // it only works in its copy
	}
	p.gen++
	p.cutOff()
	p.why, p.bell, p.listening = "", false, false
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
	shared := a.shared(p)
	if p.cli {
		return a.startCLI(p, shared)
	}
	p.loading()
	p.wasReady = false
	o := provider.Options{
		Command: p.command, Dir: p.dir, Env: a.env, Model: p.want, Mode: p.mode, Resume: p.id, Latest: p.latest && p.id == "",
		Servers: shared, Tools: a.tools(p), Apart: a.orch != nil, Alone: p.role == worker,
	}
	if p.role == planner {
		o.Brief = a.brief()
	}
	gen, begin := p.gen, p.Start
	return a.errands.do(func() tea.Msg {
		s, err := begin(o)
		return startedMsg{p: p, gen: gen, sess: s, err: err}
	})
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
	}
	if p.cli && missing != nil { // where the conversation does not show
		a.flash(strings.Join(missing, " "))
	}
	return on
}

func (a *App) startCLI(p *pane, shared []mcp.Server) tea.Cmd {
	if p.newID && !p.used {
		p.id = "" // nothing was ever said in it
	}
	c := agents.CLI{Resume: p.id, Model: p.want, Mode: p.mode, Used: p.used, Servers: shared}
	p.newID = false
	if p.id == "" && p.NewID != nil {
		p.id, p.newID = p.NewID(), true
		c.New = p.id
	}
	cmd := exec.Command(p.command, p.Args(c)...)
	cmd.Dir, cmd.Env = p.dir, slices.Concat(a.env, p.Env)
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

// loading begins the wait for a new process. What the last one said no longer
// counts, also while it is still closing.
func (p *pane) loading() {
	p.state, p.since, p.note = starting, time.Now(), ""
	p.context, p.report = nil, term.Status{}
}

// cutOff puts down in the log what was going on when the tool ended.
func (p *pane) cutOff() {
	p.behind = nil
	p.endSteps(true)
	if len(p.asks) > 0 {
		p.say("The open question was not answered.")
	}
	p.asks, p.note, p.renew, p.late, p.cut = nil, "", "", false, cutting{}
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
	s, t := p.sess, p.tile
	p.sess, p.tile = nil, nil
	// What the tile ran before that can still be ending. Two of the same tool
	// must not have the same conversation open.
	before, done := p.ending, make(chan struct{})
	p.ending = done
	a.ending.Go(func() {
		defer close(done)
		if s != nil {
			s.Close()
		}
		if t != nil {
			t.Close(1500 * time.Millisecond)
		}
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
	p.state, p.why = ended, why
	a.tellGone(p, "It could not start")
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
			p.sayOnce("What you write here goes to " + p.detour.To + " and not straight to " + p.Maker + ", because of " + p.detour.From + ". harness can't see what happens there. Another model may answer, and your plan may not be used.")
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
			p.say(p.Name + " began again by itself after it was stopped, so harness stops it again.")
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
		a.asked(p, &ask{id: e.ID, approval: &e})
	case provider.Call:
		return a.called(p, e)
	case provider.Question:
		a.asked(p, &ask{id: e.ID, question: &e})
	case provider.Forgot:
		a.forget(p)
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
		p.mode = e.Mode
		if p.role != member && e.Mode != provider.Ask {
			p.fail(p.Name + " was no longer in the mode that asks first, so harness starts it again.")
			return a.again(p)
		}
		if e.Mode == p.chosen || e.Refused != "" {
			p.chosen = ""
		}
		if e.Refused != "" {
			p.fail(p.Name + " stayed in " + string(e.Mode) + " mode: " + textsafe.Line(e.Refused))
		}
	case provider.ModelChanged:
		if e.Refused != "" {
			return a.refused(p, e.Model, e.Refused)
		}
		p.model = e.Model
		if e.Foreign {
			p.foreign = e.Model
		}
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
	p.state, p.stopAt, p.late = working, time.Time{}, false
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
			p.say("harness ended this turn, so that your message goes in now.")
			why := "harness ended your turn, so that this message of the person reaches you at once. What they asked before still counts, unless this message changes it."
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

// unqueue puts messages that were not sent back in the prompt. Those of other
// agents stay.
func (a *App) unqueue(p *pane) {
	var text []string
	p.queue = slices.DeleteFunc(p.queue, func(m message) bool {
		if m.from != nil {
			return false
		}
		text = append(text, m.text)
		if m.others != "" { // a report that goes with it
			p.leave(m.others)
		}
		if m.gift != nil {
			p.gift = m.gift
		}
		return true
	})
	if len(text) == 0 {
		return
	}
	all := strings.Join(text, "\n\n")
	if a.pane() == p && !a.all && a.edit.Empty() && !a.edit.secret {
		a.edit.Set(all)
		a.begun = a.clock()
		a.flash("Your waiting message is back in the prompt.")
		return
	}
	a.edit.Remember(all)
	p.say("The waiting message was not sent. Press Up in the prompt to get it back.")
}

// message is a prompt: what the log shows, and what the agent gets.
type message struct {
	shown, text string
	others      string // what other agents wrote, see provider.Session.Send
	note        string // what harness adds for this one prompt, and never sends again
	gift        *gift
	from        *pane // the agent that sent it, or nil for the person
	task        bool  // the first message to a thread
	report      bool  // what a thread did
	back        bool  // harness sends the orchestrator back to work
	looked      bool  // and that because it only looked at files, not for its answer
	free        bool  // the person lets it look at files as long as it likes
	asks        int   // how many entries of the person in the log it stands for, once it is sent
}

// next sends a message that waited for the agent to be ready.
func (a *App) next(p *pane) tea.Cmd {
	if len(p.queue) == 0 || p.state != ready || p.sess == nil || p.cut.stop {
		return nil
	}
	m := p.queue[0]
	if m.from != nil && !a.room(p) || m.gift != nil && a.halfway() {
		return nil // tend tries again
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

// send gives the agent a prompt now.
func (a *App) send(p *pane, m message) tea.Cmd {
	if m.from != nil {
		p.add("from", "", m.shown)
		a.alone++
	} else {
		p.add("you", "", m.shown)
		p.rest = active
		m.asks++
	}
	p.did, p.sentBack = false, m.back && !m.looked
	p.looks = looks{on: p.role == planner && (m.from == nil || m.back) && !m.free, again: m.back}
	if p.role == worker {
		p.th.begun, p.th.later = true, nil
		p.th.off = p.th.off && m.from != nil
	}
	p.sent, p.went, p.took, p.open = m, p.untold, false, true
	if !m.back {
		p.topic, p.toldSince = m, nil
	}
	p.toldSince = slices.Concat(p.toldSince, m.with(p.went))
	if len(p.untold) > 0 {
		news := "What happened since your last message, from harness:\n\n" + strings.Join(p.untold, "\n\n")
		m.others, p.untold = strings.TrimSpace(news+"\n\n"+m.others), nil
	}
	if p.role == planner && m.from == nil {
		m.others = strings.TrimSpace(a.reminder() + "\n\n" + m.others)
	}
	m.others = strings.TrimSpace(m.others + "\n\n" + m.note)
	p.scroll = 0
	p.begin()
	a.save()
	s, g := p.sess, m.gift
	if g == nil {
		return func() tea.Msg {
			if err := s.Send(m.text, m.others); err != nil {
				return noteMsg{p, "This was not sent: " + err.Error(), true}
			}
			return nil
		}
	}
	var to *worktree.Tree
	if p.tree != nil && !g.change.Empty() {
		t := *p.tree
		to, p.moving = &t, true
	}
	return a.errands.do(func() tea.Msg {
		placed := g.place(to)
		err := s.Send(m.text, strings.TrimSpace(m.others+"\n\n"+g.words(placed)))
		note := noteMsg{p, g.name + "'s files are in " + p.Name + "'s copy now.", false}
		if err != nil {
			note = noteMsg{p, "This was not sent: " + err.Error(), true}
		}
		if err == nil && !placed {
			note.text = ""
			if !g.change.Empty() {
				note.text = p.Name + " got " + g.name + "'s changes as text, because they don't fit where it works."
			}
		}
		return placedMsg{note, to}
	})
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
		p.state, p.report = ended, term.Status{}
		a.tell(p, true, "has stopped", "Its tool has ended")
		if code != 0 {
			p.why = "It ended with code " + strconv.Itoa(code) + "."
			if p.noSession(p.tile.Text()) {
				p.id = ""
				p.why = "It could not find the earlier conversation. The next start is a new one."
			}
		}
		a.save()
		return tea.Batch(append(cmds, a.count(p))...)
	}
	return tea.Batch(append(cmds, waitTile(p, m.gen, m.sig))...)
}
