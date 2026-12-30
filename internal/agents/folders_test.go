package agents

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// CLAUDE_CONFIG_DIR or CODEX_HOME that the person set in their shell is passed
// on and said, and a project never chooses one.
func TestShellSignInFolderIsUsedAndSaid(t *testing.T) {
	mine, project := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(mine, "claude-work"))
	t.Setenv("CODEX_HOME", filepath.Join(project, ".codex-home")) // in the project
	env, said := Folders(os.Environ(), project)
	if !slices.Contains(env, "CLAUDE_CONFIG_DIR="+filepath.Join(mine, "claude-work")) {
		t.Error("Claude Code doesn't get the folder from the shell")
	}
	if !slices.ContainsFunc(said, func(s string) bool {
		return strings.HasPrefix(s, "Claude Code uses its sign-in and settings in ") && strings.Contains(s, "claude-work")
	}) {
		t.Errorf("the screen doesn't say which folder Claude Code uses: %q", said)
	}
	if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "CODEX_HOME=") }) {
		t.Error("Codex gets a folder in the project as its sign-in")
	}
	if !slices.ContainsFunc(said, func(s string) bool { return strings.HasPrefix(s, "CODEX_HOME in your shell names ") }) {
		t.Errorf("the screen doesn't say that CODEX_HOME was left out: %q", said)
	}

	// A path that the tool would take from the folder it starts in.
	t.Setenv("CLAUDE_CONFIG_DIR", "claude-work")
	if env, _ := Folders(os.Environ(), project); slices.Contains(env, "CLAUDE_CONFIG_DIR=claude-work") {
		t.Error("Claude Code gets a folder that is no full path")
	}
}
