package codex

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

func TestServers(t *testing.T) {
	defer func(f string) { brand.Folder = f }(brand.Folder)
	brand.Folder = brand.Name // as in the app itself
	t.Setenv("XDG_DATA_HOME", "/data")
	odd := `a "b" \ <c> 'd' {e} = ü #`
	a := servers([]mcp.Server{
		{Name: "my-files", Command: "npx", Args: []string{"-y", odd}, Env: map[string]string{"X": odd, "A": "1"}, Pass: []string{"GH"}},
		{Name: "docs", URL: "https://x/mcp?a=1&b=2", Bearer: "KEY"},
		{Name: "none", Command: "x"},
	})
	want := []string{
		"-c", `mcp_servers.my-files={command="npx",args=["-y","a \"b\" \\ <c> 'd' {e} = ü #"],cwd="/data/borderline/servers",env={A="1",X="a \"b\" \\ <c> 'd' {e} = ü #"},env_vars=["GH"],default_tools_approval_mode="prompt"}`,
		"-c", `mcp_servers.docs={url="https://x/mcp?a=1&b=2",bearer_token_env_var="KEY",default_tools_approval_mode="prompt"}`,
		"-c", `mcp_servers.none={command="x",args=[],cwd="/data/borderline/servers",default_tools_approval_mode="prompt"}`,
	}
	if !slices.Equal(a, want) {
		t.Errorf("%q", a)
	}
	var v struct {
		Servers map[string]struct {
			Args []string
			Env  map[string]string
		} `toml:"mcp_servers"`
	}
	if _, err := toml.Decode(a[1], &v); err != nil {
		t.Fatal(err)
	}
	if s := v.Servers["my-files"]; s.Args[1] != odd || s.Env["X"] != odd {
		t.Errorf("%+v", s)
	}
}

func TestServersThatDidNotStart(t *testing.T) {
	w := wire(t, provider.Ask)
	w.o.Servers = []mcp.Server{{Name: "docs", URL: "https://example.com"}}
	w.hear(`
		{"method":"mcpServer/startupStatus/updated","params":{"threadId":"me","name":"gone","status":"starting","error":null}}
		{"method":"mcpServer/startupStatus/updated","params":{"threadId":"me","name":"gone","status":"failed","error":"MCP client for ` + "`gone`" + ` failed to start: MCP startup failed: No such file"}}
		{"method":"mcpServer/startupStatus/updated","params":{"threadId":"a helper","name":"gone","status":"failed","error":"again"}}
		{"method":"mcpServer/startupStatus/updated","params":{"threadId":"me","name":"fine","status":"ready","error":null}}
		{"method":"mcpServer/startupStatus/updated","params":{"threadId":"me","name":"far","status":"failed","error":"MCP startup failed: ` + strings.Repeat("x", 300) + `"}}
		{"method":"mcpServer/startupStatus/updated","params":{"threadId":"me","name":"docs","status":"failed","error":"The docs MCP server is not logged in. Run ` + "`codex mcp login docs`" + `."}}
		{"method":"mcpServer/startupStatus/updated","params":{"threadId":"me","name":"mine","status":"failed","error":"The mine MCP server is not logged in. Run ` + "`codex mcp login mine`" + `."}}
		{"method":"mcpServer/startupStatus/updated","params":{"threadId":"me","name":"keyed","status":"failed","error":"MCP startup failed: unexpected server response: HTTP 401: no"}}`)
	want := []provider.Event{
		provider.Notice{Text: "The MCP server gone did not start, so Codex goes on without it. No such file", Once: true},
		provider.Notice{Text: "The MCP server far did not start, so Codex goes on without it.", Once: true},
		provider.Notice{Text: "The MCP server docs needs a sign-in, so Codex goes on without it. To sign in: borderline mcp login docs", Once: true},
		provider.Notice{Text: "The MCP server mine needs a sign-in, so Codex goes on without it. To sign in: codex mcp login mine", Once: true},
		provider.Notice{Text: "The MCP server keyed wants a sign-in or another key, so Codex goes on without it.", Once: true},
	}
	if got := w.events(); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}
