package claude

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

func fields(raw json.RawMessage) map[string]any {
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	return m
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
		var parts []string
		edits, _ := in["edits"].([]any)
		for _, e := range edits {
			if m, ok := e.(map[string]any); ok {
				parts = append(parts, provider.Diff(str(m, "old_string"), str(m, "new_string")))
			}
		}
		return "Edit " + short, strings.Join(parts, "\n")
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
	if name, ok := strings.CutPrefix(tool, "mcp__"); ok {
		return strings.ReplaceAll(name, "__", ": "), ""
	}
	return tool, ""
}

// approval words a permission request. The subject is always the full input:
// what is shown is what would run.
func approval(dir, tool string, raw json.RawMessage) (question, subject, diff string) {
	in := fields(raw)
	file := str(in, "file_path", "notebook_path", "path")
	switch tool {
	case "Bash", "PowerShell":
		return "Run this command?", str(in, "command") + extra(in, "command", "description", "timeout"), ""
	case "Edit":
		_, diff = Describe(tool, raw)
		return "Make this edit?", file + extra(in, "file_path", "old_string", "new_string"), diff
	case "MultiEdit":
		_, diff = Describe(tool, raw)
		return "Make these edits?", file, diff
	case "Write", "NotebookEdit":
		_, diff = Describe(tool, raw)
		return "Write this file?", file, diff
	case "WebFetch":
		return "Open this address?", str(in, "url"), ""
	case "WebSearch":
		return "Search the web for this?", str(in, "query"), ""
	case "ExitPlanMode":
		if plan := str(in, "plan"); plan != "" {
			return "Go ahead with this plan?", plan, ""
		}
	case "Read", "Glob", "Grep":
		return "Read this?", strings.TrimSpace(file + " " + str(in, "pattern")), ""
	}
	return "Use " + strings.ReplaceAll(strings.TrimPrefix(tool, "mcp__"), "__", ": ") + "?", strings.TrimPrefix(extra(in), "\n"), ""
}

// extra lists the inputs that are not already shown, such as running in the
// background or outside the sandbox.
func extra(in map[string]any, shown ...string) string {
	skip := map[string]bool{}
	for _, k := range shown {
		skip[k] = true
	}
	var keys []string
	for k := range in {
		if !skip[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		v := in[k]
		if v == nil || v == false || v == "" {
			continue
		}
		if s, ok := v.(string); ok {
			fmt.Fprintf(&b, "\n%s: %s", k, s)
			continue
		}
		j, _ := json.Marshal(v)
		fmt.Fprintf(&b, "\n%s: %s", k, j)
	}
	return b.String()
}
