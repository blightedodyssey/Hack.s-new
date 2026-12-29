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

// Even in small windows with a long pinned warning, at least one detail row
// stays visible so the person can scroll through the warning and answer yes.
func TestSmallWindowApprovalWithPinnedWarningHasDetailRow(t *testing.T) {
	cases := []struct {
		name    string
		w, h, n int
		warning string
	}{
		{"40x16 long grantRoot", 40, 16, 1, "Outside this agent's folder · Also allows changes anywhere in /home/person/very/long/project/path/outside"},
		{"36x14 two tiles", 36, 14, 2, "Outside this agent's folder"},
		{"36x14 three tiles", 36, 14, 3, "May leave the sandbox"},
		{"32x14 two tiles", 32, 14, 2, "Outside this agent's folder"},
		{"32x14 three tiles", 32, 14, 3, "Allows access outside the sandbox"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := window(t, c.w, c.h, c.n)
			b.event(0, provider.Approval{
				ID:       "1",
				Question: "Make these edits?",
				Warning:  c.warning,
				Subject:  "/etc/x (new)",
				Reason:   "This also allows changes anywhere outside.",
			})
			b.screen()
			k := b.pane().ask()
			if k == nil || k.visible == 0 {
				t.Fatalf("%s: no detail row left (visible=%d):\n%s", c.name, k.visible, b.screen())
			}
			for page := 0; ; page++ {
				b.shows(c.warning[:12])
				if k.more == 0 {
					break
				}
				if page > 40 || k.visible == 0 {
					t.Fatalf("%s: could not scroll through approval (page=%d visible=%d):\n%s", c.name, page, k.visible, b.screen())
				}
				b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
				b.screen()
			}
			b.later(2 * 1e9)
			b.write("y")
			b.keys("enter")
			if b.pane().ask() != nil {
				t.Fatalf("%s: approval could not be answered yes:\n%s", c.name, b.screen())
			}
		})
	}
}
