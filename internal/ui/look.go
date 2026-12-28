package ui

import (
	"github.com/blightedodyssey/hack.s/internal/theme"
)

// themeMsg is a theme that the desktop has from now on.
type themeMsg theme.Theme

// paint gives the window, its tiles and the CLIs in them the colors of t.
func (a *App) paint(t theme.Theme) {
	a.theme = t
	for _, p := range a.panes {
		p.look = t.Pane(p.Key, p.Name)
		p.colors = colorsOf(p.look, t)
		for _, e := range p.log {
			e.w = 0 // its rows have the old colors
		}
		if p.tile != nil {
			p.tile.SetColors(p.look.Text, p.look.Bg, p.look.ANSI)
		}
	}
	if a.dialog != nil {
		a.dialog.laidW = 0
	}
}

// colorsOf is what a tile's log is drawn with.
func colorsOf(look theme.Pane, t theme.Theme) palette {
	return palette{look.Text, look.Muted, look.Accent, look.Touches[len(look.Touches)-1], t.Good, t.Bad, t.Warn}
}
