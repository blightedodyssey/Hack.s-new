package crew

import (
	"fmt"
	"slices"
)

// Saved is a crew as a file has it.
type Saved struct {
	Seats []Party `json:"seats"`
	Tasks []Task  `json:"tasks,omitempty"`
	Mail  []Mail  `json:"mail,omitempty"`
	Asks  []Ask   `json:"asks,omitempty"`
	Turns int     `json:"turns"`
	Mails int     `json:"mails"`
	Made  int     `json:"made"`
	Asked int     `json:"asked"`
	Alone int     `json:"alone"`
}

// Save returns all that has to be kept. It shares nothing with the crew, so it can
// be written while that goes on.
func (c *Crew) Save() Saved {
	s := Saved{Turns: c.turns, Mails: c.mails, Made: c.made, Asked: c.asked, Alone: c.alone}
	for _, p := range c.seats {
		s.Seats = append(s.Seats, *p)
	}
	for _, t := range c.tasks {
		x := *t
		x.Waits, x.Later = slices.Clone(t.Waits), slices.Clone(t.Later)
		s.Tasks = append(s.Tasks, x)
	}
	for _, m := range c.mail {
		s.Mail = append(s.Mail, *m)
	}
	for _, q := range c.asks {
		s.Asks = append(s.Asks, *q.copy())
	}
	return s
}

// Load makes a crew out of what was saved. Nobody goes on by themselves in it: what
// was at work is cut off, and waits for the person. back is what they wrote and
// what did not go out, so it is theirs again.
//
// A file can have been changed by somebody. One that this package can't have
// written gives an error and a crew without tasks, and back is then all that no
// agent has for sure.
func Load(s Saved, l Limits) (c *Crew, back []Mail, err error) {
	c = New(l)
	if err := c.read(s); err != nil {
		for _, m := range s.Mail {
			if m.human() && m.Way != Taken {
				back = append(back, m)
			}
		}
		return New(l), back, err
	}
	for _, p := range c.everyone() {
		t := c.task(p.Who)
		back = append(back, c.takeBack(func(m *Mail) bool { return m.To == p.Who && m.fresh() })...)
		if p.Stopped == "" && (p.Turn != 0 || t != nil && !t.Asked && t.Stuck == "" && (len(t.Waits) > 0 || c.next(t.Who) != nil)) {
			p.Cut = true
		}
		if p.Turn != 0 {
			c.unsend(p.Turn, false)
			p.Turn = 0
		}
	}
	c.settle()
	return c, back, nil
}

// read takes everything over that fits together.
func (c *Crew) read(s Saved) error {
	bad := func(what string, v ...any) error {
		return fmt.Errorf("the saved tasks don't fit together: "+what, v...)
	}
	if min(s.Turns, s.Mails, s.Made, s.Asked, s.Alone) < 0 {
		return bad("a negative number")
	}
	c.turns, c.mails, c.made, c.asked, c.alone = s.Turns, s.Mails, s.Made, s.Asked, s.Alone
	turns, last := map[int]bool{}, 0
	party := func(p Party) error {
		switch {
		case p.Who == Person || c.party(p.Who) != nil:
			return bad("%q is there twice, or is nobody", p.Who)
		case p.Talk < 1 || p.Turn < 0 || p.Turn > s.Turns || turns[p.Turn]:
			return bad("the turn of %s", p.Who)
		case p.Stopped != "" && p.Stopped != ByAgent && p.Stopped != ByPerson:
			return bad("who stopped %s", p.Who)
		}
		if p.Turn != 0 {
			turns[p.Turn] = true
		}
		return nil
	}
	for _, p := range s.Seats {
		if err := party(p); err != nil {
			return err
		}
		c.seats = append(c.seats, &Party{Who: p.Who, Talk: p.Talk, Turn: p.Turn, Stopped: p.Stopped, Cut: p.Cut, New: p.New})
	}
	for _, t := range s.Tasks {
		if err := party(t.Party); err != nil {
			return err
		}
		// Those before it are read already. So nothing can go round in a circle.
		by := c.party(t.By)
		switch {
		case t.N < 1 || t.N > s.Made || t.Who != named(t.N):
			return bad("the number of %s", t.Who)
		case t.N <= last:
			return bad("the order of %s", t.Who)
		case by == nil || t.Files != Person && c.party(t.Files) == nil:
			return bad("where %s comes from", t.Who)
		case !slices.Contains([]How{"", Done, Failed, Cut}, t.Last.How):
			return bad("the end of %s", t.Who)
		case t.Asked && (t.Turn != 0 || t.Has || t.Last.How != "" || len(t.Waits)+len(t.Later) > 0):
			return bad("%s has begun without a yes", t.Who)
		}
		last = t.N
		for _, w := range slices.Concat(t.Waits, t.Later) {
			// Otherwise two could wait for each other.
			if w != t.By && !slices.ContainsFunc(c.seats, func(p *Party) bool { return p.Who == w }) {
				return bad("who waits for %s", t.Who)
			}
		}
		x := t
		x.Waits, x.Later, x.depth = slices.Clone(t.Waits), slices.Clone(t.Later), 1
		x.awake, x.always, x.up, x.asks, x.counts, x.agreed = false, false, false, false, false, false
		if from := c.task(t.By); from != nil {
			x.depth = from.depth + 1
		}
		c.tasks = append(c.tasks, &x)
	}
	last = 0
	tasked := map[Who]bool{}
	for _, m := range s.Mail {
		t := c.task(m.To)
		switch {
		case m.N <= last || m.N > s.Mails:
			return bad("the number of a message")
		case c.party(m.To) == nil || t != nil && t.Asked || m.From != Person && (m.App || c.party(m.From) == nil):
			return bad("message %d is for or from nobody", m.N)
		case !slices.Contains([]Way{Waiting, Sent, Taken, Unclear}, m.Way) || m.Way == Unclear && !m.human():
			return bad("how far message %d is", m.N)
		case !slices.Contains([]Kind{Message, Assignment, Report, GoOn, Note}, m.Kind),
			m.human() && m.Kind != Message, m.App != (m.Kind == GoOn || m.Kind == Note), m.Held && !m.human(),
			m.Kind == Assignment && (t == nil || tasked[m.To] || m.Text != t.Text):
			return bad("what message %d is", m.N)
		case m.Way == Sent && (m.Turn == 0 || c.party(m.To).Turn != m.Turn):
			return bad("the turn of message %d", m.N)
		}
		last = m.N
		tasked[m.To] = tasked[m.To] || m.Kind == Assignment
		c.mail = append(c.mail, &m)
	}
	last = 0
	open := map[int]bool{}
	for _, q := range s.Asks {
		from := c.party(q.From)
		if q.N <= last || q.N > s.Asked || from == nil || (q.To == "") == (len(q.Tasks) == 0) {
			return bad("a question")
		}
		last = q.N
		if t := c.task(q.To); q.To != "" && (t == nil || t.Asked) {
			return bad("who question %d is about", q.N)
		}
		for _, n := range q.Tasks {
			if t := c.number(n); t == nil || !t.Asked || t.By != q.From || open[n] {
				return bad("question %d about t%d", q.N, n)
			}
			open[n] = true
		}
		x := q.copy()
		x.live = false
		c.asks = append(c.asks, x)
	}
	for _, t := range c.tasks {
		if t.Asked && !open[t.N] {
			return bad("nobody asks about %s", t.Who)
		}
	}
	return nil
}
