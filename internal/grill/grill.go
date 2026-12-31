// Package grill keeps the holes of a plan. A hole is a question where two
// answers would lead to different work, or to a loss that can't be undone. One
// agent finds and asks them, but the list is here and not in its memory. So no
// hole goes without somebody having closed it, and all of them end on the answer
// sheet.
//
// It knows no window and no tool. What an agent asks for can be refused, and the
// error says to the agent why.
package grill

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/blightedodyssey/hack.s/internal/sheet"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// State is what became of a hole.
type State string

const (
	Open     State = "open"
	Answered State = "answered" // by the person
	Picked   State = "picked"   // the person left it to the agent
	Out      State = "out"      // not in this version
	Found    State = "found"    // the project itself answers it
	Follows  State = "follows"  // from what was decided before
	Dropped  State = "dropped"  // it doesn't matter any more
)

var states = []State{Open, Answered, Picked, Out, Found, Follows, Dropped}

// Phase is how far it is.
type Phase string

const (
	Asking  Phase = "asking"
	Reading Phase = "reading" // the second agent reads the sheet
	Ready   Phase = "ready"   // the sheet waits for the person
	Given   Phase = "given"   // the person said yes, and the sheet goes along with the next message
)

// Choice is one of the answers that the agent offers.
type Choice struct {
	Label string `json:"label"`
	About string `json:"about,omitempty"`
}

// Hole is one question. Its number is also that of the decision on the sheet.
type Hole struct {
	N        int         `json:"n"`
	Name     string      `json:"name"` // a few words
	Thing    sheet.Thing `json:"thing"`
	Reader   bool        `json:"reader,omitempty"` // the second agent found it
	State    State       `json:"state"`
	Question string      `json:"question,omitempty"`
	Choices  []Choice    `json:"choices,omitempty"`
	Pick     int         `json:"pick,omitempty"` // what the agent would take, from 1 on
	Why      string      `json:"why,omitempty"`  // of the pick, or of what the agent closed itself
	Answer   string      `json:"answer,omitempty"`
	Explain  bool        `json:"explain,omitempty"` // the person wants simpler words
	LookUp   bool        `json:"look_up,omitempty"` // the person said that the agent should know this
	Was      string      `json:"was,omitempty"`     // the answer that it had, once it is open again
	Typed    bool        `json:"typed,omitempty"`   // answered in the person's own words just now. The agent may ask back
}

// Clash is two answers that don't fit together.
type Clash struct {
	One   int    `json:"one"`
	Other int    `json:"other"`
	Why   string `json:"why"`
}

// Grill is all of it, as it is saved.
type Grill struct {
	Idea   string                      `json:"idea"`
	ByLead bool                        `json:"by_lead,omitempty"` // the agent wrote it down, and the person said yes to it
	Phase  Phase                       `json:"phase"`
	Holes  []Hole                      `json:"holes,omitempty"` // the most important first
	Made   int                         `json:"made"`            // the highest number
	Asked  int                         `json:"asked,omitempty"` // the hole that the person is asked about
	Clash  *Clash                      `json:"clash,omitempty"`
	What   string                      `json:"what,omitempty"`
	Points map[sheet.Thing]sheet.Point `json:"points,omitempty"`

	Reader int  `json:"reader,omitempty"` // the thread that reads, while it does
	Read   Read `json:"read,omitzero"`
	Again  bool `json:"again,omitempty"` // the person wants one more second read
}

// Read is what came of the second read.
type Read struct {
	By    string `json:"by,omitempty"`    // the agent that read it. Nobody has while it is empty
	Same  bool   `json:"same,omitempty"`  // it is the one that asked, in a fresh conversation
	Tried bool   `json:"tried,omitempty"` // it was begun and nothing came of it
	Holes int    `json:"holes,omitempty"` // that it found
}

// New begins with a plan in the person's words, or in those of the agent.
func New(idea string, byLead bool) *Grill {
	return &Grill{Idea: idea, ByLead: byLead, Phase: Asking}
}

// The most of a text, in characters. More is refused, so that a question stays
// one and the list can be read.
const (
	maxName  = 60
	maxText  = 600
	maxLabel = 160
	maxHoles = 300 // that anybody would answer
)

// line makes one row out of an agent's text.
func line(what, s string, most int) (string, error) {
	s = strings.TrimSpace(textsafe.Line(s))
	switch n := utf8.RuneCountInString(s); {
	case s == "":
		return "", fmt.Errorf("Say %s.", what)
	case n > most:
		return "", fmt.Errorf("Make %s shorter: it has %d characters, and %d is the most.", what, n, most)
	}
	return s, nil
}

// Hole finds one by its number, or nil.
func (g *Grill) Hole(n int) *Hole {
	if i := slices.IndexFunc(g.Holes, func(h Hole) bool { return h.N == n }); i >= 0 {
		return &g.Holes[i]
	}
	return nil
}

// Left is how many holes are open.
func (g *Grill) Left() (n int) {
	for _, h := range g.Holes {
		if h.State == Open {
			n++
		}
	}
	return n
}

// Whole reports whether there is nothing left to ask.
func (g *Grill) Whole() bool { return g.Unready() == "" }

// Unready says what is missing until the plan is whole, or "".
func (g *Grill) Unready() string {
	s := g.Sheet()
	switch {
	case g.Clash != nil:
		return "two answers that clash"
	case s.Unfinished() != "":
		return s.Unfinished()
	case s.What == "":
		return "what it is, in one sentence"
	}
	return ""
}

// Count is the one line about the list. Every place shows this same one.
func (g *Grill) Count() string {
	switch n := g.Left(); {
	case n > 0:
		return sheet.Holes(n) + " left"
	case g.Whole():
		return "No holes left"
	case len(g.Holes) == 0:
		return "Looking for holes"
	}
	return "Not settled yet"
}

// Sheet is the answer sheet as it is now.
func (g *Grill) Sheet() sheet.Sheet {
	s := sheet.Sheet{What: g.What, Points: g.Points, Read: g.Read.said()}
	holes := slices.Clone(g.Holes)
	slices.SortFunc(holes, func(a, b Hole) int { return a.N - b.N })
	for _, h := range holes {
		d := sheet.Decision{N: h.N, Question: h.about(), Answer: h.Answer}
		switch h.State {
		case Open:
			d.Answer = ""
			s.Open = append(s.Open, d)
		case Out:
			s.Out = append(s.Out, d)
		case Answered:
			s.Mine = append(s.Mine, d)
		default:
			if d.Why = h.Why; h.State == Found {
				d.Why = "The project says so: " + h.Why
			}
			s.Picks = append(s.Picks, d)
		}
	}
	return s
}

func (r Read) said() string {
	switch {
	case r.By == "":
		return "Not read by a second agent."
	case r.Same:
		return "Read by " + r.By + ", the same tool that asked, in a fresh conversation. It found " + sheet.Holes(r.Holes) + "."
	}
	return "Read by " + r.By + ". It found " + sheet.Holes(r.Holes) + "."
}

// about is the question, or its name while it was never asked.
func (h Hole) about() string {
	if h.Question != "" {
		return h.Question
	}
	return h.Name
}

// ErrSaved is what is wrong with a saved one that can't be gone on with.
var ErrSaved = errors.New("what was saved of it doesn't fit together")

// Check says whether a saved one can be gone on with. A file can have been
// changed by somebody.
func (g *Grill) Check() error {
	if !slices.Contains([]Phase{Asking, Reading, Ready, Given}, g.Phase) || g.Reader < 0 || g.Read.Holes < 0 {
		return ErrSaved
	}
	seen := map[int]bool{}
	for _, h := range g.Holes {
		if h.N < 1 || h.N > g.Made || seen[h.N] || h.Name == "" || !h.Thing.Known() || !slices.Contains(states, h.State) ||
			h.Pick < 0 || h.Pick > len(h.Choices) || len(h.Choices) > 4 {
			return ErrSaved
		}
		seen[h.N] = true
	}
	if h := g.Hole(g.Asked); g.Asked != 0 && (h == nil || h.State != Open || len(h.Choices) < 2 || h.Pick == 0 || g.Phase != Asking || g.Clash != nil) {
		return ErrSaved
	}
	if c := g.Clash; c != nil && (g.Phase != Asking || c.One == c.Other || !g.decided(c.One) || !g.decided(c.Other)) {
		return ErrSaved
	}
	for t := range g.Points {
		if !t.Known() {
			return ErrSaved
		}
	}
	return nil
}

// decided reports whether the person has said what is to become of a hole.
func (g *Grill) decided(n int) bool {
	h := g.Hole(n)
	return h != nil && (h.State == Answered || h.State == Picked || h.State == Out)
}

// Copy shares nothing that changes with g, so it can be written to a file while
// that goes on.
func (g *Grill) Copy() *Grill {
	if g == nil {
		return nil
	}
	c := *g
	c.Holes = slices.Clone(g.Holes)
	if g.Clash != nil {
		clash := *g.Clash
		c.Clash = &clash
	}
	return &c // Points and Choices are only ever replaced as a whole
}
