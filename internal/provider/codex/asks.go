package codex

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// asyncAsk is the method of a question that Codex put into a message. It goes
// on working, so there is no request that waits for the answer.
const asyncAsk = "async question"

// pending is something the person was asked and has not answered yet.
type pending struct {
	id     json.RawMessage
	method string
	perms  json.RawMessage
	items  []provider.QuestionItem // of an async question
	noAll  bool                    // "for this session" is not a valid answer
	onlyNo bool
}

func (s *Session) take(id string) (pending, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pending[id]
	delete(s.pending, id)
	return p, ok
}

func (s *Session) keep(id string, p pending) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending[id] = p
}

func (s *Session) answer(id json.RawMessage, result any) error {
	return s.p.Write(map[string]any{"id": id, "result": result})
}

// refuse answers a request that harness can't put before the person. Without
// an answer Codex would wait for ever.
func (s *Session) refuse(id json.RawMessage, code int, why string) {
	_ = s.p.Write(map[string]any{"id": id, "error": map[string]any{"code": code, "message": why}})
}

// Approve answers an approval.
func (s *Session) Approve(id string, d provider.Decision) error {
	p, ok := s.take(id)
	if !ok {
		return provider.ErrStale
	}
	if p.onlyNo {
		d = provider.Deny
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
		switch d {
		case provider.Allow:
			return s.answer(p.id, map[string]any{"action": "accept"})
		case provider.AllowSession:
			return s.answer(p.id, map[string]any{"action": "accept", "_meta": map[string]any{"persist": "session"}})
		}
		return s.answer(p.id, map[string]any{"action": "decline"})
	}
	word := map[provider.Decision]string{provider.Deny: "decline", provider.Allow: "accept", provider.AllowSession: "acceptForSession"}[d]
	return s.answer(p.id, map[string]any{"decision": word})
}

// Reply answers questions by their id.
func (s *Session) Reply(id string, answers map[string][]string) error {
	p, ok := s.take(id)
	if !ok {
		return provider.ErrStale
	}
	if p.method == asyncAsk {
		return s.replyLater(p.items, answers)
	}
	out := map[string]any{}
	for q, a := range answers {
		out[q] = map[string]any{"answers": a}
	}
	return s.answer(p.id, map[string]any{"answers": out})
}

// askLater puts the questions in a message before the person. Codex doesn't
// wait for the answer, so they stay open when the turn ends.
func (s *Session) askLater(it item) {
	q := provider.Question{ID: "ask:" + it.ID}
	for i, x := range it.Questions {
		qi := provider.QuestionItem{ID: fmt.Sprint(i + 1), Text: x.Title}
		for _, o := range x.Options {
			qi.Options = append(qi.Options, provider.Option{Label: o})
		}
		q.Items = append(q.Items, qi)
	}
	s.keep(q.ID, pending{method: asyncAsk, items: q.Items})
	s.p.Emit(q)
}

// replyLater sends the answers as words of the person: into the running turn,
// or as a new prompt when there is none.
func (s *Session) replyLater(items []provider.QuestionItem, answers map[string][]string) error {
	var parts []string
	for _, it := range items {
		parts = append(parts, it.Text+"\n"+strings.Join(answers[it.ID], ", "))
	}
	text := strings.Join(parts, "\n\n")
	s.mu.Lock()
	thread, turn := s.thread, s.turns[s.thread]
	s.mu.Unlock()
	if turn == "" {
		return s.Send(text)
	}
	return s.call("turn/steer", map[string]any{"threadId": thread, "expectedTurnId": turn, "input": input(text)}, func(_ json.RawMessage, e string) {
		if e != "" {
			_ = s.Send(text) // the turn ended in this moment
		}
	})
}

// request is everything Codex asks for. Each approval shows all that Codex
// told about what a yes would do.
func (s *Session) request(id json.RawMessage, method string, raw json.RawMessage) {
	var v struct {
		ThreadID string          `json:"threadId"`
		ItemID   string          `json:"itemId"`
		Kind     string          `json:"kind"`
		Command  string          `json:"command"`
		Cwd      string          `json:"cwd"`
		Reason   string          `json:"reason"`
		Root     string          `json:"grantRoot"`
		Perms    json.RawMessage `json:"permissions"`
		Network  *struct {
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
		Server  string `json:"serverName"`
		Message string `json:"message"`
		Meta    struct {
			Kind    string          `json:"codex_approval_kind"`
			Persist []string        `json:"persist"`
			Tool    string          `json:"tool_name"`
			About   string          `json:"tool_description"`
			Params  json.RawMessage `json:"tool_params"`
		} `json:"_meta"`
	}
	if json.Unmarshal(raw, &v) != nil {
		s.refuse(id, -32602, "harness could not read this request")
		return
	}
	key := string(id)
	s.mu.Lock()
	about := s.steps[v.ItemID]
	helper := v.ThreadID != "" && v.ThreadID != s.thread
	s.mu.Unlock()

	a := provider.Approval{ID: key}
	why := []string{v.Reason}
	switch {
	case method == "item/commandExecution/requestApproval":
		a.Question, a.Subject, a.Session = "Run this command?", v.Command, "this same command"
		if v.Cwd != "" && v.Cwd != s.o.Dir {
			why = append(why, "In the folder "+v.Cwd)
		}
		switch {
		case v.Network != nil:
			a.Question, a.Session = "Allow network access?", "this address"
			a.Subject = strings.TrimSpace(v.Network.Protocol + " " + v.Network.Host + "\n" + v.Command)
		case v.Command == "":
			a.Subject, a.OnlyNo = "(Codex did not say which command)", true
		case v.Kind == "writeStdin":
			a.Question, a.Session = "Send this to a running command?", ""
			why = append(why, "It goes to: "+cmp.Or(about.command, "(Codex did not say which command)"))
		default:
			// Codex doesn't say here if it keeps its sandbox for this one.
			why = append(why, "If you say yes, Codex may run this without its sandbox. It can then change any file and use the network.")
		}
		if v.Kind == "humanCommand" {
			a.Session = ""
		}
	case method == "item/fileChange/requestApproval":
		a.Question, a.Subject, a.Diff, a.Session = "Make these edits?", about.files, about.diff, "edits to these files"
		if about.files == "" {
			a.Subject, a.OnlyNo = "(Codex did not say which files)", true
		}
		if v.Root != "" {
			why = append(why, "This also allows changes anywhere in "+v.Root)
		}
	case method == "item/permissions/requestApproval":
		a.Question, a.Subject, a.Session = "Give extra access?", permissions(v.Perms), "this access"
		if a.Subject == "" {
			a.Subject, a.OnlyNo = "(Codex did not say which access)", true
		}
	case method == "mcpServer/elicitation/request" && v.Meta.Kind == "mcp_tool_call":
		a.Question, a.Subject = "Use this tool?", v.Server+": "+v.Meta.Tool+arguments(v.Meta.Params)
		why = append(why, v.Meta.About)
		if slices.Contains(v.Meta.Persist, "session") {
			a.Session = "this tool, with any values"
		}
		if v.Server == "" || v.Meta.Tool == "" {
			a.Subject, a.OnlyNo = "(Codex did not say which tool)", true
			why = append(why, v.Message)
		}
	case method == "mcpServer/elicitation/request":
		_ = s.answer(id, map[string]any{"action": "decline"})
		s.p.Emit(provider.Notice{Text: fmt.Sprintf("The %s server asked for details in a form. harness can't show forms, so it said no. Switch this tile to its own CLI for that.", v.Server)})
		return
	case method == "item/tool/requestUserInput" && len(v.Questions) > 0:
		q := provider.Question{ID: key}
		for _, x := range v.Questions {
			it := provider.QuestionItem{ID: x.ID, Header: x.Header, Text: x.Question, Secret: x.Secret}
			for _, o := range x.Options {
				it.Options = append(it.Options, provider.Option{Label: o.Label, About: o.Description})
			}
			q.Items = append(q.Items, it)
		}
		s.keep(key, pending{id: id, method: method})
		s.p.Emit(q)
		return
	default:
		s.refuse(id, -32601, "harness does not support this request")
		return
	}
	if helper {
		why = append(why, "A helper agent asks for this.")
	}
	if a.OnlyNo {
		a.Session = ""
	}
	a.Reason = strings.Join(slices.DeleteFunc(why, func(l string) bool { return l == "" }), "\n")
	s.keep(key, pending{id: id, method: method, perms: v.Perms, noAll: a.Session == "", onlyNo: a.OnlyNo})
	s.p.Emit(a)
}

// arguments writes what an external tool would be called with, one value to a
// line.
func arguments(raw json.RawMessage) string {
	var b bytes.Buffer
	if s := string(raw); s == "" || s == "null" || s == "{}" || json.Indent(&b, raw, "", "  ") != nil {
		return ""
	}
	return "\n" + b.String()
}

// permissions lists requested access in plain words. Anything it does not
// know is shown as it came, never left out.
func permissions(raw json.RawMessage) string {
	var v map[string]json.RawMessage
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	var out []string
	for k, r := range v {
		switch {
		case string(r) == "null":
		case k == "network" && string(r) == `{"enabled":true}`:
			out = append(out, "Use the network")
		default:
			out = append(out, k+": "+string(r))
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}
