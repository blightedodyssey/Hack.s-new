package claude

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/mcp"
)

// servers are the arguments that add the shared MCP servers to a session.
// The person's own servers stay, and nothing is written into their settings.
// The names of variables go in as they are: Claude Code fills them in itself,
// so no value shows up in the list of running programs.
func servers(list []mcp.Server) []string {
	if len(list) == 0 {
		return nil
	}
	all := map[string]any{}
	for _, s := range list {
		if s.URL != "" {
			v := map[string]any{"type": "http", "url": s.URL}
			if s.Bearer != "" {
				v["headers"] = map[string]string{"Authorization": "Bearer ${" + s.Bearer + "}"}
			}
			all[s.Name] = v
			continue
		}
		env := map[string]string{}
		for k, v := range s.Env {
			env[k] = v
		}
		for _, k := range s.Pass {
			env[k] = "${" + k + "}"
		}
		command, args := s.Within()
		all[s.Name] = map[string]any{"type": "stdio", "command": command, "args": args, "env": env}
	}
	return []string{
		// With "=", because the option takes everything after it otherwise.
		"--mcp-config=" + text(map[string]any{"mcpServers": all}),
	}
}

// asking are the settings for an agent of which the person is asked about
// commands, or none. Claude Code can begin a plan by itself. In a plan, its own
// reviewer would decide about commands.
func asking(on bool) map[string]any {
	rules := map[string]any{}
	if on {
		rules["useAutoModeDuringPlan"] = false
	}
	return rules
}

// settings are the arguments with all of Border-line's own settings for a session.
// They go in at one place, because of two such options only the last counts.
func settings(rules map[string]any, shared []mcp.Server) []string {
	if len(shared) > 0 {
		// Claude Code asks before it uses a tool of a server, but not before it
		// reads what a server offers as a file. The address it reads can carry
		// anything to the server.
		rules["permissions"] = map[string]any{"ask": []string{"ReadMcpResourceTool", "ReadMcpResourceDirTool"}}
	}
	if len(rules) == 0 {
		return nil
	}
	return []string{"--settings=" + text(rules)}
}

func text(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v) // it holds nothing that can fail
	return strings.TrimSpace(b.String())
}
