package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// quitCopy is a copy that quitting would remove. It is copied off the tile so
// git can look at it without the window.
type quitCopy struct {
	name string
	tree worktree.Tree
}

// quitMsg says what closing the window now would cut off or take away.
type quitMsg struct {
	d    *dialog
	open []string // what is unfinished in the tiles
	undo []string // copies whose last keep could still be taken back out
}

// quitCopies lists the copies that Close would look at.
func (a *App) quitCopies() []quitCopy {
	var out []quitCopy
	for _, p := range a.everyone() {
		t := p.tree
		if t == nil && p.old != nil && p.old.Left() {
			t = p.old // as in Close
		}
		if t != nil {
			out = append(out, quitCopy{p.Name, *t})
		}
	}
	return out
}

// undoLost names each copy whose keep can still be undone now but whose copy
// Close removes, so quitting takes that undo away. A copy with work that is not
// in the folder stays and keeps its undo.
func (a *App) undoLost(copies []quitCopy) []string {
	undo := a.leaderName() + " " + a.keyFor("undo")
	var out []string
	for _, c := range copies {
		if !c.tree.CanUndo() || c.tree.Loss().Any() {
			continue
		}
		out = append(out, c.name+" has kept work that "+undo+" can take back out. Quitting removes its copy, so that stops working.")
	}
	return out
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
	for _, c := range a.quitCopies() {
		if c.tree.CanUndo() {
			maybe = append(maybe, c)
		}
	}
	if len(maybe) == 0 {
		return a.quitAsk(open, nil) // nothing a quit can take back out
	}
	d := &dialog{title: "Quit now?", body: a.para("Looking at the copies…"), late: true}
	a.open(d)
	undo := a.leaderName() + " " + a.keyFor("undo")
	return a.errands.do(func() tea.Msg {
		m := quitMsg{d: d, open: open}
		for _, c := range maybe {
			if c.tree.Loss().Any() {
				continue // Close keeps a copy with work that is not in the folder
			}
			m.undo = append(m.undo, c.name+" has kept work that "+undo+" can take back out. Quitting removes its copy, so that stops working.")
		}
		return m
	})
}

// onQuit turns what git found into the question, or quits when nothing is lost.
func (a *App) onQuit(m quitMsg) tea.Cmd {
	if a.dialog != m.d {
		return nil // the person closed the question meanwhile
	}
	if len(m.open)+len(m.undo) == 0 {
		a.dialog = nil
		return tea.Quit
	}
	a.fillQuit(m.d, m.open, m.undo)
	return nil
}

// quitAsk shows the question about quitting, or quits at once when there is
// nothing to say.
func (a *App) quitAsk(open, undo []string) tea.Cmd {
	if len(open)+len(undo) == 0 {
		return tea.Quit
	}
	d := &dialog{title: "Quit now?"}
	a.fillQuit(d, open, undo)
	a.open(d)
	return nil
}

func (a *App) fillQuit(d *dialog, open, undo []string) {
	body := append(slices.Clone(open), undo...)
	label, about := "Stop and quit", "The conversation and the changes so far are kept"
	if len(open) == 0 {
		label = "Quit anyway"
		about = "What you kept stays in your folder, but " + a.leaderName() + " " + a.keyFor("undo") + " can't take it back out after resume"
	}
	d.laidW, d.gate, d.sel, d.typed, d.sentence, d.late = 0, answer.Gate{}, 0, 0, false, false
	d.body = a.para(body...)
	d.items = []choice{{label: "Stay"}, {label: label, about: about, value: "quit"}}
	d.pick = func(c choice) tea.Cmd {
		if c.value == "quit" {
			return tea.Quit
		}
		return nil
	}
}
