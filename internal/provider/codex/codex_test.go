package codex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

type run struct {
	*Session
	dir, log string
	heard    *atomic.Value // the last request to the model, with real
}

func open(t *testing.T, o provider.Options, env ...string) run {
	t.Helper()
	r := run{dir: t.TempDir(), log: t.TempDir()}
	o.Command, o.Dir = filepath.Join(faketest.Tools(t), "codex"), r.dir
	o.Env = append(append(os.Environ(), "FAKE_LOG="+r.log), env...)
	s, err := Start(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	r.Session = s
	return r
}

func (r run) sent(t *testing.T) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(r.log, "codex.in"))
	return string(b)
}

// told returns the messages of one kind that Codex was sent.
func (r run) told(t *testing.T, method string) (out []string) {
	t.Helper()
	for l := range strings.Lines(r.sent(t)) {
		var m struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal([]byte(l), &m) == nil && m.Method == method {
			out = append(out, method+" "+string(m.Params))
		}
	}
	return out
}

func (r run) end(t *testing.T) (events []provider.Event, end provider.TurnEnded) {
	t.Helper()
	events = faketest.Until(t, r, "the end of the turn", func(e provider.Event) bool {
		v, ok := e.(provider.TurnEnded)
		end = v
		return ok
	})
	return events, end
}

func last(events []provider.Event) string {
	for _, e := range slices.Backward(events) {
		if d, ok := e.(provider.TextDone); ok {
			return d.Text
		}
	}
	return ""
}

// find returns the first event of one kind.
func find[E provider.Event](events []provider.Event) *E {
	for _, e := range events {
		if v, ok := e.(E); ok {
			return &v
		}
	}
	return nil
}

func TestTurn(t *testing.T) {
	r := open(t, provider.Options{})
	if err := r.Send("too early", ""); err == nil {
		t.Error("a prompt was accepted before there was a conversation")
	}
	var limits provider.Limits
	var ready provider.Ready
	faketest.Until(t, r, "ready", func(e provider.Event) bool {
		switch e := e.(type) {
		case provider.Limits:
			limits = e
		case provider.Ready:
			ready = e
			return true
		}
		return false
	})
	if len(ready.Models) != 2 || ready.Model != "gpt-5.6-codex" {
		t.Fatalf("%+v", ready)
	}
	if len(limits.Windows) != 2 || limits.Windows[0].Name != "5h" || limits.Windows[0].Used != 0.31 || limits.Windows[1].Name != "7d" {
		t.Fatalf("%+v", limits)
	}
	if r.ID() != "" {
		t.Error("there is nothing to resume yet")
	}
	_ = r.Send("hello", "")
	ev, end := r.end(t)
	if end.Err != "" || last(ev) != "You said: **hello**" {
		t.Fatalf("%+v %q", end, last(ev))
	}
	if r.ID() == "" {
		t.Error("no id to resume")
	}
}

// TestRules compares all that Codex is told about what it may do: when the
// conversation opens and again with every prompt, so that nothing looser from
// the person's own Codex settings can apply unseen.
func TestRules(t *testing.T) {
	r := open(t, provider.Options{Mode: provider.Ask})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("one", "")
	r.end(t)
	_ = r.SetMode(provider.Auto)
	_ = r.SetModel("gpt-5.6-mini")
	_ = r.Send("two", "")
	r.end(t)
	want := []string{
		`thread/start {"approvalPolicy":"on-request","approvalsReviewer":"user","cwd":"` + r.dir + `","permissions":"` + AskProfile + `"}`,
		`turn/start {"approvalPolicy":"on-request","approvalsReviewer":"user","effort":"medium","input":[{"text":"one","type":"text"}],"model":"gpt-5.6-codex","permissions":"` + AskProfile + `","threadId":"019f0000-0000-7000-8000-000000000001"}`,
		`turn/start {"approvalPolicy":"on-request","approvalsReviewer":"auto_review","effort":"high","input":[{"text":"two","type":"text"}],"model":"gpt-5.6-mini","permissions":"` + AutoProfile + `","threadId":"019f0000-0000-7000-8000-000000000001"}`,
	}
	if got := append(r.told(t, "thread/start"), r.told(t, "turn/start")...); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	r = open(t, provider.Options{Mode: provider.Auto, Model: "gpt-5.6-mini", Resume: "019f0000-0000-7000-8000-000000000001"})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("three", "")
	r.end(t)
	want = []string{
		`thread/resume {"approvalPolicy":"on-request","approvalsReviewer":"user","cwd":"` + r.dir + `","excludeTurns":true,"model":"gpt-5.6-mini","permissions":"` + AskProfile + `","threadId":"019f0000-0000-7000-8000-000000000001"}`,
		`turn/start {"approvalPolicy":"on-request","approvalsReviewer":"auto_review","input":[{"text":"three","type":"text"}],"model":"gpt-5.6-mini","permissions":"` + AutoProfile + `","threadId":"019f0000-0000-7000-8000-000000000001"}`,
	}
	if got := append(r.told(t, "thread/resume"), r.told(t, "turn/start")...); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestApproval(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	for _, c := range []struct {
		d    provider.Decision
		want string
	}{{provider.Allow, "Done. The command ran."}, {provider.Deny, "Okay, I did not run it."}, {provider.AllowSession, "Done. The command ran."}} {
		_ = r.Send("run go test ./auth", "")
		a := faketest.Next[provider.Approval](t, r)
		if a.Subject != "/bin/bash -lc 'go test ./auth'" || a.Reason == "" || a.Session != "" {
			t.Fatalf("%+v", a)
		}
		_ = r.Approve(a.ID, c.d)
		if ev, _ := r.end(t); last(ev) != c.want {
			t.Errorf("decision %d: %q", c.d, last(ev))
		}
	}
	for _, w := range []string{`{"decision":"accept"}`, `{"decision":"decline"}`} {
		if !strings.Contains(r.sent(t), w) {
			t.Errorf("%s was not sent", w)
		}
	}
	if strings.Contains(r.sent(t), "acceptForSession") {
		t.Error("Codex got an answer that it did not offer")
	}
}

func TestFileChange(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = os.WriteFile(filepath.Join(r.dir, "notes.txt"), []byte("one\n"), 0o644)
	_ = r.Send("edit", "")
	a := faketest.Next[provider.Approval](t, r)
	if a.Subject != "notes.txt" || !strings.Contains(a.Diff, "+A line from Codex") {
		t.Fatalf("%+v", a)
	}
	_ = r.Approve(a.ID, provider.Allow)
	r.end(t)
	if b, _ := os.ReadFile(filepath.Join(r.dir, "notes.txt")); string(b) != "one\nA line from Codex\n" {
		t.Errorf("%q", b)
	}
	_ = r.Send("edit", "")
	if a = faketest.Next[provider.Approval](t, r); a.Session == "" {
		t.Errorf("%+v", a)
	}
	_ = r.Approve(a.ID, provider.AllowSession)
	r.end(t)
	_ = r.Send("edit", "")
	if ev, _ := r.end(t); last(ev) != "I added a line to `notes.txt`." || find[provider.Approval](ev) != nil {
		t.Errorf("asked again after a yes for the session: %+v", ev)
	}
}

func TestOtherRequests(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("question", "")
	q := faketest.Next[provider.Question](t, r)
	if len(q.Items) != 2 || !q.Items[1].Secret {
		t.Fatalf("%+v", q)
	}
	_ = r.Reply(q.ID, map[string][]string{"q1": {"Login"}, "q2": {"plugh"}})
	if ev, _ := r.end(t); !strings.Contains(last(ev), `"q1":{"answers":["Login"]}`) {
		t.Errorf("%q", last(ev))
	}
	_ = r.Send("access", "")
	a := faketest.Next[provider.Approval](t, r)
	if !strings.Contains(a.Subject, "Use the network") || !strings.Contains(a.Subject, "/etc") {
		t.Fatalf("%+v", a)
	}
	_ = r.Approve(a.ID, provider.Deny)
	if ev, _ := r.end(t); last(ev) != `Got {"permissions":{},"scope":"turn"}` {
		t.Errorf("a refusal granted something: %q", last(ev))
	}
	_ = r.Send("form", "")
	ev, _ := r.end(t)
	if n := find[provider.Notice](ev); last(ev) != `Form {"action":"decline"}` || n == nil || n.Text != provider.NoForm("tickets", "Fill this in", "") {
		t.Errorf("%q %+v", last(ev), n)
	}
	_ = r.Send("broken", "")
	if ev, _ := r.end(t); last(ev) != "Still here." {
		t.Errorf("%q", last(ev))
	}
}

// A helper can still ask when the turn that started it is over.
func TestHelperAsks(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("helper", "")
	var a provider.Approval
	var nested []string
	ended := false
	faketest.Until(t, r, "the helper's question and the end of the turn", func(e provider.Event) bool {
		switch e := e.(type) {
		case provider.Approval:
			a = e
		case provider.ToolStarted:
			if e.Nested {
				nested = append(nested, e.Title)
			}
		case provider.TurnEnded:
			ended = true
		}
		return ended && a.ID != ""
	})
	if a.Subject != "notes.txt" || !strings.Contains(a.Diff, "+A line from a helper") || a.Reason != "A helper agent asks for this." || a.OnlyNo {
		t.Errorf("%+v", a)
	}
	if !slices.Equal(nested, []string{"Helper helper_one: started", "Edit notes.txt"}) {
		t.Errorf("%q", nested)
	}
	if err := r.Approve(a.ID, provider.Allow); err != nil {
		t.Fatal(err)
	}
	faketest.Until(t, r, "the end of the helper", func(e provider.Event) bool {
		s, ok := e.(provider.ToolStarted)
		return ok && s.Title == "Helper helper_one: completed"
	})
	if b, _ := os.ReadFile(filepath.Join(r.dir, "notes.txt")); !strings.Contains(string(b), "A line from a helper") {
		t.Errorf("%q", b)
	}
}

func TestExternalTool(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	for _, c := range []struct {
		d    provider.Decision
		want string
	}{{provider.Deny, "The ticket: failed."}, {provider.Allow, "The ticket: completed."}, {provider.AllowSession, "The ticket: completed."}} {
		_ = r.Send("tool", "")
		a := faketest.Next[provider.Approval](t, r)
		if a.Question != "Use this tool?" || !strings.HasPrefix(a.Subject, "tickets: create_ticket\n") || !strings.Contains(a.Subject, `"title": "Fix the login"`) || a.Session == "" {
			t.Fatalf("%+v", a)
		}
		_ = r.Approve(a.ID, c.d)
		if ev, _ := r.end(t); last(ev) != c.want {
			t.Errorf("decision %d: %q", c.d, last(ev))
		}
	}
	_ = r.Send("tool", "")
	if ev, _ := r.end(t); last(ev) != "The ticket: completed." || find[provider.Approval](ev) != nil {
		t.Errorf("asked again after a yes for the session: %+v", ev)
	}
}

// What is typed into a shell is asked about where Codex asks, and always shown.
func TestTypingIntoAShell(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("shell", "")
	_ = r.Approve(faketest.Next[provider.Approval](t, r).ID, provider.Allow)
	a := faketest.Next[provider.Approval](t, r)
	if a.Question != "Send this to a running command?" || !strings.Contains(a.Subject, "echo changed") || !strings.Contains(a.Reason, "It goes to: /bin/bash -lc 'bash'") {
		t.Errorf("%+v", a)
	}
	_ = r.Approve(a.ID, provider.Allow)
	ev, _ := r.end(t)
	if s := find[provider.ToolStarted](ev); s == nil || s.Title != `Type "echo changed\n" into the running command` {
		t.Errorf("%+v", ev)
	}
}

// A turn that Codex begins by itself is work like any other, and can be
// stopped.
func TestGoesOnByItself(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("background", "")
	r.end(t)
	faketest.Next[provider.TurnStarted](t, r)
	faketest.Next[provider.TextDone](t, r)
	if err := r.Interrupt(); err != nil {
		t.Fatal(err)
	}
	if _, end := r.end(t); !end.Interrupted {
		t.Errorf("%+v", end)
	}
}

// What a turn started can go on without it. Only a new start of Codex ends
// that.
func TestLeftRunning(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("serve", "")
	ev, _ := r.end(t)
	if b := find[provider.Behind](ev); b == nil || len(b.Tasks) != 1 || b.Tasks[0].What != "sleep 3600" {
		t.Errorf("%+v", ev)
	}
	if find[provider.Renew](ev) != nil {
		t.Error("the server was ended although nobody asked for that")
	}
	_ = r.Interrupt()
	if n := faketest.Next[provider.Renew](t, r); !strings.Contains(n.Why, "to end the commands") {
		t.Errorf("%+v", n)
	}

	for prompt, again := range map[string]bool{"build": true, "sudden": true, "slow": false} {
		r = open(t, provider.Options{})
		faketest.Next[provider.Ready](t, r)
		_ = r.Send(prompt, "")
		faketest.Next[provider.TextDone](t, r)
		_ = r.Interrupt()
		ev, end := r.end(t)
		if (find[provider.Renew](ev) != nil) != again || !end.Interrupted {
			t.Errorf("%s: starting again should be %v: %+v", prompt, again, ev)
		}
	}
}

// A helper that began in auto keeps that, whatever the next prompt says.
func TestHelperKeepsAuto(t *testing.T) {
	r := open(t, provider.Options{Mode: provider.Auto})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("helper", "")
	r.end(t)
	_ = r.SetMode(provider.Ask)
	if n := faketest.Next[provider.Renew](t, r); !strings.Contains(n.Why, "its helpers ask first") {
		t.Errorf("%+v", n)
	}
}

// Changing the mode during a turn changes nothing for that turn, and the
// window hears of it when it is true.
func TestModeDuringATurn(t *testing.T) {
	r := open(t, provider.Options{Mode: provider.Auto})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("slow", "")
	faketest.Next[provider.TextDone](t, r)
	_ = r.SetMode(provider.Ask)
	if n := faketest.Next[provider.Notice](t, r); !strings.Contains(n.Text, "keeps working in auto until this turn ends") {
		t.Errorf("%+v", n)
	}
	_ = r.Interrupt()
	ev, _ := r.end(t)
	if m := find[provider.ModeChanged](ev); m == nil || m.Mode != provider.Ask {
		t.Errorf("%+v", ev)
	}
	_ = r.Send("run ls", "")
	_ = r.Approve(faketest.Next[provider.Approval](t, r).ID, provider.Deny)
	r.end(t)
}

// Codex can ask something and go on. The answer reaches the running turn, and
// when that is over, a new one.
func TestAsksAndGoesOn(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("later", "")
	q := faketest.Next[provider.Question](t, r)
	if len(q.Items) != 1 || q.Items[0].Text != "Which colour should it have?" || len(q.Items[0].Options) != 2 || q.Items[0].Options[1].Label != "Green" {
		t.Fatalf("%+v", q)
	}
	answer := map[string][]string{q.Items[0].ID: {"Green"}}
	if err := r.Reply(q.ID, answer); err != nil {
		t.Fatal(err)
	}
	if ev, _ := r.end(t); last(ev) != "While I worked you said: Which colour should it have?\nGreen" {
		t.Errorf("%q", last(ev))
	}
	if n := len(r.told(t, "turn/start")); n != 1 {
		t.Errorf("%d prompts, but the answer belongs into the running turn", n)
	}

	_ = r.Send("later end", "")
	q = provider.Question{}
	ev, _ := r.end(t)
	if p := find[provider.Question](ev); p != nil {
		q = *p
	}
	if find[provider.Closed](ev) != nil {
		t.Error("the question was closed with the turn")
	}
	if err := r.Reply(q.ID, answer); err != nil {
		t.Fatal(err)
	}
	if ev, _ := r.end(t); last(ev) != "You said: **Which colour should it have?\nGreen**" {
		t.Errorf("%q", last(ev))
	}
}

// The turn can end just before the answer arrives.
func TestAnswerAfterTheTurn(t *testing.T) {
	w := wire(t, provider.Ask)
	w.hear(`{"method":"turn/started","params":{"threadId":"me","turn":{"id":"t1"}}}
		{"method":"item/completed","params":{"threadId":"me","item":{"type":"agentMessage","id":"m","text":"Which?","delivery":"async","questions":[{"title":"Which?","options":null}]}}}`)
	w.expect(provider.TurnStarted{}, provider.TextDone{ID: "m", Text: "Which?"}, provider.Question{ID: "ask:m", Items: []provider.QuestionItem{{ID: "1", Text: "Which?"}}})
	_ = w.Reply("ask:m", map[string][]string{"1": {"That"}})
	w.expectSent(`{"id":1,"method":"turn/steer","params":{"expectedTurnId":"t1","input":[{"text":"Which?\nThat","type":"text"}],"threadId":"me"}}`)
	w.hear(`{"method":"turn/completed","params":{"threadId":"me","turn":{"id":"t1","status":"completed"}}}
		{"id":1,"error":{"code":-32600,"message":"no active turn to steer"}}`)
	if s := w.sent(); !strings.Contains(s, `"turn/start"`) || !strings.Contains(s, `Which?\nThat`) {
		t.Errorf("the answer was lost: %s", s)
	}
}

func TestShortened(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("compact", "")
	ev, _ := r.end(t)
	if n := find[provider.Notice](ev); n == nil || !strings.Contains(n.Text, "shortened the earlier conversation") {
		t.Errorf("%+v", ev)
	}
}

func TestInterruptFailCrash(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("run sleep 100", "")
	a := faketest.Next[provider.Approval](t, r)
	_ = r.Interrupt()
	if _, end := r.end(t); !end.Interrupted {
		t.Errorf("%+v", end)
	}
	// Codex takes its question back only after the end of the turn.
	if c := faketest.Next[provider.Closed](t, r); c.ID != a.ID {
		t.Errorf("%+v", c)
	}
	_ = r.Send("fail", "")
	ev, end := r.end(t)
	if !strings.Contains(end.Err, "stream disconnected") {
		t.Errorf("%+v", end)
	}
	if s := find[provider.Status](ev); s == nil || s.Text != "Reconnecting, 1 of 2: stream closed" {
		t.Errorf("%+v", ev)
	}
	if d := find[provider.TextDone](ev); d == nil || d.ID != "cut-0" || d.Text != "" {
		t.Errorf("the message that was cut off stays: %+v", d)
	}
	for _, e := range ev {
		if d, ok := e.(provider.TextDone); ok && d.ID == "cut-1" {
			t.Error("half an answer is gone, and no other one came")
		}
	}
	_ = r.Send("signout", "")
	if ev, _ := r.end(t); find[provider.SignedOut](ev) == nil {
		t.Errorf("%+v", ev)
	}
	_ = r.Send("crash", "")
	if _, end := r.end(t); end.Err == "" {
		t.Error("no reason given")
	}
	if e := faketest.Next[provider.Exited](t, r); !strings.Contains(e.Err, "crashed on purpose") {
		t.Errorf("%+v", e)
	}
}

func TestResume(t *testing.T) {
	r := open(t, provider.Options{Resume: "019f0000-0000-7000-8000-000000000001"})
	faketest.Next[provider.Ready](t, r)
	if r.ID() == "" {
		t.Error("the conversation was not resumed")
	}
	r = open(t, provider.Options{Resume: "gone"})
	if n := faketest.Next[provider.Lost](t, r); !strings.Contains(n.Why, "no rollout found") {
		t.Errorf("%+v", n)
	}
	faketest.Next[provider.Ready](t, r)
	if r.ID() != "" {
		t.Error("it goes on with a conversation that is gone")
	}
}

func TestLatest(t *testing.T) {
	r := open(t, provider.Options{Latest: true}, "FAKE_EARLIER=1")
	faketest.Next[provider.Ready](t, r)
	if r.ID() != "019f0000-0000-7000-8000-000000000001" {
		t.Errorf("not the conversation last used in this folder: %q", r.ID())
	}
	r = open(t, provider.Options{Latest: true})
	faketest.Next[provider.Ready](t, r)
	if r.ID() != "" {
		t.Error("nothing to resume, but it has an id")
	}
}

func TestSignedOut(t *testing.T) {
	r := open(t, provider.Options{}, "FAKE_SIGNED_OUT=1")
	faketest.Next[provider.SignedOut](t, r)
}

func TestPermissionsNeverHides(t *testing.T) {
	got := permissions(json.RawMessage(`{"network":{"enabled":true},"newThing":{"x":1},"fileSystem":null}`))
	if got != "Use the network\nnewThing: {\"x\":1}" {
		t.Errorf("%q", got)
	}
}

func TestCLIArgs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	both := profiles(rulesFor(provider.Ask), provider.Options{Dir: "/a"})[1]
	for _, part := range []string{AskProfile + `={filesystem={":minimal"="read",`, `":workspace_roots"={"."="read"}},network={enabled=false}},` + AutoProfile + `={`,
		`,":tmpdir"="write",":slash_tmp"="write",":workspace_roots"={"."="write",".git"="read",".codex"="read",".agents"="read"}},network={enabled=false}}}`} {
		if !strings.Contains(both, part) {
			t.Errorf("%s is not in %s", part, both)
		}
	}
	want := `resume --ask-for-approval on-request -c approvals_reviewer="user" -c ` + both + ` -c default_permissions="` + AskProfile + `" --model m -c projects={"/a \"b\""={trust_level="untrusted"}} abc`
	if a := strings.Join(CLIArgs(provider.Options{Resume: "abc", Model: "m", Mode: provider.Ask, Dir: `/a "b"`, Limited: true}), " "); a != want {
		t.Error(a)
	}
	want = `--ask-for-approval on-request -c approvals_reviewer="auto_review" -c ` + both + ` -c default_permissions="` + AutoProfile + `" -c projects={"/a"={trust_level="trusted"}}`
	if a := strings.Join(CLIArgs(provider.Options{Mode: provider.Auto, Dir: "/a"}), " "); a != want {
		t.Error(a)
	}
}

// Codex thinks as much as the person said in its own settings. Only when they
// said nothing it thinks more than the least.
func TestEffort(t *testing.T) {
	r := open(t, provider.Options{}, "FAKE_EFFORT=high")
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("one", "")
	r.end(t)
	_ = r.SetModel("gpt-5.6-mini")
	_ = r.Send("two", "")
	r.end(t)
	if got := strings.Join(r.told(t, "turn/start"), "\n"); strings.Contains(got, `"effort"`) {
		t.Error(got)
	}

	r = open(t, provider.Options{Model: "gpt-5.6-mini"})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("one", "")
	r.end(t)
	if got := strings.Join(r.told(t, "turn/start"), "\n"); strings.Contains(got, `"effort"`) {
		t.Errorf("by itself it thinks enough: %s", got)
	}
}

// A Codex that doesn't say that it goes by the app's rules gets nothing to do.
func TestOtherRules(t *testing.T) {
	r := open(t, provider.Options{}, "FAKE_RULES=:danger-full-access")
	if n := faketest.Next[provider.Notice](t, r); !n.Bad || !strings.Contains(n.Text, "did not take the rules") {
		t.Errorf("%+v", n)
	}
	if err := r.Send("one", ""); err == nil || len(r.told(t, "turn/start")) > 0 {
		t.Error("it got a prompt")
	}
}

// Codex also goes by what the person said about the folders above, and about the
// repository that a copy belongs to.
func TestTrustAbove(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{"main/.git/HEAD": "", "copy/.git": "gitdir: " + root + "/main/.git/worktrees/copy\n", "copy/a/b/x": ""} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := trust(filepath.Join(root, "copy", "a", "b"), true)[1]
	want := "projects={"
	for i, name := range []string{"copy/a/b", "copy/a", "copy", "main"} {
		want += strings.Repeat(",", min(i, 1)) + `"` + root + "/" + name + `"={trust_level="untrusted"}`
	}
	if want += "}"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// A tool that ends at once can be gone before the first message is written.
// The person still has to read why.
func TestEndsAtOnce(t *testing.T) {
	tool := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\necho 'config.toml line 3: unknown variant' >&2\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		t.Run("", func(t *testing.T) {
			t.Parallel() // so that some are slow
			s, err := Start(provider.Options{Command: tool, Dir: t.TempDir(), Env: os.Environ()})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if e := faketest.Next[provider.Exited](t, s); !strings.Contains(e.Err, "line 3") {
				t.Errorf("%+v", e)
			}
		})
	}
}

// One that only plans gets none of the person's MCP servers, and its sandbox
// comes from its own profile. What it asks for beyond that is refused, and
// the person is not asked.
func TestPlanner(t *testing.T) {
	r := open(t, provider.Options{Mode: provider.Ask, Brief: "You only plan."})
	faketest.Next[provider.Ready](t, r)
	for _, p := range []string{"run rm -rf x", "edit", "access", "form", "tool"} {
		_ = r.Send(p, "")
		if ev, _ := r.end(t); find[provider.Approval](ev) != nil || find[provider.Question](ev) != nil {
			t.Errorf("%s: %#v", p, ev)
		}
	}
	var start, turn struct {
		Params map[string]any `json:"params"`
	}
	for l := range strings.Lines(r.sent(t)) {
		for method, to := range map[string]any{`"thread/start"`: &start, `"turn/start"`: &turn} {
			if strings.Contains(l, method) {
				_ = json.Unmarshal([]byte(l), to)
			}
		}
	}
	c, _ := json.Marshal(start.Params["config"])
	want := `{"features":{"apps":false,"plugins":false},"include_permissions_instructions":false,` +
		`"mcp_servers":{"tickets":{"enabled":false}}}`
	if string(c) != want || start.Params["baseInstructions"] != "You only plan." {
		t.Errorf("%s", c)
	}
	if start.Params["sandbox"] != nil || turn.Params["sandboxPolicy"] != nil || turn.Params["approvalPolicy"] != approval {
		t.Errorf("another sandbox than its own: %+v, %+v", start.Params, turn.Params)
	}
}

// Settings of the person can send Codex's requests to another company.
func TestRequestsThatGoElsewhere(t *testing.T) {
	const by = "model_provider in your settings for Codex"
	for name, c := range map[string]struct {
		id, config string
		want       provider.Detour
	}{
		"nothing":                 {"", `{}`, provider.Detour{}},
		"another address":         {"openai", `{"openai_base_url": "http://me:made-up@localhost:1/v1?key=made-up"}`, provider.Detour{To: "localhost:1", From: "openai_base_url in your settings for Codex"}},
		"OpenAI's own":            {"openai", `{"openai_base_url": "https://eu.api.openai.com/v1"}`, provider.Detour{}},
		"another provider":        {"mine", `{"openai_base_url": "http://localhost:1", "model_providers": {"mine": {"base_url": "http://localhost:2"}}}`, provider.Detour{To: "localhost:2", From: by}},
		"another name for OpenAI": {"mine", `{"model_providers": {"mine": {"base_url": "https://api.openai.com/v1"}}}`, provider.Detour{}},
		"one that Codex knows":    {"oll\x1b[31mama", `{"model_providers": {}}`, provider.Detour{To: "“ollama”", From: by}},
	} {
		r := open(t, provider.Options{}, "FAKE_PROVIDER="+c.id, "FAKE_CONFIG="+c.config)
		if d := faketest.Next[provider.Ready](t, r).Detour; d != c.want {
			t.Errorf("%s: %+v, want %+v", name, d, c.want)
		}
	}
}
