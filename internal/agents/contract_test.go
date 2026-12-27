package agents

import (
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider/contracttest"
)

// Every agent with a built-in view is tested here by itself, so a new one
// can't be forgotten.
func TestEveryAdapterKeepsItsPromises(t *testing.T) {
	for _, a := range All {
		if a.Start != nil {
			t.Run(a.Key, func(t *testing.T) { contracttest.Run(t, a.Command, a.Start) })
		}
	}
}
