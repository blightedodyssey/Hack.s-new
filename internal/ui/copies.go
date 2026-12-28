package ui

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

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
	panes []*pane // that it is about
	there map[*pane]place
	again map[*pane]worktree.Tree // the folder is gone, but not all of the work
	new   map[*pane]worktree.Tree
	had   bool  // the session had copies before
	err   error // no copies can be made
}

// copiesMsg says where each agent works.
type copiesMsg struct {
	panes []*pane // that it is about
	there map[*pane]place
	about map[*pane]string // what became of the copies whose folder was gone
	had   bool
	// What the copies lack: git projects of their own, and what can't be read.
	repos, unread []string
	err           error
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

// planCopies finds out what is there for these tiles. The plan is saved before
// anything is made, so whatever happens afterwards, `harness clean` knows
// about it.
func (a *App) planCopies(panes ...*pane) tea.Cmd {
	dir, id := a.dir, a.sess.ID
	have := map[*pane]worktree.Tree{}
	for _, p := range panes {
		if p.tree != nil {
			have[p] = *p.tree
		}
	}
	return a.errands.do(func() tea.Msg {
		a.copying.Lock()
		defer a.copying.Unlock()
		m := planMsg{
			panes: panes, there: map[*pane]place{}, had: len(have) > 0,
			again: map[*pane]worktree.Tree{}, new: map[*pane]worktree.Tree{},
		}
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
			t := worktree.Planned(root, base, config.DataDir(), id, p.tag())
			if old, ok := have[p]; ok {
				if old.Left() && old.Loss().Any() {
					m.again[p] = old
					continue
				}
				t = t.InPlaceOf(old)
			}
			m.new[p] = t
		}
		return m
	})
}

func (a *App) onPlan(m planMsg) tea.Cmd {
	if m.err != nil || len(m.new)+len(m.again) == 0 {
		return a.onCopies(copiesMsg{panes: m.panes, there: m.there, had: m.had, err: m.err})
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
		a.copying.Lock()
		defer a.copying.Unlock()
		out := copiesMsg{panes: m.panes, there: m.there, about: map[*pane]string{}, had: m.had}
		if out.err = a.saver.wait(); out.err != nil {
			return out
		}
		for p, t := range m.again {
			where := t.Where()
			err := t.Again()
			at, errDir := placeIn(t, dir)
			if err = cmp.Or(err, errDir); err != nil {
				out.about[p] = "Its copy could not be made again: " + textsafe.Line(err.Error()) + ". What was committed in it is still on " + where + "."
				continue
			}
			out.about[p] = "The folder of " + p.Name + "'s copy was gone. It was made again from what " + p.Name + " had committed."
			out.there[p] = at
		}
		for p, t := range m.new {
			if was, ok := old[p]; ok {
				// Its folder is gone, but its branch may still hold work.
				if out.err = was.Remove(worktree.Loss{}); out.err != nil {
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
				out.repos, out.unread, _ = worktree.NotCopied(t.Root)
				break
			}
		}
		return out
	})
}

// onCopies starts the agents that have a copy. The others would share the
// person's folder. When that is how the project is, the first one starts
// there. When copying failed, or worked the last time, none does, because the
// person counts on copies. After Enter in a tile that said so, it starts there.
func (a *App) onCopies(m copiesMsg) tea.Cmd {
	var cmds []tea.Cmd
	var none []*pane
	for _, p := range m.panes {
		at, ok := m.there[p]
		if !ok {
			// What the session remembers stays in it, but isn't used.
			p.old, p.tree = p.tree, nil
			if p.role == worker {
				p.dir = ""
			}
			none = append(none, p)
			continue
		}
		p.tree, p.dir = &at.tree, at.dir
		if s := m.about[p]; s != "" {
			p.say(s)
		}
		cmds = append(cmds, a.start(p), a.count(p))
	}
	lack := func(why string, dirs []string) {
		n := len(dirs)
		if n == 0 || m.panes[0].role == worker { // the tiles said so at the start
			return
		}
		names := textsafe.Line(strings.Join(dirs[:min(n, 3)], ", "))
		if n > 3 {
			names += " and " + strconv.Itoa(n-3) + " more"
		}
		m.panes[0].say(why + names)
	}
	lack("Empty in the agents' copies, because they are git projects of their own: ", m.repos)
	lack("Not in the agents' copies, because they can't be read: ", m.unread)
	why, later, plain := "", "", true
	switch {
	case m.err == nil:
	case errors.Is(m.err, worktree.ErrNoRepo):
		why = "This is not a git project, so there are no copies."
	case errors.Is(m.err, worktree.ErrNoCommit):
		why = "This git project has no commit yet, so there are no copies."
		later = " After the first commit, Enter gives this one its own copy."
	case errors.Is(m.err, errIgnored):
		why = "git ignores this folder, so it can't be copied."
	default:
		why, plain = "The copy could not be made: "+strings.TrimRight(textsafe.Line(m.err.Error()), ". ")+".", false
	}
	for i, p := range none {
		// The tile said this already, and then the person pressed Enter.
		failed := !plain || m.about[p] != ""
		yes := p.why != "" && (!failed || p.failed)
		p.failed = failed
		switch {
		case p.role == worker:
			p.state, p.why = held, cmp.Or(m.about[p], why)+" A thread only works in a copy of its own."
		case yes:
			cmds = append(cmds, a.startHere(p))
		case m.about[p] != "":
			a.hold(p, m.about[p]+" Now it would work directly in your folder.")
		case m.had:
			a.hold(p, why+" It had a copy before. Now it would work directly in your folder.")
		case i == 0 && plain:
			if len(a.members()) > 1 {
				p.say(p.Name + " works directly in your folder. " + why)
			}
			cmds = append(cmds, a.startHere(p))
		case plain:
			a.hold(p, why+" Another agent already works in your folder, and both would change the same files."+later)
		default:
			a.hold(p, why+" It would work directly in your folder.")
		}
	}
	a.save()
	return tea.Batch(cmds...)
}

// hold leaves an agent for the person to start, because it would share a folder.
func (a *App) hold(p *pane, why string) {
	p.state, p.why = held, why
	a.tell(p, true, "needs you", "It has not started yet")
}

// where says in the header what the agents work on.
func (a *App) where() string {
	if a.dir == "" {
		return ""
	}
	dir := textsafe.Line(config.Short(a.dir))
	var direct []string
	copies, open := 0, true
	for _, p := range a.members() {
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
	if a.tooEarly(p) || a.moving() || a.noCopy(p, "so it has everything already.") || a.inTheWay(p) {
		return nil
	}
	t, d := *p.tree, a.look(p, "Start "+p.Name+" from your folder as it is now?")
	return a.errands.do(func() tea.Msg {
		l := t.Loss()
		return lossMsg{d, p, t, l, t.Missing(l.Files), t.CanUndo()}
	})
}

// lossMsg says what would be lost with an agent's copy.
type lossMsg struct {
	d       *dialog
	p       *pane
	tree    worktree.Tree
	loss    worktree.Loss
	missing []string // of its files, in the person's folder
	undo    bool     // its last keep can still be undone
}

func (a *App) onLoss(m lossMsg) {
	p := m.p
	body := []string{p.Name + " keeps its conversation, but its copy is made again from your folder as it is now."}
	if m.undo {
		body = append(body, "What you kept of its work stays in your folder. "+a.leaderName()+" "+a.keyFor("undo")+" can't take it out any more.")
	}
	yes := "Make a fresh copy"
	gone := m.loss
	gone.Files = m.missing
	if gone.Any() {
		body = append(body, "", "This would be deleted for good: "+textsafe.Line(gone.Error())+".", "To keep it instead, close this and press "+a.leaderName()+" "+a.keyFor("keep")+".")
		yes = "Delete that and make a fresh copy"
	}
	a.found(m.d, dialog{
		body:  a.para(body...),
		items: []choice{{label: "Leave it"}, {label: yes, value: "yes"}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" || !a.still(p, m.tree) {
				return nil
			}
			a.unqueue(p)
			t, was, dir, id := *p.tree, p.dir, a.dir, a.sess.ID
			stop := a.stop(p)
			// Until the new copy is there, nothing may be kept or taken back.
			// It would be noted for the old one, and be lost with it.
			p.loading()
			p.state = waiting
			return tea.Sequence(stop, a.errands.do(func() tea.Msg {
				out := freshMsg{p: p, at: place{t, was}}
				base, err := worktree.Start(t.Root)
				if err == nil {
					err = t.Remove(m.loss)
				}
				if err != nil {
					out.err = err
					return out
				}
				if t, out.err = worktree.Planned(t.Root, base, config.DataDir(), id, p.tag()).InPlaceOf(t).Create(); out.err == nil {
					out.at, out.err = placeIn(t, dir)
				}
				return out
			}))
		},
	})
}

func (a *App) onFresh(m freshMsg) tea.Cmd {
	p := m.p
	if m.err != nil {
		if now, ok := m.err.(*worktree.Loss); ok {
			a.explain(p, "Nothing was deleted.", "Nothing was deleted, because the copy changed after you were asked. It now holds "+now.Error()+". To look again, press "+a.leaderName()+" "+a.keyFor("fresh")+".", "")
		} else {
			a.explain(p, "There is no fresh copy.", "There is no fresh copy: "+m.err.Error(), "")
		}
		if !m.at.tree.Exists() {
			a.hold(p, "Its copy could not be made. It would work directly in your folder.")
			p.old, p.tree, p.dir = p.tree, nil, a.dir
			if p.role == worker {
				p.why, p.dir = "Its copy could not be made. A thread only works in a copy of its own.", ""
			}
			return nil
		}
	} else {
		p.tree, p.dir, p.files = &m.at.tree, m.at.dir, 0
		p.say(p.Name + " has a fresh copy of your folder.")
	}
	a.save()
	return tea.Batch(a.start(p), a.count(p))
}
