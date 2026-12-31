package ui

import (
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// lastMsg is the last keep of an agent's work, asked for by undo.
type lastMsg struct {
	d     *dialog
	p     *pane
	trees []worktree.Tree // all copies as they were then, first the one of p
	last  worktree.Last
	sub   string // see startsIn
	tools setUp  // what comes back and sets up a tool
	rest  []byte // the patch of everything else
	cut   string // see cutOffs
	err   error
}

type undoneMsg struct {
	p     *pane
	spots []spot // of the copies that count from somewhere else now
	done  worktree.Undone
	cut   string // see cutOffs, when there is an err
	err   error
}

// spot is where the window keeps a copy: in a tile, also when the agent does
// not use it now, or in the session, for an agent that this version does not
// know. That one has no tile.
type spot struct {
	p    *pane
	tree **worktree.Tree
}

// spots returns all copies of this session.
func (a *App) spots() []spot {
	var out []spot
	for _, p := range a.everyone() {
		if p.tree != nil {
			out = append(out, spot{p, &p.tree})
		} else if p.old != nil {
			out = append(out, spot{p, &p.old})
		}
	}
	for i := range a.others {
		if a.others[i].Tree != nil {
			out = append(out, spot{nil, &a.others[i].Tree})
		}
	}
	return out
}

// set notes where the copies count from. While files are moving, nothing else
// may change that.
func set(spots []spot, trees []worktree.Tree, moving bool) {
	for i, s := range spots {
		*s.tree = &trees[i]
		if s.p != nil {
			s.p.moving = moving
		}
	}
}

// undo shows what the last keep of an agent's work did, and offers to take
// that out of the person's folder again. The agent can go on meanwhile: its
// copy stays as it is.
func (a *App) undo(p *pane) tea.Cmd {
	if a.tooEarly(p) || a.moving() || a.noCopy(p, "so Border-line can't take its changes out.") {
		return nil
	}
	d := a.look(p, "Take "+p.Name+"'s last changes out of "+textsafe.Line(config.Short(p.tree.Root))+"?")
	trees := []worktree.Tree{*p.tree}
	for _, s := range a.spots() {
		if s.p != p {
			trees = append(trees, **s.tree)
		}
	}
	sub := p.startsIn()
	return a.errands.do(func() tea.Msg {
		m := lastMsg{d: d, p: p, trees: trees, sub: sub, cut: cutOffs(trees[0].Root, trees[0].Root)}
		if m.last, m.err = trees[0].Last(trees[1:]...); m.err == nil {
			m.tools, m.rest, m.err = apart(m.last.Change, m.last.Goes, trees[0].Root, sub)
		}
		return m
	})
}

func (a *App) onLast(m lastMsg) {
	p := m.p
	switch {
	case m.err != nil:
		a.found(m.d, dialog{body: a.para("The last changes could not be read: " + m.err.Error())})
		return
	case m.last.Empty():
		a.found(m.d, dialog{body: a.para("There is no change of " + p.Name + "'s that Border-line can take back out. That only works until it gets a new copy.")})
		return
	}
	about := "You put them there " + ago(m.last.At, a.clock()) + ". " + p.Name + "'s copy "
	if gone := m.last.Newer; len(gone) == 0 {
		about += "still has them."
	} else {
		about += "no longer has " + names(gone) + " like this, so that version will be gone. If you may want it back, commit it first."
	}
	notes := append([]string{about}, moved(m.last.Goes)...)
	var was []worktree.Tree
	var too []string
	for i, s := range m.last.Steps {
		was = append(was, s.Was)
		for _, x := range a.spots() {
			if i > 0 && s.New && x.p != nil && **x.tree == s.Was {
				too = append(too, x.p.Name)
			}
		}
	}
	if len(too) > 0 {
		notes = append(notes, and(too)+"'s work has some of these changes too. They count as new there after this.")
	}
	items := []choice{
		{label: "Not now"},
		{label: "Change " + plural(len(m.last.Files), "file") + " back", about: "What you changed since then stays. " + orNothing, value: "yes", read: true},
	}
	if tooLong(m.tools.patch) {
		items = items[:1]
		notes = append(notes, "What sets up a tool is too long to be shown here, so Border-line can't change it back. Do it yourself after you have read it.")
	}
	a.found(m.d, dialog{
		body:  a.listed(listing{cut: m.cut, files: m.last.Files, tools: m.tools, notes: notes, careful: len(m.last.Newer) > 0 || len(m.last.Goes.MovedFrom) > 0, patch: m.rest, path: m.trees[0].Root}),
		items: items,
		pick: func(c choice) tea.Cmd {
			// Also the copies that have nothing to do with it have to be as they
			// were. What was kept from one meanwhile can be the same work.
			if c.value == "" || a.moving() || a.unchanged(m.trees) == nil {
				return nil
			}
			spots := a.unchanged(was)
			// The session is saved with the old starting points first. See
			// worktree.Undo for why.
			var now []worktree.Tree
			for _, s := range m.last.Steps {
				now = append(now, s.Now)
			}
			set(spots, now, true)
			p.undoing = true
			a.saver.put(a.snapshot())
			return a.errands.do(func() tea.Msg {
				out := undoneMsg{p: p, spots: spots, done: worktree.Undone{Trees: was}}
				if err := a.saver.wait(); err != nil {
					out.err = fmt.Errorf("the session could not be saved: %w", err)
					return out
				}
				if out.done, out.err = m.last.Undo(onlyTold(m.last.Goes, onlyAsked(m.tools.files, was[0].Root, m.sub))); out.err != nil {
					out.cut = cutOffs(was[0].Root, was[0].Root)
				}
				return out
			})
		},
	})
}

// unchanged finds copies that count from where they did when the person was
// asked. When one of them no longer does, it says so and returns nothing.
func (a *App) unchanged(was []worktree.Tree) []spot {
	var out []spot
	for _, t := range was {
		for _, s := range a.spots() {
			if **s.tree == t {
				out = append(out, s)
				break
			}
		}
	}
	if len(out) != len(was) {
		a.flash(meanwhile)
		return nil
	}
	return out
}

func (a *App) onUndone(m undoneMsg) tea.Cmd {
	set(m.spots, m.done.Trees, false)
	m.p.undoing = false
	if m.err == nil {
		said := a.moved(m.p, m.said(), m.done.Trees[0].Root)
		if u, ok := a.play().(undoer); ok {
			said = tea.Batch(said, u.undone(m.p))
		}
		return said
	}
	next := onlyCopy(m.p, m.cut)
	_, clash := errors.AsType[*worktree.Conflict](m.err)
	if clash && m.cut == "" {
		next = "If you kept another agent's work after this, take that out first (" + a.leaderName() + " " + a.keyFor("undo") + " in its tile). Otherwise edit the file yourself."
	}
	a.explain(m.p, unwritten(m.err), m.said(), next, clash && m.cut == "")
	return a.recount()
}

// said is what came of it.
func (m undoneMsg) said() string {
	switch {
	case m.err != nil:
		return whyNot(m.err, " changed in your folder since then, in the same place.")
	case m.done.Files == 0:
		return "Your folder did not have these changes any more, so nothing was written."
	}
	return "Took " + m.p.Name + "'s last changes back out of " + config.Short(m.done.Trees[0].Root) + ", " + plural(m.done.Files, "file") + ". Its copy stays as it is."
}
