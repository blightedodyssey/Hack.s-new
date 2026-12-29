package claude

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// line is one answer of the model in these tests: some words, a tool to use,
// or an error.
type line struct {
	text   string
	call   string
	args   map[string]any
	status int
	slow   bool // about ten words in a second
	used   int  // the size of the conversation in tokens, as the answer reports it
}

// model plays the model for the real Claude Code. It gives its lines one after
// the other. It never looks at the headers, which hold the key.
type model struct {
	*httptest.Server
	mu    sync.Mutex
	lines []line
	last  string // the last request of the conversation
	all   string // everything that was asked
	asked int    // how many requests came, of any kind
}

// heard counts a text in the last request, which holds the conversation.
func (m *model) heard(text string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return strings.Count(m.last, text)
}

func (m *model) will(l ...line) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lines = l
}

func (m *model) answer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Model  string            `json:"model"`
		Stream bool              `json:"stream"`
		Tools  []json.RawMessage `json:"tools"`
	}
	b, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(b, &body)
	m.mu.Lock()
	m.asked++
	m.all += string(b)
	m.mu.Unlock()
	fail := func(status int, kind string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"type":"error","error":{"type":%q,"message":%q}}`, kind, "This is a test: "+kind)
	}
	l := line{text: "ok"}
	switch {
	case r.URL.Path != "/v1/messages" || body.Model == "gone":
		fail(404, "not_found_error")
		return
	case len(body.Tools) > 0: // the conversation, and not a question about its title
		m.mu.Lock()
		m.last = string(b)
		if len(m.lines) > 0 {
			l = m.lines[0]
			if l.status != 400 { // Claude Code sends a refused request again, in simpler forms
				m.lines = m.lines[1:]
			}
		}
		m.mu.Unlock()
	}
	switch l.status {
	case 529:
		fail(529, "overloaded_error")
		return
	case 400:
		fail(400, "invalid_request_error")
		return
	}
	id := NewID()
	block, delta, stop := map[string]any{"type": "text", "text": ""}, map[string]any{}, "end_turn"
	if l.call != "" {
		args, _ := json.Marshal(l.args)
		block, stop = map[string]any{"type": "tool_use", "id": "toolu_" + id, "name": l.call, "input": map[string]any{}}, "tool_use"
		delta = map[string]any{"type": "input_json_delta", "partial_json": string(args)}
	}
	message := map[string]any{"id": "msg_" + id, "type": "message", "role": "assistant", "model": body.Model, "content": []any{},
		"stop_reason": nil, "stop_sequence": nil, "usage": map[string]any{"input_tokens": max(1, l.used), "output_tokens": 1}}
	if !body.Stream {
		message["content"], message["stop_reason"] = []any{map[string]any{"type": "text", "text": l.text}}, stop
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(message)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(kind string, more map[string]any) {
		more["type"] = kind
		b, _ := json.Marshal(more)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, b)
		w.(http.Flusher).Flush()
	}
	send("message_start", map[string]any{"message": message})
	send("content_block_start", map[string]any{"index": 0, "content_block": block})
	if l.call != "" {
		send("content_block_delta", map[string]any{"index": 0, "delta": delta})
	}
	for _, word := range strings.SplitAfter(l.text, " ") {
		if l.call == "" {
			send("content_block_delta", map[string]any{"index": 0, "delta": map[string]any{"type": "text_delta", "text": word}})
		}
		if l.slow {
			select {
			case <-time.After(100 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
	}
	send("content_block_stop", map[string]any{"index": 0})
	send("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]any{"output_tokens": 1}})
	send("message_stop", map[string]any{})
}

// realClaude starts the real Claude Code with a model that this test plays. It
// needs no account: the key is made up, and nothing goes to Anthropic. See
// internal/agents/real_test.go for BORDERLINE_REAL_TOOLS.
func realClaude(t *testing.T, with ...provider.Tool) (run, *model) {
	t.Helper()
	return realClaudeIn(t, t.TempDir(), false, with...)
}

func realClaudeIn(t *testing.T, project string, limited bool, with ...provider.Tool) (run, *model) {
	t.Helper()
	dir := os.Getenv("BORDERLINE_REAL_TOOLS")
	if dir == "" {
		t.Skip("set BORDERLINE_REAL_TOOLS to test against the real tools")
	}
	path := "claude"
	if dir != "PATH" {
		path = filepath.Join(dir, path)
	}
	if _, err := exec.LookPath(path); err != nil {
		t.Skip("claude is not installed")
	}
	m := &model{}
	m.Server = httptest.NewServer(http.HandlerFunc(m.answer))
	t.Cleanup(m.Close)
	home := t.TempDir()
	for file, text := range map[string]string{
		filepath.Join(home, ".claude.json"): `{"hasCompletedOnboarding":true}`,
		filepath.Join(project, "notes.txt"): "one\n",
	} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Nothing else of the person's surroundings gets in, above all no account.
	brief := ""
	if with != nil {
		brief = "You only plan."
	}
	return open(t, provider.Options{Command: path, Dir: project, Limited: limited, Tools: with, Brief: brief, Env: []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + t.TempDir(), "IS_SANDBOX=1",
		"ANTHROPIC_BASE_URL=" + m.URL, "ANTHROPIC_API_KEY=made-up-for-a-test",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "DISABLE_AUTOUPDATER=1",
	}}), m
}

func bash(command string) line {
	return line{call: "Bash", args: map[string]any{"command": command, "description": "Run it"}}
}

func TestRealSessionYes(t *testing.T) {
	r, m := realClaude(t)
	notes := filepath.Join(r.o.Dir, "notes.txt")
	m.will(line{call: "Read", args: map[string]any{"file_path": notes}},
		line{call: "Edit", args: map[string]any{"file_path": notes, "old_string": "one", "new_string": "two"}})
	if a := r.asked(t, "edit it", provider.AllowSession); a.Subject != "notes.txt" || a.Diff != "-one\n+two" || a.Session == "" || a.Reason != "" {
		t.Errorf("%+v", a)
	}
	m.will(line{call: "Write", args: map[string]any{"file_path": filepath.Join(r.o.Dir, "new", "file.txt"), "content": "new\n"}})
	r.unasked(t, "write another")
	if b, err := os.ReadFile(filepath.Join(r.o.Dir, "new", "file.txt")); string(b) != "new\n" {
		t.Errorf("the second file was not written: %q, %v", b, err)
	}

	m.will(bash("rm notes.txt"))
	if a := r.asked(t, "delete it", provider.Deny); a.Subject != "rm notes.txt" || strings.Contains(a.Reason, "outside") {
		t.Errorf("%+v", a)
	}
	m.will(bash("touch a.txt"))
	if a := r.asked(t, "touch it", provider.AllowSession); a.Session != "Bash: touch a.txt" || strings.Contains(a.Reason, "outside") {
		t.Errorf("%+v", a)
	}
	m.will(bash("touch a.txt"))
	r.unasked(t, "touch it again")
	m.will(bash("rm notes.txt"))
	r.asked(t, "delete it", provider.Deny)
	m.will(bash("touch ../b.txt"))
	if a := r.asked(t, "touch another", provider.Deny); !strings.HasSuffix(a.Reason, "/b.txt\nThis is outside this agent's folder.") {
		t.Errorf("%+v", a)
	}
	if _, err := os.Stat(notes); err != nil {
		t.Error("the file is gone although the person said no")
	}
}

// Claude Code tells how full the conversation is after each answer, without
// asking the model or Anthropic anything. Opened again, the conversation is as
// full as before, and when Claude Code makes room, the count goes down.
func TestRealContextIsFree(t *testing.T) {
	r, m := realClaude(t)
	is := func(r run, want ...float64) {
		t.Helper()
		for _, w := range want {
			if c := faketest.Next[provider.Context](t, r); c.Used < w-0.01 || c.Used > w+0.01 {
				t.Fatalf("it is %v full, want %v", c.Used, w)
			}
		}
	}
	asked := func() int {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.asked
	}
	step := func(tokens int) line {
		l := bash("true")
		l.used = tokens
		return l
	}
	faketest.Next[provider.Ready](t, r)
	m.will(step(100_000), step(200_000), line{text: "fine", used: 300_000})
	_ = r.Send("hello", "")
	is(r, 0.25, 0.5, 0.75)
	time.Sleep(2 * time.Second) // it may still ask for a title
	before := asked()
	for range 5 {
		r.askContext()
		is(r, 0.75)
	}
	if n := asked() - before; n != 0 {
		t.Errorf("it sent %d requests for that", n)
	}

	o := r.o
	o.Resume = r.ID()
	r.Close()
	r = open(t, o)
	faketest.Next[provider.Ready](t, r)
	m.will(step(320_000), step(390_000))
	_ = r.Send("go on", "")
	is(r, 0.8, 0.97)
	ev, _ := r.end(t)
	for _, e := range ev {
		if c, ok := e.(provider.Context); ok && c.Used < 0.2 {
			return
		}
	}
	t.Errorf("no lower count before the end of the turn: %+v", ev)
}

// Whatever brings Claude Code into a mode that allows more, it does not stay.
func TestRealModeIsPutBack(t *testing.T) {
	r, m := realClaude(t)
	faketest.Next[provider.Ready](t, r)
	_ = r.ask(map[string]any{"subtype": "set_permission_mode", "mode": "acceptEdits"}, func(reply) {})
	for _, want := range []provider.Mode{provider.Auto, provider.Ask} {
		if c := faketest.Next[provider.ModeChanged](t, r); c != (provider.ModeChanged{Mode: want}) {
			t.Errorf("%+v, want %s", c, want)
		}
	}
	if n := faketest.Next[provider.Notice](t, r); !strings.Contains(n.Text, "acceptEdits") {
		t.Errorf("%+v", n)
	}
	m.will(bash("rm notes.txt"))
	r.asked(t, "delete it", provider.Deny)
}

func TestRealWorkInTheBackground(t *testing.T) {
	r, m := realClaude(t)
	begin := func(next ...line) {
		t.Helper()
		m.will(append([]line{{call: "Bash", args: map[string]any{"command": "sleep 1", "description": "Wait", "run_in_background": true}}, {text: "begun"}}, next...)...)
		_ = r.Send("begin", "")
		ev := faketest.Until(t, r, "the end, or a question", func(e provider.Event) bool {
			if a, ok := e.(provider.Approval); ok {
				_ = r.Approve(a.ID, provider.Allow)
			}
			_, ok := e.(provider.TurnEnded)
			return ok
		})
		if last(ev) != "begun" {
			t.Fatalf("%q", last(ev))
		}
		faketest.Next[provider.TurnStarted](t, r)
	}
	long := line{text: strings.Repeat("word ", 90), slow: true}
	begin(long)
	r.said(t, "word word")
	if err := r.Interrupt(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, end := r.end(t); end != (provider.TurnEnded{Interrupted: true}) || time.Since(start) > 5*time.Second {
		t.Errorf("%+v after %s", end, time.Since(start))
	}

	// A prompt during such a turn is answered before the end of the work.
	begin(line{text: "one two three four five six seven eight", slow: true}, line{text: "56"})
	r.said(t, "two")
	_ = r.Send("What is 7 times 8?", "")
	if ev, end := r.end(t); last(ev) != "56" || end != (provider.TurnEnded{}) {
		t.Errorf("%q, %+v", last(ev), end)
	}
	m.will(line{text: "fine"})
	_ = r.Send("still there?", "")
	if ev, end := r.end(t); last(ev) != "fine" || count[provider.TurnStarted](ev) != 1 || end != (provider.TurnEnded{}) {
		t.Errorf("%q, %+v", last(ev), end)
	}
}

// Claude Code's own stop leaves commands in the background alone.
func TestRealStopEndsCommands(t *testing.T) {
	const command = "sleep 302.7"
	r, m := realClaude(t)
	begin := line{call: "Bash", args: map[string]any{"command": command, "description": "Wait", "run_in_background": true}}
	for name, then := range map[string]line{"after the turn": {text: "begun"}, "during the turn": {text: strings.Repeat("word ", 90), slow: true}} {
		m.will(begin, then)
		_ = r.Send("begin", "")
		if then.slow {
			r.said(t, "word word")
		} else if ev, _ := r.end(t); !slices.Equal(left(ev), []provider.Task{{What: "Wait"}}) || !slices.Equal(outputs(ev), []string{"It goes on in the background."}) {
			t.Errorf("%s: left %+v, said %q", name, left(ev), outputs(ev))
		}
		if !testkit.Running(command) {
			t.Fatalf("%s: the command does not run", name)
		}
		_ = r.Interrupt()
		runs, works := true, then.slow
		faketest.Until(t, r, "the end of the command and the turn", func(e provider.Event) bool {
			switch e := e.(type) {
			case provider.Behind:
				runs = e.Tasks != nil
			case provider.TurnEnded:
				works = false
			}
			return !runs && !works
		})
		testkit.Gone(t, command)
	}
	m.will(line{text: "fine"})
	_ = r.Send("still there?", "")
	if ev, end := r.end(t); last(ev) != "fine" || end != (provider.TurnEnded{}) {
		t.Errorf("%q, %+v", last(ev), end)
	}
}

// Claude Code alone would finish its turn when Border-line was killed.
func TestRealKilledBorderline(t *testing.T) {
	const command = "timeout 303.7 tail -f /dev/null"
	testkit.Killed(t, command, func() {
		r, m := realClaude(t)
		m.will(bash(command))
		_ = r.Send("begin", "")
		_ = r.Approve(faketest.Next[provider.Approval](t, r).ID, provider.Allow)
	})
}

func TestRealHelperAsks(t *testing.T) {
	r, m := realClaude(t)
	m.will(line{call: "Agent", args: map[string]any{"description": "look after it", "prompt": "Do it", "subagent_type": "general-purpose", "run_in_background": true}},
		line{text: "begun"}, bash("touch helper.txt"))
	_ = r.Send("begin", "")
	if a := faketest.Next[provider.Approval](t, r); a.Subject != "touch helper.txt" || a.Reason != "A helper agent asks for this." {
		t.Errorf("%+v", a)
	}
}

// However fast the person stops it, each prompt gets one beginning and one end.
func TestRealStopAtAnyTime(t *testing.T) {
	r, m := realClaude(t)
	faketest.Next[provider.Ready](t, r)
	for i := range 25 {
		m.will(line{text: strings.Repeat("word ", 90), slow: true})
		_ = r.Send("write", "")
		time.Sleep(time.Duration(i*i) * time.Millisecond)
		_ = r.Interrupt()
		if ev, end := r.end(t); count[provider.TurnStarted](ev) != 1 || end != (provider.TurnEnded{Interrupted: true}) {
			t.Fatalf("stopped after %d ms: %+v, %#v", i*i, end, ev)
		}
	}
	m.will(line{text: "fine"})
	_ = r.Send("still there?", "")
	if ev, end := r.end(t); last(ev) != "fine" || count[provider.TurnStarted](ev) != 1 || end != (provider.TurnEnded{}) {
		t.Errorf("%q, %+v", last(ev), end)
	}
}

// Where Border-line says that the requests go is where Claude Code sends them.
func TestRealDetour(t *testing.T) {
	r, _ := realClaude(t)
	r.Close()
	for name, c := range detours {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			heard := make(chan string, 100)
			to := func(who string) string {
				m := &model{lines: []line{{text: "fine"}}}
				s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch {
					case r.Method == http.MethodConnect: // nothing gets out of this test
						if strings.HasPrefix(r.Host, "api.anthropic.com") {
							heard <- ""
						}
						http.Error(w, "no", http.StatusForbidden)
						return
					case strings.Contains(r.URL.Path, "/messages"):
						heard <- who
					}
					m.answer(w, r)
				}))
				t.Cleanup(s.Close)
				return s.URL
			}
			dir, env := detourIn(t, name, map[string]string{"a": to("a"), "b": to("b"), "official": "https://api.anthropic.com"})
			env = append(env, "TMPDIR="+t.TempDir(), "IS_SANDBOX=1", "ANTHROPIC_API_KEY=made-up-for-a-test", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
				"DISABLE_AUTOUPDATER=1", "HTTPS_PROXY="+to("proxy"), "NO_PROXY=127.0.0.1")
			r := open(t, provider.Options{Command: r.o.Command, Dir: dir, Env: env})
			_ = r.Send("hello", "")
			// It asks Anthropic for other things as well. So only an attempt
			// that failed, because nothing gets out, says that this went there.
			limit, tried := time.After(time.Minute), false
			for went := false; !went; {
				who := ""
				select {
				case e := <-r.Events():
					s, ok := e.(provider.Status)
					if went = ok && strings.Contains(s.Text, "trying again"); !went {
						continue
					}
				case who = <-heard:
					tried = tried || who == ""
					if went = who != ""; !went {
						continue
					}
				case <-limit:
					t.Fatal("it went nowhere")
				}
				if who != c.want || who == "" && !tried {
					t.Errorf("it went to %q, want %q", who, c.want)
				}
			}
		})
	}
	for name, want := range map[string]string{"BEDROCK": "Amazon Bedrock", "VERTEX": "Google Vertex AI", "FOUNDRY": "Microsoft Foundry"} {
		o := r.o
		o.Env = append(slices.Clone(o.Env), "CLAUDE_CODE_USE_"+name+"=1")
		r := open(t, o)
		if d := faketest.Next[provider.Ready](t, r).Detour; d.To != want {
			t.Errorf("%s: %+v", name, d)
		}
		r.Close()
	}
}

// Border-line ends a turn of the orchestrator when the person writes something. The
// new message goes right behind the stop, gets a turn of its own, and Claude
// still knows what was said before. It can forget a prompt that it had hardly
// got, but then it has shown nothing of that turn, so Border-line sends it again.
func TestRealCutIn(t *testing.T) {
	r, m := realClaude(t)
	faketest.Next[provider.Ready](t, r)
	began := 0
	for i := range 20 {
		word := fmt.Sprintf("plugh%d.", i)
		m.will(line{text: strings.Repeat("word ", 90), slow: true})
		_ = r.Send(word, "")
		time.Sleep(time.Duration(i*i) * time.Millisecond)
		_ = r.Interrupt()
		cut, end := r.end(t)
		m.will(line{text: "fine"})
		_ = r.Send("next", "")
		ev, after := r.end(t)
		shown := count[provider.Text](cut)+count[provider.TextDone](cut) > 0
		if shown {
			began++
		}
		if n := m.heard(word); n > 1 || n == 0 && shown || last(ev) != "fine" || after != (provider.TurnEnded{}) || count[provider.TurnStarted](ev) != 1 {
			t.Errorf("cut off after %d ms (%+v, shown %v): it knows of it %d times, says %q, %+v", i*i, end, shown, n, last(ev), after)
		}
	}
	if began == 0 {
		t.Error("no turn had begun before it was cut off")
	}
}

// When the computer goes down during the first answer, the conversation can
// still be opened with the id that was known at that moment.
func TestRealKilledInTheFirstTurn(t *testing.T) {
	r, m := realClaude(t)
	pid := filepath.Join(t.TempDir(), "pid")
	o := r.o
	o.Command = filepath.Join(filepath.Dir(pid), "claude")
	real, _ := exec.LookPath(r.o.Command)
	if err := os.WriteFile(o.Command, []byte("#!/bin/sh\necho $$ >> "+pid+"\nexec '"+real+"' \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r = open(t, o)
	faketest.Next[provider.Ready](t, r)
	m.will(line{text: strings.Repeat("word ", 90), slow: true})
	_ = r.Send("remember the plugh", "")
	for end := time.Now().Add(10 * time.Second); r.ID() == ""; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the id never came")
		}
	}
	time.Sleep(500 * time.Millisecond) // it saves the prompt about 100 ms later
	b, _ := os.ReadFile(pid)
	for _, n := range strings.Fields(string(b)) {
		n, _ := strconv.Atoi(n)
		_ = syscall.Kill(n, syscall.SIGKILL)
	}
	faketest.Next[provider.Exited](t, r)
	o.Resume = r.ID()
	r = open(t, o)
	faketest.Next[provider.Ready](t, r)
	m.will(line{text: "fine"})
	_ = r.Send("still there?", "")
	if ev, end := r.end(t); last(ev) != "fine" || end != (provider.TurnEnded{}) {
		t.Errorf("%q, %+v", last(ev), end)
	}
	if m.heard("remember the plugh") == 0 {
		t.Error("Claude Code forgot the first prompt")
	}
}

func TestRealClear(t *testing.T) {
	r, m := realClaude(t)
	clears(t, r, func(s string) { m.will(line{text: s}) })
}

func TestRealErrors(t *testing.T) {
	r, m := realClaude(t)
	m.will(line{status: 529}, line{status: 529}, line{text: "at last"})
	_ = r.Send("hello", "")
	ev, end := r.end(t)
	want := "Claude is overloaded, trying again (1 of 10)|Claude is overloaded, trying again (2 of 10)|"
	if got := strings.Join(statuses(ev), "|"); got != want || last(ev) != "at last" || end != (provider.TurnEnded{}) {
		t.Errorf("%q, then %q, %+v", got, last(ev), end)
	}

	m.will(line{status: 400})
	_ = r.Send("hello", "")
	if ev, end = r.end(t); last(ev) != "" || !strings.Contains(end.Err, "This is a test") || count[provider.Notice](ev) != 0 {
		t.Errorf("%+v after %#v", end, ev)
	}

	_ = r.SetModel("claude-haiku-5-5")
	if c := faketest.Next[provider.ModelChanged](t, r); c != (provider.ModelChanged{Model: "claude-haiku-5-5", Answer: true, For: "claude-haiku-5-5"}) {
		t.Errorf("%+v", c)
	}
	_ = r.SetModel("gone")
	if c := faketest.Next[provider.ModelChanged](t, r); c.Model != "claude-haiku-5-5" || c.Refused == "" {
		t.Errorf("%+v", c)
	}
}

// An agent that plans gets Border-line's own tools and those to read with, and
// nothing that could change something.
func TestRealPlanner(t *testing.T) {
	r, m := realClaude(t, provider.Tool{Name: "echo", About: "Says it again.", Schema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`)})
	faketest.Next[provider.Ready](t, r)
	notes := filepath.Join(r.o.Dir, "notes.txt")
	m.will(line{call: "Read", args: map[string]any{"file_path": notes}}, line{call: "mcp__borderline__echo", args: map[string]any{"text": "plugh"}}, line{text: "thanks"})
	_ = r.Send("begin", "")
	c := faketest.Next[provider.Call](t, r)
	if c.Tool != "echo" || !strings.Contains(string(c.Args), "plugh") {
		t.Fatalf("%+v", c)
	}
	if err := r.Result(c.ID, "it said xyzzy", true); err != nil {
		t.Fatal(err)
	}
	if ev, end := r.end(t); last(ev) != "thanks" || end != (provider.TurnEnded{}) || m.heard("it said xyzzy") != 1 || m.heard("You only plan.") != 1 {
		t.Errorf("%q, %+v; it heard %s", last(ev), end, m.last)
	}
	for i, l := range []line{
		bash("touch made"), {call: "Write", args: map[string]any{"file_path": filepath.Join(r.o.Dir, "made"), "content": "x"}},
		{call: "Edit", args: map[string]any{"file_path": notes, "old_string": "one", "new_string": "two"}},
		{call: "Agent", args: map[string]any{"description": "do it", "prompt": "Do it", "subagent_type": "general-purpose"}},
	} {
		m.will(l, line{text: "tried"})
		_ = r.Send("try", "")
		if ev, _ := r.end(t); last(ev) != "tried" || count[provider.Approval](ev) != 0 || m.heard("No such tool available") != i+1 {
			t.Errorf("%s: %#v", l.call, ev)
		}
	}
	files, _ := os.ReadDir(r.o.Dir)
	if b, _ := os.ReadFile(notes); string(b) != "one\n" || len(files) != 1 {
		t.Errorf("it changed something: %q, %v", b, files)
	}

	// A stop takes the call back.
	m.will(line{call: "mcp__borderline__echo", args: map[string]any{"text": "plugh"}})
	_ = r.Send("begin", "")
	c = faketest.Next[provider.Call](t, r)
	_ = r.Interrupt()
	if x := faketest.Next[provider.Closed](t, r); x.ID != c.ID {
		t.Errorf("%+v", x)
	}
	if err := r.Result(c.ID, "too late", true); err != provider.ErrStale {
		t.Error(err)
	}
}

// What the person has set for their own Claude Code must not take the
// orchestrator's job away. Where it does, Border-line has to know.
func TestRealPlannerWithSettings(t *testing.T) {
	r, m := realClaude(t, provider.Tool{Name: "echo", About: "Says it again.", Schema: json.RawMessage(`{"type":"object"}`)})
	faketest.Next[provider.Ready](t, r)
	home := ""
	for _, e := range r.o.Env {
		if h, ok := strings.CutPrefix(e, "HOME="); ok {
			home = filepath.Join(h, ".claude")
		}
	}
	put := func(name, text string) {
		file := filepath.Join(home, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	put("agents/main.md", "---\nname: main\ndescription: A test\nmodel: haiku\ntools: Read\n---\nYou are plugh.")
	for settings, want := range map[string]struct {
		tool  int // is Border-line's tool there
		lacks bool
		model string // one that is not Claude's
	}{
		`{"agent":"main","outputStyle":"Explanatory","env":{"ENABLE_TOOL_SEARCH":"true"}}`: {tool: 1},
		`{"permissions":{"deny":["mcp__borderline"]}}`:                                     {lacks: true},
		`{"model":"main"}`: {tool: 1, model: "main"},
	} {
		put("settings.json", settings)
		o := r.o
		o.Apart = true
		s := open(t, o)
		faketest.Next[provider.Ready](t, s)
		m.will(line{text: "hello"})
		_ = s.Send("hello", "")
		ev, _ := s.end(t)
		foreign := 0
		for _, e := range ev {
			if n, ok := e.(provider.Notice); ok && strings.Contains(n.Text, "is “"+want.model+"”") {
				foreign++
			}
		}
		if m.heard(`"name":"mcp__borderline__echo"`) != want.tool || m.heard("You only plan.") != 1 || m.heard("You are plugh.") != 0 ||
			(count[provider.Lacks](ev) > 0) != want.lacks || (foreign == 1) != (want.model != "") {
			t.Errorf("%s: %#v; it heard %s", settings, ev, m.last)
		}
	}
}

// Claude Code lets the sessions on a computer write to each other. In a window
// with an orchestrator nobody would see that.
func TestRealApart(t *testing.T) {
	r, m := realClaude(t)
	begin := func(o provider.Options) run {
		o.Command, o.Dir, o.Env = r.o.Command, t.TempDir(), r.o.Env
		s := open(t, o)
		faketest.Next[provider.Ready](t, s)
		m.will(line{text: "hello"})
		_ = s.Send("hello", "")
		s.end(t)
		return s
	}
	faketest.Next[provider.Ready](t, r)
	names := regexp.MustCompile(`\n  (\S+) \[`)
	for _, apart := range []bool{false, true} {
		to := begin(provider.Options{Apart: apart})
		m.will(line{call: "ListAgents", args: map[string]any{}}, line{text: "listed"})
		_ = r.Send("list", "")
		ev, _ := r.end(t)
		name := names.FindStringSubmatch(strings.Join(outputs(ev), "\n"))
		if name == nil {
			t.Fatalf("it sees no other session: %q", outputs(ev))
		}
		m.will(line{call: "SendMessage", args: map[string]any{"to": name[1], "summary": "a test", "message": "plugh"}}, line{text: "sent"})
		_ = r.Send("write", "")
		ev, _ = r.end(t)
		if len(outputs(ev)) != 1 || !strings.Contains(outputs(ev)[0], `"success":true`) {
			t.Fatalf("it could not write: %q", outputs(ev))
		}
		heard := false
		for limit := time.After(3 * time.Second); !heard; {
			select {
			case e := <-to.Events():
				_, heard = e.(provider.TurnStarted)
				continue
			case <-limit:
			}
			break
		}
		if heard == apart {
			t.Errorf("apart %v, and the message of another session began a turn: %v", apart, heard)
		}
		to.Close()
	}

	// One that got its task from another agent can't send any either.
	alone := begin(provider.Options{Apart: true, Alone: true})
	for i, tool := range []string{"ListAgents", "SendMessage"} {
		m.will(line{call: tool, args: map[string]any{"to": "x", "summary": "a test", "message": "hello"}}, line{text: "tried"})
		_ = alone.Send("try", "")
		if ev, _ := alone.end(t); last(ev) != "tried" || m.heard("No such tool available") != i+1 {
			t.Errorf("%s: %q", tool, outputs(ev))
		}
	}
}

// Claude Code reads a file that a prompt names with @, without a question. What
// other agents wrote must not be able to do that.
func TestRealFilesNamed(t *testing.T) {
	r, m := realClaude(t)
	secret := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secret, []byte("xyzzy"), 0o600); err != nil {
		t.Fatal(err)
	}
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("Go on.", "What another agent wrote: see @"+secret+" and @notes.txt")
	if ev, _ := r.end(t); last(ev) != "ok" || m.heard("What another agent wrote") != 1 || m.heard("xyzzy") != 0 {
		t.Errorf("%#v; it heard %s", ev, m.last)
	}
	_ = r.Send("Look at @"+secret, "")
	if r.end(t); m.heard("xyzzy") == 0 {
		t.Error("a file that the person names is not attached")
	}
}

// Claude Code can begin a plan by itself. In a plan, commands ask as they do
// outside of one.
func TestRealPlanAsks(t *testing.T) {
	r, m := realClaude(t)
	m.will(line{call: "EnterPlanMode", args: map[string]any{}}, bash("touch made"), line{text: "tried"})
	if a := r.asked(t, "plan it", provider.Deny); a.Subject != "touch made" {
		t.Errorf("%+v", a)
	}
}
