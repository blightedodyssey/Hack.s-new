package claude

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// script is a stand-in whose "auth status" is a piece of shell script.
func script(t *testing.T, status string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "claude")
	text := "#!/bin/sh\nif [ \"$1 $2\" = \"auth status\" ]; then\n" + status + "\nfi\nexec '" + filepath.Join(faketest.Tools(t), "claude") + "' \"$@\"\n"
	if err := os.WriteFile(file, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestSignedOut(t *testing.T) {
	for name, status := range map[string]string{
		"as JSON":  `echo '{"loggedIn": false, "authMethod": "none", "apiProvider": "firstParty"}'; exit 1`,
		"as words": `echo 'Not logged in. Run claude auth login to authenticate.' >&2; exit 1`,
	} {
		r := open(t, provider.Options{Command: script(t, status)})
		ev := faketest.Until(t, r, "signed out", func(e provider.Event) bool { _, ok := e.(provider.SignedOut); return ok })
		if len(ev) != 1 {
			t.Errorf("%s: before that came %#v", name, ev)
		}
	}
	r := open(t, provider.Options{}, "FAKE_SIGNED_OUT=1")
	faketest.Next[provider.SignedOut](t, r)

	r = open(t, provider.Options{})
	_ = r.Send("signout")
	if s := faketest.Next[provider.SignedOut](t, r); s.Reason != "Not logged in" {
		t.Errorf("%+v", s)
	}
}

// A check that fails says nothing about the sign-in. What is really wrong has
// to show.
func TestSignInCheckFails(t *testing.T) {
	r := open(t, provider.Options{Command: script(t, `echo 'unknown command auth' >&2; exit 1`)})
	faketest.Next[provider.Ready](t, r)

	file := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(file, []byte("#!/bin/sh\necho 'node: bad option' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r = open(t, provider.Options{Command: file})
	ev := faketest.Until(t, r, "the end", func(e provider.Event) bool { _, ok := e.(provider.Exited); return ok })
	if e := ev[len(ev)-1].(provider.Exited); e.Err != "node: bad option" || len(ev) != 1 {
		t.Errorf("%#v", ev)
	}
}

// hangs is an "auth status" that ignores requests to end, with a helper that
// does so too. Their process ids are in the file.
func hangs(t *testing.T) (command string, pids func() []int) {
	file := filepath.Join(t.TempDir(), "pids")
	command = script(t, `trap '' TERM HUP INT
(while :; do sleep 0.2; done) &
echo $$ $! end > '`+file+`'
while :; do sleep 0.2; done`)
	return command, func() []int {
		for limit := time.Now().Add(10 * time.Second); time.Now().Before(limit); time.Sleep(5 * time.Millisecond) {
			b, _ := os.ReadFile(file)
			if f := strings.Fields(string(b)); len(f) == 3 {
				a, _ := strconv.Atoi(f[0])
				b, _ := strconv.Atoi(f[1])
				return []int{a, b}
			}
		}
		t.Fatal("the check did not start")
		return nil
	}
}

func gone(t *testing.T, pids []int) {
	t.Helper()
	for _, pid := range pids {
		limit := time.Now().Add(5 * time.Second)
		for !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			// A process that has ended stays in the list until it is collected.
			if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err != nil || strings.Contains(string(b), ") Z ") {
				break
			}
			if time.Now().After(limit) {
				t.Errorf("process %d is still running", pid)
				_ = syscall.Kill(pid, syscall.SIGKILL)
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
}

func TestCloseDuringTheSignInCheck(t *testing.T) {
	command, pids := hangs(t)
	r := open(t, provider.Options{Command: command})
	p := pids()
	start := time.Now()
	r.Close()
	if d := time.Since(start); d > 6*time.Second {
		t.Errorf("closing took %s", d)
	}
	gone(t, p)
}

func TestSignInCheckHangs(t *testing.T) {
	defer func(d time.Duration) { checkLimit = d }(checkLimit)
	checkLimit = 500 * time.Millisecond
	command, pids := hangs(t)
	r := open(t, provider.Options{Command: command})
	p := pids()
	faketest.Next[provider.Ready](t, r)
	gone(t, p)
	r.alone(t)
	r.Close()
}
