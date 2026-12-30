package codex

import (
	"encoding/json"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// ownCall is the method with which Codex uses one of Border-line's own tools.
const ownCall = "item/tool/call"

// ownSpace is the group of names they are in, so that none can clash with a
// tool of Codex or of an MCP server.
const ownSpace = "borderline"

// ownTools words Border-line's own tools for Codex.
func ownTools(tools []provider.Tool) map[string]any {
	var list []any
	for _, t := range tools {
		list = append(list, map[string]any{"type": "function", "name": t.Name, "description": t.About, "inputSchema": t.Schema})
	}
	return map[string]any{"type": "namespace", "name": ownSpace, "description": "Give out work to other agents and follow it.", "tools": list}
}

// use passes a use of one of Border-line's own tools on. It reports false when
// it is about some other tool.
func (s *Session) use(id, raw json.RawMessage) bool {
	var v struct {
		Space string          `json:"namespace"`
		Tool  string          `json:"tool"`
		Args  json.RawMessage `json:"arguments"`
		Call  string          `json:"callId"`
	}
	_ = json.Unmarshal(raw, &v)
	if v.Space != ownSpace || !provider.Offers(s.o.Tools, v.Tool) {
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

// Result answers a use of one of Border-line's own tools.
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
