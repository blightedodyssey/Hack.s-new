package ui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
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
	b.shows("Took Claude's last changes back out")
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
		return strings.HasPrefix(s, "Claude has 2 changed files that you have not put into your folder: ")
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
	b.shows("Claude has a fresh copy of your folder.")
	if !b.has("new") || b.moving() || b.news(0) != "" {
		t.Errorf("moving: %v, new: %s", b.moving(), b.news(0))
	}
	b.keys("ctrl+]", "x")
	b.shows("There is no change of Claude's that Potluck can take back out.")
	b.keys("esc")

	// The old copy is still in use when there can't be a new one.
	p.state = ready
	b.keys("ctrl+]", "u")
	b.put(p.tree.Path, "more", "x\n")
	b.agree()
	b.shows("Nothing was deleted. See Claude's tile.")
	if b.moving() || b.news(0) != "A more" {
		t.Errorf("moving: %v, new: %s", b.moving(), b.news(0))
	}
}

// A yes is for what was shown, and what is shown has to be true.
func TestUndoSaysWhatItDoes(t *testing.T) {
	b := copies(t, 160, 40, 2)
	claude, chatgpt := b.panes[0], b.panes[1]
	b.put(chatgpt.tree.Path, "new", "x\n")
	b.kept(0, "new")
	b.kept(1, "too")
	b.setFocus(b.focused, 0)
	b.keys("ctrl+]", "x")
	b.shows("Claude's copy still has them.", "ChatGPT's work has some of these changes too. They count as new there")
	b.agree()
	b.shows("Took Claude's last changes back out of", "1 file. Its copy stays as it is.")
	if b.has("new") || !b.has("too") || b.news(0) != "A new" || b.news(1) != "A new" || claude.files != 1 || chatgpt.files != 1 {
		t.Errorf("new for Claude: %s, for ChatGPT: %s", b.news(0), b.news(1))
	}

	b.yes("k")
	b.put(claude.tree.Path, "new", "rewritten\n")
	b.keys("ctrl+]", "x")
	b.shows("Claude's copy no longer has new like this, so that", "version will be gone. If you may want it back, commit it first.")
	b.hides("still has them")
	_ = os.Remove(filepath.Join(b.dir, "new"))
	b.agree()
	b.shows("Your folder did not have these changes any more, so nothing was written.")

	// Something else moves a copy that would be set back too.
	b.yes("k")
	b.setFocus(b.focused, 1)
	b.put(chatgpt.tree.Path, "new", "rewritten\n")
	b.put(chatgpt.tree.Path, "more", "x\n")
	b.yes("k")
	b.shows("Put 1 file into ")
	b.setFocus(b.focused, 0)
	b.keys("ctrl+]", "x")
	b.shows("ChatGPT's work has some of these changes too.")
	chatgpt.moving = true
	b.agree()
	b.shows(onTheWay)
	if !b.has("new") || claude.moving {
		t.Error("it was taken out all the same")
	}
	chatgpt.moving = false

	// The agent goes on while the question is open.
	b.keys("ctrl+]", "x")
	b.shows("Claude's copy still has them.")
	b.put(claude.tree.Path, "new", "rewritten again\n")
	b.agree()
	if s := claude.log[len(claude.log)-1].Text; !strings.Contains(s, `Nothing was written into your folder: the agent has just changed ["new"] in its copy. Look at it again`) {
		t.Errorf("%q", s)
	}
	if !b.has("new") || b.news(0) != "M new" || b.news(1) != "" {
		t.Errorf("new for Claude: %s, for ChatGPT: %s", b.news(0), b.news(1))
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
		b.shows("Take Claude's last changes back out")
	}

	// ChatGPT has not kept anything when Claude's undo is asked for, and so has
	// no part in it. Then the same file is kept for it too.
	b := copies(t, 160, 40, 2)
	b.put(b.panes[1].tree.Path, "new", "x\n")
	b.kept(0, "new")
	b.keys("ctrl+]", "x")
	b.hides("ChatGPT's work")
	asked := b.dialog
	b.dialog = nil
	b.kept(1, "too")
	b.setFocus(b.focused, 0)
	b.dialog = asked
	b.agree()
	b.shows(meanwhile)
	if !b.has("new") || b.panes[0].moving {
		t.Error("the file is gone, and counts as kept for ChatGPT")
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
	claude, chatgpt := b.panes[0], b.panes[1]
	b.put(chatgpt.tree.Path, "new", "x\n")
	b.kept(0, "new")
	b.kept(1, "too")
	b.do(copiesMsg{panes: []*pane{chatgpt}, had: true, err: errors.New("no")})
	if chatgpt.state != held || chatgpt.tree != nil {
		t.Fatalf("%v %v", chatgpt.state, chatgpt.tree)
	}
	b.setFocus(b.focused, 0)
	b.keys("ctrl+]", "x")
	b.shows("ChatGPT's work has some of these changes too.")
	b.later(answer.Pause)
	moving := b.choose(1)
	b.setFocus(b.focused, 1)
	b.keys("enter")
	if b.shows(onTheWay); chatgpt.state != held {
		t.Error("it takes its old copy again while that changes")
	}
	b.run(moving)
	c, err := chatgpt.old.Changes()
	if err != nil || strings.Join(c.Files, "|") != "A new" || b.has("new") || claude.moving || chatgpt.moving {
		t.Errorf("%v count as new, %v", c.Files, err)
	}
	// Its tile must not say that this is in the folder already.
	for _, k := range []string{"k", "x", "u"} {
		b.keys("ctrl+]", k)
		b.shows("ChatGPT has not started yet. Press Enter in its tile first.")
	}
	chatgpt.state = ready
	for _, k := range []string{"k", "x", "u"} {
		b.keys("ctrl+]", k)
		b.shows("ChatGPT works in your folder itself now. What is only in its earlier copy stays there.")
	}
	// It can also be about to get a new copy of the folder.
	chatgpt.state = waiting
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
			b.shows("Claude: Nothing was written.")
			b.keys("enter") // for the CLI, before the box came
			b.shows(tooEarly, "Claude: Nothing was written.")
			b.later(answer.Pause)
			b.keys("enter")
			b.hides("Claude: Nothing was written.")
		} else {
			b.shows("Nothing was written. See Claude's tile.")
		}
	}
	b.put(p.tree.Path, "new", "theirs\n")
	b.yes("k")
	b.shows("because new changed in your folder too, in the same place.", "Two ways to go on.")
	b.keys("esc")

	// A question that is open stays open.
	b.help()
	b.do(undoneMsg{p: p, err: os.ErrPermission})
	b.shows("Keys", "Nothing was written into your folder: permission denied")
	b.keys("esc")

	// What git says before there is a question is in the box that waits for it.
	b.undo(p)
	b.do(lastMsg{d: b.dialog, p: p, err: os.ErrPermission})
	b.shows("Take Claude's last changes back out", "The last changes could not be read: permission denied")
}

// When Potluck was stopped in the middle, the only complete version can be in
// the copy.
func TestAnUndoThatFailed(t *testing.T) {
	const cut, never = "Bring them back with git.", "don't give Claude a fresh copy"
	for cli, says := range map[bool]string{false: "Your folder is not as it was. See Claude's tile.", true: "Claude: Your folder is not as it was."} {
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
		"Putting Claude's changes into your folder failed. ":       keptMsg{p: b.panes[0], err: half, cut: "It was cut off:\ngit restore"},
		"Taking Claude's last changes out of your folder failed. ": undoneMsg{p: b.panes[0], err: half, cut: "It was cut off:\ngit restore"},
	} {
		want := []string{what + "This went wrong in the middle, so your folder is not as it was before: disk gone", "It was cut off:", "git restore"}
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
	stranger.Path, stranger.Branch = "/gone", "potluck/x/goose"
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
		counts         bool // as new
	}{
		{"x", "mine\n", "Taking Claude's last changes out of your folder failed. Nothing was written, because new changed in your folder since then, in the same place.", false},
		{"x", "x\n", "Took Claude's last changes back out of ", true},
		{"k", "mine\n", "Putting Claude's changes into your folder failed. Nothing was written, because new changed in your folder too, in the same place. ", true},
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
		// A copy whose work counts as kept goes away.
		if p.moving || p.tree.Exists() != c.counts {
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
		for _, k := range [][2]string{{"k", "Put Claude's changes into ~/project?"}, {"x", "Take Claude's last changes back out of ~/project?"}} {
			b.keys("ctrl+]", k[0])
			b.shows("PgUp PgDn  ")
			words := strings.FieldsFunc(b.screen(), func(r rune) bool { return strings.ContainsRune(" \n│╭╮╰╯─", r) })
			for _, x := range []string{k[1], "If any part does not fit, nothing is written."} {
				if !strings.Contains(strings.Join(words, " "), x) {
					t.Errorf("%v: %q is cut off:\n%s", size, x, b.screen())
				}
			}
			b.agree()
		}
		if b.has("filea") {
			t.Error("not all is out of the project")
		}
	}
}

// Files that go into a copy with a message wait until others are at their
// place. Both note what the copy counts from.
func TestAMessageWithFilesWaits(t *testing.T) {
	b := copies(t, 120, 40, 2)
	claude, chatgpt := b.panes[0], b.panes[1]
	b.put(claude.tree.Path, "new", "x\n")
	b.keys("ctrl+]", "h")
	b.later(answer.Pause)
	b.keys("enter")
	b.shows("Claude's work, 1 file")
	claude.moving = true
	b.write("Go on")
	b.keys("enter")
	if s := b.agent(1).told(); s != "" || len(chatgpt.queue) != 1 {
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
		if s := b.agent(1).told(); s != "" || len(chatgpt.queue) != 0 || chatgpt.gift == nil || b.edit.String() != "Go on" {
			t.Fatalf("%v: told %q, waiting %d, prompt %q", k, s, len(chatgpt.queue), b.edit.String())
		}
		b.keys("enter")
	}
	claude.moving = false
	b.do(tickMsg{})
	if s := b.agent(1).told(); !strings.Contains(s, "Go on") {
		t.Fatalf("it was not sent after that: %q", s)
	}
	b.shows("Claude's files are in ChatGPT's copy now")
	if _, err := os.Lstat(filepath.Join(chatgpt.tree.Path, "new")); err != nil || chatgpt.moving {
		t.Errorf("%v, moving: %v", err, chatgpt.moving)
	}
	// What it takes back of that counts, once the first work is in the folder.
	if err := os.Remove(filepath.Join(chatgpt.tree.Path, "new")); err != nil {
		t.Fatal(err)
	}
	b.event(1, provider.TurnEnded{})
	b.keys("ctrl+]", "1")
	b.yes("k")
	b.keys("ctrl+]", "2")
	b.put(b.dir, "new", "x\nmine\n")
	b.yes("k")
	b.shows("Nothing was written, because new changed in your")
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
		b.shows("Claude's work, 1 file")
		begun, done := make(chan struct{}), false
		b.putIn = func(at worktree.Tree, c worktree.Work) error {
			close(begun)
			if wrong != nil {
				return wrong
			}
			defer func() { done = true }()
			return at.Give(c)
		}
		b.write("Go on")
		_, cmd := b.App.Update(press("enter"))
		go cmd()
		<-begun
		said := strings.Join(b.Close(), "\n")
		if strings.Contains(said, "ChatGPT did not get your message") != (wrong != nil) || done != (wrong == nil) {
			t.Errorf("%v: done %v, said %q", wrong, done, said)
		}
	}
}

// A tool's own CLI gets files too.
func TestFilesForAToolsOwnCLI(t *testing.T) {
	b := copies(t, 120, 40, 2)
	b.put(b.panes[0].tree.Path, "new", "x\n")
	to := b.panes[1]
	to.cli = true
	b.keys("ctrl+]", "h")
	b.later(answer.Pause)
	_, cmd := b.App.Update(press("enter"))
	if !to.moving {
		t.Error("something else could change what the copy counts from")
	}
	b.run(cmd)
	b.shows("and the files are in ChatGPT's copy")
	if _, err := os.Lstat(filepath.Join(to.tree.Path, "new")); err != nil || to.moving {
		t.Errorf("%v, moving: %v", err, to.moving)
	}
}
