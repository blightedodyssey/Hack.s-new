// Package acp connects Border-line to an Agent Client Protocol v1 subprocess.
package acp

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

type object = map[string]any

// OpenCode runs its ACP transport, never its interactive terminal. The
// OpenCode agent (build, plan, ...) is not a Border-line permission mode.
func OpenCode(o provider.Options) (provider.Session, error) {
	if o.Mode == "" {
		o.Mode = provider.Ask
	}
	if o.Mode != provider.Ask {
		return nil, errors.New("unsupported OpenCode permission mode")
	}
	if o.Limited {
		return nil, errors.New("OpenCode needs a trusted project")
	}
	if o.Resume != "" && !safeID.MatchString(o.Resume) {
		return nil, errors.New("invalid ACP session id")
	}
	dir, err := filepath.Abs(o.Dir)
	if err != nil {
		return nil, err
	}
	o.Dir = dir
	o.Command = cmp.Or(o.Command, "opencode")
	if o.Env == nil {
		o.Env = os.Environ()
	}
	servers, err := mcpServers(o)
	if err != nil {
		return nil, err
	}
	o.Env, err = openCodeEnv(o.Env)
	if err != nil {
		return nil, err
	}
	p, err := provider.StartPipe(o, []string{"acp"})
	if err != nil {
		return nil, err
	}
	s, err := startACP(o, p, servers, "OpenCode")
	if err != nil {
		return nil, err
	}
	return s, nil
}

func startACP(o provider.Options, p *provider.Pipe, servers []object, name string) (*session, error) {
	key, value := p.ChildMark()
	for _, server := range servers {
		if env, ok := server["env"].([]object); ok {
			server["env"] = append(env, object{"name": key, "value": value})
		}
	}
	s := &session{name: name, mode: o.Mode, servers: servers, p: p, dir: o.Dir, resume: o.Resume, want: o.Model, think: o.Effort, asks: make(map[string]permission)}
	s.mu.Lock()
	err := s.call("initialize", object{"protocolVersion": 1, "clientCapabilities": object{}})
	s.mu.Unlock()
	p.Listen(s.receive, s.exit)
	if err != nil {
		p.Close()
		return nil, err
	}
	return s, nil
}

var safeID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

type session struct {
	name    string
	mode    provider.Mode
	servers []object
	p       *provider.Pipe
	look    func() error // what has to be right before each message, or nil
	// Serialize events with their state transitions. ID and Close must
	// remain usable even while the reader is waiting for space in Events.
	batch                      []provider.Event
	delivered                  chan struct{}
	timer                      *time.Timer
	generation                 int
	failure                    string
	mu                         sync.Mutex
	id                         atomic.Value
	dir, resume, want          string
	ready, dead, stopping      bool
	next, serial, part         int
	pending                    string
	model, configID, requested string
	models                     []provider.Model
	// How much it thinks, for a helper: the level wanted, and the tool's own
	// choice of it, if it offers one. thinking is set while it is told.
	think, thinkID, thinkNow string
	thinks                   []struct{ Value, Name string }
	thinking, thought        bool
	asks                     map[string]permission
	tools                    map[string]bool
	calm, before             []int // the programs that ran once it was ready, and at the last prompt
}

func (s *session) ID() string                              { id, _ := s.id.Load().(string); return id }
func (s *session) Close()                                  { s.p.Close() }
func (s *session) Events() <-chan provider.Event           { return s.p.Events() }
func (s *session) Reply(string, map[string][]string) error { return provider.ErrStale }

// answerIn is how long the peer has for a reply that is not a turn. Only a test
// changes it.
var answerIn = time.Minute

// quietIn is how long a turn may go on without a word from the peer. Only a test
// changes it.
var quietIn = 30 * time.Minute

// agySignIn is what to know when Antigravity does not get on with its sign-in.
const agySignIn = "Inside its lock it can't reach the keyring of your desktop, and only has the sign-in files ~/.gemini/" + signInNow + " or ~/.gemini/" + signIn + "."

// Only one outbound request can be in flight. Cancellation is a
// notification, and the peer's own requests have a separate id space.
func (s *session) call(method string, params object) error {
	s.next++
	err := s.p.Write(object{"jsonrpc": "2.0", "id": s.next, "method": method, "params": params})
	if err == nil {
		s.pending = method
		s.arm(answerIn)
		s.heard()
	}
	return err
}

// heard begins the wait for the next word of a turn. There is none while the
// person is asked something.
func (s *session) heard() {
	if s.pending != "session/prompt" || s.stopping || s.dead {
		return
	}
	s.disarm()
	if len(s.asks) == 0 {
		s.arm(quietIn)
	}
}

func (s *session) Send(text, others string) error {
	s.mu.Lock()
	defer s.post()
	if len(s.batch) >= 256 {
		return errors.New("ACP window is busy")
	}
	if s.dead {
		return provider.ErrGone
	}
	if !s.ready || s.pending != "" {
		return errors.New("ACP session is not ready for a prompt")
	}
	// With the lock, so that a stop waits for the turn that it is meant for.
	if s.look != nil {
		if err := s.look(); err != nil {
			return err
		}
	}
	var blocks []object
	if others != "" {
		blocks = append(blocks, object{"type": "text", "text": others})
	}
	blocks = append(blocks, object{"type": "text", "text": text})
	s.tools = make(map[string]bool)
	if s.name == "Antigravity" {
		s.before = s.p.Helpers()
	}
	s.emit(provider.TurnStarted{})
	err := s.call("session/prompt", object{"sessionId": s.ID(), "prompt": blocks})
	if err != nil {
		s.finish(provider.TurnEnded{Err: err.Error()})
	}
	return err
}

func (s *session) Interrupt() error {
	s.mu.Lock()
	defer s.post()
	if s.ready && !s.dead && s.pending != "session/prompt" {
		s.renew(s.calm) // what an earlier turn has left running
		return nil
	}
	if s.dead || s.pending != "session/prompt" || s.stopping {
		return nil
	}
	s.stopping = true
	s.arm(2 * time.Second)
	s.withdraw()
	return s.p.Write(object{"jsonrpc": "2.0", "method": "session/cancel", "params": object{"sessionId": s.ID()}})
}

// renew asks for Antigravity to be started again if a program runs that did not
// run when these were noted. Its own stop only ends the turn, and it says
// nothing of the commands that it leaves running.
func (s *session) renew(noted []int) {
	if s.name == "Antigravity" && slices.ContainsFunc(s.p.Helpers(), func(pid int) bool { return !slices.Contains(noted, pid) }) {
		s.emit(provider.Renew{Why: "Antigravity was started again to end what it had left running."})
	}
}

func (s *session) finish(end provider.TurnEnded) {
	s.withdraw()
	for id, active := range s.tools {
		if active {
			s.emit(provider.ToolDone{ID: id, OK: false})
		}
	}
	s.tools = nil
	end.Interrupted = end.Interrupted || s.stopping
	s.stopping = false
	s.emit(end)
}

func (s *session) exit(why string) {
	s.mu.Lock()
	defer s.flush()
	s.disarm()
	s.dead = true
	why = cmp.Or(s.failure, why)
	if (s.pending == "session/set_config_option" && !s.thinking) || s.pending == "session/set_model" {
		s.emit(provider.ModelChanged{Answer: true, For: s.requested, Model: s.model, Refused: cmp.Or(why, s.name+" stopped before answering")})
	}
	if s.pending == "session/prompt" {
		s.finish(provider.TurnEnded{Err: cmp.Or(why, s.name+" stopped before answering")})
	}
	s.emit(provider.Exited{Err: why})
}

func (s *session) SetMode(m provider.Mode) error {
	s.mu.Lock()
	defer s.post()
	if len(s.batch) >= 256 {
		return errors.New("ACP window is busy")
	}
	if s.dead {
		return provider.ErrGone
	}
	e := provider.ModeChanged{Mode: s.mode}
	if m != s.mode {
		e.Refused = "Restart " + s.name + " to change its permission mode"
	}
	s.emit(e)
	return nil
}

func (s *session) SetModel(model string) error {
	s.mu.Lock()
	defer s.post()
	if len(s.batch) >= 256 {
		return errors.New("ACP window is busy")
	}
	if s.dead {
		return provider.ErrGone
	}
	if !s.ready {
		if s.pending == "session/set_config_option" || s.pending == "session/set_model" {
			s.emit(provider.ModelChanged{Answer: true, For: model, Model: s.model, Refused: s.name + " is changing models"})
			return nil
		}
		s.want = model
		return nil
	}
	if s.pending != "" {
		s.emit(provider.ModelChanged{Answer: true, For: model, Model: s.model, Refused: s.name + " is busy"})
		return nil
	}
	return s.choose(model)
}

func (s *session) choose(model string) error {
	if s.name == "Antigravity" && model != "" && (model != s.model || !s.ready && s.resume != "") {
		s.requested = model
		return s.call("session/set_model", object{"sessionId": s.ID(), "modelId": model})
	}
	if s.configID != "" && model != "" && model != s.model {
		s.requested = model
		return s.call("session/set_config_option", object{"sessionId": s.ID(), "configId": s.configID, "value": model})
	}
	reason := ""
	if model != "" && model != s.model {
		reason = s.name + " did not offer a model selector"
	}
	s.emit(provider.ModelChanged{Answer: true, For: model, Model: s.model, Refused: reason})
	s.accept()
	return nil
}

func (s *session) accept() {
	if !s.ready && !s.thought && s.think != "" {
		s.thought = true // once, whatever comes of it
		if v := s.thinkValue(); v != "" && v != s.thinkNow {
			s.thinking = true
			if err := s.call("session/set_config_option", object{"sessionId": s.ID(), "configId": s.thinkID, "value": v}); err != nil {
				s.fail(err.Error())
			}
			return
		} else if v == "" && s.thinkID == "" {
			s.emit(provider.Notice{Text: s.name + " offers no choice of how much it thinks, so it doesn't get the level " + s.think + " and thinks as much as it does by itself."})
		} else if v == "" {
			s.emit(provider.Notice{Text: s.name + " offers no level of thinking at or below " + s.think + ", so it keeps its own."})
		}
	}
	if !s.ready {
		s.ready = true
		if s.name == "Antigravity" {
			s.calm = s.p.Helpers()
		}
		s.emit(provider.Ready{Model: s.model, Models: s.models})
	}
}

type envelope struct {
	JSONRPC            string
	ID, Params, Result json.RawMessage
	Method             string
	Error              *struct {
		Code    int
		Message string
	}
}

func (s *session) receive(raw json.RawMessage) {
	s.mu.Lock()
	defer s.flush()
	var m envelope
	if json.Unmarshal(raw, &m) != nil || m.JSONRPC != "2.0" || s.dead {
		return
	}
	if m.Method != "" {
		if m.ID != nil {
			s.request(m)
		} else if m.Method == "session/update" {
			s.update(m.Params)
		}
		s.heard()
		return
	}
	var reply float64
	if s.pending == "" || json.Unmarshal(m.ID, &reply) != nil || reply != float64(s.next) {
		return
	}
	method := s.pending
	s.disarm()
	s.pending = ""
	var result struct {
		Models struct {
			CurrentModelID  string
			AvailableModels []struct{ ModelID, Name string }
		}
		Modes                 *struct{ CurrentModeID string }
		AgentInfo             struct{ Version string }
		ProtocolVersion       int
		AgentCapabilities     struct{ LoadSession bool }
		SessionID, StopReason string
		ConfigOptions         []configOption
	}
	var why string
	switch {
	case m.Error != nil:
		why = cmp.Or(m.Error.Message, fmt.Sprintf("ACP error %d", m.Error.Code))
	case json.Unmarshal(m.Result, &result) != nil || string(m.Result) == "null":
		why = "Invalid reply from " + s.name + " to " + method
	}
	if m.Error != nil && m.Error.Code == -32000 {
		s.dead = true
		go s.p.Stop()
		if method == "session/prompt" {
			s.finish(provider.TurnEnded{Err: why})
		}
		if (method == "session/set_config_option" && !s.thinking) || method == "session/set_model" {
			s.emit(provider.ModelChanged{Answer: true, For: s.requested, Model: s.model, Refused: why})
		}
		if s.name == "Antigravity" {
			why = strings.TrimSuffix(why, ".") + ". " + agySignIn
		}
		s.emit(provider.SignedOut{Reason: why})
		return
	}
	if method == "session/prompt" {
		end := provider.TurnEnded{Err: why}
		if why == "" {
			switch result.StopReason {
			case "end_turn":
			case "cancelled":
				end.Interrupted = true
			default:
				end.Err = s.name + " stopped: " + cmp.Or(result.StopReason, "missing stop reason")
			}
		}
		if s.stopping || end.Interrupted {
			s.renew(s.before) // first, so that it takes effect with the end of the turn
		}
		s.finish(end)
		return
	}
	if method == "session/set_model" {
		if why == "" {
			s.model = s.requested
		}
		s.emit(provider.ModelChanged{Answer: true, For: s.requested, Model: s.model, Refused: why})
		if why != "" && !s.ready {
			s.fail(why)
			return
		}
		s.accept()
		return
	}
	if method == "session/set_config_option" && s.thinking {
		s.thinking = false
		if why == "" {
			s.configure(result.ConfigOptions)
		} else {
			s.emit(provider.Notice{Text: s.name + " did not take the level of thinking " + s.think + ": " + why})
		}
		s.accept()
		return
	}
	if method == "session/set_config_option" {
		if why == "" {
			s.configure(result.ConfigOptions)
			if s.model != s.requested {
				why = s.name + " did not confirm the requested model"
			}
		}
		s.emit(provider.ModelChanged{Answer: true, For: s.requested, Model: s.model, Refused: why})
		s.accept()
		return
	}
	if method == "session/load" && m.Error != nil && m.Error.Code == -32002 {
		s.emit(provider.Notice{Text: s.name + " could not find the saved conversation. Starting a new one."})
		s.open(false)
		return
	}
	if why != "" {
		s.fail(why)
		return
	}
	if method == "initialize" {
		if result.ProtocolVersion != 1 || (s.name == "OpenCode" && result.AgentInfo.Version != "" && !strings.HasPrefix(result.AgentInfo.Version, "1.")) {
			s.fail(s.name + " did not agree to ACP version 1")
			return
		}
		if s.resume != "" && !result.AgentCapabilities.LoadSession {
			s.emit(provider.Notice{Text: s.name + " cannot load saved conversations. Starting a new one."})
		}
		s.open(s.resume != "" && result.AgentCapabilities.LoadSession)
		return
	}
	if method != "session/set_mode" {
		id := result.SessionID
		if method == "session/load" {
			id = s.resume
		}
		if !safeID.MatchString(id) {
			s.fail(s.name + " returned an invalid session id")
			return
		}
		s.id.Store(id)
		s.configure(result.ConfigOptions)
		if s.name == "OpenCode" && result.Modes != nil && result.Modes.CurrentModeID != "build" {
			if err := s.call("session/set_mode", object{"sessionId": id, "modeId": "build"}); err != nil {
				s.fail(err.Error())
			}
			return
		}
	}
	if s.name == "Antigravity" && result.Models.CurrentModelID != "" {
		s.model = result.Models.CurrentModelID
		s.models = nil
		for _, m := range result.Models.AvailableModels {
			s.models = append(s.models, provider.Model{ID: m.ModelID, Name: m.Name})
		}
	}
	if s.want != "" && (s.want != s.model || s.name == "Antigravity" && method == "session/load") {
		if err := s.choose(s.want); err != nil {
			s.fail(err.Error())
		}
	} else {
		s.accept()
	}
}

func (s *session) open(load bool) {
	method := "session/new"
	params := object{"cwd": s.dir, "mcpServers": s.servers}
	if load {
		method = "session/load"
		params["sessionId"] = s.resume
	}
	if err := s.call(method, params); err != nil {
		s.fail(err.Error())
	}
}

func (s *session) fail(why string) {
	s.dead = true
	go s.p.Stop()
	s.emit(provider.Notice{Bad: true, Text: why})
}

// The model selector may group options by backend.
type configOption struct {
	ID, Category, CurrentValue string
	Options                    []struct {
		Value, Name string
		Options     []struct{ Value, Name string }
	}
}

func (s *session) configure(options []configOption) {
	model := false
	for _, c := range options {
		if c.Category == "thought_level" {
			s.thinkID, s.thinkNow, s.thinks = c.ID, c.CurrentValue, nil
			for _, v := range c.Options {
				if v.Value != "" {
					s.thinks = append(s.thinks, struct{ Value, Name string }{v.Value, v.Name})
				}
				for _, opt := range v.Options {
					s.thinks = append(s.thinks, struct{ Value, Name string }{opt.Value, opt.Name})
				}
			}
			continue
		}
		if model || c.Category != "model" && c.ID != "model" {
			continue
		}
		model = true
		s.model, s.configID = c.CurrentValue, c.ID
		s.models = nil
		for _, v := range c.Options {
			if v.Value != "" {
				s.models = append(s.models, provider.Model{ID: v.Value, Name: v.Name})
			}
			for _, opt := range v.Options {
				s.models = append(s.models, provider.Model{ID: opt.Value, Name: opt.Name})
			}
		}
	}
}

// thinkValue is the tool's own value for the level of thinking that comes
// closest to the one wanted without going above it, by its value or its name.
// It is "" when the tool offers no such choice.
func (s *session) thinkValue() string {
	if s.thinkID == "" {
		return ""
	}
	var names []string
	for _, t := range s.thinks {
		names = append(names, t.Value, t.Name)
	}
	near := provider.Nearest(s.think, names)
	for _, t := range s.thinks {
		if near != "" && (t.Value == near || t.Name == near) {
			return t.Value
		}
	}
	return ""
}

// Publish each transition in order. The window can stop reading while
// it calls Interrupt, so never wait for it with the session locked.
func (s *session) emit(e provider.Event) { s.batch = append(s.batch, e) }

// Window calls return immediately, even if the reader is still sending.
// Only the pipe reader waits for delivery, keeping back pressure on the peer.
func (s *session) post() {
	if s.delivered == nil && len(s.batch) > 0 {
		s.delivered = make(chan struct{})
		go func() { s.mu.Lock(); s.drain() }()
	}
	s.mu.Unlock()
}

func (s *session) flush() {
	if done := s.delivered; done != nil {
		s.mu.Unlock()
		<-done
		return
	}
	s.delivered = make(chan struct{})
	s.drain()
}

func (s *session) drain() {
	for len(s.batch) > 0 {
		batch := s.batch
		s.batch = nil
		s.mu.Unlock()
		for _, e := range batch {
			s.p.Emit(e)
		}
		s.mu.Lock()
	}
	close(s.delivered)
	s.delivered = nil
	s.mu.Unlock()
}

func (s *session) disarm() {
	s.generation++
	if s.timer != nil {
		s.timer.Stop()
	}
}
func (s *session) arm(limit time.Duration) {
	s.disarm()
	n := s.generation
	s.timer = time.AfterFunc(limit, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if n == s.generation && !s.dead {
			why := "ACP request timed out"
			if s.name == "Antigravity" && !s.ready {
				why = "Antigravity did not answer. It may be waiting for a sign-in. " + agySignIn
			}
			s.abort(why)
		}
	})
}
func (s *session) abort(why string) {
	s.dead = true
	s.failure = why
	go s.p.Stop()
}
