package config

import (
	"os"
	"strings"
	"testing"
)

// What was chosen in a window wins over the settings.
func TestChoices(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	set, err := load(t, "theme = \"own\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if c, err := set.Chosen(); err != nil || c.Theme != "own" {
		t.Errorf("without a choice: %q %v", c.Theme, err)
	}
	if err := Choose(func(c *Choices) { c.Theme = "omarchy" }); err != nil {
		t.Fatal(err)
	}
	if c, err := set.Chosen(); err != nil || c.Theme != "omarchy" || set.Theme != "own" {
		t.Errorf("with one: %q %q %v", c.Theme, set.Theme, err)
	}
	if i, err := os.Stat(ChoicesPath()); err != nil || i.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", i, err)
	}

	// The tools of the last window. Those that this version doesn't know are left
	// out, and if none is left, the settings count.
	for tiles, want := range map[string]string{"antigravity claude claude": "antigravity claude claude", "new antigravity": "antigravity", "new": "claude antigravity", "": "claude antigravity"} {
		if err := Choose(func(c *Choices) { c.Tiles = strings.Fields(tiles) }); err != nil {
			t.Fatal(err)
		}
		if c, err := set.Chosen(); err != nil || strings.Join(c.Tiles, " ") != want || c.Theme != "omarchy" {
			t.Errorf("%q: %q %q %v", tiles, c.Tiles, c.Theme, err)
		}
	}

	// A model chosen in a window wins over the tool's settings, for that tool only.
	if err := Choose(func(c *Choices) {
		c.Models = map[string]string{"antigravity": "small", "new": "x", "claude": "two words"}
	}); err != nil {
		t.Fatal(err)
	}
	if c, err := set.Chosen(); err != nil || c.Tools["antigravity"].Model != "small" || c.Tools["claude"].Model != "" || set.Tools["antigravity"].Model != "" {
		t.Errorf("models: %+v %+v %v", c.Tools["antigravity"], c.Tools["claude"], err)
	} else if _, ok := c.Tools["new"]; ok {
		t.Error("a tool that this version doesn't know is added")
	}

	// Nothing in the file keeps a window from opening.
	for text, broken := range map[string]bool{`{"theme": "purple", "other": 5}`: false, `{"theme": 7}`: true, `{"th`: true} {
		if err := os.WriteFile(ChoicesPath(), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		c, err := set.Chosen()
		if c.Theme != "own" || (err != nil) != broken || broken && !strings.Contains(err.Error(), "~/.local/share/borderline/choices.json") {
			t.Errorf("%s: %q %v", text, c.Theme, err)
		}
	}
	if err := Choose(func(c *Choices) { c.Theme = "omarchy" }); err != nil {
		t.Fatal(err)
	}
	if c, err := set.Chosen(); err != nil || c.Theme != "omarchy" {
		t.Errorf("after a broken file: %q %v", c.Theme, err)
	}

	// A window that is older than another one leaves its choices alone.
	if err := os.WriteFile(ChoicesPath(), []byte(`{"later": {"a": [1]}, "theme": "own"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Choose(func(c *Choices) { c.Theme = "" }); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(ChoicesPath()); err != nil || strings.Join(strings.Fields(string(b)), "") != `{"later":{"a":[1]}}` {
		t.Errorf("%s %v", b, err)
	}
}
