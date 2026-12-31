package casefile

import "math/bits"

// Search finds the first version with the bug. Versions are counted from the newest,
// 0, back to the oldest, Of-1. It goes back in steps that double, because the newest
// ones are the most likely to run at all, and then halves what is between.
type Search struct {
	Of   int
	bad  int // the oldest one that is known to have it, -1 before the first
	good int // the newest one known without it, or -1
	wall int // the newest one that did not run, while there is no good one, or -1
	skip map[int]bool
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
	return &Search{Of: of, bad: -1, good: -1, wall: -1, skip: map[int]bool{}}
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
		far = s.wall
	}
	if far < 0 {
		n = min(max(1, 2*s.bad), s.Of-1)
		return n, n > s.bad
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
		if s.skip[n] = true; s.good < 0 {
			s.wall = n
		}
	}
}

// Ended is what a search came to.
type Ended int

const (
	NoSearch Ended = iota // not even the newest version shows it
	First                 // At is the first with the bug, After the one before it
	Between               // the same, but those between the two don't run
	Always                // At is the oldest one that runs, and it has the bug
)

// End says what came of it.
func (s *Search) End() (how Ended, at, after int) {
	switch {
	case s.bad < 0:
		return NoSearch, 0, 0
	case s.good < 0:
		return Always, s.bad, -1
	case s.good == s.bad+1:
		return First, s.bad, s.good
	}
	return Between, s.bad, s.good
}
