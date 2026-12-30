package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func buildShot(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "shot")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build shot failed: %v\n%s", err, out)
	}
	return bin
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

func TestShotWaitFlag(t *testing.T) {
	bin := buildShot(t)

	t.Run("wait honors short timeout", func(t *testing.T) {
		start := time.Now()
		out, err := exec.Command(bin, "-wait", "150ms", "wait:never-appears", "--", "sh", "-c", "printf 'ready\\n'; sleep 5").CombinedOutput()
		elapsed := time.Since(start)
		if code := exitCode(err); code != 1 {
			t.Fatalf("exit code = %d, want 1; out=%s", code, out)
		}
		if elapsed > 700*time.Millisecond {
			t.Fatalf("wait took %v, expected close to 150ms", elapsed)
		}
	})

	t.Run("gone honors short timeout", func(t *testing.T) {
		start := time.Now()
		out, err := exec.Command(bin, "-wait", "150ms", "wait:ready", "gone:ready", "--", "sh", "-c", "printf 'ready\\n'; sleep 5").CombinedOutput()
		elapsed := time.Since(start)
		if code := exitCode(err); code != 1 {
			t.Fatalf("exit code = %d, want 1; out=%s", code, out)
		}
		if elapsed > 700*time.Millisecond {
			t.Fatalf("gone took %v, expected close to 150ms", elapsed)
		}
	})

	t.Run("passes when wait matches", func(t *testing.T) {
		out, err := exec.Command(bin, "-wait", "2s", "wait:ready", "--", "sh", "-c", "printf 'ready\\n'; sleep 1").CombinedOutput()
		if err != nil {
			t.Fatalf("expected exit 0, got %v; out=%s", err, out)
		}
	})

	for _, bad := range []string{"0", "-5s"} {
		t.Run("rejects "+bad, func(t *testing.T) {
			out, err := exec.Command(bin, "-wait", bad, "wait:ready", "--", "true").CombinedOutput()
			if code := exitCode(err); code != 2 {
				t.Fatalf("exit code for -wait %s = %d, want 2; out=%s", bad, code, out)
			}
			if !strings.Contains(string(out), "-wait must be positive") {
				t.Fatalf("stderr = %q, want '-wait must be positive'", out)
			}
		})
	}
}
