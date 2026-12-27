package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var rules = []Rule{
	{Key: "claude", Open: true, Default: Tool{Command: "claude", View: "built-in", Mode: "ask"}},
	{Key: "antigravity", Open: true, Default: Tool{Command: "agy", View: "cli"}, CLIOnly: true},
	{Key: "extra", Default: Tool{Command: "extra", View: "cli"}, CLIOnly: true},
}

func load(t *testing.T, text string) (Config, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(p, rules)
}

func TestLoad(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "none.toml"), rules)
	if err != nil || c.Leader != "ctrl+]" || c.Tools["claude"].Mode != "ask" || strings.Join(c.Tiles, " ") != "claude antigravity" || !c.Worktrees || c.UseAPIKeys {
		t.Fatalf("%+v %v", c, err)
	}
	c, err = load(t, "theme = \"omarchy\"\ntiles = [\"claude\"]\n[tools.claude]\nmodel = \"opus\"\n")
	if err != nil || c.Theme != "omarchy" || len(c.Tiles) != 1 {
		t.Fatalf("%+v %v", c, err)
	}
	if x := c.Tools["claude"]; x.Model != "opus" || x.Command != "claude" || x.View != "built-in" || x.Mode != "ask" {
		t.Errorf("a partly filled table lost its defaults: %+v", x)
	}
}

// A tile that does not open by itself can still be chosen.
func TestTilesCanBeAnyAgent(t *testing.T) {
	if c, err := load(t, `tiles = ["extra"]`); err != nil || len(c.Tiles) != 1 || c.Tiles[0] != "extra" {
		t.Errorf("%v %v", c.Tiles, err)
	}
}

func TestNoHomeIsAnError(t *testing.T) {
	for _, home := range []string{"", "me", "./me"} {
		t.Setenv("HOME", home)
		if _, err := Load(Path(), rules); err == nil || !strings.Contains(err.Error(), "home folder") {
			t.Errorf("HOME=%q: %v", home, err)
		}
	}
}

func TestWrongSettingsAreErrors(t *testing.T) {
	for text, want := range map[string]string{
		"modee = 1":                                "modee",
		"theme = \"pink\"":                         "theme",
		"tiles = [\"claude\", \"claude\"]":         "tiles",
		"tiles = [\"gemini\"]":                     "tiles",
		"tiles = []":                               "tiles",
		"[tools.claude]\nmode = \"yolo\"":          "mode",
		"[tools.claude]\nview = \"window\"":        "view",
		"[tools.antigravity]\nview = \"built-in\"": "never drives",
		"[tools.antigravity]\nmode = \"auto\"":     "own CLI",
		"[tools.other]\ncommand = \"x\"":           "other",
		"this is not toml":                         "config.toml",
	} {
		c, err := load(t, text)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", text, err)
		}
		if c.Tools["claude"].Mode != "ask" {
			t.Errorf("%q: a wrong file changed the settings", text)
		}
	}
}

func TestWriteFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "b")
	for _, s := range []string{"one", "two"} {
		if err := WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(p); string(b) != s {
			t.Errorf("%q", b)
		}
	}
	if l, _ := os.ReadDir(filepath.Dir(p)); len(l) != 1 {
		t.Error("a temporary file was left behind")
	}
}

func TestShortAndExpand(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	for in, want := range map[string]string{"/home/me": "~", "/home/me/x": "~/x", "/home/melon": "/home/melon"} {
		if got := Short(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
		if Expand(want) != in {
			t.Errorf("%s does not go back", want)
		}
	}
}
