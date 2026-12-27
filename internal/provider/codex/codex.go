// Package codex drives the official Codex tool, which is how ChatGPT plans
// work in a terminal, through `codex app-server`: lines of JSON over its
// input and output. Codex does the signing in, the work and the sandboxing;
// this only shows its messages and passes answers on.
package codex

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// Session is a running Codex conversation.
type Session struct {
	p *provider.Pipe
	o provider.Options

	mu       sync.Mutex
	seq      int
	calls    map[int]func(json.RawMessage, string)
	thread   string
	turn     string
	spoken   bool
	busy     bool
	stopping bool
	mode     provider.Mode
	model    string
	pending  map[string]pending
	diffs    map[string]change // file changes by item, for their approvals
	windows  map[string]provider.Window
}

type pending struct {
	id     json.RawMessage
	method string
	perms  json.RawMessage
	noAll  bool // "for this session" is not a valid answer
}

type change struct{ files, diff string }

// policy is how each mode is told to Codex. Both parts are always sent, so a
// looser setting in the person's own Codex config never applies unseen.
func policy(m provider.Mode) (approval, reviewer string) {
	if m == provider.Auto {
		return "on-request", "auto_review"
	}
	return "untrusted", "user"
}

const sandbox = "workspace-write"

// CLIArgs are the arguments for Codex's own screen. Since 0.175 that screen
// no longer takes "untrusted", so asking first is done with a read-only
// sandbox there: Codex can look around by itself, and needs a yes to change
// anything or use the network.
func CLIArgs(resume, model string, m provider.Mode) []string {
	_, reviewer := policy(m)
	box := "read-only"
	if m == provider.Auto {
		box = sandbox
	}
	var a []string
	if resume != "" {
		a = append(a, "resume")
	}
	a = append(a, "--ask-for-approval", "on-request", "--sandbox", box, "-c", fmt.Sprintf("approvals_reviewer=%q", reviewer))
	if model != "" {
		a = append(a, "--model", model)
	}
	if resume != "" {
		a = append(a, resume)
	}
	return a
}

// Start runs Codex.
func Start(o provider.Options) (*Session, error) {
	s := &Session{
		o: o, mode: o.Mode, model: o.Model,
		calls: map[int]func(json.RawMessage, string){}, pending: map[string]pending{},
		diffs: map[string]change{}, windows: map[string]provider.Window{},
	}
	if s.mode == "" {
		s.mode = provider.Ask
	}
	ready := make(chan struct{})
	p, err := provider.StartPipe(o, []string{"app-server"}, func(m json.RawMessage) { <-ready; s.message(m) }, func(e string) { <-ready; s.ended(e) })
	if err != nil {
		return nil, err
	}
	s.p = p
	close(ready)
	return s, s.call("initialize", map[string]any{
		"clientInfo": map[string]any{"name": brand.Name, "title": brand.Title, "version": brand.Version},
	}, func(_ json.RawMessage, e string) {
		if e != "" {
			p.Emit(provider.Notice{Text: "Codex could not start: " + e, Bad: true})
			return
		}
		_ = p.Write(map[string]any{"method": "initialized", "params": map[string]any{}})
		_ = s.call("account/read", map[string]any{"refreshToken": false}, s.account)
	})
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

// newest finds the last conversation held in this folder, which may have been
// in Codex's own screen.
func (s *Session) newest(then func(id string)) {
	_ = s.call("thread/list", map[string]any{"cwd": s.o.Dir, "limit": 1}, func(r json.RawMessage, _ string) {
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

func (s *Session) open(models []provider.Model, plan, resume string) {
	approval, reviewer := policy(s.currentMode())
	params := map[string]any{"cwd": s.o.Dir, "approvalPolicy": approval, "approvalsReviewer": reviewer, "sandbox": sandbox}
	if s.o.Model != "" {
		params["model"] = s.o.Model
	}
	method := "thread/start"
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
			Model string `json:"model"`
		}
		_ = json.Unmarshal(r, &v)
		s.mu.Lock()
		s.thread, s.spoken = v.Thread.ID, resume != ""
		if s.model == "" {
			s.model = v.Model
		}
		s.mu.Unlock()
		s.p.Emit(provider.Ready{Models: models, Model: v.Model, Plan: plan})
	})
}

func (s *Session) currentMode() provider.Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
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

// Send gives Codex a prompt.
func (s *Session) Send(text string) error {
	s.mu.Lock()
	thread, model := s.thread, s.model
	approval, reviewer := policy(s.mode)
	if thread == "" {
		s.mu.Unlock()
		return errors.New("Codex is not ready yet")
	}
	s.busy, s.stopping, s.turn = true, false, ""
	s.mu.Unlock()
	params := map[string]any{
		"threadId": thread, "input": []any{map[string]any{"type": "text", "text": text}},
		"approvalPolicy": approval, "approvalsReviewer": reviewer,
		"sandboxPolicy": map[string]any{"type": "workspaceWrite", "networkAccess": false},
	}
	if model != "" {
		params["model"] = model
	}
	s.p.Emit(provider.TurnStarted{})
	err := s.call("turn/start", params, func(r json.RawMessage, e string) {
		if e != "" {
			s.finish(false, e)
			return
		}
		var v struct {
			Turn struct {
				ID string `json:"id"`
			} `json:"turn"`
		}
		_ = json.Unmarshal(r, &v)
		s.started(v.Turn.ID)
	})
	if err != nil {
		s.finish(false, err.Error())
	}
	return err
}

func (s *Session) started(turn string) {
	s.mu.Lock()
	if !s.busy || turn == "" {
		s.mu.Unlock()
		return
	}
	first := s.turn == ""
	s.turn, s.spoken = turn, true
	stop := s.stopping && first
	s.mu.Unlock()
	if stop { // the person pressed stop before the turn had an id
		_ = s.Interrupt()
	}
}

// Interrupt stops the current work.
func (s *Session) Interrupt() error {
	s.mu.Lock()
	busy, thread, turn := s.busy, s.thread, s.turn
	s.stopping = busy
	s.mu.Unlock()
	if !busy || turn == "" {
		return nil
	}
	return s.call("turn/interrupt", map[string]any{"threadId": thread, "turnId": turn}, nil)
}

// SetModel changes the model for the next prompt.
func (s *Session) SetModel(m string) error {
	s.mu.Lock()
	s.model = m
	s.mu.Unlock()
	s.p.Emit(provider.ModelChanged{Model: m})
	return nil
}

// SetMode changes how much Codex may do without asking, from the next prompt.
func (s *Session) SetMode(m provider.Mode) error {
	s.mu.Lock()
	s.mode = m
	s.mu.Unlock()
	s.p.Emit(provider.ModeChanged{Mode: m})
	return nil
}

func (s *Session) take(id string) (pending, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pending[id]
	delete(s.pending, id)
	return p, ok
}

func (s *Session) answer(id json.RawMessage, result any) error {
	return s.p.Write(map[string]any{"id": id, "result": result})
}

// Approve answers a permission request.
func (s *Session) Approve(id string, d provider.Decision) error {
	p, ok := s.take(id)
	if !ok {
		return provider.ErrStale
	}
	if d == provider.AllowSession && p.noAll {
		d = provider.Allow
	}
	switch p.method {
	case "item/permissions/requestApproval":
		if d == provider.Deny {
			return s.answer(p.id, map[string]any{"permissions": map[string]any{}, "scope": "turn"})
		}
		scope := "turn"
		if d == provider.AllowSession {
			scope = "session"
		}
		return s.answer(p.id, map[string]any{"permissions": p.perms, "scope": scope})
	case "mcpServer/elicitation/request":
		// Forms cannot be filled in here, so these are only ever turned down.
		return s.answer(p.id, map[string]any{"action": "decline"})
	}
	word := map[provider.Decision]string{provider.Deny: "decline", provider.Allow: "accept", provider.AllowSession: "acceptForSession"}[d]
	return s.answer(p.id, map[string]any{"decision": word})
}

// Reply answers a question Codex asked.
func (s *Session) Reply(id string, answers map[string][]string) error {
	p, ok := s.take(id)
	if !ok {
		return provider.ErrStale
	}
	out := map[string]any{}
	for q, a := range answers {
		out[q] = map[string]any{"answers": a}
	}
	return s.answer(p.id, map[string]any{"answers": out})
}

func (s *Session) ended(e string) {
	s.finish(false, "Codex stopped")
	s.p.Emit(provider.Exited{Err: e})
}

func (s *Session) finish(interrupted bool, e string) {
	s.mu.Lock()
	if !s.busy {
		s.mu.Unlock()
		return
	}
	s.busy, s.stopping, s.turn = false, false, ""
	clear(s.diffs)
	s.mu.Unlock()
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

type fileChange struct {
	Path string `json:"path"`
	Diff string `json:"diff"`
	Kind struct {
		Type string `json:"type"`
		Move string `json:"move_path"`
	} `json:"kind"`
}

type item struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Command string          `json:"command"`
	Output  string          `json:"aggregatedOutput"`
	Exit    *int            `json:"exitCode"`
	Status  string          `json:"status"`
	Changes []fileChange    `json:"changes"`
	Server  string          `json:"server"`
	Tool    string          `json:"tool"`
	Query   string          `json:"query"`
	Path    string          `json:"path"`
	Prompt  string          `json:"prompt"`
	Error   json.RawMessage `json:"error"`
}

func (s *Session) notice(method string, raw json.RawMessage) {
	var v struct {
		ThreadID  string          `json:"threadId"`
		ItemID    string          `json:"itemId"`
		Delta     string          `json:"delta"`
		Item      item            `json:"item"`
		RequestID json.RawMessage `json:"requestId"`
		WillRetry bool            `json:"willRetry"`
		Message   string          `json:"message"`
		ToModel   string          `json:"toModel"`
		Changes   []fileChange    `json:"changes"`
		Error     struct {
			Message string `json:"message"`
		} `json:"error"`
		Turn struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		} `json:"turn"`
		Plan []struct {
			Step   string `json:"step"`
			Status string `json:"status"`
		} `json:"plan"`
		RateLimits json.RawMessage `json:"rateLimits"`
		Review     struct {
			Status    string `json:"status"`
			Rationale string `json:"rationale"`
		} `json:"review"`
	}
	_ = json.Unmarshal(raw, &v) // wrong or missing parts stay empty
	s.mu.Lock()
	mine := v.ThreadID == "" || v.ThreadID == s.thread
	s.mu.Unlock()
	if !mine { // a helper agent has its own thread; its steps are nested
		if method == "item/started" {
			if title, diff, ok := describe(s.o.Dir, v.Item); ok {
				s.p.Emit(provider.ToolStarted{ID: v.Item.ID, Title: title, Diff: diff, Nested: true})
			}
		}
		if method == "item/completed" {
			s.completed(v.Item, true)
		}
		return
	}
	switch method {
	case "turn/started":
		s.started(v.Turn.ID)
	case "turn/completed":
		e := ""
		if v.Turn.Error != nil && v.Turn.Status == "failed" {
			e = v.Turn.Error.Message
		}
		s.finish(v.Turn.Status == "interrupted", e)
	case "item/started":
		s.remember(v.Item.ID, v.Item.Changes)
		if title, diff, ok := describe(s.o.Dir, v.Item); ok {
			s.p.Emit(provider.ToolStarted{ID: v.Item.ID, Title: title, Diff: diff})
		}
	case "item/fileChange/patchUpdated":
		s.remember(v.ItemID, v.Changes)
	case "item/agentMessage/delta":
		s.p.Emit(provider.Text{ID: v.ItemID, Delta: v.Delta})
	case "item/commandExecution/outputDelta":
		s.p.Emit(provider.ToolOutput{ID: v.ItemID, Delta: v.Delta})
	case "item/completed":
		s.completed(v.Item, false)
	case "turn/plan/updated":
		var b strings.Builder
		for _, p := range v.Plan {
			mark := map[string]string{"completed": "✓", "inProgress": "✶"}[p.Status]
			if mark == "" {
				mark = "○"
			}
			fmt.Fprintf(&b, "%s %s\n", mark, p.Step)
		}
		s.p.Emit(provider.ToolStarted{ID: "plan", Title: "Update the plan"})
		s.p.Emit(provider.ToolDone{ID: "plan", OK: true, Output: strings.TrimSpace(b.String())})
	case "error":
		if v.WillRetry {
			s.p.Emit(provider.Notice{Text: v.Error.Message + " Trying again."})
		}
	case "serverRequest/resolved":
		if _, ok := s.take(string(v.RequestID)); ok {
			s.p.Emit(provider.Closed{ID: string(v.RequestID)})
		}
	case "account/rateLimits/updated":
		s.limits(v.RateLimits)
	case "account/updated":
		var a struct {
			AuthMode *string `json:"authMode"`
		}
		if json.Unmarshal(raw, &a) == nil && a.AuthMode == nil {
			s.p.Emit(provider.SignedOut{})
		}
	case "model/rerouted":
		s.p.Emit(provider.Notice{Text: "Codex switched to " + v.ToModel + " for this turn."})
	case "warning", "guardianWarning":
		s.p.Emit(provider.Notice{Text: v.Message})
	case "item/autoApprovalReview/completed":
		if v.Review.Status == "denied" || v.Review.Status == "timedOut" {
			s.p.Emit(provider.Notice{Text: strings.TrimSpace("Codex's own reviewer refused a step. " + v.Review.Rationale)})
		}
	case "thread/compacted":
		s.p.Emit(provider.Notice{Text: "Codex shortened the earlier conversation to make room."})
	}
}

func (s *Session) remember(id string, cs []fileChange) {
	if id == "" || len(cs) == 0 {
		return
	}
	files, diff := changes(s.o.Dir, cs, true)
	s.mu.Lock()
	s.diffs[id] = change{files, diff}
	s.mu.Unlock()
}

func (s *Session) completed(it item, nested bool) {
	switch it.Type {
	case "agentMessage":
		if !nested {
			s.p.Emit(provider.TextDone{ID: it.ID, Text: it.Text})
		}
	case "commandExecution":
		ok := it.Status == "completed" && (it.Exit == nil || *it.Exit == 0)
		out := it.Output
		if it.Status == "declined" {
			out = "Not run."
		} else if it.Exit != nil && *it.Exit != 0 {
			out = strings.TrimSpace(out + fmt.Sprintf("\nExit code %d", *it.Exit))
		}
		s.p.Emit(provider.ToolDone{ID: it.ID, OK: ok, Output: out})
	case "fileChange":
		_, diff := changes(s.o.Dir, it.Changes, false)
		out := ""
		if it.Status == "declined" {
			out = "Not changed."
		}
		s.p.Emit(provider.ToolDone{ID: it.ID, OK: it.Status == "completed", Diff: diff, Output: out})
	default:
		if _, _, ok := describe(s.o.Dir, it); ok {
			failed := it.Status == "failed" || (len(it.Error) > 0 && string(it.Error) != "null")
			s.p.Emit(provider.ToolDone{ID: it.ID, OK: !failed})
		}
	}
}

func describe(dir string, it item) (title, diff string, ok bool) {
	switch it.Type {
	case "commandExecution":
		return "Run " + plainCommand(it.Command), "", true
	case "fileChange":
		files, diff := changes(dir, it.Changes, false)
		return "Edit " + strings.ReplaceAll(files, "\n", ", "), diff, true
	case "mcpToolCall":
		return it.Server + ": " + it.Tool, "", true
	case "dynamicToolCall":
		return it.Tool, "", true
	case "webSearch":
		return strings.TrimSpace("Search the web " + it.Query), "", true
	case "imageView":
		return "Look at " + filepath.Base(it.Path), "", true
	case "collabAgentToolCall":
		return strings.TrimSpace("Helper: " + it.Prompt), "", true
	}
	return "", "", false
}

// plainCommand drops the `bash -lc '...'` wrapper from a title. Approvals
// always show the whole command.
func plainCommand(c string) string {
	for _, sh := range []string{"/bin/bash -lc ", "/usr/bin/bash -lc ", "bash -lc ", "/bin/sh -c ", "/usr/bin/zsh -lc ", "/bin/zsh -lc "} {
		if rest, ok := strings.CutPrefix(c, sh); ok {
			if len(rest) > 1 && (rest[0] == '\'' || rest[0] == '"') && rest[len(rest)-1] == rest[0] && !strings.Contains(rest[1:len(rest)-1], string(rest[0])) {
				return rest[1 : len(rest)-1]
			}
			return rest
		}
	}
	return c
}

// changes lists the files and what changes in them. With remarks, it also
// says which of them are outside the agent's folder.
func changes(dir string, cs []fileChange, remarks bool) (files, diff string) {
	var fs, ds []string
	for _, c := range cs {
		name, remark := provider.Place(dir, c.Path)
		switch {
		case c.Kind.Type == "delete":
			name += " (delete)"
		case c.Kind.Type == "add":
			name += " (new)"
		case c.Kind.Move != "":
			to, r := provider.Place(dir, c.Kind.Move)
			name += " → " + to
			if remark == "" {
				remark = r
			}
		}
		fs = append(fs, name)
		if remarks && remark != "" {
			fs = append(fs, remark)
		}
		var keep []string
		for _, l := range strings.Split(strings.TrimRight(c.Diff, "\n"), "\n") {
			if strings.HasPrefix(l, "--- ") || strings.HasPrefix(l, "+++ ") || strings.HasPrefix(l, "diff ") {
				continue
			}
			if c.Kind.Type == "add" && !strings.HasPrefix(c.Diff, "@@") {
				l = "+" + l
			}
			if c.Kind.Type == "delete" && !strings.HasPrefix(c.Diff, "@@") {
				l = "-" + l
			}
			keep = append(keep, l)
		}
		if len(cs) > 1 {
			ds = append(ds, "@@ "+name)
		}
		ds = append(ds, keep...)
	}
	return strings.Join(fs, "\n"), strings.Join(ds, "\n")
}

func (s *Session) limits(raw json.RawMessage) {
	type win struct {
		Used  *float64 `json:"usedPercent"`
		Mins  *float64 `json:"windowDurationMins"`
		Reset *int64   `json:"resetsAt"`
	}
	var v struct {
		LimitID   *string `json:"limitId"`
		Primary   *win    `json:"primary"`
		Secondary *win    `json:"secondary"`
	}
	if json.Unmarshal(raw, &v) != nil || (v.LimitID != nil && *v.LimitID != "" && *v.LimitID != "codex") {
		return // a separate allowance for one model, not the plan's own
	}
	s.mu.Lock()
	for i, w := range []*win{v.Primary, v.Secondary} {
		if w == nil || w.Used == nil {
			continue
		}
		name := []string{"5h", "7d"}[i]
		if w.Mins != nil && *w.Mins > 0 {
			name = span(*w.Mins)
		}
		x := provider.Window{Name: name, Used: math.Min(1, math.Max(0, *w.Used/100))}
		if w.Reset != nil && *w.Reset > 0 {
			x.Resets = time.Unix(*w.Reset, 0)
		} else {
			x.Resets = s.windows[name].Resets
		}
		s.windows[name] = x
	}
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

func span(mins float64) string {
	h := int(math.Round(mins / 60))
	if h >= 24 {
		return fmt.Sprintf("%dd", int(math.Round(float64(h)/24)))
	}
	return fmt.Sprintf("%dh", max(1, h))
}

func (s *Session) request(id json.RawMessage, method string, raw json.RawMessage) {
	var v struct {
		ItemID  string          `json:"itemId"`
		Kind    string          `json:"kind"`
		Command *string         `json:"command"`
		Cwd     string          `json:"cwd"`
		Reason  string          `json:"reason"`
		Root    string          `json:"grantRoot"`
		Perms   json.RawMessage `json:"permissions"`
		Network *struct {
			Host     string `json:"host"`
			Protocol string `json:"protocol"`
		} `json:"networkApprovalContext"`
		Questions []struct {
			ID       string `json:"id"`
			Header   string `json:"header"`
			Question string `json:"question"`
			Secret   bool   `json:"isSecret"`
			Options  []struct {
				Label       string `json:"label"`
				Description string `json:"description"`
			} `json:"options"`
		} `json:"questions"`
		ServerName string `json:"serverName"`
		Message    string `json:"message"`
	}
	bad := json.Unmarshal(raw, &v) != nil
	key := string(id)
	a := provider.Approval{ID: key, Reason: v.Reason}
	p := pending{id: id, method: method, perms: v.Perms}
	switch {
	case bad:
		_ = s.p.Write(map[string]any{"id": id, "error": map[string]any{"code": -32602, "message": "harness could not read this request"}})
		return
	case method == "item/commandExecution/requestApproval":
		a.Question, a.Session = "Run this command?", "this same command"
		if v.Command != nil {
			a.Subject = *v.Command
		}
		if v.Cwd != "" && v.Cwd != s.o.Dir {
			a.Reason = strings.TrimSpace(a.Reason + "\nIn the folder " + v.Cwd)
		}
		switch v.Kind {
		case "writeStdin":
			a.Question, a.Session = "Send this to a running command?", ""
		case "humanCommand":
			a.Session = ""
		}
		if v.Network != nil {
			a.Question, a.Session = "Allow network access?", "this address"
			a.Subject = strings.TrimSpace(v.Network.Protocol + " " + v.Network.Host + "\n" + a.Subject)
		}
		if a.Subject == "" {
			a.Subject = "(Codex did not say which command)"
		}
	case method == "item/fileChange/requestApproval":
		s.mu.Lock()
		c := s.diffs[v.ItemID]
		s.mu.Unlock()
		a.Question, a.Subject, a.Diff, a.Session = "Make these edits?", c.files, c.diff, "edits to these files"
		if c.files == "" {
			a.Subject = "(Codex did not say which files)"
		}
		if v.Root != "" {
			a.Reason = strings.TrimSpace(a.Reason + "\nThis also allows changes anywhere in " + v.Root)
		}
	case method == "item/permissions/requestApproval":
		a.Question, a.Subject, a.Session = "Give extra access?", permissions(v.Perms), "this access"
	case method == "item/tool/requestUserInput" && len(v.Questions) > 0:
		q := provider.Question{ID: key}
		for _, x := range v.Questions {
			it := provider.QuestionItem{ID: x.ID, Header: x.Header, Text: x.Question, Secret: x.Secret}
			for _, o := range x.Options {
				it.Options = append(it.Options, provider.Option{Label: o.Label, About: o.Description})
			}
			q.Items = append(q.Items, it)
		}
		s.mu.Lock()
		s.pending[key] = p
		s.mu.Unlock()
		s.p.Emit(q)
		return
	case method == "mcpServer/elicitation/request":
		_ = s.answer(id, map[string]any{"action": "decline"})
		s.p.Emit(provider.Notice{Text: fmt.Sprintf("The %s server asked for details in a form. harness can't show forms, so it said no. Switch this tile to its own CLI for that.", v.ServerName)})
		return
	default:
		// Every request must get an answer or Codex waits for ever.
		_ = s.p.Write(map[string]any{"id": id, "error": map[string]any{"code": -32601, "message": "harness does not support this request"}})
		return
	}
	p.noAll = a.Session == ""
	s.mu.Lock()
	s.pending[key] = p
	s.mu.Unlock()
	s.p.Emit(a)
}

// permissions lists requested access in plain words. Anything it does not
// know is shown as it came, never left out.
func permissions(raw json.RawMessage) string {
	var v map[string]json.RawMessage
	if json.Unmarshal(raw, &v) != nil || len(v) == 0 {
		return string(raw)
	}
	var out []string
	for k, r := range v {
		if string(r) == "null" {
			continue
		}
		if k == "network" && strings.Contains(string(r), `"enabled":true`) {
			out = append(out, "Use the network")
			continue
		}
		out = append(out, k+": "+string(r))
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}
