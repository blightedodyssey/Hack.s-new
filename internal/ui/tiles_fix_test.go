package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/session"
)

func installCLIStubs(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		p := filepath.Join(os.Getenv("PATH"), name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\nsleep 30\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

func reopenBench(t *testing.T, b *bench, sid string) *bench {
	t.Helper()
	if err := session.Remember(b.dir, session.Trust{At: b.time}); err != nil {
		t.Fatal(err)
	}
	loaded, err := session.Load(sid)
	if err != nil {
		t.Fatal(err)
	}
	app2, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: loaded})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app2.saver.wait() })
	b2 := &bench{T: t, App: app2, time: b.time.Add(time.Minute)}
	app2.clock = func() time.Time { return b2.time }
	app2.after = func(time.Duration, func() tea.Msg) tea.Cmd { return nil }
	b2.do(tea.WindowSizeMsg{Width: 200, Height: 50})
	b2.run(app2.Init())
	return b2
}

// A tile holding a pending hand-over is not empty: replacing it must put it
// aside and bring the pending hand-over back with it.
func TestSwitchUnusedBuiltInTileWithPendingHandOver(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	b.panes[1].Start = b.opt.Agents[1].Start
	installCLIStubs(t, "pi")
	t.Cleanup(func() { b.Close() })

	b.put(b.panes[0].tree.Path, "handed.txt", "from claude\n")
	b.keys("ctrl+]", "h")
	b.pick("Codex")
	codex := b.pane()
	if codex.Key != "codex" || codex.gift == nil {
		t.Fatalf("expected Codex with pending gift, got %s gift=%v", codex.Name, codex.gift)
	}

	b.keys("ctrl+]", "p")
	b.pick("Pi")
	if strings.Contains(b.screen(), "Nothing was said in Codex's tile, so it is closed.") {
		t.Fatalf("dialog wrongly claimed Codex would be closed:\n%s", b.screen())
	}
	b.shows("Codex is put aside")
	b.pick("In this tile, instead of Codex")
	b.tiles("Claude Code, Pi | Codex")
	if codex.gift == nil {
		t.Fatal("pending hand-over was dropped when Codex was put aside")
	}

	// Bring Codex back from aside and send a prompt with the pending hand-over.
	b.keys("ctrl+]", "p")
	b.pick("Codex, as you left it")
	b.pick("In this tile, instead of Pi")
	b.isReady()
	b.tiles("Claude Code, Codex | ")
	if b.pane() != codex || codex.gift == nil {
		t.Fatalf("Codex came back without its pending hand-over: pane=%s gift=%v", b.pane().Name, codex.gift)
	}
	b.write("use it")
	b.keys("enter")
	if got := codex.sess.(*puppet).told(); !strings.Contains(got, "Claude Code") || !strings.Contains(got, "use it") {
		t.Fatalf("Codex did not receive handed-over work after returning from aside: %q", got)
	}
	if _, err := os.Stat(filepath.Join(codex.tree.Path, "handed.txt")); err != nil {
		t.Fatalf("handed.txt was not placed into Codex's copy: %v", err)
	}
}

// Handing files over to an unused CLI-only tile makes that tile non-empty:
// replacing it must say it is put aside (not closed) and keep it in aside.
func TestSwitchUnusedCLITileWithHandedOverFiles(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	installCLIStubs(t, "opencode", "pi")
	t.Cleanup(func() { b.Close() })

	b.setFocus(true, 1)
	b.openTool("OpenCode", "In this tile, instead of Codex")
	b.tiles("Claude Code, OpenCode | ")

	b.setFocus(true, 0)
	b.put(b.panes[0].tree.Path, "handed.txt", "from claude\n")
	b.keys("ctrl+]", "h")
	b.pick("OpenCode")
	oc := b.pane()
	if oc.Key != "opencode" {
		t.Fatalf("focused %s, want OpenCode", oc.Name)
	}
	if _, err := os.Stat(filepath.Join(oc.tree.Path, "handed.txt")); err != nil {
		t.Fatalf("handed.txt was not placed into OpenCode's copy: %v", err)
	}

	b.keys("ctrl+]", "p")
	b.pick("Pi")
	if strings.Contains(b.screen(), "Nothing was said in OpenCode's tile, so it is closed.") {
		t.Fatalf("dialog wrongly claimed OpenCode would be closed:\n%s", b.screen())
	}
	b.shows("OpenCode is put aside")
	b.pick("In this tile, instead of OpenCode")
	b.tiles("Claude Code, Pi | OpenCode")
	if _, err := os.Stat(filepath.Join(oc.tree.Path, "handed.txt")); err != nil {
		t.Fatalf("handed.txt was lost from OpenCode's copy: %v", err)
	}
}

// If closing an apparently unused tile fails because its copy holds unkept
// files, Border-line must tell the person that the tile was only put aside
// instead of hiding the failure.
func TestFailedRemovalWhenReplacingTileIsNotHidden(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	b.panes[1].Start = b.opt.Agents[1].Start
	installCLIStubs(t, "pi")
	t.Cleanup(func() { b.Close() })

	b.setFocus(true, 1)
	codex := b.pane()
	// Write a file directly into Codex's copy without updating codex.files,
	// so pickPlace sees it as unused and tries closeFor -> Remove(Loss{}).
	b.put(codex.tree.Path, "surprise.txt", "keep me\n")

	b.openTool("Pi", "In this tile, instead of Codex")
	b.tiles("Claude Code, Pi | Codex")
	b.shows("Codex is only put aside. Nothing was deleted")
	if _, err := os.Stat(filepath.Join(codex.tree.Path, "surprise.txt")); err != nil {
		t.Fatalf("surprise.txt was deleted despite failed removal: %v", err)
	}
}

// After Keep -> Close (when no unkept work remains), git must have no leftover
// refs/borderline/* refs, a resumed copy must pick up later edits in the
// project folder, and the tile log must not offer Ctrl+] x when undo is gone.
// When unkept work kept the copy on disk across Close -> resume, Ctrl+] x must
// still undo the kept work.
func TestCloseAndResumeAfterKeep(t *testing.T) {
	for _, aside := range []bool{false, true} {
		name := "open"
		if aside {
			name = "aside"
		}
		t.Run("fresh copy and no leftover refs/"+name, func(t *testing.T) {
			b := copies(t, 200, 50, 2).installed()
			installCLIStubs(t, "pi")
			claude := b.panes[0]
			b.kept(0, "kept.txt")
			if !b.has("kept.txt") {
				t.Fatal("kept.txt not in project folder after keep")
			}
			if aside {
				b.openTool("Pi", "In this tile, instead of Claude Code")
				b.tiles("Pi, Codex | Claude Code")
			}
			sid := b.sess.ID
			tree := *claude.tree
			b.Close()
			if tree.Exists() {
				t.Fatal("worktree folder stayed on disk after Close")
			}
			out, err := exec.Command("git", "-C", b.dir, "for-each-ref", "refs/borderline").CombinedOutput()
			if err != nil {
				t.Fatalf("git for-each-ref: %v: %s", err, out)
			}
			if strings.TrimSpace(string(out)) != "" {
				t.Errorf("leftover refs/borderline after Close:\n%s", out)
			}

			// Person changes the project folder while Border-line is closed.
			b.put(b.dir, "later.txt", "added later\n")
			b.put(b.dir, "kept.txt", "changed later\n")

			b2 := reopenBench(t, b, sid)
			defer b2.Close()
			if aside {
				b2.keys("ctrl+]", "p")
				b2.pick("Claude Code, as you left it")
				b2.pick("In this tile, instead of Pi")
			}

			var resumed *pane
			for _, p := range b2.panes {
				if p.Key == "claude" {
					resumed = p
					break
				}
			}
			if resumed == nil || resumed.tree == nil {
				t.Fatalf("Claude Code tile or copy missing after resume")
			}
			if got, err := os.ReadFile(filepath.Join(resumed.tree.Path, "later.txt")); err != nil || string(got) != "added later\n" {
				t.Fatalf("resumed copy missing later.txt: got=%q err=%v", got, err)
			}
			if got, err := os.ReadFile(filepath.Join(resumed.tree.Path, "kept.txt")); err != nil || string(got) != "changed later\n" {
				t.Fatalf("resumed copy has stale kept.txt: got=%q err=%v", got, err)
			}
			for _, e := range resumed.log {
				if strings.Contains(e.Text, "takes that back out") {
					t.Fatalf("tile log still offers Ctrl+] x after copy was replaced: %q", e.Text)
				}
			}
			// Notice itself is preserved without the stale undo offer.
			if !strings.Contains(b2.screen(), "not committed.") {
				t.Fatalf("keep notice was lost from tile log:\n%s", b2.screen())
			}
		})
	}

	t.Run("undo still works when copy stayed for unkept work", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		claude := b.panes[0]
		b.kept(0, "kept.txt")
		// Leave an unkept file so Close keeps Claude's copy and undo history.
		b.put(claude.tree.Path, "wip.txt", "still working\n")
		sid := b.sess.ID
		tree := *claude.tree
		b.Close()
		if !tree.Exists() {
			t.Fatal("copy with unkept work was removed on Close")
		}

		b2 := reopenBench(t, b, sid)
		defer b2.Close()
		b2.yes("x")
		b2.shows("Took Claude Code's last changes back out")
		if b2.has("kept.txt") {
			t.Fatal("kept.txt was not removed from project folder by Ctrl+] x after resume")
		}
	})

	t.Run("undo still works after put aside and bring back in same session", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		installCLIStubs(t, "pi")
		t.Cleanup(func() { b.Close() })
		b.kept(0, "kept.txt")
		b.openTool("Pi", "In this tile, instead of Claude Code")
		b.tiles("Pi, Codex | Claude Code")

		b.keys("ctrl+]", "p")
		b.pick("Claude Code, as you left it")
		b.pick("In this tile, instead of Pi")
		b.yes("x")
		b.shows("Took Claude Code's last changes back out")
		if b.has("kept.txt") {
			t.Fatal("kept.txt was not removed by Ctrl+] x after returning from aside")
		}
	})

	t.Run("does not offer undo when copy is cleaned externally before resume", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		claude := b.panes[0]
		b.kept(0, "kept.txt")
		b.put(claude.tree.Path, "wip.txt", "still working\n")
		sid := b.sess.ID
		tree := *claude.tree
		b.Close()
		// Simulate borderline clean deleting the kept copy before resume.
		if err := tree.Remove(tree.Loss()); err != nil {
			t.Fatal(err)
		}

		b2 := reopenBench(t, b, sid)
		defer b2.Close()
		for _, e := range b2.panes[0].log {
			if strings.Contains(e.Text, "takes that back out") {
				t.Fatalf("tile log still offers Ctrl+] x when undo is unavailable: %q", e.Text)
			}
		}
	})
}

// Quitting removes a clean copy whose last keep can still be taken back out, so
// it asks first. With work that is not in the folder the copy stays and undo
// goes on working, so there is nothing to ask.
func TestQuitWarnsBeforeUndoLost(t *testing.T) {
	b := copies(t, 220, 60, 2).installed()
	t.Cleanup(func() { b.Close() })
	b.kept(0, "kept.txt")

	b.keys("ctrl+]", "q")
	if b.dialog == nil {
		t.Fatalf("quitting did not ask first:\n%s", b.screen())
	}
	b.shows("Quit now?", "Claude Code has kept work", "Quitting removes its copy", "Quit anyway")
	b.pick("Stay")
	if b.dialog != nil {
		t.Fatal("Stay did not close the question")
	}

	b.put(b.panes[0].tree.Path, "wip.txt", "still working\n")
	b.keys("ctrl+]", "q")
	if b.dialog != nil {
		t.Fatalf("it asked though the copy stays for the work in it:\n%s", b.screen())
	}
}
