// Package provider is what the built-in view knows about an agent: a common
// set of events coming out of it and a small set of things to ask of it. Each
// official tool has an adapter behind this.
//
// The adapters start the official tools and talk to them over their own
// documented connections. They never read, copy or store a sign-in token.
package provider

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/blightedodyssey/hack.s/internal/mcp"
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
	// Send gives the agent a prompt. others is what the person did not write,
	// such as the report of another agent. It goes first and can be empty. A
	// tool that acts on marks in a prompt, such as the name of a file to
	// attach, must not do that for others.
	Send(text, others string) error
	Interrupt() error
	Approve(id string, d Decision) error
	Reply(id string, answers map[string][]string) error
	// Result answers a Call.
	Result(id, text string, ok bool) error
	SetModel(model string) error
	SetMode(m Mode) error
	// ID is what the tool needs to resume this conversation, or "" while
	// there is nothing to resume. It holds only letters, digits, - and _, and
	// does not begin with -, because the tool can get it as an argument. A
	// saved session drops any other, see session.Resumable.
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
		Detour Detour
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
	// Behind lists what goes on although no turn runs: commands and helpers in
	// the background. It takes the place of the list before it.
	Behind struct{ Tasks []Task }
	// Task is one of them: a few words, and the id of its step if it has one.
	Task struct{ Step, What string }
	// Renew asks for a new start of the tool with the same conversation,
	// because only that does what the person just chose. During a turn it
	// counts from the end of the turn.
	Renew struct{ Why string }
	// Text adds to the message with this id.
	Text struct{ ID, Delta string }
	// TextDone gives the whole message with this id. Without a text there is no
	// such message after all.
	TextDone struct{ ID, Text string }
	// ToolStarted is a step such as reading a file or running a command.
	ToolStarted struct {
		ID, Title string
		Diff      string // unified-style lines, for file changes
		Nested    bool   // done by a helper agent
		Own       string // which of Border-line's own tools it uses, if it does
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
	// Question asks the person to choose or to type an answer. One without
	// items gets an empty answer at once.
	Question struct {
		ID    string
		Items []QuestionItem
	}
	// Call is the agent using one of Border-line's own tools. It waits for
	// Session.Result, or until Closed takes it back.
	Call struct {
		ID, Tool string
		Args     json.RawMessage
	}
	// Forgot means that a new conversation began in the tool itself, such as
	// after /clear. What was said before is not in it.
	Forgot struct{}
	// Lost means that the tool could not open the conversation it was asked to
	// resume, and began a new one. It comes before Ready.
	Lost struct{ Why string }
	// Closed means an approval, a question or a call no longer needs an answer.
	Closed struct{ ID string }
	// Limits reports how much of the plan is used.
	Limits struct{ Windows []Window }
	// Context reports how full the conversation is, from 0 to 1. The tools
	// shorten it by themselves when it gets full, and lose details by that.
	Context struct{ Used float64 }
	// Notice is a message from the tool itself.
	Notice struct {
		Text string
		Bad  bool
		// Once is set for what the tool says at every start, such as about its
		// own settings.
		Once bool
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
	// ModelChanged says which model is in use. When it answers a SetModel, For is what
	// was asked for, and Refused is why it was refused.
	ModelChanged struct {
		Model   string
		Foreign bool // not a model of the company that makes the tool
		Answer  bool
		For     string
		Refused string
	}
	// Lacks says that the tool did not give the agent all of Options.Tools,
	// and what may be the reason. It comes with every turn it is true for.
	Lacks struct{ Why string }
	// Exited means the tool ended.
	Exited struct{ Err string }
)

// Detour is where a tool sends its requests when that is not the company that
// makes it, and which setting says so. Then the model that answers can be any,
// and the person's plan may have no part in it.
type Detour struct{ To, From string }

// Model is a model the tool offers.
type Model struct {
	ID, Name, About string
	Full            string // the exact model a short ID stands for, if the tool says
	Default         bool   // the tool uses it when nobody chooses one
}

// QuestionItem is one question with its choices.
type QuestionItem struct {
	ID, Header, Text string
	Options          []Option
	Many, Secret     bool
}

// Option is a choice.
type Option struct {
	Label, About string
	Preview      string // what it would look like, over several lines
}

// Window is one usage limit.
type Window struct {
	Name   string  // "5h", "7d", see Span
	Used   float64 // 0 to 1
	Resets time.Time
}

// Span names a limit by its length in minutes.
func Span(mins float64) string {
	h := int(math.Round(mins / 60))
	if h >= 24 {
		return fmt.Sprintf("%dd", int(math.Round(float64(h)/24)))
	}
	return fmt.Sprintf("%dh", max(1, h))
}

func (Ready) event()        {}
func (Forgot) event()       {}
func (Lost) event()         {}
func (SignedOut) event()    {}
func (TurnStarted) event()  {}
func (TurnEnded) event()    {}
func (Behind) event()       {}
func (Renew) event()        {}
func (Text) event()         {}
func (TextDone) event()     {}
func (ToolStarted) event()  {}
func (ToolOutput) event()   {}
func (ToolDone) event()     {}
func (Approval) event()     {}
func (Question) event()     {}
func (Call) event()         {}
func (Closed) event()       {}
func (Limits) event()       {}
func (Context) event()      {}
func (Notice) event()       {}
func (Status) event()       {}
func (ModeChanged) event()  {}
func (ModelChanged) event() {}
func (Lacks) event()        {}
func (Exited) event()       {}

// ErrGone is returned when the tool has already ended.
var ErrGone = errors.New("the tool is not running")

// ErrStale is returned when an approval is no longer waiting for an answer.
var ErrStale = errors.New("this question was already answered or withdrawn")

// ErrSignedOut is returned when the person has to sign in first.
var ErrSignedOut = errors.New("signed out")

// NoForm is what to say when an MCP server wanted something from the person
// that Border-line has no place for: values in a form, or a visit to an
// address.
func NoForm(server, message, url string) string {
	what := "asked for details in a form"
	if url != "" {
		what = "asked you to open " + url
	}
	if message != "" {
		message = " It said: " + message
	}
	return "The MCP server " + server + " " + what + "." + message + "\nBorder-line can't do that, so it said no. Switch this tile to its own CLI for it."
}

// NotShown is what to say when a tool asked for something that Border-line does
// not know.
func NotShown(tool, what string) string {
	return tool + " asked for something that Border-line can't show (" + what + "), so it was told no. Switch this tile to its own CLI for that."
}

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
	// Servers are the shared MCP servers that are on in this project. The
	// tool runs them and asks before it uses them.
	Servers []mcp.Server
	// Limited keeps the tool from everything that the project's own files set
	// up. Otherwise the person has seen it and agreed to it.
	Limited bool
	// Tools are Border-line's own, for the agent to use besides those it has.
	Tools []Tool
	// Brief is for an agent that only plans. It takes the place of the tool's
	// own instructions. Such an agent can read files and use Tools. The
	// adapter refuses everything that would change a file or run a command
	// outside a sandbox that only reads, without asking the person.
	Brief string
	// Apart is for an agent in a window with an orchestrator. Agents work
	// together there through Tools, where the person sees it. So no other
	// session of the same tool may write to this one, wherever that runs.
	Apart bool
	// Alone is for one that another agent gave its task: it can't write to
	// other sessions either.
	Alone bool
	// Projects are the folders where the person keeps projects. A tool that is
	// told what it may read by itself can read them.
	Projects []string
}

// Tool is something Border-line does for an agent.
type Tool struct {
	Name, About string
	Schema      json.RawMessage // of the input, as JSON Schema
	// Title words a use of it for the log. Without it, that is its name.
	Title func(args json.RawMessage) string
}

// Titled words the use of one of these tools, or returns "" for any other.
func Titled(tools []Tool, name string, args json.RawMessage) string {
	for _, t := range tools {
		if t.Name == name && t.Title != nil {
			return t.Title(args)
		} else if t.Name == name {
			return name
		}
	}
	return ""
}

// outer describes the terminal Border-line itself runs in. A tile is another
// one.
func outer(k string) bool {
	switch k {
	case "TMUX", "TMUX_PANE", "STY", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "WINDOWID", "COLUMNS", "LINES", "OSC7577_TOKEN":
		return true
	}
	for _, p := range []string{"ALACRITTY_", "KITTY_", "GHOSTTY_", "WEZTERM_", "VTE_"} {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return false
}

// EnvWithout is the environment for an official tool, without the variables
// named in keys and in others. removed lists the keys that were set, by name
// only. Use agents.Env, which knows the variables of every agent.
func EnvWithout(keys, others []string) (env, removed []string) {
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case slices.Contains(keys, k):
			removed = append(removed, k)
		case slices.Contains(others, k), outer(k), k == "TERM", k == "COLORTERM":
		default:
			env = append(env, kv)
		}
	}
	return append(env, "TERM=xterm-256color", "COLORTERM=truecolor"), removed
}
