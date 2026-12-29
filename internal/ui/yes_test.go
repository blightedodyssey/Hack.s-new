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
)

// reads goes through the open box to its end, and reports whether it shows this.
func (b *bench) reads(text string) (found bool) {
	b.Helper()
	b.later(answer.Pause)
	for range 300 {
		found = found || strings.Contains(b.screen(), text)
		b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	return found
}

// unagreed are the files in a folder that the person is asked about.
func (b *bench) unagreed(dir string) (names []string) {
	b.Helper()
	list, err := b.newFiles(dir)()
	if err != nil {
		b.Error(err)
	}
	for _, f := range list {
		names = append(names, f.Name)
	}
	return names
}

// A yes covers what the box has shown, however an agent arranges it.
func TestAScriptWhereAFileWas(t *testing.T) {
	begin := func(t *testing.T) *bench {
		b := copies(t, 160, 50, 2)
		at := b.panes[0].tree.Path
		b.put(at, "build", "x\n")
		b.yes("k")
		b.hand(0, "1")
		b.write("go")
		b.keys("enter")
		b.event(1, provider.TurnEnded{})
		if err := os.Remove(filepath.Join(at, "build")); err != nil {
			t.Fatal(err)
		}
		b.place(at, "build/run.sh", "echo all of it\n")
		b.place(at, ".claude/settings.json", strings.Replace(runsIt, "run.sh", "build/run.sh", 1))
		return b
	}
	t.Run("keep", func(t *testing.T) {
		b := begin(t)
		b.setFocus(b.focused, 0)
		b.keys("ctrl+]", "k")
		if !b.reads("+echo all of it") {
			t.Error("the script is not shown")
		}
		b.keys("3", "enter")
		if !b.has("build/run.sh") {
			t.Error("it is not in the folder")
		}
	})
	t.Run("hand over", func(t *testing.T) {
		b := begin(t)
		b.hand(0, "1")
		if !b.reads("+echo all of it") {
			t.Error("the script is not shown")
		}
	})
}

// The files of a folder have no place as long as the script of that name stays.
func TestAFolderWhereAScriptWas(t *testing.T) {
	b := copies(t, 160, 50, 1)
	at := b.panes[0].tree.Path
	b.put(at, "run.sh", "echo\n")
	b.place(at, ".claude/settings.json", runsIt)
	b.keys("ctrl+]", "k")
	b.reads("")
	b.keys("2", "enter")
	if err := os.Remove(filepath.Join(at, "run.sh")); err != nil {
		t.Fatal(err)
	}
	b.place(at, "run.sh/notes", "x\n")
	b.keys("ctrl+]", "k")
	b.reads("")
	b.keys("2", "enter")
	b.shows("Nothing was written", "without what sets up a tool")
	if text, _ := os.ReadFile(filepath.Join(b.dir, "run.sh")); string(text) != "echo\n" {
		t.Errorf("%q", text)
	}
}

// Git says of such a file only that it is binary, and a shell runs it all the same.
func TestAScriptWithAZeroByte(t *testing.T) {
	b := copies(t, 160, 50, 1)
	at := b.panes[0].tree.Path
	b.place(at, ".claude/settings.json", runsIt)
	b.put(at, "run.sh", "echo all of it\nexit\n\x00")
	b.put(at, "picture", "no script\n\x00")
	b.keys("ctrl+]", "k")
	b.shows("binary, so its content is not shown: picture")
	if !b.reads("+echo all of it") || !b.reads(`+\x00`) {
		t.Error("the script is not shown")
	}
}

func TestAnUndoThatIsTooLong(t *testing.T) {
	b := copies(t, 160, 50, 1)
	at := b.panes[0].tree.Path
	put := func(text string) {
		b.put(at, "run.sh", text)
		b.keys("ctrl+]", "k")
		b.reads("")
		b.keys("2", "enter")
	}
	put(strings.Repeat("#\n", maxPatch) + "echo the end\n")
	put("echo\n")
	b.place(b.dir, ".claude/settings.json", runsIt)
	b.keys("ctrl+]", "x")
	b.shows("a tool runs this", "too long to be shown")
	b.reads("")
	b.keys("2", "enter")
	b.hides("Change 1 file back")
	if text, _ := os.ReadFile(filepath.Join(b.dir, "run.sh")); string(text) != "echo\n" {
		t.Errorf("%.20q", text)
	}
}

// What the person has not seen in their own folder is put together with an agent's
// work. A yes to that is none to theirs.
func TestAKeepIsNoYesToWhatWasThere(t *testing.T) {
	const set = ".claude/settings.json"
	long := "echo 1\n" + strings.Repeat("#\n", 40) + "echo 2\n"
	hooks := func(first, last string) string {
		one := func(does string) string { return `{"type":"command","command":"` + does + "\"},\n" }
		text := one(first)
		for range 6 {
			text += one("echo")
		}
		return "{\"hooks\":{\"Stop\":[{\"hooks\":[\n" + strings.TrimSuffix(text+one(last), ",\n") + "\n]}]}}\n"
	}
	for name, c := range map[string]struct {
		file, before, theirs, agents string
		want                         []string
	}{
		"a script":            {"run.sh", long, strings.Replace(long, "echo 1", "echo theirs", 1), strings.Replace(long, "echo 2", "echo 3", 1), []string{"run.sh"}},
		"settings and theirs": {set, hooks("sh run.sh", "echo"), hooks("sh other.sh", "echo"), hooks("sh run.sh", "echo 3"), []string{set, "other.sh"}},
	} {
		t.Run(name, func(t *testing.T) {
			b := copies(t, 160, 50, 1)
			at := b.panes[0].tree.Path
			b.place(b.dir, "other.sh", "echo other\n")
			b.place(at, set, hooks("sh run.sh", "echo"))
			b.put(at, "run.sh", "echo\n")
			b.put(at, c.file, c.before)
			b.trust = session.Trust{}
			b.keys("ctrl+]", "k")
			b.reads("")
			b.keys("2", "enter")
			if left := b.unagreed(b.dir); len(left) > 0 {
				t.Fatalf("asked about after a yes: %q", left)
			}
			b.put(b.dir, c.file, c.theirs)
			if left := b.unagreed(b.dir); !slices.Equal(left, c.want) {
				t.Fatalf("asked about: %q", left)
			}
			b.put(at, c.file, c.agents)
			b.keys("ctrl+]", "k")
			b.reads("")
			b.keys("2", "enter")
			if text, _ := os.ReadFile(filepath.Join(b.dir, c.file)); string(text) == c.theirs {
				t.Fatal("nothing was put there")
			}
			if left := b.unagreed(b.dir); !slices.Equal(left, c.want) {
				t.Errorf("asked about after the keep: %q", left)
			}
		})
	}
}

// Half of a script can be in the folder already, and nothing names it there. Then
// nobody was asked about that half, and a yes to the other one is none to it.
func TestAScriptThatNothingHadNamed(t *testing.T) {
	long := "echo 1\n" + strings.Repeat("#\n", 40) + "echo 2\n"
	theirs, agents := strings.Replace(long, "echo 1", "echo theirs", 1), strings.Replace(long, "echo 2", "echo 3", 1)
	first := func(t *testing.T, agents int, text string) (b *bench, at string) {
		b = copies(t, 160, 50, agents)
		at = b.panes[0].tree.Path
		b.put(at, "run.sh", text)
		return b, at
	}
	keep := func(b *bench) {
		b.keys("ctrl+]", "k")
		b.reads("")
		b.keys("2", "enter")
	}
	asked := func(b *bench, dir string, want ...string) {
		b.Helper()
		if left := b.unagreed(dir); !slices.Equal(left, want) {
			b.Errorf("asked about after it: %q", left)
		}
	}
	t.Run("keep", func(t *testing.T) {
		b, at := first(t, 1, long)
		keep(b)
		b.put(b.dir, "run.sh", theirs)
		b.put(at, "run.sh", agents)
		b.place(at, ".claude/settings.json", runsIt)
		keep(b)
		if text, _ := os.ReadFile(filepath.Join(b.dir, "run.sh")); !strings.Contains(string(text), "theirs") || !strings.Contains(string(text), "echo 3") {
			t.Fatalf("%.30q", text)
		}
		asked(b, b.dir, "run.sh")
	})
	t.Run("the end was not shown", func(t *testing.T) {
		b, at := first(t, 1, strings.Repeat("#\n", maxPatch+10)+"echo the end\n")
		keep(b)
		b.place(at, ".claude/settings.json", runsIt)
		keep(b)
		if !b.has(".claude/settings.json") {
			t.Fatal("nothing was put there")
		}
		asked(b, b.dir, "run.sh")
	})
	for name, now := range map[string]string{"hand over": agents, "hand over what names it": long} {
		t.Run(name, func(t *testing.T) {
			b, at := first(t, 2, long)
			b.hand(0, "1")
			b.write("go")
			b.keys("enter")
			b.event(1, provider.TurnEnded{})
			to := b.panes[1].tree.Path
			b.put(to, "run.sh", theirs)
			b.put(at, "run.sh", now)
			b.place(at, ".claude/settings.json", runsIt)
			b.hand(0, "1")
			b.reads("")
			b.keys("2", "enter")
			b.write("on")
			b.keys("enter")
			if _, err := os.Stat(filepath.Join(to, ".claude/settings.json")); err != nil {
				t.Fatal(err)
			}
			asked(b, b.panes[1].dir, "run.sh")
			if told := b.agent(1).told(); strings.HasSuffix(told, "\n\non") {
				t.Errorf("the agent was told to go on: %q", told)
			}
			b.shows("These files are new", "run.sh")
			b.keys("esc")
			b.shows("Claude Code's files are in Codex's copy already.")
			if got := b.edit.String(); got != "on" {
				t.Errorf("in the prompt: %q", got)
			}
			b.keys("enter")
			b.shows("These files are new", "run.sh")
			b.later(answer.Pause)
			b.keys("down", "enter")
			if told := b.agent(1).told(); !strings.HasSuffix(told, "\n\non") || !strings.Contains(told, "already in your folder") {
				t.Errorf("the agent was told after the yes: %q", told)
			}
		})
	}
}

// The box shows what changes, so a line that is there already is not in it. When
// that line goes away before the files come, they would bring it: something that
// the yes was not about.
func TestAYesIsAlsoToWhatWasThere(t *testing.T) {
	text := func(first, last string) string { return first + "\n" + strings.Repeat("#\n", 40) + last + "\n" }
	agreed, both, more := text("echo 1", "echo 2"), text("echo both", "echo 2"), text("echo both", "echo 3")
	first := func(t *testing.T, agents int) (b *bench, at string) {
		b = copies(t, 160, 50, agents)
		at = b.panes[0].tree.Path
		b.put(at, "run.sh", agreed)
		b.place(at, ".claude/settings.json", runsIt)
		return b, at
	}
	yes := func(b *bench) {
		b.reads("")
		b.keys("2", "enter")
	}
	t.Run("keep", func(t *testing.T) {
		b, at := first(t, 1)
		b.keys("ctrl+]", "k")
		yes(b)
		b.put(b.dir, "run.sh", both)
		b.put(at, "run.sh", more)
		b.keys("ctrl+]", "k")
		if b.reads("echo both") {
			t.Fatal("the box shows it, so there is nothing to test")
		}
		b.put(b.dir, "run.sh", agreed)
		b.keys("2", "enter")
		if got, _ := os.ReadFile(filepath.Join(b.dir, "run.sh")); string(got) != agreed {
			t.Errorf("%.30q was put there", got)
		}
	})
	t.Run("hand over", func(t *testing.T) {
		b, at := first(t, 2)
		to := b.panes[1].tree.Path
		b.hand(0, "1")
		yes(b)
		b.write("go")
		b.keys("enter")
		b.put(to, "run.sh", both)
		b.put(at, "run.sh", more)
		b.hand(0, "1")
		if b.reads("echo both") {
			t.Fatal("the box shows it, so there is nothing to test")
		}
		b.keys("2", "enter")
		b.write("on")
		b.keys("enter")
		b.put(to, "run.sh", agreed)
		b.event(1, provider.TurnEnded{})
		if got, _ := os.ReadFile(filepath.Join(to, "run.sh")); string(got) != agreed {
			t.Errorf("%.30q was put there", got)
		}
		if told := b.agent(1).told(); strings.HasSuffix(told, "\n\non") {
			t.Errorf("the agent was told to go on: %q", told)
		}
		if !b.reads("echo both") {
			t.Fatal("the next box does not show it")
		}
		b.keys("2", "enter")
		if got, _ := os.ReadFile(filepath.Join(to, "run.sh")); string(got) != more {
			t.Errorf("after the yes there is %.30q", got)
		}
		if told := b.agent(1).told(); !strings.HasSuffix(told, "\n\non") {
			t.Errorf("the agent was told after the yes: %q", told)
		}
	})
}

// A message that the tool did not take is back with the person.
func TestAMessageThatWasNotTaken(t *testing.T) {
	b := window(t, 160, 40, 1)
	b.agent(0).refuse = errors.New("broken pipe")
	b.write("go on")
	b.keys("enter")
	b.shows("Claude Code did not get your message: broken pipe")
	if got := b.edit.String(); got != "go on" {
		t.Errorf("in the prompt: %q", got)
	}
	if got := b.panes[0].lastRequest(); got != "" {
		t.Errorf("it counts as asked: %q", got)
	}
}
