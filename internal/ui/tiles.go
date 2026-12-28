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

// newPane makes a tile for a tool. number is the one that it had before, or 0.
func (a *App) newPane(ag agents.Agent, number int) *pane {
	tool := a.cfg.Tools[ag.Key]
	taken := func(n int) bool {
		return slices.ContainsFunc(a.everyone(), func(p *pane) bool { return p.Key == ag.Key && p.number == n })
	}
	for number = max(1, number); taken(number); {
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

// insert puts a tile between the others.
func (a *App) insert(p *pane, at int, share float64) {
	a.panes = slices.Insert(a.panes, at, p)
	a.share = slices.Insert(a.share, at, share)
	if len(a.panes) > 1 && a.focus >= at {
		a.focus++
	}
}

// remove takes a tile out of the window. It is never the last one.
func (a *App) remove(p *pane) {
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
		c := choice{label: ag.Name, about: asksWhat(ag), value: ag.Key}
		if _, err := exec.LookPath(config.Expand(a.cfg.Tools[ag.Key].Command)); err != nil {
			not = append(not, choice{label: ag.Name + ", not installed", about: ag.Missing})
			continue
		}
		d.items = append(d.items, c)
		tools = append(tools, ag)
	}
	d.items = append(d.items, not...)
	fresh := ""
	if a.cfg.Worktrees {
		fresh = "With its own copy of your folder as it is now"
	}
	d.pick = func(c choice) tea.Cmd {
		if i := slices.IndexFunc(away, func(p *pane) bool { return c.value == "aside "+p.tag() }); i >= 0 {
			return a.pickPlace(away[i].Name, "As you left it", now, func() *pane { return away[i] })
		}
		if i := slices.IndexFunc(tools, func(ag agents.Agent) bool { return c.value == ag.Key }); i >= 0 {
			return a.pickPlace(tools[i].Name, fresh, now, func() *pane { return a.newPane(tools[i], 0) })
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
		about += ". " + plural(p.files, "file") + " to keep"
	}
	return about
}

// pickPlace asks if a tool gets a tile of its own or takes the place of one.
func (a *App) pickPlace(name, about string, now *pane, get func() *pane) tea.Cmd {
	d := &dialog{title: "Open " + name + " where?", ready: a.settled}
	own := choice{label: "In a new tile", about: about, value: "new"}
	if len(a.panes) == maxTiles {
		d.body = a.para("There is no room for more than " + strconv.Itoa(maxTiles) + " tiles.")
		own = choice{label: "Nowhere, leave it as it is"}
	}
	about = now.Name + " is put aside, with its conversation and files. " + a.leaderName() + " " + a.keyFor("tool") + " brings it back."
	if now.saved().Empty() {
		about = "Nothing was said in " + now.Name + "'s tile, so it is closed."
	}
	if s := now.unfinished(); s != "" {
		about = s + " That stops. " + about
	}
	d.items = []choice{own, {label: "In this tile, instead of " + now.Name, about: about, value: "here"}}
	d.pick = func(c choice) tea.Cmd {
		switch {
		case c.value == "":
			return nil
		case c.value == "here" && slices.Contains(a.panes, now):
			return a.show(get(), now)
		}
		return a.show(get(), nil)
	}
	a.open(d)
	return nil
}

// show opens a tile, a new one or one that was put aside, and starts its tool.
// With instead it takes the place of that one.
func (a *App) show(p, instead *pane) tea.Cmd {
	a.aside = slices.DeleteFunc(a.aside, func(x *pane) bool { return x == p })
	at, share := len(a.panes), 1.0
	if instead != nil {
		at = a.index(instead)
		share = a.share[at]
	}
	a.insert(p, at, share)
	var cmds []tea.Cmd
	if instead != nil {
		if instead.saved().Empty() {
			cmds = append(cmds, a.closeFor(instead, worktree.Loss{}, true))
		} else {
			cmds = append(cmds, a.putAside(instead))
		}
	}
	a.setAll(false)
	a.setFocus(a.focused, a.index(p))
	a.dress(p)
	p.dir, p.why = a.dir, ""
	if p.tree == nil {
		p.tree, p.old = p.old, nil
	}
	var start tea.Cmd
	if p.tree != nil || a.cfg.Worktrees && len(a.panes) > 1 {
		p.state = waiting
		start = a.planCopies(p)
	} else {
		p.gen++
		gen := p.gen
		p.loading()
		start = func() tea.Msg { return restartMsg{p, gen} }
		cmds = append(cmds, a.lookForOthers(p))
	}
	before := p.ending // it can have been put aside a moment ago
	wait := func() tea.Msg {
		if before != nil {
			<-before
		}
		return nil
	}
	a.saver.put(a.snapshot())
	return tea.Batch(append(cmds, a.sameNext(), tea.Sequence(wait, start))...)
}

// sameNext has the next window open with the tools that this one shows now.
func (a *App) sameNext() tea.Cmd {
	var keys []string
	for _, p := range a.panes {
		keys = append(keys, p.Key)
	}
	return a.forLater(func(c *config.Choices) { c.Tiles = keys })
}

// putAside stops a tile's tool and takes the tile out of the window.
func (a *App) putAside(p *pane) tea.Cmd {
	a.unqueue(p)
	p.gift = nil
	stop := a.stop(p)
	p.state, p.why, p.bell, p.report = ended, "", false, term.Status{}
	a.remove(p)
	a.aside = append(a.aside, p)
	return stop
}

// closingMsg says what would be lost with a tile.
type closingMsg struct {
	d       *dialog
	p       *pane
	tree    *worktree.Tree
	loss    worktree.Loss
	missing []string // of its files, in the person's folder
}

// closeTile asks what is to become of a tile.
func (a *App) closeTile(p *pane) tea.Cmd {
	if len(a.panes) == 1 {
		a.flash("This is the only tile. " + a.leaderName() + " " + a.keyFor("tool") + " puts another tool in its place.")
		return nil
	}
	if a.tooEarly(p) || a.moving() {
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
	if gone.Any() {
		body = append(body, "Closing it for good deletes this: "+textsafe.Line(gone.Error())+".")
		body = append(body, a.howToKeep(gone, m.tree.Path)...)
		yes = "Delete that and close it for good"
	} else {
		body = append(body, "Nothing that it changed would be lost.")
	}
	a.found(m.d, dialog{
		body: a.para(body...),
		items: []choice{
			{label: "Leave it open"},
			{label: "Put it aside", about: "It stops and keeps its conversation and files. " + a.leaderName() + " " + a.keyFor("tool") + " brings it back.", value: "aside"},
			{label: yes, about: "Its conversation stays in " + p.Name + "'s own history.", value: "close"},
		},
		pick: func(c choice) tea.Cmd {
			if c.value == "" || a.moving() {
				return nil
			}
			at := cmp.Or(p.tree, p.old)
			if len(a.panes) == 1 || !slices.Contains(a.panes, p) || (at == nil) != (m.tree == nil) || at != nil && *at != *m.tree {
				a.flash(meanwhile)
				return nil
			}
			var cmd tea.Cmd
			if c.value == "aside" {
				cmd = a.putAside(p)
				a.flash(p.Name + " is put aside. " + a.leaderName() + " " + a.keyFor("tool") + " brings it back.")
			} else {
				cmd = a.closeFor(p, m.loss, false)
			}
			a.save()
			return tea.Batch(cmd, a.sameNext())
		},
	})
	return nil
}

// closedMsg says what came of closing a tile for good.
type closedMsg struct {
	p     *pane
	quiet bool // the person was not told that something is deleted
	err   error
}

// closeFor closes a tile for good, with this loss that the person agreed to.
// Until its copy is gone, it counts as put aside.
func (a *App) closeFor(p *pane, loss worktree.Loss, quiet bool) tea.Cmd {
	stop := a.putAside(p)
	at := cmp.Or(p.tree, p.old)
	if at == nil || !at.Left() {
		a.forget(p)
		return stop
	}
	t := *at
	p.moving = true
	return tea.Sequence(stop, a.errands.do(func() tea.Msg { return closedMsg{p, quiet, t.Remove(loss)} }))
}

func (a *App) forget(p *pane) {
	a.aside = slices.DeleteFunc(a.aside, func(x *pane) bool { return x == p })
}

func (a *App) onClosed(m closedMsg) {
	m.p.moving = false
	if m.err == nil {
		a.forget(m.p)
	} else if !m.quiet {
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
	if len(gone.Files) == 0 {
		return []string{"Border-line can't put that into your folder. To keep it, copy it yourself from " + path + "."}
	}
	out := []string{"To keep the changed files instead, close this and press " + a.leaderName() + " " + a.keyFor("keep") + "."}
	if gone.Files = nil; gone.Any() {
		out = append(out, "That does not bring the rest. To keep that, copy it yourself from "+path+".")
	}
	return out
}

// worksDirectly reports whether an agent is in the person's folder itself.
func (p *pane) worksDirectly() bool {
	return p.tree == nil && p.state != idle && p.state != waiting && p.state != held
}

// alone reports whether no other tile has the same tool in the same folder.
// Otherwise the newest conversation there can be the one of the other.
func (a *App) alone(p *pane) bool {
	return !slices.ContainsFunc(a.panes, func(x *pane) bool {
		return x != p && x.Key == p.Key && x.dir == p.dir && x.state != waiting && x.state != held
	})
}

// talkMsg says which conversation was the last one in a tile's folder.
type talkMsg struct {
	p   *pane
	gen int
	id  string
	err error
}

// patience is how long a tool gets to say which conversations it has.
const patience = 20 * time.Second

// lookUp asks a tool for the last conversation in its folder, and starts it with
// that one.
func (a *App) lookUp(p *pane) tea.Cmd {
	p.loading()
	gen, last, command, dir := p.gen, p.Last, p.command, p.dir
	env, _ := p.Environ(a.env, a.cfg.UseAPIKeys)
	return a.errands.do(func() tea.Msg {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real // the tool goes by that
		}
		id, err := last(dir, func(args ...string) (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), patience)
			defer cancel()
			cmd := exec.CommandContext(ctx, command, args...)
			cmd.Dir, cmd.Env, cmd.WaitDelay = dir, env, time.Second
			out, err := cmd.Output()
			if ctx.Err() != nil {
				err = errors.New("it did not answer")
			}
			return string(out), err
		})
		return talkMsg{p, gen, id, err}
	})
}

func (a *App) onTalk(m talkMsg) tea.Cmd {
	p := m.p
	if m.gen != p.gen {
		return nil
	}
	switch {
	case m.err != nil && p.id != "": // the one that it had the last time
	case m.err != nil:
		a.newTalk(p, p.Name+" could not say which conversation was the last one here ("+textsafe.Line(m.err.Error())+"), so this is a new one. The earlier one stays in its own history.")
	case m.id == "":
		a.newTalk(p, p.Name+" has no conversation in this folder any more, so this is a new one.")
	default:
		p.id = m.id
	}
	return a.runCLI(p, a.shared(p))
}

// withoutKeys says which variables a tool does not get. All of its tiles say it
// in the same words, so that one box is enough.
func (a *App) withoutKeys(p *pane, removed []string) string {
	ag, _ := a.knows(p.Key)
	return ag.Name + " doesn't get " + and(removed) + ", because it would use any account that it finds a key for. The setting use_api_keys changes this."
}

// newTalk has the tool's own screen begin a new conversation.
func (a *App) newTalk(p *pane, why string) {
	p.id, p.used = "", false
	a.inform(p, why, false)
}
