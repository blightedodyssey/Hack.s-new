package ui

import (
	"strconv"

	"github.com/blightedodyssey/hack.s/internal/crew"
)

// The window has one crew (see internal/crew) for all its tiles. It keeps what
// waits to go out to each of them, and whose turn runs. The window keeps what
// only it knows about a message.

// limits are those of a window's crew. Without a lead there are no tasks, so
// that only the seats count.
var limits = crew.Limits{Working: 1, Tasks: 20, Depth: 1, Alone: 20}

// seat gives a tile its place in the crew.
func (a *App) seat(p *pane) {
	a.seats++
	p.who, p.crew, p.mail = crew.Who("tile"+strconv.Itoa(a.seats)), a.crew, map[int]message{}
	a.crew.Seat(p.who)
}

// waits returns what the person wrote that has not gone out yet, the first one
// first.
func (p *pane) waits() (list []message) {
	for _, m := range p.crew.Mail(p.who) {
		if m.Way == crew.Waiting && m.Human() {
			x := p.mail[m.N]
			x.n = m.N
			list = append(list, x)
		}
	}
	return list
}

// queue lets messages wait for their turn.
func (p *pane) queue(list ...message) {
	for _, m := range list {
		p.mail[p.crew.Write(p.who, m.text)] = m
	}
}

// unwait takes all that waits out of the crew.
func (p *pane) unwait() []message {
	list := p.waits()
	p.crew.TakeBack(p.who)
	clear(p.mail)
	return list
}

// putFirst lets a message wait in front of those that do already.
func (p *pane) putFirst(m message) {
	rest := p.unwait()
	p.queue(m)
	p.queue(rest...)
}

// stands tells the crew how a tile stands: whether a turn runs in it, and
// whether its tool can take a message. A turn can end in many ways, so this is
// read off the tile when it matters, and not told from each of them. out is how
// the turn ended, if one has.
func (p *pane) stands(out crew.Outcome) {
	switch {
	case p.turn != 0 && p.state != working:
		p.crew.Ended(p.turn, out, false)
		p.turn = 0
	case p.turn == 0 && p.state == working:
		p.turn = p.crew.Woke(p.who)
	}
	p.crew.Up(p.who, p.state == ready && p.sess != nil)
}

// takes opens a turn for the message with number n, if the crew says that it is
// to go out now.
func (p *pane) takes(n int) bool {
	p.stands(crew.Outcome{How: crew.Done})
	for _, act := range p.crew.Due() {
		if !act.Give || act.To != p.who || act.Mail.N != n {
			continue
		}
		turn, err := p.crew.Begin(act.To, n, act.With...)
		if err != nil {
			return false
		}
		p.turn = turn
		delete(p.mail, n)
		return true
	}
	return false
}
