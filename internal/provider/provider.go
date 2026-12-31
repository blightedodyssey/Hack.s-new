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
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
	"github.com/blightedodyssey/hack.s/internal/worktree"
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
	// such as the work of another agent. It goes first and can be empty. A
	// tool that acts on marks in a prompt, such as the name of a file to
	// attach, must not do that for others.
	Send(text, others string) error
	Interrupt() error
	Approve(id string, d Decision) error
	Reply(id string, answers map[string][]string) error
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
		Warning  string // short, from Border-line, stays in view while the details scroll
		Subject  string // the exact command, change or address
		Reason   string
		Diff     string
		Session  string // what AllowSession covers, or "" if not offered
		// OnlyNo is set when the tool said too little to know what a yes would
		// do. Then only no is offered.
		OnlyNo bool
		// Files are set when a yes changes these files and does nothing else:
		// each as the tool names it, in full or from the folder it works in.
		Files []string
		// Writes is set when it is about changing files, whatever else a yes does.
		Writes bool
	}
	// Question asks the person to choose or to type an answer. One without
	// items gets an empty answer at once.
	Question struct {
		ID    string
		Items []QuestionItem
	}
	// Forgot means that a new conversation began in the tool itself, such as
	// after /clear. What was said before is not in it.
	Forgot struct{}
	// Call is the agent using one of Options.Tools. It waits for Caller.Result,
	// or until Closed takes it back.
	Call struct {
		ID, Tool string
		Args     json.RawMessage
	}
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
		Answer  bool
		For     string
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
func (Exited) event()       {}

// Caller is a Session that can offer its agent Options.Tools.
type Caller interface {
	// Result answers a Call.
	Result(id, text string, ok bool) error
}

// Tool is something that Border-line does for an agent, besides what its own
// tool can.
type Tool struct {
	Name, About string
	Schema      json.RawMessage // of the input, as JSON Schema
}

// Offers reports whether one of these tools has this name.
func Offers(tools []Tool, name string) bool {
	return slices.ContainsFunc(tools, func(t Tool) bool { return t.Name == name })
}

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
	// Effort is how much the model thinks, for a tool that can be told. Empty
	// leaves that to the tool and the person's settings. It is one of Efforts,
	// or Ultracode for Claude Code. Only a helper gets one: the person's own
	// tiles go by the person's settings.
	Effort string
	Mode   Mode
	Resume string
	// Latest asks for the newest conversation in Dir when Resume is empty.
	// Adapters that can't look one up start a new one.
	Latest bool
	// Servers are the shared MCP servers that are on in this project. The
	// tool runs them and asks before it uses them.
	Servers []mcp.Server
	// OwnServers are the shared ones that the tool has in its own settings. It
	// is not told of them, but a lock has to let their programs in.
	OwnServers []mcp.Server
	// Limited keeps the tool from everything that the project's own files set
	// up. Otherwise the person has seen it and agreed to it.
	Limited bool
	// Tools are Border-line's own, for the agent to use besides those it has.
	// Only a Caller offers them.
	Tools []Tool
	// Projects are the folders where the person keeps projects. A tool that is
	// told what it may read by itself can read them.
	Projects []string
	// Copy is the copy of the project that Dir is, and Agreed the files in it
	// that set up a tool and that the person said yes to, as toolfiles.Look(Dir)
	// names them. Only a tool that Border-line can't make ask reads them.
	Copy   worktree.Tree
	Agreed []toolfiles.File
}

// Efforts are the levels of thinking that the tools name alike, the least
// first. Ultracode is Claude Code's own: xhigh, and Claude plans a workflow of
// many agents for a task that is worth it.
var Efforts = []string{"minimal", "low", "medium", "high", "xhigh", "max"}

const Ultracode = "ultracode"

// rank is where a level stands in Efforts, or -1 for one that it does not name.
func rank(level string) int {
	level = strings.ToLower(strings.TrimSpace(level))
	if level == Ultracode {
		level = "xhigh"
	}
	return slices.Index(Efforts, level)
}

// Nearest is the one of offered that comes closest to want without going
// above it, as Claude Code does for a model that lacks a level. It is "" when
// all that is offered lies above, or nothing is a known level: the tool then
// keeps its own. offered are a tool's own names for its levels.
func Nearest(want string, offered []string) string {
	w, best, at := rank(want), "", -1
	if w < 0 {
		return ""
	}
	for _, o := range offered {
		if r := rank(o); r <= w && r > at {
			best, at = o, r
		}
	}
	return best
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
