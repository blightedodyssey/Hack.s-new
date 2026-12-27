package theme

import (
	"os"
	"path/filepath"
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
		for k, p := range th.Panes {
			for i, c := range p.ANSI {
				if c == nil {
					t.Errorf("%s has no color %d", k, i)
				}
			}
			if p.Bg == nil || p.Text == nil || p.Accent == nil || p.Muted == nil || p.Edge == nil {
				t.Errorf("%s misses a color: %+v", k, p)
			}
		}
	}
}
