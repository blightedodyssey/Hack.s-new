package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// Open the folder with a saved conversation. No process has said anything yet.
func quietWindow(t *testing.T, n int) *bench {
	b := window(t, 200, 50, n).installed()
	for i, p := range b.panes {
		p.sess, p.state, p.Start = nil, waiting, b.opt.Agents[i].Start
		p.id = p.Key + "-old"
		p.add("text", "", "Last answer in "+p.Name)
	}
	b.run(b.startHere(b.panes...))
	b.dirty = true
	b.View()
	for _, p := range b.panes {
		if p.sess != nil || p.tile != nil || p.coming != nil {
			t.Fatalf("%s started without a request", p.Name)
		}
		if s, _ := p.status(); s == "ready" || p.about() == "Signed in" {
			t.Fatal("said more than the tool knows")
		}
	}
	b.shows("Last answer in Claude Code")
	return b
}

func TestOnlyTheTileInUseStarts(t *testing.T) {
	b := quietWindow(t, 2)
	b.write("a")
	p := b.panes[0]
	if p.sess == nil || p.sess.ID() != "claude-old" || b.panes[1].sess != nil {
		t.Fatal("wrong tool or conversation")
	}
	b.write("bc")
	b.keys("enter")
	if len(p.waits()) != 1 {
		t.Fatal("the message did not wait")
	}
	b.event(0, provider.Ready{})
	b.event(0, provider.Ready{})
	if got := p.sess.(*puppet).told(); got != "send abc" {
		t.Errorf("received %q", got)
	}
}

func TestATileStartsForAPasteOrAMessage(t *testing.T) {
	b := quietWindow(t, 2)
	b.do(tea.PasteMsg{Content: "hello"})
	if b.panes[0].sess == nil || b.panes[1].sess != nil {
		t.Fatal("wrong tool after paste")
	}
	b.setAll(true)
	b.keys("enter")
	for i, p := range b.panes {
		if p.sess == nil {
			t.Fatalf("%s never started", p.Name)
		}
		b.event(i, provider.Ready{})
		if got := p.sess.(*puppet).told(); got != "send hello" {
			t.Errorf("received %q", got)
		}
	}
}

func TestAnUnsentMessageComesBack(t *testing.T) {
	b := quietWindow(t, 1)
	p := b.pane()
	p.Start = func(provider.Options) (provider.Session, error) { return nil, errors.New("could not load") }
	b.edit.Set("something to save")
	b.keys("enter")
	if b.edit.Empty() {
		b.keys("up")
	}
	if b.edit.String() != "something to save" || len(p.waits()) > 0 {
		t.Fatal("lost the message or left it queued")
	}
}

func TestFirstKeyAfterAProjectEdit(t *testing.T) {
	b := quietWindow(t, 1)
	b.place(b.dir, ".claude/settings.json", runsIt)
	b.write("2")
	if b.pane().sess != nil || b.dialog == nil || !strings.Contains(b.dialog.title, "changed") {
		t.Fatal("did not ask before starting")
	}
	if b.dialog.sel != 0 || b.edit.String() != "2" {
		t.Fatal("the first key went to the question")
	}
}

func TestModelListStartsJustOneTile(t *testing.T) {
	b := quietWindow(t, 2)
	b.keys("ctrl+]", "m")
	if b.panes[0].sess == nil || b.panes[1].sess != nil {
		t.Fatal("wrong tool for model list")
	}
	b.event(0, provider.Ready{Models: []provider.Model{{ID: "one", Name: "First"}}})
	b.shows("Model for Claude Code", "First")
}

func TestAskWhileMakingACopy(t *testing.T) {
	b := quietWindow(t, 1)
	p := b.pane()
	p.state = waiting
	b.write("hello")
	if p.sess != nil || p.coming != nil {
		t.Fatal("started before the copy was ready")
	}
	b.run(b.prepared(p))
	if p.sess == nil || b.edit.String() != "hello" {
		t.Fatal("lost the first keystroke")
	}
}

func TestEnterAndClickWakeACommandLine(t *testing.T) {
	for _, how := range []string{"enter", "click"} {
		t.Run(how, func(t *testing.T) {
			b := live{quietWindow(t, 2)}
			i := 0
			if how == "click" {
				i = 1
			}
			p := b.panes[i]
			p.cli = true
			b.env = nil
			starts, _ := b.lister(p.command)
			b.relayout()
			b.dirty = true
			b.View()
			b.shows("Press Enter or click")
			if how == "enter" {
				b.keys("enter")
			} else {
				b.do(tea.MouseClickMsg{Button: tea.MouseLeft, X: p.body.X + 2, Y: p.body.Y + 1})
			}
			b.started(1, starts)
			if p.tile == nil || p.used || b.pane() != p {
				t.Fatal("wake event went to the CLI")
			}
			b.waitFor("ready", func() string {
				if p.tile.Exited() {
					return "exited"
				}
				if strings.Contains(b.screen(), "ready") {
					return "ready"
				}
				return ""
			})
			if p.tile.Exited() {
				t.Fatal("the first Enter completed a read")
			}
		})
	}
}

func TestHandOverStartsOnlyTheReceiver(t *testing.T) {
	b := quietWindow(t, 2)
	b.keys("ctrl+]", "h", "1", "enter")
	p := b.panes[1]
	if p.sess == nil || b.panes[0].sess != nil || p.gift == nil {
		t.Fatal("the hand-over should wake the receiver with the work attached")
	}
	b.event(1, provider.Ready{})
	if got := p.sess.(*puppet).told(); got != "" {
		t.Fatalf("sent before Enter: %q", got)
	}
	b.keys("enter")
	if got := p.sess.(*puppet).told(); strings.Count(got, "send This is work handed over") != 1 || !strings.Contains(got, "Last answer in Claude Code") {
		t.Fatalf("hand-over delivered %q", got)
	}
}

func TestViewChangeWhileAsleep(t *testing.T) {
	b := quietWindow(t, 1)
	p := b.pane()
	b.keys("ctrl+]", "v")
	if !p.cli || p.tile != nil || p.sess != nil {
		t.Fatal("switching views started the CLI")
	}
	b.keys("ctrl+]", "v")
	if p.cli || p.tile != nil || p.sess != nil || p.id != "claude-old" {
		t.Fatal("switching back changed the conversation or started a tool")
	}
}

func TestAsideForgetsStart(t *testing.T) {
	b := quietWindow(t, 2)
	b.cfg.Worktrees = false
	p := b.pane()
	b.write("hello")
	b.keys("enter")
	b.event(0, provider.Ready{})
	if p.sess == nil {
		t.Fatal("never started")
	}
	id := p.id
	b.run(b.putAside(p, b.panes[1]))
	b.run(b.show(p, nil))
	if p.state != asleep || p.sess != nil || p.id != id {
		t.Fatalf("restored state %v, session %v, id %q", p.state, p.sess, p.id)
	}
	b.write("x")
	if p.sess == nil || p.sess.ID() != id {
		t.Fatal("did not resume on use")
	}
}

func TestClipboardShortcutsWakeCLI(t *testing.T) {
	for _, key := range []string{"a", "h"} {
		t.Run(key, func(t *testing.T) {
			b := live{quietWindow(t, 2)}
			p := b.panes[1]
			p.cli = true
			b.env = nil
			starts, _ := b.lister(p.command)
			b.relayout()
			b.keys("ctrl+]", key)
			if key == "a" {
				b.edit.Set("once")
				b.keys("enter")
			} else {
				b.keys("1", "enter")
			}
			if p.tile == nil || b.pane() != p {
				t.Fatalf("no paste target: %s", b.flashText)
			}
			if !strings.Contains(b.flashText, "Wait for "+p.Name+" to show a prompt") {
				t.Fatalf("told to paste before prompt: %q", b.flashText)
			}
			b.started(1, starts)
			b.waitFor("ready", p.tile.Text)
			b.do(tea.PasteMsg{Content: "once"})
			b.waitFor("once", p.tile.Text)
			if len(starts()) != 1 || strings.Count(p.tile.Text(), "once") != 1 {
				t.Fatal(p.tile.Text())
			}
		})
	}
}

func TestPasteDuringCopy(t *testing.T) {
	b := live{quietWindow(t, 1)}
	p := b.pane()
	p.cli, p.state = true, waiting
	b.env = nil
	starts, _ := b.lister(p.command)
	b.relayout()
	b.run(b.submitAll("from clipboard"))
	if strings.Contains(b.flashText, "Paste it into") || !p.requested {
		t.Fatal(b.flashText)
	}
	b.do(tea.PasteMsg{Content: "actual-paste\n"})
	if !strings.Contains(b.flashText, "Paste again") {
		t.Fatalf("flash = %q", b.flashText)
	}
	b.run(b.prepared(p))
	b.started(1, starts)
	b.waitFor("ready", p.tile.Text)
	time.Sleep(100 * time.Millisecond)
	if strings.Contains(p.tile.Text(), "actual-paste") || strings.Contains(p.tile.Text(), "from clipboard") {
		t.Fatal(p.tile.Text())
	}
}

func TestDelayedPasteStaysWithItsStart(t *testing.T) {
	for _, how := range []string{"aside", "missing", "held"} {
		t.Run(how, func(t *testing.T) {
			b := quietWindow(t, 2)
			p := b.pane()
			p.cli, p.state = true, waiting
			b.do(tea.PasteMsg{Content: "private\n"})
			if !p.requested || !strings.Contains(b.flashText, "Paste again") {
				t.Fatalf("requested=%v flash=%q", p.requested, b.flashText)
			}
			switch how {
			case "aside":
				b.run(b.putAside(p, b.panes[1]))
			case "missing":
				p.command = "absent-test-program"
				b.run(b.prepared(p))
			case "held":
				b.hold(p, "waiting for a copy", false)
			}
			if p.tile != nil {
				t.Fatal("CLI started unexpectedly")
			}
		})
	}
}

func TestPasteNeverSendsWithoutMarks(t *testing.T) {
	const danger = "git push --force\n"
	writeTool := func(t *testing.T, cmd, script string) string {
		t.Helper()
		bin := os.Getenv("PATH")
		got := filepath.Join(bin, cmd+".got")
		if err := os.WriteFile(filepath.Join(bin, cmd), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		return got
	}

	t.Run("asleep", func(t *testing.T) {
		b := live{quietWindow(t, 1)}
		p := b.pane()
		p.cli, p.state = true, asleep
		b.env = nil
		got := writeTool(t, p.command, "#!/bin/sh\n/usr/bin/stty raw -echo\n/usr/bin/sleep 0.3\nprintf '\\033[?2004hprompt'\nexec /usr/bin/timeout 2 /usr/bin/cat > "+filepath.Join(os.Getenv("PATH"), p.command+".got")+"\n")
		b.relayout()
		b.do(tea.PasteMsg{Content: danger})
		if p.tile == nil {
			t.Fatal("paste did not wake the CLI tile")
		}
		b.waitFor("prompt", p.tile.Text)
		time.Sleep(100 * time.Millisecond)
		if read, _ := os.ReadFile(got); len(read) != 0 {
			p.tile.Close(0)
			t.Fatalf("sleeping paste sent %q before prompt", read)
		}
		b.do(tea.PasteMsg{Content: danger})
		b.waitFor("\x1b[200~"+danger+"\x1b[201~", func() string {
			d, _ := os.ReadFile(got)
			return string(d)
		})
		p.tile.Close(0)
	})

	t.Run("waiting for copy", func(t *testing.T) {
		b := live{quietWindow(t, 1)}
		p := b.pane()
		p.cli, p.state = true, waiting
		b.env = nil
		got := writeTool(t, p.command, "#!/bin/sh\n/usr/bin/stty raw -echo\n/usr/bin/sleep 0.3\nprintf '\\033[?2004hprompt'\nexec /usr/bin/timeout 2 /usr/bin/cat > "+filepath.Join(os.Getenv("PATH"), p.command+".got")+"\n")
		b.relayout()
		b.do(tea.PasteMsg{Content: danger})
		b.run(b.prepared(p))
		if p.tile == nil {
			t.Fatal("paste did not request start")
		}
		b.waitFor("prompt", p.tile.Text)
		time.Sleep(100 * time.Millisecond)
		if read, _ := os.ReadFile(got); len(read) != 0 {
			p.tile.Close(0)
			t.Fatalf("paste during copy sent %q", read)
		}
		p.tile.Close(0)
	})

	t.Run("just starting", func(t *testing.T) {
		b := live{quietWindow(t, 1)}
		p := b.pane()
		p.cli, p.state = true, asleep
		b.env = nil
		got := writeTool(t, p.command, "#!/bin/sh\n/usr/bin/stty raw -echo\n/usr/bin/sleep 0.3\nprintf '\\033[?2004hprompt'\nexec /usr/bin/timeout 2 /usr/bin/cat > "+filepath.Join(os.Getenv("PATH"), p.command+".got")+"\n")
		b.relayout()
		_, _ = b.App.Update(press("enter"))
		if p.tile == nil {
			t.Fatal("enter did not start CLI tile")
		}
		b.do(tea.PasteMsg{Content: danger})
		b.waitFor("prompt", p.tile.Text)
		time.Sleep(100 * time.Millisecond)
		if read, _ := os.ReadFile(got); len(read) != 0 {
			p.tile.Close(0)
			t.Fatalf("paste while just starting sent %q", read)
		}
		p.tile.Close(0)
	})

	t.Run("running without marks", func(t *testing.T) {
		b := live{quietWindow(t, 1)}
		p := b.pane()
		p.cli, p.state = true, asleep
		b.env = nil
		got := writeTool(t, p.command, "#!/bin/sh\n/usr/bin/stty raw -echo\nprintf 'ready'\nexec /usr/bin/timeout 2 /usr/bin/cat > "+filepath.Join(os.Getenv("PATH"), p.command+".got")+"\n")
		b.relayout()
		b.run(b.use(p))
		b.waitFor("ready", p.tile.Text)
		b.do(tea.PasteMsg{Content: danger})
		time.Sleep(150 * time.Millisecond)
		if read, _ := os.ReadFile(got); len(read) != 0 {
			p.tile.Close(0)
			t.Fatalf("paste without bracketed paste sent %q", read)
		}
		p.tile.Close(0)
	})

	t.Run("keys typed while waking arrive once", func(t *testing.T) {
		b := live{quietWindow(t, 1)}
		p := b.pane()
		p.cli, p.state = true, asleep
		b.env = nil
		got := writeTool(t, p.command, "#!/bin/sh\n/usr/bin/stty raw -echo\n/usr/bin/sleep 0.2\nprintf 'prompt'\nexec /usr/bin/timeout 2 /usr/bin/cat > "+filepath.Join(os.Getenv("PATH"), p.command+".got")+"\n")
		b.relayout()
		b.keys("enter")
		if p.tile == nil {
			t.Fatal("enter did not wake CLI tile")
		}
		b.write("hi")
		b.waitFor("prompt", p.tile.Text)
		b.waitFor("hi", func() string {
			d, _ := os.ReadFile(got)
			return string(d)
		})
		time.Sleep(100 * time.Millisecond)
		if read, _ := os.ReadFile(got); string(read) != "hi" {
			p.tile.Close(0)
			t.Fatalf("typed keys while waking = %q, want %q", read, "hi")
		}
		p.tile.Close(0)
	})
}

// A tool takes seconds to draw. It runs all the same.
func TestSendToAllCountsAToolThatHasDrawnNothing(t *testing.T) {
	b := quietWindow(t, 2)
	p := b.panes[1]
	p.cli, p.state = true, asleep
	b.env = nil
	if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), p.command), []byte("#!/bin/sh\nexec /usr/bin/sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	b.relayout()
	b.use(p)
	if p.tile == nil {
		t.Fatal("the tool did not start")
	}
	defer p.tile.Close(0)
	if s := b.reachHint(); !strings.Contains(s, "Copied to paste into Codex") {
		t.Errorf("before sending it says %q", s)
	}
	b.run(b.submitAll("run the tests"))
	if want := "Copied. Wait for Codex to show a prompt before pasting."; b.flashText != want || b.copied != "run the tests" {
		t.Errorf("said %q and copied %q", b.flashText, b.copied)
	}
}

// Only a start tells that a sleeping tile's tool is not there.
func TestAToolThatIsNotInstalledIsCalledThat(t *testing.T) {
	asleepWithout := func(t *testing.T) (*bench, *pane) {
		b := quietWindow(t, 2)
		p := b.panes[1]
		p.cli, p.state = true, asleep
		if err := os.Remove(filepath.Join(os.Getenv("PATH"), p.command)); err != nil {
			t.Fatal(err)
		}
		b.relayout()
		return b, p
	}
	t.Run("paste", func(t *testing.T) {
		b, _ := asleepWithout(t)
		b.keys("ctrl+]", "2")
		for range 2 { // asleep, and when it is known
			b.do(tea.PasteMsg{Content: "ls"})
			if want := "Not pasted: Codex is not installed."; b.flashText != want {
				t.Errorf("said %q, want %q", b.flashText, want)
			}
		}
	})
	t.Run("send to all", func(t *testing.T) {
		b, _ := asleepWithout(t)
		b.panes[0].cli = true
		b.panes[0].state = missing
		b.run(b.submitAll("run the tests"))
		if want := "Claude Code and Codex did not get this, because they are not running."; b.flashText != want || b.copied != "" {
			t.Errorf("said %q and copied %q", b.flashText, b.copied)
		}
	})
	t.Run("hand over", func(t *testing.T) {
		b, p := asleepWithout(t)
		b.run(b.onGift(giftMsg{to: p, text: "work", gift: gift{from: b.panes[0], name: "Claude Code", label: "Claude Code's work"}}))
		if want := "Copied. Codex is not installed."; b.flashText != want {
			t.Errorf("said %q, want %q", b.flashText, want)
		}
	})
}

func TestHeaderShowsDirectAgentWhileAsleep(t *testing.T) {
	b := quietWindow(t, 2)
	b.panes[0].tree, b.panes[0].state = nil, asleep
	b.panes[1].tree, b.panes[1].state = &worktree.Tree{Root: b.dir, Path: filepath.Join(b.dir, "copy")}, asleep
	b.dirty = true
	b.shows("Claude Code works directly in")
	b.hides("Each agent has its own copy")

	b1 := quietWindow(t, 1)
	b1.panes[0].tree, b1.panes[0].state = nil, asleep
	b1.dirty = true
	b1.shows("Claude Code works directly in")
	b1.hides("Nothing runs yet")
}
