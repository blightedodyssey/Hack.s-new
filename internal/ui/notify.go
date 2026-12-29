package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// While the person is in another window, a notification says that an agent is
// done or needs them. It names the agent, the reason and the project. What the
// agent wrote or wants to do is never in it: others may see the screen.

// toldMsg says what came of a notification.
type toldMsg struct {
	p   *pane
	id  string
	err error
}

// tell asks for a notification about an agent. needs is false for one that
// only says that it is done. Each agent has one at a time: a new one takes the
// place of the last.
func (a *App) tell(p *pane, needs bool, what, why string) {
	if a.focused || a.cfg.Notify == "off" || a.cfg.Notify == "needs-you" && !needs {
		return
	}
	p.newsAsks = false
	p.news = &omarchy.Notice{Title: p.Name + " " + what, Text: why + " · " + textsafe.Line(baseName(a.dir)), Window: a.ownTitle()}
}

// sendNews shows what there is to tell. It runs once for everything that came
// at the same time, so of a turn that fails because the tool ended, only the
// end of the tool is told. Two on their way at once could change places, so
// the next one waits.
func (a *App) sendNews() tea.Cmd {
	var cmds []tea.Cmd
	for _, p := range a.panes {
		if p.newsAsks && len(p.asks) == 0 {
			p.news = nil // the tool took the question back
		}
		if p.news == nil || p.telling {
			continue
		}
		n := *p.news
		n.Instead = p.told
		p.news, p.telling = nil, true
		cmds = append(cmds, func() tea.Msg {
			id, err := n.Send()
			return toldMsg{p, id, err}
		})
	}
	return tea.Batch(cmds...)
}

func (a *App) onTold(m toldMsg) tea.Cmd {
	p := m.p
	p.telling = false
	if m.err == nil {
		p.told = m.id
	}
	if m.err != nil && !a.focused {
		return tea.Raw("\a") // the bell is all there is
	}
	return nil
}

// here notes that the person is at this window. What was still to be told is
// on the screen.
func (a *App) here() {
	a.setFocus(true, a.focus)
	for _, p := range a.panes {
		p.news, p.rang = nil, false
	}
}

// tellEnd tells that an agent's turn is over, and why, if it was an error. It
// doesn't while other agents go on from there without the person.
func (a *App) tellEnd(p *pane, failed bool) {
	if a.goesOn(p) {
		return
	}
	if !failed {
		a.tell(p, false, "is done", "Its turn is over")
		return
	}
	why, _ := a.whyFailed(p)
	a.tell(p, true, "has stopped", why)
}

// whyFailed says why a turn ended with an error. If a limit is used up, last is
// when it starts again. Of two such limits the one that lasts longer counts.
func (a *App) whyFailed(p *pane) (why string, last time.Time) {
	why, now := "There was an error", a.clock()
	for _, w := range p.limits {
		switch {
		case w.Used < 1, w.Resets.IsZero() && p.oldLimits(now):
		case w.Resets.IsZero(): // nobody knows how long it lasts
			return "The " + w.Name + " limit is used up", time.Time{}
		case w.Resets.After(now) && w.Resets.After(last):
			why, last = "The "+w.Name+" limit is used up until "+clockTime(w.Resets, now), w.Resets
		}
	}
	return why, last
}

// tellGone tells that an agent's tool does not run.
func (a *App) tellGone(p *pane, why string) {
	if !p.heard() {
		a.tell(p, true, "has stopped", why)
	}
}

// tellLate says that an agent is done, if only a question held that back.
func (a *App) tellLate(p *pane) {
	if p.late {
		p.late = false
		a.tellEnd(p, false)
	}
}

// whyBlocked is the reason for what a tool's own screen says it waits for.
func whyBlocked(kind string) string {
	switch kind {
	case "permission":
		return "It asks for permission"
	case "question":
		return "It has a question"
	case "auth":
		return "It needs you to sign in"
	}
	return "It waits for you"
}

// reported takes in what a tool's own screen says about itself.
func (a *App) reported(p *pane, s term.Status) tea.Cmd {
	was := p.report
	p.report = s
	if s.State == was.State && s.Kind == was.Kind {
		return nil
	}
	p.over = ending{}
	switch s.State {
	case term.Blocked:
		a.tell(p, true, "needs you", whyBlocked(s.Kind))
	case term.Failed, term.Done:
		p.over = a.howEnded(p, s.State == term.Failed)
		a.tellEnd(p, s.State == term.Failed)
		return a.count(p)
	}
	return nil
}
