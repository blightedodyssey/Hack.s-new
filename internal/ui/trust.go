package ui

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// A yes to a folder covers what the person saw then. So the files that set up
// the tools are looked at again before a tool starts and before it gets a
// prompt: they can come with an update, or from an agent.

const (
	yesAll     = "yes"
	yesLimited = "limited"
)

// without says what else is different when a project's programs must not run.
func (a *App) without() string {
	s := "Claude Code and Codex then also don't read its CLAUDE.md, AGENTS.md, skills and helpers."
	var not []string
	add := func(ag agents.Agent) {
		if goesBy(ag, a.dir) != "" && !slices.Contains(not, ag.Name) {
			not = append(not, ag.Name)
		}
	}
	for _, p := range a.panes {
		add(p.Agent)
	}
	for _, ag := range agents.Every() {
		add(ag)
	}
	// A locked view doesn't start without the files for it either.
	all := a.everyone()
	if i := slices.IndexFunc(all, (*pane).needsCopy); i >= 0 && !slices.Contains(not, all[i].Name) {
		s = all[i].Name + "'s built-in view doesn't start then, because it needs a trusted project. " + s
	}
	switch len(not) {
	case 0:
		return s
	case 1:
		return not[0] + " doesn't start then, because it has no option against the files for it here. " + s
	}
	return and(not) + " don't start then, because they have no option against the files for them here. " + s
}

// goesBy is a file or folder of a project that a tool goes by in any case, or "".
func goesBy(ag agents.Agent, dir string) string {
	if i := slices.IndexFunc(ag.Unlimited, func(name string) bool { return toolfiles.Has(dir, name) }); i >= 0 {
		return ag.Unlimited[i]
	}
	return ""
}

// gitRunsHere says why git's own settings in a folder would run a program of the
// project when a tool uses git there, or "". The tools leave out the project's
// own settings when its programs must not run, but their git still goes by its
// settings.
func gitRunsHere(dir string) string {
	list, err := toolfiles.LookGit(dir)
	switch {
	case len(list) > 0:
		return "git's own settings or hooks in this project (" + list[0].Name + ") name a program that git runs when the tool uses git."
	case err != nil:
		return "git's own settings in this project can't all be looked at: " + err.Error() + "."
	}
	return ""
}

// newFiles looks for those in a folder that the person has not agreed to as they
// are. It is made here and can run anywhere.
func (a *App) newFiles(dir string) func() ([]toolfiles.File, error) {
	t, heard := a.trust, a.heard
	return func() ([]toolfiles.File, error) {
		if t.Limited {
			return nil, nil // none of them is used
		}
		list, err := toolfiles.Look(dir)
		if slices.Contains(heard, allOf(dir, err)) {
			err = nil
		}
		return slices.DeleteFunc(list, func(f toolfiles.File) bool { return a.agreed(t, dir, f) }), err
	}
}

// agreedIn are the files of a tile's copy that set up a tool and that the person
// said yes to, as they are now, named from the top of the copy.
func (a *App) agreedIn(p *pane) []toolfiles.File {
	// What can't be looked at, or has no yes, is for the tool's start to refuse.
	list, _ := toolfiles.Look(p.tree.Path)
	return slices.DeleteFunc(list, func(f toolfiles.File) bool {
		// The yes is noted with the name seen from the folder that was opened.
		name, err := filepath.Rel(p.dir, filepath.Join(p.tree.Path, filepath.FromSlash(f.Name)))
		return err != nil || !a.agreed(a.trust, p.dir, toolfiles.File{Name: filepath.ToSlash(name), Hash: f.Hash})
	})
}

// allOf is all that such an error says, and the same in each copy.
func allOf(dir string, err error) string {
	if u, ok := errors.AsType[toolfiles.Unread](err); ok {
		return strings.ReplaceAll(u.All(), dir, ".")
	}
	return ""
}

func (a *App) agreed(t session.Trust, dir string, f toolfiles.File) bool {
	return slices.ContainsFunc(a.namesOf(dir, f), func(name string) bool { return t.Agreed(name, f.Hash) })
}

// namesOf are the names that a file is agreed to with. One above the folder is
// further away from an agent's copy, so it also goes by its whole path. And seen
// from a copy, the project itself can be there.
func (a *App) namesOf(dir string, f toolfiles.File) []string {
	if !strings.HasPrefix(f.Name, "../") {
		return []string{f.Name}
	}
	at := filepath.Join(dir, filepath.FromSlash(f.Name))
	if rel, err := filepath.Rel(a.dir, at); err == nil && filepath.IsLocal(rel) {
		return []string{filepath.ToSlash(rel)}
	}
	return []string{f.Name, at}
}

// enter opens the folder, after asking if it is trusted.
func (a *App) enter() tea.Cmd {
	known := false
	a.trust, known = session.Trusted(a.dir)
	list, err := a.newFiles(a.dir)()
	if known && len(list) == 0 && err == nil {
		return a.begin()
	}
	d := dialog{
		title: "Do you trust this folder?",
		body: a.para(config.Short(a.dir), "",
			"Agents read the files here, and a project's own settings can make them run programs. Only say yes to projects you know."),
	}
	if known {
		d.title = "Do you still trust this folder?"
		d.body = a.para(config.Short(a.dir), "", "The settings of its tools have changed since you said yes, or are new.")
	}
	d.items = []choice{
		{label: "No, close"},
		{label: "Yes, I trust it and run its programs", value: yesAll, read: true},
		{label: "Yes, but don't run its programs", about: a.without(), value: yesLimited, read: true},
	}
	d.body = a.both(d.body, a.whatRuns(list, err))
	d.pick = func(c choice) tea.Cmd {
		if c.value == "" {
			return tea.Quit
		}
		return tea.Batch(a.agree(c.value == yesLimited, a.dir, list, err), a.begin())
	}
	d.cancel = func() tea.Cmd { return tea.Quit }
	a.open(&d)
	return nil
}

// decideAgain lets the person change what they said about the folder.
func (a *App) decideAgain() tea.Cmd {
	d := &dialog{title: "Do you trust this folder?", body: a.para("Looking at the settings of its tools…"), late: true}
	a.open(d)
	dir := a.dir
	return func() tea.Msg {
		list, err := toolfiles.Look(dir)
		return decideMsg{d, list, err}
	}
}

// decideMsg brings what is in the folder now.
type decideMsg struct {
	d    *dialog
	list []toolfiles.File
	err  error
}

func (a *App) onDecide(m decideMsg) {
	now := "You said yes, so the tools go by this project's own settings."
	if a.trust.Limited {
		now = "You said that its programs must not run, so the tools leave out this project's own settings."
	}
	const about = "The agents start again and keep their conversations. What one is doing now is stopped."
	a.found(m.d, dialog{
		body: a.both(a.para(config.Short(a.dir), "", now), a.whatRuns(m.list, m.err)),
		items: []choice{
			{label: "Leave it as it is"},
			{label: "Yes, I trust it and run its programs", about: about, value: yesAll, read: true},
			{label: "Yes, but don't run its programs", about: about + " " + a.without(), value: yesLimited, read: true},
		},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			cmds := []tea.Cmd{a.agree(c.value == yesLimited, a.dir, m.list, m.err)}
			for _, p := range a.panes {
				if p.tile != nil || p.sess != nil || p.state == ended {
					cmds = append(cmds, a.restart(p))
				}
			}
			return tea.Batch(cmds...)
		},
	})
}

// agree takes in the person's yes to the folder, for this window and for later
// ones.
func (a *App) agree(limited bool, in string, list []toolfiles.File, err error) tea.Cmd {
	if a.trust.Limited != limited {
		a.trust.Files = nil
	}
	a.trust.Limited, a.trust.At = limited, a.clock()
	a.takeIn(in, list, err)
	return a.errands.do(a.remember(session.Remember))
}

// alsoAgree takes in a yes to more files.
func (a *App) alsoAgree(in string, list []toolfiles.File, err error) tea.Cmd {
	a.takeIn(in, list, err)
	return a.errands.do(a.remember(session.RememberMore))
}

func (a *App) takeIn(in string, list []toolfiles.File, err error) {
	if err != nil {
		a.heard = append(a.heard, allOf(in, err)) // the person heard that something is missing
	}
	if a.trust.Limited {
		return
	}
	for _, f := range list {
		for _, name := range a.namesOf(in, f) {
			a.trust.Agree(name, f.Hash)
		}
	}
}

// remember writes the answers down. What it returns can run anywhere.
func (a *App) remember(how func(string, session.Trust) error) func() tea.Msg {
	dir, t := a.dir, a.trust
	return func() tea.Msg {
		if err := how(dir, t); err != nil {
			return flashMsg("Your answer could not be remembered: " + err.Error())
		}
		return nil
	}
}

// whatRuns says what the files make the tools do.
func (a *App) whatRuns(list []toolfiles.File, err error) func(w int) []canvas.Line {
	var first, rest []toolFile
	for _, f := range list {
		says := f.Says
		if len(says) == 0 {
			says = []string{"a tool runs this"}
		}
		if show := (toolFile{name: f.Name, says: says}); f.Leads {
			first = append(first, show)
		} else {
			rest = append(rest, show)
		}
	}
	show := append(first, rest...)
	var parts []func(w int) []canvas.Line
	if len(show) > 0 {
		parts = append(parts, a.para("", "This is what they do. "+byItself, ""), a.aboutTools(show))
	}
	if err != nil {
		parts = append(parts, a.para("", "Not all of these files could be looked at, so there can be more: "+err.Error()))
	}
	return a.both(parts...)
}

// both puts texts below each other.
func (a *App) both(parts ...func(w int) []canvas.Line) func(w int) []canvas.Line {
	return func(w int) []canvas.Line {
		var out []canvas.Line
		for _, p := range parts {
			out = append(out, p(w)...)
		}
		return out
	}
}

// mayStart reports whether a tool can start in its folder, which can be a copy
// that an agent has changed. If not, it says why or asks.
func (a *App) mayStart(p *pane) bool {
	if a.trust.Limited {
		if name := goesBy(p.Agent, p.dir); name != "" {
			a.notStarted(p, p.Name+" does what "+name+" in this project says and has no option against that. You said that the project's programs must not run.")
			return false
		}
		if p.Locked && !p.cli {
			a.notStarted(p, p.Name+"'s built-in view needs a trusted project. You said that the project's programs must not run. "+a.leaderName()+" "+a.keyFor("view")+" shows its own CLI.")
			return false
		}
		if why := gitRunsHere(p.dir); why != "" {
			a.notStarted(p, p.Name+" does not start, because "+why+" You said that the project's programs must not run.")
			return false
		}
		return true
	}
	list, err := a.newFiles(p.dir)()
	if len(list) == 0 && err == nil {
		return true
	}
	p.state = waiting
	a.askAgain(p, list, err, func() tea.Cmd { return a.start(p) }, func() {
		a.notStarted(p, "The settings of the tools in its folder have changed, or are new. It starts once you say yes to them.")
	})
	return false
}

// nothingNew reports whether a tool can run in its folder without a question, as
// mayStart does, but only looks.
func (a *App) nothingNew(p *pane) bool {
	if a.trust.Limited {
		return goesBy(p.Agent, p.dir) == "" && gitRunsHere(p.dir) == ""
	}
	list, err := a.newFiles(p.dir)()
	return len(list) == 0 && err == nil
}

// again is an open question about files that have changed, for all agents that
// wait for the answer.
type again struct {
	d    *dialog
	list []toolfiles.File // what the box shows
	err  error
	yes  []func() tea.Cmd
	no   []func()
	over bool // it has an answer
}

func (q *again) open() bool { return q != nil && !q.over }

// refuse takes such a question as a no.
func (a *App) refuse() {
	q := a.changed
	if q == nil {
		return
	}
	a.changed, q.over = nil, true
	if a.dialog == q.d {
		a.dialog = nil
	}
	for _, f := range q.no {
		f()
	}
}

// askAgain asks the person about such files. When another dialog is open it is
// a no, and the agent says what to do.
func (a *App) askAgain(p *pane, list []toolfiles.File, err error, yes func() tea.Cmd, no func()) {
	q := a.changed
	switch {
	case a.dialog == nil:
		q = &again{d: &dialog{title: "The settings of the tools have changed", late: true, from: a.clock().Add(answer.Pause)}}
		q.d.items = []choice{{label: "Not now"}, {label: "Yes, use them", value: yesAll, read: true}}
		q.d.cancel = func() tea.Cmd { a.refuse(); return nil }
		q.d.pick = func(c choice) tea.Cmd {
			if c.value == "" {
				a.refuse()
				return nil
			}
			a.changed, q.over = nil, true
			var cmds []tea.Cmd
			for _, f := range q.yes {
				cmds = append(cmds, f())
			}
			return tea.Batch(cmds...)
		}
		a.changed = q
		a.open(q.d)
	case q == nil || a.dialog != q.d:
		no()
		return
	}
	a.tell(p, true, "needs you", "The settings of its tools have changed")
	p.decides, q.no = q, append(q.no, no)
	q.yes = append(q.yes, func() tea.Cmd { return tea.Batch(a.alsoAgree(p.dir, list, err), yes()) })
	was := len(q.list)
	for _, f := range list {
		if !slices.ContainsFunc(q.list, func(x toolfiles.File) bool { return x.Name == f.Name && x.Hash == f.Hash }) {
			q.list = append(q.list, f)
		}
	}
	if len(q.list) == was && (err == nil || q.err != nil) {
		return // the box says all of it
	}
	// A yes that was about to be given was one to fewer files.
	d := q.d
	d.laidW, d.gate, d.sel, d.typed, d.sentence, d.from = 0, answer.Gate{}, 0, 0, false, a.clock().Add(answer.Pause)
	q.err = cmp.Or(q.err, err)
	q.d.body = a.both(a.para("These files are new since you said yes to this folder, or are not what they were. An agent can have written them."), a.whatRuns(q.list, q.err))
}

// changedMsg says that a prompt was not sent, because files that set up the
// tools are not what the person agreed to.
type changedMsg struct {
	p      *pane
	gen    int
	now    *giving
	m      message
	placed bool // the files of its work are in the agent's copy
	list   []toolfiles.File
	err    error
}

// unseen looks for such files before a prompt goes out.
func (a *App) unseen(p *pane, m message, now *giving) func() tea.Msg {
	look, gen := a.newFiles(p.dir), p.gen
	return func() tea.Msg {
		if list, err := look(); len(list) > 0 || err != nil {
			return changedMsg{p, gen, now, m, false, list, err}
		}
		return nil
	}
}

func (a *App) onChanged(c changedMsg) tea.Cmd {
	p := c.p
	back := func() {
		p.say(p.Name + " did not get your message, because the settings of the tools in its folder have changed. Send it again to see them.")
		p.over = ending{why: notGot}
		c.sayPlaced()
		a.takeBack(notGivenMsg{p: p, now: c.now, m: c.m})
	}
	// Another agent can have asked about the same files meanwhile.
	c.list = slices.DeleteFunc(c.list, func(f toolfiles.File) bool { return a.agreed(a.trust, p.dir, f) })
	if len(c.list) == 0 && (c.err == nil || slices.Contains(a.heard, allOf(p.dir, c.err))) && !c.now.stopped() && p.gen == c.gen && p.sess != nil {
		return a.deliver(p, c.m)
	}
	if c.now.stopped() || p.gen != c.gen || p.sess == nil {
		return a.onNotGiven(notGivenMsg{p: p, now: c.now, m: c.m, placed: c.placed})
	}
	a.askAgain(p, c.list, c.err, func() tea.Cmd {
		if p.gen != c.gen || p.sess == nil {
			p.say(p.Name + " did not get your message, because it has started again.")
			p.over = ending{why: notGot}
			c.sayPlaced()
			a.takeBack(notGivenMsg{p: p, now: c.now, m: c.m})
			return nil
		}
		return a.deliver(p, c.m)
	}, back)
	return nil
}

func (c changedMsg) sayPlaced() {
	if c.placed {
		c.p.say(inCopy(c.p, c.m.gift))
	}
}

// agreedMsg says that files that set up the tools have come into a folder with
// the person's yes, so that they are not asked about again.
type agreedMsg struct {
	dir  string
	list []toolfiles.File
	then tea.Msg
}

// comeWith are the files that a change has brought into a folder and that the
// person said yes to. yes holds their paths in the change, which begin at root. A
// tool can have another name for such a file, when it starts in a folder below or
// when there are links. t is what the person had agreed to before.
//
// The box has shown all of a new file, and of another one only what changes. The
// rest of that one counts only if they had agreed to it before. So everything else
// that is new there is still asked about, also a script that was there and that
// nothing had named.
func (a *App) comeWith(t session.Trust, c worktree.Change, yes []string, root, dir string, look func() ([]toolfiles.File, error)) []toolfiles.File {
	if len(yes) == 0 {
		return nil
	}
	came, other := map[string]bool{}, map[string]bool{}
	list, _ := look() // what can't be looked at now is asked about later
	for _, name := range c.Paths() {
		is, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			continue
		}
		for _, f := range list {
			fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f.Name)))
			if err != nil || !os.SameFile(is, fi) {
				continue
			}
			text, err1 := c.Text(name)
			was, err2 := c.Before(name)
			if err1 != nil || err2 != nil || f.Hash != toolfiles.Hash(text) || was != nil && !a.agreed(t, dir, toolfiles.File{Name: f.Name, Hash: toolfiles.Hash(was)}) {
				other[f.Name] = true
			} else if slices.Contains(yes, name) {
				came[f.Name] = true
			}
		}
	}
	return slices.DeleteFunc(list, func(f toolfiles.File) bool { return other[f.Name] || !came[f.Name] })
}

func (a *App) onAgreed(m agreedMsg) tea.Cmd {
	if len(m.list) == 0 {
		return a.update(m.then)
	}
	return tea.Batch(a.alsoAgree(m.dir, m.list, nil), a.update(m.then))
}
