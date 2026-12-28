package codex

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	for _, name := range []string{".ssh/id", "elsewhere/auth.json", ".codex/auth.json", ".claude/settings.json", "dotfiles/npmrc", ".config/borderline/mcp.json"} {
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
	want := []string{at(".config/borderline/mcp.json"), at(".ssh"), at("dotfiles/npmrc"), at("elsewhere/auth.json")}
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
	// All beside them is named, but no copies, and nothing that leads to them.
	for _, name := range []string{"code/a", ".ssh.old/id", ".npmrc.bak", ".sshfs", ".config/borderline/config.toml", ".config/git/config", "elsewhere/config.toml", "a[1]", "b\nc"} {
		if err := os.MkdirAll(filepath.Dir(at(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at(name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for from, to := range map[string]string{"keys": ".ssh", "id": ".ssh/id", "conf": ".config", "code/up": "..", "gitconfig": ".config/git/config", "round": "."} {
		if err := os.Symlink(to, at(from)); err != nil {
			t.Fatal(err)
		}
	}
	list := mayRead(at("p"))
	var got []string
	for _, e := range strings.Split(list, `="read"`) {
		if p, ok := strings.CutPrefix(strings.Trim(e, `,"`), home+"/"); ok {
			if _, err := os.Stat(at(p)); err == nil {
				got = append(got, p)
			}
		}
	}
	slices.Sort(got)
	want = []string{".claude", ".codex", ".config/git", ".config/borderline/config.toml", ".sshfs", "code", "conf/git", "conf/borderline/config.toml",
		"elsewhere/config.toml", "gitconfig"}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("it may read\n%q, not\n%q", got, want)
	}
	for _, part := range []string{`":minimal"="read",`, `"/usr"="read"`, `"` + at("elsewhere/skills") + `"="read"`} {
		if !strings.Contains(list, part) {
			t.Errorf("%s is not in %s", part, list)
		}
	}
	// In a project that holds them, they are closed by name.
	if list := mayRead(home); !strings.HasSuffix(list, `="read","`+at(".ssh")+`"="deny","`+at(".ssh.old")+`"="deny","`+at("dotfiles/npmrc")+`"="deny","`+at(".npmrc.bak")+`"="deny","`+at("elsewhere/auth.json")+`"="deny","`+at(".config/borderline/mcp.json")+`"="deny"`) || strings.Contains(list, at("code")) {
		t.Error(list)
	}
	// Who opens such a folder wants to work in it.
	if err := os.MkdirAll(at(".ssh/keys"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := closed(at(".ssh/keys")); slices.Contains(got, at(".ssh")) {
		t.Errorf("%q", got)
	}
}
