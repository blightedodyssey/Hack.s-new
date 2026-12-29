package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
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

// Quitting after a keep removes a clean copy and its undo refs, so Ctrl+] q
// must warn plainly that kept work stays in the folder but can't be undone
// with Ctrl+] x afterwards, and let the person stay. If unkept work keeps the
// copy on disk, undo survives and no extra quit warning is shown.
func TestQuitWarnsBeforeUndoLost(t *testing.T) {
	runQuit := func(b *bench) (quit bool) {
		b.keys("ctrl+]")
		cmd := b.update(press("q"))
		var step func(tea.Cmd)
		step = func(c tea.Cmd) {
			if c == nil {
				return
			}
			msg := c()
			switch m := msg.(type) {
			case nil:
			case tea.QuitMsg:
				quit = true
			case tea.BatchMsg:
				for _, sub := range m {
					step(sub)
				}
			default:
				step(b.update(m))
			}
		}
		step(cmd)
		return quit
	}

	for _, aside := range []bool{false, true} {
		name := "open"
		if aside {
			name = "aside"
		}
		t.Run(name, func(t *testing.T) {
			b := copies(t, 200, 50, 2).installed()
			installCLIStubs(t, "pi")
			t.Cleanup(func() { b.Close() })

			b.kept(0, "kept.txt")
			if aside {
				b.openTool("Pi", "In this tile, instead of Claude Code")
				b.tiles("Pi, Codex | Claude Code")
			}

			if runQuit(b) {
				t.Fatalf("Ctrl+] q quit without warning after a keep (%s)", name)
			}
			b.shows("Quit now?", "What you kept from Claude Code stays in your folder", "Ctrl+] x", "Stay")

			// Before answer.Pause elapses, "2" + Enter must not quit: "2" is
			// treated as a sentence and Enter is blocked until cleared.
			b.keys("2")
			if cmd := b.update(press("enter")); cmd != nil {
				if _, ok := cmd().(tea.QuitMsg); ok {
					t.Fatalf("2 + Enter quit before answer.Pause elapsed (%s)", name)
				}
			}
			if b.dialog == nil {
				t.Fatalf("dialog closed before answer.Pause elapsed (%s)", name)
			}
			b.keys("backspace")

			// Choosing Stay after the pause keeps the window open.
			b.later(answer.Pause)
			b.pick("Stay")
			if b.dialog != nil {
				t.Fatalf("dialog remained open after Stay (%s)", name)
			}

			// Quitting again and confirming actually returns tea.Quit.
			if runQuit(b) {
				t.Fatalf("second Ctrl+] q quit without warning (%s)", name)
			}
			b.screen() // a yes only counts after the box was drawn
			b.later(answer.Pause)
			var gotQuit bool
			b.keys("down")
			if cmd := b.update(press("enter")); cmd != nil {
				if _, ok := cmd().(tea.QuitMsg); ok {
					gotQuit = true
				}
			}
			if !gotQuit || b.dialog != nil {
				t.Fatalf("choosing Quit did not quit: gotQuit=%v dialog=%v", gotQuit, b.dialog != nil)
			}
		})
	}

	t.Run("typing while looking at copies keeps sentence protection", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		t.Cleanup(func() { b.Close() })
		b.kept(0, "kept.txt")

		b.keys("ctrl+]")
		cmd := b.update(press("q"))
		if cmd == nil || b.dialog == nil {
			t.Fatalf("expected late quit dialog while git checks copies")
		}
		b.shows("Quit now?", "Looking at the copies…")

		// Person keeps typing while git is still looking at the copies.
		b.keys("2")
		// Git finishes and fills the dialog via a.found.
		if next := b.update(cmd()); next != nil {
			t.Fatalf("unexpected command on quitMsg: %v", next)
		}
		b.later(answer.Pause)
		// Enter must still be blocked because typing started before the choices appeared.
		if next := b.update(press("enter")); next != nil {
			if _, ok := next().(tea.QuitMsg); ok {
				t.Fatalf("Enter quit despite typing while Looking at the copies… was open")
			}
		}
		if b.dialog == nil {
			t.Fatalf("dialog closed despite sentence protection")
		}
		b.shows("A question is open. Press an arrow to choose")
	})

	t.Run("no undo warning when unkept work keeps the copy, but names unapplied files", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		t.Cleanup(func() { b.Close() })
		b.kept(0, "kept.txt")
		b.put(b.panes[0].tree.Path, "wip.txt", "still working\n")

		if runQuit(b) || b.dialog == nil {
			t.Fatalf("Ctrl+] q did not warn about unapplied file wip.txt:\n%s", b.screen())
		}
		b.shows("Quit now?", "Claude Code has 1 file not in your folder yet.", "2 Quit", "stay where they are")
		b.hides("What you kept from Claude Code stays in your folder")
		b.hides("Stop and quit")
	})

	t.Run("small window warns without git and second Ctrl+C quits", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		t.Cleanup(func() { b.Close() })
		b.kept(0, "kept.txt")

		b.do(tea.WindowSizeMsg{Width: 31, Height: 13})
		b.keys("ctrl+c")
		if !strings.Contains(b.flashText, "What you kept stays in your folder") || !strings.Contains(b.flashText, "Ctrl+] x") {
			t.Fatalf("small window flash did not warn about kept work undo: %q", b.flashText)
		}
		cmd := b.update(press("ctrl+c"))
		if cmd == nil {
			t.Fatal("second Ctrl+C in small window did not quit")
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("second Ctrl+C returned %T, want tea.QuitMsg", cmd())
		}
	})
}

// Quitting while a keep is still running must warn before Close finishes the
// keep and removes the copy, both on a first keep and on a second keep.
func TestQuitWarnsWhileKeepIsRunning(t *testing.T) {
	runQuit := func(b *bench) (quit bool) {
		b.keys("ctrl+]")
		cmd := b.update(press("q"))
		var step func(tea.Cmd)
		step = func(c tea.Cmd) {
			if c == nil {
				return
			}
			msg := c()
			switch m := msg.(type) {
			case nil:
			case tea.QuitMsg:
				quit = true
			case tea.BatchMsg:
				for _, sub := range m {
					step(sub)
				}
			default:
				step(b.update(m))
			}
		}
		step(cmd)
		return quit
	}

	for _, second := range []bool{false, true} {
		name := "first keep in flight"
		if second {
			name = "second keep in flight"
		}
		t.Run(name, func(t *testing.T) {
			b := copies(t, 200, 50, 2).installed()
			t.Cleanup(func() { b.Close() })

			if second {
				b.kept(0, "first.txt")
			}
			b.put(b.panes[0].tree.Path, "kept.txt", "x\n")
			b.keys("ctrl+]", "k")
			b.later(answer.Pause)
			b.keys("2")
			// Start the keep without running its background errand yet.
			keepCmd := b.update(press("enter"))
			if keepCmd == nil || !b.panes[0].moving {
				t.Fatalf("expected keep to be running: cmd=%v moving=%v", keepCmd != nil, b.panes[0].moving)
			}

			if runQuit(b) {
				t.Fatalf("Ctrl+] q quit without warning while keep was running (%s)", name)
			}
			b.shows("Quit now?", "What you kept from Claude Code stays in your folder", "Ctrl+] x", "Stay")

			// Answer pause must still protect the warning box.
			b.keys("2")
			if cmd := b.update(press("enter")); cmd != nil {
				if _, ok := cmd().(tea.QuitMsg); ok {
					t.Fatalf("2 + Enter quit before answer.Pause elapsed (%s)", name)
				}
			}
			if b.dialog == nil {
				t.Fatalf("dialog closed before answer.Pause elapsed (%s)", name)
			}
			b.keys("backspace")
			b.later(answer.Pause)
			b.pick("Stay")

			// Let the keep finish cleanly before cleanup.
			b.run(keepCmd)
			if !b.has("kept.txt") {
				t.Fatalf("kept.txt did not land in folder after keep finished")
			}
		})
	}
}

// Replacing an OpenCode tile that was handed work and never typed in must put
// it aside instead of closing it after a keep, so Ctrl+] x undo is preserved.
func TestReplaceOpenCodeAfterHandedKeepPreservesUndo(t *testing.T) {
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
	if !oc.saved().Empty() {
		t.Fatalf("precondition failed: expected OpenCode session to be empty (never typed in)")
	}

	b.yes("k")
	if !b.has("handed.txt") {
		t.Fatal("handed.txt was not kept from OpenCode")
	}
	if oc.files != 0 {
		t.Fatalf("expected oc.files == 0 after keep, got %d", oc.files)
	}

	b.keys("ctrl+]", "p")
	b.pick("Pi")
	if strings.Contains(b.screen(), "Nothing was said in OpenCode's tile, so it is closed.") {
		t.Fatalf("dialog wrongly claimed OpenCode would be closed after a keep:\n%s", b.screen())
	}
	b.shows("OpenCode is put aside")
	b.pick("In this tile, instead of OpenCode")
	b.tiles("Claude Code, Pi | OpenCode")
	if oc.tree == nil || !oc.tree.Exists() {
		t.Fatal("OpenCode's copy was removed when replacing the tile")
	}

	// Bring OpenCode back and verify Ctrl+] x still undoes the keep.
	b.keys("ctrl+]", "p")
	b.pick("OpenCode, as you left it")
	b.pick("In this tile, instead of Pi")
	b.yes("x")
	b.shows("Took OpenCode's last changes back out")
	if b.has("handed.txt") {
		t.Fatal("handed.txt was not removed by Ctrl+] x after returning OpenCode from aside")
	}
}

// The small window's Ctrl+C warning must reflect real git state, not log text:
// it warns even after 1500+ log entries evict the keep notice, does not warn
// after undo or when unkept work keeps the copy, warns while a keep is running,
// and never quits on a second Ctrl+C before the async check finishes.
func TestSmallWindowQuitWarning(t *testing.T) {
	t.Run("warns after 1500 log entries evict keep notice", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		t.Cleanup(func() { b.Close() })
		b.kept(0, "kept.txt")
		for range maxEntries + 50 {
			b.panes[0].say("filler")
		}

		b.do(tea.WindowSizeMsg{Width: 31, Height: 13})
		b.keys("ctrl+c")
		if !strings.Contains(b.flashText, "What you kept stays in your folder") || !strings.Contains(b.flashText, "Ctrl+] x") {
			t.Fatalf("small window missed undo warning after log eviction: %q", b.flashText)
		}
		cmd := b.update(press("ctrl+c"))
		if cmd == nil {
			t.Fatal("second Ctrl+C did not quit")
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("second Ctrl+C returned %T, want tea.QuitMsg", cmd())
		}
	})

	t.Run("no warning after undo took the keep back", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		t.Cleanup(func() { b.Close() })
		b.kept(0, "kept.txt")
		b.yes("x")
		b.shows("Took Claude Code's last changes back out")

		b.do(tea.WindowSizeMsg{Width: 31, Height: 13})
		b.keys("ctrl+c")
		if !strings.Contains(b.flashText, "Press Ctrl+C again to quit.") {
			t.Fatalf("missing quit prompt: %q", b.flashText)
		}
		if strings.Contains(b.flashText, "What you kept stays in your folder") {
			t.Fatalf("small window wrongly warned after undo took keep back: %q", b.flashText)
		}
	})

	t.Run("no warning when unkept work keeps the copy", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		t.Cleanup(func() { b.Close() })
		b.kept(0, "kept.txt")
		b.put(b.panes[0].tree.Path, "wip.txt", "still working\n")

		b.do(tea.WindowSizeMsg{Width: 31, Height: 13})
		b.keys("ctrl+c")
		if !strings.Contains(b.flashText, "Press Ctrl+C again to quit.") {
			t.Fatalf("missing quit prompt: %q", b.flashText)
		}
		if strings.Contains(b.flashText, "What you kept stays in your folder") {
			t.Fatalf("small window wrongly warned when unkept work keeps copy: %q", b.flashText)
		}
	})

	t.Run("warns while a keep is running", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		t.Cleanup(func() { b.Close() })
		b.put(b.panes[0].tree.Path, "kept.txt", "x\n")
		b.keys("ctrl+]", "k")
		b.later(answer.Pause)
		b.keys("2")
		keepCmd := b.update(press("enter"))
		if keepCmd == nil || !b.panes[0].moving {
			t.Fatalf("expected keep to be running")
		}

		b.do(tea.WindowSizeMsg{Width: 31, Height: 13})
		b.keys("ctrl+c")
		if !strings.Contains(b.flashText, "What you kept stays in your folder") || !strings.Contains(b.flashText, "Ctrl+] x") {
			t.Fatalf("small window missed undo warning while keep was running: %q", b.flashText)
		}
		b.run(keepCmd)
	})

	t.Run("second Ctrl+C during async check does not quit before warning", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		t.Cleanup(func() { b.Close() })
		b.kept(0, "kept.txt")

		b.do(tea.WindowSizeMsg{Width: 31, Height: 13})
		checkCmd := b.update(press("ctrl+c"))
		if checkCmd == nil {
			t.Fatal("expected async check cmd on first Ctrl+C after keep")
		}
		if !strings.Contains(b.flashText, "Looking at the copies") {
			t.Fatalf("expected Looking at the copies flash, got %q", b.flashText)
		}
		// Pressing Ctrl+C again while git is still checking must not quit.
		if premature := b.update(press("ctrl+c")); premature != nil {
			if _, ok := premature().(tea.QuitMsg); ok {
				t.Fatal("second Ctrl+C quit before async copy check finished")
			}
		}
		// Once the check finishes, the warning is shown and the next Ctrl+C quits.
		b.run(checkCmd)
		if !strings.Contains(b.flashText, "What you kept stays in your folder") {
			t.Fatalf("expected undo warning after check completed, got %q", b.flashText)
		}
		cmd := b.update(press("ctrl+c"))
		if cmd == nil {
			t.Fatal("Ctrl+C after warning did not quit")
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("Ctrl+C after warning returned %T, want tea.QuitMsg", cmd())
		}
	})
}

// One quit box combines unapplied files and undo warnings, checks live git
// instead of stale counts, and skips tiles being closed for good.
func TestQuitUnifiedBoxForUnappliedFilesAndUndo(t *testing.T) {
	runQuit := func(b *bench) (quit bool) {
		b.keys("ctrl+]")
		cmd := b.update(press("q"))
		var step func(tea.Cmd)
		step = func(c tea.Cmd) {
			if c == nil {
				return
			}
			msg := c()
			switch m := msg.(type) {
			case nil:
			case tea.QuitMsg:
				quit = true
			case tea.BatchMsg:
				for _, sub := range m {
					step(sub)
				}
			default:
				step(b.update(m))
			}
		}
		step(cmd)
		return quit
	}

	t.Run("one box shows both undo and unapplied files from live git", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		t.Cleanup(func() { b.Close() })
		b.kept(0, "kept.txt")
		// Write directly into Codex's copy without running count() so p.files is still 0.
		b.put(b.panes[1].tree.Path, "fresh.txt", "just written\n")
		if b.panes[1].files != 0 {
			t.Fatalf("precondition failed: codex.files = %d", b.panes[1].files)
		}

		if runQuit(b) || b.dialog == nil {
			t.Fatalf("Ctrl+] q quit without showing unified box")
		}
		b.shows(
			"Quit now?",
			"Codex has 1 file not in your folder yet.",
			"What you kept from Claude Code stays in your folder",
			"2 Quit",
			"Conversations and changes so far stay where they are",
		)
		b.hides("Stop and quit")
		b.hides("are kept")

		// Small window Ctrl+C also reports both.
		b.keys("esc")
		b.do(tea.WindowSizeMsg{Width: 31, Height: 13})
		b.keys("ctrl+c")
		if !strings.Contains(b.flashText, "Codex has 1 file not in your folder yet.") || !strings.Contains(b.flashText, "What you kept stays in your folder") {
			t.Fatalf("small window flash missed unified warnings: %q", b.flashText)
		}
	})

	t.Run("tile being closed for good is not named in quit box", func(t *testing.T) {
		b := copies(t, 200, 50, 2).installed()
		t.Cleanup(func() { b.Close() })
		b.put(b.panes[1].tree.Path, "gone.txt", "x\n")
		b.panes[1].files = 1
		// Start closing Codex for good without letting its remove errand finish yet.
		closeCmd := b.closeFor(b.panes[1], b.panes[1].tree.Loss(), b.panes[0])
		if !b.aside[0].closing {
			t.Fatal("expected closing tile to be marked closing")
		}

		if !runQuit(b) || b.dialog != nil {
			t.Fatalf("Ctrl+] q warned about a tile already being closed for good:\n%s", b.screen())
		}
		b.run(closeCmd)
	})
}
