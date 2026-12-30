package ui

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// A model that the tool took is kept for the next windows, by tool. One that it
// refused is not.
func TestAChosenModelIsKept(t *testing.T) {
	b := window(t, 120, 40, 1)
	b.event(0, provider.Ready{Model: "opus", Models: []provider.Model{{ID: "opus", Name: "Opus"}, {ID: "tiny", Name: "Tiny"}}})
	p := b.panes[0]
	saved := func() map[string]string {
		t.Helper()
		var c config.Choices
		if data, err := os.ReadFile(config.ChoicesPath()); err == nil {
			if err := json.Unmarshal(data, &c); err != nil {
				t.Fatal(err)
			}
		}
		return c.Models
	}
	b.keys("ctrl+]")
	b.write("m2")
	b.keys("enter")
	b.event(0, provider.ModelChanged{Model: "opus", Answer: true, For: "tiny", Refused: "no such model"})
	if got := saved(); len(got) != 0 {
		t.Errorf("a refused model is kept: %v", got)
	}
	b.keys("ctrl+]")
	b.write("m2")
	b.keys("enter")
	b.event(0, provider.ModelChanged{Model: "tiny", Answer: true, For: "tiny"})
	if got := saved(); got[p.Key] != "tiny" || len(got) != 1 {
		t.Errorf("kept %v", got)
	}
}
