package ui

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// doorOf opens the window's door. What it returns sends one request through it
// and gives back the answer, without the name of the language.
func doorOf(b *bench) (ask func(kind, tile string) string) {
	b.Helper()
	dir, err := os.MkdirTemp("", "door") // the path to a socket has to be short
	if err != nil {
		b.Fatal(err)
	}
	b.Setenv("XDG_RUNTIME_DIR", dir)
	b.Cleanup(func() { b.bar.close(); _ = os.RemoveAll(dir) })
	_, wait := b.App.Update(nil)
	return func(kind, tile string) string {
		b.Helper()
		all, _ := filepath.Glob(filepath.Join(dir, "borderline", "doors", "*.sock"))
		if len(all) != 1 {
			b.Fatalf("there is not one door, but %v", all)
		}
		c, err := net.Dial("unix", all[0])
		if err != nil {
			b.Fatal(err)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(20 * time.Second))
		line := fmt.Sprintf(`{"protocol":"borderline.door.v1","kind":%q}`, kind)
		if tile != "" {
			line = strings.TrimSuffix(line, "}") + fmt.Sprintf(`,"tile":%q}`, tile)
		}
		if _, err := c.Write([]byte(line + "\n")); err != nil {
			b.Fatal(err)
		}
		_, cmd := b.App.Update(wait())
		b.View()
		both := cmd().(tea.BatchMsg)
		wait = both[0] // for the next one
		both[1]()      // answers
		r := bufio.NewScanner(c)
		if !r.Scan() {
			b.Fatal("no answer:", r.Err())
		}
		return strings.TrimPrefix(r.Text(), `{"protocol":"borderline.door.v1",`)
	}
}

// desktop is a hyprctl that knows one window, the one of this program.
func desktop(b *bench, address string) {
	b.Helper()
	dir := b.TempDir()
	script := fmt.Sprintf("#!/bin/sh\necho '[{\"address\":\"%s\",\"title\":\"x\",\"pid\":%d}]'\n", address, os.Getpid())
	if err := os.WriteFile(filepath.Join(dir, "hyprctl"), []byte(script), 0o700); err != nil {
		b.Fatal(err)
	}
	b.Setenv("PATH", dir)
}

func TestDoorGoesToATile(t *testing.T) {
	b := window(t, 160, 40, 3)
	desktop(b, "0xa1")
	ask := doorOf(b)
	is := func(got, want string) {
		t.Helper()
		if got != want {
			t.Fatalf("it says %s\nand not %s", got, want)
		}
	}
	id := func(i int) string { return b.tileID(b.panes[i]) }
	here := func(i int, more string) string {
		return fmt.Sprintf(`"kind":"here","tile":%q,"window":"0xa1"%s}`, id(i), more)
	}
	const gone, busy = `"kind":"no","why":"gone"}`, `"kind":"no","why":"busy"}`

	b.do(tea.BlurMsg{})
	is(ask("look", ""), here(0, ""))
	is(ask("show", id(1)), here(1, ""))
	is(ask("look", ""), here(1, ""))
	if b.focus != 1 || b.focused {
		t.Fatal("the window thinks that the person is in it")
	}
	b.do(tea.FocusMsg{})
	b.write("x")
	if b.focus != 1 || b.edit.String() != "x" {
		t.Fatal("what the person types goes somewhere else")
	}

	// Not while they type here. They can't be typing in a window that they left.
	is(ask("look", ""), here(1, `,"busy":true`))
	is(ask("show", id(2)), busy)
	is(ask("look", ""), here(1, `,"busy":true`))
	b.do(tea.BlurMsg{})
	is(ask("show", id(2)), here(2, ""))
	b.do(tea.FocusMsg{})
	b.later(typing)
	b.do(tea.PasteMsg{Content: "y"})
	is(ask("show", id(0)), busy)
	b.later(typing)
	is(ask("show", id(0)), here(0, ""))
	if got := b.edit.String(); got != "xy" {
		t.Fatalf("the prompt has %q", got)
	}

	// A prompt for everyone has no tile, and one that was asked for does.
	b.setAll(true)
	is(ask("look", ""), `"kind":"here","window":"0xa1"}`)
	is(ask("show", id(0)), here(0, ""))
	if b.all {
		t.Fatal("what the person types still goes to everyone")
	}

	// Its tool was started again, so it is not the one of the card any more.
	old := id(1)
	b.panes[1].gen++
	is(ask("show", old), gone)
	is(ask("show", "7.claude.1"), gone)
	is(ask("show", "claude"), gone)
	b.panes[2].state = missing
	is(ask("show", id(2)), gone)
	is(ask("look", ""), here(0, ""))

	// Nobody leaves a box, or sees what happens in a window that is too small.
	b.open(&dialog{title: "Well?", items: []choice{{label: "Close"}}})
	is(ask("show", id(1)), busy)
	is(ask("look", ""), here(0, `,"busy":true`))
	b.dialog = nil
	b.do(tea.WindowSizeMsg{Width: 10, Height: 3})
	is(ask("show", id(1)), busy)
	b.do(tea.WindowSizeMsg{Width: 160, Height: 40})
	is(ask("show", id(1)), here(1, ""))
}

// Going to an agent that has a question answers nothing, and types nothing
// into its tool.
func TestDoorAnswersNothing(t *testing.T) {
	b := window(t, 160, 40, 2)
	ask := doorOf(b)
	b.do(tea.FocusMsg{})
	sent := b.ownCLI(1, "")
	b.event(0, approval("1", "make test"))
	b.later(time.Minute)
	for range 3 {
		for _, p := range []*pane{b.panes[1], b.panes[0]} {
			if got, want := ask("show", b.tileID(p)), fmt.Sprintf(`"kind":"here","tile":%q}`, b.tileID(p)); got != want {
				t.Fatalf("it says %s\nand not %s", got, want)
			}
		}
	}
	if n, did := len(b.panes[0].asks), b.agent(0).told(); n != 1 || did != "" {
		t.Fatalf("there are %d questions, and the agent was told %q", n, did)
	}
	if got := sent(); got != "" {
		t.Fatalf("the tool was given %q", got)
	}
}
