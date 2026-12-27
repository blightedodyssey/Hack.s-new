package faketest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The same person can test two checkouts at once, and Go runs the tests of
// several packages at the same time. Each needs the stand-ins of its own.
func TestEveryCheckoutHasItsOwnTools(t *testing.T) {
	mine := Tools(t)
	if again, err := tools(); err != nil || again != mine {
		t.Errorf("%s, then %s: %v", mine, again, err)
	}
	for _, n := range Names {
		out, err := exec.Command(filepath.Join(mine, n), "auth", "status").CombinedOutput()
		if err != nil || !strings.Contains(string(out), "Signed in") {
			t.Errorf("%s: %v %s", n, err, out)
		}
	}
	files, err := os.ReadDir(mine)
	if err != nil || len(files) != len(Names)+2 {
		t.Errorf("%d files are there, but only the program, its names and the lock should be: %v", len(files), err)
	}
	fi, err := os.Stat(mine)
	if err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("others can get at the folder: %v %v", fi.Mode(), err)
	}

	// Go asks a package for its module by the folder it is run in.
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "go.mod"), []byte("module other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(other)
	if dir, err := folder(); err != nil || dir == mine {
		t.Errorf("another checkout uses %s too: %v", dir, err)
	}
}
