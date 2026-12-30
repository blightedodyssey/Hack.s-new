package acp

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

type tool struct {
	ToolCallID, Name, Kind, Title, Status string
	RawInput                              json.RawMessage
	Content                               []struct {
		Type, Path, OldText, NewText string
		Content                      struct{ Type, Text string }
	}
}

func (s *session) update(params json.RawMessage) {
	var v struct {
		SessionID string
		Update    struct {
			SessionUpdate, MessageID, CurrentModeID string
			Content                                 json.RawMessage
			ConfigOptions                           []configOption
			Used, Size                              float64
		}
	}
	// session/load replays history before it returns. Those messages
	// aren't a new turn and must not open approvals or append text.
	if json.Unmarshal(params, &v) != nil || s.ID() == "" || v.SessionID != s.ID() {
		return
	}
	u := v.Update
	if s.name == "OpenCode" && u.SessionUpdate == "current_mode_update" && u.CurrentModeID != "build" && s.pending != "session/set_mode" {
		s.abort("OpenCode changed permission modes")
		return
	}
	if u.SessionUpdate == "config_option_update" {
		old := s.model
		s.configure(u.ConfigOptions)
		if old != s.model && s.pending != "session/set_config_option" {
			s.emit(provider.ModelChanged{Model: s.model})
		}
		return
	}
	if s.pending != "session/prompt" || s.stopping {
		return
	}
	switch u.SessionUpdate {
	case "usage_update":
		if u.Size > 0 && u.Used >= 0 {
			s.emit(provider.Context{Used: min(1, u.Used/u.Size)})
		}
	case "agent_message_chunk":
		var block struct{ Type, Text string }
		if json.Unmarshal(u.Content, &block) == nil && block.Type == "text" {
			// Without a name, a message ends where a step begins.
			id := cmp.Or(u.MessageID, fmt.Sprintf("acp-%d-%d", s.next, s.part))
			s.emit(provider.Text{ID: id, Delta: block.Text})
		}
	case "tool_call", "tool_call_update":
		var data struct{ Update tool }
		if json.Unmarshal(params, &data) == nil {
			s.step(data.Update)
		}
	}
}

func (s *session) step(t tool) {
	id := t.ToolCallID
	if id == "" {
		return
	}
	if active, seen := s.tools[id]; !seen {
		if len(s.tools) >= 1024 || len(id) > 1024 {
			s.abort("Too many ACP tools")
			return
		}
		s.tools[id] = true
		s.part++
		s.emit(provider.ToolStarted{ID: id, Title: cmp.Or(t.Title, t.Kind, s.name+" tool")})
	} else if !active {
		return
	}
	var output, diff strings.Builder
	for _, c := range t.Content {
		switch c.Type {
		case "content":
			if c.Content.Type == "text" {
				output.WriteString(c.Content.Text)
			}
		case "diff":
			name, note := provider.Place(s.dir, c.Path)
			fmt.Fprintln(&diff, name, note)
			diff.WriteString(provider.Diff(c.OldText, c.NewText))
		}
	}
	if t.Status == "completed" || t.Status == "failed" {
		s.tools[id] = false
		for key, a := range s.asks {
			if a.tool == id {
				s.cancel(key, a)
			}
		}
		s.emit(provider.ToolDone{ID: id, OK: t.Status == "completed", Output: output.String(), Diff: diff.String()})
	} else if output.Len() > 0 {
		s.emit(provider.ToolOutput{ID: id, Delta: output.String()})
	}
}

type permission struct {
	id                any // Compare decoded ids, including escaped strings and equivalent numbers.
	rpc               json.RawMessage
	tool, allow, deny string
}

func (s *session) request(m envelope) {
	var id any
	if json.Unmarshal(m.ID, &id) != nil {
		return
	}
	switch id.(type) {
	case string, float64:
	default:
		s.reject(m)
		return
	}
	for key, a := range s.asks {
		if a.id == id {
			s.cancel(key, a)
			s.reject(m)
			return
		}
	}
	if m.Method != "session/request_permission" {
		s.reject(m)
		return
	}
	var p struct {
		SessionID string
		ToolCall  tool
		Options   []struct{ Kind, OptionID string }
	}
	if json.Unmarshal(m.Params, &p) != nil || s.pending != "session/prompt" || s.stopping || p.SessionID != s.ID() || p.ToolCall.ToolCallID == "" {
		s.reject(m)
		return
	}
	t := p.ToolCall
	if active, seen := s.tools[t.ToolCallID]; seen && !active {
		s.reject(m)
		return
	}
	for key, a := range s.asks {
		if a.tool == t.ToolCallID {
			s.cancel(key, a)
			s.reject(m)
			return
		}
	}
	if len(s.asks) >= 64 || len(m.ID) > 1024 || len(t.ToolCallID) > 1024 {
		s.abort("Too many ACP questions")
		return
	}
	a := permission{id: id, rpc: m.ID, tool: t.ToolCallID}
	seen := map[string]bool{}
	for _, v := range p.Options {
		if v.OptionID == "" || len(v.OptionID) > 1024 || seen[v.OptionID] || v.Kind == "allow_once" && a.allow != "" || v.Kind == "reject_once" && a.deny != "" {
			s.reject(m)
			return
		}
		seen[v.OptionID] = true
		switch v.Kind {
		case "allow_once":
			a.allow = v.OptionID
		case "reject_once":
			a.deny = v.OptionID
		}
	}
	// agy names the tool that asks. What it asks is read by that name.
	if s.name == "Antigravity" && t.Name != "" {
		q := antigravity(t, s.dir)
		if !q.yes {
			a.allow = ""
		}
		s.serial++
		key := "permission-" + strconv.Itoa(s.serial)
		s.asks[key] = a
		s.emit(provider.Approval{ID: key, Question: q.question, Reason: q.reason, Subject: q.subject, Diff: q.diff, Warning: q.warning, OnlyNo: a.allow == ""})
		return
	}
	// A title or a pattern can describe more than one command. Offer
	// yes only for a single explicit command, never for a lasting grant.
	subject, ok := command(t)
	if s.name == "Antigravity" && t.Kind == "mcp" {
		var call struct {
			Server, Tool string
			Arguments    map[string]any
		}
		if noRepeats(t.RawInput) && json.Unmarshal(t.RawInput, &call) == nil && call.Server != "" && call.Tool != "" && call.Arguments != nil {
			subject, ok = string(t.RawInput), true
		}
	}
	if !ok && completeInput(t, s.dir) {
		subject, ok = string(t.RawInput), true
	}
	if !ok {
		a.allow = ""
		subject = string(m.Params)
	}
	s.serial++
	key := "permission-" + strconv.Itoa(s.serial)
	s.asks[key] = a
	approval := provider.Approval{ID: key, Question: "Allow this " + s.name + " action?", Reason: t.Title, Subject: subject, OnlyNo: a.allow == ""}
	if ok && t.Kind == "execute" {
		approval.Question = "Commands can change files outside this folder. " + approval.Question
	}
	if ok && t.Kind == "edit" {
		var edit struct {
			Path, FilePath, OldString, NewString string
			Content                              *string
		}
		json.Unmarshal(t.RawInput, &edit)
		file := cmp.Or(edit.Path, edit.FilePath)
		name, note, warning := provider.CheckPath(s.dir, file)
		if note != "" {
			approval.Question = note + " " + approval.Question
		}
		approval.Warning = warning
		if edit.Content != nil {
			// A whole file takes the place of the one that is there, so show
			// that one as what goes.
			old, remark := provider.Replaced(s.dir, file)
			edit.OldString, edit.NewString = old, *edit.Content
			if remark != "" {
				approval.Reason = strings.TrimSpace(approval.Reason + "\n" + remark)
			}
		}
		approval.Diff = name + "\n" + provider.Diff(edit.OldString, edit.NewString)
	}
	s.emit(approval)
}

// noRepeats reports whether no object in a text has a key twice. Which of the two
// counts is up to whoever reads it. At the top, two that differ only in capitals
// are the same here too.
func noRepeats(raw json.RawMessage) bool {
	d := json.NewDecoder(strings.NewReader(string(raw)))
	var value func(depth int) bool
	value = func(depth int) bool {
		tok, err := d.Token()
		if err != nil {
			return false
		}
		open, ok := tok.(json.Delim)
		if !ok {
			return true
		}
		seen := map[string]bool{}
		for d.More() {
			if open == '{' {
				key, err := d.Token()
				name, ok := key.(string)
				if !ok || err != nil {
					return false
				}
				if depth == 0 {
					name = strings.ToLower(name)
				}
				if seen[name] {
					return false
				}
				seen[name] = true
			}
			// Deeper ones than these can't be read at a glance anyway.
			if depth > 100 || !value(depth+1) {
				return false
			}
		}
		_, err = d.Token()
		return err == nil
	}
	return value(0)
}

// OpenCode also sends a description and cwd with shell requests. Show
// every field. Never let a repeated key change the action after review.
func completeInput(t tool, dir string) bool {
	d := json.NewDecoder(strings.NewReader(string(t.RawInput)))
	if tok, _ := d.Token(); tok != json.Delim('{') {
		return false
	}
	fields := map[string]string{}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if !ok || err != nil {
			return false
		}
		if _, seen := fields[name]; seen {
			return false
		}
		var v any
		if d.Decode(&v) != nil {
			return false
		}
		switch value := v.(type) {
		case string:
			if name == "replaceAll" || name == "background" || name == "timeout" || name == "Overwrite" {
				return false
			}
			fields[name] = value
		case bool:
			if !(t.Kind == "execute" && name == "background" || t.Kind == "edit" && (name == "replaceAll" || name == "Overwrite")) {
				return false
			}
			fields[name] = "bool"
		case float64:
			if t.Kind != "execute" || name != "timeout" || value <= 0 {
				return false
			}
			fields[name] = "number"
		default:
			return false
		}
	}
	switch t.Kind {
	case "execute":
		for k, v := range fields {
			switch k {
			case "command", "timeout", "background":
			case "description":
				if v == "" {
					return false
				}
			case "cwd", "workdir":
				if v != dir {
					return false
				}
			default:
				return false
			}
		}
		return strings.TrimSpace(fields["command"]) != ""
	case "edit":
		// Antigravity writes a whole file with its names in capitals. It may say
		// whether one that is there may be replaced, and leaves that out for a
		// new file.
		if _, content := fields["Content"]; content {
			if _, path := fields["Path"]; path {
				_, over := fields["Overwrite"]
				n := 2
				if over {
					n = 3
				}
				return len(fields) == n && strings.TrimSpace(fields["Path"]) != ""
			}
		}
		if _, over := fields["Overwrite"]; over {
			return false
		}
		if strings.TrimSpace(cmp.Or(fields["path"], fields["filePath"])) == "" {
			return false
		}
		_, write := fields["content"]
		_, old := fields["oldString"]
		_, replacement := fields["newString"]
		return write && len(fields) == 2 || old && replacement && (len(fields) == 3 || len(fields) == 4 && fields["replaceAll"] == "bool")
	}
	return false
}

func command(t tool) (string, bool) {
	if t.Kind != "execute" {
		return "", false
	}
	d := json.NewDecoder(strings.NewReader(string(t.RawInput)))
	if tok, _ := d.Token(); tok != json.Delim('{') {
		return "", false
	}
	if key, _ := d.Token(); key != "command" {
		return "", false
	}
	var cmd string
	if d.Decode(&cmd) != nil || strings.TrimSpace(cmd) == "" || d.More() {
		return "", false
	}
	return cmd, true
}

func (s *session) reject(m envelope) {
	if m.Method == "session/request_permission" {
		s.answer(m.ID, "")
	} else {
		s.p.Write(object{"jsonrpc": "2.0", "id": m.ID, "error": object{"code": -32601, "message": "Method not supported"}})
	}
	s.emit(provider.Notice{Text: provider.NotShown(s.name, m.Method)})
}

func (s *session) answer(id json.RawMessage, option string) error {
	outcome := object{"outcome": "cancelled"}
	if option != "" {
		outcome = object{"outcome": "selected", "optionId": option}
	}
	return s.p.Write(object{"jsonrpc": "2.0", "id": id, "result": object{"outcome": outcome}})
}

func (s *session) Approve(key string, decision provider.Decision) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.asks[key]
	if !ok || s.dead {
		return provider.ErrStale
	}
	delete(s.asks, key)
	option := a.deny
	if decision == provider.Allow && a.allow != "" {
		option = a.allow
	}
	defer s.heard()
	return s.answer(a.rpc, option)
}

func (s *session) cancel(key string, a permission) {
	delete(s.asks, key)
	s.answer(a.rpc, "")
	s.emit(provider.Closed{ID: key})
}

func (s *session) withdraw() {
	for key, a := range s.asks {
		s.cancel(key, a)
	}
}
