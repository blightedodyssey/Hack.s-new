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
	width int // that it was last drawn in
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
	// first, if set, is what has to be decided before the tiles that wait can go on.
	first string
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
	// hint, if set, stands where nothing is typed yet, and the text is one to write
	// and not one to search with: it may be long, and has as many rows as it needs.
	hint string

	// inBody is how many of the items, from the first on, are drawn in the body and
	// not in the list, as the boxes of a map. step moves between items by a key, and
	// reports whether it did. seen are the rows of the body with the marked one. wide
	// takes all the width there is, and moves says whether the body looks different
	// each time now.
	inBody int
	step   func(key string) bool
	seen   [2]int
	wide   bool
	moves  func() bool

	gate        answer.Gate // for choices that have to be read first
	scroll, top int
	bodyH       int
	rows        []itemRow
}

type choice struct {
	label, about, value string
	read                bool // it only counts when all of the body was on the screen
	warn                bool // about is something to be careful with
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

// write takes what is typed or pasted into a dialog without find. A number that
// comes too early for a choice belongs to a sentence the person was typing.
func (d *dialog) write(s string, now time.Time) {
	n := len(chars(s))
	if i := answer.Pick(s, len(d.items), false); i != nil && d.inBody == 0 && d.typed == 0 && !now.Before(d.from) {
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
	case d.inBody > 0:
		keys = append(keys, [2]string{"Arrows", "mark another"})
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
	if d.step != nil && d.step(key) {
		d.typed, d.sentence, d.laidW = 0, false, 0
		if d.sel < d.inBody && d.laid != nil { // keep it in view
			d.laid, d.laidW = d.body(d.width), d.width
			d.scroll = min(d.scroll, d.seen[0])
			d.scroll = max(d.scroll, d.seen[1]-d.bodyH)
		}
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
	if d.wide {
		w = c.W - 4
	}
	inner := w - 6
	d.width = inner
	if d.moves != nil && d.moves() {
		d.laidW = 0
	}
	base := canvas.Style{Fg: t.Text, Bg: t.BgHi}
	muted := canvas.Style{Fg: t.Muted, Bg: t.BgHi}
	if d.body != nil && d.laidW != inner {
		d.laid, d.laidW = d.body(inner), inner
	}
	body := d.laid
	fixed := 4 // borders, title, empty row
	if d.find != nil {
		fixed += 2
	}
	var typed []string
	var typedX, typedY int
	if d.hint != "" {
		typed, typedX, typedY = d.text.Rows(inner - 2)
		// The rows around the cursor, when there are too many.
		if most := max(1, min(8, c.H/3)); len(typed) > most {
			from := max(0, min(typedY-most/2, len(typed)-most))
			typed, typedY = typed[from:from+most], typedY-from
		}
		fixed += len(typed) - 1
	}
	number := func(i int) string {
		if d.find == nil && i < 9 && len(d.items) > 1 && d.inBody == 0 {
			return fmt.Sprintf("%d ", i+1)
		}
		return ""
	}
	// What is said about an item is never cut off, except in a list to search
	// through, where it is a path.
	about := func(i int) []canvas.Line {
		w, line := inner-2-len(number(i)), canvas.Line{{Text: d.items[i].about, Style: muted}}
		if d.items[i].warn {
			line[0].Style.Fg = t.Warn
		}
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
	for i := d.inBody; i < len(d.items); i++ {
		all += itemH(i)
	}
	room := c.H - 2 - fixed
	listH := min(all, max(room/2, room-len(body)-1))
	d.bodyH = min(len(body), max(0, room-listH-1))
	h := fixed + d.bodyH + listH
	// A box with nothing to choose says at its foot that it goes on.
	long := len(d.items) == 0 && d.bodyH > 0 && len(body) > d.bodyH
	if d.bodyH > 0 && listH > 0 || long {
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
		if d.hint != "" {
			for i, row := range typed {
				c.Text(x+2, y+i, inner-2, row, base)
			}
			if d.text.Empty() {
				c.Text(x+2, y, inner-2, canvas.Truncate(d.hint, inner-2), muted)
			}
		} else if txt == "" {
			c.Text(x+2, y, inner-2, "Type to search, or type a path", muted)
		} else {
			c.Text(x+2, y, inner-2, txt, base)
		}
		cur = tea.NewCursor(min(x+2+canvas.Width(txt), x+inner-1), y)
		if d.hint != "" {
			cur = tea.NewCursor(min(x+2+typedX, x+inner-1), y+typedY)
			y += len(typed) - 1
		}
		cur.Color = t.Accent
		y += 2
	}
	for i := 0; i < d.bodyH; i++ {
		l := body[d.scroll+i]
		c.Line(x, y, inner, withBase(l, base))
		y++
	}
	d.gate.Shown(a.clock(), inner, len(body), d.scroll, d.scroll+d.bodyH)
	if below := len(body) - d.scroll - d.bodyH; long && below > 0 {
		c.Text(x, y, inner, "PgDn "+plural(below, "row")+" more", canvas.Style{Fg: t.Warn, Bg: t.BgHi})
	}
	if d.bodyH > 0 && listH > 0 {
		if !d.gate.Seen() && slices.ContainsFunc(d.items, func(c choice) bool { return c.read }) {
			say := "PgDn " + plural(d.gate.Unseen(), "row") + " more, then choose"
			c.Text(x, y, inner, canvas.Truncate(say, inner), canvas.Style{Fg: t.Warn, Bg: t.BgHi})
		}
		y++
	}
	// Keep the selected item in view.
	d.sel = max(0, min(d.sel, len(d.items)-1))
	d.top = max(min(d.top, d.sel), d.inBody)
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
		c.Text(x, y, inner, canvas.Truncate(mark+n+it.label, inner), st)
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

// writing is a box to write a text in. then gets it, once it says something.
func (a *App) writing(title, say, hint, yes, text string, then func(text string) tea.Cmd) *dialog {
	d := &dialog{title: title, body: a.para(say), hint: hint}
	d.text.Set(text)
	d.find = func(string) []choice {
		if strings.TrimSpace(d.text.String()) == "" {
			return []choice{{label: "Not now"}}
		}
		return []choice{{label: yes, value: "yes"}, {label: "Not now"}}
	}
	d.pick = func(c choice) tea.Cmd {
		if c.value == "" {
			return nil
		}
		return then(strings.TrimSpace(d.text.String()))
	}
	return d
}
