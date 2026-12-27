package ui

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/config"
)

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
