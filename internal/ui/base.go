package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// basedMsg comes when a helper's copy has, or could not get, the changes of the
// thread that it builds on.
type basedMsg struct {
	p    *pane
	gen  int
	from crew.Task
	left []string // files that set up a tool, which did not come along
	err  error
}

// buildsOn is the tile whose changes a task still needs in its copy before it
// begins, or nil. Without copies all work in one folder and have them.
func (a *App) buildsOn(p *pane, t crew.Task) (from *pane, needs bool) {
	if t.Has || t.Files == crew.Person || t.Files == t.By || p.based || p.tree == nil {
		return nil, false
	}
	from = a.tileOf(t.Files)
	return from, from == nil || from.tree != nil
}

// base puts into the copy of p what the thread t builds on has changed. It comes
// before the first prompt, so nothing works in that copy yet.
func (a *App) base(p, from *pane, t crew.Task) tea.Cmd {
	before, _ := a.crew.Task(a.number(t.Files))
	m := basedMsg{p: p, gen: p.gen, from: before}
	if from == nil {
		p.moving = true
		return func() tea.Msg {
			m.err = fmt.Errorf("the tile of %s is gone", t.Files)
			return placedMsg{p, m}
		}
	}
	src, dst, sub, put := *from.tree, *p.tree, from.startsIn(), a.putIn
	return a.bring(p, &dst, func() tea.Msg {
		m.left, m.err = carry(src, dst, sub, put)
		return m
	})
}

// putter is worktree.Tree.Give, or what a test has in its place.
type putter = func(worktree.Tree, worktree.Work, func(worktree.Change) error) error

// carry puts what one copy has changed into another. Nobody has said yes to
// files that set up a tool there, so those stay behind, as do those that can't
// go there. left names them.
func carry(src, dst worktree.Tree, sub string, put putter) (left []string, err error) {
	w, err := src.Work()
	if err != nil || w.Empty() {
		return nil, err
	}
	w, hidden, err := w.Fitting(dst.Path)
	if err != nil {
		return nil, err
	}
	goes, err := dst.Gets(w)
	if err != nil {
		return nil, err
	}
	s, err := setsUp(goes, dst.Path, sub, nil)
	if err != nil {
		return nil, err
	}
	if len(s.files) > 0 {
		left = toolNames(s.files)
		if w, err = w.Without(left); err != nil {
			return nil, err
		}
	}
	if !w.Empty() {
		err = put(dst, w, func(c worktree.Change) error {
			s, err := setsUp(c, dst.Path, sub, nil)
			if err == nil && len(s.files) > 0 {
				err = unasked{s}
			}
			return err
		})
	}
	return append(left, hidden...), err
}

// onBased lets the task begin, or says why it can't.
func (a *App) onBased(m basedMsg) tea.Cmd {
	p := m.p
	if p.gen != m.gen || p.who == "" {
		return nil
	}
	name := string(m.from.Who) + ", " + m.from.Title
	if m.err != nil {
		why := p.Name + " could not get the changes of " + name + ": " + textsafe.Line(m.err.Error())
		p.fail(why)
		if due := a.crew.Due(); len(due) > 0 {
			i := slices.IndexFunc(due, func(x crew.Act) bool { return x.Give && x.To == p.who })
			if i >= 0 {
				if turn, err := a.crew.Begin(p.who, due[i].Mail.N, due[i].With...); err == nil {
					a.crew.Refused(turn, why)
				}
			}
		}
		a.save()
		return nil
	}
	p.based = true
	said := "Its copy has what " + name + " changed."
	if len(m.left) > 0 {
		said += " Left out, because they set up a tool or can't go there: " + textsafe.Line(strings.Join(m.left, ", ")) + "."
	}
	p.say(said)
	a.save()
	return a.count(p)
}
