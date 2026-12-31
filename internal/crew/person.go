package crew

import "slices"

// This file has what the person can do. Nothing here is ever called for an agent.

// Heard notes that the person did something, such as answering what an agent asks
// in its turn. So agents may go on by themselves.
func (c *Crew) Heard() { c.alone = 0 }

// wake lets one work in this window.
func (c *Crew) wake(who Who) {
	p := c.party(who)
	p.agreed, p.awake = true, true
}

// Agreed notes that the person said yes, in a mode, to what one has a part in. So it
// hears what comes of that, also when it has nothing written by them in this window.
func (c *Crew) Agreed(who Who) {
	if p := c.party(who); p != nil && !c.proposed(who) {
		c.Heard()
		c.wake(who)
		c.resume(p)
	}
}

// Write is a message of the person. It goes before everything that agents write,
// and whoever gets it goes on, whatever it was stopped at. It returns the number of
// the message, or 0 when there is nobody to get it.
func (c *Crew) Write(to Who, text string) (mail int) {
	p := c.party(to)
	if p == nil || c.proposed(to) {
		return 0
	}
	c.Heard()
	c.wake(to)
	c.Unprompt(to)
	c.post(Mail{From: Person, To: to, Kind: Message, Text: text})
	return c.mails
}

// Prompt has Border-line itself write to one that works or has just worked, such as
// that it announced something and did not do it. It is no word of the person, and
// what they write takes its place.
func (c *Crew) Prompt(who Who, text string) {
	if p := c.party(who); p == nil || p.Stopped != "" || c.proposed(who) {
		return // a task without a yes has nothing to go on with, and Load refuses its mail
	}
	c.Unprompt(who)
	c.post(Mail{App: true, To: who, Kind: GoOn, Text: text})
}

// Unprompt takes back a line to go on that did not go out yet.
func (c *Crew) Unprompt(who Who) {
	c.drop(func(m *Mail) bool { return m.To == who && m.Way == Waiting && m.Kind == GoOn })
}

// TakeBack returns what the person has written to one and what did not go out yet.
func (c *Crew) TakeBack(who Who) (back []Mail) {
	back = c.takeBack(func(m *Mail) bool { return m.To == who && m.Way == Waiting })
	c.settle() // a task may be done without it
	return back
}

// Decide is the answer for a message of which nobody knows if it has arrived.
// Without again it is forgotten.
func (c *Crew) Decide(mail int, again bool) {
	i := slices.IndexFunc(c.mail, func(m *Mail) bool { return m.N == mail && m.Way == Unclear })
	if i < 0 {
		return
	}
	c.Heard()
	m := c.mail[i]
	if !again {
		c.mail = slices.Delete(c.mail, i, i+1)
		c.settle()
		return
	}
	m.Way, m.Held = Waiting, false
	c.wake(m.To)
}

func (c *Crew) question(n int) *Ask {
	i := slices.IndexFunc(c.asks, func(q *Ask) bool { return q.N == n })
	if i < 0 {
		return nil
	}
	return c.asks[i]
}

// Yes is the answer to a question. With always, the agent may give out tasks
// without one from now on, as long as this window is open. live says that it still
// waits for the answer in its turn. If not, it hears of it with its next message.
func (c *Crew) Yes(n int, always bool) (live bool) {
	q := c.question(n)
	if q == nil {
		return false
	}
	c.Heard()
	c.asks = slices.DeleteFunc(c.asks, func(x *Ask) bool { return x == q })
	p := c.party(q.From)
	if p.Stopped == "" {
		c.wake(q.From) // it is to hear what comes of it
		p.Cut = false
	}
	if q.To != "" {
		c.wake(q.To)
		c.tell(q.From, c.task(q.To), q.Text)
	} else {
		p.always = p.always || always && q.Talk == p.Talk
		c.start(q.Tasks)
	}
	if !q.live {
		c.note(q.From, "The person said yes: you may "+q.what()+".")
	}
	return q.live
}

// No is the other answer.
func (c *Crew) No(n int) (live bool) {
	q := c.question(n)
	if q == nil {
		return false
	}
	c.Heard()
	c.close(q)
	if !q.live {
		c.note(q.From, "The person said no: don't "+q.what()+". Ask them what they would like instead.")
	}
	c.settle()
	return q.live
}

// Calm is the answer when agents have kept each other busy for long. After a no
// they finish what they are at. What they write to each other then waits until the
// person writes to them, and none may start tasks without a question any more.
func (c *Crew) Calm(goOn bool) {
	c.Heard()
	if !goOn {
		c.hushed = true
		for _, p := range c.everyone() {
			p.awake, p.always = false, false
		}
	}
}

// Stop is for one that the person stops. Its own tasks go on, and their reports
// wait for it, unless below is set. What the person wrote and did not go out yet
// is theirs again.
func (c *Crew) Stop(who Who, below bool) (back []Mail) {
	p, t := c.party(who), c.task(who)
	if p == nil || c.proposed(who) {
		return nil
	}
	if back = c.TakeBack(who); t != nil {
		c.stop(t, Person, ByPerson)
	} else {
		c.rest(p)
	}
	if below {
		for _, x := range c.below(who) {
			back = append(back, c.TakeBack(x.Who)...)
			c.stop(x, Person, ByPerson)
		}
	}
	c.settle()
	return back
}

// rest stops an agent with a tile.
func (c *Crew) rest(p *Party) {
	c.withdraw(p.Who)
	p.Stopped, p.always = ByPerson, false // a stop also takes back the free hand
	c.Unprompt(p.Who)
}

// Give begins tasks that the person said yes to in the box of a mode. They come
// from the lead, as all tasks do, so that has to have a tile. Each needs a title,
// a text and an agent. The limit for how many tasks a window has is one for
// agents, and does not hold here.
func (c *Crew) Give(want []Wish) (tasks []int) {
	if c.party(Lead) == nil {
		return nil
	}
	c.Heard()
	tasks = c.make(Lead, 1, want)
	c.start(tasks)
	return tasks
}

// StopAll stops the lead and every task. The other agents with a tile go on with
// what the person gave them, but they wake nobody.
func (c *Crew) StopAll() (back []Mail) {
	for _, t := range slices.Clone(c.tasks) {
		if !t.Asked {
			back = append(back, c.TakeBack(t.Who)...)
			c.stop(t, Person, ByPerson)
		}
	}
	for _, p := range c.everyone() {
		if p.Who == Lead {
			back = append(back, c.TakeBack(Lead)...)
			c.rest(p)
		}
		c.withdraw(p.Who)
		p.awake, p.always = false, false
	}
	c.settle()
	return back
}

// Open lists everybody with work that only goes on when the person says so.
func (c *Crew) Open() (list []Who) {
	for _, p := range c.everyone() {
		if t := c.task(p.Who); p.Turn != 0 || p.Stopped != "" || t != nil && (t.Asked || t.Stuck != "") {
			continue
		}
		if c.cut(p) || c.rests(p) && c.next(p.Who) != nil {
			list = append(list, p.Who)
		}
	}
	return list
}

// GoOn lets one go on with what was stopped, cut short, or could not begin.
func (c *Crew) GoOn(who Who) {
	p := c.party(who)
	if p == nil || p.Turn != 0 || c.proposed(who) {
		return
	}
	t := c.task(who)
	// A cut-off turn the tool started by itself has no Taken mail, so remember
	// that it was interrupted before resume clears Cut and Stopped.
	wasCut := p.Cut && (t == nil || t.Last.How != Done) || t != nil && t.Stopped != "" && t.Last.How == Cut
	c.Heard()
	c.wake(who)
	c.resume(p)
	if c.next(who) == nil && (c.begun(who) || wasCut && !c.unclear(who)) {
		c.post(Mail{App: true, To: who, Kind: GoOn, Text: "Go on where you were stopped."})
	}
	c.settle()
}

// Swap has an agent with a tile begin a new conversation, which can be with another
// tool. It keeps no yes that was given before, and gets once more all that the old
// conversation was not through with, also when it rested because that had failed.
func (c *Crew) Swap(who Who) {
	if p := c.party(who); p != nil && c.task(who) == nil {
		p.New, p.awake = true, p.awake || c.begun(who)
		c.settle()
	}
}

// Fresh begins a new conversation for one that does not work, and leaves behind
// what the old one knows. Only what did not go out yet comes with it.
func (c *Crew) Fresh(who Who) {
	p := c.party(who)
	if p == nil || p.Turn != 0 || c.task(who) != nil {
		return
	}
	c.drop(func(m *Mail) bool { return m.To == who && m.Way == Taken })
	p.New, p.Cut = true, false
	c.settle()
}

// Lost says that the tool has no conversation any more. So it begins a new one like
// after a swap, a task also, but nobody goes on because of that.
func (c *Crew) Lost(who Who) {
	p := c.party(who)
	if p == nil || c.proposed(who) {
		return
	}
	// A task with nothing to do needs no new conversation yet. Otherwise it would
	// begin its whole task again by itself. The next message finds out anew.
	if c.task(who) != nil && p.Turn == 0 && c.next(who) == nil && !c.begun(who) && !c.unclear(who) {
		return
	}
	p.New = true
	c.settle()
}

// Hand gives a task to another agent, which begins it anew with the files as they
// are now.
func (c *Crew) Hand(n int, agent, model string) {
	t := c.number(n)
	if t == nil || t.Asked {
		return
	}
	c.Heard()
	c.wake(t.Who)
	c.resume(&t.Party)
	t.Agent, t.Model, t.New, t.In = agent, model, true, false
	if !t.Apart {
		t.wait(t.By)
	}
	c.settle()
}

// Retry gives a task that failed to another agent, which begins it as the first
// one did. That it failed is not told to those who wait, if they don't have it
// yet: they get a report when this try is through.
func (c *Crew) Retry(n int, agent, model string) bool {
	t := c.number(n)
	if t == nil || c.State(n) != Broken {
		return false
	}
	c.drop(func(m *Mail) bool { return m.From == t.Who && m.Kind == Report && m.Way == Waiting })
	t.wait(t.Later...)
	c.resume(&t.Party)
	t.Agent, t.Model, t.New, t.In, t.Has, t.Tried = agent, model, true, false, false, true
	if !t.Apart {
		t.wait(t.By)
	}
	c.settle()
	return true
}

// Assign names another agent for a task that has not begun.
func (c *Crew) Assign(n int, agent, model string) {
	if t := c.number(n); t != nil && t.Turn == 0 && !t.Has {
		t.Agent, t.Model = agent, model
	}
}

// renew begins the new conversation of one whose turn is over.
func (c *Crew) renew(p *Party) {
	t := c.task(p.Who)
	c.moveOn(p) // what the person stopped does not begin again by itself in the new one
	c.drop(func(m *Mail) bool { return m.To == p.Who && m.Kind == GoOn })
	for _, m := range c.mail {
		if m.To == p.Who && m.Way != Unclear { // the old one may have done what that says
			m.Held = m.Human() && (m.Held || m.Way != Waiting)
			m.Way, m.Turn = Waiting, 0
		}
	}
	p.New, p.Cut, p.up, p.always = false, false, false, false // no yes goes over to another one
	p.Talk++
	if t == nil {
		return
	}
	t.Last = Outcome{}
	if m := c.next(t.Who); m == nil || m.Kind != Assignment {
		c.post(Mail{From: t.By, To: t.Who, Kind: Assignment, Text: t.Text})
	}
}

// TakeBackOne returns one waiting message to the person who wrote it.
func (c *Crew) TakeBackOne(mail int) (Mail, bool) {
	back := c.takeBack(func(m *Mail) bool { return m.N == mail && m.Way == Waiting })
	if len(back) == 0 {
		return Mail{}, false
	}
	c.settle()
	return back[0], true
}
