package ui

import (
	"fmt"
	"math"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// ask is an approval or a question waiting for the person. The answer is
// typed into the prompt and sent with Enter, like everything else, so no
// single key ever answers anything. Whether it counts is up to the gate.
type ask struct {
	id       string
	approval *provider.Approval
	question *provider.Question
	gate     answer.Gate
	stopped  bool // the person has stopped the tool since it asked

	scroll  int
	visible int  // rows of the body on the screen
	shown   bool // some of the question itself is on the screen
	more    int  // rows still below

	crew   int      // the question of the crew, -1 whether agents may go on, or 0 for a tool's
	cut    crew.Who // whether this one, which was cut off, goes on
	unsure int      // the message of which nobody knows if it arrived
	look   bool     // whether to look at all the work of the threads now
	// ours, if set, gets the answer of a question that Border-line itself asks for
	// a mode: what was decided, or the answers.
	ours  func(d provider.Decision, answers map[string][]string) tea.Cmd
	check *checking // whether this may run
	stuck int       // whether the thread with this number is to be tried once more
	// own is for one with choices of an agent and of Border-line's own in it, which
	// can have the same words. It gets the number of the choice, from 1 on, or 0 and
	// what the person typed. No tool hears of either.
	own     func(choice int, words string) tea.Cmd
	apart   int // the option with an empty row above it, or 0
	item    int
	answers map[string][]string

	// An approval is laid out once for each width, because a change can be
	// thousands of rows long.
	laid             askBox
	laidW, laidH, of int
}

// ours reports whether Border-line asks this itself, about its threads, and
// not a tool about a command. What it shows is text to read, so it breaks
// between words.
func (k *ask) ours() bool {
	return k.crew != 0 || k.cut != "" || k.unsure != 0 || k.stuck != 0 || k.look
}

func (a *App) asked(p *pane, k *ask) tea.Cmd {
	k.stopped = p.halting
	k.answers = map[string][]string{}
	if k.question != nil && len(k.question.Items) == 0 {
		p.say(p.Name + " asked a question but did not say what, so it got an empty answer.")
		return p.sendAnswers(k)
	}
	p.asks = append(p.asks, k)
	p.scroll = 0
	why := "It asks for permission"
	if k.question != nil {
		why = "It has a question"
	}
	a.tell(p, true, "needs you", why)
	p.newsAsks = true
	return nil
}

func (p *pane) ask() *ask {
	if len(p.asks) == 0 {
		return nil
	}
	return p.asks[0]
}

// now is the question the person is asked at the moment, or nil for an approval.
func (k *ask) now() *provider.QuestionItem {
	if k.question == nil {
		return nil
	}
	return &k.question.Items[k.item]
}

// asking returns what the prompt answers now, or nil when it writes messages.
func (a *App) asking() *ask {
	if p := a.pane(); !a.forAll() && !p.cli {
		return p.ask()
	}
	return nil
}

// dropStopped takes away the questions that a stop has left open. Approvals
// stay, because a tool can still wait for the no.
func (p *pane) dropStopped() {
	p.asks = slices.DeleteFunc(p.asks, func(k *ask) bool { return k.stopped && k.question != nil })
}

func (p *pane) answered(k *ask) {
	for i, x := range p.asks {
		if x == k {
			p.asks = append(p.asks[:i:i], p.asks[i+1:]...)
			return
		}
	}
}

const (
	tooEarly = "This question only just appeared. Read it, then press Enter again."
	unread   = "Scroll down to see all of it first (PgDn), then press Enter."
	tooSoon  = "This question only just appeared. Read it first, then choose."
	typedToo = "This question only just appeared. Read it, delete what is in the prompt, and type your answer."
	wordsToo = "This question only just appeared. Change your text to answer it with that, then press Enter."
	stopped  = " was told to stop, so only no is possible here."
)

// answerWith handles Enter while something waits for an answer. It reports
// false when text is a message instead.
func (a *App) answerWith(p *pane, k *ask, text string) (tea.Cmd, bool) {
	now := a.clock()
	if it := k.now(); it != nil {
		if k.stopped {
			return nil, false
		}
		if text == "" {
			a.flash("Type a number or an answer first.")
			return nil, true
		}
		picked := answer.Pick(text, len(it.Options), it.Many)
		counts, early := k.gate.Choose(a.begun, k.laid.rowsOf(picked)), typedToo
		if picked == nil {
			counts, early = k.gate.Words(now, a.begun, a.edited, k.laid.rowsOf(picked)), wordsToo
		}
		switch counts {
		case answer.Early:
			if !k.shown {
				early = "Zoom this tile or enlarge the window to see what you are answering."
			}
			a.flash(early)
			return nil, true
		case answer.Unread:
			switch {
			case k.visible == 0:
				a.flash("Zoom this tile or enlarge the window to see what you are answering.")
			case picked == nil:
				a.flash("See all of the question first (PgDn), then press Enter.")
			default:
				a.flash("Scroll to your choice first (PgDn), then press Enter.")
			}
			return nil, true
		}
		with := []string{text}
		if picked != nil {
			with = nil
			for _, i := range picked {
				with = append(with, it.Options[i].Label)
			}
		}
		a.edit.Clear()
		if k.own != nil {
			p.answered(k)
			if len(picked) == 0 {
				return k.own(0, text), true
			}
			return k.own(picked[0]+1, ""), true
		}
		return a.reply(p, k, with), true
	}

	x := answer.Read(text)
	switch {
	case x == answer.None, x == answer.Session && k.approval.Session == "":
		return nil, false
	case x != answer.No && k.approval.OnlyNo:
		a.flash("Only no is possible here, because " + p.Name + " did not say what this would do.")
		return nil, true
	case x != answer.No && k.stopped:
		a.flash(p.Name + stopped)
		return nil, true
	}
	switch k.gate.Enter(now, a.begun, x) {
	case answer.Early:
		switch {
		case x == answer.No:
			a.flash(tooEarly)
		case !k.shown:
			a.flash("Zoom this tile or enlarge the window to see what you are approving.")
		default:
			a.flash(typedToo)
		}
		return nil, true
	case answer.Unread:
		a.flash(unread)
		if k.visible == 0 {
			a.flash("Zoom this tile or enlarge the window to see what you are approving.")
		}
		return nil, true
	}
	a.edit.Clear()
	return a.decide(p, k, map[answer.Answer]provider.Decision{
		answer.Yes: provider.Allow, answer.No: provider.Deny, answer.Session: provider.AllowSession,
	}[x]), true
}

// strayAnswer reports whether text was typed as an answer to something the
// prompt no longer answers. The agent could take it as an answer to what it
// said since then.
func (a *App) strayAnswer(text string) bool {
	k := a.replyTo
	return text != "" && k != nil && (k != a.asking() || k.question != nil && k.stopped) && (k.question != nil || answer.Read(text) != answer.None)
}

func (a *App) decide(p *pane, k *ask, d provider.Decision) tea.Cmd {
	if k.ours != nil {
		p.answered(k)
		return k.ours(d, nil)
	}
	if k.stuck != 0 {
		return a.tryAgain(p, k, d)
	}
	if k.check != nil {
		return a.decideCheck(p, k, d)
	}
	if k.look {
		return a.lookAtAll(p, k, d)
	}
	if k.crew != 0 || k.cut != "" || k.unsure != 0 {
		a.decideCrew(p, k, d)
		return nil
	}
	p.answered(k)
	said := map[provider.Decision]string{provider.Allow: "You said yes: ", provider.Deny: "You said no: ", provider.AllowSession: "You said yes for this session: "}[d]
	what := k.approval.Subject
	if d == provider.AllowSession {
		what = k.approval.Session
	}
	p.say(said + canvas.Truncate(textsafe.RevealLine(what), 200))
	s := p.sess
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		if err := s.Approve(k.id, d); err != nil {
			return noteMsg{p, "Your answer did not arrive: " + err.Error(), true}
		}
		return nil
	}
}

// reply records one answer, and sends them all after the last question.
func (a *App) reply(p *pane, k *ask, with []string) tea.Cmd {
	it := k.now()
	k.answers[it.ID] = with
	shown := strings.Join(with, ", ")
	if it.Secret {
		shown = "(hidden)"
	}
	p.say("You answered: " + shown)
	k.scroll, k.gate = 0, answer.Gate{}
	if k.item+1 < len(k.question.Items) {
		k.item++
		return nil
	}
	p.answered(k)
	return p.sendAnswers(k)
}

// sendAnswers gives the tool the answers to a question.
func (p *pane) sendAnswers(k *ask) tea.Cmd {
	if k.ours != nil {
		return k.ours(provider.Allow, k.answers)
	}
	s := p.sess
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		if err := s.Reply(k.id, k.answers); err != nil {
			return noteMsg{p, "Your answer did not arrive: " + err.Error(), true}
		}
		return nil
	}
}

// keysFor is the line under a question that says how to answer it. Narrow
// tiles get shorter words.
func (a *App) keysFor(p *pane, k *ask, w int) canvas.Line {
	key := canvas.Style{Fg: p.colors.text, Bold: true}
	say := canvas.Style{Fg: p.colors.muted}
	// line makes a row from words, with the keys marked by stars.
	line := func(s string) canvas.Line {
		var l canvas.Line
		for i, part := range strings.Split(s, "*") {
			st := say
			if i%2 == 1 {
				st = key
			}
			if part != "" {
				l = append(l, canvas.Span{Text: part, Style: st})
			}
		}
		return l
	}
	first := func(options ...string) canvas.Line {
		for _, s := range options {
			if l := line(s); l.Width() <= w {
				return l
			}
		}
		return line(canvas.Truncate(options[len(options)-1], w))
	}
	text := strings.TrimSpace(a.edit.String())
	switch {
	case a.all && a.pane() == p:
		return first("*Esc* first, then answer", "*Esc* first")
	case a.pane() != p:
		return first("Click here to answer", "Click to answer")
	case k.now() != nil && k.stopped:
		return first("*Enter* sends your text as a message", "*Enter* sends a message")
	case k.now() != nil:
		it := k.now()
		picked := answer.Pick(text, len(it.Options), it.Many)
		seen := k.gate.SeenTo(k.laid.rowsOf(picked))
		switch {
		case !seen && k.visible == 0:
			return first("Zoom this tile or enlarge the window to answer", "Zoom this tile to answer", "Zoom to answer")
		case !seen && picked == nil:
			return first("*PgDn* shows the rest of the question", "*PgDn* shows the rest", "*PgDn*")
		case !seen:
			return first("*PgDn* shows your choice, then *Enter*", "*PgDn*, then *Enter*")
		case picked != nil && k.gate.Early(a.begun):
			return first("Delete this first, then type your answer", "Delete this first")
		case text != "" && k.gate.Early(a.begun):
			return first("*Enter* answers once you have changed your text", "Change your text, then *Enter*", "Change your text")
		case text != "":
			return first("*Enter* answers", "*Enter*")
		case len(it.Options) == 0:
			return first("Type your answer, then *Enter*", "Answer, then *Enter*")
		case it.Many:
			return first("Type the *numbers* or an answer, then *Enter*", "*Numbers*, then *Enter*")
		}
		return first("Type a *number* or an answer, then *Enter*", "*Number*, then *Enter*")
	}

	typed := answer.Read(text)
	if typed == answer.Session && k.approval.Session == "" {
		typed = answer.None
	}
	switch {
	case typed == answer.Yes && !k.shown, typed == answer.Session && !k.shown:
		return first("Zoom this tile or enlarge the window to answer", "Zoom this tile to answer", "Zoom to answer")
	case typed != answer.None && typed != answer.No && k.gate.Early(a.begun):
		return first("Delete this first, then type your answer", "Delete this first")
	case typed == answer.No:
		return first("*Enter* says no", "*Enter*")
	case k.approval.OnlyNo && text == "":
		return first("*n* no, then *Enter*")
	case text != "" && typed == answer.None:
		return first("*Enter* sends your text as a message. Empty the prompt to answer.", "Empty the prompt to answer")
	case k.visible == 0:
		return first("Zoom this tile or enlarge the window to answer", "Zoom this tile to answer", "Zoom to answer")
	case !k.gate.Seen():
		n := plural(k.gate.Unseen(), "row")
		return first("*PgDn* "+n+" more, then answer   *n* no", "*PgDn* "+n+" more, *n* no", "*PgDn* "+n)
	case typed == answer.Yes:
		return first("*Enter* says yes", "*Enter*")
	case typed == answer.Session:
		return first("*Enter* says yes for this session", "*Enter* for this session", "*Enter*")
	case k.approval.Session != "":
		return first("*y* yes   *n* no   *s* yes for this session   then *Enter*", "*y* yes  *n* no  *s* session, *Enter*", "*y* *n* *s*, then *Enter*")
	}
	return first("*y* yes   *n* no   then *Enter*", "*y* *n*, then *Enter*")
}

// askRows lays out a question: a title that stays, and a body that scrolls.
// asks is how many rows of the body, from the first, have the question itself,
// and ends has the row of the body after each option.
func (a *App) askRows(p *pane, k *ask, w int) (title, body []canvas.Line, asks int, ends []int) {
	pal := p.colors
	head := canvas.Style{Fg: pal.warn, Bold: true}
	text := canvas.Style{Fg: pal.text}
	muted := canvas.Style{Fg: pal.muted}
	count := ""
	if n := len(p.asks); n > 1 {
		count = fmt.Sprintf("  (1 of %d)", n)
	}
	add := func(rows ...canvas.Line) { body = append(body, rows...) }
	line := func(s string) string { return textsafe.Reveal(strings.ReplaceAll(s, "\n", " ")) }
	if q := k.approval; q != nil {
		title = wrap(canvas.Line{{Text: line(q.Question), Style: head}, {Text: count, Style: muted}}, w, 0)
		if q.Warning != "" {
			title = append(title, wrap(canvas.Line{{Text: line(q.Warning), Style: head}}, w, 0)...)
		}
		if k.ours() {
			add(prose(textsafe.Reveal(q.Subject), w, text)...)
		} else {
			add(hard(textsafe.Reveal(q.Subject), w, text)...) // a tool's command: every character counts
		}
		if q.Diff != "" {
			add(diffRows(q.Diff, w, 0, pal, textsafe.Reveal)...)
		}
		if r := strings.TrimSpace(q.Reason); r != "" {
			add(nil)
			for _, l := range strings.Split(textsafe.Reveal(r), "\n") {
				add(wrap(canvas.Line{{Text: l, Style: muted}}, w, 0)...)
			}
		}
		if q.OnlyNo {
			add(nil)
			add(wrap(canvas.Line{{Text: p.Name + " did not say what this would do, so you can only say no.", Style: canvas.Style{Fg: pal.warn}}}, w, 0)...)
		} else if q.Session != "" {
			add(nil)
			add(wrap(canvas.Line{{Text: "Yes for this session allows: ", Style: muted}, {Text: line(q.Session), Style: muted}}, w, 0)...)
		}
		return title, body, 0, nil
	}
	it := k.now()
	if n := len(k.question.Items); n > 1 {
		count = fmt.Sprintf("  (%d of %d)", k.item+1, n)
	}
	about := textsafe.Line(it.Header)
	if about != "" {
		about += ": "
	}
	title = wrap(canvas.Line{{Text: about + textsafe.Line(it.Text), Style: head}, {Text: count, Style: muted}}, w, 0)
	if len(title) > 4 { // a long one scrolls, so the choices can be reached
		asks = len(title)
		body, title = append(title, nil), wrap(canvas.Line{{Text: p.Name + " asks", Style: head}, {Text: count, Style: muted}}, w, 0)
	}
	picked := map[int]bool{}
	if a.asking() == k {
		for _, i := range answer.Pick(a.edit.String(), len(it.Options), it.Many) {
			picked[i] = true
		}
	}
	for i, o := range it.Options {
		if k.apart > 0 && i == k.apart {
			add(nil)
		}
		mark, st := fmt.Sprintf("%d ", i+1), text
		if it.Many {
			box := "☐ "
			if picked[i] {
				box = "☑ "
			}
			mark += box
		}
		if picked[i] {
			st = canvas.Style{Fg: pal.accent, Bold: true}
		}
		l := canvas.Line{{Text: mark, Style: canvas.Style{Fg: pal.accent, Bold: true}}, {Text: textsafe.Line(o.Label), Style: st}}
		if o.About != "" {
			l = append(l, canvas.Span{Text: "  " + textsafe.Line(o.About), Style: muted})
		}
		add(wrap(l, w, canvas.Width(mark))...)
		if o.Preview != "" {
			for _, r := range plainRows(o.Preview, w-2, muted) {
				add(append(canvas.Line{{Text: "  "}}, r...))
			}
		}
		ends = append(ends, len(body))
	}
	return title, body, asks, ends
}

// askBox is a question laid out for a place in its tile.
type askBox struct {
	title, body []canvas.Line
	asks        int // see askRows, for this and ends
	ends        []int
	h           int
	bare        bool // no border, because the tile is too short for one
}

// rowsOf is how many rows of the body, from the first, have the question and
// all of these options on them.
func (b askBox) rowsOf(options []int) int {
	rows := b.asks
	for _, i := range options {
		if i >= len(b.ends) {
			return math.MaxInt // it was never laid out
		}
		rows = max(rows, b.ends[i])
	}
	return rows
}

func (a *App) layoutAsk(p *pane, k *ask, r canvas.Rect) askBox {
	b := k.laid
	if k.approval == nil || k.laidW != r.W || k.laidH != r.H || k.of != len(p.asks) {
		b.title, b.body, b.asks, b.ends = a.askRows(p, k, r.W-4)
		all := len(b.title) + len(b.body) + 4 // and borders, an empty row, the keys
		b.h = min(r.H, max(all, 6))
		b.bare = b.h < all && r.H < 9
		avail := b.h - 3
		if b.bare {
			avail = b.h - 1
		}
		// Keep at least one detail row so a long pinned warning never makes an
		// approval impossible to read and answer in a small window. The full
		// wrapped heading moves to the top of the scrolling body so it must
		// still be read before yes counts.
		if q := k.approval; q != nil && len(b.body) > 0 && len(b.title) >= avail && avail >= 2 {
			w := r.W - 4
			head := canvas.Style{Fg: p.colors.warn, Bold: true}
			one := func(s string) canvas.Line {
				s = textsafe.Reveal(strings.ReplaceAll(s, "\n", " "))
				return canvas.Line{{Text: canvas.Truncate(s, w), Style: head}}
			}
			full := b.title
			switch {
			case q.Warning != "" && avail >= 3:
				b.title = []canvas.Line{one(q.Question), one(q.Warning)}
			case q.Warning != "":
				b.title = []canvas.Line{one(q.Warning)}
			default:
				b.title = []canvas.Line{one(q.Question)}
			}
			b.body = append(append(slices.Clone(full), nil), b.body...)
		}
		if k.laidW != r.W || len(k.laid.body) != len(b.body) {
			// None of these rows count as read, so reading begins at the top.
			k.scroll = 0
		}
		k.laidW, k.laidH, k.of = r.W, r.H, len(p.asks)
	}
	all := len(b.title) + len(b.body) + 4 // and borders, an empty row, the keys
	b.h = min(r.H, max(all, 6))
	b.bare = b.h < all && r.H < 9
	if b.bare && len(b.title) >= b.h {
		b.asks = math.MaxInt // the title does not fit, and that is the question
	}
	k.laid = b
	return b
}

func (a *App) drawAsk(c *canvas.Canvas, p *pane, k *ask, r canvas.Rect, b askBox) {
	pal := p.colors
	c.Fill(r, pal.text, p.look.BgHi)
	x, w := r.X+2, r.W-4
	y, bottom := r.Y, r.Y+r.H-1 // the last one is the row with the keys
	if !b.bare {
		c.Border(r, canvas.Style{Fg: pal.warn, Bg: p.look.BgHi})
		y, bottom = y+1, bottom-1
	}
	for _, l := range b.title {
		if y < bottom {
			c.Line(x, y, w, l)
			y++
		}
	}
	h := min(max(0, bottom-y), len(b.body))
	k.scroll = max(0, min(k.scroll, len(b.body)-h))
	k.visible, k.more = h, len(b.body)-k.scroll-h
	for i := range h {
		c.Line(x, y+i, w, b.body[k.scroll+i])
	}
	// A question without choices has all of it in the title.
	k.shown = h > 0 || len(b.body) == 0 && b.asks == 0
	switch {
	case a.asking() != k || a.dialog != nil, !k.shown && len(b.body) == 0:
		k.gate.Away()
	default:
		k.gate.Shown(a.clock(), w, len(b.body), k.scroll, k.scroll+h)
	}
	c.Line(x, bottom, w, a.keysFor(p, k, w))
	if h > 0 && (k.scroll > 0 || k.more > 0) {
		s := fmt.Sprintf(" %d-%d of %d ", k.scroll+1, k.scroll+h, len(b.body))
		at := r.Y + r.H - 1
		if b.bare {
			at = r.Y
		}
		c.Text(r.X+r.W-2-len(s), at, len(s), s, canvas.Style{Fg: pal.warn, Bg: p.look.BgHi})
	}
}
