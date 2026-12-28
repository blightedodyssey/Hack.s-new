package ui

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/door"
)

// A click on a card in the bar's panel goes to the tile it is about. That is
// all that the desktop can do here. It is what a click on the tile does: it
// answers nothing, types nothing, and starts and stops nothing.

// doorMsg is a request that came in through the door.
type doorMsg struct{ door.Request }

func waitDoor(d *door.Door) tea.Cmd {
	return func() tea.Msg {
		if r, ok := d.Next(); ok {
			return doorMsg{r}
		}
		return nil
	}
}

// typing is how long after a key somebody still counts as typing.
const typing = time.Second

// busy reports whether going to another tile would get in the way of the
// person: what they type next would end up somewhere else, or they could not
// see that anything has changed.
func (a *App) busy() bool {
	return a.dialog != nil || a.lay.small || a.focused && a.clock().Sub(a.typed) < typing
}

func (a *App) onDoor(m doorMsg) tea.Cmd {
	return tea.Batch(waitDoor(a.bar.door), a.goTo(m.Request))
}

// goTo goes to a tile, or stays when nobody asked for one. It returns what
// answers.
func (a *App) goTo(r door.Request) tea.Cmd {
	no := func(why string) tea.Cmd {
		return func() tea.Msg { r.Not(why); return nil }
	}
	if r.Show != "" {
		to := slices.IndexFunc(a.panes, func(p *pane) bool { return p.state != missing && p.state != idle && a.tileID(p) == r.Show })
		switch {
		case to < 0:
			return no(door.Gone)
		case a.busy(), r.Late(a.clock()):
			return no(door.Busy)
		}
		a.sel, a.picking = selection{}, true // a mouse button that is down belongs to the tile before
		a.setAll(false)
		a.setFocus(a.focused, to)
	}
	h := door.Here{Busy: a.busy()}
	if !a.all {
		h.Tile = a.tileID(a.pane())
	}
	title := a.ownTitle()
	return func() tea.Msg {
		h.Window = a.windowOf(title) // asks the desktop, so it can take a moment
		r.Is(h)
		return nil
	}
}
