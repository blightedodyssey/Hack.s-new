package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/worktree"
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

// There is nothing to switch to, so a tool that sleeps goes on sleeping.
func TestAskingForAutoDoesNotStartALockedTool(t *testing.T) {
	b := window(t, 200, 50, 1)
	ag, _ := agents.Find("antigravity")
	p := b.newPane(ag, 0)
	b.insert(p, 1, 1)
	b.focus = 1
	p.dir, p.state = b.dir, asleep
	b.do(press("ctrl+]"))
	b.do(press("o"))
	if p.state != asleep || p.onReady != "" {
		t.Fatalf("state %d, then %q", p.state, p.onReady)
	}
	b.shows("has no auto mode here", "asks first, in its own copy")
	if screen := b.screen(); strings.Contains(screen, "without asking") {
		t.Fatalf("the tile says that it doesn't ask:\n%s", screen)
	}
}

func TestALockedToolWithoutAFreshCopy(t *testing.T) {
	b := window(t, 200, 50, 1)
	ag, _ := agents.Find("antigravity")
	p := b.newPane(ag, 0)
	b.insert(p, 1, 1)
	p.tree = &worktree.Tree{Root: b.dir, Path: b.dir + "/gone"}
	b.run(b.onFresh(freshMsg{p: p, at: place{tree: *p.tree}, err: errors.New("no room")}))
	if p.state != held || strings.Contains(p.why, "directly in your folder") || !strings.Contains(p.why, "only starts in a copy") {
		t.Fatalf("state %d: %s", p.state, p.why)
	}
}

// Antigravity has the shared MCP servers in its own settings and is not told of
// them again. But its lock has to know them, or none of them can run in there.
func TestALockKnowsTheServersInItsSettings(t *testing.T) {
	b := window(t, 200, 50, 1)
	if _, err := mcp.Change(func(l mcp.List) error {
		l["notes"] = mcp.Server{Name: "notes", Command: "notes-server", Everywhere: true}
		l["key"] = mcp.Server{Name: "key", Command: "key-server", Pass: []string{"KEY"}, Everywhere: true}
		l["other"] = mcp.Server{Name: "other", Command: "other-server", Projects: []string{b.dir}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ag, _ := agents.Find("antigravity")
	p := b.newPane(ag, 0)
	b.insert(p, 1, 1)
	var got provider.Options
	p.Start = func(o provider.Options) (provider.Session, error) {
		got = o
		return nil, errors.New("not in a test")
	}
	p.tree = &worktree.Tree{Root: b.dir, Path: b.dir}
	p.dir, p.command = b.dir, "/bin/true"
	b.run(b.start(p))
	if len(got.OwnServers) != 1 || got.OwnServers[0].Name != "notes" {
		t.Errorf("the lock knows %+v", got.OwnServers)
	}
	if len(got.Servers) != 0 {
		t.Errorf("it is told of %+v", got.Servers)
	}
}

// With copies switched off, only Antigravity has one, also when the session is
// opened again. It gives none to the others and holds none of them.
func TestTheCopyOfALockedToolIsNotForTheOthers(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	b.cfg.Worktrees = false
	ag, _ := agents.Find("antigravity")
	ag.Start = b.opt.Agents[0].Start
	if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), ag.Command), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	open := func(s *session.Session) *bench {
		t.Helper()
		a, err := New(Options{Dir: b.dir, Agents: append(slices.Clone(b.opt.Agents), ag), Config: b.cfg, Theme: b.theme, Session: s})
		if err != nil {
			t.Fatal(err)
		}
		c := &bench{T: t, App: a, time: b.time}
		a.clock, a.after = func() time.Time { return c.time }, b.after
		c.do(tea.WindowSizeMsg{Width: 200, Height: 50})
		c.run(a.begin())
		c.wakeTiles()
		t.Cleanup(func() { _ = a.saver.wait() })
		for i, p := range c.panes {
			if own := i == 2; p.sess == nil && !p.cli || (p.tree != nil) != own || (p.dir != b.dir) != own {
				t.Errorf("%s is %v in %s, with the copy %+v: %s", p.Name, p.state, p.dir, p.tree, p.why)
			}
		}
		return c
	}
	s := open(nil).snapshot()
	open(s)
	s.Tiles[0].Used, s.Tiles[1].Used = true, true
	at := s.Tiles[2].Tree.Path
	if c := open(s); c.panes[2].tree.Path != at {
		t.Errorf("Antigravity went on in %s, and not in %s", c.panes[2].tree.Path, at)
	}
	// Also when its own CLI has gone on in that copy.
	s.Tiles[2].View = "cli"
	c := open(s)
	if c.panes[2].tree.Path != at {
		t.Errorf("its own CLI went on in %s, and not in %s", c.panes[2].tree.Path, at)
	}
}
