// Package ui is the window: tiles, prompt, approvals and everything the
// person can do with them.
//
// One goroutine owns all of it (Bubble Tea's). Agents, files and git run in
// commands and report back with messages, so a slow or stuck one never
// freezes the window.
package ui

import (
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

// Options open a window.
type Options struct {
	Dir    string // "" asks for a folder first
	Agents []agents.Agent
	// Orchestrator is the agent that plans and hands out work to the others,
	// or nil for a window without one.
	Orchestrator *agents.Agent
	Config       config.Config
	Theme        theme.Theme
	Session      *session.Session // to open again, or nil
	Held         *session.Held    // the mark that Session is open, which the window gives back
	Notices      []string         // to show at the start
	Warning      string           // to agree to before any agent starts
}

// App is the window.
type App struct {
	opt   Options
	cfg   config.Config
	theme theme.Theme
	env   []string
	keys  map[string]string // key name to action

	dir   string
	panes []*pane   // first those with a place of their own, then the threads
	share []float64 // of the space, for each place
	front []*pane   // the tile that shows in each place
	focus int
	zoom  bool
	all   bool // the prompt goes to every agent

	leader  bool
	edit    editor
	begun   time.Time        // when the text in the prompt was begun
	clock   func() time.Time // for what tests have to set
	after   func(time.Duration, func() tea.Msg) tea.Cmd
	ctrlC   time.Time
	dialog  *dialog
	flashed time.Time

	flashText string
	w, h      int
	lay       layout
	focused   bool // the terminal window has the focus
	frame     int
	ticking   bool
	dirty     bool
	view      tea.View
	last      *canvas.Canvas
	sel       selection
	picking   bool // the mouse button that chose a tile is still down

	sess    *session.Session
	held    *session.Held
	others  []session.Tile // of agents this version does not know
	saver   *saver
	saving  bool // saveMsg is on its way
	looked  bool // see lookAgain
	errands *errands
	copying sync.Mutex // only one errand makes copies at a time

	orch    *pane   // the orchestrator, or nil
	leads   []*lead // the agents that can be that
	made    int     // threads so far
	chooser chooser
	alone   int // messages between agents since the person last did something

	ending sync.WaitGroup // tools that were told to end
}

type (
	tickMsg    struct{}
	usageMsg   map[string]omarchy.Usage
	othersMsg  struct{ p *pane }
	awayMsg    struct{} // the person may be in another window from now on
	restartMsg struct {
		p   *pane
		gen int
	}
)

// New makes a window. Nothing runs until Bubble Tea starts it.
func New(o Options) (*App, error) {
	a := &App{opt: o, cfg: o.Config, theme: o.Theme, dir: o.Dir, focused: true, dirty: true, saver: &saver{}, held: o.Held, errands: &errands{}, clock: time.Now, after: after}
	var removed []string
	a.env, removed = agents.Env(o.Config.UseAPIKeys)
	if len(removed) > 0 {
		o.Notices = append(o.Notices, "Not using "+strings.Join(removed, ", ")+", so you are not billed by the API. The setting use_api_keys changes this.")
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
	add := func(ag agents.Agent, look theme.Pane) *pane {
		tool := o.Config.Tools[ag.Key]
		p := &pane{
			Agent: ag, look: look, command: config.Expand(tool.Command), cli: tool.View == "cli" || ag.Start == nil,
			mode: provider.Mode(tool.Mode), want: tool.Model, model: tool.Model, dir: a.dir, slot: len(a.front),
			colors: palette{look.Text, look.Muted, look.Accent, look.Touches[len(look.Touches)-1], a.theme.Good, a.theme.Bad, a.theme.Warn},
		}
		a.panes, a.share, a.front = append(a.panes, p), append(a.share, 1), append(a.front, p)
		return p
	}
	for _, ag := range o.Agents {
		add(ag, a.theme.Pane(ag.Key, ag.Name))
	}
	if o.Orchestrator != nil {
		if err := a.addOrchestrator(*o.Orchestrator, add); err != nil {
			return nil, err
		}
	}
	if a.sess != nil {
		a.restore()
	}
	return a, nil
}

// restore puts back what a saved session had.
func (a *App) restore() {
	for _, t := range a.sess.Tiles {
		i := slices.IndexFunc(a.panes, func(p *pane) bool { return p.Key == t.Provider && string(p.role) == t.Role })
		switch {
		case t.Role == string(worker):
			i = a.restoreThread(t)
		case t.Role == led && a.restoreLed(t):
			continue
		}
		if i < 0 {
			a.others = append(a.others, t)
			a.opt.Notices = append(a.opt.Notices, "This session also has a tile for "+textsafe.Line(t.Provider)+", which this version does not know. It is kept, but not shown.")
			continue
		}
		p := a.panes[i]
		p.id, p.used, p.latest = t.ID, t.Used, t.Used && t.ID == ""
		p.cli = p.Start == nil || t.View == "cli" && p.role == member
		if t.Model != "" {
			p.want, p.model = t.Model, t.Model
		}
		if t.Tree != nil && p.role != planner {
			tr := *t.Tree
			p.tree = &tr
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
	for _, p := range a.panes {
		a.unqueue(p)
	}
}

func (a *App) pane() *pane { return a.panes[a.focus] }

// Init starts the window.
func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{a.usage()}
	switch {
	case a.dir == "":
		cmds = append(cmds, a.pickFolder())
	default:
		cmds = append(cmds, a.enter())
	}
	return tea.Batch(cmds...)
}

// enter opens the folder, after asking if it is trusted.
func (a *App) enter() tea.Cmd {
	if session.Trusted(a.dir) {
		return a.begin()
	}
	a.open(&dialog{
		title: "Do you trust this folder?",
		body: a.para(config.Short(a.dir), "",
			"Agents read the files here, and a project's own settings can make them run programs. Only say yes to projects you know."),
		items: []choice{{label: "No, close"}, {label: "Yes, I trust it", value: "yes"}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return tea.Quit
			}
			if err := session.Trust(a.dir); err != nil {
				a.flash("This could not be remembered: " + err.Error())
			}
			return a.begin()
		},
		cancel: func() tea.Cmd { return tea.Quit },
	})
	return nil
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
				return a.begin()
			},
			cancel: func() tea.Cmd { return tea.Quit },
		})
		return nil
	}
	if a.sess == nil {
		a.sess = session.New(a.dir)
		var err error
		if a.held, err = session.Lock(a.sess.ID); err != nil {
			a.opt.Notices = append(a.opt.Notices, "This window could not mark its session as open, so don't run "+brand.Name+" clean while it is. "+err.Error())
		}
	}
	a.env = procs.InSession(a.env, a.sess.ID)
	for _, n := range a.opt.Notices {
		a.pane().say(n)
	}
	a.opt.Notices = nil
	agents := a.members()
	copies := a.cfg.Worktrees && len(agents) > 1
	for _, p := range agents {
		p.dir, p.state = a.dir, waiting
		copies = copies || p.tree != nil
	}
	cmds := []tea.Cmd{a.lookForCutOffs()}
	for _, t := range a.workers() {
		cmds = append(cmds, a.count(t))
	}
	if a.orch != nil { // it only reads, so it needs no copy
		a.orch.dir = a.dir
		cmds = append(cmds, a.start(a.orch))
	}
	if copies {
		return tea.Batch(append(cmds, a.planCopies(agents...))...)
	}
	return tea.Batch(append(cmds, a.startHere(agents...))...)
}

// startHere starts agents in the person's folder itself. The session is saved
// also while there is nothing in it, so that other windows can see that
// someone works in this folder.
func (a *App) startHere(panes ...*pane) tea.Cmd {
	a.saver.put(a.snapshot())
	cmds := []tea.Cmd{a.lookForOthers(panes[0])}
	for _, p := range panes {
		cmds = append(cmds, a.start(p))
	}
	return tea.Batch(cmds...)
}

// lookForOthers warns when another window has agents in this same folder.
func (a *App) lookForOthers(p *pane) tea.Cmd {
	dir, id := a.dir, a.sess.ID
	return func() tea.Msg {
		for _, s := range session.Others(id) {
			if s.Dir == dir && slices.ContainsFunc(s.Tiles, func(t session.Tile) bool { return t.Tree == nil && t.Role == "" }) {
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
	p.fail(warning)
	if p.cli {
		a.flash(warning) // its own CLI covers what the tile says
	}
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

func (a *App) anyWorking() bool {
	return slices.ContainsFunc(a.panes, func(p *pane) bool { return p.state == working })
}

const tick = 120 * time.Millisecond

// tickIfNeeded keeps the clock running only while something moves.
func (a *App) tickIfNeeded() tea.Cmd {
	every := time.Duration(0)
	for _, p := range a.panes {
		if p.state == starting {
			every = time.Second // only to say when it takes too long
		}
	}
	if a.flashText != "" || a.anyWorking() {
		every = tick
	}
	if every == 0 || a.ticking {
		return nil
	}
	a.ticking = true
	return a.after(every, func() tea.Msg { return tickMsg{} })
}

// Update handles one message.
func (a *App) Update(m tea.Msg) (tea.Model, tea.Cmd) {
	cmd := tea.Batch(a.update(m), a.tend())
	news := a.sendNews()
	if err := a.saver.failed(); err != nil {
		a.flash("This session could not be saved: " + err.Error())
	}
	a.syncSecret()
	a.relayout()
	a.dirty = true
	return a, tea.Batch(cmd, news, a.tickIfNeeded())
}

func (a *App) update(m tea.Msg) tea.Cmd {
	switch m.(type) {
	case tea.FocusMsg, tea.KeyPressMsg, tea.PasteMsg, tea.MouseClickMsg:
		if !a.focused {
			a.here()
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
	case awayMsg:
		a.setFocus(false, a.focus)
	case restartMsg:
		if m.gen == m.p.gen {
			return a.start(m.p)
		}
	case saveMsg:
		a.saving = false
		a.save()
	case othersMsg:
		a.onOthers(m.p)
	case placedMsg:
		m.note.p.given(m.tree)
		a.save()
		if m.note.text != "" {
			a.update(m.note)
		}
		return a.count(m.note.p)
	case noteMsg:
		if m.bad {
			m.p.fail(m.text)
		} else {
			m.p.say(m.text)
		}
	case cutMsg:
		return a.wasCut(m)
	case modeMsg:
		m.p.chosen = ""
		m.p.fail("The mode did not change: " + m.err.Error())
	case modelMsg:
		if m.gen != m.p.gen {
			return nil // another one runs now, and began with the right one
		}
		return a.refused(m.p, "", m.err.Error())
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
		if a.front[p.slot] == p {
			p.box = a.lay.panes[p.slot]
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
	n, focus := len(a.front), a.pane().slot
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
	a.focused, a.focus = window, i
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
	want := k != nil && k.now() != nil && k.now().Secret && (a.edit.secret || a.edit.Empty())
	if a.edit.secret && !want {
		a.edit.Clear()
	}
	a.edit.secret = want
}
