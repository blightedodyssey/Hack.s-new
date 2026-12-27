// Package skip leaves a test out where a computer can't run it.
package skip

import (
	"os"
	"testing"
)

// Here leaves out the test because of something this computer does not allow.
// GitHub's computers can run every test, so there it is a failure. A check
// that passes means that nothing was left out for this reason.
func Here(t testing.TB, format string, args ...any) {
	t.Helper()
	if os.Getenv("CI") != "" {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
}
