package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/pick"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// When all threads are through, what they changed is put together in the copy of
// the agent that leads. There the person looks at all of it once and puts it into
// their folder, as with any other copy (keep).

// gatheredMsg comes when the work of these tasks is in the lead's copy, or is
// not going to be.
type gatheredMsg struct {
	lead   *pane
	gen    int
	tasks  []crew.Task
	failed []string // each with its reason
	left   []string // files that stayed behind, see carry
	title  string   // of the question that comes then
	then   func(ok bool)
	change bool // the lead's copy differs from the person's folder
}

// toGather are the finished tasks whose work is not yet with the lead's. It is
// empty while anything is still to come.
func (a *App) toGather(lead *pane) (list []crew.Task) {
	if !a.canGather(lead) {
		return nil
	}
	if m := a.play(); m != nil && m.refuses(lead, "gather") != "" {
		return nil // this copy is measured, so nothing else comes into it
	}
	for _, t := range a.crew.Tasks() {
		if t.Apart {
			continue // its mode sees to it
		}
		switch a.crew.State(t.N) {
		case crew.Finished:
			if !t.In && t.Kind != string(pick.Review) { // a reader's copy is not work
				list = append(list, t)
			}
		case crew.Broken, crew.Halted:
		case crew.Ready:
			if !a.crew.Blocked(t.N) {
				return nil
			}
		default:
			return nil
		}
	}
	return list
}

// canGather reports whether other work can go into the lead's copy now.
func (a *App) canGather(lead *pane) bool {
	if len(a.checks.list) > 0 { // what comes of them can matter for the work
		return false
	}
	if lead == nil || lead.tree == nil || lead.moving || lead.state != ready || lead.busy() || a.halfway() {
		return false
	}
	// A note, such as that the person stopped a thread, goes along with the next message.
	// There may be none until they write, so it keeps nobody waiting.
	return !slices.ContainsFunc(a.crew.Mail(crew.Lead), func(m crew.Mail) bool { return m.Kind != crew.Note || m.Way != crew.Waiting })
}

// gather puts the work of all finished tasks into the lead's copy, one after
// another.
func (a *App) gather() tea.Cmd {
	lead := a.tileOf(crew.Lead)
	list := a.toGather(lead)
	if len(list) == 0 {
		return nil
	}
	return a.gatherThese(lead, list, "All threads are through. Look at their work, to put it into your folder?", nil)
}

// gatherThese puts the work of these tasks into the lead's copy. title is what the
// person is asked then, or "" for a mode that asks itself. then hears whether all of it
// is there, and may be nil.
func (a *App) gatherThese(lead *pane, list []crew.Task, title string, then func(ok bool)) tea.Cmd {
	type source struct {
		tree *worktree.Tree
		sub  string
		gone bool
	}
	from := make([]source, len(list))
	for i, t := range list {
		p := a.tileOf(t.Who)
		switch {
		case p == nil:
			from[i].gone = true
		case p.tree != nil:
			tree := *p.tree
			from[i] = source{tree: &tree, sub: p.startsIn()}
		}
		a.crew.Gathered(t.N) // once: what goes wrong is said, not tried over and over
	}
	dst, put := *lead.tree, a.putIn
	m := gatheredMsg{lead: lead, gen: lead.gen, tasks: list, title: title, then: then}
	a.save()
	return a.bring(lead, &dst, func() tea.Msg {
		for i, t := range list {
			name := string(t.Who) + ", " + t.Title
			switch {
			case from[i].gone:
				m.failed = append(m.failed, name+": its tile is gone")
			case from[i].tree != nil:
				left, err := carry(*from[i].tree, dst, from[i].sub, put)
				m.left = append(m.left, left...)
				if err != nil {
					m.failed = append(m.failed, name+": "+textsafe.Line(err.Error()))
				}
			}
		}
		c, err := dst.Changes()
		m.change = err != nil || !c.Empty()
		return m
	})
}

// onGathered asks the person to look at all of it.
func (a *App) onGathered(m gatheredMsg) tea.Cmd {
	p := m.lead
	if m.then != nil {
		m.then(len(m.failed) == 0 && p.gen == m.gen)
	}
	if p.gen != m.gen {
		return nil
	}
	for _, s := range m.failed {
		p.fail("This work is not with the rest: " + s + ". " + a.leaderName() + " p brings up its tile, and " + a.leaderName() + " k puts it into your folder.")
	}
	if len(m.left) > 0 {
		slices.Sort(m.left)
		p.say("Left in the threads' own copies, because they set up a tool or can't go there: " + textsafe.Line(strings.Join(slices.Compact(m.left), ", ")) + ".")
	}
	a.save()
	if !m.change || m.title == "" {
		return a.count(p)
	}
	var about []string
	for _, t := range a.crew.Tasks() {
		if t.Mode != "" && !slices.ContainsFunc(m.tasks, func(x crew.Task) bool { return x.N == t.N }) {
			continue // its mode sees to it
		}
		line := string(t.Who) + "  " + t.Title
		if s := a.crew.State(t.N); s != crew.Finished {
			line += "  (not in it: " + string(s) + ")"
		}
		about = append(about, line)
	}
	p.asks = slices.DeleteFunc(p.asks, func(k *ask) bool { return k.look })
	k := &ask{id: "look", look: true, approval: &provider.Approval{
		Question: m.title,
		Subject:  strings.Join(about, "\n"),
	}}
	a.asked(p, k)
	k.stopped = false
	return a.count(p)
}

// lookAtAll shows the box in which the person sees all of the work and can put it
// into their folder.
func (a *App) lookAtAll(p *pane, k *ask, d provider.Decision) tea.Cmd {
	if d != provider.Deny && a.notNow(p, "keep") {
		return nil // the question stays, for when it can be
	}
	p.answered(k)
	if d == provider.Deny {
		p.say("You can look at it later with " + a.leaderName() + " k in this tile.")
		return nil
	}
	return a.keep(p)
}
