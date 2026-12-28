package theme

import (
	"image/color"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestOmarchyTheme(t *testing.T) {
	path := filepath.Join(t.TempDir(), "colors.toml")
	if _, ok := Omarchy(path); ok {
		t.Error("made a theme from nothing")
	}
	for text, want := range map[string]bool{
		"background = \"#1a1b26\"\nforeground = \"#a9b1d6\"\naccent = \"#7aa2f7\"\ncolor1 = \"#f7768e\"\ncolor2 = \"9ece6a\"\n": true,
		"background = \"#1a1b26\"\nforeground = \"#a9b1d6\"\ncolor1 = \"red\"\ncolor2 = 5\n":                                    true, // odd values fall back
		"background = \"#1a1b26\"\n": false,
		"background = \"":            false,
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		th, ok := Omarchy(path)
		if ok != want {
			t.Errorf("%q: %v", text, ok)
			continue
		}
		if !ok {
			continue
		}
		if th.Bg != Hex("#1a1b26") || th.Text != Hex("#a9b1d6") || th.Accent == nil || th.Bad == nil || th.Good == nil || th.Warn == nil {
			t.Errorf("%q: %+v", text, th)
		}
		for _, k := range []string{"claude", "codex", "antigravity", "nobody"} {
			p := th.Pane(k, k)
			for i, c := range p.ANSI {
				if c == nil {
					t.Errorf("%s has no color %d", k, i)
				}
			}
			if red := Hex("#f7768e"); strings.Contains(text, "f7768e") && p.ANSI[1] != red {
				t.Errorf("%s draws its red as %v", k, p.ANSI[1])
			}
			if p.Bg == nil || p.Text == nil || p.Accent == nil || p.Muted == nil || p.Edge == nil {
				t.Errorf("%s misses a color: %+v", k, p)
			}
		}
	}
}

// The colors of Omarchy 4.6.3's Tokyo Night. Its themes name the colors, those
// from before Omarchy 4 number them.
func TestOmarchyColors(t *testing.T) {
	const names = `mode = "dark"
accent = "#7aa2f7"
muted = "#414868"
background = "#1a1b26"
foreground = "#a9b1d6"
bright_foreground = "#c0caf5"
red = "#f7768e"
yellow = "#e0af68"
orange = "#eb927b"
green = "#9ece6a"
cyan = "#449dab"
blue = "#7aa2f7"
magenta = "#ad8ee6"
bright_red = "#ff7a93"
bright_yellow = "#ff9e64"
bright_green = "#b9f27c"
bright_cyan = "#0db9d7"
bright_blue = "#7da6ff"
bright_magenta = "#bb9af7"
`
	const numbers = `background = "#1a1b26"
foreground = "#a9b1d6"
accent = "#7aa2f7"
color0 = "#32344a"
color1 = "#f7768e"
color2 = "#9ece6a"
color3 = "#e0af68"
color4 = "#7aa2f7"
color5 = "#ad8ee6"
color6 = "#449dab"
color7 = "#787c99"
color8 = "#444b6a"
color9 = "#ff7a93"
color10 = "#b9f27c"
color11 = "#ff9e64"
color12 = "#7da6ff"
color13 = "#bb9af7"
color14 = "#0db9d7"
color15 = "#acb0d0"
`
	common := []string{1: "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#ad8ee6", "#449dab", 9: "#ff7a93", "#b9f27c", "#ff9e64", "#7da6ff", "#bb9af7", "#0db9d7"}
	for _, c := range []struct {
		text, claude                string
		black, white, gray, brightW string
	}{
		{names, "#ad8ee6", "#1a1b26", "#a9b1d6", "#414868", "#c0caf5"},
		{numbers, "#ad8ee6", "#32344a", "#787c99", "#444b6a", "#acb0d0"},
	} {
		path := filepath.Join(t.TempDir(), "colors.toml")
		if err := os.WriteFile(path, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		th, ok := Omarchy(path)
		if !ok {
			t.Fatal("no theme")
		}
		if th.Bad != Hex("#f7768e") || th.Good != Hex("#9ece6a") || th.Warn != Hex("#e0af68") || th.Accent != Hex("#7aa2f7") {
			t.Errorf("%v %v %v %v", th.Bad, th.Good, th.Warn, th.Accent)
		}
		for key, want := range map[string]string{"claude": c.claude, "codex": "#9ece6a", "antigravity": "#7aa2f7"} {
			p := th.Pane(key, "")
			if p.Accent != Hex(want) {
				t.Errorf("%s has the accent %v", key, p.Accent)
			}
			for i, got := range p.ANSI {
				w := map[int]string{0: c.black, 7: c.white, 8: c.gray, 15: c.brightW}[i]
				if w == "" {
					w = common[i]
				}
				if got != Hex(w) || th.ANSI[i] != Hex(w) {
					t.Errorf("%s color %d is %v and %v, not %s", key, i, got, th.ANSI[i], w)
				}
			}
		}
	}
}

// The window uses every field, so none may stay empty.
func TestALookIsFilledIn(t *testing.T) {
	th := Warm()
	th.Panes["plain"] = Pane{Bg: Hex("#102030"), Greeting: "Hi."}
	for _, key := range []string{"claude", "codex", "antigravity", "plain", "nobody"} {
		p := th.Pane(key, "Some Name")
		v := reflect.ValueOf(p)
		for i := range v.NumField() {
			f, name := v.Field(i), v.Type().Field(i).Name
			// Without a name of its own in an Omarchy theme, an agent gets the accent.
			if f.IsZero() && name != "Omarchy" {
				t.Errorf("%s has no %s", key, name)
			}
			for j := 0; f.Kind() == reflect.Array && j < f.Len(); j++ {
				if f.Index(j).IsZero() {
					t.Errorf("%s has no %s %d", key, name, j)
				}
			}
		}
	}
	if p := th.Pane("plain", ""); p.Bg != Hex("#102030") || p.Greeting != "Hi." || p.Text != th.Text {
		t.Errorf("its own parts were replaced: %+v", p)
	}
}

// linear returns the red, green and blue of a color as amounts of light.
func linear(c color.Color) (rgb [3]float64) {
	r, g, b, _ := c.RGBA()
	for i, v := range []uint32{r, g, b} {
		x := float64(v) / 0xffff
		if rgb[i] = x / 12.92; x > 0.04045 {
			rgb[i] = math.Pow((x+0.055)/1.055, 2.4)
		}
	}
	return rgb
}

// contrast is the one of WCAG, from 1 to 21.
func contrast(a, b color.Color) float64 {
	light := func(c color.Color) float64 {
		l := linear(c)
		return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2] + 0.05
	}
	return max(light(a), light(b)) / min(light(a), light(b))
}

// apart says how different two colors look: their distance in Oklab. The
// orange that the window once had and its red were 0.059 apart, and hard to
// tell from each other.
func apart(a, b color.Color) float64 {
	oklab := func(c color.Color) [3]float64 {
		l := linear(c)
		long := math.Cbrt(0.4122214708*l[0] + 0.5363325363*l[1] + 0.0514459929*l[2])
		medium := math.Cbrt(0.2119034982*l[0] + 0.6806995451*l[1] + 0.1073969566*l[2])
		short := math.Cbrt(0.0883024619*l[0] + 0.2817188376*l[1] + 0.6299787005*l[2])
		return [3]float64{
			0.2104542553*long + 0.7936177850*medium - 0.0040720468*short,
			1.9779984951*long - 2.4285922050*medium + 0.4505937099*short,
			0.0259040371*long + 0.7827717662*medium - 0.8086757660*short,
		}
	}
	x, y := oklab(a), oklab(b)
	return math.Hypot(math.Hypot(x[0]-y[0], x[1]-y[1]), x[2]-y[2])
}

// 4.5 is what WCAG asks for text. Tiles take the colors for good, bad and
// warnings from the window.
func TestColorsCanBeReadAndToldApart(t *testing.T) {
	th := Warm()
	looks := map[string]Pane{"window": {Bg: th.Bg, BgHi: th.BgHi, Text: th.Text, Muted: th.Muted, Accent: th.Accent}}
	for k := range th.Panes {
		looks[k] = th.Pane(k, "")
	}
	for name, p := range looks {
		means := map[string]color.Color{"accent": p.Accent, "good": th.Good, "bad": th.Bad, "warn": th.Warn}
		for what, c := range means {
			for other, d := range means {
				if n := apart(c, d); what < other && n < 0.075 {
					t.Errorf("%s: %s and %s are only %.3f apart", name, what, other, n)
				}
			}
		}
		means["text"], means["muted"] = p.Text, p.Muted
		for what, c := range means {
			for where, bg := range map[string]color.Color{"the background": p.Bg, "a box": p.BgHi} {
				if n := contrast(c, bg); n < 4.5 {
					t.Errorf("%s: %s has a contrast of %.1f on %s", name, what, n, where)
				}
			}
		}
	}
}

// A cell shows two colors at most, so a drawing that needs three would lose one.
func TestMascotsFitTheirCells(t *testing.T) {
	th := Warm()
	arts := map[string]Art{"header": th.Mascot}
	for k, p := range th.Panes {
		arts[k] = p.Mascot
	}
	for name, a := range arts {
		for _, blink := range []bool{false, true} {
			px := a.pixels(blink)
			for y := 0; y < MascotH; y++ {
				for x := 0; x < MascotW; x++ {
					seen := map[color.Color]bool{}
					for _, c := range px.cell(x, y) {
						seen[c] = true
					}
					if len(seen) > 2 {
						t.Errorf("%s needs %d colors in cell %d,%d", name, len(seen), x, y)
					}
				}
			}
		}
	}
}
