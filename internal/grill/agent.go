package grill

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/sheet"
)

// This file has what the agents can do. Each call does all that it was asked for,
// or nothing.

// Found by an agent: a hole for the list.
type Finding struct {
	Name  string      `json:"hole"`
	Thing sheet.Thing `json:"about"`
}

// Closing is a hole that the agent closes without the person.
type Closing struct {
	N      int    `json:"hole"`
	How    State  `json:"how"`
	Answer string `json:"answer"`
	Why    string `json:"why"`
}

// Question is what the person is asked.
type Question struct {
	N       int      `json:"hole"`
	Text    string   `json:"question"`
	Choices []Choice `json:"choices"`
	Pick    int      `json:"pick"`
	Why     string   `json:"why"`
}

// Settled is what the agent says about one of the seven things.
type Settled struct {
	Thing sheet.Thing `json:"about"`
	Text  string      `json:"answer"`
	Skip  bool        `json:"does_not_matter"`
}

func (g *Grill) busy() error {
	switch {
	case g.Phase == Reading:
		return errors.New("The second agent is reading now. End your turn. You hear what comes of it.")
	case g.Phase != Asking:
		return errors.New("The person has the answer sheet now. End your turn.")
	}
	return nil
}

// waits is busy, also while the person is asked.
func (g *Grill) waits() error {
	if g.Asked != 0 || g.Clash != nil {
		return errors.New("The person has a question open already, and gets one at a time. End your turn. The answer comes to you.")
	}
	return g.busy()
}

// Add puts holes at the end of the list, or in front of those that are open.
func (g *Grill) Add(list []Finding, first bool) ([]int, error) {
	if err := g.busy(); err != nil {
		return nil, err
	}
	return g.add(list, first, false)
}

func (g *Grill) add(list []Finding, first, reader bool) (numbers []int, err error) {
	if len(g.Holes)+len(list) > maxHoles {
		return nil, fmt.Errorf("That is more than %d holes. Only add those where two answers lead to different work.", maxHoles)
	}
	var add []Hole
	for i, f := range list {
		h := Hole{N: g.Made + i + 1, Thing: f.Thing, State: Open, Reader: reader}
		if h.Name, err = line("what the hole is, in a few words", f.Name, maxName); err != nil {
			return nil, err
		}
		if !h.Thing.Known() {
			return nil, fmt.Errorf("Say which of the seven things %q is about.", h.Name)
		}
		same := func(x Hole) bool { return strings.EqualFold(x.Name, h.Name) }
		if slices.ContainsFunc(g.Holes, same) || slices.ContainsFunc(add, same) {
			return nil, fmt.Errorf("%q is on the list already.", h.Name)
		}
		add = append(add, h)
		numbers = append(numbers, h.N)
	}
	at := len(g.Holes)
	if first {
		at = 0
	}
	g.Holes = slices.Insert(g.Holes, at, add...)
	g.Made += len(add)
	return numbers, nil
}

// Close takes holes off the list that nobody has to be asked about. They stay on
// the sheet, as what the agent settled.
func (g *Grill) Close(list []Closing) error {
	if err := g.busy(); err != nil {
		return err
	}
	done := slices.Clone(g.Holes)
	for _, c := range list {
		i := slices.IndexFunc(done, func(h Hole) bool { return h.N == c.N })
		switch {
		case i < 0:
			return fmt.Errorf("There is no hole %d.", c.N)
		case done[i].State != Open:
			return fmt.Errorf("Hole %d is closed already. If two answers of the person don't fit together, use which_holds.", c.N)
		case g.Asked == c.N:
			return fmt.Errorf("The person is asked about hole %d right now. End your turn.", c.N)
		case done[i].Reader && !done[i].LookUp:
			return fmt.Errorf("The second agent found hole %d, so the person answers it. Ask them.", c.N)
		case c.How != Found && c.How != Follows && c.How != Dropped:
			return errors.New("Say how the hole is closed: found, follows or dropped.")
		}
		h := &done[i]
		var err error
		if h.Why, err = line("why, in one line", c.Why, maxText); err != nil {
			return err
		}
		if h.Answer = "It doesn't matter any more."; c.How != Dropped {
			if h.Answer, err = line("the answer", c.Answer, maxText); err != nil {
				return err
			}
		}
		h.State, h.Explain, h.LookUp = c.How, false, false
	}
	g.Holes = done
	return nil
}

// Order puts these holes first.
func (g *Grill) Order(first []int) error {
	if err := g.busy(); err != nil {
		return err
	}
	place := map[int]int{}
	for i, n := range first {
		if g.Hole(n) == nil {
			return fmt.Errorf("There is no hole %d.", n)
		}
		place[n] = i - len(first)
	}
	slices.SortStableFunc(g.Holes, func(a, b Hole) int { return place[a.N] - place[b.N] })
	return nil
}

// Ask puts one question before the person.
func (g *Grill) Ask(q Question) error {
	if err := g.waits(); err != nil {
		return err
	}
	at := g.Hole(q.N)
	switch {
	case at == nil:
		return fmt.Errorf("There is no hole %d. Add it to the list first.", q.N)
	case at.State != Open && !at.Typed:
		return fmt.Errorf("Hole %d is closed already. Don't ask the same twice.", q.N)
	case at.LookUp:
		return fmt.Errorf("The person said that you should know hole %d. Look it up in the project and close it, or drop it.", q.N)
	case len(q.Choices) < 2 || len(q.Choices) > 4:
		return errors.New("Give two to four choices.")
	case q.Pick < 1 || q.Pick > len(q.Choices):
		return errors.New("Say which choice you would take: its number, from 1 on.")
	}
	h := *at
	h.Choices, h.Pick, h.Explain = nil, q.Pick, false
	var err error
	if h.Question, err = line("the question", q.Text, maxText); err != nil {
		return err
	}
	if h.Why, err = line("why you would take it, in one line", q.Why, maxText); err != nil {
		return err
	}
	for _, c := range q.Choices {
		if c.Label, err = line("each choice", c.Label, maxLabel); err != nil {
			return err
		}
		if c.About != "" {
			if c.About, err = line("what a choice means", c.About, maxText); err != nil {
				return err
			}
		}
		h.Choices = append(h.Choices, c)
	}
	if h.State != Open {
		h.open()
	}
	*at = h
	g.asks()
	g.Asked = h.N
	return nil
}

// WhichHolds puts two answers before the person that don't fit together.
func (g *Grill) WhichHolds(c Clash) (err error) {
	if err := g.waits(); err != nil {
		return err
	}
	if c.One == c.Other || !g.decided(c.One) || !g.decided(c.Other) {
		return errors.New("Name two holes that the person has answered.")
	}
	if c.Why, err = line("why they don't fit together", c.Why, maxText); err != nil {
		return err
	}
	g.Clash = &c
	return nil
}

// Settle notes what the plan is, and what was settled about the seven things.
func (g *Grill) Settle(what string, list []Settled) (err error) {
	if err := g.busy(); err != nil {
		return err
	}
	if what != "" {
		if what, err = line("what it is, in one sentence", what, maxText); err != nil {
			return err
		}
	}
	points := map[sheet.Thing]sheet.Point{}
	for t, p := range g.Points {
		points[t] = p
	}
	for _, s := range list {
		if !s.Thing.Known() {
			return fmt.Errorf("%q is none of the seven things.", s.Thing)
		}
		text, err := line("the answer about "+string(s.Thing), s.Text, maxText)
		if err != nil {
			return err
		}
		points[s.Thing] = sheet.Point{Text: text, Skip: s.Skip}
	}
	if what != "" {
		g.What = what
	}
	g.Points = points
	return nil
}

// Done is for the agent that has nothing left to ask. It is refused while
// anything is open. read says that a second agent has to read the sheet now.
func (g *Grill) Done() (read bool, err error) {
	if err := g.waits(); err != nil {
		return false, err
	}
	if u := g.Unready(); u != "" {
		var names []string
		for _, t := range g.Sheet().Unsettled() {
			names = append(names, string(t))
		}
		if len(names) > 0 {
			u += " (" + strings.Join(names, ", ") + ")"
		}
		return false, fmt.Errorf("It is not whole yet: %s.", u)
	}
	if g.Again || g.Read == (Read{}) {
		g.Phase, g.Again = Reading, false
		return true, nil
	}
	g.Phase = Ready
	return false, nil
}

// Report is what the second agent found, which can be nothing. by is its name,
// and same says that it is the tool that asked.
func (g *Grill) Report(by string, same bool, list []Finding) error {
	if g.Phase != Reading {
		return errors.New("The sheet is not being read any more. End your turn.")
	}
	if _, err := g.add(list, false, true); err != nil {
		return err
	}
	g.Read = Read{By: by, Same: same, Holes: len(list)}
	g.Reader, g.Phase = 0, Ready
	if len(list) > 0 {
		g.Phase = Asking
	}
	return nil
}
