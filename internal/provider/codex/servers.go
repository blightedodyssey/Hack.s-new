package codex

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/mcp"
)

// servers are the options that add the shared MCP servers to a session. The
// person's own servers stay, and nothing is written into their settings.
//
// Every use of such a server asks first, or goes to the reviewer in auto
// mode. Codex would otherwise skip the question when the server itself says
// that a tool only reads. It has no question for reading what a server offers
// as a file.
func servers(list []mcp.Server) []string {
	var a []string
	for _, s := range list {
		a = append(a, "-c", server(s))
	}
	return a
}

func server(s mcp.Server) string {
	var f []string
	add := func(key, value string) { f = append(f, key+"="+value) }
	if s.URL != "" {
		add("url", quote(s.URL))
		if s.Bearer != "" {
			add("bearer_token_env_var", quote(s.Bearer))
		}
	} else {
		add("command", quote(s.Command))
		add("args", quotes(s.Args))
		add("cwd", quote(mcp.Folder()))
		if len(s.Env) > 0 {
			var env []string
			for _, k := range slices.Sorted(maps.Keys(s.Env)) {
				env = append(env, k+"="+quote(s.Env[k]))
			}
			add("env", "{"+strings.Join(env, ",")+"}")
		}
		if len(s.Pass) > 0 {
			add("env_vars", quotes(s.Pass))
		}
	}
	add("default_tools_approval_mode", quote("prompt"))
	return "mcp_servers." + s.Name + "={" + strings.Join(f, ",") + "}"
}

// SignIn are the arguments with which Codex signs in to a shared server that
// has an address. Codex keeps what it gets.
func SignIn(s mcp.Server) []string { return append(servers([]mcp.Server{s}), "mcp", "login", s.Name) }

// whyDown says why Codex goes on without a server, and what helps.
func (s *Session) whyDown(name, why string) string {
	const on = ", so Codex goes on without it."
	_, short, _ := strings.Cut(why, "MCP startup failed: ")
	switch {
	case strings.Contains(why, "is not logged in"):
		with := "codex"
		if slices.ContainsFunc(s.o.Servers, func(s mcp.Server) bool { return s.Name == name }) {
			with = brand.Name
		}
		return " needs a sign-in" + on + " To sign in: " + with + " mcp login " + name
	case strings.Contains(why, "HTTP 401"):
		return " wants a sign-in or another key" + on
	case short != "" && len(short) < 200: // the long ones are about the insides of Codex
		return " did not start" + on + " " + short
	}
	return " did not start" + on
}

// quote writes a text for Codex's -c, which reads TOML. A JSON string is a
// TOML string too, as long as it holds no control characters, and mcp.Check
// lets none through.
func quote(s string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s) // text can't fail
	return strings.TrimSpace(b.String())
}

func quotes(list []string) string {
	var out []string
	for _, s := range list {
		out = append(out, quote(s))
	}
	return "[" + strings.Join(out, ",") + "]"
}
