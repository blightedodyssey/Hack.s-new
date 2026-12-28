package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// This file is about how threads show in the window. A thread shares the
// place of the agent that does the work. The orchestrator's tile lists all of
// them, and what each one is at.

// bringForward chooses which tile shows in each place: the one with the
// keyboard, and in the others whoever needs the person, or works. Otherwise it
// stays as it is.
func (a *App) bringForward() {
	matters := func(p *pane) int {
		switch {
		case p.needsYou():
			return 2
		case p.state == working:
			return 1
		}
		return 0
	}
	for i, p := range a.front { // a thread can have got another place
		if a.slot(p) != i || !slices.Contains(a.panes, p) {
			a.front[i] = a.panes[i]
		}
	}
	for _, p := range a.panes {
		if at := a.slot(p); matters(p) > matters(a.front[at]) {
			a.front[at] = p
		}
	}
	a.front[a.slot(a.pane())] = a.pane()
}

// goTo moves the keyboard to a tile.
func (a *App) goTo(p *pane) {
	a.setAll(false)
	a.setFocus(a.focused, a.index(p))
}

// in lists the tiles that share a place.
func (a *App) in(slot int) []*pane {
	return slices.DeleteFunc(slices.Clone(a.panes), func(p *pane) bool { return a.slot(p) != slot })
}

// turnTo is the tile that the number of a place goes to: the one that shows,
// and when the keyboard is there already, the next one.
func (a *App) turnTo(slot int) *pane {
	if a.slot(a.pane()) != slot {
		return a.front[slot]
	}
	all := a.in(slot)
	return all[(slices.Index(all, a.pane())+1)%len(all)]
}

// nextWaiting goes to the next tile that needs the person.
func (a *App) nextWaiting() {
	n := len(a.panes)
	for i := range n {
		if p := a.panes[(a.focus+1+i)%n]; p.needsYou() {
			a.goTo(p)
			return
		}
	}
	a.flash("Nobody needs you now.")
}

// showThreads lists all threads to choose from.
func (a *App) showThreads() {
	all := a.tree()
	if len(all) == 0 {
		s := "There are no threads yet. Ask the orchestrator, or any agent in the built-in view, to start some."
		if a.orch == nil {
			s = "There are no threads in this window. " + startsIt
		}
		a.flash(s)
		return
	}
	d := &dialog{title: "Threads"}
	for _, t := range all {
		who := t.modelName()
		if who == "" {
			who = t.Command
		}
		about := fmt.Sprintf("%s · %s · started by %s", who, a.stateOf(t), t.th.by.title())
		if n := len(t.th.changed); n > 0 {
			about += " · " + plural(n, "file") + " to keep"
		}
		if t == a.pane() {
			d.sel = len(d.items)
		}
		d.items = append(d.items, choice{label: strings.Repeat("  ", t.th.depth-1) + t.look.Name, about: about, value: t.th.id})
	}
	d.pick = func(c choice) tea.Cmd {
		for _, t := range a.workers() {
			if t.th.id == c.value {
				a.goTo(t)
			}
		}
		return nil
	}
	a.open(d)
}

// tree lists the threads, each one followed by those it started.
func (a *App) tree() (out []*pane) {
	var under func(by *pane)
	under = func(by *pane) {
		for _, t := range a.workers() {
			if t.th.by == by {
				out = append(out, t)
				under(t)
			}
		}
	}
	for _, p := range a.everyone() {
		if p.role != worker {
			under(p)
		}
	}
	return out
}

// link is text that takes the person to a tile when they click on it.
type link struct {
	r  canvas.Rect
	l  canvas.Line
	to *pane
}

// parts are where the things in a tile go.
type parts struct {
	title, intro, body, foot canvas.Rect
	links                    []link
	rule                     canvas.Rect // the line under the list of threads
}

func (a *App) parts(p *pane) parts {
	var in parts
	in.title, in.intro, in.body, in.foot = inside(p.box, p.cli)
	if in.body.H <= 4 {
		return in
	}
	if all := a.in(a.slot(p)); len(all) > 1 {
		in.links = a.tabs(p, all, canvas.Rect{X: in.title.X, Y: in.title.Y + 1, W: in.title.W, H: 1})
		if in.intro.H > 0 {
			in.intro.Y++
		}
		in.body.Y++
		in.body.H--
	}
	threads := a.tree()
	if p.role != planner || len(threads) == 0 {
		return in
	}
	// What the threads do matters more than the greeting.
	room := in.body.H + in.intro.H
	n := min(len(threads), max(2, room/3))
	at := canvas.Rect{X: in.title.X, Y: in.body.Y - in.intro.H, W: in.title.W, H: 1}
	in.links = a.board(threads, n, at)
	in.intro = canvas.Rect{}
	in.rule = canvas.Rect{X: at.X, Y: at.Y + n, W: at.W, H: 1}
	in.body.Y, in.body.H = at.Y+n+1, room-n-1
	return in
}

// linkAt is the tile that a click on this spot goes to, or nil.
func (a *App) linkAt(p *pane, x, y int) *pane {
	for _, l := range a.parts(p).links {
		if l.to != nil && l.r.Contains(x, y) {
			return l.to
		}
	}
	return nil
}

// sign is one character that says how a tile is doing.
func (a *App) sign(p *pane) canvas.Span {
	muted := canvas.Style{Fg: p.colors.muted}
	switch {
	case p.needsYou():
		return canvas.Span{Text: "!", Style: canvas.Style{Fg: p.colors.warn, Bold: true}}
	case p.state == working:
		return canvas.Span{Text: spin[a.frame/2%len(spin)], Style: canvas.Style{Fg: p.colors.accent, Bold: true}}
	case p.role != worker:
		return canvas.Span{Text: " ", Style: muted}
	case p.state == ready && p.th.failed == "" && p.th.turns > 0:
		return canvas.Span{Text: "✓", Style: canvas.Style{Fg: p.colors.good}}
	case p.state != ready && p.trouble() != "", p.th.failed != "":
		return canvas.Span{Text: "✕", Style: canvas.Style{Fg: p.colors.bad}}
	}
	return canvas.Span{Text: "○", Style: muted}
}

// shortState is stateOf for a small place.
func (a *App) shortState(t *pane) string {
	switch {
	case len(t.asks) > 0:
		return "needs you"
	case t.state == working:
		return t.doing()
	case t.state == parked && t.th.line:
		return "in line"
	case t.state == ready && len(t.behind) > 0:
		return "done · still runs " + t.running()
	case t.state == ready && t.th.owes() && a.waitsFor(t):
		return "waits for its threads"
	}
	s := a.stateOf(t)
	if n := len(t.th.changed); n > 0 && s == "done" {
		s += " · " + plural(n, "file")
	}
	return s
}

// board is the list of threads in the orchestrator's tile, one row for each.
// Without room for all, the ones that are at something come first.
func (a *App) board(threads []*pane, n int, at canvas.Rect) (out []link) {
	muted := canvas.Style{Fg: a.theme.Muted}
	show := threads
	if len(threads) > n {
		rank := func(t *pane) int {
			switch {
			case t.needsYou():
				return 0
			case t.state == working || t.state == waiting || t.state == starting:
				return 1
			case t.th.owes() && t.state != parked:
				return 2
			case t.th.owes(): // in line, and the oldest goes next
				return 3
			}
			return 4
		}
		best := slices.Clone(threads)
		slices.Reverse(best)
		slices.SortStableFunc(best, func(a, b *pane) int {
			if rank(a) == 3 && rank(b) == 3 {
				return slices.Index(threads, a) - slices.Index(threads, b)
			}
			return rank(a) - rank(b)
		})
		n--
		pick := map[*pane]bool{}
		for _, t := range best[:n] {
			pick[t] = true
		}
		show = slices.DeleteFunc(slices.Clone(threads), func(t *pane) bool { return !pick[t] })
	}
	name := func(t *pane) string { return strings.Repeat("  ", t.th.depth-1) + t.look.Name }
	wide := 16
	for _, t := range show {
		wide = max(wide, canvas.Width(name(t))+2)
	}
	for _, t := range show {
		took := ""
		switch {
		case t.state == working:
			took = tookShort(time.Since(t.since))
		case t.th.last > 0:
			took = tookShort(t.th.last)
		}
		who := ""
		if at.W >= 56 {
			who = canvas.Truncate(cmp.Or(t.modelName(), t.maker()), 14)
			who += strings.Repeat(" ", 16-canvas.Width(who))
		}
		room := at.W - 2 - canvas.Width(who) - 7 // the sign, the model and the time
		wide := min(wide, room*11/20)
		name := canvas.Truncate(name(t), wide-2)
		name += strings.Repeat(" ", max(0, wide-canvas.Width(name)))
		state := canvas.Truncate(a.shortState(t), room-wide)
		state += strings.Repeat(" ", max(0, room-wide-canvas.Width(state)))
		st := muted
		if t.needsYou() {
			st = canvas.Style{Fg: a.theme.Warn, Bold: true}
		}
		out = append(out, link{at, canvas.Line{
			a.sign(t), {Text: " " + name, Style: canvas.Style{Fg: a.theme.Text, Bold: t.state == working}},
			{Text: who, Style: canvas.Style{Fg: t.look.Accent}}, {Text: state, Style: st},
			{Text: strings.Repeat(" ", max(0, 7-canvas.Width(took))) + took, Style: muted},
		}, t})
		at.Y++
	}
	if more := len(threads) - len(show); more > 0 {
		out = append(out, link{at, canvas.Line{{Text: fmt.Sprintf("  and %d more, %s shows all", more, a.press("threads")), Style: muted}}, nil})
	}
	return out
}

// tookShort never takes more than six cells.
func tookShort(d time.Duration) string {
	if d < time.Hour {
		return took(d)
	}
	return fmt.Sprintf("%dh", int(d.Hours()))
}

// tabs lists the tiles that share a place. When it is narrow, only the one
// that shows has its title.
func (a *App) tabs(now *pane, all []*pane, at canvas.Rect) []link {
	row := func(first int, long bool) (out []link, fits bool) {
		x := at.X
		if first > 0 {
			out = append(out, link{canvas.Rect{X: x, Y: at.Y, W: 2, H: 1}, canvas.Line{{Text: "‹ ", Style: canvas.Style{Fg: now.look.Muted}}}, all[first-1]})
			x += 2
		}
		for _, p := range all[first:] {
			name := p.tag()
			switch {
			case p.role != worker:
				name = p.look.Name
			case long:
				name = canvas.Truncate(p.look.Name, 24)
			}
			gap := " "
			if p.role != worker {
				gap = ""
			}
			l := canvas.Line{a.sign(p), {Text: gap}, {Text: name, Style: canvas.Style{Fg: now.look.Muted}}, {Text: "  "}}
			if p == now {
				l[2].Style = canvas.Style{Fg: now.look.Accent, Bold: true, Under: true}
			}
			w := l.Width()
			if x+w-2 > at.X+at.W {
				return out, slices.ContainsFunc(out, func(x link) bool { return x.to == now && x.r.W > 2 })
			}
			out = append(out, link{canvas.Rect{X: x, Y: at.Y, W: min(w, at.X+at.W-x), H: 1}, l, p})
			x += w
		}
		return out, true
	}
	if out, _ := row(0, true); len(out) == len(all) {
		return out
	}
	for first := range all {
		if out, ok := row(first, false); ok {
			return out
		}
	}
	return nil
}

// tally says in the first row of the window who needs the person, how many
// work, and if the person can close the window without cutting anything off.
func (a *App) tally() (string, bool) {
	var need []string
	for _, p := range a.panes {
		if p.needsYou() && p != a.pane() {
			need = append(need, textsafe.Line(cmp.Or(map[bool]string{true: p.tag()}[p.role == worker], p.Name)))
		}
	}
	n, wait := len(a.cutOffNow()), 0
	for _, p := range a.panes {
		for _, m := range p.queue {
			if m.from == nil || !m.task && !m.back && m.others != "" {
				wait++
			}
		}
		for _, s := range p.unheard() {
			if strings.HasPrefix(s, aReport) {
				wait++
			}
		}
	}
	unseen := paneNames(a.unknown())
	switch {
	case len(need) > 0:
		s := " needs you"
		if len(need) > 1 {
			s = " need you"
		}
		return and(need) + s + " · " + a.press("waiting"), true
	case n > 0:
		return fmt.Sprintf("%d not done, don't close yet", n), false
	case a.saver.trouble() != nil:
		return "this session can't be saved", true
	case len(unseen) > 0:
		return "look at " + and(unseen) + " before you close", false
	case wait > 0:
		return "nothing is running, but " + plural(wait, "message") + " " + map[bool]string{true: "waits", false: "wait"}[wait == 1], false
	case slices.ContainsFunc(a.panes, func(p *pane) bool { return p.lastRequest() != "" || p.role == worker }):
		return "nothing is running, safe to close", false
	}
	return "", false
}

// unknown are the tiles where Border-line can't know if something would be cut off:
// the tool's own CLI, once the person used it since it started, unless the tool
// says how it is doing.
func (a *App) unknown() []*pane {
	return slices.DeleteFunc(slices.Clone(a.panes), func(p *pane) bool {
		return !p.cli || !p.used || p.lastKey.IsZero() || p.tile == nil || p.state == ended || p.report.State != "" || p.unfinished() != ""
	})
}

// cutOffNow says what would be cut off if the window closed now, one line for
// each agent.
func (a *App) cutOffNow() (out []string) {
	for _, p := range a.panes {
		sent := slices.ContainsFunc(p.queue, func(m message) bool { return !m.task })
		switch s := p.unfinished(); {
		case s != "":
			out = append(out, s)
		case p.role == worker && p.th.owes():
			out = append(out, upper(p.title())+" has not reported back.")
		case sent && !p.asleep() && p.usable():
			out = append(out, upper(p.title())+" has a message that it did not begin with yet.")
		}
	}
	return out
}
