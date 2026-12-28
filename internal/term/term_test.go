package term

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/theme"
)

type tap struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (t *tap) add(b []byte) { t.mu.Lock(); t.b.Write(b); t.mu.Unlock() }
func (t *tap) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.b.String()
}

func start(t *testing.T, script string, w, h int) (*Tile, *tap) {
	t.Helper()
	tp := &tap{}
	p := theme.Warm().Panes["antigravity"]
	cmd := exec.Command("bash", "--noprofile", "--norc", "-c", script)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	tl, err := Start(Options{Cmd: cmd, W: w, H: h, Fg: p.Text, Bg: p.Bg, ANSI: p.ANSI, Changed: func() {}, Tap: tp.add})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tl.Close(200 * time.Millisecond) })
	return tl, tp
}

func screen(tl *Tile) string {
	f := tl.Frame()
	var b strings.Builder
	for y := 0; y < f.H; y++ {
		row := ""
		for x := 0; x < f.W; x++ {
			if c := f.Cells[y*f.W+x]; c.Width > 0 {
				row += c.Content
			}
		}
		b.WriteString(strings.TrimRight(row, " ") + "\n")
	}
	return b.String()
}

func TestPasteWithoutMarks(t *testing.T) {
	tl, tp := start(t, "stty raw -echo; cat >/dev/null", 40, 5)
	time.Sleep(100 * time.Millisecond)
	tl.Paste(tea.PasteMsg{Content: "a\r\nb\nc\x03\x1b"})
	waitFor(t, "the paste", func() bool { return tp.String() == "a\rb\rc" })
}

// A tool that asks must hear that there are no pictures, and get its answers
// in the order it asked.
func TestAnswers(t *testing.T) {
	_, tp := start(t, `stty raw -echo; printf '\033_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\033\\\033[?2026$p\033[6n\033[?1;1S\033[c'; cat >/dev/null`, 40, 5)
	waitFor(t, "the answers", func() bool { return strings.HasSuffix(tp.String(), "c") })
	if got := tp.String(); got != "\x1b[?2026;2$y\x1b[1;1R\x1b[?62;1;22;28c" {
		t.Errorf("%q", got)
	}
}

// Eight bytes can ask for 65535 characters, and the window waits meanwhile.
func TestRepeatsFillTheScreenAtMost(t *testing.T) {
	tl, _ := start(t, `printf 'ab\033[3b\r\n'; printf 'x\033[65535b\r\nready'; read end`, 40, 10)
	waitFor(t, "ready", func() bool { return strings.Contains(screen(tl), "ready") })
	if lines := tl.emu.ScrollbackLen(); lines > 10 {
		t.Errorf("one code filled %d lines more than there are on the screen", lines)
	}
	tl.ScrollBy(10)
	if got := screen(tl); !strings.HasPrefix(got, "abbbb\n"+strings.Repeat("x", 40)) {
		t.Errorf("the first lines are\n%s", got)
	}
}

// Four bytes can ask to copy the whole screen onto itself, and one code can hold
// a million questions.
func TestSlowCodesAreRefused(t *testing.T) {
	tl, tp := start(t, `stty raw -echo; printf 'one\r\ntwo\033[1;1;1;3;1;3;1$v'
		many() { printf "$1"; for i in {1..5000}; do printf "$2"; done; printf "$3"; }
		many '\033]4' ';1;?' '\a'; many '\033]10' ';?' '\a'; many '\033P+q' '544e;' '\033\\'
		printf '\033[6n'; cat >/dev/null`, 40, 5)
	waitFor(t, "the answer", func() bool { return strings.HasSuffix(tp.String(), "R") })
	if got := tp.String(); got != "\x1b[2;4R" {
		t.Errorf("the tool got %d bytes, such as %.80q", len(got), got)
	}
	waitFor(t, "two", func() bool { return strings.Contains(screen(tl), "two") })
	if got := screen(tl); !strings.HasPrefix(got, "one\ntwo\n\n") {
		t.Errorf("an area was copied:\n%s", got)
	}
}

// The window waits while a piece is written.
func TestPieces(t *testing.T) {
	long, e := strings.Repeat("x", maxPiece), "e\u0301"
	for _, want := range [][]string{
		{"text"},
		{"a", "\x1b[$v", "\x1b[$vb", "\x1b]0;title", "\x1b\\"},
		{"a", "\x9b2J", "\x9b2Jb"},
		{"\r\n\t" + e + "👩‍👧 ça va"},
		{long, long, "x"},
		{long[1:] + e + "👩‍👧", "y"},
	} {
		var got []string
		for b := []byte(strings.Join(want, "")); len(b) > 0; {
			end, next := piece(b)
			got = append(got, string(b[:end]))
			b = b[next:]
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// A letter can have accents without end. The rest of them is left out.
func TestOneLetterIsNotLong(t *testing.T) {
	b := []byte("xe" + strings.Repeat("\u0301", 1000) + "y")
	end, next := piece(b)
	if got := string(b[:end]); got != "xe"+strings.Repeat("\u0301", 31) || string(b[next:]) != "y" {
		t.Errorf("%d bytes are written, and %d left", end, len(b)-next)
	}
}

// What a tool prints is kept for every character of thousands of lines. None may
// take up more than a real one does.
func TestCharactersStaySmall(t *testing.T) {
	tl, _ := start(t, `printf '\033]8;;https://example.org/%0999d\033\\link\033]8;;\033\\ '
		for i in {1..1500}; do many+='\314\201'; done; printf "a${many}b🏴󠁧󠁢󠁥󠁮󠁧󠁿c\r\n\r\n\r\n"; read end`, 20, 3)
	waitFor(t, "the lines to go by", func() bool { return tl.emu.ScrollbackLen() == 1 })
	var got strings.Builder
	for x := range 12 {
		c := tl.emu.ScrollbackCellAt(x, 0)
		if c == nil {
			continue
		}
		if len(c.Content) > 64 || c.Link.URL != "" {
			t.Errorf("one character takes up %d bytes, and %d for its link", len(c.Content), len(c.Link.URL))
		}
		got.WriteString(c.Content)
	}
	// How many accents are left depends on how much was read at once.
	if strings.ReplaceAll(got.String(), "\u0301", "") != "link ab🏴󠁧󠁢󠁥󠁮󠁧󠁿c" {
		t.Errorf("%q", got.String())
	}
}

// What can't be seen must not get into the window, where a drag would copy it.
func TestOnlyWhatIsSeen(t *testing.T) {
	for _, x := range []struct {
		in   string
		w    int
		want string
	}{
		{"a", 1, "a"}, {"é", 1, "é"}, {"e\u0301", 1, "e\u0301"}, {"漢", 2, "漢"}, {"❤️", 2, "❤ "},
		{"a\u200b", 1, "a"}, {"a\U000e0041\U000e0042", 1, "a"}, {"\u3164", 2, "  "},
	} {
		if got := fit(x.in, x.w); got != x.want {
			t.Errorf("%q: %q, want %q", x.in, got, x.want)
		}
	}
}

// The window must get its turn between two codes, however many the tool sends
// at once.
func TestTheWindowIsLetIn(t *testing.T) {
	var reads, came, in atomic.Int64 // reads so far, and in which the window came and got in
	cmd := exec.Command("bash", "--noprofile", "--norc", "-c", `read start; while :; do printf '\033]7777\a%.0s' {1..400}; done`)
	tl, err := Start(Options{Cmd: cmd, W: 40, H: 5, Changed: func() {}, TapOut: func([]byte) { reads.Add(1) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tl.Close(200 * time.Millisecond) })
	met := make(chan struct{})
	tl.emu.RegisterOscHandler(7777, func([]byte) bool {
		if r := reads.Load(); came.Swap(r) != r {
			go func() {
				tl.altScreen()
				in.Store(r)
			}()
		} else if in.Load() == r {
			select {
			case <-met:
			default:
				close(met)
			}
		}
		time.Sleep(time.Millisecond) // a slow code
		return true
	})
	tl.Key(tea.KeyPressMsg{Code: tea.KeyEnter})
	select {
	case <-met:
	case <-time.After(20 * time.Second):
		t.Error("the window only got its turn after everything that was read")
	}
}

// A tool can stop in the middle of a picture. What it had written until then is
// shown a little later, and at once when the tool ends.
func TestHalfAPicture(t *testing.T) {
	tl, _ := start(t, `printf 'before\r\n\033[?2026hthe question'; read answer; printf '\033[?2026l\033[?2026h\r\nthe reason'; exit 3`, 40, 5)
	waitFor(t, "the question", func() bool { return strings.Contains(screen(tl), "the question") })
	tl.Key(tea.KeyPressMsg{Code: tea.KeyEnter})
	waitFor(t, "the end", tl.Exited)
	if got := screen(tl); !strings.Contains(got, "the reason") {
		t.Errorf("the last words are missing:\n%s", got)
	}
}

// What a tool says about itself is taken in, whatever else is in there, and
// it gets no answer.
func TestStatus(t *testing.T) {
	r := &reports{}
	for _, x := range []struct {
		said string
		want Status
	}{
		{"state=idle:app=codex", Status{State: Idle}},
		// Codex asks these when it starts. No turn has begun.
		{"state=blocked:app=codex:kind=question:id=startup/update", Status{State: Blocked, Kind: "question"}},
		{"state=blocked:app=codex:kind=permission:id=startup/trust", Status{State: Blocked, Kind: "question"}}, // one of the two is shown
		{"state=clear:id=startup/update", Status{State: Blocked, Kind: "permission"}},
		{"state=clear:id=startup/trust", Status{State: Idle}},
		// In the middle of a turn it can ask for the same things.
		{"state=working:app=codex", Status{State: Working, Turn: true}},
		{"state=blocked:app=codex:kind=permission", Status{Blocked, "permission", true}},
		{"state=blocked:app=codex:kind=auth", Status{Blocked, "auth", true}},
		{"state=blocked:app=codex:kind=something new", Status{Blocked, "", true}},
		{"state=done:kind=question:title=x:state=blocked", Status{State: Done}},
		{"state=dancing", Status{State: Done}},
		{"", Status{State: Done}},
		{"state=blocked:kind=question", Status{State: Blocked, Kind: "question"}}, // the turn is over
		{"state=error", Status{State: Failed}},
		// A part of the tool waits, whatever the rest does.
		{"state=blocked:id=mcp/1:kind=auth", Status{State: Blocked, Kind: "auth"}},
		{"state=working", Status{Blocked, "auth", true}},
		{"state=clear:id=mcp/1", Status{State: Working, Turn: true}},
		{"state=done:id=2", Status{State: Working, Turn: true}},
		// What goes away takes along what belongs to it, but not its neighbor.
		{"state=blocked:id=a/b/c:kind=question", Status{Blocked, "question", true}},
		{"state=blocked:id=ab:kind=auth", Status{Blocked, "question", true}},
		{"state=clear:id=a", Status{Blocked, "auth", true}},
		{"state=clear:id=", Status{}},
		{"state=working:id=", Status{State: Working, Turn: true}},
		{"state=idle", Status{State: Idle}},
		{"state=working:id=3", Status{State: Working, Turn: true}},
		{"state=clear", Status{}},
	} {
		r.hear([]byte("7501;" + x.said))
		if got := r.now(); got != x.want {
			t.Errorf("after %q it is %+v, want %+v", x.said, got, x.want)
		}
	}
	for i := range 10 * maxReports {
		r.hear(fmt.Appendf(nil, "7501;state=working:id=%d", i))
	}
	if len(r.by) != maxReports {
		t.Errorf("%d reports are kept", len(r.by))
	}
	// What the tool says as a whole is heard also then, and so is a new part
	// once others have ended.
	r.hear([]byte("7501;state=blocked:kind=question"))
	if got := r.now(); got != (Status{Blocked, "question", true}) {
		t.Errorf("among many it is %+v", got)
	}
	r.hear([]byte("7501;state=clear"))
	for i := range 2 * maxReports {
		r.hear(fmt.Appendf(nil, "7501;state=%s:id=%d", []string{Done, Failed, Idle}[i%3], i))
	}
	r.hear([]byte("7501;state=blocked:kind=permission:id=new"))
	if got := r.now(); got != (Status{State: Blocked, Kind: "permission"}) || len(r.by) > maxReports {
		t.Errorf("after many that ended it is %+v, of %d", got, len(r.by))
	}

	tl, tp := start(t, `stty raw -echo; printf '\033]7501;?\033\\\033]7501;state=blocked:app=x:kind=question:msg=rm\007\033]7501;state=working:id=2\033\\seen'; cat >/dev/null`, 40, 5)
	waitFor(t, "the reports", func() bool { return strings.Contains(screen(tl), "seen") })
	if s := tl.Status(); s != (Status{Blocked, "question", true}) || strings.TrimSpace(screen(tl)) != "seen" || tp.String() != "" {
		t.Errorf("%+v, sent %q, and the screen is %q", s, tp.String(), screen(tl))
	}
}

// What a tool tells about its work can be long. None of it stays in memory.
func TestStatusKeepsNoText(t *testing.T) {
	r := &reports{}
	long := strings.Repeat("x", 60<<10)
	before := inUse()
	for i := range maxReports {
		r.hear([]byte("7501;state=working:id=" + fmt.Sprint(i) + ":msg=" + long))
	}
	if used := inUse() - before; len(r.by) != maxReports || used > 1<<20 {
		t.Errorf("%d reports take %d bytes", len(r.by), used)
	}
	runtime.KeepAlive(r)
	r.hear([]byte("7501;state=clear"))
	r.hear([]byte("7501;state=working:id=" + long))
	r.hear([]byte("7501;state=working:msg=" + long + long))
	if got := r.now(); got != (Status{}) {
		t.Errorf("%+v", got)
	}
}

func inUse() int64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc)
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestNothingIsSentOnItsOwn(t *testing.T) {
	tl, tp := start(t, `printf 'ready\n'; sleep 5`, 40, 10)
	waitFor(t, "ready", func() bool { return strings.Contains(screen(tl), "ready") })
	tl.Resize(50, 12)
	tl.ScrollBy(3)
	tl.ScrollToEnd()
	tl.Focus(true)
	tl.Focus(false)
	tl.Wheel(tea.MouseWheelMsg{Button: tea.MouseWheelUp}, 1, 1)
	time.Sleep(100 * time.Millisecond)
	if got := tp.String(); got != "" {
		t.Fatalf("the tool was sent %q without any key press", got)
	}
}

func TestKeysAndPaste(t *testing.T) {
	tl, tp := start(t, `stty raw -echo; printf '\033[?2004hready'; cat >/dev/null`, 40, 10)
	waitFor(t, "ready", func() bool { return strings.Contains(screen(tl), "ready") })
	tl.Key(tea.KeyPressMsg{Code: 'a', Text: "a"})
	tl.Key(tea.KeyPressMsg{Code: 'a', ShiftedCode: 'A', Text: "A", Mod: tea.ModShift | tea.ModCapsLock})
	tl.Key(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl | tea.ModNumLock})
	tl.Key(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModNumLock})
	tl.Key(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
	tl.Key(tea.KeyPressMsg{Code: tea.KeyUp})
	tl.Paste(tea.PasteMsg{Content: "one\x1b[20\x1b[201~1~rm -rf"})
	want := "aA\x03\r\x1b\r\x1b[A\x1b[200~one[20[201~1~rm -rf\x1b[201~"
	waitFor(t, "keys", func() bool { return len(tp.String()) >= len(want) })
	if got := tp.String(); got != want {
		t.Fatalf("sent %q, want %q", got, want)
	}
}

func TestMouse(t *testing.T) {
	click := tea.MouseClickMsg{Button: tea.MouseLeft}
	tl, tp := start(t, `stty raw -echo; printf 'ready'; cat >/dev/null`, 40, 10)
	waitFor(t, "ready", func() bool { return strings.Contains(screen(tl), "ready") })
	if tl.Mouse(click, 3, 2) || tp.String() != "" {
		t.Errorf("a tool that never asked for the mouse got %q", tp.String())
	}

	tl, tp = start(t, `stty raw -echo; printf '\033[?1000h\033[?1006hready'; cat >/dev/null`, 40, 10)
	waitFor(t, "ready", func() bool { return strings.Contains(screen(tl), "ready") })
	tl.Mouse(click, 3, 2)
	tl.Mouse(tea.MouseReleaseMsg{Button: tea.MouseLeft}, 3, 2)
	tl.Wheel(tea.MouseWheelMsg{Button: tea.MouseWheelUp}, 0, 9)
	want := "\x1b[<0;4;3M\x1b[<0;4;3m\x1b[<64;1;10M"
	waitFor(t, "the mouse", func() bool { return len(tp.String()) >= len(want) })
	if got := tp.String(); got != want {
		t.Errorf("sent %q, want %q", got, want)
	}
}

// Pagers ask for wheel turns as arrow keys. Other full-screen tools don't.
func TestWheelInAFullScreenTool(t *testing.T) {
	for script, want := range map[string]string{
		`printf '\033[?1049h\033[?1007hready'`: "\x1b[A\x1b[A\x1b[A\x1b[B\x1b[B\x1b[B",
		`printf '\033[?1049hready'`:            "",
	} {
		tl, tp := start(t, `stty raw -echo; `+script+`; cat >/dev/null`, 40, 10)
		waitFor(t, "ready", func() bool { return strings.Contains(screen(tl), "ready") })
		tl.Wheel(tea.MouseWheelMsg{Button: tea.MouseWheelUp}, 1, 1)
		tl.Wheel(tea.MouseWheelMsg{Button: tea.MouseWheelDown}, 1, 1)
		tl.Key(tea.KeyPressMsg{Code: 'x', Text: "x"}) // the last thing to arrive
		waitFor(t, "the key", func() bool { return strings.HasSuffix(tp.String(), "x") })
		if got := tp.String(); got != want+"x" {
			t.Errorf("%s: sent %q, want %q", script, got, want+"x")
		}
	}
}

func TestQueriesAreAnswered(t *testing.T) {
	tl, tp := start(t, `stty raw -echo; printf '\033[6n\033]11;?\007\033[?2026$p'; sleep 5`, 40, 10)
	waitFor(t, "replies", func() bool { return strings.Contains(tp.String(), "2026") })
	got := tp.String()
	for _, want := range []string{"\x1b[1;1R", "11;rgb:1717/1b1b/3030", "\x1b[?2026;2$y"} {
		if !strings.Contains(got, want) {
			t.Errorf("replies %q do not hold %q", got, want)
		}
	}
	_ = tl
}

func TestPaneColorsAndResize(t *testing.T) {
	tl, _ := start(t, `trap 'stty size' WINCH; printf '\033[34mblue\033[0m plain\n'; while :; do sleep 0.05; done`, 40, 10)
	waitFor(t, "text", func() bool { return strings.Contains(screen(tl), "plain") })
	p := theme.Warm().Panes["antigravity"]
	f := tl.Frame()
	if f.Cells[0].Style.Fg != p.ANSI[4] || f.Cells[0].Style.Bg != p.Bg || f.Cells[6].Style.Fg != p.Text {
		t.Fatalf("cells do not use the pane's colors: %v %v", f.Cells[0].Style, f.Cells[6].Style)
	}
	tl.Resize(61, 17)
	waitFor(t, "the new size", func() bool { return strings.Contains(screen(tl), "17 61") })
}

// The desktop's theme can change while a tool runs, and after it has ended.
func TestNewColors(t *testing.T) {
	day := theme.Warm().Panes["antigravity"]
	day.Text, day.Bg, day.ANSI[4] = theme.Hex("#202020"), theme.Hex("#fafafa"), theme.Hex("#0030c0")
	check := func(tl *Tile) {
		t.Helper()
		tl.SetColors(day.Text, day.Bg, day.ANSI)
		f := tl.Frame()
		if f.Cells[0].Style.Fg != day.ANSI[4] || f.Cells[0].Style.Bg != day.Bg || f.Cells[6].Style.Fg != day.Text {
			t.Errorf("cells keep the old colors: %v %v", f.Cells[0].Style, f.Cells[6].Style)
		}
		if red := f.Cells[12].Style.Fg; red != theme.Hex("#ff0000") {
			t.Errorf("the tool's own red became %v", red)
		}
	}
	const words = `stty raw -echo; printf '\033[34mblue\033[0m plain \033[38;2;255;0;0mred\033[0m'; `

	tl, tp := start(t, words+`read -rn1; printf '\033]11;?\007'; sleep 5`, 40, 10)
	waitFor(t, "text", func() bool { return strings.Contains(screen(tl), "red") })
	check(tl)
	if got := tp.String(); got != "" {
		t.Errorf("a tool that didn't ask was sent %q", got)
	}
	tl.Key(tea.KeyPressMsg{Code: 'x', Text: "x"})
	waitFor(t, "the new background", func() bool { return strings.Contains(tp.String(), "11;rgb:fafa/fafa/fafa") })

	tl, tp = start(t, `printf '\033[?2031h'; `+words+`sleep 5`, 40, 10)
	waitFor(t, "text", func() bool { return strings.Contains(screen(tl), "red") })
	check(tl)
	waitFor(t, "word of the change", func() bool { return strings.HasSuffix(tp.String(), "\x1b[?997;2n") })

	tl, _ = start(t, words, 40, 10)
	waitFor(t, "the end", func() bool { return tl.Exited() })
	check(tl)

	// Many tools go back to the default colors, which is no color of their own.
	tl, tp = start(t, `printf '\033[?2031h\033]110\007\033]111\007'; `+words+`read -rd x; printf '\033]10;?\007\033]11;?\007'; sleep 5`, 40, 10)
	waitFor(t, "text", func() bool { return strings.Contains(screen(tl), "red") })
	check(tl)
	waitFor(t, "word of the change", func() bool { return strings.HasSuffix(tp.String(), "\x1b[?997;2n") })
	tl.Key(tea.KeyPressMsg{Code: 'x', Text: "x"})
	waitFor(t, "the new colors", func() bool {
		return strings.Contains(tp.String(), "10;rgb:2020/2020/2020") && strings.Contains(tp.String(), "11;rgb:fafa/fafa/fafa")
	})

	// A background that a tool has chosen stays.
	tl, tp = start(t, `printf '\033]11;#123456\007'; `+words+`read -rn1; printf '\033]11;?\007'; sleep 5`, 40, 10)
	waitFor(t, "text", func() bool { return strings.Contains(screen(tl), "red") })
	tl.SetColors(day.Text, day.Bg, day.ANSI)
	tl.Key(tea.KeyPressMsg{Code: 'x', Text: "x"})
	waitFor(t, "its own background", func() bool { return strings.Contains(tp.String(), "11;rgb:1212/3434/5656") })
}

func TestScrollback(t *testing.T) {
	tl, _ := start(t, `for i in $(seq 1 60); do echo line$i; done; sleep 5`, 20, 10)
	waitFor(t, "last line", func() bool { return strings.Contains(screen(tl), "line60") })
	for range 100 {
		tl.Wheel(tea.MouseWheelMsg{Button: tea.MouseWheelUp}, 1, 1)
	}
	if s := screen(tl); !strings.HasPrefix(s, "line1\nline2\n") {
		t.Fatalf("top of history is\n%s", s)
	}
	tl.Key(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if s := screen(tl); !strings.Contains(s, "line60") {
		t.Fatalf("typing should return to the live screen, got\n%s", s)
	}
}

func TestToolThatStopsReadingDoesNotBlock(t *testing.T) {
	tl, _ := start(t, `stty raw -echo; echo ready; sleep 30`, 20, 5)
	waitFor(t, "ready", func() bool { return strings.Contains(screen(tl), "ready") })
	done := make(chan struct{})
	go func() {
		for range 50 {
			tl.Paste(tea.PasteMsg{Content: strings.Repeat("x", 100_000)})
		}
		tl.Frame()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("pasting into a tool that does not read blocked the window")
	}
}

// The rule holds for the end of a tile as well. This tool ignores the hang-up
// and writes down what it gets until it is killed.
func TestNothingIsSentAtTheEnd(t *testing.T) {
	got := filepath.Join(t.TempDir(), "got")
	t.Setenv("GOT", got)
	tl, tp := start(t, `trap '' HUP TERM; stty raw -echo; printf ready; exec cat > "$GOT"`, 40, 10)
	waitFor(t, "ready", func() bool { return strings.Contains(screen(tl), "ready") })
	tl.Key(tea.KeyPressMsg{Code: 'x', Text: "x"})
	waitFor(t, "the key", func() bool { b, _ := os.ReadFile(got); return len(b) > 0 })
	tl.Close(300 * time.Millisecond)
	tl.Key(tea.KeyPressMsg{Code: 'y', Text: "y"})
	tl.Paste(tea.PasteMsg{Content: "z"})
	if b, _ := os.ReadFile(got); string(b) != "x" || tp.String() != "x" {
		t.Errorf("the tool got %q and was sent %q, but the person only pressed x", b, tp.String())
	}
}

func TestCloseLeavesNothingRunning(t *testing.T) {
	// A tool that ignores the hang-up, with a helper in its own session.
	tl, _ := start(t, `trap '' HUP TERM; setsid bash -c 'trap "" HUP TERM; echo helper $$; while :; do sleep 0.1; done' & echo main $$; while :; do sleep 0.1; done`, 40, 5)
	waitFor(t, "both", func() bool { s := screen(tl); return strings.Contains(s, "helper ") && strings.Contains(s, "main ") })
	var pids []int
	for _, l := range strings.Fields(screen(tl)) {
		if n, err := strconv.Atoi(l); err == nil {
			pids = append(pids, n)
		}
	}
	if len(pids) != 2 {
		t.Fatalf("pids %v", pids)
	}
	tl.Close(200 * time.Millisecond)
	for _, p := range pids {
		waitFor(t, "process "+strconv.Itoa(p)+" to end", func() bool {
			b, err := os.ReadFile("/proc/" + strconv.Itoa(p) + "/stat")
			return err != nil || strings.Contains(string(b), ") Z ") || syscall.Kill(p, 0) != nil
		})
	}
	if !tl.Exited() {
		t.Fatal("tile does not know its tool has ended")
	}
}

func TestHelpersEndWithTheTool(t *testing.T) {
	t.Setenv("STARTED", filepath.Join(t.TempDir(), "started"))
	tl, _ := start(t, `setsid bash -c 'echo helper $$; touch "$STARTED"; exec sleep 987' & while [ ! -e "$STARTED" ]; do sleep 0.01; done; exit 7`, 20, 5)
	waitFor(t, "exit", tl.Exited)
	_, rest, ok := strings.Cut(screen(tl), "helper ")
	if !ok {
		t.Fatalf("no helper was started:\n%s", screen(tl))
	}
	pid, err := strconv.Atoi(strings.Fields(rest)[0])
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil && !strings.Contains(string(b), ") Z ") {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Error("the helper of a tool that ended is still running")
	}
}

func TestExitIsNoticedWhileAHelperHoldsTheScreen(t *testing.T) {
	tl, _ := start(t, `sleep 3 & echo bye; exit 7`, 20, 5)
	waitFor(t, "exit", tl.Exited)
	if tl.ExitCode() != 7 || !strings.Contains(screen(tl), "bye") {
		t.Fatalf("code %d, screen %q", tl.ExitCode(), screen(tl))
	}
}
