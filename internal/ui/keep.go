package ui

import (
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/showdown"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// changesMsg is what an agent did in its copy, asked for by keep.
type changesMsg struct {
	d       *dialog
	p       *pane
	tree    worktree.Tree
	change  worktree.Change
	sub     string   // see startsIn
	missing []string // of its files, in the person's folder
	goes    worktree.Change
	hidden  []string // see worktree.Change.Fitting
	cut     string   // see cutOffs
	tools   setUp    // what needs a yes of its own
	rest    []byte   // the patch of everything else
	err     error
}

type keptMsg struct {
	p    *pane
	kept worktree.Kept
	cut  string // see cutOffs, when there is an err
	err  error
	// agreed are the files that set up a tool and came with a yes.
	agreed []toolfiles.File
	some   bool // without what sets up a tool
}

// still reports whether an agent's copy counts from where it did when the
// person was asked, and no files are on their way right now. A yes only holds
// for what was shown.
func (a *App) still(p *pane, t worktree.Tree) bool {
	if a.moving() {
		return false
	}
	if p.tree != nil && *p.tree == t {
		return true
	}
	a.flash(meanwhile)
	return false
}

// halfway is moving for what waits by itself until that is over.
func (a *App) halfway() bool {
	return slices.ContainsFunc(a.everyone(), func(p *pane) bool { return p.moving })
}

// moving reports whether files are on their way into or out of the person's
// folder or a copy, and says so. Only one of these runs at a time, also for
// different agents: what one of them does can decide what counts as kept for
// another.
func (a *App) moving() bool {
	on := a.unsettled()
	if on {
		a.flash(onTheWay)
	}
	return on
}

// unsettled is moving without a word.
func (a *App) unsettled() bool {
	return a.halfway() || slices.ContainsFunc(a.panes, func(p *pane) bool { return p.state == waiting })
}

const (
	meanwhile = "Something changed meanwhile. Look at it again."
	onTheWay  = "One moment, files are still on their way."
)

// explain puts what went wrong with an agent's work into its tile, with how to
// go on, and a short version into the line at the bottom. When whyLast is true
// (a file clash), the error comes last so the clashing file stays in sight in
// short tiles; otherwise next comes last so recovery commands stay in sight.
// While the tile shows the agent's own CLI, its text can't be seen, so there
// it is a box.
func (a *App) explain(p *pane, short, why, next string, whyLast bool) {
	if whyLast && next != "" {
		p.say(next)
		p.fail(why)
	} else {
		p.fail(why)
		if next != "" {
			p.say(next)
		}
	}
	switch {
	case !p.cli:
		a.flash(short + " See " + p.Name + "'s tile.")
	case a.dialog != nil:
		a.flash(why)
	default:
		a.open(&dialog{
			title: p.Name + ": " + short,
			body:  a.para(strings.TrimSpace(why + "\n\n" + next)),
			items: []choice{{label: "Close"}},
			from:  a.clock().Add(answer.Pause), // an Enter can be on its way to the CLI
		})
	}
}

// keep shows what an agent changed in its copy and offers to put it into the
// person's folder.
func (a *App) keep(p *pane) tea.Cmd {
	if a.rolling(p) || a.bringsSnow(p) {
		a.flash("Snowball builds nothing, so nothing goes into your folder from here.")
		return nil
	}
	if a.mustAsk(p) {
		a.flash("Nothing goes into your folder from here as long as the plan is grilled.")
		return nil
	}
	if a.tooEarly(p) || a.moving() || a.noCopy(p, "so its changes are already there.") {
		return nil
	}
	if p.busy() {
		a.flash(p.inTheMiddle("Wait until it is done, or stop it."))
		return nil
	}
	t := *p.tree
	sub := p.startsIn()
	d := a.look(p, "Put "+p.Name+"'s changes into "+textsafe.Line(config.Short(t.Root))+"?")
	return a.errands.do(func() tea.Msg {
		m := changesMsg{d: d, p: p, tree: t, sub: sub, cut: cutOffs(t.Root, t.Root, t.Path)}
		if m.change, m.err = t.Changes(); m.err == nil {
			m.change, m.hidden, m.err = m.change.Fitting(t.Root)
		}
		if m.err == nil {
			m.missing = t.Missing(m.change.Files)
			m.goes, m.err = m.change.Into(t.Root)
		}
		if m.err == nil {
			m.tools, m.rest, m.err = apart(m.change, m.goes, t.Root, sub)
		}
		return m
	})
}

// tooEarly reports, and says, that a tile's copy is still being made.
func (a *App) tooEarly(p *pane) bool {
	if p.state == waiting {
		a.flash("One moment, the copies are not ready yet.")
	}
	return p.state == waiting
}

// noCopy reports, and says, that an agent doesn't work in a copy. so is what
// follows for one that works in the person's folder, and never had one.
func (a *App) noCopy(p *pane, so string) bool {
	switch {
	case p.tree != nil:
		return false
	case p.state == held:
		a.flash(p.Name + " has not started yet. Press Enter in its tile first.")
	case p.old != nil:
		a.flash(p.Name + " works in your folder itself now. What is only in its earlier copy stays there.")
	default:
		a.flash(p.Name + " works in your folder itself, " + so)
	}
	return true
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
	if n := pathsOf(m.hidden, 'D'); len(n) > 0 {
		stays = append(stays, p.Name+" deleted "+names(n)+". Your folder leaves that out (sparse checkout), but the project still has it. Only git can delete it there: git rm --sparse")
	}
	if n := pathsOf(m.hidden, 'A', 'M', 'T'); len(n) > 0 {
		stays = append(stays, "Until then "+names(n)+" stays in the copy, because it takes the place of that.")
	}
	if n := m.change.Links; len(n) > 0 {
		stays = append(stays, p.Name+" "+submodules(n)+". Submodules stay as they are in your folder, also when .gitmodules changes. Do that part yourself with git.")
	}
	if len(m.missing) == 0 {
		said := p.Name + " has nothing new for your folder."
		if !m.change.Empty() {
			said = "What " + p.Name + " changed is already in your folder."
		} else if len(stays) > 0 {
			said = p.Name + " changed nothing that can be put into your folder."
		}
		if len(stays) > 0 {
			stays = append(stays, "The copy is "+textsafe.Line(config.Short(t.Path)))
		}
		say := dialog{body: a.para(append([]string{said}, stays...)...)}
		if s, ok := a.sideOf(p); ok && a.duel.fight.Stage == showdown.Keeping && s == a.duel.fight.Winner {
			say.items, say.pick = a.nothingWon(p)
		}
		a.found(m.d, say)
		return
	}
	stays = append(moved(m.goes), stays...)
	const how = "As edits that are not committed. "
	tools := toolNames(m.tools.files)
	others := slices.DeleteFunc(slices.Clone(m.missing), func(f string) bool { return slices.Contains(tools, f[2:]) })
	items := []choice{{label: "Not now"}}
	if n := len(others); n > 0 && len(tools) > 0 {
		items = append(items, choice{label: "Put " + plural(n, "file") + " there, without what sets up a tool", about: how + orNothing, value: "some", read: true})
	}
	all := choice{label: "Put " + plural(len(m.missing), "file") + " there", about: how + orNothing, value: "yes", read: true}
	if len(tools) > 0 {
		all.label += ", also what sets up a tool"
	}
	items = append(items, all)
	if tooLong(m.tools.patch) {
		items = items[:len(items)-1]
		stays = append(stays, "What sets up a tool is too long to be shown here, so Border-line can't put it there. Copy it yourself after you have read it.")
	}
	a.found(m.d, dialog{
		body: a.listed(listing{
			cut: m.cut, files: m.missing, already: len(m.change.Files) - len(m.missing),
			tools: m.tools, notes: stays, careful: true, patch: m.rest, path: t.Path,
		}),
		items: items,
		pick: func(c choice) tea.Cmd {
			if c.value == "" || !a.still(p, t) {
				return nil
			}
			p.moving = true
			p.keeping = true
			dir, look, trust := a.dir, a.newFiles(a.dir), a.trust
			return a.errands.do(func() tea.Msg {
				change, yes := m.change, m.tools.files
				if c.value == "some" {
					yes = nil
					var err error
					if change, err = change.Without(tools); err != nil {
						return keptMsg{p: p, kept: worktree.Kept{Tree: t}, err: err}
					}
				}
				var went worktree.Change
				asked := onlyTold(m.goes, onlyAsked(yes, t.Root, m.sub))
				k, err := t.Keep(change, func(c worktree.Change) error { went = c; return asked(c) })
				if err != nil {
					return keptMsg{p: p, kept: k, cut: cutOffs(t.Root, t.Root), err: err}
				}
				agreed := a.comeWith(trust, went, toolNames(yes), t.Root, dir, look)
				return keptMsg{p: p, kept: k, agreed: agreed, some: c.value == "some"}
			})
		},
	})
}

// moved says where a change takes what the person has changed, see worktree.Change.
func moved(goes worktree.Change) []string {
	if len(goes.MovedFrom) == 0 {
		return nil
	}
	return []string{"What you changed in " + names(goes.MovedFrom) + " goes into " + names(goes.MovedTo) + "."}
}

// onlyTold lets a change go ahead if it takes nothing of the person's to another
// file than the box has said, which showed goes.
func onlyTold(goes worktree.Change, then func(worktree.Change) error) func(worktree.Change) error {
	return func(c worktree.Change) error {
		said := func(now, shown []string) bool {
			return !slices.ContainsFunc(now, func(p string) bool { return !slices.Contains(shown, p) })
		}
		if !said(c.MovedFrom, goes.MovedFrom) || !said(c.MovedTo, goes.MovedTo) {
			return errors.New("what you changed would now go into another file, which you have not been told. Look at it again")
		}
		return then(c)
	}
}

// pathsOf returns the files of a list as in worktree.Change that have one of these letters,
// without it.
func pathsOf(files []string, letters ...byte) (paths []string) {
	for _, f := range files {
		if slices.Contains(letters, f[0]) {
			paths = append(paths, f[2:])
		}
	}
	return paths
}

// submodules says what an agent did to them.
func submodules(links []string) string {
	var all []string
	if n := pathsOf(links, 'D'); len(n) > 0 {
		all = append(all, "took out the submodule "+names(n))
	}
	if n := pathsOf(links, 'A'); len(n) > 0 {
		all = append(all, "added the submodule "+names(n))
	}
	if n := pathsOf(links, 'M', 'T'); len(n) > 0 {
		all = append(all, "changed the submodule "+names(n))
	}
	return and(all)
}

const orNothing = "If any part does not fit, nothing is written."

// listing is a change as a dialog shows it.
type listing struct {
	cut     string   // see cutOffs
	files   []string // as in worktree.Change
	already int      // how many more are in the person's folder
	tools   setUp    // what sets up a tool, for a yes that needs all of it
	notes   []string // what else there is to know
	careful bool     // the notes are about something that can go wrong
	patch   []byte   // of everything else
	path    string   // where all of it can be read
}

// maxPatch is how many rows of changed lines a dialog shows. All of them have
// to be on the screen before a yes, so without it nobody could keep a generated
// file of a hundred thousand lines.
const maxPatch = 3000

// colors are for the lines of a change in a dialog.
func (a *App) colors() palette {
	return palette{a.theme.Text, a.theme.Muted, a.theme.Accent, a.theme.Muted, a.theme.Good, a.theme.Bad, a.theme.Warn}
}

func (a *App) listed(l listing) func(w int) []canvas.Line {
	return func(w int) []canvas.Line {
		pal := a.colors() // as they are when this is drawn
		note := canvas.Style{Fg: pal.muted}
		if l.careful {
			note.Fg = pal.warn
		}
		var out []canvas.Line
		if l.cut != "" {
			out = append(plainRows(l.cut, w, canvas.Style{Fg: pal.warn}), nil)
		}
		for _, f := range l.files {
			st := canvas.Style{Fg: pal.text}
			switch f[0] {
			case 'A':
				st.Fg = pal.good
			case 'D':
				st.Fg = pal.bad
			}
			out = append(out, hard(revealName(f), w, st)...)
		}
		if l.already > 0 {
			out = append(out, canvas.Line{{Text: plural(l.already, "more file") + " already in your folder", Style: canvas.Style{Fg: pal.muted}}})
		}
		if len(l.tools.files) > 0 {
			out = append(out, nil)
			out = append(out, wrap(canvas.Line{{Text: byItself, Style: canvas.Style{Fg: pal.warn}}}, w, 0)...)
			out = append(out, a.aboutTools(l.tools.files)(w)...)
		}
		if len(l.notes) > 0 {
			out = append(out, nil)
		}
		for _, n := range l.notes {
			out = append(out, wrap(canvas.Line{{Text: n, Style: note}}, w, 0)...)
		}
		out = append(out, nil)
		rest := "The files are in " + textsafe.Line(config.Short(l.path)) + "."
		out = append(out, toolRows(l.tools.patch, w, rest, pal)...)
		return append(out, patchRows(string(l.patch), w, maxPatch, rest, pal)...)
	}
}

func (a *App) onKept(m keptMsg) tea.Cmd {
	p := m.p
	p.moving = false
	p.keeping = false
	if m.err == nil {
		p.tree = &m.kept.Tree
		said := a.moved(p, a.kept(m), m.kept.Tree.Root)
		if m := a.play(); m != nil {
			said = tea.Batch(said, m.kept(p))
		}
		if len(m.agreed) > 0 {
			return tea.Batch(a.alsoAgree(a.dir, m.agreed, nil), said)
		}
		return said
	}
	next := onlyCopy(p, m.cut)
	_, clash := errors.AsType[*worktree.Conflict](m.err)
	if clash && m.cut == "" {
		key := a.leaderName() + " "
		next = "Two ways to go on. If another agent made that change, hand it " + p.Name + "'s work (" + key + a.keyFor("handoff") +
			") and keep what it puts together. If you made it, merge the two by hand from the copy."
	}
	a.explain(p, unwritten(m.err), a.kept(m), next, clash && m.cut == "")
	return nil
}

// kept says what came of a keep.
func (a *App) kept(m keptMsg) string {
	if m.err != nil {
		return whyNot(m.err, " also changed in your folder, in the same place. "+
			m.p.Name+"'s version is still in its copy, "+config.Short(m.kept.Tree.Path)+".")
	}
	s := "Put " + plural(m.kept.Files, "file") + " into " + config.Short(m.kept.Tree.Root) + ", not committed."
	switch {
	case m.kept.After != nil:
		return s + " The copy could not be marked as kept, so the same files will be offered again: " + m.kept.After.Error()
	case m.kept.Files == 0 && m.some:
		return "Nothing was written. The rest is in your folder already, or can't be there without what sets up a tool."
	case m.kept.Files == 0:
		return "Your folder already had all of that, so nothing was written."
	}
	return s + " " + a.leaderName() + " " + a.keyFor("undo") + " takes that back out."
}

// unwritten says in a few words that changes did not get into the person's
// folder, or out of it.
func unwritten(err error) string {
	if _, half := errors.AsType[worktree.Halfway](err); half {
		return "Your folder is not as it was."
	}
	return "Nothing was written."
}

// whyNot says all of it. For files that don't fit, the caller says why.
func whyNot(err error, clash string) string {
	if c, ok := errors.AsType[*worktree.Conflict](err); ok {
		return "Nothing was written, because " + names(c.Files) + clash
	}
	if _, half := errors.AsType[worktree.Halfway](err); half {
		return "This went wrong in the middle, so your folder is not as it was before: " + sentence(err)
	}
	return "Nothing was written into your folder: " + sentence(err)
}

func sentence(err error) string { return strings.TrimSuffix(err.Error(), ".") + "." }

// onlyCopy says how to go on when some files are half changed, see cutOffs.
func onlyCopy(p *pane, cut string) string {
	if cut == "" {
		return ""
	}
	return beforeCommand(cut, "Until then, don't give "+p.Name+" a fresh copy. Its copy may be the only one that is complete.")
}

// moved says what came of a change to the person's folder. The key that takes it
// back is at the end, so in a narrow window the line at the bottom has no path.
func (a *App) moved(p *pane, s, root string) tea.Cmd {
	p.say(s)
	if canvas.Width(s) > a.lay.hint.W {
		s = strings.Replace(s, config.Short(root), "your folder", 1)
	}
	a.flash(s)
	return a.recount()
}

// recount saves where the copies count from, and looks at all of them again.
// Another one can hold the same work.
func (a *App) recount() tea.Cmd {
	a.save()
	var cmds []tea.Cmd
	for _, x := range a.everyone() {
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
		return countMsg{p, t, len(files), err}
	})
}

func (a *App) onCount(m countMsg) tea.Cmd {
	p := m.p
	p.counting = false
	if m.err == nil && p.tree != nil && *p.tree == m.tree {
		p.files = m.files
	}
	if p.countAgain {
		p.countAgain = false
		return a.count(p)
	}
	return nil
}

// Not every tool says in its own screen when the agent is done. So its files
// are also counted once it has drawn nothing for a while.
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
