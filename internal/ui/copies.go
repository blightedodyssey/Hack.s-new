package ui

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
	panes []*pane // that it is about
	there map[*pane]place
	again map[*pane]worktree.Tree // the folder is gone, but not all of the work
	new   map[*pane]worktree.Tree
	about map[*pane]string // why one agent can't have a copy
	stays map[*pane]bool   // goes on in the person's folder
	had   bool             // the session had copies before
	root  string           // the top folder of the project
	first firstCommit
	err   error // no copies can be made
}

// copiesMsg says where each agent works.
type copiesMsg struct {
	panes     []*pane // that it is about
	there     map[*pane]place
	recreated map[*pane]bool   // replaced an earlier copy without undo history
	about     map[*pane]string // what became of single copies
	stays     map[*pane]bool
	had       bool
	lack      lack
	root      string
	first     firstCommit
	err       error
	asked     bool // about the first commit, and it was a no
}

// firstCommit is what the person is told before it is made.
type firstCommit struct {
	files []worktree.File // that the copies would get
	below bool            // the folder that was opened is inside the project
}

// lack is what the copies don't have, or not as it is in the project: git
// projects of their own, and folders that can't be read.
type lack struct {
	repos, unread []string
	err           error
}

func lackOf(root string) (l lack) {
	l.repos, l.unread, l.err = worktree.NotCopied(root)
	return l
}

// sayLack tells the person, in this tile, because the agents don't know it.
func (a *App) sayLack(p *pane, l lack) {
	for _, x := range []struct {
		why  string
		dirs []string
	}{
		{"Empty or missing in the agents' copies, because they are git projects: ", l.repos},
		{"Old or missing in the agents' copies, because they can't be read: ", l.unread},
	} {
		n := len(x.dirs)
		if n == 0 {
			continue
		}
		names := textsafe.Line(strings.Join(x.dirs[:min(n, 3)], ", "))
		if n > 3 {
			names += " and " + strconv.Itoa(n-3) + " more"
		}
		a.inform(p, x.why+names, false)
	}
	if l.err != nil {
		a.inform(p, "Folders can be missing in the agents' copies: "+sentence(l.err), false)
	}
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
			again: map[*pane]worktree.Tree{}, new: map[*pane]worktree.Tree{}, about: map[*pane]string{},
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
		root, m.err = worktree.Root(dir)
		if root != "" && root != dir && worktree.Ignored(root, dir) {
			m.err = errIgnored // a commit would not help
		} else if m.err == nil || errors.Is(m.err, worktree.ErrNoCommit) {
			if worktree.TakesHome(root) {
				m.err = worktree.ErrHome
			}
		}
		if errors.Is(m.err, worktree.ErrNoCommit) {
			real, err := filepath.EvalSymlinks(dir)
			m.first.below = err == nil && real != root
			if m.first.files, err = worktree.GoesIn(root); err != nil {
				m.err = err
			}
		}
		if m.err != nil {
			m.root = root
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
		return a.onCopies(copiesMsg{panes: m.panes, there: m.there, about: m.about, stays: m.stays, had: m.had, root: m.root, first: m.first, err: m.err})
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
				out.lack = lackOf(t.Root)
				break
			}
		}
		return out
	})
}

// onCopies prepares the tiles that have a copy. The others would share the
// person's folder. When that is how the project is, the first one can start
// there. When copying failed, or worked the last time, none does, because the
// person counts on copies. Such a tile is held until the person says yes to
// that in a box. Enter alone is not a yes: it can end a sentence for the agent.
func (a *App) onCopies(m copiesMsg) tea.Cmd {
	if errors.Is(m.err, worktree.ErrNoCommit) && !m.asked {
		if a.dialog != nil {
			a.unplanned = append(a.unplanned, m.panes...)
			return nil
		}
		return a.offerCommit(m)
	}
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
		cmds = append(cmds, a.prepared(p), a.count(p))
	}
	a.sayLack(a.reader(), m.lack)
	why, later, plain := "", "", true
	switch {
	case m.err == nil:
	case errors.Is(m.err, worktree.ErrNoRepo):
		why = "This is not a git project, so there are no copies."
	case errors.Is(m.err, worktree.ErrNoCommit):
		why = "This git project has no commit yet, so there are no copies."
		later = " After the first commit, Enter gives this one its own copy."
	case errors.Is(m.err, worktree.ErrNewBranch):
		why = "This branch has no commit yet, so there are no copies."
		later = " After its first commit, Enter gives this one its own copy."
	case errors.Is(m.err, worktree.ErrHome):
		why = "Your whole home folder is one git project, so there are no copies: each could have all of it, also your keys."
		if !worktree.TakesHome(a.dir) { // git init in the home folder would not help
			why += " git init in this folder makes it a project of its own."
		}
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
		case p.needsCopy():
			a.hold(p, strings.TrimSpace(cmp.Or(m.about[p], why)+" "+p.onlyCopy()), false)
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
	return t.Tree == nil && (t.Used || t.ID != "") && !p.lost && !p.needsCopy()
}

// needsCopy reports whether a tile may only start in a copy of its own, also
// with copies switched off.
func (p *pane) needsCopy() bool { return (p.Locked || p.fighter || p.nightly) && !p.cli }

// onlyCopy says why.
func (p *pane) onlyCopy() string {
	if p.fighter {
		return onlyCopyIn
	}
	if p.nightly {
		return "A job of a Night shift works only in a copy of its own, so that nothing goes into your folder overnight."
	}
	return "Border-line can't make " + p.Name + " ask before it writes, so it only starts in a copy of its own."
}

// hadCopy reports whether an agent has a copy, or had one that is not used now.
func (p *pane) hadCopy() bool { return p.tree != nil || p.old != nil || p.lost }

// offerCommit asks whether Border-line should make the first commit of a project,
// because git makes no copies without one, and not everybody knows git. Nothing
// starts before the answer.
func (a *App) offerCommit(m copiesMsg) tea.Cmd {
	no := func() tea.Cmd {
		m.asked = true
		return a.onCopies(m)
	}
	text := []string{"Each agent can have its own copy of your files, so that they don't get in each other's way. git makes such copies only when a project has a commit, and " + textsafe.Line(config.Short(m.root)) + " has none yet."}
	if m.first.below {
		text = append(text, "That is more than the folder you opened: the copies get all of that project.")
	}
	text = append(text, "", "Border-line can make an empty one. Your files stay as they are and are not in it. The copies get all that git does not ignore, also a .env. What should stay out has to be in .gitignore first.", "")
	a.open(&dialog{
		title: "Make the first commit of this project?",
		first: "This project has no commit yet",
		body:  a.para(append(text, whatGoesIn(m.first.files)...)...),
		items: []choice{
			{label: "Not now", about: "Then at most one agent works directly in your folder."},
			{label: "Make an empty first commit", about: "Then the agents get copies.", value: "yes", read: true},
		},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return no()
			}
			return a.errands.do(func() tea.Msg { return begunMsg{m, worktree.Begin(m.root)} })
		},
		cancel: no,
		from:   a.clock().Add(answer.Pause),
	})
	return nil
}

// secretName is how files, or the folders they are in, are often called when
// they hold a password or a key.
var secretName = regexp.MustCompile(`(?i)(^|/)(\.env|\.netrc|\.npmrc|id_(rsa|ecdsa|ed25519))[^/]*$|\.(pem|key|p12|pfx)$|(secret|credential|password)`)

// whatGoesIn says what the copies would get: the names to look at first, then
// the folders and files at the top, the largest first.
func whatGoesIn(files []worktree.File) []string {
	if len(files) == 0 {
		return []string{"There are no files in it yet."}
	}
	type top struct {
		name string
		n    int
		size int64
	}
	var list []top
	var keys []string
	var total int64
	at := map[string]int{}
	for _, f := range files {
		total += f.Size
		if secretName.MatchString(f.Path) {
			keys = append(keys, textsafe.Line(f.Path))
		}
		name, _, folder := strings.Cut(f.Path, "/")
		if folder {
			name += "/"
		}
		i, ok := at[name]
		if !ok {
			i, at[name] = len(list), len(list)
			list = append(list, top{name: name})
		}
		list[i].n++
		list[i].size += f.Size
	}
	slices.SortStableFunc(list, func(x, y top) int { return cmp.Compare(y.size, x.size) })
	var out []string
	if n := len(keys); n > 0 {
		names := strings.Join(keys[:min(n, 10)], ", ")
		if n > 10 {
			names += " and " + strconv.Itoa(n-10) + " more"
		}
		out = append(out, "These names often hold passwords or keys: "+names, "")
	}
	out = append(out, "The copies would get "+plural(len(files), "file")+", "+amount(total)+":")
	for _, x := range list[:min(len(list), 40)] {
		about := amount(x.size)
		if strings.HasSuffix(x.name, "/") {
			about = plural(x.n, "file") + ", " + about
		}
		out = append(out, textsafe.Line(x.name)+"  "+about)
	}
	if n := len(list) - 40; n > 0 {
		out = append(out, "and "+strconv.Itoa(n)+" more, none of them larger")
	}
	return out
}

// amount is a size in words that are quick to compare.
func amount(n int64) string {
	switch {
	case n < 1<<10:
		return strconv.FormatInt(n, 10) + " B"
	case n < 1<<20:
		return strconv.FormatInt(n>>10, 10) + " KB"
	case n < 1<<30:
		return strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64) + " MB"
	}
	return strconv.FormatFloat(float64(n)/(1<<30), 'f', 1, 64) + " GB"
}

// planLate goes on with the tiles whose question had to wait for another box.
func (a *App) planLate() tea.Cmd {
	if a.dialog != nil || len(a.unplanned) == 0 {
		return nil
	}
	panes := a.unplanned
	a.unplanned = nil
	return a.planCopies(panes...) // the commit can be there by now
}

// begunMsg says that the first commit is there, or why not.
type begunMsg struct {
	copies copiesMsg // what was known before
	err    error
}

func (a *App) onBegun(m begunMsg) tea.Cmd {
	if m.err == nil {
		return a.planCopies(m.copies.panes...)
	}
	// No agent starts by itself now, also not one whose conversation is in the
	// folder. What git said must not read as a reason that lets one, so it is
	// not wrapped.
	m.copies.err = fmt.Errorf("the first commit did not work: %v", m.err)
	m.copies.stays = nil
	return a.onCopies(m.copies)
}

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
			p.direct, p.requested = true, true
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
	p    *pane
	at   place
	lack lack
	err  error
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
			p.requested = p.state != asleep
			t, was, dir, id := *p.tree, p.dir, a.dir, a.sess.ID
			stop := a.stop(p)
			// Until the new copy is there, nothing may be kept or taken back.
			// It would be noted for the old one, and be lost with it.
			p.loading()
			p.state = waiting
			return tea.Sequence(stop, a.errands.do(func() tea.Msg {
				out := freshMsg{p: p, at: place{t, was}}
				// A new copy, so the same holds as for the first ones.
				if worktree.TakesHome(t.Root) {
					out.err = worktree.ErrHome
					return out
				}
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
					out.lack = lackOf(t.Root)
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
			a.explain(p, "Nothing was deleted.", "Nothing was deleted, because the copy changed after you were asked. It now holds "+now.Error()+". To look again, press "+a.leaderName()+" "+a.keyFor("fresh")+".", "", false)
		} else {
			a.explain(p, "There is no fresh copy.", "There is no fresh copy: "+m.err.Error(), "", false)
		}
		if !m.at.tree.Exists() {
			then := "It would work directly in your folder."
			if p.needsCopy() {
				then = p.onlyCopy()
			}
			a.hold(p, "Its copy could not be made. "+then, false)
			p.old, p.tree, p.dir = p.tree, nil, a.dir
			return nil
		}
	} else {
		p.tree, p.dir, p.files = &m.at.tree, m.at.dir, 0
		a.dropUndoOffer(p)
		a.mention(p, p.Name+" has a fresh copy of your folder.")
		a.sayLack(p, m.lack)
	}
	a.save()
	return a.prepared(p)
}

// dropUndoOffer removes the stale undo hint from past keep notices in a tile's
// log once its copy can no longer undo them.
func (a *App) dropUndoOffer(p *pane) {
	for _, e := range p.log {
		if e.Kind == "notice" {
			if next := stripUndoOffer(e.Text); next != e.Text {
				e.Text = next
				e.w = 0
			}
		}
	}
}

func stripUndoOffer(text string) string {
	if head, tail, ok := strings.Cut(text, ", not committed. "); ok && strings.HasSuffix(tail, " takes that back out.") {
		return head + ", not committed."
	}
	return text
}
