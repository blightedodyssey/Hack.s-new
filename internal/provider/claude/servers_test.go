package claude

import (
	"slices"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

func TestServers(t *testing.T) {
	defer func(f string) { brand.Folder = f }(brand.Folder)
	brand.Folder = brand.Name // as in the app itself
	t.Setenv("XDG_DATA_HOME", "/data")
	if a := servers(nil); a != nil {
		t.Error(a)
	}
	a := servers([]mcp.Server{
		{Name: "files", Command: "npx", Args: []string{"-y", `a "b" <c>`}, Env: map[string]string{"X": "1"}, Pass: []string{"GH"}},
		{Name: "docs", URL: "https://x/mcp?a=1&b=2", Bearer: "KEY"},
		{Name: "none", Command: "x"},
	})
	in := `"-C","/data/borderline/servers",`
	want := []string{`--mcp-config={"mcpServers":{"docs":{"headers":{"Authorization":"Bearer ${KEY}"},"type":"http","url":"https://x/mcp?a=1&b=2"},` +
		`"files":{"args":[` + in + `"npx","-y","a \"b\" <c>"],"command":"/usr/bin/env","env":{"GH":"${GH}","X":"1"},"type":"stdio"},` +
		`"none":{"args":[` + in + `"x"],"command":"/usr/bin/env","env":{},"type":"stdio"}}}`}
	if !slices.Equal(a, want) {
		t.Errorf("%s", a)
	}
}

// All settings are in one option, because Claude Code only takes the last.
func TestSettings(t *testing.T) {
	const plan, ask, apart = `"useAutoModeDuringPlan":false`, `"permissions":{"ask":["ReadMcpResourceTool","ReadMcpResourceDirTool"]}`, `"crossSessionInbound":"refuse"`
	shared := []mcp.Server{{Name: "none", Command: "x"}}
	for want, a := range map[string][]string{
		plan:                           Args(provider.Options{}, "id"),
		ask + "," + plan:               Args(provider.Options{Servers: shared, Mode: provider.Auto}, "id"),
		ask:                            CLIArgs("", "", provider.Auto, shared, false),
		apart + "," + ask + "," + plan: Args(provider.Options{Servers: shared, Apart: true}, "id"),
		`"agent":"",` + apart + `,"outputStyle":"default",` + plan: Args(provider.Options{Brief: "Plan.", Apart: true}, "id"),
	} {
		var got []string
		for _, x := range a {
			if strings.HasPrefix(x, "--settings") {
				got = append(got, x)
			}
		}
		if !slices.Equal(got, []string{"--settings={" + want + "}"}) {
			t.Errorf("%q, want %s", got, want)
		}
	}
}
