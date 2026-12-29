package ui

import (
	"cmp"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// quitCopy is a copy that quitting might remove. It is copied off the tile so
// git can look at it without the window.
type quitCopy struct {
	name string
	tree worktree.Tree
	old  bool // from p.old: only still there if Left() says so, as in Close
}

// quitMsg says what closing the window now would cut off or take away.
type quitMsg struct {
	d    *dialog
	open []string // what is unfinished in the tiles
	undo []string // names of tiles whose kept work can no longer be undone after quit
}

// askQuit quits, after a question when that would cut something off or lose
// the way back of a keep.
func (a *App) askQuit() tea.Cmd {
	var open []string
	for _, p := range a.panes {
		if s := p.unfinished(); s != "" {
			open = append(open, s)
		}
	}
	var maybe []quitCopy
	for _, p := range a.everyone() {
		if at := cmp.Or(p.tree, p.old); at != nil && at.First != "" && (at.Base != at.First || hasUndoOffer(p)) {
			maybe = append(maybe, quitCopy{name: p.Name, tree: *at, old: p.tree == nil})
		}
	}
	if len(maybe) == 0 {
		if len(open) == 0 {
			return tea.Quit
		}
		d := a.quitDialog(open, nil)
		a.open(&d)
		return nil
	}
	d := &dialog{title: "Quit now?", body: a.para("Looking at the copies…"), late: true}
	a.open(d)
	return a.errands.do(func() tea.Msg {
		m := quitMsg{d: d, open: open}
		for _, c := range maybe {
			if c.old && !c.tree.Left() {
				continue // as in Close
			}
			if c.tree.CanUndo() && !c.tree.Loss().Any() {
				m.undo = append(m.undo, c.name)
			}
		}
		return m
	})
}

// onQuit turns what git found into the question, or quits when nothing is lost.
func (a *App) onQuit(m quitMsg) tea.Cmd {
	if a.dialog != m.d {
		return nil // the person closed the question meanwhile
	}
	if len(m.open) == 0 && len(m.undo) == 0 {
		a.dialog = nil
		return tea.Quit
	}
	a.found(m.d, a.quitDialog(m.open, m.undo))
	return nil
}

// quitDialog builds the body and choices of the quit question. More kinds of
// lines can be appended to body before the choices (such as files not yet in
// the folder).
func (a *App) quitDialog(open, undo []string) dialog {
	body := slices.Clone(open)
	if len(undo) > 0 {
		body = append(body, "What you kept from "+and(undo)+" stays in your folder, and "+a.leaderName()+" "+a.keyFor("undo")+" can't take it back out after you quit.")
	}
	quit := choice{label: "Quit", about: "The conversation and what you kept stay", value: "quit"}
	if len(open) > 0 {
		quit = choice{label: "Stop and quit", about: "The conversation and the changes so far are kept", value: "quit"}
	}
	return dialog{
		title: "Quit now?",
		body:  a.para(body...),
		items: []choice{{label: "Stay"}, quit},
		pick: func(c choice) tea.Cmd {
			if c.value == "quit" {
				return tea.Quit
			}
			return nil
		},
	}
}
