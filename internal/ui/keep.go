package ui

import (
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// changesMsg is what an agent did in its copy, asked for by keep.
type changesMsg struct {
	d       *dialog
	p       *pane
	tree    worktree.Tree
	change  worktree.Change
	missing []string // of its files, in the person's folder
	cut     string   // see cutOffs
	err     error
}

type keptMsg struct {
	p     *pane
	n     int
	tree  worktree.Tree
	cut   string // see cutOffs, when there is an err
	err   error
	after error // the files are in place, but this went wrong afterwards
}

// keep shows what an agent changed in its copy and offers to put it into the
// person's folder.
func (a *App) keep(p *pane) tea.Cmd {
	if a.tooEarly(p) {
		return nil
	}
	if p.role != member && p.tree == nil {
		a.flash(map[role]string{planner: onlyReads, worker: "This thread has no files yet."}[p.role])
		return nil
	}
	if p.tree == nil {
		a.flash(p.Name + " works in your folder itself, so its changes are already there.")
		return nil
	}
	if p.busy() {
		a.flash(p.Name + " is still working. Wait until it is done, or stop it.")
		return nil
	}
	t := *p.tree
	d := a.look(p, "Put "+p.Name+"'s changes into "+textsafe.Line(config.Short(t.Root))+"?")
	return a.errands.do(func() tea.Msg {
		c, err := t.Changes()
		return changesMsg{d, p, t, c, t.Missing(c.Files), cutOffs(t.Root, t.Root, t.Path), err}
	})
}

const onlyReads = "The orchestrator only reads and plans, so it has no changes of its own."

// tooEarly reports, and says, that a tile's copy is still being made.
func (a *App) tooEarly(p *pane) bool {
	if p.state == waiting {
		a.flash("One moment, the copies are not ready yet.")
	}
	return p.state == waiting
}

func (a *App) onChanges(m changesMsg) {
	p, t := m.p, m.tree
	if m.err != nil {
		a.found(m.d, dialog{body: a.para("The changes could not be read: " + m.err.Error())})
		return
	}
	// What git doesn't track in this project can't be brought back with it.
	var stays []string
	if n := m.change.Ignored; len(n) > 0 {
		stays = append(stays, "git ignores "+names(n)+", so that stays in the copy.")
	}
	if n := m.change.Repos; len(n) > 0 {
		stays = append(stays, names(n)+" is a git repository of its own, so that stays in the copy.")
	}
	if n := m.change.Unread; len(n) > 0 {
		stays = append(stays, names(n)+" can't be read, so that stays in the copy.")
	}
	if len(m.missing) == 0 {
		said := p.Name + " has not changed any files."
		if !m.change.Empty() || m.change.From != t.Base { // or the work of another agent is in both
			said = "What " + p.Name + " changed is already in your folder."
		} else if len(stays) > 0 {
			said = p.Name + " changed nothing that can be put into your folder."
		}
		if len(stays) > 0 {
			stays = append(stays, "The copy is "+textsafe.Line(config.Short(t.Path)))
		}
		a.found(m.d, dialog{body: a.para(append([]string{said}, stays...)...)})
		return
	}
	var went []string // the threads that went on from these files
	for _, x := range a.workers() {
		if x.th.from == p && x.th.begun {
			went = append(went, x.title())
		}
	}
	if len(went) > 0 {
		stays = append(stays, and(went)+" went on from these files. Put that work there instead of this, or after it. The other way round, what was corrected there comes back.")
	}
	pal := palette{a.theme.Text, a.theme.Muted, a.theme.Accent, a.theme.Muted, a.theme.Good, a.theme.Bad, a.theme.Warn}
	a.found(m.d, dialog{
		body: func(w int) []canvas.Line {
			var out []canvas.Line
			if m.cut != "" {
				out = append(plainRows(m.cut, w, canvas.Style{Fg: pal.warn}), nil)
			}
			for _, f := range m.missing {
				st := canvas.Style{Fg: pal.text}
				switch f[0] {
				case 'A':
					st.Fg = pal.good
				case 'D':
					st.Fg = pal.bad
				}
				out = append(out, hard(textsafe.Reveal(f), w, st)...)
			}
			if n := len(m.change.Files) - len(m.missing); n > 0 {
				out = append(out, canvas.Line{{Text: plural(n, "more file") + " already in your folder", Style: canvas.Style{Fg: pal.muted}}})
			}
			if len(stays) > 0 {
				out = append(out, nil)
				for _, s := range stays {
					out = append(out, wrap(canvas.Line{{Text: s, Style: canvas.Style{Fg: pal.warn}}}, w, 0)...)
				}
			}
			out = append(out, nil)
			return append(out, diffRows(string(m.change.Patch), w, 3000, pal, textsafe.Reveal)...)
		},
		items: []choice{
			{label: "Not now"},
			{label: "Put " + plural(len(m.missing), "file") + " there", about: "As edits that are not committed. If any part does not fit, nothing is written.", value: "yes"},
		},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			return a.errands.do(func() tea.Msg {
				k := keptMsg{p: p, n: len(m.missing), tree: t}
				if k.err = worktree.Put(t.Root, m.change); k.err == nil {
					// Exactly what was shown counts as brought back. Whatever
					// the agent wrote since then is still new.
					k.tree, k.after = t.Kept(m.change)
				} else {
					k.cut = cutOffs(t.Root, t.Root)
				}
				return k
			})
		},
	})
}

func (a *App) onKept(m keptMsg) tea.Cmd {
	p := m.p
	if m.err != nil {
		_, half := errors.AsType[worktree.Halfway](m.err)
		c, clash := errors.AsType[*worktree.Conflict](m.err)
		flash := "Nothing was written."
		switch {
		case half:
			flash = "Your folder is not as it was."
			p.fail("This went wrong in the middle, so your folder is not as it was before: " + m.err.Error())
		case clash:
			p.fail("Nothing was written, because " + names(c.Files) + " changed in your folder too, in the same place. " +
				p.Name + "'s version is still in its copy, " + config.Short(m.tree.Path) + ".")
		default:
			p.fail("Nothing was written into your folder: " + m.err.Error())
		}
		a.flash(flash + " See " + p.Name + "'s tile.")
		switch key := a.leaderName() + " "; {
		case m.cut != "":
			p.fail(m.cut + "\nUntil then, don't give " + p.Name + " a fresh copy. Its copy may be the only one that is complete.")
		case clash:
			p.say("Two ways to go on. Hand " + p.Name + "'s work to the agent whose work you kept (" + key + a.keyFor("handoff") +
				"), let it put both together and keep that. Or give " + p.Name + " a fresh copy of your folder (" + key + a.keyFor("fresh") + ") and ask it again.")
		}
		return nil
	}
	p.tree = &m.tree
	s := "Put " + plural(m.n, "file") + " into " + config.Short(m.tree.Root) + ", not committed."
	if m.after != nil {
		s += " The copy could not be marked as kept, so the same files will be offered again: " + m.after.Error()
	}
	p.say(s)
	a.flash(s)
	a.save()
	var cmds []tea.Cmd
	for _, x := range a.panes { // another copy may hold the same work
		cmds = append(cmds, a.count(x))
	}
	return tea.Batch(cmds...)
}

// names lists files for a sentence, not more than a few.
func names(files []string) string {
	var out []string
	for i, f := range files {
		if i == 4 && len(files) > 5 {
			out = append(out, plural(len(files)-i, "more file"))
			break
		}
		out = append(out, textsafe.Line(f))
	}
	return and(out)
}

// countMsg says how many files in an agent's copy are not in the person's
// folder yet.
type countMsg struct {
	p     *pane
	tree  worktree.Tree
	files []string
	err   error
}

// count looks at the copy again, in the background.
func (a *App) count(p *pane) tea.Cmd {
	if p.tree == nil || p.state == waiting {
		return nil
	}
	if p.counting {
		p.countAgain = true
		return nil
	}
	p.counting = true
	t := *p.tree
	return a.errands.do(func() tea.Msg {
		files, err := t.Waiting()
		return countMsg{p, t, files, err}
	})
}

func (a *App) onCount(m countMsg) tea.Cmd {
	p := m.p
	p.counting = false
	if m.err == nil && p.tree != nil && *p.tree == m.tree {
		p.files = len(m.files)
		if p.role == worker {
			p.th.changed = m.files
		}
	}
	if p.countAgain {
		p.countAgain = false
		return a.count(p)
	}
	return nil
}

// A tool's own screen does not say when the agent is done. So its files are
// counted once it has drawn nothing for a while.
const quiet = 3 * time.Second

type quietMsg struct {
	p   *pane
	gen int
}

func (a *App) whenQuiet(p *pane, in time.Duration) tea.Cmd {
	gen := p.gen
	return a.after(in, func() tea.Msg { return quietMsg{p, gen} })
}

func (a *App) onQuiet(m quietMsg) tea.Cmd {
	if m.gen != m.p.gen {
		return nil
	}
	if left := quiet - time.Since(m.p.lastOut); left > 0 {
		return a.whenQuiet(m.p, left)
	}
	m.p.listening = false
	return a.count(m.p)
}
