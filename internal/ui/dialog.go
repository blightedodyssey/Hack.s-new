package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// dialog is a box over the tiles with something to choose. Like an approval it
// is answered with Enter only, because it can open while the person is typing.
// So the first choice is always one that does no harm.
type dialog struct {
	title string
	body  func(w int) []canvas.Line // laid out once for each width: a change can be long
	laid  []canvas.Line
	laidW int
	items []choice
	sel   int // the marked one, which Enter chooses
	was   int // the one before a number marked another
	// typed counts what was typed into a dialog without find. Only a single
	// number marks a choice. Everything else is a sentence, and then Enter was
	// meant for the prompt. It stays one until all of it is deleted.
	typed    int
	sentence bool
	// late is for a dialog about something git has to look at first. It opens
	// without choices, so that what is typed meanwhile clearly belongs to it.
	// They count from a moment after they came.
	late bool
	from time.Time // zero until then
	// ready, if set, says whether a choice can be made now. Until then the dialog
	// stays open.
	ready func() bool
	// pick runs after the dialog has closed, with the chosen item.
	pick func(c choice) tea.Cmd
	// cancel runs instead when it is closed with Esc. A dialog without one
	// just closes.
	cancel func() tea.Cmd
	// find, if set, makes the list narrow down to what is typed.
	find  func(text string) []choice
	known []choice // what find looks through
	text  editor
	hint  string // instead of the text
	// actions is set for the list of all actions, which also shows their keys.
	actions bool

	gate        answer.Gate // for choices that have to be read first
	scroll, top int
	bodyH       int
	rows        []itemRow
}

type choice struct {
	label, about, value string
	key                 string // that does the same without the dialog
	words               string // to find it by, besides the ones on the screen
	read                bool   // it only counts when all of the body was on the screen
}

// matching are the choices that have all words of a text in them. Those with the
// text as it is in their label come first.
func matching(all []choice, text string) []choice {
	var first, more []choice
	words := strings.Fields(strings.ToLower(text))
	for _, c := range all {
		in := strings.ToLower(strings.Join([]string{c.label, c.about, c.value, c.key, c.words}, " "))
		switch {
		case strings.Contains(strings.ToLower(c.label), strings.Join(words, " ")):
			first = append(first, c)
		case !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(in, w) }):
			more = append(more, c)
		}
	}
	return append(first, more...)
}

type itemRow struct {
	r canvas.Rect
	i int
}

func (a *App) open(d *dialog) {
	if d.find != nil {
		d.items = d.find("")
	}
	a.dialog, a.leader, a.flashText = d, false, ""
}

// look opens a dialog about an agent's copy, while git looks at it.
func (a *App) look(p *pane, title string) *dialog {
	d := &dialog{title: title, body: a.para("Looking at " + p.Name + "'s copy…"), late: true}
	a.open(d)
	return d
}

// found shows in such a dialog what git said, with something to choose or
// without. When the person has closed it meanwhile, nothing happens.
func (a *App) found(d *dialog, say dialog) {
	d.laidW, d.gate = 0, answer.Gate{}
	d.body, d.items, d.pick, d.from = say.body, say.items, say.pick, a.clock().Add(answer.Pause)
}

// renew looks again at what an open dialog lists, because an agent may have
// said just now what it has. The mark stays where it is, or at least with the
// same agent. After typing it is on what fits best, until the person moves it.
func (a *App) renew() {
	d := a.dialog
	if d == nil || d.find == nil {
		return
	}
	marked := ""
	if d.sel < len(d.items) {
		marked = d.items[d.sel].value
	}
	d.items = d.find(d.text.String())
	if d.sel == 0 && !d.text.Empty() {
		if len(d.items) > 0 && d.items[0].value != marked {
			d.from = a.clock().Add(answer.Pause) // Enter may have been meant for what was there
		}
		return
	}
	d.sel = slices.IndexFunc(d.items, func(c choice) bool { return c.value == marked })
	if d.sel < 0 {
		who, _, _ := strings.Cut(marked, " ")
		d.sel = max(0, slices.IndexFunc(d.items, func(c choice) bool { return strings.HasPrefix(c.value, who+" ") }))
		d.from = a.clock().Add(answer.Pause) // Enter may have been meant for what was there
	}
}

// write takes what is typed or pasted into a dialog without find. A number that
// comes too early for a choice belongs to a sentence the person was typing.
func (d *dialog) write(s string, now time.Time) {
	n := len(chars(s))
	if i := answer.Pick(s, len(d.items), false); i != nil && d.typed == 0 && !now.Before(d.from) {
		d.typed, d.was, d.sel = n, d.sel, i[0]
		return
	}
	d.unmark()
	d.typed, d.sentence = d.typed+n, true
}

// erase takes back one character.
func (d *dialog) erase() {
	d.unmark()
	if d.typed = max(0, d.typed-1); d.typed == 0 {
		d.sentence = false
	}
}

// unmark takes back what a number marked.
func (d *dialog) unmark() {
	if d.typed > 0 && !d.sentence {
		d.sel = d.was
	}
}

// move marks another choice, or scrolls when there is none.
func (d *dialog) move(by int) {
	d.typed, d.sentence = 0, false
	if n := len(d.items); n > 0 {
		d.sel = (d.sel + n + by) % n
	} else {
		d.scroll += by
	}
}

// keys are what the line at the bottom of the window says about the dialog.
func (d *dialog) keys() (keys [][2]string) {
	if len(d.items) > 0 {
		keys = append(keys, [2]string{"Enter", "chooses"})
	}
	keys = append(keys, [2]string{"Esc", "closes"})
	switch {
	case len(d.items) < 2:
	case d.find != nil:
		keys = append(keys, [2]string{"Up, Down", "mark another"})
	default:
		keys = append(keys, [2]string{"Up, Down", "or a number mark another"})
	}
	return keys
}

func (a *App) choose(i int) tea.Cmd {
	d := a.dialog
	if i < 0 || i >= len(d.items) {
		return nil
	}
	if a.clock().Before(d.from) {
		a.flash(tooEarly)
		d.typed, d.sentence, d.sel = 0, false, 0 // the first one does no harm, should Enter be held down
		return nil
	}
	if now := a.clock(); d.items[i].read {
		switch d.gate.Enter(now, now, answer.Yes) {
		case answer.Early:
			a.flash(tooEarly)
			return nil
		case answer.Unread:
			a.flash(unread)
			return nil
		}
	}
	if d.ready != nil && !d.ready() {
		return nil
	}
	a.dialog = nil
	if d.pick == nil {
		return nil
	}
	return d.pick(d.items[i])
}

func (a *App) dialogKey(k tea.KeyPressMsg) tea.Cmd {
	d := a.dialog
	page := max(1, d.bodyH-1)
	if k.Text == "" {
		a.flashText = "" // the keys are shown again, but not while the person types on
	}
	key := keyName(k)
	if len(d.items) > 0 && a.clock().Before(d.from) && slices.Contains([]string{"up", "shift+tab", "ctrl+p", "down", "tab", "ctrl+n"}, key) {
		a.flash(tooSoon)
		return nil
	}
	switch key {
	case "esc", "ctrl+c":
		a.dialog = nil
		if d.cancel != nil {
			return d.cancel()
		}
	case "up", "shift+tab", "ctrl+p":
		d.move(-1)
	case "down", "tab", "ctrl+n":
		d.move(1)
	case "pgdown":
		d.scroll += page
	case "pgup":
		d.scroll -= page
	case "enter":
		switch {
		case d.sentence:
			back := ", or Esc to go back to your text."
			if d.cancel != nil {
				back = "."
			}
			a.flash("A question is open. Press an arrow to choose" + back)
		case len(d.items) == 0 && d.find == nil:
			if !d.late || !d.from.IsZero() {
				a.dialog = nil
			}
		default:
			return a.choose(d.sel)
		}
	default:
		switch {
		case d.find != nil:
			before := d.text.String()
			if d.text.Key(k) && d.text.String() != before {
				d.items, d.sel, d.top = d.find(d.text.String()), 0, 0
			}
		case key == "backspace":
			d.erase()
		case len(d.items) == 0 && !d.late:
			if key == "q" || key == "?" {
				a.dialog = nil
			}
		case k.Text != "":
			d.write(k.Text, a.clock())
		}
	}
	return nil
}

func (a *App) drawDialog(c *canvas.Canvas) *tea.Cursor {
	d, t := a.dialog, a.theme
	w := min(c.W-4, 92)
	inner := w - 6
	base := canvas.Style{Fg: t.Text, Bg: t.BgHi}
	muted := canvas.Style{Fg: t.Muted, Bg: t.BgHi}
	if d.body != nil && d.laidW != inner {
		d.laid, d.laidW = d.body(inner), inner
	}
	body := d.laid
	if d.find != nil && len(d.items) == 0 && d.text.String() != "" {
		body = append([]canvas.Line{{{Text: "Nothing here fits that.", Style: canvas.Style{Fg: t.Warn, Bg: t.BgHi}}}, {}}, body...)
	}
	fixed := 4 // borders, title, empty row
	if d.find != nil {
		fixed += 2
	}
	number := func(i int) string {
		if d.find == nil && i < 9 && len(d.items) > 1 {
			return fmt.Sprintf("%d ", i+1)
		}
		return ""
	}
	// What is said about an item is never cut off, except in a list to search
	// through, where it is a path.
	about := func(i int) []canvas.Line {
		w, line := inner-2-len(number(i)), canvas.Line{{Text: d.items[i].about, Style: muted}}
		switch {
		case line[0].Text == "":
			return nil
		case d.find != nil:
			line[0].Text = canvas.Truncate(line[0].Text, w)
			return []canvas.Line{line}
		}
		return wrap(line, w, 0)
	}
	itemH := func(i int) int { return 1 + len(about(i)) }
	all := 0
	for i := range d.items {
		all += itemH(i)
	}
	room := c.H - 2 - fixed
	listH := min(all, max(room/2, room-len(body)-1))
	d.bodyH = min(len(body), max(0, room-listH-1))
	h := fixed + d.bodyH + listH
	if d.bodyH > 0 && listH > 0 {
		h++
	}
	d.scroll = max(0, min(d.scroll, len(body)-d.bodyH))
	r := canvas.Rect{X: (c.W - w) / 2, Y: max(0, (c.H-h)/2), W: w, H: min(h, c.H)}
	c.Fill(r, t.Text, t.BgHi)
	c.Border(r, canvas.Style{Fg: t.Accent, Bg: t.BgHi})
	x, y := r.X+3, r.Y+1
	c.Text(x, y, inner, canvas.Truncate(d.title, inner), canvas.Style{Fg: t.Accent, Bg: t.BgHi, Bold: true})
	if len(body) > d.bodyH && d.bodyH > 0 {
		s := fmt.Sprintf("PgUp PgDn  %d of %d", min(d.scroll+d.bodyH, len(body)), len(body))
		row := y
		if canvas.Width(d.title)+canvas.Width(s)+2 >= inner {
			row++ // the empty one below a long title
		}
		c.Text(x+inner-canvas.Width(s), row, inner, s, muted)
	}
	y += 2
	var cur *tea.Cursor
	if d.find != nil {
		c.Text(x, y, 2, "› ", canvas.Style{Fg: t.Accent, Bg: t.BgHi, Bold: true})
		txt := textsafe.Typed(d.text.String())
		if txt == "" {
			c.Text(x+2, y, inner-2, canvas.Truncate(d.hint, inner-2), muted)
		} else {
			c.Text(x+2, y, inner-2, txt, base)
		}
		cur = tea.NewCursor(min(x+2+canvas.Width(txt), x+inner-1), y)
		cur.Color = t.Accent
		y += 2
	}
	for i := 0; i < d.bodyH; i++ {
		l := body[d.scroll+i]
		c.Line(x, y, inner, withBase(l, base))
		y++
	}
	d.gate.Shown(a.clock(), inner, len(body), d.scroll, d.scroll+d.bodyH)
	if d.bodyH > 0 && listH > 0 {
		if !d.gate.Seen() && slices.ContainsFunc(d.items, func(c choice) bool { return c.read }) {
			say := "PgDn " + plural(d.gate.Unseen(), "row") + " more, then choose"
			c.Text(x, y, inner, canvas.Truncate(say, inner), canvas.Style{Fg: t.Warn, Bg: t.BgHi})
		}
		y++
	}
	// Keep the selected item in view.
	d.sel = max(0, min(d.sel, len(d.items)-1))
	d.top = min(d.top, d.sel)
	for d.top < d.sel {
		used := 0
		for i := d.top; i <= d.sel; i++ {
			used += itemH(i)
		}
		if used <= listH {
			break
		}
		d.top++
	}
	d.rows = d.rows[:0]
	end := y + listH
	for i := d.top; i < len(d.items) && y < end; i++ {
		it := d.items[i]
		mark, st := "  ", base
		if i == d.sel {
			mark, st = "› ", canvas.Style{Fg: t.Accent, Bg: t.BgHi, Bold: true}
		}
		n, top := number(i), y
		c.Text(x, y, inner, canvas.Truncate(mark+n+it.label, inner-canvas.Width(it.key)-1), st)
		c.Text(x+inner-canvas.Width(it.key), y, inner, it.key, muted)
		y++
		for _, l := range about(i) {
			if y < end {
				c.Line(x+2+len(n), y, inner-2-len(n), l)
				y++
			}
		}
		d.rows = append(d.rows, itemRow{canvas.Rect{X: r.X, Y: top, W: r.W, H: y - top}, i})
	}
	return cur
}

func withBase(l canvas.Line, base canvas.Style) canvas.Line {
	out := make(canvas.Line, len(l))
	for i, s := range l {
		out[i] = canvas.Span{Text: s.Text, Style: s.Style.With(base)}
	}
	return out
}

// para is plain text for a dialog, wrapped, with empty lines kept.
func (a *App) para(text ...string) func(w int) []canvas.Line {
	return func(w int) []canvas.Line {
		st := canvas.Style{Fg: a.theme.Muted} // as it is when it is drawn
		var out []canvas.Line
		for _, t := range text {
			for _, l := range strings.Split(textsafe.Clean(t), "\n") {
				out = append(out, wrap(canvas.Line{{Text: l, Style: st}}, w, 0)...)
			}
		}
		return out
	}
}
