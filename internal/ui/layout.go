package ui

import (
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

type arrangement int

const (
	columns arrangement = iota
	rows
	grid // two rows of columns
	single
	circle // around the orchestrator
)

const (
	minW, minH = 32, 14 // of the window
	minCol     = 38     // of a tile side by side with others
	minRow     = 9      // of a tile stacked with others
)

type layout struct {
	small  bool // the window is too small for anything
	how    arrangement
	header canvas.Rect
	big    bool
	panes  []canvas.Rect // empty for a hidden tile
	strip  canvas.Rect   // one row for the hidden tiles
	prompt canvas.Rect
	hint   canvas.Rect
}

func arrange(w, h, n, focus int, zoom bool, promptRows int, share []float64) layout {
	l := layout{small: w < minW || h < minH, panes: make([]canvas.Rect, n)}
	if l.small {
		return l
	}
	// Tiles on top of each other need the rows more than the mascot does.
	stacked := !zoom && n > 1 && w-2 < n*minCol+(n-1)
	l.big = h >= 36 && w >= 60 && !stacked
	top := 1
	if l.big {
		top = theme.MascotH + 2
	}
	l.header = canvas.Rect{X: 1, Y: 0, W: w - 2, H: top}
	l.hint = canvas.Rect{X: 2, Y: h - 1, W: w - 4, H: 1}
	ph := promptRows + 2
	l.prompt = canvas.Rect{X: 1, Y: h - 1 - ph, W: w - 2, H: ph}
	body := canvas.Rect{X: 1, Y: top, W: w - 2, H: l.prompt.Y - top}
	switch {
	case zoom || n == 1:
		l.how = single
	case body.W >= n*minCol+(n-1):
		l.how = columns
	case n > 3 && body.W >= (n+1)/2*(minCol+1)-1 && body.H >= 2*minRow:
		l.how = grid
	case body.H >= n*minRow:
		l.how = rows
	default:
		l.how = single
	}
	if l.how == single {
		if n > 1 {
			body.H--
			l.strip = canvas.Rect{X: 2, Y: body.Y + body.H, W: w - 4, H: 1}
		}
		l.panes[focus] = body
		return l
	}
	if l.how == grid {
		first := (n + 1) / 2
		top := (body.H + 1) / 2
		for at, y, size := 0, body.Y, top; at < n; at, y, size = at+first, y+top, body.H-top {
			x, share := body.X, share[at:min(n, at+first)]
			for i, w := range split(body.W-len(share)+1, minCol/2, share) {
				l.panes[at+i] = canvas.Rect{X: x, Y: y, W: w, H: size}
				x += w + 1
			}
		}
		return l
	}
	total, least := body.W-(n-1), minCol/2
	if l.how == rows {
		total, least = body.H, 5
	}
	at := 0
	for i, size := range split(total, least, share[:n]) {
		if l.how == columns {
			l.panes[i] = canvas.Rect{X: body.X + at, Y: body.Y, W: size, H: body.H}
			at += size + 1
		} else {
			l.panes[i] = canvas.Rect{X: body.X, Y: body.Y + at, W: body.W, H: size}
			at += size
		}
	}
	return l
}

// around puts the last tile in the centre and up to four others on its left
// and right. The tile with the keyboard is larger. It reports false when the
// window is too small for that.
func around(w, h, n, focus, promptRows int, share []float64) (layout, bool) {
	l := layout{how: circle, panes: make([]canvas.Rect, n)}
	l.header = canvas.Rect{X: 1, Y: 0, W: w - 2, H: 1}
	l.hint = canvas.Rect{X: 2, Y: h - 1, W: w - 4, H: 1}
	ph := promptRows + 2
	l.prompt = canvas.Rect{X: 1, Y: h - 1 - ph, W: w - 2, H: ph}
	body := canvas.Rect{X: 1, Y: 1, W: w - 2, H: l.prompt.Y - 1}
	// Which tiles are on the left, in the centre and on the right.
	cols := [][]int{nil, {n - 1}, nil}
	for i := range n - 1 {
		cols[i%2*2] = append(cols[i%2*2], i)
	}
	if n == 2 {
		cols = cols[:2]
	}
	if n < 2 || n > 5 || body.W < len(cols)*minCol+len(cols)-1 || body.H < len(cols[0])*minRow {
		return l, false
	}
	var wide []float64
	for c, in := range cols {
		s := 0.0
		for _, i := range in {
			s = max(s, share[i])
		}
		switch {
		case c == 1 && focus == n-1:
			s *= 1.35
		case focus < n-1 && focus%2*2 == c:
			s *= 1.5
		}
		wide = append(wide, s)
	}
	x := body.X
	for c, cw := range split(body.W-len(cols)+1, minCol, wide) {
		var tall []float64
		for _, i := range cols[c] {
			s := share[i]
			if i == focus {
				s *= 2.2
			}
			tall = append(tall, s)
		}
		y := body.Y
		for j, rh := range split(body.H, minRow, tall) {
			l.panes[cols[c][j]] = canvas.Rect{X: x, Y: y, W: cw, H: rh}
			y += rh
		}
		x += cw + 1
	}
	return l, true
}

// split divides total by share, with at least least for each.
func split(total, least int, share []float64) []int {
	sum := 0.0
	for _, s := range share {
		sum += s
	}
	out := make([]int, len(share))
	used := 0
	for i, s := range share {
		out[i] = max(least, int(float64(total)*s/sum+0.5))
		used += out[i]
	}
	for i := 0; used != total; i = (i + 1) % len(out) { // rounding, and minimums
		step := 1
		if used > total {
			step = -1
			if out[i] <= least && total >= least*len(out) {
				continue
			}
		}
		out[i] += step
		used += step
	}
	return out
}

// introH is the height of the mascot, greeting and divider in a tile, with a row
// between the name and the mascot.
const introH = theme.MascotH + 2

// inside returns the parts of a tile: the row for its name, the space for the
// mascot (empty when the tile is short), the content and the last row.
func inside(box canvas.Rect, cli bool) (title, intro, body, foot canvas.Rect) {
	in := box.Inset(1, 1)
	if in.W < 4 || in.H < 3 {
		return in, canvas.Rect{}, canvas.Rect{}, canvas.Rect{}
	}
	title = canvas.Rect{X: in.X + 1, Y: in.Y, W: in.W - 2, H: 1}
	foot = canvas.Rect{X: in.X + 1, Y: in.Y + in.H - 1, W: in.W - 2, H: 1}
	body = canvas.Rect{X: in.X, Y: in.Y + 1, W: in.W, H: in.H - 2}
	if in.H >= 27 && in.W >= 34 {
		intro = canvas.Rect{X: in.X + 1, Y: body.Y, W: in.W - 2, H: introH}
		body.Y += introH
		body.H -= introH
	}
	// A CLI in a narrow tile gets every column, because it needs them more
	// than it needs to line up with the rest.
	if !cli || in.W >= 60 {
		body = canvas.Rect{X: body.X + 1, Y: body.Y, W: body.W - 2, H: body.H}
	}
	return title, intro, body, foot
}
