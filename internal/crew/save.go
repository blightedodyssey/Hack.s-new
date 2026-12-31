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
	s := Saved{Turns: c.turns, Mails: c.mails, Made: c.made, Asked: c.asked, Alone: c.alone, Asks: c.Questions()}
	for _, p := range c.seats {
		s.Seats = append(s.Seats, p.saved())
	}
	for _, t := range c.tasks {
		x := t.copy()
		x.Party = t.saved()
		s.Tasks = append(s.Tasks, x)
	}
	for _, m := range c.mail {
		s.Mail = append(s.Mail, *m)
	}
	return s
}

// saved leaves out what only counts in one window.
func (p Party) saved() Party {
	return Party{Who: p.Who, Talk: p.Talk, Turn: p.Turn, Stopped: p.Stopped, Cut: p.Cut, New: p.New}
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
			if m.Human() && m.Way != Taken {
				back = append(back, m)
			}
		}
		return New(l), back, err
	}
	back = c.takeBack((*Mail).fresh)
	for _, p := range c.everyone() {
		t := c.task(p.Who)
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
		p = p.saved()
		c.seats = append(c.seats, &p)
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
		case !slices.Contains([]string{"", "low", "medium", "high"}, t.Effort):
			return bad("how much %s thinks", t.Who)
		case t.Asked && (t.Turn != 0 || t.Has || t.Last.How != "" || len(t.Waits)+len(t.Later) > 0):
			return bad("%s has begun without a yes", t.Who)
		case t.Apart && (t.Mode == "" || t.Asked || len(t.Waits)+len(t.Later) > 0):
			return bad("%s is no task of a mode", t.Who)
		}
		last = t.N
		for _, w := range slices.Concat(t.Waits, t.Later) {
			// Otherwise two could wait for each other.
			if w != t.By && !slices.ContainsFunc(c.seats, func(p *Party) bool { return p.Who == w }) {
				return bad("who waits for %s", t.Who)
			}
		}
		t.Party, t.depth = t.saved(), 1
		if from := c.task(t.By); from != nil {
			t.depth = from.depth + 1
		}
		c.tasks = append(c.tasks, &t)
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
		case !slices.Contains([]Way{Waiting, Sent, Taken, Unclear}, m.Way) || m.Way == Unclear && !m.Human():
			return bad("how far message %d is", m.N)
		case !slices.Contains([]Kind{Message, Assignment, Report, GoOn, Note, Result}, m.Kind),
			m.Human() && m.Kind != Message, m.App != (m.Kind == GoOn || m.Kind == Note || m.Kind == Result), m.Held && !m.Human(),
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
		c.asks = append(c.asks, &q)
	}
	for _, t := range c.tasks {
		if t.Asked && !open[t.N] {
			return bad("nobody asks about %s", t.Who)
		}
	}
	return nil
}
