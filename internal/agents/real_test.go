package agents

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/provider/claude"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

// These tests ask the real tools whether they still take what Border-line gives
// them. They need no account and send no prompt. Run them after an update:
//
//	BORDERLINE_REAL_TOOLS=path go test -count=1 ./internal/agents
//
// The path is a folder with the real tools, or "PATH" to use the installed
// ones. Without -count=1, Go repeats an old result, because it does not notice
// that a tool has changed.
func realTool(t *testing.T, name string) (path string) {
	t.Helper()
	dir := os.Getenv("BORDERLINE_REAL_TOOLS")
	if dir == "" {
		t.Skip("set BORDERLINE_REAL_TOOLS to test against the real tools")
	}
	path = filepath.Join(dir, name)
	if dir == "PATH" {
		path = name
	}
	if _, err := exec.LookPath(path); err != nil {
		t.Skip(name + " is not installed")
	}
	return path
}

// newHome is an empty home folder and the environment for it. Nothing else of
// the person's surroundings gets in: no key, no sign-in and no setting of a
// tool, whatever its name is.
func newHome(t *testing.T) (home string, env []string) {
	home = t.TempDir()
	env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.TempDir(), "LANG=C.UTF-8", "TERM=xterm-256color"}
	for _, a := range All {
		env = append(env, a.Env...)
	}
	return home, env
}

// real runs a tool until it ends and returns what it said.
func real(t *testing.T, name string) func(args ...string) (string, error) {
	path := realTool(t, name)
	home, env := newHome(t)
	return func(args ...string) (string, error) {
		cmd := exec.Command(path, args...)
		cmd.Dir, cmd.Env = home, env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

// The tests with the real tools must never reach an account.
func TestNewHomeIsEmpty(t *testing.T) {
	t.Setenv("ANOTHER_TOOLS_KEY", "secret-value")
	t.Setenv("XDG_CONFIG_HOME", "/home/person/.config")
	if _, env := newHome(t); slices.ContainsFunc(env, func(kv string) bool {
		return strings.HasPrefix(kv, "ANOTHER") || strings.HasPrefix(kv, "XDG_")
	}) {
		t.Errorf("the tools would get %q", env)
	}
}

func TestRealToolsTakeOurOptions(t *testing.T) {
	shared := []mcp.Server{
		{Name: "files", Command: "x", Args: []string{"-y", `a "b"`}, Env: map[string]string{"A": "1"}, Pass: []string{"B"}},
		{Name: "docs", URL: "https://example.com/mcp", Bearer: "C"},
	}
	for _, a := range All {
		if a.Start == nil {
			continue // Border-line must not run this one by itself, not even here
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
				for _, c := range []CLI{{}, {Model: "m"}, {Used: true}, {Resume: "3f1c1a52-5c1e-4a53-9a43-5e0f4a3a0c11"}, {New: "3f1c1a52-5c1e-4a53-9a43-5e0f4a3a0c11"}, {Servers: shared, Resume: "3f1c1a52-5c1e-4a53-9a43-5e0f4a3a0c11"}} {
					c.Mode = mode
					check(a.Args(c))
				}
			}
			for _, args := range [][]string{a.Login, a.Logout, a.Status} {
				check(args)
			}
			check(a.Has("files"))
			// Border-line takes a failure for "there is none".
			if out, err := run(a.Has("files")...); err == nil {
				t.Errorf("%s says it has a server that is not there: %s", a.Command, out)
			}
			if a.SignIn != nil {
				check(a.SignIn(shared[1]))
			}
			// Make sure this test can fail at all.
			bad := []string{a.Modes[provider.Ask][0], "nonsense"}
			if _, err := run(append(bad, "--help")...); err == nil {
				t.Errorf("%s took %q, so this test proves nothing", a.Command, bad)
			}
		})
	}
	t.Run("claude built-in view", func(t *testing.T) {
		run := real(t, "claude")
		if out, err := run(append(claude.Args(provider.Options{Model: "haiku", Servers: shared}, claude.NewID()), "--help")...); err != nil {
			t.Errorf("%v\n%.400s", err, out)
		}
	})
}

// The built-in view of Codex. Signed out it only gets as far as saying so.
// TestRealPolicies in the codex package covers the settings.
func TestRealCodexStarts(t *testing.T) {
	path := realTool(t, "codex")
	home, env := newHome(t)
	a, _ := Find("codex")
	s, err := a.Start(provider.Options{Command: path, Dir: home, Env: env, Mode: provider.Ask})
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

// When a conversation is gone, Border-line starts a new one. It knows this only
// from the words of the tool.
func TestRealToolsSayAConversationIsGone(t *testing.T) {
	const nobody = "3f1c1a52-5c1e-4a53-9a43-5e0f4a3a0c11"
	for _, a := range All {
		if a.Gone == "" || a.Start == nil {
			continue
		}
		t.Run(a.Key, func(t *testing.T) {
			path := realTool(t, a.Command)
			home, env := newHome(t)
			// A project of its own, because Claude Code asks again when the
			// folder is the home folder or belongs to a repository above it.
			dir := filepath.Join(home, "project")
			if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			// Enough to get past the first questions of both tools. No model
			// is reachable, and none is asked.
			for name, text := range map[string]string{
				".claude.json": fmt.Sprintf(`{"hasCompletedOnboarding":true,"theme":"dark","projects":{%q:{"hasTrustDialogAccepted":true}}}`, dir),
				".codex/config.toml": fmt.Sprintf("model = \"m\"\nmodel_provider = \"none\"\n[projects.%q]\ntrust_level = \"trusted\"\n"+
					"[model_providers.none]\nname = \"none\"\nbase_url = \"http://127.0.0.1:9/v1\"\nwire_api = \"responses\"\n", dir),
			} {
				file := filepath.Join(home, name)
				if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(path, a.Args(CLI{Resume: nobody, Mode: provider.Ask})...)
			cmd.Dir, cmd.Env = dir, env
			look := theme.Warm().Pane(a.Key, a.Name)
			tile, err := term.Start(term.Options{Cmd: cmd, W: 100, H: 30, Fg: look.Text, Bg: look.Bg, ANSI: look.ANSI, Changed: func() {}})
			if err != nil {
				t.Fatal(err)
			}
			defer tile.Close(time.Second)
			for end := time.Now().Add(20 * time.Second); !tile.Exited(); time.Sleep(20 * time.Millisecond) {
				if time.Now().After(end) {
					t.Fatalf("it did not end:\n%s", tile.Text())
				}
			}
			if text := tile.Text(); tile.ExitCode() == 0 || !strings.Contains(text, a.Gone) {
				t.Errorf("code %d, and no %q in:\n%s", tile.ExitCode(), a.Gone, text)
			}
		})
	}
	t.Run("claude built-in view", func(t *testing.T) {
		a, _ := Find("claude")
		out, err := real(t, "claude")(claude.Args(provider.Options{Resume: nobody}, "")...)
		if err == nil || !strings.Contains(out, a.Gone) {
			t.Errorf("%v, and no %q in:\n%.400s", err, a.Gone, out)
		}
	})
}
