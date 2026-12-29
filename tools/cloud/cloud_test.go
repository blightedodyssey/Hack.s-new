// Package cloud tests test.sh, with a computer that plays the one at GitHub.
package cloud

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
)

// The gh of these tests. What it is told to run there, it runs here, but keeps
// it away from this computer's own folders.
const gh = `#!/usr/bin/env bash
echo "$*" | head -1 >> "$WORLD/asked"
case $2 in
list) [ ! -e "$WORLD/forbidden" ] || { echo "HTTP 403" >&2; exit 1; }
      cat "$WORLD/made" 2>/dev/null || true ;;
create) echo made-up-name | tee "$WORLD/made" ;;
ssh) while [ "$1" != -- ]; do shift; done; shift; HOME=$WORLD/there exec bash -c "${*//\/tmp\/tests/$WORLD/there/tests}" ;;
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

type world struct {
	t         *testing.T
	dir, here string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, dir: t.TempDir()}
	w.here = filepath.Join(w.dir, "my project")
	w.write("bin/gh", gh)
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
	cmd.Env = append(os.Environ(), "WORLD="+w.dir, "XDG_RUNTIME_DIR="+w.dir, "PATH="+filepath.Join(w.dir, "bin")+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

func (w *world) asked(what string) int {
	b, _ := os.ReadFile(filepath.Join(w.dir, "asked"))
	return strings.Count(string(b), what)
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
