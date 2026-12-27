package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@localhost", "-c", "commit.gpgSign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func put(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, name)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return string(b)
}

func project(t *testing.T) string {
	t.Helper()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	run(t, dir, "init", "-q", "-b", "main")
	put(t, dir, "a.txt", "one\ntwo\nthree\n")
	put(t, dir, ".gitignore", "build/\n")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", "start")
	return dir
}

func create(t *testing.T, root, name string) Tree {
	t.Helper()
	base, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := Create(root, base, t.TempDir(), "20261227-120000-abcd", name)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestRoot(t *testing.T) {
	if Root(t.TempDir()) != "" {
		t.Error("found a project where there is none")
	}
	dir := project(t)
	put(t, dir, "sub/x", "x")
	if got := Root(filepath.Join(dir, "sub")); got != dir {
		t.Errorf("%q", got)
	}
	empty := t.TempDir()
	run(t, empty, "init", "-q")
	if Root(empty) != "" {
		t.Error("a project without a commit can't be copied")
	}
}

func TestCopySeesUncommittedWork(t *testing.T) {
	root := project(t)
	put(t, root, "a.txt", "one\ntwo\nthree\nfour\n")
	put(t, root, "new.txt", "new\n")
	put(t, root, "build/out", "big")
	run(t, root, "add", "new.txt")
	before := run(t, root, "status", "--porcelain")
	tr := create(t, root, "claude")
	if get(t, tr.Path, "a.txt") != "one\ntwo\nthree\nfour\n" || get(t, tr.Path, "new.txt") != "new\n" {
		t.Error("the copy lacks work that is not committed")
	}
	if get(t, tr.Path, "build/out") != "" {
		t.Error("ignored files were copied")
	}
	if after := run(t, root, "status", "--porcelain"); after != before {
		t.Errorf("the project changed: %q, was %q", after, before)
	}
	if tr.Unsaved() {
		t.Error("a fresh copy counts as changed")
	}
}

func TestKeep(t *testing.T) {
	root := project(t)
	put(t, root, "mine.txt", "my own work\n")
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "one\n2\nthree\n")
	put(t, tr.Path, "dir/with space é.txt", "hi\n")
	run(t, tr.Path, "add", "-A")
	run(t, tr.Path, "commit", "-qm", "the agent committed this")
	put(t, tr.Path, "bin", "\x00\x01\x02")
	_ = os.Remove(filepath.Join(tr.Path, ".gitignore"))
	c, err := tr.Changes()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Files, "|"); got != "D .gitignore|M a.txt|A bin|A dir/with space é.txt" {
		t.Fatalf("%s", got)
	}
	if !tr.Unsaved() {
		t.Error("changes would be lost")
	}
	if err := Apply(root, c); err != nil {
		t.Fatal(err)
	}
	if get(t, root, "a.txt") != "one\n2\nthree\n" || get(t, root, "bin") != "\x00\x01\x02" || get(t, root, "dir/with space é.txt") != "hi\n" || get(t, root, ".gitignore") != "" {
		t.Error("the project did not get every change")
	}
	if get(t, root, "mine.txt") != "my own work\n" {
		t.Error("the person's own work was touched")
	}
	if n := strings.TrimSpace(run(t, root, "rev-list", "--count", "HEAD")); n != "1" {
		t.Error("a commit appeared on the person's branch")
	}

	tr, err = tr.Kept()
	if err != nil {
		t.Fatal(err)
	}
	if tr.Unsaved() {
		t.Error("work that was brought back still counts as unsaved")
	}
	put(t, tr.Path, "later.txt", "later\n")
	if c, _ = tr.Changes(); strings.Join(c.Files, "|") != "A later.txt" {
		t.Errorf("after keeping, the changes are %v", c.Files)
	}
	if err := Apply(root, c); err != nil {
		t.Error(err)
	}
}

func TestApplyIsAllOrNothing(t *testing.T) {
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "one\n2\nthree\n")
	put(t, tr.Path, "b.txt", "b\n")
	c, _ := tr.Changes()
	put(t, root, "a.txt", "something else entirely\n")
	if err := Apply(root, c); err == nil {
		t.Fatal("a change that does not fit was applied")
	}
	if get(t, root, "b.txt") != "" || get(t, root, "a.txt") != "something else entirely\n" {
		t.Error("half of the change was written")
	}
}

func TestRemove(t *testing.T) {
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "x.txt", "x\n")
	if err := tr.Remove(false); err == nil || !tr.Exists() {
		t.Fatal("a copy with changes was removed")
	}
	_ = os.Remove(filepath.Join(tr.Path, "x.txt"))
	run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "only a commit")
	if err := tr.Remove(false); err == nil {
		t.Fatal("a copy with a commit was removed")
	}
	if tr, _ = tr.Kept(); tr.Unsaved() {
		t.Fatal("still unsaved")
	}
	put(t, tr.Path, "build/junk", "ignored build output")
	if err := tr.Remove(false); err != nil || tr.Exists() {
		t.Fatalf("not removed: %v", err)
	}
	if out := run(t, root, "for-each-ref"); strings.Contains(out, "harness") {
		t.Errorf("something was left behind:\n%s", out)
	}
	if out := run(t, root, "worktree", "list"); strings.Count(out, "\n") != 1 {
		t.Errorf("%s", out)
	}
	// Removing twice, or after the folder was deleted by hand, is fine.
	tr = create(t, root, "chatgpt")
	_ = os.RemoveAll(tr.Path)
	if err := tr.Remove(false); err != nil {
		t.Error(err)
	}
	if err := tr.Remove(false); err != nil {
		t.Error(err)
	}
	// But commits on the branch must survive that.
	tr = create(t, root, "chatgpt")
	run(t, tr.Path, "commit", "-q", "--allow-empty", "-m", "work")
	_ = os.RemoveAll(tr.Path)
	if err := tr.Remove(false); err == nil {
		t.Error("a branch with commits was deleted")
	}
	if err := tr.Remove(true); err != nil {
		t.Error(err)
	}
}

func TestUnsureMeansUnsaved(t *testing.T) {
	root := project(t)
	tr := create(t, root, "claude")
	tr.Base = "0000000000000000000000000000000000000000"
	if !tr.Unsaved() {
		t.Error("a copy that can't be checked must not be deleted")
	}
}

func TestHooksAndDriversDoNotRun(t *testing.T) {
	root := project(t)
	mark := filepath.Join(t.TempDir(), "ran")
	run(t, root, "config", "diff.external", "touch "+mark)
	run(t, root, "config", "core.fsmonitor", "touch "+mark+"; false")
	put(t, root, ".git/hooks/post-checkout", "#!/bin/sh\ntouch "+mark+"\n")
	_ = os.Chmod(filepath.Join(root, ".git/hooks/post-checkout"), 0o755)
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.txt", "changed\n")
	if _, err := tr.Changes(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("a program named in the project's git settings ran")
	}
}
