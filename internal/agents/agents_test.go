package agents

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

func TestEveryAgentIsComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range Every() {
		if a.Key == "" || a.Name == "" || a.Command == "" || a.Missing == "" || a.Args == nil {
			t.Errorf("%q misses something: %+v", a.Key, a)
		}
		if a.Key != strings.ToLower(a.Key) || strings.ContainsAny(a.Key, " /.") {
			t.Errorf("%q becomes a file name and a settings name, so keep it simple", a.Key)
		}
		if seen[a.Key] || seen[a.Command] {
			t.Errorf("%q is there twice", a.Key)
		}
		seen[a.Key], seen[a.Command] = true, true
		if a.Start != nil && (a.Login == nil || a.Status == nil) && a.SignInHelp == "" {
			t.Errorf("%s has a built-in view, so Border-line must be able to open its sign-in and check it", a.Name)
		}
		if a.Start != nil && len(a.APIKeys) == 0 {
			t.Errorf("%s has a built-in view and no APIKeys, so Border-line can't keep it from billing an API account", a.Name)
		}
		if _, ok := theme.Warm().Panes[a.Key]; !ok {
			t.Errorf("%s has no look of its own in internal/theme", a.Name)
		}
	}
}

// The person's account depends on this one.
func TestAntigravityIsOnlyDrivenInItsLock(t *testing.T) {
	a, ok := Find("agy")
	if !ok {
		t.Fatal("Antigravity is gone")
	}
	if !a.Locked || a.Login != nil || a.Logout != nil || a.Status != nil || a.NewID != nil || len(a.Modes) > 0 {
		t.Error("Border-line can do more with Antigravity than ask it in a locked copy")
	}
	// Without a copy, nothing starts.
	if s, err := a.Start(provider.Options{Command: "/nowhere/agy", Dir: t.TempDir()}); err == nil || s != nil {
		t.Error("it started without a copy")
	}
	for _, used := range []bool{false, true} {
		for _, m := range []provider.Mode{"", provider.Ask, provider.Auto} {
			got := a.Args(CLI{Resume: "id", New: "id", Model: "m", Mode: m, Used: used})
			if len(got) > 0 && !slices.Equal(got, []string{"--continue"}) {
				t.Errorf("Antigravity gets %q", got)
			}
		}
	}
	// Options only: any other word would be a prompt.
	if want := []string{"--settings", `{"agentMode":""}`, "--no-server"}; !slices.Equal(a.Told, want) {
		t.Errorf("Antigravity is told %q", a.Told)
	}
}

// Who wants a tool to go by its own settings alone sees that it may not ask.
func TestAToolThatIsToldToAsk(t *testing.T) {
	for _, a := range Every() {
		own := a.Own()
		if told := len(a.Told) > 0; told != (a.Key == "antigravity") || told && (a.Unasked || a.Asks == "") {
			t.Errorf("%s: %q, asks %q", a.Name, a.Told, a.Asks)
		} else if !told && (own.Asks != a.Asks || own.Unasked != a.Unasked) {
			t.Errorf("%s has nothing to leave out, and now says %q", a.Name, own.Asks)
		} else if told && (len(own.Told) > 0 || !own.Unasked || own.Asks == a.Asks || !strings.Contains(own.Asks, "its own settings")) {
			t.Errorf("%s by itself: %q, asks %q", a.Name, own.Told, own.Asks)
		}
	}
	for _, r := range Rules() {
		if want := map[string]string{"claude": "ask", "codex": "ask", "antigravity": "ask"}[r.Key]; r.Default.Mode != want || r.Own != (r.Key == "antigravity") {
			t.Errorf("%s: %+v", r.Key, r)
		}
	}
}

func TestTheModeIsAlwaysSaid(t *testing.T) {
	other := map[provider.Mode]provider.Mode{provider.Ask: provider.Auto, provider.Auto: provider.Ask}
	for _, a := range All {
		if a.Start == nil || a.Locked { // which has no modes
			continue
		}
		for _, c := range []CLI{{}, {Used: true}, {Resume: "id"}, {New: "id"}, {Model: "m"}} {
			for m := range other {
				c.Mode = m
				got, want := a.Args(c), a.Modes[m]
				if len(want) == 0 || len(want)%2 != 0 || slices.Equal(want, a.Modes[other[m]]) {
					t.Fatalf("%s: Modes says %q for %s", a.Name, want, m)
				}
				for i := 0; i < len(want); i += 2 {
					if !holds(got, want[i], want[i+1]) {
						t.Errorf("%s: %q does not say %s %s, so it leaves the mode to the tool's own settings", a.Name, got, want[i], want[i+1])
					}
				}
				for i, no := 0, a.Modes[other[m]]; i < len(no); i += 2 {
					if !holds(want, no[i], no[i+1]) && holds(got, no[i], no[i+1]) {
						t.Errorf("%s in %s mode: %q also says %s %s", a.Name, m, got, no[i], no[i+1])
					}
				}
				for _, w := range got {
					if strings.Contains(w, "bypass") || strings.Contains(w, "danger") || w == "never" || w == "dontAsk" || w == "acceptEdits" {
						t.Errorf("%s in %s mode: %q", a.Name, m, got)
					}
				}
			}
		}
	}
}

// holds reports whether an option with this value is among the arguments.
func holds(args []string, name, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == name && args[i+1] == value {
			return true
		}
	}
	return false
}

// These tools can hand their work to a service that all their windows share.
// Then closing a tile would end work in other windows too.
func TestNoSharedService(t *testing.T) {
	a, _ := Find("codex")
	for _, c := range []CLI{{}, {Used: true}, {Resume: "id"}, {Model: "m"}} {
		if got := a.Args(c); !slices.Contains(got, "--no-daemon") {
			t.Errorf("Codex is started with %q", got)
		}
	}
	if a, _ := Find("antigravity"); !slices.Contains(a.Told, "--no-server") {
		t.Errorf("Antigravity is started with %q", a.Told)
	}
	for _, keep := range []bool{false, true} {
		if env, _ := Env(keep); !slices.Contains(env, "CLAUDE_CODE_DISABLE_AGENT_VIEW=1") {
			t.Error("Claude Code can move a conversation to its background service")
		}
	}
}

// These names belong to others: to Omarchy, and to the tools. A wrong one
// breaks nothing that would be noticed, so they are written down here again.
func TestNamesOfOthers(t *testing.T) {
	type names struct{ command, usage, gone string }
	for key, want := range map[string]names{
		"claude":      {"claude", "claude", "No conversation found"},
		"codex":       {"codex", "codex", "No saved session found"},
		"antigravity": {"agy", "agy", ""},
	} {
		if a, _ := Find(key); a.Command != want.command || a.Usage != want.usage || a.Gone != want.gone {
			t.Errorf("%s: %q %q %q, want %+v", key, a.Command, a.Usage, a.Gone, want)
		}
	}
}

// Who takes them nowhere else has a file for them.
func TestSharedServersInTheOwnCLI(t *testing.T) {
	for _, a := range All {
		args := strings.Join(a.Args(CLI{Servers: []mcp.Server{{Name: "files", Command: "x"}}}), " ")
		if strings.Contains(args, "files") != (a.Shared == nil) {
			t.Errorf("%s: %s", a.Name, args)
		}
	}
}

// A tool that finds these believes that one of its own sessions started it.
func TestATileIsNoSession(t *testing.T) {
	for _, a := range All {
		for _, k := range a.Inside {
			t.Setenv(k, "1")
		}
	}
	t.Setenv("CLAUDECODE", "1") // the best known one
	if a, _ := Find("antigravity"); !slices.Contains(a.Inside, "ANTIGRAVITY_PERM_GRANTS") || !slices.Contains(a.Inside, "AGY_CLI_ALLOW_AUTO_AGENT_MODE_WITHOUT_SANDBOX") {
		t.Errorf("Antigravity can be allowed more by %q", a.Inside)
	}
	env, removed := Env(false)
	for _, a := range All {
		for _, k := range append(a.Inside, "CLAUDECODE") {
			if slices.Contains(env, k+"=1") || slices.Contains(removed, k) {
				t.Errorf("the tools get %s, or the person is told about it like about a key", k)
			}
		}
	}
}

func TestNobodyIsBilledBySurprise(t *testing.T) {
	keys := []string{
		"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN",
		"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
		"CLAUDE_CODE_USE_ANTHROPIC_AWS", "CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD", "CLAUDE_CODE_USE_MANTLE",
		"ANTHROPIC_PROFILE", "ANTHROPIC_CONFIG_DIR", "ANTHROPIC_FEDERATION_RULE_ID",
		"OPENAI_API_KEY", "CODEX_API_KEY", "CODEX_ACCESS_TOKEN",
		"OPENAI_FEDERATION_RULE_ID", "OPENAI_IDENTITY_TOKEN_FILE", "OPENAI_IDENTITY_TOKEN_SOURCE",
		"OPENAI_SPIFFE_AUDIENCE", "OPENAI_SPIFFE_ID",
		"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_GENAI_USE_ENTERPRISE", "AGY_ADC_AUTH",
		"AGY_LLM_GATEWAY_URL", "AGY_LLM_GATEWAY_API_KEY",
	}
	for _, k := range keys {
		t.Setenv(k, "secret-value")
	}
	t.Setenv("ANTHROPIC_BASE_URL", "http://localhost:1")
	env, removed := Env(false)
	for _, k := range keys {
		if slices.Contains(env, k+"=secret-value") || !slices.Contains(removed, k) {
			t.Errorf("the tools get %s, or nobody is told that it was left out", k)
		}
	}
	if !slices.Contains(env, "ANTHROPIC_BASE_URL=http://localhost:1") {
		t.Error("the tools don't get ANTHROPIC_BASE_URL")
	}
	if env, removed = Env(true); len(removed) > 0 || !slices.Contains(env, "OPENAI_API_KEY=secret-value") {
		t.Errorf("use_api_keys left out %q", removed)
	}
}

// Without Omarchy the way to install a tool is its own page, never the Omarchy
// menu. With Omarchy it is that menu.
func TestInstallWithoutOmarchy(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	for _, a := range Every() {
		if got := a.Install(); strings.Contains(got, "Omarchy") || strings.Contains(got, "omarchy") {
			t.Errorf("%s without Omarchy: %s", a.Name, got)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "omarchy-launch-or-focus-tui"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, a := range Every() {
		if got := a.Install(); got != a.Missing {
			t.Errorf("%s on Omarchy: %s", a.Name, got)
		}
	}
}
