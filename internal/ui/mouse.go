package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/term"
)

// selection is text being marked with the mouse, inside one tile.
type selection struct {
	in             canvas.Rect
	x0, y0, x1, y1 int
	on, moved      bool
}

// buttonDown is a mouse button that is down in a tool's own CLI.
type buttonDown struct {
	p    *pane
	tile *term.Tile
	x, y int // where it was last, inside that
}

// cameBack is how soon after the window got the focus a click counts as the one
// that gave it. The terminal reports the two right after each other.
const cameBack = 50 * time.Millisecond

func (a *App) mouse(m tea.MouseMsg) tea.Cmd {
	e := m.Mouse()
	if _, ok := m.(tea.MouseClickMsg); ok {
		a.leader = false // it was for the next key, not for one much later
		a.sel = selection{}
		delete(a.down, e.Button) // it can't have been down any more
		if a.clock().Sub(a.back) < cameBack && a.dialog != nil {
			return nil // it only brings the window back, and can't choose by accident
		}
	}
	if was, ok := a.down[e.Button]; ok {
		if _, up := m.(tea.MouseReleaseMsg); up {
			// The tool has to hear of it, wherever that is. For it, the button is down.
			delete(a.down, e.Button)
			if in := was.p.body; was.p.box.W > 0 {
				was.x, was.y = max(0, min(e.X-in.X, in.W-1)), max(0, min(e.Y-in.Y, in.H-1))
			}
			if was.p.tile == was.tile {
				was.tile.Mouse(m, was.x, was.y)
			}
			return nil
		}
	}
	if a.dialog != nil {
		return a.dialogMouse(m)
	}
	if _, ok := m.(tea.MouseReleaseMsg); ok && a.sel.on {
		return a.endSelection()
	}
	if _, ok := m.(tea.MouseMotionMsg); ok && a.sel.on {
		a.sel.x1 = max(a.sel.in.X, min(e.X, a.sel.in.X+a.sel.in.W-1))
		a.sel.y1 = max(a.sel.in.Y, min(e.Y, a.sel.in.Y+a.sel.in.H-1))
		a.sel.moved = a.sel.moved || a.sel.x1 != a.sel.x0 || a.sel.y1 != a.sel.y0
		return nil
	}
	if w, ok := m.(tea.MouseClickMsg); ok && a.lay.strip.Contains(w.X, w.Y) && w.Button == tea.MouseLeft {
		return a.stripClick(w.X)
	}
	for i, p := range a.panes {
		if !p.box.Contains(e.X, e.Y) || p.box.W == 0 {
			continue
		}
		focused := i == a.focus && !a.all
		inBody := p.body.Contains(e.X, e.Y)
		x, y := e.X-p.body.X, e.Y-p.body.Y
		switch m := m.(type) {
		case tea.MouseClickMsg:
			if p.cli && (p.state == asleep || p.state == waiting) && m.Button == tea.MouseLeft {
				a.setAll(false)
				a.setFocus(a.focused, i)
				return a.use(p)
			}
			if !focused {
				// The click that chooses a tile does nothing else, so it can't
				// press a button by accident.
				a.setAll(false)
				a.setFocus(a.focused, i)
				return nil
			}
			if a.clock().Sub(a.back) < cameBack && p.tile != nil {
				return nil // and so does the one that brings the window back
			}
			if inBody && p.tile != nil && p.tile.Mouse(m, x, y) {
				a.down[m.Button] = buttonDown{p, p.tile, x, y}
				return nil
			}
			if inBody && m.Button == tea.MouseLeft {
				a.sel = selection{in: p.body, x0: e.X, y0: e.Y, x1: e.X, y1: e.Y, on: true}
			}
		case tea.MouseWheelMsg:
			if p.tile != nil {
				if focused && inBody {
					p.tile.Wheel(m, x, y)
				}
				return nil
			}
			switch m.Button {
			case tea.MouseWheelUp:
				a.scroll(p, 3)
			case tea.MouseWheelDown:
				a.scroll(p, -3)
			}
		case tea.MouseMotionMsg: // belongs to the click before it
			if was, ok := a.down[m.Button]; ok && was.tile == p.tile && focused && inBody {
				p.tile.Mouse(m, x, y)
				a.down[m.Button] = buttonDown{p, p.tile, x, y}
			}
		}
		return nil
	}
	return nil
}

func (a *App) dialogMouse(m tea.MouseMsg) tea.Cmd {
	e := m.Mouse()
	switch m := m.(type) {
	case tea.MouseClickMsg:
		for _, r := range a.dialog.rows {
			if m.Button == tea.MouseLeft && r.r.Contains(e.X, e.Y) {
				return a.choose(r.i)
			}
		}
	case tea.MouseWheelMsg:
		if m.Button == tea.MouseWheelUp {
			a.dialog.scroll -= 3
		} else {
			a.dialog.scroll += 3
		}
	}
	return nil
}

func (a *App) stripClick(x int) tea.Cmd {
	for i, e := range a.strip() {
		if e.r.Contains(x, a.lay.strip.Y) {
			a.setAll(false)
			a.setFocus(a.focused, i)
		}
	}
	return nil
}

// span returns the marked cells of row y as a range.
func (s selection) span(y int) (from, to int, ok bool) {
	x0, y0, x1, y1 := s.x0, s.y0, s.x1, s.y1
	if y0 > y1 || (y0 == y1 && x0 > x1) {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	if y < y0 || y > y1 {
		return 0, 0, false
	}
	from, to = s.in.X, s.in.X+s.in.W
	if y == y0 {
		from = x0
	}
	if y == y1 {
		to = x1 + 1
	}
	return from, to, true
}

func (a *App) drawSelection(c *canvas.Canvas) {
	if !a.sel.moved {
		return
	}
	for y := a.sel.in.Y; y < a.sel.in.Y+a.sel.in.H; y++ {
		from, to, ok := a.sel.span(y)
		if !ok {
			continue
		}
		for x := from; x < to; x++ {
			if cell := c.At(x, y); cell != nil && cell.Width > 0 {
				k := *cell
				k.Style.Fg, k.Style.Bg = a.theme.Bg, a.theme.Accent
				c.Set(x, y, &k)
			}
		}
	}
}

// endSelection copies what is marked, as it is on the screen.
func (a *App) endSelection() tea.Cmd {
	s := a.sel
	a.sel.on = false
	if !s.moved || a.last == nil {
		a.sel = selection{}
		return nil
	}
	var rows []string
	for y := s.in.Y; y < s.in.Y+s.in.H; y++ {
		if from, to, ok := s.span(y); ok {
			rows = append(rows, a.last.Plain(canvas.Rect{X: from, Y: y, W: to - from, H: 1}))
		}
	}
	text := strings.Trim(strings.Join(rows, "\n"), "\n")
	if strings.TrimSpace(text) == "" {
		return nil
	}
	a.flash("Copied.")
	return tea.SetClipboard(text)
}
