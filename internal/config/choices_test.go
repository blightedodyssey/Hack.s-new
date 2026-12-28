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

// What was chosen in a window wins over the settings, and the settings count
// again once a choice is taken back.
func TestChoices(t *testing.T) {
	home(t)
	c, err := load(t, "orchestrator = \"claude\"\n[tools.claude]\nmodel = \"opus\"\n")
	if err != nil {
		t.Fatal(err)
	}
	more := append([]Rule{{Key: "codex", Default: Tool{Command: "codex", View: "built-in", Mode: "ask"}}}, rules...)
	c.Tools["codex"] = more[0].Default
	got := c.Chosen(more)
	if got.Orchestrator != "claude" || got.Tools["claude"].Model != "opus" || got.LeadModels["claude"] != "opus" || got.LeadModels["codex"] != "" || got.Notices != nil {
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
	got = c.Chosen(more)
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
	if got = c.Chosen(more); got.Tools["claude"].Model != "opus" || got.Orchestrator != "codex" {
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
		got := c.Chosen(rules)
		if got.Orchestrator != "claude" || got.Tools["claude"].Model != "" || got.LeadModels["claude"] != "" || len(got.Tools) != len(c.Tools) || got.Tools["antigravity"].Model != "" {
			t.Errorf("%s: %+v", text, got)
		}
		if said := strings.Join(got.Notices, ""); notice != strings.Contains(said, "choices.json") {
			t.Errorf("%s: it says %q", text, said)
		}
		// The next choice repairs it.
		if err := Choose(func(x *Choices) { x.Models["claude"] = "opus" }); err != nil {
			t.Fatal(err)
		}
		if got = c.Chosen(rules); got.Tools["claude"].Model != "opus" || got.Notices != nil {
			t.Errorf("%s: after a choice %+v", text, got)
		}
	}
}
