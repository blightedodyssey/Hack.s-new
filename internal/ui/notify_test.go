package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/term"
)

// desk is a window that the person has left for another one, on a desktop that
// writes each notification down: the one it replaces, its title and its text.
func desk(t *testing.T) (b *bench, news func() []string) {
	t.Helper()
	b = window(t, 200, 40, 2)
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
	return b, func() []string {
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
	used := func(resets time.Time) []provider.Event {
		return append([]provider.Event{provider.Limits{Windows: []provider.Window{{Name: "7d", Used: 0.4}, {Name: "5h", Used: 1, Resets: resets}}}},
			end(provider.TurnEnded{Err: secret})...)
	}
	noon := time.Date(2026, 5, 4, 12, 0, 0, 0, time.Local)
	for _, c := range []struct {
		events    []provider.Event
		want      string
		needsYou  bool
		otherwise string
	}{
		{events: end(provider.TurnEnded{}), want: "Claude is done: Its turn is over"},
		{events: end(provider.TurnEnded{Interrupted: true})},
		{events: end(provider.TurnEnded{Err: secret}), want: "Claude has stopped: There was an error", needsYou: true},
		{events: used(noon.Add(3 * time.Hour)), want: "Claude has stopped: The 5h limit is used up until 15:00", needsYou: true},
		{events: used(time.Time{}), want: "Claude has stopped: The 5h limit is used up", needsYou: true},
		{events: used(noon.Add(-time.Minute)), want: "Claude has stopped: There was an error", needsYou: true}, // it has started again
		{events: []provider.Event{approval("1", secret)}, want: "Claude needs you: It asks for permission", needsYou: true},
		{events: []provider.Event{provider.Question{ID: "1", Items: []provider.QuestionItem{{Text: secret}}}}, want: "Claude needs you: It has a question", needsYou: true},
		{events: []provider.Event{provider.SignedOut{Reason: secret}}, want: "Claude needs you: It is signed out", needsYou: true},
		{events: []provider.Event{provider.Exited{Err: secret}}, want: "Claude has stopped: Its tool has ended", needsYou: true},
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
	want := "Claude needs you: It asks for permission|ChatGPT needs you: It asks for permission|7 Claude needs you: It has a question"
	if got := strings.Join(news(), "|"); got != want {
		t.Errorf("%q, want %q", got, want)
	}

	// While one is on its way, the next waits, and only the last one counts.
	p := b.panes[1]
	first := b.tell(p, true, "1", "a")
	if b.tell(p, true, "2", "b") != nil || b.tell(p, true, "3", "c") != nil {
		t.Error("two on their way at once can change places")
	}
	b.run(first)
	if got := strings.Join(news(), "|"); got != "7 ChatGPT 1: a|7 ChatGPT 3: c" {
		t.Errorf("%q", got)
	}
	// Someone who has come back does not need it any more.
	first = b.tell(p, true, "4", "d")
	b.tell(p, true, "5", "e")
	b.do(tea.FocusMsg{})
	b.run(first)
	b.do(tea.BlurMsg{})
	if got := strings.Join(news(), "|"); got != "7 ChatGPT 4: d" || p.news != nil || p.telling {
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
	if !strings.Contains(p.news.Window, baseName(b.dir)) || !strings.Contains(b.windowTitle(), p.news.Window) {
		t.Errorf("%q is not in %q", p.news.Window, b.windowTitle())
	}
}

// Some tools say in their own screen how they are doing.
func TestToolsThatReport(t *testing.T) {
	b, news := desk(t)
	p := b.panes[0]
	p.cli = true
	b.shows("its own CLI")
	for _, c := range []struct {
		report term.Status
		label  string
		busy   bool
		news   string
	}{
		{term.Status{State: term.Working}, "working", true, ""},
		{term.Status{State: term.Blocked, Kind: "permission"}, "needs you", true, "Claude needs you: It asks for permission"},
		{term.Status{State: term.Blocked, Kind: "question"}, "needs you", true, "7 Claude needs you: It has a question"},
		{term.Status{State: term.Blocked, Kind: "auth"}, "needs you", false, "7 Claude needs you: It needs you to sign in"},
		{term.Status{State: term.Blocked}, "needs you", true, "7 Claude needs you: It waits for you"},
		{term.Status{State: term.Blocked}, "needs you", true, ""}, // nothing new
		{term.Status{State: term.Done}, "ready", false, "7 Claude is done: Its turn is over"},
		{term.Status{State: term.Failed}, "stopped with an error", false, "7 Claude has stopped: There was an error"},
		{term.Status{State: term.Idle}, "ready", false, ""},
		{term.Status{}, "its own CLI", false, ""},
	} {
		b.run(b.reported(p, c.report))
		if got, _ := p.status(); got != c.label || p.busy() != c.busy {
			t.Errorf("%+v: %q, busy %v", c.report, got, p.busy())
		}
		if got := news()[0]; got != c.news {
			t.Errorf("%+v: %q, want %q", c.report, got, c.news)
		}
	}
}
