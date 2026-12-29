package main

import (
	"os/exec"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/e2e"
)

func TestRunRespectsWaitTimeout(t *testing.T) {
	cmd := exec.Command("sh", "-c", "printf 'ready\\n'; sleep 5")
	s, err := e2e.Open(cmd, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := run(s, "wait:ready", 2*time.Second); err != nil {
		t.Fatalf("expected ready text: %v", err)
	}

	start := time.Now()
	if err := run(s, "wait:never-appears", 80*time.Millisecond); err == nil {
		t.Fatal("expected wait timeout error")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("wait took %v, expected custom timeout near 80ms", elapsed)
	}

	start = time.Now()
	if err := run(s, "gone:ready", 80*time.Millisecond); err == nil {
		t.Fatal("expected gone timeout error")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("gone took %v, expected custom timeout near 80ms", elapsed)
	}
}
