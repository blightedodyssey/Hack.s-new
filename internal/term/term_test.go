package term

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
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

// What a tool says about itself is taken in, whatever else is in there, and
// it gets no answer.
func TestStatus(t *testing.T) {
	r := &reports{}
	for _, x := range []struct {
		said string
		want Status
	}{
		{"state=idle:app=codex", Status{State: Idle}},
		{"state=working:app=codex", Status{State: Working}},
		{"state=blocked:app=codex:kind=permission", Status{Blocked, "permission"}},
		{"state=blocked:app=codex:kind=something new", Status{State: Blocked}},
		{"state=done:kind=question:title=x:state=blocked", Status{State: Done}},
		{"state=dancing", Status{State: Done}},
		{"", Status{State: Done}},
		{"state=error", Status{State: Failed}},
		// A part of the tool waits, whatever the rest does.
		{"state=blocked:id=start/trust:kind=auth", Status{Blocked, "auth"}},
		{"state=working", Status{Blocked, "auth"}},
		{"state=clear:id=start/trust", Status{State: Working}},
		{"state=done:id=2", Status{State: Working}},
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

	tl, tp := start(t, `stty raw -echo; printf '\033]7501;?\033\\\033]7501;state=blocked:app=x:kind=question:msg=rm\007\033]7501;state=working:id=2\033\\seen'; cat >/dev/null`, 40, 5)
	waitFor(t, "the reports", func() bool { return strings.Contains(screen(tl), "seen") })
	if s := tl.Status(); s != (Status{Blocked, "question"}) || strings.TrimSpace(screen(tl)) != "seen" || tp.String() != "" {
		t.Errorf("%+v, sent %q, and the screen is %q", s, tp.String(), screen(tl))
	}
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
