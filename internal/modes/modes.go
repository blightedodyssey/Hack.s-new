// Package modes reads mode packs: what makes a mode of Border-line look and
// sound like itself, kept together in one file for each mode. A pack holds the
// rules a mode shows, the names of its colors, its creatures and its lines. It
// holds no code, and its colors are names of the theme's own colors, so every
// mode follows the person's theme.
package modes

import (
	"embed"
	"fmt"
	"image/color"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

//go:embed packs/*.toml
var packs embed.FS

// Pack is one mode.
type Pack struct {
	Name  string   `toml:"name"`
	Title string   `toml:"title"`
	Key   string   `toml:"key"`   // after the leader
	About string   `toml:"about"` // for the list of keys
	Rules []string `toml:"rules"`
	// Colors give a role in the mode the name of one of the theme's colors.
	Colors    map[string]string   `toml:"colors"`
	Creatures map[string]Creature `toml:"creatures"`
	Lines     map[string][]string `toml:"lines"`
}

// Creature is a small pixel drawing, W pixels wide and H high.
type Creature struct {
	Paint map[string]string `toml:"paint"`
	Rows  []string          `toml:"rows"`
}

// The size of a creature in pixels. Two pixels above each other make one
// cell, so on the screen it is W cells wide and H/2 high.
const (
	W = 12
	H = 10
)

// Theme names the colors a pack may use. Fighter, Shade and Eye belong to the
// one the creature stands for, the others to the whole window.
type Theme struct {
	Fighter, Shade, Eye                      color.Color
	Accent, Good, Bad, Warn, Muted, Text, Bg color.Color
}

func (t Theme) named(name string) color.Color {
	return map[string]color.Color{
		"fighter": t.Fighter, "shade": t.Shade, "eye": t.Eye,
		"accent": t.Accent, "good": t.Good, "bad": t.Bad, "warn": t.Warn, "muted": t.Muted, "text": t.Text, "bg": t.Bg,
	}[name]
}

var (
	ofTheWindow   = []string{"accent", "good", "bad", "warn", "muted", "text", "bg"}
	ofTheCreature = []string{"fighter", "shade", "eye"}
)

// Load reads the pack with this name.
func Load(name string) (Pack, error) {
	b, err := packs.ReadFile("packs/" + name + ".toml")
	if err != nil {
		return Pack{}, fmt.Errorf("there is no mode called %q", name)
	}
	var p Pack
	md, err := toml.Decode(string(b), &p)
	if err != nil {
		return Pack{}, fmt.Errorf("the mode %s: %w", name, err)
	}
	if u := md.Undecoded(); len(u) > 0 {
		return Pack{}, fmt.Errorf("the mode %s has no field called %q", name, u[0].String())
	}
	return p, p.check(name)
}

// Names are the modes there are.
func Names() []string {
	list, _ := packs.ReadDir("packs")
	var out []string
	for _, f := range list {
		out = append(out, strings.TrimSuffix(f.Name(), ".toml"))
	}
	return out
}

func (p Pack) check(file string) error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("the mode %s: "+format, append([]any{file}, a...)...)
	}
	switch {
	case p.Name != file:
		return bad("it calls itself %q", p.Name)
	case p.Title == "", p.About == "":
		return bad("it needs a title and words for the list of keys")
	case len([]rune(p.Key)) != 1:
		return bad("its key has to be one letter")
	}
	for role, c := range p.Colors {
		if !slices.Contains(ofTheWindow, c) {
			return bad("the color of %s is %q, but it can only be one of %s", role, c, strings.Join(ofTheWindow, ", "))
		}
	}
	for name, cr := range p.Creatures {
		if len(cr.Rows) != H {
			return bad("the creature %s has %d rows, not %d", name, len(cr.Rows), H)
		}
		for i, r := range cr.Rows {
			if len(r) != W {
				return bad("row %d of the creature %s is %d pixels wide, not %d", i+1, name, len(r), W)
			}
			for _, ch := range r {
				if ch != '.' && cr.Paint[string(ch)] == "" {
					return bad("the creature %s uses %q, which its paint does not name", name, ch)
				}
			}
		}
		for k, c := range cr.Paint {
			if len(k) != 1 || k == "." {
				return bad("the creature %s paints %q, but that has to be one letter", name, k)
			}
			if !slices.Contains(ofTheWindow, c) && !slices.Contains(ofTheCreature, c) {
				return bad("the creature %s paints %s with %q, which is no color of the theme", name, k, c)
			}
		}
	}
	return nil
}

// Line is what the pack says at a moment. With several lines, n picks one, so
// that the same moment always says the same.
func (p Pack) Line(moment string, n int) string {
	l := p.Lines[moment]
	if len(l) == 0 {
		return ""
	}
	return l[((n%len(l))+len(l))%len(l)]
}

// Color is the theme's color for a role of the pack.
func (p Pack) Color(role string, t Theme) color.Color { return t.named(p.Colors[role]) }

// Cell is one cell of a creature on the screen: the top pixel is Fg, the bottom
// one Bg, drawn with an upper half block. A nil color is the background.
type Cell struct {
	Text   string
	Fg, Bg color.Color
}

// Cells draws a creature in these colors, H/2 rows of W cells. Mirrored, it
// looks the other way.
func (p Pack) Cells(creature string, t Theme, mirrored bool) [][]Cell {
	cr, ok := p.Creatures[creature]
	if !ok {
		return nil
	}
	px := func(x, y int) color.Color {
		r := cr.Rows[y]
		if mirrored {
			x = W - 1 - x
		}
		if r[x] == '.' {
			return nil
		}
		return t.named(cr.Paint[string(r[x])])
	}
	var out [][]Cell
	for y := 0; y < H; y += 2 {
		var row []Cell
		for x := range W {
			top, bottom := px(x, y), px(x, y+1)
			switch {
			case top == nil && bottom == nil:
				row = append(row, Cell{Text: " "})
			case top == nil:
				row = append(row, Cell{Text: "▄", Fg: bottom})
			case bottom == nil:
				row = append(row, Cell{Text: "▀", Fg: top})
			default:
				row = append(row, Cell{Text: "▀", Fg: top, Bg: bottom})
			}
		}
		out = append(out, row)
	}
	return out
}
