package ui

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// changesMsg is what an agent did in its copy, asked for by keep.
type changesMsg struct {
	p      *pane
	change worktree.Change
	err    error
}

type keptMsg struct {
	p     *pane
	n     int
	tree  worktree.Tree
	err   error
	after error // the files are in place, but this went wrong afterwards
}

// keep shows what an agent changed in its copy and offers to put it into the
// person's folder.
func (a *App) keep(p *pane) tea.Cmd {
	if p.state == waiting {
		a.flash("One moment, the copies are not ready yet.")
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
	return func() tea.Msg {
		c, err := t.Changes()
		return changesMsg{p, c, err}
	}
}

func (a *App) onChanges(m changesMsg) tea.Cmd {
	p := m.p
	if m.err != nil {
		p.fail("The changes could not be read: " + m.err.Error())
		return nil
	}
	if p.tree == nil {
		return nil
	}
	// What git doesn't track in this project can't be brought back with it.
	var stays []string
	if n := m.change.Ignored; len(n) > 0 {
		stays = append(stays, "git ignores "+names(n)+", so that stays in the copy.")
	}
	if n := m.change.Repos; len(n) > 0 {
		stays = append(stays, names(n)+" is a git repository of its own, so that stays in the copy.")
	}
	path := textsafe.Line(config.Short(p.tree.Path))
	if m.change.Empty() {
		if len(stays) > 0 {
			p.say(p.Name + " changed nothing that can be put into your folder. " + strings.Join(stays, " ") + " The copy is " + path)
			return nil
		}
		a.flash(p.Name + " has not changed any files.")
		return nil
	}
	pal := palette{a.theme.Text, a.theme.Muted, a.theme.Accent, a.theme.Muted, a.theme.Good, a.theme.Bad, a.theme.Warn}
	t := *p.tree
	a.open(&dialog{
		title: "Put " + p.Name + "'s changes into " + textsafe.Line(config.Short(t.Root)) + "?",
		body: func(w int) []canvas.Line {
			var out []canvas.Line
			for _, f := range m.change.Files {
				st := canvas.Style{Fg: pal.text}
				switch f[0] {
				case 'A':
					st.Fg = pal.good
				case 'D':
					st.Fg = pal.bad
				}
				out = append(out, hard(textsafe.Reveal(f), w, st)...)
			}
			if len(stays) > 0 {
				out = append(out, nil)
				for _, s := range append(stays, "The copy is "+path) {
					out = append(out, wrap(canvas.Line{{Text: s, Style: canvas.Style{Fg: pal.warn}}}, w, 0)...)
				}
			}
			out = append(out, nil)
			return append(out, diffRows(string(m.change.Patch), w, 3000, pal, textsafe.Clean)...)
		},
		items: []choice{
			{label: "Put " + plural(len(m.change.Files), "file") + " there", about: "As edits that are not committed. If any part does not fit, nothing is written.", value: "yes"},
			{label: "Not now"},
		},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			return a.errands.do(func() tea.Msg {
				k := keptMsg{p: p, n: len(m.change.Files), tree: t}
				if k.err = worktree.Put(t.Root, m.change); k.err == nil {
					// Exactly what was shown counts as brought back. Whatever
					// the agent wrote since then is still new.
					k.tree, k.after = t.Kept(m.change)
				}
				return k
			})
		},
	})
	return nil
}

func (a *App) onKept(m keptMsg) tea.Cmd {
	p := m.p
	if m.err != nil {
		a.flash("Nothing was written. See " + p.Name + "'s tile.")
		var c *worktree.Conflict
		if !errors.As(m.err, &c) {
			p.fail("Nothing was written into your folder. " + m.err.Error())
			return nil
		}
		p.fail("Nothing was written, because " + names(c.Files) + " changed in your folder too, in the same place. " +
			p.Name + "'s version is still in its copy, " + config.Short(m.tree.Path) + ".")
		key := a.leaderName() + " "
		p.say("Two ways to go on. Hand " + p.Name + "'s work to the agent whose work you kept (" + key + a.keyFor("handoff") +
			"), let it put both together and keep that. Or give " + p.Name + " a fresh copy of your folder (" + key + a.keyFor("fresh") + ") and ask it again.")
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
	files int
}

// count looks at the copy again, in the background.
func (a *App) count(p *pane) tea.Cmd {
	if p.tree == nil {
		return nil
	}
	if p.counting {
		p.countAgain = true
		return nil
	}
	p.counting = true
	t := *p.tree
	return func() tea.Msg {
		c, _ := t.Changes()
		n := 0
		for _, f := range c.Files {
			// Work that was handed over can be in the folder already.
			if _, path, _ := strings.Cut(f, " "); !same(filepath.Join(t.Root, path), filepath.Join(t.Path, path)) {
				n++
			}
		}
		return countMsg{p, t, n}
	}
}

// same reports whether two files hold the same, or are both not there.
func same(a, b string) bool {
	x, errA := os.Lstat(a)
	y, errB := os.Lstat(b)
	if errA != nil || errB != nil {
		return errors.Is(errA, os.ErrNotExist) && errors.Is(errB, os.ErrNotExist)
	}
	if !x.Mode().IsRegular() || !y.Mode().IsRegular() || x.Size() != y.Size() {
		return false
	}
	c, errA := os.ReadFile(a)
	d, errB := os.ReadFile(b)
	return errA == nil && errB == nil && bytes.Equal(c, d)
}

func (a *App) onCount(m countMsg) tea.Cmd {
	p := m.p
	p.counting = false
	if p.tree != nil && *p.tree == m.tree {
		p.files = m.files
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
