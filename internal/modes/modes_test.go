package modes

import (
	"image/color"
	"strings"
	"testing"
)

// Every pack that comes with Border-line can be read, and uses only the
// theme's colors.
func TestEveryPackLoads(t *testing.T) {
	names := Names()
	if len(names) == 0 {
		t.Fatal("no packs")
	}
	for _, n := range names {
		if _, err := Load(n); err != nil {
			t.Error(err)
		}
	}
}

func TestShowdownHasWhatTheWindowUses(t *testing.T) {
	p, err := Load("showdown")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"fighter", "winner"} {
		if _, ok := p.Creatures[c]; !ok {
			t.Errorf("no creature %s", c)
		}
	}
	for _, role := range []string{"vs", "winner", "out", "hidden"} {
		if p.Colors[role] == "" {
			t.Errorf("no color for %s", role)
		}
	}
	for _, m := range []string{"vs", "waiting", "hidden", "judge", "winner", "neither"} {
		if p.Line(m, 3) == "" {
			t.Errorf("nothing to say for %s", m)
		}
	}
	if len(p.Rules) == 0 || p.Key != "d" {
		t.Errorf("rules %v, key %q", p.Rules, p.Key)
	}
}

// A pack can't bring a color of its own: only names of the theme's colors.
func TestAPackCantBringItsOwnColors(t *testing.T) {
	p, _ := Load("showdown")
	p.Colors["vs"] = "#ff0000"
	if err := p.check("showdown"); err == nil || !strings.Contains(err.Error(), "can only be one of") {
		t.Errorf("%v", err)
	}
	p, _ = Load("showdown")
	p.Creatures["fighter"].Paint["B"] = "#00ff00"
	if err := p.check("showdown"); err == nil {
		t.Error("a creature painted with a value of its own")
	}
	p, _ = Load("showdown")
	cr := p.Creatures["fighter"]
	cr.Rows = append([]string(nil), cr.Rows...)
	cr.Rows[0] = "X..........."
	p.Creatures["fighter"] = cr
	if err := p.check("showdown"); err == nil {
		t.Error("a letter without paint")
	}
	if _, err := Load("nothing"); err == nil {
		t.Error("a mode that isn't there")
	}
}

func TestCreaturesTakeTheThemesColors(t *testing.T) {
	p, _ := Load("showdown")
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	cells := p.Cells("fighter", Theme{Fighter: red, Shade: red, Eye: blue, Warn: blue}, false)
	if len(cells) != H/2 || len(cells[0]) != W {
		t.Fatalf("%d rows", len(cells))
	}
	seen := map[color.Color]bool{}
	for _, r := range cells {
		for _, c := range r {
			seen[c.Fg], seen[c.Bg] = true, true
		}
	}
	delete(seen, nil)
	for c := range seen {
		if c != red && c != blue {
			t.Errorf("a color that the theme did not give: %v", c)
		}
	}
	// Mirrored, it looks the other way.
	m := p.Cells("fighter", Theme{Fighter: red, Shade: red, Eye: blue, Warn: blue}, true)
	if m[1][0] != cells[1][W-1] {
		t.Error("not mirrored")
	}
}
