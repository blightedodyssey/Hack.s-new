package crew

import "slices"

// This file has what the window shows. All of it is a copy, so that nothing changes
// without a fact.

// Tasks returns all tasks in the order in which they were made.
func (c *Crew) Tasks() (list []Task) {
	for _, t := range c.tasks {
		list = append(list, t.copy())
	}
	return list
}

// Task returns one of them.
func (c *Crew) Task(n int) (Task, bool) {
	if t := c.number(n); t != nil {
		return t.copy(), true
	}
	return Task{}, false
}

// Depth is 1 for a task of an agent with a tile, 2 for one of its tasks, and so on.
func (t *Task) Depth() int { return t.depth }

func (t *Task) copy() Task {
	x := *t
	x.Waits, x.Later = slices.Clone(t.Waits), slices.Clone(t.Later)
	return x
}

// Party returns one that works, or an empty one for nobody.
func (c *Crew) Party(who Who) Party {
	if p := c.party(who); p != nil {
		return *p
	}
	return Party{}
}

// Mail returns what one is not through with yet, in the order in which it came.
func (c *Crew) Mail(who Who) (list []Mail) {
	for _, m := range c.mail {
		if m.To == who {
			list = append(list, *m)
		}
	}
	return list
}

// Questions returns what the person has not answered yet.
func (c *Crew) Questions() (list []Ask) {
	for _, q := range c.asks {
		list = append(list, *q.copy())
	}
	return list
}

// Awaits returns the tasks that still have to report to one.
func (c *Crew) Awaits(who Who) (list []int) {
	for _, t := range c.tasks {
		if slices.Contains(t.Waits, who) {
			list = append(list, t.N)
		}
	}
	return list
}

// Rests reports whether something waits for one and goes out only when the person
// says so.
func (c *Crew) Rests(who Who) bool {
	p := c.party(who)
	return p != nil && c.rests(p) && c.next(who) != nil
}

// Hears reports whether what agents write goes to one by itself, once it can take
// it.
func (c *Crew) Hears(who Who) bool {
	p, t := c.party(who), c.task(who)
	return p != nil && p.agreed && p.awake && p.Stopped == "" && !p.Cut && (t == nil || !t.Asked && t.Stuck == "")
}

// Free reports whether one may give out tasks without a question.
func (c *Crew) Free(who Who) bool {
	p := c.party(who)
	return p != nil && p.always
}

// Limits returns the settings.
func (c *Crew) Limits() Limits { return c.limits }
