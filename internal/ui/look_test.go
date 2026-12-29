package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

// day is a light theme. None of its colors is one of ours.
func day(t *testing.T) theme.Theme {
	t.Helper()
	path := filepath.Join(t.TempDir(), "colors.toml")
	err := os.WriteFile(path, []byte(`background = "#f4f1ea"
foreground = "#4a4b5c"
accent = "#2f6bd8"
muted = "#a09c90"
red = "#cf2f44"
green = "#4b9a3c"
yellow = "#d9952b"
blue = "#2f6bd8"
magenta = "#8a45e0"
cyan = "#2a9299"
bright_foreground = "#30313e"
bright_red = "#d8374c"
bright_green = "#55a546"
bright_yellow = "#e29f36"
bright_blue = "#3a75e0"
bright_magenta = "#944fe9"
bright_cyan = "#349ca3"
`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	th, ok := theme.Omarchy(path)
	if !ok {
		t.Fatal("no theme")
	}
	return th
}

func colorsIn(t theme.Theme) map[color.Color]string {
	out := map[color.Color]string{t.Bg: "Bg", t.BgHi: "BgHi", t.Edge: "Edge", t.Text: "Text", t.Muted: "Muted", t.Accent: "Accent", t.Good: "Good", t.Bad: "Bad", t.Warn: "Warn"}
	for k, p := range t.Panes {
		for what, c := range map[string]color.Color{"Bg": p.Bg, "BgHi": p.BgHi, "Edge": p.Edge, "Text": p.Text, "Muted": p.Muted, "Accent": p.Accent} {
			out[c] = k + " " + what
		}
		for _, c := range p.Touches {
			out[c] = k + " Touches"
		}
		for _, c := range p.ANSI {
			out[c] = k + " ANSI"
		}
		for _, b := range p.Mascot.Blocks {
			out[b.C] = k + " Mascot"
		}
	}
	return out
}

// The desktop's theme can change while the window is open. Then no color of
// the old one is left anywhere, also not in what was drawn before.
func TestAnotherTheme(t *testing.T) {
	b := window(t, 170, 45, 3)
	b.event(0, provider.TextDone{ID: "1", Text: "Some `code` and **bold** words.\n\n- one\n- two"})
	b.event(1, provider.Approval{ID: "7", Question: "Run this?", Subject: "ls"})
	b.ownCLI(2, `printf '\033[34mblue\033[0m plain\n'`)
	b.write("a question")

	check := func(when string, now, before theme.Theme) {
		t.Helper()
		b.screen()
		ours, old := colorsIn(now), colorsIn(before)
		seen := map[string]bool{}
		for y := range b.last.H {
			for x := range b.last.W {
				c := b.last.At(x, y)
				if c == nil {
					continue
				}
				for _, col := range []color.Color{c.Style.Fg, c.Style.Bg} {
					if what, is := old[col]; is && ours[col] == "" && !seen[what] {
						seen[what] = true
						t.Errorf("%s: %q at %d,%d still has the color %s", when, c.Content, x, y, what)
					}
				}
			}
		}
	}
	light, own := day(t), theme.Warm()
	check("before", own, light)
	themes := make(chan *theme.Theme, 1)
	b.opt.Themes = themes
	themes <- &light
	close(themes)
	b.run(b.nextTheme())
	check("light", light, own)
	b.opt.Desktop = &light
	b.shows("Some code and bold words.", "Run this?", "blue plain", "a question")

	// Boxes that are open, and the switch in the window.
	now, before := own, light
	for name, open := range map[string]func(){
		"a question": func() {
			b.open(&dialog{title: "A box", body: b.para("Some words."), items: []choice{{label: "Yes", about: "Because."}}})
		},
		"a change": func() {
			b.open(&dialog{title: "Changes", body: b.listed(listing{cut: "Cut.", files: []string{"A new", "D old", "M other"}, already: 2, notes: []string{"Note."}, careful: true, patch: []byte("@@ -1 +1 @@\n-old\n+new\n")})})
		},
		"the keys": b.help,
	} {
		open()
		b.screen()
		b.otherColors()
		check(name, now, before)
		b.keys("esc")
		now, before = before, now
	}
}

// The switch stays for the windows after this one.
func TestOwnColors(t *testing.T) {
	b := window(t, 120, 30, 2)
	light, own := day(t), theme.Warm()
	// Without a theme there is nothing to see, but the choice still counts.
	for _, want := range []string{"own", "omarchy"} {
		b.keys("ctrl+]", "c")
		if c, err := b.cfg.Chosen(); err != nil || c.Theme != want {
			t.Errorf("without a theme: %q instead of %q, %v", c.Theme, want, err)
		}
	}
	b.shows("No Omarchy theme can be read here")
	b.opt.Desktop = &light
	b.paint(b.wantedTheme())
	at := func(step, theme string, bg color.Color) {
		t.Helper()
		b.screen()
		c, err := config.Default(agents.Rules()).Chosen()
		if err != nil || c.Theme != theme || b.last.At(0, 0).Style.Bg != bg {
			t.Errorf("%s: %q, background %v, %v", step, c.Theme, b.last.At(0, 0).Style.Bg, err)
		}
	}
	at("at first", "omarchy", light.Bg)
	b.keys("ctrl+]", "c")
	b.shows("Ctrl+] c follows your Omarchy theme again")
	at("own", "own", own.Bg)
	b.onTheme(&light) // the desktop changes meanwhile
	at("still own", "own", own.Bg)
	b.keys("ctrl+]", "c")
	at("back", "omarchy", light.Bg)
	b.onTheme(nil)
	at("a theme that can't be read", "omarchy", light.Bg)
	b.shows("Your Omarchy theme can't be read, so the colors stay as they are.")

	a, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: own, Desktop: &light})
	if err != nil || a.theme.Bg != light.Bg || a.panes[0].look.Bg != light.Panes["claude"].Bg {
		t.Errorf("a new window doesn't begin with the desktop's colors: %v", err)
	}
}

func TestAuroraHands(t *testing.T) {
	for _, h := range []int{26, 45} {
		b := window(t, 170, h, 2)
		for _, focus := range []int{0, 1, -1} {
			b.all = focus < 0
			want := b.theme.Accent
			if !b.all {
				b.focus = focus
				want = b.pane().look.Accent
			}
			b.dirty = true
			b.screen()
			x, y := b.lay.header.X+1, 0
			if b.lay.big {
				x++
				y = 3
			}
			cell := b.last.At(x, y)
			if cell == nil || cell.Style.Fg != want && cell.Style.Bg != want {
				t.Fatalf("height %d focus %d: %v, want %v", h, focus, cell, want)
			}
		}
	}
}
