// Package snowball keeps one small idea while it grows. Each round an agent
// offers three ways to go on, and what the person takes becomes a layer of the
// ball. The ball is here and not in the agent's memory: it gets the ball as it is
// with each message. Nothing that was ever offered or knocked off is lost. It
// stays on the pile, and can come back.
//
// It knows no window and no tool. What an agent asks for can be refused, and the
// error says to the agent why.
package snowball

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// Kind is where an offer takes the idea. A round has one of each, in this order.
type Kind string

const (
	Useful   Kind = "useful"
	Stranger Kind = "stranger"
	Simpler  Kind = "simpler"
	Own      Kind = "own" // of the person
)

var kinds = []Kind{Useful, Stranger, Simpler}

// State is what became of a piece of snow. On, the layers of a ball are what
// counts, and not this.
type State string

const (
	Offered State = "offered" // in the round that is open
	Left    State = "left"    // something else was taken
	Refused State = "refused" // the person wanted none of it
	Stuck   State = "stuck"   // it is a layer, or was one of a ball that rests
	Off     State = "off"     // it was a layer, and is on the pile now
	NoPart  State = "no part" // the person typed it, and it was a question or a wish
)

var states = []State{Offered, Left, Refused, Stuck, Off, NoPart}

// Snow is one offer or one layer. Its number never changes.
type Snow struct {
	N     int    `json:"n"`
	Kind  Kind   `json:"kind"`
	Text  string `json:"text"`
	About string `json:"about,omitempty"`
	By    string `json:"by,omitempty"`    // the agent that offered it, or "" for the person
	Its   bool   `json:"its,omitempty"`   // the person left the pick to the agent
	Takes []int  `json:"takes,omitempty"` // the layers that come off when it sticks
	Round int    `json:"round"`           // in which it came
	State State  `json:"state"`
}

// Past is a ball as it was after a round.
type Past struct {
	Round    int    `json:"round"`
	Sentence string `json:"sentence,omitempty"`
	Layers   []int  `json:"layers,omitempty"`
}

// Ball is the idea with its layers.
type Ball struct {
	Sentence string `json:"sentence,omitempty"` // all of it in one sentence, by the agent
	Old      bool   `json:"old,omitempty"`      // something came off or back since that was said
	Layers   []int  `json:"layers,omitempty"`
	Round    int    `json:"round"` // the one that is open, from 1 on
	Was      []Past `json:"was,omitempty"`
	Whole    bool   `json:"whole,omitempty"` // it is too big for one sentence, and the person keeps it so
	Page     *Page  `json:"page,omitempty"`
}

// Page is what the agent writes at the end. The layers and what fell off are not
// in it: Border-line puts those on the page, so none goes missing.
type Page struct {
	Who      string `json:"who"`
	Strange  string `json:"strange"`
	Smallest string `json:"smallest"`
	Doubt    string `json:"doubt"`
}

// Phase is what it waits for.
type Phase string

const (
	Rolling  Phase = "rolling"  // for a round, or for the person's pick
	Visiting Phase = "visiting" // for the one round of another tool
	Halving  Phase = "halving"  // for the agent to say how the ball could be split
	Paging   Phase = "paging"   // for the page
	Ready    Phase = "ready"    // the page is there
)

var phases = []Phase{Rolling, Visiting, Halving, Paging, Ready}

// Half is one of the two balls that a split would make.
type Half struct {
	Sentence string `json:"sentence"`
	Layers   []int  `json:"layers"`
}

// Snowball is all of it, as it is saved.
type Snowball struct {
	Idea   string `json:"idea"`
	ByLead bool   `json:"by_lead,omitempty"` // the agent wrote it down, and the person said yes to it
	New    bool   `json:"new,omitempty"`     // it is not about the project that is open
	Phase  Phase  `json:"phase"`
	Balls  []Ball `json:"balls"`
	At     int    `json:"at"` // the ball that rolls
	Snow   []Snow `json:"snow,omitempty"`

	Offers  []int  `json:"offers,omitempty"` // of the round that is open
	Pick    int    `json:"pick,omitempty"`   // which of them the agent would take, from 1 on
	Like    int    `json:"like,omitempty"`   // the snow that the person wants more of
	Check   bool   `json:"check,omitempty"`  // the short question after five rounds is due
	TooBig  string `json:"too_big,omitempty"`
	Halves  []Half `json:"halves,omitempty"`
	Visitor int    `json:"visitor,omitempty"` // the thread of the other tool
	Typed   int    `json:"typed,omitempty"`   // the layer that the person typed just now. It can have been a question
}

// New begins with an idea in the person's words, or in those of the agent.
func New(idea string, byLead, somethingNew bool) *Snowball {
	return &Snowball{Idea: idea, ByLead: byLead, New: somethingNew, Phase: Rolling, Balls: []Ball{{Round: 1}}}
}

// The most of a text, in characters, and of a round.
const (
	maxText     = 90
	maxAbout    = 160
	maxSentence = 200
	maxPart     = 260
	maxPick     = 3
	every       = 5    // rounds between two of the short questions
	maxSnow     = 3000 // that nobody rolls through
	maxTold     = 40   // pieces of the pile that go along with a message
	maxFell     = 6    // of those that the page names
)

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

// Ball is the one that rolls.
func (s *Snowball) Ball() *Ball { return &s.Balls[s.At] }

// Other is the one that rests after a split, or nil.
func (s *Snowball) Other() *Ball {
	if len(s.Balls) < 2 {
		return nil
	}
	return &s.Balls[1-s.At]
}

// Find is the snow with this number, or nil.
func (s *Snowball) Find(n int) *Snow {
	if n < 1 || n > len(s.Snow) {
		return nil
	}
	return &s.Snow[n-1]
}

// Layers are those of the ball that rolls, the oldest first.
func (s *Snowball) Layers() []Snow { return s.these(s.Ball().Layers) }

// Offer are the ones that the person picks from now.
func (s *Snowball) Offer() []Snow { return s.these(s.Offers) }

func (s *Snowball) these(list []int) (out []Snow) {
	for _, n := range list {
		out = append(out, *s.Find(n))
	}
	return out
}

// Pile is everything beside the ball, the newest first. What is offered now is not
// on it yet, and what is on the other ball neither.
func (s *Snowball) Pile() (out []Snow) {
	for _, x := range slices.Backward(s.Snow) {
		if !slices.Contains(s.Offers, x.N) && !s.on(x.N) {
			out = append(out, x)
		}
	}
	return out
}

// on reports whether it is a layer of any ball.
func (s *Snowball) on(n int) bool {
	return slices.ContainsFunc(s.Balls, func(b Ball) bool { return slices.Contains(b.Layers, n) })
}

// Count is the one line about the ball. Every place shows this same one.
func (s *Snowball) Count() string {
	layers := "1 layer"
	if n := len(s.Ball().Layers); n != 1 {
		layers = fmt.Sprintf("%d layers", n)
	}
	return fmt.Sprintf("Round %d · %s", s.Ball().Round, layers)
}

// Whose says where a layer or an offer comes from.
func (x Snow) Whose() string {
	switch {
	case x.By == "":
		return "you"
	case x.Its:
		return x.By + ", its own pick"
	}
	return x.By
}

// Way is where an offer goes, as the person reads it.
func (x Snow) Way() string {
	switch x.Kind {
	case Useful:
		return "More useful"
	case Stranger:
		return "Stranger"
	case Simpler:
		return "Simpler"
	}
	return "Your own"
}

// ErrSaved is what is wrong with a saved one that can't be gone on with.
var ErrSaved = errors.New("what was saved of it doesn't fit together")

// Valid says whether a saved one can be gone on with. A file can have been
// changed by somebody.
func (s *Snowball) Valid() error {
	known := func(list []int) bool {
		for i, n := range list {
			if s.Find(n) == nil || slices.Contains(list[:i], n) {
				return false
			}
		}
		return true
	}
	if !slices.Contains(phases, s.Phase) || len(s.Balls) < 1 || len(s.Balls) > 2 || s.At < 0 || s.At >= len(s.Balls) || s.Visitor < 0 {
		return ErrSaved
	}
	for i, x := range s.Snow {
		if x.N != i+1 || x.Text == "" || !slices.Contains(append([]Kind{Own}, kinds...), x.Kind) || !slices.Contains(states, x.State) || !known(x.Takes) {
			return ErrSaved
		}
	}
	for _, b := range s.Balls {
		if b.Round < 1 || !known(b.Layers) || slices.ContainsFunc(b.Was, func(p Past) bool { return !known(p.Layers) }) {
			return ErrSaved
		}
	}
	for _, h := range s.Halves {
		if !known(h.Layers) || h.Sentence == "" {
			return ErrSaved
		}
	}
	switch {
	case len(s.Offers) != 0 && (len(s.Offers) != maxPick || !known(s.Offers) || s.Pick < 1 || s.Pick > maxPick || s.Phase != Rolling),
		len(s.Halves) != 0 && (len(s.Halves) != 2 || s.Phase != Halving),
		s.Like != 0 && s.Find(s.Like) == nil,
		s.Typed != 0 && s.Find(s.Typed) == nil,
		s.Phase == Ready && s.Ball().Page == nil:
		return ErrSaved
	}
	return nil
}
