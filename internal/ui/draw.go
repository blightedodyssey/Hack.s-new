package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

// View draws the window. It only does the work when something changed.
func (a *App) View() tea.View {
	if a.dirty || a.view.Content == "" {
		a.dirty = false
		a.view = a.render()
	}
	return a.view
}

func (a *App) render() tea.View {
	t := a.theme
	c := a.spare.Again(a.w, a.h, t.Text, t.Bg)
	var cur *tea.Cursor
	for _, p := range a.panes {
		if k := p.ask(); k != nil && p.box.W == 0 {
			k.gate.Away() // nobody can read it in a tile that is not on the screen
		}
	}
	switch {
	case a.w == 0:
	case a.lay.small:
		say := canvas.Line{{Text: "Make this window larger. Until then, keys, pastes and clicks do nothing, but Ctrl+C twice quits.", Style: canvas.Style{Fg: t.Accent, Bold: true}}}
		rows := wrap(say, a.w-2, 0)
		if a.flashText != "" { // what the next Ctrl+C would do comes first
			rows = append(wrap(canvas.Line{{Text: a.flashText, Style: canvas.Style{Fg: t.Warn}}}, a.w-2, 0), rows...)
		}
		for y, l := range rows {
			c.Line(1, y, a.w-2, l)
		}
	default:
		a.drawHeader(c)
		for _, p := range a.panes {
			if p.box.W > 0 {
				if k := a.drawPane(c, p); k != nil {
					cur = k
				}
			}
		}
		a.drawStrip(c)
		if k := a.drawPrompt(c); k != nil {
			cur = k
		}
		a.drawHint(c)
		if a.dialog == nil {
			a.drawSelection(c)
		}
	}
	if a.dialog != nil && !a.lay.small {
		cur = a.drawDialog(c)
	}
	a.last, a.spare = c, a.last
	v := tea.NewView(c.Render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.ReportFocus = true
	v.BackgroundColor = t.Bg
	v.Cursor = cur
	v.WindowTitle = a.windowTitle()
	return v
}

// ownTitle is the part of the window's title that never changes.
func (a *App) ownTitle() string {
	if a.dir == "" {
		return brand.Title
	}
	return brand.Title + " · " + textsafe.Line(baseName(a.dir))
}

func (a *App) windowTitle() string {
	s := a.ownTitle()
	for _, p := range a.panes {
		if p.needsYou() {
			return "● " + s + " · " + p.Name + " needs you"
		}
	}
	return s
}

func (a *App) drawHeader(c *canvas.Canvas) {
	t, r := a.theme, a.lay.header
	name := canvas.Style{Fg: t.Accent, Bold: true}
	muted := canvas.Style{Fg: t.Muted}
	where := a.where()
	if !a.lay.big {
		x := r.X + 1
		x += c.Text(x, r.Y, r.W, theme.BorderPostSmall+" ", canvas.Style{Fg: t.Accent})
		x += c.Text(x, r.Y, r.W, brand.Title+"  ", name)
		end := r.X + r.W
		if a.orch != nil {
			s, loud := a.tally()
			st := muted
			if loud {
				st = canvas.Style{Fg: t.Warn, Bold: true}
			}
			if n := canvas.Width(s); n > 0 && x+n+10 < end {
				end -= n + 2
				c.Text(end+1, r.Y, n, s, st)
			}
		}
		c.Text(x, r.Y, end-x, canvas.Truncate(where, end-x), muted)
		return
	}
	t.Mascot.Draw(c, r.X+2, r.Y+1, t.Bg, a.blink())
	x, w := r.X+theme.MascotW+6, r.W-theme.MascotW-6
	c.Text(x, r.Y+2, w, brand.Title, name)
	line := greeting(time.Now()) + "."
	if where != "" {
		line += " " + where
	}
	c.Text(x, r.Y+3, w, canvas.Truncate(line, w), muted)
	s, loud := a.summary(), false
	if a.orch != nil {
		s, loud = a.tally()
	}
	if loud {
		muted = canvas.Style{Fg: t.Warn, Bold: true}
	}
	c.Text(x, r.Y+4, w, canvas.Truncate(s, w), muted)
}

// summary says what the agents are doing, only when there is something.
func (a *App) summary() string {
	var out []string
	for _, p := range a.panes {
		switch {
		case p.needsYou():
			out = append(out, p.Name+" needs you")
		case p.atWork():
			out = append(out, p.Name+" is working")
		}
	}
	return strings.Join(out, " · ")
}

// blink is true for a moment now and then while an agent works.
func (a *App) blink() bool { return a.anyWorking() && a.frame%30 == 0 }

func (a *App) status(p *pane) (string, bool) {
	switch {
	case p.needsYou():
		return "needs you", true
	case p.atWork():
		return "working", false
	case p.state == idle:
		return "", false
	case p.role == worker && (p.state == parked || p.state == ready):
		return a.shortState(p), false
	case p.state == starting, p.state == waiting:
		return "starting", false
	case p.state == held:
		return "waiting for you", true
	case p.state == signedOut:
		return "signed out", true
	case p.state == missing:
		return "not installed", true
	case p.state == ended:
		return "stopped", true
	case p.report.State == term.Failed:
		return "had an error", true
	case p.cli && p.report.State == "":
		return "its own CLI", false
	case len(p.behind) > 0:
		return fmt.Sprintf("ready · %d still running", len(p.behind)), false
	}
	return "ready", false
}

func (a *App) drawPane(c *canvas.Canvas, p *pane) *tea.Cursor {
	k := p.look
	focused := a.all && p.role == member || !a.all && a.pane() == p
	c.Fill(p.box, k.Text, k.Bg)
	edge := canvas.Style{Fg: k.Edge, Bg: k.Bg}
	if focused {
		edge = canvas.Style{Fg: k.Accent, Bg: k.Bg, Bold: true}
	}
	c.Border(p.box, edge)
	in := a.parts(p)
	title, intro, body, foot := in.title, in.intro, in.body, in.foot
	muted := canvas.Style{Fg: k.Muted}

	status, loud := a.status(p)
	st := muted
	if loud {
		st = canvas.Style{Fg: p.colors.warn, Bold: true}
	}
	name := k.Glyph + " " + k.Name
	if p.role == worker { // the title of a thread can be long, and what it does matters more
		name = canvas.Truncate(name, max(12, title.W-canvas.Width(status)-2))
	}
	odd := canvas.Style{Fg: p.colors.warn}
	w := c.Text(title.X, title.Y, title.W, name, canvas.Style{Fg: k.Accent, Bold: true})
	_, short, _ := strings.Cut(status, " · ") // the first part is only that it is ready
	for _, s := range []string{status, short} {
		n := canvas.Width(s)
		if w+n+2 > title.W {
			continue
		}
		c.Text(title.X+title.W-n, title.Y, n, s, st)
		if at := a.goKey(a.in(a.slot(p))[0]); at != "" && w+n+10 <= title.W && len(a.panes) > 1 {
			w += 2 + c.Text(title.X+w+2, title.Y, 5, "Alt+"+at, muted)
		}
		free, strange := title.W-w-n-4, p.odd() != "" && p.usable()
		if intro.H == 0 && free > 8 && (strange || p.role == planner) {
			st := muted
			if strange {
				st = odd
			}
			c.Text(title.X+w+2, title.Y, free, canvas.Truncate(a.subtitle(p), free), st)
		}
		break
	}
	for _, x := range in.links {
		c.Line(x.r.X, x.r.Y, x.r.W, x.l)
	}
	if in.rule.W > 0 {
		c.Text(in.rule.X, in.rule.Y, in.rule.W, strings.Repeat("─", in.rule.W), canvas.Style{Fg: k.Edge})
	}
	if intro.H > 0 {
		k.Mascot.Draw(c, intro.X, intro.Y+1, k.Bg, p.state == working && a.frame%30 == 0)
		x, w := intro.X+theme.MascotW+2, intro.W-theme.MascotW-2
		c.Text(x, intro.Y+2, w, canvas.Truncate(p.hello(), w), canvas.Style{Fg: k.Accent, Bold: true})
		about := muted
		if p.odd() != "" && p.usable() {
			about = odd
		}
		c.Text(x, intro.Y+3, w, canvas.Truncate(a.subtitle(p), w), about)
		c.Text(intro.X, intro.Y+intro.H-1, intro.W, strings.Repeat("─", intro.W), canvas.Style{Fg: k.Edge})
	}
	var cur *tea.Cursor
	if p.cli && p.tile != nil {
		cur = a.drawTile(c, p)
	} else if body.W > 0 && body.H > 0 {
		a.drawLog(c, p, body)
	}
	a.drawFoot(c, p, foot)
	return cur
}

// hello is the greeting, which only suits a tile that takes a prompt.
func (p *pane) hello() string {
	if p.usable() || p.state == idle {
		return p.look.Greeting
	}
	return "Not ready yet."
}

// subtitle is the line under the greeting.
func (a *App) subtitle(p *pane) string {
	switch p.state {
	case signedOut:
		return "Signed out"
	case missing:
		return "Not installed"
	case ended:
		return "Stopped"
	case held:
		return "Not started yet"
	case idle, waiting, starting:
		return "One moment"
	case parked:
		return "Not running"
	}
	if p.cli {
		return "Its own CLI"
	}
	model := p.modelName()
	if p.role == planner { // the name of the tile does not say who that is
		model = strings.TrimSuffix(a.lead(p.Key).Name+" · "+model, " · ")
	}
	return cmp.Or(model, "Signed in") + p.odd()
}

// odd goes behind the name of the model when another one answers than the person
// may expect.
func (p *pane) odd() string {
	if p.detour.To == "" && p.foreign != "" && p.foreign == p.model {
		return ", not a model of " + p.Maker
	}
	return p.through()
}

// through says where the requests go, if not to the maker of the tool.
func (p *pane) through() string {
	if p.detour.To == "" {
		return ""
	}
	return ", through " + p.detour.To
}

func (p *pane) modelName() string {
	if m := p.modelNow(); m != nil && m.Name != "" {
		return textsafe.Line(m.Name)
	}
	return textsafe.Line(p.model)
}

// modelNow finds the model in use in the tool's list. The list also has an
// entry for the default, which is only right when nothing else fits.
func (p *pane) modelNow() *provider.Model {
	model := p.model
	for _, m := range p.models {
		if m.ID == "default" && (model == "" || model == "default") {
			model = m.Full // name the real one, not "default"
		}
	}
	var found *provider.Model
	for i := range p.models {
		m := &p.models[i]
		if m.ID == model {
			return m
		}
		if m.Full != "" && m.Full == model && (found == nil || found.ID == "default") {
			found = m
		}
	}
	return found
}

func (a *App) drawTile(c *canvas.Canvas, p *pane) *tea.Cursor {
	r := p.body
	p.tile.Draw(c, r)
	f := p.tile.Frame()
	if f.Scrolled > 0 {
		s := fmt.Sprintf(" %d rows back, any key returns ", f.Scrolled)
		w := canvas.Width(s)
		if w < r.W {
			c.Text(r.X+r.W-w, r.Y+r.H-1, w, s, canvas.Style{Fg: p.look.Bg, Bg: p.look.Accent})
		}
	}
	if p.state == ended {
		h := 3
		box := canvas.Rect{X: r.X, Y: r.Y + r.H - h, W: r.W, H: h}
		if box.Y >= r.Y {
			c.Fill(box, p.look.Text, p.look.BgHi)
			c.Text(box.X+1, box.Y, box.W-2, "The CLI has closed.", canvas.Style{Fg: p.look.Accent, Bold: true})
			c.Text(box.X+1, box.Y+1, box.W-2, canvas.Truncate(p.why, box.W-2), canvas.Style{Fg: p.look.Muted})
			c.Text(box.X+1, box.Y+2, box.W-2, "Enter starts it again", canvas.Style{Fg: p.look.Text})
		}
		return nil
	}
	if a.all || a.pane() != p || a.dialog != nil || !f.CursorShown || f.CurX >= r.W || f.CurY >= r.H {
		return nil
	}
	cur := tea.NewCursor(r.X+f.CurX, r.Y+f.CurY)
	cur.Shape, cur.Blink, cur.Color = f.CursorShape, f.CursorBlink, p.look.Accent
	return cur
}

// drawLog draws the built-in view: the conversation, and under it what is
// going on now.
func (a *App) drawLog(c *canvas.Canvas, p *pane, r canvas.Rect) {
	pal := p.colors
	muted := canvas.Style{Fg: pal.muted}
	var below []canvas.Line
	for _, m := range p.queue {
		below = append(below, canvas.Line{{Text: "› ", Style: muted}, {Text: canvas.Truncate(textsafe.Line(m.shown), r.W-14), Style: muted}, {Text: "  (next)", Style: canvas.Style{Fg: pal.accent}}})
	}
	if p.state == working && len(p.asks) == 0 {
		d := time.Since(p.since)
		s := canvas.Line{
			{Text: spin[a.frame/2%len(spin)] + " ", Style: canvas.Style{Fg: pal.accent, Bold: true}},
			{Text: words[(p.word+int(d.Seconds())/12)%len(words)] + "… ", Style: canvas.Style{Fg: pal.accent}},
			{Text: took(d), Style: muted},
		}
		if p.note != "" {
			s = append(s, canvas.Span{Text: " · " + p.note, Style: canvas.Style{Fg: pal.warn}})
		}
		switch {
		case !p.stopAt.IsZero() && time.Since(p.stopAt) > 4*time.Second:
			s = append(s, canvas.Span{Text: " · not stopping? " + a.press("restart") + " restarts it", Style: muted})
		case !p.stopAt.IsZero():
			s = append(s, canvas.Span{Text: " · stopping", Style: muted})
		case a.pane() == p:
			s = append(s, canvas.Span{Text: " · Esc stops", Style: muted})
		}
		below = append(below, s)
	}
	if p.state == ready && len(p.behind) > 0 {
		end := " · " + a.press("stop") + " stops it"
		s := "Still runs " + p.running()
		below = append(below, canvas.Line{{Text: canvas.Truncate(s, max(12, r.W-canvas.Width(end))), Style: canvas.Style{Fg: pal.accent}}, {Text: end, Style: muted}})
	}
	if card := a.card(p, r.W); len(card) > 0 {
		below = append(below, card...)
	}
	if p.files > 0 && p.state == ready {
		l := a.toKeep(p, " not in your folder yet")
		if l.Width() > r.W {
			l = a.toKeep(p, " to keep")
		}
		below = append(below, l)
	}
	if n := len(below); n > 0 && len(p.log) > 0 {
		below = append([]canvas.Line{nil}, below...)
	}
	k := p.ask()
	var box askBox
	if k != nil {
		box = a.layoutAsk(p, k, r)
	}
	h := r.H - box.h
	if len(below) > h {
		below = below[len(below)-h:]
	}
	h -= len(below)
	rows := p.height(r.W)
	if p.scroll > 0 && p.rowsW == r.W { // keep what the person is reading in place
		p.scroll = max(1, p.scroll+rows-p.rows)
	}
	p.rows, p.rowsW = rows, r.W
	p.scroll = max(0, min(p.scroll, rows-h))
	y := r.Y
	for _, l := range p.visible(r.W, h, p.scroll) {
		c.Line(r.X, y, r.W, l)
		y++
	}
	if p.scroll > 0 && h > 1 {
		s := fmt.Sprintf(" ↓ %s ", plural(p.scroll, "newer row"))
		c.Text(r.X+max(0, r.W-canvas.Width(s)), r.Y+h-1, r.W, s, canvas.Style{Fg: p.look.Bg, Bg: pal.accent})
	}
	for _, l := range below {
		c.Line(r.X, y, r.W, l)
		y++
	}
	if k != nil {
		a.drawAsk(c, p, k, canvas.Rect{X: r.X, Y: r.Y + r.H - box.h, W: r.W, H: box.h}, box)
	}
}

// card explains a tile that can't take a prompt, and what Enter does.
func (a *App) card(p *pane, w int) []canvas.Line {
	head, text, enter := "", p.why, ""
	switch p.state {
	case parked:
		switch {
		case p.th.line:
			head, text = "In line", fmt.Sprintf("%d threads work at the same time. This one starts by itself when there is room. Esc takes it out of the line.", maxWorking)
		case p.th.begun:
			head, text = "Not running", "Write to it, and it goes on where it stopped."
		default:
			head, text = "Not started", "Write to it, and it starts with its task."
		}
	case waiting:
		head, text = "Making a copy of the project", "Each agent gets its own, so they can't overwrite each other."
		if p.decides.open() {
			head, text = "The settings of its tools have changed", "Answer the question about that first."
		}
	case held:
		head, enter = "Not started yet", "Enter tries again and asks first"
	case starting:
		if time.Since(p.since) < 15*time.Second {
			return nil
		}
		key := a.leaderName() + " "
		head = p.Name + " has not answered for " + took(time.Since(p.since))
		text = key + a.keyFor("restart") + " starts it again."
		if p.role == member {
			text += " " + key + a.keyFor("view") + " shows its own CLI, which may say what is wrong."
		}
	case signedOut:
		head, enter = "Signed out", "Enter opens the sign-in of "+p.Command
		if p.role == member {
			enter = "Enter opens " + p.Name + "'s own sign-in"
		}
		if p.Login == nil {
			enter = ""
		}
	case missing:
		head, enter = "Not installed: "+p.command, "Enter looks again"
	case ended:
		head, enter = p.Name+" stopped", "Enter starts it again"
		if !p.wasReady && (p.id != "" || p.latest) { // the conversation may never open
			enter += ". " + a.leaderName() + " " + a.keyFor("new") + " begins a new conversation"
		}
	default:
		return nil
	}
	pal := p.colors
	out := wrap(canvas.Line{{Text: head, Style: canvas.Style{Fg: pal.warn, Bold: true}}}, w, 0)
	if text != "" {
		for _, l := range strings.Split(text, "\n") {
			out = append(out, wrap(canvas.Line{{Text: textsafe.Line(l), Style: canvas.Style{Fg: pal.muted}}}, w, 0)...)
		}
	}
	if enter != "" {
		out = append(out, wrap(canvas.Line{{Text: enter, Style: canvas.Style{Fg: pal.text}}}, w, 0)...)
	}
	return out
}

// toKeep says how much work an agent's copy holds, and the key for it.
func (a *App) toKeep(p *pane, words string) canvas.Line {
	return canvas.Line{
		{Text: plural(p.files, "file") + words + " · ", Style: canvas.Style{Fg: p.look.Muted}},
		{Text: a.press("keep"), Style: canvas.Style{Fg: p.look.Text, Bold: true}},
	}
}

// drawFoot shows the view, the mode, and how much is used of the conversation's
// room and of the limits. In a narrow tile the view goes first, because the
// top row says it too. The mode always stays.
func (a *App) drawFoot(c *canvas.Canvas, p *pane, r canvas.Rect) {
	muted := canvas.Style{Fg: p.look.Muted}
	auto := canvas.Style{Fg: p.colors.warn, Bold: true}
	var views []canvas.Line // the longest that fits is shown
	switch {
	case p.role == planner:
		views = []canvas.Line{{{Text: "only reads and plans", Style: muted}}, {{Text: "only plans", Style: muted}}}
	case p.role == worker && p.mode == provider.Auto:
		views = []canvas.Line{{{Text: "thread · own copy · ", Style: muted}, {Text: "auto", Style: auto}}, {{Text: "auto", Style: auto}}}
	case p.role == worker:
		views = []canvas.Line{{{Text: "thread · own copy · asks first", Style: muted}}, {{Text: "asks first", Style: muted}}}
	case !p.cli && p.mode == provider.Auto:
		views = []canvas.Line{{{Text: "built-in view · ", Style: muted}, {Text: "auto", Style: auto}}, {{Text: "auto", Style: auto}}}
	case !p.cli:
		views = []canvas.Line{{{Text: "built-in view · asks first", Style: muted}}, {{Text: "asks first", Style: muted}}}
	default:
		own := canvas.Line{{Text: "its own CLI", Style: muted}}
		short := own
		if p.Asks != "" {
			st := muted
			if p.Unasked {
				st = auto
			}
			short = canvas.Line{{Text: p.Asks, Style: st}}
			own = append(own, canvas.Span{Text: " · ", Style: muted}, short[0])
		}
		if p.mode == provider.Auto && p.Start != nil {
			// What the person changed in there since, nobody here knows.
			short = canvas.Line{{Text: "started in auto", Style: auto}}
			own = append(own, canvas.Span{Text: " · ", Style: auto}, short[0])
		}
		if p.files > 0 {
			dot := canvas.Line{{Text: " · ", Style: muted}}
			views = append(views,
				slices.Concat(own, dot, a.toKeep(p, " not in your folder yet")),
				slices.Concat(own, dot, a.toKeep(p, " to keep")),
				slices.Concat(own, dot, canvas.Line{{Text: plural(p.files, "file") + " to keep", Style: canvas.Style{Fg: p.look.Text}}}))
		}
		views = append(views, own, short)
	}
	if a.trust.Limited {
		views = slices.Insert(views, 0, slices.Concat(views[0], canvas.Line{{Text: " · without the project's programs", Style: muted}}))
	}
	view, use := views[len(views)-1], canvas.Line(nil)
fit:
	for i, l := range a.useLines(p) {
		for j, v := range views {
			// A time or an age is no reason to leave out what a tile with a
			// tool's own CLI says here, because nothing else says it.
			if j > 0 && (i == 0 || p.cli && l.times) {
				break
			}
			if v.Width()+l.Width()+2 <= r.W {
				view, use = v, l.Line
				break fit
			}
		}
	}
	c.Line(r.X, r.Y, r.W, view)
	if n := use.Width(); n > 0 {
		c.Line(r.X+r.W-n, r.Y, n, use)
	}
}

// useLine is one way to say how much is used.
type useLine struct {
	canvas.Line
	times bool // it says when a limit starts again, or how old the numbers are
}

// oldLimits reports whether the limits are from a while ago.
func (p *pane) oldLimits(now time.Time) bool { return p.limitsOld || now.Sub(p.limitsAt) > 6*time.Hour }

// useLines are the ways to say how much is used, in the order in which they are
// tried. The first one has the times at which all limits start again. In the
// others only a limit that is nearly used up has one, as long as it fits.
func (a *App) useLines(p *pane) (lines []useLine) {
	full, now := a.contextSpan(p), a.clock()
	old := p.oldLimits(now)
	// A limit that has started again since it was read says nothing any more.
	limits := slices.DeleteFunc(slices.Clone(p.limits), func(w provider.Window) bool { return !w.Resets.IsZero() && w.Resets.Before(now) })
	most := limits
	if len(limits) > 1 {
		most = []provider.Window{slices.MaxFunc(limits, func(x, y provider.Window) int { return cmp.Compare(x.Used, y.Used) })}
	}
	line := func(l canvas.Line, limits []provider.Window, from int) {
		lines = append(lines, a.useLine(p, slices.Clone(l), limits, from, old, now))
	}
	line(full, limits, 0)
	line(full, limits, nearly)
	line(full, limits, never)
	line(full, most, nearly)
	line(full, most, never)
	if old { // then the count of the conversation is worth more
		line(full, nil, never)
	}
	line(nil, limits, never)
	line(nil, most, never)
	line(nil, nil, never)
	return lines
}

// In percent, as shown.
const (
	filled = 80  // of a conversation is worth a look
	nearly = 75  // of a limit is worth a warning
	almost = 90  // of a limit is worth a stronger one
	never  = 101 // of a limit
)

// contextSpan says how full the conversation is, if the tool said so. That is
// never an alarm, because the tools make room by themselves.
func (a *App) contextSpan(p *pane) canvas.Line {
	if p.context == nil {
		return nil
	}
	st, n := canvas.Style{Fg: p.look.Muted}, percent(p.context.Used)
	if n >= filled {
		st.Fg = p.colors.warn
	}
	return canvas.Line{{Text: fmt.Sprintf("context %d%%", n), Style: st}}
}

// useLine puts the limits behind l, with the times for those of which at least
// from percent are used. Old numbers are shown with their age, and never as a
// warning.
func (a *App) useLine(p *pane, l canvas.Line, limits []provider.Window, from int, old bool, now time.Time) useLine {
	muted, times := canvas.Style{Fg: p.look.Muted}, false
	for _, w := range limits {
		if len(l) > 0 {
			l = append(l, canvas.Span{Text: " · ", Style: muted})
		}
		st, n := muted, percent(w.Used)
		switch {
		case old:
		case n >= almost:
			st = canvas.Style{Fg: p.colors.bad, Bold: true}
		case n >= nearly:
			st = canvas.Style{Fg: p.colors.warn}
		}
		l = append(l, canvas.Span{Text: fmt.Sprintf("%s %d%%", w.Name, n), Style: st})
		if !old && n >= from && !w.Resets.IsZero() {
			l, times = append(l, canvas.Span{Text: ", resets " + clockTime(w.Resets, now), Style: muted}), true
		}
	}
	if old && len(limits) > 0 {
		l, times = append(l, canvas.Span{Text: " (" + ago(p.limitsAt, now) + ")", Style: muted}), true
	}
	return useLine{l, times}
}

func percent(part float64) int { return int(part*100 + 0.5) }

// clockTime says when something in the future is: the time for today, the day
// too for the days after, and the date for what is further away.
func clockTime(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	switch {
	case t.YearDay() == now.YearDay() && t.Year() == now.Year():
		return t.Format("15:04")
	case t.Sub(now) < 6*24*time.Hour:
		return t.Format("Mon 15:04")
	}
	return t.Format("2 Jan")
}

func (a *App) drawStrip(c *canvas.Canvas) {
	r := a.lay.strip
	if r.W == 0 {
		return
	}
	for _, e := range a.strip() {
		if e.r.W > 0 {
			c.Line(e.r.X, r.Y, r.X+r.W-e.r.X, e.l)
		}
	}
}

const enterHint = "Enter does what the tile says."

func (a *App) drawPrompt(c *canvas.Canvas) *tea.Cursor {
	r, p, t := a.lay.prompt, a.pane(), a.theme
	muted := canvas.Style{Fg: t.Muted}
	accent, label, hint := p.look.Accent, p.Name, p.hello()
	inTile := p.cli && !a.all
	k := a.asking()
	switch {
	case a.all:
		accent, label, hint = t.Accent, "All", a.reachHint()
	case inTile && p.tile == nil:
		accent, hint = t.Edge, enterHint
	case inTile && p.state == ended:
		accent, hint = t.Edge, "This CLI has closed. Enter starts it again."
	case inTile:
		accent, hint = t.Edge, "You are typing in the tile."
		if len(a.panes) > 1 {
			hint += " " + a.press("all") + " writes to all."
		}
	case k != nil && k.question != nil:
		label, hint = "Answer", "A number from above, or your own words"
		if len(k.now().Options) == 0 {
			hint = "Type your answer here"
		}
	case k != nil:
		hint = "y or n and Enter, or a message for later"
	case !p.usable() && p.state != idle:
		hint = enterHint
	case p.role == worker:
		hint = "Write to this thread"
	}
	c.Border(r, canvas.Style{Fg: accent, Bold: !inTile})
	x := r.X + 2
	st := canvas.Style{Fg: accent, Bold: true}
	if inTile {
		st = canvas.Style{Fg: t.Muted}
	}
	n := c.Text(x, r.Y+1, r.W-4, label+" › ", st)
	w := r.W - 4 - n
	y := r.Y + 1
	if p.gift != nil && !a.all {
		c.Text(x+n, y, w, canvas.Truncate("⤷ "+p.gift.label+"  (Backspace removes it)", w), canvas.Style{Fg: cmp.Or(p.gift.from, p).look.Accent})
		y++
	}
	rows, cx, cy := a.edit.Rows(w)
	h := r.Y + r.H - 1 - y
	first := max(0, min(cy-h+1, len(rows)-h))
	if cy < first {
		first = cy
	}
	if a.edit.Empty() {
		c.Text(x+n, y, w, canvas.Truncate(hint, w), muted)
	}
	for i := 0; i < h && first+i < len(rows); i++ {
		c.Text(x+n, y+i, w, rows[first+i], canvas.Style{Fg: t.Text})
	}
	if inTile || a.dialog != nil {
		return nil
	}
	cur := tea.NewCursor(x+n+cx, y+cy-first)
	cur.Color, cur.Shape = accent, tea.CursorBar
	return cur
}

// drawHint draws the last row: a message, or the keys that work now.
func (a *App) drawHint(c *canvas.Canvas) {
	r, t := a.lay.hint, a.theme
	key := canvas.Style{Fg: t.Text, Bold: true}
	say := canvas.Style{Fg: t.Muted}
	if a.flashText != "" && !a.leader {
		c.Text(r.X, r.Y, r.W, canvas.Truncate(a.flashText, r.W), canvas.Style{Fg: t.Warn})
		return
	}
	var l canvas.Line
	var items [][2]string
	switch {
	case a.dialog != nil:
		items = a.dialog.keys()
	case a.leader:
		l, items = canvas.Line{{Text: a.leaderName(), Style: canvas.Style{Fg: t.Accent, Bold: true}}}, a.leaderKeys()
	default:
		items = a.directKeys()
		if n := len(items); n > 0 && items[0][0] == altPlus {
			l, items = canvas.Line{{Text: altPlus, Style: key}}, items[1:]
		}
	}
	for _, it := range items {
		if len(l) > 0 {
			l = append(l, canvas.Span{Text: "   "})
		}
		if l.Width()+canvas.Width(it[0]+it[1])+1 > r.W {
			break
		}
		l = append(l, canvas.Span{Text: it[0], Style: key}, canvas.Span{Text: " " + it[1], Style: say})
	}
	c.Line(r.X, r.Y, r.W, l)
}

const altPlus = "Alt +"

// directKeys are the keys that are of use now without the leader, the ones that
// matter most first. All of them are in the list that the first one opens.
func (a *App) directKeys() (items [][2]string) {
	p := a.pane()
	add := func(when bool, act, what string) {
		if k, ok := strings.CutPrefix(a.press(act), "Alt+"); when && ok {
			items = append(items, [2]string{k, what})
		}
	}
	add(true, "actions", "all actions")
	add(true, "quit", "quit")
	add(slices.ContainsFunc(a.panes, func(x *pane) bool { return x != p && x.needsYou() }), "waiting", "needs you")
	if k := a.goKey(a.orch); k != "" && p != a.orch {
		items = append(items, [2]string{k, "orchestrator"})
	}
	add(!p.cli, "model", map[bool]string{true: "who leads, model", false: "model"}[p.role == planner])
	add(len(a.workers()) > 0, "threads", "threads")
	add(!a.roomForOne(), "zoom", map[bool]string{false: "zoom tile", true: "show all"}[a.zoom])
	add(len(a.panes) > 1, "all", "write to all")
	if a.orch != nil && a.anyWorking() {
		items = append(items, [2]string{a.press("halt"), "stop all"})
	}
	return append([][2]string{{altPlus, ""}}, items...)
}

// leaderKeys are the keys after the leader that are of use now, the ones that
// matter most first.
func (a *App) leaderKeys() (items [][2]string) {
	p := a.pane()
	many := len(a.panes) > 1
	add := func(when bool, key, what string) {
		if when {
			items = append(items, [2]string{key, what})
		}
	}
	add(true, a.keyFor("help"), "all keys")
	add(true, a.keyFor("quit"), "quit")
	add(a.orch != nil && p != a.orch, "0", "orchestrator")
	add(many, "1-"+fmt.Sprint(min(9, len(a.members()))), "tile")
	add(len(a.workers()) > 0, a.keyFor("threads"), "threads")
	add(slices.ContainsFunc(a.panes, func(x *pane) bool { return x != p && x.needsYou() }), a.keyFor("waiting"), "needs you")
	add(a.orch != nil && a.anyWorking(), a.keyFor("halt"), "stop all")
	add(!a.roomForOne(), a.keyFor("zoom"), map[bool]string{false: "zoom tile", true: "show all"}[a.zoom])
	add(many, a.keyFor("all"), "send to all")
	add(p.Start != nil && !p.cli && p.role == member, a.keyFor("view"), "its own CLI")
	add(p.Start != nil && p.cli, a.keyFor("view"), "built-in view")
	add(many && p.role != planner, a.keyFor("handoff"), "hand over")
	add(true, a.keyFor("tool"), "open a tool")
	add(p.tree != nil, a.keyFor("keep"), "keep changes")
	add(!p.cli, a.keyFor("model"), "model")
	add(!p.cli && p.role == member, a.keyFor("mode"), "ask or auto")
	add(!p.cli, a.keyFor("copy"), "copy reply")
	add(!p.cli, a.keyFor("expand"), "more detail")
	add(many && a.lay.how != single, "arrows", "resize")
	return items
}

// reachHint says in the empty prompt who a message to all really gets to.
func (a *App) reachHint() string {
	to := a.reach()
	var out []string
	if len(to.sent) > 0 {
		out = append(out, "Goes to "+and(paneNames(to.sent)))
	}
	if len(to.paste) > 0 {
		out = append(out, "Copied to paste into "+and(paneNames(to.paste)))
	}
	if len(to.not) > 0 {
		out = append(out, "Not to "+and(paneNames(to.not)))
	}
	return strings.Join(out, ". ")
}

// stripEntry is a hidden tile in the row that lists them.
type stripEntry struct {
	l canvas.Line
	r canvas.Rect
}

// strip lays out the row with the hidden tiles. When it is too narrow for
// all of them, only their signs are shown.
func (a *App) strip() []stripEntry {
	line := func(short bool) []stripEntry {
		out := make([]stripEntry, len(a.front))
		x := a.lay.strip.X
		first := 0
		if a.orch != nil {
			first = a.slot(a.orch)
		}
		for n := range a.front {
			i := (first + n) % len(a.front)
			if a.lay.panes[i].W > 0 {
				continue
			}
			p, number := a.front[i], fmt.Sprint(i+1)
			if k := a.goKey(a.in(i)[0]); k != "" { // threads are in the place of the agent that does them
				number = k
			}
			s, loud := a.status(p)
			st := canvas.Style{Fg: a.theme.Muted}
			if loud {
				st = canvas.Style{Fg: a.theme.Warn, Bold: true}
			}
			name, gap := p.look.Glyph+" "+p.Name+" ", "    "
			if short {
				name, gap = p.look.Glyph+" ", "  "
				if s = ""; loud {
					s = "!"
				}
			}
			l := canvas.Line{
				{Text: number + " ", Style: canvas.Style{Fg: a.theme.Muted}},
				{Text: name, Style: canvas.Style{Fg: p.look.Accent, Bold: true}},
				{Text: s + gap, Style: st},
			}
			out[i] = stripEntry{l, canvas.Rect{X: x, Y: a.lay.strip.Y, W: l.Width(), H: 1}}
			x += l.Width()
		}
		return out
	}
	long := line(false)
	for _, e := range long {
		if e.r.X+e.r.W > a.lay.strip.X+a.lay.strip.W+4 {
			return line(true)
		}
	}
	return long
}
