package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// pauseFor is how long the keyboard must have been quiet, and the question
// visible, before a single key can answer it. A person in the middle of a
// sentence can't approve something by accident.
const pauseFor = 600 * time.Millisecond

// ask is an approval or a question waiting for the person.
type ask struct {
	id       string
	approval *provider.Approval
	question *provider.Question

	shown  time.Time // when it was first drawn in the focused tile
	seen   bool      // the end of it was on screen
	scroll int
	more   int // rows still below

	item    int
	open    bool // the person began to answer
	picked  map[int]bool
	answers map[string][]string
}

type wakeMsg struct{}

func (a *App) asked(p *pane, k *ask) tea.Cmd {
	k.answers = map[string][]string{}
	k.picked = map[int]bool{}
	p.asks = append(p.asks, k)
	p.scroll = 0
	if !a.focused {
		return ring()
	}
	return nil
}

func (p *pane) ask() *ask {
	if len(p.asks) == 0 {
		return nil
	}
	return p.asks[0]
}

// answerable returns the question a key press would answer now, or nil.
func (a *App) answerable(p *pane) *ask {
	k := p.ask()
	if k == nil || a.all || p.cli {
		return nil
	}
	if k.open {
		return k
	}
	now := time.Now()
	if !a.edit.Empty() || k.shown.IsZero() || now.Sub(k.shown) < pauseFor || now.Sub(a.typed) < pauseFor {
		return nil
	}
	return k
}

func (p *pane) answered(k *ask) {
	for i, x := range p.asks {
		if x == k {
			p.asks = append(p.asks[:i:i], p.asks[i+1:]...)
			return
		}
	}
}

// askKey handles a key for the question on top. It reports whether the key
// was used.
func (a *App) askKey(p *pane, key string) (tea.Cmd, bool) {
	k := a.answerable(p)
	if k == nil {
		return nil, false
	}
	if k.approval != nil {
		switch key {
		case "y", "Y", "shift+y":
			if !k.seen {
				a.flash("Scroll down to see all of it first (PgDn).")
				return nil, true
			}
			return a.decide(p, k, provider.Allow), true
		case "s", "S", "shift+s":
			if k.approval.Session == "" {
				return nil, false
			}
			if !k.seen {
				a.flash("Scroll down to see all of it first (PgDn).")
				return nil, true
			}
			return a.decide(p, k, provider.AllowSession), true
		case "n", "N", "shift+n":
			return a.decide(p, k, provider.Deny), true
		}
		return nil, false
	}
	it := k.question.Items[k.item]
	if len(key) == 1 && key[0] >= '1' && key[0] <= '9' && a.edit.Empty() {
		i := int(key[0] - '1')
		if i >= len(it.Options) {
			return nil, false
		}
		k.open = true
		if it.Many {
			k.picked[i] = !k.picked[i]
			return nil, true
		}
		return a.answer(p, k, []string{it.Options[i].Label}), true
	}
	if key == "enter" && a.edit.Empty() && it.Many {
		var out []string
		for i, o := range it.Options {
			if k.picked[i] {
				out = append(out, o.Label)
			}
		}
		if len(out) == 0 {
			a.flash("Pick at least one, or type an answer.")
			return nil, true
		}
		return a.answer(p, k, out), true
	}
	return nil, false
}

func (a *App) decide(p *pane, k *ask, d provider.Decision) tea.Cmd {
	p.answered(k)
	said := map[provider.Decision]string{provider.Allow: "You said yes: ", provider.Deny: "You said no: ", provider.AllowSession: "You said yes for this session: "}[d]
	what := k.approval.Subject
	if d == provider.AllowSession {
		what = k.approval.Session
	}
	p.say(said + canvas.Truncate(textsafe.Line(what), 200))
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

// answer records one answer, and sends them all after the last question.
func (a *App) answer(p *pane, k *ask, with []string) tea.Cmd {
	it := k.question.Items[k.item]
	k.answers[it.ID] = with
	shown := strings.Join(with, ", ")
	if it.Secret {
		shown = "(hidden)"
	}
	p.say("You answered: " + shown)
	k.picked = map[int]bool{}
	k.scroll, k.seen = 0, false
	if k.item+1 < len(k.question.Items) {
		k.item++
		return nil
	}
	p.answered(k)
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

// keysFor is the line under a question that says what the keys do.
func (a *App) keysFor(p *pane, k *ask) canvas.Line {
	key := canvas.Style{Fg: p.colors.text, Bold: true}
	say := canvas.Style{Fg: p.colors.muted}
	if a.pane() != p {
		return canvas.Line{{Text: "Click here to answer", Style: say}}
	}
	if !a.edit.Empty() && !k.open {
		return canvas.Line{{Text: "Empty the prompt first to answer", Style: say}}
	}
	if k.more > 0 && !k.seen {
		return canvas.Line{{Text: "PgDn", Style: key}, {Text: fmt.Sprintf(" %s more, then answer   ", plural(k.more, "row")), Style: say}, {Text: "n", Style: key}, {Text: " no", Style: say}}
	}
	if k.approval != nil {
		l := canvas.Line{{Text: "y", Style: key}, {Text: " yes   ", Style: say}, {Text: "n", Style: key}, {Text: " no", Style: say}}
		if k.approval.Session != "" {
			l = append(l, canvas.Span{Text: "   s", Style: key}, canvas.Span{Text: " yes for this session", Style: say})
		}
		return l
	}
	it := k.question.Items[k.item]
	switch {
	case len(it.Options) == 0:
		return canvas.Line{{Text: "Type your answer and press Enter", Style: say}}
	case it.Many:
		return canvas.Line{{Text: "numbers", Style: key}, {Text: " pick, ", Style: say}, {Text: "Enter", Style: key}, {Text: " done, or type an answer", Style: say}}
	}
	return canvas.Line{{Text: "number", Style: key}, {Text: " to pick, or type an answer", Style: say}}
}

// askRows lays out a question: a title that stays, and a body that scrolls.
func (p *pane) askRows(k *ask, w int) (title, body []canvas.Line) {
	pal := p.colors
	head := canvas.Style{Fg: pal.warn, Bold: true}
	text := canvas.Style{Fg: pal.text}
	muted := canvas.Style{Fg: pal.muted}
	count := ""
	if n := len(p.asks); n > 1 {
		count = fmt.Sprintf("  (1 of %d)", n)
	}
	add := func(rows ...canvas.Line) { body = append(body, rows...) }
	if q := k.approval; q != nil {
		title = wrap(canvas.Line{{Text: textsafe.Line(q.Question), Style: head}, {Text: count, Style: muted}}, w, 0)
		add(hard(textsafe.Reveal(q.Subject), w, text)...)
		if q.Diff != "" {
			add(diffRows(q.Diff, w, 0, pal, textsafe.Reveal)...)
		}
		if r := strings.TrimSpace(q.Reason); r != "" {
			add(nil)
			for _, l := range strings.Split(textsafe.Reveal(r), "\n") {
				add(wrap(canvas.Line{{Text: l, Style: muted}}, w, 0)...)
			}
		}
		if q.Session != "" {
			add(nil)
			add(wrap(canvas.Line{{Text: "Yes for this session allows: ", Style: muted}, {Text: textsafe.Reveal(strings.ReplaceAll(q.Session, "\n", " ")), Style: muted}}, w, 0)...)
		}
		return title, body
	}
	it := k.question.Items[k.item]
	if n := len(k.question.Items); n > 1 {
		count = fmt.Sprintf("  (%d of %d)", k.item+1, n)
	}
	title = wrap(canvas.Line{{Text: textsafe.Line(it.Text), Style: head}, {Text: count, Style: muted}}, w, 0)
	for i, o := range it.Options {
		mark := fmt.Sprintf("%d ", i+1)
		if it.Many {
			box := "☐ "
			if k.picked[i] {
				box = "☑ "
			}
			mark += box
		}
		l := canvas.Line{{Text: mark, Style: canvas.Style{Fg: pal.accent, Bold: true}}, {Text: textsafe.Line(o.Label), Style: text}}
		if o.About != "" {
			l = append(l, canvas.Span{Text: "  " + textsafe.Line(o.About), Style: muted})
		}
		add(wrap(l, w, canvas.Width(mark))...)
	}
	return title, body
}
