package claude

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

func count[E provider.Event](events []provider.Event) (n int) {
	for _, e := range events {
		if _, ok := e.(E); ok {
			n++
		}
	}
	return n
}

// said waits until Claude Code has said something, whole or in parts.
func (r run) said(t *testing.T, text string) []provider.Event {
	t.Helper()
	all := ""
	return faketest.Until(t, r, "text "+text, func(e provider.Event) bool {
		if d, ok := e.(provider.Text); ok {
			all += d.Delta
		}
		return strings.Contains(all, text)
	})
}

// alone checks that nothing of an earlier turn is left: the next one has one
// beginning, one end and its own answer.
func (r run) alone(t *testing.T) {
	t.Helper()
	_ = r.Send("and now", "")
	ev, end := r.end(t)
	if count[provider.TurnStarted](ev) != 1 || last(ev) != "You said: **and now**" || end != (provider.TurnEnded{}) {
		t.Errorf("the next turn: %d beginnings, %q, %+v", count[provider.TurnStarted](ev), last(ev), end)
	}
}

func TestWorkInTheBackground(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Limits](t, r) // the last event of the start
	_ = r.Send("background 100ms", "")
	ev, _ := r.end(t)
	if last(ev) != "I started it in the background." {
		t.Fatalf("%q", last(ev))
	}
	if got := left(ev); !slices.Equal(got, []provider.Task{{What: "Build it"}}) {
		t.Errorf("in the background: %+v", got)
	}
	if out := outputs(ev); !slices.Equal(out, []string{"It goes on in the background."}) {
		t.Errorf("Claude Code's own note is shown: %q", out)
	}
	ev, end := r.end(t)
	if got := left(ev); got != nil {
		t.Errorf("still in the background: %+v", got)
	}
	if count[provider.TurnStarted](ev) != 1 {
		t.Errorf("the turn that Claude Code started by itself has %d beginnings", count[provider.TurnStarted](ev))
	}
	if last(ev) != "The background work is fine." || end != (provider.TurnEnded{}) {
		t.Errorf("%q, %+v", last(ev), end)
	}
	r.alone(t)
}

func TestStopWorkInTheBackground(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("background 1m", "")
	r.end(t)
	r.said(t, "looking at it.")
	if err := r.Interrupt(); err != nil {
		t.Fatal(err)
	}
	if _, end := r.end(t); end != (provider.TurnEnded{Interrupted: true}) {
		t.Errorf("%+v", end)
	}
	r.alone(t)
}

// left is what goes on in the background, as told last.
func left(events []provider.Event) (out []provider.Task) {
	for _, e := range events {
		if b, ok := e.(provider.Behind); ok {
			out = b.Tasks
		}
	}
	return out
}

func outputs(events []provider.Event) (out []string) {
	for _, e := range events {
		if d, ok := e.(provider.ToolDone); ok {
			out = append(out, d.Output)
		}
	}
	return out
}

// A stop ends the commands that the turn left in the background. Those of
// earlier turns stay until there is nothing else to stop.
func TestStopEndsCommands(t *testing.T) {
	r := open(t, provider.Options{})
	gone := func(n int) {
		t.Helper()
		faketest.Until(t, r, "the end of a command", func(e provider.Event) bool {
			b, ok := e.(provider.Behind)
			return ok && len(b.Tasks) == n
		})
	}
	_ = r.Send("serve", "")
	ev, _ := r.end(t)
	server := []provider.Task{{What: "Serve the page"}}
	if got := left(ev); !slices.Equal(got, server) {
		t.Fatalf("in the background: %+v", got)
	}
	_ = r.Send("build", "")
	r.said(t, "Working on it.")
	_ = r.Interrupt()
	ev, end := r.end(t)
	if !end.Interrupted {
		t.Errorf("%+v", end)
	}
	if got := left(ev); !slices.Equal(got, server) {
		t.Errorf("the stop left %+v", got)
	}
	_ = r.Interrupt()
	gone(0)

	// One that only shows up after the stop does not get away.
	r.goesOn([]byte(`{"tasks":[{"task_id":"late","description":"Late"}]}`))
	r.got(t, `"subtype":"stop_task","task_id":"late"`)
	r.alone(t)
	r.goesOn([]byte(`{"tasks":[{"task_id":"fine","description":"Fine"}]}`))
	r.alone(t)
	if strings.Contains(r.read(t, "claude.in"), `"task_id":"fine"`) {
		t.Error("a stop still counts after the next message")
	}
}

// Claude Code takes a prompt into the turn that runs, or goes on with it in
// the next one. Either way it is answered before the turn ends.
func TestPromptDuringWorkInTheBackground(t *testing.T) {
	for name, when := range map[string]string{"same turn": "looking at it.", "next turn": "The background"} {
		t.Run(name, func(t *testing.T) {
			r := open(t, provider.Options{}, "FAKE_PACE=50ms")
			_ = r.Send("background 500ms", "")
			r.end(t)
			r.said(t, when)
			_ = r.Send("hello", "")
			ev, end := r.end(t)
			answered := slices.ContainsFunc(ev, func(e provider.Event) bool {
				d, ok := e.(provider.TextDone)
				return ok && d.Text == "You said: **hello**"
			})
			if !answered || count[provider.TurnStarted](ev) != 0 || end != (provider.TurnEnded{}) {
				t.Errorf("answered %v, %d more beginnings, %+v", answered, count[provider.TurnStarted](ev), end)
			}
			r.alone(t)
		})
	}
}

// Claude Code may not have begun with a prompt when the person stops it. Then
// it drops the prompt and sends no result.
func TestStopAtOnce(t *testing.T) {
	r := open(t, provider.Options{})
	for range 20 {
		_ = r.Send("slow", "")
		_ = r.Interrupt()
		if ev, end := r.end(t); count[provider.TurnStarted](ev) != 1 || end != (provider.TurnEnded{Interrupted: true}) {
			t.Fatalf("%+v after %#v", end, ev)
		}
	}
	r.alone(t)
}

func TestStopDropsWaitingPrompts(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("slow", "")
	r.said(t, "Working on it.")
	_ = r.Send("hello", "")
	_ = r.Interrupt()
	if ev, end := r.end(t); last(ev) != "Working on it." || end != (provider.TurnEnded{Interrupted: true}) {
		t.Errorf("%q, %+v", last(ev), end)
	}
	r.alone(t)
}

// Should a result ever leave out a prompt, a stop still ends the work on it.
func TestPromptThatNoResultNames(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	leave := func() { r.change(func(w *work) { w.prompts = []string{"left out"} }, provider.TurnEnded{}) }
	leave()
	r.later = func(f func()) { f() }
	_ = r.Interrupt()
	if _, end := r.end(t); end != (provider.TurnEnded{Interrupted: true}) {
		t.Errorf("%+v", end)
	}
	// A prompt that was sent since then goes on.
	leave()
	moment := make(chan func(), 1)
	r.later = func(f func()) { moment <- f }
	_ = r.Interrupt()
	then := <-moment
	_ = r.Send("hello", "")
	then()
	if ev, end := r.end(t); last(ev) == "" || end != (provider.TurnEnded{}) {
		t.Errorf("%+v after %#v", end, ev)
	}
	r.alone(t)
}

// scripted is a Claude Code that reads a line into $l and does what the cases
// say. $id is the number of the request in it.
func scripted(t *testing.T, cases string) run {
	t.Helper()
	tool := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\n[ \"$1\" = auth ] && exit\nwhile read -r l; do id=${l#*borderline-}; id=${id%%\\\"*}\ncase $l in\n" + cases + "\nesac; done\n"
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return open(t, provider.Options{Command: tool})
}

const (
	begins = `echo '{"type":"system","subtype":"init","session_id":"x"}'`
	stops  = `echo '{"type":"control_response","response":{"subtype":"success","request_id":"borderline-'$id'","response":{}}}'`
)

// began waits for that many turns.
func (r run) began(t *testing.T, turns int) {
	t.Helper()
	for i := 0; ; i++ {
		r.work.mu.Lock()
		n := r.work.turns
		r.work.mu.Unlock()
		if n == turns {
			return
		}
		if i > 20000 {
			t.Fatalf("%d turns began, not %d", n, turns)
		}
		time.Sleep(time.Millisecond)
	}
}

// When the end of a turn is what got lost, a stop still ends the work on it.
func TestEndThatGotLost(t *testing.T) {
	r := scripted(t, `*'"type":"user"'*) `+begins+`
		echo 'a hook {"a": {"type":"result","subtype":"success"}' ;;
	*'"interrupt"'*) echo x >>"$FAKE_LOG/stops"; `+stops+` ;;`)
	r.later = func(f func()) { f() }
	_ = r.Send("hello", "")
	faketest.Next[provider.Notice](t, r)
	_ = r.Interrupt()
	if _, end := r.end(t); end != (provider.TurnEnded{Interrupted: true}) {
		t.Errorf("%+v", end)
	}
	if n := faketest.Next[provider.Notice](t, r); !strings.Contains(n.Text, "did not say that it stopped") {
		t.Errorf("%q", n.Text)
	}
	if n := strings.Count(r.read(t, "stops"), "x"); n != 2 {
		t.Errorf("it was asked %d times to stop", n)
	}
}

// But Claude Code can also just need longer to stop. It is asked again, and the
// next prompt waits until it is done.
func TestSlowStop(t *testing.T) {
	r := scripted(t, `*'"first"'*'"type":"user"'*) `+begins+`; echo 'a hook {"a": {"b":"c"}' ;;
	*'"type":"user"'*) ;;
	*'"interrupt"'*'"cancel_queued":true'* | *'"cancel_queued":true'*'"interrupt"'*) `+stops+` ;;
	*'"interrupt"'*) `+stops+`; echo '{"type":"result","subtype":"success","terminal_reason":"aborted_tools","user_message_uuids":["x"]}'; `+begins+` ;;`)
	moment := make(chan func(), 1)
	r.later = func(f func()) { moment <- f }
	_ = r.Send("first", "")
	faketest.Next[provider.Notice](t, r)
	_ = r.Interrupt()
	then := <-moment
	_ = r.Send("second", "")
	then()
	then = <-moment
	r.began(t, 2)
	then()
	r.work.mu.Lock()
	defer r.work.mu.Unlock()
	if r.work.turns != 2 || !r.work.running {
		t.Errorf("%d turns, the last one runs: %v", r.work.turns, r.work.running)
	}
}

// What got lost before a turn began says nothing about its end. Claude Code can
// need longer to stop.
func TestLostBeforeTheTurn(t *testing.T) {
	r := scripted(t, `*'"first"'*'"type":"user"'*) `+begins+`
		echo 'a hook {"a": {"b":"c"}'
		echo '{"type":"result","subtype":"success"}' ;;
	*'"type":"user"'*) `+begins+` ;;
	*'"interrupt"'*) echo '{"type":"control_response","response":{"subtype":"success","request_id":"borderline-'$id'","response":{}}}' ;;`)
	moment := make(chan func(), 1)
	r.later = func(f func()) { moment <- f }
	_ = r.Send("first", "")
	r.end(t)
	_ = r.Send("second", "")
	r.began(t, 2)
	_ = r.Interrupt()
	asked := func() int {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.seq
	}
	then := <-moment
	// The connection is opened beside all this, and on a busy machine only now.
	for i := 0; asked() < 2; i++ {
		if i > 20000 {
			t.Fatal("the connection was not opened")
		}
		time.Sleep(time.Millisecond)
	}
	before := asked()
	then()
	again := asked() != before // for a second stop
	r.work.mu.Lock()
	defer r.work.mu.Unlock()
	if r.p.Lost() != 1 || !r.work.running || again {
		t.Errorf("%d lost, the turn runs: %v, asked again: %v", r.p.Lost(), r.work.running, again)
	}
}

// The answer to a stop can come after the next prompt was sent.
func TestPromptAfterAStop(t *testing.T) {
	r := scripted(t, `*'"interrupt"'*) stop=$id; echo '{"type":"result","subtype":"success"}' ;;
	*'"first"'*'"type":"user"'*) `+begins+` ;;
	*'"type":"user"'*) echo '{"type":"control_response","response":{"subtype":"success","request_id":"borderline-'$stop'","response":{}}}' ;;`)
	moment := make(chan func(), 1)
	r.later = func(f func()) { moment <- f }
	_ = r.Send("first", "")
	_ = r.Interrupt()
	r.end(t)
	if r.work.turns != 1 {
		t.Fatal("the first prompt began no turn")
	}
	_ = r.Send("second", "")
	(<-moment)()
	r.work.mu.Lock()
	defer r.work.mu.Unlock()
	if !r.work.busy() {
		t.Error("the stop took the next prompt along")
	}
}

// Claude Code can be slow to take a question back. Until then only a no gets
// through.
func TestNoYesAfterAStop(t *testing.T) {
	r := open(t, provider.Options{})
	r.Session.mu.Lock()
	r.pending["7"] = pending{}
	r.Session.mu.Unlock()
	_ = r.Interrupt()
	for _, d := range []provider.Decision{provider.Allow, provider.AllowSession} {
		if err := r.Approve("7", d); !errors.Is(err, provider.ErrStale) {
			t.Errorf("%d gives %v", d, err)
		}
	}
	if err := r.Reply("7", nil); !errors.Is(err, provider.ErrStale) {
		t.Errorf("a reply gives %v", err)
	}
	if err := r.Approve("7", provider.Deny); err != nil {
		t.Error(err)
	}
}

// What the stopped turn asks after the stop takes no yes either.
func TestNoYesToWhatComesAfterAStop(t *testing.T) {
	r := open(t, provider.Options{})
	r.change(func(w *work) { w.running = true }, provider.TurnEnded{})
	_ = r.Interrupt()
	r.wait("7", pending{})
	if err := r.Approve("7", provider.Allow); !errors.Is(err, provider.ErrStale) {
		t.Errorf("a yes gives %v", err)
	}
	r.change(func(w *work) { w.running = false }, provider.TurnEnded{Interrupted: true})
	r.wait("8", pending{})
	if err := r.Approve("8", provider.Allow); err != nil {
		t.Errorf("after the turn: %v", err)
	}
}

// Claude Code may have begun something that Border-line does not know about
// yet.
func TestStopIsAlwaysSent(t *testing.T) {
	r := open(t, provider.Options{})
	if err := r.Interrupt(); err != nil {
		t.Fatal(err)
	}
	r.got(t, `"subtype":"interrupt"`)
	r.alone(t)
}

// A helper goes on after the turn that started it, and can still ask.
func TestHelperAsksAfterTheTurn(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("helper", "")
	ev, _ := r.end(t)
	if got := left(ev); !slices.Equal(got, []provider.Task{{What: "a helper (look after it)"}}) {
		t.Errorf("in the background: %+v", got)
	}
	a := faketest.Next[provider.Approval](t, r)
	if !strings.HasSuffix(a.Reason, "A helper agent asks for this.") {
		t.Errorf("%+v", a)
	}
	if err := r.Approve(a.ID, provider.Allow); err != nil {
		t.Fatal(err)
	}
	if ev, _ := r.end(t); last(ev) != "The helper is done. Allowed: true." {
		t.Errorf("%q", last(ev))
	}

	_ = r.Send("helper", "")
	r.end(t)
	a = faketest.Next[provider.Approval](t, r)
	_ = r.Interrupt()
	if c := faketest.Next[provider.Closed](t, r); c.ID != a.ID {
		t.Errorf("closed %q, asked %q", c.ID, a.ID)
	}
	r.alone(t)
}

func TestHelpersWordsAreNotTheReply(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("helper", "")
	r.end(t)
	nested := false
	ev := faketest.Until(t, r, "a question", func(e provider.Event) bool {
		if s, ok := e.(provider.ToolStarted); ok {
			nested = s.Nested
		}
		_, ok := e.(provider.Approval)
		return ok
	})
	if !nested {
		t.Error("the helper's step looks like one of Claude Code's own")
	}
	if n := count[provider.TextDone](ev) + count[provider.Text](ev); n != 0 {
		t.Errorf("the helper's words were shown as the reply: %#v", ev)
	}
}

func statuses(events []provider.Event) (out []string) {
	for _, e := range events {
		if s, ok := e.(provider.Status); ok {
			out = append(out, s.Text)
		}
	}
	return out
}

func TestWaitingIsShown(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("retry 10ms", "")
	ev, _ := r.end(t)
	want := []string{"Claude is overloaded, trying again (1 of 10)", "Claude is overloaded, trying again (2 of 10)", "Claude is overloaded, trying again (3 of 10)", ""}
	if got := statuses(ev); !slices.Equal(got, want) || last(ev) != "That took a while." {
		t.Errorf("%q, then %q", got, last(ev))
	}

	_ = r.Send("retry 1m", "")
	faketest.Next[provider.Status](t, r)
	_ = r.Interrupt()
	ev, end := r.end(t)
	if got := statuses(ev); !slices.Equal(got, []string{""}) || !end.Interrupted {
		t.Errorf("after a stop: %q, %+v", got, end)
	}

	_ = r.Send("/compact", "")
	ev, end = r.end(t)
	want = []string{"Claude Code is shortening the conversation to make room", ""}
	if got := statuses(ev); !slices.Equal(got, want) || count[provider.Notice](ev) != 1 || end != (provider.TurnEnded{}) {
		t.Errorf("shortening: %q, %d notices, %+v", got, count[provider.Notice](ev), end)
	}

	_ = r.Send(`raw {"type":"system","subtype":"status","status":null,"compact_error":"No room"}`, "")
	if n := faketest.Next[provider.Notice](t, r); n != (provider.Notice{Text: "Claude Code could not shorten the conversation: No room", Bad: true}) {
		t.Errorf("%+v", n)
	}
	r.end(t)
	_ = r.Send(`raw {"type":"system","subtype":"informational","level":"info","content":"Nothing much"}`+"\n"+
		`{"type":"system","subtype":"informational","level":"notice","content":"A hook said no"}`, "")

	if n := faketest.Next[provider.Notice](t, r); n != (provider.Notice{Text: "A hook said no"}) {
		t.Errorf("%+v", n)
	}
}

// The count comes with each answer, and when the conversation got shorter.
func TestContext(t *testing.T) {
	r := open(t, provider.Options{})
	is := func(want float64) {
		t.Helper()
		if c := faketest.Next[provider.Context](t, r); c.Used != want {
			t.Errorf("%v is used, want %v", c.Used, want)
		}
	}
	faketest.Next[provider.Ready](t, r) // before that it is not known if a count is free
	_ = r.Send("hello", "")
	is(0.04)
	_ = r.Send("full 87", "")
	is(0.87)
	_ = r.SetModel("haiku")
	is(0.87)
	_ = r.Send("/compact", "")
	is(0.02)
	_ = r.Send("full unknown", "") // no count is not the same as empty
	_ = r.Send("full 30", "")
	is(0.3)

	// Before the first answer an opened conversation has a wrong count.
	r = open(t, provider.Options{Resume: "before"})
	faketest.Next[provider.Ready](t, r)
	_ = r.SetModel("haiku")
	faketest.Next[provider.ModelChanged](t, r)
	_ = r.Send("hello", "")
	is(0.54)
}

// An old version would count every token with a request of its own.
func TestNoCountFromAnOldVersion(t *testing.T) {
	r := open(t, provider.Options{}, "FAKE_OLD=1")
	faketest.Next[provider.Ready](t, r)
	for range 2 { // the second time everything from the first one is written down
		_ = r.Send("hello", "")
		r.end(t)
	}
	if strings.Contains(r.read(t, "claude.in"), "get_context_usage") {
		t.Error("it was asked for a count")
	}
}

func TestWhyClaudeTriesAgain(t *testing.T) {
	for in, want := range map[string]string{
		`{"attempt":7,"max_retries":10,"error_status":529,"error":"overloaded"}`:                   "Claude is overloaded, trying again (7 of 10)",
		`{"attempt":1,"max_retries":10,"error_status":429,"error":"rate_limit"}`:                   "Claude gets too many requests at once, trying again (1 of 10)",
		`{"attempt":1,"max_retries":10,"error_status":401,"error":"authentication_failed"}`:        "Claude does not accept the sign-in, trying again (1 of 10)",
		`{"attempt":1,"max_retries":10,"error_status":500,"error":"server_error"}`:                 "Claude's server reports a problem, trying again (1 of 10)",
		`{"attempt":2,"max_retries":10,"error_status":null,"error":"unknown"}`:                     "Claude does not answer, trying again (2 of 10)",
		`{"attempt":1,"max_retries":10,"error_status":429,"usage_limit":{"resets_at":null}}`:       "Your usage limit is reached, waiting for it to reset",
		`{"attempt":1,"max_retries":10,"error_status":429,"usage_limit":{"resets_at":1772443800}}`: "Your usage limit is reached, waiting for it to reset on " + time.Unix(1772443800, 0).Format("Mon at 15:04"),
	} {
		if got := retry([]byte(in)); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

// Claude Code sends an error twice, as a message and as the end of the turn.
func TestErrorsAreShownOnce(t *testing.T) {
	r := open(t, provider.Options{})
	_ = r.Send("fail", "")
	ev, end := r.end(t)
	if end.Err != "API Error: Connection error." || last(ev) != "" || count[provider.Notice](ev) != 0 {
		t.Errorf("%+v after %#v", end, ev)
	}

	// The end can also repeat a normal reply.
	_ = r.Send(`raw {"type":"assistant","message":{"content":[{"type":"text","text":"All good."}]}}`+"\n"+
		`{"type":"result","subtype":"success","is_error":true,"result":"All good."}`, "")

	if ev, end = r.end(t); last(ev) != "All good." || end != (provider.TurnEnded{}) {
		t.Errorf("%q, %+v", last(ev), end)
	}

	// Should the end not say it, the message still counts.
	_ = r.Send(`raw {"type":"assistant","error":"server_error","message":{"content":[{"type":"text","text":"Oops"}]}}`, "")
	ev, end = r.end(t)
	if last(ev) != "Sent." || end != (provider.TurnEnded{}) {
		t.Errorf("%q, %+v", last(ev), end)
	}
	if n := faketest.Next[provider.Notice](t, r); n != (provider.Notice{Text: "Oops", Bad: true}) {
		t.Errorf("%+v", n)
	}
	r.alone(t)
}

// /clear begins another conversation in the same process.
func TestClear(t *testing.T) { clears(t, open(t, provider.Options{}), func(string) {}) }

func clears(t *testing.T, r run, will func(string)) {
	t.Helper()
	will("yes")
	_ = r.Send("hello", "")
	r.end(t)
	before := r.ID()
	_ = r.Send("/clear", "")
	ev, end := r.end(t)
	if !slices.Contains(ev, provider.Event(provider.Forgot{})) || end != (provider.TurnEnded{}) {
		t.Errorf("%+v, %+v", ev, end)
	}
	if r.ID() == before || r.ID() == "" {
		t.Errorf("the id is %q, and was %q", r.ID(), before)
	}
	will("again")
	_ = r.Send("hello again", "")
	if ev, end := r.end(t); last(ev) == "" || end != (provider.TurnEnded{}) || slices.Contains(ev, provider.Event(provider.Forgot{})) {
		t.Errorf("%+v, %+v", ev, end)
	}
}
