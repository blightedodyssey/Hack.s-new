package theme

import (
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// palettes are made up, in the order background, foreground, accent, red,
// green, yellow, blue, magenta, cyan.
var palettes = map[string]string{
	"night":       "1b1d2a c3c9e0 80a4f0 f07a8c a0cc72 deb070 80a4f0 b090e4 52a6b4",
	"day":         "f4f1ea 4a4b5c 2f6bd8 cf2f44 4b9a3c d9952b 2f6bd8 8a45e0 2a9299",
	"pale day":    "ffffff b8b8b8 ffe08a ffb0b0 b8f0b8 fff0a0 b0d0ff f0c0f0 b0f0f0",
	"gray":        "101010 a0a0a0 c8c8c8 8a8a8a 9c9c9c b4b4b4 747474 a8a8a8 c0c0c0",
	"middle gray": "777777 808080 7a7a7a 807070 708070 808070 707080 807080 708080",
	"one color":   "004030 004030 004030 004030 004030 004030 004030 004030 004030",
	"black":       "000000 ffffff ffffff ff0000 00ff00 ffff00 0000ff ff00ff 00ffff",
	"green":       "0a140c 6fd08a 6fd08a 58b070 6fd08a 86e09c 4c9c62 7cd894 62c07c",
}

func themeOf(t *testing.T, palette string) Theme {
	t.Helper()
	var b strings.Builder
	for i, c := range strings.Fields(palette) {
		fmt.Fprintf(&b, "%s = \"#%s\"\n", []string{"background", "foreground", "accent", "red", "green", "yellow", "blue", "magenta", "cyan"}[i], c)
	}
	path := filepath.Join(t.TempDir(), "colors.toml")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	th, ok := Omarchy(path)
	if !ok {
		t.Fatal("no theme")
	}
	return th
}

// Whatever the theme, and Aether can make one out of any picture, all text can
// be read on every background it is drawn on.
func TestEveryThemeCanBeRead(t *testing.T) {
	all := map[string]string{}
	for name, p := range palettes {
		all[name] = p
	}
	r := rand.New(rand.NewPCG(1, 2))
	for i := range 500 {
		var c []string
		for range 9 {
			c = append(c, fmt.Sprintf("%06x", r.IntN(1<<24)))
		}
		all[fmt.Sprint("random ", i)] = strings.Join(c, " ")
	}
	for name, p := range all {
		th := themeOf(t, p)
		on := []color.Color{th.Bg, th.BgHi}
		text := map[string]color.Color{"text": th.Text, "muted": th.Muted, "accent": th.Accent, "good": th.Good, "bad": th.Bad, "warn": th.Warn}
		for k, p := range th.Panes {
			on = append(on, p.Bg, p.BgHi)
			text[k+" text"], text[k+" muted"], text[k+" accent"], text[k+" code"] = p.Text, p.Muted, p.Accent, p.Touches[len(p.Touches)-1]
		}
		for what, c := range text {
			if w := worst(c, on); w < legible {
				t.Errorf("%s (%s): the contrast of %s is only %.2f", name, p, what, w)
			}
		}
		if e := worst(th.Edge, on); e < visible {
			t.Errorf("%s (%s): the contrast of the borders is only %.2f", name, p, e)
		}
	}
}

// A theme that leaves out some of the terminal's colors doesn't get those that
// were chosen for a dark background.
func TestMissingTerminalColors(t *testing.T) {
	for name, p := range map[string]string{"two colors": "f4f1ea 4a4b5c", "no bright ones": palettes["day"]} {
		th := themeOf(t, p)
		n := len(strings.Fields(p))
		for i, c := range th.ANSI {
			if i == 0 || n > 2 && i < 7 {
				continue // it is the background, or the theme says so itself
			}
			if n > 2 && i > 8 && i < 15 {
				if c != th.ANSI[i-8] {
					t.Errorf("%s: %d is %v and not the darker one", name, i, c)
				}
				continue
			}
			if w := contrast(c, th.Panes["antigravity"].Bg); w < legible {
				t.Errorf("%s: the contrast of %d is only %.2f", name, i, w)
			}
		}
	}
}

// Each agent has a color of its own, and none has the one for errors or for
// warnings, as long as the theme has enough colors.
func TestAgentsLookDifferent(t *testing.T) {
	for _, name := range []string{"night", "day", "black"} {
		th := themeOf(t, palettes[name])
		seen := []color.Color{th.Bad, th.Warn}
		for k, p := range th.Panes {
			if d := nearest(p.Accent, seen); d < similar {
				t.Errorf("%s: %s looks like another one (%.3f)", name, k, d)
			}
			seen = append(seen, p.Accent)
		}
	}
	// A theme whose green is its blue.
	th := themeOf(t, "1b1d2a c3c9e0 80a4f0 f07a8c 80a4f0 deb070 80a4f0 b090e4 52a6b4")
	if a, c := th.Panes["antigravity"].Accent, th.Panes["chatgpt"].Accent; a != Hex("#80a4f0") || distance(a, c) < similar {
		t.Errorf("Antigravity has %v and ChatGPT %v", a, c)
	}
}

// A theme never changes what red, yellow and green mean.
func TestWarningsKeepTheirMeaning(t *testing.T) {
	ours := Warm()
	for name, p := range palettes {
		th := themeOf(t, p)
		if name == "middle gray" { // only near black can be read on it
			continue
		}
		for what, c := range map[string][2]color.Color{"red": {th.Bad, ours.Bad}, "yellow": {th.Warn, ours.Warn}, "green": {th.Good, ours.Good}} {
			if meaning(c[0], c[1]) == c[1] && c[0] != c[1] {
				t.Errorf("%s: its %s is %v", name, what, c[0])
			}
		}
		if d := closest([]color.Color{th.Bad, th.Warn, th.Good}); d < similar {
			t.Errorf("%s: wrong, careful and fine look alike (%.3f)", name, d)
		}
	}
	// A light theme whose yellow is nearly its green.
	th := themeOf(t, "fbf1d0 3c3836 0a6b78 9d0006 79740e 8f7a10 0a6b78 8f3f71 427b58")
	if d := closest([]color.Color{th.Bad, th.Warn, th.Good}); d < similar {
		t.Errorf("wrong, careful and fine look alike (%.3f)", d)
	}
	// A theme that swapped them.
	th = themeOf(t, "1b1d2a c3c9e0 80a4f0 80a4f0 f07a8c b090e4 80a4f0 b090e4 52a6b4")
	if th.Bad != ours.Bad || th.Warn != ours.Warn || th.Good != ours.Good {
		t.Errorf("%v %v %v", th.Bad, th.Warn, th.Good)
	}
}

// Claude stays orange where the theme's red had to become lighter.
func TestOrangeStays(t *testing.T) {
	th := themeOf(t, "10160f b9c4a8 8fb573 b06a4c 8fb573 c2b463 6d9a86 a08c6e 7fae9b")
	if c := th.Panes["claude"].Accent; meaning(c, Hex("#d08040")) != c || nearest(c, []color.Color{th.Bad, th.Warn}) < similar {
		t.Errorf("Claude has %v", c)
	}
}

// The same theme always gives the same colors.
func TestAccentsStay(t *testing.T) {
	first := themeOf(t, palettes["gray"])
	for range 20 {
		th := themeOf(t, palettes["gray"])
		for k, p := range th.Panes {
			if p.Accent != first.Panes[k].Accent {
				t.Fatalf("%s changed from %v to %v", k, first.Panes[k].Accent, p.Accent)
			}
		}
	}
}

func TestContrast(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want float64
	}{{"#000000", "#ffffff", 21}, {"#777777", "#ffffff", 4.48}, {"#123456", "#123456", 1}} {
		if got := contrast(Hex(c.a), Hex(c.b)); math.Abs(got-c.want) > 0.01 || got != contrast(Hex(c.b), Hex(c.a)) {
			t.Errorf("%s on %s has %.2f, not %.2f", c.a, c.b, got, c.want)
		}
	}
	dark := []color.Color{Hex("#101010")}
	if c := Hex("#c0ffee"); clearer(c, legible, dark) != c {
		t.Error("changed a color that could be read")
	}
	if c := clearer(Hex("#0000ff"), legible, dark); contrast(c, dark[0]) > legible+0.5 {
		t.Errorf("%v is lighter than it needs to be", c)
	}
}
