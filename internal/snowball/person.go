package snowball

import (
	"fmt"
	"slices"
	"strings"
)

// This file has what the person can do. Those that return a string give what the
// agent is told, in Border-line's words and the person's own. What an agent wrote
// is not in it: that comes with Brief.

// Take makes layers of one or two of the offers, by their places from 1 on. its is
// for the person who left the pick to the agent.
func (s *Snowball) Take(its bool, places ...int) string {
	var names []string
	var took []int
	for _, i := range places {
		if i < 1 || i > len(s.Offers) || slices.Contains(took, s.Offers[i-1]) {
			return ""
		}
		took = append(took, s.Offers[i-1])
		names = append(names, fmt.Sprint(i))
	}
	if len(took) == 0 {
		return ""
	}
	round := s.Ball().Round
	for _, n := range took {
		x := s.Find(n)
		x.Its = its
		for _, off := range x.Takes {
			s.drop(off) // it can be gone already
		}
	}
	for _, n := range took {
		s.stick(n)
	}
	s.next()
	switch {
	case its:
		return fmt.Sprintf("Round %d: you pick. Offer %s sticks, and is marked as an agent's own pick.", round, names[0])
	case len(names) == 1:
		return fmt.Sprintf("Round %d: offer %s sticks.", round, names[0])
	}
	return fmt.Sprintf("Round %d: offers %s stick together.", round, strings.Join(names, " and "))
}

// YouPick takes what the agent would take.
func (s *Snowball) YouPick() string { return s.Take(true, s.Pick) }

// Say makes a layer of the person's own words. They stay as they were said.
func (s *Snowball) Say(words string) string {
	words = strings.TrimSpace(words)
	if words == "" || len(s.Offers) == 0 {
		return words
	}
	round := s.Ball().Round
	n := s.add(Snow{Kind: Own, Text: words, Round: round, State: Stuck})
	s.stick(n)
	s.next()
	s.Typed = n
	return fmt.Sprintf("Round %d, in my own words: %s", round, words)
}

// stick makes the snow a layer.
func (s *Snowball) stick(n int) {
	if b := s.Ball(); !slices.Contains(b.Layers, n) {
		b.Layers = append(slices.Clone(b.Layers), n)
	}
	s.Find(n).State = Stuck
}

// next ends the round that is open.
func (s *Snowball) next() {
	s.clear(Left)
	b := s.Ball()
	s.past()
	b.Round++
	s.Check = (b.Round-1)%every == 0
}

// past keeps the ball as it is now, to go back to.
func (s *Snowball) past() {
	b := s.Ball()
	b.Was = append(slices.Clone(b.Was), Past{Round: b.Round, Sentence: b.Sentence, Layers: slices.Clone(b.Layers)})
}

// clear puts what is still offered on the pile.
func (s *Snowball) clear(to State) {
	for _, n := range s.Offers {
		if x := s.Find(n); x.State == Offered {
			x.State = to
		}
	}
	s.Offers, s.Pick, s.Typed = nil, 0, 0
}

// None refuses all three. They go along as "not these" from now on.
func (s *Snowball) None() string {
	s.clear(Refused)
	return fmt.Sprintf("Round %d: none of them. Try again with three new ones.", s.Ball().Round)
}

// More wants three new ones like this one.
func (s *Snowball) More(place int) string {
	if place < 1 || place > len(s.Offers) {
		return ""
	}
	n := s.Offers[place-1]
	s.clear(Left)
	s.Like = n
	return fmt.Sprintf("Round %d: more like offer %d.", s.Ball().Round, place)
}

// Fresh has another tool bring the round.
func (s *Snowball) Fresh() {
	s.clear(Left)
	s.Phase, s.Like = Visiting, 0
}

// NotFresh notes that nothing came of that. The first agent goes on.
func (s *Snowball) NotFresh() string {
	s.Phase, s.Visitor = Rolling, 0
	return "The fresh snow did not come. Go on with the next round."
}

// drop takes a layer off the ball that rolls.
func (s *Snowball) drop(n int) bool {
	b := s.Ball()
	if !slices.Contains(b.Layers, n) {
		return false
	}
	b.Layers = slices.DeleteFunc(slices.Clone(b.Layers), func(x int) bool { return x == n })
	if !s.on(n) {
		s.Find(n).State = Off
	}
	return true
}

// Knock takes a layer off. It goes to the pile. told is for the agent, or "" if it
// hears of it with the next round anyway.
func (s *Snowball) Knock(n int) (told string, ok bool) {
	if !s.drop(n) {
		return "", false
	}
	if s.Typed == n {
		s.Typed = 0
	}
	return s.changed(fmt.Sprintf("I knocked layer %d off.", n)), true
}

// Back brings something from the pile to the ball.
func (s *Snowball) Back(n int) (told string, ok bool) {
	if s.Find(n) == nil || s.on(n) || slices.Contains(s.Offers, n) {
		return "", false
	}
	s.stick(n)
	return s.changed(fmt.Sprintf("I put number %d from the pile onto the ball.", n)), true
}

// changed is what a change of the ball leads to. What waits for the person stays
// open. A page is written again.
func (s *Snowball) changed(what string) string {
	s.Halves = nil // they were made for another ball
	s.Ball().Old = true
	s.past()
	switch {
	case s.TooBig != "":
		s.TooBig = ""
		return what + " Go on with the next round."
	case s.Phase == Ready, s.Phase == Paging:
		s.Phase, s.Ball().Page = Paging, nil
		return what + " Write the page again."
	case s.Phase == Halving:
		return what + " Say again how the ball could be split."
	}
	return ""
}

// Earlier goes back to a ball as it was, by its place in Was. What came after goes to
// the pile.
func (s *Snowball) Earlier(i int) string {
	b := s.Ball()
	if i < 0 || i >= len(b.Was) || s.Phase == Visiting {
		return ""
	}
	to := b.Was[i]
	for _, n := range b.Layers {
		if !slices.Contains(to.Layers, n) {
			s.drop(n)
		}
	}
	b.Layers, b.Sentence, b.Page = slices.Clone(to.Layers), to.Sentence, nil
	for _, n := range b.Layers {
		s.Find(n).State = Stuck
	}
	s.clear(Left)
	s.past()
	s.Phase, s.Check, s.TooBig, s.Halves, s.Like = Rolling, false, "", nil, 0
	return fmt.Sprintf("I go back to the ball as it was after round %d. Go on from there.", to.Round)
}

// CanSplit reports whether the ball can become two.
func (s *Snowball) CanSplit() bool {
	return len(s.Balls) == 1 && len(s.Ball().Layers) > 1 && s.Phase != Visiting
}

// Split has the agent say how the ball could become two.
func (s *Snowball) Split() string {
	if !s.CanSplit() {
		return ""
	}
	s.clear(Left)
	s.Phase, s.Check, s.TooBig, s.Ball().Page = Halving, false, "", nil
	return "Split the ball into two. Say how with split_ball."
}

// Roll says which half goes on, from 1 on. The other one rests, and nothing of
// it is lost. 0 leaves the ball as it is.
func (s *Snowball) Roll(half int) string {
	h := s.Halves
	s.Halves, s.Phase = nil, Rolling
	if half < 1 || half > len(h) {
		return "I don't split it. Go on with the next round."
	}
	b := *s.Ball()
	s.Balls = nil
	for _, x := range h {
		s.Balls = append(s.Balls, Ball{Sentence: x.Sentence, Layers: x.Layers, Round: b.Round, Was: slices.Clone(b.Was)})
	}
	for s.At = range s.Balls {
		s.past()
	}
	s.At = half - 1
	return fmt.Sprintf("We go on with half %d. Next round.", half)
}

// Swap rolls the ball that rested.
func (s *Snowball) Swap() string {
	if s.Other() == nil || s.Phase == Visiting {
		return ""
	}
	s.clear(Left)
	s.At = 1 - s.At
	s.Phase, s.Check, s.TooBig, s.Like = Rolling, false, "", 0
	if s.Ball().Page != nil {
		s.Phase = Ready
		return ""
	}
	return "I go on with the other ball now. Next round."
}

// Yes answers the short question.
func (s *Snowball) Yes() string {
	s.Check = false
	return "Yes, this is still the idea that I want. Next round."
}

// KeepWhole answers that it is too big for one sentence.
func (s *Snowball) KeepWhole() string {
	s.TooBig, s.Ball().Whole = "", true
	return "I keep the ball whole. The sentence can be longer. Go on with the next round."
}

// Stop ends the rolling. The page comes next.
func (s *Snowball) Stop() string {
	s.clear(Left)
	s.Phase, s.Check, s.TooBig, s.Halves, s.Visitor, s.Like = Paging, false, "", nil, 0, 0
	return "Stop rolling. Make the page."
}

// GoOn rolls on after the page. The page is written anew at the next stop.
func (s *Snowball) GoOn() string {
	s.Phase = Rolling
	s.Ball().Page = nil
	return "Keep rolling. Next round."
}
