// Package ui is the window: tiles, prompt, approvals and everything the
// person can do with them.
//
// One goroutine owns all of it (Bubble Tea's). Agents, files and git run in
// commands and report back with messages, so a slow or stuck one never
// freezes the window.
package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/theme"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// Options open a window.
type Options struct {
	Dir     string // "" asks for a folder first
	Agents  []agents.Agent
	Config  config.Config
	Theme   theme.Theme
	Session *session.Session // to open again, or nil
	Notices []string         // to show at the start
}

// App is the window.
type App struct {
	opt   Options
	cfg   config.Config
	theme theme.Theme
	env   []string
	keys  map[string]string // key name to action

	dir   string
	panes []*pane
	share []float64 // of the space, for each tile
	focus int
	zoom  bool
	all   bool // the prompt goes to every agent

	leader  bool
	edit    editor
	typed   time.Time // last key that writes text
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

	sess    *session.Session
	unsaved bool
	saver   *saver
}

type (
	tickMsg  struct{}
	usageMsg map[string]omarchy.Usage
	treesMsg struct {
		trees map[*pane]worktree.Tree
		root  string
		err   error
	}
	restartMsg struct {
		p   *pane
		gen int
	}
)

// New makes a window. Nothing runs until Bubble Tea starts it.
func New(o Options) (*App, error) {
	a := &App{opt: o, cfg: o.Config, theme: o.Theme, dir: o.Dir, focused: true, dirty: true, saver: &saver{}}
	var removed []string
	a.env, removed = provider.Env(o.Config.UseAPIKeys)
	if len(removed) > 0 {
		o.Notices = append(o.Notices, "Not using "+strings.Join(removed, ", ")+", so you are not billed by the API. The setting use_api_keys changes this.")
		a.opt.Notices = o.Notices
	}
	var err error
	if a.keys, err = bindings(o.Config); err != nil {
		return nil, err
	}
	a.sess = o.Session
	for _, ag := range o.Agents {
		tool := o.Config.Tools[ag.Key]
		look := a.theme.Pane(ag.Key, ag.Name)
		p := &pane{
			Agent: ag, look: look, command: config.Expand(tool.Command), cli: tool.View == "cli" || ag.Start == nil,
			mode: provider.Mode(tool.Mode), want: tool.Model, model: tool.Model, dir: a.dir,
			colors: palette{look.Text, look.Muted, look.Accent, look.Touches[len(look.Touches)-1], a.theme.Good, a.theme.Bad, a.theme.Warn},
		}
		a.panes = append(a.panes, p)
		a.share = append(a.share, 1)
	}
	if a.sess != nil {
		a.restore()
	}
	return a, nil
}

// restore puts back what a saved session had.
func (a *App) restore() {
	for _, t := range a.sess.Tiles {
		for _, p := range a.panes {
			if p.Key != t.Provider {
				continue
			}
			p.id, p.used, p.latest = t.ID, t.Used, t.Used && t.ID == ""
			p.cli = p.Start == nil || t.View == "cli"
			if t.Model != "" {
				p.want, p.model = t.Model, t.Model
			}
			if t.Tree != nil {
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
		}
	}
}

func (a *App) pane() *pane { return a.panes[a.focus] }

// Init starts the window.
func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{a.usage()}
	switch {
	case a.dir == "":
		a.pickFolder()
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
	muted := canvas.Style{Fg: a.theme.Muted}
	a.open(&dialog{
		title: "Do you trust this folder?",
		body: para(muted, config.Short(a.dir), "",
			"Agents read the files here, and a project's own settings can make them run programs. Only say yes to projects you know."),
		items: []choice{{label: "Yes, I trust it", value: "yes"}, {label: "No, close"}},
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
	resumed := a.sess != nil
	if !resumed {
		a.sess = session.New(a.dir)
	}
	for _, n := range a.opt.Notices {
		a.pane().say(n)
	}
	for _, p := range a.panes {
		p.dir, p.state = a.dir, waiting
	}
	if len(a.panes) == 1 && a.panes[0].tree == nil {
		return a.start(a.panes[0])
	}
	if !a.cfg.Worktrees {
		return a.startAll()
	}
	dir, id := a.dir, a.sess.ID
	have := map[*pane]*worktree.Tree{}
	for _, p := range a.panes {
		have[p] = p.tree
	}
	panes := slices.Clone(a.panes)
	return func() tea.Msg { return makeTrees(dir, id, panes, have) }
}

func makeTrees(dir, id string, panes []*pane, have map[*pane]*worktree.Tree) treesMsg {
	m := treesMsg{trees: map[*pane]worktree.Tree{}, root: worktree.Root(dir)}
	if m.root == "" {
		return m
	}
	base := ""
	for _, p := range panes {
		if t := have[p]; t != nil && t.Exists() {
			m.trees[p] = *t
			continue
		}
		if base == "" {
			if base, m.err = worktree.Start(m.root); m.err != nil {
				return m
			}
		}
		if t := have[p]; t != nil {
			if m.err = t.Remove(false); m.err != nil {
				return m
			}
		}
		t, err := worktree.Create(m.root, base, config.DataDir(), id, p.Key)
		if err != nil {
			m.err = err
			return m
		}
		m.trees[p] = t
	}
	return m
}

func (a *App) onTrees(m treesMsg) tea.Cmd {
	for p, t := range m.trees {
		p.tree = &t
		p.dir = t.Path
		if rel, err := filepath.Rel(m.root, a.dir); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			if in := filepath.Join(t.Path, rel); isDir(in) {
				p.dir = in
			}
		}
	}
	a.save()
	if m.err != nil {
		a.pane().fail("git could not make a copy for every agent, so only one starts by itself. " + m.err.Error())
	}
	if m.root != "" && m.err == nil {
		return a.startAll()
	}
	// No copies: the agents would share the folder. Start one and ask about
	// the others.
	var cmds []tea.Cmd
	first := true
	for _, p := range a.panes {
		switch {
		case p.tree != nil:
			cmds = append(cmds, a.start(p))
		case first:
			first = false
			cmds = append(cmds, a.start(p))
		default:
			p.state = held
			if m.err != nil {
				p.why = "Another agent already works in this folder, and both would change the same files."
			}
		}
	}
	return tea.Batch(cmds...)
}

func (a *App) startAll() tea.Cmd {
	var cmds []tea.Cmd
	for _, p := range a.panes {
		cmds = append(cmds, a.start(p))
	}
	return tea.Batch(cmds...)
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
			p.limits, p.limitsAt = u.Windows, u.At
		}
	}
	again := a.usage()
	return tea.Tick(time.Minute, func(time.Time) tea.Msg { return again() })
}

// flash shows a message under the prompt for a few seconds.
func (a *App) flash(s string) { a.flashText, a.flashed = s, time.Now() }

func (a *App) anyWorking() bool {
	return slices.ContainsFunc(a.panes, func(p *pane) bool { return p.state == working })
}

const tick = 120 * time.Millisecond

// tickIfNeeded keeps the clock running only while something moves.
func (a *App) tickIfNeeded() tea.Cmd {
	need := a.flashText != "" || a.anyWorking()
	if k := a.pane().ask(); k != nil && !need {
		need = time.Since(k.shown) < 2*pauseFor
	}
	if !need || a.ticking {
		return nil
	}
	a.ticking = true
	return tea.Tick(tick, func(time.Time) tea.Msg { return tickMsg{} })
}

// Update handles one message.
func (a *App) Update(m tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.update(m)
	if err := a.saver.failed(); err != nil {
		a.flash("This session could not be saved: " + err.Error())
	}
	a.syncSecret()
	a.relayout()
	a.dirty = true
	return a, tea.Batch(cmd, a.tickIfNeeded())
}

func (a *App) update(m tea.Msg) tea.Cmd {
	switch m := m.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = m.Width, m.Height
		a.sel = selection{}
	case tea.FocusMsg:
		a.setFocus(true, a.focus)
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
	case treesMsg:
		return a.onTrees(m)
	case usageMsg:
		return a.onUsage(m)
	case restartMsg:
		if m.gen == m.p.gen {
			return a.start(m.p)
		}
	case noteMsg:
		if m.bad {
			m.p.fail(m.text)
		} else {
			m.p.say(m.text)
		}
	case flashMsg:
		a.flash(string(m))
	case changesMsg:
		return a.onChanges(m)
	case keptMsg:
		a.onKept(m)
	case giftMsg:
		return a.onGift(m)
	}
	return nil
}

type flashMsg string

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
	a.lay = arrange(a.w, a.h, len(a.panes), a.focus, a.zoom, n, a.share)
	for i, p := range a.panes {
		p.box, p.body = a.lay.panes[i], canvas.Rect{}
		if p.box.W == 0 {
			continue
		}
		_, _, p.body, _ = inside(p.box, p.cli)
		if p.tile != nil && p.body.W > 0 && p.body.H > 0 {
			p.tile.Resize(p.body.W, p.body.H)
		}
	}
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
	if k := now.ask(); was != now && k != nil {
		k.shown = time.Time{} // start its pause again
	}
}

// syncSecret hides what is typed while it answers a secret question. If the
// question goes away, so does the text: it must not end up in a message.
func (a *App) syncSecret() {
	k := a.pane().ask()
	want := k != nil && k.question != nil && k.open && k.question.Items[k.item].Secret && !a.all
	if a.edit.secret && !want {
		a.edit.Clear()
	}
	a.edit.secret = want
}
