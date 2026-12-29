// Package faketest builds the stand-in tools for a test.
package faketest

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// Names are the tools the stand-in can play, and a small MCP server.
var Names = []string{"claude", "codex", "agy", "opencode", "pi", "hermes", "mcp-server"}

// Tools returns a folder that holds the stand-ins.
func Tools(t testing.TB) string {
	t.Helper()
	dir, err := tools()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// folder is where the stand-ins go. Every person and every checkout has one
// of its own, so nobody tests against the stand-ins of someone else.
func folder() (string, error) {
	mod, err := exec.Command("go", "env", "GOMOD").Output()
	id := sha256.Sum256(bytes.TrimSpace(mod))
	return filepath.Join(os.TempDir(), fmt.Sprintf("borderline-fake-tools-%d-%x", os.Getuid(), id[:6])), err
}

var tools = sync.OnceValues(func() (string, error) {
	dir, err := folder()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// Several test programs run at the same time. The first one builds, and
	// for the others Go finds that there is nothing to do.
	lock, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return "", err
	}
	out, err := exec.Command("go", "build", "-buildvcs=false", "-o", filepath.Join(dir, "fake"), "github.com/blightedodyssey/hack.s/tools/fake").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w\n%s", err, out)
	}
	for _, n := range Names {
		// The stand-in knows by the name it is called by whom it plays.
		if err := os.Symlink("fake", filepath.Join(dir, n)); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return dir, nil
})

// Until reads events until ok says it is the one, and returns all of them.
func Until(t testing.TB, s provider.Session, what string, ok func(provider.Event) bool) []provider.Event {
	t.Helper()
	var got []provider.Event
	limit := time.After(10 * time.Second)
	for {
		select {
		case e, open := <-s.Events():
			if !open {
				t.Fatalf("the events ended before %s; got %#v", what, got)
			}
			got = append(got, e)
			if ok(e) {
				return got
			}
		case <-limit:
			t.Fatalf("no %s; got %#v", what, got)
		}
	}
}

// Next waits for the next event of one type.
func Next[E provider.Event](t testing.TB, s provider.Session) E {
	t.Helper()
	var want E
	Until(t, s, "event", func(e provider.Event) bool {
		v, ok := e.(E)
		if ok {
			want = v
		}
		return ok
	})
	return want
}
