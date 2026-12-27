// Package faketest builds the stand-in tools for a test.
package faketest

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

var (
	once sync.Once
	dir  string
	fail error
)

// Tools returns a folder that holds the stand-ins claude, codex and agy.
func Tools(t testing.TB) string {
	t.Helper()
	once.Do(func() {
		dir = filepath.Join(os.TempDir(), "harness-fake-tools")
		if fail = os.MkdirAll(dir, 0o755); fail != nil {
			return
		}
		tmp := filepath.Join(dir, "fake-"+time.Now().Format("150405.000000000"))
		out, err := exec.Command("go", "build", "-o", tmp, "github.com/blightedodyssey/hack.s/tools/fake").CombinedOutput()
		if err != nil {
			fail = err
			t.Logf("%s", out)
			return
		}
		// Test packages run at the same time, so swap the files in whole.
		for _, n := range []string{"claude", "codex", "agy"} {
			l := tmp + "-" + n
			if fail = os.Link(tmp, l); fail != nil {
				return
			}
			if fail = os.Rename(l, filepath.Join(dir, n)); fail != nil {
				return
			}
		}
		fail = os.Remove(tmp)
	})
	if fail != nil {
		t.Fatal(fail)
	}
	return dir
}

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
