package ui

import (
	"cmp"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
)

// A yes to a folder covers what the person saw then. So the files that set up
// the tools are looked at again before a tool starts and before it gets a
// prompt: they can come with an update, or from an agent.

const (
	yesAll     = "yes"
	yesLimited = "limited"
)

// newFiles looks for those in a folder that the person has not agreed to as they
// are. It is made here and can run anywhere.
func (a *App) newFiles(dir string) func() ([]toolfiles.File, error) {
	t, partly := a.trust, a.partly
	return func() ([]toolfiles.File, error) {
		if t.Limited {
			return nil, nil // none of them is used
		}
		list, err := toolfiles.Look(dir)
		if partly {
			err = nil
		}
		return slices.DeleteFunc(list, func(f toolfiles.File) bool {
			return slices.ContainsFunc(namesOf(dir, f), func(name string) bool { return t.Agreed(name, f.Hash) })
		}), err
	}
}

// namesOf are the names that a file is agreed to with. One above the folder is
// further away from an agent's copy, so it also goes by its whole path.
func namesOf(dir string, f toolfiles.File) []string {
	if !strings.HasPrefix(f.Name, "../") {
		return []string{f.Name}
	}
	return []string{f.Name, filepath.Join(dir, filepath.FromSlash(f.Name))}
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
	d.items = []choice{{label: "No, close"}, {label: "Yes, I trust it", value: yesAll}, {label: "Yes, but don't run its programs", value: yesLimited}}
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

// agree takes in the person's yes, for this window and for later ones.
func (a *App) agree(limited bool, in string, list []toolfiles.File, err error) tea.Cmd {
	a.partly = a.partly || err != nil // the person heard that something is missing
	if a.trust.Limited != limited {
		a.trust.Files = nil
	}
	a.trust.Limited, a.trust.At = limited, a.clock()
	if !limited {
		for _, f := range list {
			for _, name := range namesOf(in, f) {
				a.trust.Agree(name, f.Hash)
			}
		}
	}
	dir, t := a.dir, a.trust
	return a.errands.do(func() tea.Msg {
		if err := session.Remember(dir, t); err != nil {
			return flashMsg("Your answer could not be remembered: " + err.Error())
		}
		return nil
	})
}

// whatRuns says what the files make the tools do.
func (a *App) whatRuns(list []toolfiles.File, err error) func(w int) []canvas.Line {
	var show []toolFile
	for _, f := range list {
		says := f.Says
		if len(says) == 0 {
			says = []string{"a tool runs this"}
		}
		show = append(show, toolFile{name: f.Name, says: says})
	}
	var parts []func(w int) []canvas.Line
	if len(show) > 0 {
		parts = append(parts, a.para("", "This is what they do. "+byItself, ""), a.aboutTools(show))
	}
	if err != nil {
		parts = append(parts, a.para("", "Not all of these files could be looked at, so there can be more: "+err.Error()))
	}
	return a.both(append(parts, a.para("", "Without its programs, Claude and ChatGPT also don't read its CLAUDE.md and AGENTS.md."))...)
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
		if i := slices.IndexFunc(p.Unlimited, func(name string) bool { return there(p.dir, name) }); i >= 0 {
			a.notStarted(p, p.Name+" does what "+p.Unlimited[i]+" in this project says and has no option against that. You said that the project's programs must not run.")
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
		a.notStarted(p, "The settings of the tools in its folder have changed, and you didn't agree to them.")
	})
	return false
}

// there reports whether a tool that runs in dir finds a file or folder with this
// name, in it or in a folder above.
func there(dir, name string) bool {
	list, err := toolfiles.Look(dir)
	return err != nil || slices.ContainsFunc(list, func(f toolfiles.File) bool {
		return slices.Contains(strings.Split(path.Dir(f.Name), "/"), name)
	})
}

// again is an open question about files that have changed, for all agents that
// wait for the answer.
type again struct {
	d    *dialog
	list []toolfiles.File
	err  error
	yes  []func() tea.Cmd
	no   []func()
}

// askAgain asks the person about such files. When another dialog is open it is
// a no, and the agent says what to do.
func (a *App) askAgain(p *pane, list []toolfiles.File, err error, yes func() tea.Cmd, no func()) {
	q := a.changed
	switch {
	case a.dialog == nil:
		q = &again{d: &dialog{title: "The settings of the tools have changed", late: true, from: a.clock().Add(answer.Pause)}}
		q.d.items = []choice{{label: "Not now"}, {label: "Yes, use them", value: yesAll}}
		refuse := func() {
			a.changed = nil
			for _, f := range q.no {
				f()
			}
		}
		q.d.cancel = func() tea.Cmd { refuse(); return nil }
		q.d.pick = func(c choice) tea.Cmd {
			if c.value == "" {
				refuse()
				return nil
			}
			a.changed = nil
			cmds := []tea.Cmd{a.agree(false, p.dir, q.list, q.err)}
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
	for _, f := range list {
		if !slices.ContainsFunc(q.list, func(x toolfiles.File) bool { return x.Name == f.Name && x.Hash == f.Hash }) {
			q.list = append(q.list, f)
		}
	}
	q.err = cmp.Or(q.err, err)
	q.yes, q.no = append(q.yes, yes), append(q.no, no)
	q.d.laidW = 0
	q.d.body = a.both(a.para("These files are new since you said yes to this folder, or are not what they were. An agent can have written them."), a.whatRuns(q.list, q.err))
}

// changedMsg says that a prompt was not sent, because files that set up the
// tools are not what the person agreed to.
type changedMsg struct {
	p    *pane
	gen  int
	now  *giving
	m    message
	list []toolfiles.File
	err  error
}

// unseen looks for such files before a prompt goes out.
func (a *App) unseen(p *pane, m message, now *giving) func() tea.Msg {
	look, gen := a.newFiles(p.dir), p.gen
	return func() tea.Msg {
		if list, err := look(); len(list) > 0 || err != nil {
			return changedMsg{p, gen, now, m, list, err}
		}
		return nil
	}
}

func (a *App) onChanged(c changedMsg) {
	p := c.p
	back := func() {
		p.say(p.Name + " did not get your message, because the settings of the tools in its folder have changed. Send it again to see them.")
		a.takeBack(notGivenMsg{p: p, now: c.now, m: c.m})
	}
	if c.now.stopped() || p.gen != c.gen || p.sess == nil {
		a.onNotGiven(notGivenMsg{p: p, now: c.now, m: c.m})
		return
	}
	a.askAgain(p, c.list, c.err, func() tea.Cmd {
		if p.gen != c.gen || p.sess == nil {
			back()
			return nil
		}
		return a.deliver(p, c.m)
	}, back)
}

// agreedMsg says that files that set up the tools have come into a folder with
// the person's yes, so that they are not asked about again.
type agreedMsg struct {
	dir  string
	list []toolfiles.File
	then tea.Msg
}

// comeWith are the files that are new in a folder because of a change that the
// person said yes to, with the scripts that they name. yes holds the paths in
// the change, which begin at root. A tool can have another name for such a file,
// when it starts in a folder below or when there are links. What else is new
// there is still asked about.
func comeWith(yes []string, root, dir string, look func() ([]toolfiles.File, error)) []toolfiles.File {
	if len(yes) == 0 {
		return nil
	}
	var files []os.FileInfo
	for _, name := range yes {
		if fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(name))); err == nil {
			files = append(files, fi)
		}
	}
	list, _ := look() // what can't be looked at now is asked about later
	came, named := map[string]bool{}, map[string]bool{}
	for _, f := range list {
		file := filepath.Join(dir, filepath.FromSlash(f.Name))
		fi, err := os.Stat(file)
		if err != nil || !slices.ContainsFunc(files, func(c os.FileInfo) bool { return os.SameFile(c, fi) }) {
			continue
		}
		came[f.Name] = true
		if text, err := os.ReadFile(file); err == nil && len(f.Says) > 0 {
			for _, s := range toolfiles.Scripts(f.Name, text) {
				named[s] = true
			}
		}
	}
	return slices.DeleteFunc(list, func(f toolfiles.File) bool {
		return !came[f.Name] && (len(f.Says) > 0 || !named[f.Name])
	})
}

func (a *App) onAgreed(m agreedMsg) tea.Cmd {
	if len(m.list) == 0 {
		return a.update(m.then)
	}
	return tea.Batch(a.agree(false, m.dir, m.list, nil), a.update(m.then))
}
