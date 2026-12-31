package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Only what changed since the start counts, line by line, and nothing in the
// project is touched for that.
func TestEdits(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=x", "-c", "user.email=x@localhost"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return string(out)
	}
	put := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	put("a", "1\n2\n3\n")
	put("gone", "1\n2\n")
	put(".gitignore", "*.log\n")
	run("add", "-A")
	run("commit", "-q", "-m", "x")
	put("a", "1\n2\n3\nfrom before\n") // not committed when it begins
	put("new before", "x\n")
	base, err := Start(dir)
	if err != nil {
		t.Fatal(err)
	}
	status := run("status", "--porcelain")
	if got, err := Edits(dir, base, time.Time{}); err != nil || len(got) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	if run("status", "--porcelain") != status {
		t.Error("it changed the staging area")
	}
	put("a", "1\n3\nfrom before\nmine\nmine too\n")
	put("new before", "x\ny\n")
	put("sub/fresh", "1\n2\n3")
	put("sub/picture", "a\x00b")
	put("x.log", "not looked at\n")
	if err := os.Remove(filepath.Join(dir, "gone")); err != nil {
		t.Fatal(err)
	}
	want := []Edit{{"a", 2, 1, true}, {"gone", 0, 2, true}, {"new before", 1, 0, true}, {"sub/fresh", 3, 0, true}, {"sub/picture", 0, 0, false}}
	got, err := Edits(dir, base, time.Time{})
	if err != nil || len(got) != len(want) {
		t.Fatalf("%+v %v", got, err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%+v and not %+v", got[i], want[i])
		}
	}
	run("add", "-A")
	run("commit", "-q", "-m", "mine")
	if again, err := Edits(dir, base, time.Time{}); err != nil || len(again) != len(want) {
		t.Errorf("after a commit: %+v %v", again, err)
	}
	if _, err := Edits(dir, "--output=x", time.Time{}); err == nil {
		t.Error("it takes an option for a commit")
	}
}

// Without git there are only names.
func TestEditsWithoutGit(t *testing.T) {
	dir := t.TempDir()
	start := time.Now()
	for name, at := range map[string]time.Time{"old": start.Add(-time.Hour), "mine": start.Add(time.Minute), ".hidden/x": start.Add(time.Minute), "node_modules/x": start.Add(time.Minute)} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Edits(dir, "", start)
	if err != nil || len(got) != 1 || got[0] != (Edit{Name: "mine"}) {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := Edits(filepath.Join(dir, "none"), "", start); err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Error(err)
	}
}
