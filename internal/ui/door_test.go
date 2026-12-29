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
// and gives back the answer, without the name of the language. What happens
// first comes between the request and the moment when the window deals with it.
func doorOf(b *bench, first ...func()) (ask func(kind, tile string) string) {
	b.Helper()
	dir, err := os.MkdirTemp("", "door") // the path to a socket has to be short
	if err != nil {
		b.Fatal(err)
	}
	b.Setenv("XDG_RUNTIME_DIR", dir)
	b.Cleanup(func() {
		b.bar.close()
		if left, _ := filepath.Glob(filepath.Join(dir, "borderline", "*", "*")); len(left) > 0 {
			b.Error("still there:", left)
		}
		_ = os.RemoveAll(dir)
	})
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
		heard := wait().(doorMsg)
		heard.At = b.time
		for _, f := range first {
			f()
		}
		find := b.windowOf
		b.windowOf = func(string) string { b.Error("the window stands still while the desktop is asked"); return "" }
		_, cmd := b.App.Update(heard)
		b.View()
		b.windowOf = find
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

func TestDoorGoesToATile(t *testing.T) {
	b := window(t, 160, 40, 3)
	b.windowOf = func(title string) string {
		if title != b.ownTitle() {
			t.Errorf("it looks for %q", title)
		}
		return "0xa1"
	}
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

	// A command that was begun and text that was marked are over, as after a click.
	b.click(b.panes[0].body.X+3, b.panes[0].body.Y+1)
	b.do(tea.MouseMotionMsg{X: b.panes[0].body.X + 9, Y: b.panes[0].body.Y + 1, Button: tea.MouseLeft})
	b.leader = true
	if !b.sel.on || !b.sel.moved {
		t.Fatal("nothing is marked")
	}
	b.later(typing)
	is(ask("show", id(1)), here(1, ""))
	if b.leader || b.sel.on {
		t.Fatal("the next key or the mouse still does something in the tile before")
	}
	is(ask("show", id(0)), here(0, ""))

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

// Whoever asked can have given up meanwhile, and the person is somewhere else.
func TestDoorIsTooLate(t *testing.T) {
	b := window(t, 160, 40, 2)
	ask := doorOf(b, func() { b.later(time.Minute) })
	b.do(tea.BlurMsg{})
	if got := ask("show", b.tileID(b.panes[1])); got != `"kind":"no","why":"busy"}` || b.focus != 0 {
		t.Fatalf("it says %s, and the keyboard is on tile %d", got, b.focus)
	}
}

// A question can wait in a window that nobody looks at. The pause before an
// answer to it counts begins when the person comes.
func TestPauseBeginsWhenThePersonComes(t *testing.T) {
	b := window(t, 160, 40, 2)
	ask := doorOf(b)
	b.do(tea.BlurMsg{})
	b.event(1, approval("1", "make test"))
	ask("show", b.tileID(b.panes[1]))
	b.later(time.Minute)
	b.do(tea.FocusMsg{})
	b.write("y")
	b.keys("enter")
	if did := b.agent(1).told(); did != "" {
		t.Fatalf("the agent was told %q", did)
	}
	b.shows("only just appeared")
	b.later(time.Minute)
	b.keys("enter")
	if did := b.agent(1).told(); did != "" {
		t.Fatalf("an answer from before the pause was over told the agent %q", did)
	}
	b.keys("backspace")
	b.write("y")
	b.keys("enter")
	if did := b.agent(1).told(); !strings.HasPrefix(did, "approve") {
		t.Fatalf("the agent was told %q", did)
	}
}

// What is left of a drag in one tile does not go to the tool of the next one.
func TestDoorDuringADrag(t *testing.T) {
	b := window(t, 160, 40, 2)
	ask := doorOf(b)
	sent := b.ownCLI(1, `printf '\033[?1002h\033[?1006h'`)
	b.click(b.panes[0].body.X+3, b.panes[0].body.Y+3)
	ask("show", b.tileID(b.panes[1]))
	to := b.panes[1].body
	b.do(tea.MouseMotionMsg{X: to.X + 5, Y: to.Y + 5, Button: tea.MouseLeft})
	b.do(tea.MouseReleaseMsg{X: to.X + 5, Y: to.Y + 5, Button: tea.MouseLeft})
	b.click(to.X, to.Y)
	b.waitFor("\x1b[<0;1;1M", sent)
	if got := sent(); got != "\x1b[<0;1;1M" {
		t.Fatalf("the tool was given %q", got)
	}
}
