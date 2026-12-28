// Package codex drives the official Codex tool, which is how ChatGPT plans
// work in a terminal, through `codex app-server`: lines of JSON over its
// input and output. Codex does the signing in, the work and the sandboxing;
// this only shows its messages and passes answers on.
//
// codex.go starts it and tells it what the person wants, steps.go shows what
// it does, asks.go is about what it asks, and own.go has the tools that
// harness itself offers.
package codex

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// Session is a running Codex conversation.
type Session struct {
	p *provider.Pipe
	o provider.Options

	mu       sync.Mutex
	seq      int
	calls    map[int]func(json.RawMessage, string)
	thread   string
	spoken   bool
	turns    map[string]string // the running turn of every thread; helpers have threads of their own
	busy     bool              // the window was told that a turn runs
	behind   []provider.Task   // what the window was told goes on without one
	halted   map[string]bool   // turns that were told to stop
	last     string            // the newest turn of this conversation
	before   []int             // the programs that ran when it began
	loose    bool              // a helper began in auto, and goes on like that
	renewed  bool              // the window was asked to start Codex again
	stopping bool              // the person pressed stop and sent nothing since
	mode     provider.Mode     // what the person chose
	told     provider.Mode     // what Codex works by, until the next prompt tells it mode
	model    string
	pending  map[string]pending
	steps    map[string]step // running steps by item, for the approvals about them
	windows  map[string]provider.Window

	// These are only used by the goroutine that reads Codex's messages.
	typed       int      // counts what was typed into running commands
	compactedIn string   // the last turn that shortened the conversation
	warned      string   // the last warning of Codex's reviewer
	writing     string   // id of the message that is not complete yet
	down        []string // MCP servers that did not start
}

// rules is how a mode is told to Codex.
type rules struct{ reviewer, sandbox string }

// approval is the same in both modes: Codex may do what its sandbox allows,
// and has to ask for the rest.
const approval = "on-request"

// rulesFor says what each mode means. When asking first, the sandbox is
// read-only: Codex can look around by itself, and needs a yes to change
// anything or to use the network. All of it is sent with every prompt, so a
// looser setting in the person's own Codex config never applies unseen.
func rulesFor(m provider.Mode) rules {
	if m == provider.Auto {
		return rules{"auto_review", "workspace-write"}
	}
	return rules{"user", "read-only"}
}

// CLIArgs are the arguments for Codex's own screen.
func CLIArgs(resume, model string, m provider.Mode, shared []mcp.Server) []string {
	r := rulesFor(m)
	var a []string
	if resume != "" {
		a = append(a, "resume")
	}
	a = append(a, "--ask-for-approval", approval, "--sandbox", r.sandbox, "-c", fmt.Sprintf("approvals_reviewer=%q", r.reviewer))
	if model != "" {
		a = append(a, "--model", model)
	}
	a = append(a, servers(shared)...)
	if resume != "" {
		a = append(a, resume)
	}
	return a
}

// newSession is a session that is not connected yet.
func newSession(o provider.Options) *Session {
	if o.Mode == "" {
		o.Mode = provider.Ask
	}
	return &Session{
		o: o, mode: o.Mode, told: o.Mode, model: o.Model,
		calls: map[int]func(json.RawMessage, string){}, turns: map[string]string{}, halted: map[string]bool{},
		pending: map[string]pending{}, steps: map[string]step{}, windows: map[string]provider.Window{},
	}
}

// Start runs Codex.
func Start(o provider.Options) (*Session, error) {
	s := newSession(o)
	p, err := provider.StartPipe(o, append([]string{"app-server"}, servers(o.Servers)...))
	if err != nil {
		return nil, err
	}
	s.p = p
	p.Listen(s.message, s.ended)
	// This only fails when Codex ended at once. Exited will say why.
	hello := map[string]any{"clientInfo": map[string]any{"name": brand.Name, "title": brand.Title, "version": brand.Version}}
	if len(o.Tools) > 0 {
		// Codex calls tools of the program it was started from experimental.
		hello["capabilities"] = map[string]any{"experimentalApi": true}
	}
	_ = s.call("initialize", hello, func(_ json.RawMessage, e string) {
		if e != "" {
			p.Emit(provider.Notice{Text: "Codex could not start: " + e, Bad: true})
			return
		}
		_ = p.Write(map[string]any{"method": "initialized", "params": map[string]any{}})
		_ = s.call("account/read", map[string]any{"refreshToken": false}, s.account)
	})
	return s, nil
}

func (s *Session) account(r json.RawMessage, e string) {
	var v struct {
		Account *struct {
			Type string `json:"type"`
			Plan string `json:"planType"`
		} `json:"account"`
		Needs bool `json:"requiresOpenaiAuth"`
	}
	if e != "" {
		s.p.Emit(provider.Notice{Text: "Codex could not read the account: " + e, Bad: true})
		return
	}
	_ = json.Unmarshal(r, &v)
	if v.Account == nil && v.Needs {
		s.p.Emit(provider.SignedOut{})
		return
	}
	plan := ""
	if v.Account != nil {
		plan = v.Account.Plan
		if v.Account.Type == "apiKey" {
			plan = "API key"
			s.p.Emit(provider.Notice{Text: "Codex is signed in with an API key, so this is billed by use and not to a ChatGPT plan."})
		}
	}
	_ = s.call("account/rateLimits/read", nil, func(r json.RawMessage, e string) {
		var v struct {
			RateLimits json.RawMessage `json:"rateLimits"`
		}
		if e == "" && json.Unmarshal(r, &v) == nil {
			s.limits(v.RateLimits)
		}
	})
	_ = s.call("model/list", map[string]any{}, func(r json.RawMessage, e string) {
		var v struct {
			Data []struct {
				Model  string `json:"model"`
				Name   string `json:"displayName"`
				About  string `json:"description"`
				Hidden bool   `json:"hidden"`
			} `json:"data"`
		}
		_ = json.Unmarshal(r, &v)
		var ms []provider.Model
		for _, m := range v.Data {
			if !m.Hidden {
				ms = append(ms, provider.Model{ID: m.Model, Name: m.Name, About: m.About})
			}
		}
		if s.o.Resume == "" && s.o.Latest {
			s.newest(func(id string) { s.open(ms, plan, id) })
			return
		}
		s.open(ms, plan, s.o.Resume)
	})
}

// newest finds the conversation last used in this folder, which may have been
// in Codex's own screen.
func (s *Session) newest(then func(id string)) {
	_ = s.call("thread/list", map[string]any{"cwd": s.o.Dir, "limit": 1, "sortKey": "updated_at"}, func(r json.RawMessage, _ string) {
		var v struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(r, &v)
		if len(v.Data) == 0 {
			then("")
			return
		}
		then(v.Data[0].ID)
	})
}

// settings is what harness needs to know of the person's settings for Codex.
// It comes from Codex itself, so whatever files there are, all count.
type settings struct {
	Servers   map[string]json.RawMessage `json:"mcp_servers"`
	Address   string                     `json:"openai_base_url"`
	Providers map[string]struct {
		Address string `json:"base_url"`
	} `json:"model_providers"`
}

func (s *Session) open(models []provider.Model, plan, resume string) {
	_ = s.call("config/read", map[string]any{"cwd": s.o.Dir}, func(r json.RawMessage, e string) {
		var v struct{ Config settings }
		_ = json.Unmarshal(r, &v)
		var config map[string]any
		if s.o.Brief != "" {
			if e != "" {
				s.p.Emit(provider.Notice{Text: "Codex did not say which MCP servers you have. They could change things while it plans, so it was not started: " + e, Bad: true})
				return
			}
			config = bare(v.Config)
		}
		s.begin(models, plan, resume, config, v.Config)
	})
}

func (s *Session) begin(models []provider.Model, plan, resume string, config map[string]any, set settings) {
	s.mu.Lock()
	s.told = s.mode
	r := rulesFor(s.told)
	s.mu.Unlock()
	params := map[string]any{"cwd": s.o.Dir, "approvalPolicy": approval, "approvalsReviewer": r.reviewer, "sandbox": r.sandbox}
	if s.o.Model != "" {
		params["model"] = s.o.Model
	}
	if s.o.Brief != "" {
		params["baseInstructions"] = s.o.Brief
		params["config"] = config
		delete(params, "sandbox")
	}
	method := "thread/start"
	if len(s.o.Tools) > 0 && resume == "" { // Codex remembers them with the conversation
		params["dynamicTools"] = []any{ownTools(s.o.Tools)}
	}
	if resume != "" {
		method = "thread/resume"
		params["threadId"], params["excludeTurns"] = resume, true
	}
	_ = s.call(method, params, func(r json.RawMessage, e string) {
		if e != "" {
			if resume != "" {
				s.p.Emit(provider.Notice{Text: "Codex could not open the earlier conversation, so this is a new one. It said: " + e})
				s.open(models, plan, "")
				return
			}
			s.p.Emit(provider.Notice{Text: "Codex could not start a conversation: " + e, Bad: true})
			return
		}
		var v struct {
			Thread struct {
				ID string `json:"id"`
			} `json:"thread"`
			Model    string `json:"model"`
			Provider string `json:"modelProvider"`
		}
		_ = json.Unmarshal(r, &v)
		s.mu.Lock()
		s.thread, s.spoken = v.Thread.ID, resume != ""
		if s.model == "" {
			s.model = v.Model
		}
		s.mu.Unlock()
		s.p.Emit(provider.Ready{Models: models, Model: v.Model, Plan: plan, Detour: set.detour(v.Provider)})
	})
}

// detour says where Codex sends its requests: to the address in the person's
// settings, or to the one of the provider that is chosen there.
func (v settings) detour(id string) provider.Detour {
	to, from := v.Address, "openai_base_url"
	if id != "" && id != "openai" {
		to, from = v.Providers[id].Address, "model_provider"
	}
	host := provider.Elsewhere(to, "openai.com", "chatgpt.com")
	if to == "" && from == "model_provider" {
		host = "“" + textsafe.Line(id) + "”" // one that Codex knows by itself
	}
	if host == "" {
		return provider.Detour{}
	}
	return provider.Detour{To: host, From: from + " in your settings for Codex"}
}

// Events is the stream of events.
func (s *Session) Events() <-chan provider.Event { return s.p.Events() }

// Close ends Codex.
func (s *Session) Close() { s.p.Close() }

// ID is the conversation id once there is something to resume.
func (s *Session) ID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.spoken {
		return ""
	}
	return s.thread
}

func (s *Session) call(method string, params any, then func(json.RawMessage, string)) error {
	s.mu.Lock()
	s.seq++
	id := s.seq
	if then != nil {
		s.calls[id] = then
	}
	s.mu.Unlock()
	m := map[string]any{"method": method, "id": id}
	if params != nil {
		m["params"] = params
	}
	return s.p.Write(m)
}

// Send gives Codex a prompt. Codex does nothing by itself with what a prompt
// names.
func (s *Session) Send(text, others string) error {
	s.mu.Lock()
	thread, model := s.thread, s.model
	if thread == "" {
		s.mu.Unlock()
		return errors.New("Codex is not ready yet")
	}
	before := s.told
	s.busy, s.stopping, s.told = true, false, s.mode
	s.before = s.p.Helpers()
	r := rulesFor(s.told)
	s.mu.Unlock()
	box := map[string]any{"type": "readOnly", "networkAccess": false}
	if r.sandbox == "workspace-write" {
		box["type"] = "workspaceWrite"
	}
	params := map[string]any{
		"threadId": thread, "input": input(others, text),
		"approvalPolicy": approval, "approvalsReviewer": r.reviewer, "sandboxPolicy": box,
	}
	if s.o.Brief != "" {
		delete(params, "sandboxPolicy") // it has its own, from the start
	}
	if model != "" {
		params["model"] = model
	}
	s.p.Emit(provider.TurnStarted{})
	err := s.call("turn/start", params, func(r json.RawMessage, e string) {
		if e != "" {
			s.finish(false, readable(e))
			return
		}
		var v struct {
			Turn struct {
				ID string `json:"id"`
			} `json:"turn"`
		}
		_ = json.Unmarshal(r, &v)
		s.mu.Lock()
		joined := v.Turn.ID != "" && s.turns[thread] == v.Turn.ID
		if joined {
			// Codex had just begun a turn by itself. The prompt became part of
			// that one, which goes on by the rules it began with.
			s.told = before
		}
		s.mu.Unlock()
		if joined {
			s.guard(thread, v.Turn.ID)
		}
	})
	if err != nil {
		s.finish(false, err.Error())
	}
	return err
}

func input(texts ...string) []any {
	var out []any
	for _, t := range texts {
		if t != "" {
			out = append(out, map[string]any{"type": "text", "text": t})
		}
	}
	return out
}

// started notes that Codex works on a turn. Most follow a prompt. Codex also
// starts some by itself, for example to go on with a goal it was given.
func (s *Session) started(thread, turn string) {
	s.mu.Lock()
	s.turns[thread] = turn
	byItself := thread == s.thread && !s.busy
	if byItself {
		s.before = s.p.Helpers()
	}
	if thread == s.thread {
		s.busy, s.spoken, s.last = true, true, turn
	} else if s.told == provider.Auto {
		s.loose = true
	}
	stopping := s.stopping
	s.mu.Unlock()
	if byItself {
		s.p.Emit(provider.TurnStarted{})
	}
	if stopping {
		_ = s.stop(thread, turn)
	} else if byItself {
		s.guard(thread, turn)
	}
}

// guard stops a turn that Codex began by itself if it still works in auto
// although the window says that it asks first. Codex only learns of new rules
// with a prompt, and only a turn that begins with the prompt goes by them.
func (s *Session) guard(thread, turn string) {
	s.mu.Lock()
	loose := s.told == provider.Auto && s.mode == provider.Ask
	s.mu.Unlock()
	if loose {
		s.p.Emit(provider.Notice{Text: "ChatGPT went on by itself, and still in auto. It was stopped. From your next message on it asks first."})
		_ = s.stop(thread, turn)
	}
}

func (s *Session) stop(thread, turn string) error {
	s.mu.Lock()
	s.halted[turn] = true
	s.mu.Unlock()
	return s.call("turn/interrupt", map[string]any{"threadId": thread, "turnId": turn}, nil)
}

// Interrupt stops everything Codex works on, helpers too, and takes back what
// it asked without waiting. When it works on nothing, that is what an earlier
// turn has left running, such as a server. It counts until the next prompt: a
// turn may only just be starting and have no id yet.
func (s *Session) Interrupt() error {
	s.mu.Lock()
	s.stopping = true
	turns := maps.Clone(s.turns)
	if !s.busy && len(turns) == 0 {
		for _, st := range s.steps {
			s.halted[st.turn] = true
		}
	}
	var asked []string
	for id, p := range s.pending {
		if p.method == asyncAsk {
			asked = append(asked, id)
			delete(s.pending, id)
		}
	}
	s.mu.Unlock()
	for _, id := range asked {
		s.p.Emit(provider.Closed{ID: id})
	}
	var err error
	for thread, turn := range turns {
		err = errors.Join(err, s.stop(thread, turn))
	}
	s.renew()
	return err
}

// renew has Codex started again when only that does what the person chose:
// stopping ends a turn but not the commands it began, and a helper that began
// in auto goes on like that, whatever the next prompt says.
func (s *Session) renew() bool {
	s.mu.Lock()
	why := ""
	switch {
	case s.busy || s.renewed:
	case s.loose && s.mode == provider.Ask:
		why = "ChatGPT was started again, so that its helpers ask first too."
	case len(s.turns) == 0 && s.outlived():
		why = "ChatGPT was started again, because only that ends the commands it was running."
	}
	s.renewed = s.renewed || why != ""
	s.mu.Unlock()
	if why != "" {
		s.p.Emit(provider.Renew{Why: why})
	}
	return why != ""
}

// outlived reports whether a command goes on although the person stopped it.
// Codex never tells of one that it was only just starting, but the computer
// does. The caller holds the lock.
func (s *Session) outlived() bool {
	for _, st := range s.steps {
		if st.command != "" && s.halted[st.turn] {
			return true
		}
	}
	return s.halted[s.last] && slices.ContainsFunc(s.p.Helpers(), func(pid int) bool { return !slices.Contains(s.before, pid) })
}

// running lists the helpers and commands that go on outside the
// conversation's own turn. The caller holds the lock.
func (s *Session) running() []provider.Task {
	var out []provider.Task
	for thread := range s.turns {
		if thread != s.thread {
			out = append(out, provider.Task{What: "a helper"})
		}
	}
	for id, st := range s.steps {
		if st.command != "" {
			out = append(out, provider.Task{Step: id, What: plainCommand(st.command)})
		}
	}
	slices.SortFunc(out, func(a, b provider.Task) int { return cmp.Or(cmp.Compare(a.What, b.What), cmp.Compare(a.Step, b.Step)) })
	return out
}

// tell lets the window know what goes on although no turn runs.
func (s *Session) tell() {
	s.mu.Lock()
	now := s.running()
	news := !s.busy && !slices.Equal(now, s.behind)
	if news {
		s.behind = now
	}
	s.mu.Unlock()
	if news {
		s.p.Emit(provider.Behind{Tasks: now})
	}
}

// SetModel changes the model for the next prompt.
func (s *Session) SetModel(m string) error {
	s.mu.Lock()
	s.model = m
	busy := s.busy
	s.mu.Unlock()
	s.p.Emit(provider.ModelChanged{Model: m})
	if busy {
		s.p.Emit(provider.Notice{Text: "ChatGPT uses this model from your next message on."})
	}
	return nil
}

// SetMode changes how much Codex may do without asking. Codex takes new rules
// only with a prompt, so a running turn goes on as it began. Until it ends,
// the window has to show the mode it works in.
func (s *Session) SetMode(m provider.Mode) error {
	s.mu.Lock()
	s.mode = m
	later := s.busy && m != s.told
	s.mu.Unlock()
	switch {
	case !later:
		if !s.renew() {
			s.p.Emit(provider.ModeChanged{Mode: m})
		}
	case m == provider.Ask:
		s.p.Emit(provider.Notice{Text: "ChatGPT keeps working in auto until this turn ends. Press Esc to stop it now."})
	default:
		s.p.Emit(provider.Notice{Text: "ChatGPT keeps asking until this turn ends. Auto begins with your next message."})
	}
	return nil
}

func (s *Session) ended(e string) {
	s.finish(false, "Codex stopped")
	s.p.Emit(provider.Exited{Err: e})
}

// finish tells the window that the turn is over. A mode that was chosen
// during the turn counts from here.
func (s *Session) finish(interrupted bool, e string) {
	s.mu.Lock()
	if !s.busy {
		s.mu.Unlock()
		return
	}
	s.busy = false
	mode, changed := s.mode, s.mode != s.told
	s.mu.Unlock()
	s.tell()
	if !s.renew() && changed {
		s.p.Emit(provider.ModeChanged{Mode: mode})
	}
	s.p.Emit(provider.TurnEnded{Interrupted: interrupted, Err: e})
}

func (s *Session) message(raw json.RawMessage) {
	var m struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	hasID := len(m.ID) > 0 && string(m.ID) != "null"
	switch {
	case m.Method != "" && hasID:
		s.request(m.ID, m.Method, m.Params)
	case m.Method != "":
		s.notice(m.Method, m.Params)
	case hasID:
		var id int
		if json.Unmarshal(m.ID, &id) != nil {
			return
		}
		s.mu.Lock()
		f := s.calls[id]
		delete(s.calls, id)
		s.mu.Unlock()
		if f == nil {
			return
		}
		e := ""
		if m.Error != nil {
			if e = m.Error.Message; e == "" {
				e = "unknown error"
			}
		}
		f(m.Result, e)
	}
}
