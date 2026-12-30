package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/config"
)

// A stranger on a plain Arch follows the README and the docs word for word. These
// are the places where that went wrong once: what has to be installed first, the
// PATH, the package's own needs, where the source goes, and how to remove it all.
func TestAPlainArchCanFollowTheInstall(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile("../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	front, docs, live := read("README.md"), read("docs/README.md"), read("docs/live-test.md")

	// Before the first line of the block: git, which a plain Arch lacks, and the PATH.
	before, block, ok := strings.Cut(front, "```\ngit clone ")
	if !ok {
		t.Fatal("README.md has no block that begins with git clone")
	}
	for _, w := range []string{"sudo pacman -S --needed git go bubblewrap", "~/.local/bin` to your `PATH`"} {
		if !strings.Contains(before, w) {
			t.Errorf("README.md does not say before its install lines: %s", w)
		}
	}
	if !strings.Contains(block, "and remove it") {
		t.Error("README.md does not lead to how to remove it")
	}

	// The source must not be in a folder that Border-line offers as a project,
	// or an agent could change what the next go build installs.
	clones := regexp.MustCompile(`git clone https://github\.com/blightedodyssey/Hack\.s-new (\S+)`)
	for name, text := range map[string]string{"README.md": front, "docs/README.md": docs, "docs/live-test.md": live} {
		found := clones.FindAllStringSubmatch(text, -1)
		if len(found) == 0 {
			t.Errorf("%s does not say where to clone it", name)
		}
		for _, m := range found {
			for _, p := range config.Default(nil).Projects {
				if m[1] == p || strings.HasPrefix(m[1], p+"/") {
					t.Errorf("%s clones into %s, inside the project folder %s", name, m[1], p)
				}
			}
		}
	}

	if !strings.Contains(docs, "sudo pacman -S --needed base-devel") {
		t.Error("docs/README.md does not say that makepkg needs base-devel")
	}
	if !strings.Contains(docs, "## Remove\n") || !strings.Contains(docs, "(live-test.md#remove-it-again)") {
		t.Error("docs/README.md does not lead to the way to remove it")
	}
	_, step, _ := strings.Cut(live, "## Remove it again")
	if !strings.Contains(step, "go clean -cache -modcache") {
		t.Error("live-test.md does not say how to delete what go build downloaded")
	}
}
