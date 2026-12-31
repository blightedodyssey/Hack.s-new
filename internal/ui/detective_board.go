package ui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/casefile"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// The clue board: what is proven, the clues on the left, the suspects on the right,
// and a string from each clue to the suspect that it is about. Every card can be
// opened, and shows what stands behind it.

// showBoard shows it, with the card marked that was open before.
func (m *detective) showBoard(sel int) {
	a := m.a
	items := []choice{{label: "Close the board"}}
	for i, x := range []casefile.Proof{m.c.Fails, m.c.Began, m.c.Undone} {
		if len(x.Seen) > 0 {
			items = append(items, choice{label: fmt.Sprintf("Open proof %d", i+1), about: x.Says, value: "p" + strconv.Itoa(i)})
		}
	}
	for i, x := range m.c.Clues {
		items = append(items, choice{label: fmt.Sprintf("Open clue %d", i+1), about: textsafe.Line(x.Text), value: "c" + strconv.Itoa(i)})
	}
	a.open(&dialog{title: "The clue board", body: m.drawBoard, items: items, sel: min(sel, len(items)-1), pick: func(c choice) tea.Cmd {
		if c.value == "" || !m.c.On() {
			return nil
		}
		at := 0
		for i, x := range items {
			if x.value == c.value {
				at = i
			}
		}
		n, _ := strconv.Atoi(c.value[1:])
		if c.value[0] == 'p' {
			x := []casefile.Proof{m.c.Fails, m.c.Began, m.c.Undone}[n]
			m.card(fmt.Sprintf("Proof %d. %s", n+1, proofNames[n]), x.Says, "", at, x.Seen...)
		} else if n < len(m.c.Clues) {
			x := m.c.Clues[n]
			m.card(fmt.Sprintf("Clue %d", n+1), x.Text, x.Out, at, x.Seen)
		}
		return nil
	}})
}

// card shows what stands behind one.
func (m *detective) card(title, says, out string, sel int, seen ...casefile.Seen) {
	t := m.a.theme
	body := func(w int) (rows []canvas.Line) {
		add := func(s string, st canvas.Style) { rows = append(rows, hard(textsafe.Reveal(s), w, st)...) }
		add(says, canvas.Style{Fg: t.Text, Bold: true})
		if out != "" {
			add("Crossed out: "+out, canvas.Style{Fg: t.Muted})
		}
		for _, s := range seen {
			rows = append(rows, nil)
			add(s.What, canvas.Style{Fg: t.Accent})
			if s.Line != "" {
				add("  "+s.Line, canvas.Style{Fg: t.Text})
			}
			if s := strings.TrimSpace(s.Output); s != "" {
				rows = append(rows, nil)
				add("  "+strings.ReplaceAll(s, "\n", "\n  "), canvas.Style{Fg: t.Muted})
			}
		}
		return rows
	}
	back := func() tea.Cmd { m.showBoard(sel); return nil }
	m.a.open(&dialog{title: title, body: body, items: []choice{{label: "Back to the board"}}, pick: func(choice) tea.Cmd { return back() }, cancel: back})
}

const (
	cardW    = 34 // of a clue or a suspect
	gutter   = 8  // between the two, for the strings
	wideText = 2*cardW + gutter
)

func (m *detective) drawBoard(w int) (rows []canvas.Line) {
	t, c := m.a.theme, m.c
	text, bold, muted := canvas.Style{Fg: t.Text}, canvas.Style{Fg: t.Text, Bold: true}, canvas.Style{Fg: t.Muted}
	pack := modes.Find(detectiveKey)
	duck := drawn(pack, pack.Drawing("duck", "small"), t.Accent, t.BgHi)
	words := wrap(canvas.Line{{Text: textsafe.Line(c.Words), Style: text}}, w-16, 0)
	if len(words) > 3 {
		words = append(words[:2:2], canvas.Line{{Text: canvas.Truncate(textsafe.Line(c.Words), w-20) + " …", Style: text}})
	}
	head := []canvas.Line{{{Text: c.Stamp(), Style: canvas.Style{Fg: t.BgHi, Bg: t.Text, Bold: true}}, {Text: "  " + m.clues(), Style: muted}}, nil}
	head = append(head, words...)
	for i := range max(len(duck), len(head)) {
		row := canvas.Line{{Text: strings.Repeat(" ", smallW)}}
		if i < len(duck) {
			row = duck[i]
		}
		if i < len(head) {
			row = append(append(append(canvas.Line{}, row...), canvas.Span{Text: "   "}), head[i]...)
		}
		rows = append(rows, row)
	}
	rows = append(rows, nil, canvas.Line{{Text: "PROOF BEFORE FIX", Style: bold}})
	for i, x := range []casefile.Proof{c.Fails, c.Began, c.Undone} {
		st := muted
		if x.Done {
			st = bold
		}
		rows = append(rows, canvas.Line{{Text: ticked(x) + " " + proofNames[i], Style: st}})
		if x.Says != "" {
			for _, l := range wrap(canvas.Line{{Text: textsafe.Line(x.Says), Style: muted}}, w-4, 0) {
				rows = append(rows, append(canvas.Line{{Text: "    "}}, l...))
			}
		}
	}
	for i, x := range c.Tried {
		if i == 0 && c.Test == nil {
			rows = append(rows, nil, canvas.Line{{Text: "Did not show the bug:", Style: muted}})
		}
		if c.Test == nil {
			rows = append(rows, canvas.Line{{Text: canvas.Truncate("  "+textsafe.Line(x), w), Style: muted}})
		}
	}
	rows = append(rows, nil)
	switch {
	case len(c.Clues)+len(c.Suspects) == 0:
		return append(rows, canvas.Line{{Text: "No clue and no suspect yet.", Style: muted}})
	case w < wideText:
		return append(rows, m.listed(w)...)
	}
	return append(rows, m.strung()...)
}

const smallW = 12 // how wide a small drawing is

// listed is the board where there is no room for strings: the clues stand under
// their suspect.
func (m *detective) listed(w int) (rows []canvas.Line) {
	t := m.a.theme
	add := func(s, out, in string, bold bool) {
		st := canvas.Style{Fg: t.Text, Bold: bold}
		if out != "" {
			st = canvas.Style{Fg: t.Muted, Strike: true}
		}
		for _, l := range wrap(canvas.Line{{Text: textsafe.Line(s), Style: st}}, w-len(in), 0) {
			rows = append(rows, append(canvas.Line{{Text: in}}, l...))
		}
		if out != "" {
			for _, l := range wrap(canvas.Line{{Text: textsafe.Line(out), Style: canvas.Style{Fg: t.Muted}}}, w-len(in)-2, 0) {
				rows = append(rows, append(canvas.Line{{Text: in + "  "}}, l...))
			}
		}
	}
	for i := 0; i <= len(m.c.Suspects); i++ {
		if i < len(m.c.Suspects) {
			add(m.c.Suspects[i].Title, m.c.Suspects[i].Out, "", true)
		}
		for j, x := range m.c.Clues {
			if x.Suspect == (i+1)%(len(m.c.Suspects)+1) {
				add(clueHead(j, x)+": "+x.Text, x.Out, "  ", false)
			}
		}
	}
	return rows
}

func clueHead(i int, x casefile.Clue) string {
	s := "Clue " + strconv.Itoa(i+1)
	switch {
	case x.Suspect == 0:
	case x.Against:
		s += ", against"
	default:
		s += ", points to"
	}
	return s
}

// The four ways that a string can go on from a cell.
const (
	goUp = 1 << iota
	goDown
	goLeft
	goRight
)

var strokes = map[int]string{
	goUp | goDown: "│", goLeft | goRight: "─", goDown | goRight: "┌", goDown | goLeft: "┐", goUp | goRight: "└", goUp | goLeft: "┘",
	goUp | goDown | goRight: "├", goUp | goDown | goLeft: "┤", goDown | goLeft | goRight: "┬", goUp | goLeft | goRight: "┴", goUp | goDown | goLeft | goRight: "┼",
	goLeft: "─", goRight: "─", goUp: "│", goDown: "│",
}

// strung draws the cards with their strings.
func (m *detective) strung() []canvas.Line {
	t := m.a.theme
	type card struct {
		title string
		lines []canvas.Line
		out   bool
		y     int
	}
	cardOf := func(title, says, out string, foot string) card {
		x := card{title: title, out: out != ""}
		st := canvas.Style{Fg: t.Text, Bold: true}
		if x.out {
			st = canvas.Style{Fg: t.Muted, Strike: true}
		}
		x.lines = wrap(canvas.Line{{Text: textsafe.Line(says), Style: st}}, cardW-4, 0)
		for _, s := range []string{out, foot} {
			if s != "" {
				x.lines = append(x.lines, wrap(canvas.Line{{Text: textsafe.Line(s), Style: canvas.Style{Fg: t.Muted}}}, cardW-4, 0)...)
			}
		}
		return x
	}
	var clues, suspects []card
	for i, x := range m.c.Clues {
		clues = append(clues, cardOf(clueHead(i, x), x.Text, x.Out, x.Seen.What))
	}
	for i, x := range m.c.Suspects {
		title := "Suspect " + strconv.Itoa(i+1)
		if x.Out != "" {
			title = "Ruled out"
		}
		suspects = append(suspects, cardOf(title, x.Title, x.Out, ""))
	}
	place := func(list []card) (h int) {
		for i := range list {
			list[i].y = h
			h += len(list[i].lines) + 3
		}
		return h
	}
	h := max(place(clues), place(suspects))
	c := canvas.New(wideText, h, t.Text, t.BgHi)
	draw := func(x int, k card) {
		r := canvas.Rect{X: x, Y: k.y, W: cardW, H: len(k.lines) + 2}
		st := canvas.Style{Fg: t.Text, Bg: t.BgHi}
		if k.out {
			st.Fg = t.Muted
		}
		c.Border(r, st)
		c.Text(x+2, k.y, cardW-4, " "+k.title+" ", st)
		for i, l := range k.lines {
			c.Line(x+2, k.y+1+i, cardW-4, withBase(l, st))
		}
	}
	for _, k := range clues {
		draw(0, k)
	}
	for _, k := range suspects {
		draw(cardW+gutter, k)
	}
	// Each suspect has a lane of its own for its strings, as far as there is room.
	cells := map[[2]int]int{}
	for i, x := range m.c.Clues {
		if x.Suspect == 0 {
			continue
		}
		lane := cardW + 1 + (x.Suspect-1)%(gutter-2)
		from, to := clues[i].y+1, suspects[x.Suspect-1].y+1
		for at := cardW; at < lane; at++ {
			cells[[2]int{at, from}] |= goLeft | goRight
		}
		for at := lane + 1; at < cardW+gutter; at++ {
			cells[[2]int{at, to}] |= goLeft | goRight
		}
		cells[[2]int{lane, from}] |= goLeft
		cells[[2]int{lane, to}] |= goRight
		for y := min(from, to); y < max(from, to); y++ {
			cells[[2]int{lane, y}] |= goDown
			cells[[2]int{lane, y + 1}] |= goUp
		}
	}
	for at, ways := range cells {
		c.Text(at[0], at[1], 1, strokes[ways], canvas.Style{Fg: t.Muted, Bg: t.BgHi})
	}
	rows := []canvas.Line{}
	for y := range h {
		var row canvas.Line
		for x := range wideText {
			if cell := c.At(x, y); cell != nil && cell.Content != "" {
				s := cell.Style
				row = append(row, canvas.Span{Text: cell.Content, Style: canvas.Style{Fg: s.Fg, Bg: s.Bg, Bold: s.Attrs&uv.AttrBold != 0, Strike: s.Attrs&uv.AttrStrikethrough != 0}})
			}
		}
		rows = append(rows, row)
	}
	return rows
}
