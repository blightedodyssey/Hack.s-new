// Package cloud tests test.sh, with a computer that plays the one at GitHub.
package cloud

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
)

// The gh of these tests. What it is told to run there, it runs here, but keeps
// it away from this computer's own folders. It keeps what it was sent.
const gh = `#!/usr/bin/env bash
echo "$*" | head -1 >> "$WORLD/asked"
case $2 in
list) [ ! -e "$WORLD/forbidden" ] || { echo "HTTP 403" >&2; exit 1; }
      cat "$WORLD/made" 2>/dev/null || true ;;
create) echo made-up-name | tee "$WORLD/made" ;;
ssh) while [ "$1" != -- ]; do shift; done; shift; tee "$WORLD/sent" | HOME=$WORLD/there bash -c "${*//\/tmp\/tests/$WORLD/there/tests}" ;;
esac
`

// The go that is installed there. It says what it was given.
const goThere = `#!/usr/bin/env bash
echo "go $GOTOOLCHAIN"
printf '<%s>' "$@"; echo
find . -type f -o -type l | sort
echo "for the tests: ${TMPDIR#$WORLD}, with $(ls "$TMPDIR" | wc -l) in it"
umask 022; echo > "$TMPDIR/new"; stat -c %A "$TMPDIR/new"
[ ! -e fails ]
`

// The betterleaks of these tests. It checks the exact archive being sent for a
// fake secret marker and records the flags it was given.
const fakeBetterleaks = `#!/usr/bin/env bash
printf '%s\n' "$*" >> "$WORLD/scanned"
[ ! -e "$WORLD/leak" ] || { echo "leaks found: 1" >&2; exit 1; }
if tar -xzOf "${@: -1}" 2>/dev/null | grep -q 'FAKE-SECRET-TOKEN'; then
  echo "leaks found: 1" >&2
  exit 1
fi
`

type world struct {
	t         *testing.T
	dir, here string
	path      string // optional PATH override
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, dir: t.TempDir()}
	w.here = filepath.Join(w.dir, "my project")
	// Without the person's own list of what git ignores.
	t.Setenv("HOME", w.dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(w.dir, "config"))
	w.write("bin/gh", gh)
	w.write("bin/betterleaks", fakeBetterleaks)
	w.write("there-bin/go", goThere)
	w.write("there/.bash_profile", "PATH="+w.dir+"/there-bin:$PATH\n")
	w.write("there/.bash_logout", "false\n") // the one there can fail too
	w.write("my project/.github/workflows/test.yml", "with:\n  go-version: '1.2.3'\n")
	w.write("my project/.gitignore", "/ignored\n")
	w.write("my project/old.go", "")
	w.git("init", "-q")
	w.git("add", ".")
	w.git("-c", "user.name=Me", "-c", "user.email=me@example.com", "commit", "-qm", "First")
	return w
}

func (w *world) write(name, text string) {
	w.t.Helper()
	path := filepath.Join(w.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) git(args ...string) {
	w.t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", w.here}, args...)...).CombinedOutput(); err != nil {
		w.t.Fatalf("%v\n%s", err, out)
	}
}

// run gives what test.sh prints, and whether it says that all is well.
func (w *world) run(args ...string) (string, bool) {
	w.t.Helper()
	script, err := filepath.Abs("test.sh")
	if err != nil {
		w.t.Fatal(err)
	}
	cmd := exec.Command(script, args...)
	cmd.Dir = w.here
	path := w.path
	if path == "" {
		path = filepath.Join(w.dir, "bin") + ":" + os.Getenv("PATH")
	}
	cmd.Env = append(os.Environ(), "WORLD="+w.dir, "XDG_RUNTIME_DIR="+w.dir, "PATH="+path)
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

func (w *world) asked(what string) int {
	b, _ := os.ReadFile(filepath.Join(w.dir, "asked"))
	return strings.Count(string(b), what)
}

// sent are the names of what left this computer, and all that is in it.
func (w *world) sent() (names []string, text string) {
	w.t.Helper()
	f, err := os.Open(filepath.Join(w.dir, "sent"))
	if err != nil {
		w.t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		w.t.Fatal(err)
	}
	for r := tar.NewReader(z); ; {
		h, err := r.Next()
		if err == io.EOF {
			slices.Sort(names)
			return names, text
		}
		if err != nil {
			w.t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			w.t.Fatal(err)
		}
		names, text = append(names, h.Name), text+string(b)+h.Linkname
	}
}

const secret = "made-up-secret"

func TestNothingPrivateIsSent(t *testing.T) {
	w := newWorld(t)
	ignore, err := os.ReadFile("../../.gitignore")
	if err != nil {
		t.Fatal(err)
	}
	w.write("my project/.gitignore", "/ignored\n"+string(ignore))
	for _, name := range []string{".env", ".env.local", "local.env", ".envrc", "cert.pem", "secret.key"} {
		w.write("my project/"+name, secret)
	}

	// Folders inside with a repository of their own.
	w.git("init", "-q", "nested")
	w.write("my project/nested/.env", secret)
	w.git("worktree", "add", "-q", ".claude/worktrees/w")
	w.write("my project/.claude/worktrees/w/.env", secret)
	w.git("init", "-q", "../library")
	w.git("-C", "../library", "-c", "user.name=Me", "-c", "user.email=me@example.com", "commit", "-qm", "First", "--allow-empty")
	w.git("-c", "protocol.file.allow=always", "submodule", "add", "-q", "../library", "part")
	w.write("my project/part/.env", secret)

	// git still has a file here, and there is a folder now.
	w.write("my project/was a file", "")
	w.git("add", "was a file")
	if err := os.Remove(filepath.Join(w.here, "was a file")); err != nil {
		t.Fatal(err)
	}
	w.write("my project/was a file/.env", secret)
	w.write("my project/was a file/new.go", "")

	out, ok := w.run("./x")
	if !ok {
		t.Fatal(out)
	}
	names, text := w.sent()
	want := []string{".github/workflows/test.yml", ".gitignore", ".gitmodules", "old.go", "was a file/new.go"}
	if !slices.Equal(names, want) || strings.Contains(text, secret) {
		t.Errorf("sent %q, with %q", names, text)
	}
	for _, folder := range []string{"nested/", ".claude/worktrees/w/", "part/"} {
		if !strings.Contains(out, "Not sent: "+folder+" (a repository of its own)") {
			t.Errorf("%s is not named:\n%s", folder, out)
		}
	}
}

// When git's answer about a folder inside can't be trusted, nothing is sent.
func TestAFolderThatIsNotSureStopsIt(t *testing.T) {
	remove := func(w *world, name string) {
		if err := os.RemoveAll(filepath.Join(w.here, name)); err != nil {
			w.t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		folder string
		make   func(w *world)
	}{
		"a worktree that git has forgotten": {"left", func(w *world) {
			w.git("worktree", "add", "-q", "left")
			remove(w, ".git/worktrees/left")
		}},
		"an empty .git": {"odd", func(w *world) {
			w.write("my project/odd/.git/config", "")
			w.write("my project/odd/new.go", "")
		}},
		"a repository with files of the project": {"half", func(w *world) {
			w.write("my project/half/old.go", "")
			w.git("add", "half")
			w.git("init", "-q", "half")
		}},
		"a bare repository": {"bare", func(w *world) {
			w.git("init", "-q", "--bare", "bare")
		}},
		"a bare repository without refs": {"norefs", func(w *world) {
			w.write("my project/norefs/HEAD", "ref: refs/heads/main\n")
			w.write("my project/norefs/objects/info", "")
			w.write("my project/norefs/config", secret)
		}},
		"a copied worktree gitdir": {"wtdir", func(w *world) {
			w.write("my project/wtdir/HEAD", "ref: refs/heads/main\n")
			w.write("my project/wtdir/gitdir", "/tmp/worktree/.git\n")
			w.write("my project/wtdir/config", secret)
		}},
		"a folder that is a link now": {"linked", func(w *world) {
			w.write("my project/linked/old.go", "")
			w.git("add", "linked")
			remove(w, "linked")
			w.write("elsewhere/old.go", "")
			w.write("elsewhere/.env", secret)
			if err := os.Symlink(filepath.Join(w.dir, "elsewhere"), filepath.Join(w.here, "linked")); err != nil {
				w.t.Fatal(err)
			}
		}},
		"a folder that can't be read": {"locked", func(w *world) {
			w.write("my project/locked/.env", secret)
			locked := filepath.Join(w.here, "locked")
			if err := os.Chmod(locked, 0); err != nil {
				w.t.Fatal(err)
			}
			w.t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.write("my project/.gitignore", "/ignored\n.env\n")
			c.make(w)
			if c.folder != "locked" && c.folder != "linked" {
				w.write("my project/"+c.folder+"/.env", secret)
			}
			out, ok := w.run("./x")
			if ok || !strings.Contains(out, "Nothing was sent.") || !strings.Contains(out, c.folder) || w.asked("codespace") != 0 {
				t.Errorf("%v\n%s", ok, out)
			}
		})
	}
}

func TestTheFolderIsTestedAsItIs(t *testing.T) {
	w := newWorld(t)
	w.write("my project/new one.go", "")
	w.write("my project/ignored", "")
	if err := os.Remove(filepath.Join(w.here, "old.go")); err != nil {
		t.Fatal(err)
	}
	// The rule that /tmp has in a codespace: everybody may change new files.
	rule := []byte{2, 0, 0, 0, 1, 0, 7, 0, 255, 255, 255, 255, 4, 0, 5, 0, 255, 255, 255, 255, 32, 0, 6, 0, 255, 255, 255, 255}
	if err := syscall.Setxattr(filepath.Join(w.dir, "there"), "system.posix_acl_default", rule, 0); err != nil {
		testkit.Skip(t, "this disk has no such rules: %v", err)
	}
	out, ok := w.run("-run", `Test"A B"|$C`, "./x")
	if want := "go go1.2.3\n" + `<test><-race><-count=1><-timeout><13m><-run><Test"A B"|$C><./x>` +
		"\n./.github/workflows/test.yml\n./.gitignore\n./new one.go\nfor the tests: /there/tests, with 0 in it\n-rw-r--r--\nAll passed.\n"; !ok || !strings.HasSuffix(out, want) {
		t.Errorf("%v, got\n%s\nwant\n%s", ok, out, want)
	}
	// What is gone here goes there too. So does what a test left, also locked.
	w.write("there/tests/left/locked/x", "")
	if err := os.Chmod(filepath.Join(w.dir, "there/tests/left/locked"), 0o500); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(w.here, "new one.go")); err != nil {
		t.Fatal(err)
	}
	if out, ok = w.run("./x"); !ok || strings.Contains(out, "new one.go") || !strings.Contains(out, "with 0 in it") {
		t.Errorf("%v\n%s", ok, out)
	}
	if n := w.asked("codespace create"); n != 1 {
		t.Errorf("made %d codespaces for two runs", n)
	}
}

func TestAFailureThereIsOneHere(t *testing.T) {
	w := newWorld(t)
	w.write("my project/fails", "")
	if out, ok := w.run("./x"); ok || strings.Contains(out, "All passed") {
		t.Errorf("%v\n%s", ok, out)
	}
}

func TestWithoutTheRight(t *testing.T) {
	w := newWorld(t)
	w.write("forbidden", "")
	if out, ok := w.run("./x"); ok || !strings.Contains(out, "gh auth refresh -h github.com -s codespace") || w.asked("codespace create") != 0 {
		t.Errorf("%v\n%s", ok, out)
	}
}

func TestNothingToTest(t *testing.T) {
	w := newWorld(t)
	if out, ok := w.run(); ok || !strings.Contains(out, "Say which packages") || w.asked("codespace") != 0 {
		t.Errorf("%v\n%s", ok, out)
	}
}

// pathWithout returns a PATH with w's bin/gh first and every entry of PATH
// except any betterleaks executable.
func pathWithout(t *testing.T, ghDir, name string) string {
	t.Helper()
	dirs := []string{ghDir}
	for i, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			dirs = append(dirs, dir)
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		clean := filepath.Join(t.TempDir(), "p"+strings.Repeat("x", i%4+1))
		if err := os.MkdirAll(clean, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.Name() == name {
				continue
			}
			_ = os.Symlink(filepath.Join(dir, e.Name()), filepath.Join(clean, e.Name()))
		}
		dirs = append(dirs, clean)
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

func TestWithoutBetterleaks(t *testing.T) {
	w := newWorld(t)
	if err := os.Remove(filepath.Join(w.dir, "bin/betterleaks")); err != nil {
		t.Fatal(err)
	}
	w.path = pathWithout(t, filepath.Join(w.dir, "bin"), "betterleaks")
	out, ok := w.run("./x")
	if ok || !strings.Contains(out, "Nothing was sent.") || !strings.Contains(out, "go install github.com/betterleaks/betterleaks/v2@v2.0.3") || w.asked("codespace") != 0 {
		t.Errorf("%v\n%s", ok, out)
	}
}

func TestASecretStopsIt(t *testing.T) {
	w := newWorld(t)
	w.write("my project/.betterleaks.toml", "[extend]\nuseDefault = true\n")
	w.write("my project/.gitignore", "/ignored\n.env\n")
	// Ignored files are not packed, so a secret in .env does not block sending.
	w.write("my project/.env", "FAKE-SECRET-TOKEN\n")
	if out, ok := w.run("./x"); !ok {
		t.Fatalf("ignored secret blocked sending:\n%s", out)
	}
	scanned, err := os.ReadFile(filepath.Join(w.dir, "scanned"))
	if err != nil {
		t.Fatal(err)
	}
	wantCfg := "--config " + filepath.Join(w.here, ".betterleaks.toml")
	for _, want := range []string{"filesystem", wantCfg, "--no-allow-signatures", "--redact", "--no-banner"} {
		if !strings.Contains(string(scanned), want) {
			t.Errorf("betterleaks args missing %q: %s", want, scanned)
		}
	}

	// A secret in a file that would be sent stops everything before gh is called.
	w.write("my project/leak.txt", "FAKE-SECRET-TOKEN\n")
	before := w.asked("codespace")
	out, ok := w.run("./x")
	if ok || !strings.Contains(out, "Nothing was sent.") || w.asked("codespace") != before {
		t.Errorf("%v\n%s", ok, out)
	}
}

func TestRealBetterleaks(t *testing.T) {
	if _, err := exec.LookPath("betterleaks"); err != nil {
		testkit.Skip(t, "betterleaks is not installed: %v", err)
	}
	w := newWorld(t)
	if err := os.Remove(filepath.Join(w.dir, "bin/betterleaks")); err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile("../../.betterleaks.toml")
	if err != nil {
		t.Fatal(err)
	}
	ignore, err := os.ReadFile("../../.gitignore")
	if err != nil {
		t.Fatal(err)
	}
	w.write("my project/.betterleaks.toml", string(cfg))
	w.write("my project/.gitignore", "/ignored\n"+string(ignore))
	fakeClaude := "sk-ant-" + "api03-" + strings.Repeat("a", 30)
	// Ignored secret + allowlisted test value from .betterleaks.toml must pass.
	w.write("my project/.env", fakeClaude+"\n")
	w.write("my project/ok.txt", "AKIA"+"ABCDEFGHIJKLMNOP\n")
	if out, ok := w.run("./x"); !ok {
		t.Fatalf("clean run failed:\n%s", out)
	}
	// Non-ignored secret matching the repo's custom rule must stop before gh.
	w.write("my project/leak.txt", fakeClaude+"\n")
	before := w.asked("codespace")
	out, ok := w.run("./x")
	if ok || !strings.Contains(out, "Nothing was sent.") || strings.Contains(out, fakeClaude) || w.asked("codespace") != before {
		t.Errorf("ok=%v asked=%d->%d\n%s", ok, before, w.asked("codespace"), out)
	}
}
