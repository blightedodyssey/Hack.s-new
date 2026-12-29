package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

func trusts(dir string) bool { _, ok := session.Trusted(dir); return ok }

// place writes a file with the folders that it needs.
func (b *bench) place(dir, name, text string) {
	b.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
		b.Fatal(err)
	}
	b.put(dir, name, text)
}

const hook = `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"tools/a.sh"}]}]}}`

// The person sees what a project makes the tools run before they say yes.
func TestTrustShowsWhatRuns(t *testing.T) {
	b := window(t, 120, 50, 1)
	b.place(b.dir, ".claude/settings.json", hook)
	b.place(b.dir, "tools/a.sh", "echo 1")
	b.Init()
	b.shows("Do you trust this folder?", ".claude/settings.json", "runs at Stop: tools/a.sh", "tools/a.sh", "a tool runs this",
		"1 No, close", "2 Yes, I trust it and run its programs", "3 Yes, but don't run its programs")
	b.run(b.dialog.pick(b.dialog.items[1]))
	b.dialog = nil
	if got, ok := session.Trusted(b.dir); !ok || got.Limited || len(got.Files) != 2 {
		t.Fatalf("%+v", got)
	}

	// The same files are not asked about again, also by another window.
	if b.Init(); b.dialog != nil {
		t.Fatalf("it asks again: %s", b.dialog.title)
	}
	b.place(b.dir, "tools/a.sh", "echo 2")
	b.Init()
	b.shows("Do you still trust this folder?", "tools/a.sh")
	b.hides("runs at Stop")
}

// What the person writes can go somewhere else. That comes before everything else.
func TestTrustShowsWhereThingsGo(t *testing.T) {
	b := window(t, 120, 50, 1)
	b.place(b.dir, ".claude/commands/a.md", "!`touch x`")
	b.place(b.dir, ".claude/settings.json", `{"env":{"HTTPS_PROXY":"example.com:1"}}`)
	b.Init()
	b.shows("sends all that the tool says to the internet through example.com:1 (HTTPS_PROXY)")
	if s := b.screen(); strings.Index(s, ".claude/settings.json") > strings.Index(s, ".claude/commands/a.md") {
		t.Errorf("it comes later:\n%s", s)
	}
}

func TestTrustWithoutPrograms(t *testing.T) {
	b := window(t, 120, 50, 1)
	b.place(b.dir, ".claude/settings.json", hook)
	b.Init()
	b.run(b.dialog.pick(b.dialog.items[2]))
	b.dialog = nil
	if got, ok := session.Trusted(b.dir); !ok || !got.Limited || len(got.Files) != 0 {
		t.Fatalf("%+v", got)
	}
	b.place(b.dir, ".claude/settings.json", strings.Replace(hook, "a.sh", "b.sh", 1))
	b.trust = session.Trust{}
	if b.Init(); b.dialog != nil || !b.trust.Limited {
		t.Error("it asks about what never runs")
	}
	// A tool without such an option doesn't start where it would matter.
	p := b.panes[0]
	p.Unlimited = []string{".agents"}
	if !b.mayStart(p) {
		t.Error("it doesn't start in a folder without such files")
	}
	b.place(b.dir, ".agents/mcp_config.json", `{"mcpServers":{"a":{"command":"x"}}}`)
	if b.mayStart(p) || p.state != ended || !strings.Contains(p.why, ".agents") {
		t.Errorf("it starts: %v %q", p.state, p.why)
	}
}

// The box says what a person gives up with the programs, also which tool then
// doesn't start at all.
func TestTheBoxSaysWhoWontStart(t *testing.T) {
	b := window(t, 120, 50, 2)
	b.Init()
	b.shows("Claude Code and Codex then also don't read its CLAUDE.md, AGENTS.md")
	b.hides("start then")
	// Even a tool without an open tile is named when the folder has files for it.
	b.place(b.dir, ".agents/mcp_config.json", `{"mcpServers":{"a":{"command":"x"}}}`)
	b.dialog = nil
	b.Init()
	b.shows("Antigravity doesn't start then, because it has no option")
	b.panes[1].Unlimited = []string{".agents"}
	b.dialog = nil
	b.Init()
	b.shows("Codex and Antigravity don't start then, because they have no option")
	b.panes[0].Unlimited = []string{".agents"}
	b.dialog = nil
	b.run(b.decideAgain())
	b.shows("The agents start again and keep their conversations.", "Claude Code, Codex and Antigravity don't start then")
}

// What an agent or an update brings counts from the next prompt on, so that one
// waits for the person.
func TestPromptWaitsForAYes(t *testing.T) {
	b := window(t, 120, 50, 2)
	b.write("one")
	b.keys("enter")
	if got := b.agent(0).did; !slices.Equal(got, []string{"send one"}) {
		t.Fatalf("it got %q", got)
	}
	for i, answered := range []string{"down", ""} {
		b.panes[0].state = ready
		b.place(b.dir, ".claude/settings.json", strings.Replace(hook, "a.sh", string(rune('a'+i))+".sh", 1))
		b.write("two")
		b.keys("enter")
		b.shows("The settings of the tools have changed", "runs at Stop", "1 Not now", "2 Yes, use them")
		if got := b.agent(0).did; len(got) != 1+i {
			t.Fatalf("it got %q before the answer", got)
		}
		b.later(answer.Pause)
		if answered != "" {
			b.keys(answered)
		}
		b.keys("enter")
		if b.dialog != nil {
			t.Fatal("the question stays open")
		}
		if answered != "" {
			if got := b.agent(0).did; !slices.Equal(got, []string{"send one", "send two"}) {
				t.Errorf("after a yes it got %q", got)
			}
			continue
		}
		if got := b.agent(0).did; len(got) != 2 || b.edit.String() != "two" || b.panes[0].state != ready {
			t.Errorf("after a no it got %q, the prompt holds %q", got, b.edit.String())
		}
		b.shows("did not get your message, because the")
	}
}

// An agent's copy is another folder than the project. What the person has agreed
// to there counts in it too, and what is only in the copy doesn't.
func TestCopyIsLookedAt(t *testing.T) {
	b := window(t, 120, 50, 2)
	b.place(b.dir, ".mcp.json", `{"mcpServers":{"a":{"command":"x"}}}`)
	b.place(filepath.Dir(b.dir), ".mcp.json", `{"mcpServers":{"above":{"command":"x"}}}`)
	b.Init()
	b.shows("starts the server a: x", "starts the server above: x")
	b.run(b.dialog.pick(b.dialog.items[1]))
	b.dialog = nil
	for i, p := range b.panes {
		p.dir = filepath.Join(filepath.Dir(b.dir), "far", "away", p.Key)
		b.place(p.dir, ".mcp.json", `{"mcpServers":{"a":{"command":"x"}}}`)
		if !b.mayStart(p) {
			t.Fatalf("copy %d is asked about", i)
		}
		b.place(p.dir, ".mcp.json", `{"mcpServers":{"a":{"command":"`+p.Key+`"}}}`)
	}
	// Both wait for one answer.
	if b.mayStart(b.panes[0]) || b.mayStart(b.panes[1]) {
		t.Fatal("it starts without a question")
	}
	b.shows("starts the server a: claude", "starts the server a: codex")
	b.later(answer.Pause)
	b.keys("enter")
	for _, p := range b.panes {
		if p.state != ended || !strings.Contains(p.why, "once you say yes") {
			t.Errorf("%s: %v %q", p.Name, p.state, p.why)
		}
	}
	if b.mayStart(b.panes[0]) {
		t.Fatal("a no counts as a yes")
	}
	b.shows("starts the server a: claude")
	b.later(answer.Pause)
	b.keys("down", "enter")
	if !b.mayStart(b.panes[0]) || b.mayStart(b.panes[1]) {
		t.Error("the yes covers something else than what was shown")
	}
}

// Not everything can be read. The person hears that once in each window.
func TestFilesThatCantBeRead(t *testing.T) {
	b := window(t, 120, 50, 1)
	if err := os.Symlink(".mcp.json", filepath.Join(b.dir, ".mcp.json")); err != nil { // a link to itself
		t.Fatal(err)
	}
	b.Init()
	b.shows("Not all of these files could be looked at")
	b.run(b.dialog.pick(b.dialog.items[1]))
	b.dialog = nil
	if !b.mayStart(b.panes[0]) {
		t.Error("it asks again and again")
	}
	if err := os.Symlink(".envrc", filepath.Join(b.dir, ".envrc")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.newFiles(b.dir)(); err == nil {
		t.Error("one more that can't be looked at is not told")
	}
	b.heard = nil
	if b.Init(); b.dialog == nil {
		t.Error("the next window doesn't ask")
	}
}

// What the person puts into their folder with a yes is not asked about again
// when they open it. What else is new there is, and so is a script that was there
// before: the box says that it runs, and not what is in it.
func TestAKeepCountsAsAYes(t *testing.T) {
	const set = ".claude/settings.json"
	for name, c := range map[string]struct {
		key  string
		here bool // the file is in the person's folder then
		left []string
	}{"with a yes": {"3", true, []string{"tools/a.sh"}}, "left out": {"2", false, nil}} {
		t.Run(name, func(t *testing.T) {
			b := copies(t, 160, 50, 1)
			b.trust = session.Trust{}
			b.place(b.dir, "tools/a.sh", "echo 1")
			b.place(b.panes[0].tree.Path, set, hook)
			b.put(b.panes[0].tree.Path, "own", "x\n")
			b.keys("ctrl+]", "k")
			b.shows(set, "runs at Stop: tools/a.sh")
			b.later(answer.Pause)
			b.keys("end")
			b.keys(c.key, "enter")
			if b.dialog != nil {
				t.Fatalf("still open: %q", b.dialog.title)
			}
			if b.has(set) != c.here || !b.has("own") {
				t.Fatalf("the folder holds the settings: %v, the work: %v", b.has(set), b.has("own"))
			}
			if left := b.unagreed(b.dir); !slices.Equal(left, c.left) {
				t.Errorf("asked about again: %q", left)
			}
			if got, _ := session.Trusted(b.dir); (len(got.Files) == 1) != c.here {
				t.Errorf("remembered: %+v", got.Files)
			}
			b.place(b.dir, ".mcp.json", `{"mcpServers":{"a":{"command":"x"}}}`)
			if left := b.unagreed(b.dir); len(left) != len(c.left)+1 {
				t.Errorf("asked about: %q", left)
			}
		})
	}
}

// A yes to some files is none to others that are new at the same time.
func TestOnlyWhatCameWithTheYes(t *testing.T) {
	const server = `{"mcpServers":{"a":{"command":"./b.sh"}}}`
	for name, c := range map[string]struct {
		change func(b *bench, at string)
		yes    []string
		later  func(b *bench) // what happens to the folder, apart from the change
		want   []string
	}{
		"one of two": {func(b *bench, at string) {
			b.place(at, ".claude/settings.json", hook)
		}, []string{"part/.claude/settings.json"}, func(b *bench) {
			b.place(b.dir, "part/tools/a.sh", "echo 1")
			b.place(b.dir, "part/.mcp.json", server)
			b.place(b.dir, "part/b.sh", "echo 2")
		}, []string{".claude/settings.json"}},
		"put together with what was there": {func(b *bench, at string) {
			b.place(at, ".claude/settings.json", hook)
			b.place(at, ".mcp.json", server)
			b.place(at, "b.sh", "echo 2")
		}, []string{"part/.claude/settings.json", "part/.mcp.json", "part/b.sh"}, func(b *bench) {
			b.place(b.dir, "part/.claude/settings.json", hook+"\n")
			b.place(b.dir, "part/b.sh", "echo 3")
		}, []string{".mcp.json"}},
		"a link to something else": {func(b *bench, at string) {
			b.place(at, ".claude/x", "")
			if err := os.Symlink("../.mcp.json", filepath.Join(at, ".claude", "x.json")); err != nil {
				b.Fatal(err)
			}
		}, []string{"part/.claude/x.json"}, func(b *bench) {
			b.place(b.dir, "part/.mcp.json", server)
		}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			b := copies(t, 120, 50, 1)
			tr := *b.panes[0].tree
			c.change(b, filepath.Join(tr.Path, "part"))
			change, err := tr.Changes()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tr.Keep(change, func(worktree.Change) error { return nil }); err != nil {
				t.Fatal(err)
			}
			c.later(b)
			dir := filepath.Join(b.dir, "part")
			var got []string
			for _, f := range b.comeWith(b.App.trust, change, c.yes, b.dir, dir, b.newFiles(dir)) {
				got = append(got, f.Name)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got %q, not %q", got, c.want)
			}
		})
	}
}

// What was said last in one window is not undone by another that is still open.
func TestTwoWindows(t *testing.T) {
	b := window(t, 120, 50, 1)
	b.place(b.dir, ".claude/settings.json", hook)
	list, _ := b.newFiles(b.dir)()
	b.run(b.App.agree(false, b.dir, nil, nil))
	if err := session.Remember(b.dir, session.Trust{Limited: true}); err != nil {
		t.Fatal(err)
	}
	b.run(b.alsoAgree(b.dir, list, nil))
	if got, _ := session.Trusted(b.dir); !got.Limited || len(got.Files) > 0 {
		t.Errorf("a yes to some files gave them all back: %+v", got)
	}
	b.run(b.App.agree(false, b.dir, list, nil))
	if got, _ := session.Trusted(b.dir); got.Limited || len(got.Files) != 1 {
		t.Errorf("a yes to the folder does not count: %+v", got)
	}
}

// A tool that has no option against the project's settings doesn't start when
// there are any, also behind a link or in a folder above.
func TestNoOptionAgainstSettings(t *testing.T) {
	const server = `{"mcpServers":{"a":{"command":"x"}}}`
	for name, make := range map[string]func(b *bench) string{
		"none": func(b *bench) string { b.place(b.dir, ".claude/settings.json", hook); return b.dir },
		"here": func(b *bench) string { b.place(b.dir, ".agents/mcp_config.json", server); return b.dir },
		"above": func(b *bench) string {
			b.place(b.dir, ".agents/rules/a.md", "x")
			b.place(b.dir, "sub/x", "")
			return filepath.Join(b.dir, "sub")
		},
		"link": func(b *bench) string {
			b.place(b.dir, ".claude/a/mcp_config.json", server)
			if err := os.Symlink(".claude/a", filepath.Join(b.dir, ".agents")); err != nil {
				b.Fatal(err)
			}
			return b.dir
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := copies(t, 120, 50, 1)
			p := b.panes[0]
			p.dir, p.Unlimited, b.trust.Limited = make(b), []string{".agents", ".gemini"}, true
			if b.mayStart(p) != (name == "none") {
				t.Errorf("starts: %v", name != "none")
			}
		})
	}
}

// While a prompt waits for a yes, the agent needs the person, also when they are
// in another window.
func TestQuestionAboutFilesIsTold(t *testing.T) {
	b := window(t, 120, 50, 1)
	p := b.panes[0]
	b.place(b.dir, ".claude/settings.json", hook)
	b.write("one")
	b.focused = false
	b.cfg.Notify = ""
	b.keys("enter")
	if s, loud := p.status(); s != "needs you" || !loud {
		t.Errorf("the tile says %q", s)
	}
	b.hides("also don't read its CLAUDE.md")
	b.later(answer.Pause)
	b.keys("enter")
	if s, _ := p.status(); s != "ready" {
		t.Errorf("after the answer the tile says %q", s)
	}
}

// A yes is one to what was on the screen, all of it.
func TestYesToFilesNeedsAllOfThem(t *testing.T) {
	b := window(t, 60, 20, 2)
	b.place(b.dir, ".claude/settings.json", hook)
	b.Init()
	b.screen()
	b.later(answer.Pause)
	b.keys("2", "enter")
	if b.dialog == nil || trusts(b.dir) {
		t.Fatal("a yes counts for what was never on the screen")
	}
	b.dialog, b.trust = nil, session.Trust{Files: map[string][]string{}}

	b = window(t, 120, 50, 2)
	for i, p := range b.panes {
		p.dir = filepath.Join(filepath.Dir(b.dir), "copy", p.Key)
		b.place(p.dir, ".mcp.json", `{"mcpServers":{"`+string(rune('a'+i))+`":{"command":"x"}}}`)
	}
	b.askFiles(0)
	b.shows("starts the server a: x")
	b.later(answer.Pause)
	b.keys("2")
	b.askFiles(1)
	b.keys("enter")
	if b.dialog == nil || b.dialog.sel != 0 {
		t.Fatal("a yes counts for files that came after it was marked")
	}
	b.shows("starts the server a: x", "starts the server b: x")
	b.later(answer.Pause)
	b.keys("2", "enter")
	for i, p := range b.panes {
		if left, _ := b.newFiles(p.dir)(); b.dialog != nil || len(left) > 0 {
			t.Errorf("copy %d is asked about again: %+v", i, left)
		}
	}
}

// askFiles is an agent that finds new files before a prompt.
func (b *bench) askFiles(i int) {
	b.Helper()
	list, err := b.newFiles(b.panes[i].dir)()
	b.askAgain(b.panes[i], list, err, func() tea.Cmd { return nil }, func() {})
}

// Closing the window while a prompt waits for the answer keeps the prompt.
func TestCloseDuringTheQuestion(t *testing.T) {
	b := window(t, 120, 50, 1)
	b.place(b.dir, ".claude/settings.json", hook)
	b.write("one")
	b.keys("enter")
	b.shows("The settings of the tools have changed")
	b.Close()
	if x := b.snapshot(); x == nil || x.Draft != "one" && !slices.Contains(x.Tiles[0].Waiting, "one") {
		t.Errorf("the message is gone: %+v", x)
	}
}

// Another agent's question has settled it while the files were being looked at.
func TestFilesSettledMeanwhile(t *testing.T) {
	b := window(t, 120, 50, 2)
	b.place(b.dir, ".claude/settings.json", hook)
	p := b.panes[0]
	b.write("one")
	look := b.unseen(p, message{shown: "one", text: "one"}, &giving{})
	msg := look()
	list, _ := b.newFiles(b.dir)()
	b.run(b.App.agree(false, b.dir, list, nil))
	b.run(b.update(msg))
	if b.dialog != nil || !slices.Equal(b.agent(0).did, []string{"send one"}) {
		t.Errorf("it asks again, the agent got %q", b.agent(0).did)
	}
}

func TestDecideAgain(t *testing.T) {
	b := window(t, 160, 50, 1)
	b.place(b.dir, ".claude/settings.json", hook)
	b.keys("ctrl+]", "t")
	b.shows("You said yes", "runs at Stop: tools/a.sh", "Leave it as it is")
	b.later(answer.Pause)
	b.keys("3", "enter")
	if got, _ := session.Trusted(b.dir); !got.Limited || !b.trust.Limited {
		t.Fatalf("%+v", got)
	}
	b.shows("without the project's programs")
	b.keys("ctrl+]", "t")
	b.shows("You said that its programs must not run")
	b.later(answer.Pause)
	b.keys("2", "enter")
	if got, _ := session.Trusted(b.dir); got.Limited || len(got.Files) != 1 {
		t.Fatalf("%+v", got)
	}
	b.hides("without the project's programs")
	if left, _ := b.newFiles(b.dir)(); len(left) > 0 {
		t.Errorf("asked about again: %+v", left)
	}
}
