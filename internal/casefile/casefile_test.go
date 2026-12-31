package casefile

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/check"
)

func opened() *Case {
	c := New("the sum is wrong", "t1")
	c.Step = Looking
	return c
}

func seen() Seen { return Seen{What: "Check 1 passed 1 of 1"} }

func TestNoCardWithoutAReceipt(t *testing.T) {
	c := opened()
	if _, err := c.Pin(Clue{Text: "I am sure it is the cache"}); err == nil {
		t.Error("a card without a receipt")
	}
	if _, err := c.Pin(Clue{Text: strings.Repeat("x", 300), Seen: seen()}); err == nil {
		t.Error("a card that is a letter")
	}
	if _, err := New("x", "t1").Pin(Clue{Text: "x", Seen: seen()}); err == nil {
		t.Error("a card before the person has opened the case")
	}
}

// What was ruled out or turned out wrong stays on the board, with the reason.
func TestCrossedOut(t *testing.T) {
	c := opened()
	n, err := c.Suspect("the cache")
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if again, _ := c.Suspect("The  cache"); again != 1 {
		t.Error("the same suspect twice")
	}
	if c.RuleOut(1, "it is off") == nil {
		t.Error("ruled out without a clue")
	}
	k, err := c.Pin(Clue{Text: "fails without it too", Suspect: 1, Against: true, Seen: seen()})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.RuleOut(1, "it is off in the test"); err != nil {
		t.Error(err)
	}
	if err := c.CrossClue(k, "the wrong file"); err != nil {
		t.Error(err)
	}
	if len(c.Suspects) != 1 || len(c.Clues) != 1 || c.Standing() != 0 || c.Clues[0].Out == "" || c.Suspects[0].Out == "" {
		t.Errorf("%+v", c)
	}
}

func TestOnlyThreeProofsArePROVEN(t *testing.T) {
	c := opened()
	c.Shown(Test{Failed: 7, Runs: 7}, "7 of 7")
	c.Gone(Cause{Where: "a:1"}, "x")
	if c.Step != Looking || c.Stamp() != "OPEN" {
		t.Errorf("two proofs: %s, %s", c.Step, c.Stamp())
	}
	c.Since("no history", true)
	if c.Step != Asking || c.Stamp() != "STRONG SUSPICION" || c.Proven() {
		t.Errorf("without the second: %s, %s", c.Step, c.Stamp())
	}
	c.Step = Looking
	c.Since("in abc", false)
	if c.Step != Asking || c.Stamp() != "PROVEN" {
		t.Errorf("all three: %s, %s", c.Step, c.Stamp())
	}
	c.KeepLooking()
	if c.Proven() || c.Cause != nil || !c.Began.Done {
		t.Errorf("after keep looking: %+v", c)
	}
	c.Shown(Test{}, "another test")
	if c.Began.Done {
		t.Error("a proof of the old test counts for the new one")
	}
}

func TestJudge(t *testing.T) {
	ok, bug, other := check.Run{}, check.Run{Exit: 1, Found: true}, check.Run{Exit: 2}
	for want, runs := range map[Verdict][][]check.Run{
		NotSeen: {{ok, ok}},
		Every:   {{bug, bug}},
		Some:    {{ok, bug}},
		Mixed:   {{bug, other}, {other, other}, {ok, other}, {{Exit: 1, Found: true}, {Exit: 3, Found: true}}},
	} {
		for _, r := range runs {
			if got := Judge(check.Receipt{Shows: "want 4", Asked: 2, Runs: r}); got != want {
				t.Errorf("%+v: %d, not %d", r, got, want)
			}
		}
	}
	if Judge(check.Receipt{Asked: 3, Runs: []check.Run{bug}, Cut: "stopped"}) != Mixed {
		t.Error("runs that were stopped count")
	}
	if n := (&Test{Failed: 4, Runs: 20}).Need(7); n != 21 {
		t.Errorf("%d runs for 4 of 20", n)
	}
	if n := (&Test{Failed: 7, Runs: 7}).Need(7); n != 7 {
		t.Errorf("%d runs for 7 of 7", n)
	}
}

// It finds the first bad version, whatever number of versions there are and
// wherever it is, and never says more than it saw.
func TestSearch(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		of := 1 + rnd.IntN(200)
		first := rnd.IntN(of) // the oldest one with the bug
		broken := map[int]bool{}
		if rnd.IntN(2) == 0 {
			for i := 1; i < of; i++ {
				broken[i] = rnd.IntN(5) == 0
			}
		}
		s, saw := NewSearch(of), map[int]Found{}
		for n, ok := s.Next(); ok; n, ok = s.Next() {
			if _, twice := saw[n]; twice || n < 0 || n >= of {
				t.Fatalf("of %d: looked at %d twice or outside", of, n)
			}
			f := Good
			if broken[n] {
				f = Skipped
			} else if n <= first {
				f = Bad
			}
			saw[n] = f
			s.Saw(n, f)
		}
		how, at, after := s.End()
		if saw[at] != Bad || at > first {
			t.Fatalf("of %d, first %d: %d at %d", of, first, how, at)
		}
		switch how {
		case First:
			if at != first || saw[after] != Good {
				t.Fatalf("of %d: first %d, not %d", of, at, first)
			}
		case Between:
			if saw[after] != Good || after <= first {
				t.Fatalf("of %d: between %d and %d", of, at, after)
			}
		case Always:
			if len(broken) == 0 && first != of-1 {
				t.Fatalf("of %d: always, but first is %d", of, first)
			}
		default:
			t.Fatal("no search")
		}
		if len(broken) == 0 && len(saw) > s.Most()+1 {
			t.Fatalf("of %d: looked at %d, and said %d", of, len(saw), s.Most())
		}
	}
	s := NewSearch(5)
	s.Next()
	s.Saw(0, Skipped)
	if _, ok := s.Next(); ok {
		t.Error("it goes on although the newest one does not show the bug")
	}
	if how, _, _ := s.End(); how != NoSearch {
		t.Error(how)
	}
}
