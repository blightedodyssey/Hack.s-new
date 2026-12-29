package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// asked is a line of a prompt that tells the models of this test which tool to
// use, and with what.
var asked = regexp.MustCompile(`(?m)^USE (\S+) (\{.*\})\r?$`)

// put is the same for later: the model only talks about it, until Border-line
// sends that answer back.
var put = regexp.MustCompile(`(?m)^LATER (\S+) (\{.*\})\r?$`)

// models plays the servers of Anthropic and OpenAI for the real tools. After a
// tool was used, or without a line that asks for one, the answer is what the
// model heard last.
func models(w http.ResponseWriter, r *http.Request) {
	type part struct {
		Type    string          `json:"type"`
		Text    string          `json:"text"`
		Content json.RawMessage `json:"content"`
		Output  json.RawMessage `json:"output"`
	}
	var body struct {
		Tools    []json.RawMessage `json:"tools"`
		Messages []part            `json:"messages"` // Anthropic
		Input    []part            `json:"input"`    // OpenAI
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	var heard, tool, args string
	var later []string
	hear := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || strings.HasPrefix(s, "<") || strings.HasPrefix(s, "# Environment") {
			return // the tool added this by itself
		}
		switch s {
		case "Begin with this task.", "Go on with your task as this message says.", "That is all from Border-line. Go on with your work.":
			return // Border-line ends with this what others wrote, so the task stands before it
		}
		heard, tool, args = s, "", ""
		if m := asked.FindStringSubmatch(s); m != nil {
			tool, args = m[1], m[2]
		}
		if m := put.FindStringSubmatch(s); m != nil {
			later = m
		} else if later != nil && strings.Contains(s, "Do now what you announced") {
			tool, args = later[1], later[2]
		}
	}
	words := func(raw json.RawMessage) string {
		var s string
		var parts []part
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
		_ = json.Unmarshal(raw, &parts)
		for _, p := range parts {
			s += p.Text
		}
		return s
	}
	for _, in := range append(body.Messages, body.Input...) {
		var parts []part
		switch {
		case strings.HasSuffix(in.Type, "_output"):
			hear("It said: " + words(in.Output))
		case json.Unmarshal(in.Content, &parts) == nil:
			for _, p := range parts {
				if p.Type == "tool_result" {
					hear("It said: " + words(p.Content))
				} else {
					hear(p.Text)
				}
			}
		default:
			hear(words(in.Content))
		}
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(kind string, v map[string]any) {
		v["type"] = kind
		b, _ := json.Marshal(v)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, b)
	}
	id := fmt.Sprint(len(heard), "-", len(body.Messages)+len(body.Input))
	switch {
	case strings.HasSuffix(r.URL.Path, "/responses"):
		item := map[string]any{"type": "message", "role": "assistant", "id": "msg-" + id, "content": []any{map[string]any{"type": "output_text", "text": heard}}}
		if tool != "" {
			item = map[string]any{"type": "function_call", "call_id": "call-" + id, "name": tool, "arguments": args}
			if space, name, ok := strings.Cut(tool, "/"); ok {
				item["namespace"], item["name"] = space, name
			}
		}
		send("response.created", map[string]any{"response": map[string]any{"id": id}})
		send("response.output_item.done", map[string]any{"output_index": 0, "item": item})
		send("response.completed", map[string]any{"response": map[string]any{"id": id, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}}})
	case strings.HasSuffix(r.URL.Path, "/messages") && body.Tools != nil:
		block, delta, stop := map[string]any{"type": "text", "text": ""}, map[string]any{"type": "text_delta", "text": heard}, "end_turn"
		if tool != "" {
			block = map[string]any{"type": "tool_use", "id": "toolu_" + id, "name": tool, "input": map[string]any{}}
			delta, stop = map[string]any{"type": "input_json_delta", "partial_json": args}, "tool_use"
		}
		use := map[string]any{"input_tokens": 1, "output_tokens": 1}
		send("message_start", map[string]any{"message": map[string]any{"id": "msg_" + id, "type": "message", "role": "assistant", "model": "m", "content": []any{}, "usage": use}})
		send("content_block_start", map[string]any{"index": 0, "content_block": block})
		send("content_block_delta", map[string]any{"index": 0, "delta": delta})
		send("content_block_stop", map[string]any{"index": 0})
		send("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop}, "usage": use})
		send("message_stop", map[string]any{})
	default:
		_, _ = io.WriteString(w, `{"models":[],"data":[]}`)
	}
}

// realTools is a project in which the real Claude Code and Codex run, with
// models that are played here. It needs no account, and no prompt leaves this
// computer. See internal/agents/real_test.go for BORDERLINE_REAL_TOOLS.
func realTools(t *testing.T) *world {
	t.Helper()
	dir := os.Getenv("BORDERLINE_REAL_TOOLS")
	if dir == "" {
		t.Skip("set BORDERLINE_REAL_TOOLS to test against the real tools")
	}
	server := httptest.NewServer(http.HandlerFunc(models))
	t.Cleanup(server.Close)
	bin := t.TempDir()
	w := newWorld(t).project()
	w.env = append(w.env, "PATH="+bin+":"+os.Getenv("PATH"))
	for name, set := range map[string]string{
		"claude": "ANTHROPIC_BASE_URL=" + server.URL + " ANTHROPIC_API_KEY=made-up-for-a-test IS_SANDBOX=1 CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_AUTOUPDATER=1",
		"codex":  "CODEX_HOME='" + w.home + "/.codex'",
	} {
		path := filepath.Join(dir, name)
		if dir == "PATH" {
			path = name
		}
		path, err := exec.LookPath(path)
		if err != nil {
			t.Skip(name + " is not installed")
		}
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexport "+set+"\nexec '"+path+"' \"$@\"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.put(filepath.Join(w.home, ".claude.json"), `{"hasCompletedOnboarding":true}`)
	w.put(filepath.Join(w.home, ".codex", "config.toml"), `model = "gpt-5.5"
model_provider = "test"
[model_providers.test]
name = "test"
base_url = "`+server.URL+`/v1"
wire_api = "responses"
[analytics]
enabled = false
[features]
plugins = false
`)
	return w
}

// use has a model use a tool, and later does so once Border-line sends back that
// the model only announced it.
func use(tool string, args any) string {
	b, _ := json.Marshal(args)
	return "USE " + tool + " " + string(b)
}

func later(use string) string {
	return "I'll start a thread now.\n" + strings.Replace(use, "USE", "LATER", 1)
}

func thread(title, model, task string) map[string]any {
	return map[string]any{"threads": []any{map[string]any{"title": title, "task": task, "model": model}}}
}

func TestRealOrchestrator(t *testing.T) {
	w := realTools(t)
	s := w.open(200, 58, "orchestrator")
	s.wait("Orchestrator ›")

	// Claude plans, and Codex works. The first answer only announces that, so
	// Border-line sends it back.
	s.say(later(use("mcp__borderline__start_threads", thread("Make a file", "codex",
		use("exec_command", map[string]any{"cmd": "echo made > made.txt", "sandbox_permissions": "require_escalated", "justification": "To test"})))))
	s.wait("Border-line sent this back:")
	s.wait("Start 1 thread?", "1. Make a file", "Codex, its default model")
	s.answer("y")
	s.wait("t1 needs you")
	s.leader("g")
	s.wait("Codex t1 ›", "echo made > made.txt")
	s.answer("y")
	s.wait("t1 “Make a file” is done", "done · 1 file")

	// Codex starts a thread too, and Claude works.
	s.leader("2")
	s.wait("Codex ›")
	s.say(use("borderline/start_threads", thread("Write a file", "claude", use("Write", map[string]any{"file_path": "written.txt", "content": "written\n"}))))
	s.wait("Start 1 thread?", "1. Write a file")
	s.answer("y")
	s.wait("t2 needs you")
	s.leader("g")
	s.wait("Claude Code t2 ›", "written.txt")
	s.answer("y")
	s.wait("t2 “Write a file” is done")
	for _, name := range []string{"made.txt", "written.txt"} {
		if _, err := os.Stat(filepath.Join(w.app, name)); err == nil {
			t.Errorf("%s is in the project before the person put it there", name)
		}
	}
	s.leader("0")
	s.wait("Orchestrator ›")
	s.say(use("mcp__borderline__read_thread", map[string]any{"thread": "t1"}))
	s.wait("It said: t1 “Make a file”")
	s.quit()
	w.noneLeft()

	s = w.run(200, 58, "resume")
	s.wait("t1 Make a file", "t2 Write a file", "Orchestrator ›")
	s.say(use("mcp__borderline__message_thread", map[string]any{"thread": "t1", "text": "Say plugh."}))
	// In the prompt, the tool's line, the report, and what it then says itself.
	until(t, "the answer to the report", func() bool { return strings.Count(s.Text(), "plugh") >= 4 })
	s.quit()
	w.noneLeft()
}

// Codex can be the orchestrator too, and hands work to both.
func TestRealOrchestratorOnCodex(t *testing.T) {
	w := realTools(t).config("orchestrator = \"codex\"\n")
	s := w.open(200, 58, "orchestrator")
	s.wait("Orchestrator ›")
	s.say(later(use("borderline/start_threads", map[string]any{"threads": []any{
		map[string]any{"title": "Say one", "model": "claude", "task": "The first says xyzzy."},
		map[string]any{"title": "Say two", "model": "codex", "task": "The second says plugh."},
	}})))
	s.wait("Border-line sent this back:")
	s.wait("Start 2 threads?", "1. Say one", "2. Say two")
	s.answer("y")
	// One report comes after the other, and the first can be out of sight by then.
	seen := map[string]bool{}
	until(t, "both reports", func() bool {
		for _, report := range []string{"t1 “Say one” is done", "t2 “Say two” is done"} {
			if strings.Contains(s.Text(), report) {
				seen[report] = true
			}
		}
		return len(seen) == 2
	})
	s.quit()
	w.noneLeft()
}

// The lead goes from Claude to Codex and back with the real tools. Each of
// them hears what the other one did, and the first one still has its own
// conversation.
func TestRealAnotherOrchestrator(t *testing.T) {
	w := realTools(t)
	s := w.open(200, 58, "orchestrator")
	s.wait("Orchestrator ›")
	s.say("Remember grault.")
	until(t, "the answer", func() bool { return strings.Count(s.Text(), "Remember grault.") == 2 })
	lead := func(who string) {
		t.Helper()
		s.Press("alt+m")
		s.wait("Who leads, and on which model?")
		s.Type(who)
		s.settled()
		s.Press("enter")
		s.gone("Who leads, and on which model?")
		s.wait(who + " leads from here.")
	}
	lead("Codex")
	s.say(use("borderline/start_threads", thread("Say one", "claude", "The first says xyzzy.")))
	s.wait("Start 1 thread?", "1. Say one")
	s.answer("y")
	s.wait("t1 “Say one” is done")
	lead("Claude Code")
	s.say(use("mcp__borderline__start_threads", thread("Say two", "codex", "The second says plugh.")))
	s.wait("Start 1 thread?", "1. Say two")
	s.answer("y")
	s.wait("t2 “Say two” is done")
	s.quit()
	w.noneLeft()
}
