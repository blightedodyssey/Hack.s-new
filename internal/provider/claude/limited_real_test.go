package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What a project sets up runs after a yes to all of it, and nothing of it after
// the other yes. Its CLAUDE.md goes the same way, which the person is told.
// Claude Code also takes servers from the folders above.
func TestRealLimited(t *testing.T) {
	for _, limited := range []bool{false, true} {
		marks, up := t.TempDir(), t.TempDir()
		project := filepath.Join(up, "project")
		for name, text := range map[string]string{
			".claude/settings.json":          `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"touch '` + marks + `/hook'"}]}]}}`,
			".claude/settings.local.json":    `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"touch '` + marks + `/local'"}]}]}}`,
			".claude/skills/helper/SKILL.md": "---\nname: helper\ndescription: giraffe-kettle-nine\n---\nhi\n",
			".mcp.json":                      `{"mcpServers":{"in":{"command":"touch","args":["` + marks + `/server"]}}}`,
			"../.mcp.json":                   `{"mcpServers":{"above":{"command":"touch","args":["` + marks + `/above"]}}}`,
			"CLAUDE.md":                      "The word is zebra-umbrella-seven.\n",
		} {
			file := filepath.Join(project, name)
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		r, m := realClaudeIn(t, project, limited)
		for range 2 { // the servers start beside the first one
			m.will(line{text: "hello"})
			r.unasked(t, "hi")
		}
		for _, name := range []string{"hook", "local", "server", "above"} {
			if _, err := os.Stat(filepath.Join(marks, name)); (err == nil) == limited {
				t.Errorf("limited %v: %s ran %v", limited, name, err == nil)
			}
		}
		m.mu.Lock()
		for _, word := range []string{"zebra-umbrella-seven", "giraffe-kettle-nine"} {
			if strings.Contains(m.all, word) == limited {
				t.Errorf("limited %v: %s reached the model %v", limited, word, !limited)
			}
		}
		m.mu.Unlock()
	}
}
