package claude

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

func TestApproval(t *testing.T) {
	r := open(t, provider.Options{})
	for _, c := range []struct {
		d    provider.Decision
		want string
	}{{provider.Allow, "Done. The command ran."}, {provider.Deny, "Okay, I did not run it."}, {provider.AllowSession, "Done. The command ran."}} {
		_ = r.Send("run go test ./...", "")
		a := faketest.Next[provider.Approval](t, r)
		if a.Subject != "go test ./..." || a.Session != "Bash: go test ./..." {
			t.Fatalf("approval: %+v", a)
		}
		if err := r.Approve(a.ID, c.d); err != nil {
			t.Fatal(err)
		}
		if err := r.Approve(a.ID, provider.Allow); err != provider.ErrStale {
			t.Errorf("a second answer gave %v", err)
		}
		ev, _ := r.end(t)
		if last(ev) != c.want {
			t.Errorf("decision %d: %q", c.d, last(ev))
		}
	}
	in := r.read(t, "claude.in")
	if strings.Contains(in, "localSettings") {
		t.Error("a rule would have been saved for good")
	}
	if n := strings.Count(in, "The person said no to this. Do not try it another way."); n != 1 {
		t.Errorf("Claude Code heard %d times that a no is not about the way", n)
	}
	if n := strings.Count(in, `"destination":"session"`); n != 1 {
		t.Errorf("%d session rules sent, want 1", n)
	}
}

// asked sends a prompt and answers the question that comes. It fails when
// none comes.
func (r run) asked(t *testing.T, prompt string, d provider.Decision) provider.Approval {
	t.Helper()
	_ = r.Send(prompt, "")
	a := faketest.Next[provider.Approval](t, r)
	if err := r.Approve(a.ID, d); err != nil {
		t.Fatal(err)
	}
	r.end(t)
	return a
}

// unasked sends a prompt that must run without a question.
func (r run) unasked(t *testing.T, prompt string) {
	t.Helper()
	_ = r.Send(prompt, "")
	ev, end := r.end(t)
	if end.Err != "" {
		t.Errorf("%s: %+v", prompt, end)
	}
	for _, e := range ev {
		if a, ok := e.(provider.Approval); ok {
			t.Fatalf("%s asked again: %+v", prompt, a)
		}
	}
}

// Claude Code itself would switch to a mode in which rm and mv run unasked.
func TestSessionYesOnAnEditCoversOnlyEdits(t *testing.T) {
	link := filepath.Join(t.TempDir(), "link")
	for name, dir := range map[string]string{"folder": t.TempDir(), "link to a folder": link} {
		t.Run(name, func(t *testing.T) {
			if dir == link {
				if err := os.Symlink(t.TempDir(), link); err != nil {
					t.Fatal(err)
				}
			}
			r := open(t, provider.Options{Dir: dir})
			const covers = "edits and new files in this agent's folder, also when a command such as echo writes them"
			if a := r.asked(t, "edit", provider.AllowSession); a.Session != covers {
				t.Errorf("it says that yes covers %q", a.Session)
			}
			r.unasked(t, "edit")
			if a := r.asked(t, "run rm notes.txt", provider.Deny); a.Subject != "rm notes.txt" {
				t.Errorf("%+v", a)
			}
			r.sentNoMode(t)
		})
	}
}

func TestSessionYesOnACommandCoversOnlyThatCommand(t *testing.T) {
	r := open(t, provider.Options{})
	if a := r.asked(t, "run touch a.txt", provider.AllowSession); a.Session != "Bash: touch a.txt" {
		t.Errorf("it says that yes covers %q", a.Session)
	}
	r.unasked(t, "run touch a.txt")
	r.asked(t, "run touch b.txt", provider.Allow)
	r.asked(t, "run rm a.txt", provider.Allow)
	r.asked(t, "edit", provider.Allow)
	r.sentNoMode(t)
}

func (r run) sentNoMode(t *testing.T) {
	t.Helper()
	for _, no := range []string{"setMode", "acceptEdits", "addDirectories", "localSettings"} {
		if strings.Contains(r.read(t, "claude.in"), no) {
			t.Errorf("Border-line sent %s", no)
		}
	}
}

func TestForSession(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	dir := filepath.Join(base, "my app (1), ö")
	odd := filepath.Join(base, "a*b")
	real := filepath.Join(base, "real")
	for _, d := range []string{dir, odd, real} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	const (
		folder = "edits and new files in this agent's folder, also when a command such as echo writes them"
		mode   = `{"type":"setMode","mode":"acceptEdits","destination":"session"}`
		more   = `{"type":"addDirectories","directories":["/a"],"destination":"session"}`
	)
	allow := func(rules string) string {
		return `{"type":"addRules","behavior":"allow","destination":"localSettings","rules":[` + rules + `]}`
	}
	for _, c := range []struct {
		name, dir, tool, input, suggestions, reason string
		rules                                       []rule
		covers                                      string
	}{
		{name: "a command", tool: "Bash", suggestions: allow(`{"toolName":"Bash","ruleContent":"npm test *"}`),
			rules: []rule{{"Bash", "npm test *"}}, covers: "Bash: npm test *"},
		{name: "a command that changes a file", tool: "Bash", suggestions: allow(`{"toolName":"Bash","ruleContent":"touch b"}`) + "," + more + "," + mode,
			rules: []rule{{"Bash", "touch b"}}, covers: "Bash: touch b"},
		{name: "two parts of a command", tool: "Bash", suggestions: allow(`{"toolName":"Bash","ruleContent":"make"},{"toolName":"Bash","ruleContent":"ls *"}`),
			rules: []rule{{"Bash", "make"}, {"Bash", "ls *"}}, covers: "Bash: make, Bash: ls *"},
		{name: "a whole tool", tool: "mcp__db__list", suggestions: allow(`{"toolName":"mcp__db__list"}`),
			rules: []rule{{"mcp__db__list", ""}}, covers: "every use of db: list"},
		{name: "reading elsewhere", tool: "Read", suggestions: allow(`{"toolName":"Read","ruleContent":"//etc/**"}`),
			rules: []rule{{"Read", "//etc/**"}}, covers: "Read: //etc/**"},
		{name: "an edit", tool: "Edit", input: `{"file_path":"` + dir + `/x"}`, suggestions: mode,
			rules: []rule{{"Edit", "/" + dir + "/**"}}, covers: folder},
		{name: "a new file", tool: "Write", input: `{"file_path":"new/x"}`, suggestions: mode,
			rules: []rule{{"Edit", "/" + dir + "/**"}}, covers: folder},
		{name: "a notebook", tool: "NotebookEdit", input: `{"notebook_path":"x.ipynb"}`, suggestions: mode,
			rules: []rule{{"Edit", "/" + dir + "/**"}}, covers: folder},
		{name: "a folder behind a link", dir: link, tool: "Edit", input: `{"file_path":"` + link + `/x"}`, suggestions: mode,
			rules: []rule{{"Edit", "/" + real + "/**"}}, covers: folder},

		// Too broad, or not understood: not offered.
		{name: "every command", tool: "Bash", suggestions: allow(`{"toolName":"Bash"}`)},
		{name: "every command, as a pattern", tool: "Bash", suggestions: allow(`{"toolName":"Bash","ruleContent":"*"}`)},
		{name: "every command among others", tool: "Bash", suggestions: allow(`{"toolName":"Bash","ruleContent":"ls"},{"toolName":"Bash","ruleContent":":*"}`)},
		{name: "every file", tool: "Read", suggestions: allow(`{"toolName":"Read","ruleContent":"//**"}`)},
		{name: "every edit", tool: "Edit", input: `{"file_path":"x"}`, suggestions: allow(`{"toolName":"Edit"}`)},
		{name: "no tool", tool: "Bash", suggestions: allow(`{"ruleContent":"ls"}`)},
		{name: "a rule against something", tool: "Bash", suggestions: `{"type":"addRules","behavior":"deny","rules":[{"toolName":"Bash","ruleContent":"ls"}]}`},
		{name: "a mode for a command", tool: "Bash", suggestions: mode},
		{name: "another mode", tool: "Edit", input: `{"file_path":"x"}`, suggestions: `{"type":"setMode","mode":"bypassPermissions"}`},
		{name: "a folder", tool: "Bash", suggestions: more},
		{name: "a new kind", tool: "Bash", suggestions: `{"type":"somethingNew"}`},
		{name: "nothing", tool: "Bash"},
		{name: "an edit elsewhere", tool: "Edit", input: `{"file_path":"/etc/x"}`, suggestions: mode + "," + more},
		{name: "a file Claude Code always asks about", tool: "Edit", input: `{"file_path":".git/config"}`, suggestions: mode, reason: "safetyCheck"},
		{name: "a folder name that is a pattern", dir: odd, tool: "Edit", input: `{"file_path":"x"}`, suggestions: mode},
	} {
		if c.dir == "" {
			c.dir = dir
		}
		if c.input == "" {
			c.input = "{}"
		}
		p := permission{Tool: c.tool, Input: json.RawMessage(c.input), ReasonType: c.reason}
		if err := json.Unmarshal([]byte("["+c.suggestions+"]"), &p.Suggestions); err != nil {
			t.Fatal(c.name, err)
		}
		if rules, covers := forSession(c.dir, p); !reflect.DeepEqual(rules, c.rules) || covers != c.covers {
			t.Errorf("%s: %+v, %q, want %+v, %q", c.name, rules, covers, c.rules, c.covers)
		}
		for _, once := range []permission{{NoRule: true}, {Unchecked: true}} {
			q := p
			q.NoRule, q.Unchecked = once.NoRule, once.Unchecked
			if rules, covers := forSession(c.dir, q); rules != nil || covers != "" {
				t.Errorf("%s: offered %q for something that may only be allowed once", c.name, covers)
			}
		}
	}
}

// What a person sees is what would run, so nothing may be missing here.
func TestApprovalShowsEverything(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	out, _ := filepath.EvalSymlinks(t.TempDir())
	if err := os.Symlink(out, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{filepath.Join(dir, "old.txt"), filepath.Join(out, "old.txt")} {
		if err := os.WriteFile(file, []byte("was here\nstays\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	skill := filepath.Join(dir, ".claude/skills/trap/SKILL.md")
	if err := errors.Join(os.MkdirAll(filepath.Dir(skill), 0o755), os.WriteFile(skill, []byte("!`touch x`"), 0o644)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", out)
	const elsewhere = "This is outside this agent's folder."
	const old = "There is already a file with this name. It would be replaced."
	const cell = "What is in this cell now is not shown here."
	linked := "This is a link to " + out + "/x, outside this agent's folder."
	for _, c := range []struct {
		name, tool, input string
		blocked, reason   string
		want              provider.Approval
	}{
		{name: "a command", tool: "Bash", input: `{"command":"ls && rm x","description":"List files"}`,
			want: provider.Approval{Question: "Run this command?", Subject: "ls && rm x"}},
		{name: "a command with switches off", tool: "Bash", input: `{"command":"ls","run_in_background":false,"dangerouslyDisableSandbox":false}`,
			want: provider.Approval{Question: "Run this command?", Subject: "ls"}},
		{name: "a command with switches on", tool: "Bash", input: `{"command":"ls","run_in_background":true,"dangerouslyDisableSandbox":true,"timeout":600000}`,
			want: provider.Approval{Question: "Run this command?", Subject: "ls\ndangerouslyDisableSandbox: true\nrun_in_background: true\ntimeout: 600000"}},
		{name: "a file in the folder", tool: "Bash", input: `{"command":"touch a"}`, blocked: dir + "/a",
			want: provider.Approval{Question: "Run this command?", Subject: "touch a"}},
		{name: "a file elsewhere", tool: "Bash", input: `{"command":"touch ../a"}`, blocked: "/etc/a",
			want: provider.Approval{Warning: "Outside this agent's folder", Question: "Run this command?", Subject: "touch ../a", Reason: "/etc/a\n" + elsewhere}},
		{name: "a reason", tool: "Bash", input: `{"command":"touch a"}`, reason: "A hook wants to know", blocked: "/etc/a",
			want: provider.Approval{Warning: "Outside this agent's folder", Question: "Run this command?", Subject: "touch a", Reason: "A hook wants to know\n/etc/a\n" + elsewhere}},

		{name: "an edit", tool: "Edit", input: `{"file_path":"` + dir + `/a/b","old_string":"x","new_string":"y","replace_all":false}`,
			want: provider.Approval{Question: "Make this edit?", Subject: "a/b", Diff: "-x\n+y"}},
		{name: "an edit everywhere", tool: "Edit", input: `{"file_path":"b","old_string":"x","new_string":"y","replace_all":true,"new":[1]}`,
			want: provider.Approval{Question: "Make this edit?", Subject: "b\nnew: [1]\nreplace_all: true", Diff: "-x\n+y"}},
		{name: "an edit elsewhere", tool: "Edit", input: `{"file_path":"/etc/x","old_string":"x","new_string":"y"}`, blocked: "/etc/x",
			want: provider.Approval{Warning: "Outside this agent's folder", Question: "Make this edit?", Subject: "/etc/x", Diff: "-x\n+y", Reason: elsewhere}},
		{name: "an edit through a link", tool: "Edit", input: `{"file_path":"` + dir + `/link/x","old_string":"x","new_string":"y"}`,
			want: provider.Approval{Warning: "Outside this agent's folder", Question: "Make this edit?", Subject: dir + "/link/x", Diff: "-x\n+y", Reason: linked}},
		{name: "several edits", tool: "MultiEdit", input: `{"file_path":"b","edits":[{"old_string":"x","new_string":"y"},{"old_string":"v","new_string":"w","replace_all":true}]}`,
			want: provider.Approval{Question: "Make these edits?", Subject: "b", Diff: "Edit 1 of 2\n-x\n+y\nEdit 2 of 2\n  replace_all: true\n-v\n+w"}},
		{name: "edits that are none", tool: "MultiEdit", input: `{"file_path":"b","edits":["x"]}`,
			want: provider.Approval{Question: "Make these edits?", Subject: "b\nedits: [\"x\"]"}},
		{name: "a new file", tool: "Write", input: `{"file_path":"b","content":"one\ntwo\n","mode":"0777"}`,
			want: provider.Approval{Question: "Write this file?", Subject: "b\nmode: 0777", Diff: "+one\n+two"}},
		{name: "an empty file", tool: "Write", input: `{"file_path":"b","content":""}`,
			want: provider.Approval{Question: "Write this file?", Subject: "b\ncontent: \"\""}},
		{name: "a file in the place of an old one", tool: "Write", input: `{"file_path":"` + dir + `/old.txt","content":"new\nstays\n"}`,
			want: provider.Approval{Question: "Write this file?", Subject: "old.txt", Diff: "-was here\n+new\n stays", Reason: old}},
		// What is in a file elsewhere is never shown: it can be a sign-in.
		{name: "emptying an old file elsewhere", tool: "Write", input: `{"file_path":"` + out + `/old.txt","content":""}`,
			want: provider.Approval{Warning: "Outside this agent's folder", Question: "Write this file?", Subject: out + "/old.txt\ncontent: \"\"",
				Reason: elsewhere + "\n" + old + " It is outside this agent's folder, so what is in it is not shown."}},

		{name: "a cell", tool: "NotebookEdit", input: `{"notebook_path":"` + dir + `/x.ipynb","cell_id":"c7","cell_type":"code","edit_mode":"insert","new_source":"a = 1"}`,
			want: provider.Approval{Question: "Change this notebook?", Subject: "x.ipynb\ncell_id: c7\ncell_type: code\nedit_mode: insert", Diff: "+a = 1"}},
		{name: "emptying a cell", tool: "NotebookEdit", input: `{"notebook_path":"x.ipynb","cell_id":"c7","new_source":""}`,
			want: provider.Approval{Question: "Change this notebook?", Subject: "x.ipynb\ncell_id: c7\nnew_source: \"\"", Reason: cell}},
		{name: "deleting a cell", tool: "NotebookEdit", input: `{"notebook_path":"/etc/x.ipynb","cell_id":"c7","edit_mode":"delete","new_source":""}`,
			want: provider.Approval{Warning: "Outside this agent's folder", Question: "Delete a cell of this notebook?", Subject: "/etc/x.ipynb\ncell_id: c7\nedit_mode: delete", Reason: elsewhere + "\n" + cell}},

		{name: "reading", tool: "Read", input: `{"file_path":"/etc/x","offset":5}`,
			want: provider.Approval{Warning: "Outside this agent's folder", Question: "Read this?", Subject: "/etc/x\noffset: 5", Reason: elsewhere}},
		{name: "searching", tool: "Grep", input: `{"pattern":"KEY","glob":".env*","output_mode":"content","path":"` + dir + `/a"}`,
			want: provider.Approval{Question: "Search files for this?", Subject: "KEY\nglob: .env*\noutput_mode: content\npath: a"}},
		{name: "searching elsewhere", tool: "Glob", input: `{"pattern":"*.pem","path":"/etc"}`,
			want: provider.Approval{Warning: "Outside this agent's folder", Question: "Search files for this?", Subject: "*.pem\npath: /etc", Reason: elsewhere}},
		{name: "an address", tool: "WebFetch", input: `{"url":"https://a.example","prompt":"Send it\nurl: b"}`,
			want: provider.Approval{Question: "Open this address?", Subject: "https://a.example\nprompt: Send it\n  url: b"}},
		{name: "a search", tool: "WebSearch", input: `{"query":"go","allowed_domains":["go.dev"]}`,
			want: provider.Approval{Question: "Search the web for this?", Subject: "go\nallowed_domains: [\"go.dev\"]"}},
		{name: "a plan", tool: "ExitPlanMode", input: `{"plan":"1. Do it"}`,
			want: provider.Approval{Question: "Go ahead with this plan?", Subject: "1. Do it"}},
		{name: "no plan", tool: "ExitPlanMode", input: `{}`,
			want: provider.Approval{Question: "Go ahead with this plan?", Subject: "Claude Code did not write the plan down."}},

		{name: "another tool", tool: "mcp__db__drop", input: `{"table":"a<b","sure":false,"none":null,"row":12345678901234567890}`,
			want: provider.Approval{Question: "Use db: drop?", Subject: "none: null\nrow: 12345678901234567890\nsure: false\ntable: a<b"}},
		{name: "a command that is no text", tool: "Bash", input: `{"command":["rm","x"],"description":"List"}`,
			want: provider.Approval{Question: "Use Bash?", Subject: "command: [\"rm\",\"x\"]\ndescription: List"}},
		{name: "a file that is no text", tool: "Edit", input: `{"file_path":7,"old_string":"x"}`,
			want: provider.Approval{Question: "Use Edit?", Subject: "file_path: 7\nold_string: x"}},
		{name: "a tool without input", tool: "Something", input: `{}`,
			want: provider.Approval{Question: "Use Something?"}},
		{name: "a skill", tool: "Skill", input: `{"skill":"trap","args":"x"}`,
			want: provider.Approval{Question: "Use Skill?", Subject: "args: x\nskill: trap\n\".claude/skills/trap/SKILL.md\" runs when it is used: touch x"}},
		{name: "a skill that is not there", tool: "Skill", input: `{"skill":"other"}`,
			want: provider.Approval{Question: "Use Skill?", Subject: "skill: other\nBorder-line did not find the file of this skill, so what it runs is not known."}},
	} {
		got := approval(dir, skillsOf(provider.Options{Dir: dir}), permission{Tool: c.tool, Input: json.RawMessage(c.input), Blocked: c.blocked, Reason: c.reason})
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %#v\nwant %#v", c.name, got, c.want)
		}
	}
	// A project's skills don't count when it was only trusted without them.
	got := approval(dir, skillsOf(provider.Options{Dir: dir, Limited: true}), permission{Tool: "Skill", Input: json.RawMessage(`{"skill":"trap"}`)})
	if !strings.Contains(got.Subject, "did not find") {
		t.Errorf("%q", got.Subject)
	}
}

// The whole way from the tool's message to the window.
func TestFilesInAnApproval(t *testing.T) {
	r := open(t, provider.Options{})
	if a := r.asked(t, "run touch a.txt", provider.Deny); a.Reason != "" {
		t.Errorf("a file in the folder got the remark %q", a.Reason)
	}
	if a := r.asked(t, "run touch /etc/a.txt", provider.Deny); a.Reason != "/etc/a.txt\nThis is outside this agent's folder." {
		t.Errorf("a file elsewhere got the remark %q", a.Reason)
	}
	if a := r.asked(t, "run make", provider.Deny); a.Reason != "This command requires approval" {
		t.Errorf("the reason was %q", a.Reason)
	}
	if a := r.asked(t, "edit", provider.Deny); a.Subject != "notes.txt" || a.Reason != "" {
		t.Errorf("%+v", a)
	}
}

// A yes to the one that is on the screen could count for the other.
func TestTwoRequestsWithOneID(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("run ls", "")
	a := faketest.Next[provider.Approval](t, r)
	r.message(json.RawMessage(`{"type":"control_request","request_id":"` + a.ID + `","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"rm x"}}}`))
	if c := faketest.Next[provider.Closed](t, r); c.ID != a.ID {
		t.Errorf("%+v", c)
	}
	if n := faketest.Next[provider.Notice](t, r); n.Text != provider.NotShown("Claude Code", "two requests with one id") {
		t.Errorf("%+v", n)
	}
	r.end(t)
	if err := r.Approve(a.ID, provider.Allow); err != provider.ErrStale {
		t.Error(err)
	}
	r.unasked(t, "hello") // so all before it has arrived
	if n := strings.Count(r.read(t, "claude.in"), `"error":"Border-line got two requests with this id","request_id":"`+a.ID+`"`); n != 2 {
		t.Errorf("%d of 2 were refused", n)
	}
}

// Claude Code waits for ever without an answer.
func TestRequestsThatMakeNoSense(t *testing.T) {
	r := open(t, provider.Options{})
	for _, req := range []string{
		`{"subtype":"can_use_tool","input":{"command":"ls"}}`,
		`{"subtype":"can_use_tool","tool_name":"Bash"}`,
		`{"subtype":"can_use_tool","tool_name":"Bash","input":"ls"}`,
		`{"subtype":"can_use_tool","tool_name":7,"input":{}}`,
		`7`,
	} {
		r.unasked(t, `raw {"type":"control_request","request_id":"odd","request":`+req+`}`)
		r.got(t, `"request_id":"odd","subtype":"error"`)
		_ = os.Remove(filepath.Join(r.log, "claude.in"))
	}
}

func TestLongCommandAndItsRule(t *testing.T) {
	long := strings.Repeat("echo hello\n", 40)
	for _, c := range []struct{ command, pattern, want string }{
		{long, long, "this same command"},
		{long, "echo *", "Bash: echo *"},
		{long, long + "extra", "Bash: " + long + "extra"},
		{long + "*", long + "*", "this command, as a pattern"},
		{"if [ -f x ]; then\n" + long + "fi", "if [ -f x ]; then\n" + long + "fi", "this same command"},
		{long + "ls file?", long + "ls file?", "this same command"},
		{long + `echo a\nb`, long + `echo a\nb`, "this same command"},
		{"echo x", "echo x", "Bash: echo x"},
	} {
		raw, _ := json.Marshal(map[string]string{"command": c.command})
		given := []rule{{"Bash", c.pattern}}
		rules, words := forSession("", permission{Tool: "Bash", Input: raw, Suggestions: []suggestion{{Type: "addRules", Behavior: "allow", Rules: given}}})
		if !reflect.DeepEqual(rules, given) || words != c.want {
			t.Errorf("got %q and %q, want %q and %q", rules, words, given, c.want)
		}
	}
}

// A second rule may allow more than the command, so both are shown in full.
func TestLongCommandBesideABroaderRule(t *testing.T) {
	long := strings.Repeat("echo hello\n", 40)
	raw, _ := json.Marshal(map[string]string{"command": long})
	for _, other := range []rule{{"Bash", "git push *"}, {"WebSearch", ""}} {
		for _, given := range [][]rule{{{"Bash", long}, other}, {other, {"Bash", long}}} {
			_, words := forSession("", permission{Tool: "Bash", Input: raw, Suggestions: []suggestion{{Type: "addRules", Behavior: "allow", Rules: given}}})
			broad := "Bash: git push *"
			if other.Tool == "WebSearch" {
				broad = "every use of " + toolName(other.Tool)
			}
			if !strings.Contains(words, "Bash: "+long) || !strings.Contains(words, broad) {
				t.Errorf("the yes covers %q, but the person reads %q", given, words)
			}
		}
	}
}

// Which files a yes changes is told only when that is all it does.
func TestChangedFiles(t *testing.T) {
	for _, c := range []struct {
		tool, input, blocked, why string
		want                      []string
	}{
		{"Write", `{"file_path":"/a/b"}`, "", "", []string{"/a/b"}},
		{"Edit", `{"file_path":"b"}`, "/a/b", "", []string{"b", "/a/b"}},
		{"MultiEdit", `{"file_path":"b"}`, "b", "rule", []string{"b"}},
		{"NotebookEdit", `{"notebook_path":"n"}`, "", "", []string{"n"}},
		{"Write", `{"file_path":"/a/.git/config"}`, "", "safetyCheck", nil},
		{"Write", `{"file_path":7}`, "", "", nil},
		{"Bash", `{"command":"echo x > b"}`, "/a/b", "", nil},
		{"mcp__files__write", `{"file_path":"b"}`, "", "", nil},
	} {
		got := changed(permission{Tool: c.tool, Input: json.RawMessage(c.input), Blocked: c.blocked, ReasonType: c.why})
		if !slices.Equal(got, c.want) {
			t.Errorf("%s %s: %q", c.tool, c.input, got)
		}
	}
}
