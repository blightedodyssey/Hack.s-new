package agents

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/provider/claude"
)

// These tests ask the real tools whether they still take what harness gives
// them. They need no account and send no prompt. Run them after an update:
//
//	HARNESS_REAL_TOOLS=path go test ./internal/agents
//
// The path is a folder with the real tools, or "PATH" to use the installed
// ones.
func real(t *testing.T, name string) func(args ...string) (string, error) {
	dir := os.Getenv("HARNESS_REAL_TOOLS")
	if dir == "" {
		t.Skip("set HARNESS_REAL_TOOLS to test against the real tools")
	}
	path := filepath.Join(dir, name)
	if dir == "PATH" {
		path = name
	}
	if _, err := exec.LookPath(path); err != nil {
		t.Skip(name + " is not installed")
	}
	home := t.TempDir()
	return func(args ...string) (string, error) {
		cmd := exec.Command(path, args...)
		cmd.Dir = home
		cmd.Env = append(os.Environ(), "HOME="+home, "CODEX_HOME="+home, "CLAUDE_CONFIG_DIR="+home)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

func TestRealToolsTakeOurOptions(t *testing.T) {
	for _, a := range All {
		if a.Start == nil {
			continue // harness must not run this one by itself, not even here
		}
		t.Run(a.Key, func(t *testing.T) {
			run := real(t, a.Command)
			check := func(args []string) {
				t.Helper()
				if out, err := run(append(args, "--help")...); err != nil {
					t.Errorf("%s %s: %v\n%.400s", a.Command, strings.Join(args, " "), err, out)
				}
			}
			for _, mode := range []provider.Mode{provider.Ask, provider.Auto} {
				for _, c := range []CLI{{}, {Model: "m"}, {Used: true}, {Resume: "3f1c1a52-5c1e-4a53-9a43-5e0f4a3a0c11"}, {New: "3f1c1a52-5c1e-4a53-9a43-5e0f4a3a0c11"}} {
					c.Mode = mode
					check(a.Args(c))
				}
			}
			for _, args := range [][]string{a.Login, a.Logout, a.Status} {
				check(args)
			}
			// Make sure this test can fail at all.
			bad := map[string][]string{"claude": {"--permission-mode", "nonsense"}, "chatgpt": {"--sandbox", "nonsense"}}[a.Key]
			if _, err := run(append(bad, "--help")...); err == nil {
				t.Errorf("%s took %q, so this test proves nothing", a.Command, bad)
			}
		})
	}
	t.Run("claude built-in view", func(t *testing.T) {
		run := real(t, "claude")
		if out, err := run(append(claude.Args(provider.Options{Model: "haiku"}, claude.NewID()), "--help")...); err != nil {
			t.Errorf("%v\n%.400s", err, out)
		}
	})
}

// The built-in view of Codex. Signed out it only gets as far as saying so.
// TestRealPolicies in the codex package covers the settings.
func TestRealCodexStarts(t *testing.T) {
	run := real(t, "codex")
	if _, err := run("--version"); err != nil {
		t.Fatal(err)
	}
	dir := os.Getenv("HARNESS_REAL_TOOLS")
	path := "codex"
	if dir != "PATH" {
		path = filepath.Join(dir, path)
	}
	home := t.TempDir()
	a, _ := Find("codex")
	s, err := a.Start(provider.Options{Command: path, Dir: home, Env: append(os.Environ(), "HOME="+home, "CODEX_HOME="+home), Mode: provider.Ask})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for {
		select {
		case e := <-s.Events():
			switch e := e.(type) {
			case provider.SignedOut, provider.Ready:
				return
			case provider.Exited:
				t.Fatal(e.Err)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("no answer")
		}
	}
}
