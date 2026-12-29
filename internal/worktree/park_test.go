package worktree

import (
	"os"
	"path/filepath"
	"testing"
)

// Park removes the copy's folder and branch when nothing would be lost, keeps
// its undo refs for Reopen, and refuses when unkept work exists.
func TestParkAndReopenKeepUndo(t *testing.T) {
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "kept.txt", "hello\n")
	if err := tr.Park(); err == nil || !tr.Exists() {
		t.Fatalf("Park deleted unkept file: err=%v exists=%v", err, tr.Exists())
	}

	tr = keep(t, tr)
	if !tr.CanUndo() {
		t.Fatal("expected CanUndo after keep")
	}
	if err := tr.Park(); err != nil {
		t.Fatalf("Park after keep: %v", err)
	}
	if tr.Exists() {
		t.Fatal("copy folder still exists after Park")
	}
	if !tr.Left() || !tr.CanUndo() || !tr.Parked() {
		t.Fatalf("Park dropped undo refs: left=%v canUndo=%v parked=%v", tr.Left(), tr.CanUndo(), tr.Parked())
	}

	reopened, err := tr.Reopen()
	if err != nil {
		t.Fatalf("Reopen: %v", err)
	}
	if !reopened.Exists() || !reopened.CanUndo() {
		t.Fatalf("Reopen state: exists=%v canUndo=%v", reopened.Exists(), reopened.CanUndo())
	}
	u, err := last(t, reopened).Undo(all)
	if err != nil || u.Files != 1 {
		t.Fatalf("Undo after Reopen: u=%+v err=%v", u, err)
	}
	if _, err := os.Stat(filepath.Join(root, "kept.txt")); !os.IsNotExist(err) {
		t.Fatalf("kept.txt still in root after Undo: err=%v", err)
	}
	if got := get(t, reopened.Path, "kept.txt"); got != "hello\n" {
		t.Fatalf("kept.txt in reopened copy = %q, want hello\\n", got)
	}
}
