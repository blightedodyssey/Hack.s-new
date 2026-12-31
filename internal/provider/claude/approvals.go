package claude

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// pending is a question that waits for the person.
type pending struct {
	input   json.RawMessage
	session []map[string]any // what "yes for this session" adds, if offered
	stopped bool             // the person has stopped Claude Code since then
}

// take returns a question that gets its answer. After a stop that can only be a
// no. The question stays until Claude Code takes it back.
func (s *Session) take(id string, no bool) (pending, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pending[id]
	if p.stopped && !no {
		return p, false
	}
	delete(s.pending, id)
	return p, ok
}

func (s *Session) respond(id string, body map[string]any) error {
	return s.p.Write(map[string]any{"type": "control_response", "response": map[string]any{
		"subtype": "success", "request_id": id, "response": body,
	}})
}

// refuse answers a request that Border-line can't put before the person. Every
// request must get an answer or Claude Code waits for ever.
func (s *Session) refuse(id, why string) {
	_ = s.p.Write(map[string]any{"type": "control_response", "response": map[string]any{
		"subtype": "error", "request_id": id, "error": why,
	}})
}

// Approve answers a permission request.
func (s *Session) Approve(id string, d provider.Decision) error {
	p, ok := s.take(id, d == provider.Deny)
	if !ok {
		return provider.ErrStale
	}
	if d == provider.Deny {
		return s.respond(id, map[string]any{"behavior": "deny", "message": "The person said no to this. Do not try it another way. Ask them what they would like instead."})
	}
	body := map[string]any{"behavior": "allow", "updatedInput": p.input}
	if d == provider.AllowSession && len(p.session) > 0 {
		body["updatedPermissions"] = p.session
	}
	return s.respond(id, body)
}

// Reply answers a question Claude Code asked.
func (s *Session) Reply(id string, answers map[string][]string) error {
	p, ok := s.take(id, false)
	if !ok {
		return provider.ErrStale
	}
	input := fields(p.input)
	out := map[string]string{}
	for q, a := range answers {
		out[q] = strings.Join(a, ", ")
	}
	input["answers"] = out
	return s.respond(id, map[string]any{"behavior": "allow", "updatedInput": input})
}

// permission is Claude Code asking whether it may use a tool.
type permission struct {
	Subtype     string          `json:"subtype"`
	Tool        string          `json:"tool_name"`
	Input       json.RawMessage `json:"input"`
	Suggestions []suggestion    `json:"permission_suggestions"`
	Reason      string          `json:"decision_reason"`
	ReasonType  string          `json:"decision_reason_type"`
	Blocked     string          `json:"blocked_path"` // the file it is about, also inside the folder
	Helper      string          `json:"agent_id"`     // who asks, when it is not Claude Code itself
	// Only this one call may be allowed.
	NoRule    bool `json:"suppress_always_allow_rule"`
	Unchecked bool `json:"auto_mode_unchecked"`
	Server    struct {
		Name   string `json:"name"`
		Source string `json:"source"` // "sdk" is the program that started Claude Code
	} `json:"mcp_server"`
}

// suggestion is a change of permissions that Claude Code would make for "do
// not ask again".
type suggestion struct {
	Type     string `json:"type"`
	Behavior string `json:"behavior"`
	Mode     string `json:"mode"`
	Rules    []rule `json:"rules"`
}

type rule struct {
	Tool    string `json:"toolName"`
	Content string `json:"ruleContent,omitempty"`
}

func (s *Session) request(id string, raw json.RawMessage) {
	if _, twice := s.take(id, true); twice {
		// A yes to the one could count for the other, so both get a no.
		const why = "Border-line got two requests with this id"
		s.refuse(id, why)
		s.refuse(id, why)
		s.p.Emit(provider.Closed{ID: id})
		s.p.Emit(provider.Notice{Text: provider.NotShown("Claude Code", "two requests with one id")})
		return
	}
	var r permission
	err := json.Unmarshal(raw, &r)
	if r.Subtype == "elicitation" { // an MCP server wants something from the person
		var e struct {
			Server  string `json:"mcp_server_name"`
			Message string `json:"message"`
			URL     string `json:"url"`
		}
		_ = json.Unmarshal(raw, &e)
		_ = s.respond(id, map[string]any{"action": "decline"})
		s.p.Emit(provider.Notice{Text: provider.NoForm(e.Server, e.Message, e.URL)})
		return
	}
	if r.Subtype == "mcp_message" && len(s.o.Tools) > 0 {
		s.serve(id, raw)
		return
	}
	if err != nil || r.Subtype != "can_use_tool" || r.Tool == "" || fields(r.Input) == nil {
		s.refuse(id, "Border-line does not support this request")
		s.p.Emit(provider.Notice{Text: provider.NotShown("Claude Code", r.Subtype)})
		return
	}
	if s.own(r) {
		_ = s.respond(id, map[string]any{"behavior": "allow", "updatedInput": r.Input})
		return
	}
	p := pending{input: r.Input}
	if r.Tool == "AskUserQuestion" {
		if items, err := questions(r.Input); err == nil {
			s.wait(id, p)
			s.p.Emit(provider.Question{ID: id, Items: items})
			return
		}
	}
	a := approval(s.o.Dir, s.skills, r)
	a.ID = id
	a.Files, a.Writes = changed(r), file(r) != ""
	rules, covers := forSession(s.o.Dir, r)
	if len(rules) > 0 {
		a.Session = covers
		p.session = []map[string]any{{"type": "addRules", "behavior": "allow", "destination": "session", "rules": rules}}
	}
	s.wait(id, p)
	s.p.Emit(a)
}

func (s *Session) wait(id string, p pending) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.stopped = s.halting.Load()
	s.pending[id] = p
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
				Preview     string `json:"preview"`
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
			it.Options = append(it.Options, provider.Option{Label: o.Label, About: o.Description, Preview: o.Preview})
		}
		out = append(out, it)
	}
	return out, nil
}

// wide are the tools where a rule for the whole tool would allow nearly
// everything.
var wide = map[string]bool{"Bash": true, "PowerShell": true, "Read": true, "Edit": true, "MultiEdit": true, "Write": true, "NotebookEdit": true}

// forSession picks the rules that "yes for this session" adds, and says what
// they cover. Without rules the choice is not offered.
//
// Claude Code also suggests to add a folder, or to switch to its acceptEdits
// mode. Those are never passed on: in that mode rm and mv run unasked too.
func forSession(dir string, r permission) (rules []rule, covers string) {
	if r.NoRule || r.Unchecked {
		return nil, ""
	}
	var said []string
	for _, u := range r.Suggestions {
		switch {
		case u.Type == "addRules" && u.Behavior == "allow":
			for _, x := range u.Rules {
				switch {
				case x.Tool == "", strings.Trim(x.Content, " :*/") == "" && (x.Content != "" || wide[x.Tool]):
					return nil, "" // every command, or every file
				case x.Content == "":
					said = append(said, "every use of "+toolName(x.Tool))
				default:
					said = append(said, x.Tool+": "+x.Content)
				}
				rules = append(rules, x)
			}
		case u.Type == "setMode" && u.Mode == "acceptEdits" && file(r) != "" && r.ReasonType != "safetyCheck":
			// Claude Code asks every time about files such as .git/config, so
			// for those a rule would promise too much.
			if x, ok := folderRule(dir, file(r)); ok {
				rules = append(rules, x)
				said = append(said, "edits and new files in this agent's folder, also when a command such as echo writes them")
			}
		}
	}
	// Only shorten one rule for the exact command the person is reading.
	// A shorter or wider pattern, a different tool or another rule must be shown in full.
	if len(rules) == 1 && rules[0].Tool == r.Tool && (r.Tool == "Bash" || r.Tool == "PowerShell") {
		text := rules[0].Content
		if (len(text) > 80 || strings.Contains(text, "\n")) && text == str(fields(r.Input), "command") {
			if strings.Contains(text, "*") {
				return rules, "this command, as a pattern"
			}
			return rules, "this same command"
		}
	}
	return rules, strings.Join(said, ", ")
}

// folderRule allows Claude Code to change files in the agent's folder. It does
// not cover commands that delete or move them.
func folderRule(dir, file string) (rule, bool) {
	real, err := filepath.EvalSymlinks(dir) // rules are compared with the real path
	if _, outside := provider.Place(dir, file); err != nil || outside != "" || real == "/" {
		return rule{}, false
	}
	// Claude Code would read these in the folder's own name as a pattern, which
	// could match other folders.
	if strings.ContainsAny(real, `*?[]\`) || strings.HasSuffix(real, " ") {
		return rule{}, false
	}
	return rule{Tool: "Edit", Content: "/" + real + "/**"}, true
}

// changed are the files that a yes to this request changes, when that is all it
// does. What Claude Code asks about for its own safety is left to the person.
func changed(r permission) []string {
	name := file(r)
	if name == "" || r.ReasonType == "safetyCheck" {
		return nil
	}
	if r.Blocked != "" && r.Blocked != name {
		return []string{name, r.Blocked}
	}
	return []string{name}
}
