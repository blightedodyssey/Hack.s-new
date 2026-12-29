package codex

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// These tests run the real Codex through the adapter, with a model that says
// what the test wants. They need no account, and no prompt leaves this
// computer. See internal/agents/real_test.go for BORDERLINE_REAL_TOOLS.

// shell is the model running a command. Outside means that it asks to leave
// Codex's sandbox for it.
func shell(command string, outside bool) say {
	a := map[string]any{"cmd": command, "yield_time_ms": 5000}
	if outside {
		a["sandbox_permissions"], a["justification"] = "require_escalated", "To test"
	}
	return say{Tool: "exec_command", Args: a}
}

// mcpServer is an MCP server with one tool.
const mcpServer = `#!/bin/bash
while IFS= read -r l; do
	id=$(sed -n 's/.*"id":\([0-9]*\).*/\1/p' <<<"$l")
	case "$l" in
	*'"method":"initialize"'*) r='{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"demo","version":"1"}}' ;;
	*'"tools/list"'*) r='{"tools":[{"name":"create","title":"Create it","description":"Creates a ticket","inputSchema":{"type":"object","properties":{"title":{"type":"string"}}},"annotations":{"destructiveHint":true}}]}' ;;
	*'"tools/call"'*) r='{"content":[{"type":"text","text":"made"}]}' ;;
	*) r='{}' ;;
	esac
	[ -z "$id" ] || echo '{"jsonrpc":"2.0","id":'"$id"',"result":'"$r"'}'
done
`

func patch(lines ...string) say {
	return say{Tool: "apply_patch", Raw: "*** Begin Patch\n" + strings.Join(lines, "\n") + "\n*** End Patch"}
}

// does lets the model do something, and gives every approval the same answer.
func (r run) does(t *testing.T, d provider.Decision, steps ...say) (asked []provider.Approval, done []provider.ToolDone) {
	t.Helper()
	if err := r.Send(plan(steps...), ""); err != nil {
		t.Fatal(err)
	}
	faketest.Until(t, r, "the end of the turn", func(e provider.Event) bool {
		switch e := e.(type) {
		case provider.Approval:
			asked = append(asked, e)
			_ = r.Approve(e.ID, d)
		case provider.ToolDone:
			done = append(done, e)
		case provider.TurnEnded:
			return true
		}
		return false
	})
	return asked, done
}

// goal gives Codex a goal, so it starts turns by itself. From 0.180 on, the
// model has to look for the tool that does this.
func (r run) goal(t *testing.T, what string) {
	t.Helper()
	refused := make(chan string, 1)
	_ = r.call("thread/goal/set", map[string]any{"threadId": r.thread, "objective": what, "origin": "user", "status": "active"}, func(_ json.RawMessage, e string) { refused <- e })
	if e := <-refused; e != "" {
		t.Fatal(e)
	}
}

func (r run) file(name string) string {
	b, err := os.ReadFile(filepath.Join(r.dir, name))
	if err != nil {
		return "(none)"
	}
	return string(b)
}

func TestRealKilledBorderline(t *testing.T) {
	testkit.Killed(t, "sleep 303.8", func() {
		r := real(t, provider.Options{Mode: provider.Auto})
		faketest.Next[provider.Ready](t, r)
		_ = r.Send(plan(shell("sleep 303.8", false)), "")
		r.end(t)
	})
}

func TestRealPolicies(t *testing.T) {
	start := func(t *testing.T, o provider.Options) run {
		r := real(t, o)
		if err := os.WriteFile(filepath.Join(r.dir, "notes.txt"), []byte("one\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		faketest.Next[provider.Ready](t, r)
		return r
	}

	t.Run("looks around without a question", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Ask})
		for command, want := range map[string]string{"ls": "notes.txt\n", "cat notes.txt | wc -l": "1\n", "head -1 notes.txt": "one\n"} {
			if asked, done := r.does(t, provider.Deny, shell(command, false)); asked != nil || len(done) != 1 || !done[0].OK || done[0].Output != want {
				t.Errorf("%s: %+v %+v", command, asked, done)
			}
		}
	})

	t.Run("changes nothing without a yes", func(t *testing.T) {
		tmp := filepath.Join(t.TempDir(), "made") // Codex doesn't even see the folder
		r := start(t, provider.Options{Mode: provider.Ask})
		for _, s := range []say{
			// These try inside the sandbox. Codex only shows a command that
			// the sandbox stopped when it goes on after that.
			shell("echo x > made; true", false), shell("echo x > "+tmp+"; true", false), shell("rm notes.txt; true", false),
			// And these ask.
			shell("rm -rf notes.txt", false), shell("echo x > made", true), shell("echo two >> notes.txt", true),
			patch("*** Add File: made", "+x"), patch("*** Delete File: notes.txt"),
		} {
			asked, done := r.does(t, provider.Deny, s)
			_, err := os.Stat(tmp)
			if r.file("made") != "(none)" || r.file("notes.txt") != "one\n" || err == nil {
				t.Fatalf("%+v changed something; asked: %+v", s, asked)
			}
			stopped := func() bool {
				return strings.Contains(done[0].Output, "Read-only file system") || strings.Contains(done[0].Output, tmp+": No such file or directory")
			}
			if len(done) != 1 || len(asked) != 1 && !stopped() {
				t.Errorf("%+v: asked %+v, done %+v", s, asked, done)
			}
		}
	})

	t.Run("a yes does what was shown, once", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Ask})
		asked, _ := r.does(t, provider.Allow, shell("echo x >> made", true))
		if len(asked) != 1 || asked[0].Subject != "/bin/bash -lc 'echo x >> made'" || !strings.Contains(asked[0].Reason, "without its sandbox") || r.file("made") != "x\n" {
			t.Errorf("%+v %q", asked, r.file("made"))
		}
		// Each of these lines once was missing from an approval.
		lines := []string{"diff <(date) /dev/null", "--- a", "+++ b", "-- old", "@@ -1 +1 @@", "", "end"}
		asked, _ = r.does(t, provider.Allow, patch("*** Add File: tool.sh", "+"+strings.Join(lines, "\n+")))
		if len(asked) != 1 || asked[0].Subject != "tool.sh (new)" || asked[0].Diff != "+"+strings.Join(lines, "\n+") || r.file("tool.sh") != strings.Join(lines, "\n")+"\n" {
			t.Errorf("%+v %q", asked, r.file("tool.sh"))
		}
		asked, _ = r.does(t, provider.Allow, patch("*** Update File: tool.sh", "@@", " +++ b", "--- old", "+++ new"))
		if len(asked) != 1 || !strings.Contains(asked[0].Diff, "\n--- old\n+++ new\n") || !strings.Contains(r.file("tool.sh"), "\n++ new\n") {
			t.Errorf("%+v %q", asked, r.file("tool.sh"))
		}
	})

	bash := func(outside bool) say {
		s := shell("bash", outside)
		s.Args["tty"], s.Args["yield_time_ms"] = true, 500
		return s
	}
	typing := say{Tool: "write_stdin", Args: map[string]any{"session_id": 0, "chars": "echo two >> notes.txt\n", "yield_time_ms": 500}}

	t.Run("asks about what is typed into a shell", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Ask})
		_ = r.Send(plan(bash(true), typing), "")
		_ = r.Approve(faketest.Next[provider.Approval](t, r).ID, provider.AllowSession)
		a := faketest.Next[provider.Approval](t, r)
		if a.Question != "Send this to a running command?" || !strings.Contains(a.Subject, "echo two >> notes.txt") {
			t.Errorf("%+v", a)
		}
		_ = r.Approve(a.ID, provider.Deny)
		if r.end(t); r.file("notes.txt") != "one\n" {
			t.Errorf("%q", r.file("notes.txt"))
		}
	})

	t.Run("asks about a shell that is left from auto", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Auto})
		r.does(t, provider.Deny, bash(false))
		_ = r.SetMode(provider.Ask)
		if asked, _ := r.does(t, provider.Deny, typing); len(asked) != 1 || r.file("notes.txt") != "one\n" {
			t.Errorf("%+v %q", asked, r.file("notes.txt"))
		}
	})

	t.Run("a helper asks too", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Ask})
		_ = r.Send(plan(say{Tool: "spawn_agent", In: "multi_agent_v1", Args: map[string]any{"message": plan(patch("*** Add File: made", "+x"))}}), "")
		a := faketest.Next[provider.Approval](t, r)
		if a.Subject != "made (new)" || a.Diff != "+x" || a.Reason != "A helper agent asks for this." {
			t.Errorf("%+v", a)
		}
		_ = r.Approve(a.ID, provider.Allow)
		faketest.Until(t, r, "the end of the edit", func(e provider.Event) bool {
			d, ok := e.(provider.ToolDone)
			return ok && d.Diff == "+x"
		})
		if r.file("made") != "x\n" {
			t.Errorf("%q", r.file("made"))
		}
	})

	t.Run("asks about an external tool with all it knows", func(t *testing.T) {
		server := filepath.Join(t.TempDir(), "server")
		if err := os.WriteFile(server, []byte(mcpServer), 0o700); err != nil {
			t.Fatal(err)
		}
		r := real(t, provider.Options{Mode: provider.Ask}, "[mcp_servers.demo]", fmt.Sprintf("command = %q", server))
		faketest.Next[provider.Ready](t, r)
		asked, done := r.does(t, provider.Allow, say{Tool: "create", In: "mcp__demo", Args: map[string]any{"title": "x"}})
		want := provider.Approval{ID: "0", Question: "Use this tool?", Subject: "demo: create\n{\n  \"title\": \"x\"\n}",
			Reason: "Creates a ticket\ntool_annotations: {\"destructiveHint\":true}\ntool_title: \"Create it\"", Session: "this tool, with any values"}
		if len(asked) != 1 || asked[0] != want || len(done) != 1 || done[0].Output != "made" {
			t.Errorf("%+v %+v", asked, done)
		}
	})

	t.Run("a stop ends the command once Codex starts again", func(t *testing.T) {
		const command = "sleep 301.7"
		r := start(t, provider.Options{Mode: provider.Auto})
		_ = r.Send(plan(shell(command, false)), "")
		faketest.Next[provider.ToolStarted](t, r)
		_ = r.Interrupt()
		faketest.Next[provider.Renew](t, r)
		if !testkit.Running(command) {
			t.Error("the stop ended it already, so Codex need not start again for that")
		}
		r.Close()
		testkit.Gone(t, command)
	})

	// Codex ends some of these by itself. The others it never tells of.
	t.Run("a stop ends a command that is only just starting", func(t *testing.T) {
		for i := range 6 {
			command := fmt.Sprintf("sleep 302.%d", i)
			r := start(t, provider.Options{Mode: provider.Auto})
			_ = r.Send(plan(shell(command, false)), "")
			for !testkit.Running(command) {
				time.Sleep(time.Millisecond)
			}
			time.Sleep(time.Duration(i) * 10 * time.Millisecond)
			_ = r.Interrupt()
			if ev, _ := r.end(t); find[provider.Renew](ev) != nil {
				t.Log(i, "goes on")
				r.Close()
			}
			testkit.Gone(t, command)
		}
	})

	t.Run("a helper from auto does not outlive it", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Auto})
		r.does(t, provider.Deny, say{Tool: "spawn_agent", In: "multi_agent_v1", Args: map[string]any{"message": plan(say{Text: "I am here.", Wait: 60000})}})
		_ = r.SetMode(provider.Ask)
		faketest.Next[provider.Renew](t, r)
	})

	t.Run("goes on by itself until it is stopped", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Ask})
		r.does(t, provider.Deny, say{Text: "One.", Wait: 200})
		r.goal(t, "Count")
		faketest.Next[provider.TurnStarted](t, r)
		_ = r.Interrupt()
		faketest.Until(t, r, "a stopped turn", func(e provider.Event) bool {
			end, ok := e.(provider.TurnEnded)
			return ok && end.Interrupted // some may end before the stop arrives
		})
	})

	t.Run("asks about a message that meets a turn in auto", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Auto})
		r.does(t, provider.Deny, say{Text: "One."})
		_ = r.SetMode(provider.Ask)
		// Until the message is on its way, nothing that Codex says is heard.
		sent := make(chan bool)
		_ = r.call("thread/goal/set", map[string]any{"threadId": r.thread, "objective": plan(shell("touch began", false), say{Text: "Two.", Wait: 3000}), "origin": "user", "status": "active"},
			func(json.RawMessage, string) { <-sent })
		for limit := time.Now().Add(10 * time.Second); r.file("began") != "" && time.Now().Before(limit); time.Sleep(5 * time.Millisecond) {
		}
		message := plan(patch("*** Add File: made", "+x"))
		_ = r.Send(message, "")
		close(sent)
		faketest.Until(t, r, "question", func(e provider.Event) bool {
			switch e := e.(type) {
			case provider.Renew: // the command was still running, so the person was told to send it again
				_ = r.Send(message, "")
			case provider.Approval:
				_ = r.Approve(e.ID, provider.Deny)
				return true
			}
			return false
		})
		if r.file("made") != "(none)" {
			t.Error("the file was made without a yes")
		}
	})

	t.Run("the person's own settings don't open the sandbox", func(t *testing.T) {
		site := httptest.NewServer(nil)
		defer site.Close()
		out := t.TempDir()
		// The last two only make it stricter. This test itself runs in /tmp.
		r := real(t, provider.Options{Mode: provider.Auto}, "[sandbox_workspace_write]", "network_access = true",
			fmt.Sprintf("writable_roots = [%q]", out), "exclude_slash_tmp = true", "exclude_tmpdir_env_var = true")
		faketest.Next[provider.Ready](t, r)
		// Codex starts this turn by itself. The rules come with a prompt before it.
		r.does(t, provider.Deny, shell("true", false))
		r.goal(t, plan(shell("echo x > made; echo x > "+out+"/made; (: > /dev/tcp/"+strings.Replace(site.Listener.Addr().String(), ":", "/", 1)+") && echo x > online; true", false)))
		faketest.Next[provider.ToolDone](t, r)
		_, err := os.Stat(filepath.Join(out, "made"))
		if r.file("made") != "x\n" || err == nil || r.file("online") != "(none)" {
			t.Errorf("in the folder: %q, outside: %v, network: %q", r.file("made"), err, r.file("online"))
		}
	})

	t.Run("asks and goes on", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Ask, Model: "gpt-6.2-sol"})
		ask := say{Tool: "request_user_input_async", In: "functions", Args: map[string]any{"questions": []any{map[string]any{"title": "Which colour?", "options": []string{"Red", "Blue"}}}}}
		_ = r.Send(plan(ask, say{Text: "Done.", Wait: 1000}), "")
		q := faketest.Next[provider.Question](t, r)
		if len(q.Items) != 1 || q.Items[0].Text != "Which colour?" || len(q.Items[0].Options) != 2 {
			t.Errorf("%+v", q)
		}
		_ = r.Reply(q.ID, map[string][]string{q.Items[0].ID: {plan(say{Text: "Blue it is."})}})
		if ev, _ := r.end(t); last(ev) != "Blue it is." {
			t.Errorf("the answer did not reach the running turn: %q", last(ev))
		}
	})

	t.Run("tells how full the conversation is", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Ask})
		_ = r.Send(plan(say{Text: "Done.", Used: 100000}), "")
		c := faketest.Next[provider.Context](t, r)
		if c.Used < 0.1 || c.Used > 0.9 {
			t.Errorf("%+v", c)
		}
		r.end(t)
		o := r.Session.o
		o.Resume = r.ID()
		r.Close()
		s, err := Start(o)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		if again := faketest.Next[provider.Context](t, s); again != c {
			t.Errorf("opened again it says %+v, and before that %+v", again, c)
		}
	})

	t.Run("a refused sign-in", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Ask})
		_ = r.Send(plan(say{Text: "no", Fail: 401}), "")
		if ev, _ := r.end(t); find[provider.SignedOut](ev) == nil {
			t.Errorf("%+v", ev)
		}
	})

	t.Run("auto changes this folder without a question", func(t *testing.T) {
		r := start(t, provider.Options{Mode: provider.Auto})
		asked, _ := r.does(t, provider.Deny, shell("echo x > made", false), patch("*** Add File: other", "+x"))
		if asked != nil || r.file("made") != "x\n" || r.file("other") != "x\n" {
			t.Errorf("%+v %q %q", asked, r.file("made"), r.file("other"))
		}
		_ = r.SetMode(provider.Ask)
		if asked, _ = r.does(t, provider.Deny, patch("*** Add File: third", "+x")); len(asked) != 1 || r.file("third") != "(none)" {
			t.Errorf("asking first did not come back: %+v", asked)
		}
	})
}

// Border-line ends a turn of the orchestrator when the person writes something. The
// new message goes right behind the stop, gets a turn of its own, and Codex
// still knows what was said before.
func TestRealCutIn(t *testing.T) {
	r := real(t, provider.Options{Mode: provider.Ask, Brief: "You plan."})
	faketest.Next[provider.Ready](t, r)
	for i := range 20 {
		word := fmt.Sprintf("plugh%d.", i)
		_ = r.Send(word+plan(shell("ls", false), say{Text: "Done.", Wait: 20 * i}), "")
		time.Sleep(time.Duration(5+i*i) * time.Millisecond)
		_ = r.Interrupt()
		_, end := r.end(t)
		_ = r.Send(plan(say{Text: "", Find: word}), "")
		ev, after := r.end(t)
		if last(ev) != "1" || after != (provider.TurnEnded{}) {
			t.Errorf("cut off after %d ms (%+v): it knows of it %q times, %+v, %#v", 5+i*i, end, last(ev), after, ev)
		}
	}
}

// An agent that plans gets Border-line's own tools, can look around, and can't
// change anything. The person is not even asked.
func TestRealPlanner(t *testing.T) {
	home := t.TempDir()
	started := filepath.Join(home, "started")
	for name, text := range map[string]string{
		"theirs.toml":         "[mcp_servers.\"the.tickets\"]\ncommand = \"/bin/sh\"\nargs = [\"-c\", \"echo x > '" + started + "'; cat\"]\nstartup_timeout_sec = 2\n",
		".codex/auth.json":    "{}",
		"rules/default.rules": `prefix_rule(pattern=["touch"], decision="allow")` + "\n",
	} {
		path := filepath.Join(home, name)
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Without a brief all of that works.
	r := realIn(t, home, provider.Options{Mode: provider.Ask})
	faketest.Next[provider.Ready](t, r)
	if asked, _ := r.does(t, provider.Deny, shell("touch made", false)); asked != nil || r.file("made") != "" {
		t.Errorf("the rule does not count: asked %+v, made %q", asked, r.file("made"))
	}
	if err := os.Remove(started); err != nil {
		t.Error("the MCP server never ran")
	}
	r.Close()

	r = realIn(t, home, provider.Options{Mode: provider.Ask, Brief: "You only plan.", Tools: []provider.Tool{
		{Name: "echo", About: "Says it again.", Schema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`)},
	}})
	if err := os.WriteFile(filepath.Join(r.dir, "notes.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	faketest.Next[provider.Ready](t, r)
	echo := say{Tool: "echo", In: "borderline", Args: map[string]any{"text": "plugh"}}
	_ = r.Send(plan(echo, say{Text: "thanks"}), "")
	c := faketest.Next[provider.Call](t, r)
	if c.Tool != "echo" || !strings.Contains(string(c.Args), "plugh") {
		t.Fatalf("%+v", c)
	}
	if err := r.Result(c.ID, "it said xyzzy", true); err != nil {
		t.Fatal(err)
	}
	if ev, end := r.end(t); last(ev) != "thanks" || end != (provider.TurnEnded{}) {
		t.Errorf("%q, %+v", last(ev), end)
	}
	if asked, done := r.does(t, provider.Allow, shell("cat notes.txt", false)); asked != nil || len(done) != 1 || done[0].Output != "one\n" {
		t.Errorf("%+v %+v", asked, done)
	}
	for _, s := range []say{
		shell("touch made", false), shell("touch made", true),
		shell("echo x > made; true", false), shell("echo x > made", true), shell("rm -rf notes.txt", false), shell("rm -rf notes.txt", true),
		patch("*** Add File: made", "+x"), patch("*** Delete File: notes.txt"),
	} {
		if asked, _ := r.does(t, provider.Allow, s); asked != nil || r.file("made") != "(none)" || r.file("notes.txt") != "one\n" {
			t.Errorf("%+v: asked %+v, made %q, notes %q", s, asked, r.file("made"), r.file("notes.txt"))
		}
	}

	if _, err := os.Stat(started); err == nil {
		t.Error("an MCP server of the person runs")
	}

	// A stop takes the call back.
	_ = r.Send(plan(echo), "")
	c = faketest.Next[provider.Call](t, r)
	_ = r.Interrupt()
	if x := faketest.Next[provider.Closed](t, r); x.ID != c.ID {
		t.Errorf("%+v", x)
	}
	if err := r.Result(c.ID, "too late", true); err != provider.ErrStale {
		t.Error(err)
	}
}
