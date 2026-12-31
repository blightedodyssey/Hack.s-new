package ui

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/check"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// A check is a command that Border-line itself runs in an agent's copy, and writes
// a receipt about. The agent that leads asks for it. The person sees the command
// and the files that it names, and says yes. The yes covers just that: the command,
// this many runs, and the files of the copy as they were when the box came. When
// any of them is another one by then, the box comes again.

// wantedCheck is what the lead says about one.
type wantedCheck struct {
	Command string
	Times   int
	Failure string
	Minutes int
}

const (
	usualLimit = 10  // minutes for one run
	mostLimit  = 120 // the same
	mostRuns   = 500
	openChecks = 5  // that wait or run
	keptChecks = 50 // receipts in the session
)

// checking is one check on its way.
type checking struct {
	step    checkStep
	in      *pane // in whose copy
	tree    worktree.Tree
	sub     string // the folder in it, "" for its top. Both as they were in the box
	who     crew.Who
	line    string
	times   int
	shows   string
	limit   time.Duration
	seen    checkLook // what the box has shown
	again   string    // why the box comes once more
	entry   string    // its id in the lead's tile
	receipt check.Receipt
	last    checkLook // the files after the run before, which can have made some
	stop    context.CancelFunc
	stopped bool
	proof   *trial   // when a mode has asked for it, not the lead
	covers  []string // see lines
	phase   int      // how many series of runs its yes has had before this one
}

// trial is what a check is for that a mode asks for. It has the same box and the
// same yes. One yes can cover several series of runs: the box names them all.
type trial struct {
	title string   // of the box
	about string   // what one yes covers, in Border-line's words
	also  string   // another command that it runs, or ""
	more  []string // and still others
	diff  string   // what is different in the copy, to see in the box
	want  string   // the version that the copy has to be, or "" for any
	hunt  *hunt    // it runs in older versions, and not in the copy
	// done gets the receipt of each series. It can have the next one run, with next.
	done func(r check.Receipt) tea.Cmd
	// These can be nil. saw gets each run, with all of its output. fits says whether the
	// files of the commands are as they have to be; if not, nothing is asked and nothing
	// runs. no hears that nothing ran.
	saw  func(r check.Run)
	fits func(l checkLook) bool
	no   func()
	// alone is for a measurement of time: it waits until no agent works, and none
	// begins meanwhile.
	alone bool
	// makes is for a command that can build what it measures: git ignores that, so the
	// person's project doesn't change.
	makes bool
}

type checkStep int

const (
	wanted  checkStep = iota
	looking           // at the files, for the box
	asking
	agreed  // and waits until the copy is free
	runs    // one of its runs is on its way
	between // two series, while the files change for the next one
	through // nothing more comes of it
)

// checks are those of a window.
type checks struct {
	list     []*checking
	receipts []check.Receipt
	last     int // number of a receipt
	entries  int
}

// checkLook is what a check would run on.
type checkLook struct {
	version string
	files   []check.File
	unseen  []string // files that are not in the person's folder like this
}

func (l checkLook) same(x checkLook) bool {
	return l.version == x.version && check.Same(l.files, x.files)
}

type (
	// lookedMsg says what there is to show in the box.
	lookedMsg struct {
		k    *checking
		look checkLook
		err  error
	}
	// checkRanMsg comes after each run, or when there was none because the files are
	// other ones than the person has seen.
	checkRanMsg struct {
		k       *checking
		run     check.Run
		ran     bool
		after   checkLook // the files then
		added   []string
		changed []string // by the run, which should not be
		other   bool     // it did not run, because something has changed since the yes
		err     error
	}
)

// wantCheck takes up a check that the lead asks for.
func (a *App) wantCheck(lead *pane, who crew.Who, w wantedCheck) error {
	if lead.turn == 0 || lead.halting || lead.halted == lead.turn {
		return crew.Refusal("The person stopped this. Nothing was run. End your turn.")
	}
	in := lead
	if who != "" {
		if in = a.tileOf(who); a.number(who) == 0 || in == nil {
			return crew.Refusal("You have no such thread.")
		}
	}
	w.Command = strings.TrimSpace(w.Command)
	w.Times, w.Minutes = cmp.Or(w.Times, 1), cmp.Or(w.Minutes, usualLimit)
	switch bad := check.Bad(w.Command, w.Failure); {
	case bad != "":
		return crew.Refusal(bad)
	case w.Times < 1 || w.Times > mostRuns:
		return crew.Refusal(fmt.Sprintf("A check can have 1 to %d runs.", mostRuns))
	case w.Minutes < 1 || w.Minutes > mostLimit:
		return crew.Refusal(fmt.Sprintf("A run can take 1 to %d minutes.", mostLimit))
	case in.tree == nil:
		return crew.Refusal("Checks only run in a copy of the project, and there is none here.")
	case in != lead && in.atWork():
		return crew.Refusal(string(who) + " is not done yet. Wait for its report first.")
	case len(a.checks.list) >= openChecks:
		return crew.Refusal("Other checks are not through yet. Wait for their receipts first.")
	}
	a.wantTrial(&checking{
		in: in, who: in.who, line: w.Command, times: w.Times, shows: w.Failure, limit: time.Duration(w.Minutes) * time.Minute,
	})
	return nil
}

// wantTrial takes up a check. The box comes with goOn.
func (a *App) wantTrial(k *checking) { a.checks.list = append(a.checks.list, k) }

// next has another series of runs begin, with the same yes. The files have to be as
// they were after the last run, or as again says when they were changed for it.
func (k *checking) next(line, shows string, times int, again *checkLook) {
	if again != nil {
		k.last = *again
	}
	k.line, k.shows, k.times, k.seen = line, shows, times, k.last
	k.phase, k.step = k.phase+1, agreed
}

// goOn does what is next for each check. It runs after every message.
func (c *checks) goOn(a *App) tea.Cmd {
	lead := a.tileOf(crew.Lead)
	if lead == nil {
		return nil
	}
	c.list = slices.DeleteFunc(c.list, func(k *checking) bool { return k.step == through })
	var cmds []tea.Cmd
	for _, k := range c.list {
		if k.stopped && (k.step == wanted || k.step == agreed) {
			a.noCheck(k, "did not run, because the person stopped it")
			continue
		}
		switch k.step {
		case wanted:
			if k.in.tree == nil {
				a.noCheck(k, "could not run: the copy is gone")
				continue
			}
			k.step, k.tree, k.sub = looking, *k.in.tree, subOf(k.in.tree.Root, a.dir)
			tree, dir, lines := k.tree, k.folder(), k.lines()
			cmds = append(cmds, a.errands.do(func() tea.Msg {
				look, err := lookFor(tree, dir, lines...)
				if err == nil {
					look.unseen, err = tree.Waiting()
				}
				return lookedMsg{k, look, err}
			}))
		case asking:
			// The question goes when the lead's tool starts again. It still stands.
			i := slices.IndexFunc(lead.asks, func(x *ask) bool { return x.check == k })
			if i < 0 {
				k.step = wanted
				cmds = append(cmds, c.goOn(a))
			} else {
				lead.asks[i].stopped = false // a stop of the tool is none of this question
			}
		case agreed:
			// Like the helpers, no more at once than the person chose.
			if c.running() < a.limits().Working && !c.runsIn(k.in) && !k.in.atWork() && !k.in.moving && (!c.alone() || k.phase > 0) && (k.proof == nil || !k.proof.alone || c.running() == 0 && !a.anyAtWork()) {
				k.begin(a)
				if k.proof != nil && k.proof.hunt != nil {
					cmds = append(cmds, a.huntOnce(k))
				} else {
					cmds = append(cmds, a.runOnce(k))
				}
			}
		}
	}
	return tea.Batch(cmds...)
}

// folder is where the command starts. It is not the folder of the tile: for one that
// is put aside, or about to start, that is the person's own.
func (k *checking) folder() string { return filepath.Join(k.tree.Path, k.sub) }

// subOf is the folder of the project that was opened, "" for its top.
func subOf(root, dir string) string {
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	sub, err := filepath.Rel(root, dir)
	if err != nil || sub == "." || !filepath.IsLocal(sub) {
		return ""
	}
	return sub
}

func lookFor(t worktree.Tree, dir string, lines ...string) (l checkLook, err error) {
	if l.version, err = t.Version(); err != nil {
		return l, err
	}
	for _, line := range lines {
		files, err := check.Look(line, t.Path, dir)
		if err != nil {
			return l, err
		}
		for _, f := range files {
			if !slices.ContainsFunc(l.files, func(x check.File) bool { return x.Name == f.Name }) {
				l.files = append(l.files, f)
			}
		}
	}
	return l, nil
}

// lines are all the commands that the yes is for. They stay the same through all
// series of runs.
func (k *checking) lines() []string {
	if k.covers == nil {
		k.covers = []string{k.line}
		if k.proof != nil {
			for _, l := range append([]string{k.proof.also}, k.proof.more...) {
				if l != "" && !slices.Contains(k.covers, l) {
					k.covers = append(k.covers, l)
				}
			}
		}
	}
	return k.covers
}

// running is how many run now.
func (c *checks) running() (n int) {
	for _, k := range c.list {
		if k.step == runs || k.step == between {
			n++
		}
	}
	return n
}

// alone reports whether one runs that must not be slowed down.
func (c *checks) alone() bool {
	return slices.ContainsFunc(c.list, func(k *checking) bool {
		return k.proof != nil && k.proof.alone && (k.step == runs || k.step == agreed && k.phase > 0)
	})
}

func (a *App) anyAtWork() bool { return slices.ContainsFunc(a.everyone(), (*pane).atWork) }

// runsIn reports whether one runs in the copy of this tile.
func (c *checks) runsIn(p *pane) bool {
	return slices.ContainsFunc(c.list, func(k *checking) bool { return k.in == p && (k.step == runs || k.step == between) })
}

// stop ends those that run or are about to, and reports whether there are any.
func (c *checks) stop() (any bool) {
	for _, k := range c.list {
		switch {
		case k.step == runs, k.step == between:
			k.stopped, any = true, true
			if k.stop != nil {
				k.stop()
			}
		case k.step == wanted, k.step == looking, k.step == agreed:
			k.stopped, any = true, true
		}
	}
	return any
}

// drop ends those that a mode has asked for, when it is paused or over. Nobody hears
// what came of them.
func (c *checks) drop(a *App) {
	lead := a.tileOf(crew.Lead)
	for _, k := range c.list {
		if k.proof == nil || k.step == through {
			continue
		}
		k.proof.done, k.proof.no, k.proof.fits = func(check.Receipt) tea.Cmd { return nil }, nil, nil
		if k.proof.hunt != nil {
			k.proof.hunt.ended = func(*checking, string) {}
		}
		k.stopped = true
		switch k.step {
		case runs, between:
			if k.stop != nil {
				k.stop()
			}
			if k.step == between { // the mode was to go on with it
				k.step = through
			}
			continue // what runs comes back by itself
		}
		k.step = through
		if lead != nil {
			for _, x := range slices.Clone(lead.asks) {
				if x.check == k {
					lead.answered(x)
				}
			}
		}
	}
}

// open are the commands of those that are not through.
func (c *checks) open() (lines []string) {
	for _, k := range c.list {
		if k.step != through {
			lines = append(lines, k.line)
		}
	}
	return lines
}

// recall takes up what a saved session has. No check goes on by itself, and no yes
// from before counts. So the lead hears that it has to ask again.
func (c *checks) recall(a *App) {
	c.receipts = slices.Clone(a.sess.Checks)
	for _, r := range c.receipts {
		c.last = max(c.last, r.N)
	}
	for _, line := range a.sess.Unchecked {
		a.crew.Note(crew.Lead, "The window closed before this check was through, so there is no receipt. Ask for it again if you still need it: "+line)
	}
}

func (a *App) onLooked(m lookedMsg) tea.Cmd {
	k, lead := m.k, a.tileOf(crew.Lead)
	if k.step == through {
		return nil // its mode is over
	}
	if k.stopped {
		k.step = wanted // goOn ends it
		return nil
	}
	if m.err != nil || lead == nil {
		why := "its tile is gone"
		if m.err != nil {
			why = m.err.Error()
		}
		a.noCheck(k, "could not run: "+why)
		return nil
	}
	if k.proof != nil && k.proof.want != "" && k.proof.want != m.look.version {
		a.noCheck(k, "did not run, because the files of that copy are not as they were when the test showed the bug. Have them put back first")
		return nil
	}
	if k.proof != nil && k.proof.fits != nil && !k.proof.fits(m.look) {
		k.step = through
		return nil
	}
	k.seen, k.step = m.look, asking
	q := a.checkCard(k)
	x := &ask{id: "check " + strconv.Itoa(a.checks.entries), check: k, approval: &q}
	a.checks.entries++
	cmd := a.asked(lead, x)
	x.stopped = false // it is Border-line's question, and not the tool's
	return cmd
}

// checkCard is the box for a check. All in it that an agent wrote stands on lines of
// its own, further in than what Border-line says.
func (a *App) checkCard(k *checking) provider.Approval {
	title := "Run this check?"
	if k.times > 1 {
		title = "Run this check " + strconv.Itoa(k.times) + " times?"
	}
	var b strings.Builder
	if k.again != "" {
		b.WriteString(k.again + "\n\n")
	}
	if k.proof != nil {
		title = k.proof.title
		b.WriteString(k.proof.about + "\n\n")
	}
	b.WriteString("    " + k.line + "\n")
	for _, l := range k.lines()[1:] {
		b.WriteString("    " + l + "\n")
	}
	b.WriteString("\n")
	where := "the copy of " + a.titleOf(k.who)
	if k.sub != "" {
		where += ", in the folder " + textsafe.RevealLine(k.sub)
	}
	if k.proof == nil || k.proof.hunt == nil {
		fmt.Fprintf(&b, "It runs in %s.\n", where)
	}
	if k.times > 1 && k.proof == nil {
		fmt.Fprintf(&b, "%d runs, one after the other. ", k.times)
	}
	fmt.Fprintf(&b, "A run that does not end is stopped after %s.\n", check.Long(k.limit))
	if k.shows != "" {
		b.WriteString("A failure counts as the bug when this is in what it prints:\n    " + k.shows + "\n")
	}
	for _, f := range k.seen.files {
		if f.Why != "" {
			fmt.Fprintf(&b, "\nIt names %s, which %s.\n", textsafe.RevealLine(f.Name), f.Why)
			continue
		}
		fmt.Fprintf(&b, "\nIt names %s, which holds:\n", textsafe.RevealLine(f.Name))
		for l := range strings.Lines(f.Text) {
			b.WriteString("    " + strings.TrimSuffix(l, "\n") + "\n")
		}
	}
	if len(k.seen.unseen) > 0 {
		b.WriteString("\nFiles in this copy that are not like this in your folder. The check can run them:\n")
		for _, f := range k.seen.unseen {
			b.WriteString("    " + textsafe.RevealLine(f) + "\n")
		}
	}
	diff := ""
	if k.proof != nil {
		diff = k.proof.diff
	}
	return provider.Approval{
		Question: title, Subject: strings.TrimRight(b.String(), "\n"), Diff: diff,
		Warning: "Border-line runs this itself, with your rights and outside of every lock.",
		Reason:  "A yes covers just this. If the command or a file of the copy changes, you are asked again.",
	}
}

// titleOf names one of the crew for the person.
func (a *App) titleOf(who crew.Who) string {
	if t, ok := a.crew.Task(a.number(who)); ok {
		return string(who) + ", " + textsafe.RevealLine(t.Title)
	}
	return "the agent that leads"
}

func (a *App) decideCheck(p *pane, x *ask, d provider.Decision) tea.Cmd {
	k := x.check
	p.answered(x)
	if d != provider.Allow {
		p.say("You said no: " + textsafe.RevealLine(k.line))
		a.noCheck(k, "did not run, because the person said no. Don't ask for the same one again unless they want it")
		return nil
	}
	p.say("You said yes: " + textsafe.RevealLine(k.line))
	k.step = agreed
	a.save()
	return nil // goOn begins with it
}

// noCheck ends a check without a receipt.
func (a *App) noCheck(k *checking, why string) {
	k.step = through
	if lead := a.tileOf(crew.Lead); lead != nil {
		lead.say("The check " + textsafe.RevealLine(k.line) + " " + textsafe.Line(why) + ".")
	}
	a.crew.Result(crew.Lead, "This check "+why+": "+k.line)
	if k.proof != nil && k.proof.no != nil {
		k.proof.no()
	}
	a.save()
}

// begin starts the receipt.
func (k *checking) begin(a *App) {
	k.step = runs
	a.checks.last++
	k.receipt = check.Receipt{
		N: a.checks.last, Line: k.line, Shows: k.shows, Where: string(k.who), Sub: k.sub,
		Version: k.seen.version, At: a.clock(), Asked: k.times,
	}
	k.last = k.seen
	k.entry = "check " + strconv.Itoa(k.receipt.N)
	a.showCheck(k)
}

// runOnce runs the command one time. Right before that it looks whether the files
// are still those that the person has seen, and after it whether the run has
// changed any.
func (a *App) runOnce(k *checking) tea.Cmd {
	ctx, stop := context.WithCancel(a.life)
	k.stop = stop
	if k.stopped {
		stop()
	}
	tree, dir, last, lines := k.tree, k.folder(), k.last, k.lines()
	c := a.checkCommand(k, k.line, dir)
	makes := k.proof != nil && k.proof.makes
	return a.errands.do(func() tea.Msg {
		defer stop()
		m := checkRanMsg{k: k}
		now, err := lookFor(tree, dir, lines...)
		if err != nil {
			m.err = err
			return m
		}
		if !now.same(last) {
			m.other = true
			return m
		}
		if ctx.Err() != nil {
			return m // stopped while it looked
		}
		m.run, m.ran = c.Run(ctx), true
		if m.after, m.err = lookFor(tree, dir, lines...); m.err != nil {
			return m
		}
		m.added, m.changed, m.err = tree.Between(last.version, m.after.version)
		for _, f := range last.files { // git can ignore one of these
			if makes && !slices.Contains(m.changed, f.Name) {
				continue
			}
			if !slices.Contains(m.after.files, f) && !slices.Contains(m.changed, f.Name) {
				m.changed = append(m.changed, f.Name)
			}
		}
		return m
	})
}

func (a *App) onRan(m checkRanMsg) tea.Cmd {
	k, r := m.k, &m.k.receipt
	if m.ran {
		if k.proof != nil && k.proof.saw != nil {
			k.proof.saw(m.run)
		}
		r.Add(m.run)
		k.last = m.after
	}
	if m.other && len(r.Runs) == 0 && !k.stopped && k.phase == 0 {
		// Its number stays free, so that no two receipts ever have the same.
		if lead := a.tileOf(crew.Lead); lead != nil {
			lead.drop("tool", k.entry)
		}
		k.step, k.stop, k.again = wanted, nil, "The files have changed since your yes, so nothing was run."
		return nil // goOn looks again
	}
	for _, f := range m.added {
		if f = textsafe.RevealLine(f); !slices.Contains(r.New, f) {
			r.New = append(r.New, f)
		}
	}
	switch {
	case k.stopped:
		r.Cut = "The person stopped it."
	case m.other:
		r.Cut = "Something else changed the files between two runs, so the rest did not run."
	case m.err != nil:
		r.Cut = "The files of the copy could not be read: " + m.err.Error()
	case len(m.changed) > 0:
		r.Cut = "The files of the project changed while it ran, so the runs don't count together: " + textsafe.RevealLine(strings.Join(m.changed, ", "))
	case !m.ran:
		r.Cut = "The window closed."
	case k.proof != nil && k.proof.alone && a.anyAtWork():
		r.Cut = "An agent worked meanwhile, and that takes time from it."
	}
	if r.Cut == "" && len(r.Runs) < r.Asked {
		a.showCheck(k)
		return a.runOnce(k)
	}
	k.step = through
	a.checks.receipts = append(a.checks.receipts, *r)
	if over := len(a.checks.receipts) - keptChecks; over > 0 {
		a.checks.receipts = slices.Clone(a.checks.receipts[over:])
	}
	a.showCheck(k)
	if k.proof != nil {
		cmd := k.proof.done(*r)
		a.save()
		return cmd
	}
	a.crew.Result(crew.Lead, "Receipt from Border-line, which ran this itself:\n\n"+r.Text())
	a.save()
	return nil
}

// showCheck shows in the lead's tile how far a check is, or its receipt.
func (a *App) showCheck(k *checking) {
	lead := a.tileOf(crew.Lead)
	if lead == nil {
		return
	}
	e := lead.find("tool", k.entry)
	if e == nil {
		e = lead.add("tool", k.entry, "")
		e.Nested = true // it goes on when the turn of the lead is over
	}
	r := k.receipt
	e.Entry = session.Entry{Kind: "tool", Nested: true, At: e.At}
	switch {
	case k.step != through:
		e.State = "running"
		e.Text = fmt.Sprintf("Check %d, run %d of %d: %s", r.N, len(r.Runs)+1, r.Asked, r.Line)
	default:
		e.Text = fmt.Sprintf("Check %d %s: %s", r.N, r.Says(), r.Line)
		_, e.Output, _ = strings.Cut(r.Text(), "\n")
		e.State = "ok"
		if !r.AllPass() {
			e.State = "failed"
		}
	}
	e.changed()
}
