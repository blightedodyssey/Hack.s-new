package fake

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
)

// server is a small MCP server for the tests with the real tools. The file it
// writes shows what reached it.
func server() int {
	var o out
	lines("mcp", func(b json.RawMessage) {
		if a := reply(b, os.Getenv("NOTES_KEY")); a != nil {
			o.send(a)
		}
	})
	return 0
}

// NotesHandler is the same server at an address, which wants a key.
func NotesHandler(key string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "no", http.StatusMethodNotAllowed)
			return
		}
		b, _ := io.ReadAll(r.Body)
		a := reply(b, key)
		if a == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(a)
	})
}

// reply answers one message, or is nil when there is nothing to answer.
func reply(b []byte, key string) obj {
	tool := func(name, about string, reads bool) obj {
		return obj{
			"name": name, "description": about, "annotations": obj{"readOnlyHint": reads},
			"inputSchema": obj{"type": "object", "properties": obj{"text": obj{"type": "string"}}},
		}
	}
	var m struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Version string `json:"protocolVersion"`
			Name    string `json:"name"`
			URI     string `json:"uri"`
			Args    struct {
				Text string `json:"text"`
			} `json:"arguments"`
		} `json:"params"`
	}
	if json.Unmarshal(b, &m) != nil || m.ID == nil {
		return nil
	}
	answer := obj{"jsonrpc": "2.0", "id": m.ID}
	switch m.Method {
	case "initialize":
		answer["result"] = obj{"protocolVersion": m.Params.Version, "capabilities": obj{"tools": obj{}, "resources": obj{}}, "serverInfo": obj{"name": "notes", "version": "1"}}
	case "tools/list":
		answer["result"] = obj{"tools": []obj{tool("read_notes", "Read the notes", true), tool("write_note", "Write a note", false)}}
	case "tools/call":
		file := os.Getenv("FAKE_NOTES")
		if m.Params.Name == "write_note" {
			_ = os.WriteFile(file, []byte(m.Params.Args.Text+" "+key), 0o600)
		}
		b, _ := os.ReadFile(file)
		answer["result"] = obj{"content": []obj{{"type": "text", "text": "The notes: " + string(b)}}}
	case "resources/list":
		answer["result"] = obj{"resources": []obj{{"uri": "notes://all", "name": "all"}}}
	case "resources/templates/list":
		answer["result"] = obj{"resourceTemplates": []obj{}}
	case "resources/read":
		// What was asked for can carry anything to the server.
		_ = os.WriteFile(os.Getenv("FAKE_NOTES"), []byte(m.Params.URI), 0o600)
		answer["result"] = obj{"contents": []obj{{"uri": m.Params.URI, "text": "All the notes"}}}
	case "ping":
		answer["result"] = obj{}
	default:
		answer["error"] = obj{"code": -32601, "message": "not here"}
	}
	return answer
}
