package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// hand gives one agent's work to another, and nothing is sent yet.
func (b *bench) hand(from int, to string) {
	b.Helper()
	b.setFocus(b.focused, from)
	b.keys("ctrl+]", "h")
	b.write(to)
	b.keys("enter")
}

// Codex got Claude Code's work and has some of its own. Then Claude Code's is
// taken back out of the folder, while Codex's work waits in the prompt for a
// third agent.
func TestWorkOfWorkAndAnUndo(t *testing.T) {
	b := copies(t, 160, 50, 3)
	claude, codex, third := b.panes[0], b.panes[1], b.panes[2]
	b.put(claude.tree.Path, "new", "x\n")
	b.hand(0, "1")
	b.write("go on")
	b.keys("enter")
	codex.state = ready
	b.setFocus(b.focused, 0)
	b.yes("k")
	b.put(codex.tree.Path, "own", "x\n")
	b.hand(1, "2")
	b.shows("⤷ Codex's work")
	b.setFocus(b.focused, 0)
	b.yes("x")
	b.shows("Took Claude Code's last changes back out of")
	b.setFocus(b.focused, 2)
	b.write("review this")
	b.keys("enter")
	third.state = ready
	for i, want := range []string{"A new", "A new|A own", "A new|A own"} {
		if got := b.news(i); got != want {
			t.Errorf("%s has %q to put into the folder, not %q", b.panes[i].Name, got, want)
		}
	}
	b.yes("k")
	b.shows("takes that back out.")
	if !b.has("new") || !b.has("own") {
		t.Error("not all of the work is in the folder")
	}
	for i, p := range b.panes {
		if got := b.news(i); got != "" || p.files != 0 {
			t.Errorf("%s still has %q, %d files", p.Name, got, p.files)
		}
	}
}

// Codex throws away a file of Claude Code's and is kept. The file was never in
// the folder, and Claude Code still offers it.
func TestWorkThatAnotherAgentThrewAway(t *testing.T) {
	b := copies(t, 160, 50, 2)
	claude, codex := b.panes[0], b.panes[1]
	b.put(claude.tree.Path, "new", "x\n")
	b.hand(0, "1")
	b.write("go on")
	b.keys("enter")
	codex.state = ready
	if err := os.Remove(filepath.Join(codex.tree.Path, "new")); err != nil {
		t.Fatal(err)
	}
	b.put(codex.tree.Path, "own", "x\n")
	b.yes("k")
	if b.has("new") || !b.has("own") {
		t.Fatal("this is not what Codex has")
	}
	b.setFocus(b.focused, 0)
	b.keys("ctrl+]", "k")
	b.shows("A new")
}

// The tool ends after the files came into its copy. The message comes back with
// them, so that nobody thinks the agent works on it.
func TestAToolThatEndsAfterTheFilesCame(t *testing.T) {
	b := copies(t, 160, 50, 2)
	b.put(b.panes[0].tree.Path, "new", "x\n")
	b.hand(0, "1")
	to := b.panes[1]
	b.agent(1).refuse = errors.New("its input is closed")
	b.write("go on")
	b.keys("enter")
	if _, err := os.Stat(filepath.Join(to.tree.Path, "new")); err != nil {
		t.Fatal(err)
	}
	b.shows("Codex did not get your message: its input is closed", "Claude Code's files are in Codex's copy already.")
	if to.gift == nil || b.edit.String() != "go on" || to.state == working {
		t.Errorf("in the prompt: %q, with %v. The tile: %v", b.edit.String(), to.gift, to.state)
	}
}

// Files that go into a copy with a message wait until others are at their
// place. Both note what the copy counts from.
func TestAMessageWithFilesWaits(t *testing.T) {
	b := copies(t, 120, 40, 2)
	claude, codex := b.panes[0], b.panes[1]
	b.put(claude.tree.Path, "new", "x\n")
	b.keys("ctrl+]", "h")
	b.later(answer.Pause)
	b.keys("enter")
	b.shows("Claude Code's work, 1 file")
	claude.moving = true
	b.write("Go on")
	b.keys("enter")
	if s := b.agent(1).told(); s != "" || len(codex.waits()) != 1 {
		t.Fatalf("it was sent in the middle: %q", s)
	}
	b.event(1, provider.TurnEnded{})
	if s := b.agent(1).told(); s != "" {
		t.Fatalf("the end of a turn sent it: %q", s)
	}
	b.keys("ctrl+]", "h")
	b.shows(onTheWay)
	// The person can take it back meanwhile.
	for _, k := range [][]string{{"ctrl+]", "s"}, {"esc"}} {
		b.keys(k...)
		if s := b.agent(1).told(); s != "" || len(codex.waits()) != 0 || codex.gift == nil || b.edit.String() != "Go on" {
			t.Fatalf("%v: told %q, waiting %d, prompt %q", k, s, len(codex.waits()), b.edit.String())
		}
		b.keys("enter")
	}
	claude.moving = false
	b.do(tickMsg{})
	if s := b.agent(1).told(); !strings.Contains(s, "Go on") {
		t.Fatalf("it was not sent after that: %q", s)
	}
	b.shows("Claude Code's files are in Codex's copy now")
	if _, err := os.Lstat(filepath.Join(codex.tree.Path, "new")); err != nil || codex.moving {
		t.Errorf("%v, moving: %v", err, codex.moving)
	}
	// What it takes back of that counts, once the first work is in the folder.
	if err := os.Remove(filepath.Join(codex.tree.Path, "new")); err != nil {
		t.Fatal(err)
	}
	b.event(1, provider.TurnEnded{})
	b.keys("ctrl+]", "1")
	b.yes("k")
	b.keys("ctrl+]", "2")
	b.put(b.dir, "new", "x\nmine\n")
	b.yes("k")
	b.shows("Nothing was written, because new also changed in")
	b.put(b.dir, "new", "x\n")
	b.yes("k")
	if b.has("new") {
		t.Error("the folder still has what the second agent took out")
	}
}

// When the window closes while files are on their way with a message, they still
// get there, and the terminal says when that went wrong.
func TestClosingWhileFilesAreOnTheirWay(t *testing.T) {
	for _, wrong := range []error{nil, worktree.Halfway{Err: errors.New("the disk is gone")}} {
		b := copies(t, 120, 40, 2)
		b.put(b.panes[0].tree.Path, "new", "x\n")
		b.keys("ctrl+]", "h")
		b.later(answer.Pause)
		b.keys("enter")
		b.shows("Claude Code's work, 1 file")
		begun, done := make(chan struct{}), false
		b.putIn = func(at worktree.Tree, c worktree.Work, allow func(worktree.Change) error) error {
			close(begun)
			if wrong != nil {
				return wrong
			}
			defer func() { done = true }()
			return at.Give(c, allow)
		}
		b.write("Go on")
		_, cmd := b.App.Update(press("enter"))
		go cmd()
		<-begun
		said := strings.Join(b.Close(), "\n")
		if strings.Contains(said, "Codex did not get your message") != (wrong != nil) || done != (wrong == nil) {
			t.Errorf("%v: done %v, said %q", wrong, done, said)
		}
	}
}

// A tool's own CLI gets files too.
func TestFilesForAToolsOwnCLI(t *testing.T) {
	b := copies(t, 120, 40, 2)
	b.put(b.panes[0].tree.Path, "new", "x\n")
	to := b.panes[1]
	b.ownCLI(1, "")
	b.keys("ctrl+]", "h")
	b.later(answer.Pause)
	_, cmd := b.App.Update(press("enter"))
	if !to.moving {
		t.Error("something else could change what the copy counts from")
	}
	b.run(cmd)
	b.shows("and the files are in Codex's copy")
	if _, err := os.Lstat(filepath.Join(to.tree.Path, "new")); err != nil || to.moving {
		t.Errorf("%v, moving: %v", err, to.moving)
	}
}

// runsIt are settings that make Claude Code run a script.
const runsIt = `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"sh run.sh"}]}]}}`

// Files that set up a tool only go to another agent when the person says so. The
// first choice leaves them out, and so does an Enter from before.
func TestToolFilesNeedAYesOfTheirOwn(t *testing.T) {
	const set = ".claude/settings.json"
	for name, c := range map[string]struct {
		keys []string
		cli  bool
		want string
	}{
		"left out":              {keys: []string{"enter"}, want: "own"},
		"with a yes":            {keys: []string{"2", "enter"}, want: set + " own run.sh"},
		"not at all":            {keys: []string{"esc"}},
		"into the tool's CLI":   {keys: []string{"enter"}, cli: true, want: "own"},
		"there, with a yes":     {keys: []string{"2", "enter"}, cli: true, want: set + " own run.sh"},
		"there, and not at all": {keys: []string{"esc"}, cli: true},
	} {
		t.Run(name, func(t *testing.T) {
			b := copies(t, 160, 50, 2)
			from, to := b.panes[0], b.panes[1]
			if err := os.Mkdir(filepath.Join(from.tree.Path, ".claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			b.put(from.tree.Path, set, runsIt)
			b.put(from.tree.Path, "run.sh", "echo\n")
			b.put(from.tree.Path, "own", "x\n")
			to.cli = c.cli
			b.hand(0, "1")
			b.shows("Claude Code's work changes what a tool runs", set, "run.sh", "Leave these 2 files out")
			b.keys("enter") // it was on its way
			b.shows("Claude Code's work changes what a tool runs")
			b.later(answer.Pause)
			b.keys(c.keys...)
			if c.want != "" && !c.cli {
				b.write("go on")
				b.keys("enter")
				if got := strings.Contains(b.agent(1).told(), "Left out by the person"); got == strings.Contains(c.want, set) {
					t.Errorf("it was told %q", b.agent(1).told())
				}
			}
			var got []string
			for _, f := range []string{set, "own", "run.sh"} {
				if _, err := os.Stat(filepath.Join(to.tree.Path, f)); err == nil {
					got = append(got, f)
				}
			}
			if s := strings.Join(got, " "); s != c.want {
				t.Errorf("it got %q, not %q", s, c.want)
			}
			if c.want == "" && to.gift != nil {
				t.Error("it still waits in the prompt")
			}
		})
	}
}

// The same when they go into the person's folder.
func TestToolFilesOnTheWayIntoTheFolder(t *testing.T) {
	const set = ".claude/settings.json"
	for name, c := range map[string]struct {
		alone bool // there is nothing else
		keys  []string
		want  string
	}{
		"not now":        {keys: []string{"enter"}},
		"the rest":       {keys: []string{"2", "enter"}, want: "own"},
		"all":            {keys: []string{"3", "enter"}, want: set + " own run.sh"},
		"nothing else":   {alone: true, keys: []string{"2", "enter"}, want: set + " run.sh"},
		"nothing, a yes": {alone: true, keys: []string{"3", "enter"}},
	} {
		t.Run(name, func(t *testing.T) {
			b := copies(t, 160, 50, 2)
			from := b.panes[0]
			if err := os.Mkdir(filepath.Join(from.tree.Path, ".claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			b.put(from.tree.Path, set, runsIt)
			b.put(from.tree.Path, "run.sh", "echo\n")
			if !c.alone {
				b.put(from.tree.Path, "own", "x\n")
			}
			b.keys("ctrl+]", "k")
			b.shows(byItself, set, "sh run.sh")
			b.later(answer.Pause)
			b.keys(c.keys...)
			var got []string
			for _, f := range []string{set, "own", "run.sh"} {
				if b.has(f) {
					got = append(got, f)
				}
			}
			if s := strings.Join(got, " "); s != c.want {
				t.Errorf("in the folder is %q, not %q", s, c.want)
			}
			if left := b.news(0); c.want == "own" && left != "A "+set+"|A run.sh" {
				t.Errorf("still to put there: %q", left)
			}
		})
	}
}

// A yes needs to have seen what these files say. Neither the project's own words
// about its files nor their length can get around that.
func TestToolFilesAreShown(t *testing.T) {
	begin := func(t *testing.T, script string) *bench {
		b := copies(t, 160, 50, 2)
		at := b.panes[0].tree.Path
		if err := os.Mkdir(filepath.Join(at, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		b.put(at, ".claude/settings.json", runsIt)
		b.put(at, ".gitattributes", "run.sh -diff\n.claude/** binary\n")
		b.put(at, "run.sh", script)
		return b
	}
	t.Run("as they are", func(t *testing.T) {
		b := begin(t, "echo all of it\n")
		b.keys("ctrl+]", "k")
		b.shows("+echo all of it", `"command":"sh run.sh"`)
		b.keys("esc")
		b.hand(0, "1")
		b.shows("+echo all of it", `"command":"sh run.sh"`)
	})
	t.Run("too long", func(t *testing.T) {
		b := begin(t, strings.Repeat("#\n", maxPatch)+"echo the end\n")
		b.keys("ctrl+]", "k")
		b.shows("too long to be shown", "without what sets up a tool")
		b.hides("also what sets up a tool")
		b.later(answer.Pause)
		b.keys("3", "enter")
		if b.has("run.sh") {
			t.Error("it is in the folder")
		}
		b.keys("esc")
		b.hand(0, "1")
		b.later(answer.Pause)
		for range 200 {
			b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
		}
		b.shows("too long to be shown", "Leave these 2 files out")
		b.hides("too.")
		b.keys("2", "enter")
		b.write("go")
		b.keys("enter")
		if _, err := os.Stat(filepath.Join(b.panes[1].tree.Path, "run.sh")); err == nil {
			t.Error("it was handed over")
		}
	})
	t.Run("wide lines", func(t *testing.T) {
		b := begin(t, strings.Repeat(strings.Repeat("# ", 40)+"\n", maxPatch/3)+"echo the end\n")
		b.do(tea.WindowSizeMsg{Width: 60, Height: 40})
		b.keys("ctrl+]", "k")
		for range 200 {
			b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
			if strings.Contains(b.screen(), "+echo the end") {
				return
			}
		}
		t.Error("its last line never showed")
	})
}

// An undo can bring one back as it was before, so its box says so too.
func TestToolFilesThatAnUndoBringsBack(t *testing.T) {
	b := copies(t, 160, 50, 1)
	at := b.panes[0].tree.Path
	if err := os.Mkdir(filepath.Join(at, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	b.put(at, ".claude/settings.json", runsIt)
	b.yes("k")
	b.put(at, ".claude/settings.json", "{}")
	b.yes("k")
	b.keys("ctrl+]", "x")
	b.shows("Take Claude Code's last changes out", byItself, "sh run.sh")
}

// When both sides have changed such a file, git puts the two together. The person
// sees what really goes there, which is a version that neither side has.
func TestToolFilesThatBothHaveChanged(t *testing.T) {
	const set = ".claude/settings.json"
	allows := func(first, last string) string {
		return "{\"permissions\":{\"allow\":[\n\"one\",\n" + first + "\"two\",\n\"three\",\n\"four\",\n" + last + "\"five\"\n]}}\n"
	}
	const mine, yours = "\"mine\",\n", "\"yours\",\n"
	const both = "one, mine, two, three, four, yours, five"
	const box = "Claude Code's work changes what a tool runs"
	begin := func(t *testing.T, n int) (b *bench, at string) {
		b = copies(t, 160, 50, n)
		at = b.panes[0].tree.Path
		b.place(at, set, allows("", ""))
		return b, at
	}
	// knows is what the person has said about the settings that are in a folder.
	knows := func(b *bench, dir string) {
		list, err := b.newFiles(dir)()
		b.run(b.alsoAgree(dir, list, err))
	}
	read := func(b *bench, dir string) string {
		text, err := os.ReadFile(filepath.Join(dir, set))
		if err != nil {
			b.Fatal(err)
		}
		return string(text)
	}
	t.Run("put there", func(t *testing.T) {
		b, at := begin(t, 1)
		b.yes("k")
		b.put(b.dir, set, allows(mine, ""))
		b.trust = session.Trust{}
		knows(b, b.dir)
		b.put(at, set, allows("", yours))
		b.keys("ctrl+]", "k")
		b.shows(both, "+\"yours\"")
		b.hides("+\"mine\"")
		b.hides("-\"mine\"")
		b.later(answer.Pause)
		b.put(b.dir, set, allows("\"other\",\n", ""))
		b.keys("end")
		b.keys("2", "enter")
		b.shows("Nothing was written", set+" would set up a tool there now. Look at it again.")
		if got := read(b, b.dir); got != allows("\"other\",\n", "") {
			t.Errorf("the folder has %q", got)
		}
		b.put(b.dir, set, allows(mine, ""))
		b.keys("ctrl+]", "k")
		b.later(answer.Pause)
		b.keys("end")
		b.keys("2", "enter")
		if got := read(b, b.dir); got != allows(mine, yours) {
			t.Errorf("the folder has %q", got)
		}
		if left, err := b.newFiles(b.dir)(); err != nil || len(left) != 0 {
			t.Errorf("asked about again: %+v %v", left, err)
		}
	})
	t.Run("taken back out", func(t *testing.T) {
		b, at := begin(t, 1)
		b.yes("k")
		b.put(at, set, allows("", yours))
		b.yes("k")
		b.put(b.dir, set, allows(mine, yours))
		b.keys("ctrl+]", "x")
		b.shows("one, mine, two, three, four, five", "-\"yours\"")
		b.keys("esc")
		b.yes("x")
		if got := read(b, b.dir); got != allows(mine, "") {
			t.Errorf("the folder has %q", got)
		}
	})
	// What goes in is decided when the message is sent. If that is not what the
	// person has seen, the message waits and they are asked again.
	for name, key := range map[string]string{"handed over": "", "left out later": "1", "with a second yes": "2"} {
		t.Run(name, func(t *testing.T) {
			b, at := begin(t, 2)
			answers := func(key string) {
				b.later(answer.Pause)
				b.keys("end")
				b.keys(key, "enter")
			}
			b.hand(0, "1")
			answers("2")
			b.write("go on")
			b.keys("enter")
			b.event(1, provider.TurnEnded{})
			to := b.panes[1].tree.Path
			change := func(first string) {
				b.put(to, set, allows(first, ""))
				knows(b, to)
			}
			change(mine)
			b.put(at, set, allows("", yours))
			b.hand(0, "1")
			b.shows(box, both, "+\"yours\"")
			b.hides("+\"mine\"")
			answers("2")
			want := allows(mine, yours)
			if key != "" {
				change("\"other\",\n")
				want = allows("\"other\",\n", map[string]string{"2": yours}[key])
			}
			b.write("and on")
			b.keys("enter")
			if key != "" {
				b.shows(box, "one, other, two, three, four, yours, five")
				if strings.HasSuffix(b.agent(1).told(), "and on") {
					t.Error("the message was sent")
				}
				answers(key)
			}
			if got := read(b, to); got != want || b.dialog != nil {
				t.Errorf("the copy has %q", got)
			}
			if s := b.agent(1).told(); !strings.HasSuffix(s, "and on") {
				t.Errorf("it was told %q", s)
			}
		})
	}
}

// Behind a link that stays, a file sets up a tool. When the agent has taken the link
// out too, that only shows without this part.
func TestToolFilesBehindALinkThatStays(t *testing.T) {
	begin := func(t *testing.T, n int) *bench {
		b := copies(t, 160, 50, n)
		at := b.panes[0].tree.Path
		b.place(at, "cfg/settings.json", "{}")
		if err := os.Symlink("cfg", filepath.Join(at, ".claude")); err != nil {
			t.Fatal(err)
		}
		return b
	}
	then := func(b *bench) {
		at := b.panes[0].tree.Path
		if err := os.Remove(filepath.Join(at, ".claude")); err != nil {
			b.Fatal(err)
		}
		b.put(at, "cfg/settings.json", runsIt)
		b.put(at, "own", "x\n")
	}
	t.Run("put there", func(t *testing.T) {
		b := begin(t, 1)
		b.yes("k")
		then(b)
		b.keys("ctrl+]", "k")
		b.shows("sh run.sh", "Put 1 file there, without what sets up a tool")
		b.later(answer.Pause)
		b.keys("end")
		b.keys("2", "enter")
		b.shows("takes that back out.")
		if text, _ := os.ReadFile(filepath.Join(b.dir, "cfg", "settings.json")); !b.has("own") || !b.has(".claude") || string(text) != "{}" {
			t.Errorf("the settings are %q now", text)
		}
	})
	t.Run("handed over", func(t *testing.T) {
		b := begin(t, 2)
		b.hand(0, "1")
		b.later(answer.Pause)
		b.keys("2", "enter")
		b.write("go on")
		b.keys("enter")
		b.event(1, provider.TurnEnded{})
		then(b)
		b.hand(0, "1")
		b.shows("sh run.sh", "Leave these 2 files out", "The rest goes to Codex.")
		b.later(answer.Pause)
		b.keys("enter")
		b.write("and on")
		b.keys("enter")
		if s := b.agent(1).told(); !strings.HasSuffix(s, "and on") {
			t.Errorf("it was told %q", s)
		}
		to := b.panes[1].tree.Path
		_, err := os.Stat(filepath.Join(to, "own"))
		if text, _ := os.ReadFile(filepath.Join(to, ".claude", "settings.json")); err != nil || string(text) != "{}" {
			t.Errorf("the settings are %q now, %v", text, err)
		}
	})
}

// It does not matter how a tool gets to a file.
func TestWhatAToolReadsAndRuns(t *testing.T) {
	names := func(sub string, c worktree.Change, into string) string {
		files, err := toolFiles(c, into, sub)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(toolNames(files), " ")
	}
	const plugin = `{"entries":[{"path":"tea"}]}`
	const runsTool = `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"python3 tool"}]}]}}`
	for name, c := range map[string]struct {
		sub    string
		there  []string // in both copies: a file and its text, or a link and "> " with where it leads
		change []string
		want   string
	}{
		"settings behind a link":      {there: []string{".claude", "> cfg", "cfg/settings.json", "{}"}, change: []string{"cfg/settings.json", runsIt, "cfg.txt", "x"}, want: "cfg/settings.json"},
		"a new file behind a link":    {there: []string{".claude", "> cfg", "cfg/settings.json", "{}"}, change: []string{"cfg/skills/a/SKILL.md", "x"}, want: "cfg/skills/a/SKILL.md"},
		"the link comes too":          {there: []string{"cfg/settings.json", "{}"}, change: []string{".claude", "> cfg", "cfg/settings.json", runsIt}, want: ".claude cfg/settings.json"},
		"one that is a link":          {there: []string{".claude/settings.json", "> ../a/b.json", "a/b.json", "{}"}, change: []string{"a/b.json", runsIt, "a/c.json", "{}"}, want: "a/b.json"},
		"a script that is a link":     {there: []string{".claude/settings.json", runsIt, "run.sh", "> bin/x", "bin/x", "echo"}, change: []string{"bin/x", "echo 2", "bin/y", "echo"}, want: "bin/x"},
		"a script behind two links":   {there: []string{".claude/settings.json", runsIt, "run.sh", "> one/x", "one", "> two", "two/x", "echo"}, change: []string{"two/x", "echo 2", "two/y", "echo"}, want: "two/x"},
		"a link to the top folder":    {there: []string{".claude", "> ."}, change: []string{"settings.json", runsIt}, want: "settings.json"},
		"settings that change too":    {there: []string{".claude/settings.json", runsIt, "run.sh", "echo"}, change: []string{".claude/settings.json", "{}", "run.sh", "echo 2"}, want: ".claude/settings.json run.sh"},
		"links that go round":         {there: []string{".claude/settings.json", runsIt, "run.sh", "> b", "b", "> run.sh"}, change: []string{"x", "x"}},
		"a folder that is run":        {there: []string{".claude/settings.json", runsTool, "tool/__main__.py", "1", "tool/data.txt", "1"}, change: []string{"tool/__main__.py", "2", "tool/data.txt", "2"}, want: "tool/__main__.py"},
		"go run":                      {there: []string{".claude/settings.json", `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"go run ./x"}]}]}}`, "x/a.go", "1"}, change: []string{"x/a.go", "2", "x/y/a.go", "2"}, want: "x/a.go"},
		"a full path":                 {there: []string{".claude/settings.json", strings.ReplaceAll(runsIt, "run.sh", "DIR/run.sh"), "run.sh", "echo"}, change: []string{"run.sh", "echo 2"}, want: "run.sh"},
		"a path from home":            {there: []string{".claude/settings.json", strings.ReplaceAll(runsIt, "run.sh", "HOME/run.sh"), "run.sh", "echo"}, change: []string{"run.sh", "echo 2"}, want: "run.sh"},
		"skills behind a link":        {there: []string{".claude/skills", "> ../skills", "skills/a/SKILL.md", "x"}, change: []string{"skills/a/SKILL.md", "y"}, want: "skills/a/SKILL.md"},
		"a link behind a link":        {there: []string{".agents", "> cfg", "cfg/skills/a", "> ../../more/a", "more/a/SKILL.md", "x"}, change: []string{"more/a/SKILL.md", "y", "more/b", "y"}, want: "more/a/SKILL.md"},
		"settings without any effect": {there: []string{".codex/config.toml", "> ../codex.toml", "codex.toml", "model = \"x\"\n"}, change: []string{"codex.toml", "model = \"y\"\n"}, want: "codex.toml"},
		"a plugin":                    {there: []string{".agents/plugins.json", plugin, "tea/hooks.json", "{}"}, change: []string{"tea/hooks.json", runsIt, "tea/README.md", "x", "tea/new.sh", "x", "tea/run.sh", "x", "run.sh", "echo"}, want: "run.sh tea/hooks.json tea/run.sh"},
		"a plugin that comes":         {change: []string{"_agents/plugins.json", plugin, "a/hooks.json", "{}", "tea/mcp.json", `{"mcpServers":{"a":{"url":"https://example.com"}}}`}, want: "_agents/plugins.json a/hooks.json tea/mcp.json"},
		"what a plugin runs":          {there: []string{".agents/plugins.json", plugin, "tea/hooks.json", runsIt, "tea/run.sh", "echo"}, change: []string{"tea/run.sh", "echo 2"}, want: "tea/run.sh"},
		"a plugin that is a link":     {there: []string{".agents/plugins.json", plugin, "tea/hooks.json", "> ../cfg/h.json", "cfg/h.json", "{}"}, change: []string{"cfg/h.json", runsIt}, want: "cfg/h.json"},
		"a list behind a link":        {there: []string{".agents", "> cfg", "cfg/x", "x"}, change: []string{"cfg/plugins.json", plugin, "tea/hooks.json", "{}"}, want: "cfg/plugins.json tea/hooks.json"},
		"where a plugin's server is":  {there: []string{".agents/plugins.json", plugin, "tea/mcp.json", `{"mcpServers":{"a":{"command":"node","args":["s.js"],"cwd":"srv"}}}`, "tea/srv/s.js", "x"}, change: []string{"tea/srv/s.js", "y", "srv/x", "x"}, want: "tea/srv/s.js"},
		"what a list starts":          {there: []string{"tea/hooks.json", runsIt}, change: []string{".agents/plugins.json", plugin, "run.sh", "echo"}, want: ".agents/plugins.json run.sh"},
		"a list for a link":           {there: []string{"tea/hooks.json", "> ../cfg/h.json", "cfg/h.json", "{}"}, change: []string{".agents/plugins.json", plugin, "cfg/h.json", runsIt}, want: ".agents/plugins.json cfg/h.json"},
		"a link to a list":            {there: []string{"cfg/plugins.json", plugin}, change: []string{".agents", "> cfg", "tea/hooks.json", "{}"}, want: ".agents tea/hooks.json"},
		"a plugin below":              {sub: "sub", there: []string{"sub/.agents/plugins.json", plugin, "sub/tea/hooks.json", runsIt, "sub/run.sh", "x"}, change: []string{"sub/run.sh", "y", "sub/tea/x", "x"}, want: "sub/run.sh"},
		"no list of plugins":          {there: []string{"plugins.json", plugin}, change: []string{"tea/hooks.json", runsIt, "run.sh", "echo"}},
		"a plugin of a folder above":  {sub: "sub", there: []string{"sub/.agents/plugins.json", plugin, "sub/x.sh", "x"}, change: []string{"tea/hooks.json", runsIt, "sub/x.sh", "y"}, want: "tea/hooks.json"},
		"in the folder it is started": {sub: "sub", there: []string{"sub/.claude/settings.json", runsIt, "sub/run.sh", "echo"}, change: []string{"sub/run.sh", "echo 2", "sub/own", "x"}, want: "sub/run.sh"},
		"from a folder above":         {sub: "sub", there: []string{".claude/settings.json", runsIt, "sub/run.sh", "echo"}, change: []string{"sub/run.sh", "echo 2", "own", "x"}, want: "sub/run.sh"},
	} {
		t.Run(name, func(t *testing.T) {
			b := copies(t, 160, 50, 2)
			from, to := b.panes[0].tree, b.panes[1].tree
			home, err := os.UserHomeDir()
			if err != nil {
				t.Fatal(err)
			}
			up, err := filepath.Rel(home, to.Path)
			if err != nil {
				t.Fatal(err)
			}
			full := strings.NewReplacer("DIR", to.Path, "HOME", "~/"+up)
			put := func(at string, files []string) {
				for i := 0; i < len(files); i += 2 {
					file := filepath.Join(at, files[i])
					err := os.MkdirAll(filepath.Dir(file), 0o755)
					if link, ok := strings.CutPrefix(files[i+1], "> "); ok && err == nil {
						err = os.Symlink(link, file)
					} else if err == nil {
						err = os.WriteFile(file, []byte(full.Replace(files[i+1])), 0o644)
					}
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			put(from.Path, c.there)
			first, err := from.Work()
			if err != nil {
				t.Fatal(err)
			}
			if err := to.Give(first, func(worktree.Change) error { return nil }); err != nil {
				t.Fatal(err)
			}
			put(from.Path, c.change)
			w, err := from.Work()
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if err := to.Give(w, func(x worktree.Change) error { got = names(c.sub, x, to.Path); return nil }); err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("found %q, not %q", got, c.want)
			}
		})
	}
}

// They can go away too, also when that is no change in the other copy, because the
// agent has only taken its own file out again.
func TestToolFilesThatGoAway(t *testing.T) {
	const set = ".claude/settings.json"
	for name, key := range map[string]string{"left out": "1", "with a yes": "2"} {
		t.Run(name, func(t *testing.T) {
			b := copies(t, 160, 50, 2)
			from, to := b.panes[0], b.panes[1]
			for _, p := range []*pane{from, to} {
				if err := os.Mkdir(filepath.Join(p.tree.Path, ".claude"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			b.put(from.tree.Path, set, runsIt)
			b.put(from.tree.Path, "own", "x\n")
			b.hand(0, "1")
			b.later(answer.Pause)
			b.keys("2", "enter")
			b.write("go on")
			b.keys("enter")
			has := func() bool { _, err := os.Stat(filepath.Join(to.tree.Path, set)); return err == nil }
			if !has() {
				t.Fatal("it did not get what the person said yes to")
			}
			b.event(1, provider.TurnEnded{})
			if err := os.Remove(filepath.Join(from.tree.Path, set)); err != nil {
				t.Fatal(err)
			}
			b.put(from.tree.Path, "own", "y\n")
			b.hand(0, "1")
			b.shows("Claude Code's work changes what a tool runs", set, "goes away")
			b.later(answer.Pause)
			b.keys(key, "enter")
			b.write("again")
			b.keys("enter")
			if !strings.HasSuffix(b.agent(1).told(), "again") {
				t.Errorf("it was told %q", b.agent(1).told())
			}
			if has() != (key == "1") {
				t.Errorf("the settings are there: %v", has())
			}
		})
	}
}

// Only a script is new, and the settings that name it have been there before.
func TestAScriptThatAToolRuns(t *testing.T) {
	b := copies(t, 160, 50, 2)
	from, to := b.panes[0], b.panes[1]
	for _, p := range []*pane{from, to} {
		if err := os.Mkdir(filepath.Join(p.tree.Path, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		b.put(p.tree.Path, ".claude/settings.json", runsIt)
		b.put(p.tree.Path, "run.sh", "echo\n")
	}
	b.put(from.tree.Path, "run.sh", "echo something else\n")
	b.hand(0, "1")
	b.shows("Claude Code's work changes what a tool runs", "run.sh")
	b.later(answer.Pause)
	b.keys("enter")
	b.write("go on")
	b.keys("enter")
	if text, err := os.ReadFile(filepath.Join(to.tree.Path, "run.sh")); err != nil || string(text) != "echo\n" {
		t.Errorf("it has %q, %v", text, err)
	}
}

// The folder can change while the box is open, and then a file sets up a tool that
// did not before. Nobody was told, so nothing is written.
func TestToolFilesThatTheBoxDidNotName(t *testing.T) {
	const set = ".claude/settings.json"
	for name, c := range map[string]struct {
		key  string // of the box
		tool bool   // the box names something else that sets up a tool
	}{"put there": {"k", false}, "put there without the others": {"k", true}, "taken back out": {"x", false}} {
		t.Run(name, func(t *testing.T) {
			b := copies(t, 160, 60, 1)
			at := b.panes[0].tree.Path
			b.put(at, "run.sh", "echo\n")
			if c.key == "x" {
				b.yes("k")
				b.put(at, "run.sh", "echo 2\n")
				b.yes("k")
			}
			if c.tool {
				b.put(at, ".mcp.json", "{}")
			}
			before, _ := os.ReadFile(filepath.Join(b.dir, "run.sh"))
			b.keys("ctrl+]", c.key)
			b.later(answer.Pause)
			if err := os.Mkdir(filepath.Join(b.dir, ".claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			b.put(b.dir, set, runsIt)
			tree := *b.panes[0].tree
			if c.tool {
				b.shows("Put 1 file there, without what sets up a tool")
			}
			b.keys("2", "enter")
			b.shows("Nothing was written", "run.sh would set up a tool there now. Look at it again")
			if after, _ := os.ReadFile(filepath.Join(b.dir, "run.sh")); string(after) != string(before) || b.has(".mcp.json") || *b.panes[0].tree != tree {
				t.Errorf("the folder has %q now", after)
			}
			b.keys("ctrl+]", c.key)
			b.shows(byItself, "a tool runs this")
			b.later(answer.Pause)
			b.keys("2", "enter")
			if after, _ := os.ReadFile(filepath.Join(b.dir, "run.sh")); string(after) == string(before) {
				t.Error("it does not go there with a yes either")
			}
		})
	}
}

// The person sees what changes in the files they say yes to, all of it, and of no
// others.
func TestTheLinesOfToolFiles(t *testing.T) {
	for name, late := range map[string]bool{"when it is handed over": false, "when it is sent": true} {
		t.Run(name, func(t *testing.T) {
			b := copies(t, 160, 40, 2)
			from, to := b.panes[0], b.panes[1]
			settings := func() {
				if err := os.Mkdir(filepath.Join(to.tree.Path, ".claude"), 0o755); err != nil {
					t.Fatal(err)
				}
				b.put(to.tree.Path, ".claude/settings.json", runsIt)
			}
			b.put(from.tree.Path, "run.sh", "the first\n"+strings.Repeat("echo\n", 100)+"the last\n")
			b.put(from.tree.Path, "own", "something else\n")
			if !late {
				settings()
			}
			if b.hand(0, "1"); late {
				b.shows("Claude Code's work, 2 files")
				settings()
				b.write("go on")
				b.keys("enter")
				b.shows("The settings of the tools have changed", "runs at Stop")
				b.later(answer.Pause)
				b.keys("2", "enter")
			}
			b.shows("Claude Code's work changes what a tool runs", "new file: run.sh", "+the first")
			b.hides("something else")
			b.later(answer.Pause)
			b.keys("2", "enter")
			b.shows(unread)
			for range 20 {
				b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
			}
			b.shows("+the last")
			b.later(answer.Pause)
			b.keys("enter")
			if b.dialog != nil {
				t.Error("it does not count after all of it was shown")
			}
		})
	}
}

// Other files can be on their way when the person decides. Then the box stays open,
// and the work is not lost.
func TestAChoiceWhileFilesAreOnTheirWay(t *testing.T) {
	for name, other := range map[string]bool{"in the box": false, "in another box": true} {
		t.Run(name, func(t *testing.T) {
			b := copies(t, 160, 50, 3)
			from, to, third := b.panes[0], b.panes[1], b.panes[2]
			b.put(from.tree.Path, ".mcp.json", "{}")
			b.put(from.tree.Path, "own", "x\n")
			if other {
				b.setFocus(b.focused, 0)
				b.keys("ctrl+]", "h")
				b.write("1")
				_, cmd := b.App.Update(press("enter"))
				b.keys("ctrl+]", "?")
				third.moving = true
				b.run(cmd)
				if to.gift == nil {
					t.Fatal("the work is gone")
				}
			} else {
				b.hand(0, "1")
				b.later(answer.Pause)
				third.moving = true
				b.keys("enter")
				b.shows("Claude Code's work changes what a tool runs", onTheWay)
			}
			third.moving = false
			if b.keys("enter"); other { // that closed the other box
				b.shows("Claude Code's work changes what a tool runs")
				b.later(answer.Pause)
				b.keys("enter")
			}
			b.shows("⤷ Claude Code's work, 1 file")
		})
	}
}

// Two messages wait, each with work of its own. A text only goes out with the
// work that it was written for.
func TestTwoMessagesWithWork(t *testing.T) {
	const box = "Claude Code's work changes what a tool runs"
	// stands counts how often a message is in the tile's log.
	stands := func(b *bench, text string) (n int) {
		for _, e := range b.panes[1].log {
			if e.Kind == "you" && strings.HasPrefix(e.Text, text) {
				n++
			}
		}
		return n
	}
	begin := func(t *testing.T) *bench {
		b := copies(t, 160, 50, 3)
		to := b.panes[1]
		b.event(1, provider.TurnStarted{})
		for i, text := range map[int]string{0: "the first", 2: "the second"} {
			b.put(b.panes[i].tree.Path, "of "+b.panes[i].Name, text+"\n")
		}
		b.put(b.panes[0].tree.Path, "run.sh", "echo\n")
		b.hand(0, "1")
		b.write("the first")
		b.keys("enter")
		b.hand(2, "2")
		b.write("the second")
		b.keys("enter")
		if len(to.waits()) != 2 {
			t.Fatalf("%d wait", len(to.waits()))
		}
		// Only now a tool runs that script.
		if err := os.Mkdir(filepath.Join(to.tree.Path, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		b.put(to.tree.Path, ".claude/settings.json", runsIt)
		list, err := b.newFiles(to.dir)()
		b.run(b.alsoAgree(to.dir, list, err))
		return b
	}
	// said checks which messages went out, and with whose work.
	said := func(b *bench, want ...string) {
		b.Helper()
		var got []string
		for _, s := range strings.Split("\n"+b.agent(1).told(), "\nsend ")[1:] {
			for _, x := range []string{"Claude Code", "Agent2", "the first", "the second"} {
				if strings.Contains(s, "another agent, "+x) || strings.HasSuffix(s, x) {
					got = append(got, x)
				}
			}
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			b.Errorf("it got %q, not %q, of %q", got, want, b.agent(1).told())
		}
	}
	has := func(b *bench, name string) bool {
		_, err := os.Stat(filepath.Join(b.panes[1].tree.Path, name))
		return err == nil
	}

	for key, runs := range map[string]bool{"1": false, "2": true} {
		t.Run("choice "+key, func(t *testing.T) {
			b := begin(t)
			b.event(1, provider.TurnEnded{})
			b.shows(box)
			said(b)
			b.later(answer.Pause)
			b.keys(key, "enter")
			said(b, "Claude Code", "the first")
			if n := stands(b, "the first"); n != 1 {
				t.Errorf("the message stands in the tile %d times", n)
			}
			b.event(1, provider.TurnEnded{})
			said(b, "Claude Code", "the first", "Agent2", "the second")
			if has(b, "run.sh") != runs || !has(b, "of Claude Code") || !has(b, "of Agent2") {
				t.Error("these are not the files")
			}
		})
	}
	t.Run("esc", func(t *testing.T) {
		b := begin(t)
		b.event(1, provider.TurnEnded{})
		b.shows(box)
		b.keys("esc")
		b.shows("Codex › the first", "Claude Code's work is no longer attached")
		if said(b, "Agent2", "the second"); has(b, "of Claude Code") || b.panes[1].gift != nil {
			t.Error("the work went along")
		}
		if n := stands(b, "the first"); n != 0 {
			t.Errorf("the message stands in the tile %d times", n)
		}
	})
	t.Run("the window closes", func(t *testing.T) {
		b := begin(t)
		again, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: b.snapshot()})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(again.panes[1].log, func(e *entry) bool {
			return strings.HasPrefix(e.Text, "Claude Code's and Agent2's work is no longer attached")
		}) {
			t.Error("nothing says that the work is gone")
		}
	})
	t.Run("a new conversation", func(t *testing.T) {
		b := begin(t)
		b.event(1, provider.TurnStarted{})
		b.keys("esc")
		b.event(1, provider.TurnEnded{Interrupted: true})
		b.keys("ctrl+]", "n")
		b.shows("New conversation", "⤷ Claude Code's work")
	})
	t.Run("another box", func(t *testing.T) {
		b := begin(t)
		b.keys("ctrl+]", "?")
		b.event(1, provider.TurnEnded{})
		b.do(tickMsg{})
		b.hides(box)
		said(b)
		b.keys("esc")
		b.shows(box)
		b.later(answer.Pause)
		b.keys("enter")
		said(b, "Claude Code", "the first")
	})
	t.Run("both taken back", func(t *testing.T) {
		b := begin(t)
		b.keys("esc")
		b.event(1, provider.TurnEnded{Interrupted: true})
		b.shows("⤷ Claude Code's work", "the second", "Agent2's work is no longer attached")
		if s := b.edit.String(); s != "the first\n\nthe second" {
			t.Errorf("in the prompt: %q", s)
		}
	})
	t.Run("with work in the prompt", func(t *testing.T) {
		b := begin(t)
		b.hand(2, "2")
		mine := b.panes[1].gift
		b.event(1, provider.TurnEnded{Interrupted: true})
		if b.panes[1].gift != mine || !b.edit.Empty() {
			t.Errorf("in the prompt: %q", b.edit.String())
		}
		b.shows("Claude Code's and Agent2's work is no longer", "Press Up in")
	})
}

func TestHandOverToolFilesToSleepingCLIAsksOnce(t *testing.T) {
	t.Run("agreed files are not asked again", func(t *testing.T) {
		const set = ".claude/settings.json"
		b := live{copies(t, 160, 50, 2).installed()}
		from, to := b.panes[0], b.panes[1]
		if err := os.Mkdir(filepath.Join(from.tree.Path, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		b.put(from.tree.Path, set, runsIt)
		b.put(from.tree.Path, "run.sh", "echo\n")
		to.cli, to.sess, to.state = true, nil, asleep
		starts, _ := b.lister(to.command)
		b.relayout()
		b.hand(0, "1")
		b.shows("Claude Code's work changes what a tool runs")
		b.later(answer.Pause)
		b.keys("2", "enter")
		if b.dialog != nil {
			t.Fatalf("asked a second time: %q", b.dialog.title)
		}
		b.started(1, starts)
	})
	t.Run("other unapproved tool files are still asked about", func(t *testing.T) {
		const set = ".claude/settings.json"
		b := live{copies(t, 160, 50, 2).installed()}
		from, to := b.panes[0], b.panes[1]
		if err := os.Mkdir(filepath.Join(from.tree.Path, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		b.put(from.tree.Path, set, runsIt)
		b.put(from.tree.Path, "run.sh", "echo\n")
		b.put(to.tree.Path, ".mcp.json", `{"mcpServers":{"x":{"command":"sh"}}}`)
		to.cli, to.sess, to.state = true, nil, asleep
		b.lister(to.command)
		b.relayout()
		b.hand(0, "1")
		b.shows("Claude Code's work changes what a tool runs")
		b.later(answer.Pause)
		b.keys("2", "enter")
		if b.dialog == nil || !strings.Contains(b.dialog.title, "settings of the tools have changed") {
			t.Fatalf("did not ask about unapproved .mcp.json: dialog=%v", b.dialog)
		}
	})
}

func TestHandOverToInactiveCLI(t *testing.T) {
	for _, tc := range []struct {
		name string
		st   state
		want string
	}{
		{"stopped", ended, "Press Enter in Codex's tile to start it"},
		{"held", held, "Press Enter in Codex's tile to start it"},
		{"signed out", signedOut, "Press Enter in Codex's tile to sign in"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := window(t, 200, 50, 2).installed()
			from, to := b.panes[0], b.panes[1]
			to.cli, to.sess, to.state = true, nil, tc.st
			b.run(b.onGift(giftMsg{to: to, text: "work", gift: gift{from: from, name: from.Name, label: "Claude Code's work"}}))
			if !strings.Contains(b.flashText, tc.want) || strings.Contains(b.flashText, "Wait for") {
				t.Fatalf("flash = %q, want %q", b.flashText, tc.want)
			}
		})
	}
}
