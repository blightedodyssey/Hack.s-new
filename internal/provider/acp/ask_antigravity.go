package acp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// What Antigravity asks about, by the name of its tool. The names, kinds and
// fields are those of agy 1.6.6. agy reads the fields without regard to
// capitals, as Go does, so they are compared in small letters here, and two
// that differ only in capitals are a repeat.
//
// Each question says in plain words what would happen. Yes is offered only
// when every field is known and has the right type. Anything else is shown
// field by field, says which field stopped it, and can only be refused.
type agyQuestion struct {
	subject, question, reason, warning, diff string
	yes                                      bool
}

// A field is a name and its value, in the order agy sent them.
type field struct {
	name  string
	value json.RawMessage
}

// fields is what one request holds: in order, and by its name in small letters.
type fields struct {
	list []field
	by   map[string]json.RawMessage
}

// agyFields reads the fields of a request. It refuses a repeated key at any
// depth, because which of the two agy uses is not for this side to guess.
func agyFields(raw json.RawMessage) (fields, string) {
	if !noRepeats(raw) {
		return fields{}, "a field is in it twice"
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return fields{}, "it is not a list of fields"
	}
	f := fields{by: map[string]json.RawMessage{}}
	for d.More() {
		tok, err := d.Token()
		name, ok := tok.(string)
		if err != nil || !ok {
			return fields{}, "it is not a list of fields"
		}
		var v json.RawMessage
		if d.Decode(&v) != nil {
			return fields{}, "it is not a list of fields"
		}
		low := strings.ToLower(name)
		if _, seen := f.by[low]; seen {
			return fields{}, "a field is in it twice"
		}
		f.by[low] = v
		f.list = append(f.list, field{name, v})
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
		return fields{}, "it is not a list of fields"
	}
	return f, ""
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

// own are the fields agy 1.6.6 can add to any tool: words for the person, and
// whether to wait for the tools before. None changes what the tool does.
var own = map[string]string{"toolsummary": isText, "toolaction": isText, "explanation": isText, "waitforprevioustools": isFlag}

// check says why the fields of a request can't be taken, or nothing if every
// one is known, with its type.
func (f fields) check(types map[string]string) string {
	for _, x := range f.list {
		low := strings.ToLower(x.name)
		t, ok := types[low]
		if !ok {
			t, ok = own[low]
		}
		if !ok {
			return "the field " + x.name + " is not one that agy 1.6.6 has for this tool"
		}
		if why := typed(x.value, t); why != "" {
			return "the field " + x.name + " " + why
		}
	}
	return ""
}

var typeNames = map[string]string{isText: "text", isFlag: "true or false", isCount: "a whole number", isObject: "a list of fields", isOptions: "a list of fields", isEdits: "a list of changes", isAbout: "a note with only a summary"}

func typed(v json.RawMessage, t string) string {
	wrong := "is not " + typeNames[t]
	switch t {
	case isText:
		var s string
		if json.Unmarshal(v, &s) != nil || isNull(v) {
			return wrong
		}
	case isFlag:
		var b bool
		if json.Unmarshal(v, &b) != nil || isNull(v) {
			return wrong
		}
	case isCount:
		var n float64
		if json.Unmarshal(v, &n) != nil || isNull(v) || n < 0 || n != math.Trunc(n) || n >= 1<<31 {
			return wrong
		}
	case isObject, isOptions:
		var m map[string]any
		if json.Unmarshal(v, &m) != nil || m == nil {
			return wrong
		}
	case isEdits:
		var list []json.RawMessage
		if json.Unmarshal(v, &list) != nil || len(list) == 0 {
			return wrong
		}
		for _, e := range list {
			in, why := agyFields(e)
			if why == "" {
				why = in.check(map[string]string{"target": isText, "replacement": isText, "allowmultiple": isFlag})
			}
			if why == "" && (in.by["target"] == nil || in.by["replacement"] == nil) {
				why = "Target or Replacement is missing"
			}
			if why != "" {
				return "has a change that can't be read: " + why
			}
		}
	case isAbout:
		in, why := agyFields(v)
		if why == "" {
			why = in.check(map[string]string{"summary": isText, "userfacing": isFlag, "requestfeedback": isFlag})
		}
		if why != "" {
			return wrong
		}
	}
	return ""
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

// needs says which of these fields is missing or empty.
func (f fields) needs(names ...string) string {
	for _, n := range names {
		v, ok := f.by[strings.ToLower(n)]
		if !ok {
			return "the field " + n + " is missing"
		}
		var s string
		if json.Unmarshal(v, &s) == nil && strings.TrimSpace(s) == "" {
			return "the field " + n + " is empty"
		}
	}
	return ""
}

// oneLine says which of these fields of text has more than one line. A name
// of a file or a folder that runs over lines can look like more than one name,
// or like a line of the diff below it.
func (f fields) oneLine(names ...string) string {
	for _, n := range names {
		if strings.Contains(text(f.by, strings.ToLower(n)), "\n") {
			return "the field " + n + " has a line break in it"
		}
	}
	return ""
}

// aName says whether a text is one name: no spaces, line breaks or characters
// that can't be seen, so that it can't read as more words of the question.
func aName(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) || !unicode.IsGraphic(r) {
			return false
		}
	}
	return s != ""
}

// has says whether a field is there at all.
func (f fields) has(name string) string {
	if _, ok := f.by[strings.ToLower(name)]; !ok {
		return "the field " + name + " is missing"
	}
	return ""
}

// The kind that agy 1.6.6 gives each tool that can be allowed.
var agyKinds = map[string]string{"run_command": "execute", "write_file": "edit", "edit_file": "edit", "read_file": "read", "call_mcp_tool": "execute"}

// antigravity reads one question of Antigravity's.
func antigravity(t tool, dir string) agyQuestion {
	name := strings.TrimPrefix(t.Name, "default_api:")
	f, why := agyFields(t.RawInput)
	var q agyQuestion
	if why == "" {
		switch kind, ok := agyKinds[name]; {
		case !ok:
			why = "Border-line can't tell what the tool " + name + " does"
		case kind != t.Kind:
			why = "agy 1.6.6 asks for " + name + " as " + kind + ", not as " + cmpKind(t.Kind)
		case name == "run_command":
			q, why = agyCommand(f, dir)
		case name == "write_file":
			q, why = agyWrite(f, dir)
		case name == "edit_file":
			q, why = agyEdit(f, dir)
		case name == "read_file":
			q, why = agyRead(f, dir)
		case name == "call_mcp_tool":
			q, why = agyTool(f)
		}
	}
	if why != "" {
		return agyUnknown(t, name, f, why)
	}
	// What agy says itself is shown as its words, and decides nothing.
	var said []string
	for _, n := range []string{"toolsummary", "toolaction", "explanation"} {
		// On one line, so that no line of them reads as Border-line's.
		if s := strings.Join(strings.Fields(text(f.by, n)), " "); s != "" && !strings.Contains(strings.Join(said, "\n"), s) {
			said = append(said, "Antigravity's own words: "+s)
		}
	}
	q.reason = strings.TrimSpace(strings.Join(said, "\n") + "\n" + q.reason)
	q.question += "Allow this Antigravity action?"
	q.yes = true
	return q
}

func cmpKind(kind string) string {
	if kind == "" {
		return "no kind"
	}
	return kind
}

func agyCommand(f fields, dir string) (agyQuestion, string) {
	why := f.check(map[string]string{"commandline": isText, "cwd": isText, "waitmsbeforeasync": isCount, "isdaemon": isFlag, "notificationtimeoutseconds": isCount, "bypasssandbox": isFlag})
	if why == "" {
		why = f.needs("CommandLine")
	}
	if why == "" {
		why = f.oneLine("Cwd")
	}
	if why == "" && flag(f.by, "bypasssandbox") {
		// You chose that a command never runs without agy's own sandbox.
		why = "the field BypassSandbox asks to run it without Antigravity's own sandbox"
	}
	if why != "" {
		return agyQuestion{}, why
	}
	q := agyQuestion{subject: text(f.by, "commandline"), question: "Commands can change files outside this folder. "}
	var about []string
	if _, ok := f.by["cwd"]; ok {
		// Where it runs changes what it does, so only the copy is taken.
		at := text(f.by, "cwd")
		name, note, warning := provider.CheckPath(dir, at)
		if note != "" || warning != "" || strings.TrimSpace(at) == "" {
			return agyQuestion{}, "the field Cwd names a folder outside this agent's copy: " + at
		}
		about = append(about, "It runs in "+name+".")
	}
	if v, ok := f.by["waitmsbeforeasync"]; ok {
		about = append(about, "Antigravity waits "+string(v)+" milliseconds for it to finish, then lets it go on in the background.")
	}
	if flag(f.by, "isdaemon") {
		q.warning = "Keeps running in the background"
		about = append(about, "It keeps running in the background after your yes, until Antigravity ends.")
	}
	if v, ok := f.by["notificationtimeoutseconds"]; ok {
		about = append(about, "If it still runs "+string(v)+" seconds after that, Antigravity is told so.")
	}
	q.reason = strings.Join(about, "\n")
	return q, ""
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

// note is the summary agy keeps with a file that it writes for itself.
func note(v json.RawMessage) string {
	f, _ := agyFields(v)
	return strings.TrimSpace(text(f.by, "summary"))
}

// There is a file, and what is in it can be shown.
const replaced = "There is already a file with this name. It would be replaced."

func agyWrite(f fields, dir string) (agyQuestion, string) {
	why := f.check(map[string]string{"path": isText, "content": isText, "overwrite": isFlag, "append": isFlag, "artifactmetadata": isAbout})
	if why == "" {
		why = f.needs("Path")
	}
	if why == "" {
		why = f.oneLine("Path")
	}
	if why == "" {
		why = f.has("Content") // an empty file is a file
	}
	if why == "" && flag(f.by, "overwrite") && flag(f.by, "append") {
		why = "it asks both to replace the file and to add to its end"
	}
	if why != "" {
		return agyQuestion{}, why
	}
	file := text(f.by, "path")
	var q agyQuestion
	name := fileName(&q, dir, file)
	content := text(f.by, "content")
	old, remark := provider.Replaced(dir, file)
	var about []string
	if flag(f.by, "append") {
		q.subject = "Add to the end of the file " + name
		remark = strings.Replace(remark, "It would be replaced.", "This is added at its end.", 1)
		q.diff = name + "\n" + provider.Diff(old, old+content)
	} else {
		q.subject = "Write the file " + name
		if _, said := f.by["overwrite"]; said && !flag(f.by, "overwrite") {
			remark = strings.Replace(remark, "It would be replaced.", "Antigravity was told not to replace it, so the write should fail.", 1)
		}
		q.diff = name + "\n" + provider.Diff(old, content)
	}
	if remark != "" {
		about = append(about, remark)
	}
	if s := note(f.by["artifactmetadata"]); s != "" {
		about = append(about, "Antigravity keeps this file as its own note: "+s)
	}
	q.reason = strings.Join(about, "\n")
	return q, ""
}

func agyEdit(f fields, dir string) (agyQuestion, string) {
	why := f.check(map[string]string{"path": isText, "target": isText, "replacement": isText, "allowmultiple": isFlag, "edits": isEdits, "artifactmetadata": isAbout})
	if why == "" {
		why = f.needs("Path")
	}
	if why == "" {
		why = f.oneLine("Path")
	}
	_, target := f.by["target"]
	_, replacement := f.by["replacement"]
	switch {
	case why != "":
	case target != replacement:
		why = "it has only half of a change, Target or Replacement"
	case !target && f.by["allowmultiple"] != nil:
		why = "it says AllowMultiple without a change"
	case !target && f.by["edits"] == nil:
		why = "it names no change"
	case target && f.by["edits"] != nil:
		// Which of the two agy makes first is not for this side to guess.
		why = "it has a change in Target and more in Edits"
	}
	if why != "" {
		return agyQuestion{}, why
	}
	type change struct {
		target, replacement string
		every               bool
	}
	var changes []change
	if target {
		changes = append(changes, change{text(f.by, "target"), text(f.by, "replacement"), flag(f.by, "allowmultiple")})
	}
	if v, ok := f.by["edits"]; ok {
		var list []json.RawMessage
		json.Unmarshal(v, &list)
		for _, e := range list {
			in, _ := agyFields(e)
			changes = append(changes, change{text(in.by, "target"), text(in.by, "replacement"), flag(in.by, "allowmultiple")})
		}
	}
	var q agyQuestion
	name := fileName(&q, dir, text(f.by, "path"))
	q.subject = "Change the file " + name
	if len(changes) > 1 {
		q.subject += fmt.Sprintf(", in %d places", len(changes))
	}
	old, remark := provider.Replaced(dir, text(f.by, "path"))
	shown := remark == replaced
	after, found, unsure := old, shown, false
	// When changes meet, what the file becomes depends on the order in which
	// agy makes them, and on whether each looks at the file as it was. Then no
	// one diff of the whole file can be shown.
	meet := false
	for i, c := range changes {
		for j, d := range changes {
			if i != j && c.target != "" && (strings.Contains(d.replacement, c.target) || strings.Contains(d.target, c.target)) {
				meet = true
			}
		}
	}
	for _, c := range changes {
		n := strings.Count(after, c.target)
		if c.target == "" || n == 0 {
			found = false
			break
		}
		// agy 1.6.6 has three versions of this tool. When the text is there more
		// than once, one changes every place and the others refuse, unless
		// AllowMultiple says every place. The question shows every place.
		unsure = unsure || n > 1 && !c.every
		after = strings.ReplaceAll(after, c.target, c.replacement)
	}
	if found && !meet && len(changes) > 1 {
		back := old
		for i := len(changes) - 1; i >= 0; i-- {
			if !strings.Contains(back, changes[i].target) {
				meet = true
				break
			}
			back = strings.ReplaceAll(back, changes[i].target, changes[i].replacement)
		}
		meet = meet || back != after
	}
	found = found && !meet
	var about []string
	if found {
		q.diff = name + "\n" + provider.Diff(old, after)
	} else {
		var d strings.Builder
		d.WriteString(name + "\n")
		for _, c := range changes {
			d.WriteString(provider.Diff(c.target, c.replacement))
		}
		q.diff = d.String()
		switch {
		case meet:
			about = append(about, "Some changes meet, so what the file becomes depends on the order in which Antigravity makes them. So each change is shown by itself.")
		case remark == "":
			about = append(about, "There is no file with this name yet.")
		case !shown:
			about = append(about, strings.TrimSpace(strings.TrimPrefix(remark, replaced)))
		default:
			about = append(about, "Not all of the text to change is in the file now, so each change is shown by itself.")
		}
	}
	if unsure && found {
		about = append(about, "Some text to change is in the file more than once. Depending on how agy reads it, every place changes, as shown, or the change fails.")
	}
	for _, c := range changes {
		if c.every {
			about = append(about, "Some changes are made everywhere the text is found.")
			break
		}
	}
	if s := note(f.by["artifactmetadata"]); s != "" {
		about = append(about, "Antigravity keeps this file as its own note: "+s)
	}
	q.reason = strings.Join(about, "\n")
	return q, ""
}

func agyRead(f fields, dir string) (agyQuestion, string) {
	types := map[string]string{"path": isText, "startline": isCount, "endline": isCount, "byteoffset": isCount}
	for _, o := range []string{"documentoptions", "spreadsheetoptions", "videooptions", "audiooptions", "imageoptions"} {
		types[o] = isOptions
	}
	why := f.check(types)
	if why == "" {
		why = f.needs("Path")
	}
	if why == "" {
		why = f.oneLine("Path")
	}
	if why != "" {
		return agyQuestion{}, why
	}
	var q agyQuestion
	name := fileName(&q, dir, text(f.by, "path"))
	q.subject = "Read the file " + name
	start, from := f.by["startline"]
	end, to := f.by["endline"]
	switch {
	case from && to:
		q.subject += ", lines " + string(start) + " to " + string(end)
	case from:
		q.subject += ", from line " + string(start)
	case to:
		q.subject += ", up to line " + string(end)
	}
	if v, ok := f.by["byteoffset"]; ok {
		q.subject += ", from byte " + string(v)
	}
	// How a document, picture or recording is read changes nothing in it, but
	// it is shown all the same.
	var about []string
	for _, x := range f.list {
		if types[strings.ToLower(x.name)] == isOptions {
			about = append(about, x.name+": "+compact(x.value))
		}
	}
	q.reason = strings.Join(about, "\n")
	return q, ""
}

func agyTool(f fields) (agyQuestion, string) {
	why := f.check(map[string]string{"servername": isText, "toolname": isText, "arguments": isObject})
	if why == "" {
		why = f.needs("ServerName", "ToolName", "Arguments")
	}
	switch {
	case why != "":
	case !aName(text(f.by, "servername")):
		why = "the field ServerName is not a single name"
	case !aName(text(f.by, "toolname")):
		why = "the field ToolName is not a single name"
	}
	if why != "" {
		return agyQuestion{}, why
	}
	q := agyQuestion{subject: "Use the tool " + text(f.by, "toolname") + " of the MCP server " + text(f.by, "servername")}
	var args map[string]json.RawMessage
	json.Unmarshal(f.by["arguments"], &args)
	for k := range args {
		if strings.Contains(k, "\n") {
			return agyQuestion{}, "a name in the field Arguments has a line break in it"
		}
	}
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
	return q, ""
}

// agyUnknown shows a question that can't be taken, field by field, in the
// order agy sent them, and says why. It can only be refused.
func agyUnknown(t tool, name string, f fields, why string) agyQuestion {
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
	if f.list == nil && len(bytes.TrimSpace(t.RawInput)) > 0 && !isNull(t.RawInput) {
		lines = append(lines, "What it sent: "+compact(t.RawInput))
	}
	for _, x := range f.list {
		lines = append(lines, x.name+": "+plainly(x.value))
	}
	var diff strings.Builder
	for _, c := range t.Content {
		if c.Type == "diff" {
			diff.WriteString(c.Path + "\n" + provider.Diff(c.OldText, c.NewText))
		}
	}
	return agyQuestion{
		subject:  strings.Join(lines, "\n"),
		question: "Allow this Antigravity action?",
		reason:   "Only no, because " + why + ".",
		diff:     diff.String(),
	}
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
