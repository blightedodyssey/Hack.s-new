package ui

import (
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// An orchestrator without Border-line's tools only talks about threads. So it is
// stopped, and the person hears why. Another agent can still do its own work.
func TestAnAgentWithoutTheTools(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.goTo(o)
	b.write("Improve the notes")
	b.keys("enter")
	b.say(o, provider.TurnStarted{})
	b.say(o, provider.Lacks{Why: "A rule forbids them."})
	b.shows("The orchestrator did not get Border-line's tools", "A rule forbids them.")
	has(t, b.told(o), "interrupt")

	c := b.panes[1]
	b.say(c, provider.TurnStarted{})
	n := len(c.log)
	b.say(c, provider.Lacks{Why: "A rule forbids them."})
	b.say(c, provider.Lacks{Why: "A rule forbids them."})
	hasNot(t, b.told(c), "interrupt")
	if len(c.log) != n+1 || c.state != working {
		t.Errorf("%s was told %d times, and is %v", c.Name, len(c.log)-n, c.state)
	}
}
