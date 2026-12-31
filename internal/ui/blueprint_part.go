package ui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/blueprint"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/pick"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// One part of the map: what it says, how it stands, and what the person can do.

// mine reports whether this window can change the map now, and says if not.
func (m *mapMode) mine() bool {
	switch {
	case m.viewed || m.theMap() == nil:
		m.a.flash("Another window has the map open, so here you can only look.")
	case m.a.modes.begun[mapKey] != m || m.a.mapper() != m:
		m.a.flash(meanwhile)
	case m.s.Wants != nil:
		m.a.flash("The agent wants to change the map. Answer that first.")
	default:
		return true
	}
	return false
}

// part opens the box of a part. With 0 it is the one of the files of no part.
func (m *mapMode) part(n int) {
	a, x := m.a, m.theMap()
	if x == nil {
		return
	}
	p := x.Part(n)
	if p == nil && n != 0 {
		a.flash(meanwhile)
		return
	}
	s := m.stateOf(n)
	back := func() tea.Cmd { m.show(m.on, n); return nil }
	items := []choice{{label: "Back to the map"}}
	add := func(label, about, value string) {
		items = append(items, choice{label: label, about: about, value: value})
	}
	live := m.s.Step == living
	holds := x.Holds(n)
	w, tile := s.Work, (*pane)(nil)
	if w != nil {
		tile = a.tileOf(crew.Who("t" + strconv.Itoa(w.Thread)))
	}
	if live && !m.viewed {
		lacks := x.Lacks(n, a.sess.ID, m.facts())
		switch {
		case s.Is == blueprint.Building || s.Is == blueprint.Unseen || holds:
		case s.Is == blueprint.Waiting && tile != nil && len(m.copies[w.Thread].Waits) > 0:
			add("Look at its work", "It is in a copy. You can put it into your folder there.", "keep")
		case n != 0 && len(lacks) == 0:
			label := "Build this part"
			if s.Is != blueprint.Missing {
				label = "Have a helper work on it"
			}
			add(label, "You see the task first.", "build")
		}
		if !holds && (s.Is == blueprint.Unchecked || s.Is == blueprint.Built) {
			if p.Check != "" {
				add("Run its check", "Border-line does that itself, and shows you the command first.", "check")
			}
			if s.Is == blueprint.Unchecked {
				add("I looked, and it is done", "It counts as built then, until its files change.", "mine")
			}
			if w != nil && tile != nil && w.Step == said {
				add("Take its last work out again", "You see what that changes first.", "undo")
			}
		}
		if !s.Fits() && !holds {
			add("It doesn't fit: change the map", "The agent draws up a change, and you say yes or no.", "fix map")
			if s.Is != blueprint.Building && s.Is != blueprint.Waiting {
				add("It doesn't fit: change the code", "A helper does it in a copy. You see the task first.", "fix code")
			}
			add("It doesn't fit: leave it, with a note", "The light goes off, until something changes again.", "leave")
		}
	}
	if n != 0 && !m.viewed {
		add("Give it another name", "", "name")
		add("Change it, in your own words", "The agent draws up the change, and you say yes or no.", "words")
		if !holds {
			add("Split it", "The agent draws it up, and you say yes or no.", "split")
		}
		if len(x.On(p.In)) > 1 {
			add("Join it with another part", "The agent draws it up, and you say yes or no.", "join")
		}
		add("Take it off the map", "No file changes.", "out")
	}
	title := "Files that belong to no part"
	if p != nil {
		title = "Part " + strconv.Itoa(n) + ": " + p.Name
	}
	a.open(&dialog{title: title, body: func(w int) []canvas.Line { return m.partRows(n, w) }, items: items, cancel: back, pick: func(c choice) tea.Cmd {
		switch {
		case c.value == "":
			return back()
		case !m.mine() || n != 0 && m.theMap().Part(n) == nil:
			return nil
		}
		return m.doPart(n, c.value)
	}})
}

func (m *mapMode) stateOf(n int) blueprint.State {
	id := ""
	if m.a.sess != nil {
		id = m.a.sess.ID
	}
	if n == 0 {
		return m.theMap().LooseFiles(id, m.facts())
	}
	return m.theMap().State(n, id, m.facts())
}

func (m *mapMode) doPart(n int, what string) tea.Cmd {
	a, x := m.a, m.theMap()
	lead, s := a.tileOf(crew.Lead), m.stateOf(n)
	if lead == nil {
		return nil
	}
	name := "the files that belong to no part"
	var p blueprint.Part
	if y := x.Part(n); y != nil {
		p = *y
		name = "part " + strconv.Itoa(n) + ", " + p.Name
	}
	tile := (*pane)(nil)
	if s.Work != nil {
		tile = a.tileOf(crew.Who("t" + strconv.Itoa(s.Work.Thread)))
	}
	ask := func(title, say, hint string, then func(string) tea.Cmd) {
		a.open(a.writing(title, say, hint, "Go on", "", func(text string) tea.Cmd {
			if !m.mine() {
				return nil
			}
			return then(text)
		}))
	}
	var whys []string
	for _, l := range s.Lights {
		whys = append(whys, l.Why+" "+names(l.Files))
	}
	switch what {
	case "keep":
		if tile != nil {
			return a.keep(tile)
		}
	case "undo":
		if tile != nil {
			return a.undo(tile)
		}
	case "build":
		m.buildBox(n, "")
	case "fix code":
		m.buildBox(n, "It does not fit the map now: "+strings.Join(whys, " "))
	case "check":
		m.checkHere(p)
	case "mine":
		m.sayDone(p)
	case "leave":
		ask("Leave it, with a note", strings.Join(whys, "\n"), "Why it is fine like this", func(text string) tea.Cmd {
			for _, l := range s.Lights {
				m.theMap().Leave(l, textsafe.Line(text))
			}
			m.save()
			m.part(n)
			return nil
		})
	case "fix map":
		return a.tellAsker(lead, "Something doesn't fit the map, "+name+": "+strings.Join(whys, " ")+" Change the map so that it is right.")
	case "name":
		ask("Another name for "+name, "A few plain words.", "Its name", func(text string) tea.Cmd {
			if err := m.theMap().Rename(n, text); err != nil {
				a.flash("The name stays. " + err.Error())
				return nil
			}
			m.save()
			m.part(n)
			return nil
		})
	case "words":
		ask("Change "+name, "Say in your own words what is to be different.", "What to change", func(text string) tea.Cmd {
			return a.tellAsker(lead, "Change "+name+", on the map: "+text)
		})
	case "split":
		return a.tellAsker(lead, "Split "+name+", into smaller parts on the map.")
	case "join":
		items := []choice{{label: "Not now"}}
		for _, o := range x.On(p.In) {
			if o.N != n {
				items = append(items, choice{label: o.Name, value: strconv.Itoa(o.N)})
			}
		}
		a.open(&dialog{title: "Join " + name + ", with which one?", items: items, pick: func(c choice) tea.Cmd {
			if c.value == "" || !m.mine() {
				return nil
			}
			return a.tellAsker(lead, "Join "+name+", and part "+c.value+" into one part on the map.")
		}})
	case "out":
		m.takeOut(p)
	}
	return nil
}

func (m *mapMode) takeOut(p blueprint.Part) {
	a, x := m.a, m.theMap()
	say := []string{"Only the map changes. No file does."}
	var need []string
	for _, o := range x.Parts {
		if slices.Contains(o.Needs, p.N) {
			need = append(need, o.Name)
		}
	}
	if len(need) > 0 {
		say = append(say, "The line to it goes too, from: "+strings.Join(need, ", ")+".")
	}
	if x.Holds(p.N) {
		say = append(say, "All that is on its smaller map goes with it.")
	}
	a.open(&dialog{title: "Take " + p.Name + " off the map?", body: a.para(say...), items: []choice{{label: "Not now"}, {label: "Take it off", value: "yes", read: true}}, pick: func(c choice) tea.Cmd {
		if c.value == "" || !m.mine() {
			return nil
		}
		if m.stateOf(p.N).Is == blueprint.Building {
			a.flash("A helper is at work on it. Stop that first.")
			return nil
		}
		x := m.theMap() // the agent may have gone on drawing
		if x.Part(p.N) == nil {
			return nil
		}
		next := x.TakeOut(p.N)
		if m.s.Step == living && len(next.Errors()) > 0 {
			a.flash("It stays. " + strings.Join(next.Errors(), " "))
			return nil
		}
		x.Take(next)
		x.Next, x.Why = next.Next, next.Why
		m.due = true
		m.save()
		m.show(m.on, 0)
		return nil
	}})
}

// sayDone is the person's own word that a part is done.
func (m *mapMode) sayDone(p blueprint.Part) {
	a := m.a
	print := m.theMap().Print(p.N, m.files)
	a.open(&dialog{title: "Is part " + strconv.Itoa(p.N) + ", " + p.Name + ", done?", body: a.para("It is done when: "+p.Done, "", "Your yes is for its files as they are in your folder now. The map says that it was you."),
		items: []choice{{label: "Not yet"}, {label: "Yes, it is done", value: "yes", read: true}}, pick: func(c choice) tea.Cmd {
			if c.value == "" || !m.mine() {
				return nil
			}
			if x := m.theMap(); print == "" || x.Print(p.N, m.files) != print {
				a.flash(meanwhile)
				return nil
			}
			x := m.theMap()
			x.Prove(p.N, blueprint.Proof{Mine: true, At: a.clock(), Print: print})
			x.Part(p.N).Failed = ""
			x.Look(a.sess.ID, m.facts())
			m.noteBuilt()
			m.save()
			m.show(m.on, p.N)
			return nil
		}})
}

// task is what the helper of a part is told. All of it is on the map, so the person
// has said yes to it, and sees it once more.
func (m *mapMode) task(p blueprint.Part, more string) string {
	x := m.theMap()
	var b strings.Builder
	line := func(s ...string) { b.WriteString(strings.Join(s, "") + "\n") }
	line("This is one part of a project: ", p.Name, ". Build it.")
	if more != "" {
		line(more)
	}
	line("\nWhat it's for: ", cmp.Or(p.For, "not known. "+p.Unsure))
	line("Files and folders that belong to it: ", strings.Join(p.Files, ", "))
	line("Done when: ", p.Done)
	if p.Check != "" {
		line("This command is run to check that: ", p.Check)
	}
	for i, n := range p.Needs {
		if i == 0 {
			line("\nIt can use these parts, which are there already:")
		}
		if o := x.Part(n); o != nil {
			line("- ", o.Name, ": ", o.For, " (", cmp.Or(strings.Join(o.Files, ", "), "more than one part"), ")")
		}
	}
	first := true
	for _, d := range x.Decisions {
		if slices.Contains(p.Follows, d.N) {
			if first {
				line("\nIt follows these decisions of the person:")
				first = false
			}
			line("- Decision ", strconv.Itoa(d.N), ". ", d.Text)
		}
	}
	line("\nWork only in the files of this part. Other files belong to other parts. If it can't be done without changing one of them, say which and why in your report.")
	return strings.TrimSpace(b.String())
}

// buildBox shows the task, and who does it. With 0 it is for files of no part.
func (m *mapMode) buildBox(n int, more string) {
	a, x := m.a, m.theMap()
	lead := a.tileOf(crew.Lead)
	if lead == nil {
		return
	}
	title, text := "Files of no part", ""
	if p := x.Part(n); p != nil {
		title, text = "Part "+strconv.Itoa(n)+": "+p.Name, m.task(*p, more)
	} else {
		var list []string
		for _, l := range m.stateOf(0).Lights {
			for _, f := range l.Files {
				list = append(list, textsafe.Line(f))
			}
		}
		text = "These files belong to no part of the project's map:\n- " + strings.Join(list, "\n- ") + "\n\nThe parts and their files:\n"
		for _, p := range x.Parts {
			if len(p.Files) > 0 {
				text += "- " + p.Name + ": " + strings.Join(p.Files, ", ") + "\n"
			}
		}
		text += "\nFind out what each of these files is for. Move what it holds to where it belongs, or delete it when nothing uses it. Change nothing else. Say in your report what you did with each."
	}
	w, err := a.wish(lead, wished{Title: title, Task: text, Kind: string(pick.LargeChange)})
	if err != nil {
		a.flash(err.Error())
		return
	}
	w.Mode = mapKey
	w.Note = cmp.Or(w.Note, a.named(w.Agent, w.Model))
	how := a.reasoning(crew.Task{Agent: w.Agent, Effort: w.Effort})
	a.open(&dialog{
		title: "Start this thread?",
		body:  a.para(title, "", w.Note, how, w.Text, "", covers, "It works in a copy of its own. Nothing goes into your folder before you have looked at it."),
		items: []choice{{label: "Not now"}, {label: "Start it", value: "yes", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" || !m.mine() {
				return nil
			}
			if s := m.stateOf(n).Is; s == blueprint.Building || s == blueprint.Waiting || n != 0 && len(x.Lacks(n, a.sess.ID, m.facts())) > 0 {
				a.flash(meanwhile)
				return nil
			}
			tasks := a.crew.Give([]crew.Wish{w})
			if len(tasks) == 0 {
				return nil
			}
			x.Begin(n, a.sess.ID, tasks[0])
			if p := x.Part(n); p != nil {
				p.Failed = ""
			}
			m.save()
			return nil
		},
	})
}

// partRows is what the box of a part says.
func (m *mapMode) partRows(n, w int) (rows []canvas.Line) {
	t, x := m.a.theme, m.theMap()
	text, bold, muted, warn := canvas.Style{Fg: t.Text}, canvas.Style{Fg: t.Text, Bold: true}, canvas.Style{Fg: t.Muted}, canvas.Style{Fg: t.Warn}
	add := func(label, s string, st canvas.Style) {
		if s = textsafe.Reveal(s); s != "" {
			rows = append(rows, wrap(canvas.Line{{Text: label, Style: muted}, {Text: s, Style: st}}, w, 2)...)
		}
	}
	if x == nil {
		return nil
	}
	s := m.stateOf(n)
	p := x.Part(n)
	if p != nil && m.s.Step == living {
		add("", strings.ToUpper(string(s.Is)), bold)
		if s.Of > 0 {
			add("", strconv.Itoa(s.Built)+" of "+strconv.Itoa(s.Of)+" on its smaller map are built.", muted)
		}
		if b := s.Proof; b != nil && s.Is == blueprint.Built {
			if b.Mine {
				add("", "You said that it is done, "+when(b.At)+".", text)
			} else {
				add("", "This check passed, "+when(b.At)+": "+b.Line, text)
			}
		}
		if s.Is == blueprint.Unchecked {
			add("", "It is in your folder, and nothing has shown yet that it is done.", muted)
		}
		add("", s.Failed, warn)
		var lacks []string
		for _, l := range x.Lacks(n, m.a.sess.ID, m.facts()) {
			lacks = append(lacks, l.Name)
		}
		if len(lacks) > 0 && s.Is != blueprint.Unseen {
			add("Needs that one first: ", strings.Join(lacks, ", "), text)
		}
	}
	for _, l := range s.Lights {
		add("Doesn't fit: ", l.Why, canvas.Style{Fg: t.Warn, Bold: true})
		for i, f := range l.Files {
			if i == 12 {
				add("  ", plural(len(l.Files)-i, "more file"), muted)
				break
			}
			add("  ", f, text)
		}
		add("The agent that leads says: ", x.Said[l.Key], text)
	}
	for _, l := range s.Noted {
		add("Left as it is: ", l.Why, muted)
		add("Your note: ", x.Notes[l.Key], text)
	}
	if p == nil {
		if s.Fits() {
			add("", "Every file is on the map, or you know of it.", muted)
		}
		return rows
	}
	if len(rows) > 0 {
		rows = append(rows, nil)
	}
	for l := range strings.SplitSeq(x.Say(*p), "\n") {
		label, says, _ := strings.Cut(l, ": ")
		if says != "none" && label != "Name" && says != "the whole map" {
			add(label+": ", says, text)
		}
	}
	for _, d := range x.Decisions {
		if slices.Contains(p.Follows, d.N) {
			add("  "+strconv.Itoa(d.N)+". ", d.Text, muted)
		}
	}
	if x.Next == n {
		add("The agent would build this one next: ", x.Why, canvas.Style{Fg: t.Accent})
	}
	return rows
}

func when(t time.Time) string { return t.Format("2 January, 15:04") }
