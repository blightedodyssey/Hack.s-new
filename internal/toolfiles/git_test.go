package toolfiles

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func gitInit(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return dir
}

func gitNames(t *testing.T, dir string) []string {
	t.Helper()
	list, err := Look(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range list {
		names = append(names, f.Name)
	}
	return names
}

func gitPut(t *testing.T, dir, name, text string, mode os.FileMode) {
	t.Helper()
	at := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// git's own settings and hooks are shown like the other files that set up a
// tool, and a new repository shows nothing.
func TestGitSettingsAndHooksAreShown(t *testing.T) {
	dir := gitInit(t)
	if got := gitNames(t, dir); len(got) != 0 {
		t.Fatalf("a new repository has nothing to show, but Look finds %q", got)
	}
	if fs, err := LookGit(dir); err != nil || len(fs) != 0 {
		t.Fatalf("LookGit finds %v, %v in a new repository", fs, err)
	}
	gitPut(t, dir, "show.sh", "#!/bin/sh\ncat\n", 0o755)
	gitPut(t, dir, ".git/config", "[core]\n\trepositoryformatversion = 0\n[diff \"x\"]\n\ttextconv = ./show.sh\n", 0o644)
	gitPut(t, dir, ".git/hooks/pre-commit", "#!/bin/sh\ntrue\n", 0o755)
	got := gitNames(t, dir)
	for _, want := range []string{".git/config", "show.sh", ".git/hooks/pre-commit"} {
		if !slices.Contains(got, want) {
			t.Errorf("Look finds %q, without %s", got, want)
		}
	}
	if fs, err := LookGit(dir); err != nil || len(fs) == 0 {
		t.Errorf("LookGit finds %v, %v", fs, err)
	}
}
