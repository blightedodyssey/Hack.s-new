package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

func TestWarningStaysWithAnApproval(t *testing.T) {
	for _, w := range []int{200, 120, 80} {
		for _, warning := range []string{"Outside this agent's folder", "May leave the sandbox"} {
			b := window(t, w, 30, 3)
			b.event(0, provider.Approval{ID: "1", Question: "Run this command?", Warning: warning, Subject: strings.Repeat("echo hello\n", 60), Reason: "The tool's reason"})
			for page := 0; ; page++ {
				b.shows(warning)
				k := b.pane().ask()
				if k.more == 0 {
					break
				}
				if page > 60 || k.visible == 0 {
					t.Fatalf("cannot read the whole command at %d", w)
				}
				b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
			}
			b.shows("The tool's reason")
		}
	}
}

func TestPromptFollowsTheApproval(t *testing.T) {
	b := window(t, 80, 24, 3)
	b.event(0, provider.Approval{ID: "x", Question: "Run?", Subject: strings.Repeat("echo hello\n", 40)})
	b.hides("y or n")
	b.shows("PgDn to read the rest")
	for range 60 {
		if b.pane().ask().more == 0 {
			break
		}
		b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	b.shows("y or n and Enter")
}
