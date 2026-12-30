// Package canvas is the drawing surface for the whole window: a grid of cells
// with a few helpers. Everything on screen goes through it, so text from an
// agent can never reach the terminal as an escape sequence.
package canvas

import (
	"image/color"
	"slices"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

// Rect is a position and size in cells.
type Rect struct{ X, Y, W, H int }

// Contains reports whether a cell is inside r.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Inset shrinks r by dx on the left and right and dy on the top and bottom.
func (r Rect) Inset(dx, dy int) Rect {
	r.X += dx
	r.Y += dy
	r.W = max(0, r.W-2*dx)
	r.H = max(0, r.H-2*dy)
	return r
}

// Style is how a piece of text looks. A nil color means "leave what is there".
type Style struct {
	Fg, Bg                                     color.Color
	Bold, Faint, Italic, Under, Strike, Invert bool
}

// With returns s with its missing colors filled in from base.
func (s Style) With(base Style) Style {
	if s.Fg == nil {
		s.Fg = base.Fg
	}
	if s.Bg == nil {
		s.Bg = base.Bg
	}
	return s
}

func (s Style) uv() uv.Style {
	st := uv.Style{Fg: s.Fg, Bg: s.Bg}
	if s.Bold {
		st.Attrs |= uv.AttrBold
	}
	if s.Faint {
		st.Attrs |= uv.AttrFaint
	}
	if s.Italic {
		st.Attrs |= uv.AttrItalic
	}
	if s.Strike {
		st.Attrs |= uv.AttrStrikethrough
	}
	if s.Invert {
		st.Attrs |= uv.AttrReverse
	}
	if s.Under {
		st.Underline = uv.UnderlineSingle
	}
	return st
}

// Span is text in one style.
type Span struct {
	Text  string
	Style Style
}

// Line is one row of spans.
type Line []Span

// Width is the number of cells the line takes.
func (l Line) Width() int {
	w := 0
	for _, s := range l {
		w += Width(s.Text)
	}
	return w
}

// Canvas is a grid of cells.
type Canvas struct {
	W, H int
	buf  uv.Buffer
	all  uv.Line  // the cells of all rows, one after the other
	rows []string // each row as the last Render gave it, or nil
}

// New makes a canvas filled with bg.
func New(w, h int, fg, bg color.Color) *Canvas { return (*Canvas)(nil).Again(w, h, fg, bg) }

// Again makes one like New, out of this one when it has the same size. A window
// has more than a megabyte of cells, too much to throw away for every key. This
// one can be nil, and nobody may need what is on it any more.
func (c *Canvas) Again(w, h int, fg, bg color.Color) *Canvas {
	w, h = max(1, w), max(1, h)
	if c == nil || c.W != w || c.H != h {
		c = &Canvas{W: w, H: h, all: make(uv.Line, w*h)}
		for y := range h {
			c.buf.Lines = append(c.buf.Lines, c.all[y*w:(y+1)*w:(y+1)*w])
		}
	}
	c.rows = nil // what is drawn next is something else
	cell := space(fg, bg)
	for i := range c.all {
		c.all[i] = cell
	}
	return c
}

func space(fg, bg color.Color) uv.Cell {
	return uv.Cell{Content: " ", Width: 1, Style: uv.Style{Fg: fg, Bg: bg}}
}

// Fill paints an area with spaces.
func (c *Canvas) Fill(r Rect, fg, bg color.Color) {
	cell := space(fg, bg)
	from, to := max(0, r.X), min(c.W, r.X+r.W)
	if from >= to {
		return
	}
	for y := max(0, r.Y); y < min(c.H, r.Y+r.H); y++ {
		row := c.buf.Lines[y]
		// These two also look for a wide character that only half lies in the area.
		row.Set(from, &cell)
		row.Set(to-1, &cell)
		for x := from + 1; x < to-1; x++ {
			row[x] = cell
		}
	}
}

// Set puts one cell on the canvas. Cells outside it are ignored.
func (c *Canvas) Set(x, y int, cell *uv.Cell) {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return
	}
	c.buf.SetCell(x, y, cell)
}

// At returns the cell at a position, or nil.
func (c *Canvas) At(x, y int) *uv.Cell {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return nil
	}
	return c.buf.CellAt(x, y)
}

// Text writes s at x, y in at most w cells and returns the cells used. The
// background already on the canvas is kept when the style has none.
func (c *Canvas) Text(x, y, w int, s string, st Style) int {
	if y < 0 || y >= c.H || w <= 0 {
		return 0
	}
	used := 0
	style := st.uv()
	state := -1
	for len(s) > 0 {
		var g string
		g, s, _, state = uniseg.FirstGraphemeClusterInString(s, state)
		gw := Width(g)
		if gw == 0 || g == "\n" {
			continue
		}
		if used+gw > w {
			break
		}
		if x+used >= 0 && x+used+gw <= c.W {
			cs := style
			if under := c.buf.CellAt(x+used, y); under != nil {
				if cs.Bg == nil {
					cs.Bg = under.Style.Bg
				}
				if cs.Fg == nil {
					cs.Fg = under.Style.Fg
				}
			}
			cell := uv.Cell{Content: g, Width: gw, Style: cs}
			c.buf.SetCell(x+used, y, &cell)
		}
		used += gw
	}
	return used
}

// Line writes spans at x, y in at most w cells.
func (c *Canvas) Line(x, y, w int, l Line) int {
	used := 0
	for _, s := range l {
		if used >= w {
			break
		}
		used += c.Text(x+used, y, w-used, s.Text, s.Style)
	}
	return used
}

// Border draws a rounded frame just inside r.
func (c *Canvas) Border(r Rect, st Style) {
	if r.W < 2 || r.H < 2 {
		return
	}
	h := strings.Repeat("─", r.W-2)
	c.Text(r.X, r.Y, r.W, "╭"+h+"╮", st)
	c.Text(r.X, r.Y+r.H-1, r.W, "╰"+h+"╯", st)
	for y := r.Y + 1; y < r.Y+r.H-1; y++ {
		c.Text(r.X, y, 1, "│", st)
		c.Text(r.X+r.W-1, y, 1, "│", st)
	}
}

// Render returns the canvas as styled text for the terminal.
func (c *Canvas) Render() string { return c.RenderAfter(nil) }

// RenderAfter is Render, for a canvas that comes after before on the screen.
// before has to be one that was rendered and not changed since, or nil. Its rows
// that are the same here are not rendered again. A key or a turn of the spinner
// changes few rows, and rendering all of them took most of the time of a picture.
func (c *Canvas) RenderAfter(before *Canvas) string {
	if before == c || before != nil && (before.W != c.W || before.H != c.H || before.rows == nil) {
		before = nil
	}
	c.rows = slices.Grow(c.rows[:0], c.H)[:c.H]
	size := c.H - 1 // the line breaks
	for y, l := range c.buf.Lines {
		if before != nil && same(l, before.buf.Lines[y]) {
			c.rows[y] = before.rows[y]
		} else {
			c.rows[y] = l.Render() // each row on its own, as the Buffer does it
		}
		size += len(c.rows[y])
	}
	var b strings.Builder
	b.Grow(size)
	for y, r := range c.rows {
		if y > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(r)
	}
	return b.String()
}

// same reports whether two rows have just the same cells. Colors of a kind that
// can't be compared make it false, so that the row is rendered again.
func same(a, b uv.Line) (yes bool) {
	defer func() {
		if recover() != nil {
			yes = false
		}
	}()
	return slices.Equal(a, b)
}

// Plain returns the characters in an area, row by row, with trailing spaces
// removed.
func (c *Canvas) Plain(r Rect) string {
	var rows []string
	for y := r.Y; y < r.Y+r.H; y++ {
		rows = append(rows, strings.TrimRight(c.rowText(r.X, r.X+r.W, y), " "))
	}
	return strings.Join(rows, "\n")
}

func (c *Canvas) rowText(x0, x1, y int) string {
	var b strings.Builder
	for x := x0; x < x1; {
		cell := c.At(x, y)
		if cell == nil || cell.Width == 0 {
			x++
			continue
		}
		b.WriteString(cell.Content)
		x += max(1, cell.Width)
	}
	return b.String()
}

// Width is the number of cells s takes in a terminal. It counts the way
// Alacritty and the renderer do: per character, not per emoji cluster.
func Width(s string) int { return ansi.StringWidthWc(s) }

// Truncate cuts s to w cells and ends it with an ellipsis if it was longer.
func Truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if Width(s) <= w {
		return s
	}
	room := w - Width("…")
	end := strings.IndexFunc(s, func(r rune) bool {
		room -= Width(string(r))
		return room < 0
	})
	return s[:end] + "…"
}
