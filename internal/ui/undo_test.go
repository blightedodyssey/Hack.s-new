package ui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/term"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// copies opens n agents in a real git project, each with its own copy.
func copies(t *testing.T, w, h, n int) *bench {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	b := window(t, w, h, n)
	if err := os.Symlink(git, filepath.Join(os.Getenv("PATH"), "git")); err != nil {
		t.Fatal(err)
	}
	b.dir, _ = filepath.EvalSymlinks(b.dir)
	b.put(b.dir, "text", "1\n2\n3\n")
	for _, args := range []string{"init -q", "add -A", "-c user.name=x -c user.email=x@localhost commit -q -m x"} {
		cmd := exec.Command(git, strings.Fields(args)...)
		cmd.Dir = b.dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	for _, p := range b.panes {
		base, err := worktree.Start(b.dir)
		if err != nil {
			t.Fatal(err)
		}
		tr, err := worktree.Planned(b.dir, base, config.DataDir(), b.sess.ID, p.Key).Create()
		if err != nil {
			t.Fatal(err)
		}
		p.tree, p.dir = &tr, tr.Path
	}
	return b
}

func (b *bench) put(dir, name, text string) {
	b.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		b.Fatal(err)
	}
}

// yes asks for something after the leader key, and agrees.
func (b *bench) yes(key string) {
	b.Helper()
	b.keys("ctrl+]", key)
	b.agree()
}

func (b *bench) agree() {
	b.later(answer.Pause)
	b.keys("2", "enter")
}

func (b *bench) has(name string) bool {
	_, err := os.Lstat(filepath.Join(b.dir, name))
	return err == nil
}

// kept lets an agent write a file and puts it into the project.
func (b *bench) kept(i int, name string) {
	b.Helper()
	b.setFocus(b.focused, i)
	b.put(b.panes[i].tree.Path, name, "x\n")
	b.yes("k")
	b.shows("takes that back out.")
	if !b.has(name) {
		b.Fatalf("%s was not put into the project", name)
	}
}

// The line at the bottom ends with the key that takes a keep back. A long path
// must not push that out of a narrow window.
func TestTheKeyIsNotCutOff(t *testing.T) {
	for w, want := range map[int]string{
		84:  "Put 1 file into your folder, not committed. Ctrl+] x takes that back out.",
		200: "Put 1 file into ~/.agentop/first-try, not committed. Ctrl+] x takes that back out.",
	} {
		b := window(t, w, 60, 3)
		root := filepath.Join(os.Getenv("HOME"), ".agentop", "first-try")
		p := b.panes[1]
		b.run(b.moved(p, b.App.kept(keptMsg{p: p, kept: worktree.Kept{Tree: worktree.Tree{Root: root}, Files: 1}}), root))
		b.shows("~/.agentop/first-try") // in the tile
		if row := b.last.Plain(b.lay.hint); strings.TrimSpace(row) != want {
			t.Errorf("%d columns: %q", w, row)
		}
	}
}

// Some of an agent's work can't get into the folder. The box names that and does not say
// that it is there already.
func TestKeepNamesWhatStays(t *testing.T) {
	b := copies(t, 120, 50, 1)
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	git(b.dir, "sparse-checkout", "set", "--no-cone", "/*", "!/text")
	there := b.panes[0].tree.Path
	b.put(there, "new", "x\n")
	if err := errors.Join(os.Remove(filepath.Join(there, "text")), os.Mkdir(filepath.Join(there, "lib"), 0o755)); err != nil {
		t.Fatal(err)
	}
	git(there, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",lib")
	stays := []string{"Claude Code deleted text. Your folder leaves that out (sparse checkout)", "git rm --sparse",
		"Claude Code added the submodule lib. Submodules stay as they are in your folder"}
	b.keys("ctrl+]", "k")
	b.shows(append(stays, "A new", "Put 1 file there")...)
	b.hides("D text")
	b.hides("already in your folder")
	b.agree()
	if !b.has("new") {
		t.Fatal("the rest did not get there")
	}
	b.keys("ctrl+]", "k")
	b.shows(append(stays, "Claude Code changed nothing that can be put into your folder.")...)
	b.hides("already in your folder")
	if got := b.news(0); got != "D text" {
		t.Errorf("new in the copy: %s", got)
	}
	b.keys("esc")
	b.keys("ctrl+]", "u")
	b.shows("This would be deleted for good: 1 changed file and 1 changed submodule.")
}

// A file that the other copy leaves out doesn't keep the rest from it.
func TestHandOverNamesWhatStays(t *testing.T) {
	b := copies(t, 120, 50, 2)
	from, to := b.panes[0].tree.Path, b.panes[1].tree.Path
	cmd := exec.Command("git", "sparse-checkout", "set", "--no-cone", "/*", "!/text")
	cmd.Dir = to
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	b.put(from, "new", "x\n")
	if err := os.Remove(filepath.Join(from, "text")); err != nil {
		t.Fatal(err)
	}
	b.hand(0, "1")
	b.shows("Claude Code's work, 1 file")
	b.write("Go on")
	b.keys("enter")
	if s := b.agent(1).told(); !strings.Contains(s, "- A new\n\nThese changes are already in your folder") ||
		!strings.Contains(s, "a sparse checkout leaves out what it deleted there\n\n- D text") {
		t.Errorf("it heard %q", s)
	}
	if _, err := os.Stat(filepath.Join(to, "new")); err != nil {
		t.Error(err)
	}
}

// news lists what counts as new in an agent's copy.
func (b *bench) news(i int) string {
	b.Helper()
	c, err := b.panes[i].tree.Changes()
	if err != nil {
		b.Fatal(err)
	}
	return strings.Join(c.Files, "|")
}

// git can take a while. When the person closes the box and goes on meanwhile,
// what it read says nothing any more. It would mark work as kept that an undo
// has taken out since then.
func TestAnswersThatComeLate(t *testing.T) {
	b := copies(t, 120, 40, 1)
	p := b.panes[0]
	b.kept(0, "new")
	b.put(p.tree.Path, "other", "x\n")
	var box *dialog
	closed := func(ask func(*pane) tea.Cmd) tea.Msg {
		m := ask(p)()
		box = b.dialog
		b.keys("esc")
		return m
	}
	late := closed(b.keep)
	b.yes("x")
	b.shows("Took Claude Code's last changes back out")
	b.do(late)
	if b.dialog != nil || b.has("new") || b.news(0) != "A new|A other" {
		t.Errorf("new: %s", b.news(0))
	}
	// The same the other way round, and for a fresh copy.
	b.yes("k")
	late = closed(b.undo)
	fresh := closed(b.fresh)
	b.yes("x")
	for _, m := range []tea.Msg{late, fresh} {
		if b.do(m); b.dialog != nil {
			t.Errorf("%T opened a question", m)
		}
	}
	// Were it open all the same, a yes would do nothing.
	b.dialog = box
	b.agree()
	b.shows(meanwhile)
	if end := b.Close(); !slices.ContainsFunc(end, func(s string) bool {
		return strings.HasPrefix(s, "Claude Code has 2 changed files that you have not put into your folder: ")
	}) {
		t.Errorf("%q", end)
	}
}

// While a fresh copy is on its way, what is kept or taken back would be noted
// for the old one, and go with it.
func TestNothingMovesDuringAFreshCopy(t *testing.T) {
	b := copies(t, 120, 40, 2)
	p := b.panes[0]
	b.kept(1, "too")
	b.kept(0, "new")
	b.keys("ctrl+]", "u")
	b.shows("What you kept of its work stays in your folder. Ctrl+] x can't take it out any more.")
	b.later(answer.Pause)
	p.report = term.Status{State: term.Blocked} // a question from its start, which ends with it
	making := b.choose(1)
	if s, _ := p.status(); s != "starting" {
		t.Errorf("on its way it %q", s)
	}
	for i, says := range []string{"the copies are not ready yet.", onTheWay} {
		b.setFocus(b.focused, i)
		for _, k := range []string{"k", "x"} {
			b.flashText = ""
			b.keys("ctrl+]", k)
			b.shows(says)
		}
	}
	b.keys("ctrl+]", "u")
	b.shows(onTheWay)
	b.run(making)
	b.setFocus(b.focused, 0)
	b.shows("Claude Code has a fresh copy of your folder.")
	if !b.has("new") || b.moving() || b.news(0) != "" {
		t.Errorf("moving: %v, new: %s", b.moving(), b.news(0))
	}
	b.keys("ctrl+]", "x")
	b.shows("There is no change of Claude Code's that Border-line can take back out.")
	b.keys("esc")

	// The old copy is still in use when there can't be a new one.
	p.state = ready
	b.keys("ctrl+]", "u")
	b.put(p.tree.Path, "more", "x\n")
	b.agree()
	b.shows("Nothing was deleted. See Claude Code's tile.")
	if b.moving() || b.news(0) != "A more" {
		t.Errorf("moving: %v, new: %s", b.moving(), b.news(0))
	}
}

// A yes is for what was shown, and what is shown has to be true.
func TestUndoSaysWhatItDoes(t *testing.T) {
	b := copies(t, 160, 40, 2)
	claude, codex := b.panes[0], b.panes[1]
	b.put(codex.tree.Path, "new", "x\n")
	b.kept(0, "new")
	b.kept(1, "too")
	b.setFocus(b.focused, 0)
	b.keys("ctrl+]", "x")
	b.shows("Claude Code's copy still has them.", "Codex's work has some of these changes too. They count as new there")
	b.agree()
	b.shows("Took Claude Code's last changes back out of", "1 file. Its copy stays as it is.")
	if b.has("new") || !b.has("too") || b.news(0) != "A new" || b.news(1) != "A new" || claude.files != 1 || codex.files != 1 {
		t.Errorf("new for Claude Code: %s, for Codex: %s", b.news(0), b.news(1))
	}

	b.yes("k")
	b.put(claude.tree.Path, "new", "rewritten\n")
	b.keys("ctrl+]", "x")
	b.shows("Claude Code's copy no longer has new like this, so", "that version will be gone. If you may want it back, commit it first.")
	b.hides("still has them")
	_ = os.Remove(filepath.Join(b.dir, "new"))
	b.agree()
	b.shows("Your folder did not have these changes any more, so nothing was written.")

	// Something else moves a copy that would be set back too.
	b.yes("k")
	b.setFocus(b.focused, 1)
	b.put(codex.tree.Path, "new", "rewritten\n")
	b.put(codex.tree.Path, "more", "x\n")
	b.yes("k")
	b.shows("Put 1 file into ")
	b.setFocus(b.focused, 0)
	b.keys("ctrl+]", "x")
	b.shows("Codex's work has some of these changes too.")
	codex.moving = true
	b.agree()
	b.shows(onTheWay)
	if !b.has("new") || claude.moving {
		t.Error("it was taken out all the same")
	}
	codex.moving = false

	// The agent goes on while the question is open.
	b.keys("ctrl+]", "x")
	b.shows("Claude Code's copy still has them.")
	b.put(claude.tree.Path, "new", "rewritten again\n")
	b.agree()
	if s := claude.log[len(claude.log)-1].Text; !strings.Contains(s, `Nothing was written into your folder: the agent has just changed ["new"] in its copy. Look at it again`) {
		t.Errorf("%q", s)
	}
	if !b.has("new") || b.news(0) != "M new" || b.news(1) != "" {
		t.Errorf("new for Claude Code: %s, for Codex: %s", b.news(0), b.news(1))
	}
}

// What moves for one agent can decide what counts as kept for another. So
// while that goes on nothing else starts, and a question that was open before
// has to be asked again.
func TestOnlyOneMoveAtATime(t *testing.T) {
	for _, first := range []string{"k", "x", "u"} {
		b := copies(t, 160, 40, 2)
		b.put(b.panes[1].tree.Path, "new", "x\n")
		b.kept(0, "new")
		b.kept(1, "too")
		b.put(b.panes[1].tree.Path, "more", "x\n")
		b.keys("ctrl+]", first)
		b.later(answer.Pause)
		moving := b.choose(1)
		b.setFocus(b.focused, 0)
		for _, k := range []string{"k", "x", "u"} {
			b.flashText = ""
			b.keys("ctrl+]", k)
			if b.dialog != nil || b.flashText != onTheWay {
				t.Errorf("%s during %s: %q", k, first, b.flashText)
			}
		}
		b.run(moving)
		b.keys("ctrl+]", "x")
		b.shows("Take Claude Code's last changes out")
	}

	// Codex has not kept anything when Claude Code's undo is asked for, and so
	// has no part in it. Then the same file is kept for it too.
	b := copies(t, 160, 40, 2)
	b.put(b.panes[1].tree.Path, "new", "x\n")
	b.kept(0, "new")
	b.keys("ctrl+]", "x")
	b.hides("Codex's work")
	asked := b.dialog
	b.dialog = nil
	b.kept(1, "too")
	b.setFocus(b.focused, 0)
	b.dialog = asked
	b.agree()
	b.shows(meanwhile)
	if !b.has("new") || b.panes[0].moving {
		t.Error("the file is gone, and counts as kept for Codex")
	}
}

// A session can hold the copy of an agent that this version does not know. It
// has no tile, but its work must not count as kept either.
func TestUndoForACopyWithoutATile(t *testing.T) {
	b := copies(t, 120, 40, 2)
	b.put(b.panes[1].tree.Path, "new", "x\n")
	b.kept(0, "new")
	b.kept(1, "too")
	b.others = []session.Tile{{Provider: "goose", Tree: b.panes[1].tree}}
	b.setFocus(b.focused, 0)
	b.panes = b.panes[:1]
	b.yes("x")
	c, err := b.others[0].Tree.Changes()
	if err != nil || strings.Join(c.Files, "|") != "A new" {
		t.Errorf("%v count as new, %v", c.Files, err)
	}
	if err := b.saver.wait(); err != nil {
		t.Fatal(err)
	}
	if s, err := session.Load(b.sess.ID); err != nil || *s.Tiles[1].Tree != *b.others[0].Tree {
		t.Errorf("%+v, %v", s, err)
	}
}

// The same goes for an agent that has not started, because its copy could not
// be used.
func TestUndoForACopyThatIsNotUsed(t *testing.T) {
	b := copies(t, 160, 40, 2)
	claude, codex := b.panes[0], b.panes[1]
	b.put(codex.tree.Path, "new", "x\n")
	b.kept(0, "new")
	b.kept(1, "too")
	b.do(copiesMsg{panes: []*pane{codex}, had: true, err: errors.New("no")})
	if codex.state != held || codex.tree != nil {
		t.Fatalf("%v %v", codex.state, codex.tree)
	}
	b.setFocus(b.focused, 0)
	b.keys("ctrl+]", "x")
	b.shows("Codex's work has some of these changes too.")
	b.later(answer.Pause)
	moving := b.choose(1)
	b.setFocus(b.focused, 1)
	b.keys("enter")
	if b.shows(onTheWay); codex.state != held {
		t.Error("it takes its old copy again while that changes")
	}
	b.run(moving)
	c, err := codex.old.Changes()
	if err != nil || strings.Join(c.Files, "|") != "A new" || b.has("new") || claude.moving || codex.moving {
		t.Errorf("%v count as new, %v", c.Files, err)
	}
	// Its tile must not say that this is in the folder already.
	for _, k := range []string{"k", "x", "u"} {
		b.keys("ctrl+]", k)
		b.shows("Codex has not started yet. Press Enter in its tile first.")
	}
	codex.state = ready
	for _, k := range []string{"k", "x", "u"} {
		b.keys("ctrl+]", k)
		b.shows("Codex works in your folder itself now. What is only in its earlier copy stays there.")
	}
	// It can also be about to get a new copy of the folder.
	codex.state = waiting
	b.setFocus(b.focused, 0)
	b.keys("ctrl+]", "k")
	b.shows(onTheWay)
}

// The text in a tile can't be seen while the tile shows the agent's own CLI.
func TestWhatWentWrongIsOnTheScreen(t *testing.T) {
	b := copies(t, 160, 40, 1)
	p := b.panes[0]
	b.kept(0, "new")
	b.put(b.dir, "new", "mine\n")
	for _, cli := range []bool{false, true} {
		p.cli = cli
		b.yes("x")
		b.shows("Nothing was written, because new changed in your folder since then, in the same place.", "Otherwise edit the file yourself.")
		if (b.dialog != nil) != cli {
			t.Errorf("own CLI: %v, a box: %v", cli, b.dialog != nil)
		}
		if cli {
			b.shows("Claude Code: Nothing was written.")
			b.keys("enter") // for the CLI, before the box came
			b.shows(tooEarly, "Claude Code: Nothing was written.")
			b.later(answer.Pause)
			b.keys("enter")
			b.hides("Claude Code: Nothing was written.")
		} else {
			b.shows("Nothing was written. See Claude Code's tile.")
		}
	}
	b.put(p.tree.Path, "new", "theirs\n")
	b.yes("k")
	b.shows("because new also changed in your folder, in the same place.", "Two ways to go on.")
	b.keys("esc")

	// A question that is open stays open.
	b.help()
	b.do(undoneMsg{p: p, err: os.ErrPermission})
	b.shows("Keys", "Nothing was written into your folder: permission denied")
	b.keys("esc")

	// What git says before there is a question is in the box that waits for it.
	b.undo(p)
	b.do(lastMsg{d: b.dialog, p: p, err: os.ErrPermission})
	b.shows("Take Claude Code's last changes out", "The last changes could not be read: permission denied")
}

// When Border-line was stopped in the middle, the only complete version can be
// in the copy.
func TestAnUndoThatFailed(t *testing.T) {
	const cut, never = "Bring them back with git.", "don't give Claude Code a fresh copy"
	for cli, says := range map[bool]string{false: "Your folder is not as it was. See Claude Code's tile.", true: "Claude Code: Your folder is not as it was."} {
		b := window(t, 200, 60, 1)
		b.panes[0].cli = cli
		b.do(undoneMsg{p: b.panes[0], err: worktree.Halfway{Err: errors.New("disk gone")}, cut: cut})
		b.shows(says, "your folder is not as it was before: disk gone", cut, never)
		b.hides("Nothing was written")
	}
	// After the window has closed, the command is on a row of its own.
	b := window(t, 200, 60, 1)
	half := worktree.Halfway{Err: errors.New("disk gone")}
	for what, m := range map[string]tea.Msg{
		"Putting Claude Code's changes into your folder failed. ":       keptMsg{p: b.panes[0], err: half, cut: "It was cut off:\ngit restore"},
		"Taking Claude Code's last changes out of your folder failed. ": undoneMsg{p: b.panes[0], err: half, cut: "It was cut off:\ngit restore"},
	} {
		want := []string{what + "This went wrong in the middle, so your folder is not as it was before: disk gone.", "It was cut off:", "git restore"}
		if got := b.settle(m); !slices.Equal(got, want) {
			t.Errorf("%q", got)
		}
	}
	p := b.panes[0]
	p.tree = &worktree.Tree{Root: "/r", Path: "/c"}
	b.undo(p)
	b.do(lastMsg{d: b.dialog, p: p, cut: cut, trees: []worktree.Tree{*p.tree}, last: worktree.Last{Change: worktree.Change{Files: []string{"D x"}}}})
	b.shows(cut, "D x")
}

// An undo first writes down that the work counts as new. When that fails, no
// file moves, and it counts as kept.
func TestUndoNeedsTheSession(t *testing.T) {
	b := copies(t, 120, 40, 1)
	p := b.panes[0]
	b.kept(0, "new")
	kept := *p.tree
	stranger := kept // of an agent that this version does not know
	stranger.Path, stranger.Branch = "/gone", "borderline/x/goose"
	b.others = []session.Tile{{Provider: "goose", Tree: &stranger}}
	if err := b.saver.wait(); err != nil {
		t.Fatal(err)
	}
	sessions := filepath.Join(config.DataDir(), "sessions")
	if err := os.RemoveAll(sessions); err != nil {
		t.Fatal(err)
	}
	b.put(config.DataDir(), "sessions", "not a folder")
	b.yes("x")
	b.shows("Nothing was written into your folder: the session could not be saved")
	if *p.tree != kept || p.moving || !b.has("new") {
		t.Errorf("%+v, moving: %v", *p.tree, p.moving)
	}
	if err := os.Remove(sessions); err != nil {
		t.Fatal(err)
	}
	b.yes("x")
	if p.tree.Base == kept.Base || b.has("new") || *b.others[0].Tree != stranger {
		t.Errorf("%+v", *p.tree)
	}
}

// The window closes before it hears what came of an undo or a keep. What did
// not work is said in the terminal, and is in the tile the next time.
func TestClosingSaysWhatDidNotWork(t *testing.T) {
	for _, c := range []struct {
		key, file, end string
		stays          bool // the copy
	}{
		{"x", "mine\n", "Taking Claude Code's last changes out of your folder failed. Nothing was written, because new changed in your folder since then, in the same place.", true},
		{"x", "x\n", "Took Claude Code's last changes back out of ", true},
		{"k", "mine\n", "Putting Claude Code's changes into your folder failed. Nothing was written, because new also changed in your folder, in the same place. ", true},
		{"k", "x\n", "Put 1 file into ", false},
	} {
		b := copies(t, 120, 40, 1)
		p := b.panes[0]
		b.kept(0, "new")
		b.put(b.dir, "new", c.file)
		if c.key == "k" {
			b.put(p.tree.Path, "new", "theirs\n")
		}
		b.keys("ctrl+]", c.key)
		b.later(answer.Pause)
		b.choose(1)() // the window does not get the result
		end := strings.Join(b.Close(), "\n")
		said := p.log[len(p.log)-1].Text
		// What worked needs no words in the terminal.
		if fails := strings.Contains(c.end, "failed"); fails != strings.Contains(end, c.end) || !strings.Contains(c.end, said[:15]) {
			t.Errorf("%s with %q: %q in the terminal, %q in the tile", c.key, c.file, end, said)
		}
		// A copy whose work counts as kept goes away, unless an undo still needs it.
		if p.moving || p.tree.Exists() != c.stays {
			t.Errorf("%s with %q: the copy is there: %v, moving: %v", c.key, c.file, p.tree.Exists(), p.moving)
		}
	}
}

// A question says all of it, also in a small window: that a list goes on, and
// what the answer means.
func TestQuestionsInASmallWindow(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {60, 20}} {
		b := copies(t, size[0], size[1], 1)
		p := b.panes[0]
		for i := range 40 {
			b.put(p.tree.Path, "file"+string(rune('a'+i%26))+strings.Repeat("x", i/26), "x\n")
		}
		for _, k := range [][2]string{{"k", "Put Claude Code's changes into ~/project?"}, {"x", "Take Claude Code's last changes out of ~/project?"}} {
			b.keys("ctrl+]", k[0])
			b.shows("PgUp PgDn  ")
			words := strings.FieldsFunc(b.screen(), func(r rune) bool { return strings.ContainsRune(" \n│╭╮╰╯─", r) })
			for _, x := range []string{k[1], "If any part does not fit, nothing is written."} {
				if !strings.Contains(strings.Join(words, " "), x) {
					t.Errorf("%v: %q is cut off:\n%s", size, x, b.screen())
				}
			}
			for i := 0; i < 50 && !b.dialog.gate.Seen(); i++ { // a yes counts only then
				b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
			}
			b.agree()
		}
		if b.has("filea") {
			t.Error("not all is out of the project")
		}
	}
}

// Quitting while an undo runs would leave nobody to see that it did not work,
// and would take the copy that it needs to be tried again.
func TestQuitWaitsForARunningUndo(t *testing.T) {
	b := copies(t, 120, 40, 1)
	t.Cleanup(func() { b.Close() })
	b.kept(0, "new")
	b.put(b.dir, "new", "mine\n")
	b.keys("ctrl+]", "x")
	b.later(answer.Pause)
	undo := b.choose(1)

	b.keys("ctrl+]")
	if cmd := b.update(press("q")); cmd != nil {
		b.run(cmd)
	}
	if b.dialog != nil || b.flashText != onTheWay {
		t.Fatalf("Ctrl+] q: a box: %v, said %q", b.dialog != nil, b.flashText)
	}
	b.do(tea.WindowSizeMsg{Width: 31, Height: 13})
	for range 2 {
		if cmd := b.update(press("ctrl+c")); cmd != nil {
			if _, ok := cmd().(tea.QuitMsg); ok {
				t.Fatal("Ctrl+C quit a small window while the undo ran")
			}
		}
		if b.flashText != onTheWay {
			t.Fatalf("Ctrl+C said %q", b.flashText)
		}
	}
	b.do(tea.WindowSizeMsg{Width: 120, Height: 40})

	// It did not work, so the question is about the keep again.
	b.run(undo)
	b.keys("ctrl+]", "q")
	b.shows("Quit now?", "What you kept from Claude Code stays in your folder")
}

// A window can also close without asking, such as with its terminal. The copy
// of an undo that then does not work stays, so it can be tried again.
func TestAnUndoThatFailsWhileClosingCanBeTriedAgain(t *testing.T) {
	b := copies(t, 120, 40, 1)
	p := b.panes[0]
	b.kept(0, "new")
	b.put(b.dir, "new", "mine\n")
	b.keys("ctrl+]", "x")
	b.later(answer.Pause)
	b.choose(1)() // the window does not get the result
	sid := b.sess.ID
	said := strings.Join(b.Close(), "\n")
	if !strings.Contains(said, "was kept, so that you can try the undo again: ") || !p.tree.Exists() {
		t.Fatalf("copy there: %v, said %q", p.tree.Exists(), said)
	}
	b.put(b.dir, "new", "x\n") // the edit that was in the way is gone
	again := reopenBench(t, b, sid)
	t.Cleanup(func() { again.Close() })
	again.yes("x")
	if again.has("new") {
		t.Errorf("the undo did not work when tried again:\n%s", again.screen())
	}
}

// The warning of a full window says nothing about an undo, so it must not count
// as the one of a small window.
func TestShrunkWindowWarnsBeforeQuit(t *testing.T) {
	b := copies(t, 120, 40, 1)
	t.Cleanup(func() { b.Close() })
	b.kept(0, "new")
	b.keys("ctrl+c")
	b.do(tea.WindowSizeMsg{Width: 31, Height: 13})
	cmd := b.update(press("ctrl+c"))
	if cmd == nil {
		t.Fatal("nothing looks at the copies")
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); ok {
		t.Fatal("it quit without a word about the undo")
	}
	b.do(msg)
	if !strings.Contains(b.flashText, "can't take it back out") {
		t.Fatalf("it says %q", b.flashText)
	}
}

// Quit must not count while the warning about the undo is further down.
func TestQuitCountsOnlyWhenTheUndoWarningWasSeen(t *testing.T) {
	b := copies(t, 120, 40, 3)
	t.Cleanup(func() { b.Close() })
	for i := range 3 {
		b.kept(i, fmt.Sprintf("new%d", i))
	}
	b.do(tea.WindowSizeMsg{Width: 32, Height: 14})
	b.keys("ctrl+]")
	b.run(b.update(press("q")))
	b.later(answer.Pause)
	b.keys("down")
	if cmd := b.update(press("enter")); cmd != nil || b.dialog == nil {
		t.Fatalf("Quit counted unread:\n%s", b.screen())
	}
	b.shows("rows more, the", unread[:11])
	for i := 0; i < 20 && !b.dialog.gate.Seen(); i++ {
		b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	b.later(answer.Pause)
	cmd := b.update(press("enter"))
	if cmd == nil || cmd() != (tea.QuitMsg{}) {
		t.Fatalf("Quit does not count after reading:\n%s", b.screen())
	}
}

// The box names every file that goes away, also when a link in the copy still shows one
// with the same text. And a link that would lead back to itself is not put there.
func TestKeepFolderThatBecameALink(t *testing.T) {
	b := copies(t, 120, 40, 1)
	src := filepath.Join(b.panes[0].tree.Path, "src")
	if err := os.Mkdir(src, 0o700); err != nil {
		t.Fatal(err)
	}
	b.put(src, "a", "a\n")
	b.put(src, "b", "b\n")
	b.yes("k")

	if err := os.RemoveAll(src); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(b.dir, "src"), src); err != nil {
		t.Fatal(err)
	}
	b.keys("ctrl+]", "k")
	b.shows("D src/a", "D src/b", "Put 3 files there")
	b.hides("already in your folder")
	b.agree()
	b.shows("leads back to itself")
	for _, name := range []string{"src/a", "src/b"} {
		if !b.has(name) {
			t.Errorf("%s is gone from your folder", name)
		}
	}
}

// The box says when the person's own edit goes into another file, and a yes does
// not hold when that only began after the box was there.
func TestKeepSaysWhereMyEditGoes(t *testing.T) {
	b := copies(t, 120, 60, 1)
	copy := b.panes[0].tree.Path
	long := "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	b.put(copy, "config", long)
	b.yes("k")
	if err := os.Rename(filepath.Join(copy, "config"), filepath.Join(copy, "example")); err != nil {
		t.Fatal(err)
	}

	b.keys("ctrl+]", "k")
	b.hides("you changed")
	b.put(b.dir, "config", long+"mine\n")
	b.agree()
	b.shows("Nothing was written")
	if !b.has("config") || b.has("example") {
		t.Fatal("the yes held for a box that did not say where the edit goes")
	}

	b.keys("ctrl+]", "k")
	b.shows("What you changed in config goes into example.")
	b.agree()
	if b.has("config") || !b.has("example") {
		t.Fatal("it was not kept after a box that says it")
	}

	b.put(b.dir, "example", long+"mine\nmore\n")
	b.keys("ctrl+]", "x")
	b.shows("What you changed in example goes into config.")
}
