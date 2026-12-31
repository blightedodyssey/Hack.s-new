package grill

import (
	"fmt"
	"strings"
)

// This file has what the person can do. Each returns what the agent is told, in
// Border-line's words and the person's own. What an agent wrote is not in it: that
// comes with Brief.

// Choose takes one of the choices, from 1 on.
func (g *Grill) Choose(i int) string {
	h := g.Hole(g.Asked)
	if h == nil || i < 1 || i > len(h.Choices) {
		return ""
	}
	g.close(h, Answered, h.Choices[i-1].Label)
	return fmt.Sprintf("Hole %d: I take choice %d.", h.N, i)
}

// Say is an answer in the person's own words. It stays as they said it.
func (g *Grill) Say(words string) string {
	if c := g.Clash; c != nil {
		for _, n := range []int{c.One, c.Other} {
			g.close(g.Hole(n), Answered, words)
			g.Hole(n).Typed = true
		}
		g.Clash = nil
		return fmt.Sprintf("Holes %d and %d: %s", c.One, c.Other, words)
	}
	h := g.Hole(g.Asked)
	if h == nil {
		return words
	}
	g.close(h, Answered, words)
	h.Typed = true
	return fmt.Sprintf("Hole %d: %s", h.N, words)
}

// YouPick leaves it to the agent, whose choice is known already.
func (g *Grill) YouPick() string {
	h := g.Hole(g.Asked)
	if h == nil {
		return ""
	}
	why := h.Why
	g.close(h, Picked, h.Choices[h.Pick-1].Label)
	h.Why = why
	return fmt.Sprintf("Hole %d: you pick. Your choice %d counts, as yours.", h.N, h.Pick)
}

// LeaveOut puts it on the list of what this version leaves out.
func (g *Grill) LeaveOut() string {
	h := g.Hole(g.Asked)
	if h == nil {
		return ""
	}
	g.close(h, Out, "")
	return fmt.Sprintf("Hole %d: not in this version.", h.N)
}

func (g *Grill) close(h *Hole, s State, answer string) {
	h.State, h.Answer, h.Explain, h.LookUp, h.Was = s, strings.TrimSpace(answer), false, false, ""
	if s != Picked {
		h.Why = ""
	}
	g.Asked = 0
}

// open takes the answer back. What it was stays to be seen.
func (h *Hole) open() {
	h.Was, h.State, h.Answer, h.Why, h.Typed = h.Answer, Open, "", "", false
}

// asks notes that the person is asked something new, so what they typed before
// was an answer.
func (g *Grill) asks() {
	for i := range g.Holes {
		g.Holes[i].Typed = false
	}
}

// Reopen is the person who wants to answer a hole again, whoever closed it. A
// question that is open now comes after that.
func (g *Grill) Reopen(n int) string {
	h := g.Hole(n)
	if h == nil || h.State == Open || g.Phase == Reading {
		return ""
	}
	h.open()
	g.Phase, g.Asked, g.Clash = Asking, 0, nil
	return fmt.Sprintf("I want to answer hole %d again. Ask me about it now.", n)
}

// ExplainIt wants the same question in simpler words.
func (g *Grill) ExplainIt() string {
	h := g.Hole(g.Asked)
	if h == nil {
		return ""
	}
	g.Asked, h.Explain = 0, true
	return fmt.Sprintf("Hole %d: explain it in simpler words, with an example. Then ask me again.", h.N)
}

// KnowThis says that the project answers it, or that it was asked before.
func (g *Grill) KnowThis() string {
	h := g.Hole(g.Asked)
	if h == nil {
		return ""
	}
	g.Asked, h.LookUp = 0, true
	return fmt.Sprintf("Hole %d: you should know this. Look it up, or drop it.", h.N)
}

// Holds says which of two answers that clash stays. The other hole is open again.
func (g *Grill) Holds(first bool) string {
	c := g.Clash
	if c == nil {
		return ""
	}
	stays, goes := c.One, c.Other
	if !first {
		stays, goes = goes, stays
	}
	g.Hole(goes).open()
	g.Clash = nil
	return fmt.Sprintf("My answer to hole %d holds. Hole %d is open again.", stays, goes)
}

// Stop ends the questions. What is open stays open, and the sheet says so.
func (g *Grill) Stop() { g.Phase, g.Asked, g.Clash, g.Reader = Ready, 0, nil, 0 }

// GoOn goes back to the questions. read asks for one more second read at the
// end.
func (g *Grill) GoOn(read bool) {
	g.Phase, g.Reader = Asking, 0
	g.Again = g.Again || read
}

// NotRead notes that the second read came to nothing. The sheet is there without
// it.
func (g *Grill) NotRead() {
	if g.Phase == Reading {
		g.Phase, g.Reader = Ready, 0
		if g.Read.By == "" {
			g.Read.Tried = true
		}
	}
}
