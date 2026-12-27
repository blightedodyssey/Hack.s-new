package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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
	o.Command, o.Dir = filepath.Join(faketest.Tools(t), "claude"), r.dir
	o.Env = append(append(os.Environ(), "FAKE_LOG="+r.log), env...)
	s, err := Start(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	r.Session = s
	return r
}

func (r run) read(t *testing.T, name string) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(r.log, name))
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
	r := open(t, provider.Options{Model: "opus"})
	if rd := faketest.Next[provider.Ready](t, r); len(rd.Models) != 3 || rd.Plan != "Claude Max" {
		t.Fatalf("ready: %+v", rd)
	}
	l := faketest.Next[provider.Limits](t, r)
	if len(l.Windows) != 2 || l.Windows[0].Name != "5h" || l.Windows[0].Used != 0.06 || l.Windows[1].Used != 0.05 || l.Windows[0].Resets.IsZero() {
		t.Fatalf("limits: %+v", l)
	}
	if r.ID() != "" {
		t.Error("there is nothing to resume yet")
	}
	if err := r.Send("hello"); err != nil {
		t.Fatal(err)
	}
	ev, end := r.end(t)
	if end.Err != "" || end.Interrupted || last(ev) != "You said: **hello**" {
		t.Fatalf("%+v, %q", end, last(ev))
	}
	streamed := ""
	for _, e := range ev {
		if d, ok := e.(provider.Text); ok {
			streamed += d.Delta
		}
	}
	if streamed != last(ev) {
		t.Errorf("streamed %q", streamed)
	}
	args := r.read(t, "claude.args")
	for _, want := range []string{"--permission-mode default", "--permission-prompt-tool stdio", "--model opus", "--session-id " + r.ID()} {
		if !strings.Contains(args, want) {
			t.Errorf("arguments %q lack %q", args, want)
		}
	}
	_ = r.Send("limits")
	if l = faketest.Next[provider.Limits](t, r); l.Windows[0].Used != 0.42 || l.Windows[1].Used != 0.05 {
		t.Errorf("limits after an update: %+v", l)
	}
}

func TestApproval(t *testing.T) {
	r := open(t, provider.Options{})
	for _, c := range []struct {
		d    provider.Decision
		want string
	}{{provider.Allow, "Done. The command ran."}, {provider.Deny, "Okay, I did not run it."}, {provider.AllowSession, "Done. The command ran."}} {
		_ = r.Send("run go test ./...")
		a := faketest.Next[provider.Approval](t, r)
		if a.Subject != "go test ./..." || a.Session != "Bash: go test ./..." {
			t.Fatalf("approval: %+v", a)
		}
		if err := r.Approve(a.ID, c.d); err != nil {
			t.Fatal(err)
		}
		if err := r.Approve(a.ID, provider.Allow); err != provider.ErrStale {
			t.Errorf("a second answer gave %v", err)
		}
		ev, _ := r.end(t)
		if last(ev) != c.want {
			t.Errorf("decision %d: %q", c.d, last(ev))
		}
	}
	in := r.read(t, "claude.in")
	if strings.Contains(in, "localSettings") {
		t.Error("a rule would have been saved for good")
	}
	if n := strings.Count(in, `"destination":"session"`); n != 1 {
		t.Errorf("%d session rules sent, want 1", n)
	}
}

func TestQuestion(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("question")
	q := faketest.Next[provider.Question](t, r)
	if len(q.Items) != 2 || !q.Items[1].Many || q.Items[0].Options[0].About != "Warm and calm" {
		t.Fatalf("%+v", q)
	}
	_ = r.Reply(q.ID, map[string][]string{q.Items[0].ID: {"Mint"}, q.Items[1].ID: {"Header", "Border"}})
	ev, _ := r.end(t)
	if want := `You said {"Which color should it be?":"Mint","Which parts?":"Header, Border"}`; last(ev) != want {
		t.Errorf("got %q", last(ev))
	}
}

func TestInterruptAndWithdraw(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("slow")
	faketest.Next[provider.TextDone](t, r)
	_ = r.Interrupt()
	if _, end := r.end(t); !end.Interrupted || end.Err != "" {
		t.Errorf("%+v", end)
	}
	_ = r.Send("withdraw")
	a := faketest.Next[provider.Approval](t, r)
	if c := faketest.Next[provider.Closed](t, r); c.ID != a.ID {
		t.Errorf("closed %q, asked %q", c.ID, a.ID)
	}
	if err := r.Approve(a.ID, provider.Allow); err != provider.ErrStale {
		t.Errorf("approving a withdrawn request gave %v", err)
	}
}

func TestModes(t *testing.T) {
	r := open(t, provider.Options{Mode: provider.Auto})
	if m := faketest.Next[provider.ModeChanged](t, r); m.Mode != provider.Auto || m.Refused != "" {
		t.Fatalf("%+v", m)
	}
	_ = r.SetMode(provider.Ask)
	if m := faketest.Next[provider.ModeChanged](t, r); m.Mode != provider.Ask {
		t.Fatalf("%+v", m)
	}
	r = open(t, provider.Options{Mode: provider.Auto}, "FAKE_NO_AUTO=1")
	if m := faketest.Next[provider.ModeChanged](t, r); m.Mode != provider.Ask || m.Refused == "" {
		t.Fatalf("a refused mode: %+v", m)
	}
}

func TestSignedOut(t *testing.T) {
	cmd := filepath.Join(faketest.Tools(t), "claude")
	env := append(os.Environ(), "FAKE_SIGNED_OUT=1", "FAKE_LOG="+t.TempDir())
	if _, err := Start(provider.Options{Command: cmd, Dir: t.TempDir(), Env: env}); err != provider.ErrSignedOut {
		t.Errorf("starting while signed out gave %v", err)
	}
	r := open(t, provider.Options{})
	_ = r.Send("signout")
	faketest.Next[provider.SignedOut](t, r)
}

func TestCrash(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("crash")
	if _, end := r.end(t); end.Err == "" {
		t.Error("the turn ended without saying why")
	}
	if e := faketest.Next[provider.Exited](t, r); !strings.Contains(e.Err, "crashed on purpose") {
		t.Errorf("%+v", e)
	}
	if err := r.Send("hello"); err != provider.ErrGone {
		t.Errorf("sending to a dead tool gave %v", err)
	}
}

func TestOddMessages(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("broken")
	ev, end := r.end(t)
	if last(ev) != "Still here." || end.Err != "" {
		t.Errorf("%q, %+v", last(ev), end)
	}
	if !strings.Contains(r.read(t, "claude.in"), "does not support this request") {
		t.Error("a request nobody understands got no answer")
	}
}

func TestStuckToolIsStopped(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("stuck")
	faketest.Next[provider.TextDone](t, r)
	start := time.Now()
	r.Close()
	if d := time.Since(start); d > 4*time.Second {
		t.Errorf("closing took %s", d)
	}
	select {
	case <-time.After(3 * time.Second):
		t.Error("the tool is still running")
	case <-drained(r):
	}
}

func drained(s provider.Session) chan struct{} {
	c := make(chan struct{})
	go func() {
		for range s.Events() {
		}
		close(c)
	}()
	return c
}

func TestForSession(t *testing.T) {
	for in, want := range map[string]string{
		`[{"type":"addRules","behavior":"allow","destination":"localSettings","rules":[{"toolName":"Bash","ruleContent":"npm test:*"}]}]`: "Bash: npm test:*",
		`[{"type":"addRules","behavior":"allow","rules":[{"toolName":"WebFetch"}]}]`:                                                      "every use of WebFetch",
		`[{"type":"setMode","mode":"acceptEdits"}]`:                                                                                       "file edits in this project",
		// Too broad, or not understood: not offered.
		`[{"type":"addRules","behavior":"allow","rules":[{"toolName":"Bash"}]}]`: "",
		`[{"type":"setMode","mode":"bypassPermissions"}]`:                        "",
		`[{"type":"setMode","mode":"auto"}]`:                                     "",
		`[{"type":"somethingNew"}]`:                                              "",
		`null`:                                                                   "",
	} {
		raw, got := forSession(json.RawMessage(in))
		if got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
		if want != "" && !strings.Contains(string(raw), `"destination":"session"`) {
			t.Errorf("%s: not limited to the session: %s", in, raw)
		}
	}
}

func TestApprovalShowsEverything(t *testing.T) {
	_, subject, _ := approval("/a", "Bash", json.RawMessage(`{"command":"ls","description":"List","dangerouslyDisableSandbox":true,"run_in_background":true}`))
	if !strings.Contains(subject, "dangerouslyDisableSandbox: true") || !strings.Contains(subject, "run_in_background: true") {
		t.Errorf("%q hides an option", subject)
	}
	_, subject, diff := approval("/a", "Edit", json.RawMessage(`{"file_path":"/a/b","old_string":"x","new_string":"y","replace_all":true}`))
	if !strings.Contains(subject, "replace_all: true") || !strings.Contains(diff, "-x") || !strings.Contains(diff, "+y") {
		t.Errorf("%q %q", subject, diff)
	}
	_, subject, _ = approval("/a", "mcp__db__drop", json.RawMessage(`{"table":"users"}`))
	if subject != "table: users" {
		t.Errorf("%q", subject)
	}
}

func TestCLIArgs(t *testing.T) {
	if a := strings.Join(CLIArgs("abc", "opus", provider.Ask), " "); a != "--permission-mode default --model opus --resume abc" {
		t.Error(a)
	}
	if a := strings.Join(CLIArgs("", "", provider.Auto), " "); a != "--permission-mode auto" {
		t.Error(a)
	}
}
