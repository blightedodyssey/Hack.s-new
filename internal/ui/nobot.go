package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// This file is the last stage of the mode Broke. The agents are on strike: none
// gets a message, whoever wrote it, and a turn that one begins by itself is
// stopped. The person works in their own editor. Border-line looks now and then
// at which files of the folder have changed and by how many lines, with git and
// without any agent. It never sees what the person types elsewhere.

const (
	lookEvery   = 10 * time.Second // at the folder
	bubbleEvery = time.Minute
	flickers    = 1200 * time.Millisecond // the sign, once
)

// askStrike asks what becomes of an agent that still works.
func (m *broke) askStrike() tea.Cmd {
	a := m.a
	var at []string
	for _, p := range a.everyone() {
		if p.runs() {
			at = append(at, p.Name)
		}
	}
	if len(at) == 0 {
		m.Hand = nobot
		return m.strike(false)
	}
	a.open(&dialog{title: "Go to NOBOT now?", body: a.para("Still at work: " + and(at) + ". Nothing is lost either way. What they changed stays in their copies."),
		items: []choice{{label: "Not now"}, {label: "Let them finish", about: "They end this turn, and get nothing new.", value: "finish"}, {label: "Stop them", value: "stop"}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			m.Hand = nobot
			if c.value == "finish" {
				return m.strike(false)
			}
			cmd := m.strike(false)
			m.finishing = map[*pane]bool{} // onStrike stops them
			return cmd
		}})
	return nil
}

// strike begins the last stage. auto is whether the numbers say so. Who works now
// may end its turn.
func (m *broke) strike(auto bool) tea.Cmd {
	a, p := m.a, m.tile()
	m.leave()
	m.Stage, m.Auto, m.Asked, m.Since, m.began = nobot, auto, false, a.clock(), a.clock()
	m.Base, m.NoGit, m.Before, m.again, m.log = "", false, nil, "", false
	m.mayFinish()
	m.speaks(p, nobot)
	if auto && m.Undone {
		p.say("The limit ran out in the middle of a job. What it has made so far stays in its copy, and so does the conversation.")
	}
	if _, ok := m.other(p); auto && ok {
		m.due = dueOther
	}
	a.save()
	return nil
}

// runs reports whether the tool does something, in a turn or behind it.
func (p *pane) runs() bool { return !p.cli && (p.state == working || len(p.behind) > 0) }

// mayFinish lets those who are at work now come to their end.
func (m *broke) mayFinish() {
	m.finishing = map[*pane]bool{}
	for _, p := range m.a.everyone() {
		if p.runs() {
			m.finishing[p] = true
		}
	}
}

// leave ends the watch over the folder.
func (m *broke) leave() {
	m.look++
	m.watching, m.edits, m.bubble, m.bubbleAt, m.finishing = false, nil, "", time.Time{}, nil
}

// onStrike keeps the agents from working, and watches the folder.
func (m *broke) onStrike() tea.Cmd {
	a := m.a
	var cmds []tea.Cmd
	for _, p := range a.everyone() {
		if p.cli {
			continue
		}
		if wait := p.waits(); len(wait) > 0 {
			for _, x := range p.unwait() {
				m.keepNote(p, x.text)
				if s := noLonger(x.gift); s != "" {
					p.say(s)
				}
			}
			a.save()
		}
		may, known := m.finishing[p]
		switch {
		case !p.runs():
			delete(m.finishing, p)
		case !known:
			if m.finishing == nil { // it came back with the session
				m.finishing = map[*pane]bool{}
			}
			m.finishing[p] = false
			cmds = append(cmds, a.interrupt(p))
		case !may:
			for _, k := range p.asks {
				k.stopped = true // only no counts, or it would go on
			}
		}
	}
	busy := slices.ContainsFunc(a.everyone(), func(p *pane) bool { return p.keeping || p.undoing })
	if m.busy && !busy {
		// What came with a keep is not the person's own work, so it counts anew.
		m.Before, m.edits, m.Base, m.NoGit = m.byHand(), nil, "", false
		m.Since, m.watching = a.clock(), false
	}
	m.busy = busy
	if !m.watching && !busy {
		m.watching = true
		m.look++
		cmds = append(cmds, m.watch(m.look))
	}
	return tea.Batch(cmds...)
}

func (m *broke) keepNote(p *pane, text string) {
	m.Notes = append(m.Notes, note{p.tag(), text})
}

// watch looks at the folder, and does it again after a while.
func (m *broke) watch(n int) tea.Cmd {
	a := m.a
	dir, base, noGit, since := a.dir, m.Base, m.NoGit, m.Since
	return a.errands.do(func() tea.Msg {
		root := dir
		if !noGit {
			var err error
			if root, err = worktree.Root(dir); err == nil && base == "" {
				base, err = worktree.Start(root)
			}
			if err != nil {
				root, base, noGit = dir, "", true
			}
		}
		began := time.Now()
		edits, err := worktree.Edits(root, base, since)
		rest := max(lookEvery, 20*time.Since(began)) // a huge folder must not keep the computer busy
		return ranMsg(func() tea.Cmd {
			if m.look != n || a.play() != play(m) || m.Stage != nobot {
				return nil
			}
			if err != nil && base != "" { // the commit can be gone after a long time
				m.Before, m.edits, m.Base, m.Since = m.byHand(), nil, "", a.clock()
			} else if err == nil && !m.busy {
				if m.Base != base || m.NoGit != noGit {
					m.Base, m.NoGit = base, noGit
					a.save()
				}
				if !slices.Equal(edits, m.edits) {
					m.saved(edits)
				}
			}
			return a.after(rest, func() tea.Msg { return ranMsg(func() tea.Cmd { return m.lookAgain(n) }) })
		})
	})
}

func (m *broke) lookAgain(n int) tea.Cmd {
	if m.look != n || m.a.play() != play(m) || m.Stage != nobot {
		return nil
	}
	return m.watch(n)
}

// saved takes in what changed in the folder. A creature says something about it,
// not more than once a minute, and nothing twice before all was said.
func (m *broke) saved(now []worktree.Edit) {
	m.edits = now
	if m.Quiet || len(now) == 0 || !m.bubbleAt.IsZero() && m.a.clock().Sub(m.bubbleAt) < bubbleEvery {
		return
	}
	_, added, removed, counted := sum(m.byHand())
	much := plural(added+removed, "line")
	for range m.pack().Lines("saved") {
		line := m.pack().Line("saved", m.Said)
		m.Said++
		if strings.Contains(line, "%s") && (!counted || added+removed == 0) {
			continue // nobody has counted
		}
		m.bubble, m.bubbleAt = strings.ReplaceAll(line, "%s", much), m.a.clock()
		return
	}
}

// byHand is all that changed in the folder in this strike.
func (m *broke) byHand() []worktree.Edit {
	all := slices.Clone(m.Before)
	for _, e := range m.edits {
		if i := slices.IndexFunc(all, func(x worktree.Edit) bool { return x.Name == e.Name }); i >= 0 {
			all[i].Added, all[i].Removed, all[i].Lines = all[i].Added+e.Added, all[i].Removed+e.Removed, all[i].Lines || e.Lines
		} else {
			all = append(all, e)
		}
	}
	slices.SortStableFunc(all, func(x, y worktree.Edit) int { return cmp.Compare(y.Added+y.Removed, x.Added+x.Removed) })
	return all
}

func sum(list []worktree.Edit) (files, added, removed int, counted bool) {
	for _, e := range list {
		added, removed, counted = added+e.Added, removed+e.Removed, counted || e.Lines
	}
	return len(list), added, removed, counted
}

// onStrike says whether the agents are, whatever tile it is.
func (a *App) onStrike() bool {
	m, ok := a.play().(*broke)
	return ok && m.Stage == nobot
}

// work ends the strike, because the person said so.
func (m *broke) work() tea.Cmd {
	a, p := m.a, m.tile()
	if p == nil || m.Stage != nobot {
		return nil
	}
	if r := p.reading(a.clock()); r.full && !r.old {
		if r.refuses {
			a.flash("The time is over, but " + p.Name + " still says that its limit is used up. Broke waits for its next number.")
		} else {
			a.flash(p.Name + "'s limit is still used up, so it would refuse. " + a.leaderName() + " " + a.keyFor("modes") + " can end Broke all the same.")
		}
		return nil
	}
	files, _, _, _ := sum(m.byHand())
	m.leave()
	m.Stage, m.Hand, m.Auto, m.Before, m.due, m.job = pocket, pocket, false, nil, "", job{}
	if !m.Applied && m.pending == "" {
		m.pending = "keep"
	}
	m.speaks(p, pocket)
	if files > 0 && p.tree != nil {
		p.say("You changed " + plural(files, "file") + " in your folder meanwhile. Its copy doesn't have that yet.")
		m.due = dueFresh
	}
	a.save()
	return nil
}

// firstBack says when the first agent can work again.
func (m *broke) firstBack() string {
	now := m.a.clock()
	var name string
	var at time.Time
	for _, p := range m.a.panes {
		r := p.reading(now)
		switch {
		case p.cli || p.Start == nil || !r.known || !r.full && r.old:
		case !r.full:
			return p.Name + " could work now"
		case !r.resets.IsZero() && r.resets.After(now) && (at.IsZero() || r.resets.Before(at)):
			name, at = p.Name, r.resets
		}
	}
	if at.IsZero() {
		return "nobody knows"
	}
	return name + ", " + clockTime(at, now)
}

// left is what there still is to do.
func (m *broke) left() (out []string) {
	a, p := m.a, m.tile()
	if m.Undone && m.Job != "" {
		out = append(out, "Not done: "+textsafe.Line(m.Job))
	}
	for _, x := range a.everyone() {
		if x.files > 0 {
			out = append(out, x.Name+": "+plural(x.files, "file")+" not in your folder yet")
		}
		if x.needsYou() && x != p {
			out = append(out, x.Name+" has a question open")
		}
		if x.runs() {
			out = append(out, x.Name+" still ends its turn")
		}
	}
	if n := len(m.Notes); n > 0 {
		out = append(out, plural(n, "note")+" kept for the agents")
	}
	return out
}

func (m *broke) creature(p *pane) (modes.Drawing, string) {
	switch {
	case p.cli:
		return nil, ""
	case m.Stage == nobot:
		return m.pack().Drawing("strike", "small"), m.pack().Line(stageLines[nobot], 0)
	case p != m.tile():
		return nil, ""
	case m.Stage == lastCoin:
		return m.pack().Drawing("last", "small"), m.pack().Line(stageLines[lastCoin], 0)
	}
	return m.pack().Drawing("saver", "small"), m.pack().Line(stageLines[m.Stage], 0)
}

// board is the screen of the strike: the sign, what is left, what the person has
// done, when the agents are back, and the agents watching. What has no room goes,
// the lists last.
func (m *broke) board(p *pane, w, h int) []canvas.Line {
	if m.Stage != nobot || p != m.tile() || m.log || w < 1 || h < 1 {
		return nil
	}
	k, pal := p.look, p.colors
	muted, plainText := canvas.Style{Fg: pal.muted}, canvas.Style{Fg: k.Text}
	head := canvas.Style{Fg: pal.accent, Bold: true}
	row := func(text string, st canvas.Style) canvas.Line {
		return canvas.Line{{Text: canvas.Truncate(text, w), Style: st}}
	}
	lists := []canvas.Line{row("FIRST ONE BACK", head), row("  "+m.firstBack(), plainText), row("LEFT TO DO", head)}
	left := m.left()
	if len(left) == 0 {
		left = []string{"Nothing that Border-line knows of."}
	}
	for _, s := range left {
		lists = append(lists, row("  "+s, plainText))
	}
	edits := m.byHand()
	files, added, removed, counted := sum(edits)
	lists = append(lists, row("BY HAND", head))
	if files == 0 {
		lists = append(lists, row("  Nothing yet. "+m.pack().Line("start", 0), muted))
	} else {
		total := plural(files, "file")
		if counted {
			total += fmt.Sprintf(", +%d −%d", added, removed)
		}
		lists = append(lists, row("  "+total, plainText))
		const most = 5
		for _, e := range edits[:min(most, files)] {
			s := "  " + textsafe.Line(e.Name)
			if e.Lines {
				n := fmt.Sprintf("  +%d −%d", e.Added, e.Removed)
				s = canvas.Truncate(s, max(1, w-canvas.Width(n))) + n
			}
			lists = append(lists, row(s, muted))
		}
		if files > most {
			lists = append(lists, row(fmt.Sprintf("  and %d more", files-most), muted))
		}
	}
	room := h - len(lists)
	var top []canvas.Line
	if sign := m.sign(p); room > len(sign) && w >= sign[0].Width() {
		top = append(sign, nil)
	} else if room > 0 {
		top = []canvas.Line{row("NO BOT ON DUTY", canvas.Style{Fg: m.pack().Colors["skinE"], Bold: true})}
	}
	out := append(top, lists...)
	if m.bubble != "" && w >= 8 {
		if said := wrap(canvas.Line{{Text: "“" + m.bubble + "”", Style: canvas.Style{Fg: k.Text, Bold: true}}}, w, 0); h-len(out) > len(said) {
			out = append(append(out, nil), said...)
		}
	}
	if crowd := m.crowd(p); h-len(out) > len(crowd) && w >= crowd[0].Width() {
		out = append(append(out, nil), crowd...)
	}
	return out[:min(len(out), h)]
}

// sign is the neon sign. It flickers once when the strike begins, and is still
// after that.
func (m *broke) sign(p *pane) []canvas.Line {
	rows := drawn(m.pack(), m.pack().Drawing("sign", "nobot"), p.look.Accent, p.look.Bg)
	since := m.a.clock().Sub(m.began)
	if since < 0 || since >= flickers || since/(flickers/6)%2 == 1 {
		return rows
	}
	lit := m.pack().Colors["skinE"]
	for _, row := range rows {
		for i := range row {
			if row[i].Style.Fg == lit {
				row[i].Style.Fg = m.pack().Colors["skinC"]
			}
			if row[i].Style.Bg == lit {
				row[i].Style.Bg = m.pack().Colors["skinC"]
			}
		}
	}
	return rows
}

// crowd are the agents in a row.
func (m *broke) crowd(p *pane) []canvas.Line {
	var out []canvas.Line
	for _, name := range []string{"strike", "ghost", "frog"} {
		for i, row := range drawn(m.pack(), m.pack().Drawing(name, "small"), p.look.Accent, p.look.Bg) {
			if i == len(out) {
				out = append(out, nil)
			} else {
				out[i] = append(out[i], canvas.Span{Text: "  "})
			}
			out[i] = append(out[i], row...)
		}
	}
	return out
}
