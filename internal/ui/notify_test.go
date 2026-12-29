package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// desk is a window that the person has left for another one, on a desktop that
// writes each notification down.
func desk(t *testing.T) (b *bench, news func() []string) {
	t.Helper()
	b = window(t, 200, 40, 2)
	return b, away(t, b)
}

// away lets the person leave. news returns the notifications since the last
// time: the one that each replaces, its title and its text.
func away(t *testing.T, b *bench) (news func() []string) {
	t.Helper()
	t.Setenv("SSH_TTY", "")
	log := filepath.Join(t.TempDir(), "log")
	// The shell does this by itself. There are no other programs here.
	script := `#!/bin/sh
instead=
while [ $# -gt 0 ]; do
	case "$1" in
	-r) instead="$2 "; shift ;;
	--app-name | -u) shift ;;
	-p) ;;
	*) break ;;
	esac
	shift
done
echo "$instead$1: $2" >> "` + log + `"
echo 7
`
	if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), "omarchy-notification-send"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	b.do(tea.BlurMsg{})
	return func() []string {
		said, _ := os.ReadFile(log)
		_ = os.Remove(log)
		return strings.Split(strings.TrimSpace(strings.ReplaceAll(string(said), " · "+baseName(b.dir), "")), "\n")
	}
}

// A notification says who and why. What an agent wrote or wants to do is not
// for everyone who can see the screen.
func TestNotifications(t *testing.T) {
	const secret = "the merger"
	end := func(e provider.TurnEnded) []provider.Event { return []provider.Event{provider.TurnStarted{}, e} }
	limits := func(w ...provider.Window) []provider.Event {
		return append([]provider.Event{provider.Limits{Windows: w}}, end(provider.TurnEnded{Err: secret})...)
	}
	used := func(resets time.Time) []provider.Event {
		return limits(provider.Window{Name: "7d", Used: 0.4}, provider.Window{Name: "5h", Used: 1, Resets: resets})
	}
	open := func(e provider.TurnEnded) []provider.Event {
		return []provider.Event{provider.TurnStarted{}, approval("1", secret), e}
	}
	noon := time.Date(2026, 5, 4, 12, 0, 0, 0, time.Local)
	at := func(hours time.Duration) time.Time { return noon.Add(hours * time.Hour) }
	for _, c := range []struct {
		events    []provider.Event
		want      string
		needsYou  bool
		otherwise string
	}{
		{events: end(provider.TurnEnded{}), want: "Claude Code is done: Its turn is over"},
		{events: end(provider.TurnEnded{Interrupted: true})},
		{events: end(provider.TurnEnded{Err: secret}), want: "Claude Code has stopped: There was an error", needsYou: true},
		{events: used(noon.Add(3 * time.Hour)), want: "Claude Code has stopped: The 5h limit is used up until 15:00", needsYou: true},
		{events: used(time.Time{}), want: "Claude Code has stopped: The 5h limit is used up", needsYou: true},
		{events: used(noon.Add(-time.Minute)), want: "Claude Code has stopped: There was an error", needsYou: true}, // it has started again
		// Coming back when the first of two starts again would be for nothing.
		{events: limits(provider.Window{Name: "5h", Used: 1, Resets: at(3)}, provider.Window{Name: "7d", Used: 1, Resets: at(72)}), want: "Claude Code has stopped: The 7d limit is used up until Thu 12:00", needsYou: true},
		{events: limits(provider.Window{Name: "5h", Used: 1, Resets: at(72)}, provider.Window{Name: "7d", Used: 1, Resets: at(3)}), want: "Claude Code has stopped: The 5h limit is used up until Thu 12:00", needsYou: true},
		{events: limits(provider.Window{Name: "5h", Used: 1, Resets: at(3)}, provider.Window{Name: "7d", Used: 1}), want: "Claude Code has stopped: The 7d limit is used up", needsYou: true},
		// A question that outlives the turn still waits, so the agent is not done.
		{events: open(provider.TurnEnded{}), want: "Claude Code needs you: It asks for permission", needsYou: true},
		{events: open(provider.TurnEnded{Err: secret}), want: "Claude Code needs you: It asks for permission\n7 Claude Code has stopped: There was an error", needsYou: true},
		{events: append(open(provider.TurnEnded{})[:2], provider.Closed{ID: "1"}, provider.TurnEnded{Interrupted: true}), want: "Claude Code needs you: It asks for permission", needsYou: true},
		{events: []provider.Event{provider.TurnStarted{}, provider.SignedOut{Reason: secret}, provider.TurnEnded{Err: secret}}, want: "Claude Code needs you: It is signed out", needsYou: true},
		{events: append(open(provider.TurnEnded{Err: secret}), provider.Closed{ID: "1"}), want: "Claude Code needs you: It asks for permission\n7 Claude Code has stopped: There was an error", needsYou: true},
		{events: append(open(provider.TurnEnded{}), provider.TurnStarted{}, provider.Closed{ID: "1"}), want: "Claude Code needs you: It asks for permission", needsYou: true},
		{events: []provider.Event{approval("1", secret)}, want: "Claude Code needs you: It asks for permission", needsYou: true},
		{events: []provider.Event{provider.Question{ID: "1", Items: []provider.QuestionItem{{Text: secret}}}}, want: "Claude Code needs you: It has a question", needsYou: true},
		{events: []provider.Event{provider.SignedOut{Reason: secret}}, want: "Claude Code needs you: It is signed out", needsYou: true},
		{events: []provider.Event{provider.Exited{Err: secret}}, want: "Claude Code has stopped: Its tool has ended", needsYou: true},
		{events: []provider.Event{provider.TextDone{ID: "1", Text: secret}, provider.Notice{Text: secret, Bad: true}}},
	} {
		for _, setting := range []string{"all", "needs-you", "off"} {
			b, news := desk(t)
			b.time, b.cfg.Notify = noon, setting
			for _, e := range c.events {
				b.event(0, e)
			}
			want := c.want
			if setting == "off" || setting == "needs-you" && !c.needsYou {
				want = ""
			}
			if got := strings.Join(news(), "\n"); got != want {
				t.Errorf("%s, %#v: %q, want %q", setting, c.events, got, want)
			}
		}
	}
}

// An agent that does not start can be in a tile that nobody looks at. A message
// may wait there.
func TestNewsOfAnAgentThatDoesNotStart(t *testing.T) {
	const no = "Claude Code has stopped: It could not start"
	broken := func(b *bench) {
		if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), b.panes[0].command), []byte("not a program"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		do    func(b *bench, p *pane)
		state state
		want  string
	}{
		"the tool says so":     {func(b *bench, p *pane) { b.event(0, provider.Notice{Text: "no", Bad: true}) }, ended, no},
		"no connection":        {func(b *bench, p *pane) { b.do(startedMsg{p: p, gen: p.gen, err: errors.New("no")}) }, ended, no},
		"its own CLI":          {func(b *bench, p *pane) { broken(b); p.cli = true; b.do(restartMsg{p: p, gen: p.gen}) }, ended, no},
		"not installed":        {func(b *bench, p *pane) { b.do(restartMsg{p: p, gen: p.gen}) }, missing, no},
		"no copy":              {func(b *bench, p *pane) { b.do(copiesMsg{panes: b.panes, err: errors.New("the disk is full")}) }, held, "Claude Code needs you: It has not started yet"},
		"no copy again":        {func(b *bench, p *pane) { b.do(copiesMsg{panes: b.panes, about: map[*pane]string{p: "no"}}) }, held, "Claude Code needs you: It has not started yet"},
		"no copy in its place": {func(b *bench, p *pane) { p.tree = &worktree.Tree{}; b.do(freshMsg{p: p, err: errors.New("no")}) }, held, "Claude Code needs you: It has not started yet"},
	} {
		b, news := desk(t)
		p := b.panes[0]
		p.loading()
		c.do(b, p)
		if got := news()[0]; got != c.want || p.state != c.state {
			t.Errorf("%s: %q, %v", name, got, p.state)
		}
	}
}

// An agent is done once its last question is gone, and before a new start that
// the tool asked for. All of this comes at the same time here.
func TestNewsOfALateEnd(t *testing.T) {
	begin, ask, end, gone := provider.TurnStarted{}, approval("1", "ls"), provider.TurnEnded{}, provider.Closed{ID: "1"}
	renew := provider.Renew{Why: "Only that ends it."}
	const done = "Claude Code is done: Its turn is over"
	for i, c := range []struct {
		events []provider.Event
		want   string
	}{
		{[]provider.Event{begin, renew, end}, done},
		{[]provider.Event{begin, ask, renew, end}, done},
		{[]provider.Event{begin, ask, end, renew}, done},
		{[]provider.Event{begin, ask, end, gone}, done},
		{[]provider.Event{begin, ask, approval("2", "ls"), end, gone}, "Claude Code needs you: It asks for permission"},
		{[]provider.Event{begin, ask, end, begin, gone}, ""},
		{[]provider.Event{begin, ask, gone}, ""},
		{[]provider.Event{begin, ask, provider.TurnEnded{Err: "no"}, gone}, "Claude Code has stopped: There was an error"},
		{[]provider.Event{begin, ask, provider.TurnEnded{Interrupted: true}, gone}, ""},
	} {
		b, news := desk(t)
		p := b.panes[0]
		b.update(eventsMsg{p: p, gen: p.gen, sess: p.sess, events: c.events})
		b.run(b.sendNews())
		if got := news()[0]; got != c.want {
			t.Errorf("%d: %q, want %q", i+1, got, c.want)
		}
	}
}

// When a tool ends in the middle of a turn, that comes as two events.
func TestOneCrashIsToldOnce(t *testing.T) {
	b, news := desk(t)
	p := b.panes[0]
	b.event(0, provider.TurnStarted{})
	b.do(eventsMsg{p: p, gen: p.gen, sess: p.sess, events: []provider.Event{provider.TurnEnded{Err: "stopped"}, provider.Exited{Err: "stopped"}}})
	if got := strings.Join(news(), "|"); got != "Claude Code has stopped: Its tool has ended" {
		t.Errorf("%q", got)
	}
}

// While threads work, the person hears of what needs them, and of the end of it
// all. What goes on without them is no news. The title of a thread comes from
// an agent, so it is in no notification.
func TestNewsOfThreads(t *testing.T) {
	const title = "the merger"
	b := orchestraFor(t, 200, 60)
	o := b.orch
	b.say(o, provider.TurnStarted{})
	news := away(t, b.bench)
	hears := func(want string) {
		t.Helper()
		if got := strings.Join(news(), "|"); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	// Whoever answers is at the window, and leaves again.
	yes := func(p *pane, text string) {
		t.Helper()
		b.answer(p, text)
		b.do(tea.BlurMsg{})
		news()
	}

	b.call(o, "start_threads", one(title, "haiku"))
	hears("Orchestrator needs you: It asks for permission")
	yes(o, "s")
	t1 := b.pane("t1")
	b.ready(t1)
	b.say(o, provider.TurnEnded{})
	hears("")
	b.say(t1, provider.TurnStarted{}, approval("1", title))
	hears("Claude Code t1 needs you: It asks for permission")
	yes(t1, "y")
	b.say(t1, provider.TurnEnded{})
	hears("")
	if o.state != working {
		t.Fatal("the orchestrator did not get the report")
	}
	b.say(o, provider.TurnEnded{})
	hears("7 Orchestrator is done: Its turn is over")

	// A tool that stops is news for the orchestrator first.
	b.write("Go on")
	b.goTo(o)
	b.keys("enter")
	b.do(tea.BlurMsg{})
	b.call(o, "message_thread", `{"thread":"t1","text":"Go on"}`)
	b.say(t1, provider.TurnStarted{})
	b.say(o, provider.TurnEnded{})
	b.say(t1, provider.Exited{Err: title})
	hears("")
	has(t, b.told(o), "What went wrong: "+title)

	// But nobody else hears of it after the person said that this is all.
	b.call(o, "start_threads", one(title, "codex"))
	t2 := b.pane("t2")
	b.ready(t2)
	b.say(o, provider.TurnEnded{})
	o.rest = finishing
	b.say(t2, provider.TurnEnded{})
	hears("Codex t2 is done: Its turn is over")

	// An empty promise goes back once without the person, but not twice.
	b.goTo(o)
	b.write("Do more")
	b.keys("enter")
	b.do(tea.BlurMsg{})
	news()
	for _, id := range []string{"a", "b"} {
		hears("")
		b.say(o, provider.TurnStarted{}, provider.TextDone{ID: id, Text: "I'll start a thread now."}, provider.TurnEnded{})
	}
	hears("7 Orchestrator needs you: It asks for permission")

	// The same goes for one that only looks at files.
	b.goTo(o)
	b.write("Do this")
	b.keys("enter")
	b.do(tea.BlurMsg{})
	news()
	for range 2 {
		hears("")
		b.say(o, provider.TurnStarted{})
		for range maxLooks + 1 {
			b.look(o)
		}
		b.say(o, provider.TurnEnded{Interrupted: true})
	}
	hears("7 Orchestrator needs you: It asks for permission")
}

// The terminal says nothing about the focus while a sign-in has it. So from
// then on the person counts as away, until they do something here.
func TestAwayAfterASignIn(t *testing.T) {
	b, news := desk(t)
	for name, back := range map[string]tea.Msg{
		"a key": press("a"), "a click": tea.MouseClickMsg{Button: tea.MouseLeft}, "a paste": tea.PasteMsg{Content: "x"}, "the focus": tea.FocusMsg{},
	} {
		b.do(tea.FocusMsg{})
		news()
		b.do(awayMsg{})
		b.do(tea.MouseMotionMsg{}) // the mouse can pass over a window without the focus
		b.do(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
		b.event(0, approval("1", "ls"))
		if got := news()[0]; !strings.HasSuffix(got, "Claude Code needs you: It asks for permission") {
			t.Errorf("%s: %q", name, got)
		}
		b.do(back)
		b.event(0, approval("2", "ls"))
		if got := news()[0]; got != "" {
			t.Errorf("after %s: %q", name, got)
		}
	}
}

func TestNoNewsWhileThePersonIsHere(t *testing.T) {
	b, news := desk(t)
	b.do(tea.FocusMsg{})
	b.event(1, approval("1", "ls"))
	if got := news(); got[0] != "" {
		t.Errorf("%q", got)
	}
	// Nor for a turn after which the next message goes out.
	b.do(tea.BlurMsg{})
	b.event(0, provider.TurnStarted{})
	b.panes[0].queue = []message{{text: "next"}}
	b.event(0, provider.TurnEnded{})
	if got := news(); got[0] != "" || b.agent(0).told() != "send next" {
		t.Errorf("%q", got)
	}
}

// Each agent has one notification, which says the latest.
func TestNewsTakesThePlaceOfOldNews(t *testing.T) {
	b, news := desk(t)
	b.event(0, approval("1", "ls"))
	b.event(1, approval("1", "ls"))
	b.event(0, provider.Question{ID: "2", Items: []provider.QuestionItem{{Text: "Which one?"}}})
	want := "Claude Code needs you: It asks for permission|Codex needs you: It asks for permission|7 Claude Code needs you: It has a question"
	if got := strings.Join(news(), "|"); got != want {
		t.Errorf("%q, want %q", got, want)
	}

	// While one is on its way, the next waits, and only the last one counts.
	p := b.panes[1]
	next := func(what, why string) tea.Cmd {
		b.tell(p, true, what, why)
		return b.sendNews()
	}
	first := next("1", "a")
	if next("2", "b") != nil || next("3", "c") != nil {
		t.Error("two on their way at once can change places")
	}
	b.run(first)
	if got := strings.Join(news(), "|"); got != "7 Codex 1: a|7 Codex 3: c" {
		t.Errorf("%q", got)
	}
	// Someone who has come back does not need it any more.
	first = next("4", "d")
	next("5", "e")
	b.do(tea.FocusMsg{})
	b.do(tea.BlurMsg{})
	b.run(first)
	if got := strings.Join(news(), "|"); got != "7 Codex 4: d" || p.news != nil || p.telling {
		t.Errorf("%q, %+v", got, p.news)
	}
}

// Without a program for notifications there is still the bell.
func TestBellInsteadOfNews(t *testing.T) {
	b, _ := desk(t)
	cmd := b.onTold(toldMsg{p: b.panes[0], err: errors.New("no")})
	if cmd == nil || cmd() != tea.Raw("\a")() {
		t.Error("it does not ring")
	}
	if b.onTold(toldMsg{p: b.panes[0], id: "7"}) != nil {
		t.Error("it rings as well")
	}
}

// A click finds the window by this part of its title.
func TestNewsNamesTheWindow(t *testing.T) {
	b := window(t, 120, 40, 2)
	b.do(tea.BlurMsg{})
	b.event(1, approval("1", "ls")) // the title says this as well
	p := b.panes[0]
	p.telling = true
	b.tell(p, true, "needs you", "x")
	for _, open := range []bool{true, false} {
		title := strings.TrimPrefix(b.windowTitle(), "● ")
		if !strings.Contains(p.news.Window, baseName(b.dir)) || title != p.news.Window && !strings.HasPrefix(title, p.news.Window+" · ") {
			t.Errorf("a question is open: %v. %q does not lead to %q", open, p.news.Window, title)
		}
		b.event(1, provider.Closed{ID: "1"})
	}
}

// Some tools say in their own screen how they are doing.
func TestToolsThatReport(t *testing.T) {
	b, news := desk(t)
	p := b.panes[0]
	p.cli = true
	b.shows("its own CLI")
	blocked := func(kind string, turn bool) term.Status {
		return term.Status{State: term.Blocked, Kind: kind, Turn: turn}
	}
	for _, c := range []struct {
		report term.Status
		label  string
		news   string
	}{
		{term.Status{State: term.Working, Turn: true}, "working", ""},
		{blocked("permission", true), "needs you", "Claude Code needs you: It asks for permission"},
		{blocked("question", true), "needs you", "7 Claude Code needs you: It has a question"},
		{blocked("auth", true), "needs you", "7 Claude Code needs you: It needs you to sign in"},
		{blocked("", true), "needs you", "7 Claude Code needs you: It waits for you"},
		{blocked("", false), "needs you", ""}, // nothing new for the person
		{term.Status{State: term.Done}, "ready", "7 Claude Code is done: Its turn is over"},
		{term.Status{State: term.Failed}, "had an error", "7 Claude Code has stopped: There was an error"},
		{term.Status{State: term.Idle}, "ready", ""},
		{term.Status{}, "its own CLI", ""},
	} {
		b.run(b.reported(p, c.report))
		b.run(b.sendNews())
		if got, _ := b.status(p); got != c.label || p.busy() != c.report.Turn {
			t.Errorf("%+v: %q, busy %v", c.report, got, p.busy())
		}
		if got := news()[0]; got != c.news {
			t.Errorf("%+v: %q, want %q", c.report, got, c.news)
		}
	}

	// Omarchy's record of a limit can be old, and then it says nothing any more.
	b.reported(p, term.Status{State: term.Working, Turn: true})
	b.do(usageMsg{"claude": omarchy.Usage{At: b.time.Add(-7 * time.Hour), Windows: []provider.Window{{Name: "5h", Used: 1}}}})
	b.run(b.reported(p, term.Status{State: term.Failed}))
	b.run(b.sendNews())
	if got := news()[0]; got != "7 Claude Code has stopped: There was an error" {
		t.Errorf("with an old limit: %q", got)
	}

	// What it asks in the middle of a turn holds up everything that would end
	// the turn. What it asks when it starts does not, whatever that is about.
	b.reported(p, term.Status{State: term.Working, Turn: true})
	b.keys("ctrl+]")
	b.write("n")
	if b.flashText != "Claude Code is still working. Stop it first with its own key, usually Esc." || !p.cli {
		t.Errorf("a new conversation while it works: %q", b.flashText)
	}
	for _, kind := range []string{"permission", "question", "auth"} {
		b.reported(p, blocked(kind, true))
		for _, key := range []string{"n", "v", "h"} {
			b.keys("ctrl+]")
			b.write(key)
			if b.flashText != "Claude Code waits for your answer. Answer it first." || !p.cli || p.state != ready || b.dialog != nil {
				t.Errorf("%s, %s: %q, %v", kind, key, b.flashText, p.state)
			}
			b.flashText = ""
		}
		if b.askQuit() != nil || b.dialog == nil {
			t.Errorf("%s: it quits without a question", kind)
		}
		b.dialog = nil
		b.reported(p, blocked(kind, false))
		if b.askQuit() == nil || b.dialog != nil {
			t.Errorf("%s when it starts: %+v", kind, b.dialog)
		}
	}
}

// In the narrowest tile beside another one, its state still fits.
func TestEveryStateIsShown(t *testing.T) {
	b := window(t, 2*minCol+3, 40, 2)
	p := b.panes[1]
	p.Name, p.look.Name = "Antigravity", "Antigravity"
	for _, s := range []state{starting, held, signedOut, missing, ended, ready, working} {
		p.state = s
		for _, cli := range []bool{false, true} {
			for _, r := range []string{"", term.Working, term.Blocked, term.Done, term.Failed} {
				p.cli, p.report.State = cli, r
				top := []rune(strings.Split(b.screen(), "\n")[p.box.Y+1])[p.box.X:][:p.box.W]
				if want, _ := b.status(p); p.box.W != minCol || !strings.Contains(string(top), want) {
					t.Errorf("%q is not in %q", want, string(top))
				}
			}
		}
	}
}
