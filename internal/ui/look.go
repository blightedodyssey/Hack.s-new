package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/theme"
)

// themeMsg is a theme that the desktop has from now on.
type themeMsg theme.Theme

// nextTheme waits until the desktop has another theme.
func (a *App) nextTheme() tea.Cmd {
	if a.opt.Themes == nil {
		return nil
	}
	return func() tea.Msg {
		if t, ok := <-a.opt.Themes; ok {
			return themeMsg(t)
		}
		return nil
	}
}

// paint gives the window, its tiles and the CLIs in them the colors of t. What
// was laid out before has the old colors in it, so that is done again.
func (a *App) paint(t theme.Theme) {
	a.theme = t
	for _, p := range a.panes {
		p.look = t.Pane(p.Key, p.Name)
		p.colors = colorsOf(p.look, t)
		for _, e := range p.log {
			e.w = 0
		}
		for _, k := range p.asks {
			k.of = 0 // not its width, or what was read of it would start over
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
