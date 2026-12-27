package ui

import (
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

// tell shows a notification about an agent. needs is false for one that only
// says that it is done. Each agent has one at a time: a new one takes the
// place of the last.
func (a *App) tell(p *pane, needs bool, what, why string) tea.Cmd {
	if a.focused || a.cfg.Notify == "off" || a.cfg.Notify == "needs-you" && !needs {
		return nil
	}
	p.news = &omarchy.Notice{Title: p.Name + " " + what, Text: why + " · " + textsafe.Line(baseName(a.dir)), Window: a.ownTitle()}
	if p.telling {
		return nil // it is next
	}
	return a.sendNews(p)
}

func (a *App) sendNews(p *pane) tea.Cmd {
	n := *p.news
	n.Instead = p.told
	p.news, p.telling = nil, true
	return func() tea.Msg {
		id, err := n.Send()
		return toldMsg{p, id, err}
	}
}

func (a *App) onTold(m toldMsg) tea.Cmd {
	p := m.p
	p.telling = false
	if m.err == nil {
		p.told = m.id
	}
	if a.focused {
		p.news = nil
		return nil
	}
	var cmds []tea.Cmd
	if m.err != nil {
		cmds = append(cmds, tea.Raw("\a")) // the bell is all there is
	}
	if p.news != nil {
		cmds = append(cmds, a.sendNews(p))
	}
	return tea.Batch(cmds...)
}

// tellEnd tells that an agent's turn is over, and why, if it was an error.
func (a *App) tellEnd(p *pane, failed bool) tea.Cmd {
	if !failed {
		return a.tell(p, false, "is done", "Its turn is over")
	}
	now := a.clock()
	for _, w := range p.limits {
		if w.Used >= 1 && (w.Resets.IsZero() || w.Resets.After(now)) {
			why := "The " + w.Name + " limit is used up"
			if !w.Resets.IsZero() {
				why += " until " + clockTime(w.Resets, now)
			}
			return a.tell(p, true, "has stopped", why)
		}
	}
	return a.tell(p, true, "has stopped", "There was an error")
}

// reported takes in what a tool's own screen says about itself.
func (a *App) reported(p *pane, s term.Status) tea.Cmd {
	was := p.report
	p.report = s
	if s == was {
		return nil
	}
	switch s.State {
	case term.Blocked:
		why := map[string]string{"permission": "It asks for permission", "question": "It has a question", "auth": "It needs you to sign in"}[s.Kind]
		if why == "" {
			why = "It waits for you"
		}
		return a.tell(p, true, "needs you", why)
	case term.Failed:
		return tea.Batch(a.tellEnd(p, true), a.count(p))
	case term.Done:
		return tea.Batch(a.tellEnd(p, false), a.count(p))
	}
	return nil
}
