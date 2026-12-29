package claude

import (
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
	log string
}

func open(t *testing.T, o provider.Options, env ...string) run {
	t.Helper()
	r := run{log: t.TempDir()}
	if o.Command == "" {
		o.Command = filepath.Join(faketest.Tools(t), "claude")
	}
	if o.Dir == "" {
		o.Dir = t.TempDir()
	}
	if o.Env == nil {
		o.Env = append(append(os.Environ(), "FAKE_LOG="+r.log), env...)
	}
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

// got waits until the stand-in was sent something. It writes that down a
// moment after Border-line sent it.
func (r run) got(t *testing.T, text string) {
	t.Helper()
	for limit := time.Now().Add(10 * time.Second); !strings.Contains(r.read(t, "claude.in"), text); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("the tool was never sent %q", text)
		}
	}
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
	if rd := faketest.Next[provider.Ready](t, r); len(rd.Models) != 3 {
		t.Fatalf("ready: %+v", rd)
	}
	l := faketest.Next[provider.Limits](t, r)
	if len(l.Windows) != 2 || l.Windows[0].Name != "5h" || l.Windows[0].Used != 0.06 || l.Windows[1].Used != 0.05 || l.Windows[0].Resets.IsZero() {
		t.Fatalf("limits: %+v", l)
	}
	if r.ID() != "" {
		t.Error("there is nothing to resume yet")
	}
	if err := r.Send("hello", ""); err != nil {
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
	_ = r.Send("limits", "")
	if l = faketest.Next[provider.Limits](t, r); l.Windows[0].Used != 0.42 || l.Windows[1].Used != 0.05 {
		t.Errorf("limits after an update: %+v", l)
	}
}

func TestQuestion(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("question", "")
	q := faketest.Next[provider.Question](t, r)
	if len(q.Items) != 2 || !q.Items[1].Many || q.Items[0].Options[0] != (provider.Option{Label: "Sand", About: "Warm and calm", Preview: "+------+\n| sand |\n+------+"}) {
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
	_ = r.Send("slow", "")
	faketest.Next[provider.TextDone](t, r)
	_ = r.Interrupt()
	if _, end := r.end(t); !end.Interrupted || end.Err != "" {
		t.Errorf("%+v", end)
	}
	_ = r.Send("withdraw", "")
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

// Claude Code can change its mode by itself. The tile never shows a stricter
// one than it is in.
func TestModeThatChangedByItself(t *testing.T) {
	const status = `raw {"type":"system","subtype":"status","permissionMode":`
	modes := func(ev []provider.Event) (out []provider.ModeChanged) {
		for _, e := range ev {
			if m, ok := e.(provider.ModeChanged); ok {
				out = append(out, m)
			}
		}
		return out
	}
	until := func(r run, text string) []provider.Event {
		return faketest.Until(t, r, "a notice", func(e provider.Event) bool {
			n, ok := e.(provider.Notice)
			return ok && strings.Contains(n.Text, text)
		})
	}

	r := open(t, provider.Options{})
	_ = r.Send(status+`"acceptEdits"}`, "")
	ev := until(r, "acceptEdits")
	if got := modes(ev); !slices.Equal(got, []provider.ModeChanged{{Mode: provider.Auto}, {Mode: provider.Ask}}) {
		t.Errorf("put back: %+v", got)
	}
	r.got(t, `"mode":"default"`)

	// The next turn says it too.
	r = open(t, provider.Options{})
	_ = r.Send(`raw {"type":"system","subtype":"init","permissionMode":"bypassPermissions"}`, "")
	until(r, "bypassPermissions")

	// When Claude Code refuses, the tile goes on showing what is true, and
	// the mode that the person chose is not forgotten.
	r = open(t, provider.Options{})
	faketest.Next[provider.Limits](t, r) // two requests so far
	_ = r.Send(status+`"acceptEdits"}`+"\n"+`{"type":"control_response","response":{"subtype":"error","request_id":"borderline-3","error":"no"}}`+
		"\n"+`{"type":"system","subtype":"status","permissionMode":"acceptEdits"}`, "")

	ev = until(r, "acceptEdits")
	if got := modes(ev); !slices.Equal(got, []provider.ModeChanged{{Mode: provider.Auto}, {Mode: provider.Auto, Refused: "no"}, {Mode: provider.Ask}}) {
		t.Errorf("refused: %+v", got)
	}

	// Planning allows less for a while, and is nothing to put back.
	r = open(t, provider.Options{})
	_ = r.Send(status+`"plan"}`+"\n"+`{"type":"system","subtype":"status","permissionMode":"default"}`, "")
	if ev, _ = r.end(t); len(modes(ev)) != 0 || count[provider.Notice](ev) != 0 {
		t.Errorf("planning: %#v", ev)
	}

	// Its newer name for the mode that asks is no change either.
	r = open(t, provider.Options{})
	_ = r.Send(status+`"manual"}`, "")
	if ev, _ = r.end(t); len(modes(ev)) != 0 || count[provider.Notice](ev) != 0 {
		t.Errorf("the same mode with its other name: %#v", ev)
	}

	// Asking first is never undone, that would allow more.
	for _, name := range []string{"default", "manual"} {
		r = open(t, provider.Options{Mode: provider.Auto})
		faketest.Next[provider.ModeChanged](t, r)
		_ = r.Send(status+`"`+name+`"}`, "")
		ev = until(r, "asks first again")
		if got := modes(ev); !slices.Equal(got, []provider.ModeChanged{{Mode: provider.Ask}}) {
			t.Errorf("left auto for %s: %+v", name, got)
		}
		r.end(t)
		if n := strings.Count(r.read(t, "claude.in"), "set_permission_mode"); n != 1 {
			t.Errorf("%s: the mode was set %d times", name, n)
		}
	}
}

// The person can choose a mode while Claude Code still starts.
func TestModeChosenWhileStarting(t *testing.T) {
	r := open(t, provider.Options{Mode: provider.Auto, Command: script(t, "sleep 0.3; exit 0")})
	if err := r.SetMode(provider.Ask); err != nil {
		t.Fatal(err)
	}
	faketest.Next[provider.Ready](t, r)
	if m := faketest.Next[provider.ModeChanged](t, r); m != (provider.ModeChanged{Mode: provider.Ask}) {
		t.Errorf("%+v", m)
	}
	r.alone(t)
	if strings.Contains(r.read(t, "claude.in"), `"mode":"auto"`) {
		t.Error("auto was turned on after the person had chosen to be asked")
	}
}

func TestModels(t *testing.T) {
	r := open(t, provider.Options{Model: "opus"})
	_ = r.SetModel("haiku")
	if m := faketest.Next[provider.ModelChanged](t, r); m != (provider.ModelChanged{Model: "claude-haiku-5-5", Answer: true, For: "haiku"}) {
		t.Errorf("%+v", m)
	}
	_ = r.SetModel("gone")
	ev := faketest.Until(t, r, "an answer", func(e provider.Event) bool { _, ok := e.(provider.ModelChanged); return ok })
	if m := ev[len(ev)-1]; m != (provider.ModelChanged{Model: "claude-haiku-5-5", Answer: true, For: "gone", Refused: "Model 'gone' not found"}) {
		t.Errorf("%+v", m)
	}
	if n := count[provider.Notice](ev); n != 0 {
		t.Errorf("a refusal gave %d notices as well", n)
	}
	r.alone(t)

	// It can change by itself, such as when the first one is overloaded.
	_ = r.Send(`raw {"type":"system","subtype":"init","model":"claude-other","session_id":"another"}`, "")
	if m := faketest.Next[provider.ModelChanged](t, r); m.Model != "claude-other" {
		t.Errorf("%+v", m)
	}
	if r.ID() != "another" {
		t.Errorf("the conversation to resume is %q", r.ID())
	}

	r = open(t, provider.Options{Resume: "before"})
	if r.ID() != "before" {
		t.Errorf("the conversation to resume is %q", r.ID())
	}
	r.alone(t)
	if a := r.read(t, "claude.args"); !strings.Contains(a, "--resume before") || strings.Contains(a, "--session-id") {
		t.Errorf("resumed with %q", a)
	}
}

func TestCrash(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("crash", "")
	if _, end := r.end(t); end.Err == "" {
		t.Error("the turn ended without saying why")
	}
	if e := faketest.Next[provider.Exited](t, r); !strings.Contains(e.Err, "crashed on purpose") {
		t.Errorf("%+v", e)
	}
	if err := r.Send("hello", ""); err != provider.ErrGone {
		t.Errorf("sending to a dead tool gave %v", err)
	}
}

func TestOddMessages(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("broken", "")
	ev, end := r.end(t)
	if last(ev) != "Still here." || end.Err != "" {
		t.Errorf("%q, %+v", last(ev), end)
	}
	if !slices.Contains(ev, provider.Event(provider.Notice{Text: provider.NotShown("Claude Code", "something_new")})) {
		t.Errorf("nobody heard of the refusal: %+v", ev)
	}
	r.got(t, "does not support this request")
}

// Border-line has no place for what an MCP server wants from the person, and
// says so to both.
func TestForms(t *testing.T) {
	r := open(t, provider.Options{})
	for prompt, notice := range map[string]string{
		"form":    provider.NoForm("tickets", "Fill this in", ""),
		"address": provider.NoForm("tickets", "Sign in", "https://tickets.example/in"),
	} {
		_ = r.Send(prompt, "")
		ev, _ := r.end(t)
		if last(ev) != `Form {"action":"decline"}` || !slices.Contains(ev, provider.Event(provider.Notice{Text: notice})) {
			t.Errorf("%s: %q, %+v", prompt, last(ev), ev)
		}
	}
}

// closes makes sure that closing does not wait for a tool that would go on for
// an hour. It gives the tool two seconds, and the rest of the time here is for
// a busy computer.
func closes(t *testing.T, r run) {
	t.Helper()
	done := make(chan struct{})
	go func() { r.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("closing waits for the tool")
	}
}

func TestStuckToolIsStopped(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("stuck", "")
	faketest.Next[provider.TextDone](t, r)
	closes(t, r)
	select {
	case <-time.After(10 * time.Second):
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

func TestCLIArgs(t *testing.T) {
	if a := strings.Join(CLIArgs("abc", "opus", provider.Ask, nil, true), " "); a != `--permission-mode default --model opus --settings={"useAutoModeDuringPlan":false} --setting-sources=user --resume abc` {
		t.Error(a)
	}
	if a := strings.Join(CLIArgs("", "", provider.Auto, nil, false), " "); a != "--permission-mode auto" {
		t.Error(a)
	}
}

// See TestRealApart and TestRealPlanAsks for what these do.
func TestApart(t *testing.T) {
	for want, o := range map[string]provider.Options{
		`--settings={"useAutoModeDuringPlan":false} --session-id x`:                                                                         {},
		`--settings={"crossSessionInbound":"refuse","useAutoModeDuringPlan":false} --session-id x`:                                          {Apart: true},
		`--settings={"crossSessionInbound":"refuse","useAutoModeDuringPlan":false} --disallowedTools SendMessage,ListAgents --session-id x`: {Apart: true, Alone: true},
	} {
		if a := strings.Join(Args(o, "x"), " "); !strings.HasSuffix(a, "--permission-mode default "+want) {
			t.Errorf("%q for %+v", a, o)
		}
	}
}

func TestServersThatDidNotStart(t *testing.T) {
	r := open(t, provider.Options{})
	how := func(gone, far string) string {
		return `{"type":"system","subtype":"init","mcp_servers":[{"name":"gone","status":"` + gone + `"},{"name":"far","status":"` + far + `"},{"name":"claude.ai Far Too","status":"` + far + `"},{"name":"fine","status":"connected"}]}`
	}
	_ = r.Send("raw "+how("pending", "needs-auth")+"\n"+how("failed", "needs-auth")+"\n"+how("failed", "connected"), "")
	ev, _ := r.end(t)
	var got []string
	for _, e := range ev {
		if n, ok := e.(provider.Notice); ok {
			got = append(got, n.Text)
		}
	}
	want := []string{
		"Claude Code goes on without MCP servers that need a sign-in: far, Far Too. To sign in, type /mcp in its own CLI.",
		"Claude Code goes on without MCP servers that did not start: gone.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
