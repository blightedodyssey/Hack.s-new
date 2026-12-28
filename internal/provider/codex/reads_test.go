package codex

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Only what is there is named, by the place where it really is.
func TestClosed(t *testing.T) {
	home := t.TempDir()
	for _, env := range []string{"CLAUDE_CONFIG_DIR", "GNUPGHOME", "CARGO_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(env, "")
	}
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "elsewhere"))
	at := func(name string) string { return filepath.Join(home, name) }
	for _, name := range []string{".ssh/id", "elsewhere/auth.json", ".codex/auth.json", ".claude/settings.json", "dotfiles/npmrc", ".config/potluck/mcp.json"} {
		if err := os.MkdirAll(filepath.Dir(at(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at(name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for from, to := range map[string]string{".npmrc": "dotfiles/npmrc", ".netrc": "gone", ".aws": ".aws"} {
		if err := os.Symlink(to, at(from)); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{at(".config/potluck/mcp.json"), at(".ssh"), at("dotfiles/npmrc"), at("elsewhere/auth.json")}
	if got := slices.Sorted(slices.Values(closed(home))); !slices.Equal(got, want) {
		t.Errorf("got %q, not %q", got, want)
	}
	if err := os.MkdirAll(at("p/.git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for dir, below := range map[string]bool{"p": false, "p/sub": true, "dotfiles": false} {
		if slices.Contains(profiles(rulesFor("ask"), at(dir)), `project_root_markers=["../p/.git"]`) != below {
			t.Errorf("in %s it is told where the project begins: %v", dir, !below)
		}
	}
	// Who opens such a folder wants to work in it.
	if got := closed(at(".ssh/keys")); slices.Contains(got, at(".ssh")) {
		t.Errorf("%q", got)
	}
}
