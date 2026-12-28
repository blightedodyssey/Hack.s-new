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
	yes := func() Refusal { return g.Enter(at(3*time.Hour), at(time.Minute), Yes) }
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
	if !g.Seen() || yes() != Fine || g.Enter(at(3*time.Hour), at(time.Minute), Session) != Fine {
		t.Fatal("all of it was shown")
	}
	// Another width makes other rows, also when it makes as many.
	other := g
	other.Shown(at(4), 41, 30, 20, 30)
	if other.Seen() {
		t.Fatal("rows of another width count as shown")
	}
	g.Shown(at(4), 30, 40, 30, 40)
	if g.Seen() || g.Enter(at(3*time.Hour), at(time.Minute), Session) != Unread {
		t.Fatal("the rows are new, and most of them were not shown")
	}
	if g.Enter(at(3*time.Hour), at(time.Minute), No) != Fine {
		t.Fatal("a no does not need all of it")
	}
}

func TestNothingShownIsNotSeen(t *testing.T) {
	var g Gate
	g.Shown(at(0), 40, 3, 0, 0) // no room for a single row
	if g.Seen() || g.Enter(at(3*time.Hour), at(time.Minute), Yes) != Early {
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
	choose := func(rows int) Refusal { return g.Choose(at(time.Minute), rows) }
	if choose(0) != Early {
		t.Error("it was never on the screen")
	}
	g = Gate{}
	g.Shown(at(0), 40, 30, 0, 10)
	g.Shown(at(1), 40, 30, 20, 30)
	if choose(10) != Fine || choose(11) != Unread || choose(30) != Unread {
		t.Error("only the first ten rows can have been read")
	}
	if g.Choose(at(Pause-1), 30) != Early {
		t.Error("the text was begun within the pause")
	}
}

func TestTooEarly(t *testing.T) {
	var g Gate
	if g.Enter(at(3*time.Hour), at(time.Hour), No) != Early {
		t.Fatal("it was never on the screen")
	}
	for begun, want := range map[time.Duration]Refusal{-time.Second: Early, 0: Early, Pause - 1: Early, Pause: Fine} {
		g = Gate{}
		g.Shown(at(0), 40, 1, 0, 1)
		for range 3 { // Enter again does not help
			if got := g.Enter(at(3*time.Hour), at(begun), Yes); got != want {
				t.Fatalf("begun after %v: %v, want %v", begun, got, want)
			}
		}
	}
}

// A long text from before the question need not be typed again, but Enter alone
// is not enough.
func TestWords(t *testing.T) {
	var g Gate
	g.Shown(at(0), 40, 2, 0, 1)
	words := func(now, edited time.Duration, rows int) Refusal { return g.Words(at(now), at(-1), at(edited), rows) }
	if words(time.Hour, time.Minute, 1) != Early || words(2*time.Hour, time.Minute, 1) != Early || words(3*time.Hour, 2*time.Hour, 1) != Early {
		t.Error("nobody was told, or nothing changed since")
	}
	if words(4*time.Hour, 3*time.Hour+Pause-1, 1) != Early || words(5*time.Hour, 4*time.Hour+Pause, 1) != Fine {
		t.Error("it counts when it was changed a pause after the person was told")
	}
	if g.Words(at(time.Hour), at(Pause), at(Pause), 2) != Unread {
		t.Error("the second row was not shown")
	}
}

// Going to another tile and back begins the pause again, but not the reading.
func TestAway(t *testing.T) {
	var g Gate
	g.Shown(at(0), 40, 2, 0, 2)
	g.Away()
	if g.Enter(at(3*time.Hour), at(time.Minute), Yes) != Early {
		t.Fatal("it is not in front of the person")
	}
	g.Shown(at(time.Hour), 40, 2, 0, 2)
	if g.Enter(at(3*time.Hour), at(time.Minute), Yes) != Early {
		t.Fatal("it only just came back")
	}
	if !g.Seen() {
		t.Error("it was read before")
	}
}

// The pause begins with the first row on the screen.
func TestPauseBeginsWithARow(t *testing.T) {
	var g Gate
	g.Shown(at(0), 40, 1, 0, 0)
	g.Shown(at(time.Hour), 40, 1, 0, 1)
	if g.Enter(at(2*time.Hour), at(time.Hour-1), Yes) != Early {
		t.Error("it was typed when no row was there")
	}
}

// A no from before the question needs only another Enter after a pause.
func TestEarlyNo(t *testing.T) {
	var g Gate
	g.Shown(at(0), 40, 1, 0, 1)
	for _, x := range []struct {
		now  time.Duration
		want Refusal
	}{{0, Early}, {Pause - 1, Early}, {2 * Pause, Fine}} {
		if got := g.Enter(at(x.now), at(-1), No); got != x.want {
			t.Errorf("after %v: %v, want %v", x.now, got, x.want)
		}
	}
}
