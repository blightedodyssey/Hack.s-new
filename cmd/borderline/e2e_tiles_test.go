package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// These tests are about which tools have a tile: any that is installed, also
// twice, put aside and closed.

// pick opens the list of tools and picks the one with this name, and then the
// place with this name.
func (s screen) pick(tool, place string) {
	s.w.t.Helper()
	s.ask("p", "Open which tool?")
	s.choose(tool)
	s.wait("where?")
	s.choose(place)
	s.gone("where?")
	s.leader("r")
}

// ask presses a key until it opens this box. While files are on their way, it
// only says so.
func (s screen) ask(key, box string) {
	s.w.t.Helper()
	for range 12 {
		s.leader(key)
		if s.Wait(soon/12, box) == nil {
			return
		}
	}
	s.wait(box)
}

// choose presses the number of the answer that begins with this.
func (s screen) choose(label string) {
	s.w.t.Helper()
	s.wait(label)
	time.Sleep(pause)
	for _, l := range strings.Split(s.Text(), "\n") {
		if m := regexp.MustCompile(`(\d) ` + regexp.QuoteMeta(label)).FindStringSubmatch(l); m != nil {
			s.Press(m[1], "enter")
			return
		}
	}
	s.w.t.Fatalf("there is no answer %q:\n%s", label, s.Text())
}

// Tools are opened inside the window, one of them twice, and are there again
// with their conversations the next time. What reaches them is only what the
// person types.
func TestAnyTool(t *testing.T) {
	w := newWorld(t, "AWS_SECRET_ACCESS_KEY=made-up").project()
	s := w.open(220, 60)
	s.wait("ready", where)
	s.pick("OpenCode", "In a new tile")
	s.wait("OpenCode (stand-in)", "asks first", "OpenCode doesn't get AWS_SECRET_ACCESS_KEY")
	s.answer("")
	s.gone("doesn't get")
	s.say("first tea")
	s.wait("You said: first tea")
	s.pick("OpenCode", "In a new tile")
	s.wait("OpenCode 2 ›")
	until(t, "the second one to start", func() bool { return strings.Count(w.sent("opencode.args"), "\n") == 2 })
	s.never("Before you go on") // one box is enough for all of its tiles, then the last line says it
	s.say("second tea")
	s.wait("You said: second tea")
	s.leader("3")
	s.pick("Pi", "In this tile, instead of Antigravity")
	s.wait("Pi (stand-in)", "never asks before it acts", "Pi doesn't get AWS_SECRET_ACCESS_KEY")
	s.answer("")
	s.gone("doesn't get")
	s.gone("Antigravity CLI (stand-in)")
	s.say("third tea")
	s.wait("You said: third tea")
	if k := w.sent("opencode.keys") + w.sent("pi.keys"); k != "first tea\rsecond tea\rthird tea\r" {
		t.Errorf("they got %q", k)
	}
	one, two := w.copyOf("opencode"), w.copyOf("opencode-2")
	if w.exists(filepath.Join(filepath.Dir(one), "antigravity")) {
		t.Error("the copy of the closed tile is still there")
	}
	s.quit()

	begun := len(w.sent("opencode.args"))
	pi := strings.Fields(w.sent("pi.args"))
	s = w.run(220, 60, "resume")
	s.startTools("12345")
	s.wait("args: --session ses_1", "args: --session ses_2", "args: --session-id "+pi[1][:8], "OpenCode 2")
	s.never("Before you go on") // it was told in a box
	for id, dir := range map[string]string{"ses_1": one, "ses_2": two} {
		if !strings.Contains(w.sent("opencode.talks"), id+`","Dir":"`+dir+`"`) {
			t.Errorf("%s is not of %s: %s", id, dir, w.sent("opencode.talks"))
		}
	}
	if args := w.sent("opencode.args")[begun:]; strings.Contains(args, "--continue") {
		t.Errorf("it could go on with a conversation of another copy: %s", args)
	}
	s.quit()

	// A window that begins anew has the same tools.
	s = w.run(220, 60)
	s.startTools("12345")
	s.wait("OpenCode (stand-in)", "OpenCode 2", "Pi (stand-in)", "Claude Code", "Codex")
	s.never("Antigravity")
	s.quit()
	// Unless one is named.
	s = w.run(220, 60, "hermes")
	s.wait("Let Hermes work directly in your folder?", "Hermes asks only before commands it finds dangerous.")
	s.choose("Start Hermes in your folder")
	s.wait("Hermes Agent (stand-in)", "asks only before commands it finds dangerous")
	s.never("OpenCode")
	s.quit()
	s = w.run(220, 60)
	s.wait("OpenCode 2")
	s.quit()
	w.noneLeft()
}

// A tile that is put aside stops, and comes back with all it had. One that is
// closed for good says what goes with it.
func TestPutAsideAndClose(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 55)
	s.wait("ready", where)
	s.say("write made.txt")
	s.wait("I wrote made.txt")
	s.settled()
	if n := w.running("claude"); n != 1 {
		t.Fatalf("%d run", n)
	}
	s.ask("w", "Close Claude Code's tile?")
	s.wait("Closing it for good deletes this:", "made.txt")
	s.choose("Put it aside")
	s.gone("Claude Code ›")
	copied := w.copyOf("claude")
	until(t, "Claude Code to end", func() bool { return w.running("claude") == 0 })

	// The window closes and opens meanwhile.
	s.quit()
	s = w.run(200, 55, "resume")
	s.startTools("12")
	s.wait("ready", "Codex ›")
	s.never("I wrote made.txt")
	if n := w.running("claude"); n != 0 {
		t.Errorf("%d run for a tile that is put aside", n)
	}
	s.ask("p", "Claude Code, as you left it")
	s.wait("You began it with: write made.txt")
	s.choose("Claude Code, as you left it")
	s.wait("where?")
	s.choose("In a new tile")
	s.wait("Claude Code ›", "I wrote made.txt")
	s.say("again")
	s.wait("You said: again")
	s.settled()
	if !strings.Contains(w.sent("claude.args"), "--resume ") {
		t.Error("it did not get its conversation back")
	}
	if at := w.copyOf("claude"); at != copied || !w.exists(filepath.Join(at, "made.txt")) {
		t.Errorf("its copy is %s, and was %s", at, copied)
	}

	s.ask("w", "Closing it for good deletes this:")
	s.choose("Delete that and close it for good")
	s.gone("Claude Code ›")
	until(t, "its copy to go", func() bool { return !w.exists(copied) })
	s.ask("w", "Nothing that it changed would be lost.") // nothing was said in this one
	s.choose("Close it for good")
	s.gone("Close it for good")
	s.ask("w", "This is the only tile.")
	s.quit()
	w.noneLeft()
	if b := w.branches(); b != "" {
		t.Errorf("branches are left: %s", b)
	}
}

// Tools that take turns in the person's folder itself each go on with their own
// conversation.
func TestAsideInTheFolderItself(t *testing.T) {
	w := newWorld(t).project()
	s := w.run(200, 55, "opencode")
	s.wait("Do you trust this folder?")
	s.choose("Yes, I trust it")
	s.startTools("1")
	s.wait("OpenCode (stand-in)")
	s.say("first tea")
	s.wait("You said: first tea")
	s.ask("p", "Open which tool?")
	s.choose("OpenCode")
	s.wait("OpenCode 2 then works directly in your folder.")
	s.choose("In this tile, instead of OpenCode")
	s.startTools("1")
	s.wait("OpenCode 2 ›", "OpenCode 2 works directly in", "OpenCode (stand-in)")
	s.say("second tea")
	s.wait("You said: second tea")
	s.pick("OpenCode, as you left it", "In this tile, instead of OpenCode 2")
	s.wait("OpenCode ›", "args: --session ses_1")
	s.quit()
	w.noneLeft()
}

// running counts the processes of a tool. The window starts it by its bare
// name. What has the same name and a path is another program: in a cloud
// session, git itself runs one that is called claude.
func (w *world) running(tool string) (n int) {
	for _, pid := range w.left() {
		b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		if name, _, _ := strings.Cut(string(b), "\x00"); name == tool {
			n++
		}
	}
	return n
}
