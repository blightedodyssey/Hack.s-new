package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/night"
	"github.com/blightedodyssey/hack.s/internal/showdown"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// The boxes of a Night shift: the one that starts it, the report, and one for each
// job in the morning. The report is written from facts, with no agent.

// boxes opens the one that waits, once no other is open and the person is not in
// the middle of a text.
func (s *shift) boxes() tea.Cmd {
	a := s.a
	if a.dialog != nil || a.leader || !a.edit.Empty() {
		return nil
	}
	switch {
	case s.look != nil:
		return s.looking()
	case s.due == dueList:
		return s.startBox()
	case s.due == dueReport:
		return s.report()
	}
	return nil
}

// startBox shows the whole list. Its yes is the only one that starts a night.
func (s *shift) startBox() tea.Cmd {
	a := s.a
	s.due = ""
	n := s.next
	if n == nil || s.on() {
		return nil
	}
	d := &dialog{title: "Start this night?", body: a.para("Looking at your folder and the laptop…"), late: true}
	a.open(d)
	dir := a.dir
	return a.errands.do(func() tea.Msg {
		_, err := worktree.Root(dir)
		f := readLaptop(config.DataDir())
		return ranMsg(func() tea.Cmd {
			if s.next != n || s.on() {
				return nil
			}
			if err != nil {
				a.found(d, dialog{body: a.para("A Night shift needs a git project with a commit, because each job works in a copy of its own: " + sentence(err))})
				return nil
			}
			s.power = f
			a.found(d, s.asksForYes())
			return nil
		})
	})
}

func (s *shift) asksForYes() dialog {
	a, n, r := s.a, s.next, s.rules()
	now := s.now()
	if !n.End.After(now) { // the box was closed for long
		n.End, _ = night.Ends(a.cfg.Night.End, now)
	}
	var body, asks []string
	var used []string
	for i, j := range n.Jobs {
		who := a.named(j.Agent, j.Model)
		if j.Other != "" {
			who += ". Second try, or when it has reached its limit: " + a.named(j.Other, j.OtherModel)
		}
		body = append(body, fmt.Sprintf("%d. %s", i+1, j.Title), "   "+who+".", "   Done means: "+j.Goal)
		if j.After > 0 {
			body = append(body, "   It begins with the changes of job "+strconv.Itoa(j.After)+", and only if that one gets finished.")
		}
		body = append(body, "   "+strings.ReplaceAll(j.Text, "\n", "\n   "), "")
		if a.cfg.Tools[j.Agent].Mode != "auto" {
			asks = append(asks, strconv.Itoa(i+1))
		}
		for _, k := range []string{j.Agent, j.Other} {
			if k != "" && !slices.Contains(used, k) {
				used = append(used, k)
			}
		}
	}
	if len(asks) > 0 {
		what := "Job " + asks[0] + " will probably get parked: its agent works"
		if len(asks) > 1 {
			what = "Jobs " + and(asks) + " will probably get parked: their agents work"
		}
		body = append(body, what+" in ask mode here, so the first command waits for you. Auto mode is in the settings of the tool.", "")
	}
	body = append(body, "The night ends at "+lately(n.End)+". A job that takes longer than "+plural(int(r.Longest.Hours()), "hour")+" is parked.",
		fmt.Sprintf("No new job begins with an agent from %d%% of its 5-hour limit or %d%% of its 7-day limit.", r.Hours, r.Days))
	for _, k := range used {
		body = append(body, "   "+a.named(k, "")+": "+s.usage(k))
	}
	body = append(body, "Border-line can't see extra paid usage. If you have switched that on at the provider, a limit doesn't stop it.", "",
		"Your yes also lets them change files in their own copies. Which commands need a question is up to the mode of each tool.",
		"Questions wait for you. Nothing goes into your folder overnight.", "",
		"Leave the lid open and the laptop on something hard. Closing the lid sends it to sleep, and the night pauses.")
	if s.n != nil {
		body = append(body, "", "The report of the last night goes when you start this one. The tiles and copies of its jobs stay.")
	}
	yes := choice{label: "Start the night", about: "The list is fixed then.", value: "yes", read: true}
	if s.power.Battery && !s.power.Charger {
		body = append(body, "The laptop runs on its battery now. No job begins without the charger.")
		yes.label, yes.about = "Start once the charger is in", "The list is fixed then. The first job waits for the charger."
	}
	if night.Empty(s.power) {
		body = append(body, "The battery is nearly empty. Put the charger in, and open this box again.")
		return dialog{body: a.para(body...), items: []choice{{label: "Not now"}}}
	}
	return dialog{
		body:  a.para(body...),
		items: []choice{{label: "Not now"}, yes, {label: "End at another time", value: "end"}},
		pick: func(c choice) tea.Cmd {
			switch {
			case c.value == "" || s.next != n || a.shift() != s || s.on():
				a.flash("Nothing started. " + a.leaderName() + " " + a.keyFor("modes") + " shows the list again.")
				return nil
			case c.value == "end":
				s.askEnd()
				return nil
			}
			if s.others() {
				a.flash("Other threads are still at work. Wait for them or stop them first.")
				return nil
			}
			if len(a.panes) >= maxTiles {
				a.flash("There is no room for the tile of a job. Close one first.")
				return nil
			}
			return s.start()
		},
	}
}

// others reports whether other threads are at work. Those of the lead would wake it
// at night, and those of the last night would take the place of a job.
func (s *shift) others() bool {
	return slices.ContainsFunc(s.a.crew.Tasks(), func(t crew.Task) bool {
		switch s.a.crew.State(t.N) {
		case crew.Working, crew.Ready, crew.WaitsFor, crew.Finishing:
			return true
		}
		return false
	})
}

// usage is what is known of an agent's limits, in words.
func (s *shift) usage(agent string) string {
	var out []string
	plan := s.plan(agent)
	for _, name := range []string{"5h", "7d"} {
		say := name + " unknown"
		for _, w := range plan {
			if w.Name == name && (w.Resets.IsZero() || w.Resets.After(s.now())) {
				say = fmt.Sprintf("%s %d%% used", name, percent(w.Used))
			}
		}
		out = append(out, say)
	}
	return strings.Join(out, ", ") + "."
}

// askEnd asks for another end time, and goes back to the start box.
func (s *shift) askEnd() {
	a, n := s.a, s.next
	d := a.writing("When does the night end?", "A time such as 06:30, or +30 for 30 minutes from now.", "06:30", "Use this time", "", func(text string) tea.Cmd {
		if s.next != n || s.on() {
			return nil
		}
		s.due = dueList
		end, err := night.Ends(text, s.now())
		if err != nil {
			a.flash(sentence(err))
			return nil
		}
		n.End = end
		a.save()
		return nil
	})
	d.cancel = func() tea.Cmd { s.due = dueList; return nil }
	a.open(d)
}

// tally is what a copy holds, for the report.
type tally struct {
	files, added, gone int
	blind              bool // nobody could look
}

// report opens the list with what came of each job. What each one changed is
// counted anew, because the person can have gone on with one.
func (s *shift) report() tea.Cmd {
	a, n := s.a, s.n
	s.due = ""
	if n == nil || n.Began.IsZero() {
		return nil
	}
	name := "Morning report"
	if n.On() {
		name = "The night so far"
	}
	d := &dialog{title: name, body: a.para("Counting what the jobs changed…"), late: true}
	a.open(d)
	d.cancel = func() tea.Cmd { s.seen(); return nil }
	trees := map[int]worktree.Tree{}
	for i, j := range n.Jobs {
		if j.Task == 0 || j.Kept {
			continue
		}
		n.Jobs[i].Blind = true
		if p := s.tile(i); p != nil {
			if t := cmp.Or(p.tree, p.old); t != nil {
				trees[i] = *t
			}
		}
	}
	return a.errands.do(func() tea.Msg {
		got := map[int]tally{}
		for i, t := range trees {
			if c, err := t.Changes(); err == nil {
				added, gone := showdown.Count(c.Patch)
				got[i] = tally{files: len(c.Files), added: added, gone: gone}
			} else {
				got[i] = tally{blind: true}
			}
		}
		return ranMsg(func() tea.Cmd {
			if s.n != n {
				return nil
			}
			for i, t := range got {
				n.Jobs[i].Files, n.Jobs[i].Added, n.Jobs[i].Gone = t.files, t.added, t.gone
				n.Jobs[i].Blind = t.blind
			}
			a.save()
			a.found(d, s.reported())
			return nil
		})
	})
}

// seen notes that the person has had the report before them.
func (s *shift) seen() {
	if s.n != nil && !s.n.Over.IsZero() && !s.n.Seen {
		s.n.Seen = true
		s.a.save()
	}
}

func (s *shift) reported() dialog {
	a, n := s.a, s.n
	if n.On() {
		return dialog{body: s.paper, items: []choice{{label: "Close"}}}
	}
	items := []choice{{label: "Later", about: a.leaderName() + " " + a.keyFor("modes") + " brings the report back."}}
	if n.Count(night.Waiting) < len(n.Jobs) {
		items = append(items, choice{label: "Go through the jobs one by one", value: "walk"})
	}
	if len(n.Rest()) > 0 {
		about := "You see the start box again. This report goes when you start it."
		if out := n.Count(night.Waiting) - len(n.Rest()); out > 0 {
			about += " " + plural(out, "job") + " that build on work of this night stay out."
		}
		items = append(items, choice{label: "Plan another night with the " + plural(len(n.Rest()), "job") + " not started", about: about, value: "rest"})
	}
	return dialog{body: s.paper, items: items, pick: func(c choice) tea.Cmd {
		s.seen()
		switch {
		case s.n != n:
		case c.value == "walk":
			s.walk = 0
			s.jobBox()
		case c.value == "rest":
			end, _ := night.Ends(a.cfg.Night.End, s.now())
			s.next, s.due = &night.Night{Jobs: n.Rest(), End: end}, dueList
			a.save()
		}
		return nil
	}}
}

// groups are the parts of the report, in their order.
var groups = []struct {
	title  string
	states []night.State
}{
	{"DONE, TESTS PASSED", []night.State{night.Done}},
	{"FINISHED, NOT TESTED", []night.State{night.Untested}},
	{"PARKED FOR YOU", []night.State{night.Parked}},
	{"FAILED", []night.State{night.Failed}},
	{"AT WORK", []night.State{night.Running, night.Pausing}},
	{"NOT STARTED", []night.State{night.Waiting}},
}

// paper is the report, w cells wide.
func (s *shift) paper(w int) []canvas.Line {
	a, n := s.a, s.n
	bold := canvas.Style{Fg: a.theme.Text, Bold: true}
	muted := canvas.Style{Fg: a.theme.Muted}
	var out []canvas.Line
	add := func(text string, st canvas.Style, in int) {
		for _, l := range wrap(canvas.Line{{Text: textsafe.Line(text), Style: st}}, w-in, 0) {
			out = append(out, append(canvas.Line{{Text: strings.Repeat(" ", in)}}, l...))
		}
	}
	if n.On() {
		add(fmt.Sprintf("Since %s, until %s.", lately(n.Began), lately(n.End)), bold, 0)
		if why := n.Hold(s.rules(), s.now()); why != "" {
			add(why, muted, 0)
		}
	} else {
		art := drawn(s.pack(), s.pack().Drawing("paper", "morning"), a.theme.Accent, a.theme.BgHi)
		out = append(append(out, art...), nil)
		add(n.Began.Local().Format("Mon 2 Jan 15:04")+" to "+n.Over.Local().Format("Mon 2 Jan 15:04")+". "+n.Why, bold, 0)
		add("Nothing went into your folder overnight.", muted, 0)
	}
	for _, x := range n.Slept {
		add("The computer slept from "+lately(x.From)+" to "+lately(x.To)+".", muted, 0)
	}
	if n.Note != "" {
		add(n.Note, muted, 0)
	}
	for _, g := range groups {
		if n.Count(g.states...) == 0 {
			continue
		}
		out = append(out, nil)
		add(g.title, canvas.Style{Fg: a.nightColor(g.states[0]), Bold: true}, 0)
		for i, j := range n.Jobs {
			if slices.Contains(g.states, j.State) {
				add(fmt.Sprintf("%d. %s", i+1, j.Title), bold, 0)
				for _, l := range s.facts(i) {
					add(l, muted, 3)
				}
			}
		}
	}
	return out
}

// facts are what is known of a job, each in a line.
func (s *shift) facts(i int) (out []string) {
	a, j := s.a, s.n.Jobs[i]
	if j.Why != "" {
		out = append(out, j.Why)
	}
	if j.State == night.Waiting {
		return out
	}
	did := a.named(j.Agent, j.Model) + ", " + took(j.Worked) + " at work. "
	switch {
	case j.Kept:
		did += "Its work is in your folder."
	case j.Blind:
		did += "Its copy could not be read, so nobody knows what it changed."
	case j.Files == 0:
		did += "It changed no files."
	default:
		did += fmt.Sprintf("It changed %s, +%d −%d lines.", plural(j.Files, "file"), j.Added, j.Gone)
	}
	out = append(out, did)
	if j.Tried {
		out = append(out, "This was the second try. The first one, by "+a.named(j.Other, "")+", failed. Its tile is put aside.")
	}
	if j.Test != "" && j.State == night.Done {
		out = append(out, "Tests passed: "+j.Test)
	} else if j.Test != "" && j.State == night.Untested {
		out = append(out, "Its last test command: "+j.Test)
	}
	if said := textsafe.Line(j.Said); said != "" {
		if r := []rune(said); len(r) > 240 {
			said = string(r[:239]) + "…"
		}
		out = append(out, "In its own words: "+said)
	}
	return out
}

// jobBox takes the person to the next job that something came of.
func (s *shift) jobBox() {
	a, n := s.a, s.n
	for s.walk < len(n.Jobs) && n.Jobs[s.walk].State == night.Waiting {
		s.walk++
	}
	if s.walk >= len(n.Jobs) {
		s.walk = 0
		a.open(&dialog{
			title: "That was the last job",
			body:  a.para("The report stays with this session until you end Night shift."),
			items: []choice{{label: "Leave it on"}, {label: "End " + s.pack().Title, about: "Your own colors come back. The tiles and copies of the jobs stay.", value: "end"}},
			pick: func(c choice) tea.Cmd {
				if c.value == "" || a.shift() != s {
					return nil
				}
				return a.endMode(nightShift)
			},
		})
		return
	}
	i := s.walk
	j := n.Jobs[i]
	items := []choice{{label: "Leave it, and go on to the next", value: "next"}}
	p := s.tile(i)
	switch {
	case p == nil:
	case j.State == night.Parked && j.Asks:
		items = append(items, choice{label: "Go to its question", about: "You answer it in its tile. " + a.leaderName() + " " + a.keyFor("modes") + " brings the report back.", value: "ask"})
	case j.State == night.Parked:
		items = append(items, choice{label: "Let it go on", about: "In the same conversation and copy.", value: "on"})
	}
	if p != nil && (j.Files > 0 || j.Blind) && !j.Kept {
		items = append(items, choice{label: "Look at its work", about: "In the usual box that puts work into your folder.", value: "look"})
	}
	items = append(items, choice{label: "Stop here", value: "stop"})
	body := append([]string{strings.ToUpper(string(j.State[:1])) + string(j.State[1:]) + "."}, s.facts(i)...)
	a.open(&dialog{
		title: fmt.Sprintf("Job %d of %d: %s", i+1, len(n.Jobs), j.Title),
		body:  a.para(append(body, "", "Done means: "+j.Goal)...),
		items: items,
		pick: func(c choice) tea.Cmd {
			if s.n != n || a.shift() != s {
				return nil
			}
			switch c.value {
			case "next":
			case "ask":
				if k := a.index(p); slices.Contains(a.panes, p) && len(p.asks) > 0 {
					a.setAll(false)
					a.setFocus(a.focused, k)
					return nil
				}
				a.flash(meanwhile)
				return nil
			case "on":
				s.walk++
				cmd := s.resume(i)
				s.jobBox()
				return cmd
			case "look":
				return s.bringUp(p)
			default:
				return nil
			}
			s.walk++
			s.jobBox()
			return nil
		},
		from: a.clock().Add(answer.Pause / 2),
	})
}

// bringUp shows the tile of a job, so that the keys for a keep and its undo are
// about that. The box with its changes comes once its copy is there.
func (s *shift) bringUp(p *pane) tea.Cmd {
	a := s.a
	s.look, s.sees = p, false
	if slices.Contains(a.panes, p) {
		a.setAll(false)
		a.setFocus(a.focused, a.index(p))
		return nil
	}
	room, cmd := s.room()
	if !room {
		s.look = nil
		a.flash("There is no room for its tile. Close one first.")
		return cmd
	}
	return tea.Batch(cmd, a.show(p, nil))
}

// looking opens the usual box with the work of a job, and goes on to the next job
// when the person is through with it.
func (s *shift) looking() tea.Cmd {
	a, p := s.a, s.look
	if a.unsettled() {
		return nil
	}
	if !s.sees {
		s.sees = true
		return a.keep(p)
	}
	s.look = nil
	s.walk++
	s.jobBox()
	return nil
}

// nightLine is what the line at the bottom says about the night.
func (a *App) nightLine() string {
	s := a.shift()
	if s == nil || s.n == nil || s.n.Began.IsZero() {
		return ""
	}
	n := s.n
	out := fmt.Sprintf("Night shift: %d of %d finished", n.Count(night.Done, night.Untested), len(n.Jobs))
	if k := n.Count(night.Parked); k > 0 {
		out += fmt.Sprintf(", %d parked", k)
	}
	if n.On() {
		return out + ", until " + lately(n.End)
	}
	return out + ", the report is ready"
}

// lately is a time as the clock shows it.
func lately(t time.Time) string { return t.Local().Format("15:04") }
