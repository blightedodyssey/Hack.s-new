package ui

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/config"
)

// What a person can't guess is explained in the help and in both documents.
func TestExplained(t *testing.T) {
	b := window(t, 200, 80, 3)
	b.help()
	texts := map[string]string{"the help": b.screen()}
	for _, name := range []string{"README.md", "docs/settings.md"} {
		doc, err := os.ReadFile("../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		texts[name] = string(doc)
	}
	for name, text := range texts {
		for _, want := range []string{"Ctrl+C", "5h 6%", "you trust the folder", "No is marked first"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s says nothing about %q", name, want)
			}
		}
	}
}

// Only Claude Code's auto mode asks a reviewer about everything. Codex's edits
// files and runs commands without one, so nothing may promise that for all.
func TestNobodyIsPromisedAReviewer(t *testing.T) {
	for _, x := range actions {
		if x.name == "mode" && (!strings.Contains(x.about, "auto") || strings.Contains(x.about, "reviewer")) {
			t.Errorf("the help says about %s: %s", x.key, x.about)
		}
	}
	doc, err := os.ReadFile("../../docs/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(doc), "\n") {
		if strings.HasPrefix(l, "| `mode` |") && (!strings.Contains(l, "auto") || strings.Contains(l, "reviewer")) {
			t.Errorf("docs/settings.md says: %s", l)
		}
	}
}

// The documentation lists every key and every setting, with the right key.
func TestDocsAreComplete(t *testing.T) {
	b, err := os.ReadFile("../../docs/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	for _, x := range actions {
		if !strings.Contains(doc, "| `"+x.name+"` | `"+x.key+"` |") {
			t.Errorf("docs/settings.md does not have %s on %s", x.name, x.key)
		}
	}
	for _, typ := range []reflect.Type{reflect.TypeFor[config.Config](), reflect.TypeFor[config.Tool]()} {
		for i := range typ.NumField() {
			name := typ.Field(i).Tag.Get("toml")
			if name == "-" {
				continue // not a setting
			}
			if !strings.Contains(doc, "\n"+name+" = ") && !strings.Contains(doc, "["+name+"]") && !strings.Contains(doc, "["+name+".") {
				t.Errorf("docs/settings.md does not explain %s", name)
			}
		}
	}
	// The example must be a valid settings file.
	_, rest, _ := strings.Cut(doc, "```toml\n")
	example, _, _ := strings.Cut(rest, "```")
	path := t.TempDir() + "/config.toml"
	if err := os.WriteFile(path, []byte(example), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path, agents.Rules())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bindings(c); err != nil {
		t.Error(err)
	}
}
