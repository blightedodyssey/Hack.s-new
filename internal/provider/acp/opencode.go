package acp

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// OpenCode 1.x merges agent rules after global permissions. Project
// modes can override both, so leave project configuration out.
func openCodeEnv(env []string) ([]string, error) {
	for _, e := range env {
		k, _, _ := strings.Cut(e, "=")
		switch k {
		case "OPENCODE_CONFIG_CONTENT", "OPENCODE_CONFIG", "OPENCODE_CONFIG_DIR", "OPENCODE_PERMISSION", "OPENCODE_DISABLE_PROJECT_CONFIG":
			return nil, fmt.Errorf("%s conflicts with OpenCode permissions", k)
		}
	}
	rules := map[string]string{"*": "ask", "edit": "ask", "write": "ask", "bash": "ask", "shell": "ask", "execute": "ask", "external_directory": "ask", "task": "deny", "subagent": "deny"}
	agents := object{}
	for _, name := range []string{"build", "plan", "general", "explore", "compaction", "title", "summary"} {
		agents[name] = object{"permission": rules}
	}
	policy, err := json.Marshal(object{"permission": rules, "agent": agents, "default_agent": "build", "autoupdate": false, "formatter": false, "lsp": false})
	return append(env[:len(env):len(env)], "OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_CONFIG_CONTENT="+string(policy)), err
}

func mcpServers(o provider.Options) ([]object, error) {
	servers := make([]object, 0, len(o.Servers))
	for _, server := range o.Servers {
		if err := server.Check(); err != nil {
			return nil, err
		}
		// ACP headers and environment entries are literals. Never copy a
		// credential into a message the agent could persist or echo.
		if server.Bearer != "" || len(server.Pass) > 0 {
			return nil, fmt.Errorf("ACP cannot forward private variables by name for %s", server.Name)
		}
		if server.URL != "" {
			servers = append(servers, object{"name": server.Name, "type": "http", "url": server.URL, "headers": []object{}})
			continue
		}
		command, args := server.Within()
		env := make([]object, 0, len(server.Env))
		for k, v := range server.Env {
			env = append(env, object{"name": k, "value": v})
		}
		servers = append(servers, object{"name": server.Name, "command": command, "args": args, "env": env})
	}
	return servers, nil
}
