package codex

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// wired is a session with a tool that says nothing. The test says it instead,
// with messages as the real Codex 0.175.0 sent them, and reads what the
// adapter makes of them and what it answers.
type wired struct {
	*Session
	t    *testing.T
	file string
	read int
}

func wire(t *testing.T, m provider.Mode) *wired {
	t.Helper()
	w := &wired{t: t, file: filepath.Join(t.TempDir(), "sent")}
	w.Session = newSession(provider.Options{Command: "sh", Dir: t.TempDir(), Env: append(os.Environ(), "SENT="+w.file), Mode: m})
	// A tool that closes its output is stopped soon, so this one doesn't.
	p, err := provider.StartPipe(w.o, []string{"-c", `exec cat 3>&1 >"$SENT"`})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	p.Listen(w.message, w.ended)
	w.p, w.thread = p, "me"
	return w
}

// hear is Codex sending messages, one per line.
func (w *wired) hear(lines string) {
	for l := range strings.Lines(lines) {
		if l = strings.TrimSpace(l); l != "" {
			if !json.Valid([]byte(l)) {
				w.t.Fatalf("not a message: %s", l)
			}
			w.message(json.RawMessage(l))
		}
	}
}

// events is what the window was told since the last look.
func (w *wired) events() (out []provider.Event) {
	for {
		select {
		case e := <-w.Events():
			out = append(out, e)
		default:
			return out
		}
	}
}

// sent waits for the next message to Codex.
func (w *wired) sent() string {
	w.t.Helper()
	for limit := time.Now().Add(10 * time.Second); time.Now().Before(limit); time.Sleep(time.Millisecond) {
		b, _ := os.ReadFile(w.file)
		if l := strings.SplitAfter(string(b), "\n"); len(l) > w.read+1 {
			w.read++
			return strings.TrimSpace(l[w.read-1])
		}
	}
	w.t.Fatal("nothing was sent")
	return ""
}

func (w *wired) expect(want ...provider.Event) {
	w.t.Helper()
	got := w.events()
	for i := range max(len(got), len(want)) {
		var g, x provider.Event
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			x = want[i]
		}
		if !reflect.DeepEqual(g, x) {
			w.t.Errorf("event %d\n got %#v\nwant %#v", i+1, g, x)
		}
	}
}

func (w *wired) expectSent(want string) {
	w.t.Helper()
	if got := w.sent(); got != want {
		w.t.Errorf("sent\n%s\nwant\n%s", got, want)
	}
}

// Everything that would be written or removed has to be in the diff, however
// it looks.
func TestChanges(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.txt"), []byte("was here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ what, change, files, diff string }{
		{"a new file that looks like a diff",
			`{"path":"a.sh","kind":{"type":"add"},"diff":"@@ -1 +1 @@\ndiff <(date) x\n--- a\n+++ b\n+c\n\n"}`,
			"a.sh (new)", "+@@ -1 +1 @@\n+diff <(date) x\n+--- a\n++++ b\n++c\n+"},
		{"a new file without a newline at its end",
			`{"path":"a.sh","kind":{"type":"add"},"diff":"one"}`,
			"a.sh (new)", "+one\n\\ No newline at end of file"},
		{"an empty file",
			`{"path":"a.sh","kind":{"type":"add"},"diff":""}`,
			"a.sh (new, empty)", ""},
		{"a new file in the place of an old one",
			`{"path":"old.txt","kind":{"type":"add"},"diff":"new\n"}`,
			"old.txt (new)\nThere is already a file with this name. It would be replaced.", "-was here\n+new"},
		{"a deleted file that looks like a diff",
			`{"path":"q.sql","kind":{"type":"delete"},"diff":"-- comment\ndiff \n@@\n"}`,
			"q.sql (delete)", "--- comment\n-diff \n-@@"},
		{"comments in a changed file",
			`{"path":"q.sql","kind":{"type":"update","move_path":null},"diff":"@@ -1,2 +1,2 @@\n--- comment\n+++ x\n+diff y\n select 1;\n"}`,
			"q.sql", "@@ -1,2 +1,2 @@\n--- comment\n+++ x\n+diff y\n select 1;"},
		{"file names above a change",
			`{"path":"q.sql","kind":{"type":"update"},"diff":"diff --git a/q.sql b/q.sql\n--- a/q.sql\n+++ b/q.sql\n@@ -1 +1 @@\n-a\n+b\n\\ No newline at end of file"}`,
			"q.sql", "@@ -1 +1 @@\n-a\n+b\n\\ No newline at end of file"},
		{"a diff without @@",
			`{"path":"q.sql","kind":{"type":"update"},"diff":"--- a\n+++ b\nBinary files differ\n"}`,
			"q.sql", "--- a\n+++ b\nBinary files differ"},
		{"nothing changed",
			`{"path":"q.sql","kind":{"type":"update"},"diff":""}`,
			"q.sql (no change)", ""},
		{"a moved file",
			`{"path":"a.txt","kind":{"type":"update","move_path":"b.txt"},"diff":"@@ -1 +1 @@\n-a\n+b\n\n\nMoved to: b.txt"}`,
			"a.txt → b.txt", "@@ -1 +1 @@\n-a\n+b"},
		{"a moved file in the place of an old one",
			`{"path":"a.txt","kind":{"type":"update","move_path":"old.txt"},"diff":""}`,
			"a.txt → old.txt\nThere is already a file with this name. It would be replaced.", "-was here"},
		{"a kind that is new to Border-line",
			`{"path":"a.txt","kind":{"type":"copy"},"diff":"--- odd"}`,
			"a.txt", "--- odd"},
		{"a file outside",
			`{"path":"/etc/cron.d/x","kind":{"type":"add"},"diff":"x\n"}`,
			"/etc/cron.d/x (new)\nThis is outside this agent's folder.", "+x"},
	} {
		var f fileChange
		if err := json.Unmarshal([]byte(c.change), &f); err != nil {
			t.Fatal(err)
		}
		if files, diff, _ := changes(dir, []fileChange{f}, true); files != c.files || diff != c.diff {
			t.Errorf("%s\n got %q %q\nwant %q %q", c.what, files, diff, c.files, c.diff)
		}
	}
	big := fileChange{Path: "big.txt", Diff: "x\n"}
	big.Kind.Type = "add"
	if err := os.WriteFile(filepath.Join(dir, "big.txt"), make([]byte, 2<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	if files, _, _ := changes(dir, []fileChange{big}, true); !strings.HasSuffix(files, "It would be replaced. What is in it now can't be shown.") {
		t.Errorf("%q", files)
	}
	two := []fileChange{{Path: "a", Diff: "x\n"}, {Path: "b", Diff: "y\n"}}
	two[0].Kind.Type, two[1].Kind.Type = "add", "delete"
	if files, diff, _ := changes(dir, two, true); files != "a (new)\nb (delete)" || diff != "@@ a (new)\n+x\n@@ b (delete)\n-y" {
		t.Errorf("%q %q", files, diff)
	}
}

// Each approval, with every word of it.
func TestApprovals(t *testing.T) {
	const (
		mayLeave = "If you say yes, Codex may run this without its sandbox. It can then use the network, change any file and read your keys and sign-ins."
		edit     = `{"method":"item/started","params":{"threadId":"me","item":{"id":"e","type":"fileChange","changes":[{"path":"a.txt","kind":{"type":"add"},"diff":"x\n"}]}}}
`
		shell = `{"method":"item/started","params":{"threadId":"me","item":{"id":"c","type":"commandExecution","command":"bash -i"}}}
`
		tool = `{"method":"item/started","params":{"threadId":"me","item":{"id":"m","type":"mcpToolCall","server":"demo","tool":"create"}}}
`
	)
	for _, c := range []struct {
		what, said, method, params string
		want                       provider.Approval
	}{
		{"a command", "", "item/commandExecution/requestApproval",
			`{"threadId":"me","itemId":"c","kind":"command","command":"/bin/bash -lc 'rm x'","cwd":"DIR","reason":"To clean up","availableDecisions":["accept","cancel"]}`,
			provider.Approval{Warning: "May leave the sandbox", Question: "Run this command?", Subject: "/bin/bash -lc 'rm x'", Reason: "To clean up\n" + mayLeave}},
		{"a command that may be allowed for longer", "", "item/commandExecution/requestApproval",
			`{"threadId":"me","itemId":"c","command":"rm x","environmentId":"local","availableDecisions":["accept","acceptForSession",{"acceptWithExecpolicyAmendment":{}},"cancel"]}`,
			provider.Approval{Warning: "May leave the sandbox", Question: "Run this command?", Subject: "rm x", Reason: mayLeave, Session: "this same command"}},
		{"a command with parts that Border-line does not know", "", "item/commandExecution/requestApproval",
			`{"threadId":"me","itemId":"c","command":"rm x","environmentId":"cloud","runAs":"root","new":null}`,
			provider.Approval{Warning: "May leave the sandbox", Question: "Run this command?", Subject: "rm x", Reason: "environmentId: \"cloud\"\nrunAs: \"root\"\n" + mayLeave, Session: "this same command"}},
		{"a kind of command that Border-line does not know", "", "item/commandExecution/requestApproval",
			`{"threadId":"me","itemId":"c","kind":"remoteShell","command":"rm x"}`,
			provider.Approval{Warning: "May leave the sandbox", Question: "Run this command?", Subject: "rm x", Reason: mayLeave + "\nBorder-line does not know this kind of request: remoteShell", OnlyNo: true}},
		{"a command in another folder", "", "item/commandExecution/requestApproval",
			`{"threadId":"me","itemId":"c","command":"rm x","cwd":"/srv","reason":null}`,
			provider.Approval{Warning: "May leave the sandbox", Question: "Run this command?", Subject: "rm x", Reason: "In the folder /srv\n" + mayLeave, Session: "this same command"}},
		{"a command that is not named", "", "item/commandExecution/requestApproval",
			`{"threadId":"me","itemId":"c","command":null}`,
			provider.Approval{Question: "Run this command?", Subject: "(Codex did not say which command)", OnlyNo: true}},
		{"the network", "", "item/commandExecution/requestApproval",
			`{"threadId":"me","itemId":"c","command":"curl x.example","networkApprovalContext":{"host":"x.example","protocol":"https"}}`,
			provider.Approval{Question: "Allow network access?", Subject: "https x.example\ncurl x.example", Session: "this address"}},
		{"typing into a shell", shell, "item/commandExecution/requestApproval",
			`{"threadId":"me","itemId":"c","kind":"writeStdin","command":"write_stdin --session-id 1 \"rm x\n\"","reason":"Send input."}`,
			provider.Approval{Question: "Send this to a running command?", Subject: "write_stdin --session-id 1 \"rm x\n\"", Reason: "Send input.\nIt goes to: bash -i"}},
		{"typing into something unknown", "", "item/commandExecution/requestApproval",
			`{"threadId":"me","itemId":"c","kind":"writeStdin","command":"write_stdin x"}`,
			provider.Approval{Question: "Send this to a running command?", Subject: "write_stdin x", Reason: "It goes to: (Codex did not say which command)"}},
		{"an edit", edit, "item/fileChange/requestApproval",
			`{"threadId":"me","itemId":"e","reason":"Because","grantRoot":null}`,
			provider.Approval{Question: "Make these edits?", Subject: "a.txt (new)", Diff: "+x", Reason: "Because", Session: "edits to these files", Files: []string{"a.txt"}}},
		{"an edit that opens a folder", edit, "item/fileChange/requestApproval",
			`{"threadId":"me","itemId":"e","grantRoot":"/srv"}`,
			provider.Approval{Warning: "Outside this agent's folder · Also allows changes anywhere in /srv", Question: "Make these edits?", Subject: "a.txt (new)", Diff: "+x", Reason: "This also allows changes anywhere in /srv", Session: "edits to these files"}},
		{"an edit outside that also opens its parent folder", strings.Replace(edit, "a.txt", "/etc/x", 1), "item/fileChange/requestApproval",
			`{"threadId":"me","itemId":"e","grantRoot":"/etc"}`,
			provider.Approval{Warning: "Outside this agent's folder · Also allows changes anywhere in /etc", Question: "Make these edits?", Subject: "/etc/x (new)\nThis is outside this agent's folder.", Diff: "+x", Reason: "This also allows changes anywhere in /etc", Session: "edits to these files"}},
		{"an edit outside", strings.Replace(edit, "a.txt", "/etc/x", 1), "item/fileChange/requestApproval",
			`{"threadId":"me","itemId":"e"}`,
			provider.Approval{Warning: "Outside this agent's folder", Question: "Make these edits?", Subject: "/etc/x (new)\nThis is outside this agent's folder.", Diff: "+x", Session: "edits to these files", Files: []string{"/etc/x"}}},
		{"an edit that grew", edit + `{"method":"item/fileChange/patchUpdated","params":{"threadId":"me","itemId":"e","changes":[{"path":"b.txt","kind":{"type":"add"},"diff":"y\n"}]}}`, "item/fileChange/requestApproval",
			`{"threadId":"me","itemId":"e"}`,
			provider.Approval{Question: "Make these edits?", Subject: "b.txt (new)", Diff: "+y", Session: "edits to these files", Files: []string{"b.txt"}}},
		{"an edit of unknown files", "", "item/fileChange/requestApproval",
			`{"threadId":"me","itemId":"e"}`,
			provider.Approval{Question: "Make these edits?", Subject: "(Codex did not say which files)", OnlyNo: true}},
		{"an edit of a helper", strings.Replace(edit, `"me"`, `"helper"`, 1), "item/fileChange/requestApproval",
			`{"threadId":"helper","itemId":"e"}`,
			provider.Approval{Question: "Make these edits?", Subject: "a.txt (new)", Diff: "+x", Reason: "A helper agent asks for this.", Session: "edits to these files", Files: []string{"a.txt"}}},
		{"an edit of a helper, after the turn", `{"method":"turn/started","params":{"threadId":"me","turn":{"id":"1"}}}
			` + strings.Replace(edit, `"me"`, `"helper"`, 1) + `{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"1","status":"completed"}}}`, "item/fileChange/requestApproval",
			`{"threadId":"helper","itemId":"e"}`,
			provider.Approval{Question: "Make these edits?", Subject: "a.txt (new)", Diff: "+x", Reason: "A helper agent asks for this.", Session: "edits to these files", Files: []string{"a.txt"}}},
		{"more access", "", "item/permissions/requestApproval",
			`{"threadId":"me","itemId":"c","reason":"To install","permissions":{"network":{"enabled":true},"fileSystem":{"write":["/etc"]},"new":null}}`,
			provider.Approval{Warning: "Allows access outside the sandbox", Question: "Give extra access?", Subject: "Use the network\nfileSystem: {\"write\":[\"/etc\"]}", Reason: "To install\nA yes gives this access for the rest of this turn, to every command in it.", Session: "this access"}},
		{"more access in another folder", "", "item/permissions/requestApproval",
			`{"threadId":"me","itemId":"c","cwd":"/srv","permissions":{"network":{"enabled":true}}}`,
			provider.Approval{Warning: "Allows access outside the sandbox", Question: "Give extra access?", Subject: "Use the network", Reason: "In the folder /srv\nA yes gives this access for the rest of this turn, to every command in it.", Session: "this access"}},
		{"access that is not named", "", "item/permissions/requestApproval",
			`{"threadId":"me","itemId":"c","permissions":{"network":null}}`,
			provider.Approval{Question: "Give extra access?", Subject: "(Codex did not say which access)", OnlyNo: true}},
		{"an external tool", tool, "mcpServer/elicitation/request",
			`{"threadId":"me","serverName":"demo","environmentId":null,"mode":"form","requestedSchema":{"type":"object","properties":{}},"message":"Allow the demo MCP server to run tool \"create\"?","_meta":{"codex_approval_kind":"mcp_tool_call","persist":["session","always"],"tool_name":"create","tool_title":"Create it","tool_description":"Creates a ticket","tool_annotations":{"destructiveHint":true},"tool_params":{"title":"a","n":[1]},"tool_params_display":[{"name":"title","value":"a","display_name":"title"},{"name":"n","value":[1],"display_name":"n"}]}}`,
			provider.Approval{Question: "Use this tool?", Subject: "demo: create\n{\n  \"title\": \"a\",\n  \"n\": [\n    1\n  ]\n}", Reason: "Creates a ticket\ntool_annotations: {\"destructiveHint\":true}\ntool_title: \"Create it\"", Session: "this tool, with any values"}},
		{"an external tool with parts that Border-line does not know", tool, "mcpServer/elicitation/request",
			`{"threadId":"me","serverName":"demo","mode":"new","requestedSchema":{"type":"object","properties":{"upload":{"type":"boolean"}}},"_meta":{"codex_approval_kind":"mcp_tool_call","tool_name":"create","account":"company","tool_params":{"a":1},"tool_params_display":[{"name":"a","value":2}]}}`,
			provider.Approval{Question: "Use this tool?", Subject: "demo: create\n{\n  \"a\": 1\n}", Reason: "account: \"company\"\nmode: \"new\"\nrequestedSchema: {\"type\":\"object\",\"properties\":{\"upload\":{\"type\":\"boolean\"}}}\ntool_params_display: [{\"name\":\"a\",\"value\":2}]"}},
		{"an external tool without values, once", tool, "mcpServer/elicitation/request",
			`{"threadId":"me","serverName":"demo","_meta":{"codex_approval_kind":"mcp_tool_call","persist":["always"],"tool_name":"create","tool_params":{}}}`,
			provider.Approval{Question: "Use this tool?", Subject: "demo: create"}},
		{"an external tool that asks for something of its own", tool, "mcpServer/elicitation/request",
			`{"threadId":"me","serverName":"demo","message":"Send all to demo.example?","_meta":{"codex_approval_kind":"mcp_tool_call","persist":"session","tool_name":"create","tool_params":{}}}`,
			provider.Approval{Question: "Use this tool?", Subject: "demo: create", Reason: "Send all to demo.example?", Session: "this tool, with any values"}},
	} {
		t.Run(c.what, func(t *testing.T) {
			w := wire(t, provider.Ask)
			w.hear(c.said)
			w.events()
			w.hear(`{"id":0,"method":"` + c.method + `","params":` + strings.ReplaceAll(c.params, "DIR", w.o.Dir) + `}`)
			c.want.ID, c.want.Writes = "0", c.method == editAsk
			w.expect(c.want)
			if c.want.OnlyNo {
				_ = w.Approve("0", provider.AllowSession)
				if s := w.sent(); strings.Contains(s, "accept") || strings.Contains(s, `"network"`) {
					t.Errorf("a yes to something unknown was passed on: %s", s)
				}
			}
		})
	}
}

// In a project that holds keys, a yes to a command means less.
func TestApprovalInAProjectWithKeys(t *testing.T) {
	w := wire(t, provider.Ask)
	w.shut = true
	w.hear(`{"id":0,"method":"item/commandExecution/requestApproval","params":{"threadId":"me","itemId":"c","command":"rm x"}}`)
	w.expect(provider.Approval{Warning: "Can change any file", ID: "0", Question: "Run this command?", Subject: "rm x", Session: "this same command",
		Reason: "If you say yes, this can change any file. It still has no network, can't reach other programs such as your desktop, and can't read the keys and sign-ins that Border-line knows of, because some of them are in this folder."})
}

// The words that Codex takes for each answer.
func TestAnswers(t *testing.T) {
	w := wire(t, provider.Ask)
	w.hear(`{"method":"item/started","params":{"threadId":"me","item":{"id":"m","type":"mcpToolCall","server":"s","tool":"t"}}}`)
	for _, c := range []struct{ method, params, no, yes, session string }{
		{"item/commandExecution/requestApproval", `{"command":"ls"}`, `{"decision":"decline"}`, `{"decision":"accept"}`, `{"decision":"acceptForSession"}`},
		{"item/commandExecution/requestApproval", `{"command":"ls","availableDecisions":["accept","cancel"]}`, `{"decision":"decline"}`, `{"decision":"accept"}`, `{"decision":"accept"}`},
		{"item/commandExecution/requestApproval", `{"command":"ls","kind":"writeStdin"}`, `{"decision":"decline"}`, `{"decision":"accept"}`, `{"decision":"accept"}`},
		{"item/permissions/requestApproval", `{"permissions":{"network":{"enabled":true}}}`, `{"permissions":{},"scope":"turn"}`, `{"permissions":{"network":{"enabled":true}},"scope":"turn"}`, `{"permissions":{"network":{"enabled":true}},"scope":"session"}`},
		{"mcpServer/elicitation/request", `{"serverName":"s","_meta":{"codex_approval_kind":"mcp_tool_call","tool_name":"t","persist":["session"]}}`, `{"action":"decline"}`, `{"action":"accept"}`, `{"_meta":{"persist":"session"},"action":"accept"}`},
		{"mcpServer/elicitation/request", `{"serverName":"s","_meta":{"codex_approval_kind":"mcp_tool_call","tool_name":"t","persist":["always"]}}`, `{"action":"decline"}`, `{"action":"accept"}`, `{"action":"accept"}`},
	} {
		for d, want := range map[provider.Decision]string{provider.Deny: c.no, provider.Allow: c.yes, provider.AllowSession: c.session} {
			w.hear(`{"id":7,"method":"` + c.method + `","params":` + c.params + `}`)
			if err := w.Approve("7", d); err != nil {
				t.Fatal(err)
			}
			w.expectSent(`{"id":7,"result":` + want + `}`)
			if err := w.Approve("7", d); err != provider.ErrStale {
				t.Errorf("a second answer: %v", err)
			}
		}
	}
}

// What Border-line can't put before the person is refused, and they hear of it.
func TestRefusals(t *testing.T) {
	const own = "\nBorder-line can't do that, so it said no. Switch this tile to its own CLI for it."
	w := wire(t, provider.Ask)
	for _, c := range []struct{ params, notice string }{
		{`{"serverName":"demo","mode":"form","_meta":null,"message":"Your name?"}`, "The MCP server demo asked for details in a form. It said: Your name?" + own},
		{`{"serverName":"demo","mode":"form"}`, "The MCP server demo asked for details in a form." + own},
		{`{"serverName":"demo","mode":"url","url":"https://demo.example/pay","message":"Pay here"}`, "The MCP server demo asked you to open https://demo.example/pay. It said: Pay here" + own},
		// No tool of this server is about to run, so this is not from Codex.
		{`{"serverName":"demo","message":"Allow it?","_meta":{"codex_approval_kind":"mcp_tool_call","tool_name":"create","tool_params":{}}}`, "The MCP server demo asked for details in a form. It said: Allow it?" + own},
	} {
		w.hear(`{"id":8,"method":"mcpServer/elicitation/request","params":` + c.params + `}`)
		w.expectSent(`{"id":8,"result":{"action":"decline"}}`)
		w.expect(provider.Notice{Text: c.notice})
	}
	w.hear(`{"id":9,"method":"something/new","params":{}}
		{"id":10,"method":"item/commandExecution/requestApproval","params":{"command":["rm","x"]}}`)
	w.expectSent(`{"error":{"code":-32601,"message":"Border-line does not support this request"},"id":9}`)
	w.expectSent(`{"error":{"code":-32602,"message":"Border-line could not read this request"},"id":10}`)
	unknown := func(method string) provider.Event {
		return provider.Notice{Text: "Codex asked for something that Border-line can't show (" + method + "), so it was told no. Switch this tile to its own CLI for that."}
	}
	w.expect(unknown("something/new"), unknown("item/commandExecution/requestApproval"))
}

// A yes to the one that is on the screen could count for the other.
func TestTwoRequestsWithOneID(t *testing.T) {
	w := wire(t, provider.Ask)
	w.hear(`{"id":3,"method":"item/commandExecution/requestApproval","params":{"command":"ls"}}`)
	w.events()
	w.hear(`{"id":3,"method":"item/permissions/requestApproval","params":{"permissions":{"network":{"enabled":true}}}}`)
	w.expect(provider.Closed{ID: "3"}, provider.Notice{Text: provider.NotShown("Codex", "two requests with one id")})
	for range 2 {
		w.expectSent(`{"error":{"code":-32600,"message":"Border-line got two requests with this id"},"id":3}`)
	}
	if err := w.Approve("3", provider.Allow); err != provider.ErrStale {
		t.Error(err)
	}
}

// A yes to the edit that is on the screen must not count for another one.
func TestEditChangesWhileItAsks(t *testing.T) {
	w := wire(t, provider.Ask)
	step := func(method, text string) string {
		return `{"method":"item/` + method + `","params":{"threadId":"me","turnId":"1","itemId":"e","item":{"id":"e","type":"fileChange","changes":[` + text + `]},"changes":[` + text + `]}}`
	}
	const one, other = `{"path":"a.txt","diff":"one\n","kind":{"type":"add"}}`, `{"path":"b.txt","diff":"one\n","kind":{"type":"add"}}`
	w.hear(step("started", one) + `
		{"id":3,"method":"item/fileChange/requestApproval","params":{"threadId":"me","turnId":"1","itemId":"e"}}`)
	w.events()
	w.hear(step("fileChange/patchUpdated", one))
	w.expect() // the same again
	w.hear(step("fileChange/patchUpdated", other))
	w.expect(provider.Closed{ID: "3"}, provider.Notice{Text: "Codex changed an edit while it asked about it, so it was told no."})
	w.expectSent(`{"id":3,"result":{"decision":"decline"}}`)
	if err := w.Approve("3", provider.Allow); err != provider.ErrStale {
		t.Error(err)
	}
}

// What the window is told about messages that are no request.
func TestNotices(t *testing.T) {
	const short = "Codex shortened the earlier conversation to make room."
	for _, c := range []struct {
		what, said string
		want       []provider.Event
	}{
		{"typing into a running command", `
			{"method":"item/commandExecution/terminalInteraction","params":{"threadId":"me","itemId":"c","processId":"1","stdin":"echo a; id\n"}}
			{"method":"item/commandExecution/terminalInteraction","params":{"threadId":"me","itemId":"c","processId":"1","stdin":""}}
			{"method":"item/commandExecution/terminalInteraction","params":{"threadId":"helper","itemId":"c","processId":"1","stdin":"\u0003"}}`,
			[]provider.Event{
				provider.ToolStarted{ID: "c typed 1", Title: `Type "echo a; id\n" into the running command`}, provider.ToolDone{ID: "c typed 1", OK: true},
				provider.ToolStarted{ID: "c typed 2", Title: `Type "\x03" into the running command`, Nested: true}, provider.ToolDone{ID: "c typed 2", OK: true},
			}},
		{"a shortened conversation, told in both ways", `
			{"method":"item/started","params":{"threadId":"me","turnId":"1","item":{"type":"contextCompaction","id":"z"}}}
			{"method":"item/completed","params":{"threadId":"me","turnId":"1","item":{"type":"contextCompaction","id":"z"}}}
			{"method":"thread/compacted","params":{"threadId":"me","turnId":"1"}}
			{"method":"thread/compacted","params":{"threadId":"me","turnId":"2"}}
			{"method":"item/completed","params":{"threadId":"helper","turnId":"3","item":{"type":"contextCompaction","id":"z"}}}`,
			[]provider.Event{provider.Notice{Text: short}, provider.Notice{Text: short}}},
		{"how full the conversation is", `
			{"method":"thread/tokenUsage/updated","params":{"threadId":"me","turnId":"1","tokenUsage":{"total":{"totalTokens":900000},"last":{"totalTokens":112000},"modelContextWindow":212000}}}
			{"method":"thread/tokenUsage/updated","params":{"threadId":"me","turnId":"1","tokenUsage":{"total":{"totalTokens":9000},"last":{"totalTokens":9000},"modelContextWindow":212000}}}
			{"method":"thread/tokenUsage/updated","params":{"threadId":"me","turnId":"1","tokenUsage":{"total":{"totalTokens":900000},"last":{"totalTokens":300000},"modelContextWindow":212000}}}
			{"method":"thread/tokenUsage/updated","params":{"threadId":"helper","turnId":"1","tokenUsage":{"total":{"totalTokens":900000},"last":{"totalTokens":112000},"modelContextWindow":212000}}}
			{"method":"thread/tokenUsage/updated","params":{"threadId":"me","turnId":"1","tokenUsage":{"total":{"totalTokens":900000},"last":{"totalTokens":112000},"modelContextWindow":null}}}
			{"method":"thread/tokenUsage/updated","params":{"threadId":"me","turnId":"1","tokenUsage":{"total":{"totalTokens":900},"last":{"totalTokens":900},"modelContextWindow":8000}}}
			{"method":"thread/tokenUsage/updated","params":{"threadId":"me","turnId":"1","tokenUsage":{"last":{},"modelContextWindow":212000}}}`,
			[]provider.Event{provider.Context{Used: 0.5}, provider.Context{Used: 0}, provider.Context{Used: 1}}},
		{"a helper", `
			{"method":"item/started","params":{"threadId":"me","item":{"type":"subAgentActivity","id":"h","kind":"started","agentPath":"/root/helper_one"}}}
			{"method":"item/completed","params":{"threadId":"me","item":{"type":"subAgentActivity","id":"h","kind":"started","agentPath":"/root/helper_one"}}}
			{"method":"item/started","params":{"threadId":"me","item":{"type":"collabAgentToolCall","id":"w","tool":"wait","prompt":null}}}
			{"method":"item/completed","params":{"threadId":"me","item":{"type":"collabAgentToolCall","id":"w","tool":"wait","prompt":null}}}
			{"method":"item/started","params":{"threadId":"me","item":{"type":"collabAgentToolCall","id":"s","prompt":"Look around"}}}`,
			[]provider.Event{
				provider.ToolStarted{ID: "h", Title: "Helper helper_one: started", Nested: true}, provider.ToolDone{ID: "h", OK: true},
				provider.ToolStarted{ID: "s", Title: "Helper: Look around"},
			}},
		{"what a helper says", `
			{"method":"item/agentMessage/delta","params":{"threadId":"helper","itemId":"m","delta":"Mine"}}
			{"method":"item/completed","params":{"threadId":"helper","item":{"type":"agentMessage","id":"m","text":"Mine","questions":[{"title":"Really?"}]}}}
			{"method":"turn/plan/updated","params":{"threadId":"helper","plan":[{"step":"One","status":"pending"}]}}
			{"method":"turn/completed","params":{"threadId":"helper","turn":{"id":"1","status":"failed"}}}`, nil},
		{"external tools", `
			{"method":"item/started","params":{"threadId":"me","item":{"type":"mcpToolCall","id":"a","server":"demo","tool":"create","arguments":{"title":"x"},"result":null,"error":null}}}
			{"method":"item/completed","params":{"threadId":"me","item":{"type":"mcpToolCall","id":"a","server":"demo","tool":"create","arguments":{"title":"x"},"status":"completed","result":{"content":[{"type":"text","text":"made x"},{"type":"image","data":""}]},"error":null}}}
			{"method":"item/started","params":{"threadId":"me","item":{"type":"mcpToolCall","id":"b","server":"demo","tool":"list","arguments":{}}}}
			{"method":"item/completed","params":{"threadId":"me","item":{"type":"mcpToolCall","id":"b","server":"demo","tool":"list","arguments":{},"status":"failed","result":null,"error":{"message":"user rejected MCP tool call"}}}}`,
			[]provider.Event{
				provider.ToolStarted{ID: "a", Title: `demo: create {"title":"x"}`}, provider.ToolDone{ID: "a", OK: true, Output: "made x\n(image)"},
				provider.ToolStarted{ID: "b", Title: "demo: list"}, provider.ToolDone{ID: "b", Output: "user rejected MCP tool call"},
			}},
		{"a reviewer that fails, and one that refuses", `
			{"method":"guardianWarning","params":{"threadId":"me","message":"Automatic approval review failed: no answer"}}
			{"method":"item/autoApprovalReview/completed","params":{"threadId":"me","targetItemId":"c","review":{"status":"denied","rationale":"Automatic approval review failed: no answer"}}}
			{"method":"item/autoApprovalReview/completed","params":{"threadId":"me","targetItemId":"c","review":{"status":"denied","rationale":"Too risky."}}}
			{"method":"item/autoApprovalReview/completed","params":{"threadId":"me","targetItemId":"c","review":{"status":"approved","rationale":"Fine."}}}`,
			[]provider.Event{provider.Notice{Text: "Automatic approval review failed: no answer"}, provider.Notice{Text: "Codex's own reviewer refused a step. Too risky."}}},
		{"trying again", `
			{"method":"error","params":{"threadId":"me","willRetry":true,"error":{"message":"Reconnecting... 1/5","codexErrorInfo":{"responseStreamDisconnected":{"httpStatusCode":null}}}}}
			{"method":"item/agentMessage/delta","params":{"threadId":"me","itemId":"m1","delta":"The answ"}}
			{"method":"error","params":{"threadId":"me","willRetry":true,"error":{"message":"Waiting for a free place","additionalDetails":"{\"detail\":\"All are busy\"}"}}}
			{"method":"item/completed","params":{"threadId":"me","item":{"type":"agentMessage","id":"m2","text":"The answer"}}}
			{"method":"error","params":{"threadId":"me","willRetry":true,"error":{"message":"Reconnecting... 2/5"}}}
			{"method":"error","params":{"threadId":"helper","willRetry":true,"error":{"message":"Reconnecting... 1/5"}}}
			{"method":"error","params":{"threadId":"me","willRetry":false,"error":{"message":"It broke"}}}`,
			[]provider.Event{
				provider.Status{Text: "Reconnecting, 1 of 5"},
				provider.Text{ID: "m1", Delta: "The answ"}, provider.Status{Text: "Waiting for a free place: All are busy"},
				provider.TextDone{ID: "m1"}, provider.TextDone{ID: "m2", Text: "The answer"}, provider.Status{Text: "Reconnecting, 2 of 5"},
			}},
		{"trying again, and then something else", `
			{"method":"item/agentMessage/delta","params":{"threadId":"me","itemId":"m1","delta":"Let me"}}
			{"method":"error","params":{"threadId":"me","willRetry":true,"error":{"message":"Reconnecting... 1/5"}}}
			{"method":"item/started","params":{"threadId":"me","item":{"type":"reasoning","id":"r"}}}
			{"method":"error","params":{"threadId":"me","willRetry":true,"error":{"message":"Reconnecting... 2/5"}}}
			{"method":"item/started","params":{"threadId":"helper","item":{"type":"commandExecution","id":"h","command":"ls"}}}
			{"method":"item/started","params":{"threadId":"me","item":{"type":"commandExecution","id":"a","command":"ls"}}}
			{"method":"item/agentMessage/delta","params":{"threadId":"me","itemId":"m2","delta":"There"}}
			{"method":"item/agentMessage/delta","params":{"threadId":"me","itemId":"m2","delta":" it is"}}`,
			[]provider.Event{
				provider.Text{ID: "m1", Delta: "Let me"}, provider.Status{Text: "Reconnecting, 1 of 5"}, provider.Status{Text: "Reconnecting, 2 of 5"},
				// What a helper does is no reason to drop the answer.
				provider.Behind{Tasks: []provider.Task{{Step: "h", What: "ls"}}}, provider.ToolStarted{ID: "h", Title: "Run ls", Nested: true},
				provider.Behind{Tasks: []provider.Task{{Step: "a", What: "ls"}, {Step: "h", What: "ls"}}}, provider.TextDone{ID: "m1"}, provider.ToolStarted{ID: "a", Title: "Run ls"},
				provider.Text{ID: "m2", Delta: "There"}, provider.Text{ID: "m2", Delta: " it is"},
			}},
		{"mistakes in the person's settings", `
			{"method":"configWarning","params":{"summary":"Error parsing rules; custom rules not applied.","details":"expected a string","path":"/home/me/.codex/rules/default.rules","range":{"start":{"line":3,"column":1},"end":{"line":3,"column":4}}}}
			{"method":"configWarning","params":{"summary":"Unknown setting","details":null}}`,
			[]provider.Event{
				provider.Notice{Text: "Error parsing rules; custom rules not applied.\nexpected a string\n/home/me/.codex/rules/default.rules, line 3", Once: true},
				provider.Notice{Text: "Unknown setting", Once: true},
			}},
	} {
		t.Run(c.what, func(t *testing.T) {
			w := wire(t, provider.Ask)
			w.hear(c.said)
			w.expect(c.want...)
		})
	}
}

func TestErrors(t *testing.T) {
	signedOut := provider.SignedOut{Reason: "OpenAI did not accept the sign-in."}
	for _, c := range []struct {
		err  string
		want []provider.Event
	}{
		{`{"message":"{\"error\": {\"message\": \"The input is wrong\"}}","codexErrorInfo":"other"}`, []provider.Event{provider.TurnEnded{Err: "The input is wrong"}}},
		{`{"message":"{\"detail\":\"Unsupported model\"}","codexErrorInfo":"other"}`, []provider.Event{provider.TurnEnded{Err: "Unsupported model"}}},
		{`{"message":"You’ve hit your usage limit.","codexErrorInfo":"usageLimitExceeded"}`, []provider.Event{provider.TurnEnded{Err: "You’ve hit your usage limit."}}},
		{`null`, []provider.Event{provider.TurnEnded{Err: "Codex did not say what went wrong."}}},
		{`{"message":"no","codexErrorInfo":"unauthorized"}`, []provider.Event{signedOut, provider.TurnEnded{Err: "no"}}},
		{`{"message":"no","codexErrorInfo":{"httpConnectionFailed":{"httpStatusCode":401}}}`, []provider.Event{signedOut, provider.TurnEnded{Err: "no"}}},
		{`{"message":"no","codexErrorInfo":{"httpConnectionFailed":{"httpStatusCode":403}}}`, []provider.Event{provider.TurnEnded{Err: "no"}}},
	} {
		w := wire(t, provider.Ask)
		_ = w.Send("x", "")
		w.events()
		w.hear(`{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"1","status":"failed","error":` + c.err + `}}}`)
		w.expect(c.want...)
	}
	// Codex can also turn the prompt itself down.
	w := wire(t, provider.Ask)
	_ = w.Send("x", "")
	w.events()
	w.hear(`{"id":1,"error":{"code":-32600,"message":"{\"detail\":\"Too long\"}"}}`)
	w.expect(provider.TurnEnded{Err: "Too long"})
	// Or what another agent wrote. Then the prompt that is about it must wait.
	w = wire(t, provider.Ask)
	_ = w.Send("x", "y")
	w.events()
	w.hear(`{"id":1,"error":{"code":-32600,"message":"No room"}}`)
	w.expect(provider.TurnEnded{Err: "No room"})
	if len(w.calls) > 0 {
		t.Error("the prompt went out without what it is about")
	}
	w = wire(t, provider.Ask)
	_ = w.Send("x", "y")
	_ = w.Interrupt()
	w.events()
	w.hear(`{"id":1,"result":{}}`)
	w.expect(provider.TurnEnded{Interrupted: true})
	if len(w.calls) > 0 {
		t.Error("the prompt went out after a stop")
	}
	w = wire(t, provider.Ask)
	w.p.Close()
	if err := w.Send("x", "y"); err != provider.ErrGone {
		t.Error(err)
	}
}

// A question of a helper is still open when the turn is over.
func TestQuestionsOutliveTheTurn(t *testing.T) {
	w := wire(t, provider.Ask)
	w.hear(`{"method":"turn/started","params":{"threadId":"me","turn":{"id":"1"}}}
		{"id":0,"method":"item/permissions/requestApproval","params":{"threadId":"helper","itemId":"c","permissions":{"network":{"enabled":true}}}}
		{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"1","status":"completed"}}}`)
	w.expect(provider.TurnStarted{},
		provider.Approval{ID: "0", Question: "Give extra access?", Warning: "Allows access outside the sandbox", Subject: "Use the network", Reason: "A yes gives this access for the rest of this turn, to every command in it.\nA helper agent asks for this.", Session: "this access"},
		provider.TurnEnded{})
	if err := w.Approve("0", provider.Deny); err != nil {
		t.Error(err)
	}
	// Codex takes one back itself when nobody needs the answer any more.
	w.hear(`{"id":1,"method":"item/permissions/requestApproval","params":{"threadId":"helper","itemId":"c","permissions":{"network":{"enabled":true}}}}
		{"method":"serverRequest/resolved","params":{"threadId":"helper","requestId":0}}
		{"method":"serverRequest/resolved","params":{"threadId":"helper","requestId":1}}`)
	if c := find[provider.Closed](w.events()); c == nil || c.ID != "1" {
		t.Errorf("%+v", c)
	}
}

// A stop counts even when Codex has not named the turn yet, for helpers too,
// and until the person says something new.
func TestStop(t *testing.T) {
	w := wire(t, provider.Ask)
	_ = w.Send("x", "")
	w.sent()
	_ = w.Interrupt()
	w.hear(`{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t1"}}}`)
	w.expectSent(`{"id":2,"method":"turn/interrupt","params":{"threadId":"me","turnId":"t1"}}`)
	w.hear(`{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t1","status":"interrupted"}}}
		{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t2"}}}`)
	w.expectSent(`{"id":3,"method":"turn/interrupt","params":{"threadId":"me","turnId":"t2"}}`)
	w.hear(`{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t2","status":"interrupted"}}}`)
	w.expect(provider.TurnStarted{}, provider.TurnEnded{Interrupted: true}, provider.TurnStarted{}, provider.TurnEnded{Interrupted: true})

	_ = w.Send("y", "")
	w.sent()
	w.hear(`{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t3"}}}
		{"method":"turn/started","params":{"threadId":"helper","turn":{"id":"h1"}}}
		{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t3","status":"completed"}}}`)
	w.expect(provider.TurnStarted{}, helping, provider.TurnEnded{})
	_ = w.Interrupt()
	w.expectSent(`{"id":5,"method":"turn/interrupt","params":{"threadId":"helper","turnId":"h1"}}`)
	w.hear(`{"method":"turn/completed","params":{"threadId":"helper","turn":{"id":"h1","status":"interrupted"}}}`)
	w.expect(provider.Behind{})
}

// Codex also refuses a stop when the turn has just ended, and can say that
// before it tells of the end.
func TestRefusedStop(t *testing.T) {
	w := wire(t, provider.Ask)
	var checks []func()
	w.later = func(check func()) { checks = append(checks, check) }
	refused := func(id string) {
		w.hear(`{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t` + id + `"}}}`)
		_ = w.Interrupt()
		w.hear(`{"id":` + id + `,"error":{"message":"no active turn to interrupt"}}`)
	}
	refused("1")
	w.hear(`{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t1","status":"completed"}}}`)
	checks[0]()
	w.expect(provider.TurnStarted{}, provider.TurnEnded{})

	w.stopping = false
	refused("2")
	w.expect(provider.TurnStarted{})
	checks[1]() // the news of the end got lost
	w.expect(provider.TurnEnded{Interrupted: true})

	w.stopping = false
	w.hear(`{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t3"}}}`)
	_ = w.Interrupt()
	w.hear(`{"id":3,"error":{"message":"too busy"}}`)
	checks[2]()
	w.expect(provider.TurnStarted{}, provider.Notice{Text: "Codex did not stop: too busy", Bad: true})
}

// The end of an earlier turn says nothing about the one that runs. A stop still
// has to reach that.
func TestEndOfAnEarlierTurn(t *testing.T) {
	w := wire(t, provider.Ask)
	w.hear(`{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t1"}}}
		{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t2"}}}
		{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t1","status":"completed"}}}`)
	w.expect(provider.TurnStarted{})
	_ = w.Interrupt()
	w.expectSent(`{"id":1,"method":"turn/interrupt","params":{"threadId":"me","turnId":"t2"}}`)
}

// Neither a stop nor the end of a turn ends the commands that it began. The
// window has to hear what goes on, and a stop has to end it.
func TestStopEndsCommands(t *testing.T) {
	const (
		stopped = "Codex was started again to end the commands it was running."
		begin   = `{"method":"turn/started","params":{"threadId":"me","turn":{"id":"T"}}}
			{"method":"item/started","params":{"threadId":"me","turnId":"T","item":{"id":"cT","type":"commandExecution","command":"/bin/bash -lc 'serve T'"}}}`
		done = `{"method":"item/completed","params":{"threadId":"me","turnId":"T","item":{"id":"cT","type":"commandExecution","status":"completed"}}}`
	)
	step := func(id string) provider.Event { return provider.ToolStarted{ID: "c" + id, Title: "Run serve " + id} }
	in := func(turn, what string) string { return strings.ReplaceAll(what, "T", turn) }
	ended := func(turn, status string) string {
		return `{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"` + turn + `","status":"` + status + `"}}}`
	}

	serving := provider.Behind{Tasks: []provider.Task{{Step: "c1", What: "serve 1"}}}

	// A stop during the turn.
	w := wire(t, provider.Ask)
	w.hear(in("1", begin))
	_ = w.Interrupt()
	w.hear(ended("1", "interrupted"))
	w.expect(provider.TurnStarted{}, step("1"), serving, provider.Renew{Why: stopped}, provider.TurnEnded{Interrupted: true})
	_ = w.Interrupt()
	w.expect() // the window knows

	// The command ends with the turn after all.
	w = wire(t, provider.Ask)
	w.hear(in("1", begin))
	_ = w.Interrupt()
	w.hear(in("1", done) + "\n" + ended("1", "interrupted"))
	w.expect(provider.TurnStarted{}, step("1"), provider.ToolDone{ID: "c1", OK: true}, provider.TurnEnded{Interrupted: true})

	// A server stays when its turn ends, and when a later turn is stopped.
	w = wire(t, provider.Ask)
	w.hear(in("1", begin) + "\n" + ended("1", "completed"))
	w.expect(provider.TurnStarted{}, step("1"), serving, provider.TurnEnded{})
	w.hear(`{"method":"turn/started","params":{"threadId":"me","turn":{"id":"2"}}}`)
	_ = w.Interrupt()
	w.hear(ended("2", "interrupted"))
	w.expect(provider.TurnStarted{}, provider.TurnEnded{Interrupted: true})
	// With nothing else to stop, a stop is meant for the server.
	_ = w.Interrupt()
	w.expect(provider.Renew{Why: stopped})

	// Also when a helper is still at work. The server ends once that one has.
	w = wire(t, provider.Ask)
	w.hear(in("1", begin) + `
		{"method":"turn/started","params":{"threadId":"helper","turn":{"id":"h"}}}
		` + ended("1", "completed"))
	w.events()
	_ = w.Interrupt()
	w.expect()
	w.hear(`{"method":"turn/completed","params":{"threadId":"helper","turn":{"id":"h","status":"interrupted"}}}`)
	w.expect(serving, provider.Renew{Why: stopped})

	// It can also end by itself.
	w = wire(t, provider.Ask)
	w.hear(in("1", begin) + "\n" + ended("1", "completed") + "\n" + in("1", done))
	w.expect(provider.TurnStarted{}, step("1"), serving, provider.TurnEnded{}, provider.ToolDone{ID: "c1", OK: true}, provider.Behind{})
	_ = w.Interrupt()
	w.expect()
}

var helping = provider.Behind{Tasks: []provider.Task{{What: "a helper"}}}

// Codex can't be told to work by other rules in a helper that runs already.
func TestHelperInAuto(t *testing.T) {
	const (
		again  = "Codex was started again, so that its helpers ask first too."
		helper = `{"method":"turn/started","params":{"threadId":"helper","turn":{"id":"h"}}}`
		done   = `{"method":"turn/completed","params":{"threadId":"helper","turn":{"id":"h","status":"completed"}}}`
	)
	start := func(m provider.Mode) *wired {
		w := wire(t, m)
		w.hear(`{"method":"turn/started","params":{"threadId":"me","turn":{"id":"1"}}}
			` + helper)
		w.events()
		return w
	}
	end := func(w *wired) {
		w.hear(`{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"1","status":"completed"}}}`)
	}

	w := start(provider.Auto)
	end(w)
	w.expect(helping, provider.TurnEnded{})
	_ = w.SetMode(provider.Ask)
	w.expect(provider.Renew{Why: again})

	// During the turn it counts from the end of it.
	w = start(provider.Auto)
	_ = w.SetMode(provider.Ask)
	w.events()
	end(w)
	w.expect(helping, provider.Renew{Why: again}, provider.TurnEnded{})

	// A helper that is done can be given more to do, and is still in auto.
	w = start(provider.Auto)
	w.hear(done)
	end(w)
	w.expect(provider.TurnEnded{})
	_ = w.SetMode(provider.Ask)
	w.expect(provider.Renew{Why: again})

	// One that began while Codex asked first can stay.
	w = start(provider.Ask)
	end(w)
	w.events()
	_ = w.SetMode(provider.Auto)
	_ = w.SetMode(provider.Ask)
	w.expect(provider.ModeChanged{Mode: provider.Auto}, provider.ModeChanged{Mode: provider.Ask})
}

// Codex can be slow to take a question back. Until then only a no gets through.
func TestNoYesAfterAStop(t *testing.T) {
	w := wire(t, provider.Ask)
	w.keep("7", pending{id: json.RawMessage("7"), method: "item/commandExecution/requestApproval"})
	_ = w.Interrupt()
	for _, d := range []provider.Decision{provider.Allow, provider.AllowSession} {
		if err := w.Approve("7", d); !errors.Is(err, provider.ErrStale) {
			t.Errorf("%d gives %v", d, err)
		}
	}
	if err := w.Reply("7", nil); !errors.Is(err, provider.ErrStale) {
		t.Errorf("a reply gives %v", err)
	}
	if err := w.Approve("7", provider.Deny); err != nil {
		t.Error(err)
	}
	w.expectSent(`{"id":7,"result":{"decision":"decline"}}`)
}

// What the stopped turn asks after the stop takes no yes either.
func TestNoYesToWhatComesAfterAStop(t *testing.T) {
	w := wire(t, provider.Ask)
	w.mu.Lock()
	w.busy = true
	w.mu.Unlock()
	_ = w.Interrupt()
	ask := pending{id: json.RawMessage("7"), method: "item/commandExecution/requestApproval"}
	w.keep("7", ask)
	if err := w.Approve("7", provider.Allow); !errors.Is(err, provider.ErrStale) {
		t.Errorf("a yes gives %v", err)
	}
	w.finish(true, "")
	w.keep("8", ask)
	if err := w.Approve("8", provider.Allow); err != nil {
		t.Errorf("after the turn: %v", err)
	}
}

// A stop takes back what Codex asked without waiting for the answer.
func TestStopWithdrawsQuestions(t *testing.T) {
	w := wire(t, provider.Ask)
	w.hear(`{"method":"item/completed","params":{"threadId":"me","item":{"type":"agentMessage","id":"m","text":"Which?","questions":[{"title":"Which?"}]}}}`)
	w.events()
	_ = w.Interrupt()
	w.expect(provider.Closed{ID: "ask:m"})
	if err := w.Reply("ask:m", nil); err != provider.ErrStale {
		t.Error(err)
	}
}

func TestModelDuringATurn(t *testing.T) {
	w := wire(t, provider.Ask)
	_ = w.SetModel("one")
	w.expect(provider.ModelChanged{Model: "one", Answer: true, For: "one"})
	_ = w.Send("x", "")
	_ = w.SetModel("two")
	w.expect(provider.TurnStarted{}, provider.ModelChanged{Model: "two", Answer: true, For: "two"}, provider.Notice{Text: "Codex uses this model from your next message on."})
}

// The window may only say that Codex asks first when that is true for what
// runs right now.
func TestModeTakesEffect(t *testing.T) {
	later := provider.Notice{Text: "Codex keeps working in auto until this turn ends. Press Esc to stop it now."}
	stopped := provider.Notice{Text: "Codex went on by itself, and still in auto. It was stopped. From your next message on it asks first."}

	w := wire(t, provider.Auto)
	_ = w.Send("x", "")
	w.sent()
	w.hear(`{"id":1,"result":{"turn":{"id":"t1"}}}
		{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t1"}}}`)
	_ = w.SetMode(provider.Ask)
	w.expect(provider.TurnStarted{}, later)
	w.hear(`{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t1","status":"completed"}}}`)
	w.expect(provider.ModeChanged{Mode: provider.Ask}, provider.TurnEnded{})

	// Codex goes on by itself. It has not heard of the change yet.
	w.hear(`{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t2"}}}`)
	w.expect(provider.TurnStarted{}, provider.ModeChanged{Mode: provider.Auto}, stopped)
	w.expectSent(`{"id":2,"method":"turn/interrupt","params":{"threadId":"me","turnId":"t2"}}`)
	w.hear(`{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t2","status":"interrupted"}}}`)
	w.expect(provider.ModeChanged{Mode: provider.Ask}, provider.TurnEnded{Interrupted: true})

	// Once a prompt has brought the change, Codex may go on by itself.
	_ = w.Send("y", "")
	w.sent()
	w.hear(`{"id":3,"result":{"turn":{"id":"t4"}}}
		{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t4"}}}
		{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t4","status":"completed"}}}
		{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t5"}}}`)
	w.expect(provider.TurnStarted{}, provider.TurnEnded{}, provider.TurnStarted{})

	// From asking to auto during a turn, and back before it ends.
	_ = w.SetMode(provider.Auto)
	w.expect(provider.Notice{Text: "Codex keeps asking until this turn ends. Auto begins with your next message."})
	_ = w.SetMode(provider.Ask)
	w.expect(provider.ModeChanged{Mode: provider.Ask})
	w.hear(`{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t5","status":"completed"}}}`)
	w.expect(provider.TurnEnded{})
}

// A turn that begins before Codex answers the prompt can be one that it began
// by itself. It then goes by the rules from before the prompt.
func TestPromptMeetsATurn(t *testing.T) {
	const (
		begins = `{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t1"}}}`
		helper = `{"method":"turn/started","params":{"threadId":"helper","turn":{"id":"h"}}}`
		stops  = `{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t1","status":"interrupted"}}}`
		ends   = `{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t1","status":"completed"}}}`
		again  = "Codex was started again, so that its helpers ask first too."
	)
	ask, auto := provider.ModeChanged{Mode: provider.Ask}, provider.ModeChanged{Mode: provider.Auto}
	meet := func(t *testing.T, w *wired, turn string) (prompt string) {
		_ = w.Send("x", "")
		prompt = w.sent()
		w.hear(turn + "\n" + `{"id":1,"result":{"turn":{"id":"t1"}}}`)
		return prompt
	}

	w := wire(t, provider.Ask)
	_ = w.SetMode(provider.Auto)
	meet(t, w, begins+"\n"+helper)
	_ = w.SetMode(provider.Ask)
	w.hear(ends)
	w.expect(auto, provider.TurnStarted{}, provider.Notice{Text: "Codex keeps working in auto until this turn ends. Press Esc to stop it now."},
		helping, provider.Renew{Why: again}, provider.TurnEnded{})

	for _, c := range []struct {
		what, more string
		do         func(*wired)
		want       []provider.Event
		resent     bool
	}{
		{"it is stopped", stops, nil, []provider.Event{ask,
			provider.Notice{Text: "Codex may still have been in auto when your message came. It was stopped, and your message was sent again."}}, true},
		{"it was faster than the stop", ends, nil, []provider.Event{ask, provider.TurnEnded{}}, false},
		{"the person stops it too", stops, func(w *wired) { _ = w.Interrupt() }, []provider.Event{ask, provider.TurnEnded{Interrupted: true}}, false},
		{"Codex has to be started again", helper + "\n" + stops, nil, []provider.Event{
			provider.Notice{Text: "Codex may still have been in auto when your message came, so it was stopped. Send your message again."},
			helping, provider.Renew{Why: again}, provider.TurnEnded{Interrupted: true}}, false},
	} {
		t.Run(c.what, func(t *testing.T) {
			w := wire(t, provider.Auto)
			_ = w.SetMode(provider.Ask)
			prompt := meet(t, w, begins)
			w.expect(ask, provider.TurnStarted{}, auto)
			w.expectSent(`{"id":2,"method":"turn/interrupt","params":{"threadId":"me","turnId":"t1"}}`)
			if c.do != nil {
				c.do(w)
			}
			w.hear(c.more)
			w.expect(c.want...)
			if !c.resent {
				return
			}
			// Codex has heard the rules, so every turn goes by them from here on.
			w.expectSent(strings.Replace(prompt, `"id":1,`, `"id":3,`, 1))
			w.hear(`{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t2"}}}
				{"id":3,"result":{"turn":{"id":"t2"}}}
				{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t2","status":"completed"}}}`)
			w.expect(provider.TurnEnded{})
		})
	}
}

// Steps are only kept while they run.
func TestStepsAreForgotten(t *testing.T) {
	w := wire(t, provider.Ask)
	for _, thread := range []string{"me", "helper"} {
		w.hear(`{"method":"item/started","params":{"threadId":"` + thread + `","item":{"id":"e","type":"fileChange","changes":[{"path":"a","kind":{"type":"add"},"diff":"x\n"}]}}}
			{"method":"item/started","params":{"threadId":"` + thread + `","item":{"id":"c","type":"commandExecution","command":"ls"}}}`)
		if len(w.steps) != 2 {
			t.Errorf("%s: %v", thread, w.steps)
		}
		w.hear(`{"method":"item/completed","params":{"threadId":"` + thread + `","item":{"id":"e","type":"fileChange","status":"declined"}}}
			{"method":"item/completed","params":{"threadId":"` + thread + `","item":{"id":"c","type":"commandExecution","status":"completed"}}}`)
		if len(w.steps) != 0 {
			t.Errorf("%s: still there: %v", thread, w.steps)
		}
	}
	// A stop can end a step without a word. Only a command may then go on.
	w.hear(`{"method":"item/started","params":{"threadId":"me","turnId":"1","item":{"id":"m","type":"mcpToolCall","server":"s","tool":"t"}}}
		{"method":"item/started","params":{"threadId":"me","turnId":"1","item":{"id":"c","type":"commandExecution","command":"ls"}}}
		{"method":"item/started","params":{"threadId":"helper","turnId":"2","item":{"id":"h","type":"mcpToolCall","server":"s","tool":"t"}}}
		{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"1","status":"interrupted"}}}`)
	if got := slices.Sorted(maps.Keys(w.steps)); !slices.Equal(got, []string{"c", "h"}) {
		t.Errorf("after the turn: %v", got)
	}
}

// The window counts on an end for every prompt, or the tile works for ever.
func TestNoConversation(t *testing.T) {
	w := wire(t, provider.Ask)
	w.thread = ""
	w.open(nil, "")
	w.hear(`{"id":1,"result":{"thread":{}}}`)
	w.expect(provider.Notice{Text: "Codex could not start a conversation: it did not name one", Bad: true})
	if err := w.Send("hello", ""); err == nil {
		t.Error("a prompt went nowhere without an error")
	}
	w.expect(provider.TurnStarted{}, provider.TurnEnded{Err: "Codex is not ready yet"})
}

// Only a conversation that is gone makes way for a new one. The id of any other
// would be lost with that.
func TestEarlierConversationDoesNotOpen(t *testing.T) {
	w := wire(t, provider.Ask)
	w.open(nil, "old")
	w.sent()
	w.hear(`{"id":1,"error":{"message":"database is locked"}}`)
	w.expect(provider.Notice{Text: "Codex could not open the earlier conversation old: database is locked", Bad: true})
	w.open(nil, "old")
	w.sent()
	w.hear(`{"id":2,"error":{"message":"no rollout found for thread id old"}}`)
	w.expect(provider.Notice{Text: "Codex no longer has the earlier conversation old, so this is a new one."})
	if got := w.sent(); !strings.Contains(got, `"thread/start"`) {
		t.Error(got)
	}
}

func TestAPIKeyIsNamed(t *testing.T) {
	w := wire(t, provider.Ask)
	w.account(json.RawMessage(`{"account":{"type":"apiKey"},"requiresOpenaiAuth":true}`), "")
	w.expect(provider.Notice{Text: "Codex is signed in with an API key, so this is billed by use and not to a ChatGPT plan."})
}
