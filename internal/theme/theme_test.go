package theme

import (
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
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

func TestFollow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme", "colors.toml")
	write := func(text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		// In one step, as Omarchy does it: the look before can still be
		// running, and must not find the file half written.
		if err := os.WriteFile(path+".new", []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".new", path); err != nil {
			t.Fatal(err)
		}
	}
	const night, day = "background = \"#1a1b26\"\nforeground = \"#a9b1d6\"\n", "background = \"#fafafa\"\nforeground = \"#202020\"\n"
	write(night)
	look := make(chan time.Time)
	now, themes := Follow(path, look)
	if now == nil || now.Bg != Hex("#1a1b26") {
		t.Fatal(now)
	}
	// Each look is taken only when the one before it is over, so a theme that
	// is sent when it shouldn't be is still there at the next one.
	quiet := func(why string) {
		t.Helper()
		for range 2 {
			select {
			case look <- time.Time{}:
			case th := <-themes:
				t.Fatalf("%s: sent %v", why, th)
			}
		}
	}
	next := func(why, bg string) {
		t.Helper()
		for { // the look before this one may see the file that was just written
			select {
			case look <- time.Time{}:
				continue
			case th := <-themes:
				if (th == nil) != (bg == "") || th != nil && th.Bg != Hex(bg) {
					t.Fatalf("%s: sent %v", why, th)
				}
			}
			return
		}
	}
	quiet("nothing changed")
	write(day)
	next("another theme", "#fafafa")
	quiet("sent already")
	if err := os.RemoveAll(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	quiet("no file")
	write(day)
	quiet("the same one is back")
	write(night[:30])
	next("half a file, and it stays so", "")
	quiet("told already")
	write(night)
	next("the whole file", "#1a1b26")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	quiet("a pipe that nobody writes to")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	write(day)
	next("a file again", "#fafafa")
	close(look)
	if _, ok := <-themes; ok {
		t.Error("goes on without being asked to look")
	}

	write("no theme")
	look = make(chan time.Time)
	now, themes = Follow(path, look)
	if now != nil {
		t.Error("a theme out of nothing")
	}
	next("no theme from the beginning", "")
	close(look)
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
			// An agent works without a color name of its own and without a drawing
			// that takes a theme's colors.
			if f.IsZero() && name != "Omarchy" && name != "Drawn" {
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

// Tiles take the colors for good, bad and warnings from the window. The orange
// that the window once had and its red were 0.059 apart, and hard to tell from
// each other.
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
				if n := distance(c, d); what < other && n < 0.075 {
					t.Errorf("%s: %s and %s are only %.3f apart", name, what, other, n)
				}
			}
		}
		means["text"], means["muted"] = p.Text, p.Muted
		for what, c := range means {
			for where, bg := range map[string]color.Color{"the background": p.Bg, "a box": p.BgHi} {
				if n := contrast(c, bg); n < legible {
					t.Errorf("%s: %s has a contrast of %.1f on %s", name, what, n, where)
				}
			}
		}
	}
}

// A cell shows two colors at most, so a drawing that needs three would lose one.
func TestMascotsFitTheirCells(t *testing.T) {
	arts := map[string]Art{}
	for name, th := range map[string]Theme{"own": Warm(), "day": themeOf(t, palettes["day"])} {
		arts[name+" header"] = th.Mascot
		arts[name+" tiny"] = tinyAurora(th.Accent)
		for k, p := range th.Panes {
			arts[name+" "+k] = p.Mascot
		}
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

// A theme with weak colors: lightened until it can be read, its red is nearly
// gray, and a tool's own CLI draws with the colors as they are.
func TestAWeakThemeCanBeRead(t *testing.T) {
	const weak = `background = "#40434b"
foreground = "#9a9ca2"
red = "#8f6a6e"
green = "#557a52"
yellow = "#80703a"
blue = "#5f6c94"
magenta = "#786a82"
cyan = "#557c80"
`
	// Only the red is weak here, so the three signs do not look alike.
	one := strings.NewReplacer("#557a52", "#3fa04a", "#80703a", "#e0b040").Replace(weak)
	for _, colors := range []string{weak, one} {
		path := filepath.Join(t.TempDir(), "colors.toml")
		if err := os.WriteFile(path, []byte(colors), 0o600); err != nil {
			t.Fatal(err)
		}
		th, ok := Omarchy(path)
		if !ok {
			t.Fatal("no theme")
		}
		for _, key := range []string{"claude", "codex", "antigravity", "nobody"} {
			p := th.Pane(key, "")
			for _, i := range []int{1, 2, 3, 4, 5, 6, 9, 10, 11, 12, 13, 14} {
				if n := contrast(p.ANSI[i], p.Bg); n < legible {
					t.Errorf("%s: its own CLI's color %d has a contrast of %.1f", key, i, n)
				}
			}
			for what, c := range map[string]color.Color{
				"bad": th.Bad, "good": th.Good, "warn": th.Warn,
				"red": p.ANSI[1], "green": p.ANSI[2], "yellow": p.ANSI[3],
				"bright red": p.ANSI[9], "bright green": p.ANSI[10], "bright yellow": p.ANSI[11],
			} {
				if n := chroma(c); n < faded {
					t.Errorf("%s: %s is nearly gray, %.3f", key, what, n)
				}
			}
		}
	}
}

// Catppuccin Latte with a purple magenta, where the sixth agent got a second
// purple, and Tokyo Night. Both have colors enough for six agents.
const latte = `background = "#eff1f5"
foreground = "#4c4f69"
accent = "#1e66f5"
red = "#d20f39"
yellow = "#df8e1d"
orange = "#d84e2b"
green = "#40a02b"
cyan = "#179299"
blue = "#1e66f5"
magenta = "#8839ef"
`

const night = `background = "#1a1b26"
foreground = "#a9b1d6"
accent = "#7aa2f7"
red = "#f7768e"
yellow = "#e0af68"
orange = "#eb927b"
green = "#9ece6a"
cyan = "#449dab"
blue = "#7aa2f7"
magenta = "#ad8ee6"
`

func TestNoTwoAgentsLookAlike(t *testing.T) {
	for name, colors := range map[string]string{"latte": latte, "night": night} {
		th := themeFrom(t, colors)
		keys := slices.Sorted(maps.Keys(th.Panes))
		for i, a := range keys {
			x := th.Panes[a].Accent
			for _, b := range keys[i+1:] {
				if y := th.Panes[b].Accent; distance(x, y) < similar || turn(x, y) < 25 {
					t.Errorf("%s: %s and %s look alike, %v and %v", name, a, b, x, y)
				}
			}
			for what, c := range map[string]color.Color{"red": th.Bad, "yellow": th.Warn} {
				if distance(x, c) < similar {
					t.Errorf("%s: %s looks like %s", name, a, what)
				}
			}
			if n := contrast(x, th.Panes[a].Bg); n < legible {
				t.Errorf("%s: %s has a contrast of %.1f", name, a, n)
			}
		}
		if got, want := th.Panes["claude"].Accent, th.ANSI[5]; got != want && name == "night" {
			t.Errorf("claude is %v, not the theme's magenta %v", got, want)
		}
	}
}

// Two colors of the same hue look alike even when one is much lighter than the
// other (distance >= similar).
func TestSameHueColorsAreTreatedAsAlike(t *testing.T) {
	darkPurple := Hex("#4c1d95")
	lightPurple := Hex("#c4b5fd")
	if d := distance(darkPurple, lightPurple); d < similar {
		t.Fatalf("precondition failed: distance %.3f < %.3f", d, similar)
	}
	if !alike(darkPurple, lightPurple) {
		t.Errorf("alike(%v, %v) = false, want true (turn %.1f°)", darkPurple, lightPurple, turn(darkPurple, lightPurple))
	}
	if alike(Hex("#4c1d95"), Hex("#16a34a")) {
		t.Error("purple and green were treated as alike")
	}
}

// The frames of the tiles that don't have the keyboard have to be seen too.
func TestFramesCanBeSeen(t *testing.T) {
	looks := map[string]Theme{"own": Warm()}
	for name, colors := range map[string]string{"latte": latte, "night": night} {
		looks[name] = themeFrom(t, colors)
	}
	for name, th := range looks {
		if n := contrast(th.Edge, th.Bg); n < 3 {
			t.Errorf("%s: the window's frames have a contrast of %.1f", name, n)
		}
		for k := range th.Panes {
			p := th.Pane(k, "")
			if n := contrast(p.Edge, p.Bg); n < 3 {
				t.Errorf("%s: the frame of %s has a contrast of %.1f", name, k, n)
			}
		}
	}
}

func themeFrom(t *testing.T, colors string) Theme {
	t.Helper()
	path := filepath.Join(t.TempDir(), "colors.toml")
	if err := os.WriteFile(path, []byte(colors), 0o600); err != nil {
		t.Fatal(err)
	}
	th, ok := Omarchy(path)
	if !ok {
		t.Fatal("no theme")
	}
	return th
}

func TestAurora(t *testing.T) {
	for _, th := range []Theme{Warm(), themeOf(t, palettes["middle gray"]), themeOf(t, palettes["day"])} {
		open, closed := th.Mascot.pixels(false), th.Mascot.pixels(true)
		for _, x := range []int{8, 14} {
			if open[4][x] != Hex("#ffffff") || open[4][x+1] != Hex("#1a1626") || closed[4][x+1] == open[4][x+1] {
				t.Fatal("eye", x)
			}
		}
		if open[0][12] != Hex("#f53b9e") || open[5][17] != Hex("#0997ac") || open[4][1] != th.Accent || open[4][22] != th.Accent {
			t.Fatal("body or hands")
		}
	}
	for name, th := range map[string]Theme{"own": Warm(), "day": themeOf(t, palettes["day"])} {
		for _, c := range []color.Color{Hex("#f53b9e"), Hex("#0997ac")} {
			if n := contrast(c, th.Bg); n < 3 {
				t.Errorf("%s: Aurora color %v has contrast %.2f on %v", name, c, n, th.Bg)
			}
		}
	}
}
