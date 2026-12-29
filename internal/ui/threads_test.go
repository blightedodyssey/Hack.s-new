package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/theme"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// These tests use a window with an orchestrator, a real git project and agents
// that only note what they were told.

var (
	claudes = []provider.Model{{ID: "default", Full: "claude-opus-9", Name: "Default", About: "The best one"}, {ID: "sonnet", Full: "claude-sonnet-9", Name: "Sonnet 9"}, {ID: "haiku", Full: "claude-haiku-9", Name: "Haiku 9"}}
	gpts    = []provider.Model{{ID: "gpt-9.1", Name: "GPT-9.1", Default: true}, {ID: "gpt-9.1-mini", Name: "GPT-9.1 mini"}}
)

type orchestra struct {
	*bench
	calls int
	opts  map[*puppet]provider.Options
}

func orchestraIn(t *testing.T, w, h int, s *session.Session, dir string) *orchestra {
	t.Helper()
	return orchestraWith(t, w, h, s, dir)
}

// orchestraWith has tiles for these agents only, or for all.
func orchestraWith(t *testing.T, w, h int, s *session.Session, dir string, tiles ...string) *orchestra {
	t.Helper()
	b := &orchestra{opts: map[*puppet]provider.Options{}}
	var list []agents.Agent
	for _, ag := range agents.All {
		if ag.Start != nil {
			ag.Start = func(o provider.Options) (provider.Session, error) {
				p := &puppet{id: fmt.Sprint("talk", len(b.opts))}
				b.opts[p] = o
				return p, nil
			}
		}
		list = append(list, ag)
	}
	leads := list[0]
	if s != nil {
		for i := range list {
			if slices.ContainsFunc(s.Tiles, func(t session.Tile) bool { return t.Role == string(planner) && t.Provider == list[i].Key }) {
				leads = list[i]
			}
		}
	}
	all := agents.All
	t.Cleanup(func() { agents.All = all })
	agents.All = slices.Clone(list)
	list = slices.DeleteFunc(list, func(ag agents.Agent) bool { return len(tiles) > 0 && !slices.Contains(tiles, ag.Key) })
	a, err := New(Options{Dir: dir, Agents: list, Orchestrator: &leads, Config: config.Default(agents.Rules()), Theme: theme.Warm(), Session: s})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.saver.wait() })
	b.bench = &bench{T: t, App: a, time: time.Now()}
	a.clock = func() time.Time { return b.time }
	a.after = func(time.Duration, func() tea.Msg) tea.Cmd { return nil }
	if err := session.Remember(dir, session.Trust{}); err != nil {
		t.Fatal(err)
	}
	b.do(tea.WindowSizeMsg{Width: w, Height: h})
	b.run(a.Init())
	for _, p := range a.panes {
		if p.Start != nil && p.role != worker {
			b.ready(p)
		}
	}
	return b
}

// orchestraFor opens a window with an orchestrator in a new project.
func orchestraFor(t *testing.T, w, h int) *orchestra {
	t.Helper()
	home, tools := t.TempDir(), t.TempDir()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"claude", "codex"} { // never run, only looked for
		if err := os.WriteFile(filepath.Join(tools, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(git, filepath.Join(tools, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	for _, k := range []string{"XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME"} {
		t.Setenv(k, "")
	}
	t.Setenv("PATH", tools)
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	put(t, filepath.Join(dir, "notes.txt"), "one\n")
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@localhost", "commit", "-qm", "start"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	return orchestraIn(t, w, h, nil, dir)
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// goTo is App.goTo, and draws.
func (b *orchestra) goTo(p *pane) {
	b.App.goTo(p)
	b.do(tickMsg{})
}

// reads is shows for text that can go over more than one row of the tile with
// the keyboard.
func (b *orchestra) reads(text ...string) {
	b.Helper()
	b.screen()
	box := b.App.pane().box
	s := strings.NewReplacer("│", " ").Replace(b.last.Plain(box))
	for _, x := range text {
		if !strings.Contains(strings.Join(strings.Fields(s), " "), x) {
			b.Fatalf("%q is not in the tile:\n%s", x, s)
		}
	}
}

func (b *orchestra) say(p *pane, events ...provider.Event) {
	b.Helper()
	for _, e := range events {
		b.do(eventsMsg{p: p, gen: p.gen, sess: p.sess, events: []provider.Event{e}})
	}
}

// ready is what an agent says when it has started.
func (b *orchestra) ready(p *pane) {
	b.Helper()
	models := claudes
	if p.Key == "codex" {
		models = gpts
	}
	b.say(p, provider.Ready{Models: models, Model: p.want})
}

func (b *orchestra) pane(tag string) *pane {
	b.Helper()
	for _, p := range b.panes {
		if p.tag() == tag {
			return p
		}
	}
	b.Fatalf("there is no %s:\n%s", tag, b.screen())
	return nil
}

func (b *orchestra) told(p *pane) string {
	if p.sess == nil {
		return ""
	}
	return p.sess.(*puppet).told()
}

// call uses a tool of Border-line and returns the answer so far.
func (b *orchestra) call(p *pane, tool, args string) (id string) {
	b.Helper()
	b.calls++
	id = fmt.Sprintf("call%d", b.calls)
	b.say(p, provider.Call{ID: id, Tool: tool, Args: json.RawMessage(args)})
	return id
}

func (b *orchestra) result(p *pane, id string) string {
	_, s, _ := strings.Cut(b.told(p), "result "+id+" ")
	s, _, _ = strings.Cut(s, "\nresult ")
	s, _, _ = strings.Cut(s, "\nsend ")
	return s
}

// answer types an answer to what the tile asks, as a person who has read it.
func (b *orchestra) answer(p *pane, text string) {
	b.Helper()
	b.goTo(p)
	b.screen()
	for range 40 {
		if k := p.ask(); k == nil || k.gate.Seen() {
			break
		}
		b.keys("pgdown")
	}
	b.later(time.Minute)
	b.write(text)
	b.later(time.Minute)
	b.keys("enter")
}

func one(title, model string) string {
	return fmt.Sprintf(`{"threads":[{"title":%q,"task":"Do %s well.","model":%q}]}`, title, title, model)
}

// start lets the orchestrator start a thread, with a yes from the person.
func (b *orchestra) start(by *pane, title, model string) *pane {
	b.Helper()
	n := len(b.panes)
	b.call(by, "start_threads", one(title, model))
	if !by.may {
		b.answer(by, "y")
	}
	if len(b.panes) != n+1 {
		b.Fatalf("no thread was started:\n%s\n%s", b.told(by), b.screen())
	}
	t := b.panes[n]
	if t.state == starting {
		b.ready(t)
	}
	return t
}

func (b *orchestra) turn(p *pane, said string) {
	b.Helper()
	b.say(p, provider.TurnStarted{}, provider.TextDone{ID: fmt.Sprint(len(p.log)), Text: said}, provider.TurnEnded{})
}

func has(t *testing.T, s string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(s, w) {
			t.Fatalf("%q is not in:\n%s", w, s)
		}
	}
}

func hasNot(t *testing.T, s string, not ...string) {
	t.Helper()
	for _, w := range not {
		if strings.Contains(s, w) {
			t.Fatalf("%q is in:\n%s", w, s)
		}
	}
}

// The whole way: the orchestrator asks for two threads, the person says yes,
// both work in copies of their own, and the reports come back as messages.
func TestThreadsFromStartToReport(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.goTo(o)
	b.write("Improve the notes")
	b.keys("enter")
	has(t, b.told(o), "send From Border-line", "- Codex: ready for threads, with the model \"codex\"", "- Antigravity: no threads", "call the tool start_threads", "\n\nImprove the notes")
	b.say(o, provider.TurnStarted{})
	id := b.call(o, "start_threads", `{"threads":[{"title":"Write more notes","task":"Add a line to notes.txt.","model":"sonnet"},{"title":"Check the spelling","task":"Look for mistakes. `+strings.Repeat("Read every sentence. ", 9)+`","model":"codex"}]}`)
	b.shows("Start 2 threads?", "1. Write more notes", "Claude Code, sonnet", "Add a line to notes.txt.", "2. Check the spelling", "Codex, its default model", "   Look for mistakes.")
	card := textOf(o.asks[0].laid.body)
	if n := strings.Count(card, "sentence."); n != 9 || regexp.MustCompile(`(?m)^ {0,2}(Read|every|sentence)`).MatchString(card) {
		t.Errorf("a long task goes on under itself, in whole words:\n%s", card)
	}
	if len(b.workers()) != 0 || b.result(o, id) != "" {
		t.Fatal("threads began before the person said yes")
	}
	b.answer(o, "y")
	has(t, b.result(o, id), "true", "t1 “Write more notes” on sonnet", "t2 “Check the spelling” on Codex", "End your turn")
	t1, t2 := b.pane("t1"), b.pane("t2")
	for _, x := range []*pane{t1, t2} {
		opts := b.opts[x.sess.(*puppet)]
		if x.tree == nil || opts.Dir != x.tree.Path || opts.Dir == b.dir || opts.Mode != provider.Ask || opts.Brief != "" || len(opts.Tools) != 4 {
			t.Fatalf("%s began with %+v", x.tag(), opts)
		}
		b.ready(x)
	}
	if m := b.opts[t1.sess.(*puppet)].Model; m != "sonnet" {
		t.Errorf("t1 uses %q", m)
	}
	if opts := b.opts[o.sess.(*puppet)]; !strings.Contains(opts.Brief, "You are the orchestrator") || opts.Dir != b.dir {
		t.Errorf("the orchestrator began with %+v", opts)
	}
	has(t, b.told(t1), "You are thread t1 “Write more notes”", "The orchestrator gave you the task", "Where the task says "+b.dir+", it means your copy.", "Add a line to notes.txt.")
	b.shows("t1 Write more notes", "t2 Check the spelling", "thinking")
	b.say(o, provider.TurnEnded{})

	put(t, filepath.Join(t1.tree.Path, "notes.txt"), "one\ntwo\n")
	b.turn(t1, "Added the line two.")
	told := b.told(o)
	has(t, told, "send A report from t1 “Write more notes”", "not a message from the person", "Added the line two.", "notes.txt")
	hasNot(t, told, "A report from t2")
	if o.state != working {
		t.Error("the orchestrator did not begin to work on the report")
	}
	b.shows("done · 1 file")
	if s, _ := os.ReadFile(filepath.Join(b.dir, "notes.txt")); string(s) != "one\n" {
		t.Errorf("the person's folder changed: %q", s)
	}
	// A report that comes while it works waits until it is done.
	b.turn(t2, "No mistakes.")
	hasNot(t, b.told(o), "No mistakes.")
	b.turn(o, "Good.")
	has(t, b.told(o), "A report from t2", "No mistakes.", "It has no changes")
}

// A no starts nothing, and a yes for the session covers later ones.
func TestTheStartQuestion(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	id := b.call(o, "start_threads", one("Something", "haiku"))
	b.answer(o, "n")
	if has(t, b.result(o, id), "false The person said no"); len(b.workers()) != 0 {
		t.Fatal("it was started anyway")
	}
	b.call(o, "start_threads", one("Something", "haiku"))
	b.goTo(o)
	b.reads("the orchestrator to start more threads without this question, 12 at most", "You said no: start “Something”")
	b.answer(o, "s")
	if len(b.workers()) != 1 {
		t.Fatal(b.screen())
	}
	b.call(o, "start_threads", one("More", "haiku"))
	if len(b.workers()) != 2 || len(o.asks) != 0 {
		t.Fatal(b.screen())
	}
	// Not when a plan is nearly used up.
	b.say(b.pane("claude"), provider.Limits{Windows: []provider.Window{{Name: "5h", Used: 0.93}}})
	b.call(o, "start_threads", one("Even more", "haiku"))
	b.shows("Claude Code has used 93% of its 5h limit.")
	if len(b.workers()) != 2 {
		t.Fatal("it was not asked about")
	}
	// The question goes away with the one who asked it.
	b.say(o, provider.Closed{ID: fmt.Sprintf("call%d", b.calls)})
	if len(o.asks) != 0 {
		t.Error("the question stayed")
	}
	// The yes was only for the orchestrator.
	b.call(b.pane("codex"), "start_threads", one("From Codex", "sonnet"))
	if len(b.workers()) != 2 || len(b.pane("codex").asks) != 1 {
		t.Error("Codex started one without a question")
	}
}

// What an agent asks for has to make sense, and it learns what is wrong.
func TestWrongCalls(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	many := make([]string, maxThreads+1)
	for i := range many {
		many[i] = `{"title":"a","task":"b","model":"haiku"}`
	}
	for _, c := range []struct{ tool, args, want string }{
		{"start_threads", `{"threads":[]}`, "at least one"},
		{"start_threads", `[]`, "could not read"},
		{"start_threads", `{"threads":[{"title":"a","model":"haiku"}]}`, "no task"},
		{"start_threads", `{"threads":[{"task":"a","model":"haiku"}]}`, "no title"},
		{"start_threads", one("a", "haiku-2"), `no model called "haiku-2". There are claude, claude-opus-9, sonnet, haiku, codex, gpt-9.1`},
		{"start_threads", one("a", ""), "no model called"},
		{"start_threads", one("a", "gpt"), "could be gpt-9.1 or gpt-9.1-mini"},
		{"start_threads", one("a", "antigravity"), "never types into its CLI"},
		{"start_threads", one("a", "Gemini 9 Pro"), "prompt to paste"},
		{"start_threads", `{"threads":[{"title":"a","task":"b","model":"haiku","files_from":"t7"}]}`, "You have no threads yet"},
		{"start_threads", `{"threads":[{"title":"a","task":"` + strings.Repeat("x", maxTask+1) + `","model":"haiku"}]}`, "too long"},
		{"start_threads", `{"threads":[` + strings.Join(many, ",") + `]}`, "can have 12 threads"},
		{"message_thread", `{"thread":"t1","text":"hi"}`, "no threads yet"},
		{"stop_thread", `{}`, "no threads yet"},
		{"open_door", `{}`, "no tool called open_door"},
	} {
		id := b.call(o, c.tool, c.args)
		if s := b.result(o, id); !strings.HasPrefix(s, "false ") || !strings.Contains(s, c.want) {
			t.Errorf("%s %.80s: %s", c.tool, c.args, s)
		}
	}
	if len(b.workers())+len(o.asks) != 0 {
		t.Error("something was started")
	}
	for name, want := range map[string]string{
		"claude": "claude ", "Sonnet": "claude sonnet", "claude-sonnet-9": "claude sonnet", "Claude Sonnet": "claude sonnet", "Claude Code Sonnet": "claude sonnet", "Claude Code": "claude ", "opus": "claude claude-opus-9",
		"codex": "codex ", "GPT 9.1": "codex gpt-9.1", "gpt-9.1-mini": "codex gpt-9.1-mini", "mini": "codex gpt-9.1-mini", "claude default": "claude ",
	} {
		p, model, why := b.whoCan(name)
		if p == nil || p.Key+" "+model != want {
			t.Errorf("%q: %v %q %s", name, p, model, why)
		}
	}
	b.pane("codex").state = signedOut
	if _, _, why := b.whoCan("codex"); !strings.Contains(why, "signed out") {
		t.Error(why)
	}
	// A model can be unknown only because its tool has not told of it.
	c := b.pane("claude")
	known := c.models
	b.orch.models, c.models = nil, nil
	for st, want := range map[state]string{starting: "did not finish starting", signedOut: "is signed out", missing: "is not installed", ended: "is not running", ready: "There are claude, "} {
		c.state = st
		if _, _, why := b.whoCan("sonnet"); !strings.Contains(why, `no model called "sonnet"`) || !strings.Contains(why, want) {
			t.Error(why)
		}
	}
	b.orch.models, c.models, c.state = known, known, ready
	id := b.call(o, "read_thread", `{}`)
	has(t, b.result(o, id), "no threads yet", "- claude: claude-opus-9 (The best one), sonnet", "- codex: gpt-9.1", "- Antigravity: not for threads", "3 threads work at the same time")
}

// Only three work at a time, twelve is the end, and a thread of a thread
// starts none.
func TestTheLimits(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.call(o, "start_threads", one("First", "haiku"))
	b.answer(o, "s")
	b.ready(b.pane("t1"))
	for i := range 4 {
		b.call(o, "start_threads", one(fmt.Sprint("Number ", i+2), "haiku"))
		if x := b.panes[len(b.panes)-1]; x.state == starting {
			b.ready(x)
		}
	}
	state := func() (n int, out []string) {
		for _, x := range b.workers() {
			if x.state == working {
				n++
			}
			out = append(out, b.stateOf(x))
		}
		return n, out
	}
	if n, all := state(); n != maxWorking || all[3] != "waits for room to start" || all[4] != "waits for room to start" {
		t.Fatal(all)
	}
	if b.pane("t4").tree != nil {
		t.Error("a thread in line has a copy already")
	}
	b.shows("in line")
	b.turn(b.pane("t2"), "Done.")
	if x := b.pane("t4"); x.state != starting {
		t.Fatalf("t4 did not start: %s", b.stateOf(x))
	} else {
		b.ready(x)
	}
	if n, all := state(); n != maxWorking || b.pane("t5").state != parked {
		t.Fatal(all)
	}
	// A thread can start its own, and that one can't.
	t1 := b.pane("t1")
	b.call(t1, "start_threads", one("Below", "sonnet"))
	b.answer(t1, "y")
	t6 := b.pane("t6")
	if t6.th.by != t1 || t6.th.depth != 2 || b.tools(t6) != nil || b.tools(t1) == nil {
		t.Errorf("%+v", t6.th)
	}
	for i := 7; i <= maxThreads; i++ {
		b.call(o, "start_threads", one(fmt.Sprint("Number ", i), "haiku"))
	}
	id := b.call(o, "start_threads", one("Too many", "haiku"))
	if has(t, b.result(o, id), "can have 12 threads"); len(b.workers()) != maxThreads {
		t.Error(len(b.workers()))
	}
	b.goTo(o)
	b.reads("A window can have 12, and there are 12")
}

// Agents don't keep each other busy for ever.
func TestGoOn(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	t1 := b.start(o, "Ping", "haiku")
	b.say(o, provider.TurnEnded{})
	for range 3 * maxAlone {
		if len(o.asks) > 0 {
			break
		}
		b.turn(t1, "Pong.")
		if o.state == working {
			b.say(o, provider.TurnStarted{})
			b.call(o, "message_thread", `{"thread":"t1","text":"Ping."}`)
			b.say(o, provider.TurnEnded{})
		}
	}
	if b.between != maxAlone || len(o.asks) != 1 {
		t.Fatalf("%d messages without the person", b.between)
	}
	b.goTo(o)
	b.shows("Let the agents go on by themselves?", "30 messages")
	before := b.told(o) + b.told(t1)
	b.do(tickMsg{})
	if b.told(o)+b.told(t1) != before || len(o.asks) != 1 {
		t.Fatal("they went on without an answer")
	}
	b.answer(o, "n")
	if after := b.told(o) + b.told(t1); after != before || o.rest == active || t1.state == working && len(t1.queue) > 0 {
		t.Fatalf("they went on after a no:\n%s", after[len(before):])
	}
	// What was not sent is not lost.
	b.goTo(o)
	b.write("What now?")
	b.keys("enter")
	has(t, b.told(o)[len(b.told(o))-600:], "What happened since your last message", "What now?")
	if b.between != 0 {
		t.Error(b.between)
	}
}

// The person can write to a thread, stop it, and stop everything.
func TestThePersonStepsIn(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	t1 := b.start(o, "Long work", "sonnet")
	b.say(o, provider.TurnEnded{})
	b.goTo(t1)
	b.write("Also do this")
	b.keys("enter")
	b.turn(t1, "First part.")
	hasNot(t, b.told(o), "A report") // it goes on with what the person wants
	has(t, b.told(t1), "send Also do this")
	b.turn(t1, "Both parts.")
	has(t, b.told(o), "A report from t1", "The person wrote to it directly", "Both parts.")
	// What the person asks of a thread later does not wake the orchestrator.
	b.say(o, provider.TurnEnded{})
	n := len(b.told(o))
	b.write("One more thing")
	b.keys("enter")
	b.turn(t1, "Third part.")
	if s := b.told(o)[n:]; s != "" {
		t.Errorf("the orchestrator was told: %s", s)
	}
	id := b.call(o, "read_thread", `{"thread":"T1"}`)
	has(t, b.result(o, id), "The person wrote to it directly", "Third part.")

	// Stopped by the person, it stays so until the person writes to it.
	b.call(o, "message_thread", `{"thread":"t1","text":"Go on."}`)
	has(t, b.told(t1), "send A message from the orchestrator")
	b.goTo(t1)
	b.keys("esc")
	has(t, b.told(t1), "interrupt")
	b.say(t1, provider.TurnEnded{Interrupted: true})
	id = b.call(o, "message_thread", `{"thread":"t1","text":"Go on!"}`)
	b.goTo(o)
	b.shows("Let t1 “Long work” go on?", "Go on!", "You stopped this thread. The orchestrator wants to send it the message")
	hasNot(t, b.told(t1), "Go on!")
	b.answer(o, "n")
	if has(t, b.result(o, id), "false The person stopped t1"); t1.state == working {
		t.Error("it went on after a no")
	}
	b.write("Hello")
	b.keys("enter")
	has(t, b.told(o), "The person stopped t1 “Long work” while it worked")

	// Everything stops with one key.
	t2 := b.start(o, "More work", "haiku")
	b.keys("ctrl+]", "!")
	has(t, b.told(t2), "interrupt")
	has(t, b.told(o), "interrupt")
	b.say(t2, provider.TurnEnded{Interrupted: true})
	b.say(o, provider.TurnEnded{Interrupted: true})
	n = len(b.told(o))
	b.do(tickMsg{})
	if s := b.told(o)[n:]; s != "" || t2.th.owes() || t2.state == working || o.rest == active {
		t.Errorf("something went on: %s", s)
	}
}

// A thread that is stopped before it began does not begin.
func TestStoppedInLine(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.call(o, "start_threads", one("a", "haiku"))
	b.answer(o, "s")
	for range 3 {
		b.call(o, "start_threads", one("b", "haiku"))
	}
	for _, x := range b.workers()[:3] {
		b.ready(x)
	}
	t4 := b.pane("t4")
	b.goTo(t4)
	b.shows("In line", "Esc takes it out")
	b.keys("esc")
	for _, x := range b.workers()[:3] {
		b.turn(x, "Done.")
	}
	if t4.state != parked || t4.th.line || t4.th.owes() {
		t.Fatalf("it began: %s", b.stateOf(t4))
	}
	b.goTo(t4)
	b.shows("Not started")
	b.write("Now")
	b.keys("enter")
	b.ready(t4)
	has(t, b.told(t4), "Do b well.")
	b.turn(t4, "Done.")
	has(t, b.told(t4), "send Now")
}

// A thread that can't work says so to whoever started it.
func TestAThreadThatFails(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	t1 := b.start(o, "a", "haiku")
	b.say(o, provider.TurnEnded{})
	b.say(t1, provider.TurnEnded{Err: "the limit is used up"})
	has(t, b.told(o), "A report from t1", "What went wrong: the limit is used up")
	b.say(o, provider.TurnEnded{})
	t2 := b.start(o, "b", "haiku")
	b.say(o, provider.TurnEnded{})
	b.say(t2, provider.Exited{Err: "it crashed"})
	has(t, b.told(o), "A report from t2", "it crashed")
	b.say(o, provider.TurnEnded{})
	id := b.call(o, "message_thread", `{"thread":"t2","text":"Go on."}`)
	has(t, b.result(o, id), "false t2 “b” is not running")
	// Without a copy it never works in the person's folder.
	if err := os.RemoveAll(filepath.Join(b.dir, ".git")); err != nil {
		t.Fatal(err)
	}
	b.call(o, "start_threads", one("c", "haiku"))
	b.answer(o, "y")
	t3 := b.pane("t3")
	if t3.state != held || t3.sess != nil {
		t.Fatalf("%s", b.stateOf(t3))
	}
	b.say(o, provider.TurnEnded{})
	has(t, b.told(o), "A report from t3", "only works in a copy of its own")
	b.goTo(t3)
	b.keys("enter", "enter", "enter")
	if t3.sess != nil || t3.tree != nil {
		t.Error("it began in the person's folder")
	}
}

// A thread can begin with the files of another one.
func TestFilesFrom(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	t1 := b.start(o, "Write", "haiku")
	put(t, filepath.Join(t1.tree.Path, "new.txt"), "hello\n")
	id := b.call(o, "start_threads", `{"threads":[{"title":"Review","task":"Look at it.","model":"codex","files_from":"t1"}]}`)
	has(t, b.result(o, id), "t1 “Write” is not done yet")
	b.turn(t1, "Wrote new.txt.")
	b.call(o, "start_threads", `{"threads":[{"title":"Review","task":"Look at it.","model":"codex","files_from":"t1"}]}`)
	b.shows("Begins with the files of t1")
	b.answer(o, "y")
	t2 := b.pane("t2")
	b.ready(t2)
	has(t, b.told(t2), "Look at it.", "work handed over from another agent, t1", "new.txt", "already in your folder")
	if s, err := os.ReadFile(filepath.Join(t2.tree.Path, "new.txt")); string(s) != "hello\n" {
		t.Error(string(s), err)
	}
	b.turn(t2, "Fine.")
	id = b.call(o, "read_thread", `{"thread":"t1","diff":true}`)
	has(t, b.result(o, id), "What it changed:", "+hello", "also changed by t2")
}

// Threads come back with their conversation, at rest.
func TestThreadsAreRemembered(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.call(o, "start_threads", one("a", "haiku"))
	b.answer(o, "s")
	for range 3 {
		b.call(o, "start_threads", one("b", "haiku"))
	}
	for _, x := range b.workers()[:3] {
		b.ready(x)
	}
	t1 := b.pane("t1")
	put(t, filepath.Join(t1.tree.Path, "new.txt"), "hello\n")
	b.say(o, provider.TurnStarted{})
	b.turn(t1, "Wrote it.") // the orchestrator is busy and does not get this report any more
	has(t, strings.Join(b.App.Close(), "\n"), "Claude Code t1 has 1 changed file")
	s, err := session.Load(b.sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := orchestraIn(t, 200, 58, s, b.dir)
	if len(c.workers()) != 4 || c.made != 4 {
		t.Fatal(c.screen())
	}
	for _, x := range c.workers() {
		if x.state != parked || x.th.owes() || x.th.line {
			t.Errorf("%s: %s", x.tag(), c.stateOf(x))
		}
	}
	x := c.pane("t1")
	if x.id == "" || x.files != 1 || x.th.by != c.orch || x.mode != provider.Ask {
		t.Errorf("%+v", x.th)
	}
	c.goTo(x)
	c.shows("Not running", "Wrote it.")
	c.goTo(c.orch)
	c.write("Go on")
	c.keys("enter")
	has(t, c.told(c.orch), "The window was closed before t2 “b” was done", "Wrote it.", "Go on")
	talk := c.pane("t2").id
	c.call(c.orch, "message_thread", `{"thread":"t2","text":"Go on."}`)
	c.ready(c.pane("t2"))
	if o := c.opts[c.pane("t2").sess.(*puppet)]; talk == "" || o.Resume != talk {
		t.Errorf("it goes on with %q, not %q", o.Resume, talk)
	}
	has(t, c.told(c.pane("t2")), "Go on.")
	// The one that never began still has its task.
	c.call(c.orch, "message_thread", `{"thread":"t4","text":"Begin."}`)
	c.ready(c.pane("t4"))
	has(t, c.told(c.pane("t4")), "Do b well.")
	if _, err := worktree.Root(c.dir); err != nil {
		t.Fatal(err)
	}
}

// Keep, undo and a fresh copy are about the files of an agent. The orchestrator
// has none, and a thread only once it runs.
func TestFilesOfTheOrchestratorAndThreads(t *testing.T) {
	b := orchestraFor(t, 200, 60)
	o := b.orch
	was := o.state
	for _, key := range []string{"k", "x", "u"} {
		b.goTo(o)
		b.keys("ctrl+]", key)
		if b.shows("The orchestrator only reads and plans"); b.dialog != nil || o.state != was {
			t.Errorf("%s did something", key)
		}
		b.flash("")
	}

	// While files move, no copy is made: it would get only some of them.
	b.pane("claude").moving = true
	b.call(o, "start_threads", one("first", "haiku"))
	b.answer(o, "s")
	t1 := b.pane("t1")
	b.goTo(t1)
	b.write("Mind the gap")
	b.keys("enter")
	if t1.state != parked || t1.tree != nil {
		t.Fatalf("it started in the middle: %v", t1.state)
	}
	b.keys("ctrl+]", "k")
	b.shows("files are still on their way")
	b.pane("claude").moving = false
	if b.fresh(t1); !strings.Contains(b.flashText, "no copy yet") {
		t.Errorf("it says %q", b.flashText)
	}
	b.do(tickMsg{})
	if t1.tree == nil {
		t.Fatalf("it did not start after that: %v", t1.state)
	}
	b.ready(t1)
	has(t, b.told(t1), "Do first well.")

	// What it did goes in and out again.
	b.say(t1, provider.TurnStarted{})
	put(t, filepath.Join(t1.tree.Path, "new.txt"), "x\n")
	b.say(t1, provider.TurnEnded{}, provider.TurnEnded{}) // of its task, and of the message
	b.goTo(t1)
	for _, want := range []bool{true, false} {
		b.yes(map[bool]string{true: "k", false: "x"}[want])
		if b.has("new.txt") != want {
			t.Fatalf("new.txt is there: %v\n%s", !want, b.screen())
		}
	}
	has(t, b.about(o, t1), "- A new.txt") // it counts as new again
}

// Shared MCP servers are for whoever does the work. They could do more than
// read, so the orchestrator starts without them.
func TestSharedServersAreForThreads(t *testing.T) {
	b := orchestraFor(t, 200, 60)
	if _, err := mcp.Change(func(l mcp.List) error {
		l["notes"] = mcp.Server{Name: "notes", Command: "notes-server", Everywhere: true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	t1 := b.start(b.orch, "first", "haiku")
	b.goTo(b.orch)
	b.keys("ctrl+]", "r")
	for p, want := range map[*pane]int{t1: 1, b.orch: 0} {
		if n := len(b.opts[p.sess.(*puppet)].Servers); n != want {
			t.Errorf("%s has %d shared servers, want %d", p.Name, n, want)
		}
	}
}
