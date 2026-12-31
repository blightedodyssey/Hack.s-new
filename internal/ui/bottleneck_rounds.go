package ui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/bottleneck"
	"github.com/blightedodyssey/hack.s/internal/check"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// What is due when in a round. Each measurement goes through a check (check.go), with
// its box and its yes.

// step does what is due.
func (m *narrow) step() tea.Cmd {
	f, a := m.f, m.a
	for _, t := range a.crew.Tasks() {
		if t.Mode == bottleneckKey && !t.In {
			a.crew.Gathered(t.N) // it goes its own way, see join
		}
	}
	m.put()
	save := m.keepProject()
	lead := a.tileOf(crew.Lead)
	if m.checking() || lead == nil || lead.tree == nil {
		return tea.Batch(save, m.flush())
	}
	// What begins here goes on with the next message, so there has to be one.
	again := func() tea.Msg { return redealMsg{} }
	var cmd tea.Cmd
	switch f.Stage {
	case bottleneck.Before:
		if !m.fresh {
			m.renew(lead)
			break
		}
		m.measure(lead)
		cmd = again
	case bottleneck.After:
		m.measure(lead)
		cmd = again
	case bottleneck.Looking:
		if m.look() {
			cmd = again
		}
	case bottleneck.Picking:
		m.askPick()
	case bottleneck.Yours:
		m.askYou()
	case bottleneck.Working:
		cmd = m.join(lead)
	case bottleneck.Joining:
		cmd = m.gatherWork(lead)
	case bottleneck.Result:
		m.askResult(lead)
	case bottleneck.Keeping:
		if a.dialog == nil && !lead.keeping && !lead.moving {
			f.Stage = bottleneck.Result // they closed the box
		}
	case bottleneck.Next:
		m.askNext()
	case bottleneck.Stuck:
		m.askStuck()
	}
	return tea.Batch(save, cmd, m.flush())
}

// look has a thread look for the bottleneck, once in each round and once more when they
// were wrong. The person said yes to that in the start box, or with their last answer.
// When that thread is lost, they are asked.
func (m *narrow) look() bool {
	if who := crew.Who(m.f.Scout); who != "" {
		_, there := m.a.crew.Task(m.a.number(who))
		if s := m.a.crew.State(m.a.number(who)); !there || s == crew.Broken || s == crew.Halted {
			m.askLook("The one who looks for the bottleneck did not get to its end.")
		}
		return false
	}
	w, err := m.scout()
	if err != nil {
		m.askLook("Nobody can look for the bottleneck now: " + sentence(err))
		return false
	}
	n := m.a.crew.Give([]crew.Wish{w})
	if len(n) == 0 {
		return false
	}
	m.f.Scout = "t" + strconv.Itoa(n[0])
	m.a.save()
	return true
}

func (m *narrow) askLook(why string) {
	const another = "Have another one look"
	anew := func() tea.Cmd { m.f.Scout = ""; return nil }
	m.options("look", "Who looks for the bottleneck now?", why,
		[]provider.Option{{Label: another, About: "it changes nothing"}, {Label: notForNow, About: "the mode is paused"}},
		map[string]func() tea.Cmd{another: anew, notForNow: m.a.pauseMode},
		func(words string) { anew(); m.tell("The person writes: " + words) })
}

// renew gives the lead's copy the files of the person's folder, before a round is
// measured. They can have changed something there, or taken the last work out again.
// Work that is only in this copy stays until they say what becomes of it.
func (m *narrow) renew(lead *pane) {
	if lead.atWork() || lead.moving {
		return // step comes back to it
	}
	tree, was := *lead.tree, ""
	if m.f.Last != nil {
		was = m.f.Last.Version // that is in the folder, or they took it out themselves
	}
	var only []string
	var now string
	bring := func() error {
		to, err := worktree.Start(tree.Root)
		if err != nil {
			return err
		}
		return tree.GoBack(now, to)
	}
	brought := func(err error) tea.Cmd {
		if m.fresh = err == nil; err != nil {
			const retry = "Try again"
			m.options("renew", "The copy of the agent that leads can't be made like your folder. Try again?", sentence(err),
				[]provider.Option{{Label: retry, About: "nothing has changed"}, {Label: notForNow, About: "the mode is paused"}},
				map[string]func() tea.Cmd{retry: func() tea.Cmd { return nil }, notForNow: m.a.pauseMode},
				func(words string) { m.tell("The person writes: " + words) })
		}
		return nil
	}
	m.quiet(func() (err error) {
		if now, err = tree.Version(); err != nil {
			return err
		}
		if now != was {
			c, err := tree.Changes()
			if err != nil {
				return err
			}
			if only = tree.Missing(c.Files); len(only) > 0 {
				return nil
			}
		}
		return bring()
	}, func(err error) tea.Cmd {
		if err != nil || len(only) == 0 {
			return brought(err)
		}
		names := make([]string, 0, len(only))
		for _, x := range only {
			names = append(names, x[2:])
		}
		const drop = "Take them out"
		m.options("only", "Files in the copy of the agent that leads are not in your folder. Take them out?",
			"They would be measured too:\n"+indent(textsafe.Line(strings.Join(names, ", ")))+"\nTo keep them, pause the mode and put them into your folder first.",
			[]provider.Option{{Label: notForNow, About: "the mode is paused, and they stay"}, {Label: drop, About: "only out of that copy"}},
			map[string]func() tea.Cmd{notForNow: m.a.pauseMode, drop: func() tea.Cmd {
				m.quiet(bring, brought, lead)
				return m.flush()
			}}, func(words string) { m.tell("The person writes: " + words) })
		return nil
	}, lead)
}

// measure measures the goal before the work or after it, always in the same way.
func (m *narrow) measure(lead *pane) {
	f, g, tree := m.f, m.f.Gauge, *lead.tree
	before := f.Stage == bottleneck.Before
	done := func(got bottleneck.Measure, why string) {
		m.fresh = false
		switch {
		case before && why != "":
			f.Stage, f.Gauge = bottleneck.Setting, nil
			m.tell("The goal is not measured: " + why + " Say with measure_goal how to do it instead, and ask the person if you don't know what they want.")
		case before:
			f.Measured(got)
			m.measured()
		case why != "":
			f.After, f.Cannot, f.Stage = nil, why, bottleneck.Result
		default:
			f.After, f.Cannot, f.Stage = &got, "", bottleneck.Result
			if f.Moved() {
				m.opens()
			}
		}
		m.a.save()
	}
	list := g.Series(m.a.cfg.MeasureRuns)
	if len(list) == 0 { // the person looks, and nothing runs
		m.look1(tree, bottleneck.Measure{}, before, done)
		return
	}
	title, about := "Measure the goal like this?", "This is how it is measured from now on, before and after each change: "+m.how()
	if !before {
		title, about = "Measure again, in the same way?", "The work is in the copy of the agent that leads. These are the commands from before."
	}
	proof := &trial{title: title, about: about, alone: g.Kind == bottleneck.Seconds, makes: true}
	for _, x := range list {
		proof.more = append(proof.more, x.Line)
	}
	k := &checking{in: lead, who: lead.who, line: list[0].Line, times: list[0].Times, limit: usualLimit * time.Minute, proof: proof}
	var got bottleneck.Measure
	var runs []check.Run
	proof.saw = func(r check.Run) { runs = append(runs, r) }
	proof.no = func() { done(got, "The person said no, or it could not run.") }
	// The box shows these files, and the yes is for them. When one is another one than
	// last time, it says so.
	var first []check.File
	proof.fits = func(l checkLook) bool {
		first = l.files
		if got.Changed = bottleneck.Changed(g.Files, bottleneck.Marks(l.files, nil)); len(got.Changed) == 0 {
			return true
		}
		proof.title = "What measures the goal has changed. Measure all the same?"
		proof.about = "These files are not as they were the last time: " + textsafe.RevealLine(strings.Join(got.Changed, ", ")) +
			"\nSay yes only if they are what should get better. Say no if they decide how it is measured, because then the numbers would not fit together."
		return true
	}
	proof.done = func(r check.Receipt) tea.Cmd {
		i, last := k.phase, runs
		runs = nil
		if !r.Counts() {
			done(got, "The runs don't count. "+r.Cut)
			return nil
		}
		if err := g.Add(&got, i, last); err != nil {
			done(got, sentence(err))
			return nil
		}
		if i+1 < len(list) {
			k.next(list[i+1].Line, "", list[i+1].Times, nil)
			return nil
		}
		if got.Version = k.last.version; before {
			g.Files = bottleneck.Marks(first, k.last.files)
		} else if g.Kind == bottleneck.Person {
			m.look1(tree, got, before, done)
			return m.flush()
		}
		done(got, "")
		return nil
	}
	m.a.wantTrial(k)
}

// look1 is for a goal that only the person can see.
func (m *narrow) look1(tree worktree.Tree, got bottleneck.Measure, before bool, done func(bottleneck.Measure, string)) {
	m.quiet(func() (err error) { got.Version, err = tree.Version(); return err }, func(err error) tea.Cmd {
		if err != nil {
			done(got, sentence(err))
			return nil
		}
		if before {
			done(got, "")
			return nil
		}
		m.ask(&ask{id: eyes, approval: &provider.Approval{
			Question: "Is it better now?",
			Subject:  "The goal:\n" + indent(m.f.Goal) + "\n\nLook at this:\n" + indent(m.f.Gauge.Look) + "\n\nThe work is in this folder:\n    " + tree.Path,
			Reason:   "No command can measure this, so your answer is the result.",
		}}, func(d provider.Decision, _ map[string][]string) tea.Cmd {
			if got.Better = "yes"; d == provider.Deny {
				got.Better = "no"
			}
			done(got, "")
			return nil
		})
		return nil
	})
}

// how says in a sentence how the goal is measured.
func (m *narrow) how() string {
	g := m.f.Gauge
	s := ""
	switch g.Kind {
	case bottleneck.Person:
		s = "you look, and say whether it is better."
	case bottleneck.Seconds:
		s = "how long the first command takes, the middle one of " + plural(m.a.cfg.MeasureRuns, "run") + ". The goal is " + g.Aim() + ". It waits until no agent works, because that would slow it down."
	case bottleneck.Number:
		s = "the number in the last line that the first command prints, the middle one of " + plural(m.a.cfg.MeasureRuns, "run") + ". The goal is " + textsafe.Line(g.Aim()) + "."
	case bottleneck.YesNo:
		s = "whether the first command passes."
	case bottleneck.Steps:
		s = "how many of these steps pass:"
		for _, x := range g.Steps {
			s += "\n    " + textsafe.Line(x.Title)
		}
	}
	if g.Others != "" {
		s += "\nThe last command runs the project's tests. If they passed before and fail after, the work is not good, whatever the number says."
	}
	return s
}

// measured says what came of the first measurement of a round.
func (m *narrow) measured() {
	f := m.f
	if f.Stage == bottleneck.Reached {
		m.reached()
		return
	}
	m.tell("The goal is at " + f.Gauge.Says(f.Before) + " now, and has to be " + f.Gauge.Aim() + ". A thread looks for what holds it up. When its report is there, name it with name_bottleneck.")
}

func (m *narrow) reached() {
	f := m.f
	s := "The goal is reached: " + f.Gauge.Says(f.Now()) + ". Bottleneck stops here."
	if n := len(f.NotNow); n > 0 {
		s += " " + plural(n, "thing") + " stay on the list for this project."
	}
	if lead := m.a.tileOf(crew.Lead); lead != nil {
		lead.say(textsafe.Line(s))
	}
	m.a.crew.Note(crew.Lead, "The goal of the person is reached, so the mode Bottleneck is over. Don't start more work for it.")
}

// options is a question of this mode. Words of the person's own go to other.
func (m *narrow) options(id, text, preview string, list []provider.Option, then map[string]func() tea.Cmd, other func(words string)) {
	list[0].Preview = preview
	m.ask(&ask{id: id, question: &provider.Question{ID: id, Items: []provider.QuestionItem{{ID: id, Text: text, Options: list}}}},
		func(_ provider.Decision, answers map[string][]string) tea.Cmd {
			for _, said := range answers {
				words := strings.TrimSpace(strings.Join(said, ", "))
				for label, do := range then {
					if strings.EqualFold(label, words) {
						return do()
					}
				}
				other(words)
			}
			return nil
		})
}

// askPick shows the one bottleneck, and the others below it.
func (m *narrow) askPick() {
	f := m.f
	x := f.Cards[0]
	text := "This holds up the rest: " + textsafe.Line(x.Title) + ". Work on it, and only on it?"
	switch {
	case x.You != "":
		text = "The bottleneck is you: " + textsafe.Line(x.Title) + ". Is that right?"
	case f.Equal:
		text = "Two look equally bad. Which one first?"
	}
	why := "Why, says the agent that leads:\n" + indent(x.Why)
	if x.Seen != "" {
		why += "\nWhat is behind it:\n" + indent(textsafe.Line(x.Seen))
	}
	if x.You != "" {
		why += "\nWhat you have to do:\n" + indent(x.You)
	} else {
		why += "\nFirst without building something new:\n" + indent(f.Squeeze)
	}
	then := map[string]func() tea.Cmd{}
	var list []provider.Option
	for i, y := range f.Cards {
		label, about := textsafe.Line(y.Title), "all else waits"
		if i > 0 {
			about = "waits, unless you pick it. " + textsafe.Line(y.Why)
		}
		list = append(list, provider.Option{Label: label, About: about})
		then[label] = func() tea.Cmd {
			f.Pick(i)
			m.idle = false
			m.picked1()
			return nil
		}
	}
	missed := func(words string) {
		f.Missed()
		if words != "" {
			words = " They write: " + words
		}
		m.tell("None of these is the bottleneck, says the person." + words + " A thread looks again. When its report is there, name another one.")
	}
	const none = "None of these"
	list = append(list, provider.Option{Label: none, About: "it looks again. Or write what is missing"})
	then[none] = func() tea.Cmd { missed(""); return nil }
	m.options("pick", text, why, list, then, missed)
}

// picked1 tells the lead which one it is.
func (m *narrow) picked1() {
	f := m.f
	x := f.The()
	if x.You != "" {
		m.tell("The person is the bottleneck: " + x.Title + ". They have to do this: " + x.You + " Start no work. Help them if they ask.")
		return
	}
	s := "The bottleneck is: " + x.Title + ". Everything else is not now. "
	if f.Squeeze != "" {
		s += "First try this, without building something new: " + f.Squeeze + " "
	}
	m.tell(s + "Give out the work with give_work. Only build something if that isn't enough.")
}

// askYou waits for the person. Nothing else starts.
func (m *narrow) askYou() {
	x := m.f.The()
	const done, other = "Done, measure again", "It is something else"
	m.options("you", "It's you: "+textsafe.Line(x.Title), "What you have to do:\n"+indent(x.You)+"\nWhy, says the agent that leads:\n"+indent(x.Why)+"\nUntil then nothing starts.",
		[]provider.Option{{Label: done, About: "then it looks for the next one"}, {Label: other, About: "it looks again"}, {Label: notForNow, About: "the mode is paused"}},
		map[string]func() tea.Cmd{
			done: func() tea.Cmd { m.f.Begin(); return nil },
			other: func() tea.Cmd {
				m.f.Missed()
				m.tell("It is not the person, they say. A thread looks again.")
				return nil
			},
			notForNow: m.a.pauseMode,
		}, func(words string) { m.tell("The person is asked to do this: " + x.You + " They write: " + words) })
}

const notForNow = "Not for now"

// join begins to put the work together, when all threads are through with it.
func (m *narrow) join(lead *pane) tea.Cmd {
	f, a := m.f, m.a
	f.Threads = slices.DeleteFunc(f.Threads, func(who string) bool { _, ok := a.crew.Task(a.number(crew.Who(who))); return !ok })
	done := false
	for _, who := range f.Threads {
		switch a.crew.State(a.number(crew.Who(who))) {
		case crew.Finished:
			done = true
		case crew.Broken, crew.Halted:
		default:
			m.idle = false
			return nil
		}
	}
	if !done || m.idle || !a.canGather(lead) {
		return nil
	}
	f.Stage = bottleneck.Joining
	return m.gatherWork(lead)
}

// gatherWork puts it into the lead's copy, where it is measured.
func (m *narrow) gatherWork(lead *pane) tea.Cmd {
	f, a := m.f, m.a
	if !a.canGather(lead) {
		return nil
	}
	var list []crew.Task
	for _, who := range f.Threads {
		if t, ok := a.crew.Task(a.number(crew.Who(who))); ok && a.crew.State(t.N) == crew.Finished {
			list = append(list, t)
		}
	}
	gen := m.gen
	m.busy = true
	return a.gatherThese(lead, list, "", func(ok bool) {
		if m.busy = false; gen != m.gen {
			return
		}
		if f.Stage = bottleneck.After; !ok {
			f.Stage, f.After, f.Cannot = bottleneck.Result, nil, "Not all of the work could be put together."
		}
		a.save()
	})
}

const (
	lookAtIt = "Look at it, to put it into your folder"
	dropIt   = "Don't keep it"
	goOnWith = "Let them go on"
	andAgain = "Measure again"
)

// askResult shows before and after.
func (m *narrow) askResult(lead *pane) {
	f, g := m.f, m.f.Gauge
	verdict := g.Compare(f.Before, f.After)
	from, to := textsafe.Line(g.Says(f.Before)), textsafe.Line(g.Says(f.After))
	keep := provider.Option{Label: lookAtIt, About: "with keep and undo as always"}
	drop := provider.Option{Label: dropIt, About: "it leaves the copy of the agent that leads, and stays in the threads' own"}
	more := provider.Option{Label: goOnWith, About: "or write what they should do"}
	var text, why string
	var list []provider.Option
	switch {
	case f.Cannot != "":
		text, why = "It could not be measured. Keep the work?", "not measured"
		list = []provider.Option{drop, {Label: andAgain, About: "in the same way"}, more}
	case verdict == bottleneck.Better:
		text = "It moved, from " + from + " to " + to + "."
		if g.Kind == bottleneck.Person {
			text = "It moved, you said."
		}
		list = []provider.Option{keep, drop, more}
	case verdict == bottleneck.Broke:
		text, why = "The project's tests passed before, and fail now. This can't be kept.", "the project's tests failed with it"
		list = []provider.Option{drop, more}
	default:
		text, why = "It did not move. This was not the bottleneck, or not the right work.", "it did not move, from "+from+" to "+to
		if verdict == bottleneck.Worse {
			text, why = "It got worse, from "+from+" to "+to+".", "it got worse, from "+from+" to "+to
		}
		keep.Label = "Keep it all the same"
		list = []provider.Option{drop, more, keep}
	}
	goOn := func(words string) tea.Cmd {
		return m.takeBack(lead, func() {
			f.Stage, f.After, f.Cannot, m.idle = bottleneck.Working, nil, "", true
			s := "The work is not good enough yet: " + why + "."
			if why == "" {
				s = "The person wants more of it before they keep it."
			}
			if words != "" {
				s += " They write: " + words
			}
			m.tell(s + " Write to the threads what is missing, or give out other work on the same bottleneck. When they are done, Border-line measures again.")
		})
	}
	var wrote string
	then := map[string]func() tea.Cmd{
		dropIt: func() tea.Cmd {
			return m.takeBack(lead, func() {
				if why == "" {
					why = "the person did not want it"
				}
				f.Dropped(why)
				m.tell("The work is not kept: " + why + ". That is noted. " + map[bool]string{true: "It was the second one, so the person is asked how it goes on. End your turn.", false: "A thread looks again. When its report is there, name another one with name_bottleneck."}[f.Stage == bottleneck.Stuck])
			})
		},
		goOnWith: func() tea.Cmd { return goOn("") },
		andAgain: func() tea.Cmd { f.Stage, f.Cannot = bottleneck.After, ""; return nil },
	}
	if keep.Label != "" && verdict != bottleneck.Broke && f.Cannot == "" {
		then[keep.Label] = func() tea.Cmd { return m.keep(lead) }
	}
	m.options("result", text, m.beside(), list, then, func(words string) { wrote = words })
	// Words of their own are for the threads.
	inner := m.open.ours
	m.open.ours = func(d provider.Decision, answers map[string][]string) tea.Cmd {
		cmd := inner(d, answers)
		if wrote != "" {
			cmd = tea.Batch(cmd, goOn(wrote), m.flush())
		}
		return cmd
	}
}

// keep opens the usual box, if the copy is still as it was measured.
func (m *narrow) keep(lead *pane) tea.Cmd {
	f, tree, now := m.f, *lead.tree, ""
	m.quiet(func() (err error) { now, err = tree.Version(); return err }, func(err error) tea.Cmd {
		switch {
		case err != nil:
			lead.fail("The copy of the agent that leads could not be read: " + textsafe.Line(err.Error()))
			return nil // step asks again
		case now != f.After.Version:
			lead.say("The files have changed since they were measured, so they are measured again first.")
			f.Stage = bottleneck.After
			return nil
		}
		f.Stage = bottleneck.Keeping
		return m.a.keep(lead)
	})
	return m.flush()
}

// beside are before and after side by side, and what was done.
func (m *narrow) beside() string {
	f, g := m.f, m.f.Gauge
	row := func(what, a, b string) string {
		pad := func(s string, n int) string { return s + strings.Repeat(" ", max(1, n-len([]rune(s)))) }
		return pad(what, 10) + pad(textsafe.Line(a), 24) + textsafe.Line(b) + "\n"
	}
	s := row("", "BEFORE", "AFTER") + row("The goal", g.Says(f.Before), g.Says(f.After))
	tests := func(x *bottleneck.Measure) string {
		if x == nil {
			return "not run"
		}
		return map[string]string{"ok": "pass", "failed": "fail"}[x.Others]
	}
	if g.Others != "" {
		s += row("Tests", tests(f.Before), tests(f.After))
	}
	s += "It should be " + textsafe.Line(g.Aim()) + ".\n"
	if f.Cannot != "" {
		s += textsafe.Line(f.Cannot) + "\n"
	}
	if f.After != nil && len(f.After.Changed) > 0 {
		s += "These files of the check are not as they were before, and you said yes to that: " + textsafe.Line(strings.Join(f.After.Changed, ", ")) + "\n"
	}
	if x := g.Spread(f.After); x != "" {
		s += "Each is " + textsafe.Line(x) + ". A smaller change is no change.\n"
	}
	if g.Others == "" {
		s += "No command for the project's tests is known, so nobody knows whether something else broke.\n"
	}
	if f.Before.Others == "failed" {
		s += "The project's tests failed before the work too, so they don't say whether it broke something.\n"
	}
	s += "What was done:"
	for _, who := range f.Threads {
		s += "\n    " + textsafe.Line(m.a.titleOf(crew.Who(who)))
	}
	if f.After != nil && f.After.Output != "" {
		s += "\nWhat the tests print:\n" + indent(f.After.Output)
	}
	return s
}

// takeBack makes the lead's copy what it was before the work came.
func (m *narrow) takeBack(lead *pane, then func()) tea.Cmd {
	if lead.tree == nil || lead.atWork() || lead.moving {
		m.a.flash("The agent that leads is in the middle of something. Answer again when it is done.")
		return nil // step asks again
	}
	tree, to := *lead.tree, m.f.Before.Version
	m.quiet(func() error { return comesBack(tree, to) }, func(err error) tea.Cmd {
		if err != nil {
			lead.fail("The work could not be taken out of the copy of the agent that leads: " + textsafe.Line(err.Error()))
			return nil
		}
		then()
		m.a.save()
		return nil
	}, lead)
	return m.flush()
}

// kept goes on when the work is in the person's folder.
func (m *narrow) kept(p *pane) tea.Cmd {
	f := m.f
	if !m.a.isLead(p) || f.Stage != bottleneck.Keeping || f.After == nil {
		return nil
	}
	if m.open != nil {
		p.answered(m.open)
		m.open = nil
	}
	if f.Kept(); f.Stage == bottleneck.Reached {
		m.reached()
	}
	return nil
}

// askNext asks before it goes on, so that it can't run away with the person's usage.
func (m *narrow) askNext() {
	f := m.f
	s, text := "The work is in your folder, although it did not move the goal.", "Look for the bottleneck again?"
	if n := len(f.Done); n > 0 && f.Moved() {
		x := f.Done[n-1]
		s, text = "Gone: "+textsafe.Line(x.Title)+", from "+textsafe.Line(x.From)+" to "+textsafe.Line(x.To)+".", "The bottleneck is now somewhere else. Look for the next one?"
	}
	if n := len(f.NotNow); n > 0 {
		s += "\nOn the list, which is looked at again: " + plural(n, "thing") + "."
	}
	const next, enough = "Look for the next one", "The goal is reached"
	list := []provider.Option{{Label: next, About: "it measures again, and one agent looks"}, {Label: notForNow, About: "the mode is paused"}}
	then := map[string]func() tea.Cmd{
		next:      func() tea.Cmd { f.Begin(); return nil },
		notForNow: m.a.pauseMode,
	}
	if f.Gauge.Kind == bottleneck.Person {
		list = append(list, provider.Option{Label: enough, About: "Bottleneck stops here"})
		then[enough] = func() tea.Cmd { f.Stage = bottleneck.Reached; m.reached(); return nil }
	}
	m.options("next", text, s, list, then, func(words string) { m.tell("The person writes: " + words) })
}

// askStuck stops after two wrong ones, and shows what is known.
func (m *narrow) askStuck() {
	f := m.f
	s := "What is known now:"
	for _, x := range f.Learned {
		s += "\n    " + textsafe.Line(x)
	}
	const again = "Look once more"
	look := func(words string) {
		f.Wrong = 0
		f.Missed()
		if words != "" {
			words = " They write: " + words
		}
		m.tell("The person lets you look once more." + words)
	}
	m.options("stuck", "Two were not the bottleneck. How shall it go on?", s,
		[]provider.Option{{Label: again, About: "or write what you know"}, {Label: notForNow, About: "the mode is paused"}},
		map[string]func() tea.Cmd{again: func() tea.Cmd { look(""); return nil }, notForNow: m.a.pauseMode}, look)
}
