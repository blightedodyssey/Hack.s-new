package ui

import (
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

// themeMsg is a theme that the desktop has from now on, or nil if it is one
// that can't be used.
type themeMsg *theme.Theme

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

func (a *App) onTheme(t *theme.Theme) tea.Cmd {
	switch {
	case t == nil && a.follows():
		a.flash("Your Omarchy theme can't be read, so the colors stay as they are.")
	case t != nil:
		a.opt.Desktop = t
		if a.follows() {
			a.paint(*t)
		}
	}
	return a.nextTheme()
}

// follows reports whether the person wants the colors of the desktop.
func (a *App) follows() bool { return a.cfg.Theme != "own" }

// wantedTheme is the one that the window should have now.
func (a *App) wantedTheme() theme.Theme {
	if a.follows() && a.opt.Desktop != nil {
		return *a.opt.Desktop
	}
	return a.opt.Theme
}

// otherColors changes between the desktop's colors and Border-line's own.
func (a *App) otherColors() tea.Cmd {
	back := a.leaderName() + " " + a.keyFor("colors")
	switch {
	case a.follows():
		a.cfg.Theme = "own"
		a.flash("These are Border-line's own colors. " + back + " follows your Omarchy theme again.")
	case a.opt.Desktop == nil:
		a.cfg.Theme = "omarchy"
		a.flash("No Omarchy theme can be read here, so these are still Border-line's own colors.")
	default:
		a.cfg.Theme = "omarchy"
		a.flash("The colors follow your Omarchy theme. " + back + " brings Border-line's own back.")
	}
	a.paint(a.wantedTheme())
	to := a.cfg.Theme
	return a.forLater(func(c *config.Choices) { c.Theme = to })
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

// chooser writes down what the person chose. Commands run at the same time, so
// each one writes all there is, in the order in which it was chosen.
type chooser struct {
	writing sync.Mutex
	mu      sync.Mutex
	todo    []func(*config.Choices)
}

func (c *chooser) add(f func(*config.Choices)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.todo = append(c.todo, f)
}

func (c *chooser) write() error {
	c.writing.Lock()
	defer c.writing.Unlock()
	c.mu.Lock()
	todo := c.todo
	c.todo = nil
	c.mu.Unlock()
	if todo == nil {
		return nil // another one did it
	}
	return config.Choose(func(to *config.Choices) {
		for _, f := range todo {
			f(to)
		}
	})
}

// forLater keeps a choice for the windows after this one.
func (a *App) forLater(choice func(*config.Choices)) tea.Cmd {
	a.chooser.add(choice)
	return a.errands.do(func() tea.Msg {
		if err := a.chooser.write(); err != nil {
			return flashMsg("This choice only counts for this window, because it could not be saved: " + err.Error())
		}
		return nil
	})
}
