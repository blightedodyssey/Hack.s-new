package ui

import (
	"errors"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/door"
	"github.com/blightedodyssey/hack.s/internal/feed"
	"github.com/blightedodyssey/hack.s/internal/sock"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// The panel in the desktop's bar can show what each tile does, and go to one
// (see door.go). It gets the project, the agent, its state and the app's own
// words for the reason, as in a notification. What an agent wrote or wants to
// do is never in it.

// bar is what the panel can read, and its way to a tile.
type bar struct {
	feed  *feed.Feed
	door  *door.Door
	tried bool
}

func (b *bar) close() {
	if b.feed != nil {
		b.feed.Close()
	}
	if b.door != nil {
		b.door.Close()
	}
}

// tileID is the name of a tile for the panel. It is another one after each
// start of its tool, so that nobody takes the new one for the old.
func (a *App) tileID(p *pane) string {
	return fmt.Sprintf("%d.%s.%d", slices.Index(a.panes, p)+1, p.Key, p.gen)
}

// offer lets the panel see what the tiles do. It runs after every message, and
// says nothing when nothing changed.
func (a *App) offer() (cmd tea.Cmd) {
	b := &a.bar
	if a.sess == nil || a.pane().state == idle {
		return nil // no folder is open yet
	}
	if !b.tried {
		b.tried = true
		var err error
		if b.feed, err = feed.Open(a.sess.ID); err != nil && !errors.Is(err, sock.ErrNowhere) {
			a.flash("The panel in the bar can't show this window: " + err.Error())
		}
		if b.feed != nil {
			if b.door, err = door.Open(a.sess.ID); err != nil {
				a.flash("The panel in the bar can't go to a tile of this window: " + err.Error())
			} else {
				cmd = waitDoor(b.door)
			}
		}
	}
	if b.feed == nil {
		return nil
	}
	var cards []feed.Card
	for _, p := range a.panes {
		c := feed.Card{ID: a.tileID(p), Project: textsafe.Line(baseName(a.dir)), Agent: p.Name}
		if c.State, c.Summary, c.Approval = a.doing(p); c.State != "" {
			cards = append(cards, c)
		}
	}
	b.feed.Show(cards)
	return cmd
}

// ending is how it went with a tile, until its next turn.
type ending struct {
	why  string
	free time.Time // when the limit that ended it starts again
}

// How a message or a start can go wrong, as in the notifications.
const (
	notUp  = "It could not start"
	notGot = "It did not get your message"
)

// howEnded says how a turn has ended. It is asked only then, because a limit
// that is used up later has nothing to do with it.
func (a *App) howEnded(p *pane, failed bool) ending {
	if failed {
		why, free := a.whyFailed(p)
		return ending{why, free}
	}
	return ending{why: "Its turn is over"}
}

// doing is what a tile does, why, and whether its agent asks for permission.
// There is no state for a tile without a tool.
func (a *App) doing(p *pane) (state, why string, approval bool) {
	for _, k := range p.asks {
		if k.approval != nil {
			return feed.Blocked, "It asks for permission", true
		}
	}
	switch {
	case len(p.asks) > 0:
		return feed.Blocked, "It has a question", false
	case p.report.State == term.Blocked:
		// Text that a command prints in the tile can say this too, so it
		// never counts as the agent asking for permission.
		return feed.Blocked, whyBlocked(p.report.Kind), false
	case p.needsYou(), p.state == held, len(p.queue) > 0 && p.queue[0].undecided:
		return feed.Blocked, "It waits for you", false
	case p.atWork():
		return feed.Working, "", false
	}
	switch p.state {
	case missing, idle:
		return "", "", false
	case starting, waiting:
		return feed.Idle, "It is starting", false
	case signedOut:
		return feed.Blocked, whyBlocked("auth"), false
	case ended:
		if p.over.why == notUp {
			return feed.Blocked, notUp, false // for a yes, or for something that the person has to put right
		}
		return feed.Idle, "It has stopped", false
	}
	if p.cli && p.report.State == "" {
		return feed.Unknown, "Its own CLI does not say what it does", false
	}
	state, why = feed.Idle, p.over.why
	if why != "" {
		state = feed.Done
	}
	if t := p.over.free; !t.IsZero() && !a.clock().Before(t) {
		why = "A limit was used up, and has started again"
	}
	if n := len(p.behind); n > 0 {
		if why != "" {
			why += ", "
		}
		why += plural(n, "task") + " still running in the background"
	}
	return state, why, false
}
