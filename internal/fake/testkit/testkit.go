// Package testkit has what tests need to give the same answer on every
// computer.
package testkit

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Skip leaves out the test because of something this computer does not allow.
// GitHub's computers can run every test, so there it is a failure. A check
// that passes means that nothing was left out for this reason.
func Skip(t testing.TB, format string, args ...any) {
	t.Helper()
	if os.Getenv("CI") != "" {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
}

// Work is how long the processors have worked for a program so far. Unlike the
// time on the clock, it does not grow when other programs keep them busy.
func Work(t testing.TB, pid int) time.Duration {
	t.Helper()
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		t.Fatal(err)
	}
	// The name of the program comes second and can hold spaces.
	f := bytes.Fields(b[bytes.LastIndexByte(b, ')')+1:])
	user, _ := strconv.Atoi(string(f[11]))
	system, _ := strconv.Atoi(string(f[12]))
	return time.Duration(user+system) * 10 * time.Millisecond
}

// Running reports whether a program runs that has this text in its command
// line.
func Running(text string) bool {
	return anyProgram(func(line string) bool { return strings.Contains(line, text) })
}

func anyProgram(ok func(line string) bool) bool {
	all, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, p := range all {
		if b, _ := os.ReadFile(p); ok(strings.ReplaceAll(strings.TrimSuffix(string(b), "\x00"), "\x00", " ")) {
			return true
		}
	}
	return false
}

// Gone waits until no such program runs any more.
func Gone(t testing.TB, text string) {
	t.Helper()
	for limit := time.Now().Add(20 * time.Second); Running(text); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("%q still runs", text)
		}
	}
}

// Killed runs work in a process of its own, kills that once the command runs
// that work has started, and waits until the command has ended too.
func Killed(t *testing.T, command string, work func()) {
	t.Helper()
	const inside = "BORDERLINE_TEST_KILLED"
	if os.Getenv(inside) != "" {
		work()
		time.Sleep(time.Minute)
	}
	cmd := exec.Command(os.Args[0], "-test.v", "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), inside+"=1")
	var said bytes.Buffer
	cmd.Stdout, cmd.WaitDelay = &said, time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { _ = cmd.Wait(); close(ended) }()
	for !anyProgram(func(line string) bool { return line == command }) {
		select {
		case <-ended:
			if strings.Contains(said.String(), "--- SKIP") {
				t.Skip("nothing to test: " + said.String())
			}
			t.Fatalf("it ended before %q ran: %s", command, &said)
		case <-time.After(10 * time.Millisecond):
		}
	}
	_ = cmd.Process.Kill()
	<-ended
	Gone(t, command)
}
