// Package e2e drives the finished program from outside, like a person at a
// terminal: it starts it in a pseudo-terminal, presses keys, waits for text
// and takes pictures. It is used by tests and by tools/shot only.
package e2e

import (
	"fmt"
	"image/color"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

// Screen is a program running in a test terminal.
type Screen struct {
	T    *term.Tile
	W, H int
}

// Open starts cmd in a w by h terminal.
func Open(cmd *exec.Cmd, w, h int) (*Screen, error) {
	return OpenTap(cmd, w, h, nil)
}

// OpenTap is Open with a look at every byte the program writes.
//
// The program is like one in a tile, and everything it starts would end with
// it. So that a test can see what it leaves running, it is started without the
// tile's mark. Whoever opens it has to look for that.
func OpenTap(cmd *exec.Cmd, w, h int, out func([]byte)) (*Screen, error) {
	env, err := exec.LookPath("env")
	if err != nil {
		return nil, err
	}
	cmd.Path, cmd.Args = env, append([]string{env, "-u", procs.Variable, cmd.Path}, cmd.Args[1:]...)
	p := theme.Warm()
	t, err := term.Start(term.Options{
		Cmd: cmd, W: w, H: h, Fg: p.Text, Bg: p.Bg, Changed: func() {}, TapOut: out,
	})
	if err != nil {
		return nil, err
	}
	return &Screen{T: t, W: w, H: h}, nil
}

// Text is what is on the screen now.
func (s *Screen) Text() string {
	c := canvas.New(s.W, s.H, color.White, color.Black)
	s.T.Draw(c, canvas.Rect{W: s.W, H: s.H})
	return c.Plain(canvas.Rect{W: s.W, H: s.H})
}

// Wait waits until all of the texts are on the screen.
func (s *Screen) Wait(d time.Duration, want ...string) error {
	return s.until(d, fmt.Sprintf("%q on screen", want), func(txt string) bool {
		for _, w := range want {
			if !strings.Contains(txt, w) {
				return false
			}
		}
		return true
	})
}

// Gone waits until text is no longer on the screen.
func (s *Screen) Gone(d time.Duration, text string) error {
	return s.until(d, fmt.Sprintf("%q gone", text), func(txt string) bool { return !strings.Contains(txt, text) })
}

func (s *Screen) until(d time.Duration, what string, ok func(string) bool) error {
	end := time.Now().Add(d)
	for {
		over := s.T.Exited() // asked first, because it can still write until then
		txt := s.Text()
		if ok(txt) {
			return nil
		}
		if time.Now().After(end) {
			return fmt.Errorf("waited %s for %s, but the screen is:\n%s", d, what, txt)
		}
		if over {
			return fmt.Errorf("the program ended (code %d) before %s; last screen:\n%s", s.T.ExitCode(), what, txt)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// Type presses one key per character.
func (s *Screen) Type(text string) {
	for _, r := range text {
		s.T.Key(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// Paste pastes text.
func (s *Screen) Paste(text string) { s.T.Paste(tea.PasteMsg{Content: text}) }

var named = map[string]rune{
	"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "backspace": tea.KeyBackspace,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd,
	"space": ' ', "delete": tea.KeyDelete,
}

// Press presses keys given by name, such as "ctrl+]", "enter" or "z".
func (s *Screen) Press(keys ...string) {
	for _, k := range keys {
		s.T.Key(ParseKey(k))
		if k == "esc" {
			// Right after Esc, a terminal without the newer key reports makes
			// the next key look like Alt and that key.
			time.Sleep(80 * time.Millisecond)
		}
	}
}

// ParseKey turns a key name into a key press.
func ParseKey(k string) tea.KeyPressMsg {
	var m tea.KeyPressMsg
	for {
		switch {
		case strings.HasPrefix(k, "ctrl+") && len(k) > 5:
			m.Mod |= tea.ModCtrl
			k = k[5:]
			continue
		case strings.HasPrefix(k, "alt+") && len(k) > 4:
			m.Mod |= tea.ModAlt
			k = k[4:]
			continue
		case strings.HasPrefix(k, "shift+") && len(k) > 6:
			m.Mod |= tea.ModShift
			k = k[6:]
			continue
		}
		break
	}
	if c, ok := named[k]; ok {
		m.Code = c
		if k == "space" && m.Mod == 0 {
			m.Text = " "
		}
		return m
	}
	m.Code, _ = utf8.DecodeRuneInString(k)
	if m.Mod&^tea.ModShift == 0 {
		m.Text = k
	}
	return m
}

// Click presses and releases the left button.
func (s *Screen) Click(x, y int) {
	s.T.Mouse(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, x, y)
	s.T.Mouse(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}, x, y)
}

// Drag marks from one cell to another with the left button.
func (s *Screen) Drag(x0, y0, x1, y1 int) {
	s.T.Mouse(tea.MouseClickMsg{X: x0, Y: y0, Button: tea.MouseLeft}, x0, y0)
	s.T.Mouse(tea.MouseMotionMsg{X: x1, Y: y1, Button: tea.MouseLeft}, x1, y1)
	s.T.Mouse(tea.MouseReleaseMsg{X: x1, Y: y1, Button: tea.MouseLeft}, x1, y1)
}

// Wheel turns the mouse wheel once.
func (s *Screen) Wheel(x, y int, up bool) {
	b := tea.MouseWheelDown
	if up {
		b = tea.MouseWheelUp
	}
	s.T.Mouse(tea.MouseWheelMsg{X: x, Y: y, Button: b}, x, y)
}

// Resize changes the size of the terminal.
func (s *Screen) Resize(w, h int) {
	s.W, s.H = w, h
	s.T.Resize(w, h)
}

// Find returns the first cell of text on the screen.
func (s *Screen) Find(text string) (x, y int, ok bool) {
	for i, row := range strings.Split(s.Text(), "\n") {
		if j := strings.Index(row, text); j >= 0 {
			return canvas.Width(row[:j]), i, true
		}
	}
	return 0, 0, false
}

// Close ends the program.
func (s *Screen) Close() { s.T.Close(2 * time.Second) }
