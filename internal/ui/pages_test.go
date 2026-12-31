package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/page"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// workshop is a window with an agent that leads in a git project, with stand-ins
// for its helpers and for the browser.
func workshop(t *testing.T) (l *led, opened func() string) {
	t.Helper()
	l = &led{bench: copies(t, 200, 60, 1)}
	l.panes[0].tree, l.panes[0].dir = nil, l.dir
	l.opt.Lead = "claude"
	l.appoint()
	l.cfg.Worktrees = false // a page gets a copy also then
	bin, log := os.Getenv("PATH"), filepath.Join(t.TempDir(), "opened")
	for name, text := range map[string]string{"claude": "", "xdg-open": "echo \"$1\" >>" + log + "\n"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	l.opt.Agents[0].Start = func(provider.Options) (provider.Session, error) {
		s := &puppet{id: "helper"}
		l.helpers = append(l.helpers, s)
		return s, nil
	}
	return l, func() string { b, _ := os.ReadFile(log); return strings.TrimSpace(string(b)) }
}

// good is a page that fits the project of copies.
const good = `<!DOCTYPE html><html><head><title>Three rows</title></head><body><main><h1>Three rows</h1>
<section data-from="text:1-3"><h2>All of them</h2><pre data-quote="text:2-3">2
3</pre></section></main></body></html>`

// asksFor starts a page about words in the prompt, and brings its agent up.
func (l *led) asksFor(words string) *pane {
	l.Helper()
	l.write(words)
	l.keys("ctrl+]", "j")
	l.pick("HTML anything")
	l.shows("Make a page?", "One file. It loads nothing")
	l.pickLabel("Make the page")
	p := l.tileOf("t1")
	if p == nil || p.tree == nil || p.tree.Path == l.dir {
		l.Fatalf("it has no copy of its own:\n%s", l.screen())
	}
	l.event(l.index(p), provider.Ready{})
	return p
}

// makes has the agent write its file, and end its turn.
func (l *led) makes(p *pane, text string) {
	l.Helper()
	if text != "" {
		l.put(p.tree.Path, page.File, text)
	}
	l.event(l.index(p), provider.TextDone{ID: "x", Text: "Done."})
	l.event(l.index(p), provider.TurnEnded{})
}

func (l *led) maker() *maker {
	l.Helper()
	m, _ := l.modes.begun[pagesKey].(*maker)
	if m == nil {
		l.Fatal("the mode is not on")
	}
	return m
}

// The whole way: source, form, page, open, change, another version, into the
// project, and out again.
func TestAPageTheWholeWay(t *testing.T) {
	l, opened := workshop(t)
	l.write("./text")
	l.keys("ctrl+]", "j")
	l.pick("HTML anything")
	l.shows("From: text", "Form: Walk.", "Made by: Claude Code", "Rather this form: Map")
	l.pickLabel("Rather this form: Map")
	l.shows("Form: Map.")
	l.pickLabel("Not now")
	if len(l.crew.Tasks()) != 0 || l.modes.on != "" {
		t.Fatal("it began without a yes")
	}
	l.edit.Clear()
	p := l.asksFor("./text")
	got := l.helpers[0].told()
	for _, want := range []string{"you make one HTML page", "Make a page, in the file " + page.File, "It is about text in this project", "a walk:"} {
		if !strings.Contains(got, want) {
			t.Errorf("the agent did not hear %q:\n%s", want, got)
		}
	}
	l.shows("Border-line · HTML anything", "Blocks go in on this side.")

	l.makes(p, good)
	l.shows("Open it? Three rows", "The light is on.", "Walk, made from text")
	l.pickLabel("Open it in your browser")
	m := l.maker()
	if at := m.st.Page.Path(1); opened() != at {
		t.Fatalf("%q was opened, not %q", opened(), at)
	}
	shown, _ := os.ReadFile(m.st.Page.Path(1))
	if !strings.Contains(string(shown), "Content-Security-Policy") || !strings.Contains(string(shown), `sandbox="allow-scripts"`) {
		t.Error("it is not behind the wall")
	}
	if fi, err := os.Stat(m.st.Page.Path(1)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Error("others can read it", err)
	}
	if l.has(page.File) {
		t.Error("the project was changed")
	}

	l.keys("ctrl+]", "j")
	l.pick("Open, change or keep the page")
	l.pick("Say what should be different")
	l.write("larger letters")
	l.keys("enter")
	if got := l.helpers[0].told(); !strings.HasSuffix(got, "larger letters") {
		t.Fatal(got)
	}
	l.makes(p, strings.Replace(good, "All of them", "ALL OF THEM", 1))
	l.shows("Open it? Three rows", "This is version 2. One more is there.")
	l.pickLabel("Go back to another version")
	l.pickLabel("Version 1")
	if b, _ := os.ReadFile(filepath.Join(p.tree.Path, page.File)); m.st.Page.Now != 1 || string(b) != good {
		t.Errorf("version %d counts, and the agent has\n%s", m.st.Page.Now, b)
	}

	// Only its own box puts it into the project.
	l.keys("esc")
	l.setFocus(true, l.index(p))
	l.keys("ctrl+]", "k")
	l.shows("The page goes into your folder from its own box")
	l.keys("ctrl+]", "j")
	l.pick("Open, change or keep the page")
	l.pickLabel("Put it into the project")
	l.shows("three-rows.html")
	l.keys("enter")
	l.shows("Put 1 file there")
	for range 20 {
		l.do(tea.KeyPressMsg{Code: tea.KeyPgDown}) // all of it has to be read
	}
	l.agree()
	if !l.has("three-rows.html") || l.has(page.File) || l.modes.on != "" {
		t.Fatalf("%q\n%s", l.modes.on, l.screen())
	}
	b, _ := os.ReadFile(filepath.Join(l.dir, "three-rows.html"))
	if !strings.Contains(string(b), "Content-Security-Policy") {
		t.Error("it is in the project without its wall")
	}
	l.keys("ctrl+]", "x")
	for range 20 {
		l.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	l.agree()
	if l.has("three-rows.html") {
		t.Error("the undo did not take it out\n", l.screen())
	}
	if len(page.List()) != 1 {
		t.Error("it is not on the shelf")
	}
}

// What is wrong goes back once. After that it is shown, and marked.
func TestAPageThatIsWrong(t *testing.T) {
	l, _ := workshop(t)
	p := l.asksFor("./text")
	bad := strings.Replace(good, "2\n3</pre>", "2\n4</pre>", 1)
	l.makes(p, bad)
	got := l.helpers[0].told()
	if l.dialog != nil || strings.Count(got, "Border-line has looked at the page.") != 1 || !strings.Contains(got, "The quote from text:2-3 is not what is there.") {
		t.Fatalf("%s\n%s", got, l.screen())
	}
	l.makes(p, "")
	l.shows("Open it? Three rows", "This doesn't fit the source. It is marked on the page too:", "The quote from text:2-3 is not what is there.")
	if got := l.helpers[0].told(); strings.Count(got, "Border-line has looked at the page.") != 1 {
		t.Error(got)
	}
	b, _ := os.ReadFile(l.maker().st.Page.Path(1))
	if !strings.Contains(string(b), "<li>The quote from text:2-3 is not what is there.</li>") {
		t.Error("the page doesn't say it")
	}
}

// A page that can't be shown is said to be that, and the last one that worked stays.
func TestAPageThatIsBroken(t *testing.T) {
	l, _ := workshop(t)
	p := l.asksFor("./text")
	l.makes(p, "")
	l.makes(p, "")
	l.shows("There is no page yet", "There is no file "+page.File)
	l.pickLabel("Let it try again")
	l.makes(p, good)
	l.shows("Open it? Three rows")
	l.pickLabel("Say what should be different")
	l.write("add a picture")
	l.keys("enter")
	two := strings.Replace(good, "<h2>", `<img src="more.png"><h2>`, 1)
	l.makes(p, two)
	l.makes(p, two)
	l.shows("Open it? Three rows", "The last try can't be shown, so this is the version before it:", "The page loads more.png.")
	if m := l.maker(); m.st.Page.Now != 1 {
		t.Error(m.st.Page.Now)
	}

	// A link in the place of the page leads nowhere.
	l.pickLabel("Say what should be different")
	l.write("again")
	l.keys("enter")
	at := filepath.Join(p.tree.Path, page.File)
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(l.dir, "text"), at); err != nil {
		t.Fatal(err)
	}
	l.makes(p, "")
	l.makes(p, "")
	l.shows("is no plain file.")
}

// A key on the page is said before it opens, and has to be read.
func TestAPageWithAKey(t *testing.T) {
	l, _ := workshop(t)
	p := l.asksFor("./text")
	l.makes(p, strings.Replace(good, "All of them", "ghp"+"_"+strings.Repeat("a1", 18), 1))
	l.shows("Be careful whom you send this page to:", "Row 2 of the page has what looks like a key for GitHub.")
	i := slices.IndexFunc(l.dialog.items, func(c choice) bool { return c.value == pageOpen })
	if !l.dialog.items[i].read {
		t.Error("it opens unread")
	}
}

// The source changes, and the shelf says so. The page is there after a restart.
func TestAPageOutOfDate(t *testing.T) {
	l, opened := workshop(t)
	p := l.asksFor("./text")
	l.makes(p, good)
	l.maker().free() // as when its window is gone
	n := l.again()
	if m := n.maker(); n.modes.on != pagesKey || m.st.Page.Title != "Three rows" || m.st.Stage != pageReady {
		t.Fatalf("%q %+v", n.modes.on, m.st)
	}
	n.later(1)
	n.shows("Open it? Three rows")
	n.pickLabel("Keep it in my pages")
	n.shows("It is in your pages.")
	if n.modes.on != "" {
		t.Fatal("the mode is still on")
	}
	if _, err := os.Lstat(filepath.Join(p.tree.Path, page.File)); err == nil {
		t.Error("the copy still has the page as new work")
	}
	n.put(n.dir, "text", "1\n2\n")
	n.keys("ctrl+]", "j")
	n.pick("HTML anything")
	n.pickLabel("My pages")
	n.shows("┏━━", "out of date", "Out of date. Walk, made from text")
	n.pick("Three rows")
	n.shows("It is out of date. These have changed since: text")
	n.pickLabel("Open it in your browser")
	if opened() == "" {
		t.Error("it did not open")
	}
	n.keys("ctrl+]", "j")
	n.pick("HTML anything")
	n.pickLabel("My pages")
	n.pick("Three rows")
	n.pickLabel("Make it again")
	n.shows("Make a page?", "From: text", "Form: Walk.")
	n.pickLabel("Not now")
	n.keys("ctrl+]", "j")
	n.pick("HTML anything")
	n.pickLabel("My pages")
	n.pick("Three rows")
	n.pickLabel("Throw it away")
	if len(page.List()) != 0 {
		t.Error("it is still there")
	}
}

// Without a browser, the person gets the file.
func TestNoBrowser(t *testing.T) {
	l, _ := workshop(t)
	p := l.asksFor("./text")
	l.makes(p, good)
	if err := os.Remove(filepath.Join(os.Getenv("PATH"), "xdg-open")); err != nil {
		t.Fatal(err)
	}
	l.pickLabel("Open it in your browser")
	l.shows("The browser did not open", "there is no xdg-open here", "/pages/")
}

// The other sources: words, a conversation, a change, and what the lead suggests.
func TestWhatAPageIsMadeFrom(t *testing.T) {
	l, _ := workshop(t)
	l.says("tell me about the moon")
	l.event(0, provider.TextDone{ID: "x", Text: "It is far away."})
	l.event(0, provider.Call{ID: "c1", Tool: startMode, Args: []byte(`{"mode":"html-anything","job":"the moon as a map","reason":"it is easier to see"}`)})
	l.shows("Make a page?", "From: what the agent that leads wrote", "the moon as a map", "it is easier to see", "Form: Map.")
	l.pickLabel("Not now")
	l.event(0, provider.TurnEnded{})
	l.keys("ctrl+]", "j")
	l.pick("HTML anything")
	l.pickLabel("The conversation with Claude Code")
	l.shows("From: the conversation with Claude Code", "Form: Board.")
	l.pickLabel("Make the page")
	p := l.tileOf("t1")
	l.event(l.index(p), provider.Ready{})
	if got := l.helpers[0].told(); !strings.Contains(got, "The person: tell me about the moon") || !strings.Contains(got, "Claude Code: It is far away.") {
		t.Error(got)
	}
	l.makes(p, `<!DOCTYPE html><title>Moon</title><body><section data-from="notes"><pre data-quote="notes">Claude Code: It is far away.</pre></section>`)
	l.shows("Open it? Moon")
	l.pickLabel("Throw it away")
	l.pickLabel("Throw it away")
	if l.modes.on != "" || len(page.List()) != 0 {
		t.Error("it is still there")
	}

	// A change that waits for a look.
	l.put(p.tree.Path, "text", "1\n2\nthree\n")
	p.files = 1
	l.keys("ctrl+]", "j")
	l.pick("HTML anything")
	l.pickLabel("What " + p.Name + " changed")
	l.shows("Form: Before and after.")
	l.pickLabel("Make the page")
	if task, _ := l.crew.Task(2); !strings.Contains(task.Text, "+three") {
		t.Error(task.Text)
	}
}

// A stop of the person is not a failure, and the page goes on when they say so.
func TestAPageThatWasStopped(t *testing.T) {
	l, _ := workshop(t)
	p := l.asksFor("./text")
	l.setFocus(true, l.index(p))
	l.keys("esc")
	l.event(l.index(p), provider.TurnEnded{Interrupted: true})
	if l.crew.State(1) != crew.Halted || l.dialog != nil {
		t.Fatal(l.crew.State(1))
	}
	l.keys("ctrl+]", "j")
	l.pick("See how far the page is")
	l.shows("The page is being made", "It has stopped, and goes on when you say so.")
	l.pickLabel("Let it go on")
	if l.crew.State(1) != crew.Working {
		t.Error(l.crew.State(1))
	}
	l.makes(p, good)
	l.shows("Open it? Three rows")
}

// Damaged or foreign state never comes up as a page.
func TestAPageThatWasSavedWrong(t *testing.T) {
	l, _ := workshop(t)
	l.asksFor("./text")
	for _, x := range []string{`{`, `{}`, `{"stage":"ready","task":1,"page":{"form":"map","id":"../../x"}}`, `{"stage":"making","task":7,"page":{"form":"map"}}`,
		`{"stage":"ready","task":1,"page":{"form":"map","id":"../../x","versions":[{"n":1}],"now":1}}`, `{"stage":"making","task":1,"into":"../x.html","page":{"form":"map"}}`} {
		m := &maker{a: l.App}
		if err := m.load([]byte(x)); err == nil {
			t.Errorf("%s was taken", x)
		}
	}
}

// The opened folder can be below the top of the git project. The agent writes its
// file in that folder, and that is where names begin.
func TestAPageOfAFolderBelow(t *testing.T) {
	for _, locked := range []bool{false, true} {
		l, _ := workshop(t)
		top := l.dir
		if err := os.Mkdir(filepath.Join(top, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		l.put(top, "sub/text", "1\n2\n3\n")
		for _, args := range []string{"add -A", "-c user.name=x -c user.email=x@localhost commit -qm sub"} {
			cmd := exec.Command("git", strings.Fields(args)...)
			cmd.Dir = top
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		}
		l.dir = filepath.Join(top, "sub")
		l.opt.Agents[0].Locked = locked
		p := l.asksFor("./text")
		if want := filepath.Join(p.tree.Path, "sub"); p.dir != want {
			t.Fatal(p.dir, want)
		}
		if got := l.helpers[0].told(); strings.Contains(got, "Your folder for this is sub.") != locked {
			t.Error(locked, got)
		}
		l.put(p.dir, page.File, good)
		l.makes(p, "")
		l.shows("Open it? Three rows")
		if m := l.maker(); len(m.st.Page.Current().Wrong) != 0 {
			t.Error(m.st.Page.Current().Wrong)
		}
	}
}

// What the agent wrote has no wall, so it never gets into the project as it is.
func TestTheRawPageStaysOut(t *testing.T) {
	l, _ := workshop(t)
	p := l.asksFor("./text")
	l.makes(p, good)
	l.keys("esc")
	l.pauseMode()
	l.setFocus(true, l.index(p))
	for _, key := range []string{"k", "h"} {
		l.keys("ctrl+]", key)
		l.shows("The page goes into your folder from its own box")
	}
	l.endMode(pagesKey)
	if _, err := os.Stat(filepath.Join(p.dir, page.File)); err == nil {
		t.Error("it is still in the copy")
	}
	l.makes(p, good) // written after the end
	l.keys("ctrl+]", "k")
	if _, err := os.Stat(filepath.Join(p.dir, page.File)); err == nil {
		t.Error("it can be put into the project")
	}
}

// Without its agent a page can't be changed, and nothing that was typed is lost.
func TestAPageWithoutItsAgent(t *testing.T) {
	l, _ := workshop(t)
	p := l.asksFor("./text")
	l.makes(p, good)
	l.keys("esc")
	p.tree = nil
	l.maker().box()
	l.pickLabel("Say what should be different")
	l.shows("Its agent is gone. End the mode and make a new page.")
}

// The agent is told whose words it gets.
func TestAPageOfTheLead(t *testing.T) {
	l, _ := workshop(t)
	l.says("make a page")
	l.event(0, provider.Call{ID: "c1", Tool: startMode, Args: []byte(`{"mode":"html-anything","job":"a map of ./text and more"}`)})
	l.shows("The agent that leads said about it: a map of ./text and more")
	l.pickLabel("Make the page")
	l.event(l.index(l.tileOf("t1")), provider.Ready{})
	if got := l.helpers[0].told(); !strings.Contains(got, "The agent that leads said about it:\na map") || strings.Contains(got, "The person said") {
		t.Error(got)
	}
}
