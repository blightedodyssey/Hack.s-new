// Package claude drives the official Claude Code tool through its own
// line-by-line JSON connection. Claude Code does the signing in, the work and
// the permission checks; this only shows its messages and passes answers on.
//
// claude.go holds the conversation, turns.go what counts as working,
// approvals.go and describe.go the questions, own.go the tools that Border-line
// itself offers, and limits.go the usage.
package claude

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
)

// Session is a running Claude Code conversation.
type Session struct {
	p       *provider.Pipe
	o       provider.Options
	skills  toolfiles.Skills // that there were when it was started
	closing chan struct{}    // closed when the session ends
	close   sync.Once
	checked chan struct{} // closed when "claude auth status" has gone
	listed  chan struct{} // closed when Claude Code knows Border-line's own tools
	once    sync.Once
	later   func(func()) // runs something in a moment

	mu        sync.Mutex
	id        string
	spoken    bool          // the conversation has something in it to resume
	mode      provider.Mode // as shown
	chosen    provider.Mode // by the person
	first     provider.Mode // to ask for once the connection is open, or ""
	open      bool
	switching int // changes of mode that Claude Code has not confirmed yet
	model     string
	names     []string // short names of Claude's own models, such as opus
	cloud     bool     // another company runs the models, see Cloud
	seq       int
	pending   map[string]pending
	calls     map[string]json.RawMessage // uses of Border-line's own tools, with their ids for Claude Code
	halting   atomic.Bool                // the turn that was told to stop still runs
	control   map[string]func(reply)
	windows   map[string]provider.Window

	work  work
	tasks tasks

	// Only the goroutine that reads the messages uses these.
	text    string // id of the message being written
	texts   int
	said    string            // the last message of this turn
	waits   string            // what Claude Code waits for, as last shown
	failure string            // what Claude Code said about a failed request
	servers map[string]string // how each MCP server is
	counts  bool              // this version can say how full the conversation is
	heard   bool              // Claude Code has answered since the tool was started
}

// NewID makes a conversation id (a version 4 UUID).
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Args are the arguments for the built-in view. The mode always starts as
// "default", which asks first, whatever mode the person's own settings name.
// Rules in those settings still count: what they allow runs without a
// question.
func Args(o provider.Options, id string) []string {
	a := []string{
		"--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--permission-prompt-tool", "stdio", "--permission-mode", "default",
	}
	rules := asking(true) // the mode can change while it runs, and these settings can't
	if o.Brief != "" || o.Apart {
		rules["crossSessionInbound"] = "refuse"
	}
	if o.Brief != "" {
		// The person's settings can make every session one of their own agents.
		// That would take the brief, Border-line's tools and the model away.
		rules["agent"], rules["outputStyle"] = "", "default"
	}
	a = append(a, settings(rules, o.Servers)...)
	if o.Alone {
		a = append(a, "--disallowedTools", "SendMessage,ListAgents")
	}
	if o.Brief != "" {
		// Nothing but the tools that read, and Border-line's own. No MCP servers
		// either, because Border-line can't tell what those change.
		a = append(a, "--tools", "Read,Glob,Grep", "--strict-mcp-config", "--disable-slash-commands", "--system-prompt", o.Brief)
	}
	if o.Model != "" {
		a = append(a, "--model", o.Model)
	}
	a = append(a, servers(o.Servers)...)
	a = append(a, limits(o.Limited)...)
	if o.Resume != "" {
		return append(a, "--resume", o.Resume)
	}
	return append(a, "--session-id", id)
}

// limits leaves out all that belongs to the project: its settings with their
// hooks and addresses, its servers, also those of the folders above, its skills
// and helpers. Its CLAUDE.md is left out with them. Claude Code has no option
// that lets only that in.
func limits(on bool) []string {
	if !on {
		return nil
	}
	return []string{"--setting-sources=user"}
}

// CLIArgs are the arguments for Claude Code's own screen.
func CLIArgs(resume, model string, m provider.Mode, shared []mcp.Server, limited bool) []string {
	a := []string{"--permission-mode", "default"}
	if m == provider.Auto {
		a[1] = "auto"
	}
	if model != "" {
		a = append(a, "--model", model)
	}
	a = append(a, settings(asking(m != provider.Auto), shared)...)
	a = append(a, servers(shared)...)
	a = append(a, limits(limited)...)
	if resume != "" {
		a = append(a, "--resume", resume)
	}
	return a
}

// Start runs Claude Code. Whether someone is signed in shows up a moment
// later, as the event Ready or SignedOut.
func Start(o provider.Options) (*Session, error) {
	s := &Session{
		o: o, id: o.Resume, spoken: o.Resume != "", model: o.Model,
		mode: provider.Ask, chosen: provider.Ask,
		pending: map[string]pending{}, calls: map[string]json.RawMessage{}, control: map[string]func(reply){}, windows: map[string]provider.Window{}, servers: map[string]string{},
		closing: make(chan struct{}), checked: make(chan struct{}), listed: make(chan struct{}),
		later: func(f func()) { time.AfterFunc(2*time.Second, f) },
	}
	if s.id == "" {
		s.id = NewID()
	}
	if o.Mode == provider.Auto {
		s.first = provider.Auto
	}
	s.skills = skillsOf(o)
	p, err := provider.StartPipe(o, Args(o, s.id))
	if err != nil {
		return nil, err
	}
	s.p = p
	p.Listen(s.message, s.ended)
	go func() {
		out := signedOut(o, s.closing)
		close(s.checked)
		if out {
			p.Emit(provider.SignedOut{})
			return
		}
		s.initialize()
	}()
	return s, nil
}

// initialize opens the connection. When Claude Code has already ended, the
// event Exited says why, so a failed write is not reported here.
func (s *Session) initialize() {
	open := make(chan struct{})
	hello := map[string]any{"subtype": "initialize"}
	if len(s.o.Tools) > 0 {
		hello["sdkMcpServers"] = []string{server}
	}
	_ = s.ask(hello, func(r reply) {
		if r.Error != "" {
			s.p.Emit(provider.Notice{Text: "Claude Code could not start: " + r.Error, Bad: true})
			return
		}
		var v struct {
			Version string `json:"claude_code_version"`
			Models  []struct {
				Value       string `json:"value"`
				Resolved    string `json:"resolvedModel"`
				DisplayName string `json:"displayName"`
				Description string `json:"description"`
			} `json:"models"`
			Account struct {
				Provider string `json:"apiProvider"`
			} `json:"account"`
		}
		_ = json.Unmarshal(r.Response, &v)
		s.counts = v.Version != ""
		ev := provider.Ready{Model: s.o.Model, Detour: Detour(s.o.Dir, s.o.Env)}
		if d := Cloud(v.Account.Provider); d.To != "" {
			ev.Detour = d
			s.mu.Lock()
			s.cloud = true
			s.mu.Unlock()
		}
		for _, m := range v.Models {
			if claudes(m.Resolved) {
				s.mu.Lock()
				s.names = append(s.names, m.Value)
				s.mu.Unlock()
			}
			ev.Models = append(ev.Models, provider.Model{ID: m.Value, Full: m.Resolved, Name: m.DisplayName, About: m.Description, Default: m.Value == "default"})
		}
		// The answer can come before the mode below was sent. A prompt that is
		// sent at once would then still go by the old one.
		<-open
		// It could also go out before Claude has Border-line's own tools.
		if len(s.o.Tools) > 0 {
			go func() {
				select {
				case <-s.listed:
				case <-s.closing:
				case <-time.After(10 * time.Second):
				}
				s.p.Emit(ev)
			}()
		} else {
			s.p.Emit(ev)
		}
		_ = s.ask(map[string]any{"subtype": "get_usage", "skip_behaviors": true}, func(r reply) {
			if r.Error == "" {
				s.usage(r.Response)
			}
		})
	})
	for {
		s.mu.Lock()
		m := s.first
		s.first, s.open = "", m == ""
		s.mu.Unlock()
		if m == "" {
			close(open)
			return
		}
		_ = s.setMode(m, "")
	}
}

// Events is the stream of events.
func (s *Session) Events() <-chan provider.Event { return s.p.Events() }

// ID is the conversation id once there is something to resume.
func (s *Session) ID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.spoken {
		return ""
	}
	return s.id
}

// Close ends Claude Code.
func (s *Session) Close() {
	s.close.Do(func() { close(s.closing) })
	s.p.Close()
	<-s.checked
}

// reply answers a request that Border-line made.
type reply struct {
	Subtype   string          `json:"subtype"`
	RequestID string          `json:"request_id"`
	Error     string          `json:"error"` // why it was refused, or ""
	Model     string          `json:"model"` // the model still in use, when another was refused
	Response  json.RawMessage `json:"response"`
}

func (s *Session) ask(req map[string]any, then func(reply)) error {
	s.mu.Lock()
	s.seq++
	id := fmt.Sprintf("borderline-%d", s.seq)
	s.control[id] = then
	s.mu.Unlock()
	return s.p.Write(map[string]any{"type": "control_request", "request_id": id, "request": req})
}

func (s *Session) answered(raw json.RawMessage) {
	var r reply
	_ = json.Unmarshal(raw, &r)
	switch {
	case r.Subtype == "success":
		r.Error = ""
	case r.Error == "":
		r.Error = "refused"
	}
	s.mu.Lock()
	then := s.control[r.RequestID]
	delete(s.control, r.RequestID)
	s.mu.Unlock()
	if then != nil {
		then(r)
	}
}

// SetModel changes the model for the next prompt.
func (s *Session) SetModel(m string) error {
	req := map[string]any{"subtype": "set_model"}
	if m != "" {
		req["model"] = m
	}
	return s.ask(req, func(r reply) {
		now := struct {
			Model string `json:"model"`
		}{r.Model}
		if r.Error == "" {
			now.Model = m
			_ = json.Unmarshal(r.Response, &now)
		}
		s.usesModel(now.Model)
		s.mu.Lock()
		ev := provider.ModelChanged{Model: s.model, Answer: true, For: m, Refused: r.Error}
		s.mu.Unlock()
		s.p.Emit(ev)
		s.askContext() // models differ in how much they can hold
	})
}

// usesModel notes which model is in use and reports whether that is new.
func (s *Session) usesModel(m string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m == "" || m == s.model {
		return false
	}
	s.model = m
	return true
}

// modes are Claude Code's own names.
var modes = map[provider.Mode]string{provider.Ask: "default", provider.Auto: "auto"}

// SetMode changes how much Claude Code may do without asking. Before the
// connection is open it replaces the mode to begin with, so the last choice
// counts.
func (s *Session) SetMode(m provider.Mode) error {
	s.mu.Lock()
	if !s.open {
		s.first = m
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	return s.setMode(m, "")
}

// setMode also tells the person something once the mode has changed.
func (s *Session) setMode(m provider.Mode, tell string) error {
	s.mu.Lock()
	s.switching++
	s.mu.Unlock()
	return s.ask(map[string]any{"subtype": "set_permission_mode", "mode": modes[m]}, func(r reply) {
		s.mu.Lock()
		s.switching--
		if r.Error == "" {
			s.mode, s.chosen = m, m
		}
		now := s.mode
		s.mu.Unlock()
		s.p.Emit(provider.ModeChanged{Mode: now, Refused: r.Error})
		if r.Error == "" && tell != "" {
			s.p.Emit(provider.Notice{Text: tell})
		}
	})
}

// checkMode compares the mode Claude Code says it is in with the one the
// person chose, and puts it back when it allows more by itself. Until that is
// confirmed the tile shows auto, because it must never look stricter than
// Claude Code is.
func (s *Session) checkMode(name string) {
	if name == "manual" {
		name = modes[provider.Ask] // its newer name for the same mode
	}
	if name == "" || name == "plan" {
		return // a plan changes nothing, and ends in the mode it began in
	}
	s.mu.Lock()
	if s.switching > 0 {
		s.mu.Unlock()
		return
	}
	shown, chosen, now := s.mode, s.chosen, provider.Auto
	if name == modes[provider.Ask] {
		now = provider.Ask
	}
	s.mode = now
	if now == provider.Ask {
		s.chosen = now // never undone, that would allow more
	}
	s.mu.Unlock()
	if now != shown {
		s.p.Emit(provider.ModeChanged{Mode: now})
	}
	switch {
	case name == modes[chosen]:
	case now == provider.Ask:
		s.p.Emit(provider.Notice{Text: "Claude Code left auto mode by itself. It asks first again."})
	default:
		_ = s.setMode(chosen, "Claude Code had switched to its "+name+" mode by itself. It is back in the mode you chose.")
	}
}

type block struct {
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Text    string          `json:"text"`
	Input   json.RawMessage `json:"input"`
	ToolUse string          `json:"tool_use_id"`
	IsError bool            `json:"is_error"`
	Content json.RawMessage `json:"content"`
}

func (s *Session) message(raw json.RawMessage) {
	var m struct {
		Type      string          `json:"type"`
		Subtype   string          `json:"subtype"`
		Parent    string          `json:"parent_tool_use_id"`
		RequestID string          `json:"request_id"`
		Error     string          `json:"error"`
		Request   json.RawMessage `json:"request"`
		Response  json.RawMessage `json:"response"`
		Event     json.RawMessage `json:"event"`
		Message   json.RawMessage `json:"message"`
		Rate      json.RawMessage `json:"rate_limit_info"`
		Result    struct {
			Status string `json:"status"`
			Task   string `json:"backgroundTaskId"`
		} `json:"tool_use_result"`
	}
	_ = json.Unmarshal(raw, &m) // wrong or missing parts stay empty
	switch m.Type {
	case "system":
		s.system(m.Subtype, raw)
	case "stream_event":
		if m.Parent == "" {
			s.status("")
			s.stream(m.Event)
		}
	case "assistant":
		s.assistant(m.Message, m.Parent != "", m.Error)
	case "user":
		s.results(m.Message, m.Result.Status == "async_launched" || m.Result.Task != "")
	case "conversation_reset": // the person typed /clear
		s.p.Emit(provider.Forgot{})
	case "result":
		s.status("")
		s.result(raw)
	case "rate_limit_event":
		s.usage(m.Rate)
	case "control_request":
		s.request(m.RequestID, m.Request)
	case "control_cancel_request":
		_, asked := s.take(m.RequestID, true)
		if _, called := s.called(m.RequestID); asked || called {
			s.p.Emit(provider.Closed{ID: m.RequestID})
		}
	case "control_response":
		s.answered(m.Response)
	}
}

func (s *Session) system(sub string, raw json.RawMessage) {
	var v struct {
		SessionID string `json:"session_id"`
		Model     string `json:"model"`
		Mode      string `json:"permissionMode"`
		Status    string `json:"status"`
		Compact   string `json:"compact_error"`
		Level     string `json:"level"`
		Content   string `json:"content"`
		Servers   []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"mcp_servers"`
		Tools []string `json:"tools"`
	}
	_ = json.Unmarshal(raw, &v)
	switch sub {
	case "init":
		// A turn begins. Claude Code saves the prompt a tenth of a second
		// later, and from then on it can be opened with this id.
		if v.SessionID != "" {
			s.mu.Lock()
			s.id, s.spoken = v.SessionID, true
			s.mu.Unlock()
		}
		if s.usesModel(v.Model) {
			s.p.Emit(provider.ModelChanged{Model: v.Model, Foreign: !s.knows(v.Model)})
		}
		s.checkMode(v.Mode)
		s.began()
		if !s.knows(v.Model) {
			s.p.Emit(provider.Notice{Once: true, Text: "The model that answers here is “" + v.Model + "”, which is not one of Claude's own. " +
				"Your settings for Claude Code may name it (model or ANTHROPIC_MODEL). " +
				"Such a model may not do what Border-line tells it, or not get Border-line's tools."})
		}
		s.equipped(v.Tools)
		without := map[string][]string{}
		for _, m := range v.Servers { // said again with every turn
			if m.Name != server && s.servers[m.Name] != m.Status { // equipped looks after Border-line's own
				without[m.Status] = append(without[m.Status], strings.TrimPrefix(m.Name, "claude.ai "))
			}
			s.servers[m.Name] = m.Status
		}
		// Somebody with many servers must not begin with a page about them.
		for _, w := range []struct{ status, why, help string }{
			{"needs-auth", "need a sign-in", " To sign in, type /mcp in its own CLI."},
			{"failed", "did not start", ""},
		} {
			if names := without[w.status]; len(names) > 0 {
				s.p.Emit(provider.Notice{Text: "Claude Code goes on without MCP servers that " + w.why + ": " + strings.Join(names, ", ") + "." + w.help, Once: true})
			}
		}
	case "status":
		s.checkMode(v.Mode)
		if v.Status == "compacting" {
			s.status("Claude Code is shortening the conversation to make room")
		} else {
			s.status("")
		}
		if v.Compact != "" {
			s.p.Emit(provider.Notice{Text: "Claude Code could not shorten the conversation: " + v.Compact, Bad: true})
		}
	case "compact_boundary":
		s.p.Emit(provider.Notice{Text: "Claude Code shortened the earlier conversation to make room."})
		s.askContext()
	case "api_retry":
		s.status(retry(raw))
	case "background_tasks_changed":
		s.goesOn(raw)
	case "informational": // such as why a hook held a prompt back
		if v.Level != "info" && v.Content != "" { // those are only for its own transcript
			s.p.Emit(provider.Notice{Text: v.Content})
		}
	}
}

// equipped looks, as a turn begins, if Claude has what an agent that hands
// out work needs. A model that lacks the tools would only talk about it.
func (s *Session) equipped(tools []string) {
	if tools == nil {
		return
	}
	for _, t := range s.o.Tools {
		if !slices.Contains(tools, "mcp__"+server+"__"+t.Name) {
			s.p.Emit(provider.Lacks{Why: "A rule in your own settings for Claude Code may forbid them: look for mcp__ under permissions, deny."})
			return
		}
	}
}

// knows reports whether a model is one of Claude's own, going by its name. The
// other companies that run them have names of their own for that.
func (s *Session) knows(model string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return model == "" || s.cloud || claudes(model) || slices.Contains(s.names, model)
}

func claudes(model string) bool { return strings.Contains(strings.ToLower(model), "claude") }

// status shows what Claude Code waits for. Any sign of work clears it.
func (s *Session) status(text string) {
	if text != s.waits {
		s.waits = text
		s.p.Emit(provider.Status{Text: text})
	}
}

// retry says why Claude Code has to send a request again. It can go on doing
// that for minutes, and until a usage limit resets for hours.
func retry(raw json.RawMessage) string {
	var v struct {
		Attempt int    `json:"attempt"`
		Max     int    `json:"max_retries"`
		Code    *int   `json:"error_status"` // null when no answer came
		Error   string `json:"error"`
		Limit   *struct {
			Resets json.RawMessage `json:"resets_at"`
		} `json:"usage_limit"`
	}
	_ = json.Unmarshal(raw, &v)
	if v.Limit != nil {
		text := "Your usage limit is reached, waiting for it to reset"
		if at := parseTime(v.Limit.Resets); !at.IsZero() {
			text += at.Local().Format(" on Mon at 15:04")
		}
		return text
	}
	why := "Claude's server reports a problem"
	switch {
	case v.Error == "overloaded":
		why = "Claude is overloaded"
	case v.Error == "rate_limit":
		why = "Claude gets too many requests at once"
	case v.Error == "authentication_failed":
		why = "Claude does not accept the sign-in"
	case v.Code == nil:
		why = "Claude does not answer"
	}
	return fmt.Sprintf("%s, trying again (%d of %d)", why, v.Attempt, v.Max)
}

func (s *Session) stream(raw json.RawMessage) {
	var e struct {
		Type  string `json:"type"`
		Block block  `json:"content_block"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return
	}
	switch {
	case e.Type == "content_block_start" && e.Block.Type == "text":
		s.newText()
	case e.Type == "content_block_delta" && e.Delta.Type == "text_delta" && e.Delta.Text != "":
		if s.text == "" {
			s.newText()
		}
		s.p.Emit(provider.Text{ID: s.text, Delta: e.Delta.Text})
	case e.Type == "message_stop":
		s.heard = true
		s.askContext()
	}
}

func (s *Session) newText() {
	s.texts++
	s.text = fmt.Sprintf("text-%d", s.texts)
}

func (s *Session) assistant(raw json.RawMessage, nested bool, fail string) {
	var m struct {
		Content []block `json:"content"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	if fail != "" && !nested {
		// Not Claude Code's words but why a request failed. The end of the turn
		// says it too.
		s.failure = ""
		for _, b := range m.Content {
			s.failure += b.Text
		}
		if fail == "authentication_failed" || fail == "oauth_org_not_allowed" {
			s.p.Emit(provider.SignedOut{Reason: s.failure})
		}
		return
	}
	s.mu.Lock()
	s.spoken = s.spoken || len(m.Content) > 0
	s.mu.Unlock()
	for _, b := range m.Content {
		switch b.Type {
		case "text":
			if nested || strings.TrimSpace(b.Text) == "" {
				continue
			}
			if s.text == "" {
				s.newText()
			}
			s.p.Emit(provider.TextDone{ID: s.text, Text: b.Text})
			s.text, s.said = "", b.Text
		case "tool_use":
			if b.Name == "AskUserQuestion" {
				continue
			}
			title, diff := Describe(b.Name, b.Input)
			own := ""
			if name, ok := strings.CutPrefix(b.Name, "mcp__"+server+"__"); ok {
				if t := provider.Titled(s.o.Tools, name, b.Input); t != "" {
					own, title = name, t
				}
			}
			s.p.Emit(provider.ToolStarted{ID: b.ID, Title: title, Diff: diff, Nested: nested, Own: own})
		}
	}
}

// results shows what steps have led to. What Claude Code says about a step
// that goes on in the background is a note for Claude Code, not for the person.
func (s *Session) results(raw json.RawMessage, goesOn bool) {
	var m struct {
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	var blocks []block
	if json.Unmarshal(m.Content, &blocks) != nil {
		return
	}
	for _, b := range blocks {
		if b.Type == "tool_result" {
			out := contentText(b.Content)
			if goesOn {
				out = "It goes on in the background."
			}
			s.p.Emit(provider.ToolDone{ID: b.ToolUse, OK: !b.IsError, Output: out})
		}
	}
}

func contentText(raw json.RawMessage) string {
	var str string
	if json.Unmarshal(raw, &str) == nil {
		return str
	}
	var parts []block
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var out []string
	for _, p := range parts {
		switch p.Type {
		case "text":
			out = append(out, p.Text)
		case "image":
			out = append(out, "[picture]")
		}
	}
	return strings.Join(out, "\n")
}
