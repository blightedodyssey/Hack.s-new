package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// Each agent works in its own copy of the project, a git worktree. This file
// is about where an agent works: making the copies at the start, what happens
// when there can't be any, and giving an agent a fresh one.

var errIgnored = errors.New("git ignores this folder")

// planMsg says which copies are there and which have to be made.
type planMsg struct {
	there map[*pane]place
	new   map[*pane]worktree.Tree
	had   bool  // the session had copies before
	err   error // no copies can be made
}

// copiesMsg says where each agent works.
type copiesMsg struct {
	there map[*pane]place
	had   bool
	repos []string // empty in the copies, because git has them as their own
	err   error
}

// place is a copy, and the folder in it that matches the person's folder.
type place struct {
	tree worktree.Tree
	dir  string
}

func placeIn(t worktree.Tree, dir string) (place, error) {
	rel, err := filepath.Rel(t.Root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		rel = "."
	}
	p := place{t, filepath.Join(t.Path, rel)}
	// git has no empty folders, so a new one is not in the copy yet.
	return p, os.MkdirAll(p.dir, 0o755)
}

// planCopies finds out what is there. The plan is saved before anything is
// made, so whatever happens afterwards, `harness clean` knows about it.
func (a *App) planCopies() tea.Cmd {
	dir, id := a.dir, a.sess.ID
	panes := slices.Clone(a.panes)
	have := map[*pane]worktree.Tree{}
	for _, p := range panes {
		if p.tree != nil {
			have[p] = *p.tree
		}
	}
	return func() tea.Msg {
		m := planMsg{there: map[*pane]place{}, new: map[*pane]worktree.Tree{}, had: len(have) > 0}
		var todo []*pane
		for _, p := range panes {
			if t, ok := have[p]; ok && t.Exists() {
				at, err := placeIn(t, dir)
				if err != nil {
					m.err = err
					return m
				}
				m.there[p] = at
				continue
			}
			todo = append(todo, p)
		}
		if len(todo) == 0 {
			return m
		}
		var root, base string
		if root, m.err = worktree.Root(dir); m.err != nil {
			return m
		}
		if root != dir && worktree.Ignored(root, dir) {
			m.err = errIgnored
			return m
		}
		if base, m.err = worktree.Start(root); m.err != nil {
			return m
		}
		for _, p := range todo {
			t := worktree.Planned(root, base, config.DataDir(), id, p.Key)
			if old, ok := have[p]; ok {
				t = t.InPlaceOf(old)
			}
			m.new[p] = t
		}
		return m
	}
}

func (a *App) onPlan(m planMsg) tea.Cmd {
	if m.err != nil || len(m.new) == 0 {
		return a.onCopies(copiesMsg{there: m.there, had: m.had, err: m.err})
	}
	old := map[*pane]worktree.Tree{}
	for p, t := range m.new {
		if p.tree != nil {
			old[p] = *p.tree
		}
		p.tree = &t
	}
	a.saver.put(a.snapshot())
	dir := a.dir
	return a.errands.do(func() tea.Msg {
		out := copiesMsg{there: m.there, had: m.had}
		if out.err = a.saver.wait(); out.err != nil {
			return out
		}
		for p, t := range m.new {
			if was, ok := old[p]; ok {
				// Its folder is gone, but its branch may still hold work.
				if out.err = was.Remove(false); out.err != nil {
					return out
				}
			}
			t, err := t.Create()
			if err != nil {
				out.err = err
				return out
			}
			at, err := placeIn(t, dir)
			if err != nil {
				out.err = err
				return out
			}
			out.there[p] = at
		}
		if len(m.new) > 0 {
			for _, t := range m.new {
				out.repos, _ = worktree.Repos(t.Root)
				break
			}
		}
		return out
	})
}

// onCopies starts the agents that have a copy. The others would share the
// person's folder. When that is how the project is, the first one starts
// there. When copying failed, or worked the last time, none does, because the
// person counts on copies.
func (a *App) onCopies(m copiesMsg) tea.Cmd {
	var cmds []tea.Cmd
	var none []*pane
	for _, p := range a.panes {
		at, ok := m.there[p]
		if !ok {
			// What the session remembers stays in it, but isn't used.
			p.old, p.tree = p.tree, nil
			none = append(none, p)
			continue
		}
		p.tree, p.dir = &at.tree, at.dir
		cmds = append(cmds, a.start(p), a.count(p))
	}
	if n := len(m.repos); n > 0 {
		names := textsafe.Line(strings.Join(m.repos[:min(n, 3)], ", "))
		if n > 3 {
			names += " and " + strconv.Itoa(n-3) + " more"
		}
		a.panes[0].say("Empty in the agents' copies, because they are git projects of their own: " + names)
	}
	why, plain := "", true
	switch {
	case m.err == nil:
	case errors.Is(m.err, worktree.ErrNoRepo):
		why = "This is not a git project, so there are no copies."
	case errors.Is(m.err, worktree.ErrNoCommit):
		why = "This git project has no commit yet. After the first one, each agent gets its own copy."
	case errors.Is(m.err, errIgnored):
		why = "git ignores this folder, so it can't be copied."
	default:
		why, plain = "The copy could not be made: "+strings.TrimRight(textsafe.Line(m.err.Error()), ". ")+".", false
	}
	for i, p := range none {
		switch {
		case m.had:
			p.state, p.why = held, why+" It had a copy before. Now it would work directly in your folder."
		case i == 0 && plain:
			if len(a.panes) > 1 {
				p.say(p.Name + " works directly in your folder. " + why)
			}
			cmds = append(cmds, a.start(p), a.lookForOthers())
		case plain:
			p.state, p.why = held, why+" Another agent already works in your folder, and both would change the same files."
		default:
			p.state, p.why = held, why+" It would work directly in your folder."
		}
	}
	a.save()
	return tea.Batch(cmds...)
}

// where says in the header what the agents work on.
func (a *App) where() string {
	if a.dir == "" {
		return ""
	}
	dir := textsafe.Line(config.Short(a.dir))
	var direct []string
	copies, open := 0, true
	for _, p := range a.panes {
		open = open && p.state != idle && p.state != waiting
		if p.tree != nil {
			copies++
		} else if p.state != held {
			direct = append(direct, p.Name)
		}
	}
	works := " works"
	if len(direct) > 1 {
		works = " work"
	}
	switch {
	case !open:
		return "Opening " + dir
	case len(direct) == 0 && copies == 0:
		return "Nothing runs yet in " + dir
	case len(direct) == 0:
		return "Each agent has its own copy of " + dir
	case copies == 0:
		return and(direct) + works + " directly in " + dir
	}
	return and(direct) + works + " directly in " + dir + ", the others in copies of it"
}

// whereLong is the same for the help, with what follows from it.
func (a *App) whereLong() string {
	s := a.where() + "."
	for _, p := range a.panes {
		if p.tree != nil {
			return s + " What an agent changes stays in its copy until you put it into your folder with " + a.leaderName() + " " + a.keyFor("keep") + "."
		}
	}
	return s
}

// freshMsg says that an agent's copy was made anew.
type freshMsg struct {
	p   *pane
	at  place
	err error
}

// fresh gives an agent a new copy of the folder as it is now. It is how the
// others go on from there after one agent's work was kept.
func (a *App) fresh(p *pane) tea.Cmd {
	switch {
	case p.tree == nil:
		a.flash(p.Name + " works in your folder itself, so it has everything already.")
		return nil
	case p.busy() || len(p.asks) > 0:
		a.flash(p.Name + " is still working. Stop it first.")
		return nil
	case p.state == waiting:
		return nil
	}
	t := *p.tree
	return func() tea.Msg {
		l := t.Loss()
		return lossMsg{p, l}
	}
}

// lossMsg says what would be lost with an agent's copy.
type lossMsg struct {
	p    *pane
	loss worktree.Loss
}

func (a *App) onLoss(m lossMsg) tea.Cmd {
	p := m.p
	if p.tree == nil {
		return nil
	}
	body := []string{p.Name + " keeps its conversation, but its copy is made again from your folder as it is now."}
	yes := "Make a fresh copy"
	if m.loss.Any() {
		body = append(body, "", "This would be deleted for good: "+textsafe.Line(m.loss.Error())+".", "To keep it instead, close this and press "+a.leaderName()+" "+a.keyFor("keep")+".")
		yes = "Delete that and make a fresh copy"
	}
	a.open(&dialog{
		title: "Start " + p.Name + " from your folder as it is now?",
		body:  para(canvas.Style{Fg: a.theme.Muted}, body...),
		items: []choice{{label: "Leave it"}, {label: yes, value: "yes"}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" || p.tree == nil {
				return nil
			}
			a.keepID(p)
			a.unqueue(p)
			t, was, dir, id := *p.tree, p.dir, a.dir, a.sess.ID
			stop := p.stop()
			p.state = starting
			force := m.loss.Any()
			return tea.Sequence(stop, a.errands.do(func() tea.Msg {
				out := freshMsg{p: p, at: place{t, was}}
				base, err := worktree.Start(t.Root)
				if err == nil {
					// Without force it refuses if something came in since.
					err = t.Remove(force)
				}
				if err != nil {
					out.err = err
					return out
				}
				if t, out.err = worktree.Planned(t.Root, base, config.DataDir(), id, p.Key).InPlaceOf(t).Create(); out.err == nil {
					out.at, out.err = placeIn(t, dir)
				}
				return out
			}))
		},
	})
	return nil
}

func (a *App) onFresh(m freshMsg) tea.Cmd {
	p := m.p
	if m.err != nil {
		p.fail("There is no fresh copy: " + m.err.Error())
		if !m.at.tree.Exists() {
			p.state, p.why = held, "Its copy could not be made. It would work directly in your folder."
			p.old, p.tree, p.dir = p.tree, nil, a.dir
			return nil
		}
	} else {
		p.tree, p.dir, p.files = &m.at.tree, m.at.dir, 0
		p.say(p.Name + " has a fresh copy of your folder.")
	}
	a.save()
	return a.start(p)
}
