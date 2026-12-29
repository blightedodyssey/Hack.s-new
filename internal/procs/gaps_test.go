package procs

import (
	"bufio"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func uniqueSessionID() string { return "test-" + rand.Text() }

// Unmarked must drop both Border-line marks and leave everything else alone,
// or programs started outside Border-line's control could be ended with a tile.
func TestUnmarkedStripsTileAndSessionOnly(t *testing.T) {
	orig := []string{
		"PATH=/usr/bin",
		Variable + "=tile-mark",
		"HOME=/tmp/example",
		session + "=20260102-030405-aaaa",
		"OTHER=value",
	}
	before := slices.Clone(orig)
	got := Unmarked(orig)
	want := []string{"PATH=/usr/bin", "HOME=/tmp/example", "OTHER=value"}
	if !slices.Equal(got, want) {
		t.Fatalf("Unmarked = %q, want %q", got, want)
	}
	if !slices.Equal(orig, before) {
		t.Fatalf("Unmarked changed caller slice: %q", orig)
	}
}

// Empty or own-session ids must not end any other session's helpers.
func TestSessionEmptyAndOwnIdLeaveOtherSessionsAlone(t *testing.T) {
	own, other := uniqueSessionID(), uniqueSessionID()
	spawn := func(id string) int {
		cmd := exec.Command("setsid", "sleep", "987")
		cmd.Env = InSession(Unmarked(os.Environ()), id)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { _ = cmd.Wait() }()
		t.Cleanup(func() { _ = cmd.Process.Kill() })
		return cmd.Process.Pid
	}

	theirs := spawn(other)
	mine := spawn(own)
	until(t, "both session helpers to carry their environment", func() bool {
		return (&Tool{&exec.Cmd{}, []byte(session + "=" + other)}).signal(0) &&
			(&Tool{&exec.Cmd{}, []byte(session + "=" + own)}).signal(0)
	})

	// With BORDERLINE_SESSION set, empty id must still be rejected by the
	// explicit id == "" / id != "" check rather than matching os.Getenv(session).
	t.Setenv(session, own)
	if EndSession("") {
		t.Fatal("EndSession(\"\") reported ending a process")
	}
	if !running(theirs) || !running(mine) {
		t.Fatalf("EndSession(\"\") killed a session: theirs=%v mine=%v", running(theirs), running(mine))
	}

	if EndSession(own) {
		t.Fatal("EndSession(own) reported ending a process")
	}
	if !running(mine) || !running(theirs) {
		t.Fatalf("EndSession(own) killed a session: mine=%v theirs=%v", running(mine), running(theirs))
	}

	KillSession("")
	if !running(theirs) || !running(mine) {
		t.Fatalf("KillSession(\"\") killed a session: theirs=%v mine=%v", running(theirs), running(mine))
	}

	KillSession(own)
	if !running(mine) || !running(theirs) {
		t.Fatalf("KillSession(own) killed own or other session: mine=%v theirs=%v", running(mine), running(theirs))
	}

	t.Setenv(session, "")
	KillSession(other)
	if running(theirs) {
		t.Error("other session helper still running after KillSession")
	}
	KillSession(own)
	if running(mine) {
		t.Error("own session helper still running after KillSession")
	}
}

// EndSession must escalate to SIGKILL when a helper ignores SIGTERM.
func TestEndSessionKillsHelperIgnoringSIGTERM(t *testing.T) {
	id := uniqueSessionID()
	cmd := exec.Command("setsid", "bash", "-c", `trap '' TERM; echo READY; exec sleep 987`)
	cmd.Env = InSession(Unmarked(os.Environ()), id)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	pid := cmd.Process.Pid

	// Wait until bash confirms the TERM trap is installed before sending SIGTERM.
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "READY" {
		t.Fatalf("waiting for TERM trap: line=%q err=%v", line, err)
	}
	until(t, "helper to carry session mark", func() bool {
		return (&Tool{&exec.Cmd{}, []byte(session + "=" + id)}).signal(0)
	})

	if !EndSession(id) {
		t.Fatal("EndSession reported nothing to end")
	}
	if running(pid) {
		t.Error("helper ignoring SIGTERM survived EndSession")
	}
}

// inBrowser must stop walking ancestors at the tool itself, so a tool whose
// own executable name looks like a browser still has its helpers ended.
func TestInBrowserStopsAtToolProcess(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(bash)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	fakeBrowser := filepath.Join(dir, "chromium")
	if err := os.WriteFile(fakeBrowser, b, 0o700); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(fakeBrowser, "-c", `sleep 987 & echo $!; wait`)
	cmd.Env = Unmarked(os.Environ())
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	tool := Mark(cmd)
	if err := tool.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() { tool.Stop(syscall.SIGKILL, done, time.Second) })

	buf := make([]byte, 64)
	n, err := out.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	child := strings.TrimSpace(string(buf[:n]))
	if child == "" {
		t.Fatal("missing child pid")
	}

	until(t, "helper under browser-named tool to be found", func() bool {
		return len(tool.Helpers()) > 0
	})
	tool.Stop(syscall.SIGTERM, done, time.Second)
	if len(tool.Helpers()) != 0 {
		t.Fatalf("helpers left behind: %v", tool.Helpers())
	}
}
