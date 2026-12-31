package ui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/casefile"
	"github.com/blightedodyssey/hack.s/internal/check"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/pick"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// The proofs of a case, and what comes after them. Each run goes through a check
// (check.go), with its box and its yes. Only what a receipt says ticks a proof.

// moreRuns is how many runs show how often a bug comes that comes only sometimes.
const moreRuns = 20

const (
	mostLook   = 600    // characters of what the person is to look at
	eyes       = "eyes" // the id of the question that asks the person to look
	askedFirst = "The person is asked first. End your turn. The result comes to you by itself."
	noThread   = "The tile of the detective is gone, and its copy with it. Use second_detective."
	notCounts  = "The runs don't count, so nothing is proven. "
)

func (m *detective) prove(proof string, t casefile.Test, why, others string) (string, error) {
	who := m.c.Detective
	if proof == "fix" {
		if m.c.Step != casefile.Fixing || m.stuck {
			return "", crew.Refusal("There is no fix to look at.")
		}
		who = m.c.Fixer
	} else if m.c.MayFix() {
		return "", crew.Refusal("The cause is found, and the fix is under way.")
	}
	p := m.a.tileOf(crew.Who(who))
	switch {
	case p == nil || p.tree == nil:
		return "", crew.Refusal(noThread)
	case p.atWork() || p.moving || m.a.crew.State(m.a.number(p.who)) != crew.Finished:
		return "", crew.Refusal(who + " is not done yet. Wait for its report first.")
	}
	switch proof {
	case "fails":
		if t.Look == "" {
			if t.Shows == "" {
				return "", crew.Refusal("Say which text shows that it is this bug: a piece of a line that the test prints because of it.")
			}
			if bad := check.Bad(t.Line, t.Shows); bad != "" {
				return "", crew.Refusal(bad)
			}
		}
		if t.Minutes = cmp.Or(t.Minutes, usualLimit); t.Minutes < 1 || t.Minutes > mostLimit {
			return "", crew.Refusal(fmt.Sprintf("A run can take 1 to %d minutes.", mostLimit))
		}
		if utf8.RuneCountInString(t.Look) > mostLook {
			return "", crew.Refusal(fmt.Sprintf("Say in %d characters or fewer what the person should look at.", mostLook))
		}
		if t.Look != "" {
			t.Line, t.Shows = "", ""
			return askedFirst, m.lookAt(p, "Is it wrong?", t.Look, func(wrong bool, version string) tea.Cmd {
				if !wrong {
					m.c.NotShown(t.Look)
					m.tell("The person looked, and it is not wrong there. So the bug is not seen yet. Ask them for the one thing that would help most.")
					return nil
				}
				t.Version, t.Failed, t.Runs = version, 1, 1
				return m.shown(p, t, "The person has looked, and it is wrong.", casefile.Seen{What: "Seen by you", Line: t.Look})
			})
		}
		tree := *p.tree
		var others []string
		m.quiet(func() error {
			now, err := tree.Version()
			if err == nil {
				_, others, err = madeFor(tree, now)
			}
			return err
		}, func(err error) tea.Cmd {
			if m.testFits(others, err) {
				m.fails(p, t, m.a.cfg.ProofRuns)
			}
			return nil
		})
		return askedFirst, nil
	case "began":
		if !m.c.Fails.Done {
			return "", crew.Refusal("First a test has to show the bug. Prove that it fails.")
		}
		return m.began(p)
	case "undone":
		switch {
		case !m.c.Fails.Done:
			return "", crew.Refusal("First a test has to show the bug. Prove that it fails.")
		case strings.TrimSpace(why) == "":
			return "", crew.Refusal("Say why these lines cause the bug.")
		case others != "":
			if bad := check.Bad(others, ""); bad != "" {
				return "", crew.Refusal(bad)
			}
		}
		return "Border-line looks at what is switched off, and asks the person. End your turn. The result comes to you by itself.", m.undone(p, why, others)
	case "fix":
		m.tested, m.c.Tested = false, ""
		return "Border-line looks at the fix again. End your turn. The result comes to you by itself.", nil
	}
	return "", crew.Refusal("There is no such proof.")
}

// quiet does something with git outside of the window's goroutine. then runs back
// on it.
// The copy of a tile in moves changes meanwhile, so nobody works there.
func (m *detective) quiet(work func() error, then func(error) tea.Cmd, moves ...*pane) {
	m.busy = true
	gen := m.gen
	for _, p := range moves {
		p.moving = true
	}
	m.later = append(m.later, m.a.errands.do(func() tea.Msg {
		err := work()
		return ranMsg(func() tea.Cmd {
			m.busy = false
			for _, p := range moves {
				p.moving = false
			}
			if gen != m.gen {
				return nil // the mode was paused or is over
			}
			return then(err)
		})
	}))
}

// trial is a check for the case, in the copy of p, with a yes of its own.
func (m *detective) trial(p *pane, t casefile.Test, times int, proof *trial) *checking {
	k := &checking{in: p, who: p.who, line: t.Line, shows: t.Shows, times: times, limit: time.Duration(cmp.Or(t.Minutes, usualLimit)) * time.Minute, proof: proof}
	m.a.wantTrial(k)
	return k
}

// fails is for the first proof.
func (m *detective) fails(p *pane, t casefile.Test, times int) {
	title := fmt.Sprintf("Run the test %d times, to see whether it shows the bug every time?", times)
	if times == moreRuns {
		title = fmt.Sprintf("It fails only sometimes. Run it %d times, to see how often?", times)
	}
	tree := p.tree
	k := m.trial(p, t, times, &trial{title: title, about: "Proof 1: the test shows the bug, and each time in the same way."})
	k.proof.done = func(r check.Receipt) tea.Cmd {
		seen := casefile.Took(r)
		t.Version, t.Sub, t.Failed, t.Runs = r.Version, r.Sub, r.Failed(), len(r.Runs)
		if tree == nil {
			return nil
		}
		switch casefile.Judge(r) {
		case casefile.Every:
			return m.shown(p, t, fmt.Sprintf("The test showed the bug in %d of %d runs, each time in the same way.", t.Failed, t.Runs), seen)
		case casefile.Some:
			switch {
			case times < moreRuns:
				m.fails(p, t, moreRuns)
				return nil
			case t.Failed < 2:
				m.tell(fmt.Sprintf("The bug came in only %d of %d runs. That is too rare to prove anything with. Have the detective write a test that shows it more often.\n\n%s", t.Failed, t.Runs, r.Text()))
				return nil
			}
			return m.shown(p, t, fmt.Sprintf("The test showed the bug in %d of %d runs, so it comes only sometimes. It counts as gone after %d runs in a row that pass. By luck that happens less than once in 100 times.",
				t.Failed, t.Runs, t.Need(m.a.cfg.ProofRuns)), seen)
		case casefile.NotSeen:
			m.c.NotShown(t.Line)
			m.tell("The test did not show the bug, so it is not seen yet. Tell the person what was tried, and ask them for the one thing that would help most.\n\n" + r.Text())
		default:
			m.tell(notCounts + "It has to fail in the same way every time, with the text of the bug.\n\n" + r.Text())
		}
		return nil
	}
}

// shown ticks the first proof, and notes which files the detective made for it.
func (m *detective) shown(p *pane, t casefile.Test, says string, seen casefile.Seen) tea.Cmd {
	var others []string
	tree := *p.tree
	m.quiet(func() (err error) {
		t.Files, others, err = madeFor(tree, t.Version)
		return err
	}, func(err error) tea.Cmd {
		if !m.testFits(others, err) {
			return nil
		}
		m.c.Shown(t, says, seen)
		m.tell("Proof 1 is there. " + says + " Now name suspects, rule them out one by one, and pin what you find.")
		return nil
	})
	return m.flush()
}

// madeFor are the files that the detective has made, and those of the project that it
// has changed.
func madeFor(tree worktree.Tree, version string) (made, others []string, err error) {
	c, err := tree.Step(cmp.Or(tree.First, tree.Base), version)
	if err != nil {
		return nil, nil, err
	}
	made, others = c.Added()
	return made, others, nil
}

// testFits reports whether the detective's copy is the project with new files and
// nothing else, and tells the lead if not. What is in it goes over the older versions,
// and the fix begins with it. So a change to the project itself would spoil both.
func (m *detective) testFits(others []string, err error) bool {
	switch {
	case err != nil:
		m.tell("Border-line could not look at the test's files: " + err.Error())
	case len(others) > 0:
		m.tell("Files of the project itself are changed in the detective's copy, so no proof can begin there: " + strings.Join(others, ", ") +
			". Have the detective put these back as they were, keep the test in a new file, and end its turn. Then prove again that it fails.")
	default:
		return true
	}
	return false
}

// lookAt asks the person to look at something that no command can test. then gets
// whether it is wrong, and which version of the files it was.
func (m *detective) lookAt(p *pane, title, what string, then func(wrong bool, version string) tea.Cmd) error {
	tree := *p.tree
	version := ""
	m.quiet(func() (err error) { version, err = tree.Version(); return err }, func(err error) tea.Cmd {
		if err != nil {
			m.tell("The files of the copy can't be read: " + err.Error())
			return nil
		}
		m.eyes(tree, title, what, func(wrong bool) tea.Cmd { return then(wrong, version) })
		return nil
	})
	return nil
}

func (m *detective) eyes(tree worktree.Tree, title, what string, then func(wrong bool) tea.Cmd) {
	m.ask(&ask{id: eyes, approval: &provider.Approval{
		Question: title,
		Subject:  "No command can test this, so you are the test. Look at this:\n" + indent(what) + "\n\nIt has to be the version in this folder:\n    " + tree.Path,
		Reason:   "Yes means that it is wrong. No means that it looks right.",
	}}, func(d provider.Decision, _ map[string][]string) tea.Cmd { return then(d != provider.Deny) })
}

// began is for the second proof.
func (m *detective) began(p *pane) (string, error) {
	t := *m.c.Test
	cannot := func(why string) {
		m.c.Since("It can't be checked here: "+why, true)
		m.tell("Proof 2 can't be had here: " + why + " Without it, the board can only say STRONG SUSPICION.")
	}
	if t.Look != "" {
		cannot("nobody but you can see the bug, and older versions have no picture to compare.")
		return "Noted. End your turn.", nil
	}
	var list []worktree.Older
	tree := *p.tree
	m.quiet(func() (err error) { list, err = tree.Older(); return err }, func(err error) tea.Cmd {
		switch {
		case err != nil:
			m.tell("The older versions can't be read: " + err.Error())
			return nil
		case len(list) < 2:
			cannot("the project has no older version.")
			return nil
		}
		need := 1
		if t.Sometimes() {
			need = t.Need(m.a.cfg.ProofRuns)
		}
		h := &hunt{tree: tree, list: list, search: casefile.NewSearch(len(list)), need: need, test: t, ended: func(k *checking, why string) { m.hunted(k, why, cannot) }}
		about := fmt.Sprintf("Proof 2: since when the bug is there. There are %d versions of the project. Border-line runs the test in up to about %d of them, and halves the distance each time. ", len(list), h.search.Most())
		if need > 1 {
			about += fmt.Sprintf("The bug comes only sometimes, so that is up to %d runs in each. ", need)
		}
		about += "Each one is a throwaway folder with the files of that time and these files of the test on top, and is deleted after that:"
		for _, f := range t.Files {
			about += "\n    " + textsafe.RevealLine(f)
		}
		k := m.trial(p, t, h.search.Most(), &trial{title: "Run the test on older versions?", about: about, want: t.Version, hunt: h})
		k.proof.done = func(check.Receipt) tea.Cmd { return nil }
		return nil
	})
	return askedFirst, nil
}

// hunt runs a test in older versions.
type hunt struct {
	tree   worktree.Tree
	test   casefile.Test
	list   []worktree.Older
	search *casefile.Search
	need   int      // runs that have to pass before the bug counts as not there
	lines  []string // what each version did
	out    map[int]casefile.Seen
	ended  func(k *checking, why string) // why it was cut short, or ""
}

type huntedMsg struct {
	k    *checking
	n    int
	runs []check.Run
	err  error
}

// checkCommand is the one of this check, for another folder.
func (a *App) checkCommand(k *checking, line, dir string) check.Command {
	env, _ := agents.Env(false) // a check needs no key of the person
	return check.Command{Line: line, Dir: dir, Env: check.Env(procs.InSession(env, a.sess.ID)), Shows: k.shows, Limit: k.limit}
}

// thrown runs something in a folder with an older version, and deletes it.
func thrown(t worktree.Tree, id, from, with, sub string, run func(dir string)) (err error) {
	top := filepath.Join(config.DataDir(), "older")
	if err := os.MkdirAll(top, 0o700); err != nil {
		return err
	}
	if list, err := os.ReadDir(top); err == nil {
		for _, e := range list { // of one that was killed
			if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > 24*time.Hour {
				_ = worktree.DeleteExport(filepath.Join(top, e.Name()))
			}
		}
	}
	dir, err := os.MkdirTemp(top, "v-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, worktree.DeleteExport(dir)) }()
	if err := t.Export(id, from, with, dir); err != nil {
		return err
	}
	in := filepath.Join(dir, sub)
	if !isDir(in) {
		return errNoFolder
	}
	run(in)
	return nil
}

var errNoFolder = errors.New("that version has no such folder")

// huntOnce looks at one version.
func (a *App) huntOnce(k *checking) tea.Cmd {
	h := k.proof.hunt
	n, ok := h.search.Next()
	if !ok {
		k.step = through
		a.endHunt(k, "")
		return nil
	}
	ctx, stop := context.WithCancel(a.life)
	k.stop = stop
	c, v := a.checkCommand(k, k.line, ""), h.list[n]
	return a.errands.do(func() tea.Msg {
		defer stop()
		m := huntedMsg{k: k, n: n}
		m.err = thrown(h.tree, v.ID, cmp.Or(h.tree.First, h.tree.Base), h.test.Version, h.test.Sub, func(dir string) {
			c.Dir = dir
			for range h.need {
				r := c.Run(ctx)
				if m.runs = append(m.runs, r); !r.Passed() {
					return
				}
			}
		})
		return m
	})
}

func (a *App) onHunted(m huntedMsg) tea.Cmd {
	k, h := m.k, m.k.proof.hunt
	v := h.list[m.n]
	name := versionName(v)
	found, how := casefile.Good, "the bug is not there"
	last := check.Run{}
	if len(m.runs) > 0 {
		last = m.runs[len(m.runs)-1]
	}
	switch {
	case k.stopped:
		k.step = through
		a.endHunt(k, "the person stopped it")
		return nil
	case m.err != nil && !errors.Is(m.err, errNoFolder):
		k.step = through
		a.endHunt(k, "a version could not be written: "+m.err.Error())
		return nil
	case len(m.runs) == 0, last.Cut != "", last.Exit != 0 && !last.Found:
		found, how = casefile.Skipped, "the test does not run there"
	case last.Exit != 0:
		found, how = casefile.Bad, "the bug is there"
	}
	h.search.Saw(m.n, found)
	h.lines = append(h.lines, name+": "+how)
	if h.out == nil {
		h.out = map[int]casefile.Seen{}
	}
	h.out[m.n] = casefile.Seen{What: "In " + name + " " + how, Line: k.line, Output: casefile.Trim(last.Output)}
	k.receipt.Runs = append(k.receipt.Runs, check.Run{}) // only to count them
	k.receipt.Asked = max(k.receipt.Asked, len(k.receipt.Runs)+1)
	a.showCheck(k)
	return a.huntOnce(k)
}

// endHunt takes the line of the check away, because what came of it is said in the
// words of the case. No receipt stays: the runs were in many versions.
func (a *App) endHunt(k *checking, why string) {
	if lead := a.tileOf(crew.Lead); lead != nil {
		lead.drop("tool", k.entry)
	}
	k.proof.hunt.ended(k, why)
	a.save()
}

func versionName(v worktree.Older) string {
	return v.ID[:min(8, len(v.ID))] + " “" + canvas.Truncate(textsafe.Line(v.Title), 60) + "”"
}

// hunted says what came of the second proof.
func (m *detective) hunted(k *checking, why string, cannot func(string)) {
	h := k.proof.hunt
	if why != "" {
		m.tell("Border-line did not look through all of the older versions, because " + textsafe.Line(why) + ". So proof 2 is still open.")
		return
	}
	how, at, after := h.search.End()
	seen := []casefile.Seen{{What: "Border-line ran the test in " + plural(len(h.lines), "version"), Line: k.line, Output: strings.Join(h.lines, "\n")}}
	if how == casefile.NoSearch {
		cannot("the test does not show the bug in a folder that has only the files that git knows.")
		m.c.Began.Seen = append(seen, h.out[0])
		return
	}
	if how == casefile.Unknown {
		cannot("the test does not run in too many of the older versions.")
		m.c.Began.Seen = seen
		return
	}
	seen = append(seen, h.out[at])
	day := func(v worktree.Older) string { return v.At.Format("2 January 2006") }
	bad := h.list[at]
	var says string
	switch how {
	case casefile.First:
		says = "It began with " + versionName(bad) + " of " + day(bad) + ". The version before it does not have the bug."
		if at == 0 && bad.Title == worktree.Uncommitted {
			says = "It began with changes of yours that are not committed yet."
		}
	case casefile.Between:
		says = "It began after " + versionName(h.list[after]) + " of " + day(h.list[after]) + ", and is there in " + versionName(bad) + " of " + day(bad) + ". The test does not run in the versions between the two."
	case casefile.Always:
		says = "It was always there. The oldest version that the test runs in has it too: " + versionName(bad) + " of " + day(bad) + "."
	}
	if after >= 0 {
		seen = append(seen, h.out[after])
	}
	m.c.Since(says, false, seen...)
	m.tell("Proof 2 is there. " + says + "\n\n" + strings.Join(h.lines, "\n"))
}

// undone is for the third proof.
func (m *detective) undone(p *pane, why, others string) error {
	t, tree := *m.c.Test, *p.tree
	var now string
	var c worktree.Change
	m.quiet(func() (err error) {
		if now, err = tree.Version(); err == nil && now != t.Version {
			c, err = tree.Step(t.Version, now)
		}
		return err
	}, func(err error) tea.Cmd {
		var touched []string
		for _, f := range c.Paths() {
			if slices.Contains(t.Files, f) {
				touched = append(touched, f)
			}
		}
		switch {
		case err != nil:
			m.tell("The files of the copy can't be read: " + err.Error())
			return nil
		case now == t.Version:
			m.tell("Nothing is switched off in the detective's copy, so there is nothing to prove. Have the detective switch off only the suspect lines, and end its turn.")
			return nil
		case len(touched) > 0:
			m.tell("The files of the test were changed too, so this proves nothing: " + strings.Join(touched, ", ") + ". Have the detective put these back, and switch off only the suspect lines.")
			return nil
		}
		x := casefile.Cause{Where: where(places(string(c.Patch))), Says: strings.TrimSpace(why), Version: now, Patch: casefile.Trim(string(c.Patch)), Others: others}
		if t.Look != "" {
			m.eyes(tree, "Without these lines, is it still wrong?", t.Look+"\n\nThese lines are switched off there:\n"+indent(string(c.Patch)), func(wrong bool) tea.Cmd {
				seen := casefile.Seen{What: "Seen by you", Line: t.Look, Output: x.Patch}
				if wrong {
					m.notIt(x, seen)
					return nil
				}
				return m.back(p, now, func(checkLook) tea.Cmd {
					m.eyes(tree, "The lines are back. Is it wrong again?", t.Look, func(wrong bool) tea.Cmd {
						if !wrong {
							m.tell("With the lines back it is not wrong again, says the person. So nothing is proven.")
							return nil
						}
						m.gone(x, "You looked: without "+x.Where+" it is right, and with it, it is wrong again.", seen)
						return nil
					})
					return nil
				}, nil)
			})
			return nil
		}
		need := t.Need(m.a.cfg.ProofRuns)
		k := m.trial(p, t, need, &trial{
			title: "Run the test without the suspect lines?",
			about: fmt.Sprintf("Proof 3. The detective has switched off the lines below, in its copy. Border-line runs the test %d times without them, and every run has to pass. Then it puts them back itself and runs the test %d times again. Then it has to fail.", need, need),
			diff:  string(c.Patch), want: now,
		})
		var off casefile.Seen
		k.proof.done = func(r check.Receipt) tea.Cmd {
			switch seen := casefile.Took(r); {
			case k.phase == 0 && !r.Counts():
				m.tell(notCounts + "\n\n" + r.Text())
			case k.phase == 0 && !r.AllPass():
				m.notIt(x, seen)
			case k.phase == 0:
				off = seen
				k.step = between
				return m.back(p, now, func(l checkLook) tea.Cmd {
					k.next(t.Line, t.Shows, need, &l)
					return nil
				}, k)
			default:
				v := casefile.Judge(r)
				if v == casefile.Every || v == casefile.Some && t.Sometimes() {
					m.gone(x, fmt.Sprintf("Without %s the test passed %d times. With it back, it failed %d of %d times.", x.Where, need, r.Failed(), len(r.Runs)), off, seen)
					return nil
				}
				m.tell("With the lines back, the test does not show the bug again as before. So nothing is proven.\n\n" + r.Text())
			}
			return nil
		}
		return nil
	})
	return nil
}

func indent(s string) string {
	return "    " + strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n    ")
}

// back puts the switched off lines back: the copy is then just as it was when the
// test showed the bug. k is the check that waits for it, or nil.
func (m *detective) back(p *pane, now string, then func(checkLook) tea.Cmd, k *checking) tea.Cmd {
	tree, to := *p.tree, m.c.Test.Version
	var look checkLook
	m.quiet(func() (err error) {
		if err = tree.GoBack(now, to); err == nil && k != nil {
			look, err = lookFor(tree, k.folder(), k.lines()...)
		}
		return err
	}, func(err error) tea.Cmd {
		if err != nil {
			if k != nil {
				k.step = through
			}
			m.tell("The lines could not be put back: " + err.Error())
			return nil
		}
		return then(look)
	}, p)
	return m.flush()
}

// notIt notes that the bug is there without the suspect lines too.
func (m *detective) notIt(x casefile.Cause, seen casefile.Seen) {
	_, _ = m.c.Pin(casefile.Clue{Text: "Without " + canvas.Truncate(x.Where, 120) + " the bug is still there", Seen: seen})
	m.tell("Without " + x.Where + " the bug is still there, so this alone is not the cause. " + seen.What + ". If two causes work together, have the detective switch off both. Or have it put these lines back.")
}

// gone ticks the third proof.
func (m *detective) gone(x casefile.Cause, says string, seen ...casefile.Seen) {
	m.c.Gone(x, says, seen...)
	text := "Proof 3 is there. " + says
	switch {
	case m.c.Step == casefile.Asking:
		text += " All that can be proven is there, and the person is asked about the fix. Explain the cause to them in words that a beginner understands."
	default:
		text += " Now find out since when it is there: prove began."
	}
	m.tell(text)
}

// step does what is due.
func (m *detective) step() tea.Cmd {
	// Nothing of these copies is put together with other work. The fix goes its own
	// way, see gatherFix.
	for _, t := range m.a.crew.Tasks() {
		if t.Mode == detectiveKey && !t.In {
			m.a.crew.Gathered(t.N)
		}
	}
	m.put()
	if m.open != nil || m.busy {
		return m.flush()
	}
	switch {
	case m.c.Away != "":
		m.comeBack()
	case m.c.MayFix() && m.lost():
	case m.c.Step == casefile.Asking:
		m.askFix()
	case m.stuck:
		m.askStuck()
	case m.c.Step == casefile.Fixing:
		m.testFix()
	case m.c.Step == casefile.Held:
		return tea.Batch(m.flush(), m.gatherFix())
	}
	return m.flush()
}

// flush starts what quiet has put up.
func (m *detective) flush() tea.Cmd {
	cmds := m.later
	m.later = nil
	return tea.Batch(cmds...)
}

const (
	yesFix  = "Yes, fix it"
	noFix   = "No"
	goLook  = "Keep looking"
	oneMore = "Let it try again"
	toBoard = "Back to the board"
)

// chosen is the option that the person has picked, or "" for words of their own.
func chosen(answers map[string][]string) (option, words string) {
	for _, list := range answers {
		if len(list) == 1 {
			for _, x := range []string{yesFix, noFix, goLook, oneMore, toBoard} {
				if strings.EqualFold(x, strings.TrimSpace(list[0])) {
					return x, ""
				}
			}
		}
		words = strings.Join(list, ", ")
	}
	return "", words
}

// askFix asks whether to fix it now.
func (m *detective) askFix() {
	x := m.c.Cause
	w, err := m.wish(wished{Title: "Fix " + x.Where, Task: m.fixWords(), Kind: string(pick.SmallChange)})
	if err != nil {
		return
	}
	w.Files = crew.Who(m.c.Detective)
	text, missing := "Cause proven: "+x.Where+". Fix it now?", ""
	if !m.c.Proven() {
		text = "Strong suspicion: " + x.Where + ". Fix it all the same?"
		missing = "What is missing: " + m.c.Began.Says + "\n"
	}
	k := &ask{id: "fix", question: &provider.Question{ID: "fix", Items: []provider.QuestionItem{{
		ID: "fix", Text: text,
		Options: []provider.Option{
			{Label: yesFix, About: "in a new copy with your files and the test, without the experiments", Preview: missing + "Why, says the agent that leads:\n" + indent(x.Says) + "\nWho fixes it: " + w.Note + "\nIt is told:\n" + w.Text},
			{Label: noFix, About: "this closes the case, and nothing changes"},
			{Label: goLook, About: "back to the clue board"},
		},
	}}}}
	m.ask(k, func(_ provider.Decision, answers map[string][]string) tea.Cmd {
		switch option, words := chosen(answers); option {
		case yesFix:
			return m.startFix(w)
		case noFix:
			m.close("You said no to the fix.")
		default:
			m.c.KeepLooking()
			if words != "" {
				words = " They write: " + words
			}
			m.tell("The person wants you to keep looking." + words)
		}
		return nil
	})
}

func (m *detective) fixWords() string {
	x, t := m.c.Cause, m.c.Test
	s := "A bug has to be fixed. The person says:\n\n" + m.c.Words + "\n\nThe cause is in " + x.Where + ". " + x.Says + "\n\n" +
		"When this was changed, the bug was gone. It is only what proved the cause, and not the fix:\n\n" + strings.TrimSpace(x.Patch) + "\n\n"
	if t.Line != "" {
		s += "This test shows the bug, and passes when it is gone: " + t.Line + "\n"
	} else {
		s += "The person sees the bug here: " + t.Look + "\n"
	}
	if len(t.Files) > 0 {
		s += "These files are for the test. Don't change them: " + strings.Join(t.Files, ", ") + "\n"
	}
	return s + "\nFix the cause, and nothing else. Border-line runs the test itself when you are done."
}

// startFix begins the fix. The detective's copy has to be your files with the test
// and nothing else, because the fix begins with what is in it.
func (m *detective) startFix(w crew.Wish) tea.Cmd {
	p := m.a.tileOf(crew.Who(m.c.Detective))
	if p == nil || p.tree == nil {
		m.c.KeepLooking()
		m.tell(noThread)
		return nil
	}
	tree, to := *p.tree, m.c.Test.Version
	m.quiet(func() error {
		now, err := tree.Version()
		if err == nil {
			err = tree.GoBack(now, to)
		}
		return err
	}, func(err error) tea.Cmd {
		if err != nil {
			m.c.KeepLooking()
			m.tell("The fix could not start, because the detective's copy could not be put back as it was: " + err.Error())
			return nil
		}
		if n := m.a.crew.Give([]crew.Wish{w}); len(n) > 0 {
			m.tested, m.handed, m.inLead = false, false, false
			m.c.Fix("t" + strconv.Itoa(n[0]))
			m.a.save()
		}
		return nil
	}, p)
	return m.flush()
}

// testFix has the checker look at the fix, once after each turn of its thread.
func (m *detective) testFix() {
	n := m.a.number(crew.Who(m.c.Fixer))
	p := m.a.tileOf(crew.Who(m.c.Fixer))
	if m.a.crew.State(n) != crew.Finished {
		m.tested = false // it works on it, so there is something new to look at
		return
	}
	if p == nil || p.tree == nil || p.atWork() || p.moving || len(m.a.checks.list) > 0 || m.tested {
		return
	}
	m.tested = true
	t, x, tree := *m.c.Test, *m.c.Cause, *p.tree
	var now string
	var c worktree.Change
	m.quiet(func() (err error) {
		if now, err = tree.Version(); err == nil {
			c, err = tree.Step(t.Version, now)
		}
		return err
	}, func(err error) tea.Cmd {
		var touched []string
		for _, f := range c.Paths() {
			if slices.Contains(t.Files, f) {
				touched = append(touched, f)
			}
		}
		switch {
		case err != nil:
			m.tell("The fix can't be read: " + err.Error())
			return nil
		case now == m.c.Tested:
			return nil // the result is there already, from before the window closed
		case len(touched) > 0:
			m.holds(false, now, casefile.Seen{What: "It has changed the test itself: " + strings.Join(touched, ", ")})
			return nil
		}
		none := " No command for the project's other tests is known, so only this says whether the fix holds."
		rest := func(k *checking, r check.Receipt) tea.Cmd {
			seen := casefile.Took(r)
			switch {
			case !r.Counts():
				m.tell(notCounts + "Ask for the proof fix once more.\n\n" + r.Text())
			case r.AllPass():
				m.holds(true, k.last.version, seen)
			default:
				return m.before(k, p, seen)
			}
			return nil
		}
		others := &trial{
			title: "Run the project's other tests on the fix?",
			about: "Nothing that worked before may fail now. If they fail, Border-line also runs them once on your files as they were before the fix, in the same copy, and puts the fix back.",
			want:  now,
		}
		if t.Look != "" {
			what := t.Look
			if x.Others == "" {
				what += "\n\n" + strings.TrimSpace(none)
			}
			m.eyes(tree, "With the fix, is it still wrong?", what, func(wrong bool) tea.Cmd {
				seen := casefile.Seen{What: "Seen by you", Line: t.Look}
				var then string
				m.quiet(func() (err error) { then, err = tree.Version(); return err }, func(err error) tea.Cmd {
					switch {
					case err != nil || then != now:
						m.tested = false // it was not this one that they looked at
						m.tell("The fix changed while the person looked at it, so their answer doesn't count. They are asked again.")
					case wrong || x.Others == "":
						m.holds(!wrong, now, seen)
					default:
						k := m.trial(p, casefile.Test{Line: x.Others}, 1, others)
						others.done = func(r check.Receipt) tea.Cmd { return rest(k, r) }
					}
					return nil
				})
				return m.flush()
			})
			return nil
		}
		need := t.Need(m.a.cfg.ProofRuns)
		proof := &trial{title: "Run the tests on the fix?", want: now, also: x.Others,
			about: fmt.Sprintf("Does the fix hold? The first command is the test that showed the bug. It has to pass %d times.", need)}
		if x.Others != "" {
			proof.about += " Then the second one runs the project's other tests. " + others.about
		} else {
			proof.about += none
		}
		k := m.trial(p, t, need, proof)
		proof.done = func(r check.Receipt) tea.Cmd {
			switch {
			case k.phase > 0:
				return rest(k, r)
			case !r.Counts():
				m.tell(notCounts + "Ask for the proof fix once more.\n\n" + r.Text())
			case !r.AllPass():
				m.holds(false, k.last.version, casefile.Took(r))
			case x.Others == "":
				m.holds(true, k.last.version, casefile.Took(r))
			default:
				k.next(x.Others, "", 1, nil)
			}
			return nil
		}
		return nil
	})
}

// before runs the project's other tests on the files from before the fix, to see
// whether the fix has broken them. It does so in the same copy, because what git
// ignores there, such as installed packages, can matter for them.
func (m *detective) before(k *checking, p *pane, seen casefile.Seen) tea.Cmd {
	k.step = between
	ctx, stop := context.WithCancel(m.a.life)
	k.stop = stop
	tree, tested := *p.tree, k.last.version
	c := m.a.checkCommand(k, k.line, k.folder())
	var r check.Run
	m.c.Away = tested // so that the fix comes back even if the window closes now
	m.a.save()
	m.quiet(func() error {
		defer stop()
		if err := tree.GoBack(tested, cmp.Or(tree.First, tree.Base)); err != nil {
			return err
		}
		if isDir(c.Dir) {
			r = c.Run(ctx)
		} else {
			r.Cut = errNoFolder.Error() + "."
		}
		return comesBack(tree, tested)
	}, func(err error) tea.Cmd {
		k.step = through
		if err == nil {
			m.c.Away = ""
		}
		switch {
		case err != nil || r.Cut != "" || k.stopped:
			why := cmp.Or(r.Cut, "It was stopped.")
			if err != nil {
				why = err.Error()
			}
			m.tell("The project's other tests fail with the fix. Whether they failed before could not be seen: " + why + " Ask for the proof fix once more.\n\n" + seen.Output)
		case r.Passed():
			seen.What = "The project's other tests passed before the fix, and fail with it"
			m.holds(false, tested, seen)
		default:
			m.bothFail(tested, seen, casefile.Trim(r.Output))
		}
		m.a.save()
		return nil
	}, p)
	return m.flush()
}

// comesBack makes the files of a copy those of a version, whatever they are now.
func comesBack(tree worktree.Tree, to string) error {
	now, err := tree.Version()
	if err == nil {
		err = tree.GoBack(now, to)
	}
	return err
}

// comeBack does so for a fix that was away when the window closed or the mode paused.
func (m *detective) comeBack() {
	p := m.a.tileOf(crew.Who(m.c.Fixer))
	if p == nil || p.tree == nil {
		m.lost()
		return
	}
	if p.atWork() || p.moving {
		return
	}
	tree, to := *p.tree, m.c.Away
	m.quiet(func() error { return comesBack(tree, to) }, func(err error) tea.Cmd {
		if m.c.Away = ""; err != nil {
			m.tell("The files of the fix could not be put back into its copy: " + err.Error())
		}
		m.a.save()
		return nil
	}, p)
}

// bothFail asks the person, because the exit codes don't say whether the fix has broken
// something that worked.
func (m *detective) bothFail(tested string, seen casefile.Seen, before string) {
	m.ask(&ask{id: "others", approval: &provider.Approval{
		Question: "The project's other tests failed before the fix too. Does it count all the same?",
		Subject:  "With the fix:\n" + indent(seen.Output) + "\n\nBefore the fix:\n" + indent(before),
		Reason:   "Yes when the same tests fail in both. No when something fails only with the fix.",
	}}, func(d provider.Decision, _ map[string][]string) tea.Cmd {
		seen.What = "The project's other tests fail with the fix. They did before too, and you said that it counts all the same"
		if d == provider.Deny {
			seen.What = "The project's other tests fail with the fix, and you said that this comes from the fix"
		}
		m.holds(d != provider.Deny, tested, seen)
		return nil
	})
}

// lost notices when the thread that fixes, or its copy, is gone for good. The person
// is asked about the fix again then.
func (m *detective) lost() bool {
	p := m.a.tileOf(crew.Who(m.c.Fixer))
	state := m.a.crew.State(m.a.number(crew.Who(m.c.Fixer)))
	if m.inLead || state != crew.Broken && (state != crew.Finished || p != nil && p.tree != nil) {
		return false
	}
	m.stuck, m.handed = false, false
	m.c.Lost()
	m.tell("The fix is gone, because its thread could not go on or its tile was closed. The person is asked again whether to fix the bug.")
	return true
}

// holds notes how this version of the fix did.
func (m *detective) holds(ok bool, version string, seen casefile.Seen) {
	m.c.Holds(ok, version, seen)
	switch {
	case ok:
		m.tell("The fix holds. " + seen.What + ". The person looks at it next, and puts it into their folder. Tell them in plain words what was changed.")
	case m.c.Failed >= 2:
		m.stuck = true
		m.tell("The fix does not hold. " + seen.What + ". That was the second one, so the person is asked how it goes on. End your turn.\n\n" + seen.Output)
	default:
		m.tell("The fix does not hold. " + seen.What + ". Write to " + m.c.Fixer + " what went wrong. Border-line looks at the fix again when it is done.\n\n" + seen.Output)
	}
}

func (m *detective) askStuck() {
	k := &ask{id: "stuck", question: &provider.Question{ID: "stuck", Items: []provider.QuestionItem{{
		ID: "stuck", Text: fmt.Sprintf("%d fixes did not hold. How shall it go on?", m.c.Failed),
		Options: []provider.Option{
			{Label: oneMore, About: "the same thread fixes it once more"},
			{Label: toBoard, About: "perhaps the cause is another one"},
			{Label: noFix, About: "this closes the case, and nothing changes"},
		},
	}}}}
	m.ask(k, func(_ provider.Decision, answers map[string][]string) tea.Cmd {
		m.stuck = false
		option, words := chosen(answers)
		if words != "" {
			words = " They write: " + words
		}
		switch option {
		case noFix:
			m.close("You stopped after " + strconv.Itoa(m.c.Failed) + " fixes that did not hold.")
		case toBoard:
			m.c.KeepLooking()
			m.tell("The person wants you to go back to the board. The cause has to be proven anew.")
		default:
			m.tell("The person lets " + m.c.Fixer + " try once more. Write to it what went wrong." + words)
		}
		return nil
	})
}

// gatherFix puts the fix into the lead's copy, for the usual look at all of the work.
// Right before that it looks whether it is still the one that was tested.
func (m *detective) gatherFix() tea.Cmd {
	if m.handed {
		return nil
	}
	t, ok := m.a.crew.Task(m.a.number(crew.Who(m.c.Fixer)))
	p, lead := m.a.tileOf(crew.Who(m.c.Fixer)), m.a.tileOf(crew.Lead)
	again := func() {
		m.c.Step, m.c.Tested, m.tested = casefile.Fixing, "", false
		m.tell("The fix has changed since it was tested, so Border-line tests it again.")
	}
	if !ok || p == nil || p.tree == nil {
		return nil // lost sees to it
	}
	if m.a.crew.State(t.N) != crew.Finished {
		again()
		return nil
	}
	if p.atWork() || p.moving || !m.a.canGather(lead) {
		return nil
	}
	tree, leads := *p.tree, *lead.tree
	var now string
	var mixed []string
	m.quiet(func() (err error) {
		if now, err = tree.Version(); err != nil {
			return err
		}
		c, err := leads.Changes()
		if err != nil || c.Empty() {
			return err
		}
		// What is just as in the fix is the fix, from before the window closed.
		d, err := tree.Step(now, c.To)
		for _, f := range c.Paths() {
			if slices.Contains(d.Paths(), f) {
				mixed = append(mixed, f)
			}
		}
		return err
	}, func(err error) tea.Cmd {
		switch {
		case err != nil:
			m.c.Step = casefile.Fixing
			m.tell("The fix can't be read: " + err.Error())
			return nil
		case now != m.c.Tested:
			again()
			return nil
		case !m.a.canGather(lead):
			return nil // step comes again
		}
		if len(mixed) > 0 {
			lead.say("The copy of the agent that leads had changes of its own before the fix came. They were not tested with it: " + textsafe.Line(strings.Join(mixed, ", ")) + ".")
		}
		m.handed = true
		title := "The fix holds. Look at it, to put it into your folder?"
		if m.c.Cause.Others == "" {
			title = "The fix holds in the test for this bug. No other tests ran. Look at it, to put it into your folder?"
		}
		return m.a.gatherThese(lead, []crew.Task{t}, title, func(ok bool) { m.inLead = ok })
	})
	return m.flush()
}

// kept closes the case when the fix is in the person's folder.
func (m *detective) kept(p *pane) tea.Cmd {
	if m.c.Step == casefile.Held && (m.a.isLead(p) && m.inLead || threadIs(p, m.c.Fixer)) {
		m.close("The fix is in your folder.")
	}
	return nil
}

func (m *detective) close(how string) {
	m.c.Close(how)
	if lead := m.a.tileOf(crew.Lead); lead != nil {
		lead.say("The case is closed. " + how + "\n" + textsafe.Reveal(m.summary()))
	}
	m.a.crew.Note(crew.Lead, "The case is closed. "+how)
}
