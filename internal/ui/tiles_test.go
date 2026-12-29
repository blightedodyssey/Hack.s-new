package ui

import (
	"cmp"
	"errors"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// installed makes the tools of the window ones that can be started. Puppets
// play them.
func (b *bench) installed() *bench {
	b.Helper()
	for i := range b.opt.Agents {
		ag := &b.opt.Agents[i]
		ag.Start = func(o provider.Options) (provider.Session, error) {
			return &puppet{id: cmp.Or(o.Resume, ag.Key+"-in-"+filepath.Base(o.Dir))}, nil
		}
		if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), ag.Command), nil, 0o700); err != nil {
			b.Fatal(err)
		}
	}
	return b
}

// pick takes the choice that begins with this from the box that is open.
func (b *bench) pick(label string) {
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

func (b *bench) openTool(tool, place string) {
	b.Helper()
	b.keys("ctrl+]", "p")
	b.pick(tool)
	b.pick(place)
	b.isReady()
}

// wakeTiles starts the agents when a test needs running conversations.
func (b *bench) wakeTiles() {
	for _, p := range b.panes {
		if p.state == asleep {
			b.run(b.use(p))
		}
	}
}

// isReady has the tool of the tile that is in focus say that it can go on.
func (b *bench) isReady() {
	b.Helper()
	if p := b.pane(); p.state == asleep {
		b.run(b.use(p))
	}
	if p := b.pane(); p.sess != nil && p.state == starting {
		b.event(b.focus, provider.Ready{})
	}
}

// names are the tiles in the window, and after a line those put aside.
func (b *bench) names() string {
	var in, out []string
	for _, p := range b.panes {
		in = append(in, p.Name)
	}
	for _, p := range b.aside {
		out = append(out, p.Name)
	}
	return strings.Join(in, ", ") + " | " + strings.Join(out, ", ")
}

func (b *bench) tiles(want string) {
	b.Helper()
	if got := b.names(); got != want {
		b.Errorf("the tiles are %q, not %q", got, want)
	}
}

// A second tile with the same tool is an agent of its own: its copy, its
// branch, its conversation, its place in a hand-over, a keep and an undo, and in
// the session.
func TestTheSameToolTwice(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	b.openTool("Claude Code", "In a new tile")
	b.tiles("Claude Code, Codex, Claude Code 2 | ")
	first, second := b.panes[0], b.panes[2]
	if one, two := b.tileID(first), b.tileID(second); one == two {
		t.Errorf("the desktop's bar takes both for %s", one)
	}
	if b.pane() != second || second.state != ready || second.tag() != "claude-2" || filepath.Base(second.tree.Path) != "claude-2" || !strings.HasSuffix(second.tree.Branch, "/claude-2") {
		t.Fatalf("%v %q %+v", second.state, second.tag(), second.tree)
	}
	b.put(second.tree.Path, "of two", "x\n")
	b.keys("ctrl+]", "h")
	b.shows("Hand Claude Code 2's work to")
	b.pick("Claude Code")
	if first.gift == nil || first.gift.name != "Claude Code 2" {
		t.Fatalf("%+v", first.gift)
	}
	b.write("go on")
	b.keys("enter")
	if s := first.sess.(*puppet).told(); !strings.Contains(s, "Claude Code 2") || !strings.Contains(s, "go on") {
		t.Errorf("it got %q", s)
	}
	first.state = ready
	b.setFocus(true, 2)
	b.kept(2, "also of two")
	if b.news(2) != "" || b.news(0) != "" {
		t.Errorf("after the keep: %q %q", b.news(2), b.news(0))
	}
	b.yes("x")
	if b.has("of two") || b.has("also of two") {
		t.Error("the undo left something there")
	}

	s := b.snapshot()
	again, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: s})
	if err != nil {
		t.Fatal(err)
	}
	c := &bench{T: t, App: again}
	c.tiles("Claude Code, Codex, Claude Code 2 | ")
	if p := c.panes[2]; p.tag() != "claude-2" || *p.tree != *second.tree || p.id != second.sess.ID() {
		t.Errorf("%q %+v %q", p.tag(), p.tree, p.id)
	}

	// The number of a tile in which something was said is not used again.
	b.setFocus(true, 0)
	b.keys("ctrl+]", "w")
	b.pick("Delete that and close it for good")
	b.tiles("Codex, Claude Code 2 | ")
	b.openTool("Claude Code", "In a new tile")
	b.tiles("Codex, Claude Code 2, Claude Code 3 | ")
}

// next is what the next window opens with.
func (b *bench) next() string {
	b.Helper()
	c, err := b.cfg.Chosen()
	if err != nil {
		b.Fatal(err)
	}
	return strings.Join(c.Tiles, " ")
}

// A tool in place of another one takes its place and its width. The other one is
// put aside when something was said in it, and closed when not.
func TestInPlaceOf(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	b.share = []float64{2, 1}
	empty := b.panes[0].tree.Path
	b.openTool("Codex", "In this tile, instead of Claude Code")
	b.tiles("Codex 2, Codex | ")
	if _, err := os.Stat(empty); err == nil {
		t.Error("the copy of the closed tile is still there")
	}
	if b.share[0] != 2 || b.focus != 0 || b.next() != "codex codex" {
		t.Errorf("%v %d %q", b.share, b.focus, b.next())
	}

	b.write("hello")
	b.keys("enter")
	old := b.panes[0]
	was, sess := old.tree.Path, old.sess.(*puppet)
	b.panes[0].queue = []message{{shown: "later", text: "later"}}
	b.keys("ctrl+]", "p")
	b.pick("Claude Code")
	b.shows("Codex 2 is still working. That stops. Codex 2 is put aside")
	b.pick("In this tile, instead of Codex 2")
	b.tiles("Claude Code, Codex | Codex 2")
	if !strings.HasSuffix(sess.told(), "close") || old.sess != nil || len(old.queue) != 0 || !b.edit.Empty() || !slices.Equal(old.unsent, []string{"later"}) {
		t.Errorf("%q %v %q, and %q in the prompt of another", sess.told(), old.queue, old.unsent, b.edit.String())
	}
	if s := b.snapshot(); len(s.Tiles) != 3 || !s.Tiles[2].Aside || s.Tiles[2].Number != 2 || s.Tiles[0].Aside {
		t.Errorf("%+v", s.Tiles)
	}

	// It comes back with its conversation and its copy.
	b.keys("ctrl+]", "p")
	b.shows("Codex 2, as you left it", "You began it with: hello")
	b.pick("Codex 2, as you left it")
	b.pick("In a new tile")
	b.isReady()
	b.tiles("Claude Code, Codex, Codex 2 | ")
	if old.tree.Path != was || old.state != ready || old.sess == nil {
		t.Errorf("%+v %v", old.tree, old.state)
	}
	b.shows("› hello", "The waiting message was not sent. Press Up")
	b.keys("up")
	if b.edit.String() != "later" {
		t.Errorf("Up brings %q", b.edit.String())
	}
}

// What closing a tile for good deletes is said before, and is all that is
// deleted.
func TestClosingForGood(t *testing.T) {
	begin := func() (*bench, *pane) {
		b := copies(t, 200, 50, 2).installed()
		b.put(b.panes[0].tree.Path, "new", "x\n")
		b.keys("ctrl+]", "w")
		b.shows("Close Claude Code's tile?", "deletes this: 1 changed file.", "press Ctrl+] k.")
		return b, b.panes[0]
	}
	exists := func(p *pane) bool { return p.tree.Left() }

	b, p := begin()
	inBar := b.tileID(b.panes[1])
	b.pick("Delete that and close it for good")
	b.tiles("Codex | ")
	if s := b.tileID(b.panes[0]); s != inBar {
		t.Errorf("the desktop's bar takes %s for another tile than %s", s, inBar)
	}
	if exists(p) || b.next() != "codex" {
		t.Errorf("its copy is there: %v. Next: %q", exists(p), b.next())
	}
	b.keys("ctrl+]", "w")
	b.shows("This is the only tile. Ctrl+] p puts another tool in its place.")

	// More came after the question.
	b, p = begin()
	b.put(p.tree.Path, "newer", "x\n")
	b.pick("Delete that and close it for good")
	b.tiles("Codex | Claude Code")
	b.shows("Claude Code is only put aside. Nothing was deleted, because its copy changed after you were asked.")
	if !exists(p) || p.moving {
		t.Errorf("its copy is there: %v, moving: %v", exists(p), p.moving)
	}

	// The window closes before it hears of that.
	b, p = begin()
	b.put(p.tree.Path, "newer", "x\n")
	b.later(answer.Pause)
	var unheard func(tea.Cmd)
	unheard = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		if v := reflect.ValueOf(cmd()); v.Kind() == reflect.Slice {
			for i := range v.Len() {
				unheard(v.Index(i).Interface().(tea.Cmd))
			}
		}
	}
	unheard(b.choose(2))
	if end := strings.Join(b.Close(), "\n"); !strings.Contains(end, "Claude Code is only put aside. Nothing was deleted") || !strings.Contains(end, "resume "+b.sess.ID) || !exists(p) {
		t.Errorf("its copy is there: %v. In the terminal: %q", exists(p), end)
	}

	// Something happened to the copy while the box was open.
	b, p = begin()
	p.tree.Base = "another"
	b.pick("Put it aside")
	b.shows(meanwhile)
	b.tiles("Claude Code, Codex | ")
}

// What was written to a closed tile and not sent is still there, also in the
// session.
func TestClosingKeepsWhatWasNotSent(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	p := b.panes[0]
	b.write("one")
	b.keys("enter") // it works
	b.write("typed and never sent")
	b.keys("enter") // it waits
	b.write("a draft")
	b.keys("ctrl+]", "w")
	b.shows("What you wrote to it and did not send is not lost")
	b.pick("Close it for good")
	b.tiles("Codex | ")
	if s := b.snapshot(); !slices.Equal(s.Tiles[0].Waiting, []string{"typed and never sent"}) || s.Draft != "a draft" {
		t.Errorf("%q, and %q in the prompt", s.Tiles[0].Waiting, s.Draft)
	}
	b.shows("What you wrote to Claude Code was not sent.")

	// One that was on its way comes back later than that.
	b.giveBack(p, "on its way", false)
	if s := b.snapshot(); !slices.Equal(s.Tiles[0].Waiting, []string{"typed and never sent", "on its way"}) {
		t.Errorf("%q", s.Tiles[0].Waiting)
	}
}

// Nor does it get to another agent: the prompt is the one of the next tile then.
func TestAWaitingMessageStaysWithItsTile(t *testing.T) {
	for _, how := range []string{"Put it aside", "Close it for good"} {
		b := copies(t, 200, 50, 2).installed()
		b.write("one")
		b.keys("enter")
		b.write("only for claude")
		b.keys("enter", "ctrl+]", "w")
		b.pick(how)
		if b.pane().Key != "codex" || !b.edit.Empty() {
			t.Errorf("%s: %q is in the prompt of %s", how, b.edit.String(), b.pane().Name)
		}
		b.keys("enter")
		if s := b.pane().sess.(*puppet).told(); s != "" {
			t.Errorf("%s: %s got %q", how, b.pane().Name, s)
		}
		b.keys("up")
		if b.edit.String() != "only for claude" {
			t.Errorf("%s: Up brings %q", how, b.edit.String())
		}
	}
}

// The same for one that comes back when its tile is gone already.
func TestAMessageThatComesBackTooLate(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	p := b.pane()
	b.keys("ctrl+]", "w")
	b.pick("Close it for good")
	b.do(notGivenMsg{p: p, m: message{shown: "only for claude", text: "only for claude"}})
	if b.pane().Key != "codex" || !b.edit.Empty() {
		t.Errorf("%q is in the prompt of %s", b.edit.String(), b.pane().Name)
	}
	b.keys("up")
	if b.edit.String() != "only for claude" {
		t.Errorf("Up brings %q", b.edit.String())
	}
}

// A keep can't be undone once the copy that it came from is gone.
func TestClosingEndsTheUndo(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	b.kept(0, "new")
	b.keys("ctrl+]", "w")
	b.shows("Close Claude Code's tile?", "can't take it out any more")
}

// Work that was handed over stays with a tile when it is put aside and comes
// back with it.
func TestAsideWithWorkOfAnother(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	b.put(b.panes[1].tree.Path, "of codex", "x\n")
	b.setFocus(true, 1)
	b.keys("ctrl+]", "h")
	b.pick("Claude Code")
	b.keys("ctrl+]", "w")
	b.shows("Close Claude Code's tile?")
	b.pick("Put it aside")
	b.openTool("Claude Code, as you left it", "In a new tile")
	b.shows("Codex's work, 1 file")
	if b.pane().gift == nil || b.pane().gift.name != "Codex" {
		t.Fatalf("pending hand-over did not come back with tile: %+v", b.pane().gift)
	}
}

// The bell of a tile rings on until the person was there.
func TestABellBesideAReplacedTile(t *testing.T) {
	b := window(t, 200, 50, 3).installed()
	b.cfg.Worktrees = false
	b.panes[1].bell = true
	b.write("hello")
	b.keys("enter")
	b.openTool("Codex", "In this tile, instead of Claude Code")
	if !b.panes[1].bell || b.focus != 0 {
		t.Errorf("nobody has looked at %s, but its bell is off", b.panes[1].Name)
	}
}

// lingers is a tool that takes until end to end.
type lingers struct {
	*puppet
	end chan bool
}

func (s lingers) Close() { <-s.end }

// In the person's folder itself, a tool in place of another one starts once that
// one has ended.
func TestOneAfterTheOtherInTheFolder(t *testing.T) {
	b := window(t, 200, 50, 2).installed()
	b.cfg.Worktrees = false
	old := b.panes[0]
	end := make(chan bool)
	old.sess = lingers{&puppet{id: "old"}, end}
	cmd := b.show(b.newPane(agents.All[1], 0), old)
	over := make(chan bool)
	go func() { // as Bubble Tea does it
		defer close(over)
		for _, c := range cmd().(tea.BatchMsg) {
			if c == nil {
				continue
			}
			if v := reflect.ValueOf(c()); v.Kind() == reflect.Slice && v.Type() != reflect.TypeFor[tea.BatchMsg]() {
				for i := range v.Len() {
					v.Index(i).Interface().(tea.Cmd)()
				}
			}
		}
	}()
	select {
	case <-over:
		t.Error("the new one did not wait")
	case end <- true:
		<-over
	}
}

// An agent never works in the person's folder without a word, whoever was there
// before and however many tiles there are.
func TestWhereANewToolWorks(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	b.write("hello")
	b.keys("enter", "ctrl+]", "2", "ctrl+]", "w")
	b.pick("Close it for good")
	b.tiles("Claude Code | ")
	b.keys("ctrl+]", "p")
	b.pick("Codex")
	b.shows("With its own copy of your folder as it is now")
	if strings.Contains(b.screen(), "directly in your folder") {
		t.Errorf("the box is wrong:\n%s", b.screen())
	}
	b.pick("In this tile")
	b.run(b.use(b.pane()))
	if p := b.pane(); p.tree == nil || p.sess == nil {
		t.Errorf("%s works in %s", p.Name, p.dir)
	}

	// The next window has one tile too.
	next := func(direct bool) *pane {
		t.Helper()
		c, err := b.cfg.Chosen()
		if err != nil || !slices.Equal(c.Tiles, []string{"codex"}) {
			t.Fatalf("%q %v", c.Tiles, err)
		}
		a, err := New(Options{Dir: b.dir, Agents: b.opt.Agents[1:], Config: c, Theme: b.theme, Direct: direct})
		if err != nil {
			t.Fatal(err)
		}
		n := &bench{T: t, App: a, time: b.time}
		a.clock, a.after = func() time.Time { return n.time }, b.after
		n.do(tea.WindowSizeMsg{Width: 200, Height: 50})
		n.run(a.begin())
		n.run(n.use(n.pane()))
		t.Cleanup(func() { _ = a.saver.wait() })
		return n.pane()
	}
	if p := next(false); p.tree == nil || p.dir == b.dir || p.sess == nil {
		t.Errorf("%s works in %s", p.Name, p.dir)
	}
	if p := next(true); p.tree != nil || p.dir != b.dir || p.sess == nil { // borderline codex
		t.Errorf("%s works in %s", p.Name, p.dir)
	}

	// In place of one that works there, it does too, and the box says so.
	b = window(t, 200, 50, 1)
	b.opt.Agents = append(b.opt.Agents, agents.All[1])
	b.installed().keys("ctrl+]", "p")
	b.pick("Codex")
	b.shows("Codex then works directly")
	b.pick("In this tile")
	b.run(b.use(b.pane()))
	if p := b.pane(); p.tree != nil || p.sess == nil || p.dir != b.dir {
		t.Errorf("%s works in %s", p.Name, p.dir)
	}
}

// The list says of a tile that was put aside how many files it has to keep, also
// in a window that was opened again.
func TestFilesOfATileThatIsAside(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	b.put(b.panes[0].tree.Path, "new", "x\n")
	b.write("hello")
	b.keys("enter")
	b.run(b.count(b.panes[0]))
	b.keys("ctrl+]", "w")
	b.pick("Put it aside")
	a, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: b.snapshot()})
	if err != nil {
		t.Fatal(err)
	}
	n := &bench{T: t, App: a, time: b.time}
	a.clock, a.after = func() time.Time { return n.time }, b.after
	n.do(tea.WindowSizeMsg{Width: 200, Height: 50})
	n.run(a.begin())
	t.Cleanup(func() { _ = a.saver.wait() })
	n.keys("ctrl+]", "p")
	n.shows("Claude Code, as you left it", "1 file not in your folder yet")
	n.keys("esc")
	n.put(b.dir, "new", "x\n") // the person has it now
	n.run(n.recount())
	n.keys("ctrl+]", "p")
	if strings.Contains(n.screen(), "not in your folder") || strings.Contains(n.screen(), "to keep") {
		t.Errorf("it still counts:\n%s", n.screen())
	}
}

// noProject is a window with one tile in a folder that is no git project. git
// itself is there.
func noProject(t *testing.T) *bench {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	b := window(t, 200, 50, 1)
	b.opt.Agents = append(b.opt.Agents, agents.All[1])
	if err := os.Symlink(git, filepath.Join(os.Getenv("PATH"), "git")); err != nil {
		t.Fatal(err)
	}
	return b.installed()
}

// With no copies, a second tool waits for a yes to work in the same folder, and
// never opens the conversation of the other tile.
func TestAnotherToolInTheSameFolder(t *testing.T) {
	b := noProject(t)
	b.openTool("Claude Code", "In a new tile")
	second := b.panes[1]
	if second.state != held || second.sess != nil {
		t.Fatalf("it is %v", second.state)
	}
	b.shows("Not started yet", "This is not a git project")
	b.keys("enter")
	b.agree()
	b.isReady()
	if second.state != ready || second.dir != b.dir {
		t.Errorf("it is %v in %s", second.state, second.dir)
	}

	// Nor does Enter alone start one once it would be the only one there.
	b.openTool("Codex", "In a new tile")
	third := b.pane()
	for range 2 {
		b.setFocus(true, 0)
		b.keys("ctrl+]", "w")
		b.pick("Close it for good")
	}
	b.tiles("Codex | ")
	b.keys("enter")
	b.shows("Let Codex work directly in your folder?", "It would work directly in your folder.")
	if third.sess != nil {
		t.Error("it has started")
	}
	b.agree()
	if third.sess == nil || third.dir != b.dir {
		t.Errorf("it is %v in %s", third.state, third.dir)
	}
}

// One that waits for a yes to the folder can come back in place of the one that
// works there. Then it is the only one, and the box says where it works.
func TestInPlaceOfTheOneInTheFolder(t *testing.T) {
	b := noProject(t)
	b.openTool("Codex", "In a new tile")
	p := b.pane()
	if p.state != held {
		t.Fatalf("it is %v", p.state)
	}
	p.unsent = []string{"for later"}
	b.keys("ctrl+]", "w")
	b.pick("Put it aside")
	b.keys("ctrl+]", "p")
	b.pick("Codex, as you left it")
	b.shows("Codex then works directly in your folder.")
	b.pick("In this tile")
	b.run(b.use(b.pane()))
	if p.sess == nil || !p.saved().Direct {
		t.Errorf("it is %v, %+v", p.state, p.saved())
	}
}

// An agent that was alone at first works in the folder itself. It goes on there,
// whatever is opened beside it, because its tool finds its conversation nowhere
// else. No second one gets there without a question.
func TestGoingOnInTheFolderItself(t *testing.T) {
	b := copies(t, 200, 50, 1)
	b.opt.Agents = append(b.opt.Agents, agents.All[1])
	b.installed()
	first := b.panes[0]
	if err := first.tree.Remove(worktree.Loss{}); err != nil {
		t.Fatal(err)
	}
	first.tree, first.dir, first.id = nil, b.dir, "claude-id"
	b.openTool("Codex", "In a new tile")
	again := func(change func(*session.Session)) *bench {
		t.Helper()
		s := b.snapshot()
		if change != nil {
			change(s)
		}
		a, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: s})
		if err != nil {
			t.Fatal(err)
		}
		c := &bench{T: t, App: a, time: b.time}
		a.clock = func() time.Time { return c.time }
		a.after = b.after
		c.do(tea.WindowSizeMsg{Width: 200, Height: 50})
		c.run(a.begin())
		c.wakeTiles()
		return c
	}
	c := again(nil)
	c.shows("Claude Code works directly in", "the others in copies of it")
	if p, q := c.panes[0], c.panes[1]; p.dir != b.dir || p.sess == nil || p.id != "claude-id" || q.tree == nil || q.sess == nil {
		t.Errorf("%q in %s, %+v", p.id, p.dir, q.tree)
	}

	// The same after it was put aside, but not while another one works there.
	c.keys("ctrl+]", "1", "ctrl+]", "w")
	c.pick("Put it aside")
	c.openTool("Claude Code", "In a new tile") // the choice says it was put aside
	if p := c.pane(); p != c.panes[1] || p.id != "claude-id" || p.dir != b.dir || p.sess == nil {
		t.Errorf("%s: %q in %s", c.names(), p.id, p.dir)
	}

	c = again(func(s *session.Session) { s.Tiles[1].Tree = nil })
	if p, q := c.panes[0], c.panes[1]; p.sess == nil || q.state != held || q.sess != nil {
		t.Errorf("%v %v", p.state, q.state)
	}
	c.shows("Its conversation is in your folder itself")
	c.keys("ctrl+]", "2", "enter")
	c.shows("Let Codex work directly in your folder?")

	// What came from a copy that can't be read has no place in the folder.
	c = again(func(s *session.Session) { s.Tiles[0].Dropped = []string{"The copy is not used."} })
	if p := c.panes[0]; p.tree == nil || p.dir == b.dir {
		t.Errorf("it works in %s", p.dir)
	}
}

// One tile that was opened again works in the person's folder only when it did
// before, or the person said so. Everything else gets a copy.
func TestWhereATileGoesOn(t *testing.T) {
	b := copies(t, 200, 50, 1).installed()
	open := func(x session.Tile, git bool) *pane {
		t.Helper()
		s := session.New(b.dir)
		x.Provider, x.View = "claude", "built-in"
		s.Tiles = []session.Tile{x}
		a, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: s})
		if err != nil {
			t.Fatal(err)
		}
		c := &bench{T: t, App: a, time: b.time}
		a.clock, a.after = func() time.Time { return c.time }, b.after
		c.do(tea.WindowSizeMsg{Width: 200, Height: 50})
		bin := filepath.Join(os.Getenv("PATH"), "git")
		if !git {
			if err := os.Rename(bin, bin+".away"); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = os.Rename(bin+".away", bin) }()
		}
		c.run(a.begin())
		c.wakeTiles()
		t.Cleanup(func() { _ = a.saver.wait() })
		return c.pane()
	}
	for name, c := range map[string]struct {
		tile session.Tile
		copy bool
	}{
		"closed before it had a copy": {session.Tile{Waiting: []string{"later"}}, true},
		"with a copy that is lost":    {session.Tile{Used: true, Dropped: []string{"The copy is not used."}}, true},
		"with a yes":                  {session.Tile{Direct: true}, false},
		"with a conversation there":   {session.Tile{ID: "claude-id"}, false},
	} {
		if p := open(c.tile, true); p.sess == nil || (p.tree != nil) != c.copy || (p.dir != b.dir) != c.copy {
			t.Errorf("%s: it works in %s, with the copy %+v", name, p.dir, p.tree)
		}
		if p := open(c.tile, false); (p.sess != nil) == c.copy || (p.state == held) != c.copy {
			t.Errorf("%s, and no git: it is %v in %s", name, p.state, p.dir)
		}
	}

	// The yes goes into the session.
	p := open(session.Tile{}, false)
	if p.state != held || p.saved().Direct {
		t.Fatalf("%v %+v", p.state, p.saved())
	}
}

// One that can change files without asking works in the person's folder only after
// a yes to that.
func TestAToolThatNeverAsks(t *testing.T) {
	b := copies(t, 200, 50, 1).installed()
	pi, codex := b.opt.Agents[0], agents.All[1]
	pi.Unasked, pi.Asks, codex.Start = true, "never asks before it acts", pi.Start
	if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), codex.Command), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	open := func(o Options) *bench {
		t.Helper()
		o.Dir, o.Theme = b.dir, b.theme
		a, err := New(o)
		if err != nil {
			t.Fatal(err)
		}
		c := &bench{T: t, App: a, time: b.time}
		a.clock, a.after = func() time.Time { return c.time }, b.after
		c.do(tea.WindowSizeMsg{Width: 200, Height: 50})
		c.run(a.begin())
		c.wakeTiles()
		t.Cleanup(func() { _ = a.saver.wait() })
		return c
	}
	named := Options{Agents: []agents.Agent{pi}, Config: b.cfg, Direct: true}
	for _, yes := range []bool{false, true} {
		c := open(named)
		p := c.pane()
		if p.state != held || p.sess != nil {
			t.Fatalf("it is %v without a yes", p.state)
		}
		c.shows("Let Claude Code work directly in your folder?", "Claude Code never asks before it acts.")
		if yes {
			c.pick("Start Claude Code in your folder")
		} else {
			c.pick("Don't start it")
			if p.sess != nil {
				t.Fatal("it starts after a no")
			}
			c.keys("enter")
		}
		if p.sess == nil || (p.dir == b.dir) != yes || p.saved().Direct != yes {
			t.Errorf("yes %v: it works in %s, %+v", yes, p.dir, p.saved())
		}
	}
	// With copies switched off in the settings, that is the yes.
	off := named
	off.Config.Worktrees = false
	if c := open(off); c.pane().sess == nil || c.pane().dir != b.dir {
		t.Errorf("without copies it is %v", c.pane().state)
	}

	// The box about taking the place of another says so too.
	c := open(Options{Agents: []agents.Agent{codex}, Config: b.cfg, Direct: true})
	c.pickPlace(pi, nil, c.pane(), false)
	c.shows("Claude Code then works directly", "It never asks before it acts.")

	// Without a git project the folder goes to one that asks.
	if err := os.RemoveAll(filepath.Join(b.dir, ".git")); err != nil {
		t.Fatal(err)
	}
	c = open(Options{Agents: []agents.Agent{pi}, Config: b.cfg})
	c.shows("Let Claude Code work directly in your folder?", "This is not a git project", "never asks before it acts")
	c = open(Options{Agents: []agents.Agent{pi, codex}, Config: b.cfg})
	if p, q := c.panes[0], c.panes[1]; p.state != held || q.sess == nil {
		t.Errorf("%v %v", p.state, q.state)
	}
	c.shows("Another agent already works in your folder")
}

// One whose copy is lost does not get into the folder in place of another either.
func TestALostCopyInPlaceOf(t *testing.T) {
	b := noProject(t)
	b.write("hello")
	b.keys("enter")
	p := b.newPane(b.opt.Agents[0], 0)
	p.lost, p.unsent, p.state = true, []string{"for later"}, ended
	b.aside = append(b.aside, p)
	b.openTool("Claude Code 2, as you left it", "In this tile, instead of Claude Code")
	if p.state != held || p.sess != nil {
		t.Errorf("it is %v in %s", p.state, p.dir)
	}
}

// The yes in the box counts for the next window too, and one that was never given
// does not.
func TestTheYesToTheFolderIsKept(t *testing.T) {
	b := noProject(t)
	b.panes[0].lost = true // so that there is a question
	b.panes[0].sess, b.panes[0].id, b.panes[0].Start = nil, "", b.opt.Agents[0].Start
	b.run(b.planCopies(b.panes[0]))
	p := b.pane()
	if p.state != held || p.saved().Direct {
		t.Fatalf("%v %+v", p.state, p.saved())
	}
	b.keys("enter")
	b.agree()
	if p.sess == nil || !p.saved().Direct {
		t.Errorf("%v %+v", p.state, p.saved())
	}
}

// When the others have copies, none is started in the folder because git is gone:
// the box has promised a copy.
func TestAPromisedCopy(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	b.keys("ctrl+]", "p")
	b.pick("Codex")
	b.shows("With its own copy of your folder as it is now")
	if err := os.RemoveAll(filepath.Join(b.dir, ".git")); err != nil {
		t.Fatal(err)
	}
	b.pick("In a new tile")
	if p := b.pane(); p.state != held || p.sess != nil || !strings.Contains(p.why, "Other agents here have copies. Now it would work directly") {
		t.Errorf("%s is %v: %s", p.Name, p.state, p.why)
	}
}

// Six tiles are all there is room for. A tool can still take the place of one.
func TestNoMoreTiles(t *testing.T) {
	b := window(t, 200, 60, maxTiles).installed()
	b.cfg.Worktrees = false
	b.openTool("Codex", "Nowhere")
	b.shows("Claude Code ›")
	if len(b.panes) != maxTiles {
		t.Fatal(b.names())
	}
	b.openTool("Codex", "In this tile")
	b.tiles("Codex 2, Codex, Agent2, Agent3, Agent4, Agent5 | ")

	// A session with more is one that somebody edited.
	s := b.snapshot()
	s.Tiles = append(s.Tiles, session.Tile{Provider: "claude", View: "built-in", Number: 1}, session.Tile{Provider: "claude", View: "built-in", Number: -3})
	again, err := New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: s})
	if err != nil {
		t.Fatal(err)
	}
	(&bench{T: t, App: again}).tiles("Codex 2, Codex, Agent2, Agent3, Agent4, Agent5 | Claude Code, Claude Code 2")
	for i := range s.Tiles {
		s.Tiles[i].Aside = true
	}
	if again, err = New(Options{Dir: b.dir, Agents: b.opt.Agents, Config: b.cfg, Theme: b.theme, Session: s}); err != nil || len(again.panes) != 1 {
		t.Errorf("%v %d", err, len(again.panes))
	}
}

// What a tool says about its last conversation here decides which one it goes on
// with. When it can't say, the tile keeps the one it knows of.
func TestTheLastConversation(t *testing.T) {
	for name, c := range map[string]struct {
		had  string
		m    talkMsg
		args string
		says string
	}{
		"found":              {"", talkMsg{id: "ses_7"}, "--session ses_7", ""},
		"a newer one":        {"ses_1", talkMsg{id: "ses_7"}, "--session ses_7", ""},
		"none":               {"ses_1", talkMsg{}, "", "OpenCode has no conversation in this folder any more"},
		"no answer":          {"", talkMsg{err: errors.New("it did not answer")}, "", "OpenCode could not say which conversation was the last one here (it did not answer)"},
		"no answer, but one": {"ses_1", talkMsg{err: errors.New("it did not answer")}, "--session ses_1", ""},
	} {
		b := window(t, 200, 50, 1)
		b.env = nil // not the keys of whoever runs this
		ag, _ := agents.Find("opencode")
		b.insert(b.newPane(ag, 0), 1, 1)
		p := b.panes[1]
		out := filepath.Join(b.dir, "args")
		p.command = filepath.Join(b.dir, "tool")
		if err := os.WriteFile(p.command, []byte("#!/bin/sh\necho \"$*\" > "+out+".new\n/bin/mv "+out+".new "+out+"\nread end\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		p.dir, p.id, p.used, c.m.p, c.m.gen = b.dir, c.had, true, p, p.gen
		b.onTalk(c.m)
		b.do(tickMsg{})
		b.Cleanup(func() { p.tile.Close(0) })
		b.waitFor("\n", func() string { s, _ := os.ReadFile(out); return string(s) })
		if s, _ := os.ReadFile(out); strings.TrimSpace(string(s)) != c.args {
			t.Errorf("%s: started with %q", name, s)
		}
		if c.says != "" {
			b.shows(c.says)
		} else if b.dialog != nil {
			t.Errorf("%s: %s", name, b.screen())
		}
		p.gen++
		if b.onTalk(c.m) != nil {
			t.Errorf("%s: an answer from before the last start counts", name)
		}
	}
}

// Antigravity is told to ask first, whatever its own settings say. Its tile says so,
// and says something else once the person has switched that off.
func TestAToolThatIsToldToAsk(t *testing.T) {
	const told = `--settings {"agentMode":""} --no-server`
	for _, c := range []struct{ own, late bool }{{}, {own: true}, {late: true}} {
		own := c.own
		b := window(t, 200, 50, 1)
		b.env = nil
		ag, _ := agents.Find("antigravity")
		out := filepath.Join(b.dir, "args")
		ownCLIOnly(b.App)
		tool := b.cfg.Tools["antigravity"]
		tool.Command = filepath.Join(b.dir, "tool")
		args, says := told+" --continue", "is told to ask first"
		if own {
			tool.Mode = "own"
			args, says = "--continue", "asks only if its own settings say so"
		}
		b.cfg.Tools["antigravity"] = tool
		if err := os.WriteFile(tool.Command, []byte("#!/bin/sh\necho \"$*\" > "+out+"\nwhile [ ! -e "+b.dir+"/end ]; do /bin/sleep 0.01; done\nexit 2\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		b.insert(b.newPane(ag, 0), 1, 1)
		p := b.panes[1]
		p.dir, p.used = b.dir, true
		b.runCLI(p, nil)
		b.Cleanup(func() { p.tile.Close(0) })
		b.waitFor("\n", func() string { s, _ := os.ReadFile(out); return string(s) })
		if s, _ := os.ReadFile(out); strings.TrimSpace(string(s)) != args {
			t.Errorf("started with %q instead of %q", s, args)
		}
		if p.mode != "" {
			t.Errorf("it has the mode %q", p.mode)
		}
		b.do(tickMsg{})
		b.shows("its own CLI · " + says)
		b.keys("ctrl+]", "p")
		b.shows("Its own CLI. It " + says)
		b.keys("esc")

		// One that is too old, or too new, ends at once.
		if err := os.WriteFile(filepath.Join(b.dir, "end"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		b.waitFor("yes", func() string {
			if p.tile.Exited() {
				return "yes"
			}
			return "no"
		})
		if c.late {
			b.time = b.time.Add(atOnce)
		}
		b.do(tileMsg{p, p.gen, make(chan struct{}, 1)})
		b.shows("The CLI has closed.", "It ended with code 2.")
		if (own || c.late) != (b.dialog == nil) {
			t.Errorf("%+v:\n%s", c, b.screen())
		} else if b.dialog != nil {
			b.shows("Before you go on", "Antigravity ended at once.", told, `mode = "own" under [tools.antigravity]`)
		}
	}
}

// The list says of each tool what it asks, and of one that isn't there how to
// get it.
func TestTheListOfTools(t *testing.T) {
	b := window(t, 120, 50, 1)
	if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), "pi"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	b.keys("ctrl+]", "p")
	b.shows("1 Pi", "It never asks before it acts", "OpenCode, not installed", "Hermes, not installed", "Install Hermes as https://hermes-agent.nousresearch.com/docs says")
	b.pick("Hermes, not installed")
	b.shows("Install Hermes as")
	b.tiles("Claude Code | ")
}

// Before a yes that stops an agent, the person reads whose files are not in
// their folder.
func TestBoxesNameFilesThatAreNotInTheFolder(t *testing.T) {
	b := window(t, 80, 30, 3)
	b.panes[1].files = 1
	b.event(0, provider.Approval{ID: "1", Question: "Run?", Subject: "ls"})
	b.keys("ctrl+]")
	b.write("q")
	b.shows("Quit now?", "Codex has 1 file not in your folder yet.", "stay where they are")
	b.hides("Claude Code has")
	b.hides("are kept")
}

func TestClosingNamesFilesThatAreNotInTheFolder(t *testing.T) {
	b := copies(t, 200, 50, 2).installed()
	b.put(b.panes[0].tree.Path, "new", "x\n")
	b.keys("ctrl+]", "w")
	b.shows("Claude Code has 1 file not in your folder yet.", "stay as they are")
	b.hides("keeps its conversation")
}

// Files that are not in the folder are easy to forget, so quitting asks about
// them also when nothing runs.
func TestQuitAsksAboutFilesThatAreNotInTheFolder(t *testing.T) {
	b := window(t, 80, 30, 3)
	b.panes[1].files = 2
	if b.askQuit() != nil || b.dialog == nil {
		t.Fatal("it quits without a question")
	}
	b.shows("Quit now?", "Codex has 2 files not in your folder yet.", "2 Quit")
	b.hides("Stop and quit")

	b.dialog, b.panes[1].files = nil, 0
	if b.askQuit() == nil || b.dialog != nil {
		t.Errorf("with nothing to lose it asks: %+v", b.dialog)
	}
}

// colorOf is the color that a text on the screen is written in.
func (b *bench) colorOf(text string) color.Color {
	b.Helper()
	for y, row := range strings.Split(b.screen(), "\n") {
		if before, _, ok := strings.Cut(row, text); ok {
			return b.last.At(canvas.Width(before), y).Style.Fg
		}
	}
	b.Fatalf("%q is not on screen:\n%s", text, b.screen())
	return nil
}

func TestTheListOfToolsWarnsAboutToolsThatDoNotAsk(t *testing.T) {
	b := window(t, 80, 30, 2)
	for _, name := range []string{"claude", "codex", "agy", "opencode", "pi", "hermes"} {
		if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), name), nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	b.keys("ctrl+]", "p")
	for _, text := range []string{"never asks before it acts", "asks only before commands"} {
		if b.colorOf(text) != b.theme.Warn {
			t.Errorf("%q does not have the color of a warning", text)
		}
	}
	if b.colorOf("Asks first") == b.theme.Warn {
		t.Error("a tool that asks first is shown as a warning")
	}
}

func TestATilePutAsideStaysInSight(t *testing.T) {
	for _, w := range []int{200, 120, 80} {
		b := window(t, w, 30, 3)
		b.hides("put aside")
		b.putAside(b.panes[1], b.panes[0])
		b.putAside(b.panes[1], b.panes[0])
		b.relayout()
		b.shows("2 put aside · Ctrl+] p")
		b.flash("Something else")
		b.shows("2 put aside · Ctrl+] p")
		b.aside[0].moving = true // it is being closed for good
		b.shows("1 put aside · Ctrl+] p")
	}
	// In a narrow window, the put-aside note never writes over Border-line.
	for _, sz := range [][2]int{{40, 16}, {32, 14}} {
		b := window(t, sz[0], sz[1], 2)
		b.putAside(b.panes[1], b.panes[0])
		b.relayout()
		b.shows("Border-line", "1 put aside")
	}
}

// With a box open, what is typed goes to the box, so the prompt below looks
// asleep.
func TestThePromptSleepsWhileABoxIsOpen(t *testing.T) {
	b := window(t, 120, 40, 3)
	frame := func() (color.Color, color.Color) {
		b.screen()
		r := b.lay.prompt
		return b.last.At(r.X, r.Y).Style.Fg, b.last.At(r.X+2, r.Y+1).Style.Fg
	}
	b.open(&dialog{title: "A box", items: []choice{{label: "Close"}}})
	if edge, name := frame(); edge != b.theme.Edge || name != b.theme.Muted {
		t.Errorf("the prompt is as bright as before: %v %v", edge, name)
	}
	b.keys("esc")
	if edge, _ := frame(); edge != b.pane().look.Accent {
		t.Errorf("the prompt stays asleep: %v", edge)
	}
}

func TestThePromptNamesWhatEnterDoes(t *testing.T) {
	for _, c := range []struct {
		state state
		want  string
	}{
		{signedOut, "Enter signs in to Claude Code"},
		{missing, "Enter looks for Claude Code again"},
		{ended, "Enter starts Claude Code again"},
		{held, "Enter tries again and asks first"},
	} {
		b := window(t, 80, 30, 2)
		p := b.pane()
		p.state = c.state
		r := b.screen()
		rows := strings.Split(r, "\n")
		if got := rows[b.lay.prompt.Y+1]; !strings.Contains(got, c.want) {
			t.Errorf("the prompt says %q, not %q", got, c.want)
		}
	}
}

func TestATileSaysThatItsTurnFailed(t *testing.T) {
	b := window(t, 80, 30, 2)
	b.event(0, provider.TurnStarted{})
	b.event(0, provider.TurnEnded{Err: "stream disconnected"})
	b.shows("had an error")
	b.event(0, provider.TurnStarted{})
	b.hides("had an error")
	b.event(0, provider.TurnEnded{})
	b.hides("had an error")
}

func TestTheListOfKeysShowsThatItGoesOn(t *testing.T) {
	b := window(t, 80, 30, 3)
	b.help()
	b.shows("rows more")
	for range 20 {
		b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
		b.screen()
	}
	b.hides("rows more")
	b.shows("Scroll")

	b = window(t, 200, 80, 3)
	b.help()
	b.hides("rows more")
}
