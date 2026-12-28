package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func home(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
}

// Who orchestrates and the models count too, and the settings count again once
// a choice is taken back.
// Until the orchestrator is finished, nothing it saves is in the folder of the
// Border-line that somebody works with every day.
func TestThePrototypeKeepsToItself(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	if d := DataDir(); d != "/home/me/.local/share/borderline-prototype" {
		t.Error("its data is in " + d)
	}
	if p := Path(); p != "/home/me/.config/borderline/config.toml" {
		t.Error("its settings are in " + p)
	}
}

func TestChosenAgents(t *testing.T) {
	home(t)
	c, err := load(t, "orchestrator = \"claude\"\n[tools.claude]\nmodel = \"opus\"\n")
	if err != nil {
		t.Fatal(err)
	}
	more := append([]Rule{{Key: "codex", Default: Tool{Command: "codex", View: "built-in", Mode: "ask"}}}, rules...)
	c.Tools["codex"] = more[0].Default
	got, err := c.Chosen(more)
	if got.Orchestrator != "claude" || got.Tools["claude"].Model != "opus" || got.LeadModels["claude"] != "opus" || got.LeadModels["codex"] != "" || err != nil {
		t.Errorf("without a choice: %+v", got)
	}
	choose := func(change func(*Choices)) {
		t.Helper()
		if err := Choose(change); err != nil {
			t.Fatal(err)
		}
	}
	choose(func(x *Choices) { x.Orchestrator, x.LeadModels["codex"] = "codex", "gpt-mini" })
	choose(func(x *Choices) { x.Models["claude"] = "haiku" })
	got, _ = c.Chosen(more)
	if got.Orchestrator != "codex" || got.LeadModels["codex"] != "gpt-mini" || got.Tools["codex"].Model != "" || got.Tools["claude"].Model != "haiku" || got.LeadModels["claude"] != "opus" {
		t.Errorf("with choices: %+v", got)
	}
	if c.Tools["claude"].Model != "opus" {
		t.Error("the choice changed the settings that it was put over")
	}
	if i, err := os.Stat(ChoicesPath()); err != nil || i.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", i.Mode(), err)
	}
	choose(func(x *Choices) { x.Models["claude"] = "" })
	if got, _ = c.Chosen(more); got.Tools["claude"].Model != "opus" || got.Orchestrator != "codex" {
		t.Errorf("after one was taken back: %+v", got)
	}
}

// Nothing in the file keeps a window from opening, or gets into a command.
func TestChoicesThatDoNotFit(t *testing.T) {
	c, err := load(t, "")
	if err != nil {
		t.Fatal(err)
	}
	c.Orchestrator = "claude"
	for text, notice := range map[string]bool{
		`{"orchestrator":"antigravity"}`:                                              false,
		`{"orchestrator":"other","models":{"other":"x","antigravity":"x"},"later":1}`: false,
		`{"models":{"claude":"--dangerous"},"orchestrator_models":{"claude":"-x"}}`:   false,
		`{"models":{"claude":"a\nb"},"orchestrator_models":{"claude":"\u001b[2J"}}`:   false,
		`{"models":{"claude":" "}`:                                                    true,
		`{"models":["claude"]}`:                                                       true,
		``:                                                                            true,
	} {
		home(t)
		if err := os.MkdirAll(filepath.Dir(ChoicesPath()), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ChoicesPath(), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := c.Chosen(rules)
		if got.Orchestrator != "claude" || got.Tools["claude"].Model != "" || got.LeadModels["claude"] != "" || len(got.Tools) != len(c.Tools) || got.Tools["antigravity"].Model != "" {
			t.Errorf("%s: %+v", text, got)
		}
		if notice != (err != nil && strings.Contains(err.Error(), "choices.json")) {
			t.Errorf("%s: it says %v", text, err)
		}
		// The next choice repairs it.
		if err := Choose(func(x *Choices) { x.Models["claude"] = "opus" }); err != nil {
			t.Fatal(err)
		}
		if got, err = c.Chosen(rules); got.Tools["claude"].Model != "opus" || err != nil {
			t.Errorf("%s: after a choice %+v, %v", text, got, err)
		}
	}
}

// What was chosen in a window wins over the settings.
func TestChoices(t *testing.T) {
	home(t)
	set, err := load(t, "theme = \"own\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if c, err := set.Chosen(rules); err != nil || c.Theme != "own" {
		t.Errorf("without a choice: %q %v", c.Theme, err)
	}
	if err := Choose(func(c *Choices) { c.Theme = "omarchy" }); err != nil {
		t.Fatal(err)
	}
	if c, err := set.Chosen(rules); err != nil || c.Theme != "omarchy" || set.Theme != "own" {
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
		if c, err := set.Chosen(rules); err != nil || strings.Join(c.Tiles, " ") != want || c.Theme != "omarchy" {
			t.Errorf("%q: %q %q %v", tiles, c.Tiles, c.Theme, err)
		}
	}

	// Nothing in the file keeps a window from opening.
	for text, broken := range map[string]bool{`{"theme": "purple", "other": 5}`: false, `{"theme": 7}`: true, `{"th`: true} {
		if err := os.WriteFile(ChoicesPath(), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		c, err := set.Chosen(rules)
		if c.Theme != "own" || (err != nil) != broken || broken && !strings.Contains(err.Error(), "~/.local/share/borderline-prototype/choices.json") {
			t.Errorf("%s: %q %v", text, c.Theme, err)
		}
	}
	if err := Choose(func(c *Choices) { c.Theme = "omarchy" }); err != nil {
		t.Fatal(err)
	}
	if c, err := set.Chosen(rules); err != nil || c.Theme != "omarchy" {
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
