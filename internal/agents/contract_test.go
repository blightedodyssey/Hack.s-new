package agents

import (
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider/contracttest"
)

// Every agent with a built-in view is tested here by itself, so a new one
// can't be forgotten.
func TestEveryAdapterKeepsItsPromises(t *testing.T) {
	for _, a := range All {
		// A Locked one needs a copy and its lock, and its protocol has no
		// questions and no auto mode. cmd/borderline tests it in the window.
		if a.Start != nil && !a.Locked {
			t.Run(a.Key, func(t *testing.T) { contracttest.Run(t, a.Command, a.Start) })
		}
	}
}
