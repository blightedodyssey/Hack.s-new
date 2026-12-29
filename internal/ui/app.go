// Package ui is the window: tiles, prompt, approvals and everything the
// person can do with them.
//
// One goroutine owns all of it (Bubble Tea's). Agents, files and git run in
// commands and report back with messages, so a slow or stuck one never
// freezes the window.
package ui

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/theme"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// Options open a window.
type Options struct {
	Dir    string // "" asks for a folder first
	Agents []agents.Agent
	// Orchestrator is the agent that plans and hands out work to the others,
	// or nil for a window without one.
	Orchestrator *agents.Agent
	Config       config.Config
	Theme        theme.Theme         // Border-line's own
	Desktop      *theme.Theme        // the one of the desktop, or nil
	Themes       <-chan *theme.Theme // those it has later, or nil. See theme.Follow
	Session      *session.Session    // to open again, or nil
	Held         *session.Held       // the mark that Session is open, which the window gives back
	Direct       bool                // the person named a single agent, which works in Dir itself
	Notices      []string            // to show at the start
	Warning      string              // to agree to before any agent starts
	Agreed       func() error        // called then
}

// App is the window.
type App struct {
	opt   Options
	cfg   config.Config
	theme theme.Theme
	env   []string
	keys  map[string]string // key name to action

	dir   string
	trust session.Trust // what the person said about dir
	// heard is what could not be looked at when they said yes all the same.
	heard   []string
	changed *again           // the open question about files that set up the tools
	panes   []*pane          // first those with a place of their own, then the threads
	aside   []*pane          // tiles that the person has put aside, which run nothing
	closed  map[string]int   // see session.Session
	left    map[string][]int // the same
	share   []float64        // of the space, for each place
	front   []*pane          // the tile that shows in each place
	focus   int
	zoom    bool
	all     bool // the prompt goes to every agent

	leader  bool
	edit    editor
	begun   time.Time // when the text in the prompt was begun
	edited  time.Time // when it was last changed
	typing  time.Time // see arrives, for this and the next three
	lastKey time.Time
	beat    time.Time        // the last tick
	stood   time.Time        // when the window last went on after it had stood still
	replyTo *ask             // what that text answers, or nil for a message
	oldText bool             // that text is from before the session was opened again
	clock   func() time.Time // for what tests have to set
	after   func(time.Duration, func() tea.Msg) tea.Cmd
	putIn   func(worktree.Tree, worktree.Work, func(worktree.Change) error) error
	ctrlC   time.Time
	dialog  *dialog
	flashed time.Time

	flashText string
	covered   []string        // what a tool's own CLI covers in its tile, see inform
	boxed     map[string]bool // what was in a box for that already
	w, h      int
	lay       layout
	focused   bool // the terminal window has the focus
	frame     int
	ticking   bool
	dirty     bool
	view      tea.View
	last      *canvas.Canvas // what is on the screen
	spare     *canvas.Canvas // what was there before, for the next one
	sel       selection
	back      time.Time                      // the person came back to this window
	down      map[tea.MouseButton]buttonDown // the mouse buttons that a tool in a tile holds for pressed
	later     []giftMsg                      // work with a question that has to wait

	sess    *session.Session
	held    *session.Held
	others  []session.Tile // of agents this version does not know
	saver   *saver
	hush    context.CancelFunc // ends what tools are asked, see ask
	life    context.Context
	saving  bool // saveMsg is on its way
	looked  bool // see lookAgain
	errands *errands
	chooser chooser
	copying sync.Mutex     // only one errand makes copies at a time
	ending  sync.WaitGroup // tools that were told to end
	bar     bar            // what the desktop's bar can read, see offer

	orch    *pane   // the orchestrator, or nil
	leads   []*lead // the agents that can be that
	made    int     // threads so far
	between int     // messages between agents since the person last did something
}

type (
	tickMsg    struct{}
	usageMsg   map[string]omarchy.Usage
	othersMsg  struct{ p *pane }
	awayMsg    struct{} // the person may be in another window from now on
	flashMsg   string   // for the last line
	restartMsg struct {
		p   *pane
		gen int
		now bool // see start
	}
)

// New makes a window. Nothing runs until Bubble Tea starts it.
func New(o Options) (*App, error) {
	a := &App{opt: o, cfg: o.Config, dir: o.Dir, focused: true, dirty: true, saver: &saver{}, held: o.Held, errands: &errands{}, clock: time.Now, after: after, putIn: worktree.Tree.Give, boxed: map[string]bool{}, down: map[tea.MouseButton]buttonDown{}}
	a.life, a.hush = context.WithCancel(context.Background())
	a.theme = a.wantedTheme()
	var removed []string
	a.env, removed = agents.Env(o.Config.UseAPIKeys)
	if len(removed) > 0 {
		s := "use_api_keys is off, so the tools don't get " + strings.Join(removed, ", ") + ". They could bill an API or cloud account."
		o.Notices = append(o.Notices, s)
		a.boxed[s] = true // it is the same at every start, which is no reason for a box
		a.opt.Notices = o.Notices
	}
	var err error
	if a.cfg.Leader, err = leaderKey(o.Config.Leader); err != nil {
		return nil, err
	}
	if a.keys, err = bindings(a.cfg); err != nil {
		return nil, err
	}
	a.sess = o.Session
	if o.Orchestrator != nil {
		if err := a.addOrchestrator(*o.Orchestrator); err != nil {
			return nil, err
		}
	}
	if a.sess != nil {
		a.restore()
	}
	for _, ag := range o.Agents {
		if a.sess == nil || !slices.ContainsFunc(a.everyone(), func(p *pane) bool { return p.role == member && p.Key == ag.Key }) {
			a.insert(a.newPane(ag, 0), len(a.members()), 1)
		}
	}
	for _, p := range a.panes {
		// The same at every start of this window is no reason for a box either.
		if _, removed := p.Environ(a.env, a.cfg.UseAPIKeys); len(removed) > 0 {
			a.boxed[a.withoutKeys(p, removed)] = true
		}
	}
	return a, nil
}

// restore puts back what a saved session had.
func (a *App) restore() {
	a.closed, a.left = maps.Clone(a.sess.Closed), maps.Clone(a.sess.Left)
	tiles := slices.Clone(a.sess.Tiles)
	last := func(t session.Tile) int { // a thread needs the tile that started it
		if t.Role == string(worker) {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(tiles, func(x, y session.Tile) int { return last(x) - last(y) })
	for _, t := range tiles {
		if t.Role == led && a.restoreLed(t) {
			continue
		}
		p := a.restoreTile(t)
		if p == nil {
			a.others = append(a.others, t)
			a.opt.Notices = append(a.opt.Notices, "This session also has a tile for "+textsafe.Line(t.Provider)+", which this version does not know. It is kept, but not shown.")
			a.dropped(t.Provider, t)
			continue
		}
		p.id, p.used, p.latest = t.ID, t.Used, t.Used && t.ID == ""
		p.direct = t.Direct
		p.cli = p.Start == nil || t.View == "cli" && p.role == member
		a.dropped(p.Name, t)
		if t.Model != "" {
			p.want, p.model = t.Model, t.Model
		}
		if t.Tree != nil && p.role != planner {
			tr := *t.Tree
			p.tree = &tr
		} else if len(t.Dropped) > 0 {
			p.lost = true
		}
		for _, e := range t.Log {
			if e.State == "running" {
				e.State = "failed"
			}
			p.log = append(p.log, &entry{Entry: e})
			if e.Kind == "you" {
				a.edit.Remember(e.Text)
			}
		}
		for _, text := range t.Waiting {
			p.queue = append(p.queue, message{shown: text, text: text})
		}
		p.untold = append(t.News, p.untold...)
	}
	if len(a.members()) == 0 && len(a.aside) > 0 { // the file was edited
		a.insert(a.aside[0], 0, 1)
		a.aside = a.aside[1:]
	}
	a.edit.Set(a.sess.Draft)
	for _, p := range a.everyone() {
		a.unqueue(p)
	}
	a.oldText = !a.edit.Empty()
}

// restoreTile makes the tile that a saved one goes into, or returns nil when there
// is none for it here.
func (a *App) restoreTile(t session.Tile) *pane {
	switch t.Role {
	case string(worker):
		return a.restoreThread(t)
	case string(planner):
		if a.orch != nil && a.orch.Key == t.Provider {
			return a.orch
		}
		return nil
	case string(member):
	default:
		return nil
	}
	ag, ok := a.knows(t.Provider)
	if !ok {
		return nil
	}
	p := a.newPane(ag, max(1, t.Number))
	if t.Aside || len(a.members()) == a.maxTiles() {
		p.state = ended
		a.aside = append(a.aside, p)
	} else {
		a.insert(p, len(a.members()), 1)
	}
	return p
}

// dropped says what of a tile could not be put back.
func (a *App) dropped(name string, t session.Tile) {
	for _, d := range t.Dropped {
		a.opt.Notices = append(a.opt.Notices, textsafe.Line(name+": "+d))
	}
}

func (a *App) pane() *pane { return a.panes[a.focus] }

// Init starts the window.
func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{a.usage(), a.nextTheme()}
	switch {
	case a.dir == "":
		cmds = append(cmds, a.pickFolder())
	default:
		cmds = append(cmds, a.enter())
	}
	return tea.Batch(cmds...)
}

// begin starts the agents, first making each one a copy of the project.
func (a *App) begin() tea.Cmd {
	if a.opt.Warning != "" {
		a.open(&dialog{
			title: "Start the agents anyway?",
			body:  a.para(a.opt.Warning),
			items: []choice{{label: "No, close"}, {label: "Yes, start them", value: "yes"}},
			pick: func(c choice) tea.Cmd {
				if c.value == "" {
					return tea.Quit
				}
				a.opt.Warning = ""
				if a.opt.Agreed != nil {
					if err := a.opt.Agreed(); err != nil {
						a.opt.Notices = append(a.opt.Notices, "Your answer about new skills could not be saved, so the next window asks again. "+err.Error())
					}
				}
				return a.begin()
			},
			cancel: func() tea.Cmd { return tea.Quit },
		})
		return nil
	}
	members := a.members()
	one := members[0]
	if a.sess == nil && len(members) == 1 {
		one.direct = a.opt.Direct
	}
	copies := a.cfg.Worktrees && (len(members) > 1 || !one.direct && !one.belongsHere())
	if a.sess == nil {
		a.sess = session.New(a.dir)
		var err error
		if a.held, err = session.Lock(a.sess.ID); err != nil {
			a.opt.Notices = append(a.opt.Notices, "This window could not mark its session as open, so don't run "+brand.Name+" clean while it is. "+err.Error())
		}
	}
	a.env = procs.InSession(a.env, a.sess.ID)
	for _, n := range a.opt.Notices {
		a.inform(a.reader(), n, false)
	}
	a.opt.Notices = nil
	for _, p := range members {
		p.dir, p.state = a.dir, waiting
		copies = copies || p.tree != nil
	}
	cmds := []tea.Cmd{a.lookForCutOffs()}
	for _, p := range slices.Concat(a.aside, a.workers()) {
		cmds = append(cmds, a.count(p))
	}
	if a.orch != nil { // it only reads, so it needs no copy
		a.orch.dir = a.dir
		cmds = append(cmds, a.start(a.orch))
	}
	if copies {
		cmds = append(cmds, a.planCopies(members...))
	} else {
		cmds = append(cmds, a.startHere(members...))
	}
	return tea.Batch(cmds...)
}

// startHere starts agents in the person's folder itself. The session is saved
// also while there is nothing in it, so that other windows can see that
// someone works in this folder.
func (a *App) startHere(panes ...*pane) tea.Cmd {
	a.saver.put(a.snapshot())
	cmds := []tea.Cmd{a.lookForOthers(panes[0])}
	for _, p := range panes {
		p.lost = false
		cmds = append(cmds, a.start(p))
	}
	return tea.Batch(cmds...)
}

// lookForOthers warns when another window has agents in this same folder.
func (a *App) lookForOthers(p *pane) tea.Cmd {
	dir, id := a.dir, a.sess.ID
	return func() tea.Msg {
		for _, s := range session.Others(id) {
			if s.Dir == dir && slices.ContainsFunc(s.Tiles, func(t session.Tile) bool { return t.Tree == nil && !t.Aside && t.Role == "" }) {
				return othersMsg{p}
			}
		}
		return nil
	}
}

// lookAgain does it once more before the first message, unless the person
// knows already. The other window can have come later than this one.
func (a *App) lookAgain(p *pane) tea.Cmd {
	if a.looked || p.tree != nil || p.role != member {
		return nil
	}
	a.looked = true
	return a.lookForOthers(p)
}

func (a *App) onOthers(p *pane) {
	a.looked = true
	const warning = "Another window also has an agent working directly in this folder. They can change the same files."
	a.inform(p, warning, true)
}

// usage reads the limits Omarchy collected, now and once a minute.
func (a *App) usage() tea.Cmd {
	names := map[string]string{}
	for _, p := range a.panes {
		names[p.Key] = p.Usage
	}
	return func() tea.Msg {
		m := usageMsg{}
		for key, n := range names {
			if u, ok := omarchy.ReadUsage(n); ok {
				m[key] = u
			}
		}
		return m
	}
}

func (a *App) onUsage(m usageMsg) tea.Cmd {
	for _, p := range a.panes {
		if u, ok := m[p.Key]; ok && u.At.After(p.limitsAt) {
			p.limits, p.limitsAt, p.limitsOld = u.Windows, u.At, u.Stale
		}
	}
	again := a.usage()
	return a.after(time.Minute, again)
}

func after(d time.Duration, m func() tea.Msg) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return m() })
}

// flash shows a message under the prompt for a few seconds.
func (a *App) flash(s string) { a.flashText, a.flashed = s, time.Now() }

// inform tells the person something about an agent in its tile. When that shows
// the agent's own CLI, nobody can read it there, so it also goes into a box.
func (a *App) inform(p *pane, text string, bad bool) {
	if bad {
		p.fail(text)
	} else {
		p.say(text)
	}
	a.cover(p, text)
}

// mention is inform for what needs nothing from the person. A line at the
// bottom is enough for that.
func (a *App) mention(p *pane, text string) {
	p.say(text)
	if p.cli {
		a.flash(text)
	}
}

// cover puts text into that box if the tile covers it. What was in one before
// is only shown for a moment: nobody has to close a box each time that a tool
// starts.
func (a *App) cover(p *pane, text string) {
	switch {
	case !p.cli:
	case a.boxed[text]:
		a.flash(text)
	default:
		a.boxed[text] = true
		a.covered = append(a.covered, text)
	}
}

// showCovered opens the box, with all there is to say, once no other is open.
func (a *App) showCovered() {
	if len(a.covered) == 0 || a.dialog != nil {
		return
	}
	if a.boxed[a.flashText] { // the box takes the place of the line at the bottom
		a.covered = append([]string{a.flashText}, a.covered...)
	}
	a.open(&dialog{
		title: "Before you go on",
		body:  a.para(strings.Join(a.covered, "\n\n")),
		items: []choice{{label: "Close"}},
		from:  a.clock().Add(answer.Pause), // an Enter can be on its way to the CLI
	})
	a.covered = nil
}

// reader is the tile for what is not about one agent: the orchestrator's, or the
// first that shows it.
func (a *App) reader() *pane {
	if a.orch != nil {
		return a.orch
	}
	return a.panes[max(0, slices.IndexFunc(a.panes, func(p *pane) bool { return !p.cli }))]
}

func (a *App) anyWorking() bool {
	return slices.ContainsFunc(a.panes, func(p *pane) bool { return p.state == working })
}

const tick = 120 * time.Millisecond

// tickIfNeeded keeps the clock running only while something moves.
func (a *App) tickIfNeeded() tea.Cmd {
	starts := slices.ContainsFunc(a.panes, func(p *pane) bool { return p.state == starting }) // to say when it takes too long
	// While a question is open, it shows whether the window keeps up.
	asks := a.asking() != nil || a.dialog != nil && !a.dialog.from.IsZero()
	if a.ticking || a.flashText == "" && !a.anyWorking() && !starts && !asks {
		return nil
	}
	a.ticking, a.beat = true, a.clock()
	return a.after(tick, func() tea.Msg { return tickMsg{} })
}

// Update handles one message.
func (a *App) Update(m tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.update(m)
	a.showCovered()
	cmd = tea.Batch(cmd, a.sendLate(), a.tend())
	news := a.sendNews()
	if err := a.saver.failed(); err != nil {
		a.flash("This session could not be saved: " + err.Error())
	}
	a.syncSecret()
	a.relayout()
	a.offer()
	a.dirty = true
	return a, tea.Batch(cmd, news, a.tickIfNeeded())
}

func (a *App) update(m tea.Msg) tea.Cmd {
	a.arrives()
	switch m.(type) {
	case tea.FocusMsg, tea.KeyPressMsg, tea.PasteMsg, tea.MouseClickMsg:
		if !a.focused {
			a.back = a.clock()
			a.here()
		}
	}
	if a.lay.small { // nobody can see what one of these would do
		switch m := m.(type) {
		case tea.KeyPressMsg:
			if keyName(m) == "ctrl+c" {
				return a.quitSmall()
			}
			return nil
		case tea.PasteMsg, tea.MouseMsg:
			return nil
		}
	}
	switch m := m.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = m.Width, m.Height
		a.sel = selection{}
	case tea.BlurMsg:
		a.setFocus(false, a.focus)
	case tea.KeyPressMsg:
		a.sel = selection{}
		return a.key(m)
	case tea.PasteMsg:
		return a.paste(m)
	case tea.MouseMsg:
		return a.mouse(m)
	case tickMsg:
		a.ticking = false
		a.frame++
		if a.flashText != "" && time.Since(a.flashed) > 6*time.Second {
			a.flashText = ""
		}
	case startedMsg:
		return a.onStarted(m)
	case eventsMsg:
		return a.onEvents(m)
	case tileMsg:
		return a.onTile(m)
	case errandMsg:
		return a.update(a.errands.take(m.n))
	case planMsg:
		return a.onPlan(m)
	case copiesMsg:
		return a.onCopies(m)
	case filesMsg:
		return a.onFiles(m)
	case foldersMsg:
		a.onFolders(m)
	case usageMsg:
		return a.onUsage(m)
	case themeMsg:
		return a.onTheme(m)
	case awayMsg:
		a.setFocus(false, a.focus)
	case restartMsg:
		switch {
		case m.gen != m.p.gen:
		case m.now:
			return a.startNow(m.p)
		default:
			return a.start(m.p)
		}
	case saveMsg:
		a.saving = false
		a.save()
	case othersMsg:
		a.onOthers(m.p)
	case noteMsg:
		a.inform(m.p, m.text, m.bad)
	case flashMsg:
		a.flash(string(m))
	case cutMsg:
		return a.wasCut(m)
	case placedMsg:
		m.p.moving = false
		return a.update(m.then)
	case notGivenMsg:
		return a.onNotGiven(m)
	case changedMsg:
		return a.onChanged(m)
	case decideMsg:
		a.onDecide(m)
	case agreedMsg:
		return a.onAgreed(m)
	case refusedMsg:
		return a.onRefused(m)
	case changesMsg:
		a.onChanges(m)
	case keptMsg:
		return a.onKept(m)
	case lastMsg:
		a.onLast(m)
	case undoneMsg:
		return a.onUndone(m)
	case toldMsg:
		return a.onTold(m)
	case giftMsg:
		return a.onGift(m)
	case countMsg:
		return a.onCount(m)
	case quietMsg:
		return a.onQuiet(m)
	case lossMsg:
		a.onLoss(m)
	case closingMsg:
		return a.onClosing(m)
	case closedMsg:
		a.onClosed(m)
	case talkMsg:
		return a.onTalk(m)
	case learnedMsg:
		a.onLearned(m)
	case freshMsg:
		return a.onFresh(m)
	}
	return nil
}

// relayout works out where everything goes and tells the CLI tiles.
func (a *App) relayout() {
	if a.w == 0 {
		return
	}
	rows, _, _ := a.edit.Rows(max(2, a.w-6-canvas.Width(a.pane().Name)-3))
	n := max(1, min(len(rows), max(1, a.h/4)))
	if a.pane().gift != nil && !a.all {
		n++
	}
	a.bringForward()
	a.lay = a.place(a.zoom, n)
	for _, p := range a.panes {
		p.box, p.body = canvas.Rect{}, canvas.Rect{}
		if at := a.slot(p); a.front[at] == p {
			p.box = a.lay.panes[at]
		}
		if p.box.W == 0 {
			continue
		}
		p.body = a.parts(p).body
		if p.tile != nil && p.body.W > 0 && p.body.H > 0 {
			p.tile.Resize(p.body.W, p.body.H)
		}
	}
}

// place works out the layout. With an orchestrator the others are around it.
func (a *App) place(zoom bool, promptRows int) layout {
	n, focus := len(a.front), a.slot(a.pane())
	if a.orch != nil && !zoom {
		if l, ok := around(a.w, a.h, n, focus, promptRows, a.share); ok {
			return l
		}
		zoom = true // rows of tiles would leave no room for the one in the centre
	}
	return arrange(a.w, a.h, n, focus, zoom, promptRows, a.share)
}

// roomForOne reports whether the window shows one tile also without zoom.
func (a *App) roomForOne() bool {
	return a.place(false, a.lay.prompt.H-2).how == single
}

// setFocus moves the keyboard to a tile, or notes that the whole window got
// or lost it.
func (a *App) setFocus(window bool, i int) {
	was := a.pane()
	a.focused, a.focus, a.leader = window, i, false
	now := a.pane()
	if was != now && was.tile != nil {
		was.tile.Focus(false)
	}
	if now.tile != nil {
		now.tile.Focus(window && !a.all)
	}
	if window {
		now.bell = false
	}
}

// syncSecret hides what is typed while it answers a secret question. If the
// question goes away, so does the text: it must not end up in a message. A
// message that was begun before the question came stays readable, until the
// person empties the prompt.
func (a *App) syncSecret() {
	k := a.asking()
	want := k != nil && k.now() != nil && !k.stopped && k.now().Secret && (a.edit.secret || a.edit.Empty())
	if a.edit.secret && !want {
		a.edit.Clear()
	}
	a.edit.secret = want
}
