package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/blightedodyssey/hack.s/internal/bottleneck"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// The pipe: work goes through it from left to right, and one spot is narrow. All
// piles up in front of it, and a creature with an empty bucket waits behind it. It is
// still. Only when the goal has moved, it opens once.

// pipe shows it, with the list of what is not now below.
func (m *narrow) pipe() {
	m.a.open(&dialog{title: "The pipe", body: func(w int) []canvas.Line { return m.drawPipe(w, m.wide()) }, items: []choice{{label: "Close"}}})
}

// wide is how far the narrow spot is open, 0 to pipeOpen.
func (m *narrow) wide() int {
	if s := m.f.Stage; s == bottleneck.Reached || s == bottleneck.Next && m.f.Moved() {
		return pipeOpen
	}
	return 0
}

// opens shows once how it opens, when the goal has moved.
func (m *narrow) opens() {
	if m.a.dialog != nil {
		return // what the person has open comes first
	}
	at := 0
	d := &dialog{title: "It moved", items: []choice{{label: "Go on"}}}
	d.body = func(w int) []canvas.Line { return m.drawPipe(w, at) }
	m.a.open(d)
	var next func() tea.Cmd
	next = func() tea.Cmd {
		return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg {
			return ranMsg(func() tea.Cmd {
				if m.a.dialog != d || at == pipeOpen {
					return nil
				}
				at, d.laid, d.laidW = at+1, nil, 0
				return next()
			})
		})
	}
	m.later = append(m.later, next())
}

const (
	pipeH    = 13 // rows, with its walls
	pipeOpen = 4  // how many rows each wall of the narrow spot can go back
	pipeMin  = 60 // columns: with less there are only words
)

// drawPipe draws it, and says below in words what it shows.
func (m *narrow) drawPipe(w, open int) (rows []canvas.Line) {
	t, f := m.a.theme, m.f
	add := func(s string, st canvas.Style) {
		rows = append(rows, wrap(canvas.Line{{Text: textsafe.Line(s), Style: st}}, w, 0)...)
	}
	bold, muted := canvas.Style{Fg: t.Text, Bold: true}, canvas.Style{Fg: t.Muted}
	add(f.Goal, bold)
	if f.Gauge != nil {
		add("Now "+f.Gauge.Says(f.Now())+". The goal is "+f.Gauge.Aim()+".", muted)
	}
	rows = append(rows, nil)
	if w >= pipeMin {
		rows = append(append(rows, m.picture(min(w, 96), open)...), nil)
	}
	x := f.The()
	switch {
	case x != nil && open > 0:
		add("It was held up by: "+x.Title, bold)
	case x != nil && x.You != "":
		add("It's you: "+x.Title, canvas.Style{Fg: t.Warn, Bold: true})
		add(x.You, canvas.Style{Fg: t.Text})
	case x != nil:
		add("Only this now: "+x.Title, canvas.Style{Fg: t.Accent, Bold: true})
		add(x.Why, muted)
	default:
		add("Nobody knows yet what holds it up.", muted)
	}
	for _, y := range f.Done {
		add("Gone: "+y.Title+", from "+y.From+" to "+y.To, muted)
	}
	rows = append(rows, nil, canvas.Line{{Text: "NOT NOW", Style: bold}})
	if len(f.NotNow) == 0 {
		add("Nothing is on the list.", muted)
	}
	for _, s := range f.NotNow {
		add("▪ "+s, muted)
	}
	return append(rows, canvas.Line{{Text: strings.Repeat("▀", min(w, 96)), Style: canvas.Style{Fg: t.Edge}}})
}

// picture is the pipe alone.
func (m *narrow) picture(w, open int) []canvas.Line {
	t, pack := m.a.theme, modes.Find(bottleneckKey)
	inside, metal := t.Bg, t.Edge
	c := canvas.New(w, pipeH, t.Text, t.BgHi)
	c.Fill(canvas.Rect{W: w, H: pipeH}, t.Text, metal)
	c.Fill(canvas.Rect{Y: 1, W: w, H: pipeH - 2}, t.Text, inside)
	from, to := w*46/100, w*46/100+18
	small := func(x, y int, name string, bg canvas.Style) {
		for i, l := range drawn(pack, pack.Drawing(name, "small"), t.Accent, bg.Bg) {
			c.Line(x, y+i, smallW, l)
		}
	}
	crate := func(x, y int, st canvas.Style) {
		c.Text(x, y, 6, "┏━━━━┓", st)
		c.Text(x, y+1, 6, "┃ ╳╳ ┃", st)
		c.Text(x, y+2, 6, "┗━━━━┛", st)
	}
	// The walls of the narrow spot go back when it opens.
	wall := pipeOpen + 1 - open
	c.Fill(canvas.Rect{X: from, W: to - from, H: wall}, t.Text, metal)
	c.Fill(canvas.Rect{X: from, Y: pipeH - wall, W: to - from, H: wall}, t.Text, metal)
	in, on := canvas.Style{Bg: inside}, canvas.Style{Bg: metal}
	grey := canvas.Style{Fg: t.Muted, Bg: inside}
	one := canvas.Style{Fg: t.Accent, Bg: inside, Bold: true}
	if open == pipeOpen {
		// It flows: the crates are through, and somebody has something to do again.
		crate(from-10, pipeH-4, grey)
		crate(from+5, pipeH-4, one)
		crate(w-28, pipeH-4, grey)
		small(3, pipeH-6, "sleeper", in)
		small(w-14, pipeH-6, "plumber", in)
	} else {
		for i, n := 0, min(3, 1+len(m.f.NotNow)); i <= n; i++ {
			crate(from-7-7*(i%2), pipeH-4-3*(i/2), grey)
		}
		if from >= 28 {
			small(1, pipeH-6, "sleeper", in)
		}
		crate(from+6, 5, one)
		small(w-14, pipeH-6, "bucket", in)
		who := "plumber"
		if x := m.f.The(); x != nil && x.You != "" {
			who = "sign"
		}
		if open == 0 {
			small(from+3, 0, who, on)
		}
	}
	rows := make([]canvas.Line, 0, pipeH)
	for y := range pipeH {
		rows = append(rows, rowOf(c, w, y))
	}
	return rows
}

// rowOf is one row of a canvas as a line of a box.
func rowOf(c *canvas.Canvas, w, y int) (row canvas.Line) {
	for x := range w {
		if cell := c.At(x, y); cell != nil && cell.Content != "" {
			s := cell.Style
			row = append(row, canvas.Span{Text: cell.Content, Style: canvas.Style{Fg: s.Fg, Bg: s.Bg, Bold: s.Attrs&uv.AttrBold != 0, Strike: s.Attrs&uv.AttrStrikethrough != 0}})
		}
	}
	return row
}
