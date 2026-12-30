package ui

import (
	"os/exec"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
)

// A window can run in the background service instead of in a terminal. Then a
// program in a terminal only shows it, and can come and go. All in the window
// goes on meanwhile. Questions wait, and nothing is answered for the person.

// Host is what such a window has instead of a terminal of its own.
type Host interface {
	Copy(text string) tea.Cmd
	Ring() tea.Cmd
	Run(cmd *exec.Cmd, done tea.ExecCallback) tea.Cmd
	// Leave closes what shows the window.
	Leave() tea.Cmd
}

func (a *App) copyText(s string) tea.Cmd {
	if h := a.opt.Host; h != nil {
		return h.Copy(s)
	}
	return tea.SetClipboard(s)
}

func (a *App) ring() tea.Cmd {
	if h := a.opt.Host; h != nil {
		return h.Ring()
	}
	return tea.Raw("\a")
}

// handOver gives the terminal to a command of another program.
func (a *App) handOver(cmd *exec.Cmd, done tea.ExecCallback) tea.Cmd {
	if h := a.opt.Host; h != nil {
		return h.Run(cmd, done)
	}
	return tea.ExecProcess(cmd, done)
}

// canLeave reports whether leaving is better than quitting, because something
// would be cut off.
func (a *App) canLeave() bool {
	return a.opt.Host != nil && slices.ContainsFunc(a.panes, func(p *pane) bool { return p.unfinished() != "" })
}

// watchedMsg is the number of the program that shows the window now, or 0.
type watchedMsg int

// Watched says that the program with this number shows the window from now on,
// or with 0 that nobody does.
func (a *App) Watched(pid int) tea.Cmd {
	_, cmd := a.Update(watchedMsg(pid))
	return cmd
}

func (a *App) watched(pid int) {
	a.viewer = pid
	a.leader, a.sel, a.ctrlC = false, selection{}, time.Time{}
	if pid == 0 {
		a.setFocus(false, a.focus)
		return
	}
	// Whoever looks now has seen nothing of what is open yet, also when they
	// did before they left. So a yes counts only after they have seen all of
	// it again, and a key that comes at once counts for nothing.
	now := a.clock()
	a.stood, a.back = now, now
	for _, p := range a.everyone() {
		for _, k := range p.asks {
			k.gate, k.scroll = answer.Gate{}, 0
		}
	}
	if d := a.dialog; d != nil {
		d.gate, d.scroll, d.sel, d.typed, d.sentence = answer.Gate{}, 0, 0, 0, false
		if !d.from.IsZero() {
			d.from = now.Add(answer.Pause)
		}
	}
	a.here()
}

// Status is what the window is at: the folder of its project, the id of its
// session, how many agents are at work, and how many wait for the person.
func (a *App) Status() (dir, session string, atWork, needYou int) {
	for _, p := range a.panes {
		switch {
		case p.needsYou():
			needYou++
		case p.unfinished() != "":
			atWork++
		}
	}
	if a.sess != nil {
		session = a.sess.ID
	} else if a.dialog != nil {
		needYou++ // such as whether to trust the folder
	}
	return a.dir, session, atWork, needYou
}
