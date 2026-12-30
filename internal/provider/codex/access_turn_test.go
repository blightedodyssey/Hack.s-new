package codex

import (
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// A plain yes to more access is sent with the scope "turn", so the box says
// how long a yes lasts.
func TestExtraAccessSaysHowLong(t *testing.T) {
	w := wire(t, provider.Ask)
	w.hear(`{"id":0,"method":"item/permissions/requestApproval","params":{"threadId":"me","itemId":"c","permissions":{"network":{"enabled":true}}}}`)
	var a provider.Approval
	for _, e := range w.events() {
		if x, ok := e.(provider.Approval); ok {
			a = x
		}
	}
	if a.ID != "0" {
		t.Fatal("no approval")
	}
	if err := w.Approve("0", provider.Allow); err != nil {
		t.Fatal(err)
	}
	if sent := w.sent(); !strings.Contains(sent, `"scope":"turn"`) {
		t.Fatalf("a yes is no longer for the turn: %s", sent)
	}
	if all := a.Question + "\n" + a.Warning + "\n" + a.Reason; !strings.Contains(all, "rest of this turn") {
		t.Errorf("a yes gives this access for the rest of the turn, but the box does not say so:\n%s", all)
	}
}
