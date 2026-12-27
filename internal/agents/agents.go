// Package agents is the list of agents harness knows. It is the only place
// that ties an agent's name to its adapter, its commands and its rules, so
// adding an agent means adding an entry here. See docs/adding-an-agent.md.
package agents

import (
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/provider/claude"
	"github.com/blightedodyssey/hack.s/internal/provider/codex"
)

// CLI says how the agent's own screen should start.
type CLI struct {
	Resume string // the conversation to open, or ""
	New    string // an id to give a new conversation, if the agent takes one
	Model  string
	Mode   provider.Mode
	Used   bool // the agent's own screen was already used in this folder
}

// Agent describes one official tool.
type Agent struct {
	Key     string // used in settings, file names and commands
	Name    string // shown to the person
	Command string // the official tool

	// Start opens the built-in view. It is nil for an agent that harness must
	// not drive; such an agent only ever runs in its own screen.
	Start func(provider.Options) (provider.Session, error)
	// Args are the arguments for the agent's own screen.
	Args func(CLI) []string
	// NewID makes an id for a new conversation in the agent's own screen, or
	// is nil if the agent does not take one.
	NewID func() string

	// Login, Logout and Status are arguments of the official tool. They are
	// nil when those only exist inside the agent's own screen. Status must
	// end with code 0 when signed in.
	Login, Logout, Status []string

	// Gone is what the tool says when a conversation to resume does not
	// exist, so harness can start a new one instead.
	Gone string
	// Missing tells the person how to install the tool.
	Missing string
	// Usage is Omarchy's name for this agent in its usage records.
	Usage string
}

// All are the agents, in the order they are shown.
var All = []Agent{
	{
		Key: "claude", Name: "Claude", Command: "claude", Usage: "claude",
		Start: func(o provider.Options) (provider.Session, error) { return some(claude.Start(o)) },
		Args: func(c CLI) []string {
			a := claude.CLIArgs(c.Resume, c.Model, c.Mode)
			if c.Resume == "" && c.New != "" {
				a = append(a, "--session-id", c.New)
			}
			return a
		},
		NewID: claude.NewID,
		Login: []string{"auth", "login", "--claudeai"}, Logout: []string{"auth", "logout"}, Status: []string{"auth", "status"},
		Gone:    "No conversation found",
		Missing: "Install Claude Code from the Omarchy menu: Install > AI > CLI.",
	},
	{
		Key: "chatgpt", Name: "ChatGPT", Command: "codex", Usage: "codex",
		Start: func(o provider.Options) (provider.Session, error) { return some(codex.Start(o)) },
		Args: func(c CLI) []string {
			if c.Resume == "" && c.Used {
				return append([]string{"resume", "--last"}, codex.CLIArgs("", c.Model, c.Mode)...)
			}
			return codex.CLIArgs(c.Resume, c.Model, c.Mode)
		},
		Login: []string{"login"}, Logout: []string{"logout"}, Status: []string{"login", "status"},
		Gone:    "No saved session found",
		Missing: "Install Codex from the Omarchy menu: Install > AI > CLI.",
	},
	{
		// Google suspends accounts for driving Antigravity from other
		// programs. So this one has no Start, no commands harness could run
		// by itself, and nothing here may ever send it a prompt.
		Key: "antigravity", Name: "Antigravity", Command: "agy", Usage: "agy",
		Args: func(c CLI) []string {
			if c.Used {
				return []string{"--continue"}
			}
			return nil
		},
		Missing: "Install the Antigravity CLI from the Omarchy menu: Install > AI > CLI.",
	},
}

// some keeps a nil session from becoming a non-nil interface.
func some[S provider.Session](s S, err error) (provider.Session, error) {
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Find returns the agent with this key, or its command's name.
func Find(name string) (Agent, bool) {
	for _, a := range All {
		if name == a.Key || name == a.Command {
			return a, true
		}
	}
	return Agent{}, false
}

// Rules are the settings each agent allows.
func Rules() []config.Rule {
	var out []config.Rule
	for _, a := range All {
		r := config.Rule{Key: a.Key, Default: config.Tool{Command: a.Command, View: "built-in", Mode: "ask"}}
		if a.Start == nil {
			r.CLIOnly = true
			r.Default.View, r.Default.Mode = "cli", ""
		}
		out = append(out, r)
	}
	return out
}
