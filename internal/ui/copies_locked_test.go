package ui

import (
	"testing"

	"github.com/blightedodyssey/hack.s/internal/agents"
)

// With copies switched off the others work in the folder. Antigravity still
// gets a copy before its built-in view starts, or does not start.
func TestALockedToolNeverWorksInTheFolder(t *testing.T) {
	b := window(t, 200, 50, 1)
	b.cfg.Worktrees = false
	ag, _ := agents.Find("antigravity")
	tool := b.cfg.Tools["antigravity"]
	tool.Command = "/bin/true" // it is never started
	b.cfg.Tools["antigravity"] = tool
	p := b.newPane(ag, 0)
	b.insert(p, 1, 1)
	p.dir, p.state = b.dir, asleep
	b.run(b.start(p))
	if p.state != held || p.sess != nil || p.coming != nil {
		t.Fatalf("state %d", p.state)
	}
	b.do(tickMsg{})
	b.shows("it only starts in")
	// Also when it is brought over from its own CLI.
	p.cli, p.state = true, asleep
	b.run(b.switchView(p))
	if p.cli || p.worksDirectly() || p.sess != nil {
		t.Fatalf("it works in the folder:\n%s", b.screen())
	}
}
