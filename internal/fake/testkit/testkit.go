// Package testkit has what tests need to give the same answer on every
// computer.
package testkit

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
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
