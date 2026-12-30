package acp

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// signedIn is a home folder with a made-up sign-in file.
func signedIn(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "antigravity-oauth-token"), []byte("made up"), 0600); err != nil {
		t.Fatal(err)
	}
	return home
}

func agyPeer(init object, read func(string) object, send func(object)) {
	check := func(ok bool) {
		if !ok {
			panic("unexpected Antigravity exchange")
		}
	}
	write := func(file string) { check(os.WriteFile(file, []byte("started"), 0600) == nil) }
	// Even before the first prompt, project servers start on their own.
	if _, err := os.Stat(".agents/mcp_config.json"); err == nil {
		write("server")
	}
	reply := func(q, data object) { send(object{"id": q["id"], "result": data}) }
	reply(init, object{"protocolVersion": 1, "agentInfo": object{"version": "0.9"}, "agentCapabilities": object{"loadSession": true}})
	open := read("")
	p := open["params"].(object)
	cwd, _ := os.Getwd()
	check(cwd == p["cwd"] && cwd == os.Getenv("COPY"))
	sid := "fresh"
	if open["method"] == "session/load" {
		sid = "saved"
		check(p["sessionId"] == sid)
		for _, kind := range []string{"user_message_chunk", "agent_message_chunk", "tool_call"} {
			send(object{"method": "session/update", "params": object{"sessionId": sid, "update": object{"sessionUpdate": kind, "toolCallId": "old", "content": object{"type": "text", "text": "history"}}}})
		}
	} else {
		check(open["method"] == "session/new")
	}
	reply(open, object{"sessionId": sid, "models": object{"currentModelId": "default", "availableModels": []object{{"modelId": "default"}, {"modelId": "chosen"}}}})
	if sid == "saved" {
		set := read("session/set_model")
		check(set["params"].(object)["modelId"] == "chosen" && set["params"].(object)["sessionId"] == sid)
		if os.Getenv("FAIL_MODEL") == "1" {
			send(object{"id": set["id"], "error": object{"code": -32000, "message": "sign in"}})
			buf := make([]byte, 1)
			os.Stdin.Read(buf)
			return
		}
		reply(set, object{})
	}
	prompt := read("session/prompt")
	write("unasked")
	check(os.WriteFile("link-out", []byte("outside"), 0600) != nil)
	send(object{"id": "edit", "method": "session/request_permission", "params": object{"sessionId": sid, "toolCall": object{"kind": "edit", "toolCallId": "link", "rawInput": object{"path": "link-out", "content": "new"}}, "options": []object{{"kind": "allow_once", "optionId": "yes"}}}})
	check(read("")["result"].(object)["outcome"].(object)["outcome"] == "cancelled")
	for i, kind := range []string{"execute", "execute", "mcp", "mcp"} {
		id := strconv.Itoa(i)
		raw := object{"command": "pwd"}
		if kind == "mcp" {
			raw = object{"server": "notes", "tool": "find", "arguments": object{"word": "hello"}}
		}
		send(object{"id": id, "method": "session/request_permission", "params": object{"sessionId": sid, "toolCall": object{"kind": kind, "toolCallId": id, "rawInput": raw}, "options": []object{{"kind": "allow_once", "optionId": "once"}, {"kind": "reject_once", "optionId": "deny"}}}})
		a := read("")
		check(a["id"] == id && a["result"].(object)["outcome"].(object)["optionId"] == []string{"once", "deny"}[i%2])
	}
	// A key that is there twice can be read either way, so the answer stays no.
	for i, raw := range []string{
		`{"server":"notes","tool":"find","arguments":{"word":"hello","word":"bye"}}`,
		`{"server":"notes","Server":"other","tool":"find","arguments":{}}`,
	} {
		id := "twice-" + strconv.Itoa(i)
		send(object{"id": id, "method": "session/request_permission", "params": object{"sessionId": sid, "toolCall": object{"kind": "mcp", "toolCallId": id, "rawInput": json.RawMessage(raw)}, "options": []object{{"kind": "allow_once", "optionId": "once"}, {"kind": "reject_once", "optionId": "deny"}}}})
		a := read("")
		check(a["id"] == id && a["result"].(object)["outcome"].(object)["optionId"] == "deny")
	}
	reply(prompt, object{"stopReason": "end_turn"})
}

func TestAntigravity(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	git := func(args ...string) string {
		c := exec.Command("git", args...)
		c.Dir = root
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "start", "--allow-empty")
	tree, err := worktree.Planned(root, git("rev-parse", "HEAD"), data, "session", "agy").Create()
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	home := signedIn(t)
	o := provider.Options{Command: exe, Dir: tree.Path, Env: []string{"ACP_TEST=agy", "GORACE=atexit_sleep_ms=0", "COPY=" + tree.Path, "HOME=" + home}}
	alsoPass(t, "ACP_TEST", "GORACE", "COPY", "FAIL_MODEL")
	outside := filepath.Join(root, "original")
	if err := os.Symlink(outside, filepath.Join(tree.Path, "link-out")); err != nil {
		t.Fatal(err)
	}
	var approved []toolfiles.File
	refuse := func(o provider.Options, why string) {
		t.Helper()
		s, err := Antigravity(o, tree, data, approved)
		if err == nil {
			s.Close()
			t.Fatal("started despite " + why)
		}
		if !strings.Contains(err.Error(), why) {
			t.Fatal(err)
		}
	}
	bad := o
	bad.Dir = root
	refuse(bad, "copy")
	bad.Dir = data
	refuse(bad, "copy")
	original := tree
	tree.Path = root
	bad.Dir = root
	refuse(bad, "copy")
	tree = original
	bad = o
	bad.Mode = "read-only"
	refuse(bad, "read-only")
	bad.Mode = "plan"
	refuse(bad, "read-only")
	bad = o
	bad.Limited = true
	refuse(bad, "trusted")
	run := func(o provider.Options, consent []toolfiles.File, want string) {
		s, err := Antigravity(o, tree, data, consent)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if o.Resume != "" {
			if e := next[provider.ModelChanged](t, s); e.Model != want || e.Refused != "" {
				t.Fatal(e)
			}
		}
		if e := next[provider.Ready](t, s); e.Model != want {
			t.Fatal(e)
		}
		// What came after the start is looked at again before each message: a
		// link anywhere in the copy, and one more folder of the tool's own.
		for name, add := range map[string]func(string) error{
			"tools": func(at string) error { return os.Symlink(filepath.Join(home, ".gemini", "antigravity-cli"), at) },
			".gemini/config.json": func(at string) error {
				return os.WriteFile(at, []byte(`{"personal_customization_dir":"tools"}`), 0o600)
			},
		} {
			at := filepath.Join(tree.Path, name)
			if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o700), add(at)); err != nil {
				t.Fatal(err)
			}
			if err := s.Send("work", ""); err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "not started") {
				t.Fatalf("with %s it says: %v", name, err)
			}
			if err := os.Remove(at); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.Send("work", ""); err != nil {
			t.Fatal(err)
		}
		next[provider.TurnStarted](t, s)
		edit := next[provider.Approval](t, s)
		if !strings.Contains(edit.Question, "outside") || !strings.Contains(edit.Diff, "new") || edit.Warning != "Outside this agent's folder" {
			t.Fatal(edit)
		}
		if err := s.Approve(edit.ID, provider.Deny); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(outside); !os.IsNotExist(err) {
			t.Fatal("escaped copy")
		}
		for i, d := range []provider.Decision{provider.Allow, provider.Deny, provider.Allow, provider.AllowSession} {
			a := next[provider.Approval](t, s)
			if a.Session != "" || a.OnlyNo || !strings.Contains(a.Question, "Antigravity") || i >= 2 && !strings.Contains(a.Subject, "hello") {
				t.Fatal(a)
			}
			if err := s.Approve(a.ID, d); err != nil {
				t.Fatal(err)
			}
		}
		for range 2 {
			a := next[provider.Approval](t, s)
			if !a.OnlyNo {
				t.Fatal(a)
			}
			if err := s.Approve(a.ID, provider.Allow); err != nil {
				t.Fatal(err)
			}
		}
		if e := next[provider.TurnEnded](t, s); e.Err != "" {
			t.Fatal(e)
		}
		if _, err := os.Stat(filepath.Join(tree.Path, "unasked")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(root, "unasked")); !os.IsNotExist(err) {
			t.Fatal("original changed")
		}
	}
	run(o, nil, "default")
	dir := filepath.Join(tree.Path, ".agents")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	config := []byte(`{"mcpServers":{"notes":{}}}`)
	if err := os.WriteFile(filepath.Join(dir, "mcp_config.json"), config, 0600); err != nil {
		t.Fatal(err)
	}
	o.Resume = "saved"
	o.Model = "chosen"
	refuse(o, "mcp_config.json")
	yes := func(content []byte) []toolfiles.File {
		return []toolfiles.File{{Name: ".agents/mcp_config.json", Hash: toolfiles.Hash(content)}}
	}
	approved = yes([]byte("{}"))
	refuse(o, "mcp_config.json")
	if _, err := os.Stat(filepath.Join(tree.Path, "server")); !os.IsNotExist(err) {
		t.Fatal("server started")
	}
	run(o, yes(config), "chosen")
	o.Env = append(o.Env, "FAIL_MODEL=1")
	failed, err := Antigravity(o, tree, data, yes(config))
	if err != nil {
		t.Fatal(err)
	}
	defer failed.Close()
	if e := next[provider.ModelChanged](t, failed); e.Refused == "" {
		t.Fatal(e)
	}
	if e := next[provider.SignedOut](t, failed); !strings.Contains(e.Reason, "keyring") {
		t.Fatal(e.Reason)
	}
	exited(t, failed)
	if _, err := os.Stat(filepath.Join(tree.Path, "server")); err != nil {
		t.Fatal(err)
	}
}
