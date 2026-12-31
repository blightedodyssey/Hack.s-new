package fake

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// agyACP plays "agy acp". The real one asked before it wrote when it was tried,
// but nothing makes it. So this one changes files without asking, which is what
// the copy and the lock are for:
// "write NAME" writes one and "edit" adds a line to notes.txt. "run ..." and
// "tool" ask first, "slow" works until it is stopped, "leave NAME" does too and
// "serve NAME" ends its turn, both leaving a command running that holds the lock
// of that file, "signout" says that the account is signed out, and anything else
// is repeated with the model in use.
//
// It runs inside the lock, so it keeps what was said where it may write, in
// Antigravity's own folder, and notes nothing in FAKE_LOG.
func agyACP() int {
	var (
		o                out
		model            = "gemini-default"
		turns            []string
		turn             int
		waiting, command string
		prompt           json.RawMessage
	)
	home, _ := os.UserHomeDir()
	kept := filepath.Join(home, ".gemini", "antigravity-cli", "stand-in.json")
	const session = "agy-session"
	reply := func(id json.RawMessage, result obj) { o.send(obj{"jsonrpc": "2.0", "id": id, "result": result}) }
	update := func(u obj) {
		o.send(obj{"jsonrpc": "2.0", "method": "session/update", "params": obj{"sessionId": session, "update": u}})
	}
	say := func(text string) {
		for _, w := range words(text) {
			update(obj{"sessionUpdate": "agent_message_chunk", "messageId": fmt.Sprint("m", turn), "content": obj{"type": "text", "text": w}})
			pause()
		}
	}
	end := func(why string) {
		update(obj{"sessionUpdate": "usage_update", "used": 10 * turn, "size": 100})
		reply(prompt, obj{"stopReason": why})
		prompt, waiting = nil, ""
	}
	// writes changes a file without a question.
	writes := func(name, old, new string) {
		id := fmt.Sprint("edit", turn)
		update(obj{"sessionUpdate": "tool_call", "toolCallId": id, "kind": "edit", "title": "Edit " + name, "status": "pending"})
		status := "completed"
		if err := os.WriteFile(name, []byte(new+"\n"), 0o644); err != nil {
			status = "failed"
		}
		update(obj{"sessionUpdate": "tool_call_update", "toolCallId": id, "status": status,
			"content": []obj{{"type": "diff", "path": name, "oldText": old, "newText": new}}})
		say("Changed " + name + ".")
	}
	// ask asks as agy 1.6.6 does: by the name of the tool, with its fields as
	// the model wrote them, and the same two options every time.
	ask := func(name, kind, title string, input obj) {
		waiting = fmt.Sprint("ask", turn)
		update(obj{"sessionUpdate": "tool_call", "toolCallId": waiting, "name": name, "kind": kind, "title": title, "status": "pending"})
		o.send(obj{"jsonrpc": "2.0", "id": waiting, "method": "session/request_permission", "params": obj{
			"sessionId": session,
			"toolCall":  obj{"toolCallId": waiting, "name": name, "kind": kind, "title": title, "status": "pending", "rawInput": input},
			"options":   []obj{{"kind": "allow_once", "optionId": "allow", "name": "Allow"}, {"kind": "reject_once", "optionId": "deny", "name": "Deny"}},
		}})
	}
	open := func(id json.RawMessage) {
		reply(id, obj{"sessionId": session, "models": obj{"currentModelId": model, "availableModels": []obj{
			{"modelId": "gemini-default", "name": "Gemini (default)"}, {"modelId": "gemini-other", "name": "Gemini (other)"},
		}}})
	}
	lines("agy", func(line json.RawMessage) {
		var m struct {
			ID     json.RawMessage
			Method string
			Params struct {
				ModelID string
				Prompt  []any
			}
			Result struct{ Outcome struct{ OptionID string } }
		}
		if json.Unmarshal(line, &m) != nil {
			return
		}
		switch m.Method {
		case "initialize":
			reply(m.ID, obj{"protocolVersion": 1, "agentCapabilities": obj{"loadSession": true}})
		case "session/new":
			open(m.ID)
		case "session/load":
			b, _ := os.ReadFile(kept)
			_ = json.Unmarshal(b, &turns)
			// The real one sends all of it again, and forgets the model.
			for _, t := range turns {
				update(obj{"sessionUpdate": "user_message_chunk", "content": obj{"type": "text", "text": t}})
				update(obj{"sessionUpdate": "agent_message_chunk", "content": obj{"type": "text", "text": "You said: " + t}})
			}
			open(m.ID)
		case "session/set_model":
			model = m.Params.ModelID
			reply(m.ID, obj{})
		case "session/cancel":
			if prompt != nil {
				end("cancelled")
			}
		case "session/prompt":
			prompt, turn = m.ID, turn+1
			p := together(m.Params.Prompt)
			turns = append(turns, p)
			b, _ := json.Marshal(turns)
			_ = os.WriteFile(kept, b, 0o600)
			first, rest, _ := strings.Cut(p, " ")
			switch first {
			case "write":
				writes(rest, "", "Written by Antigravity")
				end("end_turn")
			case "edit":
				old, new := edited("Antigravity")
				writes("notes.txt", old, new)
				end("end_turn")
			case "run":
				command = rest
				ask("run_command", "execute", rest, obj{"CommandLine": rest, "WaitMsBeforeAsync": 5000, "toolSummary": "Run what you asked for"})
			case "tool":
				command = "the tool"
				ask("call_mcp_tool", "execute", "MCP Tool find", obj{"ServerName": "notes", "ToolName": "find", "Arguments": obj{"word": "hello"}})
			case "slow":
				say("Working on it. ")
			case "leave": // as slow, with a command that a stop does not end
				leaveRunning(rest)
				say("Working on it. ")
			case "serve": // a command that goes on after the turn
				leaveRunning(rest)
				say("Left it running.")
				end("end_turn")
			case "signout":
				o.send(obj{"jsonrpc": "2.0", "id": m.ID, "error": obj{"code": -32000, "message": "Sign in first"}})
			default:
				say("You said: " + p + " (model " + model + ")")
				end("end_turn")
			}
		case "":
			if waiting == "" {
				return
			}
			status, said := "completed", "Ran "+command+"."
			if m.Result.Outcome.OptionID != "allow" {
				status, said = "failed", "Did not run "+command+"."
			}
			update(obj{"sessionUpdate": "tool_call_update", "toolCallId": waiting, "status": status})
			say(said)
			end("end_turn")
		}
	})
	return 0
}

// leaveRunning starts a command in a session of its own that holds the lock of
// this file for a minute.
func leaveRunning(name string) {
	c := exec.Command("/usr/bin/flock", "-x", name, "/usr/bin/sleep", "60")
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err == nil {
		go func() { _ = c.Wait() }()
	}
}
