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

// editAsk is the method of a question about an edit. It only names the step.
const editAsk = "item/fileChange/requestApproval"

// pending is something the person was asked and has not answered yet.
type pending struct {
	id     json.RawMessage
	method string
	step   string // of a use of Border-line's own tools
	perms  json.RawMessage
	items  []provider.QuestionItem // of an async question
	noAll  bool                    // "for this session" is not a valid answer
	onlyNo bool
	about  step // what a question about an edit has shown
	itemID string
	// The person has stopped Codex since then.
	stopped bool
}

// take returns a question that gets its answer. After a stop that can only be a
// no. The question stays until Codex takes it back.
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

func (s *Session) keep(id string, p pending) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.stopped = p.stopped || s.halting
	s.pending[id] = p
}

func (s *Session) answer(id json.RawMessage, result any) error {
	return s.p.Write(map[string]any{"id": id, "result": result})
}

// refuse answers a request that Border-line can't put before the person.
// Without an answer Codex would wait for ever.
func (s *Session) refuse(id json.RawMessage, code int, why string) {
	_ = s.p.Write(map[string]any{"id": id, "error": map[string]any{"code": code, "message": why}})
}

func (s *Session) notShown(what string) {
	s.p.Emit(provider.Notice{Text: provider.NotShown("Codex", what)})
}

// Approve answers an approval.
func (s *Session) Approve(id string, d provider.Decision) error {
	p, ok := s.take(id, d == provider.Deny)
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
	p, ok := s.take(id, false)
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
		return s.Send(text, "")
	}
	return s.call("turn/steer", map[string]any{"threadId": thread, "expectedTurnId": turn, "input": input(text)}, func(_ json.RawMessage, e string) {
		if e != "" {
			_ = s.Send(text, "") // the turn ended in this moment
		}
	})
}

// told are the parts of an approval that are shown in words, or that say
// nothing about what a yes would do. toldTool are those of an external tool.
var (
	told = []string{
		"threadId", "turnId", "itemId", "approvalId", "startedAtMs", "kind", "command", "commandActions", "cwd", "reason",
		"grantRoot", "permissions", "networkApprovalContext", "availableDecisions", "proposedExecpolicyAmendment",
		"proposedNetworkPolicyAmendments", "serverName", "message",
	}
	toldTool = []string{"codex_approval_kind", "persist", "tool_name", "tool_description", "tool_params"}
)

// usual are values that say nothing either.
var usual = map[string]string{"environmentId": `"local"`, "mode": `"form"`, "requestedSchema": `{"type":"object","properties":{}}`}

// untold lists the other parts as they came.
func untold(raw json.RawMessage, told []string) []string {
	var all map[string]json.RawMessage
	_ = json.Unmarshal(raw, &all)
	var out []string
	for k, v := range all {
		switch {
		case slices.Contains(told, k), string(v) == "null", string(v) == usual[k]:
		case k == "tool_params_display" && repeats(v, all["tool_params"]):
		case k == "_meta":
			out = append(out, untold(v, toldTool)...)
		default:
			out = append(out, k+": "+string(v))
		}
	}
	slices.Sort(out)
	return out
}

// repeats reports whether a list for the screen only says again what a tool
// would be called with.
func repeats(display, params json.RawMessage) bool {
	var list []struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
	}
	var all map[string]json.RawMessage
	_ = json.Unmarshal(params, &all)
	if json.Unmarshal(display, &list) != nil {
		return false
	}
	for _, x := range list {
		if string(x.Value) != string(all[x.Name]) {
			return false
		}
	}
	return true
}

// request is everything Codex asks for. Each approval shows all that Codex
// told about what a yes would do.
func (s *Session) request(id json.RawMessage, method string, raw json.RawMessage) {
	key := string(id)
	if _, twice := s.take(key, true); twice {
		// A yes to the one could count for the other, so both get a no.
		const why = "Border-line got two requests with this id"
		s.refuse(id, -32600, why)
		s.refuse(id, -32600, why)
		s.p.Emit(provider.Closed{ID: key})
		s.notShown("two requests with one id")
		return
	}
	if method == ownCall && s.use(id, raw) {
		return
	}
	var v struct {
		ThreadID string          `json:"threadId"`
		ItemID   string          `json:"itemId"`
		Kind     string          `json:"kind"`
		Command  string          `json:"command"`
		Can      []any           `json:"availableDecisions"` // the answers that count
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
		URL     string `json:"url"`
		Meta    struct {
			Kind    string          `json:"codex_approval_kind"`
			Persist json.RawMessage `json:"persist"`
			Tool    string          `json:"tool_name"`
			About   string          `json:"tool_description"`
			Params  json.RawMessage `json:"tool_params"`
		} `json:"_meta"`
	}
	if json.Unmarshal(raw, &v) != nil {
		s.refuse(id, -32602, "Border-line could not read this request")
		s.notShown(method)
		return
	}
	s.mu.Lock()
	about := s.steps[v.ItemID]
	helper := v.ThreadID != "" && v.ThreadID != s.thread
	calling := false // Codex asks when it is about to call a tool, an MCP server whenever it likes
	for _, st := range s.steps {
		calling = calling || st.server != "" && st.server == v.Server && st.tool == v.Meta.Tool
	}
	s.mu.Unlock()

	a := provider.Approval{ID: key}
	why := append([]string{v.Reason, v.Meta.About}, untold(raw, told)...)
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
			if s.shut {
				a.Warning = "Can change any file"
				why = append(why, "If you say yes, this can change any file. It still has no network, can't reach other programs such as your desktop, and can't read the keys and sign-ins that Border-line knows of, because some of them are in this folder.")
				break
			}
			// Codex doesn't say here if it keeps its sandbox for this one.
			a.Warning = "May leave the sandbox"
			why = append(why, "If you say yes, Codex may run this without its sandbox. It can then use the network, change any file and read your keys and sign-ins.")
		}
		if v.Kind == "humanCommand" || v.Can != nil && !slices.Contains(v.Can, any("acceptForSession")) {
			a.Session = ""
		}
		if !slices.Contains([]string{"", "command", "humanCommand", "writeStdin"}, v.Kind) {
			a.OnlyNo = true
			why = append(why, "Border-line does not know this kind of request: "+v.Kind)
		}
	case method == editAsk:
		a.Writes = true
		a.Question, a.Subject, a.Diff, a.Session = "Make these edits?", about.files, about.diff, "edits to these files"
		if about.files == "" {
			a.Subject, a.OnlyNo = "(Codex did not say which files)", true
		}
		a.Warning = about.warning
		// What this asks for that is not known here could be more than files.
		if !a.OnlyNo && v.Root == "" && len(untold(raw, told)) == 0 {
			a.Files = about.paths
		}
		if v.Root != "" {
			_, _, warning := provider.CheckPath(s.o.Dir, v.Root)
			a.Warning = cmp.Or(a.Warning, warning)
			root := "Also allows changes anywhere in " + v.Root
			if a.Warning != "" {
				a.Warning += " · " + root
			} else {
				a.Warning = root
			}
			why = append(why, "This also allows changes anywhere in "+v.Root)
		}
	case method == "item/permissions/requestApproval":
		a.Question, a.Subject, a.Session = "Give extra access?", permissions(v.Perms), "this access"
		if a.Subject == "" {
			a.Subject, a.OnlyNo = "(Codex did not say which access)", true
		} else {
			a.Warning = "Allows access outside the sandbox"
		}
		if v.Cwd != "" && v.Cwd != s.o.Dir {
			why = append(why, "In the folder "+v.Cwd)
		}
		if !a.OnlyNo {
			// Codex takes a yes for the turn, and every command in it.
			why = append(why, "A yes gives this access for the rest of this turn, to every command in it.")
		}
	case method == "mcpServer/elicitation/request" && v.Meta.Kind == "mcp_tool_call" && calling:
		a.Question, a.Subject = "Use this tool?", v.Server+": "+v.Meta.Tool+arguments(v.Meta.Params)
		// A tool that already runs can ask something of its own that looks
		// like this, so any message but Codex's is shown.
		if v.Message != fmt.Sprintf("Allow the %s MCP server to run tool %q?", v.Server, v.Meta.Tool) {
			why = append(why, v.Message)
		}
		if strings.Contains(string(v.Meta.Persist), `"session"`) { // a word or a list
			a.Session = "this tool, with any values"
		}
	case method == "mcpServer/elicitation/request":
		_ = s.answer(id, map[string]any{"action": "decline"})
		s.p.Emit(provider.Notice{Text: provider.NoForm(v.Server, v.Message, v.URL)})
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
		s.refuse(id, -32601, "Border-line does not support this request")
		s.notShown(method)
		return
	}
	if helper {
		why = append(why, "A helper agent asks for this.")
	}
	if a.OnlyNo {
		a.Session = ""
	}
	a.Reason = strings.Join(slices.DeleteFunc(why, func(l string) bool { return l == "" }), "\n")
	s.keep(key, pending{id: id, method: method, perms: v.Perms, noAll: a.Session == "", onlyNo: a.OnlyNo, about: about, itemID: v.ItemID})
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
