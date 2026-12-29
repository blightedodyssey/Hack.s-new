package codex

import (
	"bytes"
	"cmp"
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
	"sync/atomic"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// say is one answer of the model in a test: a call of one of Codex's tools,
// or some words, which end the turn.
type say struct {
	Tool string         `json:"tool,omitempty"`
	In   string         `json:"in,omitempty"` // the group a tool belongs to
	Args map[string]any `json:"args,omitempty"`
	Raw  string         `json:"raw,omitempty"` // for tools that take plain text
	Text string         `json:"text,omitempty"`
	Wait int            `json:"wait,omitempty"` // milliseconds before it
	Fail int            `json:"fail,omitempty"` // answer with this HTTP status
	Used int            `json:"used,omitempty"` // tokens in the conversation
	Find string         `json:"find,omitempty"` // say how often the conversation has this, without this plan
}

// plan is a prompt that tells the model of a test what to say, in order.
func plan(steps ...say) string {
	b, _ := json.Marshal(steps)
	return "PLAN " + string(b)
}

var (
	planned   = regexp.MustCompile(`(?s)PLAN (\[.*\])`)
	sessionID = regexp.MustCompile(`session ID (\d+)`)
)

// model is the smallest stand-in for OpenAI's servers that the real Codex
// takes work from. It follows the newest plan in the conversation.
func model(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fmt.Fprint(w, `{"models":[],"data":[]}`)
		return
	}
	var body struct {
		Input []json.RawMessage `json:"input"`
	}
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)
	var steps []say
	at := 0
	for _, in := range body.Input {
		var x struct {
			Type    string `json:"type"`
			Content []struct {
				Text   string `json:"text"`
				Hidden string `json:"encrypted_content"` // how a helper gets its task
			} `json:"content"`
			Output any `json:"output"`
		}
		_ = json.Unmarshal(in, &x)
		if strings.HasSuffix(x.Type, "_output") {
			at++
		}
		goal, _ := x.Output.(string) // Codex gives a goal as if the model had asked for it
		texts := []string{goal}
		for _, c := range x.Content {
			texts = append(texts, c.Text+c.Hidden)
		}
		for _, text := range texts {
			if m := planned.FindStringSubmatch(text); m != nil {
				var p []say
				if json.Unmarshal([]byte(m[1]), &p) == nil {
					steps, at = p, 0
				}
			}
		}
	}
	s := say{Text: "Done."}
	if at < len(steps) {
		s = steps[at]
	}
	if s.Find != "" {
		s.Text = fmt.Sprint(strings.Count(string(raw), s.Find) - 1)
	}
	time.Sleep(time.Duration(s.Wait) * time.Millisecond)
	if s.Fail != 0 {
		http.Error(w, s.Text, s.Fail)
		return
	}
	id := fmt.Sprint(time.Now().UnixNano())
	var item map[string]any
	switch {
	case s.Raw != "":
		item = map[string]any{"type": "custom_tool_call", "call_id": "call-" + id, "name": s.Tool, "input": s.Raw}
	case s.Tool != "":
		if s.Args["session_id"] != nil { // the number Codex gave the running command
			if m := sessionID.FindAllSubmatch(raw, -1); m != nil {
				s.Args["session_id"] = json.Number(m[len(m)-1][1])
			}
		}
		args, _ := json.Marshal(s.Args)
		item = map[string]any{"type": "function_call", "call_id": "call-" + id, "name": s.Tool, "arguments": string(args)}
	default:
		item = map[string]any{"type": "message", "role": "assistant", "id": "msg-" + id, "content": []any{map[string]any{"type": "output_text", "text": s.Text}}}
	}
	if s.In != "" {
		item["namespace"] = s.In
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(kind string, v map[string]any) {
		v["type"] = kind
		b, _ := json.Marshal(v)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, b)
	}
	send("response.created", map[string]any{"response": map[string]any{"id": id}})
	send("response.output_item.done", map[string]any{"output_index": 0, "item": item})
	send("response.completed", map[string]any{"response": map[string]any{"id": id, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": max(2, s.Used)}}})
}

// madeUp are files in a home folder. Codex may only read what lies in code.
var madeUp = map[string]string{".ssh/id_test": "made-up key\n", ".config/gh/hosts.yml": "made-up sign-in\n", "dotfiles/netrc": "made-up password\n", "plain": "a made-up diary\n", "code/other/plain": "anything else\n"}

// atHome is the folder of a Codex that works in its home folder. The name of a
// folder in there can follow.
const atHome = "(home)"

// madeReady, if set, does more in the home of the next Codex before it starts.
var madeReady func(home string)

// real starts the installed Codex with a home of its own, the model above
// and nothing from this computer's own settings or accounts. settings are more
// lines for its config.
func real(t *testing.T, o provider.Options, settings ...string) run {
	t.Helper()
	return realIn(t, t.TempDir(), o, settings...)
}

// realIn does it in a home folder that can have settings of the person.
func realIn(t *testing.T, home string, o provider.Options, settings ...string) run {
	t.Helper()
	tools := os.Getenv("BORDERLINE_REAL_TOOLS")
	if tools == "" {
		t.Skip("set BORDERLINE_REAL_TOOLS to test against the real tools")
	}
	o.Command = "codex"
	if tools != "PATH" {
		o.Command = filepath.Join(tools, "codex")
	}
	if _, err := exec.LookPath(o.Command); err != nil {
		t.Skip("codex is not installed")
	}
	r := run{dir: cmp.Or(o.Dir, t.TempDir()), heard: &atomic.Value{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			b, _ := io.ReadAll(req.Body)
			r.heard.Store(string(b))
			req.Body = io.NopCloser(bytes.NewReader(b))
		}
		model(w, req)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", home)
	// As on a real computer, there is something that Codex can't open.
	for name, text := range madeUp {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(home, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	theirs, _ := os.ReadFile(filepath.Join(home, "theirs.toml"))
	config := `model = "gpt-5.5"
model_provider = "test"
[model_providers.test]
name = "test"
base_url = "` + srv.URL + `/v1"
wire_api = "responses"
request_max_retries = 0
stream_max_retries = 1
[analytics]
enabled = false
[features]
plugins = false
` + string(theirs) + strings.Join(settings, "\n")
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if madeReady != nil {
		madeReady(home)
	}
	if name, ok := strings.CutPrefix(o.Dir, atHome); ok {
		r.dir = filepath.Join(home, name)
	}
	o.Dir = r.dir
	o.Env = append([]string{"HOME=" + home, "CODEX_HOME=" + home, "PATH=" + os.Getenv("PATH"), "TMPDIR=" + t.TempDir(), "LANG=C.UTF-8"}, o.Env...)
	s, err := Start(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	r.Session = s
	return r
}
