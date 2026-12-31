package snowball

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file has what the agents can do. Each call does all that it was asked for,
// or nothing.

// Offer is one way to go on, as an agent gives it.
type Offer struct {
	Text  string `json:"text"`
	About string `json:"about"`
	Takes []int  `json:"takes_off"`
}

// Round is what an agent offers at once.
type Round struct {
	Sentence string `json:"sentence"`
	Useful   Offer  `json:"useful"`
	Stranger Offer  `json:"stranger"`
	Simpler  Offer  `json:"simpler"`
	Pick     int    `json:"pick"`
	NoLayer  bool   `json:"their_words_are_no_layer"`
}

var errWaits = errors.New("The person has a question open already, and gets one at a time. End your turn. The answer comes to you.")

// waits says why the agent can't go on now.
func (s *Snowball) waits() error {
	switch {
	case s.Phase == Visiting:
		return errors.New("Another tool brings the next round. End your turn.")
	case len(s.Offers) > 0 || s.Check || s.TooBig != "" || len(s.Halves) > 0:
		return errWaits
	}
	return nil
}

// NewRound puts three offers before the person. by is the name of the agent.
// words is what the person typed, if the agent says that it was no layer.
func (s *Snowball) NewRound(by string, r Round) (words string, err error) {
	if err := s.waits(); err != nil {
		return "", err
	}
	switch s.Phase {
	case Halving:
		return "", errors.New("The person wants the ball split. Use split_ball.")
	case Paging, Ready:
		return "", errors.New("The person has stopped rolling and wants the page. Use make_page.")
	}
	most := maxSentence
	if s.Ball().Whole {
		most *= 2
	}
	sentence, err := line("the whole idea in one sentence", r.Sentence, most)
	if err != nil {
		if utf8.RuneCountInString(r.Sentence) > most && !s.Ball().Whole {
			err = fmt.Errorf("%w If it can't be said shorter without dropping a layer, use too_big.", err)
		}
		return "", err
	}
	if r.NoLayer && (s.Typed == 0 || !slices.Contains(s.Ball().Layers, s.Typed)) {
		return "", errors.New("The person typed nothing just now that became a layer.")
	}
	offers, err := s.read(by, r)
	if err != nil {
		return "", err
	}
	if r.NoLayer {
		x := s.Find(s.Typed)
		words = x.Text
		s.drop(x.N)
		b := s.Ball()
		b.Round = max(1, b.Round-1) // it was no round
		b.forget(x.N)
		x.State = NoPart
		for i := range offers {
			offers[i].Round = s.Ball().Round
		}
	}
	b := s.Ball()
	b.Sentence, b.Old = sentence, false
	if n := len(b.Was); n > 0 && slices.Equal(b.Was[n-1].Layers, b.Layers) {
		b.Was = slices.Clone(b.Was)
		b.Was[n-1].Sentence = sentence // only now somebody has said it
	}
	s.offer(offers, r.Pick)
	return words, nil
}

// forget takes what was never a layer out of the balls to go back to.
func (b *Ball) forget(n int) {
	var was []Past
	for _, p := range b.Was {
		p.Layers = slices.DeleteFunc(slices.Clone(p.Layers), func(x int) bool { return x == n })
		var before []int
		if len(was) > 0 {
			before = was[len(was)-1].Layers
		}
		if !slices.Equal(p.Layers, before) {
			was = append(was, p)
		}
	}
	b.Was = was
}

// Visit is the one round of another tool. It has only the ball, so the sentence
// stays as it is.
func (s *Snowball) Visit(by string, r Round) error {
	if s.Phase != Visiting {
		return errors.New("Your round is over. End your turn.")
	}
	offers, err := s.read(by, r)
	if err != nil {
		return err
	}
	s.Phase, s.Visitor = Rolling, 0
	s.offer(offers, r.Pick)
	return nil
}

func (s *Snowball) offer(list []Snow, pick int) {
	s.Offers, s.Pick, s.Like, s.Typed = nil, pick, 0, 0
	for _, x := range list {
		s.Offers = append(s.Offers, s.add(x))
	}
}

func (s *Snowball) add(x Snow) int {
	x.N = len(s.Snow) + 1
	s.Snow = append(s.Snow, x)
	return x.N
}

func (s *Snowball) read(by string, r Round) (out []Snow, err error) {
	if r.Pick < 1 || r.Pick > maxPick {
		return nil, errors.New("Say which one you would take: 1 for useful, 2 for stranger, 3 for simpler. The person only hears of it if they leave it to you.")
	}
	if len(s.Snow)+maxPick > maxSnow {
		return nil, errors.New("The pile is full. Tell the person that the ball has to stop rolling.")
	}
	for i, o := range []Offer{r.Useful, r.Stranger, r.Simpler} {
		x := Snow{Kind: kinds[i], By: by, Round: s.Ball().Round, State: Offered}
		if x.Text, err = line("the offer "+string(kinds[i])+" in a few words", o.Text, maxText); err != nil {
			return nil, err
		}
		if x.About, err = line("what "+string(kinds[i])+" means, in one line", o.About, maxAbout); err != nil {
			return nil, err
		}
		for _, n := range o.Takes {
			if x.Kind != Simpler {
				return nil, errors.New("Only the simpler offer takes layers off.")
			}
			if !slices.Contains(s.Ball().Layers, n) || slices.Contains(x.Takes, n) {
				return nil, fmt.Errorf("The ball has no layer %d.", n)
			}
			x.Takes = append(x.Takes, n)
		}
		for _, y := range out {
			if same(x.Text, y.Text) {
				return nil, fmt.Errorf("%q and %q are nearly the same. The three have to be really different.", y.Text, x.Text)
			}
		}
		for _, y := range s.Snow {
			if same(x.Text, y.Text) {
				return nil, fmt.Errorf("%q was there before, as %q. Offer something new.", x.Text, y.Text)
			}
		}
		out = append(out, x)
	}
	return out, nil
}

// same reports whether two offers have nearly the same words. It can't see
// more than that: the person says no to the rest.
func same(a, b string) bool {
	words := func(s string) map[string]bool {
		set := map[string]bool{}
		for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			set[w] = true
		}
		return set
	}
	x, y := words(a), words(b)
	both := 0
	for w := range x {
		if y[w] {
			both++
		}
	}
	return both > 0 && both*5 >= (len(x)+len(y)-both)*4 || strings.EqualFold(a, b)
}

// Big says that the ball doesn't fit into one sentence any more.
func (s *Snowball) Big(why string) (err error) {
	if err := s.waits(); err != nil {
		return err
	}
	switch {
	case s.Phase != Rolling:
		return errors.New("Not now. Do what the person asked for.")
	case s.Ball().Whole:
		return errors.New("The person knows, and keeps the ball whole. The sentence can be twice as long now. Go on.")
	case len(s.Ball().Layers) < 2:
		return errors.New("The ball has less than two layers. Say it shorter.")
	}
	why, err = line("why, in one line", why, maxAbout)
	if err != nil {
		return err
	}
	s.TooBig = why
	return nil
}

// Halve says how the ball could be split. No layer goes missing by it.
func (s *Snowball) Halve(one, other Half) (err error) {
	if err := s.waits(); err != nil {
		return err
	}
	if s.Phase != Halving {
		return errors.New("The person did not ask for a split.")
	}
	halves := []Half{one, other}
	for i := range halves {
		h := &halves[i]
		if h.Sentence, err = line("each half in one sentence", h.Sentence, maxSentence); err != nil {
			return err
		}
		if len(h.Layers) == 0 {
			return errors.New("Each of the two needs at least one layer.")
		}
		for k, n := range h.Layers {
			if !slices.Contains(s.Ball().Layers, n) || slices.Contains(h.Layers[:k], n) {
				return fmt.Errorf("The ball has no layer %d.", n)
			}
		}
	}
	for _, n := range s.Ball().Layers {
		if !slices.Contains(one.Layers, n) && !slices.Contains(other.Layers, n) {
			return fmt.Errorf("Layer %d is on neither of the two. Every layer has to be on one of them, or on both.", n)
		}
	}
	s.Halves = halves
	return nil
}

// Write takes the page.
func (s *Snowball) Write(sentence string, p Page) (err error) {
	if s.Phase != Paging && s.Phase != Ready {
		return errors.New("The person is still rolling. The page comes when they stop.")
	}
	if sentence, err = line("the whole idea in one sentence", sentence, 2*maxSentence); err != nil {
		return err
	}
	for _, x := range []struct {
		what string
		text *string
	}{
		{"who would love it, and why", &p.Who}, {"the strange part that makes it special", &p.Strange},
		{"the smallest thing to try first", &p.Smallest}, {"the biggest doubt", &p.Doubt},
	} {
		if *x.text, err = line(x.what, *x.text, maxPart); err != nil {
			return err
		}
	}
	s.Ball().Sentence, s.Ball().Page, s.Phase = sentence, &p, Ready
	return nil
}
