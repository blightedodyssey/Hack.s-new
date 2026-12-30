// Package term runs a real command line tool inside a tile, the way a
// terminal multiplexer does: the tool gets its own pseudo-terminal, and what
// it draws is kept in an emulated screen that the tile copies from.
//
// Hard rule: Border-line never types into a tool. The only bytes that reach it
// are the person's own keys, pastes and mouse actions, and the standard
// replies a terminal gives when a program asks it a question (such as "where
// is the cursor"). The input methods take Bubble Tea's own message types, not
// strings, so other code has nothing it could send by accident. A test checks
// that no other code builds those messages.
package term

import (
	"bytes"
	"image/color"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

const (
	scrollbackLines = 5000
	// A tool often draws one frame in several writes. Wait for a short quiet
	// moment before showing it, but never longer than maxHold.
	quiet    = 4 * time.Millisecond
	maxHold  = 30 * time.Millisecond
	syncHold = 150 * time.Millisecond

	altScrollMode = ansi.DECMode(1007)
	syncMode      = ansi.DECMode(2026)
)

// Options says what to run and how the screen looks.
type Options struct {
	Cmd    *exec.Cmd // Dir and Env must be set
	W, H   int
	Fg, Bg color.Color
	ANSI   [16]color.Color
	// Changed is called from another goroutine when there is something new
	// to draw, and once more when the tool has ended.
	Changed func()
	// Tap, if set, sees every byte sent to the tool, and TapOut every byte
	// that comes from it. Tests use them.
	Tap, TapOut func([]byte)
}

// Frame is one finished picture of the tool's screen.
type Frame struct {
	W, H        int
	Cells       []uv.Cell
	CurX, CurY  int
	CursorShown bool
	CursorShape tea.CursorShape
	CursorBlink bool
	Scrolled    int // lines scrolled up into history
}

// Tile is a running tool.
type Tile struct {
	opts Options
	emu  *cvt.SafeEmulator
	pty  *os.File
	cmd  *exec.Cmd
	tool *procs.Tool

	// screen guards the emulated screen while it is written or copied.
	screen sync.Mutex
	fg, bg color.Color // the default ones it has, also guarded by screen

	mu       sync.Mutex // never held while waiting for screen
	frame    Frame
	scroll   int
	sizeW    int
	sizeH    int
	exitCode int

	// Set from emulator callbacks, which run while its lock is held.
	altScroll, syncing, bell atomic.Bool
	bracketed                atomic.Bool
	reports                  reports
	mouse                    [4]atomic.Bool // modes 9, 1000, 1002, 1003

	input   *inputQueue
	dirty   chan struct{}
	outDone chan struct{}
	done    chan struct{}
	once    sync.Once
}

// inputQueue sits between the emulator and the tool, so a tool that has
// stopped reading can never freeze the window.
type inputQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	buf    []byte
	closed bool
}

const (
	maxQueued = 8 << 20
	maxPiece  = 64
	maxLetter = 64      // bytes; the longest emoji take about 40
	maxAsked  = 8 << 10 // bytes; setting all 256 colors takes 6 KB
)

func newInputQueue() *inputQueue {
	q := &inputQueue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *inputQueue) put(b []byte) {
	q.mu.Lock()
	if len(q.buf)+len(b) <= maxQueued {
		q.buf = append(q.buf, b...)
	}
	q.mu.Unlock()
	q.cond.Signal()
}

func (q *inputQueue) take() ([]byte, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.buf) == 0 && !q.closed {
		q.cond.Wait()
	}
	b := q.buf
	q.buf = nil
	return b, len(b) > 0
}

func (q *inputQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.cond.Broadcast()
}

// Start runs the tool.
func Start(o Options) (*Tile, error) {
	o.W, o.H = max(2, o.W), max(1, o.H)
	t := &Tile{
		opts: o, cmd: o.Cmd, sizeW: o.W, sizeH: o.H,
		dirty: make(chan struct{}, 1), done: make(chan struct{}), outDone: make(chan struct{}),
		input: newInputQueue(),
	}
	t.emu = cvt.NewSafeEmulator(o.W, o.H)
	t.emu.SetScrollbackSize(scrollbackLines)
	t.paint()
	noPictures(t.emu.Emulator)
	shortWork(t.emu.Emulator)
	t.emu.RegisterOscHandler(7501, t.reports.hear)
	// The address of a link is not visible, and every character would keep it.
	t.emu.RegisterOscHandler(8, func([]byte) bool { return true })
	t.emu.SetCallbacks(cvt.Callbacks{
		Bell:        func() { t.bell.Store(true) },
		EnableMode:  func(m ansi.Mode) { t.mode(m, true) },
		DisableMode: func(m ansi.Mode) { t.mode(m, false) },
	})

	t.tool = procs.Mark(o.Cmd)
	f, err := pty.StartWithSize(o.Cmd, &pty.Winsize{Cols: uint16(o.W), Rows: uint16(o.H)})
	if err != nil {
		return nil, err
	}
	t.pty = f
	t.snapshot()
	go t.pumpInput()
	go t.writeInput()
	go t.pumpOutput()
	go t.wait()
	go t.pumpFrames()
	return t, nil
}

// The library also understands pictures. A tile can't show them, so a tool
// must not be told that it can send them: it would show nothing instead of
// its text version.
func noPictures(e *cvt.Emulator) {
	e.RegisterApcHandler(func(b []byte) bool { return len(b) > 0 && b[0] == 'G' }) // kitty
	e.RegisterDcsHandler(ansi.Command(0, 0, 'q'), func(ansi.Params, []byte) bool { return true })
	e.RegisterCsiHandler(ansi.Command('?', 0, 'S'), func(ansi.Params) bool { return true })
}

// The window waits for the screen while a code is carried out, and pieces are
// only cut between codes. So no single code may take long.
func shortWork(e *cvt.Emulator) {
	// Eight bytes can ask for the last character 65535 times. What is more than
	// a screen full only scrolls by.
	e.RegisterCsiHandler('b', func(p ansi.Params) bool {
		if full := e.Width() * e.Height(); len(p) > 0 && p[0].Param(1) > full {
			p[0] = ansi.Param(full)
		}
		return false // the library does the rest
	})
	// Four bytes can ask to copy the whole screen onto itself, the slowest code
	// of all. The tile doesn't say that it can copy an area, so no tool counts
	// on it.
	e.RegisterCsiHandler(ansi.Command(0, '$', 'v'), func(ansi.Params) bool { return true })
	// One code can hold a million questions about colors or abilities.
	for _, osc := range []int{4, 10, 11, 12, 104, 110, 111, 112} {
		e.RegisterOscHandler(osc, func(b []byte) bool { return len(b) > maxAsked })
	}
	e.RegisterDcsHandler(ansi.Command(0, '+', 'q'), func(_ ansi.Params, b []byte) bool { return len(b) > maxAsked })
}

// piece returns how much of b is written at once, and where the next piece
// begins. The window waits for the screen meanwhile, and a few bytes can be a
// lot of work, so each code is a piece of its own. Long text is cut as well, but
// never inside a character. The exception is a letter with accents without end,
// which would take up memory for as long as the tile keeps its line. The rest of
// that one is left out.
func piece(b []byte) (end, next int) {
	for i := 0; i < len(b); {
		r, n := utf8.DecodeRune(b[i:])
		// A byte that is no text can be a code as well: 0x9b is ESC [.
		if i > 0 && (r == 0x1b || r == utf8.RuneError && n == 1 || i >= maxPiece && r < utf8.RuneSelf) {
			return i, i
		}
		if i+n < len(b) && b[i+n] >= utf8.RuneSelf {
			letter, _ := ansi.FirstGraphemeCluster(b[i:], ansi.GraphemeWidth)
			if n = len(letter); n > maxLetter {
				for end = i + maxLetter; !utf8.RuneStart(b[end]); end-- {
				}
				return end, i + n
			}
		}
		i += n
	}
	return len(b), len(b)
}

// The answer to "what are you" with and without sixel pictures (4). It is
// changed on its way out, because tools rely on the order of the answers.
var withPictures, withoutPictures = []byte("\x1b[?62;1;4;"), []byte("\x1b[?62;1;")

func (t *Tile) mode(m ansi.Mode, on bool) {
	d, ok := m.(ansi.DECMode)
	if !ok {
		return
	}
	switch d {
	case altScrollMode:
		t.altScroll.Store(on)
	case syncMode:
		t.syncing.Store(on)
	case ansi.DECMode(2004):
		t.bracketed.Store(on)
	case 9:
		t.mouse[0].Store(on)
	case 1000:
		t.mouse[1].Store(on)
	case 1002:
		t.mouse[2].Store(on)
	case 1003:
		t.mouse[3].Store(on)
	}
}

// pumpInput carries bytes from the emulated terminal to the tool: encoded
// keys, pastes and mouse actions, and replies to the tool's own questions.
func (t *Tile) pumpInput() {
	buf := make([]byte, 32*1024)
	for {
		n, err := t.emu.Read(buf)
		if n > 0 {
			t.input.put(bytes.Replace(buf[:n], withPictures, withoutPictures, 1))
		}
		if err != nil {
			t.input.close()
			return
		}
	}
}

func (t *Tile) writeInput() {
	for {
		b, ok := t.input.take()
		if !ok {
			return
		}
		if t.opts.Tap != nil {
			t.opts.Tap(b)
		}
		if _, err := t.pty.Write(b); err != nil {
			return
		}
	}
}

func (t *Tile) pumpOutput() {
	defer close(t.outDone)
	buf := make([]byte, 64*1024)
	for {
		n, err := t.pty.Read(buf)
		if n > 0 {
			if t.opts.TapOut != nil {
				t.opts.TapOut(buf[:n])
			}
		}
		b := buf[:n]
		if err != nil {
			// A tool that ended in the middle of a picture will not finish it.
			// Without this the old one stays, and hides the tool's last words.
			b = append(b, "\x1b[?2026l"...)
		}
		for len(b) > 0 {
			end, next := piece(b)
			t.screen.Lock()
			_, _ = t.emu.Write(b[:end])
			t.screen.Unlock()
			b = b[next:]
		}
		t.poke()
		if err != nil {
			return // EIO when the tool has closed its side
		}
	}
}

// wait notes the end of the tool. What the tool started ends with it, as it
// would when a terminal window closes. A program that is not found can keep
// the pseudo-terminal open, so its end is only waited for briefly.
func (t *Tile) wait() {
	_ = t.cmd.Wait() // ExitCode says how it ended
	t.tool.Stop(syscall.SIGHUP, nil, 0)
	select {
	case <-t.outDone:
	case <-time.After(300 * time.Millisecond):
	}
	t.mu.Lock()
	t.exitCode = t.cmd.ProcessState.ExitCode()
	t.mu.Unlock()
	t.snapshot() // so the last words are there when the end is noticed
	close(t.done)
}

func (t *Tile) poke() {
	select {
	case t.dirty <- struct{}{}:
	default:
	}
}

func (t *Tile) pumpFrames() {
	var late <-chan time.Time
	for {
		select {
		case <-t.done:
			t.opts.Changed()
			return
		case <-late:
			late = nil
			t.snapshot()
			t.opts.Changed()
			continue
		case <-t.dirty:
		}
		start := time.Now()
	settle:
		for {
			select {
			case <-t.dirty:
				if e := time.Since(start); e > syncHold || (e > maxHold && !t.syncing.Load()) {
					break settle
				}
			case <-time.After(quiet):
				if !t.syncing.Load() || time.Since(start) > syncHold {
					break settle
				}
			}
		}
		t.snapshot()
		t.opts.Changed()
		// The emulator keeps the old picture until the tool has finished the new
		// one, but not for longer than this. A tool that stopped halfway says
		// nothing more, so look once again by then.
		late = nil
		if t.syncing.Load() {
			late = time.After(cvt.SyncTimeout)
		}
	}
}

// snapshot copies the emulated screen, so drawing never sees half a frame.
func (t *Tile) snapshot() {
	t.screen.Lock()
	defer t.screen.Unlock()
	t.mu.Lock()
	scroll := t.scroll
	t.mu.Unlock()

	emu := t.emu.Emulator // screen is held, so the plain one is safe to read
	w, h := emu.Width(), emu.Height()
	hist := 0
	if !emu.IsAltScreen() {
		hist = emu.ScrollbackLen()
	}
	scroll = min(scroll, hist)
	f := Frame{W: w, H: h, Cells: make([]uv.Cell, w*h), Scrolled: scroll}
	for y := 0; y < h; y++ {
		src := hist - scroll + y // row counted from the oldest line kept
		for x := 0; x < w; {
			var c *uv.Cell
			if src < hist {
				c = emu.ScrollbackCellAt(x, src)
			} else {
				c = emu.CellAt(x, src-hist)
			}
			cell := uv.Cell{Content: " ", Width: 1}
			if c != nil {
				cell = *c
			}
			if cell.Content == "" || cell.Width <= 0 {
				cell.Content, cell.Width = " ", 1
			}
			cell.Style.Fg = t.color(cell.Style.Fg, t.opts.Fg)
			cell.Style.Bg = t.color(cell.Style.Bg, t.opts.Bg)
			if x+cell.Width > w {
				cell.Content, cell.Width = " ", 1
			}
			cell.Content = fit(cell.Content, cell.Width)
			f.Cells[y*w+x] = cell
			x += cell.Width
		}
	}
	p := emu.CursorPosition()
	f.CurX, f.CurY = p.X, p.Y+scroll
	f.CursorShown = !emu.CursorHidden() && p.X < w && f.CurY < h
	style, blink := emu.CursorStyle()
	f.CursorBlink = blink
	switch style {
	case cvt.CursorUnderline:
		f.CursorShape = tea.CursorUnderline
	case cvt.CursorBar:
		f.CursorShape = tea.CursorBar
	default:
		f.CursorShape = tea.CursorBlock
	}

	t.mu.Lock()
	if t.scroll > hist {
		t.scroll = hist
	}
	t.frame = f
	t.mu.Unlock()
}

// fit makes the character in a cell as wide as the cell. The emulator, like the
// tool, counts an emoji or a joined letter as one. Most terminals, and the
// window, add up its parts, so it would move everything to its right. Where the
// parts don't fit, the character is shown as cut off. What can't be seen is
// taken out, because it could carry a message into whatever a drag copies.
func fit(s string, w int) string {
	seen := textsafe.Clean(s)
	if seen == s && canvas.Width(s) == w {
		return s
	}
	s = canvas.Truncate(seen, w)
	return s + strings.Repeat(" ", w-canvas.Width(s))
}

// color gives a cell the pane's own colors: its defaults, and its version of
// the 16 basic terminal colors.
func (t *Tile) color(c, def color.Color) color.Color {
	i := -1
	switch v := c.(type) {
	case nil:
		return def
	case ansi.BasicColor:
		i = int(v)
	case ansi.IndexedColor:
		i = int(v)
	}
	if i >= 0 && i < 16 && t.opts.ANSI[i] != nil {
		return t.opts.ANSI[i]
	}
	return c
}

// Frame returns the latest finished picture.
func (t *Tile) Frame() Frame {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.frame
}

// Text is the latest picture as plain text.
func (t *Tile) Text() string {
	f := t.Frame()
	var b strings.Builder
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			if c := f.Cells[y*f.W+x]; c.Width > 0 {
				b.WriteString(c.Content)
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// Draw copies the latest picture into r.
func (t *Tile) Draw(c *canvas.Canvas, r canvas.Rect) {
	f := t.Frame()
	c.Fill(r, t.opts.Fg, t.opts.Bg)
	for y := 0; y < min(f.H, r.H); y++ {
		for x := 0; x < min(f.W, r.W); x++ {
			cell := f.Cells[y*f.W+x]
			if cell.Width == 0 || x+cell.Width > r.W {
				continue
			}
			c.Set(r.X+x, r.Y+y, &cell)
		}
	}
}

// Resize tells the emulated screen and the tool about a new size.
func (t *Tile) Resize(w, h int) {
	w, h = max(2, w), max(1, h)
	t.mu.Lock()
	same := w == t.sizeW && h == t.sizeH
	t.sizeW, t.sizeH = w, h
	t.mu.Unlock()
	if same || t.Exited() {
		return
	}
	t.screen.Lock()
	t.emu.Resize(w, h)
	t.screen.Unlock()
	_ = pty.Setsize(t.pty, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)})
	t.poke()
}

// paint tells the emulated screen which colors it has, so a tool that asks for
// them gets the right answer.
func (t *Tile) paint() {
	emu := t.emu.Emulator
	// A tool that goes back to the default color has it as a color of its own
	// from then on, so what looks like the default has to change as well.
	fg, bg := emu.ForegroundColor() == t.fg, emu.BackgroundColor() == t.bg
	t.fg, t.bg = t.opts.Fg, t.opts.Bg
	emu.SetDefaultForegroundColor(t.fg)
	emu.SetDefaultBackgroundColor(t.bg)
	if fg {
		emu.SetForegroundColor(nil)
	}
	if bg {
		emu.SetBackgroundColor(nil)
	}
	for i, c := range t.opts.ANSI {
		if c != nil {
			emu.SetIndexedColor(i, c)
		}
	}
}

// SetColors changes the colors while the tool runs. What it drew with the
// terminal's own colors changes at once. What it drew with colors of its own
// stays. A tool that asked the terminal to say so hears when the background
// goes from dark to light or back.
func (t *Tile) SetColors(fg, bg color.Color, ansi [16]color.Color) {
	t.screen.Lock()
	t.opts.Fg, t.opts.Bg, t.opts.ANSI = fg, bg, ansi
	t.paint()
	t.screen.Unlock()
	t.snapshot()
}

// Key passes on a key the person pressed while this tile had the focus.
func (t *Tile) Key(k tea.KeyPressMsg) {
	if t.Exited() {
		return
	}
	t.ScrollToEnd()
	// Lock keys are not part of a key press for the tool.
	k.Mod &= tea.ModShift | tea.ModAlt | tea.ModCtrl | tea.ModMeta
	if k.Code == tea.KeyEnter && k.Mod == tea.ModShift {
		// Older terminals cannot tell Shift+Enter from Enter. These tools
		// all take Alt+Enter as "new line", which is also what their own
		// terminal setup makes Shift+Enter send.
		k.Mod = tea.ModAlt
	}
	t.emu.SendKey(uv.KeyPressEvent(uv.Key(k)))
}

// Bracketed reports whether the tool asked for paste marks (DEC mode 2004).
func (t *Tile) Bracketed() bool { return t.bracketed.Load() }

// Paste passes on text the person pasted while this tile had the focus.
func (t *Tile) Paste(p tea.PasteMsg) {
	if t.Exited() {
		return
	}
	t.ScrollToEnd()
	s := cleanPaste(p.Content)
	if !t.bracketed.Load() {
		// Without paste marks a new line is the Enter key, as in any terminal.
		s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\r"), "\n", "\r")
	}
	t.emu.Paste(s)
}

// cleanPaste removes what Alacritty also removes from a paste: Esc and
// Ctrl+C. Without this, pasted text could close the paste early and have the
// rest taken as typed keys.
func cleanPaste(s string) string {
	return strings.Map(func(r rune) rune {
		if r == 0x1b || r == 0x03 || r >= 0x80 && r < 0xa0 {
			return -1
		}
		return r
	}, s)
}

// WantsMouse reports whether the tool asked for mouse actions.
func (t *Tile) WantsMouse() bool {
	for i := range t.mouse {
		if t.mouse[i].Load() {
			return true
		}
	}
	return false
}

// Mouse passes on a mouse action, with x and y inside the tile. It reports
// false when the tool did not ask for the mouse.
func (t *Tile) Mouse(m tea.MouseMsg, x, y int) bool {
	if t.Exited() || !t.WantsMouse() {
		return false
	}
	e := uv.Mouse(m.Mouse())
	e.X, e.Y = x, y
	switch m.(type) {
	case tea.MouseClickMsg:
		t.emu.SendMouse(uv.MouseClickEvent(e))
	case tea.MouseReleaseMsg:
		t.emu.SendMouse(uv.MouseReleaseEvent(e))
	case tea.MouseWheelMsg:
		t.emu.SendMouse(uv.MouseWheelEvent(e))
	case tea.MouseMotionMsg:
		t.emu.SendMouse(uv.MouseMotionEvent(e))
	}
	return true
}

// Wheel handles the mouse wheel. The tool gets it if it asked for the mouse.
// If it asked for wheel turns as arrow keys (as full-screen pagers do), it
// gets those. Otherwise the tile's own history scrolls.
func (t *Tile) Wheel(m tea.MouseWheelMsg, x, y int) {
	if t.Mouse(m, x, y) {
		return
	}
	up := m.Button == tea.MouseWheelUp
	if !up && m.Button != tea.MouseWheelDown {
		return
	}
	if t.altScreen() {
		if t.altScroll.Load() && !t.Exited() {
			code := rune(tea.KeyDown)
			if up {
				code = tea.KeyUp
			}
			for range 3 {
				t.emu.SendKey(uv.KeyPressEvent{Code: code})
			}
		}
		return
	}
	if up {
		t.ScrollBy(3)
	} else {
		t.ScrollBy(-3)
	}
}

func (t *Tile) altScreen() bool {
	t.screen.Lock()
	defer t.screen.Unlock()
	return t.emu.IsAltScreen()
}

// ScrollBy moves the view into history (positive) or back.
func (t *Tile) ScrollBy(n int) {
	t.mu.Lock()
	t.scroll = max(0, t.scroll+n)
	t.mu.Unlock()
	t.snapshot()
}

// ScrollToEnd shows the live screen again.
func (t *Tile) ScrollToEnd() {
	t.mu.Lock()
	moved := t.scroll != 0
	t.scroll = 0
	t.mu.Unlock()
	if moved {
		t.snapshot()
	}
}

// Focus tells a tool that asked for it whether its tile has the focus. This
// is a terminal report, like the one Alacritty sends when a window is
// focused.
func (t *Tile) Focus(on bool) {
	if t.Exited() {
		return
	}
	t.screen.Lock()
	defer t.screen.Unlock()
	if on {
		t.emu.Focus()
	} else {
		t.emu.Blur()
	}
}

// TakeBell reports whether the tool rang the bell since the last call.
func (t *Tile) TakeBell() bool { return t.bell.Swap(false) }

// Exited reports whether the tool has ended.
func (t *Tile) Exited() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

// ExitCode is the tool's exit code, once it has ended.
func (t *Tile) ExitCode() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.exitCode
}

// Close ends the tool the way closing a terminal window does, and waits for
// it. Anything still running after the grace period is killed.
func (t *Tile) Close(grace time.Duration) {
	t.once.Do(func() {
		t.tool.Stop(syscall.SIGHUP, t.done, grace)
		_ = t.pty.Close()
		_ = t.emu.Close()
	})
	select {
	case <-t.done:
	case <-time.After(time.Second):
	}
}
