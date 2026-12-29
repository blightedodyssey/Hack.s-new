package ui

import (
	"slices"
	"strings"
	"time"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

const (
	maxEntries = 1500
	maxReply   = 1 << 20  // of one message
	maxOutput  = 64 << 10 // of one step
	shortLines = 3        // of a step's output, until it is expanded
	shortDiff  = 12
	longLines  = 400
)

// entry is one thing in a tile's log, with its laid out rows.
type entry struct {
	session.Entry
	id   string
	rows []canvas.Line
	w    int
	long bool

	stale     bool // rows are not of the present text
	streaming bool // more text will come
	laid      time.Time
	cost      time.Duration // of the last layout
}

const (
	fromHere = "new"      // the state of the notice where a new conversation begins
	notGiven = "not sent" // and of a message that did not get to the agent
)

func (e *entry) changed() { e.stale = true }

// layout returns the rows of an entry. A very long reply takes a while to lay
// out, and it comes in thousands of pieces. So while it streams it is only
// laid out again after eight times as long as that took.
func (e *entry) layout(p *pane, w int) []canvas.Line {
	if e.w == w && e.long == p.long && (!e.stale || (e.streaming && time.Since(e.laid) < 8*e.cost)) {
		return e.rows
	}
	begin := time.Now()
	defer func() { e.laid = time.Now(); e.cost = e.laid.Sub(begin) }()
	e.w, e.long, e.stale = w, p.long, false
	pal := p.palette()
	indent := 0
	if e.Nested {
		indent = 2
	}
	w = max(8, w-indent)
	var out []canvas.Line
	lead := func(mark string, st canvas.Style, rows []canvas.Line) {
		for i, r := range rows {
			head := canvas.Span{Text: "  "}
			if i == 0 {
				head = canvas.Span{Text: mark + " ", Style: st}
			}
			out = append(out, append(canvas.Line{head}, r...))
		}
	}
	under := func(rows []canvas.Line) {
		for _, r := range rows {
			out = append(out, append(canvas.Line{{Text: "  "}}, r...))
		}
	}
	muted := canvas.Style{Fg: pal.muted}
	switch e.Kind {
	case "you":
		lead("›", canvas.Style{Fg: pal.accent, Bold: true}, plainRows(textsafe.Typed(e.Text), w-2, muted))
	case "from":
		who, what, _ := strings.Cut(e.Text, "\n")
		lead("⤷", canvas.Style{Fg: pal.accent, Bold: true}, append(plainRows(who, w-2, muted), markdown(what, w-2, pal)...))
	case "text":
		lead("●", canvas.Style{Fg: pal.accent}, markdown(e.Text, w-2, pal))
	case "tool":
		sign, mark := "●", canvas.Style{Fg: pal.accent}
		switch e.State {
		case "failed":
			sign, mark.Fg = "✕", pal.bad
		case "running":
			sign, mark.Fg = "○", pal.warn
		}
		title := wrap(canvas.Line{{Text: textsafe.RevealLine(e.Text), Style: canvas.Style{Fg: pal.text}}}, w-2, 2)
		if !p.long && len(title) > 2 {
			title = append(title[:2:2], canvas.Line{{Text: "  …", Style: muted}})
		}
		lead(sign, mark, title)
		if e.Diff != "" {
			n := shortDiff
			if p.long {
				n = longLines
			}
			under(diffRows(e.Diff, w-2, n, pal, textsafe.Clean))
		}
		if e.Output != "" {
			under(outputRows(e.Output, w-2, p.long, muted))
		}
	case "error":
		lead("✕", canvas.Style{Fg: pal.bad, Bold: true}, plainRows(e.Text, w-2, canvas.Style{Fg: pal.bad}))
	default:
		lead("·", muted, plainRows(e.Text, w-2, canvas.Style{Fg: pal.muted, Italic: true}))
	}
	if indent > 0 {
		for i := range out {
			out[i] = append(canvas.Line{{Text: strings.Repeat(" ", indent)}}, out[i]...)
		}
	}
	e.rows = out
	return out
}

func plainRows(s string, w int, st canvas.Style) []canvas.Line {
	var out []canvas.Line
	for _, l := range strings.Split(strings.Trim(textsafe.Clean(s), "\n"), "\n") {
		out = append(out, wrap(canvas.Line{{Text: l, Style: st}}, w, 0)...)
	}
	return out
}

func outputRows(s string, w int, long bool, st canvas.Style) []canvas.Line {
	lines := strings.Split(strings.Trim(textsafe.Clean(s), "\n"), "\n")
	n := shortLines
	if long {
		n = longLines
	}
	var out []canvas.Line
	if hidden := len(lines) - n; hidden > 0 {
		out = append(out, canvas.Line{{Text: canvas.Truncate("… "+plural(hidden, "earlier line"), w), Style: st}})
		lines = lines[hidden:]
	}
	for _, l := range lines {
		if !long {
			l = canvas.Truncate(l, w)
		}
		out = append(out, hard(l, w, st)...)
	}
	return out
}

// tight entries follow each other without an empty row.
func tight(a, b *entry) bool {
	plain := func(e *entry) bool { return e.Kind == "tool" && e.Diff == "" }
	return plain(a) && plain(b)
}

// height is how many rows the log takes.
func (p *pane) height(w int) int {
	n := 0
	for i, e := range p.log {
		n += len(e.layout(p, w))
		if i > 0 && !tight(p.log[i-1], e) {
			n++
		}
	}
	return n
}

// visible returns the h rows that end scroll rows above the bottom.
func (p *pane) visible(w, h, scroll int) []canvas.Line {
	var back []canvas.Line // bottom row first
	need := h + scroll
	for i := len(p.log) - 1; i >= 0 && len(back) < need; i-- {
		rows := p.log[i].layout(p, w)
		for j := len(rows) - 1; j >= 0; j-- {
			back = append(back, rows[j])
		}
		if i > 0 && !tight(p.log[i-1], p.log[i]) {
			back = append(back, nil)
		}
	}
	back = back[min(scroll, len(back)):]
	back = back[:min(h, len(back))]
	out := make([]canvas.Line, len(back))
	for i, r := range back {
		out[len(back)-1-i] = r
	}
	return out
}

// add puts something new at the end of the log.
func (p *pane) add(kind, id, text string) *entry {
	e := &entry{id: id, Entry: session.Entry{Kind: kind, Text: text, At: time.Now()}}
	p.log = append(p.log, e)
	if n := len(p.log) - maxEntries; n > 0 {
		p.log = append([]*entry(nil), p.log[n:]...)
		p.logStart = max(0, p.logStart-n)
	}
	return e
}

func (p *pane) say(text string)  { p.add("notice", "", text) }
func (p *pane) fail(text string) { p.add("error", "", text) }

// sayOnce is for what is true at every start of the tool, which also happens
// by itself. When the person starts it again, it is said again.
func (p *pane) sayOnce(text string) {
	if text == "" || p.once[text] {
		return
	}
	if p.once == nil {
		p.once = map[string]bool{}
	}
	p.once[text] = true
	p.say(text)
}

// find returns the newest entry with an id. Ids can come back after a
// restart, so only what belongs to the running session is searched.
func (p *pane) find(kind, id string) *entry {
	for i := len(p.log) - 1; i >= p.logStart && i >= 0; i-- {
		if e := p.log[i]; e.id == id && e.Kind == kind {
			return e
		}
	}
	return nil
}

// drop takes an entry back.
func (p *pane) drop(kind, id string) { p.forget(p.find(kind, id)) }

func (p *pane) forget(e *entry) {
	if e != nil {
		p.log = slices.DeleteFunc(p.log, func(x *entry) bool { return x == e })
	}
}

func (p *pane) lastReply() string   { return p.newest("text") }
func (p *pane) lastRequest() string { return p.newest("you") }

// newest returns the last text of a kind in this conversation.
func (p *pane) newest(kind string) string {
	for i := len(p.log) - 1; i >= 0 && p.log[i].State != fromHere; i-- {
		if e := p.log[i]; e.Kind == kind && e.State != notGiven {
			return e.Text
		}
	}
	return ""
}

// capped adds to a reply, up to a length nobody reads to the end.
func capped(s, more string) string {
	const note = "\n\n(The rest of this reply is too long to show here.)"
	switch {
	case len(s) > maxReply:
		return s
	case len(s)+len(more) <= maxReply:
		return s + more
	}
	return strings.ToValidUTF8(s+more[:maxReply-len(s)], "") + note
}

// tail is a copy of the last n bytes, so the rest can be forgotten.
func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	if i := strings.IndexByte(s, '\n'); i >= 0 && i < 4096 {
		s = s[i+1:]
	}
	return strings.Clone(strings.ToValidUTF8(s, ""))
}
