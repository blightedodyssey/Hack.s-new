package term

import (
	"image/color"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/canvas"
)

// cleanPaste must strip C1 controls (U+0080..U+009F, including 8-bit CSI
// U+009B) so pasted text cannot close bracketed paste and inject keystrokes,
// while keeping U+00A0 and normal non-ASCII text intact.
func TestCleanPasteStripsC1ControlsKeepsUTF8(t *testing.T) {
	in := "a\x1bb\x03c\u0080d\u009b201~yes\u009fe\u00a0f\u00e9g"
	want := "abcd201~yese\u00a0f\u00e9g"
	if got := cleanPaste(in); got != want {
		t.Fatalf("cleanPaste = %q, want %q", got, want)
	}
}

// When reports reach maxReports, room() must evict finished parts and keep
// Blocked parts so an already-recorded Blocked status is not evicted while
// finished parts can be dropped instead.
func TestReportsEvictionKeepsBlockedParts(t *testing.T) {
	var r reports
	r.hear([]byte("7501;id=perm-part:state=blocked:kind=permission"))
	for i := range maxReports - 1 {
		r.hear([]byte("7501;id=done-" + strconv.Itoa(i) + ":state=done"))
	}
	// Adding one more part triggers eviction inside room().
	r.hear([]byte("7501;id=extra:state=working"))

	got := r.now()
	if got.State != Blocked || got.Kind != "permission" {
		t.Fatalf("Status after eviction = %+v, want Blocked/permission preserved", got)
	}
}

// When multiple parts are Blocked with different kinds, now() must pick the
// same highest-sorting kind deterministically regardless of map iteration order.
func TestReportsBlockedKindDeterministic(t *testing.T) {
	var r reports
	r.hear([]byte("7501;id=a:state=blocked:kind=auth"))
	r.hear([]byte("7501;id=b:state=blocked:kind=permission"))
	r.hear([]byte("7501;id=c:state=blocked:kind=question"))

	for range 50 {
		got := r.now()
		if got.State != Blocked || got.Kind != "question" {
			t.Fatalf("now() = %+v, want Blocked/question", got)
		}
	}
}

// Concurrent hear() and now() must be race-free under the race detector.
func TestReportsConcurrentHearAndNow(t *testing.T) {
	var r reports
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range 200 {
			r.hear([]byte("7501;id=p" + strconv.Itoa(i%10) + ":state=working"))
			r.hear([]byte("7501;id=p" + strconv.Itoa(i%10) + ":state=done"))
		}
	}()
	go func() {
		defer wg.Done()
		for range 400 {
			_ = r.now()
		}
	}()
	wg.Wait()
}

// inputQueue.take must return immediately with ok=false once closed, even if
// nothing was ever written.
func TestInputQueueTakeReturnsOnClose(t *testing.T) {
	q := newInputQueue()
	done := make(chan bool, 1)
	go func() {
		_, ok := q.take()
		done <- ok
	}()
	time.Sleep(10 * time.Millisecond)
	q.close()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("take() returned ok=true after close on empty queue")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("take() hung after close on empty queue")
	}
}

// Focus(true) must send focus-in (\x1b[I), Focus(false) must send focus-out
// (\x1b[O), and Focus after exit must send no further bytes.
func TestFocusSendsCorrectDirectionAndStopsAfterExit(t *testing.T) {
	var sent atomic.Int64
	cmd := exec.Command("sh", "-c", `
		stty raw -echo
		printf '\033[?1004hREADY\r\n'
		dd bs=1 count=6 2>/dev/null | od -An -tx1
	`)
	tile, err := Start(Options{
		Cmd:     cmd,
		W:       60,
		H:       10,
		Changed: func() {},
		Tap:     func(b []byte) { sent.Add(int64(len(b))) },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer tile.Close(time.Second)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(tile.Text(), "READY") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(tile.Text(), "READY") {
		t.Fatalf("tool never became ready: %q", tile.Text())
	}

	tile.Focus(true)
	tile.Focus(false)

	select {
	case <-tile.done:
	case <-time.After(3 * time.Second):
		t.Fatalf("tool did not finish reading focus events; screen=%q", tile.Text())
	}
	// \x1b[I = 1b 5b 49, \x1b[O = 1b 5b 4f
	text := tile.Text()
	if !strings.Contains(text, "1b 5b 49 1b 5b 4f") {
		t.Fatalf("focus sequence mismatch, screen:\n%s", text)
	}

	// Focus after exit must not emit any more bytes to the tool.
	before := sent.Load()
	tile.Focus(true)
	tile.Focus(false)
	time.Sleep(50 * time.Millisecond)
	if after := sent.Load(); after != before {
		t.Fatalf("Focus after exit wrote %d extra bytes", after-before)
	}
}

// Draw must respect the destination rect bounds and skip cells that would
// overflow the right edge (such as a wide rune at the last column).
func TestDrawClipsWideCellAtRectEdge(t *testing.T) {
	cmd := exec.Command("sh", "-c", `printf 'ab中cd\r\n'; sleep 5`)
	tile, err := Start(Options{Cmd: cmd, W: 10, H: 4, Changed: func() {}})
	if err != nil {
		t.Fatal(err)
	}
	defer tile.Close(time.Second)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(tile.Text(), "ab中cd") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Destination width 3 holds 'a' (x=0), 'b' (x=1), and must skip '中' (width 2 at x=2).
	c := canvas.New(5, 4, nil, nil)
	tile.Draw(c, canvas.Rect{X: 0, Y: 0, W: 3, H: 2})
	if got := c.At(0, 0).Content; got != "a" {
		t.Fatalf("cell(0,0) = %q, want a", got)
	}
	if got := c.At(1, 0).Content; got != "b" {
		t.Fatalf("cell(1,0) = %q, want b", got)
	}
	if got := c.At(2, 0).Content; got == "中" {
		t.Fatalf("wide rune at x=2 overflowed rect width 3")
	}
}

// Concurrent Resize, SetColors, ScrollBy, ScrollToEnd, and Frame while the
// child streams output must be race-free.
func TestTileConcurrentOperationsNoRace(t *testing.T) {
	cmd := exec.Command("sh", "-c", `i=0; while [ $i -lt 60 ]; do printf 'row-%d\r\n' $i; i=$((i+1)); done`)
	tile, err := Start(Options{
		Cmd:     cmd,
		W:       40,
		H:       10,
		Fg:      color.RGBA{R: 255, G: 255, B: 255, A: 255},
		Bg:      color.RGBA{R: 0, G: 0, B: 0, A: 255},
		Changed: func() {},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer tile.Close(time.Second)

	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(4)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				tile.Resize(30+i%15, 8+i%6)
			}
		}
	}()
	go func() {
		defer wg.Done()
		var ansi [16]color.Color
		ansi[1] = color.RGBA{R: 200, G: 0, B: 0, A: 255}
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				tile.SetColors(color.RGBA{R: uint8(i), G: 255, B: 255, A: 255}, color.RGBA{R: 0, G: 0, B: uint8(i), A: 255}, ansi)
			}
		}
	}()
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				tile.ScrollBy(2)
				tile.ScrollToEnd()
			}
		}
	}()
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				_ = tile.Frame()
			}
		}
	}()

	select {
	case <-tile.done:
	case <-time.After(5 * time.Second):
		t.Fatal("child did not exit")
	}
	close(stop)
	wg.Wait()
	if code := tile.ExitCode(); code != 0 {
		t.Fatalf("ExitCode = %d, want 0", code)
	}
}
