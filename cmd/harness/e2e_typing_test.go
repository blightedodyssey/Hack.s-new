package main

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Everything that could put something into a tool's own CLI. The stand-in for
// Antigravity writes down each byte it gets.

const allThree = "tiles = [\"claude\", \"chatgpt\", \"antigravity\"]\n"

// leave quits. A CLI that drew something a moment ago counts as working, and
// then harness asks first.
func (s screen) leave() {
	s.w.t.Helper()
	s.leader("q")
	asks := func() bool { return strings.Contains(s.Text(), "Stop and quit") }
	until(s.w.t, "the end", func() bool { return s.T.Exited() || asks() })
	if asks() {
		s.Press("2")
	}
	s.ended()
}

// The tile of a CLI can have the focus while a message goes to everyone. Then
// the keys belong to the prompt.
func TestAllFromAFocusedCLI(t *testing.T) {
	w := newWorld(t).project().config(allThree)
	s := w.open(200, 50)
	s.wait("Antigravity CLI (stand-in)", "ready")
	s.leader("3")
	s.wait("You are typing in the tile")
	s.leader("a")
	s.wait("All ›")
	s.Type("a messagge")
	s.Press("backspace", "backspace", "e", "up", "down", "home", "end", "pgup", "pgdown")
	s.Paste(" for everyone")
	s.Press("enter")
	until(t, "both built-in agents to answer", func() bool { return strings.Count(s.Text(), "You said: a message for everyone") == 2 })
	if c := w.copied(); c != "a message for everyone" {
		t.Errorf("the clipboard holds %q", c)
	}
	if k := w.sent("agy.keys"); k != "" {
		t.Fatalf("Antigravity got %q, which was typed for everyone", k)
	}
	s.wait("You are typing in the tile")
	s.Type("x")
	until(t, "the key to arrive", func() bool { return w.sent("agy.keys") != "" })
	s.leave()
	w.noneLeft()
	// Closing a tile must not type anything either, such as "/quit".
	if k := w.sent("agy.keys"); k != "x" {
		t.Errorf("Antigravity got %q, but the person only typed x", k)
	}
}

func TestTheMouseReachesOnlyTheFocusedCLI(t *testing.T) {
	w := newWorld(t).project().config(allThree)
	s := w.open(200, 50)
	s.wait("Antigravity CLI (stand-in)", "ready")
	s.leader("3")
	s.wait("You are typing in the tile")
	s.say("mouse")
	s.wait("You said: mouse")
	x, y, ok := s.Find("You said: mouse")
	if !ok {
		t.Fatal(s.Text())
	}
	typed := "mouse\r"
	s.leader("1")
	s.wait("Claude ›")
	s.Wheel(x, y, true)
	s.Wheel(x, y, false)
	s.Click(x, y) // chooses the tile, and does nothing in it
	s.wait("You are typing in the tile")
	s.Click(x, y)
	// The first thing that arrives is this second press, so not even the
	// release of the first one did.
	press := regexp.MustCompile(`\x1b\[<0;\d+;\d+M`)
	until(t, "the click to arrive", func() bool { return press.MatchString(w.sent("agy.keys")) })
	if k := w.sent("agy.keys"); !strings.HasPrefix(k, typed) || press.FindStringIndex(k)[0] != len(typed) {
		t.Errorf("without the focus, Antigravity got %q", k)
	}
	s.Wheel(x, y, true)
	until(t, "the wheel to arrive", func() bool { return strings.Contains(w.sent("agy.keys"), "\x1b[<64;") })
	s.leave()
}

// A CLI that is not told its size draws past the edge of its tile.
func TestACLIKnowsItsSize(t *testing.T) {
	w := newWorld(t).project().config(allThree)
	s := w.open(200, 50)
	size := func() (cols, rows int) {
		m := regexp.MustCompile(`Antigravity CLI \(stand-in\) (\d+)x(\d+)`).FindStringSubmatch(s.Text())
		if m == nil {
			return 0, 0
		}
		cols, _ = strconv.Atoi(m[1])
		rows, _ = strconv.Atoi(m[2])
		return cols, rows
	}
	until(t, "the CLI", func() bool { c, _ := size(); return c > 0 })
	c0, r0 := size()
	if c0 < 50 || c0 > 200/3 || r0 < 25 || r0 > 50 {
		t.Errorf("a third of a window of 200x50 has %dx%d", c0, r0)
	}
	s.Resize(260, 60)
	until(t, "the CLI to grow", func() bool { c, r := size(); return c > c0 && r > r0 })
	s.leader("3")
	s.leader("z")
	until(t, "the CLI to fill the window", func() bool { c, _ := size(); return c > 200 })
	s.leader("z")
	s.Resize(200, 50)
	until(t, "the CLI to have its first size again", func() bool { c, r := size(); return c == c0 && r == r0 })
	if k := w.sent("agy.keys"); k != "" {
		t.Errorf("a new size sent %q", k)
	}
	s.quit()
}
