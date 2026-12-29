// Package theme holds the colors, glyphs, greetings and mascots of each pane.
package theme

import (
	"cmp"
	"errors"
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Pane is the look of one agent's tile. In Warm, every field can be left out:
// Theme.Pane fills in what is missing.
type Pane struct {
	Name     string
	Glyph    string
	Greeting string

	Bg, BgHi, Edge, Text, Muted, Accent color.Color
	// Bright small touches used by lists and marks.
	Touches []color.Color
	Mascot  Art
	// Drawn draws the mascot in the colors of the look it is given, for a theme
	// that isn't ours. Without it, the mascot keeps its own colors.
	Drawn func(Pane) Art
	// Omarchy names the color of an Omarchy theme that stands for this agent
	// when Border-line follows that theme, such as "green". It is one of names.
	Omarchy string
	// ANSI is the 16-color palette given to a real CLI in this pane, so
	// anything it draws with the terminal's own colors matches the pane.
	ANSI [16]color.Color
}

// Theme is the whole window's look.
type Theme struct {
	Bg, BgHi, Edge, Text, Muted color.Color
	Accent, Good, Bad, Warn     color.Color
	Mascot                      Art
	ANSI                        [16]color.Color // for a pane without its own
	Panes                       map[string]Pane
}

// Hex turns "#rrggbb" into a color. It is only called with constants and
// checked theme values; a bad value gives a mid gray.
func Hex(s string) color.Color {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return color.RGBA{0x80, 0x80, 0x80, 0xff}
	}
	n, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.RGBA{0x80, 0x80, 0x80, 0xff}
	}
	return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 0xff}
}

// Mix blends a toward b by t (0 to 1).
func Mix(a, b color.Color, t float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	f := func(x, y uint32) uint8 { return uint8((float64(x>>8))*(1-t) + float64(y>>8)*t + 0.5) }
	return color.RGBA{f(ar, br), f(ag, bg), f(ab, bb), 0xff}
}

func palette(hex ...string) (p [16]color.Color) {
	for i := range p {
		p[i] = Hex(hex[i])
	}
	return p
}

// Warm is the default look: charcoal and cream, with a theme for each pane. A
// test checks that its colors can be read and told apart.
func Warm() Theme {
	t := Theme{
		Bg: Hex("#211f1c"), BgHi: Hex("#2b2925"), Edge: Hex("#77746f"),
		Text: Hex("#f4efe4"), Muted: Hex("#b3aa9b"),
		Accent: Hex("#d68aa3"), Good: Hex("#a3b88c"), Bad: Hex("#ee7b6b"), Warn: Hex("#ecc252"),
		Mascot: borderPost(),
		ANSI: palette("#211f1c", "#ee7b6b", "#a3b88c", "#ecc252", "#8fb4cf", "#c9a0b8", "#94bdb0", "#d9cfc0",
			"#7d6f63", "#f0a596", "#bccfa6", "#f0cd87", "#adcbe0", "#dcb9cd", "#b1d3c8", "#f4efe4"),
	}
	t.Panes = map[string]Pane{
		"claude": {
			Name: "Claude Code", Glyph: "◆", Greeting: "What shall we grow?",
			Omarchy: "magenta", // yellow is also what warnings have there
			Bg:      Hex("#2b2723"), BgHi: Hex("#38322c"), Edge: Hex("#7b6e66"),
			Text: Hex("#f4efe4"), Muted: Hex("#bcab9b"), Accent: Hex("#dbb592"),
			Touches: []color.Color{Hex("#dbb592"), Hex("#ecc252"), Hex("#a3b88c")},
			Mascot:  clayPot(), Drawn: potIn,
			ANSI: palette("#2b2723", "#ee7b6b", "#a3b88c", "#ecc252", "#8fb4cf", "#c9a0b8", "#94bdb0", "#d9cfc0",
				"#7d6f63", "#f0a596", "#bccfa6", "#f0cd87", "#adcbe0", "#dcb9cd", "#b1d3c8", "#f4efe4"),
		},
		"codex": {
			Name: "Codex", Glyph: "●", Greeting: "Ready when you are.",
			Omarchy: "green",
			Bg:      Hex("#141515"), BgHi: Hex("#212424"), Edge: Hex("#696d6b"),
			Text: Hex("#f3f5f4"), Muted: Hex("#a9b0ad"), Accent: Hex("#3fd0a4"),
			Touches: []color.Color{Hex("#3fd0a4"), Hex("#f3f5f4"), Hex("#c4cbc8")},
			Mascot:  codexMascot(), Drawn: codexIn,
			ANSI: palette("#141515", "#f08a80", "#3fd0a4", "#e6c46a", "#7fb3e6", "#c3a3e0", "#6fd3d0", "#c4cbc8",
				"#6c7471", "#f7aaa2", "#7ce3c3", "#f0d68f", "#a6cbf0", "#d7c0ec", "#9be5e2", "#f3f5f4"),
		},
		"antigravity": {
			Name: "Antigravity", Glyph: "▲", Greeting: "Ready for liftoff.",
			Omarchy: "blue",
			Bg:      Hex("#171b30"), BgHi: Hex("#232946"), Edge: Hex("#636b8d"),
			Text: Hex("#eef1fb"), Muted: Hex("#a9b3d6"), Accent: Hex("#8ab4f8"),
			Touches: []color.Color{Hex("#f28b82"), Hex("#fdd663"), Hex("#81c995"), Hex("#b79cf5")},
			Mascot:  antigravityMascot(), Drawn: antigravityIn,
			ANSI: palette("#171b30", "#f28b82", "#81c995", "#fdd663", "#8ab4f8", "#b79cf5", "#78d9ec", "#c9d1ee",
				"#6a75a3", "#f6aea9", "#a8dab5", "#fde293", "#aecbfa", "#d0bffa", "#a1e4f2", "#eef1fb"),
		},
		"opencode": {
			Name: "OpenCode", Glyph: "■", Greeting: "Where do we start?",
			Omarchy: "cyan",
			Bg:      Hex("#161e20"), BgHi: Hex("#223033"), Edge: Hex("#5d6f73"),
			Text: Hex("#edf4f5"), Muted: Hex("#a5b8bc"), Accent: Hex("#74cfe0"),
			Touches: []color.Color{Hex("#74cfe0"), Hex("#edf4f5")},
			Mascot:  opencodeMascot(), Drawn: opencodeIn,
			ANSI: palette("#161e20", "#f08a80", "#9ccf8e", "#e6c46a", "#82b4e8", "#c3a3e0", "#74cfe0", "#c3d0d3",
				"#6d8288", "#f7aaa2", "#b9e0ae", "#f0d68f", "#a8cdf2", "#d7c0ec", "#a2e2ee", "#edf4f5"),
		},
		"pi": {
			Name: "Pi", Glyph: "π", Greeting: "Small tool, big plans?",
			Omarchy: "bright_magenta",
			Bg:      Hex("#1c1826"), BgHi: Hex("#2a2438"), Edge: Hex("#6e6680"),
			Text: Hex("#f1edf8"), Muted: Hex("#b2a8c6"), Accent: Hex("#c3a3f0"),
			Touches: []color.Color{Hex("#c3a3f0"), Hex("#f1edf8")},
			Mascot:  piMascot(), Drawn: piIn,
			ANSI: palette("#1c1826", "#f08a80", "#9ccf8e", "#e6c46a", "#8fb0ee", "#c3a3f0", "#80cbd8", "#cdc4dc",
				"#7f7596", "#f7aaa2", "#b9e0ae", "#f0d68f", "#b0c8f5", "#d9c4f7", "#a8dfe8", "#f1edf8"),
		},
		"hermes": {
			Name: "Hermes", Glyph: "»", Greeting: "What shall I carry?",
			Omarchy: "orange",
			Bg:      Hex("#251a1e"), BgHi: Hex("#35262b"), Edge: Hex("#7b696f"),
			Text: Hex("#f7ecef"), Muted: Hex("#c4a9b1"), Accent: Hex("#e8a0b4"),
			Touches: []color.Color{Hex("#e8a0b4"), Hex("#f7ecef")},
			Mascot:  hermesMascot(), Drawn: hermesIn,
			ANSI: palette("#251a1e", "#f08a80", "#9ccf8e", "#e6c46a", "#92b5e6", "#e8a0b4", "#85c9cf", "#dccbd0",
				"#8d747c", "#f7aaa2", "#b9e0ae", "#f0d68f", "#b3cdf1", "#f2bfcd", "#aadfe3", "#f7ecef"),
		},
	}
	return t
}

// Pane is the look of an agent's tile. What the agent's own look leaves out
// comes from the window, so an agent works before anyone draws it a mascot.
func (t Theme) Pane(key, name string) Pane {
	p := t.Panes[key]
	p.Name = cmp.Or(p.Name, name)
	p.Glyph = cmp.Or(p.Glyph, "◇")
	p.Greeting = cmp.Or(p.Greeting, "Hello.")
	p.Bg, p.BgHi, p.Edge = cmp.Or(p.Bg, t.Bg), cmp.Or(p.BgHi, t.BgHi), cmp.Or(p.Edge, t.Edge)
	p.Text, p.Muted, p.Accent = cmp.Or(p.Text, t.Text), cmp.Or(p.Muted, t.Muted), cmp.Or(p.Accent, t.Accent)
	if len(p.Touches) == 0 {
		p.Touches = []color.Color{p.Accent}
	}
	if len(p.Mascot.Blocks) == 0 {
		p.Mascot = t.Mascot
	}
	for i := range p.ANSI {
		p.ANSI[i] = cmp.Or(p.ANSI[i], t.ANSI[i])
	}
	return p
}

// OmarchyPath is where Omarchy keeps the colors of the active theme.
func OmarchyPath() string {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "omarchy", "current", "theme", "colors.toml")
}

// Omarchy builds a theme from the active Omarchy theme's colors, for the window
// and every tile. A theme is made for a terminal, so its colors are checked
// here: all of them can be read on every background, and each agent has one
// that doesn't look like another's. ok is false when there is no such theme.
func Omarchy(path string) (Theme, bool) {
	text, err := read(path)
	if err != nil {
		return Theme{}, false
	}
	return omarchy(text)
}

// read returns what a file says. Something else in its place, such as a pipe,
// could keep Border-line waiting forever.
func read(path string) (string, error) {
	fi, err := os.Stat(path)
	if err == nil && (!fi.Mode().IsRegular() || fi.Size() > 1<<20) {
		err = errors.New("not the file of a theme")
	}
	if err != nil {
		return "", err
	}
	text, err := os.ReadFile(path)
	return string(text), err
}

// Follow is Omarchy, or nil, and then sends the theme each time it is another
// one. It looks at what the file says whenever look says so: Omarchy puts a new
// folder in the place of the old one, so there is nothing to watch. While the
// file is missing, nothing is sent and the last theme stays. When it has
// something in it that is no theme, and is not just half written, nil is sent.
func Follow(path string, look <-chan time.Time) (now *Theme, next <-chan *Theme) {
	c := make(chan *Theme)
	from := func(text string) *Theme {
		if t, ok := omarchy(text); ok {
			return &t
		}
		return nil
	}
	last, err := read(path)
	told := err != nil
	if err == nil {
		now = from(last)
		told = now != nil
	}
	go func() {
		defer close(c)
		for range look {
			switch text, err := read(path); {
			case err != nil:
			case text != last:
				last = text
				t := from(text)
				if told = t != nil; told {
					c <- t
				}
			case !told: // it was the same a look before
				told = true
				c <- nil
			}
		}
	}()
	return now, c
}

func omarchy(text string) (Theme, bool) {
	raw := map[string]any{}
	if _, err := toml.Decode(text, &raw); err != nil {
		return Theme{}, false
	}
	get := func(keys ...string) color.Color {
		for _, k := range keys {
			if v, ok := raw[k].(string); ok && validHex(v) {
				return Hex(v)
			}
		}
		return nil
	}
	// Themes from before Omarchy 4 have numbers instead of names.
	number := func(i int) string { return "color" + strconv.Itoa(i) }
	named := func(name string) color.Color { return get(name, number(slices.Index(names[:], name))) }
	bg, fg := get("background"), get("foreground")
	if bg == nil || fg == nil {
		return Theme{}, false
	}
	t := Warm()
	t.Bg = bg
	// The other backgrounds are a little closer to the text. Where that would
	// leave too little contrast, they move away from it instead.
	toward := clearer(fg, legible, []color.Color{bg})
	on := func() []color.Color {
		return []color.Color{bg, Mix(bg, toward, 0.03), Mix(bg, toward, 0.07), Mix(bg, toward, 0.10)}
	}
	if worst(strongest(on()), on()) < legible {
		toward = map[bool]color.Color{true: white, false: black}[strongest([]color.Color{bg}) == black]
	}
	all := on()
	clear := func(c color.Color) color.Color {
		if c == nil {
			return nil
		}
		return clearer(c, legible, all)
	}
	paneBg, paneHi := all[1], all[3]
	t.BgHi, t.Text = all[2], clear(fg)
	t.Edge, t.Muted = clearer(Mix(bg, t.Text, 0.28), visible, all), clear(Mix(bg, t.Text, 0.68))
	t.Accent = clear(cmp.Or(get("accent"), named("blue"), t.Accent))
	if strongest(all) == black { // on light, darker ones of ours are all brown
		t.Bad, t.Warn, t.Good = Hex("#b3261e"), Hex("#8a5600"), Hex("#1d7a3c")
	}
	sign := func(theirs, ours color.Color) color.Color {
		if c := clear(meaning(theirs, ours)); chroma(c) >= faded {
			return c
		}
		return clear(ours)
	}
	signs := []color.Color{sign(named("red"), t.Bad), sign(named("yellow"), t.Warn), sign(named("green"), t.Good)}
	if closest(signs) < similar {
		signs = []color.Color{clear(t.Bad), clear(t.Warn), clear(t.Good)}
	}
	t.Bad, t.Warn, t.Good = signs[0], signs[1], signs[2]
	for i := range t.ANSI {
		c := get(number(i), names[i])
		if c == nil && i >= 8 {
			c = get(number(i-8), names[i-8]) // the same one, less bright
		}
		if c == nil || i == 8 && c == bg {
			c = clear(t.ANSI[i])
		}
		t.ANSI[i] = c
	}
	// A tool's own CLI writes with the six colors and their bright ones, so
	// those have to be readable in a tile. Black, white and the grays stay: a
	// tool also fills with them.
	signed := map[int]color.Color{1: t.Bad, 2: t.Good, 3: t.Warn}
	for _, i := range []int{1, 2, 3, 4, 5, 6, 9, 10, 11, 12, 13, 14} {
		if contrast(t.ANSI[i], all[1]) >= legible {
			continue
		}
		c := clearer(t.ANSI[i], legible, all[1:2])
		if s := signed[i%8]; s != nil && chroma(c) < faded {
			c = s
		}
		t.ANSI[i] = c
	}

	// Red and yellow already mean something, so no agent gets them.
	taken := []color.Color{t.Bad, t.Warn}
	orange := clear(get("orange")) // it has no number
	if orange == nil || nearest(orange, taken) < similar {
		orange = clear(Mix(t.Bad, t.Warn, 0.5))
	}
	var free []color.Color
	for _, n := range []string{"magenta", "cyan", "blue", "green", "bright_magenta", "bright_cyan", "bright_blue", "bright_green"} {
		if c := clear(named(n)); c != nil {
			free = append(free, c)
		}
	}
	free = append(free, orange, t.Accent)
	var paler []color.Color // for a theme that has too few
	for _, c := range free {
		paler = append(paler, clear(Mix(c, t.Text, 0.5)))
	}
	var agents []color.Color
	open := func(c color.Color) bool {
		return c != nil && nearest(c, []color.Color{t.Bad, t.Warn}) >= similar &&
			!slices.ContainsFunc(agents, func(x color.Color) bool { return alike(x, c) })
	}
	// A mix of two of the theme's colors is one more, as long as it doesn't
	// look like a warning.
	var mixed []color.Color
	for i, c := range free {
		for _, d := range append(free[i+1:len(free):len(free)], t.Bad) {
			m := clear(Mix(c, d, 0.5))
			if chroma(m) >= faded && turn(m, t.Bad) >= sameHue && turn(m, t.Warn) >= sameHue {
				mixed = append(mixed, m)
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(t.Panes)) {
		p := t.Panes[k]
		p.Bg, p.BgHi, p.Edge, p.Text, p.Muted = paneBg, paneHi, t.Edge, t.Text, t.Muted
		want := clear(named(p.Omarchy))
		if p.Omarchy == "orange" {
			want = orange
		}
		p.Accent = nil
		if open(want) {
			p.Accent = want
		}
		for _, from := range [][]color.Color{free, mixed} {
			if p.Accent != nil {
				break
			}
			for _, c := range from {
				if open(c) && (p.Accent == nil || nearest(c, taken) > nearest(p.Accent, taken)) {
					p.Accent = c
				}
			}
		}
		if p.Accent == nil { // the theme has no more
			p.Accent = apart(apart(want, free, taken), paler, taken)
		}
		agents, taken = append(agents, p.Accent), append(taken, p.Accent)
		p.Touches = []color.Color{p.Accent, apart(nil, free, []color.Color{p.Accent, p.Text, t.Bad, t.Warn})}
		p.ANSI = t.ANSI
		if p.Drawn != nil {
			p.Mascot = p.Drawn(p)
		}
		t.Panes[k] = p
	}
	t.Mascot = postIn(t.Pane("", ""))
	return t, true
}

// names are what Omarchy's themes call a terminal's 16 colors, in their order.
var names = [16]string{
	"background", "red", "green", "yellow", "blue", "magenta", "cyan", "foreground",
	"muted", "bright_red", "bright_green", "bright_yellow", "bright_blue", "bright_magenta", "bright_cyan", "bright_foreground",
}

func validHex(s string) bool {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return false
	}
	_, err := strconv.ParseUint(s, 16, 32)
	return err == nil
}
