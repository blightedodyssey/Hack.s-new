// Package claude drives the official Claude Code tool through its own
// line-by-line JSON connection. Claude Code does the signing in, the work and
// the permission checks; this only shows its messages and passes answers on.
package claude

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// Session is a running Claude Code conversation.
type Session struct {
	p *provider.Pipe
	o provider.Options

	mu       sync.Mutex
	id       string
	spoken   bool // the conversation has something in it to resume
	mode     provider.Mode
	model    string
	seq      int
	pending  map[string]pending
	control  map[string]func(json.RawMessage, string)
	windows  map[string]provider.Window
	text     string // id of the message being written
	texts    int
	busy     bool
	stopping bool
}

type pending struct {
	tool  string
	input json.RawMessage
	perms json.RawMessage
}

// NewID makes a conversation id (a version 4 UUID).
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Args are the arguments for the built-in view. The mode always starts as
// "default", whatever the person's own settings say, so that harness never
// runs in a looser mode than it shows.
func Args(o provider.Options, id string) []string {
	a := []string{
		"--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--permission-prompt-tool", "stdio", "--permission-mode", "default",
	}
	if o.Model != "" {
		a = append(a, "--model", o.Model)
	}
	if o.Resume != "" {
		return append(a, "--resume", o.Resume)
	}
	return append(a, "--session-id", id)
}

// CLIArgs are the arguments for Claude Code's own screen.
func CLIArgs(resume, model string, m provider.Mode) []string {
	a := []string{"--permission-mode", "default"}
	if m == provider.Auto {
		a[1] = "auto"
	}
	if model != "" {
		a = append(a, "--model", model)
	}
	if resume != "" {
		a = append(a, "--resume", resume)
	}
	return a
}

// Start runs Claude Code.
func Start(o provider.Options) (*Session, error) {
	if out, err := signedOut(o); out {
		return nil, err
	}
	s := &Session{
		o: o, id: o.Resume, spoken: o.Resume != "", mode: provider.Ask, model: o.Model,
		pending: map[string]pending{}, control: map[string]func(json.RawMessage, string){}, windows: map[string]provider.Window{},
	}
	if s.id == "" {
		s.id = NewID()
	}
	ready := make(chan struct{})
	p, err := provider.StartPipe(o, Args(o, s.id), func(m json.RawMessage) { <-ready; s.message(m) }, func(e string) { <-ready; s.ended(e) })
	if err != nil {
		return nil, err
	}
	s.p = p
	close(ready)
	err = s.ask(map[string]any{"subtype": "initialize"}, func(r json.RawMessage, e string) {
		if e != "" {
			p.Emit(provider.Notice{Text: "Claude Code could not start: " + e, Bad: true})
			return
		}
		var v struct {
			Models []struct {
				Value       string `json:"value"`
				Resolved    string `json:"resolvedModel"`
				DisplayName string `json:"displayName"`
				Description string `json:"description"`
			} `json:"models"`
			Account struct {
				SubscriptionType string `json:"subscriptionType"`
			} `json:"account"`
		}
		_ = json.Unmarshal(r, &v)
		ev := provider.Ready{Model: o.Model, Plan: v.Account.SubscriptionType}
		for _, m := range v.Models {
			ev.Models = append(ev.Models, provider.Model{ID: m.Value, Full: m.Resolved, Name: m.DisplayName, About: m.Description})
		}
		p.Emit(ev)
		_ = s.ask(map[string]any{"subtype": "get_usage", "skip_behaviors": true}, func(r json.RawMessage, e string) {
			if e == "" {
				s.usage(r)
			}
		})
	})
	if err == nil && o.Mode == provider.Auto {
		err = s.SetMode(provider.Auto)
	}
	return s, err
}

// signedOut asks Claude Code whether someone is signed in. The JSON connection
// itself only finds out when the first prompt fails.
func signedOut(o provider.Options) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, o.Command, "auth", "status")
	cmd.Dir, cmd.Env = o.Dir, o.Env
	err := cmd.Run()
	var code *exec.ExitError
	if errors.As(err, &code) && code.ExitCode() == 1 {
		return true, provider.ErrSignedOut
	}
	return false, nil // anything else shows up when it starts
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
func (s *Session) Close() { s.p.Close() }

func (s *Session) ask(req map[string]any, then func(json.RawMessage, string)) error {
	s.mu.Lock()
	s.seq++
	id := fmt.Sprintf("harness-%d", s.seq)
	if then != nil {
		s.control[id] = then
	}
	s.mu.Unlock()
	return s.p.Write(map[string]any{"type": "control_request", "request_id": id, "request": req})
}

// Send gives Claude a prompt.
func (s *Session) Send(text string) error {
	s.mu.Lock()
	s.busy, s.stopping = true, false
	s.mu.Unlock()
	s.p.Emit(provider.TurnStarted{})
	err := s.p.Write(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": text}})
	if err != nil {
		s.finish(false, err.Error())
	}
	return err
}

// Interrupt stops the current work.
func (s *Session) Interrupt() error {
	s.mu.Lock()
	s.stopping = s.busy
	s.mu.Unlock()
	return s.ask(map[string]any{"subtype": "interrupt"}, nil)
}

// SetModel changes the model for the next prompt.
func (s *Session) SetModel(m string) error {
	req := map[string]any{"subtype": "set_model"}
	if m != "" {
		req["model"] = m
	}
	return s.ask(req, func(_ json.RawMessage, e string) {
		if e != "" {
			s.p.Emit(provider.Notice{Text: "Claude Code did not change the model: " + e, Bad: true})
		}
	})
}

// SetMode changes how much Claude may do without asking.
func (s *Session) SetMode(m provider.Mode) error {
	name := "default"
	if m == provider.Auto {
		name = "auto"
	}
	return s.ask(map[string]any{"subtype": "set_permission_mode", "mode": name}, func(_ json.RawMessage, e string) {
		if e != "" {
			s.p.Emit(provider.ModeChanged{Mode: s.currentMode(), Refused: e})
			return
		}
		s.mu.Lock()
		s.mode = m
		s.mu.Unlock()
		s.p.Emit(provider.ModeChanged{Mode: m})
	})
}

func (s *Session) currentMode() provider.Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
}

func (s *Session) take(id string) (pending, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pending[id]
	delete(s.pending, id)
	return p, ok
}

func (s *Session) respond(id string, body map[string]any) error {
	return s.p.Write(map[string]any{"type": "control_response", "response": map[string]any{
		"subtype": "success", "request_id": id, "response": body,
	}})
}

// Approve answers a permission request.
func (s *Session) Approve(id string, d provider.Decision) error {
	p, ok := s.take(id)
	if !ok {
		return provider.ErrStale
	}
	if d == provider.Deny {
		return s.respond(id, map[string]any{"behavior": "deny", "message": "The person said no to this. Do not try it another way. Ask them what they would like instead."})
	}
	body := map[string]any{"behavior": "allow", "updatedInput": p.input}
	if d == provider.AllowSession && len(p.perms) > 0 {
		body["updatedPermissions"] = p.perms
	}
	return s.respond(id, body)
}

// Reply answers a question Claude asked.
func (s *Session) Reply(id string, answers map[string][]string) error {
	p, ok := s.take(id)
	if !ok {
		return provider.ErrStale
	}
	var input map[string]any
	if err := json.Unmarshal(p.input, &input); err != nil {
		return err
	}
	out := map[string]string{}
	for q, a := range answers {
		out[q] = strings.Join(a, ", ")
	}
	input["answers"] = out
	return s.respond(id, map[string]any{"behavior": "allow", "updatedInput": input})
}

func (s *Session) ended(e string) {
	s.mu.Lock()
	busy := s.busy
	s.mu.Unlock()
	if busy {
		s.finish(false, "Claude Code stopped")
	}
	s.p.Emit(provider.Exited{Err: e})
}

func (s *Session) finish(interrupted bool, e string) {
	s.mu.Lock()
	if !s.busy {
		s.mu.Unlock()
		return
	}
	s.busy, s.stopping, s.text = false, false, ""
	s.mu.Unlock()
	s.p.Emit(provider.TurnEnded{Interrupted: interrupted, Err: e})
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
		SessionID string          `json:"session_id"`
		Parent    string          `json:"parent_tool_use_id"`
		RequestID string          `json:"request_id"`
		Error     string          `json:"error"`
		Request   json.RawMessage `json:"request"`
		Response  json.RawMessage `json:"response"`
		Event     json.RawMessage `json:"event"`
		Message   json.RawMessage `json:"message"`
		Rate      json.RawMessage `json:"rate_limit_info"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	switch m.Type {
	case "system":
		s.system(m.Subtype, raw)
	case "stream_event":
		if m.Parent == "" {
			s.stream(m.Event)
		}
	case "assistant":
		s.assistant(m.Message, m.Parent != "", m.Error)
	case "user":
		s.results(m.Message)
	case "result":
		s.result(raw)
	case "rate_limit_event":
		s.usage(m.Rate)
	case "control_request":
		s.request(m.RequestID, m.Request)
	case "control_cancel_request":
		if _, ok := s.take(m.RequestID); ok {
			s.p.Emit(provider.Closed{ID: m.RequestID})
		}
	case "control_response":
		var r struct {
			Subtype   string          `json:"subtype"`
			RequestID string          `json:"request_id"`
			Error     string          `json:"error"`
			Response  json.RawMessage `json:"response"`
		}
		_ = json.Unmarshal(m.Response, &r)
		s.mu.Lock()
		f := s.control[r.RequestID]
		delete(s.control, r.RequestID)
		s.mu.Unlock()
		if f != nil {
			e := ""
			if r.Subtype != "success" {
				e = r.Error
				if e == "" {
					e = "refused"
				}
			}
			f(r.Response, e)
		}
	}
}

func (s *Session) system(sub string, raw json.RawMessage) {
	switch sub {
	case "init":
		var v struct {
			SessionID string `json:"session_id"`
			Model     string `json:"model"`
			Mode      string `json:"permissionMode"`
		}
		_ = json.Unmarshal(raw, &v)
		s.mu.Lock()
		if v.SessionID != "" {
			s.id = v.SessionID
		}
		changed := v.Model != "" && v.Model != s.model
		s.model = v.Model
		s.mu.Unlock()
		if changed {
			s.p.Emit(provider.ModelChanged{Model: v.Model})
		}
	case "compact_boundary":
		s.p.Emit(provider.Notice{Text: "Claude shortened the earlier conversation to make room."})
	}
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
		s.p.Emit(provider.Text{ID: s.newTextIfNone(), Delta: e.Delta.Text})
	}
}

func (s *Session) newText() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.texts++
	s.text = fmt.Sprintf("text-%d", s.texts)
	return s.text
}

func (s *Session) newTextIfNone() string {
	s.mu.Lock()
	id := s.text
	s.mu.Unlock()
	if id == "" {
		return s.newText()
	}
	return id
}

func (s *Session) assistant(raw json.RawMessage, nested bool, fail string) {
	var m struct {
		Content []block `json:"content"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	if fail == "authentication_failed" || fail == "oauth_org_not_allowed" {
		reason := ""
		for _, b := range m.Content {
			reason += b.Text
		}
		s.p.Emit(provider.SignedOut{Reason: reason})
		return
	}
	for _, b := range m.Content {
		switch b.Type {
		case "text":
			if nested || strings.TrimSpace(b.Text) == "" {
				continue
			}
			id := s.newTextIfNone()
			s.mu.Lock()
			s.text = ""
			s.spoken = true
			s.mu.Unlock()
			s.p.Emit(provider.TextDone{ID: id, Text: b.Text})
		case "tool_use":
			s.mu.Lock()
			s.spoken = true
			s.mu.Unlock()
			if b.Name == "AskUserQuestion" {
				continue
			}
			title, diff := Describe(b.Name, b.Input)
			s.p.Emit(provider.ToolStarted{ID: b.ID, Title: title, Diff: diff, Nested: nested})
		}
	}
}

func (s *Session) results(raw json.RawMessage) {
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
			s.p.Emit(provider.ToolDone{ID: b.ToolUse, OK: !b.IsError, Output: contentText(b.Content)})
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

func (s *Session) result(raw json.RawMessage) {
	var r struct {
		Subtype string   `json:"subtype"`
		IsError bool     `json:"is_error"`
		Result  string   `json:"result"`
		Errors  []string `json:"errors"`
	}
	_ = json.Unmarshal(raw, &r)
	s.mu.Lock()
	stopping := s.stopping
	s.mu.Unlock()
	msg := ""
	if r.IsError || r.Subtype != "success" {
		msg = r.Result
		if msg == "" {
			msg = strings.Join(r.Errors, "\n")
		}
		if msg == "" {
			msg = strings.ReplaceAll(strings.TrimPrefix(r.Subtype, "error_"), "_", " ")
		}
	}
	if stopping {
		msg = ""
	}
	s.finish(stopping, msg)
}

// usage reads limits from either message that carries them.
func (s *Session) usage(raw json.RawMessage) {
	type win struct {
		Utilization *float64        `json:"utilization"`
		ResetsAt    json.RawMessage `json:"resetsAt"`
		ResetsAt2   json.RawMessage `json:"resets_at"`
	}
	type windows struct {
		Five  *win `json:"five_hour"`
		Seven *win `json:"seven_day"`
	}
	var v struct {
		Unified windows `json:"unifiedWindows"` // 0 to 1
		Limits  windows `json:"rate_limits"`    // 0 to 100
	}
	if json.Unmarshal(raw, &v) != nil {
		return
	}
	s.mu.Lock()
	read := func(set windows, scale float64) {
		for name, w := range map[string]*win{"5h": set.Five, "7d": set.Seven} {
			if w == nil || w.Utilization == nil {
				continue
			}
			at := w.ResetsAt
			if len(at) == 0 {
				at = w.ResetsAt2
			}
			s.windows[name] = provider.Window{Name: name, Used: clamp(*w.Utilization / scale), Resets: parseTime(at)}
		}
	}
	read(v.Unified, 1)
	read(v.Limits, 100)
	var out []provider.Window
	for _, w := range s.windows {
		out = append(out, w)
	}
	s.mu.Unlock()
	if len(out) == 0 {
		return
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	s.p.Emit(provider.Limits{Windows: out})
}

func clamp(f float64) float64 {
	if math.IsNaN(f) {
		return 0
	}
	return math.Min(1, math.Max(0, f))
}

func parseTime(raw json.RawMessage) time.Time {
	var n float64
	if json.Unmarshal(raw, &n) == nil && n > 0 {
		if n > 1e12 {
			n /= 1000
		}
		return time.Unix(int64(n), 0)
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		if t, err := time.Parse(time.RFC3339, str); err == nil {
			return t
		}
	}
	return time.Time{}
}

func (s *Session) request(id string, raw json.RawMessage) {
	var r struct {
		Subtype     string          `json:"subtype"`
		Tool        string          `json:"tool_name"`
		Input       json.RawMessage `json:"input"`
		Suggestions json.RawMessage `json:"permission_suggestions"`
		Reason      string          `json:"decision_reason"`
		Blocked     string          `json:"blocked_path"`
	}
	if err := json.Unmarshal(raw, &r); err != nil || r.Subtype != "can_use_tool" {
		// Every request must get an answer or Claude Code waits for ever.
		_ = s.p.Write(map[string]any{"type": "control_response", "response": map[string]any{
			"subtype": "error", "request_id": id, "error": "harness does not support this request",
		}})
		return
	}
	perms, covers := forSession(r.Suggestions)
	s.mu.Lock()
	s.pending[id] = pending{tool: r.Tool, input: r.Input, perms: perms}
	s.mu.Unlock()
	if r.Tool == "AskUserQuestion" {
		if items, err := questions(r.Input); err == nil {
			s.p.Emit(provider.Question{ID: id, Items: items})
			return
		}
	}
	q, subject, diff := approval(s.o.Dir, r.Tool, r.Input)
	reason := r.Reason
	if r.Blocked != "" {
		reason = strings.TrimSpace(reason + "\nOutside this folder: " + r.Blocked)
	}
	s.p.Emit(provider.Approval{ID: id, Question: q, Subject: subject, Diff: diff, Reason: reason, Session: covers})
}

func questions(raw json.RawMessage) ([]provider.QuestionItem, error) {
	var v struct {
		Questions []struct {
			Question string `json:"question"`
			Header   string `json:"header"`
			Multi    bool   `json:"multiSelect"`
			Options  []struct {
				Label       string `json:"label"`
				Description string `json:"description"`
			} `json:"options"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	if len(v.Questions) == 0 {
		return nil, errors.New("no questions")
	}
	var out []provider.QuestionItem
	for _, q := range v.Questions {
		it := provider.QuestionItem{ID: q.Question, Header: q.Header, Text: q.Question, Many: q.Multi}
		for _, o := range q.Options {
			it.Options = append(it.Options, provider.Option{Label: o.Label, About: o.Description})
		}
		out = append(out, it)
	}
	return out, nil
}

// forSession turns Claude Code's own suggestions into what "yes for this
// session" allows, with a description to show. Claude Code usually suggests
// saving a rule for good; harness narrows that to this session. It returns
// nothing when a suggestion would do more than add a narrow permission, so
// that choice is then not offered.
func forSession(raw json.RawMessage) (json.RawMessage, string) {
	var v []map[string]any
	if json.Unmarshal(raw, &v) != nil || len(v) == 0 {
		return nil, ""
	}
	var said []string
	for _, u := range v {
		switch {
		case u["type"] == "addRules" && u["behavior"] == "allow":
			rules, _ := u["rules"].([]any)
			if len(rules) == 0 {
				return nil, ""
			}
			for _, r := range rules {
				m, _ := r.(map[string]any)
				tool, _ := m["toolName"].(string)
				content, _ := m["ruleContent"].(string)
				switch {
				case tool == "":
					return nil, ""
				case content != "":
					said = append(said, tool+": "+content)
				case tool == "Bash":
					return nil, "" // that would be every command
				default:
					said = append(said, "every use of "+tool)
				}
			}
		case u["type"] == "addDirectories":
			dirs, _ := u["directories"].([]any)
			for _, d := range dirs {
				said = append(said, fmt.Sprintf("the folder %v", d))
			}
		case u["type"] == "setMode" && u["mode"] == "acceptEdits":
			said = append(said, "file edits in this project")
		default:
			return nil, ""
		}
		u["destination"] = "session"
	}
	out, err := json.Marshal(v)
	if err != nil {
		return nil, ""
	}
	return out, strings.Join(said, ", ")
}
