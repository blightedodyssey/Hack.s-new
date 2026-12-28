package ui

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/term"
)

// barOf is what the desktop's bar gets to read.
func barOf(b *bench) func() string {
	b.Helper()
	dir, err := os.MkdirTemp("", "bar") // the path to a socket has to be short
	if err != nil {
		b.Fatal(err)
	}
	b.Setenv("XDG_RUNTIME_DIR", dir)
	b.Cleanup(func() { b.bar.close(); _ = os.RemoveAll(dir) })
	b.do(nil)
	return func() string {
		b.Helper()
		all, _ := filepath.Glob(filepath.Join(dir, "borderline", "sources", "*.sock"))
		if len(all) != 1 {
			b.Fatalf("there is not one socket, but %v", all)
		}
		c, err := net.Dial("unix", all[0])
		if err != nil {
			b.Fatal(err)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(20 * time.Second))
		for _, kind := range []string{"hello", "get_snapshot"} {
			fmt.Fprintf(c, `{"protocol":"borderline.ipc.v1","kind":%q}`+"\n", kind)
		}
		r := bufio.NewScanner(c)
		if !r.Scan() || !r.Scan() {
			b.Fatal("no answer:", r.Err())
		}
		var s struct {
			Items []struct {
				ID       string
				Project  string `json:"project_id"`
				Agent    string `json:"agent_name"`
				State    string
				Summary  string
				Approval bool `json:"trusted_structured_approval"`
			}
		}
		if err := json.Unmarshal(r.Bytes(), &s); err != nil {
			b.Fatal(err)
		}
		var out []string
		for _, i := range s.Items {
			t := strings.TrimSpace(i.Agent + " " + i.State + " " + i.Summary)
			if i.Approval {
				t += " (approval)"
			}
			if i.Project != "project" || i.ID == "" {
				t += " " + i.Project + i.ID
			}
			out = append(out, t)
		}
		return strings.Join(out, "\n")
	}
}

func TestBarShowsTheTiles(t *testing.T) {
	b := window(t, 160, 40, 2)
	now := barOf(b)
	is := func(want string) {
		t.Helper()
		if got := now(); got != want {
			t.Fatalf("the bar reads\n%s\nand not\n%s", got, want)
		}
	}
	claude, other := b.panes[0].Name, b.panes[1].Name
	is(claude + " idle\n" + other + " idle")

	b.write("secret words")
	b.keys("enter")
	is(claude + " working\n" + other + " idle")
	b.event(0, approval("1", "rm -rf secret"))
	is(claude + " blocked It asks for permission (approval)\n" + other + " idle")
	b.event(0, provider.Closed{ID: "1"})
	b.event(0, provider.Question{ID: "2", Items: []provider.QuestionItem{{ID: "q", Text: "Which secret?"}}})
	is(claude + " blocked It has a question\n" + other + " idle")
	b.event(0, provider.Closed{ID: "2"})
	is(claude + " working\n" + other + " idle")
	b.event(0, provider.TurnEnded{})
	is(claude + " done Its turn is over\n" + other + " idle")

	b.write("again")
	b.keys("enter")
	is(claude + " working\n" + other + " idle")
	b.event(0, provider.TurnEnded{Interrupted: true})
	is(claude + " idle\n" + other + " idle")
	b.write("again")
	b.keys("enter")
	b.event(0, provider.TurnEnded{Err: "secret"})
	is(claude + " done There was an error\n" + other + " idle")
	b.event(0, provider.Limits{Windows: []provider.Window{{Name: "5-hour", Used: 1, Resets: b.time.Add(time.Hour)}}})
	b.write("again")
	b.keys("enter")
	b.event(0, provider.TurnEnded{Err: "secret"})
	if got := now(); !strings.Contains(got, "done The 5-hour limit is used up until ") {
		t.Fatal(got)
	}
	b.later(time.Hour)
	b.do(nil)
	is(claude + " done A limit was used up, and has started again\n" + other + " idle")
	b.panes[0].begin()
	if b.panes[0].over != (ending{}) {
		t.Fatal("the turn before still counts")
	}
	b.panes[0].state = ready

	p := b.panes[1]
	for _, x := range []struct {
		do   func()
		want string
	}{
		{func() { p.state = starting }, " idle It is starting"},
		{func() { p.state = signedOut }, " blocked It needs you to sign in"},
		{func() { p.state = ended }, " idle It has stopped"},
		{func() { p.state = held }, " blocked It waits for you"},
		{func() { p.state, p.cli = ready, true }, " unknown Its own CLI does not say what it does"},
		{func() { p.bell = true }, " blocked It waits for you"},
		{func() { p.bell, p.report = false, term.Status{State: term.Working} }, " working"},
		{func() { p.report = term.Status{State: term.Blocked, Kind: "permission"} }, " blocked It asks for permission"}, // but no approval
		{func() { b.reported(p, term.Status{State: term.Done}) }, " done Its turn is over"},
		{func() { b.reported(p, term.Status{State: term.Failed}) }, " done There was an error"},
		// What comes later has nothing to do with it.
		{func() { p.limits = []provider.Window{{Name: "5-hour", Used: 1, Resets: b.time.Add(time.Hour)}} }, " done There was an error"},
		{func() { p.behind = make([]provider.Task, 2) }, " done There was an error, 2 tasks still running in the background"},
		{func() { b.reported(p, term.Status{State: term.Idle}) }, " idle 2 tasks still running in the background"},
		{func() { p.behind = nil }, " idle"},
	} {
		x.do()
		b.do(nil)
		if _, got, _ := strings.Cut(now(), "\n"); got != other+x.want {
			t.Fatalf("got %q, want %q", got, other+x.want)
		}
	}
	// A tool that rang and then ended waits for nobody any more.
	b.ownCLI(1, `printf '\a'`)
	b.setFocus(true, 0)
	b.onTile(tileMsg{p: p, gen: p.gen})
	b.do(nil)
	if _, got, _ := strings.Cut(now(), "\n"); got != other+" blocked It waits for you" {
		t.Fatal(got)
	}
	p.tile.Close(0)
	b.onTile(tileMsg{p: p, gen: p.gen})
	b.do(nil)
	if _, got, _ := strings.Cut(now(), "\n"); got != other+" idle It has stopped" {
		t.Fatal(got)
	}
	// What an agent did before it was started again is over.
	p.tile, p.cli, p.over = nil, false, ending{why: "Its turn is over"}
	p.loading()
	p.state = ready
	b.do(nil)
	if _, got, _ := strings.Cut(now(), "\n"); got != other+" idle" {
		t.Fatal(got)
	}

	p.state = missing
	b.do(nil)
	if got := now(); strings.Contains(got, "\n") {
		t.Fatal("there is a card for an agent that is not installed:\n" + got)
	}
}

// A prompt that waits for a yes to changed settings waits for the person, and
// so does a tool that can't start before that.
func TestBarShowsAQuestionOfTheWindow(t *testing.T) {
	b := window(t, 120, 50, 2)
	now := barOf(b)
	b.place(b.dir, ".claude/settings.json", hook)
	b.write("two")
	b.keys("enter")
	b.shows("The settings of the tools have changed")
	if got := now(); got != b.panes[0].Name+" blocked It waits for you\n"+b.panes[1].Name+" idle" {
		t.Fatal(got)
	}
	if b.mayStart(b.panes[1]) {
		t.Fatal("it starts without a yes")
	}
	b.do(nil)
	if got := now(); strings.Count(got, " blocked It waits for you") != 2 {
		t.Fatal(got)
	}
	b.later(answer.Pause)
	b.keys("enter") // not now
	if got := now(); got != b.panes[0].Name+" done It did not get your message\n"+b.panes[1].Name+" blocked It could not start" {
		t.Fatal(got)
	}
	b.keys("enter")
	b.later(answer.Pause)
	b.keys("down", "enter")
	if got := now(); !strings.HasPrefix(got, b.panes[0].Name+" working") {
		t.Fatal(got)
	}
}

// Once the tool has started after all, that is over, also in its own CLI.
func TestBarForgetsAFailedStart(t *testing.T) {
	b := window(t, 120, 50, 2)
	now := barOf(b)
	p := b.panes[0]
	p.cli = true
	p.command = "/nowhere/tool"
	b.notStarted(p, "no")
	b.do(nil)
	if got := now(); !strings.HasPrefix(got, p.Name+" blocked It could not start") {
		t.Fatal(got)
	}
	p.command = "/bin/true"
	b.start(p)
	t.Cleanup(p.cutOff)
	if p.tile == nil {
		t.Fatal("it did not start: " + p.why)
	}
	p.state = ended // the person has closed it
	b.do(nil)
	if got := now(); !strings.HasPrefix(got, p.Name+" idle It has stopped") {
		t.Fatal(got)
	}
}

// So does a message that goes along with work whose tool settings nobody has
// decided about.
func TestBarShowsAQuestionAboutWork(t *testing.T) {
	const set = ".claude/settings.json"
	b := copies(t, 160, 50, 2)
	now := barOf(b)
	from := b.panes[0].tree.Path
	if err := os.Mkdir(filepath.Join(from, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	b.put(from, set, runsIt)
	b.put(from, "own", "x\n")
	b.hand(0, "1")
	b.later(answer.Pause)
	b.keys("2", "enter")
	b.write("go on")
	b.keys("enter")
	b.event(1, provider.TurnEnded{})
	if err := os.Remove(filepath.Join(from, set)); err != nil {
		t.Fatal(err)
	}
	b.put(from, "own", "y\n")
	b.hand(0, "1")
	b.write("again")
	b.keys("enter")
	b.shows("Claude Code's work changes what a tool runs")
	if got := now(); !strings.Contains(got, "\n"+b.panes[1].Name+" blocked It waits for you") {
		t.Fatal(got)
	}
	b.later(answer.Pause)
	b.keys("1", "enter")
	b.keys("enter")
	if got := now(); !strings.Contains(got, "\n"+b.panes[1].Name+" working") {
		t.Fatal(got)
	}
	b.event(1, provider.TurnEnded{})
	b.do(notGivenMsg{p: b.panes[1], m: message{text: "x"}, err: errors.New("half of it")})
	if got := now(); !strings.Contains(got, " done It did not get your message") {
		t.Fatal(got)
	}
}

// The name of a folder can be anything.
func TestBarGetsNoControlCharacters(t *testing.T) {
	b := window(t, 160, 40, 2)
	now := barOf(b)
	b.dir = filepath.Join(b.dir, "a\x1b[31mb\nc")
	b.do(nil)
	if got := now(); strings.Contains(got, "\x1b") || strings.Count(got, "\n") != 1 || !strings.Contains(got, "a") {
		t.Fatalf("%q", got)
	}
}

// The socket goes before anything else does.
func TestBarHearsOfTheEnd(t *testing.T) {
	b := window(t, 160, 40, 2)
	barOf(b)
	dir := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "borderline", "sources")
	agent := b.agent(0)
	var left []os.DirEntry
	look := func() {
		var err error
		if left, err = os.ReadDir(dir); err != nil {
			t.Error(err)
		}
	}
	agent.asked = look // the window asks each one for its id before it ends it
	agent.closing = func() {
		if len(left) > 0 {
			t.Error("an agent is ended while the bar still shows it:", left)
		}
	}
	b.Close()
	if !strings.Contains(agent.told(), "close") {
		t.Fatal("the agent was never ended")
	}
}

// Before the person trusts a folder, nothing is said about it, and without a
// desktop there is no socket and no complaint.
func TestBarHasNothing(t *testing.T) {
	b := window(t, 160, 40, 2)
	b.do(nil)
	if b.bar.feed != nil || b.flashText != "" {
		t.Fatal("there is no desktop here, but", b.flashText)
	}
	b = window(t, 160, 40, 2)
	for _, p := range b.panes {
		p.state = idle
	}
	b.bar = bar{}
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	b.do(nil)
	if left, _ := os.ReadDir(dir); len(left) > 0 || b.bar.tried {
		t.Fatal("the window made", left)
	}
}

// A thread has a card of its own. The orchestrator counts as working while a
// report is still to come, and no title is in a card, because an agent wrote it.
func TestBarShowsThreads(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	b.bar = bar{} // it looked for a desktop already
	read, name := barOf(b.bench), regexp.MustCompile(" "+filepath.Base(b.dir)+`\S+`)
	now := func() string { return name.ReplaceAllString(read(), "") }
	is := func(want string) {
		t.Helper()
		b.do(nil)
		if got := now(); got != want {
			t.Fatalf("the bar reads\n%s\nand not\n%s", got, want)
		}
	}
	o := b.orch
	tiles := "Claude Code idle\nCodex idle\nOrchestrator "
	is(tiles + "idle")
	b.goTo(o)
	b.write("Improve the notes")
	b.keys("enter")
	b.say(o, provider.TurnStarted{})
	b.call(o, "start_threads", one("Secret title", "sonnet"))
	is(tiles + "blocked It asks for permission (approval)")
	b.answer(o, "y")
	t1 := b.pane("t1")
	b.ready(t1)
	is(tiles + "working\nClaude Code t1 working")
	b.say(o, provider.TurnEnded{})
	is(tiles + "working Its threads are working\nClaude Code t1 working")
	b.say(t1, approval("1", "rm -rf secret"))
	is(tiles + "working Its threads are working\nClaude Code t1 blocked It asks for permission (approval)")
	b.say(t1, provider.Closed{ID: "1"})
	b.turn(t1, "Done.")
	is(tiles + "working\nClaude Code t1 done Its turn is over")
	b.turn(o, "All of it is done.")
	is(tiles + "done Its turn is over\nClaude Code t1 done Its turn is over")

	b.do(notGivenMsg{p: t1, m: message{text: "x", from: o}, err: errors.New("half of it")})
	if got := now(); !strings.Contains(got, "It did not get a message from another agent") {
		t.Fatal(got)
	}
	for _, x := range []struct {
		line bool
		want string
	}{{true, "\nClaude Code t1 idle It waits for its turn"}, {false, ""}} {
		t1.state, t1.th.line, t1.queue = parked, x.line, nil
		b.offer()
		if got := now(); got != tiles+"done Its turn is over"+x.want {
			t.Fatalf("%q", got)
		}
	}
}
