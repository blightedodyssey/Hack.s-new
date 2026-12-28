package claude

import (
	"slices"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/provider"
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
		`"none":{"args":[` + in + `"x"],"command":"/usr/bin/env","env":{},"type":"stdio"}}}`}
	if !slices.Equal(a, want) {
		t.Errorf("%s", a)
	}
}

// Of two --settings only the last counts, so a second one would switch off
// what the first is for.
func TestOneSettingsOption(t *testing.T) {
	shared := []mcp.Server{{Name: "notes", Command: "x"}}
	for want, args := range map[string][]string{
		`{"permissions":{"ask":["ReadMcpResourceTool","ReadMcpResourceDirTool"]}}`:                                                              CLIArgs("", "", provider.Ask, shared),
		`{"permissions":{"ask":["ReadMcpResourceTool","ReadMcpResourceDirTool"]},"useAutoModeDuringPlan":false}`:                                Args(provider.Options{Servers: shared}, "x"),
		`{"crossSessionInbound":"refuse","permissions":{"ask":["ReadMcpResourceTool","ReadMcpResourceDirTool"]},"useAutoModeDuringPlan":false}`: Args(provider.Options{Servers: shared, Apart: true}, "x"),
		`{"agent":"","crossSessionInbound":"refuse","outputStyle":"default","useAutoModeDuringPlan":false}`:                                     Args(provider.Options{Brief: "Plan.", Apart: true}, "x"),
	} {
		var got []string
		for i, a := range args {
			if strings.HasPrefix(a, "--settings") {
				got = append(got, strings.TrimPrefix(a, "--settings")+args[i+1])
			}
		}
		if len(got) != 1 || got[0] != want {
			t.Errorf("%q instead of %s", got, want)
		}
	}
	if a := CLIArgs("", "", provider.Ask, nil); slices.Contains(a, "--settings") {
		t.Errorf("%q", a)
	}
}
