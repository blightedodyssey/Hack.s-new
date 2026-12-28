package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/session"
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
		"1 No, close", "2 Yes, I trust it", "3 Yes, but don't run its programs")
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
	b.shows("starts the server a: claude", "starts the server a: chatgpt")
	b.later(answer.Pause)
	b.keys("enter")
	for _, p := range b.panes {
		if p.state != ended || !strings.Contains(p.why, "didn't agree") {
			t.Errorf("%s: %v %q", p.Name, p.state, p.why)
		}
	}
	if b.mayStart(b.panes[0]) {
		t.Fatal("a no counts as a yes")
	}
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
	b.partly = false
	if b.Init(); b.dialog == nil {
		t.Error("the next window doesn't ask")
	}
}

// What the person puts into their folder with a yes is not asked about again
// when they open it. What else is new there is.
func TestAKeepCountsAsAYes(t *testing.T) {
	const set = ".claude/settings.json"
	for name, c := range map[string]struct {
		key  string
		here bool // the file is in the person's folder then
	}{"with a yes": {"3", true}, "left out": {"2", false}} {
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
			if left, err := b.newFiles(b.dir)(); err != nil || len(left) != 0 {
				t.Errorf("asked about again: %+v %v", left, err)
			}
			if got, _ := session.Trusted(b.dir); (len(got.Files) == 2) != c.here {
				t.Errorf("remembered: %+v", got.Files)
			}
			b.place(b.dir, ".mcp.json", `{"mcpServers":{"a":{"command":"x"}}}`)
			if left, _ := b.newFiles(b.dir)(); len(left) != 1 {
				t.Errorf("not asked about: %+v", left)
			}
		})
	}
}

// A yes to some files is none to others that are new at the same time.
func TestOnlyWhatCameWithTheYes(t *testing.T) {
	b := window(t, 120, 50, 1)
	b.place(b.dir, "part/.claude/settings.json", hook)
	b.place(b.dir, "part/tools/a.sh", "echo 1")
	b.place(b.dir, "part/.mcp.json", `{"mcpServers":{"a":{"command":"./b.sh"}}}`)
	b.place(b.dir, "part/b.sh", "echo 2")
	dir := filepath.Join(b.dir, "part")
	var got []string
	for _, f := range comeWith([]string{"part/.claude/settings.json"}, b.dir, dir, b.newFiles(dir)) {
		got = append(got, f.Name)
	}
	if want := []string{".claude/settings.json", "tools/a.sh"}; !slices.Equal(got, want) {
		t.Errorf("got %q, not %q", got, want)
	}
}
