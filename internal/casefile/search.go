package casefile

import "math/bits"

// Search finds the first version with the bug. Versions are counted from the newest,
// 0, back to the oldest, Of-1. It goes back in steps that double, because the newest
// ones are the most likely to run at all, and then halves what is between.
type Search struct {
	Of   int
	bad  int          // the oldest one that is known to have it, -1 before the first
	good int          // the newest one known without it, or -1
	skip map[int]bool // those that did not run
	runs int
}

// Found is what one version did.
type Found int

const (
	Good Found = iota // the bug is not there
	Bad
	Skipped // the test does not run there
)

// NewSearch is one through this many versions.
func NewSearch(of int) *Search {
	return &Search{Of: of, bad: -1, good: -1, skip: map[int]bool{}}
}

// Most is about how many versions it looks at.
func (s *Search) Most() int { return min(s.Of, 2*bits.Len(uint(s.Of))) }

// Next is the version to look at now. ok is false when there is nothing more to learn.
func (s *Search) Next() (n int, ok bool) {
	switch {
	case s.bad < 0:
		return 0, s.runs == 0
	case s.runs > 2*s.Most()+4: // so many don't run that it would take for ever
		return 0, false
	}
	far := s.good
	if far < 0 {
		// One that doesn't run says nothing about those behind it.
		back := s.bad
		for n := range s.skip {
			back = max(back, n)
		}
		if back < s.Of-1 {
			return min(max(1, 2*back), s.Of-1), true
		}
		if far = s.wall(); far < 0 {
			return 0, false
		}
	}
	mid := (s.bad + far) / 2
	for d := 0; mid-d > s.bad || mid+d < far; d++ {
		for _, n := range []int{mid - d, mid + d} {
			if n > s.bad && n < far && !s.skip[n] {
				return n, true
			}
		}
	}
	return 0, false
}

// Saw notes what a version did.
func (s *Search) Saw(n int, f Found) {
	s.runs++
	switch f {
	case Bad:
		s.bad = n
	case Good:
		s.good = n
	default:
		s.skip[n] = true
	}
}

// wall is the newest one behind the bad ones that did not run, or -1.
func (s *Search) wall() int {
	wall := -1
	for n := range s.skip {
		if n > s.bad && (wall < 0 || n < wall) {
			wall = n
		}
	}
	return wall
}

// Ended is what a search came to.
type Ended int

const (
	NoSearch Ended = iota // not even the newest version shows it
	First                 // At is the first with the bug, After the one before it
	Between               // the same, but those between the two don't run
	Always                // At is the oldest one that runs, and it has the bug
	Unknown               // too few of them run to say
)

// End says what came of it.
func (s *Search) End() (how Ended, at, after int) {
	switch {
	case s.bad < 0:
		return NoSearch, 0, 0
	case s.good == s.bad+1:
		return First, s.bad, s.good
	case s.good < 0 && s.bad == s.Of-1:
		return Always, s.bad, -1
	}
	end := s.good
	if end < 0 {
		end = s.Of
	}
	for n := s.bad + 1; n < end; n++ {
		if !s.skip[n] {
			return Unknown, s.bad, s.good
		}
	}
	switch {
	case s.good >= 0:
		return Between, s.bad, s.good
	case s.bad == 0: // nothing older was tested at all
		return Unknown, 0, -1
	}
	return Always, s.bad, -1
}
