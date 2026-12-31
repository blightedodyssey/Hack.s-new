package crew

import (
	"fmt"
	"slices"
	"strings"
)

// This file has what an agent can do. Each call belongs to a turn that still runs.
// Once that is over, the same call counts for nothing. What came of it has to be
// saved before the agent gets the answer. Otherwise it could believe in something
// that is gone when the window opens again.

// Wish is a task that an agent wants to give out.
type Wish struct {
	Title, Text  string
	Agent, Model string
	Note         string // for the person, about why this agent
	Kind         string // what sort of work it is, as whoever picks the agent says it
	// Effort is how much its agent is to think: low, medium or high, from its
	// size and weight. Ultracode is set when the lead asked for Claude Code's
	// ultracode, which only an agent that has it gets.
	Effort    string
	Ultracode bool
	Files     Who
	// Mode and Apart are as in Task.
	Mode  string
	Apart bool
	// After is the number in this list, from 1 on, of an earlier one that this
	// one builds on: it begins with what that one changed, once that is done.
	After int
}

// Refusal says to an agent why it can't do something.
type Refusal string

func (r Refusal) Error() string { return string(r) }

const (
	tooLate  = Refusal("This turn is over, so nothing was done.")
	notAwake = Refusal("The person stopped this. You can't start or wake other agents until the person writes to you. End your turn.")
	noSuch   = Refusal("You have no such thread.")
)

func refuse(format string, v ...any) error { return Refusal(fmt.Sprintf(format, v...)) }

// can finds the agent of a turn, if it may start or wake others now.
func (c *Crew) can(turn int) (*Party, error) {
	p := c.running(turn)
	switch {
	case p == nil:
		return nil, tooLate
	case !p.awake, p.Stopped != "", p.New:
		return nil, notAwake
	}
	return p, nil
}

// reach finds a task that one may see and write to: those that it gave out itself,
// and for the lead all.
func (c *Crew) reach(from, who Who) *Task {
	if t := c.task(who); t != nil && !t.Asked && !t.Apart && (from == Lead || t.By == from) {
		return t
	}
	return nil
}

// Propose is for an agent that wants to give out tasks. They begin after the
// person's yes. Without a question they do only if the person said so in this
// window, and only if ask is not set.
func (c *Crew) Propose(turn int, want []Wish, ask bool) (tasks []int, asked bool, err error) {
	p, err := c.can(turn)
	if err != nil {
		return nil, false, err
	}
	depth := 1
	if t := c.task(p.Who); t != nil {
		depth = t.depth + 1
	}
	switch {
	case depth > c.limits.Depth:
		return nil, false, Refusal("Your thread can't start others.")
	case len(want) == 0:
		return nil, false, Refusal("Name at least one thread.")
	}
	have := 0
	for _, t := range c.tasks {
		if t.Mode == "" { // those of a mode came from the person
			have++
		}
	}
	if have+len(want) > c.limits.Tasks {
		return nil, false, refuse("One window can have %d threads, and there are %d.", c.limits.Tasks, have)
	}
	for i, w := range want {
		if w.After < 0 || w.After > i || w.After > 0 && w.Files != Person {
			return nil, false, refuse("Thread %d can only build on one before it in this list.", i+1)
		}
		t := c.reach(p.Who, w.Files)
		switch {
		case strings.TrimSpace(w.Title) == "" || strings.TrimSpace(w.Text) == "" || w.Agent == "":
			return nil, false, refuse("Thread %d has no title, no task or no agent.", i+1)
		case w.Files == Person || w.Files == p.Who:
		case t == nil:
			return nil, false, noSuch
		case t.Turn != 0 || len(t.Waits) > 0:
			return nil, false, refuse("%s is not done yet. Wait for its report first.", t.Who)
		}
	}
	for i := range want {
		want[i].Apart = false // only a mode sets its own tasks apart, see Give
	}
	tasks = c.make(p.Who, depth, want)
	if p.always && !ask {
		c.start(tasks)
		return tasks, false, nil
	}
	c.ask(p, Ask{Tasks: slices.Clone(tasks)})
	return tasks, true, nil
}

// make adds tasks that wait for a yes.
func (c *Crew) make(by Who, depth int, want []Wish) (tasks []int) {
	before := c.made
	for _, w := range want {
		needs := w.After > 0
		if needs {
			w.Files = named(before + w.After)
		}
		c.made++
		c.tasks = append(c.tasks, &Task{
			Party: Party{Who: named(c.made), Talk: 1}, N: c.made, Title: w.Title, Text: w.Text,
			By: by, Files: w.Files, Needs: needs, Kind: w.Kind, Agent: w.Agent, Model: w.Model, Note: w.Note, Asked: true, depth: depth,
			Effort: w.Effort, Ultracode: w.Ultracode, Mode: w.Mode, Apart: w.Apart,
		})
		tasks = append(tasks, c.made)
	}
	return tasks
}

func (c *Crew) ask(p *Party, q Ask) {
	c.asked++
	q.N, q.From, q.Talk, q.live = c.asked, p.Who, p.Talk, true
	c.asks = append(c.asks, &q)
}

func (c *Crew) start(tasks []int) {
	for _, n := range tasks {
		t := c.number(n)
		t.Asked, t.awake, t.agreed = false, true, true
		if !t.Apart {
			t.wait(t.By)
		}
		c.post(Mail{From: t.By, To: t.Who, Kind: Assignment, Text: t.Text})
	}
}

// Tell is for an agent that writes to a task. What comes of it comes back as a
// report. The person is asked first when they have stopped that task, or did not
// let it work in this window yet.
func (c *Crew) Tell(turn int, to Who, text string) (asked bool, err error) {
	p, err := c.can(turn)
	if err != nil {
		return false, err
	}
	t := c.reach(p.Who, to)
	switch {
	case t == nil:
		return false, noSuch
	case strings.TrimSpace(text) == "":
		return false, Refusal("Say what you want to tell it.")
	case t.Stopped == ByPerson || !t.agreed:
		c.ask(p, Ask{To: to, Text: text})
		return true, nil
	}
	c.tell(p.Who, t, text)
	return false, nil
}

func (c *Crew) tell(from Who, t *Task, text string) {
	c.resume(&t.Party)
	t.awake = true
	t.wait(from)
	c.post(Mail{From: from, To: t.Who, Kind: Message, Text: text})
}

// StopTask is for an agent that stops a task, and all that this one gave out.
func (c *Crew) StopTask(turn int, who Who) error {
	p := c.running(turn)
	if p == nil {
		return tooLate
	}
	t := c.reach(p.Who, who)
	if t == nil {
		return noSuch
	}
	c.stop(t, p.Who, ByAgent)
	for _, x := range c.below(t.Who) {
		c.stop(x, p.Who, ByAgent)
	}
	c.settle()
	return nil
}

// below finds the tasks that one gave out, and those that these gave out.
func (c *Crew) below(who Who) (list []*Task) {
	for _, t := range c.tasks {
		if t.By == who && !t.Asked {
			list = append(append(list, t), c.below(t.Who)...)
		}
	}
	return list
}

// stop ends what agents want from a task. Who waits for it hears that, except the
// one who does it.
func (c *Crew) stop(t *Task, from Who, by Stop) {
	if by == ByPerson {
		t.always = false // a stop of the person also takes back the free hand
	}
	c.withdraw(t.Who)
	c.settle() // it may be done without what it asked
	if c.State(t.N) == Finished && len(t.Waits) == 0 {
		return // there is nothing to stop
	}
	for _, w := range t.Waits {
		switch {
		case by == ByPerson:
			c.note(w, "The person stopped "+string(t.Who)+". Ask them before you go on with that.")
		case w != from:
			c.note(w, "Another agent stopped "+string(t.Who)+".")
		}
	}
	if len(t.Waits) > 0 {
		t.Waits, t.Later = nil, t.Waits
	}
	if t.Stuck = ""; t.Stopped != ByPerson {
		t.Stopped = by
	}
	c.lay(t)
}

// withdraw takes back what one asked the person, because it was stopped.
func (c *Crew) withdraw(who Who) {
	for _, q := range slices.Clone(c.asks) {
		if q.From == who {
			c.close(q)
			c.note(who, "You were stopped before the person answered whether you may "+q.what()+".")
		}
	}
}

// close takes a question off the list, and the tasks that it was about.
func (c *Crew) close(q *Ask) {
	c.asks = slices.DeleteFunc(c.asks, func(x *Ask) bool { return x == q })
	c.tasks = slices.DeleteFunc(c.tasks, func(t *Task) bool { return t.Asked && slices.Contains(q.Tasks, t.N) })
}

// what names what was asked, for an agent that may have forgotten it.
func (q *Ask) what() string {
	if q.To != "" {
		return "let " + string(q.To) + " go on"
	}
	s := "start "
	for i, n := range q.Tasks {
		if i > 0 {
			s += ", "
		}
		s += string(named(n))
	}
	return s
}
