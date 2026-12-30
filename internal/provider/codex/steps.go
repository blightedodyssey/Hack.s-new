package codex

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

type fileChange struct {
	Path string `json:"path"`
	Diff string `json:"diff"`
	Kind struct {
		Type string `json:"type"`
		Move string `json:"move_path"`
	} `json:"kind"`
}

// item is one thing in a turn: a message, a command, an edit and so on.
type item struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Command   string          `json:"command"`
	Output    string          `json:"aggregatedOutput"`
	Exit      *int            `json:"exitCode"`
	Status    string          `json:"status"`
	Changes   []fileChange    `json:"changes"`
	Server    string          `json:"server"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Result    struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"result"`
	Said []struct { // the same for Border-line's own tools
		Text string `json:"text"`
	} `json:"contentItems"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
	Query     string `json:"query"`
	Path      string `json:"path"`
	Prompt    string `json:"prompt"`
	Kind      string `json:"kind"`      // what happened to a helper
	AgentPath string `json:"agentPath"` // which helper
	Questions []struct {
		Title   string   `json:"title"`
		Options []string `json:"options"`
	} `json:"questions"`
}

// step is a step that is running: the turn it began in, and what an approval
// needs to know about it.
type step struct {
	turn, command, files, diff, warning, server, tool string
	paths                                             []string // of an edit, as Codex names them
}

// turnError says why a turn failed or why Codex tries again.
type turnError struct {
	Message string          `json:"message"`
	Info    json.RawMessage `json:"codexErrorInfo"`
	Details string          `json:"additionalDetails"`
}

// signedOut reports whether the sign-in was refused. Codex says so in a word,
// or with an HTTP status inside one of several objects.
func (e turnError) signedOut() bool {
	var kinds map[string]struct {
		Status int `json:"httpStatusCode"`
	}
	_ = json.Unmarshal(e.Info, &kinds)
	for _, k := range kinds {
		if k.Status == 401 {
			return true
		}
	}
	return string(e.Info) == `"unauthorized"`
}

// readable takes the words out of an error that is a server's answer as it
// came. Any other text stays as it is.
func readable(e string) string {
	var v struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Detail  string `json:"detail"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal([]byte(e), &v)
	return cmp.Or(v.Error.Message, v.Detail, v.Message, e)
}

func (s *Session) notice(method string, raw json.RawMessage) {
	var v struct {
		ThreadID  string          `json:"threadId"`
		TurnID    string          `json:"turnId"`
		ItemID    string          `json:"itemId"`
		Delta     string          `json:"delta"`
		Stdin     string          `json:"stdin"`
		Item      item            `json:"item"`
		RequestID json.RawMessage `json:"requestId"`
		WillRetry bool            `json:"willRetry"`
		Message   string          `json:"message"`
		ToModel   string          `json:"toModel"`
		Changes   []fileChange    `json:"changes"`
		Error     turnError       `json:"error"`
		Turn      struct {
			ID     string    `json:"id"`
			Status string    `json:"status"`
			Error  turnError `json:"error"`
		} `json:"turn"`
		Plan []struct {
			Step   string `json:"step"`
			Status string `json:"status"`
		} `json:"plan"`
		RateLimits json.RawMessage `json:"rateLimits"`
		Usage      tokenUsage      `json:"tokenUsage"`
		Review     struct {
			Status    string `json:"status"`
			Rationale string `json:"rationale"`
		} `json:"review"`
	}
	_ = json.Unmarshal(raw, &v) // wrong or missing parts stay empty
	s.mu.Lock()
	if v.ThreadID == "" {
		v.ThreadID = s.thread
	}
	nested := v.ThreadID != s.thread // a helper agent has its own thread
	s.mu.Unlock()
	switch method {
	case "turn/started":
		s.started(v.ThreadID, v.Turn.ID)
	case "turn/completed":
		if !nested { // when it gives up, half an answer is better than none
			s.writing, s.cut = "", ""
		}
		e := ""
		if v.Turn.Status == "failed" && !nested {
			e = cmp.Or(readable(v.Turn.Error.Message), "Codex did not say what went wrong.")
			if v.Turn.Error.signedOut() {
				s.p.Emit(provider.SignedOut{Reason: "OpenAI did not accept the sign-in."})
			}
		}
		s.over(v.ThreadID, v.Turn.ID, v.Turn.Status == "interrupted", e)
	case "item/started":
		s.remember(v.Item, v.TurnID)
		s.tell()
		if title, diff := describe(s.o.Dir, v.Item); title != "" {
			if !nested {
				s.anew()
			}
			s.p.Emit(provider.ToolStarted{ID: v.Item.ID, Title: title, Diff: diff, Nested: nested || v.Item.Type == "subAgentActivity"})
		}
	case "item/fileChange/patchUpdated":
		s.remember(item{ID: v.ItemID, Type: "fileChange", Changes: v.Changes}, v.TurnID)
	case "item/commandExecution/outputDelta":
		s.p.Emit(provider.ToolOutput{ID: v.ItemID, Delta: v.Delta})
	case "item/commandExecution/terminalInteraction":
		if v.Stdin == "" {
			return // it only waited for more output
		}
		s.typed++
		id := fmt.Sprintf("%s typed %d", v.ItemID, s.typed)
		s.p.Emit(provider.ToolStarted{ID: id, Title: fmt.Sprintf("Type %q into the running command", v.Stdin), Nested: nested})
		s.p.Emit(provider.ToolDone{ID: id, OK: true})
	case "item/completed":
		s.completed(v.Item, v.TurnID, nested)
		s.tell()
	case "serverRequest/resolved":
		if _, ok := s.take(string(v.RequestID), true); ok {
			s.p.Emit(provider.Closed{ID: string(v.RequestID)})
		}
	case "account/rateLimits/updated":
		s.limits(v.RateLimits)
	case "thread/tokenUsage/updated":
		if used, ok := v.Usage.used(); ok && !nested {
			s.p.Emit(provider.Context{Used: used})
		}
	case "account/updated":
		var a struct {
			AuthMode *string `json:"authMode"`
		}
		if json.Unmarshal(raw, &a) == nil && a.AuthMode == nil {
			s.p.Emit(provider.SignedOut{})
		}
	case "warning":
		s.p.Emit(provider.Notice{Text: v.Message})
	case "configWarning":
		s.p.Emit(provider.Notice{Text: settingsWarning(raw), Once: true})
	case "mcpServer/startupStatus/updated":
		var m struct {
			Name   string `json:"name"`
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		// Helper agents start the servers again and would say it again.
		if json.Unmarshal(raw, &m) == nil && m.Status == "failed" && !slices.Contains(s.down, m.Name) {
			s.down = append(s.down, m.Name)
			s.p.Emit(provider.Notice{Text: "The MCP server " + m.Name + s.whyDown(m.Name, m.Error), Once: true})
		}
	case "guardianWarning":
		s.warned = v.Message
		s.p.Emit(provider.Notice{Text: v.Message})
	case "item/autoApprovalReview/completed":
		// A reviewer that fails says the same thing twice.
		if r := v.Review; (r.Status == "denied" || r.Status == "timedOut") && (r.Rationale == "" || r.Rationale != s.warned) {
			s.p.Emit(provider.Notice{Text: strings.TrimSpace("Codex's own reviewer refused a step. " + r.Rationale)})
		}
	}
	if nested {
		return // the rest is only shown for this conversation itself
	}
	switch method {
	case "item/agentMessage/delta":
		if s.writing != v.ItemID {
			s.anew()
		}
		s.writing = v.ItemID
		s.p.Emit(provider.Text{ID: v.ItemID, Delta: v.Delta})
	case "turn/plan/updated":
		var b strings.Builder
		for _, p := range v.Plan {
			mark := map[string]string{"completed": "✓", "inProgress": "▸"}[p.Status]
			if mark == "" {
				mark = "○"
			}
			fmt.Fprintf(&b, "%s %s\n", mark, p.Step)
		}
		s.p.Emit(provider.ToolStarted{ID: "plan", Title: "Update the plan"})
		s.p.Emit(provider.ToolDone{ID: "plan", OK: true, Output: strings.TrimSpace(b.String())})
	case "error":
		// The last error comes once more with the end of the turn.
		if v.WillRetry {
			text, n, of := v.Error.Message, 0, 0
			if _, err := fmt.Sscanf(text, "Reconnecting... %d/%d", &n, &of); err == nil {
				text = fmt.Sprintf("Reconnecting, %d of %d", n, of)
			}
			if v.Error.Details != "" {
				text += ": " + readable(v.Error.Details)
			}
			s.p.Emit(provider.Status{Text: readable(text)})
			if s.writing != "" {
				s.cut, s.writing = s.writing, ""
			}
		}
	case "model/rerouted":
		s.p.Emit(provider.Notice{Text: "Codex switched to " + v.ToModel + " for this turn."})
	case "thread/compacted":
		s.compacted(v.TurnID)
	}
}

// anew takes back a message that broke off, because Codex begins it again under
// another id.
func (s *Session) anew() {
	if s.cut != "" {
		s.p.Emit(provider.TextDone{ID: s.cut})
		s.cut = ""
	}
}

// settingsWarning is what Codex says at its start about a mistake in the
// person's own settings. One mistake can switch off all of their rules.
func settingsWarning(raw json.RawMessage) string {
	var v struct {
		Summary string `json:"summary"`
		Details string `json:"details"`
		Path    string `json:"path"`
		Range   struct {
			Start struct {
				Line int `json:"line"`
			} `json:"start"`
		} `json:"range"`
	}
	_ = json.Unmarshal(raw, &v)
	if v.Range.Start.Line > 0 {
		v.Path += fmt.Sprintf(", line %d", v.Range.Start.Line)
	}
	lines := []string{v.Summary, v.Details, v.Path}
	return strings.Join(slices.DeleteFunc(lines, func(l string) bool { return l == "" }), "\n")
}

// compacted says once that Codex shortened the conversation. Codex 0.175
// tells it as a step of the turn, earlier ones with a message of its own.
func (s *Session) compacted(turn string) {
	if turn != "" && turn == s.compactedIn {
		return
	}
	s.compactedIn = turn
	s.p.Emit(provider.Notice{Text: "Codex shortened the earlier conversation to make room."})
}

// remember keeps what a step is about, until it ends: Codex only names the
// step when it asks for an approval. Steps of helpers count too, and those can
// still be open when the turn is over.
func (s *Session) remember(it item, turn string) {
	st := step{turn: turn, command: it.Command, server: it.Server, tool: it.Tool}
	switch {
	case it.Type == "fileChange" && len(it.Changes) > 0:
		st.files, st.diff, st.warning = changes(s.o.Dir, it.Changes, true)
		for _, c := range it.Changes {
			st.paths = append(st.paths, c.Path)
			if c.Kind.Move != "" {
				st.paths = append(st.paths, c.Kind.Move)
			}
		}
	case it.Type != "commandExecution" && it.Type != "mcpToolCall":
		return
	}
	s.mu.Lock()
	s.steps[it.ID] = st
	var old []string
	for id, p := range s.pending {
		if p.method == editAsk && p.itemID == it.ID && (p.about.files != st.files || p.about.diff != st.diff || p.about.warning != st.warning) {
			old = append(old, id)
		}
	}
	s.mu.Unlock()
	for _, id := range old {
		// The person is looking at another change than a yes would make.
		if s.Approve(id, provider.Deny) == nil {
			s.p.Emit(provider.Closed{ID: id})
			s.p.Emit(provider.Notice{Text: "Codex changed an edit while it asked about it, so it was told no."})
		}
	}
}

func (s *Session) completed(it item, turn string, nested bool) {
	s.mu.Lock()
	delete(s.steps, it.ID)
	s.mu.Unlock()
	if it.Type == "dynamicToolCall" {
		s.unused(it.ID)
	}
	switch it.Type {
	case "agentMessage":
		if nested {
			return // a helper's words are for the agent it works for
		}
		if it.ID != s.cut {
			s.anew()
		}
		s.writing, s.cut = "", ""
		s.p.Emit(provider.TextDone{ID: it.ID, Text: it.Text})
		if len(it.Questions) > 0 {
			s.askLater(it)
		}
	case "contextCompaction":
		if !nested {
			s.compacted(turn)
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
		_, diff, _ := changes(s.o.Dir, it.Changes, false)
		out := ""
		if it.Status == "declined" {
			out = "Not changed."
		}
		s.p.Emit(provider.ToolDone{ID: it.ID, OK: it.Status == "completed", Diff: diff, Output: out})
	default:
		if title, _ := describe(s.o.Dir, it); title != "" {
			s.p.Emit(provider.ToolDone{ID: it.ID, OK: it.Status != "failed" && it.Error.Message == "", Output: result(it)})
		}
	}
}

// result is what an external tool answered, or why it could not.
func result(it item) string {
	var out []string
	for _, c := range it.Result.Content {
		out = append(out, cmp.Or(c.Text, "("+c.Type+")"))
	}
	for _, c := range it.Said {
		out = append(out, c.Text)
	}
	if it.Error.Message != "" {
		out = append(out, readable(it.Error.Message))
	}
	return strings.Join(out, "\n")
}

// describe is the line that stands for a step, or "" for what is no step.
func describe(dir string, it item) (title, diff string) {
	switch it.Type {
	case "commandExecution":
		return "Run " + plainCommand(it.Command), ""
	case "fileChange":
		files, diff, _ := changes(dir, it.Changes, false)
		return "Edit " + strings.ReplaceAll(files, "\n", ", "), diff
	case "mcpToolCall":
		args := string(it.Arguments)
		if args == "null" || args == "{}" {
			args = ""
		}
		return strings.TrimSpace(it.Server + ": " + it.Tool + " " + args), ""
	case "dynamicToolCall":
		return it.Tool, ""
	case "webSearch":
		return strings.TrimSpace("Search the web " + it.Query), ""
	case "imageView":
		return "Look at " + filepath.Base(it.Path), ""
	case "collabAgentToolCall":
		if it.Prompt == "" {
			return "", "" // it only waits for a helper
		}
		return "Helper: " + it.Prompt, ""
	case "subAgentActivity":
		return "Helper " + path.Base(it.AgentPath) + ": " + it.Kind, ""
	}
	return "", ""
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

// changes lists the files of an edit, and every line that would be written or
// removed. The kind of the change decides what a line is, never how the line
// looks: a file can hold text that looks like a diff. ahead is true while
// nothing has happened yet. Then it also says which files are outside the
// agent's folder and which ones would be replaced.
func changes(dir string, cs []fileChange, ahead bool) (files, diff, warning string) {
	var fs, ds []string
	for _, c := range cs {
		name, remark, risk := provider.CheckPath(dir, c.Path)
		fresh := "" // a file that should not exist yet
		switch {
		case c.Kind.Type == "delete":
			name += " (delete)"
		case c.Kind.Type == "add" && c.Diff == "":
			name, fresh = name+" (new, empty)", c.Path
		case c.Kind.Type == "add":
			name, fresh = name+" (new)", c.Path
		case c.Kind.Move != "":
			to, r, moveRisk := provider.CheckPath(dir, c.Kind.Move)
			risk = cmp.Or(risk, moveRisk)
			name, fresh = name+" → "+to, c.Kind.Move
			remark = cmp.Or(remark, r)
		case c.Diff == "":
			name += " (no change)"
		}
		fs = append(fs, name)
		if ahead && remark != "" {
			warning = cmp.Or(warning, risk)
			fs = append(fs, remark)
		}
		if len(cs) > 1 {
			ds = append(ds, "@@ "+name)
		}
		if ahead && fresh != "" {
			old, remark := provider.Replaced(dir, fresh)
			if remark != "" {
				fs = append(fs, remark)
			}
			ds = append(ds, marked("-", old)...)
		}
		ds = append(ds, diffLines(c)...)
	}
	return strings.Join(fs, "\n"), strings.Join(ds, "\n"), warning
}

// diffLines is one change as lines of a diff. For a new or deleted file Codex
// sends the plain content, for all others a diff.
func diffLines(c fileChange) []string {
	switch c.Kind.Type {
	case "add":
		return marked("+", c.Diff)
	case "delete":
		return marked("-", c.Diff)
	}
	// Codex adds the new name to the diff of a moved file.
	d := strings.TrimSuffix(c.Diff, "\n\nMoved to: "+c.Kind.Move)
	if d == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(d, "\n"), "\n")
	// Only what stands above the first @@ can be a header with file names.
	at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "@@") })
	head := slices.DeleteFunc(slices.Clone(lines[:max(0, at)]), func(l string) bool {
		return strings.HasPrefix(l, "diff ") || strings.HasPrefix(l, "--- ") || strings.HasPrefix(l, "+++ ")
	})
	return append(head, lines[max(0, at):]...)
}

func marked(mark, text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i := range lines {
		lines[i] = mark + lines[i]
	}
	if !strings.HasSuffix(text, "\n") {
		lines = append(lines, `\ No newline at end of file`)
	}
	return lines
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
			name = provider.Span(*w.Mins)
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

// tokenUsage is what Codex says after each answer of the model.
type tokenUsage struct {
	Last struct { // the last request, which held the whole conversation
		Total float64 `json:"totalTokens"`
	} `json:"last"`
	Window *float64 `json:"modelContextWindow"` // null when Codex does not know it
}

// fixed is what Codex's own instructions take up. Its own screen leaves that
// out of the count, so that a new conversation begins at zero.
const fixed = 12000

// used is how full the conversation is, by the same count as in Codex's own
// screen.
func (u tokenUsage) used() (part float64, ok bool) {
	if u.Window == nil || *u.Window <= fixed || u.Last.Total <= 0 {
		return 0, false
	}
	return math.Min(1, math.Max(0, (u.Last.Total-fixed)/(*u.Window-fixed))), true
}
