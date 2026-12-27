package session

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
)

func TestLock(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	s := New("/home/me/app")
	first, err := Lock(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(s.ID); err != ErrOpen {
		t.Errorf("two windows have the same session: %v", err)
	}
	if other, err := Lock(New("/home/me/app").ID); err != nil {
		t.Errorf("another session: %v", err)
	} else {
		other.Release()
	}
	first.Release()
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

// The window that had the session crashed.
func TestLockAfterACrash(t *testing.T) {
	if id := os.Getenv("HARNESS_TEST_LOCK"); id != "" {
		_, err := Lock(id)
		fmt.Println(err)
		select {}
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	id := New("/home/me/app").ID
	cmd := exec.Command(os.Args[0], "-test.run=^TestLockAfterACrash$")
	cmd.Env = append(os.Environ(), "HARNESS_TEST_LOCK="+id)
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
	s := New("/home/me/app")
	var holders, got atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 10000 {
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
