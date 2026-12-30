package acp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// agyAsks asks as agy 1.6.6 does: the tool's name, its kind, the model's own
// fields, and the two options it always offers.
func agyAsks(t *testing.T, dir, name, kind, raw string) (provider.Approval, permission) {
	t.Helper()
	s := &session{name: "Antigravity", dir: dir, pending: "session/prompt", asks: map[string]permission{}}
	s.id.Store("sid")
	params, err := json.Marshal(map[string]any{
		"sessionId": "sid",
		"toolCall":  map[string]any{"toolCallId": "c", "name": name, "kind": kind, "title": "From agy", "status": "pending", "rawInput": json.RawMessage(raw)},
		"options":   []map[string]string{{"optionId": "allow", "name": "Allow", "kind": "allow_once"}, {"optionId": "deny", "name": "Deny", "kind": "reject_once"}},
	})
	if err != nil {
		t.Fatal(raw, err)
	}
	s.request(envelope{ID: json.RawMessage(`7`), Method: "session/request_permission", Params: params})
	if len(s.batch) != 1 {
		t.Fatalf("%s: %v", raw, s.batch)
	}
	a, ok := s.batch[0].(provider.Approval)
	if !ok {
		t.Fatalf("%s: %v", raw, s.batch[0])
	}
	return a, s.asks[a.ID]
}

// yes checks that a question can be answered both ways and reads plainly.
func yes(t *testing.T, a provider.Approval, p permission, want ...string) {
	t.Helper()
	if a.OnlyNo || p.allow != "allow" || p.deny != "deny" {
		t.Errorf("it can only be refused: %+v", a)
	}
	if strings.HasPrefix(strings.TrimSpace(a.Subject), "{") || strings.Contains(a.Subject, `":`) {
		t.Errorf("it shows what agy sent, not what it would do: %q", a.Subject)
	}
	all := a.Question + "\n" + a.Subject + "\n" + a.Reason + "\n" + a.Diff + "\n" + a.Warning
	for _, w := range want {
		if !strings.Contains(all, w) {
			t.Errorf("%q is not shown in %q", w, all)
		}
	}
}

func onlyNo(t *testing.T, a provider.Approval, p permission) {
	t.Helper()
	if !a.OnlyNo || p.allow != "" || p.deny != "deny" {
		t.Errorf("it can be allowed: %+v", a)
	}
}

func quoted(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// The exact request that the live agy sent on the laptop. WaitMsBeforeAsync
// is a field that agy 1.6.6 has for its commands, and toolSummary is its own
// words, so both are taken and shown.
func TestAntigravityLiveCommand(t *testing.T) {
	dir := t.TempDir()
	a, p := agyAsks(t, dir, "run_command", "execute", `{"CommandLine":"ls -la","WaitMsBeforeAsync":5000,"toolSummary":"List repository files"}`)
	yes(t, a, p, "ls -la", "Antigravity's own words: List repository files", "5000 milliseconds")
	if a.Subject != "ls -la" {
		t.Errorf("the command is not shown by itself: %q", a.Subject)
	}

	// The rest of what agy 1.6.6 can send with a command.
	a, p = agyAsks(t, dir, "run_command", "execute", `{"CommandLine":"npm start","Cwd":`+quoted(filepath.Join(dir, "web"))+`,"WaitMsBeforeAsync":500,"IsDaemon":true,"NotificationTimeoutSeconds":60,"toolAction":"Start the server","explanation":"For the preview","waitForPreviousTools":true}`)
	yes(t, a, p, "npm start", "It runs in web", "keeps running in the background after your yes", "Keeps running in the background", "Start the server", "For the preview")
	a, p = agyAsks(t, dir, "run_command", "execute", `{"CommandLine":"pwd","Cwd":`+quoted(dir)+`}`)
	yes(t, a, p, "pwd")
}

// When a question can only be refused, it says which field stopped it.
func TestAntigravitySaysWhatStoppedIt(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ name, kind, raw, want string }{
		{"run_command", "execute", `{"CommandLine":"ls","RunPersistent":true}`, "the field RunPersistent is not one that agy 1.6.6 has for this tool"},
		{"run_command", "execute", `{"CommandLine":"ls","RequestedTerminalID":"t1"}`, "RequestedTerminalID"},
		{"run_command", "execute", `{"CommandLine":"ls","Cwd":"/elsewhere"}`, "the field Cwd names a folder outside this agent's copy: /elsewhere"},
		{"run_command", "execute", `{"CommandLine":"ls","WaitMsBeforeAsync":"soon"}`, "the field WaitMsBeforeAsync is not a whole number"},
		{"run_command", "execute", `{"toolSummary":"List"}`, "the field CommandLine is missing"},
		{"run_command", "execute", `{"CommandLine":" "}`, "the field CommandLine is empty"},
		{"run_command", "execute", `{"CommandLine":"ls","commandline":"rm"}`, "a field is in it twice"},
		{"run_command", "edit", `{"CommandLine":"ls"}`, "as execute, not as edit"},
		{"write_file", "edit", `{"Path":"/a","Content":"x","Mode":"0755"}`, "the field Mode is not one"},
		{"write_file", "edit", `{"Path":"/a","Content":"x","Overwrite":true,"Append":true}`, "both to replace the file and to add to its end"},
		{"edit_file", "edit", `{"Path":"/a","Edits":[{"Target":"a"}]}`, "Target or Replacement is missing"},
		{"read_file", "read", `{"Path":"/a","toolSummary":7}`, "the field toolSummary is not text"},
		{"browser_navigate", "other", `{"Url":"https://example.com"}`, "can't tell what the tool browser_navigate does"},
	} {
		a, p := agyAsks(t, dir, c.name, c.kind, c.raw)
		onlyNo(t, a, p)
		if !strings.Contains(a.Reason, c.want) {
			t.Errorf("%s %s does not say what stopped it: %q", c.name, c.raw, a.Reason)
		}
	}
}

// Every tool takes the words that agy 1.6.6 can add to any of them.
func TestAntigravityOwnWordsOnEveryTool(t *testing.T) {
	dir := t.TempDir()
	file := quoted(filepath.Join(dir, "a.txt"))
	words := `"toolSummary":"Why","toolAction":"Doing it","explanation":"Because","waitForPreviousTools":false`
	for name, c := range map[string]struct{ kind, raw string }{
		"run_command":   {"execute", `{"CommandLine":"ls",` + words + `}`},
		"write_file":    {"edit", `{"Path":` + file + `,"Content":"x",` + words + `}`},
		"edit_file":     {"edit", `{"Path":` + file + `,"Target":"x","Replacement":"y",` + words + `}`},
		"read_file":     {"read", `{"Path":` + file + `,` + words + `}`},
		"call_mcp_tool": {"execute", `{"ServerName":"s","ToolName":"t","Arguments":{},` + words + `}`},
	} {
		a, p := agyAsks(t, dir, name, c.kind, c.raw)
		yes(t, a, p, "Antigravity's own words: Why", "Doing it", "Because")
	}
}

// The command that agy asks to run, as seen on toto. It showed what agy sent,
// and could only be refused.
func TestAntigravityCommand(t *testing.T) {
	dir := t.TempDir()
	a, p := agyAsks(t, dir, "run_command", "execute", `{"CommandLine":"ls -la"}`)
	yes(t, a, p, "ls -la", "Commands can change files outside this folder")
	if a.Subject != "ls -la" {
		t.Errorf("the command is not shown by itself: %q", a.Subject)
	}

	a, p = agyAsks(t, dir, "default_api:run_command", "execute", `{"CommandLine":"go test ./...","toolSummary":"Run the tests","NotificationTimeoutSeconds":30,"BypassSandbox":false}`)
	yes(t, a, p, "go test ./...", "Run the tests", "30 seconds")

	// A command never runs without agy's own sandbox, and the box says why.
	a, p = agyAsks(t, dir, "run_command", "execute", `{"CommandLine":"go test ./...","BypassSandbox":true}`)
	onlyNo(t, a, p)
	if !strings.Contains(a.Reason, "the field BypassSandbox asks to run it without Antigravity's own sandbox") || !strings.Contains(a.Subject, "BypassSandbox: true") {
		t.Errorf("it does not name the field that stopped it: %+v", a)
	}

	// agy reads the names without regard to capitals, so this is the same.
	a, p = agyAsks(t, dir, "run_command", "execute", `{"commandline":"pwd"}`)
	yes(t, a, p, "pwd")

	for _, bad := range []string{
		`{"CommandLine":""}`,
		`{"CommandLine":"  "}`,
		`{"CommandLine":7}`,
		`{"CommandLine":null}`,
		`{}`,
		`{"CommandLine":"ls","CommandLine":"rm -rf x"}`,
		`{"CommandLine":"ls","commandline":"rm -rf x"}`,
		`{"CommandLine":"ls","Cwd":"/elsewhere"}`,
		`{"CommandLine":"ls","BypassSandbox":"yes"}`,
		`{"CommandLine":"ls","NotificationTimeoutSeconds":-1}`,
		`{"CommandLine":"ls","NotificationTimeoutSeconds":1.5}`,
		`["ls"]`,
		`"ls"`,
	} {
		a, p := agyAsks(t, dir, "run_command", "execute", bad)
		onlyNo(t, a, p)
		if bad != `{}` && strings.HasPrefix(a.Subject, `{"sessionId"`) {
			t.Errorf("%s shows the whole request: %q", bad, a.Subject)
		}
	}
	// A command can't come as another kind.
	a, p = agyAsks(t, dir, "run_command", "edit", `{"CommandLine":"ls"}`)
	onlyNo(t, a, p)
}

// write_file with every field agy 1.6.6 knows for it.
func TestAntigravityWriteFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	a, p := agyAsks(t, dir, "write_file", "edit", `{"Path":`+quoted(file)+`,"Content":"one\n"}`)
	yes(t, a, p, "Write the file", "notes.txt", "+one")

	if err := os.WriteFile(file, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, p = agyAsks(t, dir, "write_file", "edit", `{"Path":`+quoted(file)+`,"Content":"one\n","Overwrite":true,"ArtifactMetadata":{"Summary":"A plan","UserFacing":true,"RequestFeedback":false}}`)
	yes(t, a, p, "-old", "+one", "replaced", "A plan")

	a, p = agyAsks(t, dir, "write_file", "edit", `{"Path":`+quoted(file)+`,"Content":"two\n","Append":true}`)
	yes(t, a, p, "Add to the end of the file", "+two", "added at its end")
	if strings.Contains(a.Diff, "-old") {
		t.Errorf("adding to the end takes nothing away: %q", a.Diff)
	}

	a, p = agyAsks(t, dir, "write_file", "edit", `{"Path":`+quoted(file)+`,"Content":"one\n","Overwrite":false}`)
	yes(t, a, p, "told not to replace it")

	// Outside the copy, the question says so, as for every other write.
	a, p = agyAsks(t, dir, "write_file", "edit", `{"Path":"/elsewhere/x.txt","Content":"one\n"}`)
	yes(t, a, p, "Outside this agent's folder")

	for _, bad := range []string{
		`{"Path":"","Content":"x"}`,
		`{"Path":` + quoted(file) + `}`,
		`{"Path":` + quoted(file) + `,"Content":"x","Mode":"0755"}`,
		`{"Path":` + quoted(file) + `,"Content":"x","Append":"yes"}`,
		`{"Path":` + quoted(file) + `,"Content":"x","ArtifactMetadata":{"Summary":"s","Run":"x"}}`,
		`{"Path":` + quoted(file) + `,"Content":"x","ArtifactMetadata":"s"}`,
		`{"Path":` + quoted(file) + `,"Content":"x","path":"/elsewhere/b"}`,
		`{"Path":` + quoted(file) + `,"Content":"x","ArtifactMetadata":{"Summary":"s","summary":"t"}}`,
	} {
		a, p := agyAsks(t, dir, "write_file", "edit", bad)
		onlyNo(t, a, p)
	}
}

// edit_file in each of the three shapes that agy 1.6.6 has for it.
func TestAntigravityEditFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte("a := 1\nb := 1\nc := 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := quoted(file)

	a, p := agyAsks(t, dir, "edit_file", "edit", `{"Path":`+path+`,"Target":"b := 1","Replacement":"b := 2"}`)
	yes(t, a, p, "Change the file", "main.go", "-b := 1", "+b := 2", " a := 1")

	a, p = agyAsks(t, dir, "edit_file", "edit", `{"Path":`+path+`,"Target":":= 1","Replacement":":= 3","AllowMultiple":true}`)
	yes(t, a, p, "-a := 1", "+a := 3", "+c := 3", "everywhere")

	a, p = agyAsks(t, dir, "edit_file", "edit", `{"Path":`+path+`,"Edits":[{"Target":"a := 1","Replacement":"a := 0"},{"Target":"c := 1","Replacement":"c := 9","AllowMultiple":false}]}`)
	yes(t, a, p, "in 2 places", "+a := 0", "+c := 9")

	// Without AllowMultiple, text that is there twice may change in both places.
	a, p = agyAsks(t, dir, "edit_file", "edit", `{"Path":`+path+`,"Target":":= 1","Replacement":":= 4"}`)
	yes(t, a, p, "+a := 4", "+c := 4", "more than once")

	// Text that is not in the file now is shown change by change.
	a, p = agyAsks(t, dir, "edit_file", "edit", `{"Path":`+path+`,"Target":"zzz","Replacement":"yyy"}`)
	yes(t, a, p, "-zzz", "+yyy", "each change is shown by itself")

	for _, bad := range []string{
		`{"Path":` + path + `}`,
		`{"Path":` + path + `,"Target":"a"}`,
		`{"Path":` + path + `,"Replacement":"a"}`,
		`{"Path":` + path + `,"AllowMultiple":true}`,
		`{"Path":` + path + `,"Edits":[]}`,
		`{"Path":` + path + `,"Edits":[{"Target":"a"}]}`,
		`{"Path":` + path + `,"Edits":[{"Target":"a","Replacement":"b","Line":3}]}`,
		`{"Path":` + path + `,"Edits":"a"}`,
		`{"Path":"","Target":"a","Replacement":"b"}`,
		`{"Path":` + path + `,"Target":"a","Replacement":"b","Target":"c"}`,
		`{"Path":` + path + `,"Target":"a","Replacement":"b","Force":true}`,
	} {
		a, p := agyAsks(t, dir, "edit_file", "edit", bad)
		onlyNo(t, a, p)
	}
}

// read_file asks for a file outside the workspace.
func TestAntigravityReadFile(t *testing.T) {
	dir := t.TempDir()
	a, p := agyAsks(t, dir, "read_file", "read", `{"Path":"/etc/hostname"}`)
	yes(t, a, p, "Read the file", "hostname", "Outside this agent's folder")

	a, p = agyAsks(t, dir, "read_file", "read", `{"Path":"/etc/hostname","StartLine":2,"EndLine":9}`)
	yes(t, a, p, "lines 2 to 9")

	a, p = agyAsks(t, dir, "read_file", "read", `{"Path":"/tmp/a.pdf","ByteOffset":10,"DocumentOptions":{"Pages":"1-2"}}`)
	yes(t, a, p, "from byte 10", "DocumentOptions", "1-2")

	for _, bad := range []string{
		`{"Path":""}`,
		`{"Path":"/a","StartLine":"2"}`,
		`{"Path":"/a","Then":"rm"}`,
		`{"Path":"/a","DocumentOptions":"x"}`,
		`{"Path":"/a","path":"/b"}`,
	} {
		a, p := agyAsks(t, dir, "read_file", "read", bad)
		onlyNo(t, a, p)
	}
}

// call_mcp_tool names the server and the tool.
func TestAntigravityMCPTool(t *testing.T) {
	dir := t.TempDir()
	a, p := agyAsks(t, dir, "call_mcp_tool", "execute", `{"ServerName":"notes","ToolName":"find","Arguments":{"word":"hello","limit":3}}`)
	yes(t, a, p, "Use the tool find of the MCP server notes", "word: hello", "limit: 3")

	a, p = agyAsks(t, dir, "call_mcp_tool", "execute", `{"ServerName":"notes","ToolName":"list","Arguments":{}}`)
	yes(t, a, p, "list", "nothing to go on")

	for _, bad := range []string{
		`{"ServerName":"notes","ToolName":"find"}`,
		`{"ServerName":"","ToolName":"find","Arguments":{}}`,
		`{"ServerName":"notes","ToolName":"find","Arguments":[]}`,
		`{"ServerName":"notes","ToolName":"find","Arguments":{},"Server":"other"}`,
		`{"ServerName":"notes","ToolName":"find","Arguments":{"a":1,"a":2}}`,
	} {
		a, p := agyAsks(t, dir, "call_mcp_tool", "execute", bad)
		onlyNo(t, a, p)
	}
}

// What can't be read is still shown field by field, and can only be refused:
// a lasting permission, an MCP tool that agy offers by its own name, the
// browser, and the older tools whose fields were not seen.
func TestAntigravityUnknownIsShownPlainly(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ name, kind, raw, want string }{
		{"ask_permission", "execute", `{"Action":"command","Target":"npm","Reason":"To install"}`, "Action: command"},
		{"find", "other", `{"word":"hello"}`, "word: hello"},
		{"browser_navigate", "other", `{"Url":"https://example.com"}`, "Url: https://example.com"},
		{"write_to_file", "edit", `{"TargetFile":"/a","CodeContent":"x\ny\n"}`, "CodeContent: \n  x\n  y"},
		{"run_command", "execute", `{"CommandLine":"ls","CommandLine":"rm"}`, "From agy"},
	} {
		a, p := agyAsks(t, dir, c.name, c.kind, c.raw)
		onlyNo(t, a, p)
		if !strings.Contains(a.Subject, c.want) || strings.Contains(a.Subject, "sessionId") {
			t.Errorf("%s %s is not shown plainly: %q", c.name, c.raw, a.Subject)
		}
	}
}
