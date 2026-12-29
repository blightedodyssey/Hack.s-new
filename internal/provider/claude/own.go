package claude

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// server is how Claude Code knows Border-line's own tools. To it they are an MCP
// server that lives in the program it was started from, so all of it goes
// over the connection that is there already.
const server = "borderline"

// own reports whether a permission request is about one of Border-line's own
// tools. Claude Code asks about those too, but Border-line decides itself what
// each of them needs the person for. The source says that no other server
// goes by the same name.
func (s *Session) own(r permission) bool {
	name, ok := strings.CutPrefix(r.Tool, "mcp__"+server+"__")
	if !ok || r.Server.Name != server || r.Server.Source != "sdk" {
		return false
	}
	for _, t := range s.o.Tools {
		if t.Name == name {
			return true
		}
	}
	return false
}

// serve answers a message to the MCP server that Border-line is.
func (s *Session) serve(id string, raw json.RawMessage) {
	var r struct {
		Server  string `json:"server_name"`
		Message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				Version string          `json:"protocolVersion"`
				Name    string          `json:"name"`
				Args    json.RawMessage `json:"arguments"`
				Request json.RawMessage `json:"requestId"`
			} `json:"params"`
		} `json:"message"`
	}
	_ = json.Unmarshal(raw, &r)
	m := r.Message
	if len(m.ID) == 0 { // it only tells something, but the envelope wants an answer
		_ = s.rpc(id, json.RawMessage("0"), "result", map[string]any{})
		if m.Method == "notifications/cancelled" {
			s.uncalled(m.Params.Request)
		}
		return
	}
	known := r.Server == server
	switch {
	case known && m.Method == "initialize":
		_ = s.rpc(id, m.ID, "result", map[string]any{
			"protocolVersion": m.Params.Version, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": server, "version": brand.Version},
		})
	case known && m.Method == "ping":
		_ = s.rpc(id, m.ID, "result", map[string]any{})
	case known && m.Method == "tools/list":
		tools := []any{}
		for _, t := range s.o.Tools {
			// Claude Code would only name them to Claude otherwise, who then
			// has to look them up first.
			always := map[string]any{"anthropic/alwaysLoad": true}
			tools = append(tools, map[string]any{"name": t.Name, "description": t.About, "inputSchema": t.Schema, "_meta": always})
		}
		_ = s.rpc(id, m.ID, "result", map[string]any{"tools": tools})
		s.once.Do(func() { close(s.listed) })
	case known && m.Method == "tools/call":
		s.mu.Lock()
		s.calls[id] = m.ID
		s.mu.Unlock()
		s.p.Emit(provider.Call{ID: id, Tool: m.Params.Name, Args: m.Params.Args})
	default:
		_ = s.rpc(id, m.ID, "error", map[string]any{"code": -32601, "message": "Border-line does not know " + m.Method})
	}
}

func (s *Session) rpc(id string, call json.RawMessage, key string, value any) error {
	return s.respond(id, map[string]any{"mcp_response": map[string]any{"jsonrpc": "2.0", "id": call, key: value}})
}

// uncalled takes a call back, because the person has stopped Claude.
func (s *Session) uncalled(call json.RawMessage) {
	s.mu.Lock()
	gone := ""
	for id, c := range s.calls {
		if bytes.Equal(c, call) {
			gone = id
			delete(s.calls, id)
		}
	}
	s.mu.Unlock()
	if gone != "" {
		s.p.Emit(provider.Closed{ID: gone})
	}
}

func (s *Session) called(id string) (json.RawMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	call, ok := s.calls[id]
	delete(s.calls, id)
	return call, ok
}

// Result answers a use of one of Border-line's own tools.
func (s *Session) Result(id, text string, ok bool) error {
	call, waits := s.called(id)
	if !waits {
		return provider.ErrStale
	}
	return s.rpc(id, call, "result", map[string]any{
		"content": []any{map[string]any{"type": "text", "text": text}}, "isError": !ok,
	})
}
