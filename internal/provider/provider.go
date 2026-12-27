// Package provider is what the built-in view knows about an agent: a common
// set of events coming out of it and a small set of things to ask of it. Each
// official tool has an adapter behind this.
//
// The adapters start the official tools and talk to them over their own
// documented connections. They never read, copy or store a sign-in token.
package provider

import (
	"errors"
	"os"
	"strings"
	"time"
)

// Mode is how much the agent may do without asking.
type Mode string

const (
	// Ask asks before anything that is not plainly read-only.
	Ask Mode = "ask"
	// Auto lets the provider's own reviewer approve or refuse each step.
	Auto Mode = "auto"
)

// Decision answers an approval.
type Decision int

const (
	Deny Decision = iota
	Allow
	AllowSession // and do not ask again for this in this session
)

// Session is a conversation with one agent.
type Session interface {
	// Events closes when the tool has ended.
	Events() <-chan Event
	Send(text string) error
	Interrupt() error
	Approve(id string, d Decision) error
	Reply(id string, answers map[string][]string) error
	SetModel(model string) error
	SetMode(m Mode) error
	// ID is what the tool needs to resume this conversation, or "" while
	// there is nothing to resume.
	ID() string
	Close()
}

// Event is something the agent did.
type Event interface{ event() }

type (
	// Ready means the tool is running and can take a prompt.
	Ready struct {
		Models []Model
		Model  string
		Plan   string // such as "Max" or "Plus", if the tool says
	}
	// SignedOut means the person has to sign in first.
	SignedOut struct{ Reason string }
	// TurnStarted means the agent began working.
	TurnStarted struct{}
	// TurnEnded means the agent stopped working.
	TurnEnded struct {
		Interrupted bool
		Err         string
	}
	// Text adds to the message with this id.
	Text struct{ ID, Delta string }
	// TextDone gives the whole message with this id.
	TextDone struct{ ID, Text string }
	// ToolStarted is a step such as reading a file or running a command.
	ToolStarted struct {
		ID, Title string
		Diff      string // unified-style lines, for file changes
		Nested    bool   // done by a helper agent
	}
	// ToolOutput adds to a step's output.
	ToolOutput struct{ ID, Delta string }
	// ToolDone ends a step.
	ToolDone struct {
		ID     string
		OK     bool
		Output string
		Diff   string
	}
	// Approval asks the person for permission.
	Approval struct {
		ID       string
		Question string // "Run this command?"
		Subject  string // the exact command, change or address
		Reason   string
		Diff     string
		Session  string // what AllowSession covers, or "" if not offered
		// OnlyNo is set when the tool said too little to know what a yes would
		// do. Then only no is offered.
		OnlyNo bool
	}
	// Question asks the person to choose or to type an answer.
	Question struct {
		ID    string
		Items []QuestionItem
	}
	// Closed means an approval or question no longer needs an answer.
	Closed struct{ ID string }
	// Limits reports how much of the plan is used.
	Limits struct{ Windows []Window }
	// Notice is a message from the tool itself.
	Notice struct {
		Text string
		Bad  bool
	}
	// Status is what the tool waits for right now, such as a busy server. It
	// is shown next to the time and replaced by whatever comes next. Empty
	// clears it.
	Status struct{ Text string }
	// ModeChanged confirms the mode, or says why it was refused.
	ModeChanged struct {
		Mode    Mode
		Refused string
	}
	// ModelChanged says which model is in use, and why another was refused.
	ModelChanged struct {
		Model   string
		Refused string
	}
	// Exited means the tool ended.
	Exited struct{ Err string }
)

// Model is a model the tool offers.
type Model struct {
	ID, Name, About string
	Full            string // the exact model a short ID stands for, if the tool says
}

// QuestionItem is one question with its choices.
type QuestionItem struct {
	ID, Header, Text string
	Options          []Option
	Many, Secret     bool
}

// Option is a choice.
type Option struct{ Label, About string }

// Window is one usage limit.
type Window struct {
	Name   string  // "5h", "7d"
	Used   float64 // 0 to 1
	Resets time.Time
}

func (Ready) event()        {}
func (SignedOut) event()    {}
func (TurnStarted) event()  {}
func (TurnEnded) event()    {}
func (Text) event()         {}
func (TextDone) event()     {}
func (ToolStarted) event()  {}
func (ToolOutput) event()   {}
func (ToolDone) event()     {}
func (Approval) event()     {}
func (Question) event()     {}
func (Closed) event()       {}
func (Limits) event()       {}
func (Notice) event()       {}
func (Status) event()       {}
func (ModeChanged) event()  {}
func (ModelChanged) event() {}
func (Exited) event()       {}

// ErrGone is returned when the tool has already ended.
var ErrGone = errors.New("the tool is not running")

// ErrStale is returned when an approval is no longer waiting for an answer.
var ErrStale = errors.New("this question was already answered or withdrawn")

// ErrSignedOut is returned when the person has to sign in first.
var ErrSignedOut = errors.New("signed out")

// Options start a session.
type Options struct {
	Command string // name or path of the official tool
	Dir     string
	Env     []string
	Model   string
	Mode    Mode
	Resume  string
	// Latest asks for the newest conversation in Dir when Resume is empty.
	// Adapters that can't look one up start a new one.
	Latest bool
}

// apiKeys would make a tool bill an API account instead of using the plan the
// person signed in with, or send its traffic somewhere else.
var apiKeys = map[string]bool{
	"ANTHROPIC_API_KEY": true, "ANTHROPIC_AUTH_TOKEN": true, "CLAUDE_CODE_OAUTH_TOKEN": true,
	"CLAUDE_CODE_USE_BEDROCK": true, "CLAUDE_CODE_USE_VERTEX": true, "CLAUDE_CODE_USE_FOUNDRY": true,
	"OPENAI_API_KEY": true, "CODEX_API_KEY": true, "CODEX_ACCESS_TOKEN": true,
	"GEMINI_API_KEY": true, "GOOGLE_API_KEY": true, "GOOGLE_GENAI_USE_VERTEXAI": true,
}

// outer describes the terminal harness itself runs in, or an agent it was
// started from. Neither is true for a tool inside a tile.
func outer(k string) bool {
	switch k {
	case "TMUX", "TMUX_PANE", "STY", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "WINDOWID", "COLUMNS", "LINES",
		"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SSE_PORT", "OSC7577_TOKEN":
		return true
	}
	for _, p := range []string{"ALACRITTY_", "KITTY_", "GHOSTTY_", "WEZTERM_", "VTE_"} {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return false
}

// Env is the environment for an official tool. API keys are left out unless
// keepKeys is set, so nobody is billed by surprise. removed lists the keys
// that were left out, by name only.
func Env(keepKeys bool) (env, removed []string) {
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case !keepKeys && apiKeys[k]:
			removed = append(removed, k)
		case outer(k), k == "TERM", k == "COLORTERM":
		default:
			env = append(env, kv)
		}
	}
	return append(env, "TERM=xterm-256color", "COLORTERM=truecolor"), removed
}
