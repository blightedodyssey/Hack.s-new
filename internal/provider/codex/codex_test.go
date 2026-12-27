package codex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

type run struct {
	*Session
	dir, log string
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

func TestTurn(t *testing.T) {
	r := open(t, provider.Options{})
	if err := r.Send("too early"); err == nil {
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
	if len(ready.Models) != 2 || ready.Plan != "plus" || ready.Model != "gpt-5.6-codex" {
		t.Fatalf("%+v", ready)
	}
	if len(limits.Windows) != 2 || limits.Windows[0].Name != "5h" || limits.Windows[0].Used != 0.31 || limits.Windows[1].Name != "7d" {
		t.Fatalf("%+v", limits)
	}
	if r.ID() != "" {
		t.Error("there is nothing to resume yet")
	}
	_ = r.Send("hello")
	ev, end := r.end(t)
	if end.Err != "" || last(ev) != "You said: **hello**" {
		t.Fatalf("%+v %q", end, last(ev))
	}
	if r.ID() == "" {
		t.Error("no id to resume")
	}
	in := r.sent(t)
	if !strings.Contains(in, `"approvalPolicy":"untrusted"`) || !strings.Contains(in, `"approvalsReviewer":"user"`) || strings.Contains(in, "auto_review") {
		t.Error("ask mode was not sent to Codex")
	}
	_ = r.SetMode(provider.Auto)
	_ = r.SetModel("gpt-5.6-mini")
	_ = r.Send("again")
	r.end(t)
	l := strings.Split(strings.TrimSpace(r.sent(t)), "\n")
	if s := l[len(l)-1]; !strings.Contains(s, `"auto_review"`) || !strings.Contains(s, `"gpt-5.6-mini"`) {
		t.Errorf("the next turn did not carry the new mode and model: %s", s)
	}
}

func TestApproval(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	for _, c := range []struct {
		d    provider.Decision
		want string
	}{{provider.Allow, "Done. The command ran."}, {provider.Deny, "Okay, I did not run it."}, {provider.AllowSession, "Done. The command ran."}} {
		_ = r.Send("run go test ./auth")
		a := faketest.Next[provider.Approval](t, r)
		if a.Subject != "/bin/bash -lc 'go test ./auth'" || a.Reason == "" {
			t.Fatalf("%+v", a)
		}
		_ = r.Approve(a.ID, c.d)
		if ev, _ := r.end(t); last(ev) != c.want {
			t.Errorf("decision %d: %q", c.d, last(ev))
		}
	}
	for _, w := range []string{`{"decision":"accept"}`, `{"decision":"decline"}`, `{"decision":"acceptForSession"}`} {
		if !strings.Contains(r.sent(t), w) {
			t.Errorf("%s was not sent", w)
		}
	}
}

func TestFileChange(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = os.WriteFile(filepath.Join(r.dir, "notes.txt"), []byte("one\n"), 0o644)
	_ = r.Send("edit")
	a := faketest.Next[provider.Approval](t, r)
	if a.Subject != "notes.txt" || !strings.Contains(a.Diff, "+A line from ChatGPT") {
		t.Fatalf("%+v", a)
	}
	_ = r.Approve(a.ID, provider.Allow)
	r.end(t)
	if b, _ := os.ReadFile(filepath.Join(r.dir, "notes.txt")); string(b) != "one\nA line from ChatGPT\n" {
		t.Errorf("%q", b)
	}
}

func TestOtherRequests(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("question")
	q := faketest.Next[provider.Question](t, r)
	if len(q.Items) != 2 || !q.Items[1].Secret {
		t.Fatalf("%+v", q)
	}
	_ = r.Reply(q.ID, map[string][]string{"q1": {"Login"}, "q2": {"plugh"}})
	if ev, _ := r.end(t); !strings.Contains(last(ev), `"q1":{"answers":["Login"]}`) {
		t.Errorf("%q", last(ev))
	}
	_ = r.Send("access")
	a := faketest.Next[provider.Approval](t, r)
	if !strings.Contains(a.Subject, "Use the network") || !strings.Contains(a.Subject, "/etc") {
		t.Fatalf("%+v", a)
	}
	_ = r.Approve(a.ID, provider.Deny)
	if ev, _ := r.end(t); last(ev) != `Got {"permissions":{},"scope":"turn"}` {
		t.Errorf("a refusal granted something: %q", last(ev))
	}
	_ = r.Send("form")
	if ev, _ := r.end(t); last(ev) != `Form {"action":"decline"}` {
		t.Errorf("%q", last(ev))
	}
	_ = r.Send("broken")
	if ev, _ := r.end(t); last(ev) != "Still here." {
		t.Errorf("%q", last(ev))
	}
	_ = r.Send("helper")
	ev, _ := r.end(t)
	nested := false
	for _, e := range ev {
		if s, ok := e.(provider.ToolStarted); ok && s.Nested {
			nested = true
		}
	}
	if !nested {
		t.Error("the helper's step was not marked")
	}
}

func TestInterruptFailCrash(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	_ = r.Send("run sleep 100")
	a := faketest.Next[provider.Approval](t, r)
	_ = r.Interrupt()
	if c := faketest.Next[provider.Closed](t, r); c.ID != a.ID {
		t.Errorf("%+v", c)
	}
	if _, end := r.end(t); !end.Interrupted {
		t.Errorf("%+v", end)
	}
	_ = r.Send("fail")
	if _, end := r.end(t); !strings.Contains(end.Err, "stream disconnected") {
		t.Errorf("%+v", end)
	}
	_ = r.Send("crash")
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
	if n := faketest.Next[provider.Notice](t, r); !strings.Contains(n.Text, "new one") {
		t.Errorf("%+v", n)
	}
	faketest.Next[provider.Ready](t, r)
}

func TestLatest(t *testing.T) {
	r := open(t, provider.Options{Latest: true}, "FAKE_EARLIER=1")
	faketest.Next[provider.Ready](t, r)
	if r.ID() == "" {
		t.Error("the earlier conversation in this folder was not found")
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
	want := `resume --ask-for-approval untrusted --sandbox workspace-write -c approvals_reviewer="user" --model m abc`
	if a := strings.Join(CLIArgs("abc", "m", provider.Ask), " "); a != want {
		t.Error(a)
	}
}
