package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/theme"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// These tests use the window without a terminal, with an agent that only
// notes what it was told.

type puppet struct {
	mu     sync.Mutex
	did    []string
	refuse error
	id     string
}

func (s *puppet) note(format string, a ...any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.did = append(s.did, fmt.Sprintf(format, a...))
	return s.refuse
}
func (s *puppet) told() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.did, "\n")
}

// Events ends whatever listens, because this agent says nothing by itself.
func (s *puppet) Events() <-chan provider.Event { runtime.Goexit(); return nil }

func (s *puppet) Send(t string) error { return s.note("send %s", t) }
func (s *puppet) Interrupt() error    { return s.note("interrupt") }
func (s *puppet) Approve(id string, d provider.Decision) error {
	return s.note("approve %s %d", id, d)
}
func (s *puppet) Reply(id string, a map[string][]string) error { return s.note("reply %s %v", id, a) }
func (s *puppet) SetModel(m string) error                      { return s.note("model %s", m) }
func (s *puppet) SetMode(m provider.Mode) error                { return s.note("mode %s", m) }
func (s *puppet) ID() string                                   { return s.id }
func (s *puppet) Close()                                       { _ = s.note("close") }

type bench struct {
	*testing.T
	*App
	time time.Time
}

// window opens the first n agents, built-in view, ready for a prompt.
func window(t *testing.T, w, h, n int) *bench {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	for _, k := range []string{"XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME"} {
		t.Setenv(k, "")
	}
	t.Setenv("PATH", t.TempDir()) // no test starts a real tool
	var list []agents.Agent
	for i := range n {
		ag := agents.All[i%2]
		if i > 1 {
			ag.Key, ag.Name = fmt.Sprintf("agent%d", i), fmt.Sprintf("Agent%d", i)
		}
		list = append(list, ag)
	}
	a, err := New(Options{Dir: t.TempDir(), Agents: list, Config: config.Default(agents.Rules()), Theme: theme.Warm()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.saver.wait() }) // before the folder is removed that it writes to
	b := &bench{t, a, time.Now()}
	a.clock = func() time.Time { return b.time }
	a.after = func(time.Duration, func() tea.Msg) tea.Cmd { return nil } // time does not pass by itself
	a.sess = session.New(a.dir)
	b.do(tea.WindowSizeMsg{Width: w, Height: h})
	for _, p := range a.panes {
		p.sess, p.state, p.dir = &puppet{id: p.Key + "-id"}, ready, a.dir
		p.gen++
	}
	b.View()
	return b
}

// do gives the window a message, runs what it asks for, and draws it.
func (b *bench) do(m tea.Msg) {
	b.Helper()
	_, cmd := b.App.Update(m)
	b.View()
	b.run(cmd)
}

func (b *bench) run(cmd tea.Cmd) {
	b.Helper()
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { defer close(done); done <- cmd() }()
	m := <-done
	switch v := reflect.ValueOf(m); {
	case m == nil:
	case v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]():
		for i := range v.Len() {
			b.run(v.Index(i).Interface().(tea.Cmd))
		}
	default:
		b.do(m)
	}
}

func (b *bench) keys(names ...string) {
	b.Helper()
	for _, k := range names {
		b.do(press(k))
	}
}

func (b *bench) write(text string) {
	b.Helper()
	for _, c := range text {
		b.do(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
}

func (b *bench) later(d time.Duration) { b.time = b.time.Add(d) }

func (b *bench) event(i int, e provider.Event) {
	b.Helper()
	p := b.panes[i]
	b.do(eventsMsg{p: p, gen: p.gen, sess: p.sess, events: []provider.Event{e}, closed: false})
}

func (b *bench) agent(i int) *puppet { return b.panes[i].sess.(*puppet) }

func (b *bench) screen() string {
	b.dirty = true
	b.View()
	return b.last.Plain(canvas.Rect{W: b.w, H: b.h})
}

func (b *bench) shows(text ...string) {
	b.Helper()
	s := b.screen()
	for _, x := range text {
		if !strings.Contains(s, x) {
			b.Fatalf("%q is not on screen:\n%s", x, s)
		}
	}
}

func (b *bench) hides(text string) {
	b.Helper()
	if s := b.screen(); strings.Contains(s, text) {
		b.Fatalf("%q is on screen:\n%s", text, s)
	}
}

func approval(id, command string) provider.Approval {
	return provider.Approval{ID: id, Question: "Run this command?", Subject: command, Session: "Bash: " + command}
}

// Everything an approval says is on the screen: the whole command or change,
// the reason, and what a yes for the session would cover.
func TestApprovalShowsEverything(t *testing.T) {
	var diff []string
	for i := range 60 {
		diff = append(diff, fmt.Sprintf("+new line %02d", i))
	}
	long := ""
	for i := range 80 {
		long += fmt.Sprintf("word%02d ", i)
	}
	cases := map[string]struct {
		ask  provider.Approval
		want []string
		not  string
	}{
		"a long command": {approval("1", long), []string{"Run this command?", "word00", "word41", "word79", "Yes for this session allows"}, ""},
		"many lines":     {approval("1", strings.TrimSpace(strings.ReplaceAll(long, " ", "\n"))), []string{"word00", "word41", "word79"}, ""},
		"hidden characters": {approval("1", "echo a\u202eb\x1b[2K\u200bc \U000E0041"),
			[]string{`a\u202eb\x1b[2K\u200bc \ue0041`}, "\u202e"},
		"a change": {provider.Approval{ID: "1", Question: "Make this edit?", Subject: "/outside/x.go", Diff: strings.Join(append(diff, "-old \u202e line"), "\n"),
			Reason: "Outside this folder.\nBecause of reasons."},
			[]string{"/outside/x.go", "+new line 00", "+new line 37", "+new line 59", `-old \u202e line`, "Outside this folder.", "Because of reasons."}, "Yes for this session"},
		"the scope": {provider.Approval{ID: "1", Question: "Use this tool?", Subject: "x", Session: "Edit: every file\nin /somewhere\u202e"},
			[]string{`Yes for this session allows: Edit: every file in /somewhere\u202e`, "s yes for this session"}, ""},
		"only no": {provider.Approval{ID: "1", Question: "Make this edit?", Subject: "unknown files", OnlyNo: true, Session: "x"},
			[]string{"did not say what this would do, so you can only say no", "n no"}, "y yes"},
	}
	for name, c := range cases {
		b := window(t, 130, 130, 1)
		b.event(0, c.ask)
		b.shows(c.want...)
		if c.not != "" {
			b.hides(c.not)
		}
		if t.Failed() {
			t.Log(name)
		}
	}
}

func TestAnswerRules(t *testing.T) {
	long := strings.Repeat("a line\n", 200) + "the end"
	t.Run("every answer needs Enter", func(t *testing.T) {
		b := window(t, 100, 40, 1)
		b.event(0, approval("7", "ls"))
		b.later(time.Second)
		b.write("y")
		if got := b.agent(0).told(); got != "" {
			t.Fatalf("a single key did: %s", got)
		}
		b.keys("enter")
		if got := b.agent(0).told(); got != fmt.Sprintf("approve 7 %d", provider.Allow) {
			t.Fatalf("told %q", got)
		}
	})
	for _, x := range []string{"y", "s"} {
		t.Run(x+" needs all of it", func(t *testing.T) {
			b := window(t, 100, 40, 1)
			b.event(0, approval("7", long))
			b.later(time.Second)
			b.write(x)
			b.keys("enter")
			if got := b.agent(0).told(); got != "" {
				t.Fatalf("%s before the end was shown did: %s", x, got)
			}
			b.shows("Scroll down to see all of it first")
			for range 100 {
				b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
			}
			b.shows("the end")
			b.keys("enter")
			if b.agent(0).told() == "" {
				t.Fatal("it does not count after all was shown")
			}
		})
	}
	t.Run("no does not", func(t *testing.T) {
		b := window(t, 100, 40, 1)
		b.event(0, approval("7", long))
		b.later(time.Second)
		b.write("n")
		b.keys("enter")
		if got := b.agent(0).told(); got != fmt.Sprintf("approve 7 %d", provider.Deny) {
			t.Fatalf("told %q", got)
		}
	})
	t.Run("a dialog covers it", func(t *testing.T) {
		b := window(t, 100, 40, 1)
		b.keys("ctrl+]")
		b.write("?")
		b.event(0, approval("7", "ls"))
		b.later(time.Hour)
		if b.panes[0].ask().gate.Seen() {
			t.Fatal("it counts as seen under a dialog")
		}
		b.do(tea.KeyPressMsg{Code: tea.KeyEscape})
		b.write("y")
		b.keys("enter")
		if got := b.agent(0).told(); got != "" {
			t.Fatalf("right after the dialog closed, y did: %s", got)
		}
	})
	t.Run("in another tile, and in all", func(t *testing.T) {
		b := window(t, 200, 50, 2)
		b.event(1, approval("7", "ls"))
		b.later(time.Hour)
		b.write("y")
		b.keys("enter")
		b.keys("ctrl+]")
		b.write("2")
		b.write("y")
		b.keys("enter")
		b.shows("only just appeared")
		b.keys("ctrl+c")
		b.later(time.Hour)
		b.keys("ctrl+]")
		b.write("a")
		b.later(time.Hour)
		b.write("y")
		b.keys("enter")
		if got := b.agent(0).told() + b.agent(1).told(); got != "send ysend y" || len(b.panes[0].queue) != 1 {
			t.Fatalf("y did not only go out as a message: %q", got)
		}
	})
	t.Run("not offered", func(t *testing.T) {
		b := window(t, 100, 40, 1)
		b.event(0, provider.Approval{ID: "7", Question: "Run?", Subject: "ls"})
		b.later(time.Hour)
		b.write("s")
		b.keys("enter")
		if got := b.agent(0).told(); strings.Contains(got, "approve") {
			t.Fatalf("yes for the session was not offered, but did: %s", got)
		}
	})
	t.Run("only no", func(t *testing.T) {
		for _, x := range []string{"y", "s", "n"} {
			b := window(t, 100, 40, 1)
			b.event(0, provider.Approval{ID: "7", Question: "Edit?", Subject: "?", OnlyNo: true, Session: "all"})
			b.later(time.Hour)
			b.write(x)
			b.keys("enter")
			if got := b.agent(0).told(); (x == "n") != (got == fmt.Sprintf("approve 7 %d", provider.Deny)) {
				t.Fatalf("%s did %q", x, got)
			}
		}
	})
}

// What a tool goes on with after its turn is on the screen, and nothing ends
// it unasked.
func TestStillRuns(t *testing.T) {
	b := window(t, 130, 44, 1)
	p := b.panes[0]
	b.event(0, provider.TurnStarted{})
	b.event(0, provider.ToolStarted{ID: "s", Title: "Run npm run dev"})
	b.event(0, provider.ToolStarted{ID: "x", Title: "Never finished"})
	b.event(0, provider.Behind{Tasks: []provider.Task{{Step: "s", What: "npm run \x1b[31mdev"}}})
	b.hides("Still runs") // the turn itself is what runs
	b.event(0, provider.TurnEnded{})
	if s, x := p.find("tool", "s").State, p.find("tool", "x").State; s != "running" || x != "failed" {
		t.Errorf("the server is %s and the other step %s", s, x)
	}
	b.shows("ready · 1 still running", "Still runs npm run dev · Ctrl+] s stops it")
	for _, key := range []string{"n", "v"} {
		b.keys("ctrl+]")
		b.write(key)
		b.shows("Claude still runs npm run dev. Stop it first with Ctrl+] s.")
	}
	b.keys("ctrl+]")
	b.write("q")
	b.shows("Quit now?", "Claude still runs npm run dev.")
	b.do(tea.KeyPressMsg{Code: tea.KeyEscape})
	if told := b.agent(0).told(); told != "" {
		t.Fatalf("told %q", told)
	}
	b.keys("ctrl+]")
	b.write("s")
	b.shows("Told Claude to stop everything.")
	if told := b.agent(0).told(); told != "interrupt" {
		t.Fatalf("told %q", told)
	}
	b.event(0, provider.Behind{Tasks: []provider.Task{{What: "one"}, {What: "a very long command that goes on and on and on"}, {What: "three"}}})
	b.shows("ready · 3 still running", "Still runs one and 2 more")
	b.event(0, provider.Behind{})
	b.hides("till run")
}

// Some choices only count once the tool has started again. That happens when
// the turn is over, with the same conversation, and the reason is said.
func TestStartsAgainForATool(t *testing.T) {
	b := window(t, 130, 44, 1)
	p := b.panes[0]
	s := b.agent(0)
	b.event(0, provider.TurnStarted{})
	b.write("later")
	b.keys("enter")
	b.event(0, provider.Renew{Why: "Only that ends it."})
	if s.told() != "" {
		t.Fatalf("told %q during the turn", s.told())
	}
	gen := p.gen
	b.do(eventsMsg{p: p, gen: gen, sess: s, events: []provider.Event{provider.TurnEnded{}, provider.Notice{Text: "from before"}}})
	if p.gen == gen || s.told() != "close" || p.id != s.id || p.renew != "" {
		t.Errorf("gen %d, told %q, id %q", p.gen, s.told(), p.id)
	}
	if len(p.queue) != 1 || p.queue[0].text != "later" {
		t.Errorf("the waiting message: %+v", p.queue)
	}
	b.shows("Only that ends it.")
	b.hides("from before")

	b = window(t, 130, 44, 1)
	s = b.agent(0)
	b.event(0, provider.Renew{Why: "Only that ends it."})
	if s.told() != "close" {
		t.Errorf("told %q, though no turn runs", s.told())
	}
}

// PgDn never moves further than what is visible, in every size of window.
func TestNoRowIsSkipped(t *testing.T) {
	for w := 32; w <= 200; w += 28 {
		for h := 14; h <= 60; h += 3 {
			b := window(t, w, h, 2)
			var text []string
			for i := range 90 {
				text = append(text, fmt.Sprintf("row-%02d", i))
			}
			b.event(0, approval("7", strings.Join(text, "\n")))
			b.later(time.Second)
			seen := map[string]bool{}
			k := b.panes[0].ask()
			for range 200 {
				s := b.screen()
				for _, x := range text {
					seen[x] = seen[x] || strings.Contains(s, x)
				}
				if k.gate.Seen() {
					break
				}
				b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
			}
			if !k.gate.Seen() || len(seen) != 90 || slices.ContainsFunc(text, func(x string) bool { return !seen[x] }) {
				t.Fatalf("%dx%d: seen %v, with rows that were never shown:\n%s", w, h, k.gate.Seen(), b.screen())
			}
		}
	}
}

// A helper that works in the background may still wait for an answer when the
// main turn has ended. Only the tool can take a question back.
func TestQuestionsOutliveTheTurn(t *testing.T) {
	b := window(t, 100, 40, 1)
	b.event(0, provider.TurnStarted{})
	b.event(0, provider.ToolStarted{ID: "h", Title: "Helper step", Nested: true})
	b.event(0, provider.ToolStarted{ID: "m", Title: "Main step"})
	b.event(0, approval("7", "touch helper.txt"))
	b.event(0, provider.TurnEnded{})
	b.shows("touch helper.txt", "needs you")
	if h, m := b.panes[0].find("tool", "h"), b.panes[0].find("tool", "m"); h.State != "running" || m.State != "failed" {
		t.Errorf("the helper's step is %s and the main one %s", h.State, m.State)
	}
	b.keys("ctrl+]")
	b.write("q")
	b.shows("Quit now?", "Claude waits for your answer.")
	b.do(tea.KeyPressMsg{Code: tea.KeyEscape})
	b.later(time.Second)
	b.write("y")
	b.keys("enter")
	if got := b.agent(0).told(); got != fmt.Sprintf("approve 7 %d", provider.Allow) {
		t.Fatalf("told %q", got)
	}
	b.event(0, approval("8", "second"))
	b.event(0, provider.Closed{ID: "8"})
	b.shows("Claude no longer needs an answer")
	if len(b.panes[0].asks) != 0 {
		t.Error("a withdrawn question is still open")
	}
}

// What was typed for a secret question never becomes a message.
func TestSecretText(t *testing.T) {
	ask := provider.Question{ID: "9", Items: []provider.QuestionItem{{ID: "a", Text: "Password?", Secret: true}}}
	b := window(t, 100, 40, 1)
	b.event(0, ask)
	b.later(time.Second)
	b.write("plugh")
	b.hides("plugh")
	b.event(0, provider.Closed{ID: "9"})
	if !b.edit.Empty() {
		t.Fatalf("the secret is in the prompt: %q", b.edit.String())
	}
	b.keys("up")
	b.hides("plugh")

	// A message that was begun before the question stays readable, is not
	// lost, and is not sent as the answer by the Enter meant for the message.
	b.write("a message")
	b.event(0, ask)
	b.write(" for later")
	b.shows("a message for later")
	b.keys("enter")
	b.shows("a message for later", "only just appeared")
	if got := b.agent(0).told(); got != "" {
		t.Fatalf("told %q", got)
	}
	b.keys("ctrl+c")
	b.write("plugh")
	b.hides("plugh")
	b.later(time.Second)
	b.keys("enter")
	if got := b.agent(0).told(); got != "reply 9 map[a:[plugh]]" {
		t.Fatalf("told %q", got)
	}
	b.keys("up")
	b.hides("plugh")
}

func TestStatusAndStop(t *testing.T) {
	b := window(t, 120, 40, 1)
	b.event(0, provider.TurnStarted{})
	b.event(0, provider.Status{Text: "Claude is overloaded, trying again (2 of 10)"})
	b.shows("trying again (2 of 10)")
	b.event(0, provider.Limits{})
	b.shows("trying again (2 of 10)")
	b.event(0, provider.Text{ID: "1", Delta: "Hello"})
	b.hides("trying again")
	b.do(tea.KeyPressMsg{Code: tea.KeyEscape})
	b.event(0, provider.TurnEnded{Interrupted: true})
	// The tool may work without saying so. Stop always reaches it.
	b.keys("ctrl+]")
	b.write("s")
	if got := b.agent(0).told(); got != "interrupt\ninterrupt" {
		t.Errorf("told %q", got)
	}
}

func TestRefusedModel(t *testing.T) {
	b := window(t, 120, 40, 1)
	b.event(0, provider.Ready{Model: "opus", Models: []provider.Model{{ID: "opus", Name: "Opus"}, {ID: "tiny", Name: "Tiny"}}})
	p := b.panes[0]
	choose := func() {
		b.keys("ctrl+]")
		b.write("m")
		b.write("2")
	}
	choose()
	if p.want != "tiny" {
		t.Fatalf("want %q", p.want)
	}
	b.event(0, provider.ModelChanged{Model: "opus", Refused: "no such model"})
	if p.want != "" || p.model != "opus" {
		t.Errorf("want %q, model %q", p.want, p.model)
	}
	b.shows("no such model", "Opus")
	b.agent(0).refuse = errors.New("broken pipe")
	choose()
	if p.want != "" || p.model != "opus" {
		t.Errorf("want %q, model %q after an error", p.want, p.model)
	}
}

// A tool can take on a mode later than it was chosen. The tile shows the one
// that holds, the choice can be taken back, and a restart doesn't forget it.
func TestModeChosenDuringATurn(t *testing.T) {
	b := window(t, 160, 40, 1)
	p := b.panes[0]
	p.mode = provider.Auto
	p.command = "/nowhere/claude"
	mode := func() { b.keys("ctrl+]"); b.write("o") }
	mode()
	b.shows("built-in view · auto")
	mode()
	b.shows("Let Claude work without asking you?")
	b.write("2")
	if got := b.agent(0).told(); got != "mode ask\nmode auto" {
		t.Fatalf("told %q", got)
	}
	mode()
	b.keys("ctrl+]")
	b.write("r")
	b.shows("asks first")
	if p.mode != provider.Ask || p.chosen != "" {
		t.Errorf("started again in %q, chosen %q", p.mode, p.chosen)
	}
	// A tool that refuses keeps its mode, and so does one that is not there.
	p.sess, p.state = &puppet{refuse: errors.New("broken pipe")}, ready
	mode()
	b.write("2")
	b.shows("The mode did not change: broken pipe", "asks first")
	if p.nextMode() != provider.Ask {
		t.Errorf("next %q", p.nextMode())
	}
}

func TestRestartInTheMiddle(t *testing.T) {
	b := window(t, 120, 40, 1)
	b.event(0, provider.TurnStarted{})
	b.event(0, provider.ToolStarted{ID: "1", Title: "Run ls", Nested: true})
	b.event(0, approval("1", "ls"))
	p, old := b.panes[0], b.panes[0].gen
	p.command = "/nowhere/claude"
	b.keys("ctrl+]")
	b.write("r")
	b.shows("The open question was not answered.", "Not installed")
	if s := p.find("tool", "1"); s != nil && s.State == "running" {
		t.Error("a step still runs")
	}
	for _, e := range p.log {
		if e.State == "running" {
			t.Error("a step still runs")
		}
	}
	// What the stopped tool still had to say is not shown.
	b.do(eventsMsg{p: p, gen: old, sess: &puppet{}, events: []provider.Event{provider.Notice{Text: "from before"}}})
	b.hides("from before")
}

func TestToolEndsWithoutAWord(t *testing.T) {
	b := window(t, 120, 40, 1)
	b.event(0, provider.TurnStarted{})
	p := b.panes[0]
	b.do(eventsMsg{p: p, gen: p.gen, sess: p.sess, closed: true})
	b.shows("Claude stopped", "Enter starts it again")
}

func TestNewConversationHasNoOldText(t *testing.T) {
	b := window(t, 120, 40, 1)
	b.event(0, provider.TextDone{ID: "1", Text: "old secret plan"})
	p := b.panes[0]
	if p.lastReply() != "old secret plan" {
		t.Fatal(p.lastReply())
	}
	b.keys("ctrl+]")
	b.write("n")
	if p.lastReply() != "" {
		t.Errorf("the new conversation has the reply %q", p.lastReply())
	}
	x := b.snapshot()
	again, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: x})
	if err != nil {
		t.Fatal(err)
	}
	if got := again.panes[0].lastReply(); got != "" {
		t.Errorf("opened again, it has the reply %q", got)
	}
}

func TestLongReplies(t *testing.T) {
	b := window(t, 120, 40, 1)
	piece := strings.Repeat("many words in a row ", 400) + "\n"
	start := testkit.Work(t, os.Getpid())
	for range 60 { // about 480 KB, laid out again for every piece it would take minutes
		b.event(0, provider.Text{ID: "1", Delta: piece})
	}
	if d := testkit.Work(t, os.Getpid()) - start; d > 4*time.Second {
		t.Errorf("a long reply took %s of work", d)
	} else {
		t.Log(d)
	}
	b.event(0, provider.TextDone{ID: "1", Text: strings.Repeat("x\n", 40) + "the last line"})
	b.shows("the last line")
	b.event(0, provider.TextDone{ID: "2", Text: strings.Repeat("é", maxReply)})
	b.event(0, provider.Text{ID: "2", Delta: "more"})
	if n := len(b.panes[0].log[1].Text); n > maxReply+100 {
		t.Errorf("a reply of %d bytes is kept", n)
	}
	b.shows("too long to show here")
}

// Only the last part of a step's output is kept, also in memory.
func TestOutputIsForgotten(t *testing.T) {
	var kept []string
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range 20 {
		kept = append(kept, tail(strings.Repeat("some output\n", 200_000), maxOutput))
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if n := int(after.HeapAlloc) - int(before.HeapAlloc); n > 10<<20 {
		t.Errorf("%d bytes are kept for %d bytes of text", n, len(kept)*maxOutput)
	}
	runtime.KeepAlive(kept)
}

func TestReadingIsNotDisturbed(t *testing.T) {
	b := window(t, 100, 40, 1)
	var text []string
	for i := range 100 {
		text = append(text, fmt.Sprintf("- line %03d", i))
	}
	b.event(0, provider.TextDone{ID: "1", Text: strings.Join(text, "\n")})
	b.do(tea.KeyPressMsg{Code: tea.KeyPgUp})
	b.do(tea.KeyPressMsg{Code: tea.KeyPgUp})
	top := func() string {
		_, rest, _ := strings.Cut(b.screen(), "line ")
		return rest[:3]
	}
	was := top()
	for i := range 30 {
		b.event(0, provider.Notice{Text: fmt.Sprintf("news %d", i)})
	}
	if now := top(); now != was {
		t.Errorf("line %s was at the top, now it is %s", was, now)
	}
}

func TestLimits(t *testing.T) {
	b := window(t, 120, 40, 1)
	p := b.panes[0]
	now := time.Now()
	b.do(usageMsg{"claude": omarchy.Usage{At: now.Add(-14 * 24 * time.Hour), Stale: true, Windows: []provider.Window{
		{Name: "5h", Used: 0.95, Resets: now.Add(-13 * 24 * time.Hour)}, {Name: "7d", Used: 0.8, Resets: now.Add(time.Hour)}}}})
	b.hides("5h 95%")
	b.shows("7d 80% (14 days ago)")
	b.event(0, provider.Limits{Windows: []provider.Window{{Name: "5h", Used: 0.1, Resets: now.Add(time.Hour)}}})
	b.shows("5h 10%")
	b.hides("ago)")
	b.do(usageMsg{"claude": omarchy.Usage{At: now.Add(-time.Hour), Windows: []provider.Window{{Name: "5h", Used: 0.7}}}})
	b.shows("5h 10%") // an older record does not replace newer numbers
	p.limits[0].Resets = now.Add(-time.Second)
	b.hides("5h 10%")
}

func TestSendToAllSaysWhoGetsIt(t *testing.T) {
	b := window(t, 260, 50, 4)
	b.panes[1].state, b.panes[3].state = ended, missing
	b.keys("ctrl+]")
	b.write("a")
	b.shows("Goes to Claude and Agent2. Not to ChatGPT and Agent3")
	b.write("hi")
	b.keys("enter")
	b.shows("ChatGPT and Agent3 did not get this, because they are not running.")
	if got := b.agent(0).told() + b.agent(2).told() + b.agent(1).told(); got != "send hisend hi" {
		t.Errorf("told %q", got)
	}
}

func TestHints(t *testing.T) {
	b := window(t, 120, 40, 1)
	b.hides("1-1 tile")
	b.hides("send to all")
	b = window(t, 40, 20, 2)
	b.shows("? all keys")
	b.hides("zoom")
	// Ten tiles: only nine have a number, and the row of names still fits.
	b = window(t, 200, 50, 10)
	b.shows("1-9 tile", "10 ")
}

func TestBoundaries(t *testing.T) {
	b := window(t, 200, 50, 3)
	for range 50 {
		b.keys("ctrl+]")
		b.do(tea.KeyPressMsg{Code: tea.KeyRight})
	}
	for i, p := range b.panes {
		if p.box.W < minCol/2 {
			t.Errorf("tile %d is only %d wide", i, p.box.W)
		}
	}
	b.do(tea.PasteMsg{Content: strings.Repeat("line\n", 500)})
	if b.lay.prompt.H > b.h/4+3 {
		t.Errorf("the prompt takes %d rows of %d", b.lay.prompt.H, b.h)
	}
	b.keys("ctrl+c")
	b.event(0, provider.TurnStarted{})
	tr := worktree.Tree{Path: b.TempDir(), Root: b.TempDir()}
	b.panes[0].tree = &tr
	b.keys("ctrl+]")
	b.write("k")
	b.shows("Claude is still working")
	b.do(tea.WindowSizeMsg{Width: 200, Height: 50})
	b.dir = "/x/evil\x1b]0;owned\a"
	if s := b.windowTitle(); strings.ContainsAny(s, "\x1b\a") {
		t.Errorf("title %q", s)
	}
	b.event(1, provider.Ready{Model: "x", Models: []provider.Model{{ID: "x", Name: "Mo\x1b[31mdel\u202e"}}})
	b.hides("\u202e")
}

// Everything that matters comes back when a session is opened again.
func TestSaveAndOpenAgain(t *testing.T) {
	b := window(t, 200, 50, 2)
	b.sess.Dir = b.dir
	b.write("hello")
	b.keys("enter")
	b.event(0, provider.TurnStarted{})
	b.event(0, provider.ToolStarted{ID: "1", Title: "Run ls"})
	b.panes[0].want = "opus"
	b.panes[1].cli, b.panes[1].used = true, true
	b.panes[1].tree = &worktree.Tree{Root: "/r", Path: "/nowhere", Branch: "harness/x", Base: "abc"}
	b.others = []session.Tile{{Provider: "goose", ID: "honk", Tree: &worktree.Tree{Root: "/r", Path: "/g", Branch: "harness/g", Base: "def"}}}
	if err := b.snapshot().Save(); err != nil {
		t.Fatal(err)
	}
	s, err := session.Load(b.sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != "hello" {
		t.Errorf("title %q", s.Title)
	}
	a, err := New(Options{Dir: s.Dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: s})
	if err != nil {
		t.Fatal(err)
	}
	p, q := a.panes[0], a.panes[1]
	if p.id != "claude-id" || p.want != "opus" || p.cli || len(p.log) != 2 || p.log[0].Text != "hello" || p.log[1].State != "failed" {
		t.Errorf("Claude came back as %+v", p)
	}
	if !q.cli || !q.used || q.tree == nil || *q.tree != *b.panes[1].tree {
		t.Errorf("ChatGPT came back as %+v", q)
	}
	// An agent this version does not know is said, and kept.
	if n := strings.Join(a.opt.Notices, " "); !strings.Contains(n, "goose") {
		t.Errorf("notices: %s", n)
	}
	x := a.snapshot()
	if len(x.Tiles) != 3 || !reflect.DeepEqual(x.Tiles[2], b.others[0]) {
		t.Errorf("saved again: %+v", x.Tiles)
	}
}

// Without copies, only the first agent starts by itself, and only when that is
// how the project is. When copying failed, none does.
func TestNoCopies(t *testing.T) {
	for _, c := range []struct {
		err    error
		had    bool
		starts bool
		say    string
	}{
		{worktree.ErrNoRepo, false, true, "This is not a git project"},
		{worktree.ErrNoCommit, false, true, "has no commit yet"},
		{errIgnored, false, true, "git ignores this folder"},
		{worktree.ErrNoRepo, true, false, "This is not a git project"},
		{errors.New("disk full"), true, false, "disk full"},
		{errors.New("disk full"), false, false, "disk full"},
	} {
		b := window(t, 200, 50, 3)
		old := worktree.Tree{Root: "/gone", Path: "/gone/copy", Branch: "harness/x", Base: "abc"}
		for _, p := range b.panes {
			p.sess, p.state, p.command = nil, waiting, "/nowhere/tool"
			if c.had {
				p.tree = &old
			}
		}
		b.do(copiesMsg{had: c.had, err: c.err})
		if got := b.panes[0].state == missing; got != c.starts { // it tried to start
			t.Errorf("%v: the first agent is in state %d", c.err, b.panes[0].state)
		}
		for i, p := range b.panes[1:] {
			if p.state != held || !strings.Contains(p.why, c.say) {
				t.Errorf("%v: agent %d is in state %d, %q", c.err, i+1, p.state, p.why)
			}
		}
		for _, p := range b.panes {
			if p.tree != nil || (p.old != nil) != c.had {
				t.Errorf("%v: %s would use the copy that is not there", c.err, p.Name)
			}
		}
		if got := strings.Contains(b.panes[1].why, "had a copy before"); got != c.had {
			t.Errorf("%v: %q", c.err, b.panes[1].why)
		}
		if x := b.snapshot(); (x.Tiles[1].Tree != nil) != c.had {
			t.Errorf("%v: the session forgets the copies", c.err)
		}
	}
}

// A crash in the middle of a long turn must not cost all of it.
func TestSavedWhileItWorks(t *testing.T) {
	b := window(t, 120, 40, 1)
	b.write("hello")
	b.keys("enter")
	b.event(0, provider.Text{ID: "1", Delta: "half an answer"})
	if !b.saving {
		t.Fatal("nothing will be saved before the turn ends")
	}
	b.do(saveMsg{})
	_ = b.saver.wait()
	s, err := session.Load(b.sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if log := s.Tiles[0].Log; len(log) != 2 || log[1].Text != "half an answer" {
		t.Errorf("%+v", log)
	}
	b.event(0, provider.Text{ID: "1", Delta: ", and more"})
	if !b.saving {
		t.Error("only the first part is saved")
	}
}

func TestFailedSaveIsSaid(t *testing.T) {
	b := window(t, 120, 40, 1)
	if err := os.MkdirAll(config.DataDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config.DataDir(), "sessions"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	b.write("hello")
	b.keys("enter")
	_ = b.saver.wait()
	b.keys("up")
	b.shows("This session could not be saved")
}

// The last save wins, also when many come at once.
func TestSaverKeepsTheNewest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	s, x := &saver{}, session.New("/x")
	for i := range 200 {
		y := *x
		y.Title = fmt.Sprint(i)
		s.put(&y)
	}
	if err := s.wait(); err != nil {
		t.Fatal(err)
	}
	if got, err := session.Load(x.ID); err != nil || got.Title != "199" {
		t.Errorf("%v %+v", err, got)
	}
}

// An errand that writes files is finished before the window goes, and what
// came of it is not lost.
func TestErrands(t *testing.T) {
	e := &errands{}
	begun, wait := make(chan bool), make(chan bool)
	go e.do(func() tea.Msg { close(begun); <-wait; return noteMsg{text: "done"} })()
	<-begun
	heard := e.do(func() tea.Msg { return noteMsg{text: "heard"} })().(errandMsg)
	if m := e.take(heard.n).(noteMsg); m.text != "heard" {
		t.Error(m)
	}
	go func() { time.Sleep(20 * time.Millisecond); close(wait) }()
	if got := e.finish(); len(got) != 1 || got[0].(noteMsg).text != "done" {
		t.Errorf("%v", got)
	}
	if m := e.do(func() tea.Msg { t.Error("it ran after the end"); return nil })(); m != nil {
		t.Error(m)
	}
}

func TestPickedNumbersAreMarked(t *testing.T) {
	b := window(t, 100, 40, 1)
	b.event(0, provider.Question{ID: "9", Items: []provider.QuestionItem{{ID: "a", Text: "Which?", Many: true, Options: []provider.Option{{Label: "Red"}, {Label: "Green"}, {Label: "Blue"}}}}})
	b.later(answer.Pause)
	b.write("13")
	b.shows("☑ Red", "☐ Green", "☑ Blue")
	b.write(" or so")
	b.shows("☐ Red", "☐ Blue")
	b.keys("enter")
	if got := b.agent(0).told(); got != "reply 9 map[a:[13 or so]]" {
		t.Errorf("told %q", got)
	}
}

// After an error, messages that waited are not sent. With a used-up limit
// each of them would fail too.
func TestNothingIsSentAfterAnError(t *testing.T) {
	b := window(t, 100, 40, 1)
	for _, s := range []string{"one", "two", "three"} {
		b.write(s)
		b.keys("enter")
		b.event(0, provider.TurnStarted{})
	}
	b.event(0, provider.TurnEnded{Err: "You've hit your usage limit"})
	if got := b.agent(0).told(); got != "send one" {
		t.Errorf("told %q", got)
	}
	if got := b.edit.String(); got != "two\n\nthree" || len(b.panes[0].queue) != 0 {
		t.Errorf("the prompt holds %q", got)
	}
	b.shows("You've hit your usage limit", "back in the prompt")
	b.keys("enter")
	if got := b.agent(0).told(); got != "send one\nsend two\n\nthree" {
		t.Errorf("told %q", got)
	}
}

// The tool began a new conversation by itself. What was said before is not in
// it, so it is not copied or handed over any more.
func TestTheToolStartsOver(t *testing.T) {
	b := window(t, 100, 40, 1)
	b.event(0, provider.TextDone{ID: "1", Text: "the old answer"})
	b.event(0, provider.Forgot{})
	b.shows("the old answer", "New conversation.")
	if got := b.panes[0].lastReply(); got != "" {
		t.Errorf("the last reply is %q", got)
	}
}

// Only a tile that takes a prompt greets.
func TestGreetings(t *testing.T) {
	b := window(t, 100, 40, 1)
	hello := b.panes[0].look.Greeting
	for s, greets := range map[state]bool{ready: true, working: true, starting: true, signedOut: false, missing: false, ended: false, held: false} {
		b.panes[0].state = s
		if got := strings.Count(b.screen(), hello); got != map[bool]int{true: 2}[greets] {
			t.Errorf("in state %d the greeting is there %d times:\n%s", s, got, b.screen())
		}
	}
}

// A message that waited when the window closed is not lost.
func TestWaitingMessagesAreSaved(t *testing.T) {
	b := window(t, 120, 40, 2)
	for i, text := range []string{"for the first", "for the second"} {
		b.keys("ctrl+]")
		b.write(fmt.Sprint(i + 1))
		b.event(i, provider.TurnStarted{})
		b.write(text)
		b.keys("enter")
	}
	x := b.snapshot()
	again, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: x})
	if err != nil {
		t.Fatal(err)
	}
	if got := again.edit.String(); got != "for the first" {
		t.Errorf("the prompt holds %q", got)
	}
	log := again.panes[1].log
	if n := len(log); n == 0 || !strings.Contains(log[n-1].Text, "Press Up") {
		t.Errorf("the second tile does not say where its message is")
	}
	again.edit.Clear()
	again.edit.Key(press("up"))
	if got := again.edit.String(); got != "for the second" {
		t.Errorf("up gives %q", got)
	}
	if (&session.Session{Tiles: []session.Tile{{Waiting: []string{"x"}}}}).Worth() != true {
		t.Error("a session with only a waiting message is thrown away")
	}
}

// What a tool says at every start is said once.
func TestSaidOnce(t *testing.T) {
	b := window(t, 130, 44, 1)
	for range 2 {
		b.event(0, provider.Notice{Text: "Line 3 of your rules is wrong.", Once: true})
		b.event(0, provider.Notice{Text: "Again and again."})
	}
	if s := b.screen(); strings.Count(s, "Line 3") != 1 || strings.Count(s, "Again and again.") != 2 {
		t.Error(s)
	}
}

// A picture of an option keeps its rows and its spaces.
func TestPreviewOfAnOption(t *testing.T) {
	b := window(t, 130, 44, 1)
	b.event(0, provider.Question{ID: "1", Items: []provider.QuestionItem{{ID: "q", Text: "Which one?", Options: []provider.Option{
		{Label: "Box", About: "With a border", Preview: "+-----+\n|  a \x1b[2J |\n+-----+"}, {Label: "None"}}}}})
	b.shows("1 Box  With a border", "  +-----+ ", "  |  a  | ", "2 None")
}

// A message that was cut off is not left standing beside the whole one.
func TestCutMessageGoes(t *testing.T) {
	b := window(t, 130, 44, 1)
	b.event(0, provider.Text{ID: "1", Delta: "The answ"})
	b.shows("The answ")
	b.event(0, provider.TextDone{ID: "1"})
	b.event(0, provider.TextDone{ID: "never seen"})
	b.event(0, provider.TextDone{ID: "2", Text: "It is 7."})
	b.hides("The answ")
	if b.shows("It is 7."); len(b.panes[0].log) != 1 {
		t.Errorf("%d entries", len(b.panes[0].log))
	}
}
