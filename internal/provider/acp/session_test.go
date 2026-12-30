package acp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// Reuse the test binary as an ACP peer. Each exchange checks the wire,
// including the absence of extra requests between expected messages.
func TestMain(m *testing.M) {
	if what := os.Getenv("ACP_STARTER"); what != "" {
		starter(what)
	}
	if len(os.Args) == 2 && os.Args[1] == "acp" {
		peer(os.Getenv("ACP_TEST"))
		return
	}
	os.Exit(m.Run())
}

func peer(scenario string) {
	in := bufio.NewScanner(os.Stdin)
	read := func(method string) object {
		if !in.Scan() {
			panic("missing " + method)
		}
		var msg object
		if json.Unmarshal(in.Bytes(), &msg) != nil || msg["jsonrpc"] != "2.0" || method != "" && msg["method"] != method {
			panic(in.Text())
		}
		return msg
	}
	send := func(v object) {
		v["jsonrpc"] = "2.0"
		if err := json.NewEncoder(os.Stdout).Encode(v); err != nil {
			panic(err)
		}
	}
	result := func(id any, data object) { send(object{"id": id, "result": data}) }
	check := func(ok bool) {
		if !ok {
			panic("unexpected client message: " + in.Text())
		}
	}
	config := func(model string) []object {
		return []object{{"category": "model", "id": "choose", "type": "select", "currentValue": model, "options": []object{{"name": "Small", "value": "small"}, {"name": "Large", "value": "large"}}}}
	}
	init := read("initialize")
	if scenario == "agy" {
		agyPeer(init, read, send)
		return
	}
	if scenario == "agylock" {
		lockPeer(init, send)
		return
	}
	if scenario == "agyprobe" || scenario == "agysilent" {
		wait := func() {
			for in.Scan() {
			}
		}
		if scenario == "agyprobe" {
			probePeer(wait)
			return
		}
		result(init["id"], object{"protocolVersion": 1})
		read("session/new")
		wait()
		return
	}
	params := init["params"].(object)
	var policy struct {
		Permission map[string]string
		Agent      map[string]struct{ Permission map[string]string }
		Autoupdate *bool
	}
	check(json.Unmarshal([]byte(os.Getenv("OPENCODE_CONFIG_CONTENT")), &policy) == nil)
	check(policy.Autoupdate != nil && !*policy.Autoupdate && os.Getenv("OPENCODE_DISABLE_PROJECT_CONFIG") == "1")
	for _, key := range []string{"*", "edit", "write", "bash", "external_directory"} {
		check(policy.Permission[key] == "ask")
		for _, name := range []string{"build", "plan", "general", "explore"} {
			check(policy.Agent[name].Permission[key] == "ask")
		}
	}
	check(params["protocolVersion"] == 1.0 && len(params["clientCapabilities"].(object)) == 0)
	if scenario == "v2" {
		result(init["id"], object{"protocolVersion": 1, "agentInfo": object{"version": "2.6.7"}})
		in.Scan()
		return
	}
	if scenario == "version" {
		result(init["id"], object{"protocolVersion": 2})
		in.Scan()
		return
	}
	result(init["id"], object{"protocolVersion": 1, "agentInfo": object{"version": "1.19.6"}, "agentCapabilities": object{"loadSession": true}})
	sid := "ses_1"
	update := func(id string, u object) {
		send(object{"method": "session/update", "params": object{"sessionId": id, "update": u}})
	}
	if scenario == "resume" || scenario == "lost" {
		load := read("session/load")
		check(load["params"].(object)["sessionId"] == "old")
		update("old", object{"sessionUpdate": "agent_message_chunk", "content": object{"type": "text", "text": "old text"}})
		if scenario == "resume" {
			result(load["id"], object{"modes": object{"currentModeId": "custom"}})
			set := read("session/set_mode")
			check(set["params"].(object)["modeId"] == "build")
			result(set["id"], object{})
			return
		}
		send(object{"id": load["id"], "error": object{"code": -32002, "message": "gone"}})
	}
	newSession := read("session/new")
	params = newSession["params"].(object)
	cwd, _ := os.Getwd()
	check(params["cwd"] == cwd)
	servers := params["mcpServers"].([]any)
	if scenario == "servers" {
		check(len(servers) == 2)
		local, remote := servers[0].(object), servers[1].(object)
		check(local["command"] == "/usr/bin/env" && local["args"].([]any)[2] == "helper" && local["env"].([]any)[0].(object)["name"] == "LANG")
		mark := local["env"].([]any)[1].(object)
		check(mark["name"] == "BORDERLINE_TILE" && mark["value"] != "" && mark["value"] == os.Getenv("BORDERLINE_TILE"))
		check(remote["type"] == "http" && remote["url"] == "https://example.org/mcp")
		result(newSession["id"], object{"sessionId": sid, "configOptions": config("small")})
		return
	} else {
		check(len(servers) == 0)
	}
	if scenario == "close-child" || scenario == "crash-child" {
		child := exec.Command("/bin/sleep", "30")
		if err := child.Start(); err != nil {
			panic(err)
		}
		result(newSession["id"], object{"sessionId": strconv.Itoa(child.Process.Pid)})
		if scenario == "close-child" {
			in.Scan()
		} else {
			os.Exit(4)
		}
		return
	}
	if scenario == "auth" {
		send(object{"id": newSession["id"], "error": object{"code": -32000, "message": "sign in"}})
		in.Scan()
		return
	}
	if scenario == "bad-id" {
		sid = "-bad"
	}
	if strings.HasPrefix(scenario, "think") {
		thinkPeer(scenario, newSession, sid, read, result, send, config("small"))
		return
	}
	result(newSession["id"], object{"sessionId": sid, "configOptions": config("small")})
	switch scenario {
	case "lost", "bad-id":
		if scenario == "bad-id" {
			in.Scan()
		}
		return
	case "model":
		change := read("session/set_config_option")
		opts := change["params"].(object)
		check(opts["value"] == "large" && opts["configId"] == "choose" && opts["sessionId"] == sid)
		result(change["id"], object{"configOptions": config("large")})
		change = read("session/set_config_option")
		send(object{"id": change["id"], "error": object{"code": -32602, "message": "unavailable"}})
		return
	}
	prompt := read("session/prompt")
	params = prompt["params"].(object)
	parts := params["prompt"].([]any)
	check(params["sessionId"] == sid && len(parts) == 2 && parts[0].(object)["text"] == "notes" && parts[1].(object)["text"] == "hello")
	end := func(reason string) { result(prompt["id"], object{"stopReason": reason}) }
	if scenario == "tools" || scenario == "questions" || scenario == "ambiguous" {
		for i := 0; i < 1025; i++ {
			id := strconv.Itoa(i)
			if scenario == "tools" {
				update(sid, object{"sessionUpdate": "tool_call", "toolCallId": id})
				continue
			}
			options := []object{{"kind": "allow_once", "optionId": "one"}}
			if scenario == "ambiguous" {
				options = append(options, object{"kind": "allow_once", "optionId": "two"})
			}
			send(object{"method": "session/request_permission", "id": id, "params": object{"sessionId": sid, "toolCall": object{"kind": "execute", "toolCallId": id, "rawInput": object{"command": "pwd"}}, "options": options}})
			if scenario == "ambiguous" {
				check(read("")["result"].(object)["outcome"].(object)["outcome"] == "cancelled")
				end("end_turn")
				return
			}
		}
		in.Scan()
		return
	}
	if scenario == "switch" {
		update(sid, object{"sessionUpdate": "current_mode_update", "currentModeId": "custom"})
		in.Scan()
		return
	}
	if scenario == "silent" {
		in.Scan()
		return
	}
	if scenario == "flood" {
		for i := 0; i < 300; i++ {
			update(sid, object{"sessionUpdate": "agent_message_chunk", "content": object{"type": "text", "text": "x"}})
		}
		read("session/cancel")
		in.Scan()
		return
	}
	if scenario == "outside" {
		send(object{"id": 1, "method": "session/request_permission", "params": object{"sessionId": sid, "toolCall": object{"kind": "edit", "toolCallId": "e", "rawInput": object{"filePath": "../away", "oldString": "old", "newString": "new"}}, "options": []object{{"kind": "allow_once", "optionId": "yes"}}}})
		check(read("")["result"].(object)["outcome"].(object)["outcome"] == "cancelled")
		end("end_turn")
		return
	}
	if scenario == "stream" {
		result(900, object{"stopReason": "end_turn"})
		for _, id := range []string{"other", sid} {
			update(id, object{"sessionUpdate": "agent_message_chunk", "messageId": "m1", "content": object{"type": "text", "text": id}})
		}
		update(sid, object{"sessionUpdate": "tool_call", "toolCallId": "call", "title": "Read"})
		update(sid, object{"sessionUpdate": "tool_call_update", "toolCallId": "call", "status": "completed", "content": []object{{"type": "content", "content": object{"type": "text", "text": "done"}}}})
		update(sid, object{"sessionUpdate": "usage_update", "used": 2, "size": 8})
		end("end_turn")
		end("end_turn")
		return
	}
	if scenario == "unnamed" {
		say := func(text string) {
			update(sid, object{"sessionUpdate": "agent_message_chunk", "content": object{"type": "text", "text": text}})
		}
		say("I will ")
		say("read it.")
		update(sid, object{"sessionUpdate": "tool_call", "toolCallId": "call", "title": "Read"})
		update(sid, object{"sessionUpdate": "tool_call_update", "toolCallId": "call", "status": "completed"})
		say("It is ")
		say("empty.")
		end("end_turn")
		return
	}
	if scenario == "busy" {
		for range 12 {
			time.Sleep(100 * time.Millisecond)
			update(sid, object{"sessionUpdate": "agent_message_chunk", "content": object{"type": "text", "text": "x"}})
		}
		end("end_turn")
		return
	}
	if scenario == "unknown" {
		send(object{"id": 9, "method": "fs/read_text_file", "params": object{}})
		res := read("")
		check(res["id"] == 9.0 && res["error"].(object)["code"] == -32601.0)
		end("refusal")
		return
	}
	ask := func() {
		raw := object{"command": "echo a\u200bb\ntrue"}
		kind := "execute"
		if scenario == "write" {
			kind = "edit"
			raw = object{"path": "notes.txt", "content": "hello"}
		}
		if scenario == "incomplete" {
			raw = object{"pattern": "echo *"}
		}
		send(object{"id": "q", "method": "session/request_permission", "params": object{
			"sessionId": sid, "toolCall": object{"kind": kind, "toolCallId": "t1", "rawInput": raw},
			"options": []object{{"kind": "allow_always", "optionId": "forever"}, {"kind": "reject_once", "optionId": "no"}, {"kind": "allow_once", "optionId": "yes"}},
		}})
	}
	answer := func(want string) {
		res := read("")
		outcome := res["result"].(object)["outcome"].(object)
		check(res["id"] == "q")
		if want == "" {
			check(outcome["outcome"] == "cancelled")
			return
		}
		check(outcome["outcome"] == "selected" && outcome["optionId"] == want)
	}
	ask()
	switch scenario {
	case "crash":
		return
	case "cancel":
		answer("")
		cancel := read("session/cancel")
		check(cancel["id"] == nil && cancel["params"].(object)["sessionId"] == sid)
		ask()
		answer("")
		end("cancelled")
		return
	case "duplicate":
		ask()
		answer("")
		answer("")
	case "allow", "write":
		answer("yes")
	case "stuck":
		answer("yes")
		in.Scan()
		return
	default:
		answer("no")
	}
	end("end_turn")
}

func start(t *testing.T, scenario string) provider.Session {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	opts := provider.Options{Command: exe, Dir: t.TempDir(), Env: []string{"ACP_TEST=" + scenario, "GORACE=atexit_sleep_ms=0"}}
	if scenario == "model" {
		opts.Model = "large"
	}
	if strings.HasPrefix(scenario, "think") {
		opts.Effort = "high"
	}
	if scenario == "resume" || scenario == "lost" {
		opts.Resume = "old"
	}

	if scenario == "servers" {
		opts.Servers = []mcp.Server{{Name: "local", Command: "helper", Env: map[string]string{"LANG": "C"}}, {Name: "remote", URL: "https://example.org/mcp"}}
	}
	s, err := OpenCode(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func next[T any](t *testing.T, s provider.Session) T {
	t.Helper()
	select {
	case e := <-s.Events():
		v, ok := e.(T)
		if !ok {
			t.Fatalf("want %T, got %#v", v, e)
		}
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for event")
	}
	panic("unreachable")
}

func exited(t *testing.T, s provider.Session) {
	t.Helper()
	if e := next[provider.Exited](t, s); e.Err != "" {
		t.Fatal(e.Err)
	}
	if e, ok := <-s.Events(); ok {
		t.Fatalf("event after exit: %#v", e)
	}
}

func turn(t *testing.T, scenario string) provider.Session {
	t.Helper()
	s := start(t, scenario)
	ready := next[provider.Ready](t, s)
	if ready.Model != "small" || len(ready.Models) != 2 || s.ID() != "ses_1" {
		t.Fatalf("ready %#v, id %q", ready, s.ID())
	}
	if err := s.Send("hello", "notes"); err != nil {
		t.Fatal(err)
	}
	next[provider.TurnStarted](t, s)
	return s
}

func TestStream(t *testing.T) {
	s := turn(t, "stream")
	if text := next[provider.Text](t, s); text.ID != "m1" || text.Delta != "ses_1" {
		t.Fatal(text)
	}
	if step := next[provider.ToolStarted](t, s); step.ID != "call" || step.Title != "Read" {
		t.Fatal(step)
	}
	if done := next[provider.ToolDone](t, s); !done.OK || done.Output != "done" {
		t.Fatal(done)
	}
	if usage := next[provider.Context](t, s); usage.Used != 0.25 {
		t.Fatal(usage)
	}
	if end := next[provider.TurnEnded](t, s); end != (provider.TurnEnded{}) {
		t.Fatal(end)
	}
	exited(t, s)
}

// Without a name for each message, what is said after a step must not end up
// with what was said before it.
func TestStreamWithoutNames(t *testing.T) {
	s := turn(t, "unnamed")
	first, more := next[provider.Text](t, s), next[provider.Text](t, s)
	next[provider.ToolStarted](t, s)
	next[provider.ToolDone](t, s)
	last, end := next[provider.Text](t, s), next[provider.Text](t, s)
	if first.ID != more.ID || last.ID != end.ID || first.ID == last.ID {
		t.Errorf("the messages are %q, %q, then a step, %q, %q", first.ID, more.ID, last.ID, end.ID)
	}
	next[provider.TurnEnded](t, s)
	exited(t, s)
}

func TestPermission(t *testing.T) {
	for _, scenario := range []string{"allow", "deny", "incomplete", "session", "crash", "cancel", "duplicate"} {
		t.Run(scenario, func(t *testing.T) {
			s := turn(t, scenario)
			a := next[provider.Approval](t, s)
			if a.OnlyNo != (scenario == "incomplete") || a.Session != "" || !a.OnlyNo && a.Subject != "echo a\u200bb\ntrue" {
				t.Fatal(a)
			}
			switch scenario {
			case "cancel", "duplicate", "crash":
				if scenario == "cancel" {
					if err := s.Interrupt(); err != nil {
						t.Fatal(err)
					}
				}
				if c := next[provider.Closed](t, s); c.ID != a.ID {
					t.Fatal(c)
				}
				if scenario != "crash" {
					next[provider.Notice](t, s)
				}
			default:
				d := provider.Allow
				if scenario == "deny" {
					d = provider.Deny
				}
				if scenario == "session" {
					d = provider.AllowSession
				}
				if err := s.Approve(a.ID, d); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.Approve(a.ID, provider.Allow); !errors.Is(err, provider.ErrStale) {
				t.Fatal(err)
			}
			end := next[provider.TurnEnded](t, s)
			if end.Interrupted != (scenario == "cancel") || (end.Err != "") != (scenario == "crash") {
				t.Fatal(end)
			}
			exited(t, s)
		})
	}
}

func TestUnknown(t *testing.T) {
	s := turn(t, "unknown")
	if n := next[provider.Notice](t, s); !strings.Contains(n.Text, "fs/read_text_file") {
		t.Fatal(n)
	}
	if end := next[provider.TurnEnded](t, s); end.Err == "" {
		t.Fatal("refusal lost")
	}
	exited(t, s)
}

func TestStart(t *testing.T) {
	for _, scenario := range []string{"model", "auth", "bad-id", "version", "v2", "resume", "lost"} {
		t.Run(scenario, func(t *testing.T) {
			s := start(t, scenario)
			switch scenario {
			case "auth":
				next[provider.SignedOut](t, s)
			case "version", "v2", "bad-id":
				if n := next[provider.Notice](t, s); !n.Bad || s.ID() != "" {
					t.Fatal(n)
				}
			case "model":
				if e := next[provider.ModelChanged](t, s); e.Model != "large" || e.Refused != "" {
					t.Fatal(e)
				}
				next[provider.Ready](t, s)
				if err := s.SetModel("absent"); err != nil {
					t.Fatal(err)
				}
				if e := next[provider.ModelChanged](t, s); e.Model != "large" || e.Refused != "unavailable" {
					t.Fatal(e)
				}
			default:
				if scenario == "lost" {
					next[provider.Notice](t, s)
				}
				next[provider.Ready](t, s)
				if (s.ID() == "old") != (scenario == "resume") {
					t.Fatal(s.ID())
				}
			}
			exited(t, s)
		})
	}
}

func TestUnsupportedOptions(t *testing.T) {
	for _, o := range []provider.Options{{Mode: provider.Auto}, {Servers: []mcp.Server{{}}}, {Resume: "-bad"}, {Env: []string{"OPENCODE_CONFIG_CONTENT={}"}}} {
		if s, err := OpenCode(o); err == nil {
			s.Close()
			t.Fatalf("accepted %#v", o)
		}
	}
}

func TestCommandNeedsCompleteInput(t *testing.T) {
	for _, input := range []string{
		`{}`, `null`, `{"command":""}`, `{"command":42}`,
		`{"command":"one","command":"two"}`,
		`{"command":"one","cwd":"/elsewhere"}`,
	} {
		if cmd, ok := command(tool{Kind: "execute", RawInput: json.RawMessage(input)}); ok {
			t.Errorf("offered yes for %s as %q", input, cmd)
		}
	}
}

func TestHelper(t *testing.T) {
	t.Run("servers", func(t *testing.T) { s := start(t, "servers"); next[provider.Ready](t, s); exited(t, s) })
	t.Run("write", func(t *testing.T) {
		s := turn(t, "write")
		a := next[provider.Approval](t, s)
		if a.OnlyNo || !strings.Contains(a.Subject, "notes.txt") || !strings.Contains(a.Subject, "hello") {
			t.Fatal(a)
		}
		if err := s.Approve(a.ID, provider.Allow); err != nil {
			t.Fatal(err)
		}
		next[provider.TurnEnded](t, s)
		exited(t, s)
	})
	for _, env := range [][]string{{"OPENCODE_CONFIG_DIR=/tmp"}, {}} {
		o := provider.Options{Command: "/bin/false", Env: env}
		if len(env) == 0 {
			o.Mode = "read-only"
		}
		if session, err := OpenCode(o); err == nil {
			session.Close()
			t.Error("accepted unsafe launch")
		}
	}

}

func TestChildrenEndWithSession(t *testing.T) {
	if runtime.GOOS != "linux" {
		return
	} // Inspect the child via procfs.
	for _, scenario := range []string{"close-child", "crash-child"} {
		t.Run(scenario, func(t *testing.T) {
			s := start(t, scenario)
			next[provider.Ready](t, s)
			path := "/proc/" + s.ID() + "/stat"
			if scenario == "close-child" {
				if _, err := os.Stat(path); err != nil {
					t.Fatal(err)
				}
				s.Close()
			} else if next[provider.Exited](t, s).Err == "" {
				t.Fatal("lost crash")
			}
			data, err := os.ReadFile(path)
			if !os.IsNotExist(err) && (err != nil || !strings.Contains(string(data), ") Z ")) {
				t.Fatalf("child still running or unreadable: %s %v", s.ID(), err)
			}
		})
	}
}

func TestOpenCodeInput(t *testing.T) {
	for input, want := range map[string]bool{
		`{"filePath":"x","oldString":"a","newString":"b","replaceAll":true}`:       true,
		`{"command":"pwd","workdir":"/project","timeout":1000,"background":false}`: true,
		`{"command":"pwd","description":"location","cwd":"/project"}`:              true,
		`{"command":"pwd","description":"location","cwd":"/elsewhere"}`:            false,
		`{"path":"file","oldString":"line","newString":""}`:                        true,
		`{"path":"file","path":"other","content":""}`:                              false,
	} {
		kind := "edit"
		if strings.Contains(input, "command") {
			kind = "execute"
		}
		if completeInput(tool{Kind: kind, RawInput: json.RawMessage(input)}, "/project") != want {
			t.Error(input)
		}
	}
}

func TestOutside(t *testing.T) {
	s := turn(t, "outside")
	a := next[provider.Approval](t, s)
	if a.OnlyNo || !strings.Contains(a.Question, "outside") || !strings.Contains(a.Diff, "new") {
		t.Error(a)
	}
	if err := s.Approve(a.ID, provider.AllowSession); err != nil {
		t.Fatal(err)
	}
	next[provider.TurnEnded](t, s)
	exited(t, s)
}
func TestFlood(t *testing.T) {
	s := turn(t, "flood")
	until := time.Now().Add(time.Second)
	for len(s.Events()) < 256 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	done := make(chan error, 1)
	go func() {
		if err := s.SetMode(provider.Ask); err != nil {
			done <- err
			return
		}
		done <- s.Interrupt()
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("reader locked")
	}
	for i := 0; i < 256; i++ {
		next[provider.Text](t, s)
	}
	for {
		select {
		case e, ok := <-s.Events():
			if !ok {
				t.Fatal("missing end")
			}
			if end, ok := e.(provider.TurnEnded); ok {
				if !end.Interrupted {
					t.Fatal(end)
				}
				return
			}
		case <-time.After(5 * time.Second):
			t.Fatal("cancel ignored")
		}
	}
}

func TestPeerLimits(t *testing.T) {
	for _, scenario := range []string{"tools", "questions", "ambiguous", "switch"} {
		t.Run(scenario, func(t *testing.T) {
			s := turn(t, scenario)
			deadline := time.After(5 * time.Second)
			for {
				select {
				case e, ok := <-s.Events():
					if !ok {
						t.Fatal("missing end")
					}
					switch v := e.(type) {
					case provider.Approval:
						if scenario == "ambiguous" {
							t.Fatal(v)
						}
					case provider.TurnEnded:
						if (v.Err == "") != (scenario == "ambiguous") {
							t.Fatal(v)
						}
						return
					}
				case <-deadline:
					t.Fatal("peer not stopped")
				}
			}
		})
	}
}

// quick makes a turn that says nothing end soon.
func quick(t *testing.T) {
	before := quietIn
	quietIn = 400 * time.Millisecond
	t.Cleanup(func() { quietIn = before })
}

// The time for a turn does not run while the person thinks about a question.
func TestQuestionWaits(t *testing.T) {
	quick(t)
	s := turn(t, "allow")
	a := next[provider.Approval](t, s)
	select {
	case e := <-s.Events():
		t.Fatalf("while the question was open: %#v", e)
	case <-time.After(3 * quietIn):
	}
	if err := s.Approve(a.ID, provider.Allow); err != nil {
		t.Fatal(err)
	}
	if end := next[provider.TurnEnded](t, s); end.Err != "" {
		t.Fatal(end)
	}
	exited(t, s)
}

// Once the answer is there, it runs again.
func TestNoReplyAfterAnswer(t *testing.T) {
	quick(t)
	s := turn(t, "stuck")
	if err := s.Approve(next[provider.Approval](t, s).ID, provider.Allow); err != nil {
		t.Fatal(err)
	}
	if end := next[provider.TurnEnded](t, s); end.Err == "" {
		t.Fatal(end)
	}
}

// A long turn goes on for as long as the tool does something.
func TestLongTurn(t *testing.T) {
	quick(t)
	s := turn(t, "busy")
	for range 12 {
		next[provider.Text](t, s)
	}
	if end := next[provider.TurnEnded](t, s); end.Err != "" {
		t.Fatal(end)
	}
	exited(t, s)
}

// A stop that comes while the copy is looked at stops the turn that follows.
func TestStopWhileLooking(t *testing.T) {
	s := start(t, "flood").(*session)
	next[provider.Ready](t, s)
	looks, on := make(chan bool), make(chan bool)
	s.look = func() error { close(looks); <-on; return nil }
	sent, stopped := make(chan error, 1), make(chan error, 1)
	go func() { sent <- s.Send("hello", "notes") }()
	<-looks
	go func() { stopped <- s.Interrupt() }()
	select {
	case <-stopped:
		t.Error("the stop is gone before there is a turn")
	case <-time.After(100 * time.Millisecond):
	}
	close(on)
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	if !t.Failed() {
		if err := <-stopped; err != nil {
			t.Fatal(err)
		}
	}
}

func TestNoReply(t *testing.T) {
	s := turn(t, "silent").(*session)
	s.mu.Lock()
	if s.timer == nil {
		s.mu.Unlock()
		t.Fatal("no prompt deadline")
	}
	s.arm(time.Millisecond)
	s.mu.Unlock()
	if end := next[provider.TurnEnded](t, s); end.Err == "" {
		t.Fatal(end)
	}
	if e := next[provider.Exited](t, s); e.Err == "" {
		t.Fatal(e)
	}
}

// thinkPeer offers a level of thinking, or none, and checks what a helper that
// wants "high" is told. A wrong value makes the peer fail, and so the test.
func thinkPeer(scenario string, newSession object, sid string, read func(string) object, result func(any, object), send func(object), models []object) {
	levels := func(current string, options ...object) object {
		return object{"category": "thought_level", "id": "effort", "type": "select", "currentValue": current, "options": options}
	}
	plain := levels("medium", object{"name": "Low", "value": "low"}, object{"name": "Medium", "value": "medium"}, object{"name": "High", "value": "high"})
	named := levels("t1", object{"name": "Low", "value": "t1"}, object{"name": "Medium", "value": "t2"})
	switch scenario {
	case "think-none":
		result(newSession["id"], object{"sessionId": sid, "configOptions": models})
		return
	case "think-above":
		result(newSession["id"], object{"sessionId": sid, "configOptions": append(models, levels("max", object{"name": "Max", "value": "max"}))})
		return
	case "think-already":
		result(newSession["id"], object{"sessionId": sid, "configOptions": append(models, levels("high", plain["options"].([]object)...))})
		return
	}
	want, offered := "high", plain
	if scenario == "think-named" {
		want, offered = "t2", named
	}
	result(newSession["id"], object{"sessionId": sid, "configOptions": append(models, offered)})
	change := read("session/set_config_option")
	opts := change["params"].(object)
	if opts["configId"] != "effort" || opts["value"] != want || opts["sessionId"] != sid {
		panic("told " + fmt.Sprint(opts))
	}
	if scenario == "think-refused" {
		send(object{"id": change["id"], "error": object{"code": -32602, "message": "not now"}})
		return
	}
	offered["currentValue"] = want
	result(change["id"], object{"configOptions": append(models, offered)})
}

// A helper is told how much to think where the tool offers a choice, at the
// level that comes closest without going above. The model stays as it was, and
// a tool without the choice still starts.
func TestThinkingLevel(t *testing.T) {
	for _, tc := range []struct {
		scenario, notice string
	}{
		{"think", ""},
		{"think-named", ""},
		{"think-already", ""},
		{"think-none", "offers no choice"},
		{"think-above", "at or below high"},
		{"think-refused", "not now"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			s := start(t, tc.scenario)
			if tc.notice != "" {
				if n := next[provider.Notice](t, s); n.Bad || !strings.Contains(n.Text, tc.notice) {
					t.Fatalf("%+v", n)
				}
			}
			if r := next[provider.Ready](t, s); r.Model != "small" || len(r.Models) != 2 {
				t.Fatalf("%+v", r)
			}
			exited(t, s)
		})
	}
}
