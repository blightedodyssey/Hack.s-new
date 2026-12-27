package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
)

// dialog is a box over the tiles with something to choose.
type dialog struct {
	title string
	body  func(w int) []canvas.Line
	items []choice
	sel   int
	// pick runs after the dialog has closed, with the chosen item.
	pick func(c choice) tea.Cmd
	// cancel runs instead when it is closed with Esc. A dialog without one
	// just closes.
	cancel func() tea.Cmd
	// find, if set, makes the list narrow down to what is typed.
	find  func(text string) []choice
	known []choice // what find looks through
	text  editor

	scroll, top int
	bodyRows    int
	bodyH       int
	rows        []itemRow
}

type choice struct{ label, about, value string }

type itemRow struct {
	r canvas.Rect
	i int
}

func (a *App) open(d *dialog) {
	if d.find != nil {
		d.items = d.find("")
	}
	a.dialog, a.leader = d, false
}

func (a *App) choose(i int) tea.Cmd {
	d := a.dialog
	if i < 0 || i >= len(d.items) {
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
	switch key := keyName(k); key {
	case "esc", "ctrl+c":
		a.dialog = nil
		if d.cancel != nil {
			return d.cancel()
		}
	case "up", "shift+tab", "ctrl+p":
		if len(d.items) == 0 {
			d.scroll--
		} else {
			d.sel = (d.sel + len(d.items) - 1) % len(d.items)
		}
	case "down", "tab", "ctrl+n":
		if len(d.items) == 0 {
			d.scroll++
		} else {
			d.sel = (d.sel + 1) % len(d.items)
		}
	case "pgdown":
		d.scroll += page
	case "pgup":
		d.scroll -= page
	case "enter":
		if len(d.items) == 0 && d.find == nil {
			a.dialog = nil
			return nil
		}
		return a.choose(d.sel)
	default:
		if d.find != nil {
			before := d.text.String()
			if d.text.Key(k) && d.text.String() != before {
				d.items, d.sel, d.top = d.find(d.text.String()), 0, 0
			}
			return nil
		}
		if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
			return a.choose(int(key[0] - '1'))
		}
		if len(d.items) == 0 && (key == "q" || key == "?") {
			a.dialog = nil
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
	var body []canvas.Line
	if d.body != nil {
		body = d.body(inner)
	}
	d.bodyRows = len(body)
	fixed := 4 // borders, title, empty row
	if d.find != nil {
		fixed += 2
	}
	itemH := func(ch choice) int {
		if ch.about != "" {
			return 2
		}
		return 1
	}
	all := 0
	for _, it := range d.items {
		all += itemH(it)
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
		if canvas.Width(d.title)+canvas.Width(s)+2 < inner {
			c.Text(x+inner-canvas.Width(s), y, inner, s, muted)
		}
	}
	y += 2
	var cur *tea.Cursor
	if d.find != nil {
		c.Text(x, y, 2, "› ", canvas.Style{Fg: t.Accent, Bg: t.BgHi, Bold: true})
		txt := d.text.String()
		if txt == "" {
			c.Text(x+2, y, inner-2, "Type to search, or type a path", muted)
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
	if d.bodyH > 0 && listH > 0 {
		y++
	}
	// Keep the selected item in view.
	d.sel = max(0, min(d.sel, len(d.items)-1))
	d.top = min(d.top, d.sel)
	for d.top < d.sel {
		used := 0
		for i := d.top; i <= d.sel; i++ {
			used += itemH(d.items[i])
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
		n := ""
		if d.find == nil && i < 9 && len(d.items) > 1 {
			n = fmt.Sprintf("%d ", i+1)
		}
		top := y
		c.Text(x, y, inner, canvas.Truncate(mark+n+it.label, inner), st)
		y++
		if it.about != "" && y < end {
			c.Text(x+2+len(n), y, inner-2-len(n), canvas.Truncate(it.about, inner-2-len(n)), muted)
			y++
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
func para(st canvas.Style, text ...string) func(w int) []canvas.Line {
	return func(w int) []canvas.Line {
		var out []canvas.Line
		for _, t := range text {
			for _, l := range strings.Split(t, "\n") {
				out = append(out, wrap(canvas.Line{{Text: l, Style: st}}, w, 0)...)
			}
		}
		return out
	}
}
