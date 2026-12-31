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

// quitCopy is a copy that quitting might remove or that may still hold files
// not in the person's folder yet. It is copied off the tile so git can look at
// it without the window.
type quitCopy struct {
	name      string
	tree      worktree.Tree
	old       bool // from p.old: only still there if Left() says so, as in Close
	keeping   bool // a keep is in flight, so Close will finish it before tidying up
	checkUndo bool // whether undo may be lost if this copy is removed
	checkWait bool // whether to check git for files not in the folder yet
	files     int  // last known count, used when tree == nil or Waiting fails
}

// quitMsg says what closing the window now would cut off or take away.
type quitMsg struct {
	d     *dialog
	open  []string // what is unfinished in the tiles
	undo  []string // names of tiles whose kept work can no longer be undone after quit
	files []string // lines naming tiles with files not in the folder yet
}

// quitSmallMsg carries the async copy check back to a small window.
type quitSmallMsg struct {
	gen   int
	open  []string
	undo  bool
	files []string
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

// quitCandidates collects unfinished work and copies that may lose undo or
// still hold unapplied files on quit, without running git on the UI loop.
func (a *App) quitCandidates() (open []string, maybe []quitCopy, needsGit bool) {
	for _, p := range a.panes {
		if s := p.unfinished(); s != "" {
			open = append(open, s)
		}
	}
	if n := a.checks.running(); n > 0 {
		open = append(open, "Border-line runs "+plural(n, "check")+".")
	}
	for _, p := range a.everyone() {
		if p.closing {
			continue // already being closed for good
		}
		if p.keeping {
			maybe = append(maybe, quitCopy{name: p.Name, keeping: true})
			continue
		}
		at := cmp.Or(p.tree, p.old)
		checkUndo := at != nil && at.First != "" && at.Base != at.First
		checkWait := p.tree != nil && p.state != waiting
		if checkUndo || checkWait {
			tree := *at
			if checkWait {
				tree = *p.tree
			}
			maybe = append(maybe, quitCopy{
				name:      p.Name,
				tree:      tree,
				old:       p.tree == nil,
				checkUndo: checkUndo,
				checkWait: checkWait,
				files:     p.files,
			})
			needsGit = true
		} else if p.files > 0 {
			maybe = append(maybe, quitCopy{name: p.Name, files: p.files})
		}
	}
	return open, maybe, needsGit
}

// checkQuitCopies inspects candidate copies off the UI loop. Keeping tiles
// always warn without racing the running keep in git.
func checkQuitCopies(maybe []quitCopy) (undo, files []string) {
	for _, c := range maybe {
		if c.keeping {
			undo = append(undo, c.name)
			continue
		}
		if c.checkWait {
			n := c.files
			if list, err := c.tree.Waiting(); err == nil {
				n = len(list)
			}
			if n > 0 {
				files = append(files, c.name+" has "+plural(n, "file")+" not in your folder yet.")
			}
		} else if c.files > 0 {
			files = append(files, c.name+" has "+plural(c.files, "file")+" not in your folder yet.")
		}
		if c.checkUndo {
			if c.old && !c.tree.Left() {
				continue // as in Close
			}
			if c.tree.CanUndo() && !c.tree.Loss().Any() {
				undo = append(undo, c.name)
			}
		}
	}
	return undo, files
}

// undoRuns reports whether an undo is on its way, and says so. Quitting waits
// for it: only its end tells whether the keep can still be taken back.
func (a *App) undoRuns() bool {
	on := slices.ContainsFunc(a.everyone(), func(p *pane) bool { return p.undoing })
	if on {
		a.flash(onTheWay)
	}
	return on
}

// askQuit quits, after a question when that would cut something off, when
// files are not in the person's folder yet, or when it would lose the way back
// of a keep.
func (a *App) askQuit() tea.Cmd {
	if a.undoRuns() {
		return nil
	}
	open, maybe, needsGit := a.quitCandidates()
	if !needsGit {
		undo, files := checkQuitCopies(maybe)
		if len(open) == 0 && len(undo) == 0 && len(files) == 0 {
			return tea.Quit
		}
		d := a.quitDialog(open, undo, files)
		if len(undo) > 0 {
			d.from = a.clock().Add(answer.Pause)
		}
		a.open(&d)
		return nil
	}
	d := &dialog{title: "Quit now?", body: a.para("Looking at the copies…"), late: true}
	a.open(d)
	return a.errands.do(func() tea.Msg {
		undo, files := checkQuitCopies(maybe)
		return quitMsg{d: d, open: open, undo: undo, files: files}
	})
}

// onQuit turns what git found into the question, or quits when nothing is lost.
func (a *App) onQuit(m quitMsg) tea.Cmd {
	if a.dialog != m.d {
		return nil // the person closed the question meanwhile
	}
	if len(m.open) == 0 && len(m.undo) == 0 && len(m.files) == 0 {
		a.dialog = nil
		return tea.Quit
	}
	a.found(m.d, a.quitDialog(m.open, m.undo, m.files))
	return nil
}

// quitDialog builds the body and choices of the quit question.
func (a *App) quitDialog(open, undo, files []string) dialog {
	body := slices.Concat(open, files)
	if len(undo) > 0 {
		body = append(body, "What you kept from "+and(undo)+" stays in your folder, and "+a.leaderName()+" "+a.keyFor("undo")+" can't take it back out after you quit.")
	}
	quit := choice{label: "Quit", about: "Conversations and changes so far stay where they are", value: "quit"}
	if len(open) > 0 {
		quit.label = "Stop and quit"
	}
	quit.read = len(undo) > 0 // the warning can be further down than the box shows
	items := []choice{{label: "Stay"}, quit}
	if a.opt.Host != nil {
		leave := choice{label: "Leave it running", about: "Closes this window. All goes on, and you can come back", value: "leave"}
		items = []choice{{label: "Stay"}, leave, quit}
	}
	return dialog{
		title: "Quit now?",
		body:  a.para(body...),
		items: items,
		pick: func(c choice) tea.Cmd {
			switch c.value {
			case "quit":
				return tea.Quit
			case "leave":
				return a.opt.Host.Leave()
			}
			return nil
		},
	}
}

// quitSmall is all that Ctrl+C does in a window that is too small. There is no
// room for the question of askQuit, so what would be cut off is said before the
// second press.
func (a *App) quitSmall() tea.Cmd {
	if a.undoRuns() {
		return nil
	}
	if !a.ctrlC.IsZero() && a.clock().Sub(a.ctrlC) < 2*time.Second {
		if a.canLeave() {
			a.ctrlC = time.Time{}
			return a.opt.Host.Leave()
		}
		return tea.Quit
	}
	open, maybe, needsGit := a.quitCandidates()
	if !needsGit {
		undo, files := checkQuitCopies(maybe)
		a.showQuitSmall(open, len(undo) > 0, files)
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
		undo, files := checkQuitCopies(maybe)
		return quitSmallMsg{gen: gen, open: open, undo: len(undo) > 0, files: files}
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
	a.showQuitSmall(m.open, m.undo, m.files)
	return nil
}

func (a *App) showQuitSmall(open []string, undo bool, files []string) {
	a.ctrlC = a.clock()
	first := "Press Ctrl+C again to quit."
	if a.canLeave() {
		first = "Press Ctrl+C again to close this window. All goes on."
	}
	say := append([]string{first}, open...)
	say = append(say, files...)
	if undo {
		say = append(say, "What you kept stays in your folder, and "+a.leaderName()+" "+a.keyFor("undo")+" can't take it back out after you quit.")
	}
	a.flash(strings.Join(say, " "))
}
