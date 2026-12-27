package theme

import (
	"image/color"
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
		for _, k := range []string{"claude", "chatgpt", "antigravity", "nobody"} {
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

// The window uses every field, so none may stay empty.
func TestALookIsFilledIn(t *testing.T) {
	th := Warm()
	th.Panes["plain"] = Pane{Bg: Hex("#102030"), Greeting: "Hi."}
	for _, key := range []string{"claude", "chatgpt", "antigravity", "plain", "nobody"} {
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
