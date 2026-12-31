package ui

import (
	"errors"
	"fmt"
	"time"

	"github.com/blightedodyssey/hack.s/internal/feed"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// The panel in the desktop's bar can show what each tile does. It gets
// the project, the agent, its state and the app's own words for the reason, as
// in a notification. What an agent wrote or wants to do is never in it.

// bar is what the panel can read.
type bar struct {
	feed  *feed.Feed
	tried bool
}

func (b *bar) close() {
	if b.feed != nil {
		b.feed.Close()
	}
}

// offer lets the panel see what the tiles do. It runs after every message, and
// says nothing when nothing changed.
func (a *App) offer() {
	b := &a.bar
	if a.sess == nil || a.pane().state == idle {
		return // no folder is open yet
	}
	if !b.tried {
		b.tried = true
		var err error
		if b.feed, err = feed.Open(a.sess.ID); err != nil && !errors.Is(err, feed.ErrNowhere) {
			a.flash("The panel in the bar can't show this window: " + err.Error())
		}
	}
	if b.feed == nil {
		return
	}
	var cards []feed.Card
	for _, p := range a.panes {
		c := feed.Card{ID: a.tileID(p), Project: textsafe.Line(baseName(a.dir)), Agent: p.Name}
		c.State, c.Summary, c.Approval = a.doing(p)
		if c.State != "" && !c.Approval {
			c.State, c.Summary = a.duelFeed(p, c.State, c.Summary)
			if m := a.play(); m != nil {
				c.State, c.Summary = m.bar(p, c.State, c.Summary)
			}
		}
		if c.State != "" {
			if at := a.says(p); at != "" && (c.State != feed.Blocked || len(p.asks) > 0 && p.asks[0].ours != nil) {
				c.Summary = at // it is the app's own words too
			}
			cards = append(cards, c)
		}
	}
	b.feed.Show(cards)
}

// tileID is the name of a tile for the panel. It is another one after each start
// of its tool, so that nobody takes the new one for the old, and stays the same
// when another tile opens or closes.
func (a *App) tileID(p *pane) string { return fmt.Sprintf("%s.%d", p.tag(), p.gen) }

// ending is how it went with a tile, until its next turn.
type ending struct {
	why    string
	free   time.Time // when the limit that ended it starts again
	failed bool      // the turn ended with an error, which the top of the tile says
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
		return ending{why, free, true}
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
		why = "It has a question"
		if a.grilling(p) {
			why += ". " + a.griller().g.Count()
		}
		return feed.Blocked, why, false
	case p.report.State == term.Blocked:
		// Text that a command prints in the tile can say this too, so it
		// never counts as the agent asking for permission.
		return feed.Blocked, whyBlocked(p.report.Kind), false
	case p.needsYou(), p.state == held, p.holdsFirst():
		return feed.Blocked, "It waits for you", false
	case p.atWork():
		return feed.Working, "", false
	}
	switch p.state {
	case missing, idle:
		return "", "", false
	case asleep:
		return feed.Idle, "Not started", false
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
