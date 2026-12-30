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

// The command that agy asks to run, as seen on toto. It showed what agy sent,
// and could only be refused.
func TestAntigravityCommand(t *testing.T) {
	dir := t.TempDir()
	a, p := agyAsks(t, dir, "run_command", "execute", `{"CommandLine":"ls -la"}`)
	yes(t, a, p, "ls -la", "Commands can change files outside this folder")
	if a.Subject != "ls -la" {
		t.Errorf("the command is not shown by itself: %q", a.Subject)
	}

	a, p = agyAsks(t, dir, "default_api:run_command", "execute", `{"CommandLine":"go test ./...","toolSummary":"Run the tests","NotificationTimeoutSeconds":30,"BypassSandbox":true}`)
	yes(t, a, p, "go test ./...", "Run the tests", "30 seconds", "Without Antigravity's own sandbox")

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
