// Package agents is the list of agents Border-line knows. It is the only place
// that ties an agent's name to its adapter, its commands and its rules, so
// adding an agent means adding an entry here. See docs/adding-an-agent.md.
package agents

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/edit"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/provider/acp"
	"github.com/blightedodyssey/hack.s/internal/provider/antigravity"
	"github.com/blightedodyssey/hack.s/internal/provider/claude"
	"github.com/blightedodyssey/hack.s/internal/provider/codex"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// Thinking says how far a helper can be told how much to think.
type Thinking int

const (
	NoLevel Thinking = iota // it can't be told, and thinks as much as it does by itself
	// Level is for a tool that takes the level, or the next lower one that its
	// model has.
	Level
	// Offered is for one that takes it only when it offers such a choice itself,
	// which can't be known before it runs.
	Offered
)

// CLI says how the agent's own screen should start.
type CLI struct {
	Resume string // the conversation to open, or ""
	New    string // an id to give a new conversation, if the agent takes one
	Model  string
	Mode   provider.Mode
	Used   bool // the agent's own screen was already used in this folder
	// Servers are the shared MCP servers that are on in this project. An
	// agent that can't take them at its start has Shared instead.
	Servers []mcp.Server
	Dir     string // where it runs
	Limited bool   // see provider.Options
	// Projects are the folders where the person keeps projects, and Command is
	// how the agent is started. See provider.Options.
	Projects []string
	Command  string
}

// Agent describes one official tool.
type Agent struct {
	Key     string // used in settings, file names and commands
	Name    string // shown to the person
	Command string // the official tool
	// Default agents open when the settings don't name the tiles.
	Default bool

	// Start opens the built-in view. It is nil for an agent that only runs in
	// its own screen.
	Start func(provider.Options) (provider.Session, error)
	// Leads is set for an agent whose built-in view can be given Border-line's
	// own tools (provider.Caller), so that it can lead the orchestrator's window.
	Leads bool
	// NoReview is set for an agent that can't be kept from writing, so it is
	// never picked to review.
	NoReview bool
	// Thinks says whether a helper of this agent can be told how much to think
	// (provider.Options.Effort). Ultracode is set for one that also takes
	// provider.Ultracode.
	Thinks    Thinking
	Ultracode bool
	// Locked is set for a tool that Border-line can't make ask before it writes
	// files from its built-in view, also if it asks by itself. That view only
	// starts in a copy of its own, inside a lock, has no auto mode, and keeps
	// its conversations apart from those of the tool's own CLI.
	Locked bool
	// SignInHelp says how to sign in, for a built-in view whose sign-in
	// Border-line can't open.
	SignInHelp string
	// Args are the arguments for the agent's own screen.
	Args func(CLI) []string
	// Env are settings for the agent's own screen that it takes as variables.
	Env []string
	// Modes are the options among Args that say each mode, in pairs of a name
	// and a value. An agent with a built-in view needs both modes, unless it is
	// Locked. A test
	// checks that Args always holds them, so no setting of the tool itself
	// can choose a looser mode unseen.
	Modes map[provider.Mode][]string
	// NewID makes an id for a new conversation in the agent's own screen, or
	// is nil if the agent does not take one.
	NewID func() string

	// Asks says when a tool without Modes asks the person, in a few words for
	// its tile. Unasked is set for one that can change things without asking.
	Asks    string
	Unasked bool
	// Told are arguments that make a tool without Modes ask first. The person can
	// switch them off, because another version may not take them: see Own.
	Told []string
	// Last looks up the newest conversation in exactly this folder and returns
	// its id, or "". ask runs the tool with these arguments. It is for a tool
	// that takes no id of ours and whose own way to go on with the last
	// conversation can open one from another folder.
	Last func(dir string, ask func(args ...string) (string, error)) (id string, err error)

	// AutoMeans tells the person what auto mode lets this agent do, before
	// they turn it on.
	AutoMeans string

	// Shared fits the shared MCP servers into the tool's own settings file,
	// for a tool that takes them nowhere else. It gets those that are on
	// everywhere, and returns a change to show the person, or nil, and what
	// it had to leave out. Nothing is written before the person says yes.
	Shared func([]mcp.Server) (*edit.Edit, []string, error)
	// Has and SignIn are the arguments that look up a server by name in the
	// tool's own settings, and that sign in to a shared one with an address.
	// They are nil if the tool has no such command.
	Has    func(name string) []string
	SignIn func(mcp.Server) []string

	// Login, Logout and Status are arguments of the official tool. They are
	// nil for an agent that Border-line must not run by itself. Status must end
	// with code 0 when signed in.
	Login, Logout, Status []string

	// Gone is what the tool says when a conversation to resume does not
	// exist, so Border-line can start a new one instead.
	Gone string
	// APIKeys are the variables that would make the tool bill an API or cloud
	// account instead of using the plan the person signed in with: keys, and
	// switches to another sign-in. No tool gets them, unless use_api_keys is
	// set. Variables that only change where its traffic goes, such as
	// ANTHROPIC_BASE_URL, are passed on.
	APIKeys []string
	// AnyKey is set for a tool that looks through all variables for the key of
	// some account and uses what it finds. It gets no variable that looks like
	// a key, unless use_api_keys is set. See Environ.
	AnyKey bool
	// Always are variables that the tool needs wherever it runs. All tools get
	// them, because one agent can start the tool of another.
	Always []string
	// Inside are the variables by which the tool knows that one of its own
	// sessions started it. In a tile that is not true, so no tool gets them.
	Inside []string
	// Missing tells the person how to install the tool on Omarchy.
	Missing string
	// Elsewhere tells it without Omarchy: the tool's own install page. Empty
	// when Missing is right everywhere.
	Elsewhere string
	// Tested are the versions Border-line was tested with, the oldest first. It
	// is empty when that never happened with the real tool. A tool that has
	// them is asked for its own version with --version.
	Tested []string
	// Unlimited are the files and folders of a project that the tool goes by
	// and has no option against. With one of them there it doesn't start in a
	// folder whose programs are not to run.
	Unlimited []string
	// Usage is Omarchy's name for this agent in its usage records.
	Usage string
}

// More are tools that a tile can run when the person has them. Nothing asks
// for them otherwise.
var More = []Agent{opencode, pi, hermes}

// Every is each agent there is.
func Every() []Agent { return slices.Concat(All, More) }

// All are the agents that Border-line is made for, in the order they are shown.
var All = []Agent{
	{
		Key: "claude", Name: "Claude Code", Command: "claude", Usage: "claude", Default: true, Leads: true,
		// --effort, with ultracode since 2.1.203. See code.claude.com/docs/en/cli-reference.
		Thinks: Level, Ultracode: true,
		Start: func(o provider.Options) (provider.Session, error) { return some(claude.Start(o)) },
		Args: func(c CLI) []string {
			a := claude.CLIArgs(c.Resume, c.Model, c.Mode, c.Servers, c.Limited)
			if c.Resume == "" && c.New != "" {
				a = append(a, "--session-id", c.New)
			}
			return a
		},
		Modes: map[provider.Mode][]string{
			provider.Ask:  {"--permission-mode", "default"},
			provider.Auto: {"--permission-mode", "auto"},
		},
		AutoMeans: "Claude Code's own automatic reviewer looks at commands and edits and decides about them instead of you.",
		NewID:     claude.NewID,
		Has:       func(name string) []string { return []string{"mcp", "get", name} },
		Login:     []string{"auth", "login", "--claudeai"}, Logout: []string{"auth", "logout"}, Status: []string{"auth", "status"},
		Gone: "No conversation found",
		// Federation needs two variables. Without the rule, the one for the
		// organization does nothing.
		APIKeys: []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN",
			"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
			"CLAUDE_CODE_USE_ANTHROPIC_AWS", "CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD", "CLAUDE_CODE_USE_MANTLE",
			"ANTHROPIC_PROFILE", "ANTHROPIC_CONFIG_DIR", "ANTHROPIC_FEDERATION_RULE_ID"},
		// It can move a conversation to a background service that all its
		// windows share. That would go on unseen in a tile's copy, or stop the
		// other windows when the tile closes.
		Always:    []string{"CLAUDE_CODE_DISABLE_AGENT_VIEW=1"},
		Inside:    []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SSE_PORT"},
		Missing:   "Install Claude Code from the Omarchy menu (Install > AI > CLI), or with: omarchy install ai cli claude",
		Elsewhere: "Install Claude Code as https://code.claude.com/docs/en/setup says",
		Tested:    []string{"2.1.341", "2.1.358"},
	},
	{
		Key: "codex", Name: "Codex", Command: "codex", Usage: "codex", Default: true, Leads: true,
		// The effort of each turn, among those that its model/list names.
		Thinks: Level,
		Start:  func(o provider.Options) (provider.Session, error) { return some(codex.Start(o)) },
		Args: func(c CLI) []string {
			a := codex.CLIArgs(provider.Options{
				Command: c.Command, Resume: c.Resume, Model: c.Model, Mode: c.Mode, Servers: c.Servers, Dir: c.Dir, Projects: c.Projects, Limited: c.Limited,
			})
			if c.Resume == "" && c.Used {
				a = append([]string{"resume", "--last"}, a...)
			}
			// Otherwise the work is done by a server that all Codex windows
			// share. Closing the tile that started it would stop the others,
			// and a server from elsewhere may have an API key.
			return append(a, "--no-daemon")
		},
		Modes: map[provider.Mode][]string{
			provider.Ask:  {"--ask-for-approval", "on-request", "-c", `approvals_reviewer="user"`, "-c", "default_permissions=" + strconv.Quote(codex.AskProfile)},
			provider.Auto: {"--ask-for-approval", "on-request", "-c", `approvals_reviewer="auto_review"`, "-c", "default_permissions=" + strconv.Quote(codex.AutoProfile)},
		},
		AutoMeans: "Codex then changes files in its folder and in /tmp, and runs commands there, without a question or a review. Its own automatic reviewer only decides about steps that need more, such as the network.",
		Has:       func(name string) []string { return []string{"mcp", "get", name, "--json"} },
		SignIn:    codex.SignIn,
		Login:     []string{"login"}, Logout: []string{"logout"}, Status: []string{"login", "status"},
		Gone: "No saved session found",
		APIKeys: []string{"OPENAI_API_KEY", "CODEX_API_KEY", "CODEX_ACCESS_TOKEN",
			"OPENAI_FEDERATION_RULE_ID", "OPENAI_IDENTITY_TOKEN_FILE", "OPENAI_IDENTITY_TOKEN_SOURCE",
			"OPENAI_SPIFFE_AUDIENCE", "OPENAI_SPIFFE_ID"},
		Missing:   "Install Codex from the Omarchy menu (Install > AI > CLI), or with: omarchy install ai cli codex",
		Elsewhere: "Install Codex as https://learn.chatgpt.com/docs/codex/cli says",
		Tested:    []string{"0.175.0", "0.180.0"},
	},
	{
		// People have reported accounts that Google suspended after Antigravity
		// was driven from other programs. The built-in view uses the tool's own
		// "agy acp" and nothing else. There are no commands here that
		// Border-line could run by itself.
		Key: "antigravity", Name: "Antigravity", Command: "agy", Usage: "agy", Default: true,
		Start: func(o provider.Options) (provider.Session, error) {
			return acp.Antigravity(o, o.Copy, config.DataDir(), o.Agreed)
		},
		Locked:   true,
		NoReview: true,
		// Its CLI has --effort, but "agy acp" is not documented to take it. So
		// only a thought_level option of ACP is used, where it offers one.
		Thinks:     Offered,
		SignInHelp: "Sign in in a terminal, with the sign-in kept in a file: AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 agy",
		Args: func(c CLI) []string {
			if c.Used {
				return []string{"--continue"}
			}
			return nil
		},
		// Since 1.5.7 it begins in an automatic mode that asks less, also outside
		// of its folder, unless its settings say something else. Since 1.6.0 its windows
		// can share a server. That would go on after its tile, or end the work of
		// other windows with it.
		// Read in the changelog, the help and the program of 1.6.4. Nobody has
		// tried yet whether it then really asks.
		Told: []string{"--settings", `{"agentMode":""}`, "--no-server"},
		Asks: "is told to ask first",
		// This only writes the settings file Google documents for this, after
		// a yes. It runs nothing.
		Shared: antigravity.Shared,
		// It starts the servers that such a file names at the first prompt.
		Unlimited: []string{".agents", ".agent", "_agents", "_agent", ".gemini"},
		// It then says whether it works, waits or is done. Otherwise it asks the
		// terminal first, and Border-line never answers. "brief" leaves out
		// what it works on.
		Env: []string{"AGY_CLI_OSC7501=on", "AGY_CLI_OSC7501_MESSAGES=brief"},
		// The gateway's address counts too: with it, a company pays. Those from
		// USE_ENTERPRISE on are from Google's documentation and not tried.
		APIKeys: []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_GENAI_USE_ENTERPRISE",
			"AGY_ADC_AUTH", "AGY_LLM_GATEWAY_URL", "AGY_LLM_GATEWAY_API_KEY"},
		// The last two let it do more without a question.
		Inside: []string{"ANTIGRAVITY_AGENT", "ANTIGRAVITY_CONVERSATION_ID", "ANTIGRAVITY_PROJECT_ID", "ANTIGRAVITY_LS_ADDRESS",
			"ANTIGRAVITY_CSRF_TOKEN", "ANTIGRAVITY_PERM_GRANTS", "AGY_CLI_ALLOW_AUTO_AGENT_MODE_WITHOUT_SANDBOX"},
		Missing:   "Install the Antigravity CLI from the Omarchy menu (Install > AI > CLI), or with: omarchy install ai cli agy",
		Elsewhere: "Install the Antigravity CLI as https://antigravity.google/docs/getting-started says",
	},
}

// some keeps a nil session from becoming a non-nil interface.
func some[S provider.Session](s S, err error) (provider.Session, error) {
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Own is the agent for a person who wants it to go by its own settings alone.
func (a Agent) Own() Agent {
	if len(a.Told) > 0 {
		a.Told, a.Asks, a.Unasked = nil, "asks only if its own settings say so", true
	}
	return a
}

// Find returns the agent with this key, or its command's name.
func Find(name string) (Agent, bool) {
	for _, a := range Every() {
		if name == a.Key || name == a.Command {
			return a, true
		}
	}
	return Agent{}, false
}

// Env is the environment for the official tools. The API keys of all agents
// are left out unless keepKeys is set, so nobody is billed by surprise: one
// agent can start the tool of another. removed lists them by name.
func Env(keepKeys bool) (env, removed []string) {
	var keys, inside, more []string
	for _, a := range Every() {
		if !keepKeys {
			keys = append(keys, a.APIKeys...)
		}
		inside, more = append(inside, a.Inside...), append(more, a.Always...)
	}
	env, removed = provider.EnvWithout(keys, inside)
	return append(env, more...), removed
}

// signInFolders are the variables that move a tool's own folder, with the
// sign-in and settings in it, and the folder that the tool takes without one.
var signInFolders = []struct{ name, tool, usual string }{
	{"CLAUDE_CONFIG_DIR", "Claude Code", "~/.claude"},
	{"CODEX_HOME", "Codex", "~/.codex"},
}

// Folders checks the variables that move a tool's sign-in to another folder.
// One that the person set in their shell is passed on, and said, because it
// chooses the account. One that is no full path, or that lies in the project,
// is left out: a project never chooses the sign-in. project is "" for a tool
// that runs without one. said is for the screen, cleaned.
func Folders(env []string, project string) (out, said []string) {
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		i := slices.IndexFunc(signInFolders, func(f struct{ name, tool, usual string }) bool { return f.name == k })
		if i < 0 || v == "" {
			out = append(out, kv)
			continue
		}
		f := signInFolders[i]
		if at, ok := config.ToolFolder(k, project); ok {
			out = append(out, kv)
			said = append(said, fmt.Sprintf("%s uses its sign-in and settings in %s, because %s in your shell names it.", f.tool, textsafe.Line(config.Short(at)), k))
			continue
		}
		said = append(said, fmt.Sprintf("%s in your shell names %s, which is no full path outside the project, so %s doesn't get it and uses %s.", k, textsafe.Line(v), f.tool, f.usual))
	}
	return out, said
}

// looksLikeKey finds the variables that can hold a key or choose an account.
// The tools with AnyKey know the names of hundreds, and new ones all the time.
var looksLikeKey = regexp.MustCompile(`(?:^|_)(?:API_?KEYS?|KEY|KEY_ID|TOKEN|PAT|SECRET|CREDENTIALS(?:_FILE)?|BEARER_TOKEN_BEDROCK)(?:_JSON|_\d+)?$|^AWS_(?:(?:DEFAULT_)?PROFILE|CONFIG_FILE|ROLE_ARN|WEB_IDENTITY_TOKEN_FILE|CONTAINER_CREDENTIALS_(?:FULL|RELATIVE)_URI)$|^(?:GOOGLE_CLOUD|GCP|GCLOUD|VERTEXAI|CLOUDSDK_CORE)_PROJECT$|^(?:GOOGLE|ANTHROPIC)_VERTEX_|^OPENCODE_AUTH_CONTENT$`)

// noKeys look like one, but every shell or desktop has them.
var noKeys = []string{"STARSHIP_SESSION_KEY", "XDG_ACTIVATION_TOKEN"}

// Environ is what this agent's own screen gets of the environment that all tools
// have, and which variables are left out for this one because it would choose
// an account by them. keepKeys is as in Env.
func (a Agent) Environ(env []string, keepKeys bool) (own, removed []string) {
	for _, v := range env {
		name, _, _ := strings.Cut(v, "=")
		if a.AnyKey && !keepKeys && looksLikeKey.MatchString(name) && !slices.Contains(noKeys, name) {
			removed = append(removed, name)
			continue
		}
		own = append(own, v)
	}
	return append(own, a.Env...), removed
}

// Rules are the settings each agent allows.
func Rules() []config.Rule {
	var out []config.Rule
	for _, a := range Every() {
		r := config.Rule{Key: a.Key, Open: a.Default, Default: config.Tool{Command: a.Command, View: "built-in", Mode: "ask"}}
		if a.Start == nil {
			r.CLIOnly = true
			r.Default.View, r.Default.Mode = "cli", ""
		}
		if r.Own = len(a.Told) > 0; r.Own {
			r.Default.Mode = "ask"
		}
		out = append(out, r)
	}
	return out
}

// Install says how to install the tool: from the Omarchy menu where there is
// Omarchy, and otherwise from the tool's own page.
func (a Agent) Install() string {
	if a.Elsewhere == "" || omarchy.Installed() {
		return a.Missing
	}
	return a.Elsewhere
}
