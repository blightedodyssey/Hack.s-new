package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
)

// toy is a mode for tests, with one thread.
type toy struct {
	plainMode
	a    *App
	key  string
	Job  string
	Done bool
}

func (m *toy) begin(o opening) tea.Cmd {
	m.a.open(&dialog{title: "Start the toy?", body: m.a.para(o.text, o.reason), items: []choice{{label: "Not now"}, {label: "Start", value: "yes"}}, pick: func(c choice) tea.Cmd {
		if c.value == "" {
			return nil
		}
		m.Job = o.text
		m.a.crew.Give([]crew.Wish{{Title: "toy", Text: o.text, Agent: "claude", Mode: m.key, Apart: true}})
		return m.a.modeOn(m.key, m)
	}})
	return nil
}
func (m *toy) over() bool { return m.Done }
func (m *toy) state() any { return m }
func (m *toy) load(b json.RawMessage) error {
	if err := json.Unmarshal(b, m); err != nil || m.Job == "" {
		return errors.New("no job")
	}
	return nil
}
func (m *toy) tools() []provider.Tool {
	return []provider.Tool{{Name: "wind_up", About: "x", Schema: json.RawMessage(`{"type":"object"}`)}}
}
func (m *toy) call(provider.Call) (string, error) { return "It winds.", nil }
func (m *toy) refuses(p *pane, act string) string {
	if act == "send" && m.a.number(p.who) > 0 {
		return "Leave the toy alone."
	}
	return ""
}

// toys puts two such modes in the place of all others for a test.
func toys(t *testing.T) {
	t.Helper()
	was := plays
	plays = map[string]func(*App) play{}
	t.Cleanup(func() { plays = was })
	for _, key := range []string{"one", "two"} {
		p, err := modes.Read(os.DirFS(toyPack(t, key)), key)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(modes.With(p))
		plays[key] = func(a *App) play { return &toy{a: a, key: key} }
	}
}

func toyPack(t *testing.T, key string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../modes/packs/showdown")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "mode.json"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(strings.ReplaceAll(string(b), "showdown", key), "Showdown", "Toy "+key)
	for file, text := range map[string]string{"mode.json": text, "skill/lead.md": "Toy " + key + " is on now."} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func (l *led) startsMode(mode string) {
	l.Helper()
	l.keys("ctrl+]", "j")
	l.pick(mode)
	l.pick("Start")
}

// One mode is on at a time. Another one pauses it, and it goes on where it was.
func TestOneModeAtATime(t *testing.T) {
	toys(t)
	l := leader(t)
	own := l.theme.Bg
	l.write("wind the clock")
	l.startsMode("Toy one")
	l.edit.Clear()
	l.event(1, provider.Ready{})
	if l.modes.on != "one" || l.theme.Bg == own || l.crew.State(1) != crew.Working {
		t.Fatalf("%q, t1 is %s", l.modes.on, l.crew.State(1))
	}
	l.shows("Border-line · Toy one")
	if got := l.helpers[0].told(); !strings.Contains(got, "Your job:\n\nwind the clock") || strings.Contains(got, "t1") {
		t.Error(got)
	}

	l.startsMode("Toy two")
	if got := l.helpers[0].told(); l.modes.on != "two" || !strings.Contains(got, "interrupt") {
		t.Fatalf("%q\n%s", l.modes.on, got)
	}
	l.event(l.index(l.tileOf("t1")), provider.TurnEnded{Interrupted: true})
	if l.crew.State(1) != crew.Halted {
		t.Fatal(l.crew.State(1))
	}

	l.keys("ctrl+]", "j")
	l.pick("Go on with Toy one")
	if l.modes.on != "one" || l.crew.State(2) != crew.Halted || l.crew.State(1) != crew.Working {
		t.Fatalf("%q, t1 is %s, t2 is %s", l.modes.on, l.crew.State(1), l.crew.State(2))
	}
	if got := l.helpers[0].told(); !strings.Contains(got, "Go on where you were stopped.") {
		t.Error(got)
	}

	l.keys("ctrl+]", "j")
	l.pick("End Toy one")
	if l.modes.on != "" || l.modes.begun["one"] != nil || l.modes.begun["two"] == nil || l.theme.Bg != own {
		t.Errorf("%+v", l.modes.begun)
	}
	if len(l.asking0()) != 0 {
		t.Error("the lead was asked something")
	}
}

// What a mode was at comes back with the session, also one that this version does
// not know.
func TestAModeIsSaved(t *testing.T) {
	toys(t)
	l := leader(t)
	l.write("wind the clock")
	l.startsMode("Toy one")
	l.startsMode("Toy two")
	l.edit.Clear()
	l.modes.others = []session.Mode{{Key: "from-later", State: json.RawMessage(`{"a":1}`)}}
	n := l.again()
	if n.modes.on != "two" || n.modes.begun["one"].(*toy).Job != "wind the clock" || len(n.modes.held["one"]) != 1 {
		t.Fatalf("%+v", n.modes.begun)
	}
	if m := n.saveModes(); len(m.Kept) != 3 || m.Kept[0].Key != "from-later" || n.theme.Bg != l.theme.Bg {
		t.Errorf("%+v", m)
	}
	n.shows("This was cut off when the window closed. Let it go on?")

	// With modes switched off none is on, and nothing of them is lost.
	l.cfg.Modes, l.opt.Config.Modes = "off", "off"
	n = l.again()
	if n.modes.on != "" || len(n.saveModes().Kept) != 3 {
		t.Errorf("%q %+v", n.modes.on, n.saveModes())
	}
	n.keys("ctrl+]", "j")
	n.shows("Modes are off in your settings file.")
}

// The lead can only open the start box. The person starts the mode.
func TestTheLeadSuggestsAMode(t *testing.T) {
	toys(t)
	l := leader(t)
	l.says("do a toy one on the clock")
	if got := l.agent(0).told(); strings.Contains(got, "Toy one is on now.") {
		t.Fatal(got)
	}
	call := func(id, tool, args string) {
		l.event(0, provider.Call{ID: id, Tool: tool, Args: json.RawMessage(args)})
	}
	call("c1", startMode, `{"mode":"one","job":"wind the clock","reason":"you asked"}`)
	l.shows("Start the toy?", "wind the clock", "you asked")
	if l.modes.on != "" || len(l.crew.Tasks()) != 0 {
		t.Fatal("it began by itself")
	}
	call("c2", "wind_up", `{}`)
	l.keys("esc")
	l.write("something else")
	call("c3", startMode, `{"mode":"one","job":"wind the clock"}`)
	if l.dialog != nil {
		t.Error("a box took what the person types")
	}
	l.edit.Clear()
	call("c4", startMode, `{"mode":"three","job":"x"}`)
	call("c5", "nothing", `{}`)
	call("c6", startMode, `{"mode":"one","job":"wind the clock"}`)
	l.pick("Start")
	call("c7", "wind_up", `{}`)
	l.event(0, provider.TurnEnded{})
	l.says("and now?")
	got := l.agent(0).told()
	for _, want := range []string{
		"result c1 true The person sees the start box of Toy one", "result c2 false The mode Toy one is not on.",
		"result c3 false The person is in the middle of something.", "result c4 false There is no such mode.", "result c5 false Border-line has no such tool.",
		"result c7 true It winds.", "Toy one is on now.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	l.event(0, provider.TurnEnded{})
	l.keys("ctrl+]", "j")
	l.pick("End Toy one")
	l.says("next")
	if got := l.agent(0).told(); !strings.Contains(got, "the mode Toy one is off") {
		t.Error(got)
	}
}

// A mode can keep messages from its threads.
func TestAModeRefuses(t *testing.T) {
	toys(t)
	l := leader(t)
	l.write("wind the clock")
	l.startsMode("Toy one")
	l.edit.Clear()
	l.event(1, provider.Ready{})
	l.setFocus(true, 1)
	l.says("psst")
	l.shows("Leave the toy alone.")
	if got := l.helpers[0].told(); strings.Contains(got, "psst") {
		t.Error(got)
	}
}

// The desktop hears which mode is on, and gets its own look back at the end. Only
// where it can: nobody has to have it.
func TestTheDesktopFollowsTheMode(t *testing.T) {
	toys(t)
	l := leader(t)
	l.startsMode("Toy one") // without the command
	l.keys("esc")

	l = leader(t)
	log := filepath.Join(t.TempDir(), "log")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\n"
	if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), eggentic), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	said := func(want string) {
		t.Helper()
		b, _ := os.ReadFile(log)
		if got := strings.ReplaceAll(strings.TrimSpace(string(b)), "\n", ", "); got != want {
			t.Errorf("%q and not %q", got, want)
		}
	}
	l.startsMode("Toy one")
	said("skin mode one")
	l.keys("ctrl+]", "j")
	l.pick("Pause Toy one")
	said("skin mode one, skin mode off")
	l.keys("ctrl+]", "j")
	l.pick("Let modes change only this window")
	l.keys("ctrl+]", "j")
	l.pick("Go on with Toy one")
	said("skin mode one, skin mode off")
	l.keys("ctrl+]", "j")
	l.pick("Let modes change the whole desktop")
	said("skin mode one, skin mode off, skin mode one")
	l.undressDesktop()
	said("skin mode one, skin mode off, skin mode one, skin mode off")
}

// Closing the window takes the look off, though that ends all else of its
// session. The look of another window's mode stays or comes back, and what a
// crashed window left on goes with the next start.
func TestTheDesktopAfterAWindow(t *testing.T) {
	toys(t)
	log := filepath.Join(t.TempDir(), "log")
	first := leader(t)
	path := os.Getenv("PATH")
	// It takes a while, as the real one does.
	script := "#!/bin/sh\n/bin/sleep 0.3\necho \"$3\" >> " + log + "\n"
	if err := os.WriteFile(filepath.Join(path, eggentic), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	said := func(want string) {
		t.Helper()
		b, _ := os.ReadFile(log)
		if got := strings.Join(strings.Fields(string(b)), " "); got != want {
			t.Errorf("%q and not %q", got, want)
		}
	}
	first.startsMode("Toy one")
	said("one")

	// Another window with a mode, open in another process.
	other := session.New(t.TempDir())
	held, err := session.Lock(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	var d desktop
	d.wish("two")
	if err := d.tell(os.Environ(), other.ID); err != nil {
		t.Fatal(err)
	}
	said("one two")
	first.Close()
	said("one two") // that one is still there

	// It crashes. The next window has no mode, and puts it right, once.
	held.Release()
	for range 2 {
		var next desktop
		if !next.wish("") {
			t.Error("a new window does not look")
		}
		if err := next.tell(os.Environ(), "next"); err != nil {
			t.Fatal(err)
		}
		said("one two off")
	}
}

// Closing ends all that the session's tools left running. That must not cut off
// the command that takes the look away.
func TestClosingUndressesTheDesktop(t *testing.T) {
	toys(t)
	l := leader(t)
	log := filepath.Join(t.TempDir(), "log")
	script := "#!/bin/sh\n: > " + log + ".$3\n/bin/sleep 0.5\necho \"$3\" >> " + log + "\n"
	if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), eggentic), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	l.env = procs.InSession(l.env, l.sess.ID)
	l.startsMode("Toy one")
	done := make(chan struct{})
	go func() {
		l.undressDesktop()
		close(done)
	}()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(log + ".off"); err == nil {
			break
		}
	}
	procs.EndSession(l.sess.ID)
	<-done
	b, _ := os.ReadFile(log)
	if got := strings.Join(strings.Fields(string(b)), " "); got != "one off" {
		t.Errorf("the desktop heard %q", got)
	}
}

// Without a mode, nothing is different. A window without a lead has only those
// that need none.
func TestNoModes(t *testing.T) {
	b := window(t, 120, 40, 1)
	if x := b.snapshot(); x.Modes != nil {
		t.Errorf("%+v", x.Modes)
	}
	b.keys("ctrl+]", "j")
	b.shows("There are more in", "the window that borderline orchestrator opens.", "Showdown")
	toys(t)
	b = window(t, 120, 40, 1)
	b.keys("ctrl+]", "j")
	b.shows("All modes are in the window that borderline orchestrator opens.")
	b.cfg.Modes = "off"
	b.keys("ctrl+]", "j")
	b.shows("Modes are off in your settings file.")
	l := leader(t)
	l.cfg.Modes = "off"
	if x := l.snapshot(); x.Modes != nil || len(l.toolsOfLead()) != len(leadTools) {
		t.Errorf("%+v", x.Modes)
	}
}

// Each pack that comes with Border-line has something that plays it.
func TestEachPackHasAPlay(t *testing.T) {
	for _, p := range modes.All() {
		if plays[p.Key] == nil {
			t.Errorf("nothing plays %s", p.Key)
		}
	}
}
