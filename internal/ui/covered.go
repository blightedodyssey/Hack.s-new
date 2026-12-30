package ui

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
)

// The person's yes to a plan also covers the helpers changing files in their
// own copy. Commands still ask. So does a change to a file that sets up a tool,
// or that such a file runs: with it a helper could let itself run commands.

// covers is said on the card that asks for that yes.
const covers = "A yes also lets them change files in their own copies without asking. Commands still ask."

// coveredMsg says whether the files of a request are ones that the yes covers.
type coveredMsg struct {
	p         *pane
	gen, turn int
	e         provider.Approval
	yes       bool
}

// mayCover reports whether the person's yes can count for this request: it only
// changes files, and it comes from a helper at work on its thread, in a copy of
// its own.
func (a *App) mayCover(p *pane, e *provider.Approval) bool {
	n := a.number(p.who)
	return a.leads() && n > 0 && p.tree != nil && !p.direct && len(e.Files) > 0 && !e.OnlyNo &&
		p.turn != 0 && p.halted != p.turn && !p.halting && a.crew.State(n) == crew.Working
}

// lookAtFiles looks where the files really are, which is not done while the window
// waits.
func (a *App) lookAtFiles(p *pane, e provider.Approval) tea.Cmd {
	if p.checking == nil {
		p.checking = map[string]bool{}
	}
	p.checking[e.ID] = true
	m := coveredMsg{p: p, gen: p.gen, turn: p.turn, e: e}
	root, dir := p.tree.Path, p.dir
	return a.errands.do(func() tea.Msg {
		m.yes = own(root, dir, m.e.Files)
		return m
	})
}

// onCovered says yes, or asks the person after all.
func (a *App) onCovered(m coveredMsg) tea.Cmd {
	p := m.p
	if p.gen != m.gen || !p.checking[m.e.ID] {
		return nil // the tool has taken it back
	}
	delete(p.checking, m.e.ID)
	s := p.sess
	if !m.yes || s == nil || p.turn != m.turn || !a.mayCover(p, &m.e) {
		return a.asked(p, &ask{id: m.e.ID, approval: &m.e})
	}
	p.say("Your yes to the plan covers this: " + textsafe.Line(strings.Join(m.e.Files, ", ")))
	id := m.e.ID
	return refusal(p, "It did not get the yes: ", func() error { return s.Approve(id, provider.Allow) })
}

// own reports whether each of these files is one inside the copy at root, and
// none of those that decide what runs. dir is where the tool works. What can't
// be told is a no.
func own(root, dir string, files []string) bool {
	list, err := toolfiles.Look(root)
	if err != nil {
		return false
	}
	for _, f := range files {
		full := f
		if !filepath.IsAbs(f) {
			full = dir + "/" + f // not cleaned: ".." after a link means another folder
		}
		name, remark, warning := provider.CheckPath(root, full)
		if f == "" || remark != "" || warning != "" || filepath.IsAbs(name) {
			return false
		}
		real := filepath.ToSlash(strings.TrimPrefix(name, "./"))
		names := []string{real}
		if rel, err := filepath.Rel(root, filepath.Clean(full)); err == nil {
			names = append(names, filepath.ToSlash(rel)) // a link can be called what counts
		}
		for _, n := range names {
			if n == "." || decides(root, n, list) {
				return false
			}
		}
	}
	return true
}

// decides reports whether a file of a copy, by its name from the top, is one
// that decides what runs.
func decides(root, name string, list []toolfiles.File) bool {
	for part := range strings.SplitSeq(name, "/") {
		if strings.EqualFold(strings.TrimRight(part, ". "), ".git") {
			return true
		}
	}
	if len(toolfiles.Named([]string{name})) > 0 {
		return true
	}
	is, _ := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
	return slices.ContainsFunc(list, func(f toolfiles.File) bool {
		at := filepath.Join(root, filepath.FromSlash(f.Name))
		if other, err := os.Stat(at); err == nil && is != nil && os.SameFile(is, other) || strings.EqualFold(f.Name, name) {
			return true
		}
		// Also a script that is named and not there yet.
		text, _ := os.ReadFile(at)
		return slices.ContainsFunc(toolfiles.Scripts(f.Name, text), func(s string) bool {
			if path.Base(s) == toolfiles.AllGo {
				return path.Ext(name) == ".go" && strings.EqualFold(path.Dir(s), path.Dir(name))
			}
			return strings.EqualFold(s, name)
		})
	})
}
