package answer

import (
	"slices"
	"testing"
	"time"
)

func TestRead(t *testing.T) {
	for text, want := range map[string]Answer{
		"y": Yes, "Y": Yes, " y ": Yes, "yes": Yes, "n": No, "No": No, "s": Session,
		"": None, "ye": None, "yy": None, "y s": None, "stop": None, "stop, do not delete anything": None,
		"yesterday": None, "yes please": None, "no wait": None, "session": None, "1": None,
	} {
		if got := Read(text); got != want {
			t.Errorf("%q is %d, want %d", text, got, want)
		}
	}
}

func TestPick(t *testing.T) {
	for _, c := range []struct {
		text    string
		choices int
		many    bool
		want    []int
	}{
		{"2", 3, false, []int{1}},
		{" 2 ", 3, false, []int{1}},
		{"12", 12, false, []int{11}},
		{"4", 3, false, nil},
		{"0", 3, false, nil},
		{"-1", 3, false, nil},
		{"+1", 3, false, nil},
		{"01", 3, false, nil},
		{"1 2", 3, false, nil},
		{"2 shades of clay please", 3, false, nil},
		{"", 3, false, nil},
		{"1", 0, false, nil},
		{"1 3", 3, true, []int{0, 2}},
		{"31", 3, true, []int{0, 2}},
		{"3, 1,1", 3, true, []int{0, 2}},
		{"1 4", 3, true, nil},
		{"1 and 3", 3, true, nil},
		{"12", 12, true, []int{11}},
		{"1 2", 12, true, []int{0, 1}},
		{"", 3, true, nil},
		{"   ", 3, true, nil},
	} {
		if got := Pick(c.text, c.choices, c.many); !slices.Equal(got, c.want) {
			t.Errorf("%q of %d, many %v: %v, want %v", c.text, c.choices, c.many, got, c.want)
		}
	}
}

var start = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return start.Add(d) }

// Every row must have been on the screen, without a gap, before a yes counts.
func TestEveryRowMustBeSeen(t *testing.T) {
	var g Gate
	yes := func() Refusal { return g.Enter(at(time.Hour), at(time.Minute), Yes) }
	g.Shown(at(0), 40, 30, 0, 10)
	if g.Seen() || g.Unseen() != 20 || yes() != Unread {
		t.Fatal("two thirds were never shown")
	}
	g.Shown(at(1), 40, 30, 20, 30) // the end, but not the middle
	if g.Seen() || yes() != Unread {
		t.Fatal("the middle was never shown")
	}
	g.Shown(at(2), 40, 30, 10, 20)
	if g.Seen() || g.Unseen() != 10 {
		t.Fatal("the end does not count when it was shown before the middle")
	}
	g.Shown(at(3), 40, 30, 20, 30)
	if !g.Seen() || yes() != Fine || g.Enter(at(time.Hour), at(time.Minute), Session) != Fine {
		t.Fatal("all of it was shown")
	}
	// Another width makes other rows, also when it makes as many.
	other := g
	other.Shown(at(4), 41, 30, 20, 30)
	if other.Seen() {
		t.Fatal("rows of another width count as shown")
	}
	g.Shown(at(4), 30, 40, 30, 40)
	if g.Seen() || g.Enter(at(time.Hour), at(time.Minute), Session) != Unread {
		t.Fatal("the rows are new, and most of them were not shown")
	}
	if g.Enter(at(time.Hour), at(time.Minute), No) != Fine {
		t.Fatal("a no does not need all of it")
	}
}

func TestNothingShownIsNotSeen(t *testing.T) {
	var g Gate
	g.Shown(at(0), 40, 3, 0, 0) // no room for a single row
	if g.Seen() || g.Enter(at(time.Hour), at(time.Minute), Yes) != Unread {
		t.Error("nothing of it was on the screen")
	}
	g = Gate{}
	g.Shown(at(0), 40, 0, 0, 0)
	if g.Seen() {
		t.Error("an empty question can't have been read")
	}
}

// An option can be taken when its rows were on the screen. Those below it don't
// matter.
func TestChoose(t *testing.T) {
	var g Gate
	choose := func(rows int) Refusal { return g.Choose(at(time.Hour), at(time.Minute), rows) }
	if choose(0) != Early {
		t.Error("it was never on the screen")
	}
	g = Gate{}
	g.Shown(at(0), 40, 30, 0, 10)
	g.Shown(at(1), 40, 30, 20, 30)
	if choose(10) != Fine || choose(11) != Unread || choose(30) != Unread {
		t.Error("only the first ten rows can have been read")
	}
	if g.Choose(at(Pause-1), at(Pause-1), 30) != Early {
		t.Error("the text was begun within the pause")
	}
}

func TestTooEarly(t *testing.T) {
	var g Gate
	if g.Enter(at(time.Hour), at(time.Hour), No) != Early {
		t.Fatal("it was never on the screen")
	}
	g = Gate{}
	g.Shown(at(0), 40, 1, 0, 1)
	if g.Settled(at(Pause-1)) || !g.Settled(at(Pause)) {
		t.Error("the pause is wrong")
	}
	if g.Enter(at(time.Hour), at(-time.Second), Yes) != Early {
		t.Fatal("the text was begun before the question came")
	}
	// Enter again right away, or held down, does not help.
	for i := range 20 {
		if g.Enter(at(time.Hour+time.Duration(i+1)*(Pause-1)), at(-time.Second), Yes) != Early {
			t.Fatal("a key that repeats approved it")
		}
	}
	if g.Enter(at(2*time.Hour), at(-time.Second), Yes) != Fine {
		t.Fatal("after a warning and a pause, Enter means it")
	}

	g = Gate{}
	g.Shown(at(0), 40, 1, 0, 1)
	if g.Enter(at(Pause), at(Pause-1), Yes) != Early {
		t.Fatal("the text was begun within the pause")
	}
	g = Gate{}
	g.Shown(at(0), 40, 1, 0, 1)
	if g.Enter(at(Pause), at(Pause), Yes) != Fine {
		t.Fatal("it was begun after the pause")
	}
}

// Going to another tile and back begins the pause again, but not the reading.
func TestAway(t *testing.T) {
	var g Gate
	g.Shown(at(0), 40, 2, 0, 2)
	g.Away()
	if g.Enter(at(time.Hour), at(time.Minute), Yes) != Early {
		t.Fatal("it is not in front of the person")
	}
	g.Away() // forgets the warning too
	g.Shown(at(time.Hour), 40, 2, 0, 2)
	if g.Enter(at(time.Hour+1), at(time.Minute), Yes) != Early {
		t.Fatal("it only just came back")
	}
	if !g.Seen() {
		t.Error("it was read before")
	}
}
