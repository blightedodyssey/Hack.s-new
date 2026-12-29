package claude

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/skills"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
)

// fields reads a tool's input. It is nil when that is not an object. Numbers
// stay as they were written, because a long one would be rounded.
func fields(raw json.RawMessage) map[string]any {
	var m map[string]any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&m) != nil {
		return nil
	}
	return m
}

// plain writes a value as JSON, without turning < and & into codes.
func plain(v any) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v)
	return strings.TrimSpace(b.String())
}

func str(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// Describe gives a step a short title, and a diff when it changes a file.
func Describe(tool string, raw json.RawMessage) (title, diff string) {
	in := fields(raw)
	file := str(in, "file_path", "notebook_path", "path")
	short := file
	if short != "" {
		short = filepath.Base(short)
	}
	switch tool {
	case "Bash", "PowerShell":
		return "Run " + str(in, "command"), ""
	case "Read":
		return "Read " + short, ""
	case "Edit":
		return "Edit " + short, provider.Diff(str(in, "old_string"), str(in, "new_string"))
	case "MultiEdit":
		diff, _ = editDiff(in["edits"])
		return "Edit " + short, diff
	case "Write":
		return "Write " + short, provider.Diff("", str(in, "content"))
	case "NotebookEdit":
		return "Edit " + short, provider.Diff("", str(in, "new_source"))
	case "Glob", "Grep":
		return "Search for " + str(in, "pattern"), ""
	case "WebFetch":
		return "Open " + str(in, "url"), ""
	case "WebSearch":
		return "Search the web for " + str(in, "query"), ""
	case "Task", "Agent":
		return "Helper: " + str(in, "description", "prompt"), ""
	case "TodoWrite", "TaskCreate", "TaskUpdate", "TaskList", "TaskGet":
		return "Update the to-do list", ""
	case "ExitPlanMode":
		return "Finish the plan", ""
	}
	return toolName(tool), ""
}

// toolName writes the tool of an MCP server as "server: tool".
func toolName(tool string) string {
	if name, ok := strings.CutPrefix(tool, "mcp__"); ok {
		return strings.Replace(name, "__", ": ", 1)
	}
	return tool
}

// approval words a permission request. It shows every input, because what is
// shown is what would run. Only Claude Code's own description of a command is
// left out: nothing checks that it is true. known are the skills that there were
// when Claude Code started.
func approval(dir string, known toolfiles.Skills, r permission) provider.Approval {
	in := fields(r.Input)
	var a provider.Approval
	main := func(question, key string) {
		a.Question, a.Subject = question, str(in, key)
		drop(in, key)
	}
	remark, lost := "", "" // lost is what a yes would overwrite
	if name := file(r); name != "" {
		a.Subject, remark, a.Warning = provider.CheckPath(dir, name)
		if r.Tool != "MultiEdit" {
			_, a.Diff = Describe(r.Tool, r.Input)
		}
		if r.Tool == "Write" {
			var old string
			old, lost = provider.Replaced(dir, name)
			a.Diff = provider.Diff(old, str(in, "content"))
		}
	}
	switch r.Tool {
	case "Bash", "PowerShell":
		main("Run this command?", "command")
		drop(in, "description")
	case "Edit":
		a.Question = "Make this edit?"
		drop(in, "file_path", "old_string", "new_string")
	case "MultiEdit":
		a.Question = "Make these edits?"
		drop(in, "file_path")
		if diff, ok := editDiff(in["edits"]); ok {
			a.Diff = diff
			delete(in, "edits")
		}
	case "Write":
		a.Question = "Write this file?"
		drop(in, "file_path")
		if a.Diff != "" { // otherwise the list says that it would be empty
			drop(in, "content")
		}
	case "NotebookEdit":
		a.Question = "Change this notebook?"
		if in["edit_mode"] == "delete" {
			a.Question = "Delete a cell of this notebook?"
		}
		if in["edit_mode"] != "insert" {
			lost = "What is in this cell now is not shown here."
		}
		drop(in, "notebook_path")
		if a.Diff != "" || in["edit_mode"] == "delete" {
			drop(in, "new_source")
		}
	case "WebFetch":
		main("Open this address?", "url")
	case "WebSearch":
		main("Search the web for this?", "query")
	case "Read":
		main("Read this?", "file_path")
		a.Subject, remark, a.Warning = provider.CheckPath(dir, a.Subject)
	case "Glob", "Grep":
		main("Search files for this?", "pattern")
		if path := str(in, "path"); path != "" {
			in["path"], remark, a.Warning = provider.CheckPath(dir, path)
		}
	case "ExitPlanMode":
		main("Go ahead with this plan?", "plan")
		if a.Subject == "" {
			a.Subject = "Claude Code did not write the plan down."
		}
	}
	if a.Subject == "" { // a tool this does not know, or not the input it should have
		a.Question = "Use " + toolName(r.Tool) + "?"
		in = fields(r.Input)
	}
	a.Subject = strings.TrimPrefix(a.Subject+list(in), "\n")
	if r.Tool == "Skill" {
		a.Subject += "\n" + strings.Join(known.Says(skillNames(r)...), "\n")
	}
	if name, outside, warning := provider.CheckPath(dir, r.Blocked); outside != "" && remark == "" {
		a.Warning = warning
		remark = name + "\n" + outside
	}
	if lost != "" {
		remark += "\n" + lost
	}
	if r.Helper != "" {
		remark += "\nA helper agent asks for this."
	}
	a.Reason = strings.TrimSpace(r.Reason + "\n" + strings.TrimSpace(remark))
	return a
}

// skillNames are the names of the skill that a request is about: the one that
// was asked for, and the one that Claude Code's own rule for it has.
func skillNames(r permission) []string {
	names := []string{str(fields(r.Input), "skill")}
	for _, u := range r.Suggestions {
		for _, x := range u.Rules {
			if x.Tool == "Skill" && !slices.Contains(names, x.Content) {
				names = append(names, x.Content)
			}
		}
	}
	return names
}

// file is the file a request would change, or "" when it is about something
// else.
func file(r permission) string {
	in := fields(r.Input)
	switch r.Tool {
	case "Edit", "MultiEdit", "Write":
		return str(in, "file_path")
	case "NotebookEdit":
		return str(in, "notebook_path")
	}
	return ""
}

// drop leaves out inputs that are shown another way. One that is not text is
// kept, because then it was not shown.
func drop(in map[string]any, keys ...string) {
	for _, k := range keys {
		if _, ok := in[k].(string); ok {
			delete(in, k)
		}
	}
}

// editDiff keeps the options with the change they apply to. If an edit
// isn't understood, the approval shows the whole input instead.
func editDiff(edits any) (string, bool) {
	all, ok := edits.([]any)
	if !ok || len(all) == 0 {
		return "", false
	}
	var parts []string
	for i, e := range all {
		edit, _ := e.(map[string]any)
		old, oldOK := edit["old_string"].(string)
		next, newOK := edit["new_string"].(string)
		if !oldOK || !newOK {
			return "", false
		}
		options := maps.Clone(edit)
		drop(options, "old_string", "new_string")
		head := fmt.Sprintf("Edit %d of %d", i+1, len(all))
		head += strings.ReplaceAll(list(options), "\n", "\n  ")
		parts = append(parts, head, provider.Diff(old, next))
	}
	return strings.Join(parts, "\n"), true
}

// usual are switches that say nothing while they are off.
var usual = map[string]bool{"replace_all": true, "run_in_background": true, "dangerouslyDisableSandbox": true}

// list writes inputs one below the other. Further lines of a value are
// indented, so they can't pass for another input.
func list(in map[string]any) string {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(in)) {
		v := in[k]
		if usual[k] && v == false {
			continue
		}
		text, ok := v.(string)
		if !ok || text == "" {
			text = plain(v)
		}
		fmt.Fprintf(&b, "\n%s: %s", k, strings.ReplaceAll(text, "\n", "\n  "))
	}
	return b.String()
}

// skillsOf finds the skills that Claude Code can use with these options.
func skillsOf(o provider.Options) toolfiles.Skills {
	dir := o.Dir
	if o.Limited {
		dir = ""
	}
	return toolfiles.SkillsOf(dir, filepath.Dir(skills.ClaudeDir()))
}
