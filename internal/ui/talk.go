package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/edit"
	"github.com/blightedodyssey/hack.s/internal/grill"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/snowball"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// Grill and Snowball only talk: the agent that leads asks, the person decides, and
// nothing is built. This file is what the two share.

// onlyTalks reports whether this is the tile of the agent that leads, in a mode
// that builds nothing.
func (a *App) onlyTalks(p *pane) bool { return a.grilling(p) || a.rolling(p) }

// mustAsk reports whether a tile has no auto mode now, and changes no file.
func (a *App) mustAsk(p *pane) bool { return a.onlyTalks(p) || a.readsSheet(p) || a.bringsSnow(p) }

// talkCount is the one line about how far it is, or "".
func (a *App) talkCount() string {
	switch p := a.tileOf(crew.Lead); {
	case a.grilling(p):
		return a.theGrill().Count()
	case a.rolling(p):
		return a.theBall().Count()
	}
	return ""
}

// boxes makes the questions that Border-line itself puts up for a mode.
type boxes func(id, head, text string, own func(int, string) tea.Cmd, options ...provider.Option) *ask

func ownBox(mode string) boxes {
	return func(id, head, text string, own func(int, string) tea.Cmd, options ...provider.Option) *ask {
		return &ask{id: mode + " " + id, own: own, question: &provider.Question{Items: []provider.QuestionItem{{ID: id, Header: head, Text: text, Options: options}}}}
	}
}

// rests reports whether the agent that leads does nothing, has nothing to do and
// waits for nothing.
func (a *App) rests(p *pane) bool {
	return p.turn == 0 && p.state != working && p.state != starting && p.state != waiting &&
		len(a.crew.Awaits(crew.Lead)) == 0 && !slices.ContainsFunc(p.asks, func(k *ask) bool { return k.own == nil }) &&
		!slices.ContainsFunc(a.crew.Mail(crew.Lead), func(m crew.Mail) bool { return m.Kind != crew.Note && m.Way != crew.Taken })
}

// talkGoesOn puts up the box that the mode asks for, takes away one that is over,
// and looks after a second agent that reads or brings something.
func (a *App) talkGoesOn() tea.Cmd {
	p := a.tileOf(crew.Lead)
	if p == nil {
		return nil
	}
	cmd := a.asksFirst(p)
	switch {
	case a.grilling(p) && a.theGrill().Phase == grill.Reading:
		cmd = tea.Batch(cmd, a.lookAfterReader(p))
	case a.rolling(p) && a.theBall().Phase == snowball.Visiting:
		cmd = tea.Batch(cmd, a.lookAfterVisitor(p))
	}
	want := a.grillBox(p)
	if want == nil {
		want = a.snowBox(p)
	}
	there := false
	p.asks = slices.DeleteFunc(p.asks, func(k *ask) bool {
		if k.own == nil {
			return false
		}
		there = there || want != nil && k.id == want.id
		return want == nil || k.id != want.id
	})
	if want == nil || there {
		return cmd
	}
	a.asked(p, want)
	want.stopped = false
	a.save()
	done := a.grilling(p) && a.theGrill().Phase == grill.Ready || a.rolling(p) && a.theBall().Phase == snowball.Ready
	if done {
		if len(p.waits()) == 0 {
			a.crew.Stop(crew.Lead, false) // nothing goes on until the person says so
		}
		if p == a.pane() && !a.all && a.dialog == nil && a.edit.Empty() {
			if a.grilling(p) {
				a.showSheet(p)
			} else {
				a.showPage(p)
			}
		}
	}
	return cmd
}

// asksFirst has the lead ask before it changes anything as long as a
// mode only talks, and lets it go back to auto after that. Both take a new start of its
// tool: only then is it sure that nothing goes by the old mode any more, or by a
// yes that was for the whole session.
func (a *App) asksFirst(p *pane) tea.Cmd {
	if p.sess == nil || p.cli || p.state == starting || p.busy() || a.onlyTalks(p) == p.onlyAsks {
		return nil
	}
	if !a.onlyTalks(p) {
		p.onlyAsks = false
		if !a.wasAuto {
			return nil
		}
		p.chosen, a.wasAuto = provider.Auto, false
	}
	return a.again(p)
}

// tooBusy reports whether the agent that leads has something open that a mode
// would cut off. A question of a mode is no such thing: it comes back with it.
func (a *App) tooBusy(p *pane) bool {
	if !p.busy() && len(p.behind) == 0 && !slices.ContainsFunc(p.asks, func(k *ask) bool { return k.own == nil }) {
		return false
	}
	return a.inTheWay(p)
}

const threadsFirst = "Threads are still at work. Let them finish first, or stop them."

// threadsGoOn reports whether anything is being built, or would be.
func (a *App) threadsGoOn() bool {
	return slices.ContainsFunc(a.crew.Tasks(), func(t crew.Task) bool {
		s := a.crew.State(t.N)
		return t.Kind != sheetRead && t.Kind != snowVisit && s != crew.Finished && s != crew.Halted && s != crew.Broken
	})
}

// tellAsker sends the lead what the person said. What the mode has goes along with it.
func (a *App) tellAsker(p *pane, words string) tea.Cmd {
	p.queue(message{shown: words, text: words})
	a.save()
	if !p.usable() {
		return a.wakeUp(p)
	}
	return a.use(p)
}

// savePage shows the file before it is written into the person's folder. what is
// how the person knows it.
func (a *App) savePage(p *pane, page, file, what string) {
	name := file + ".md"
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(a.dir, name)); errors.Is(err, fs.ErrNotExist) || n > 999 {
			break
		}
		name = fmt.Sprintf("%s-%d.md", file, n)
	}
	path := filepath.Join(a.dir, name)
	a.open(&dialog{
		title: "Put " + name + " into " + textsafe.Line(config.Short(a.dir)) + "?",
		body: func(w int) []canvas.Line {
			pal := a.colors()
			rows := []canvas.Line{{{Text: "A " + name, Style: canvas.Style{Fg: pal.good}}}, nil}
			return append(rows, diffRows(provider.Diff("", page), w, 0, pal, textsafe.Reveal)...)
		},
		items: []choice{{label: "Not now"}, {label: "Put 1 file there", about: "It is not committed.", value: "yes", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" || a.moving() {
				return nil
			}
			return a.errands.do(func() tea.Msg {
				e := edit.Edit{Path: path, Result: []byte(page)}
				if _, err := e.Apply(); err != nil {
					return noteMsg{p, what + " could not be saved: " + err.Error(), true}
				}
				return noteMsg{p, what + " is in " + config.Short(path) + ".", false}
			})
		},
	})
}

// listW is how wide the list of holes, or the ball, is beside the conversation.
const listW = 40

// beside reports whether there is room for that.
func beside(r canvas.Rect) bool { return r.W >= listW+60 }

// drawBeside draws what the mode has beside the conversation, and returns what is
// left for that. In a narrow tile besideLine says it in one row.
func (a *App) drawBeside(c *canvas.Canvas, p *pane, r canvas.Rect) canvas.Rect {
	if !a.onlyTalks(p) || !beside(r) {
		return r
	}
	x := r.X + r.W - listW
	var rows []canvas.Line
	if a.grilling(p) {
		rows = a.holeRows(p, listW-2, r.H)
	} else {
		rows = a.ballRows(p, listW-2, r.H)
	}
	for y, l := range rows {
		c.Line(x+2, r.Y+y, listW-2, l)
	}
	for y := range r.H {
		c.Text(x, r.Y+y, 1, "│", canvas.Style{Fg: p.look.Edge})
	}
	r.W -= listW + 1
	return r
}

// besideLine is that in one row, for a tile without room for it.
func (a *App) besideLine(p *pane, r canvas.Rect) canvas.Line {
	if !a.onlyTalks(p) || beside(p.body) {
		return nil
	}
	s := a.talkCount()
	if a.grilling(p) {
		var open []string
		for _, h := range a.theGrill().Holes {
			if h.State == grill.Open {
				open = append(open, h.Name)
			}
		}
		if len(open) > 0 {
			s += ": " + strings.Join(open, " · ")
		}
	} else if x := a.theBall().Ball().Sentence; x != "" {
		s += ": " + x
	}
	return canvas.Line{{Text: canvas.Truncate(s, r.W), Style: canvas.Style{Fg: p.colors.accent}}}
}
