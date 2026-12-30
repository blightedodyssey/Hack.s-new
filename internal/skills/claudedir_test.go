package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// Border-line links the shared skills into Claude Code's folder.
// It must follow CLAUDE_CONFIG_DIR as Claude Code gets it, and never into a
// folder that a project chose.
func TestSkillsGoWhereClaudeCodeLooks(t *testing.T) {
	h := home(t)
	project := filepath.Join(h, "code", "app")
	if err := os.MkdirAll(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)
	usual := filepath.Join(h, ".claude", "skills")
	for v, want := range map[string]string{
		filepath.Join(h, "claude-work"): filepath.Join(h, "claude-work", "skills"), // the person's own
		filepath.Join(project, ".cfg"):  usual,                                     // in the project
		"cfg":                           usual,                                     // in whatever folder the tool starts in
	} {
		t.Setenv("CLAUDE_CONFIG_DIR", v)
		if got := ClaudeDir(); got != want {
			t.Errorf("with CLAUDE_CONFIG_DIR=%s the skills go to %s, not %s", v, got, want)
		}
	}
}
