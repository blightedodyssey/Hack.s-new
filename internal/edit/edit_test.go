package edit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func file(t *testing.T, text string) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func text(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Two changes within a second have to leave two backups.
func TestEveryBackupStays(t *testing.T) {
	path := file(t, "0")
	seen := map[string]bool{}
	for i := range 5 {
		was, next := string(rune('0'+i)), string(rune('1'+i))
		backup, err := (&Edit{Path: path, Old: []byte(was), Result: []byte(next)}).Apply()
		if err != nil {
			t.Fatal(err)
		}
		if seen[backup] {
			t.Errorf("%s was written over", backup)
		}
		if got := text(t, backup); got != was {
			t.Errorf("the backup of %q holds %q", was, got)
		}
		seen[backup] = true
	}
}

func TestBeforeAndDone(t *testing.T) {
	path := file(t, "old")
	order := ""
	e := &Edit{Path: path, Old: []byte("old"), Result: []byte("new"),
		Before: func() error { order += "before " + text(t, path); return nil },
		Done:   func() error { order += ", done " + text(t, path); return nil },
	}
	if _, err := e.Apply(); err != nil || order != "before old, done new" {
		t.Error(order, err)
	}
	no := errors.New("no")
	e = &Edit{Path: path, Old: []byte("new"), Result: []byte("newer"),
		Before: func() error { return no },
		Done:   func() error { t.Error("done, although it was not written"); return nil },
	}
	if backup, err := e.Apply(); !errors.Is(err, no) || text(t, path) != "new" || backup != "" {
		t.Error(err, text(t, path), backup)
	}
}

// The person's settings can hold keys.
func TestNobodyElseCanRead(t *testing.T) {
	path := file(t, "a key")
	no := errors.New("no")
	backup, err := (&Edit{Path: path, Old: []byte("a key"), Result: []byte("new"), Done: func() error { return no }}).Apply()
	if !errors.Is(err, no) || !strings.Contains(err.Error(), "was changed, but") {
		t.Errorf("nobody is told that Done failed: %v", err)
	}
	for _, p := range []string{path, backup} {
		if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", p, fi, err)
		}
	}
}

func TestOneAfterTheOther(t *testing.T) {
	path := file(t, "old")
	started, second := make(chan bool), make(chan error, 1)
	first := &Edit{Path: path, Old: []byte("old"), Result: []byte("first"), Before: func() error {
		go func() {
			close(started)
			_, err := (&Edit{Path: path, Old: []byte("old"), Result: []byte("second")}).Apply()
			second <- err
		}()
		<-started
		time.Sleep(50 * time.Millisecond) // without a lock the second one is through by now
		return nil
	}}
	if _, err := first.Apply(); err != nil {
		t.Fatal(err)
	}
	if err := <-second; err == nil || text(t, path) != "first" {
		t.Errorf("%v: the file is now %q", err, text(t, path))
	}
}

// A full disk cuts a backup off, as this limit does. Nobody should take that
// for the old file.
func TestNoHalfBackup(t *testing.T) {
	old := strings.Repeat("x", 1000)
	path := file(t, old)
	var was syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &was); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 100, Max: was.Max}); err != nil {
		t.Fatal(err)
	}
	backup, err := (&Edit{Path: path, Old: []byte(old), Result: []byte("new")}).Apply()
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &was); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(err, syscall.EFBIG) || backup != "" || text(t, path) != old {
		t.Errorf("%q %v", backup, err)
	}
	if all, _ := os.ReadDir(filepath.Dir(path)); len(all) != 1 {
		t.Errorf("left behind: %v", all)
	}
}
