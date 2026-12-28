package codex

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// Codex goes by what the person said to Border-line, in an agent's copy too,
// and notes nothing about it in the person's own settings.
func TestRealLimited(t *testing.T) {
	for _, c := range []struct {
		mode    provider.Mode
		limited bool
		below   bool // in a folder of the project, which the person's own settings trust
		copied  bool
	}{
		{provider.Ask, false, false, true}, {provider.Ask, true, false, true},
		{provider.Auto, false, false, true}, {provider.Auto, true, false, true},
		{provider.Ask, true, true, true}, {provider.Ask, true, true, false}, {provider.Auto, false, true, true}, {provider.Auto, false, true, false},
	} {
		{
			mode, limited := c.mode, c.limited
			t.Run(fmt.Sprintf("%s limited=%v below=%v copied=%v", mode, limited, c.below, c.copied), func(t *testing.T) {
				marks, root := t.TempDir(), filepath.Join(t.TempDir(), "project")
				copied := filepath.Join(t.TempDir(), "copy")
				for name, text := range map[string]string{
					".codex/config.toml": "[mcp_servers.demo]\ncommand = \"touch\"\nargs = [\"" + marks + "/server\"]\n",
					"AGENTS.md":          "The word is zebra-umbrella-seven.\n",
					"below/x":            "",
				} {
					file := filepath.Join(root, name)
					if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-qm", "x"}, {"worktree", "add", "-q", copied}} {
					cmd := exec.Command("git", append([]string{"-c", "user.name=x", "-c", "user.email=x@localhost", "-C", root}, args...)...)
					if out, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("%v: %s", err, out)
					}
				}
				dir, own := root, ""
				if c.copied {
					dir = copied
				}
				if c.below {
					dir, own = filepath.Join(dir, "below"), "[projects."+quote(root)+"]\ntrust_level = \"trusted\""
				}
				r := real(t, provider.Options{Mode: mode, Dir: dir, Limited: limited}, own)
				faketest.Next[provider.Ready](t, r)
				r.does(t, provider.Deny, say{Text: "hello"})
				for end := time.Now().Add(2 * time.Second); ; time.Sleep(50 * time.Millisecond) {
					_, err := os.Stat(marks + "/server")
					if err == nil && limited {
						t.Fatal("the project's server was started")
					}
					if err == nil || limited && time.Now().After(end.Add(-time.Second)) {
						break
					}
					if time.Now().After(end) {
						t.Fatal("the project's server was not started")
					}
				}
				if heard, _ := r.heard.Load().(string); strings.Contains(heard, "zebra-umbrella-seven") == limited {
					t.Errorf("AGENTS.md reached the model: %v", limited)
				}
				if asked, _ := r.does(t, provider.Deny, shell("echo hi > in.txt", false)); mode == provider.Auto && (len(asked) > 0 || r.file("in.txt") != "hi\n") {
					t.Errorf("it can't work in its copy: %+v", asked)
				}
				home := ""
				for _, kv := range r.o.Env {
					if v, ok := strings.CutPrefix(kv, "CODEX_HOME="); ok {
						home = v
					}
				}
				if b, err := os.ReadFile(filepath.Join(home, "config.toml")); err != nil || strings.Contains(string(b), "trust_level") != c.below || strings.Count(string(b), "[projects.") > 1 {
					t.Errorf("the person's own settings: %v\n%s", err, b)
				}
			})
		}
	}
}
