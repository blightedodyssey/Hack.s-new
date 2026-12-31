package theme

import (
	"testing"

	"github.com/blightedodyssey/hack.s/internal/modes"
)

// Whatever theme the person has, a mode can be read, and what warns can be told
// from the mode's own color.
func TestTheLookOfAModeCanBeRead(t *testing.T) {
	light, ok := omarchy("background = \"#fafafa\"\nforeground = \"#222222\"\naccent = \"#3355aa\"\n")
	if !ok {
		t.Fatal("no light theme")
	}
	for _, pack := range modes.All() {
		for name, mine := range map[string]Theme{"warm": Warm(), "light": light} {
			got := Of(pack.Colors, mine)
			if got.Bg != pack.Colors["screen"] {
				t.Errorf("%s over %s: the background is %v", pack.Key, name, got.Bg)
			}
			for _, c := range []struct {
				what string
				got  float64
			}{
				{"text", contrast(got.Text, got.BgHi)}, {"muted", contrast(got.Muted, got.BgHi)}, {"accent", contrast(got.Accent, got.BgHi)},
				{"warn", contrast(got.Warn, got.BgHi)}, {"bad", contrast(got.Bad, got.BgHi)}, {"good", contrast(got.Good, got.BgHi)},
			} {
				if c.got < legible {
					t.Errorf("%s over %s: %s has a contrast of only %.1f", pack.Key, name, c.what, c.got)
				}
			}
			if alike(got.Accent, got.Warn) || alike(got.Accent, got.Bad) {
				t.Errorf("%s over %s: its own color looks like a warning", pack.Key, name)
			}
		}
	}
}
