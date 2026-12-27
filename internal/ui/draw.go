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
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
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
	c := canvas.New(max(1, a.w), max(1, a.h), t.Text, t.Bg)
	var cur *tea.Cursor
	switch {
	case a.w == 0:
	case a.lay.small:
		c.Text(1, 0, a.w-2, "Make this window larger", canvas.Style{Fg: t.Accent, Bold: true})
	default:
		a.drawHeader(c)
		for i, p := range a.panes {
			if a.lay.panes[i].W > 0 {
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
	a.last = c
	v := tea.NewView(c.Render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.ReportFocus = true
	v.BackgroundColor = t.Bg
	v.Cursor = cur
	v.WindowTitle = a.windowTitle()
	return v
}

func (a *App) windowTitle() string {
	s := brand.Title
	if a.dir != "" {
		s += " · " + textsafe.Line(baseName(a.dir))
	}
	for _, p := range a.panes {
		if p.needsYou() {
			return "● " + s + " · " + p.Name + " needs you"
		}
	}
	return s
}

func (a *App) drawHeader(c *canvas.Canvas) {
	t, r := a.theme, a.lay.header
	bold := canvas.Style{Fg: t.Text, Bold: true}
	muted := canvas.Style{Fg: t.Muted}
	where := ""
	if a.dir != "" {
		n := len(a.panes)
		if n == 1 {
			where = a.panes[0].Name + " is in " + textsafe.Line(config.Short(a.dir))
		} else {
			where = number(n) + " agents are in " + textsafe.Line(config.Short(a.dir))
		}
	}
	if !a.lay.big {
		x := r.X + 1
		x += c.Text(x, r.Y, r.W, theme.ClayPotSmall+" ", canvas.Style{Fg: t.Accent})
		x += c.Text(x, r.Y, r.W, brand.Title+"  ", bold)
		c.Text(x, r.Y, r.X+r.W-x, canvas.Truncate(where, r.X+r.W-x), muted)
		return
	}
	t.Mascot.Draw(c, r.X+2, r.Y+1, t.Bg, a.blink())
	x, w := r.X+theme.MascotW+6, r.W-theme.MascotW-6
	c.Text(x, r.Y+2, w, brand.Title, bold)
	line := greeting(time.Now()) + "."
	if where != "" {
		line += " " + where
	}
	c.Text(x, r.Y+3, w, canvas.Truncate(line, w), muted)
	c.Text(x, r.Y+4, w, canvas.Truncate(a.summary(), w), muted)
}

// summary says what the agents are doing, only when there is something.
func (a *App) summary() string {
	var out []string
	for _, p := range a.panes {
		switch {
		case p.needsYou():
			out = append(out, p.Name+" needs you")
		case p.state == working:
			out = append(out, p.Name+" is working")
		}
	}
	return strings.Join(out, " · ")
}

// blink is true for a moment now and then while an agent works.
func (a *App) blink() bool { return a.anyWorking() && a.frame%30 == 0 }

func (p *pane) status() (string, bool) {
	switch {
	case p.needsYou():
		return "needs you", true
	case p.state == working:
		return "working", false
	case p.state == idle:
		return "", false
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
	case p.cli:
		return "its own CLI", false
	}
	return "ready", false
}

func (a *App) drawPane(c *canvas.Canvas, p *pane) *tea.Cursor {
	k := p.look
	focused := a.all || a.pane() == p
	c.Fill(p.box, k.Text, k.Bg)
	edge := canvas.Style{Fg: k.Edge, Bg: k.Bg}
	if focused {
		edge = canvas.Style{Fg: k.Accent, Bg: k.Bg, Bold: true}
	}
	c.Border(p.box, edge)
	title, intro, body, foot := inside(p.box, p.cli)
	muted := canvas.Style{Fg: k.Muted}

	status, loud := p.status()
	st := muted
	if loud {
		st = canvas.Style{Fg: p.colors.warn, Bold: true}
	}
	name := c.Text(title.X, title.Y, title.W, k.Glyph+" "+k.Name, canvas.Style{Fg: k.Accent, Bold: true})
	if n := canvas.Width(status); name+n+2 <= title.W {
		c.Text(title.X+title.W-n, title.Y, n, status, st)
	}
	if intro.H > 0 {
		k.Mascot.Draw(c, intro.X, intro.Y, k.Bg, p.state == working && a.frame%30 == 0)
		x, w := intro.X+theme.MascotW+2, intro.W-theme.MascotW-2
		c.Text(x, intro.Y+1, w, canvas.Truncate(k.Greeting, w), canvas.Style{Fg: k.Accent, Bold: true})
		c.Text(x, intro.Y+2, w, canvas.Truncate(p.about(), w), muted)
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

// about is the line under the greeting.
func (p *pane) about() string {
	switch p.state {
	case signedOut:
		return "Signed out"
	case missing:
		return "Not installed"
	case ended:
		return "Stopped"
	case idle, held, waiting, starting:
		return "One moment"
	}
	if p.cli {
		return "Its own CLI"
	}
	if m := p.modelName(); m != "" {
		return m
	}
	return "Signed in"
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
		switch {
		case !p.stopAt.IsZero() && time.Since(p.stopAt) > 4*time.Second:
			s = append(s, canvas.Span{Text: " · not stopping? " + a.leaderName() + " " + a.keyFor("restart") + " restarts it", Style: muted})
		case !p.stopAt.IsZero():
			s = append(s, canvas.Span{Text: " · stopping", Style: muted})
		case a.pane() == p:
			s = append(s, canvas.Span{Text: " · Esc stops", Style: muted})
		}
		below = append(below, s)
	}
	if card := p.card(r.W); len(card) > 0 {
		below = append(below, card...)
	}
	if n := len(below); n > 0 && len(p.log) > 0 {
		below = append([]canvas.Line{nil}, below...)
	}
	var box []canvas.Line
	k := p.ask()
	boxH := 0
	if k != nil {
		boxH = a.askBox(p, k, r, &box)
	}
	h := r.H - boxH
	if len(below) > h {
		below = below[len(below)-h:]
	}
	h -= len(below)
	limit := max(0, p.height(r.W)-h)
	p.scroll = min(p.scroll, limit)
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
		a.drawAsk(c, p, k, canvas.Rect{X: r.X, Y: y, W: r.W, H: boxH}, box)
	}
}

// card explains a tile that can't take a prompt, and what Enter does.
func (p *pane) card(w int) []canvas.Line {
	head, text, enter := "", p.why, ""
	switch p.state {
	case waiting:
		head, text = "Making a copy of the project", "Each agent gets its own, so they can't overwrite each other."
	case held:
		head, text, enter = "Not started yet", "Another agent already works in this folder. This is not a git project, so both would change the same files.", "Enter starts it anyway"
	case signedOut:
		head, enter = "Signed out", "Enter opens "+p.Name+"'s own sign-in"
		if p.Login == nil {
			enter = ""
		}
	case missing:
		head, enter = "Not installed: "+p.command, "Enter looks again"
	case ended:
		head, enter = p.Name+" stopped", "Enter starts it again"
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

// askBox lays out the question on top and returns the height of its box.
func (a *App) askBox(p *pane, k *ask, r canvas.Rect, body *[]canvas.Line) int {
	title, rows := p.askRows(k, r.W-4)
	*body = append(append([]canvas.Line{}, title...), rows...)
	return min(r.H, max(len(title)+len(rows)+4, 6)) // borders, empty row, keys
}

func (a *App) drawAsk(c *canvas.Canvas, p *pane, k *ask, r canvas.Rect, all []canvas.Line) {
	pal := p.colors
	c.Fill(r, pal.text, p.look.BgHi)
	c.Border(r, canvas.Style{Fg: pal.warn, Bg: p.look.BgHi})
	x, w := r.X+2, r.W-4
	title, _ := p.askRows(k, w)
	body := all[len(title):]
	y := r.Y + 1
	bottom := r.Y + r.H - 2 // the row with the keys
	for _, l := range title {
		if y < bottom {
			c.Line(x, y, w, l)
			y++
		}
	}
	h := max(0, bottom-y)
	if len(body) < h {
		h = len(body)
	}
	k.scroll = max(0, min(k.scroll, len(body)-h))
	for i := 0; i < h; i++ {
		c.Line(x, y, w, body[k.scroll+i])
		y++
	}
	k.more = len(body) - k.scroll - h
	if a.pane() == p && !a.all && a.dialog == nil {
		if k.shown.IsZero() {
			k.shown = time.Now()
		}
		if k.more == 0 {
			k.seen = true
		}
	}
	c.Line(x, bottom, w, a.keysFor(p, k))
	if k.scroll > 0 || k.more > 0 {
		s := fmt.Sprintf(" %d-%d of %d ", k.scroll+1, k.scroll+h, len(body))
		c.Text(r.X+r.W-2-len(s), r.Y+r.H-1, len(s), s, canvas.Style{Fg: pal.warn})
	}
}

// drawFoot shows the view, the mode and the limits. In a narrow tile the view
// goes first, because the top row says it too. The mode always stays.
func (a *App) drawFoot(c *canvas.Canvas, p *pane, r canvas.Rect) {
	muted := canvas.Style{Fg: p.look.Muted}
	view, mode := canvas.Line{{Text: "its own CLI", Style: muted}}, canvas.Line(nil)
	if !p.cli {
		view = canvas.Line{{Text: "built-in view · ", Style: muted}}
		mode = canvas.Line{{Text: "asks first", Style: muted}}
		if p.mode == provider.Auto {
			mode = canvas.Line{{Text: "auto", Style: canvas.Style{Fg: p.colors.warn, Bold: true}}}
		}
	}
	limits := a.limitsLine(p, false)
	fits := func(l ...canvas.Line) bool {
		n := 2
		for _, x := range l {
			n += x.Width()
		}
		return n <= r.W
	}
	switch {
	case fits(view, mode, limits):
	case fits(mode, limits):
		view = nil
	default:
		view, limits = nil, a.limitsLine(p, true)
		if !fits(mode, limits) {
			limits = nil
		}
	}
	c.Line(r.X, r.Y, r.W, append(view, mode...))
	if n := limits.Width(); n > 0 {
		c.Line(r.X+r.W-n, r.Y, n, limits)
	}
}

// limitsLine lists how much of each limit is used: all of them, or the most
// used one when there is room for only one.
func (a *App) limitsLine(p *pane, only bool) canvas.Line {
	muted := canvas.Style{Fg: p.look.Muted}
	show := p.limits
	if only && len(show) > 1 {
		show = []provider.Window{slices.MaxFunc(show, func(x, y provider.Window) int { return cmp.Compare(x.Used, y.Used) })}
	}
	var l canvas.Line
	for i, w := range show {
		if i > 0 {
			l = append(l, canvas.Span{Text: " · ", Style: muted})
		}
		st := muted
		if w.Used >= 0.9 {
			st = canvas.Style{Fg: p.colors.bad, Bold: true}
		} else if w.Used >= 0.75 {
			st = canvas.Style{Fg: p.colors.warn}
		}
		l = append(l, canvas.Span{Text: fmt.Sprintf("%s %d%%", w.Name, int(w.Used*100+0.5)), Style: st})
	}
	return l
}

func (a *App) drawStrip(c *canvas.Canvas) {
	r := a.lay.strip
	if r.W == 0 {
		return
	}
	x := r.X
	for i, p := range a.panes {
		if a.lay.panes[i].W > 0 {
			continue
		}
		s, loud := p.status()
		st := canvas.Style{Fg: a.theme.Muted}
		if loud {
			st = canvas.Style{Fg: a.theme.Warn, Bold: true}
		}
		x += c.Line(x, r.Y, r.X+r.W-x, canvas.Line{
			{Text: fmt.Sprintf("%d ", i+1), Style: canvas.Style{Fg: a.theme.Muted}},
			{Text: p.look.Glyph + " " + p.Name + " ", Style: canvas.Style{Fg: p.look.Accent, Bold: true}},
			{Text: s + "    ", Style: st},
		})
	}
}

func (a *App) drawPrompt(c *canvas.Canvas) *tea.Cursor {
	r, p, t := a.lay.prompt, a.pane(), a.theme
	muted := canvas.Style{Fg: t.Muted}
	accent, label, hint := p.look.Accent, p.Name, p.look.Greeting
	inTile := p.cli && !a.all
	k := a.answerable(p)
	switch {
	case a.all:
		accent, label, hint = t.Accent, "All", "Goes to every agent"
	case inTile:
		accent, hint = t.Edge, "You are typing in the tile. "+a.leaderName()+" "+a.keyFor("all")+" writes to all."
	case p.ask() != nil && p.ask().question != nil && (k != nil):
		label, hint = "Answer", "Pick a number above, or type an answer"
	case p.ask() != nil:
		hint = "Answer above, or type a message for later"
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
		c.Text(x+n, y, w, canvas.Truncate("⤷ "+p.gift.label+"  (Backspace removes it)", w), canvas.Style{Fg: a.panes[p.gift.from].look.Accent})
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

func (a *App) drawHint(c *canvas.Canvas) {
	r, t := a.lay.hint, a.theme
	key := canvas.Style{Fg: t.Text, Bold: true}
	say := canvas.Style{Fg: t.Muted}
	if a.flashText != "" && !a.leader {
		c.Text(r.X, r.Y, r.W, canvas.Truncate(a.flashText, r.W), canvas.Style{Fg: t.Warn})
		return
	}
	var l canvas.Line
	add := func(k, what string) {
		if len(l) > 0 {
			l = append(l, canvas.Span{Text: "   "})
		}
		l = append(l, canvas.Span{Text: k, Style: key}, canvas.Span{Text: " " + what, Style: say})
	}
	fit := func(items [][2]string) {
		for _, it := range items {
			if l.Width()+3+canvas.Width(it[0]+it[1])+1 > r.W {
				break
			}
			add(it[0], it[1])
		}
	}
	if a.leader {
		p := a.pane()
		items := [][2]string{{"1-" + fmt.Sprint(len(a.panes)), "tile"}, {a.keyFor("zoom"), "zoom"}, {a.keyFor("all"), "send to all"}}
		if p.Start != nil {
			items = append(items, [2]string{a.keyFor("view"), "its own CLI"})
			if p.cli {
				items[3][1] = "built-in view"
			}
		}
		items = append(items, [][2]string{
			{a.keyFor("handoff"), "hand over"}, {a.keyFor("keep"), "keep changes"}, {a.keyFor("model"), "model"}, {a.keyFor("mode"), "ask or auto"},
			{a.keyFor("copy"), "copy reply"}, {a.keyFor("expand"), "more detail"}, {"arrows", "resize"}, {a.keyFor("quit"), "quit"},
		}...)
		l = canvas.Line{{Text: a.leaderName(), Style: canvas.Style{Fg: t.Accent, Bold: true}}}
		fit(append([][2]string{{a.keyFor("help"), "all keys"}}, items...))
		c.Line(r.X, r.Y, r.W, l)
		return
	}
	l = canvas.Line{{Text: a.leaderName(), Style: key}, {Text: " then", Style: say}}
	fit([][2]string{{"1-" + fmt.Sprint(len(a.panes)), "tile"}, {a.keyFor("zoom"), "zoom tile"}, {a.keyFor("all"), "send to all"}, {a.keyFor("help"), "all keys"}, {a.keyFor("quit"), "quit"}})
	c.Line(r.X, r.Y, r.W, l)
}
