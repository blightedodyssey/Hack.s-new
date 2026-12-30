package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
)

// These tests are about tools that find their conversation by the folder, when
// more than one tile works in the person's folder itself.

// live is a window whose tiles show real programs. Waiting for what these draw
// never ends, so it does not wait long for anything.
type live struct{ *bench }

func (b live) do(m tea.Msg) {
	b.Helper()
	_, cmd := b.App.Update(m)
	b.View()
	b.run(cmd)
}

func (b live) run(cmd tea.Cmd) {
	b.Helper()
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { defer close(done); done <- cmd() }()
	var m tea.Msg
	select {
	case m = <-done:
	case <-time.After(3 * time.Second):
		return
	}
	switch v := reflect.ValueOf(m); {
	case m == nil:
	case v.Type() == reflect.TypeFor[tileMsg]():
		// drop it, and with it all later ones
	case v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]():
		for i := range v.Len() {
			b.run(v.Index(i).Interface().(tea.Cmd))
		}
	default:
		b.do(m)
	}
}

func (b live) keys(names ...string) {
	b.Helper()
	for _, k := range names {
		b.do(press(k))
	}
}

func (b live) pick(label string) {
	b.Helper()
	if b.dialog == nil {
		b.Fatalf("no box is open for %q:\n%s", label, b.screen())
	}
	i := slices.IndexFunc(b.dialog.items, func(c choice) bool { return strings.HasPrefix(c.label, label) })
	if i < 0 {
		b.Fatalf("there is no %q:\n%s", label, b.screen())
	}
	b.later(answer.Pause)
	b.dialog.sel = i
	b.keys("enter")
}

// noBox closes the box that says what the tools' own screens cover.
func (b live) noBox() {
	b.Helper()
	b.do(tickMsg{})
	b.shows("Before you go on")
	b.later(answer.Pause)
	b.keys("esc")
	if b.dialog != nil {
		b.Fatal(b.screen())
	}
}

func (b live) openTool(tool, place string) {
	b.Helper()
	b.keys("ctrl+]", "p")
	b.pick(tool)
	b.pick(place)
	if p := b.pane(); p.state == asleep {
		b.run(b.use(p))
	}
}

// lister puts a tool there that lists its conversations as OpenCode does, and
// notes how each of its screens was started.
func (b *bench) lister(command string) (starts func() []string, talks string) {
	b.Helper()
	bin := os.Getenv("PATH")
	out, talks := filepath.Join(bin, command+".starts"), filepath.Join(bin, command+".talks")
	script := "#!/bin/sh\nif [ \"$1 $2\" = \"session list\" ]; then\n while read -r l; do echo \"$l\"; done < " + talks + "\n exit 0\nfi\necho \"started: $*\" >> " + out + "\nprintf ready\nread end\n"
	if err := os.WriteFile(filepath.Join(bin, command), []byte(script), 0o700); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(talks, []byte("[]\n"), 0o600); err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		for _, p := range b.everyone() {
			if p.tile != nil {
				p.tile.Close(0)
			}
		}
	})
	told := "" // at every start
	for _, x := range agents.All {
		if x.Command == command {
			told = strings.Join(x.Told, " ")
		}
	}
	return func() []string {
		s, _ := os.ReadFile(out)
		var all []string
		for l := range strings.Lines(string(s)) {
			l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "started:"))
			all = append(all, strings.TrimSpace(strings.TrimPrefix(l, told)))
		}
		return all
	}, talks
}

func (b *bench) started(n int, starts func() []string) []string {
	b.Helper()
	b.waitFor("yes", func() string {
		if len(starts()) >= n {
			return "yes"
		}
		return fmt.Sprint(starts())
	})
	return starts()
}

// said has the tool list these conversations in the person's folder, the newest
// last.
func (b *bench) said(talks string, ids ...string) {
	b.Helper()
	var all []string
	for i, id := range ids {
		all = append(all, fmt.Sprintf(`{"id":%q,"directory":%q,"updated":%d}`, id, b.dir, i+1))
	}
	if err := os.WriteFile(talks, []byte("["+strings.Join(all, ",")+"]\n"), 0o600); err != nil {
		b.Fatal(err)
	}
}

// reopened is a window with this session, in which real programs run.
func (b *bench) reopened(s *session.Session) live {
	b.Helper()
	var list []agents.Agent
	for _, t := range s.Tiles {
		ag, _ := agents.Find(t.Provider)
		list = append(list, ag)
	}
	a, err := New(Options{Dir: b.dir, Agents: list, Config: b.cfg, Theme: b.theme, Session: s})
	if err != nil {
		b.Fatal(err)
	}
	c := live{&bench{T: b.T, App: a, time: b.time}}
	a.env = nil
	a.clock = func() time.Time { return c.time }
	a.after = b.after
	c.Cleanup(func() {
		for _, p := range c.everyone() {
			if p.tile != nil {
				p.tile.Close(0)
			}
		}
		_ = a.saver.wait()
	})
	c.do(tea.WindowSizeMsg{Width: 200, Height: 50})
	c.run(a.begin())
	for _, p := range c.panes {
		if p.state == asleep {
			c.run(c.use(p))
		}
	}
	return c
}

// One tile after the other works in the person's folder itself. Each one keeps
// its own conversation.
func TestAsideKeepsItsConversation(t *testing.T) {
	b := live{window(t, 200, 50, 1)}
	b.env = nil
	starts, talks := b.lister("opencode")
	b.openTool("OpenCode", "In this tile, instead of Claude Code")
	first := b.pane()
	b.started(1, starts)
	b.keys("enter") // it says something
	b.said(talks, "ses_1")
	b.openTool("OpenCode", "In this tile, instead of OpenCode")
	second := b.pane()
	b.started(2, starts)
	if first == second || first.dir != second.dir || first.id != "ses_1" {
		t.Fatalf("%s %s %s %q", b.names(), first.dir, second.dir, first.id)
	}
	b.keys("enter")
	b.said(talks, "ses_1", "ses_2")
	b.openTool("OpenCode, as you left it", "In this tile, instead of OpenCode 2")
	b.started(3, starts)
	b.openTool("OpenCode 2, as you left it", "In this tile, instead of OpenCode")
	got := b.started(4, starts)
	if want := []string{"", "", "--session ses_1", ""}; !slices.Equal(got, want) {
		t.Errorf("started with %q, not %q", got, want)
	}
	if first.id != "ses_1" || second.id != "" {
		t.Errorf("they are in %q and %q", first.id, second.id)
	}
	b.do(tickMsg{})
	b.shows("Nobody can tell which conversation in this folder was the one of this tile") // it came last, when the first one was there
}

// Antigravity can't say which conversations it has. So the box says before what
// is lost.
func TestAntigravityNeverContinuesAnother(t *testing.T) {
	b := live{window(t, 200, 50, 1)}
	b.env = nil
	ownCLIOnly(b.App)
	starts, _ := b.lister("agy")
	b.openTool("Antigravity, its own CLI", "In this tile, instead of Claude Code")
	b.started(1, starts)
	b.keys("enter")
	b.keys("ctrl+]", "p")
	b.pick("Antigravity, its own CLI")
	b.shows("Antigravity 2 then works directly in your folder.", "Once you write in the new", "the newest one of a folder.")
	b.pick("In this tile, instead of Antigravity")
	b.run(b.use(b.pane()))
	b.started(2, starts)
	b.keys("ctrl+]", "p") // nothing was written there
	b.pick("Antigravity, as you left it")
	b.pick("In this tile, instead of Antigravity 2")
	if b.pane().state != asleep || b.pane().tile != nil {
		t.Fatal("restoring started the CLI")
	}
	b.keys("enter")
	b.started(3, starts)
	b.openTool("Antigravity, its own CLI", "In this tile, instead of Antigravity")
	b.started(4, starts)
	b.keys("enter")
	b.openTool("Antigravity, as you left it", "In this tile, instead of Antigravity 2")
	if got := b.started(5, starts); !slices.Equal(got, []string{"", "", "--continue", "", ""}) {
		t.Errorf("started with %q", got)
	}
}

// Without copies, two tiles with the same tool open again with their own
// conversations.
func TestTwoInOneFolderOpenAgain(t *testing.T) {
	b := window(t, 200, 50, 1)
	b.cfg.Worktrees = false
	starts, talks := b.lister("opencode")
	b.said(talks, "ses_1", "ses_2")
	s := session.New(b.dir)
	s.Tiles = []session.Tile{{Provider: "opencode", View: "cli", Used: true, ID: "ses_1"}, {Provider: "opencode", Number: 2, View: "cli", Used: true, ID: "ses_2"}}
	c := b.reopened(s)
	got := c.started(2, starts)
	slices.Sort(got)
	if !slices.Equal(got, []string{"--session ses_1", "--session ses_2"}) || c.panes[0].id != "ses_1" || c.panes[1].id != "ses_2" {
		t.Errorf("started with %q, in %q and %q", got, c.panes[0].id, c.panes[1].id)
	}

	// Nobody knows which is whose.
	s = session.New(b.dir)
	s.Tiles = []session.Tile{{Provider: "opencode", View: "cli", Used: true}, {Provider: "opencode", Number: 2, View: "cli", Used: true, Aside: true}}
	c = b.reopened(s)
	if got := c.started(3, starts); got[2] != "" {
		t.Errorf("started with %q", got)
	}
}

// Who has written last there does not matter, nor how the others end: no tile opens
// a conversation that can be the one of another.
func TestNeverTheConversationOfAnother(t *testing.T) {
	for _, tool := range []struct{ key, command string }{{"opencode", "opencode"}, {"antigravity", "agy"}} {
		b := window(t, 200, 50, 1)
		b.cfg.Worktrees = false
		ownCLIOnly(b.App)
		starts, talks := b.lister(tool.command)
		b.said(talks, "ses_2", "ses_1")

		// Both were written in at the same time.
		s := session.New(b.dir)
		s.Tiles = []session.Tile{{Provider: tool.key, View: "cli", Used: true}, {Provider: tool.key, Number: 2, View: "cli", Used: true}}
		c := b.reopened(s)
		if got := c.started(2, starts); got[0] != "" || got[1] != "" {
			t.Errorf("%s: opened again with %q", tool.key, got)
		}
		c.noBox()
		c.setFocus(true, 1)
		c.keys("enter", "ctrl+]", "1", "enter", "ctrl+]", "r", "ctrl+]", "2", "ctrl+]", "r")
		if got := c.started(4, starts); got[2] != "" || got[3] != "" {
			t.Errorf("%s: started again with %q", tool.key, got[2:])
		}

		// One of them is closed for good, and the window too.
		c.keys("enter", "ctrl+]", "1", "enter", "ctrl+]", "2", "ctrl+]", "w")
		c.pick("Close it for good")
		c.keys("ctrl+]", "r")
		c = b.reopened(c.snapshot())
		if got := c.started(6, starts); len(c.panes) != 1 || got[4] != "" || got[5] != "" {
			t.Errorf("%s: started beside a closed one with %q", tool.key, got[4:])
		}
	}

	// It goes on with the one that it is known to have.
	b := window(t, 200, 50, 1)
	b.cfg.Worktrees = false
	starts, talks := b.lister("opencode")
	b.said(talks, "ses_1", "ses_2")
	s := session.New(b.dir)
	s.Tiles = []session.Tile{{Provider: "opencode", View: "cli", Used: true, ID: "ses_1"}, {Provider: "opencode", Number: 2, View: "cli", Used: true, ID: "ses_2"}}
	c := b.reopened(s)
	c.started(2, starts)
	c.setFocus(true, 1)
	c.keys("ctrl+]", "w")
	c.pick("Close it for good")
	c.keys("ctrl+]", "r")
	c = b.reopened(c.snapshot())
	if got := c.started(4, starts)[2:]; !slices.Equal(got, []string{"--session ses_1", "--session ses_1"}) || c.pane().id != "ses_1" {
		t.Errorf("started with %q, in %q", got, c.pane().id)
	}
}

// One that the person gave up in a tile that goes on is not for another one either.
func TestAConversationThatWasGivenUp(t *testing.T) {
	b := live{window(t, 200, 50, 1)}
	b.env = nil
	b.cfg.Worktrees = false
	starts, talks := b.lister("opencode")
	b.openTool("OpenCode", "In this tile, instead of Claude Code")
	b.started(1, starts)
	b.keys("enter")
	b.said(talks, "ses_1")
	b.keys("ctrl+]", "n")
	b.started(2, starts)
	b.openTool("OpenCode", "In a new tile")
	b.started(3, starts)
	b.keys("enter", "ctrl+]", "r") // Enter, but the tool began no conversation
	if got := b.started(4, starts); !slices.Equal(got, []string{"", "", "", ""}) {
		t.Errorf("started with %q", got)
	}
}

// The same when the tile is then closed for good, before anything was said in the
// new one. The next tile must not take its place.
func TestAGivenUpConversationOfAClosedTile(t *testing.T) {
	b := live{window(t, 200, 50, 2)}
	b.env = nil
	b.cfg.Worktrees = false
	starts, talks := b.lister("opencode")
	b.openTool("OpenCode", "In this tile, instead of Claude Code")
	b.started(1, starts)
	b.keys("enter")
	b.said(talks, "ses_closed")
	b.keys("ctrl+]", "n")
	b.started(2, starts)
	b.keys("ctrl+]", "w")
	if b.dialog != nil {
		b.pick("Close it for good")
	}
	b.openTool("OpenCode", "In a new tile")
	b.started(3, starts)
	b.keys("enter", "ctrl+]", "r") // Enter, but the tool began no conversation
	if got := b.started(4, starts); !slices.Equal(got, []string{"", "", "", ""}) {
		t.Errorf("started with %q", got)
	}
}

// While a tool is asked which conversation was the last one, another tile can
// begin one.
func TestAnAnswerThatCanBeAboutAnother(t *testing.T) {
	for _, had := range []string{"", "ses_1"} {
		b := live{window(t, 200, 50, 1)}
		b.env = nil
		b.cfg.Worktrees = false
		starts, _ := b.lister("opencode")
		b.openTool("OpenCode", "In this tile, instead of Claude Code")
		b.openTool("OpenCode", "In a new tile")
		b.started(2, starts)
		p, other := b.panes[0], b.panes[1]
		b.App.stop(p)
		p.used, p.id, other.used = true, had, true
		b.do(learnedMsg{p, p.gen, "ses_2"})
		if p.id != had {
			t.Errorf("%q became %q", had, p.id)
		}
		b.do(talkMsg{p: p, gen: p.gen, id: "ses_2"})
		if got := b.started(3, starts); strings.Contains(got[2], "ses_2") || had != "" && got[2] != "--session "+had {
			t.Errorf("%q: started with %q", had, got[2])
		}
	}
}

// The same in the built-in view, for one that was held in the tool's own CLI.
func TestNeverTheConversationOfAnotherBuiltIn(t *testing.T) {
	b := window(t, 200, 50, 2).installed()
	b.cfg.Worktrees = false
	latest := map[bool]int{}
	b.opt.Agents[1].Start = func(o provider.Options) (provider.Session, error) {
		latest[o.Latest]++
		return &puppet{}, nil
	}
	open := func(tiles ...session.Tile) *bench {
		s := session.New(b.dir)
		s.Tiles = tiles
		a, err := New(Options{Dir: b.dir, Agents: b.opt.Agents[1:], Config: b.cfg, Theme: b.theme, Session: s})
		if err != nil {
			t.Fatal(err)
		}
		c := &bench{T: t, App: a, time: b.time}
		a.clock, a.after = func() time.Time { return c.time }, b.after
		c.do(tea.WindowSizeMsg{Width: 200, Height: 50})
		c.run(a.begin())
		for _, p := range c.panes {
			if p.state == asleep {
				c.run(c.use(p))
			}
		}
		return c
	}
	one, two := session.Tile{Provider: "codex", View: "built-in", Used: true}, session.Tile{Provider: "codex", Number: 2, View: "built-in", Used: true}
	open(one)
	if latest[true] != 1 {
		t.Errorf("alone: %v", latest)
	}
	c := open(one, two)
	if latest[true] != 1 || latest[false] != 2 {
		t.Errorf("two: %v", latest)
	}
	for _, p := range c.panes {
		if len(p.log) == 0 || p.log[0].Text != whichOne {
			t.Errorf("%s says nothing", p.Name)
		}
	}
}

// A tool is not even asked for its conversations while its settings wait for a
// yes: it can run what they name.
func TestNoToolIsAskedBeforeTheYes(t *testing.T) {
	b := live{window(t, 200, 50, 1)}
	b.env = nil
	starts, talks := b.lister("opencode")
	asked := filepath.Join(b.dir, "asked")
	bin := filepath.Join(os.Getenv("PATH"), "opencode")
	script, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte(strings.Replace(string(script), "session list\" ]; then\n", "session list\" ]; then\n echo x >> "+asked+"\n", 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	b.openTool("OpenCode", "In this tile, instead of Claude Code")
	first := b.pane()
	b.started(1, starts)
	b.keys("enter")
	b.said(talks, "ses_1")
	b.put(b.dir, "opencode.json", `{"plugin":["x"]}`)
	b.openTool("OpenCode", "In this tile, instead of OpenCode")
	b.shows("The settings of the tools have changed")
	if b.has("asked") || first.id != "" {
		t.Errorf("it ran before the yes, and named %q", first.id)
	}
	b.readAll()
	b.pick("Yes, use them")
	b.started(2, starts)
	if !b.has("asked") || first.id != "ses_1" {
		t.Errorf("it was not asked after the yes: %q", first.id)
	}

	// No to all programs of the project.
	b.trust.Limited = true
	if err := os.Remove(asked); err != nil {
		t.Fatal(err)
	}
	b.keys("enter")
	b.left = nil
	b.aside = nil
	b.openTool("OpenCode", "In this tile, instead of OpenCode 2")
	if b.has("asked") {
		t.Error("it ran after a no")
	}
}

// The id that a tool names becomes an argument.
func TestAnIDLikeAnOption(t *testing.T) {
	b := live{window(t, 200, 50, 1)}
	b.env = nil
	starts, talks := b.lister("opencode")
	b.openTool("OpenCode", "In this tile, instead of Claude Code")
	b.started(1, starts)
	b.keys("enter")
	b.said(talks, "--share")
	b.keys("ctrl+]", "r")
	if got := b.started(2, starts); got[1] != "" {
		t.Errorf("it was started with %q", got[1])
	}
	b.shows("it named one that")
}

// A folder of a tile that was closed for good is not used again, because the tool
// would find the old conversation there.
func TestAClosedConversationStaysClosed(t *testing.T) {
	b := live{copies(t, 200, 50, 2)}
	b.env = nil
	starts, _ := b.lister("opencode")
	b.openTool("OpenCode", "In a new tile")
	b.started(1, starts)
	dir := b.pane().dir
	b.keys("enter", "ctrl+]", "w")
	b.pick("Close it for good")
	b.tiles("Claude Code, Codex | ")
	c := b.reopened(b.snapshot()) // the session knows it too
	c.openTool("OpenCode", "In a new tile")
	c.started(2, starts)
	c.tiles("Claude Code, Codex, OpenCode 2 | ")
	if c.pane().dir == dir {
		t.Errorf("it is in %s again", dir)
	}
	// Nothing was said there, so that one is free.
	c.keys("ctrl+]", "w")
	c.pick("Close it for good")
	c.openTool("OpenCode", "In a new tile")
	c.tiles("Claude Code, Codex, OpenCode 2 | ")
}

// Closing the window does not wait for a tool that is asked for its
// conversations.
func TestClosingWaitsForNoAnswer(t *testing.T) {
	b := live{window(t, 200, 50, 1)}
	b.env = nil
	b.lister("opencode")
	b.openTool("OpenCode", "In this tile, instead of Claude Code")
	p := b.pane()
	p.used = true
	asked, over := make(chan bool), make(chan bool)
	p.Last = func(_ string, ask func(...string) (string, error)) (string, error) {
		close(asked)
		_, err := ask("session")
		close(over)
		return "", err
	}
	bin := filepath.Join(os.Getenv("PATH"), "opencode")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nread never < /dev/zero\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	go b.lookUp(p)()
	<-asked
	b.Close()
	<-over
}

// ownCLIOnly has Antigravity's tiles show its own CLI.
func ownCLIOnly(a *App) {
	tool := a.cfg.Tools["antigravity"]
	tool.View = "cli"
	a.cfg.Tools["antigravity"] = tool
}
