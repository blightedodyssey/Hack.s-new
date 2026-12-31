package ui

import (
	"image/color"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/modes"
)

// drawn is a drawing of a pack in rows of the window. A cell holds two pixels, one
// above the other. own is the color of the creature, and bg is behind it.
func drawn(pack *modes.Pack, d modes.Drawing, own, bg color.Color) (rows []canvas.Line) {
	at := func(x, y int) (color.Color, bool) {
		if y >= len(d) {
			return nil, false
		}
		return pack.Color(rune(d[y][x]), own)
	}
	for y := 0; y < len(d); y += 2 {
		var row canvas.Line
		for x := range d[y] {
			up, top := at(x, y)
			down, low := at(x, y+1)
			s := canvas.Span{Text: " ", Style: canvas.Style{Bg: bg}}
			switch {
			case top && low:
				s = canvas.Span{Text: "▀", Style: canvas.Style{Fg: up, Bg: down}}
			case top:
				s = canvas.Span{Text: "▀", Style: canvas.Style{Fg: up, Bg: bg}}
			case low:
				s = canvas.Span{Text: "▄", Style: canvas.Style{Fg: down, Bg: bg}}
			}
			row = append(row, s)
		}
		rows = append(rows, row)
	}
	return rows
}
