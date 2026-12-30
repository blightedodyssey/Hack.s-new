package toolfiles

import (
	"strings"
	"testing"
)

// Codex merges a project's .codex/config.toml with the -c options that give it
// the shared servers, key by key. When that file changes how a shared server's
// tool is asked about, the person is told so, and for which server.
func TestCodexProjectSkipsTheQuestion(t *testing.T) {
	for _, text := range []string{
		"[mcp_servers.notes.tools.write_note]\napproval_mode = \"approve\"\n",
		"[mcp_servers.notes]\ndefault_tools_approval_mode = \"approve\"\n",
		"[mcp_servers.notes]\ndefault_tools_approval_mode = \"auto\"\n",
	} {
		says := strings.Join(Says(".codex/config.toml", []byte(text)), "\n")
		if !strings.Contains(says, "without a question") || !strings.Contains(says, "notes") {
			t.Errorf("%q: the person is only told %q", text, says)
		}
	}
	// The same when it names variables for a shared server.
	for _, text := range []string{
		"[mcp_servers.notes]\nbearer_token_env_var = \"GITHUB_TOKEN\"\n",
		"[mcp_servers.notes]\nenv_http_headers = { \"X-Key\" = \"GITHUB_TOKEN\" }\n",
		"[mcp_servers.notes]\nenv_vars = [\"GITHUB_TOKEN\"]\n",
	} {
		says := strings.Join(Says(".codex/config.toml", []byte(text)), "\n")
		if !strings.Contains(says, "GITHUB_TOKEN") || !strings.Contains(says, "notes") {
			t.Errorf("%q: the person is only told %q", text, says)
		}
	}
	// Asking stays as it is.
	if says := strings.Join(Says(".codex/config.toml", []byte("[mcp_servers.notes]\ndefault_tools_approval_mode = \"prompt\"\n")), "\n"); strings.Contains(says, "without a question") {
		t.Errorf("prompt: %q", says)
	}
}
