package claude

import (
	"slices"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/mcp"
)

func TestServers(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/data")
	if a := servers(nil); a != nil {
		t.Error(a)
	}
	a := servers([]mcp.Server{
		{Name: "files", Command: "npx", Args: []string{"-y", `a "b" <c>`}, Env: map[string]string{"X": "1"}, Pass: []string{"GH"}},
		{Name: "docs", URL: "https://x/mcp?a=1&b=2", Bearer: "KEY"},
		{Name: "none", Command: "x"},
	})
	in := `"-C","/data/harness/servers",`
	want := []string{`--mcp-config={"mcpServers":{"docs":{"headers":{"Authorization":"Bearer ${KEY}"},"type":"http","url":"https://x/mcp?a=1&b=2"},` +
		`"files":{"args":[` + in + `"npx","-y","a \"b\" <c>"],"command":"/usr/bin/env","env":{"GH":"${GH}","X":"1"},"type":"stdio"},` +
		`"none":{"args":[` + in + `"x"],"command":"/usr/bin/env","env":{},"type":"stdio"}}}`,
		`--settings={"permissions":{"ask":["ReadMcpResourceTool","ReadMcpResourceDirTool"]}}`}
	if !slices.Equal(a, want) {
		t.Errorf("%s", a)
	}
}
