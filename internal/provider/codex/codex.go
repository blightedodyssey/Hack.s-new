// Package codex drives the official Codex tool, which is how ChatGPT plans
// work in a terminal, through `codex app-server`: lines of JSON over its
// input and output. Codex does the signing in, the work and the sandboxing;
// this only shows its messages and passes answers on.
//
// codex.go starts it and tells it what the person wants, steps.go shows what
// it does, asks.go is about what it asks, and own.go has the tools that
// Border-line itself offers.
package codex

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
)

// Session is a running Codex conversation.
type Session struct {
	p     *provider.Pipe
	o     provider.Options
	later func(func()) // runs something in a moment
	shut  bool         // the project holds keys, and Codex can't read any after a yes either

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
	told     provider.Mode     // what Codex heard last: every turn that begins goes by it
	works    provider.Mode     // what the running turn goes by, auto when that is not sure
	again    []any             // a prompt to send again when its turn has stopped
	model    string
	efforts  map[string]effort // what each model is asked to think
	raised   bool              // Codex was told to think more than by default
	pending  map[string]pending
	halting  bool            // the turn that was told to stop still runs
	steps    map[string]step // running steps by item, for the approvals about them
	windows  map[string]provider.Window

	// These are only used by the goroutine that reads Codex's messages.
	typed       int      // counts what was typed into running commands
	compactedIn string   // the last turn that shortened the conversation
	warned      string   // the last warning of Codex's reviewer
	writing     string   // id of the message that is not complete yet
	cut         string   // and of one that broke off, until something new comes
	down        []string // MCP servers that did not start
}

// rules is how a mode is told to Codex. The profile is one of profiles.
type rules struct{ reviewer, profile string }

// approval is the same in both modes: Codex may do what its sandbox allows,
// and has to ask for the rest.
const approval = "on-request"

// rulesFor says what each mode means. When asking first, the sandbox is
// read-only: Codex can look around by itself, and needs a yes to change
// anything or to use the network. All of it is sent with every prompt, so a
// looser setting in the person's own Codex config never applies unseen.
func rulesFor(m provider.Mode) rules {
	if m == provider.Auto {
		return rules{"auto_review", AutoProfile}
	}
	return rules{"user", AskProfile}
}

// trust tells Codex what the person said to Border-line about the folder. A
// folder that is not trusted gets no .codex settings, and its AGENTS.md is left
// out too. Without this, Codex in auto would write into the person's own
// settings that it trusts the project for good. It also goes by the folders
// above in the same repository and by the repository that a copy belongs to.
func trust(dir string, limited bool) []string {
	level := "trusted"
	if limited {
		level = "untrusted"
	}
	var all []string
	for _, at := range toolfiles.Above(dir) {
		all = append(all, quote(at)+`={trust_level="`+level+`"}`)
	}
	return []string{"-c", "projects={" + strings.Join(all, ",") + "}"}
}

// CLIArgs are the arguments for Codex's own screen.
func CLIArgs(o provider.Options) []string {
	r := rulesFor(o.Mode)
	var a []string
	if o.Resume != "" {
		a = append(a, "resume")
	}
	a = append(a, "--ask-for-approval", approval, "-c", fmt.Sprintf("approvals_reviewer=%q", r.reviewer))
	a = append(a, profiles(r, o)...)
	if o.Model != "" {
		a = append(a, "--model", o.Model)
	}
	a = append(a, servers(o.Servers)...)
	a = append(a, trust(o.Dir, o.Limited)...)
	if o.Resume != "" {
		a = append(a, o.Resume)
	}
	return a
}

// effort is how much a model thinks: by Codex's own default, and here. When the
// person has set nothing in Codex, most models think as little as they can,
// which is too little for work on a project.
type effort struct{ own, ours string }

// newSession is a session that is not connected yet.
func newSession(o provider.Options) *Session {
	if o.Mode == "" {
		o.Mode = provider.Ask
	}
	return &Session{
		o: o, mode: o.Mode, told: o.Mode, works: o.Mode, model: o.Model, shut: len(closedIn(o.Dir)) > 0,
		later: func(f func()) { time.AfterFunc(2*time.Second, f) },
		calls: map[int]func(json.RawMessage, string){}, turns: map[string]string{}, halted: map[string]bool{},
		pending: map[string]pending{}, steps: map[string]step{}, windows: map[string]provider.Window{},
	}
}

// Start runs Codex.
func Start(o provider.Options) (*Session, error) {
	s := newSession(o)
	p, err := provider.StartPipe(o, slices.Concat([]string{"app-server"}, profiles(rulesFor(provider.Ask), o), servers(o.Servers), trust(o.Dir, o.Limited)))
	if err != nil {
		return nil, err
	}
	s.p = p
	p.Listen(s.message, s.ended)
	// This only fails when Codex ended at once. Exited will say why.
	_ = s.call("initialize", map[string]any{
		"clientInfo":   map[string]any{"name": brand.Name, "title": brand.Title, "version": brand.Version},
		"capabilities": map[string]any{"experimentalApi": true}, // for the profiles and for tools of ours
	}, func(_ json.RawMessage, e string) {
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
	if v.Account != nil && v.Account.Type == "apiKey" {
		s.p.Emit(provider.Notice{Text: "Codex is signed in with an API key, so this is billed by use and not to a ChatGPT plan."})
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
				First  bool   `json:"isDefault"`
				Effort string `json:"defaultReasoningEffort"`
				Takes  []struct {
					Effort string `json:"reasoningEffort"`
				} `json:"supportedReasoningEfforts"`
			} `json:"data"`
		}
		_ = json.Unmarshal(r, &v)
		var ms []provider.Model
		efforts := map[string]effort{}
		for _, m := range v.Data {
			e := effort{m.Effort, m.Effort}
			for _, t := range m.Takes {
				if m.Effort == "low" && t.Effort == "medium" {
					e.ours = t.Effort
				}
			}
			efforts[m.Model] = e
			if !m.Hidden {
				ms = append(ms, provider.Model{ID: m.Model, Name: m.Name, About: m.About, Default: m.First})
			}
		}
		s.mu.Lock()
		s.efforts = efforts
		s.mu.Unlock()
		if s.o.Resume == "" && s.o.Latest {
			s.newest(func(id string) { s.open(ms, id) })
			return
		}
		s.open(ms, s.o.Resume)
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

// settings is what Border-line needs to know of the person's settings for Codex.
// It comes from Codex itself, so whatever files there are, all count.
type settings struct {
	Servers   map[string]json.RawMessage `json:"mcp_servers"`
	Address   string                     `json:"openai_base_url"`
	Providers map[string]struct {
		Address string `json:"base_url"`
	} `json:"model_providers"`
}

// open begins the conversation or goes on with an earlier one. It has the rules
// of ask until the first prompt, which brings those of the mode. With those of
// auto, Codex 0.175 now and then fails here: for each file of instructions that
// it reads it puts an empty .agents into the project and takes it away again,
// and two of these can get in each other's way.
func (s *Session) open(models []provider.Model, resume string) {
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
		s.begin(models, resume, config, v.Config)
	})
}

func (s *Session) begin(models []provider.Model, resume string, config map[string]any, set settings) {
	s.mu.Lock()
	s.told = provider.Ask
	rule := rulesFor(s.told)
	s.mu.Unlock()
	params := map[string]any{"cwd": s.o.Dir, "approvalPolicy": approval, "approvalsReviewer": rule.reviewer, "permissions": rule.profile}
	if s.o.Model != "" {
		params["model"] = s.o.Model
	}
	if s.o.Brief != "" {
		params["baseInstructions"] = s.o.Brief
		params["config"] = config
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
		var v struct {
			Thread struct {
				ID string `json:"id"`
			} `json:"thread"`
			Model    string `json:"model"`
			Provider string `json:"modelProvider"`
			Effort   string `json:"reasoningEffort"`
			Profile  struct {
				ID string `json:"id"`
			} `json:"activePermissionProfile"`
		}
		_ = json.Unmarshal(r, &v)
		if e == "" && v.Thread.ID == "" {
			e = "it did not name one"
		}
		if e == "" && v.Profile.ID != rule.profile {
			// Nobody knows then what it may do.
			s.p.Emit(provider.Notice{Text: "This version of Codex did not take the rules that " + brand.Title + " gave it, so nothing is sent to it. Its own CLI in this tile can still be used.", Bad: true})
			return
		}
		if e != "" {
			switch {
			case resume == "":
				s.p.Emit(provider.Notice{Text: "Codex could not start a conversation: " + e, Bad: true})
			case strings.Contains(e, "no rollout found"):
				s.p.Emit(provider.Lost{Why: e})
				s.begin(models, "", config, set)
			default: // it can work the next time, and with a new one the id would be lost
				s.p.Emit(provider.Notice{Text: "Codex could not open the earlier conversation " + resume + ": " + e, Bad: true})
			}
			return
		}
		s.mu.Lock()
		s.thread, s.spoken = v.Thread.ID, resume != ""
		if s.model == "" {
			s.model = v.Model
		}
		if v.Effort != "" { // the person's own choice, or that of the conversation
			s.efforts = nil
		}
		s.mu.Unlock()
		s.p.Emit(provider.Ready{Models: models, Model: v.Model, Detour: set.detour(v.Provider)})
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
	s.calls[id] = then
	s.mu.Unlock()
	m := map[string]any{"method": method, "id": id}
	if params != nil {
		m["params"] = params
	}
	return s.p.Write(m)
}

// Send gives Codex a prompt. Codex loads the skill that a prompt names with $.
// So what others wrote goes into the conversation before the prompt, where
// Codex does nothing by itself with it.
func (s *Session) Send(text, others string) error {
	s.mu.Lock()
	thread := s.thread
	if thread != "" {
		s.busy, s.stopping, s.halting = true, false, false
		s.before = s.p.Helpers()
	}
	s.mu.Unlock()
	s.p.Emit(provider.TurnStarted{})
	if thread == "" {
		err := errors.New("Codex is not ready yet")
		s.p.Emit(provider.TurnEnded{Err: err.Error()})
		return err
	}
	if others == "" {
		return s.prompt(input(text))
	}
	item := map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": others}}}
	err := s.call("thread/inject_items", map[string]any{"threadId": thread, "items": []any{item}}, func(_ json.RawMessage, e string) {
		if e != "" {
			s.finish(false, readable(e))
			return
		}
		s.mu.Lock()
		stopping := s.stopping
		s.mu.Unlock()
		if stopping {
			s.finish(true, "")
			return
		}
		_ = s.prompt(input(text))
	})
	if err != nil {
		s.finish(false, err.Error())
	}
	return err
}

// prompt sends a prompt, and with it the rules of the mode.
func (s *Session) prompt(in []any) error {
	s.mu.Lock()
	thread, model, mode := s.thread, s.model, s.mode
	if s.told != provider.Auto { // until the answer, the old rules can still hold
		s.told = mode
	}
	s.works = s.told
	r, think := rulesFor(mode), ""
	if e := s.efforts[model]; e.ours != e.own || s.raised { // it stays until something else is said
		think, s.raised = e.ours, true
	}
	s.mu.Unlock()
	params := map[string]any{
		"threadId": thread, "input": in,
		"approvalPolicy": approval, "approvalsReviewer": r.reviewer, "permissions": r.profile,
	}
	if model != "" {
		params["model"] = model
	}
	if think != "" {
		params["effort"] = think
	}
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
		s.told = mode
		// Codex answers before it tells of the prompt's own turn. One that runs
		// already must have begun by itself. It goes on by the rules from before
		// and has taken the prompt along.
		joined := v.Turn.ID != "" && s.turns[thread] == v.Turn.ID
		if !joined {
			s.works = mode
		}
		s.mu.Unlock()
		if joined {
			s.guard(thread, v.Turn.ID, in)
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
		s.before, s.works = s.p.Helpers(), s.told
	}
	if thread == s.thread {
		s.busy, s.spoken, s.last = true, true, turn
	} else if s.works == provider.Auto {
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
		s.guard(thread, turn, nil)
	}
}

// guard stops a turn that may work in auto although the person chose to be
// asked. Codex only learns of new rules with a prompt, and a turn that it has
// begun by itself by then goes on without them.
func (s *Session) guard(thread, turn string, prompt []any) {
	s.mu.Lock()
	loose := s.works == provider.Auto && s.mode == provider.Ask && !s.stopping
	if loose {
		s.again = prompt
	}
	s.mu.Unlock()
	if !loose {
		return
	}
	s.p.Emit(provider.ModeChanged{Mode: provider.Auto})
	if prompt == nil {
		s.p.Emit(provider.Notice{Text: "Codex went on by itself, and still in auto. It was stopped. From your next message on it asks first."})
	}
	_ = s.stop(thread, turn)
}

// resend sends the prompt again that guard stopped together with the turn.
// When Codex has to be started again first, only the person can do that.
func (s *Session) resend(interrupted bool) bool {
	s.mu.Lock()
	prompt, mode := s.again, s.mode
	s.again = nil
	if prompt == nil || !interrupted || s.stopping {
		s.mu.Unlock()
		return false
	}
	lost := s.outdated() != ""
	s.mu.Unlock()
	if lost {
		s.p.Emit(provider.Notice{Text: "Codex may still have been in auto when your message came, so it was stopped. Send your message again."})
		return false
	}
	s.p.Emit(provider.ModeChanged{Mode: mode})
	s.p.Emit(provider.Notice{Text: "Codex may still have been in auto when your message came. It was stopped, and your message was sent again."})
	_ = s.prompt(prompt)
	return true
}

func (s *Session) stop(thread, turn string) error {
	s.mu.Lock()
	s.halted[turn] = true
	s.mu.Unlock()
	return s.call("turn/interrupt", map[string]any{"threadId": thread, "turnId": turn}, func(_ json.RawMessage, e string) {
		if e == "" {
			return
		}
		// Codex also refuses when the turn has just ended. The news of that
		// can come after the refusal.
		s.later(func() {
			s.mu.Lock()
			runs := s.turns[thread] == turn
			s.mu.Unlock()
			switch {
			case !runs:
			case strings.Contains(e, "no active turn"):
				s.over(thread, turn, true, "") // the news got lost
			default:
				s.p.Emit(provider.Notice{Text: "Codex did not stop: " + e, Bad: true})
			}
		})
	})
}

// over notes that a turn has ended.
func (s *Session) over(thread, turn string, interrupted bool, e string) {
	s.mu.Lock()
	if now := s.turns[thread]; now != "" && turn != "" && now != turn {
		s.mu.Unlock()
		return // this is about an earlier one
	}
	delete(s.turns, thread)
	// A stop can end a step without a word. Only commands go on.
	maps.DeleteFunc(s.steps, func(_ string, st step) bool { return st.turn == turn && st.command == "" })
	mine := thread == s.thread
	s.mu.Unlock()
	if !mine { // this conversation's own turn goes on without it
		s.tell()
		s.renew()
		return
	}
	if !s.resend(interrupted) {
		s.finish(interrupted, e)
	}
}

// Interrupt stops everything Codex works on, helpers too, and takes back what
// it asked without waiting. When the conversation has no turn of its own, that is
// also what an earlier one has left running, such as a server. It counts until
// the next prompt: a turn may only just be starting and have no id yet.
func (s *Session) Interrupt() error {
	s.mu.Lock()
	s.stopping, s.halting = true, s.busy
	turns := maps.Clone(s.turns)
	if !s.busy {
		for _, st := range s.steps {
			s.halted[st.turn] = true
		}
	}
	var asked []string
	for id, p := range s.pending {
		if p.method == asyncAsk {
			asked = append(asked, id)
			delete(s.pending, id)
			continue
		}
		p.stopped = true
		s.pending[id] = p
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

// outdated says why only another start does what the person chose: stopping
// ends a turn but not the commands it began, and a helper that began in auto
// goes on like that, whatever the next prompt says. The caller holds the lock.
func (s *Session) outdated() string {
	switch {
	case s.loose && s.mode == provider.Ask:
		return "Codex was started again, so that its helpers ask first too."
	case len(s.turns) == 0 && s.outlived():
		return "Codex was started again to end the commands it was running."
	}
	return ""
}

// renew has Codex started again when that is needed and no turn runs.
func (s *Session) renew() bool {
	s.mu.Lock()
	why := ""
	if !s.busy && !s.renewed {
		why = s.outdated()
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
	s.p.Emit(provider.ModelChanged{Model: m, Answer: true, For: m})
	if busy {
		s.p.Emit(provider.Notice{Text: "Codex uses this model from your next message on."})
	}
	return nil
}

// SetMode changes how much Codex may do without asking. Codex takes new rules
// only with a prompt, so a running turn goes on as it began. Until it ends,
// the window has to show the mode it works in.
func (s *Session) SetMode(m provider.Mode) error {
	s.mu.Lock()
	s.mode = m
	later := s.busy && m != s.works
	s.mu.Unlock()
	switch {
	case !later:
		if !s.renew() {
			s.p.Emit(provider.ModeChanged{Mode: m})
		}
	case m == provider.Ask:
		s.p.Emit(provider.Notice{Text: "Codex keeps working in auto until this turn ends. Press Esc to stop it now."})
	default:
		s.p.Emit(provider.Notice{Text: "Codex keeps asking until this turn ends. Auto begins with your next message."})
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
	s.busy, s.halting = false, false
	mode, changed := s.mode, s.mode != s.works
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
