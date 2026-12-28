package session

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestLock(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	defer func(d time.Duration) { aMoment = d }(aMoment)
	aMoment = time.Hour // nobody waits for a window
	s := New("/home/me/app")
	first, err := Lock(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(s.ID); err != ErrOpen || !Open(s.ID) {
		t.Errorf("two windows have the same session: %v", err)
	}
	if other, err := Lock(New("/home/me/app").ID); err != nil {
		t.Errorf("another session: %v", err)
	} else {
		other.Release()
	}
	first.Release()
	if Open(s.ID) || Open("20260102-150405-gone") {
		t.Error("open without a window")
	}
	if left, _ := os.ReadDir(folder()); len(left) != 2 {
		t.Errorf("looking left something behind: %v", left)
	}
	again, err := Lock(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(); err != nil {
		t.Error(err)
	}
	if left, _ := os.ReadDir(folder()); len(left) != 1 { // that of the other session
		t.Errorf("left behind: %v", left)
	}
	again.Release()
	if _, err := Lock("../../x"); err == nil {
		t.Error("a name that is no session was locked")
	}
}

// A window sees the others that are open now, and not itself.
func TestOthers(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var all []*Session
	for i, open := range []bool{true, true, false} {
		s := New(fmt.Sprint("/home/me/app", i))
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		held, err := Lock(s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if open {
			defer held.Release()
		} else {
			held.Release()
		}
		all = append(all, s)
	}
	// The other window can be of a version that saves more.
	for range 2 {
		if got := Others(all[0].ID); len(got) != 1 || got[0].Dir != "/home/me/app1" {
			t.Errorf("%+v", got)
		}
		if err := os.WriteFile(path(all[1].ID), fmt.Appendf(nil, `{"version": %d, "new": 1, "dir": "/home/me/app1"}`, version+1), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if again, err := Lock(all[2].ID); err != nil {
		t.Errorf("looking kept a session that nobody has open: %v", err)
	} else {
		again.Release()
	}
}

// Whoever looks if a session is open must not keep another one from opening it.
func TestLockWhileOthersLook(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	id := New("/home/me/app").ID
	h, err := Lock(id)
	if err != nil {
		t.Fatal(err)
	}
	h.Release()
	f, err := os.Open(lockPath(id))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil { // as in Open
		t.Fatal(err)
	}
	time.AfterFunc(30*time.Millisecond, func() { f.Close() })
	if h, err = Lock(id); err != nil {
		t.Error(err)
	}
	h.Release()
}

// The window that had the session crashed.
func TestLockAfterACrash(t *testing.T) {
	if id := os.Getenv("BORDERLINE_TEST_LOCK"); id != "" {
		h, err := Lock(id)
		fmt.Println(err)
		time.Sleep(time.Minute)
		runtime.KeepAlive(h) // or its file is closed when memory gets tidied up
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	id := New("/home/me/app").ID
	cmd := exec.Command(os.Args[0], "-test.run=^TestLockAfterACrash$")
	cmd.Env = append(os.Environ(), "BORDERLINE_TEST_LOCK="+id)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if line, _ := bufio.NewReader(out).ReadString('\n'); line != "<nil>\n" {
		t.Errorf("%s", line)
	}
	if _, err := Lock(id); err != ErrOpen {
		t.Errorf("%v", err)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	h, err := Lock(id)
	if err != nil {
		t.Errorf("the lock of a window that is gone: %v", err)
	}
	h.Release()
}

// Deleting a session deletes the file that is locked. Somebody who has just
// opened that file must not believe to have the session.
func TestLockWhileOthersDelete(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	defer func(d time.Duration) { aMoment = d }(aMoment)
	aMoment = 0 // who waits is in nobody's way
	s := New("/home/me/app")
	var holders, got atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 4000 {
				h, err := Lock(s.ID)
				if errors.Is(err, ErrOpen) {
					continue
				}
				if err != nil {
					t.Error(err)
					return
				}
				if holders.Add(1) != 1 {
					t.Error("two windows have the same session")
					return
				}
				got.Add(1)
				runtime.Gosched() // somebody opens the file now
				holders.Add(-1)
				_ = s.Delete()
				h.Release()
			}
		})
	}
	wg.Wait()
	if got.Load() < 100 {
		t.Errorf("only %d locks", got.Load())
	}
}
