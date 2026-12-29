package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
)

// These tests are about where threads work, and which files they have.

// resume closes the window and opens its session again.
func (b *orchestra) resume(t *testing.T) *orchestra {
	t.Helper()
	b.App.Close()
	s, err := session.Load(b.sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	return orchestraIn(t, 200, 58, s, b.dir)
}

// dialogs answers the question in the middle of the window.
func (b *orchestra) dialogs(shows string, keys ...string) {
	b.Helper()
	b.shows(shows)
	b.later(time.Minute)
	b.keys(keys...)
}

// put puts a thread's work into the person's folder.
func (b *orchestra) put(p *pane, shows string) {
	b.Helper()
	b.goTo(p)
	b.keys("ctrl+]", "k")
	b.dialogs(shows, "2", "enter")
}

// However a thread of an earlier window is started, it works in its copy.
func TestARestoredThreadWorksInItsCopy(t *testing.T) {
	for _, key := range []string{"r", "n", "u", "write"} {
		t.Run(key, func(t *testing.T) {
			b := orchestraFor(t, 200, 58)
			t1 := b.start(b.orch, "a", "haiku")
			put(t, filepath.Join(t1.tree.Path, "new.txt"), "hello\n")
			b.turn(t1, "Wrote it.")
			b = b.resume(t)
			t1 = b.pane("t1")
			b.goTo(t1)
			switch key {
			case "write":
				b.write("Go on")
				b.keys("enter")
			case "u":
				b.keys("ctrl+]", "u")
				// Something new comes up, so nothing is deleted, and it goes on
				// with the copy it has.
				b.shows("1 changed file")
				put(t, filepath.Join(t1.tree.Path, "late.txt"), "late\n")
				b.dialogs("Delete that", "2", "enter")
			default:
				b.keys("ctrl+]", key)
			}
			s, _ := t1.sess.(*puppet)
			if s == nil {
				t.Fatal(b.screen())
			}
			if dir := b.opts[s].Dir; dir != t1.tree.Path {
				t.Errorf("it works in %s, and its copy is %s", dir, t1.tree.Path)
			}
		})
	}
}

// Its work was put into the folder, so its copy is gone after a resume. A
// thread that begins with its files gets them from the folder.
func TestFilesOfACopyThatIsGone(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	t1 := b.start(b.orch, "Write", "haiku")
	put(t, filepath.Join(t1.tree.Path, "new.txt"), "hello\n")
	b.turn(t1, "Wrote it.")
	b.put(t1, "Put 1 file there")
	b = b.resume(t)
	o := b.orch
	b.ready(o)
	b.goTo(o)
	b.write("Go on")
	b.keys("enter")
	b.call(o, "start_threads", `{"threads":[{"title":"Review","task":"Look at it.","model":"haiku","files_from":"t1"}]}`)
	b.answer(o, "y")
	t2 := b.pane("t2")
	b.ready(t2)
	has(t, b.told(t2), "Look at it.")
	if s, err := os.ReadFile(filepath.Join(t2.tree.Path, "new.txt")); string(s) != "hello\n" {
		t.Error(string(s), err)
	}
	b.goTo(t2)
	b.reads("Nothing is left of the copy of t1 “Write”")
}

// When its files can't be read, Enter tries that again and does not begin
// without them.
func TestFilesOfAThreadThatCantBeRead(t *testing.T) {
	b, o, _, _, t2 := both(t)
	put(t, filepath.Join(t2.tree.Path, "new.txt"), "hello\n")
	b.turn(t2, "Wrote it.")
	gone := t2.tree.Path + "-away"
	if err := os.Rename(t2.tree.Path, gone); err != nil {
		t.Fatal(err)
	}
	put(t, t2.tree.Path, "in the way")
	b.call(o, "start_threads", `{"threads":[{"title":"Review","task":"Look.","model":"haiku","files_from":"t2"}]}`)
	b.answer(o, "y")
	t3 := b.pane("t3")
	if t3.state != held {
		t.Fatal(b.stateOf(t3))
	}
	_ = os.Remove(t2.tree.Path)
	if err := os.Rename(gone, t2.tree.Path); err != nil {
		t.Fatal(err)
	}
	b.goTo(t3)
	b.keys("enter")
	b.ready(t3)
	if s, err := os.ReadFile(filepath.Join(t3.tree.Path, "new.txt")); string(s) != "hello\n" {
		t.Error(string(s), err)
	}
}

// A thread goes on from all that another one did, also from what the person has
// deleted in their folder since. It doesn't come back there without being named.
func TestWhatThePersonThrewOut(t *testing.T) {
	b, o, _, _, t2 := both(t)
	put(t, filepath.Join(t2.tree.Path, "good.txt"), "good\n")
	put(t, filepath.Join(t2.tree.Path, "bad.txt"), "bad\n")
	b.turn(t2, "Wrote them.")
	b.put(t2, "Put 2 files there")
	_ = os.Remove(filepath.Join(b.dir, "bad.txt"))
	put(t, filepath.Join(t2.tree.Path, "later.txt"), "later\n")
	b.goTo(o)
	b.call(o, "start_threads", `{"threads":[{"title":"Review","task":"Look.","model":"haiku","files_from":"t2"}]}`)
	b.answer(o, "y")
	t3 := b.pane("t3")
	b.ready(t3)
	names, _ := filepath.Glob(filepath.Join(t3.tree.Path, "*.txt"))
	for i, n := range names {
		names[i] = filepath.Base(n)
	}
	if got := strings.Join(names, " "); got != "bad.txt good.txt later.txt notes.txt" {
		t.Errorf("%q", got)
	}
	b.turn(t3, "It is fine.")
	b.goTo(t3)
	b.keys("ctrl+]", "k")
	b.shows("bad.txt", "later.txt")
	b.hides("good.txt")
}

// One thread corrects another, and the person takes the work of both.
func TestCorrectionsArrive(t *testing.T) {
	b, o, _, _, t2 := both(t)
	put(t, filepath.Join(t2.tree.Path, "notes.txt"), "one\nMISTAKE\n")
	put(t, filepath.Join(t2.tree.Path, "junk.txt"), "junk\n")
	b.turn(t2, "Wrote it.")
	b.call(o, "start_threads", `{"threads":[{"title":"Correct","task":"Look.","model":"haiku","files_from":"t2"}]}`)
	b.answer(o, "y")
	t3 := b.pane("t3")
	b.ready(t3)
	was, err := os.ReadFile(filepath.Join(b.dir, "notes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(t3.tree.Path, "notes.txt"), string(was))
	_ = os.Remove(filepath.Join(t3.tree.Path, "junk.txt"))
	b.turn(t3, "Took it all back.")
	if t3.files != 0 {
		t.Errorf("%d files wait", t3.files)
	}
	b.goTo(t2)
	b.keys("ctrl+]", "k")
	b.shows("t3 “Correct” went on from these files.")
	b.dialogs("Put 2 files there", "2", "enter")
	if t3.files != 2 {
		t.Errorf("%d files wait", t3.files)
	}
	b.put(t3, "Put 2 files there")
	now, _ := os.ReadFile(filepath.Join(b.dir, "notes.txt"))
	if _, err := os.Stat(filepath.Join(b.dir, "junk.txt")); err == nil || string(now) != string(was) {
		t.Errorf("notes.txt is %q, junk.txt is there: %v", now, err == nil)
	}
	if left := b.App.Close(); len(left) != 1 { // how to open it again, and nothing about copies
		t.Errorf("%q", left)
	}
}

// The person's words go before the reports that wait, for every agent.
func TestThePersonGoesFirst(t *testing.T) {
	b, _, claude, t1, _ := both(t)
	b.turn(t1, "The report.")
	b.goTo(claude)
	b.write("Stop that and do this")
	b.keys("enter")
	b.say(claude, provider.TurnEnded{})
	hasNot(t, b.told(claude), "The report.")
	has(t, b.told(claude), "Stop that and do this")
	b.say(claude, provider.TurnEnded{})
	has(t, b.told(claude), "The report.")
}

// Settings from before there were threads go on working.
func TestKeysThatCameLater(t *testing.T) {
	for name, want := range map[string]string{"stop": "halt", "zoom": "threads", "keep": "waiting", "all": "actions", "undo": "tool", "copy": "close", "fresh": "trust", "restart": "colors"} {
		key := map[string]string{"halt": "!", "threads": "l", "waiting": "g", "actions": "space", "tool": "p", "close": "w", "trust": "t", "colors": "c"}[want]
		c := config.Config{}
		c.Keys = map[string]string{name: key}
		keys, err := bindings(c)
		if err != nil || keys[key] != name || keys["alt+"+key] != want {
			t.Errorf("%s = %q: %v, %v", name, key, err, keys)
		}
	}
	c := config.Config{}
	c.Keys = map[string]string{"stop": "x", "zoom": "x"}
	if _, err := bindings(c); err == nil {
		t.Error("two actions on one key")
	}
}

// When not all threads fit, those that need the person show first, then those
// at work, then those in line.
func TestTheBoardShowsWhatMatters(t *testing.T) {
	b := orchestraFor(t, 130, 30)
	o := b.orch
	b.call(o, "start_threads", one("first", "haiku"))
	b.answer(o, "s")
	for range maxThreads - 1 {
		b.call(o, "start_threads", one("more", "haiku"))
	}
	for _, x := range b.workers()[:maxWorking] {
		b.ready(x)
		b.say(x, provider.TurnStarted{})
	}
	b.say(b.pane("t1"), provider.Approval{ID: "1", Question: "Run this?", Subject: "ls"})
	b.goTo(o)
	s := b.screen()
	has(t, s, "t1 first", "t2 more", "t3 more", " more, Alt+L shows all")
	hasNot(t, s, "t12 more")
}
