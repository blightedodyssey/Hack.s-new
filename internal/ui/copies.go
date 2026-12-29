package ui

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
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
	panes  []*pane // that it is about
	there  map[*pane]place
	again  map[*pane]worktree.Tree // the folder is gone, but not all of the work
	reopen map[*pane]worktree.Tree // parked copy whose undo history stays
	new    map[*pane]worktree.Tree
	about  map[*pane]string // why one agent can't have a copy
	stays  map[*pane]bool   // goes on in the person's folder
	had    bool             // the session had copies before
	err    error            // no copies can be made
}

// copiesMsg says where each agent works.
type copiesMsg struct {
	panes     []*pane // that it is about
	there     map[*pane]place
	recreated map[*pane]bool   // replaced an earlier copy without undo history
	about     map[*pane]string // what became of single copies
	stays     map[*pane]bool
	had       bool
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

// because says what went wrong with a copy, and why.
func because(what string, err error) string {
	return what + ": " + strings.TrimRight(textsafe.Line(err.Error()), ". ") + "."
}

const notMade = "The copy could not be made"

// planCopies finds out what is there for these tiles. The plan is saved before
// anything is made, so whatever happens afterwards, `borderline clean` knows
// about it.
func (a *App) planCopies(panes ...*pane) tea.Cmd {
	dir, id := a.dir, a.sess.ID
	have, stays := map[*pane]worktree.Tree{}, map[*pane]bool{}
	had := slices.ContainsFunc(a.everyone(), (*pane).hadCopy)
	for _, p := range panes {
		if p.tree != nil {
			have[p] = *p.tree
		}
		stays[p] = p.belongsHere()
	}
	return a.errands.do(func() tea.Msg {
		m := planMsg{
			panes: panes, there: map[*pane]place{}, had: had, stays: stays,
			again: map[*pane]worktree.Tree{}, reopen: map[*pane]worktree.Tree{}, new: map[*pane]worktree.Tree{}, about: map[*pane]string{},
		}
		var todo []*pane
		for _, p := range panes {
			if t, ok := have[p]; ok && t.Exists() {
				at, err := placeIn(t, dir)
				if err == nil {
					m.there[p] = at
				} else {
					m.about[p] = because("Its copy can't be used", err)
				}
				continue
			}
			if !stays[p] {
				todo = append(todo, p)
			}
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
				if old.Left() && old.CanUndo() {
					m.reopen[p] = old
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
	if m.err != nil || len(m.new)+len(m.again)+len(m.reopen) == 0 {
		return a.onCopies(copiesMsg{panes: m.panes, there: m.there, about: m.about, stays: m.stays, had: m.had, err: m.err})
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
		out := copiesMsg{panes: m.panes, there: m.there, recreated: map[*pane]bool{}, about: m.about, stays: m.stays, had: m.had}
		if out.err = a.saver.wait(); out.err != nil {
			return out
		}
		for p, t := range m.again {
			where := t.Where()
			err := t.Again()
			at, errDir := placeIn(t, dir)
			if err = cmp.Or(err, errDir); err != nil {
				out.about[p] = because("Its copy could not be made again", err) + " What was committed in it is still on " + where + "."
				continue
			}
			out.about[p] = "The folder of " + p.Name + "'s copy was gone. It was made again from what git still had of it."
			out.there[p] = at
		}
		for p, t := range m.reopen {
			reopened, err := t.Reopen()
			var at place
			if err == nil {
				at, err = placeIn(reopened, dir)
			}
			if err != nil {
				out.about[p] = because(notMade, err)
				continue
			}
			out.there[p] = at
		}
		create := func(p *pane, t worktree.Tree) (at place, err error) {
			if was, ok := old[p]; ok {
				// Its folder is gone, but its branch may still hold work.
				if err := was.Remove(worktree.Loss{}); err != nil {
					return at, err
				}
			}
			if t, err = t.Create(); err != nil {
				return at, err
			}
			return placeIn(t, dir)
		}
		for p, t := range m.new {
			at, err := create(p, t)
			if err != nil {
				out.about[p] = because(notMade, err)
				continue
			}
			if _, hadOld := old[p]; hadOld {
				out.recreated[p] = true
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
// person counts on copies. Such a tile is held until the person says yes to
// that in a box. Enter alone is not a yes: it can end a sentence for the agent.
func (a *App) onCopies(m copiesMsg) tea.Cmd {
	var cmds []tea.Cmd
	var none []*pane
	for _, p := range m.panes {
		at, ok := m.there[p]
		if !ok {
			// What the session remembers stays in it, but isn't used.
			p.old, p.tree = p.tree, nil
			a.dropUndoOffer(p)
			none = append(none, p)
			continue
		}
		p.tree, p.dir = &at.tree, at.dir
		if m.recreated[p] {
			a.dropUndoOffer(p)
		}
		if s := m.about[p]; s != "" {
			a.inform(p, s, false)
		}
		cmds = append(cmds, a.start(p), a.count(p))
	}
	lack := func(why string, dirs []string) {
		n := len(dirs)
		if n == 0 {
			return
		}
		names := textsafe.Line(strings.Join(dirs[:min(n, 3)], ", "))
		if n > 3 {
			names += " and " + strconv.Itoa(n-3) + " more"
		}
		a.inform(a.reader(), why+names, false)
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
		why, plain = because(notMade, m.err), false
	}
	direct := " It would work directly in your folder."
	if m.had {
		direct = " Now it would work directly in your folder."
	}
	taken := slices.ContainsFunc(a.panes, func(p *pane) bool { return p.worksDirectly() && !slices.Contains(none, p) })
	// The folder goes to one that has its conversation there, or else to one that asks.
	last := func(p *pane) int {
		switch {
		case m.stays[p]:
			return 0
		case !p.Unasked:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(none, func(x, y *pane) int { return last(x) - last(y) })
	for _, p := range none {
		again := p.why != "" // it was held before, and then the person pressed Enter
		switch {
		case m.stays[p] && !taken:
			taken = true
			cmds = append(cmds, a.startHere(p))
		case m.stays[p]:
			a.hold(p, "Its conversation is in your folder itself. Another agent already works there, and both would change the same files.", again)
		case m.about[p] != "":
			a.hold(p, m.about[p]+direct, again)
		case m.had && p.hadCopy():
			a.hold(p, why+" It had a copy before."+direct, again)
		case m.had:
			a.hold(p, why+" Other agents here have copies."+direct, again)
		case plain && !taken && (again || p.Unasked):
			a.hold(p, why+direct, true)
		case plain && !taken:
			taken = true
			if len(a.panes) > 1 {
				a.mention(p, p.Name+" works directly in your folder. "+why)
			}
			cmds = append(cmds, a.startHere(p))
		case plain:
			a.hold(p, why+" Another agent already works in your folder, and both would change the same files."+later, again)
		default:
			a.hold(p, why+direct, again)
		}
	}
	a.save()
	return tea.Batch(cmds...)
}

// belongsHere reports whether an agent has its conversation in the person's
// folder itself. That happens when it was alone in the window at first. In a
// copy its tool would not find the conversation again.
func (p *pane) belongsHere() bool {
	t := p.saved()
	return t.Tree == nil && (t.Used || t.ID != "") && !p.lost
}

// hadCopy reports whether an agent has a copy, or had one that is not used now.
func (p *pane) hadCopy() bool { return p.tree != nil || p.old != nil || p.lost }

// hold keeps an agent from starting in the person's folder. What waited for it
// was meant for an agent with a copy, so it goes back to the person.
func (a *App) hold(p *pane, why string, ask bool) {
	a.unqueue(p)
	p.state, p.why = held, why
	a.tell(p, true, "needs you", "It has not started yet")
	if !ask || a.dialog != nil {
		return
	}
	text := []string{why}
	if p.Unasked {
		text = append(text, "", p.Name+" "+p.Asks+".")
	}
	a.open(&dialog{
		title: "Let " + p.Name + " work directly in your folder?",
		body:  a.para(text...),
		items: []choice{{label: "Don't start it", about: "Enter in its tile tries again to give it a copy of its own"}, {label: "Start " + p.Name + " in your folder", value: "yes"}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" || p.state != held {
				return nil
			}
			p.direct = true
			return a.startHere(p)
		},
		from: a.clock().Add(answer.Pause), // nobody asked for this box, so they may be typing
	})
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
		} else if p.state != held && p.state != missing {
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
		body = append(body, a.noUndo())
	}
	yes := "Make a fresh copy"
	gone := m.loss
	gone.Files = m.missing
	if gone.Any() {
		body = append(body, "", "This would be deleted for good: "+textsafe.Line(gone.Error())+".")
		body = append(body, a.howToKeep(gone, m.tree.Path)...)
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
			a.hold(p, "Its copy could not be made. It would work directly in your folder.", false)
			p.old, p.tree, p.dir = p.tree, nil, a.dir
			return nil
		}
	} else {
		p.tree, p.dir, p.files = &m.at.tree, m.at.dir, 0
		a.dropUndoOffer(p)
		a.mention(p, p.Name+" has a fresh copy of your folder.")
	}
	a.save()
	return a.start(p)
}

// dropUndoOffer removes the stale undo hint from past keep notices in a tile's
// log once its copy can no longer undo them.
func (a *App) dropUndoOffer(p *pane) {
	suffix := " " + a.leaderName() + " " + a.keyFor("undo") + " takes that back out."
	for _, e := range p.log {
		if e.Kind == "notice" && strings.HasSuffix(e.Text, suffix) {
			e.Text = strings.TrimSuffix(e.Text, suffix)
			e.w = 0
		}
	}
}
