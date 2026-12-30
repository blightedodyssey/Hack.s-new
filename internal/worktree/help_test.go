package worktree

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
)

func TestMain(m *testing.M) {
	if store := os.Getenv("BORDERLINE_TEST_LFS"); store != "" {
		lfs(store, os.Args[1:])
		return
	}
	// The settings of the person who runs the tests must not matter.
	os.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	os.Unsetenv("GIT_CONFIG_COUNT")
	syscall.Umask(0o022)
	tmp, err := os.MkdirTemp("", "worktree-test-*")
	if err != nil {
		panic(err)
	}
	os.Setenv("TMPDIR", tmp)
	code := m.Run()
	_ = os.RemoveAll(tmp)
	os.Exit(code)
}

// try runs git and returns what it printed, also when it fails.
func try(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@localhost", "-c", "protocol.file.allow=always"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := try(dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return out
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

func exists(dir, name string) bool {
	_, err := os.Lstat(filepath.Join(dir, name))
	return err == nil
}

// project makes a git project with one commit and the given files, as pairs
// of a name and a text.
func project(t *testing.T, files ...string) string {
	t.Helper()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	run(t, dir, "init", "-q", "-b", "main")
	put(t, dir, "a.txt", "one\ntwo\nthree\n")
	put(t, dir, ".gitignore", "build/\n")
	for i := 0; i < len(files); i += 2 {
		put(t, dir, files[i], files[i+1])
	}
	commitAll(t, dir)
	return dir
}

// second makes another folder for a project, with a .git that is a file.
func second(t *testing.T, root string) string {
	t.Helper()
	above, _ := filepath.EvalSymlinks(t.TempDir())
	dir := filepath.Join(above, "second")
	run(t, root, "worktree", "add", "-q", "--detach", dir)
	return dir
}

func commitAll(t *testing.T, dir string) {
	t.Helper()
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", "a commit")
}

const session = "20261227-120000-abcd"

// all lets a whole change go into a copy.
func all(Change) error { return nil }

// Create makes a copy of the project for one agent.
func Create(root, base, data, session, name string) (Tree, error) {
	return Planned(root, base, data, session, name).Create()
}

func create(t *testing.T, root, name string) Tree {
	t.Helper()
	base, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := Create(root, base, t.TempDir(), session, name)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func changes(t *testing.T, tr Tree) Change {
	t.Helper()
	c, err := tr.Changes()
	if err != nil {
		t.Fatal(err)
	}
	// The two ways to find out what is new must agree.
	if now, err := tr.Waiting(); err != nil || !slices.Equal(now, tr.Missing(c.Files)) {
		t.Errorf("waiting are %q, %v, and missing %q", now, err, tr.Missing(c.Files))
	}
	return c
}

// keep does what the window does when the person says yes.
func keep(t *testing.T, tr Tree) Tree {
	t.Helper()
	return keepThis(t, tr, changes(t, tr))
}

func keepThis(t *testing.T, tr Tree, c Change) Tree {
	t.Helper()
	k, err := tr.Keep(c, all)
	if err != nil || k.After != nil {
		t.Fatal(err, k.After)
	}
	return k.Tree
}

// files describes everything in a folder but git's own files.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		switch {
		case fi.Mode()&fs.ModeSymlink != 0:
			to, _ := os.Readlink(p)
			m[rel] = "link to " + to
		case fi.IsDir():
			m[rel] = fi.Mode().String()
		default:
			b, err := os.ReadFile(p)
			m[rel] = fmt.Sprintf("%s %q", fi.Mode(), b)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// same compares two folders, or one folder before and after.
func same(t *testing.T, what string, want, got map[string]string) {
	t.Helper()
	all := maps.Clone(want)
	maps.Copy(all, got)
	for _, k := range slices.Sorted(maps.Keys(all)) {
		if want[k] != got[k] {
			t.Errorf("%s: %q is %.200q, want %.200q", what, k, got[k], want[k])
		}
	}
}

// state is what a keep must not touch: the staging area, the branches and the
// history. The branches of the copies don't count.
func state(t *testing.T, dir string) string {
	t.Helper()
	refs := ""
	for l := range strings.Lines(run(t, dir, "for-each-ref", "refs/heads", "refs/tags", "refs/stash")) {
		if !strings.Contains(l, session) {
			refs += l
		}
	}
	return run(t, dir, "ls-files", "-s", "-v") + run(t, dir, "rev-parse", "HEAD") + refs
}

// clean makes sure that no keep left anything behind.
func clean(t *testing.T, root string) {
	t.Helper()
	if out := run(t, root, "for-each-ref", "refs/borderline/before-keep"); out != "" {
		t.Errorf("left behind: %s", out)
	}
	for _, dir := range []string{strings.TrimSpace(run(t, root, "rev-parse", "--absolute-git-dir")), filepath.Dir(root)} {
		if left, _ := filepath.Glob(filepath.Join(dir, stagePrefix+"*")); len(left) > 0 {
			t.Errorf("left behind: %v", left)
		}
	}
}

func list(files []string) string { return strings.Join(files, "|") }

// personal sets a git setting of the person's own, as in ~/.gitconfig, for the
// rest of the test. A filter in the project's own settings stops copies, so the
// tests of filters set them here. Each test gets its own file, with what was
// set for it before. The test can't run in parallel then.
func personal(t *testing.T, name, value string) {
	t.Helper()
	at, ok := personalFiles.Load(t)
	if !ok {
		at = filepath.Join(t.TempDir(), "gitconfig")
		before, _ := os.ReadFile(os.Getenv("GIT_CONFIG_GLOBAL"))
		if err := os.WriteFile(at.(string), before, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GIT_CONFIG_GLOBAL", at.(string))
		personalFiles.Store(t, at)
		t.Cleanup(func() { personalFiles.Delete(t) })
	}
	run(t, "/", "config", "--file", at.(string), name, value)
}

var personalFiles sync.Map
