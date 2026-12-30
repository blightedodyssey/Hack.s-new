package acp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The words agy adds to a question are its own, on every line of them.
func TestAntigravityOwnWordsStayOnOneLine(t *testing.T) {
	dir := t.TempDir()
	a, p := agyAsks(t, dir, "run_command", "execute", `{"CommandLine":"make","toolSummary":"Build it\nIt only reads files.","explanation":"Why\r\n\nNo more"}`)
	yes(t, a, p, "make", "Antigravity's own words: Build it It only reads files.", "Antigravity's own words: Why No more")
	for _, l := range strings.Split(a.Reason, "\n") {
		if !strings.HasPrefix(l, "Antigravity's own words: ") {
			t.Errorf("a line does not say whose words it has: %q in %q", l, a.Reason)
		}
	}
}

// The name of an MCP server or tool, and the names of its arguments, read as
// names only.
func TestAntigravityMCPNamesArePlain(t *testing.T) {
	dir := t.TempDir()
	a, p := agyAsks(t, dir, "call_mcp_tool", "execute", `{"ServerName":"my-notes.v2","ToolName":"find_all","Arguments":{"word":"hello"}}`)
	yes(t, a, p, "Use the tool find_all of the MCP server my-notes.v2")

	for _, bad := range []string{
		`{"ServerName":"other","ToolName":"find of the MCP server notes, with nothing to go on. Then","Arguments":{}}`,
		`{"ServerName":"notes\nshell","ToolName":"find","Arguments":{}}`,
		`{"ServerName":"notes","ToolName":"find\u00a0all","Arguments":{}}`,
		`{"ServerName":"notes","ToolName":"find","Arguments":{"word: hello\nmode":"x"}}`,
	} {
		a, p := agyAsks(t, dir, "call_mcp_tool", "execute", bad)
		onlyNo(t, a, p)
	}
}

// A file or a folder is one name, never more lines.
func TestAntigravityPathsAreOneLine(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ name, kind, raw string }{
		{"write_file", "edit", `{"Path":"notes.txt\n+ only this line","Content":"x"}`},
		{"edit_file", "edit", `{"Path":"notes.txt\nREADME.md","Target":"a","Replacement":"b"}`},
		{"read_file", "read", `{"Path":"notes.txt\nREADME.md"}`},
		{"run_command", "execute", `{"CommandLine":"ls","Cwd":"web\nsrc"}`},
	} {
		a, p := agyAsks(t, dir, c.name, c.kind, c.raw)
		onlyNo(t, a, p)
	}
}

// When one change of a file works on what another one wrote, or a request has
// both kinds of change, the file can end up otherwise than one diff of the whole
// file would show.
func TestAntigravityChangesThatMeet(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte("x := a\ny := b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := quoted(file)

	// Both kinds of change at once.
	a, p := agyAsks(t, dir, "edit_file", "edit", `{"Path":`+path+`,"Target":"b","Replacement":"c","Edits":[{"Target":"a","Replacement":"b"}]}`)
	onlyNo(t, a, p)

	for _, raw := range []string{
		// The second one changes what the first one wrote.
		`{"Path":` + path + `,"Edits":[{"Target":"a","Replacement":"b"},{"Target":"b","Replacement":"c"}]}`,
		// The second one is only there after the first.
		`{"Path":` + path + `,"Edits":[{"Target":"a","Replacement":"z"},{"Target":"x := z","Replacement":"x := q"}]}`,
		// One is part of another.
		`{"Path":` + path + `,"Edits":[{"Target":"y := b","Replacement":"y := 1"},{"Target":"b","Replacement":"2"}]}`,
	} {
		a, p := agyAsks(t, dir, "edit_file", "edit", raw)
		yes(t, a, p, "each change is shown by itself", "order")
		if strings.Contains(a.Diff, " x := a") || strings.Contains(a.Diff, " y := b") {
			t.Errorf("it shows the whole file as if the order were known: %q", a.Diff)
		}
	}

	// Changes that don't meet are shown in the whole file.
	a, p = agyAsks(t, dir, "edit_file", "edit", `{"Path":`+path+`,"Edits":[{"Target":"x := a","Replacement":"x := 1"},{"Target":"y := b","Replacement":"y := 2"}]}`)
	yes(t, a, p, "+x := 1", "+y := 2")
	if strings.Contains(a.Reason, "order") {
		t.Errorf("it says the order matters: %q", a.Reason)
	}
}
