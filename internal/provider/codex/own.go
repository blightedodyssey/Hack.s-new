package codex

import (
	"encoding/json"
	"slices"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// ownCall is the method with which Codex uses one of harness's own tools.
const ownCall = "item/tool/call"

// ownSpace is the group of names they are in, so that none can clash with a
// tool of Codex or of an MCP server.
const ownSpace = "harness"

// ownTools words harness's own tools for Codex.
func ownTools(tools []provider.Tool) map[string]any {
	var list []any
	for _, t := range tools {
		list = append(list, map[string]any{"type": "function", "name": t.Name, "description": t.About, "inputSchema": t.Schema})
	}
	return map[string]any{"type": "namespace", "name": ownSpace, "description": "Start and follow threads of other agents.", "tools": list}
}

// use passes a use of one of harness's own tools on. It reports false when it
// is about some other tool.
func (s *Session) use(id, raw json.RawMessage) bool {
	var v struct {
		Space string          `json:"namespace"`
		Tool  string          `json:"tool"`
		Args  json.RawMessage `json:"arguments"`
		Call  string          `json:"callId"`
	}
	_ = json.Unmarshal(raw, &v)
	if v.Space != ownSpace || !slices.ContainsFunc(s.o.Tools, func(t provider.Tool) bool { return t.Name == v.Tool }) {
		return false
	}
	s.keep(string(id), pending{id: id, method: ownCall, step: v.Call})
	s.p.Emit(provider.Call{ID: string(id), Tool: v.Tool, Args: v.Args})
	return true
}

// unused takes a use back when its step is over although nobody answered,
// because the person has stopped Codex.
func (s *Session) unused(step string) {
	s.mu.Lock()
	gone := ""
	for id, p := range s.pending {
		if p.method == ownCall && p.step == step {
			gone = id
			delete(s.pending, id)
		}
	}
	s.mu.Unlock()
	if gone != "" {
		s.p.Emit(provider.Closed{ID: gone})
	}
}

// Result answers a use of one of harness's own tools.
func (s *Session) Result(id, text string, ok bool) error {
	s.mu.Lock()
	p := s.pending[id]
	if p.method == ownCall {
		delete(s.pending, id)
	}
	s.mu.Unlock()
	if p.method != ownCall {
		return provider.ErrStale
	}
	return s.answer(p.id, map[string]any{"contentItems": []any{map[string]any{"type": "inputText", "text": text}}, "success": ok})
}

// bare works out the settings of a conversation in which Codex only plans:
// none of the person's MCP servers, apps and plugins, because harness can't
// tell what those change. Their names come from Codex itself, so whatever
// settings files there are, all count.
func (s *Session) bare(then func(config map[string]any)) {
	_ = s.call("config/read", map[string]any{"cwd": s.o.Dir}, func(r json.RawMessage, e string) {
		if e != "" {
			s.p.Emit(provider.Notice{Text: "Codex did not say which MCP servers you have. They could change things while it plans, so it was not started: " + e, Bad: true})
			return
		}
		var v struct {
			Config struct {
				Servers map[string]json.RawMessage `json:"mcp_servers"`
			} `json:"config"`
		}
		_ = json.Unmarshal(r, &v)
		servers := map[string]any{}
		for name := range v.Config.Servers {
			servers[name] = map[string]any{"enabled": false}
		}
		then(map[string]any{
			"include_permissions_instructions": false, "mcp_servers": servers,
			"features": map[string]any{"apps": false, "plugins": false},
			// The sandbox that only reads, and that can't read one file. As
			// long as something is forbidden, Codex also runs a command in it
			// that a saved rule of the person allows. Otherwise it would run
			// that outside.
			"default_permissions": "harness",
			"permissions": map[string]any{"harness": map[string]any{
				"extends": ":read-only", "filesystem": map[string]any{"~/.codex/auth.json": "deny"},
			}},
		})
	})
}

// decline refuses what an agent that only plans must not do, so the person
// is not even asked. Its sandbox lets it read.
func (s *Session) decline(id json.RawMessage, method string) bool {
	switch method {
	case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
		_ = s.answer(id, map[string]any{"decision": "decline"})
	case "item/permissions/requestApproval":
		_ = s.answer(id, map[string]any{"permissions": map[string]any{}, "scope": "turn"})
	case "mcpServer/elicitation/request":
		_ = s.answer(id, map[string]any{"action": "decline"})
	default:
		return false
	}
	return true
}
