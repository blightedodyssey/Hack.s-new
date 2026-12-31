package ui

import (
	"cmp"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// clerk is what modes share that do something themselves, and don't leave all of it to
// agents: a question to the person that stays until it is answered, and work with git
// that runs outside of the window's goroutine. One thing is on it at a time.
type clerk struct {
	a     *App
	open  *ask      // what the person is asked now
	busy  bool      // something is being looked at, so nothing else begins
	later []tea.Cmd // what quiet has put up, for the next chance to return it
	gen   int       // goes up when the mode is paused or over: what was begun before is void
}

const eyes = "eyes" // the id of the question that asks the person to look

// checking reports whether something is being looked at, or the person is asked.
func (m *clerk) checking() bool {
	return m.busy || m.open != nil || len(m.a.checks.list) > 0
}

// clear takes back all that waits for an answer or runs, and reports whether there was
// anything. With the mode, its step asks anew for what is still due.
func (m *clerk) clear() (any bool) {
	m.gen++
	if lead := m.a.tileOf(crew.Lead); lead != nil && m.open != nil {
		lead.answered(m.open)
	}
	any = m.open != nil || len(m.a.checks.list) > 0
	m.open = nil
	m.a.checks.drop(m.a)
	return any
}

// quiet does something with git outside of the window's goroutine. then runs back
// on it. The copy of a tile in moves changes meanwhile, so nobody works there.
func (m *clerk) quiet(work func() error, then func(error) tea.Cmd, moves ...*pane) {
	m.busy = true
	gen := m.gen
	for _, p := range moves {
		p.moving = true
	}
	m.later = append(m.later, m.a.errands.do(func() tea.Msg {
		err := work()
		return ranMsg(func() tea.Cmd {
			m.busy = false
			for _, p := range moves {
				p.moving = false
			}
			if gen != m.gen {
				return nil // the mode was paused or is over
			}
			return then(err)
		})
	}))
}

// flush starts what quiet has put up.
func (m *clerk) flush() tea.Cmd {
	cmds := m.later
	m.later = nil
	return tea.Batch(cmds...)
}

// eyes asks the person to look at something that no command can test.
func (m *clerk) eyes(tree worktree.Tree, title, what string, then func(wrong bool) tea.Cmd) {
	m.ask(&ask{id: eyes, approval: &provider.Approval{
		Question: title,
		Subject:  "No command can test this, so you are the test. Look at this:\n" + indent(what) + "\n\nIt has to be the version in this folder:\n    " + tree.Path,
		Reason:   "Yes means that it is wrong. No means that it looks right.",
	}}, func(d provider.Decision, _ map[string][]string) tea.Cmd { return then(d != provider.Deny) })
}

// ask puts a question of the mode before the person, in the tile of the lead. It
// comes back when that tile starts again.
func (m *clerk) ask(k *ask, then func(provider.Decision, map[string][]string) tea.Cmd) {
	k.ours = func(d provider.Decision, answers map[string][]string) tea.Cmd {
		m.open = nil
		if lead := m.a.tileOf(crew.Lead); lead != nil && k.approval != nil {
			said := map[provider.Decision]string{provider.Deny: "You said no: "}[d]
			lead.say(cmp.Or(said, "You said yes: ") + textsafe.RevealLine(k.approval.Question))
		}
		m.a.crew.Agreed(crew.Lead)
		cmd := then(d, answers)
		m.a.save()
		return cmd
	}
	m.open = k
	m.put()
}

// put shows the open question, if it is not there.
func (m *clerk) put() {
	lead := m.a.tileOf(crew.Lead)
	if k := m.open; k != nil && lead != nil {
		if !slices.Contains(lead.asks, k) {
			m.a.asked(lead, k)
		}
		k.stopped = false // it is Border-line's question, and a stop of the tool is none of it
	}
}
