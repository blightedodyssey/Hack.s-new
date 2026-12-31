// Package sheet is the answer sheet: one page with what the person decided about
// a plan, before anything is built. Grill makes it. What builds from it later can
// name a decision by its number, which never changes.
package sheet

import (
	"fmt"
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// Thing is one of the seven things that have to be settled about any plan.
type Thing string

// Things are all seven, in the order of the sheet.
var Things = []Thing{"who", "does", "does not", "loss", "goes wrong", "needs", "done"}

var titles = map[Thing]string{
	"who":        "Who it's for",
	"does":       "What it does",
	"does not":   "What it does not do",
	"loss":       "What could be lost or broken",
	"goes wrong": "What happens when something goes wrong",
	"needs":      "What it costs or needs",
	"done":       "How we know it's done",
}

// Title is how the person reads it.
func (t Thing) Title() string { return titles[t] }

// Known reports whether it is one of the seven.
func (t Thing) Known() bool { return slices.Contains(Things, t) }

// Point is what was settled about one of the seven.
type Point struct {
	Text string `json:"text"`
	Skip bool   `json:"skip,omitempty"` // it doesn't matter here, and Text says why
}

// Decision is one question with what came of it.
type Decision struct {
	N        int
	Question string
	Answer   string
	Why      string // of the agent, for what it decided itself
}

// Sheet is the page.
type Sheet struct {
	What   string // in one sentence
	Points map[Thing]Point
	Mine   []Decision // of the person
	Picks  []Decision // of the agent
	Out    []Decision // not in this version
	Open   []Decision
	// Read says who read it a second time, or that nobody did.
	Read string
}

// Holes says how many holes there are.
func Holes(n int) string {
	if n == 1 {
		return "1 hole"
	}
	return fmt.Sprintf("%d holes", n)
}

// Unsettled are those of the seven about which nothing was said.
func (s Sheet) Unsettled() (list []Thing) {
	for _, t := range Things {
		if s.Points[t].Text == "" {
			list = append(list, t)
		}
	}
	return list
}

// Unfinished is the line on top of a sheet that is not done, or "".
func (s Sheet) Unfinished() string {
	var parts []string
	if n := len(s.Open); n > 0 {
		parts = append(parts, Holes(n)+" still open")
	}
	if n := len(s.Unsettled()); n > 0 {
		parts = append(parts, fmt.Sprintf("%d of the seven things not settled", n))
	}
	return strings.Join(parts, ", ")
}

// Markdown is the whole page, always in the same order.
func (s Sheet) Markdown() string {
	var b strings.Builder
	part := func(title string) { fmt.Fprintf(&b, "\n## %s\n\n", title) }
	b.WriteString("# Answer sheet\n")
	if u := s.Unfinished(); u != "" {
		fmt.Fprintf(&b, "\n**Not finished: %s.**\n", u)
	}
	part("What it is")
	b.WriteString(under(orNot(s.What), "") + "\n")
	part("The seven things")
	for _, t := range Things {
		p := s.Points[t]
		text := orNot(p.Text)
		if p.Skip {
			text = "Doesn't matter here: " + text
		}
		fmt.Fprintf(&b, "- %s: %s\n", t.Title(), under(text, "  "))
	}
	list := func(title string, all []Decision) {
		part(title)
		if len(all) == 0 {
			b.WriteString("None.\n")
		}
		for _, d := range all {
			fmt.Fprintf(&b, "- Decision %d. %s", d.N, under(d.Question, "  "))
			if d.Answer != "" {
				b.WriteString("\n  " + under(d.Answer, "  "))
			}
			if d.Why != "" {
				b.WriteString("\n  Why: " + under(d.Why, "  "))
			}
			b.WriteString("\n")
		}
	}
	list("My decisions", s.Mine)
	list("The agent's own picks", s.Picks)
	list("Not in this version", s.Out)
	list("Still open", s.Open)
	part("Second reader")
	b.WriteString(under(s.Read, "") + "\n")
	return b.String()
}

func orNot(s string) string {
	if strings.TrimSpace(s) == "" {
		return "Not settled."
	}
	return s
}

// under keeps the lines of a text inside its place in the page. A line that
// begins like a heading must not become one.
func under(s, indent string) string {
	lines := strings.Split(strings.TrimSpace(textsafe.Clean(s)), "\n")
	for i, l := range lines {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "#") {
			l = `\` + l
		}
		if i > 0 && l != "" {
			l = indent + l
		}
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}
