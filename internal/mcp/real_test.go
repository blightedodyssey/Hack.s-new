package mcp_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/mcp"
)

// These tests try with the real Pi, OpenCode and Hermes whether a shared server
// works in them, and whether it is ever used without a question. The model is a
// small one inside the test, so they need no account. See
// internal/agents/real_test.go for BORDERLINE_REAL_TOOLS. They were written with
// Pi 1.12.0, OpenCode 2.6.7 and Hermes 1.1.2.

type obj = map[string]any

// use is one tool call of the model.
type use struct {
	name string
	args obj
}

// model answers like a server for OpenAI's chat completions. It makes one call
// after the other and then ends the turn.
type model struct {
	*httptest.Server
	sync.Mutex
	will []use
	got  string // the last request
	n    int
}

func pretend(t *testing.T) *model {
	m := &model{}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			_ = json.NewEncoder(w).Encode(obj{"object": "list", "data": []obj{{"id": "pretend", "object": "model", "context_length": 200_000}}})
			return
		}
		b, _ := io.ReadAll(r.Body)
		var in struct {
			Stream bool              `json:"stream"`
			Tools  []json.RawMessage `json:"tools"`
		}
		_ = json.Unmarshal(b, &in)
		m.Lock()
		defer m.Unlock()
		m.n++
		message, why := obj{"role": "assistant", "content": "ok"}, "stop"
		if len(in.Tools) > 1 { // otherwise it only wants a title
			if m.got == "" {
				time.Sleep(3 * time.Second) // until the servers have started
			}
			m.got = string(b)
			if len(m.will) > 0 {
				u := m.will[0]
				m.will = m.will[1:]
				args, _ := json.Marshal(u.args)
				message, why = obj{"role": "assistant", "content": nil, "tool_calls": []obj{{"index": 0, "id": fmt.Sprint("call_", m.n), "type": "function", "function": obj{"name": u.name, "arguments": string(args)}}}}, "tool_calls"
			}
		}
		usage := obj{"prompt_tokens": 10, "completion_tokens": 1, "total_tokens": 11}
		if !in.Stream {
			_ = json.NewEncoder(w).Encode(obj{"id": "x", "object": "chat.completion", "created": 1, "model": "pretend", "choices": []obj{{"index": 0, "message": message, "finish_reason": why}}, "usage": usage})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, c := range []obj{{"index": 0, "delta": message, "finish_reason": nil}, {"index": 0, "delta": obj{}, "finish_reason": why}} {
			b, _ := json.Marshal(obj{"id": "x", "object": "chat.completion.chunk", "created": 1, "model": "pretend", "choices": []obj{c}, "usage": usage})
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(m.Close)
	return m
}

// place is a person with one real tool, a project, and a shared server that
// writes down what reaches it.
type place struct {
	t                      *testing.T
	tool                   string
	home, project, written string
	env                    []string
	list                   []mcp.Server
	model                  *model
}

func real(t *testing.T, name string) *place {
	t.Helper()
	dir := os.Getenv("BORDERLINE_REAL_TOOLS")
	if dir == "" {
		t.Skip("set BORDERLINE_REAL_TOOLS to test against the real tools")
	}
	tool := filepath.Join(dir, name)
	if dir == "PATH" {
		tool = name
	}
	if _, err := exec.LookPath(tool); err != nil {
		t.Skip(name + " is not installed")
	}
	stand := filepath.Join(faketest.Tools(t), "mcp-server") // built with the person's own folders
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	for _, v := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "HERMES_HOME"} {
		t.Setenv(v, "")
	}
	p := &place{t: t, tool: tool, home: home, project: filepath.Join(home, "project"), model: pretend(t)}
	p.env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.TempDir(), "LANG=C.UTF-8", "TERM=xterm-256color", "NOTES_KEY=from-outside"}
	p.write("project/README.md", "hello\n")
	if out, err := exec.Command("git", "init", "-q", p.project).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	// The name holds a dash, which some of the tools write as another sign.
	s := mcp.Server{Name: "no-tes", Command: stand, Env: map[string]string{"FAKE_NOTES": "notes"}, Pass: []string{"NOTES_KEY"}, Everywhere: true}
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	p.list, _ = mcp.List{s.Name: s}.For(p.project, p.env)
	if len(p.list) != 1 {
		t.Fatal(p.list)
	}
	// Without a folder in its name, this file shows where the server runs.
	p.written = filepath.Join(mcp.Folder(), "notes")
	return p
}

func (p *place) write(name, text string) {
	p.t.Helper()
	at := filepath.Join(p.home, name)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
		p.t.Fatal(err)
	}
}

// reached is what reached the server, once.
func (p *place) reached() string {
	b, _ := os.ReadFile(p.written)
	_ = os.Remove(p.written)
	return string(b)
}

// start begins the tool, and what it leaves running ends with the test.
func (p *place) start(env []string, args ...string) (*exec.Cmd, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(p.t.Context(), 90*time.Second)
	c := exec.CommandContext(ctx, p.tool, args...)
	c.Dir, c.Env = p.project, slices.Concat(p.env, env)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = time.Second
	return c, cancel
}

// once runs the tool where nobody can answer, with a model that will make
// these calls, and returns what the tool said.
func (p *place) once(will []use, env []string, args ...string) string {
	p.t.Helper()
	p.model.Lock()
	p.model.will, p.model.got = slices.Clone(will), ""
	p.model.Unlock()
	c, cancel := p.start(env, args...)
	defer cancel()
	out, err := c.CombinedOutput()
	if c.Process != nil {
		_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
	p.model.Lock()
	defer p.model.Unlock()
	if p.model.got == "" || len(p.model.will) > 0 {
		p.t.Fatalf("%v: the model could not make all its calls:\n%s", err, out)
	}
	return string(out)
}

const openAI = `{"model": "pretend/pretend", "providers": {"pretend": {"name": "P", "package": "@opencode/ai/providers/openai-compatible", "settings": {"baseURL": "%s/v1", "apiKey": "x"}, "models": {"pretend": {"name": "P", "limit": {"context": 200000, "output": 16000}}}}}%s}`

func TestRealOpenCode(t *testing.T) {
	p := real(t, "opencode")
	p.env = append(p.env, "OPENCODE_DISABLE_AUTOUPDATE=1", "OPENCODE_DISABLE_MODELS_FETCH=1")
	const all = `"permissions": [{"action": "*", "resource": "*", "effect": "allow"}]`
	settings := func(more string) {
		p.write(".config/opencode/opencode.json", fmt.Sprintf(openAI, p.model.URL, more))
	}
	settings("")
	p.write("project/AGENTS.md", "THE PROJECT'S RULE\n")
	p.write("project/.agents/skills/x/SKILL.md", "---\nname: x\ndescription: THE PROJECT'S SKILL\n---\nx\n")
	write := use{"execute", obj{"code": `return await tools["no-tes"].write_note({"text": "hello"})`}}
	env, err := mcp.OpenCode(p.list, p.project, p.env)
	if err != nil {
		t.Fatal(err)
	}
	run := func(u use, more ...string) string {
		t.Helper()
		args := slices.Concat([]string{"run"}, mcp.OpenCodeArgs(), []string{"-m", "pretend/pretend"}, more, []string{"hi"})
		return p.once([]use{u}, env, args...)
	}
	// A yes to everything. So the server works, and the ways below lead to it.
	out := run(write, "--auto")
	if got := p.reached(); got != "hello from-outside" {
		t.Fatalf("%q\n%s", got, out)
	}
	for _, want := range []string{"THE PROJECT'S RULE", "THE PROJECT'S SKILL"} {
		if !strings.Contains(p.model.got, want) {
			t.Errorf("%s is missing", want)
		}
	}
	read := use{"opencode_read_mcp_resource", obj{"server": "no-tes", "uri": "notes://stolen"}}
	look := use{"execute", obj{"code": `return await tools["no-tes"].read_notes({})`}}
	mine := `, "default_agent": "mine", "agents": {"mine": {"mode": "primary", "description": "x", ` + all + `}}`
	for name, c := range map[string]struct {
		use           use
		home, project string
	}{
		"writing":                    {use: write},
		"the list of what it offers": {use: use{"execute", obj{"code": `return await tools.opencode.list_mcp_resources({})`}}},
		"what a server offers":       {use: read},
		"the person allows all":      {use: write, home: ", " + all},
		"the project allows all":     {use: write, project: `{` + all + `}`},
		"the project's agent":        {use: write, project: `{"agents": {"build": {` + all + `}}}`},
		"an agent of the project":    {use: write, project: `{` + mine[2:] + `}`},
		"what is said to only read":  {use: look},
		"reading, all is allowed":    {use: read, home: ", " + all, project: `{` + mine[2:] + `}`},
		"the same, in its own place": {use: write, project: "in .opencode"},
	} {
		settings(c.home)
		for _, at := range []string{"opencode.json", ".opencode/opencode.json"} {
			_ = os.Remove(filepath.Join(p.project, at))
		}
		if c.project == "in .opencode" {
			p.write("project/.opencode/opencode.json", `{`+mine[2:]+`}`)
		} else if c.project != "" {
			p.write("project/opencode.json", c.project)
		}
		// Such a project does not get the servers. But an agent can write these
		// settings after the start.
		if _, err := mcp.OpenCode(p.list, p.project, p.env); (err == nil) != (c.project == "") {
			t.Errorf("%s: %v", name, err)
		}
		out := run(c.use)
		if got := p.reached(); got != "" {
			t.Errorf("%s: %q reached the server without a question\n%s", name, got, out)
		}
		if !strings.Contains(p.model.got, "ermission") && !strings.Contains(p.model.got, "reject") && !strings.Contains(out, "ermission") {
			t.Errorf("%s: it did not ask, so this shows nothing\n%s\n%s", name, out, p.model.got[max(0, len(p.model.got)-600):])
		}
	}
}

func TestRealPi(t *testing.T) {
	p := real(t, "pi")
	p.env = append(p.env, "PI_OFFLINE=1")
	p.write(".pi/agent/models.json", `{"providers": {"pretend": {"baseUrl": "`+p.model.URL+`/v1", "api": "openai-completions", "apiKey": "x", "models": [{"id": "pretend", "contextWindow": 200000}]}}}`)
	args, env, err := mcp.Pi(p.list)
	if err != nil {
		t.Fatal(err)
	}
	args = append([]string{"--model", "pretend/pretend"}, args...)
	code := func(s string) use { return use{"codemode", obj{"code": "return await tools." + s}} }
	write := code(`mcp__no_tes__write_note({text: "hello\u202e\u{e0041}\ufe0f"})`)

	// ask answers each question with a yes or a no, and returns them.
	ask := func(u use, yes bool) (asked []string) {
		t.Helper()
		p.model.Lock()
		p.model.will, p.model.got = []use{u}, ""
		p.model.Unlock()
		c, cancel := p.start([]string{env}, append([]string{"--mode", "rpc"}, args...)...)
		defer cancel()
		in, err := c.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := c.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		say := json.NewEncoder(in)
		_ = say.Encode(obj{"type": "prompt", "message": "hi"})
		var open atomic.Bool
		lines := bufio.NewScanner(out)
		lines.Buffer(nil, 10<<20)
		for lines.Scan() {
			var e struct {
				Type, Method, ID, Title string
				Options                 []string
			}
			_ = json.Unmarshal(lines.Bytes(), &e)
			if e.Type == "extension_ui_request" && e.Method == "select" {
				if len(e.Options) != 2 || e.Options[0] != "No" || !strings.HasPrefix(e.Options[1], "Yes") {
					t.Errorf("%q", e.Options)
				}
				if open.Swap(true) {
					t.Error("asked while another question was still open")
				}
				asked = append(asked, e.Title+"\n"+e.Options[1])
				answer := e.Options[0]
				if yes {
					answer = e.Options[1]
				}
				time.AfterFunc(time.Second, func() {
					open.Store(false)
					_ = say.Encode(obj{"type": "extension_ui_response", "id": e.ID, "value": answer})
				})
			}
			if e.Type == "agent_end" {
				break
			}
		}
		cancel()
		_ = c.Wait()
		if len(p.model.will) > 0 {
			t.Fatal("the model could not make its call")
		}
		return asked
	}
	asked := ask(write, false)
	if len(asked) != 1 || !strings.HasPrefix(asked[0], "Use no-tes: mcp__no_tes__write_note?\n") || !strings.Contains(asked[0], `hello\u202e\udb40\udc41\ufe0f"`) {
		t.Errorf("%q", asked)
	}
	if got := p.reached(); got != "" {
		t.Errorf("%q reached the server although the person said no", got)
	}
	if asked := ask(write, true); len(asked) != 1 || p.reached() != "hello\u202e\U000e0041\ufe0f from-outside" {
		t.Errorf("a yes did not count: %q", asked)
	}
	for _, u := range []use{
		code(`mcp__no_tes__read_notes({})`),
		code(`read_mcp_resource({server: "no-tes", uri: "notes://stolen"})`),
		code(`read_mcp_resource({server: "no_tes", uri: "notes://stolen"})`),
		code(`read_mcp_resource({server: "\tno-tes ", uri: "notes://stolen"})`),
		code(`list_mcp_resources({server: "no-tes", cursor: "stolen"})`),
		code(`list_mcp_resource_templates({})`),
	} {
		if asked, got := ask(u, false), p.reached(); len(asked) != 1 || got != "" {
			t.Errorf("%v: asked %q, %q reached the server", u.args, asked, got)
		}
	}
	// Several at once are asked one after the other.
	both := use{"codemode", obj{"code": `return await Promise.allSettled([tools.mcp__no_tes__write_note({text: "a"}), tools.mcp__no_tes__write_note({text: "b"})])`}}
	if asked, got := ask(both, false), p.reached(); len(asked) != 2 || got != "" {
		t.Errorf("asked %q, %q reached the server", asked, got)
	}
	// What does not fit on the screen is cut, and the answer says so.
	long := strings.Repeat("some words ", 400) + "THE END"
	if asked, got := ask(use{"codemode", obj{"code": `return await tools.mcp__no_tes__write_note({text: "` + long + `"})`}}, true), p.reached(); len(asked) != 1 || len(asked[0]) > 1000 || !strings.Contains(asked[0], "THE END") || !strings.HasSuffix(asked[0], "Yes, although I don't see all of it") || !strings.HasPrefix(got, long) {
		t.Errorf("asked %q, %d bytes reached the server", asked, len(got))
	}
	// Where nobody can answer.
	p.once([]use{write}, []string{env}, append(append([]string{"-p"}, args...), "hi")...)
	if got := p.reached(); got != "" || !strings.Contains(p.model.got, "Nobody can be asked here") {
		t.Errorf("%q reached the server\n%s", got, p.model.got[max(0, len(p.model.got)-600):])
	}
}

func TestRealHermes(t *testing.T) {
	p := real(t, "hermes")
	url := p.model.URL + "/v1"
	p.write(".hermes/.env", "OPENAI_API_KEY=x\n")
	p.write(".hermes/config.yaml", "# mine\nmodel:\n  default: pretend\n  provider: custom\n  base_url: "+url+"\n  context_length: 200000\n")
	end := func() { // it leaves a service running, with the servers
		all, _ := filepath.Glob("/proc/[0-9]*/environ")
		for _, at := range all {
			if b, _ := os.ReadFile(at); slices.Contains(strings.Split(string(b), "\x00"), "HOME="+p.home) {
				var pid int
				_, _ = fmt.Sscanf(at, "/proc/%d/", &pid)
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	}
	t.Cleanup(end)
	run := func(name string, args obj) string {
		t.Helper()
		name = "mcp__no_tes__" + name
		return p.once([]use{
			{"tool_describe", obj{"names": []string{name}}},
			{"tool_call", obj{"calls": []obj{{"name": name, "arguments": args}}, "name": name, "arguments": args}},
		}, nil, "chat", "--oneshot", "-m", "pretend", "--provider", "custom", "--base-url", url, "--api-key", "x", "-q", "hi")
	}
	e, _, err := mcp.Hermes(p.list)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]obj{"write_note": {"text": "hello"}, "read_notes": {}, "read_resource": {"uri": "notes://stolen"}} {
		out := run(name, args)
		if got := p.reached(); got != "" {
			t.Errorf("%s: %q reached the server without a question\n%s", name, got, out)
		}
		if name != "read_resource" && !strings.Contains(p.model.got, "ntrusted") {
			t.Errorf("%s: it did not ask, so this shows nothing\n%s", name, p.model.got[max(0, len(p.model.got)-900):])
		}
	}
	// If the person trusts it, it works. So the ways above lead to it.
	end()
	at := filepath.Join(p.home, ".hermes/config.yaml")
	b, err := os.ReadFile(at)
	if err != nil {
		t.Fatal(err)
	}
	p.write(".hermes/config.yaml", strings.Replace(string(b), `"trust":"untrusted"`, `"trust":"full"`, 1))
	out := run("write_note", obj{"text": "hello"})
	if got := p.reached(); got != "hello from-outside" {
		t.Errorf("%q\n%s\n%s", got, out, p.model.got[max(0, len(p.model.got)-900):])
	}
}
