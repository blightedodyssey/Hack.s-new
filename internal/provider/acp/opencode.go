package acp

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// ReadOnly is fixed at launch. A reviewer cannot grant even one exception.
const ReadOnly provider.Mode = "read-only"

// ACP itself doesn't set tool permissions. Set them on every child, including
// resume. The active agent can override the global rules, so set both.
func openCodeEnv(env []string, mode provider.Mode) ([]string, error) {
	for _, e := range env {
		k, _, _ := strings.Cut(e, "=")
		switch k {
		case "OPENCODE_CONFIG_CONTENT", "OPENCODE_CONFIG", "OPENCODE_PERMISSION":
			return nil, fmt.Errorf("%s conflicts with OpenCode permissions", k)
		}
	}
	var rules []object
	for _, action := range []string{"*", "edit", "shell", "bash", "execute", "subagent", "external_directory", "skill", "webfetch", "websearch"} {
		rules = append(rules, object{"action": action, "resource": "*", "effect": "ask"})
	}
	if mode == ReadOnly {
		for _, action := range []string{"read", "glob", "grep", "list"} {
			rules = append(rules, object{"action": action, "resource": "*", "effect": "allow"})
		}
	}
	agent := object{"permissions": rules}
	policy, err := json.Marshal(object{"default_agent": "build", "update": "disable", "permissions": rules, "agents": object{"build": agent, "general": agent}})
	return append(env[:len(env):len(env)], "OPENCODE_CONFIG_CONTENT="+string(policy)), err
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
