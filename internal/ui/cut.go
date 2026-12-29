package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// cutting is where Border-line is with ending a turn of the orchestrator early, so that
// what waits for it goes in at once.
type cutting struct {
	turn bool // the turn has to end for that, and not because the person stopped it
	stop bool // the stop is on its way to the tool
	at   time.Time
}

// stopWait is how long a tool gets to end a turn before Border-line asks it again.
const stopWait = 5 * time.Second

type cutMsg struct {
	p   *pane
	gen int
	err error
}

// cutIn ends the turn of the orchestrator for what waits in its line. It only
// reads and plans, so nothing is lost, and it still knows what it has read. Any
// other agent finishes what it is at.
func (a *App) cutIn(p *pane) tea.Cmd {
	if p.role != planner || p.state != working || p.sess == nil || !p.stopAt.IsZero() ||
		p.cut.stop || p.cut.turn && a.clock().Sub(p.cut.at) < stopWait {
		return nil
	}
	p.cut = cutting{turn: true, stop: true, at: a.clock()}
	s, gen, now := p.sess, p.gen, p.giving
	return func() tea.Msg {
		if now != nil {
			<-now.ended // a stop that comes first would end nothing
		}
		return cutMsg{p, gen, s.Interrupt()}
	}
}

// wasCut goes on once the tool has the stop. What is sent earlier could
// overtake it, and then the stop would end that instead.
func (a *App) wasCut(m cutMsg) tea.Cmd {
	p := m.p
	if m.gen != p.gen || !p.cut.stop {
		return nil // the tool has ended or started again since
	}
	p.cut.stop = false
	if m.err != nil {
		p.cut.turn = false
		p.moveOn()
		p.fail("It could not be stopped: " + m.err.Error())
	}
	return a.next(p) // when the turn is over already
}

// resend puts what the turn that Border-line ended was about in front of the next
// message, and reports whether there was something. Claude Code forgets a prompt
// that is stopped before it has taken it in, and does not always say so.
func (p *pane) resend() bool {
	m, next := p.sent, &p.queue[0]
	p.untold = slices.Concat(p.went, p.untold)
	if m.from == nil {
		next.text = m.text + "\n\n" + next.text
	}
	next.asks = m.asks
	next.others = strings.TrimSpace(m.others + "\n\n" + next.others)
	again := m.from == nil || m.others != "" || len(p.went) > 0
	// From here on it only waits. Only how many entries in the log the agent did
	// not take in stays, for the case that another one leads before it goes out.
	p.sent, p.went, p.topic, p.toldSince = message{asks: m.asks}, nil, message{}, nil
	return again
}

// An orchestrator that reads the whole project before it hands out any of the
// work does the threads' job, and the person waits. So Border-line lets it look at
// a few things for a while, and then cuts in.
const (
	maxLooks   = 8
	maxLooking = time.Minute
)

// looks counts what the orchestrator looks at after a message of the person.
type looks struct {
	on    bool // Border-line counts in this turn
	again bool // it was told already, or its answer was sent back
	n     int
	since time.Time // the first one
}

// looksAt counts one more thing. At the limit the orchestrator hears that it is
// time to hand out work or to answer. The next time the person decides, unless
// something waits for it: that goes in then, and may be what it needs.
func (a *App) looksAt(p *pane) tea.Cmd {
	if p.cut.turn {
		return a.cutIn(p) // it goes on, so it may not have heard the stop
	}
	l := &p.looks
	if !l.on || p.did || p.asleep() || !p.stopAt.IsZero() || len(p.asks) > 0 || a.waitsFor(p) {
		return nil
	}
	if l.n == 0 { // the time to think before it does not count
		l.since = a.clock()
	}
	if l.n++; l.n <= maxLooks && a.clock().Sub(l.since) < maxLooking {
		return nil
	}
	l.on = false
	if slices.ContainsFunc(p.queue, func(m message) bool { return m.from == nil }) {
		return a.cutIn(p) // it could not be stopped for that before
	}
	if !l.again || len(p.queue) > 0 {
		p.queue = append(p.queue, message{
			from: p, back: true, looked: true,
			shown: "Border-line cut in:\nIt has only looked at files so far, and has given no work to a thread.",
			note: a.reminder() + "\n\nBorder-line ended your turn, because you have only looked at files so far. The person waits, and each look uses up your conversation. " +
				"If they want something done, call start_threads now with what you know. The threads can read the project themselves, so tell them what to find out. " +
				"If they asked you something, answer now from what you have seen, and say what you did not look at. If they only want a plan or told you to wait, say so in one line and start nothing. If you don't know what they want, ask them in one line.",
			text: "This is from Border-line, not from the person. Hand out the work now, or answer.",
		})
		return a.cutIn(p)
	}
	a.asked(p, &ask{id: lastTurnID, about: "let the orchestrator go on looking", approval: &provider.Approval{
		Question: "Let the orchestrator go on looking?",
		Subject:  "It still only looks at files, and has given no work to a thread.",
		Reason:   fmt.Sprintf("After a no it stops here. %s shows the model it runs on. Another one may do better.", a.press("model")),
	}, done: func(d provider.Decision) tea.Cmd {
		if d == provider.Deny {
			return nil
		}
		a.between = 0
		return a.pass(p, message{
			from: p, back: true, looked: true, free: true,
			shown: "Go on looking.",
			note:  a.reminder(),
			text:  "This is from Border-line: the person lets you go on looking. Do that, and then hand out the work or answer.",
		})
	}})
	return a.cutIn(p)
}
