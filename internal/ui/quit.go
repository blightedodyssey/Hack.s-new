package ui

import (
	"cmp"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// quitCopy is a copy that quitting might remove. It is copied off the tile so
// git can look at it without the window.
type quitCopy struct {
	name    string
	tree    worktree.Tree
	old     bool // from p.old: only still there if Left() says so, as in Close
	keeping bool // a keep is in flight, so Close will finish it before tidying up
}

// quitMsg says what closing the window now would cut off or take away.
type quitMsg struct {
	d    *dialog
	open []string // what is unfinished in the tiles
	undo []string // names of tiles whose kept work can no longer be undone after quit
}

// quitSmallMsg carries the async copy check back to a small window.
type quitSmallMsg struct {
	gen  int
	open []string
	undo bool
}

// mayUndo reports whether this tile's copy may have a keep that Ctrl+] x can
// still take back (including a keep that is currently running).
func (p *pane) mayUndo() bool {
	if p.keeping {
		return true
	}
	at := cmp.Or(p.tree, p.old)
	return at != nil && at.First != "" && at.Base != at.First
}

// quitCandidates collects unfinished work and copies that may lose undo on quit
// without running git on the UI loop.
func (a *App) quitCandidates() (open []string, maybe []quitCopy, needsGit bool) {
	for _, p := range a.panes {
		if s := p.unfinished(); s != "" {
			open = append(open, s)
		}
	}
	for _, p := range a.everyone() {
		if p.keeping {
			maybe = append(maybe, quitCopy{name: p.Name, keeping: true})
			continue
		}
		if at := cmp.Or(p.tree, p.old); at != nil && at.First != "" && at.Base != at.First {
			maybe = append(maybe, quitCopy{name: p.Name, tree: *at, old: p.tree == nil})
			needsGit = true
		}
	}
	return open, maybe, needsGit
}

// checkQuitCopies inspects candidate copies off the UI loop. Keeping tiles
// always warn without racing the running keep in git.
func checkQuitCopies(maybe []quitCopy) (undo []string) {
	for _, c := range maybe {
		if c.keeping {
			undo = append(undo, c.name)
			continue
		}
		if c.old && !c.tree.Left() {
			continue // as in Close
		}
		if c.tree.CanUndo() && !c.tree.Loss().Any() {
			undo = append(undo, c.name)
		}
	}
	return undo
}

// askQuit quits, after a question when that would cut something off or lose
// the way back of a keep.
func (a *App) askQuit() tea.Cmd {
	open, maybe, needsGit := a.quitCandidates()
	if !needsGit {
		var undo []string
		for _, c := range maybe {
			undo = append(undo, c.name)
		}
		if len(open) == 0 && len(undo) == 0 {
			return tea.Quit
		}
		d := a.quitDialog(open, undo)
		if len(undo) > 0 {
			d.from = a.clock().Add(answer.Pause)
		}
		a.open(&d)
		return nil
	}
	d := &dialog{title: "Quit now?", body: a.para("Looking at the copies…"), late: true}
	a.open(d)
	return a.errands.do(func() tea.Msg {
		return quitMsg{d: d, open: open, undo: checkQuitCopies(maybe)}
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

// quitSmall is all that Ctrl+C does in a window that is too small. There is no
// room for the question of askQuit, so what would be cut off is said before the
// second press.
func (a *App) quitSmall() tea.Cmd {
	if !a.ctrlC.IsZero() && a.clock().Sub(a.ctrlC) < 2*time.Second {
		return tea.Quit
	}
	open, maybe, needsGit := a.quitCandidates()
	if !needsGit {
		a.showQuitSmall(open, len(maybe) > 0)
		return nil
	}
	if a.smallQuitBusy {
		a.flash("Looking at the copies…")
		return nil
	}
	a.smallQuit++
	a.smallQuitBusy = true
	gen := a.smallQuit
	a.flash("Looking at the copies…")
	return a.errands.do(func() tea.Msg {
		return quitSmallMsg{gen: gen, open: open, undo: len(checkQuitCopies(maybe)) > 0}
	})
}

func (a *App) onQuitSmall(m quitSmallMsg) tea.Cmd {
	if m.gen != a.smallQuit {
		return nil
	}
	a.smallQuitBusy = false
	if !a.lay.small {
		return nil
	}
	a.showQuitSmall(m.open, m.undo)
	return nil
}

func (a *App) showQuitSmall(open []string, undo bool) {
	a.ctrlC = a.clock()
	say := append([]string{"Press Ctrl+C again to quit."}, open...)
	if undo {
		say = append(say, "What you kept stays in your folder, and "+a.leaderName()+" "+a.keyFor("undo")+" can't take it back out after you quit.")
	}
	a.flash(strings.Join(say, " "))
}
