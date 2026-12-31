package ui

import (
	"cmp"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// This file is about which tools have a tile: choosing one, the same one twice,
// and putting a tile aside or closing it. A tile that was put aside runs
// nothing. It keeps its conversation and its copy of the project, and the
// session has it, until the person brings it back or closes it for good.

// maxTiles is how many are open at the same time.
const maxTiles = 6

// newPane makes a tile for a tool, with a place in the crew. number is the one
// that it had before, or 0 for one that nobody had.
func (a *App) newPane(ag agents.Agent, number int) *pane {
	p := a.makePane(ag, number)
	a.seat(p)
	return p
}

// makePane is newPane without that place.
func (a *App) makePane(ag agents.Agent, number int) *pane {
	tool, ag := a.cfg.Tools[ag.Key], a.set(ag)
	switch {
	case ag.Start == nil, ag.Locked:
		tool.Mode = "" // which is only about Told. There is no auto mode
	}
	taken := func(n int) bool {
		return slices.ContainsFunc(a.everyone(), func(p *pane) bool { return p.Key == ag.Key && p.number == n })
	}
	if number == 0 {
		number = a.closed[ag.Key] + 1
		for taken(number) || slices.Contains(a.left[ag.Key], number) { // or alone would take that conversation for its own
			number++
		}
	}
	for taken(number) {
		number++
	}
	if number > 1 {
		ag.Name += " " + strconv.Itoa(number)
	}
	p := &pane{
		Agent: ag, number: number, command: config.Expand(tool.Command), cli: tool.View == "cli" || ag.Start == nil,
		mode: provider.Mode(tool.Mode), want: tool.Model, model: tool.Model, dir: a.dir,
	}
	a.dress(p)
	return p
}

// set is the agent as the person's settings want it.
func (a *App) set(ag agents.Agent) agents.Agent {
	if a.cfg.Tools[ag.Key].Mode == "own" {
		return ag.Own()
	}
	return ag
}

// dress gives a tile the colors of the window's theme.
func (a *App) dress(p *pane) {
	p.look = a.theme.Pane(p.Key, p.Name)
	p.look.Name = p.Name // which has the number, if there is one
	p.colors = colorsOf(p.look, a.theme)
	for _, e := range p.log {
		e.w = 0
	}
	for _, k := range p.asks {
		k.of = 0 // not its width, or what was read of it would start over
	}
	if p.tile != nil {
		p.tile.SetColors(p.look.Text, p.look.Bg, p.look.ANSI)
	}
}

// tag is the name of a tile that no other one in this session has.
func (p *pane) tag() string {
	if p.number > 1 {
		return p.Key + "-" + strconv.Itoa(p.number)
	}
	return p.Key
}

// everyone is all tiles, also those that were put aside.
func (a *App) everyone() []*pane { return slices.Concat(a.panes, a.aside) }

// asideNote says for as long as it is so that tiles are put aside, or "". One
// that is being closed for good doesn't count.
func (a *App) asideNote() string {
	n := 0
	for _, p := range a.aside {
		if !p.moving {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n) + " put aside · " + a.leaderName() + " " + a.keyFor("tool")
}

// insert puts a tile between the others.
func (a *App) insert(p *pane, at int, share float64) {
	a.panes = slices.Insert(a.panes, at, p)
	a.share = slices.Insert(a.share, at, share)
	if len(a.panes) > 1 && a.focus >= at {
		a.focus++
	}
}

// remove takes a tile out of the window. It is never the last one. The keyboard
// goes to the tile now, or if that is nil to the one that is next.
func (a *App) remove(p, now *pane) {
	i := a.index(p)
	a.panes = slices.Delete(a.panes, i, i+1)
	a.share = slices.Delete(a.share, i, i+1)
	if a.focus > i || a.focus == len(a.panes) {
		a.focus--
	}
	if len(a.panes) == 1 {
		a.zoom = false
		a.setAll(false)
	}
	a.sel = selection{}
	if now != nil {
		a.focus = a.index(now)
	}
	a.setFocus(a.focused, a.focus)
}

// knows returns the agent with this key. The window's own come first.
func (a *App) knows(key string) (agents.Agent, bool) {
	for _, ag := range slices.Concat(a.opt.Agents, agents.Every()) {
		if ag.Key == key {
			return ag, true
		}
	}
	return agents.Agent{}, false
}

// asksWhat says in the list of tools what one asks the person.
func asksWhat(ag agents.Agent) string {
	switch {
	case ag.Locked:
		return "Asks first. Always in its own copy, because Border-line can't make it ask"
	case ag.Start != nil:
		return "Asks first. In the built-in view or in its own CLI"
	case ag.Asks == "":
		return "Its own CLI. Its own settings say when it asks"
	}
	return "Its own CLI. It " + ag.Asks
}

// pickTool shows the tools that a tile can run, and the tiles that were put
// aside.
func (a *App) pickTool() tea.Cmd {
	if a.moving() {
		return nil
	}
	now := a.pane()
	d := &dialog{title: "Open which tool?", ready: a.settled}
	var tools []agents.Agent
	var away []*pane
	for _, p := range a.aside {
		if !p.moving {
			d.items = append(d.items, choice{label: p.Name + ", as you left it", about: a.asideAbout(p), value: "aside " + p.tag()})
			away = append(away, p)
		}
	}
	var not []choice
	for _, ag := range agents.Every() {
		ag, _ = a.knows(ag.Key)
		set := a.set(ag)
		c := choice{label: ag.Name, about: asksWhat(set), value: ag.Key, warn: set.Unasked}
		if _, err := exec.LookPath(config.Expand(a.cfg.Tools[ag.Key].Command)); err != nil {
			not = append(not, choice{label: ag.Name + ", not installed", about: ag.Install()})
			continue
		}
		d.items = append(d.items, c)
		tools = append(tools, ag)
		if ag.Locked {
			// Its own CLI is a choice of its own here.
			own := set
			own.Start, own.Locked = nil, false
			d.items = append(d.items, choice{label: ag.Name + ", its own CLI", about: asksWhat(own), value: ag.Key + ownScreen, warn: set.Unasked})
		}
	}
	d.items = append(d.items, not...)
	d.pick = func(c choice) tea.Cmd {
		if i := slices.IndexFunc(away, func(p *pane) bool { return c.value == "aside "+p.tag() }); i >= 0 {
			return a.pickPlace(away[i].Agent, away[i], now, false)
		}
		key, own := strings.CutSuffix(c.value, ownScreen)
		if i := slices.IndexFunc(tools, func(ag agents.Agent) bool { return key == ag.Key }); i >= 0 {
			return a.pickPlace(tools[i], nil, now, own)
		}
		a.flash(c.about)
		return nil
	}
	a.open(d)
	return nil
}

func (a *App) settled() bool { return !a.moving() }

// asideAbout says in the list what a tile that was put aside holds.
func (a *App) asideAbout(p *pane) string {
	about := "Its conversation goes on"
	for _, e := range p.log {
		if e.Kind == "you" {
			first, _, _ := strings.Cut(e.Text, "\n")
			about = "You began it with: " + textsafe.Line(first)
			break
		}
	}
	if p.files > 0 {
		about += ". " + plural(p.files, "file") + " not in your folder yet"
	}
	return about
}

// unused reports whether a tile holds nothing to keep or come back to:
// nothing in its session, no pending hand-over, no unkept files, and no kept
// work whose undo would be lost with its copy.
func (p *pane) unused() bool {
	return p.saved().Empty() && p.gift == nil && p.files == 0 && !p.mayUndo()
}

// ownScreen marks the choice of a tool's own CLI in the list of tools.
const ownScreen = " cli"

// pickPlace asks if a tool gets a tile of its own or takes the place of one. away
// is the tile that comes back with it, or nil for a new one. With cli the new
// one shows the tool's own CLI.
func (a *App) pickPlace(ag agents.Agent, away, now *pane, cli bool) tea.Cmd {
	p := away
	if away == nil {
		p = a.newPane(ag, 0)
		// A locked tool's own CLI is a choice of its own in the list, so the
		// other one is the built-in view, whatever the settings say.
		p.cli = cli || p.cli && !p.Locked
	}
	d := &dialog{title: "Open " + p.Name + " where?", ready: a.settled}
	own := choice{label: "In a new tile", value: "new"}
	switch {
	case away != nil:
		own.about = "As you left it"
	case !a.cfg.Worktrees && !p.needsCopy():
		own.about = "Directly in your folder. " + a.mixesUp(ag.Key)
	case slices.ContainsFunc(a.everyone(), func(p *pane) bool { return p.tree != nil }):
		own.about = "With its own copy of your folder as it is now"
	default:
		own.about = "With its own copy of your folder as it is now, if this is a git project"
	}
	if len(a.panes) == maxTiles {
		d.body = a.para("There is no room for more than " + strconv.Itoa(maxTiles) + " tiles.")
		own = choice{label: "Nowhere, leave it as it is"}
	}
	about := now.Name + " is put aside, with its conversation and files. " + a.leaderName() + " " + a.keyFor("tool") + " brings it back."
	if now.unused() {
		about = "Nothing was said in " + now.Name + "'s tile, so it is closed."
	}
	if s := now.unfinished(); s != "" {
		about = s + " That stops. " + about
	}
	if a.direct(now) && !p.needsCopy() && !p.hadCopy() && !p.direct && !p.belongsHere() {
		about += " " + p.Name + " then works directly in your folder."
		if ag.Unasked {
			about += " It " + ag.Asks + "."
		}
		about += " " + a.mixesUp(ag.Key)
	}
	d.items = []choice{own}
	if !a.isLead(now) { // which stays where it is
		d.items = append(d.items, choice{label: "In this tile, instead of " + now.Name, about: about, value: "here"})
	}
	d.pick = func(c choice) tea.Cmd {
		switch {
		case c.value == "":
			return nil
		case c.value == "here" && slices.Contains(a.panes, now):
			return a.show(p, now)
		}
		return a.show(p, nil)
	}
	a.open(d)
	return nil
}

// direct reports whether a new tool in place of this tile works in the person's
// folder itself. That is so when this one does and no other. With copies off, all
// do.
func (a *App) direct(instead *pane) bool {
	return !a.cfg.Worktrees || instead != nil && instead.worksDirectly() &&
		!slices.ContainsFunc(a.panes, func(p *pane) bool { return p != instead && p.worksDirectly() })
}

// mixesUp says which tiles lose their conversation when another one with the
// same tool talks in the person's folder too.
func (a *App) mixesUp(key string) string {
	var who []string
	for _, p := range a.everyone() {
		if p.Key == key && p.cli && p.used && p.id == "" && p.tree == nil && a.alone(p) && p.Last == nil && p.NewID == nil {
			who = append(who, p.Name)
		}
	}
	if len(who) == 0 {
		return ""
	}
	return "Once you write in the new one, " + and(who) + " can't go on with the earlier conversation, because the tool only knows the newest one of a folder."
}

// show opens a tile, a new one or one that was put aside, and prepares its folder.
// With instead it takes the place of that one.
func (a *App) show(p, instead *pane) tea.Cmd {
	a.aside = slices.DeleteFunc(a.aside, func(x *pane) bool { return x == p })
	if instead != nil && a.isLead(instead) {
		instead = nil
	}
	at, share, direct := len(a.panes), 1.0, a.direct(instead)
	if instead != nil {
		at = a.index(instead)
		share = a.share[at]
	}
	a.insert(p, at, share)
	var cmds []tea.Cmd
	before := []chan struct{}{p.ending} // it can have been put aside a moment ago
	if instead != nil {
		if instead.unused() {
			cmds = append(cmds, a.closeFor(instead, worktree.Loss{}, p))
		} else {
			cmds = append(cmds, a.putAside(instead, p))
		}
		before = append(before, instead.ending) // both would work in the same folder
	}
	a.setAll(false)
	a.setFocus(a.focused, a.index(p))
	a.dress(p)
	p.dir, p.why = a.dir, ""
	if p.tree == nil {
		p.tree, p.old = p.old, nil
	}
	var start tea.Cmd
	if p.tree != nil || p.lost || !direct || p.needsCopy() {
		p.state = waiting
		start = a.planCopies(p)
	} else {
		p.gen++
		gen := p.gen
		p.direct = true
		p.state = waiting
		start = func() tea.Msg { return restartMsg{p: p, gen: gen, opening: true} }
		cmds = append(cmds, a.lookForOthers(p))
	}
	wait := func() tea.Msg {
		for _, end := range before {
			if end != nil {
				<-end
			}
		}
		return nil
	}
	a.saver.put(a.snapshot())
	return tea.Batch(append(cmds, a.sameNext(), tea.Sequence(wait, start))...)
}

// sameNext has the next window open with the tools that this one shows now.
func (a *App) sameNext() tea.Cmd {
	if a.leads() {
		return nil // its tiles come and go with the work
	}
	var keys []string
	for _, p := range a.panes {
		if !p.fighter { // it is there for one job
			keys = append(keys, p.Key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	return a.forLater(func(c *config.Choices) { c.Tiles = keys })
}

// putAside stops a tile's tool and takes the tile out of the window. The
// keyboard goes to now, as in remove. Messages that wait and any pending
// hand-over stay with the tile so bringing it back restores them.
func (a *App) putAside(p, now *pane) tea.Cmd {
	if a.isLead(p) {
		return nil
	}
	stop := a.stop(p)
	p.state, p.why, p.bell, p.report = ended, "", false, term.Status{}
	p.requested, p.waking, p.onReady = false, false, ""
	a.remove(p, now)
	a.aside = append(a.aside, p)
	a.unqueue(p)
	return stop
}

// closingMsg says what would be lost with a tile.
type closingMsg struct {
	d       *dialog
	p       *pane
	tree    *worktree.Tree
	loss    worktree.Loss
	missing []string // of its files, in the person's folder
	undo    bool     // its last keep can still be undone
}

// closeTile asks what is to become of a tile.
func (a *App) closeTile(p *pane) tea.Cmd {
	if a.isLead(p) {
		a.flash("The agent that leads stays in the window.")
		return nil
	}
	if len(a.panes) == 1 {
		a.flash("This is the only tile. " + a.leaderName() + " " + a.keyFor("tool") + " puts another tool in its place.")
		return nil
	}
	if a.tooEarly(p) || a.moving() {
		return nil
	}
	if a.checks.runsIn(p) {
		a.flash("A check runs in its copy. Esc in the tile of the agent that leads stops that.")
		return nil
	}
	d := a.look(p, "Close "+p.Name+"'s tile?")
	at := cmp.Or(p.tree, p.old)
	if at == nil {
		return a.onClosing(closingMsg{d: d, p: p})
	}
	t := *at
	return a.errands.do(func() tea.Msg {
		m := closingMsg{d: d, p: p, tree: &t}
		if t.Left() {
			m.loss = t.Loss()
			m.missing = t.Missing(m.loss.Files)
			m.undo = t.CanUndo()
		}
		return m
	})
}

func (a *App) onClosing(m closingMsg) tea.Cmd {
	p := m.p
	var body []string
	if s := p.unfinished(); s != "" {
		body = append(body, s+" That stops.")
	}
	yes := "Close it for good"
	gone := m.loss
	gone.Files = m.missing
	if n := len(gone.Files); n > 0 {
		body = append(body, p.Name+" has "+plural(n, "file")+" not in your folder yet.")
	}
	if gone.Any() {
		body = append(body, "Closing it for good deletes this: "+textsafe.Line(gone.Error())+".")
		body = append(body, a.howToKeep(gone, m.tree.Path)...)
		yes = "Delete that and close it for good"
	} else {
		body = append(body, "Nothing that it changed would be lost.")
	}
	if m.undo {
		body = append(body, a.noUndo())
	}
	if len(p.saved().Waiting) > 0 {
		body = append(body, "What you wrote to it and did not send is not lost: Up in the prompt brings it back.")
	}
	a.found(m.d, dialog{
		body: a.para(body...),
		items: []choice{
			{label: "Leave it open"},
			{label: "Put it aside", about: "It stops. Its conversation and files stay as they are. " + a.leaderName() + " " + a.keyFor("tool") + " brings it back.", value: "aside"},
			{label: yes, about: "Its conversation stays in " + p.Name + "'s own history.", value: "close"},
		},
		pick: func(c choice) tea.Cmd {
			if c.value == "" || a.moving() {
				return nil
			}
			if a.checks.runsIn(p) {
				a.flash(meanwhile)
				return nil
			}
			at := cmp.Or(p.tree, p.old)
			if len(a.panes) == 1 || !slices.Contains(a.panes, p) || (at == nil) != (m.tree == nil) || at != nil && *at != *m.tree {
				a.flash(meanwhile)
				return nil
			}
			var cmd tea.Cmd
			if c.value == "aside" {
				cmd = a.putAside(p, nil)
				a.flash(p.Name + " is put aside. " + a.leaderName() + " " + a.keyFor("tool") + " brings it back.")
			} else {
				cmd = a.closeFor(p, m.loss, nil)
			}
			a.save()
			return tea.Batch(cmd, a.sameNext())
		},
	})
	return nil
}

// closedMsg says what came of closing a tile for good.
type closedMsg struct {
	p   *pane
	err error
}

// closeFor closes a tile for good, with this loss that the person agreed to.
// Until its copy is gone, it counts as put aside. The keyboard goes to now, as in
// remove.
func (a *App) closeFor(p *pane, loss worktree.Loss, now *pane) tea.Cmd {
	if !p.saved().Empty() {
		a.leaves(p)
		if a.closed == nil {
			a.closed = map[string]int{}
		}
		a.closed[p.Key] = max(a.closed[p.Key], p.number)
	}
	stop := a.putAside(p, now)
	at := cmp.Or(p.tree, p.old)
	if at == nil || !at.Left() {
		a.forget(p)
		return stop
	}
	t := *at
	p.moving = true
	p.closing = true
	return tea.Sequence(stop, a.errands.do(func() tea.Msg { return closedMsg{p, t.Remove(loss)} }))
}

// forget takes a closed tile out of the session. What was written to it and not
// sent goes to a tile that stays.
func (a *App) forget(p *pane) {
	a.aside = slices.DeleteFunc(a.aside, func(x *pane) bool { return x == p })
	if len(p.unsent) > 0 {
		to := a.pane()
		to.unsent = append(to.unsent, p.unsent...)
		to.say("What you wrote to " + p.Name + " was not sent. Press Up in the prompt to get it back.")
	}
}

// noUndo says that a keep stays, because the copy that it came from goes.
func (a *App) noUndo() string {
	return "What you kept of its work stays in your folder. " + a.leaderName() + " " + a.keyFor("undo") + " can't take it out any more."
}

func (a *App) onClosed(m closedMsg) {
	m.p.moving = false
	m.p.closing = false
	if m.err == nil {
		a.forget(m.p)
	} else {
		a.flash(m.said() + " " + a.leaderName() + " " + a.keyFor("tool") + " brings it back.")
	}
	a.save()
}

func (m closedMsg) said() string {
	why := "Its copy could not be deleted: " + textsafe.Line(m.err.Error()) + "."
	if now, ok := m.err.(*worktree.Loss); ok {
		why = "Nothing was deleted, because its copy changed after you were asked. It now holds " + now.Error() + "."
	}
	return m.p.Name + " is only put aside. " + why
}

// howToKeep says how to keep what would be lost with a copy.
func (a *App) howToKeep(gone worktree.Loss, path string) []string {
	path = textsafe.Line(config.Short(path))
	var staged []string
	if len(gone.Staged) > 0 {
		staged = []string{"A staged version is not in the files there: git diff --cached shows it."}
	}
	if len(gone.Files) == 0 {
		return append([]string{"Border-line can't put that into your folder. To keep it, copy it yourself from " + path + "."}, staged...)
	}
	out := []string{"To keep the changed files instead, close this and press " + a.leaderName() + " " + a.keyFor("keep") + "."}
	if gone.Files = nil; gone.Any() {
		out = append(out, "That does not bring the rest. To keep that, copy it yourself from "+path+".")
	}
	return append(out, staged...)
}

// worksDirectly reports whether an agent is in the person's folder itself.
func (p *pane) worksDirectly() bool {
	return p.tree == nil && p.state != idle && p.state != waiting && p.state != held
}

// talks reports whether a tile's tool may have a conversation in its folder.
func (p *pane) talks() bool {
	t := p.saved()
	return t.Used || t.ID != "" || p.sess != nil || p.coming != nil
}

// alone reports whether no other tile has, or ever had, a conversation of the same
// tool in the same folder. Otherwise the newest one there can be that of the other.
// Two tiles only share a folder when it is the person's own.
func (a *App) alone(p *pane) bool {
	return p.tree != nil || !slices.ContainsFunc(a.everyone(), func(x *pane) bool {
		return x != p && x.Key == p.Key && x.tree == nil && x.talks()
	}) && !slices.ContainsFunc(a.left[p.Key], func(n int) bool { return n != p.number })
}

// leaves notes that a tile gives up the conversation that it has. It stays in the
// folder, where another tile must not take it for its own.
func (a *App) leaves(p *pane) {
	if p.tree != nil || !p.talks() || slices.Contains(a.left[p.Key], p.number) {
		return
	}
	if a.left == nil {
		a.left = map[string][]int{}
	}
	a.left[p.Key] = append(slices.Clone(a.left[p.Key]), p.number)
}

const whichOne = "Nobody can tell which conversation in this folder was the one of this tile, so this is a new one. The earlier ones stay in the tool's own history."

// talkMsg says which conversation was the last one in a tile's folder.
type talkMsg struct {
	p   *pane
	gen int
	id  string
	err error
}

// lastTalk is how long a tool gets to say which conversations it has.
const lastTalk = 20 * time.Second

// ask asks a tool for the last conversation in the folder of a tile. The window
// does not wait for the answer when it closes, and nor does stop.
func (a *App) ask(p *pane, answer func(id string, err error) tea.Msg) tea.Cmd {
	last, command, dir := p.Last, p.command, p.dir
	env, _ := p.Environ(a.env, a.cfg.UseAPIKeys)
	life, hush := context.WithCancel(a.life)
	p.hush = hush
	return func() tea.Msg {
		defer hush()
		ctx, cancel := context.WithTimeout(life, lastTalk)
		defer cancel()
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real // the tool goes by that
		}
		id, err := last(dir, func(args ...string) (string, error) {
			cmd := exec.CommandContext(ctx, command, args...)
			cmd.Dir, cmd.Env, cmd.WaitDelay = dir, env, time.Second
			out, err := cmd.Output()
			if ctx.Err() != nil {
				err = errors.New("it did not answer")
			}
			return string(out), err
		})
		if err == nil && id != "" && !session.Resumable(id) {
			id, err = "", errors.New("it named one that can't be opened again")
		}
		return answer(id, err)
	}
}

// lookUp asks a tool for the last conversation in its folder, and starts it with
// that one.
func (a *App) lookUp(p *pane) tea.Cmd {
	p.loading()
	gen := p.gen
	return a.ask(p, func(id string, err error) tea.Msg { return talkMsg{p, gen, id, err} })
}

func (a *App) onTalk(m talkMsg) tea.Cmd {
	p := m.p
	if m.gen != p.gen {
		return nil
	}
	switch {
	case !a.alone(p) && p.id == "": // another tile's tool got a message meanwhile
		a.newTalk(p, whichOne)
	case !a.alone(p), m.err != nil && p.id != "": // the one that it had the last time
	case m.err != nil:
		a.newTalk(p, p.Name+" could not say which conversation was the last one here ("+textsafe.Line(m.err.Error())+"), so this is a new one. The earlier one stays in its own history.")
	case m.id == "":
		a.newTalk(p, p.Name+" has no conversation in this folder any more, so this is a new one.")
	default:
		p.id = m.id
	}
	return a.runCLI(p, a.shared(p))
}

// learnedMsg says which conversation a tile has, before another one with the same
// tool begins one in the same folder. After that, nobody could tell.
type learnedMsg struct {
	p   *pane
	gen int
	id  string
}

// learn finds that out for all tiles whose conversation nobody could tell from
// that of this one, which has none yet.
func (a *App) learn(p *pane) (cmds []tea.Cmd) {
	if p.tree != nil || p.talks() {
		return nil
	}
	for _, x := range a.everyone() {
		if x != p && x.Key == p.Key && x.cli && x.used && x.tree == nil && x.Last != nil && a.alone(x) && a.nothingNew(x) {
			gen := x.gen
			cmds = append(cmds, a.ask(x, func(id string, _ error) tea.Msg { return learnedMsg{x, gen, id} }))
		}
	}
	return cmds
}

func (a *App) onLearned(m learnedMsg) {
	if m.id != "" && m.gen == m.p.gen && a.alone(m.p) {
		m.p.id = m.id
		a.save()
	}
}

// withoutKeys says which variables a tool does not get. All of its tiles say it
// in the same words, so that one box is enough.
func (a *App) withoutKeys(p *pane, removed []string) string {
	ag, _ := a.knows(p.Key)
	return ag.Name + " doesn't get " + and(removed) + ", because it would use any account that it finds a key for. The setting use_api_keys changes this."
}

// newTalk has the tool's own screen begin a new conversation.
func (a *App) newTalk(p *pane, why string) {
	a.leaves(p)
	p.id, p.used, p.latest = "", false, false
	a.inform(p, why, false)
}
