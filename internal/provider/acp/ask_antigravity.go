package acp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// What Antigravity asks about, by the name of its tool. The names, kinds and
// fields are those of agy 1.6.6. agy reads the fields without regard to
// capitals, as Go does, so they are compared in small letters here, and two
// that differ only in capitals are a repeat.
//
// Each question says in plain words what would happen. Yes is offered only
// when every field is known and has the right type; anything else is shown
// as it is, and can only be refused.
type agyQuestion struct {
	subject, question, reason, warning, diff string
	yes                                      bool
}

// A field is a name and its value, in the order agy sent them.
type field struct {
	name  string
	value json.RawMessage
}

// agyFields reads the fields of a request. It refuses a repeated key at any
// depth, because which of the two agy uses is not for this side to guess.
func agyFields(raw json.RawMessage) ([]field, map[string]json.RawMessage, bool) {
	if !noRepeats(raw) {
		return nil, nil, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil, nil, false
	}
	var list []field
	by := map[string]json.RawMessage{}
	for d.More() {
		tok, err := d.Token()
		name, ok := tok.(string)
		if err != nil || !ok {
			return nil, nil, false
		}
		var v json.RawMessage
		if d.Decode(&v) != nil {
			return nil, nil, false
		}
		low := strings.ToLower(name)
		if _, seen := by[low]; seen {
			return nil, nil, false
		}
		by[low] = v
		list = append(list, field{name, v})
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
		return nil, nil, false
	}
	return list, by, true
}

// The types a field can have.
const (
	isText    = "text"
	isFlag    = "flag"
	isCount   = "count" // a whole number, zero or more
	isObject  = "object"
	isEdits   = "edits"
	isAbout   = "about" // what agy keeps about a file it writes for itself
	isOptions = "options"
)

// known checks that every field is one of these, with its type.
func known(by map[string]json.RawMessage, types map[string]string) bool {
	for name, v := range by {
		t, ok := types[name]
		if !ok || !typed(v, t) {
			return false
		}
	}
	return true
}

func typed(v json.RawMessage, t string) bool {
	switch t {
	case isText:
		var s string
		return json.Unmarshal(v, &s) == nil && !isNull(v)
	case isFlag:
		var b bool
		return json.Unmarshal(v, &b) == nil && !isNull(v)
	case isCount:
		var n float64
		return json.Unmarshal(v, &n) == nil && !isNull(v) && n >= 0 && n == math.Trunc(n) && n < 1<<31
	case isObject, isOptions:
		var m map[string]any
		return json.Unmarshal(v, &m) == nil && m != nil
	case isEdits:
		var list []json.RawMessage
		if json.Unmarshal(v, &list) != nil || len(list) == 0 {
			return false
		}
		for _, e := range list {
			_, by, ok := agyFields(e)
			if !ok || !known(by, map[string]string{"target": isText, "replacement": isText, "allowmultiple": isFlag}) || by["target"] == nil || by["replacement"] == nil {
				return false
			}
		}
		return true
	case isAbout:
		_, by, ok := agyFields(v)
		return ok && known(by, map[string]string{"summary": isText, "userfacing": isFlag, "requestfeedback": isFlag})
	}
	return false
}

func isNull(v json.RawMessage) bool { return string(bytes.TrimSpace(v)) == "null" }

func text(by map[string]json.RawMessage, name string) string {
	var s string
	json.Unmarshal(by[name], &s)
	return s
}

func flag(by map[string]json.RawMessage, name string) bool {
	var b bool
	json.Unmarshal(by[name], &b)
	return b
}

// antigravity reads one question of Antigravity's.
func antigravity(t tool, dir string) agyQuestion {
	name := strings.TrimPrefix(t.Name, "default_api:")
	list, by, ok := agyFields(t.RawInput)
	var q agyQuestion
	if ok {
		switch {
		case name == "run_command" && t.Kind == "execute":
			q, ok = agyCommand(by)
		case name == "write_file" && t.Kind == "edit":
			q, ok = agyWrite(by, dir)
		case name == "edit_file" && t.Kind == "edit":
			q, ok = agyEdit(by, dir)
		case name == "read_file" && t.Kind == "read":
			q, ok = agyRead(list, by, dir)
		case name == "call_mcp_tool" && t.Kind == "execute":
			q, ok = agyTool(by)
		default:
			ok = false
		}
	}
	if !ok {
		return agyUnknown(t, name, list)
	}
	q.question += "Allow this Antigravity action?"
	q.yes = true
	return q
}

func agyCommand(by map[string]json.RawMessage) (agyQuestion, bool) {
	if !known(by, map[string]string{"commandline": isText, "toolsummary": isText, "notificationtimeoutseconds": isCount, "bypasssandbox": isFlag}) {
		return agyQuestion{}, false
	}
	line := text(by, "commandline")
	if strings.TrimSpace(line) == "" {
		return agyQuestion{}, false
	}
	q := agyQuestion{subject: line, question: "Commands can change files outside this folder. "}
	var about []string
	if s := strings.TrimSpace(text(by, "toolsummary")); s != "" {
		about = append(about, "Antigravity says what it is for: "+s)
	}
	if v, ok := by["notificationtimeoutseconds"]; ok {
		about = append(about, "Antigravity's notification timeout for it: "+string(v)+" seconds.")
	}
	if flag(by, "bypasssandbox") {
		q.warning = "Without Antigravity's own sandbox"
		about = append(about, "It asks to run without Antigravity's own sandbox, as it does for the network, a sign-in or a port. Border-line's lock around Antigravity stays.")
	}
	q.reason = strings.Join(about, "\n")
	return q, true
}

// fileName names a file as the question shows it, and says what is odd about
// where it is.
func fileName(q *agyQuestion, dir, file string) string {
	name, note, warning := provider.CheckPath(dir, file)
	if note != "" {
		q.question = note + " "
	}
	q.warning = warning
	return name
}

func agyWrite(by map[string]json.RawMessage, dir string) (agyQuestion, bool) {
	if !known(by, map[string]string{"path": isText, "content": isText, "overwrite": isFlag, "append": isFlag, "artifactmetadata": isAbout}) || by["content"] == nil {
		return agyQuestion{}, false
	}
	file := text(by, "path")
	if strings.TrimSpace(file) == "" {
		return agyQuestion{}, false
	}
	var q agyQuestion
	name := fileName(&q, dir, file)
	content := text(by, "content")
	old, remark := provider.Replaced(dir, file)
	var about []string
	switch {
	case flag(by, "append"):
		q.subject = "Add to the end of the file " + name
		if remark != "" {
			remark = strings.Replace(remark, "It would be replaced.", "This is added at its end.", 1)
		}
		q.diff = name + "\n" + provider.Diff(old, old+content)
	default:
		q.subject = "Write the file " + name
		if _, said := by["overwrite"]; said && !flag(by, "overwrite") && remark != "" {
			remark = strings.Replace(remark, "It would be replaced.", "Antigravity was told not to replace it, so the write should fail.", 1)
		}
		q.diff = name + "\n" + provider.Diff(old, content)
	}
	if remark != "" {
		about = append(about, remark)
	}
	if s := note(by["artifactmetadata"]); s != "" {
		about = append(about, "Antigravity keeps this file as its own note: "+s)
	}
	q.reason = strings.Join(about, "\n")
	return q, true
}

// note is the summary agy keeps with a file that it writes for itself.
func note(v json.RawMessage) string {
	_, by, _ := agyFields(v)
	return strings.TrimSpace(text(by, "summary"))
}

// There is a file, and what is in it can be shown.
const replaced = "There is already a file with this name. It would be replaced."

func agyEdit(by map[string]json.RawMessage, dir string) (agyQuestion, bool) {
	if !known(by, map[string]string{"path": isText, "target": isText, "replacement": isText, "allowmultiple": isFlag, "edits": isEdits, "artifactmetadata": isAbout}) {
		return agyQuestion{}, false
	}
	file := text(by, "path")
	if strings.TrimSpace(file) == "" {
		return agyQuestion{}, false
	}
	type change struct {
		target, replacement string
		every               bool
	}
	var changes []change
	_, target := by["target"]
	_, replacement := by["replacement"]
	if target != replacement {
		return agyQuestion{}, false // half a change
	}
	if target {
		changes = append(changes, change{text(by, "target"), text(by, "replacement"), flag(by, "allowmultiple")})
	} else if _, every := by["allowmultiple"]; every {
		return agyQuestion{}, false // it would say nothing
	}
	if v, ok := by["edits"]; ok {
		var list []json.RawMessage
		json.Unmarshal(v, &list)
		for _, e := range list {
			_, in, _ := agyFields(e)
			changes = append(changes, change{text(in, "target"), text(in, "replacement"), flag(in, "allowmultiple")})
		}
	}
	if len(changes) == 0 {
		return agyQuestion{}, false
	}
	var q agyQuestion
	name := fileName(&q, dir, file)
	q.subject = "Change the file " + name
	if len(changes) > 1 {
		q.subject += fmt.Sprintf(", in %d places", len(changes))
	}
	old, remark := provider.Replaced(dir, file)
	shown := remark == replaced
	after, found := old, shown
	for _, c := range changes {
		n := 1
		if c.every {
			n = -1
		}
		if c.target == "" || !strings.Contains(after, c.target) {
			found = false
			break
		}
		after = strings.Replace(after, c.target, c.replacement, n)
	}
	var about []string
	if found {
		// The whole change as it would be in the file now.
		q.diff = name + "\n" + provider.Diff(old, after)
	} else {
		var d strings.Builder
		d.WriteString(name + "\n")
		for _, c := range changes {
			d.WriteString(provider.Diff(c.target, c.replacement))
		}
		q.diff = d.String()
		switch {
		case remark == "":
			about = append(about, "There is no file with this name yet.")
		case !shown:
			about = append(about, strings.TrimSpace(strings.TrimPrefix(remark, replaced)))
		default:
			about = append(about, "Not all of the text to change is in the file now, so each change is shown by itself.")
		}
	}
	for _, c := range changes {
		if c.every {
			about = append(about, "Some changes are made everywhere the text is found.")
			break
		}
	}
	if s := note(by["artifactmetadata"]); s != "" {
		about = append(about, "Antigravity keeps this file as its own note: "+s)
	}
	q.reason = strings.Join(about, "\n")
	return q, true
}

func agyRead(list []field, by map[string]json.RawMessage, dir string) (agyQuestion, bool) {
	types := map[string]string{"path": isText, "startline": isCount, "endline": isCount, "byteoffset": isCount}
	for _, o := range []string{"documentoptions", "spreadsheetoptions", "videooptions", "audiooptions", "imageoptions"} {
		types[o] = isOptions
	}
	if !known(by, types) {
		return agyQuestion{}, false
	}
	file := text(by, "path")
	if strings.TrimSpace(file) == "" {
		return agyQuestion{}, false
	}
	var q agyQuestion
	name := fileName(&q, dir, file)
	q.subject = "Read the file " + name
	start, from := by["startline"]
	end, to := by["endline"]
	switch {
	case from && to:
		q.subject += ", lines " + string(start) + " to " + string(end)
	case from:
		q.subject += ", from line " + string(start)
	case to:
		q.subject += ", up to line " + string(end)
	}
	if v, ok := by["byteoffset"]; ok {
		q.subject += ", from byte " + string(v)
	}
	// How a document, picture or recording is read changes nothing in it, but
	// it is shown all the same.
	var about []string
	for _, f := range list {
		if types[strings.ToLower(f.name)] == isOptions {
			about = append(about, f.name+": "+compact(f.value))
		}
	}
	q.reason = strings.Join(about, "\n")
	return q, true
}

func agyTool(by map[string]json.RawMessage) (agyQuestion, bool) {
	if !known(by, map[string]string{"servername": isText, "toolname": isText, "arguments": isObject}) || by["arguments"] == nil {
		return agyQuestion{}, false
	}
	server, name := text(by, "servername"), text(by, "toolname")
	if strings.TrimSpace(server) == "" || strings.TrimSpace(name) == "" {
		return agyQuestion{}, false
	}
	q := agyQuestion{subject: "Use the tool " + name + " of the MCP server " + server}
	var args map[string]json.RawMessage
	json.Unmarshal(by["arguments"], &args)
	if len(args) == 0 {
		q.subject += ", with nothing to go on"
	} else {
		q.subject += ", with:"
		keys := make([]string, 0, len(args))
		for k := range args {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			q.subject += "\n" + k + ": " + plainly(args[k])
		}
	}
	return q, true
}

// agyUnknown shows a question that can't be read as one of the above, field by
// field, in the order agy sent them. It can only be refused.
func agyUnknown(t tool, name string, list []field) agyQuestion {
	var lines []string
	if t.Title != "" {
		lines = append(lines, t.Title)
	}
	if name != "" {
		lines = append(lines, "Tool: "+name)
	}
	if t.Kind != "" {
		lines = append(lines, "Kind: "+t.Kind)
	}
	if list == nil && len(bytes.TrimSpace(t.RawInput)) > 0 && !isNull(t.RawInput) {
		lines = append(lines, "What it sent: "+compact(t.RawInput))
	}
	for _, f := range list {
		lines = append(lines, f.name+": "+plainly(f.value))
	}
	var diff strings.Builder
	for _, c := range t.Content {
		if c.Type == "diff" {
			diff.WriteString(c.Path + "\n" + provider.Diff(c.OldText, c.NewText))
		}
	}
	return agyQuestion{subject: strings.Join(lines, "\n"), question: "Allow this Antigravity action?", diff: diff.String()}
}

// plainly is a value as a person reads it: text as it is, anything else short.
func plainly(v json.RawMessage) string {
	var s string
	if json.Unmarshal(v, &s) == nil && !isNull(v) {
		if strings.Contains(s, "\n") {
			return "\n  " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n  ")
		}
		return s
	}
	return compact(v)
}

func compact(v json.RawMessage) string {
	var b bytes.Buffer
	if json.Compact(&b, v) != nil {
		return string(v)
	}
	return b.String()
}
