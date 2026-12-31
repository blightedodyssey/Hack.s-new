package ui

import (
	"fmt"
	"image/color"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/night"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// The picture of a Night shift. It is still: the moon moves with the hours, and
// nothing else does. While nobody touches the window, it is drawn once a minute at
// most, and not at all when no terminal shows it. So the laptop stays cool.

// looksAt notes that the person did something in this window.
func (a *App) looksAt(m tea.Msg) {
	switch m := m.(type) {
	case tea.KeyPressMsg, tea.PasteMsg, tea.MouseClickMsg, tea.MouseWheelMsg, tea.FocusMsg, tea.WindowSizeMsg:
		a.looks = a.clock()
	case watchedMsg:
		if m != 0 {
			a.looks = a.clock()
		}
	}
}

// nobodyLooks reports whether the picture can rest.
func (a *App) nobodyLooks() bool { return a.nightOn() && a.clock().Sub(a.looks) >= alone }

// atRest reports whether what is on the screen stays there for now.
func (a *App) atRest() bool {
	now := a.clock()
	if a.nobodyLooks() && (a.opt.Host != nil && a.viewer == 0 || now.Sub(a.drew) < time.Minute) {
		return true
	}
	a.drew = now
	return false
}

// nightColor is that of a state, the same everywhere. A word always says it too.
func (a *App) nightColor(s night.State) color.Color {
	switch s {
	case night.Done:
		return a.theme.Good
	case night.Running, night.Untested, night.Pausing:
		return a.theme.Accent
	case night.Parked:
		return a.theme.Warn
	case night.Failed:
		return a.theme.Bad
	}
	return a.theme.Muted
}

// showsNight reports whether a tile shows the picture of the night. It is the one
// of the lead, which sleeps, until the person or somebody else wakes it.
func (a *App) showsNight(p *pane) bool {
	s := a.shift()
	return s != nil && s.n != nil && !s.n.Began.IsZero() && a.isLead(p) && !s.talked && !p.cli && len(p.asks) == 0 && len(p.waits()) == 0 && p.state != working
}

// drawNight draws the sky, the desk and the list.
func (a *App) drawNight(c *canvas.Canvas, p *pane, r canvas.Rect) {
	s := a.shift()
	n, k, pack := s.n, p.look, s.pack()
	text, muted := canvas.Style{Fg: k.Text}, canvas.Style{Fg: k.Muted}
	c.Fill(r, k.Text, k.Bg)
	y := r.Y
	put := func(x int, l canvas.Line) {
		if y < r.Y+r.H {
			c.Line(x, y, r.X+r.W-x, l)
		}
		y++
	}
	sky, at := pack.Drawing("moon", "night"), n.Part(s.now())
	if !n.On() {
		sky, at = pack.Drawing("sun", "morning"), 0.5
	}
	rows := drawn(pack, sky, k.Accent, k.Bg)
	desk := drawn(pack, pack.Drawing("desk", "night"), k.Accent, k.Bg)
	// In a low tile the list is what matters.
	if r.H >= len(n.Jobs)+len(rows)+4 && len(rows) > 0 && r.W >= rows[0].Width() {
		x := r.X + int(at*float64(r.W-rows[0].Width()))
		for _, l := range rows {
			put(x, l)
		}
		y++
	}
	head := fmt.Sprintf("%d of %d finished", n.Count(night.Done, night.Untested), len(n.Jobs))
	if n.On() {
		head += " · until " + lately(n.End)
	} else {
		head += " · the report is ready"
	}
	put(r.X, canvas.Line{{Text: head, Style: canvas.Style{Fg: k.Accent, Bold: true}}})
	y++
	row := func(i int) {
		j := n.Jobs[i]
		mark := "  "
		if j.State == night.Running {
			mark = "● " // the lamp
		}
		put(r.X, canvas.Line{
			{Text: mark, Style: canvas.Style{Fg: k.Accent, Bold: true}},
			{Text: fit(string(j.State), 21) + " ", Style: canvas.Style{Fg: a.nightColor(j.State), Bold: true}},
			{Text: canvas.Truncate(fmt.Sprintf("%d. %s", i+1, textsafe.Line(j.Title)), max(1, r.W-24)), Style: text},
		})
	}
	var shelf []int
	for i, j := range n.Jobs {
		if j.State == night.Parked {
			shelf = append(shelf, i)
			continue
		}
		row(i)
	}
	if len(shelf) > 0 {
		put(r.X, canvas.Line{{Text: "── on the shelf, asleep ──", Style: muted}})
		for _, i := range shelf {
			row(i)
		}
	}
	y++
	if words := s.bubble(); words != "" {
		put(r.X, canvas.Line{{Text: "“" + words + "”", Style: muted}})
	}
	y++
	if len(desk) > 0 && y+len(desk) <= r.Y+r.H && r.W >= desk[0].Width() {
		for _, l := range desk {
			put(r.X, l)
		}
	}
}

// bubble is what the creature on the shift says.
func (s *shift) bubble() string {
	n, pack := s.n, s.pack()
	finished := n.Count(night.Done, night.Untested, night.Failed)
	switch {
	case !n.On():
		return pack.Line("morning", 0)
	case n.Hold(s.rules(), s.now()) != "" && n.Count(night.Running) == 0:
		return pack.Line("rest", finished)
	case n.Count(night.Parked) > 0 && finished%2 == 1:
		return pack.Line("parked", n.Count(night.Parked))
	}
	return pack.Line("work", finished)
}

// creature is the one at the top of a tile: in a night cap at its desk, or asleep
// on the shelf with a tag.
func (s *shift) creature(p *pane) (modes.Drawing, string) {
	if s.n == nil || s.n.Began.IsZero() {
		return nil, ""
	}
	if p.who == crew.Lead {
		if s.talked || !s.on() {
			return nil, ""
		}
		return s.pack().Drawing("asleep", "small"), "Asleep until morning"
	}
	i := s.jobOf(p)
	if i < 0 {
		return nil, ""
	}
	j, pose := s.n.Jobs[i], "awake"
	if j.State == night.Parked {
		pose = "parked"
	}
	return s.pack().Drawing(pose, "small"), fmt.Sprintf("Job %d of %d · %s", i+1, len(s.n.Jobs), j.State)
}
