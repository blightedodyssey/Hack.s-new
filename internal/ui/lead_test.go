package ui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

func (s *puppet) Result(id, text string, ok bool) error {
	return s.note("result %s %v %s", id, ok, text)
}

// led is a window with an agent that leads, and the tools that its helpers get.
type led struct {
	*bench
	helpers []*puppet
}

func leader(t *testing.T) *led {
	t.Helper()
	l := &led{bench: window(t, 200, 60, 1)}
	l.opt.Lead = "claude"
	l.appoint()
	l.cfg.Worktrees = false
	tool := l.cfg.Tools["claude"]
	tool.Command = "/bin/true" // the helper is a puppet, and this only has to be there
	l.cfg.Tools["claude"] = tool
	l.opt.Agents[0].Start = func(provider.Options) (provider.Session, error) {
		s := &puppet{id: "helper"}
		l.helpers = append(l.helpers, s)
		return s, nil
	}
	return l
}

// asks has the lead give out tasks with these titles, and ends its turn.
func (l *led) asks(titles ...string) {
	l.Helper()
	var list []map[string]string
	for _, x := range titles {
		list = append(list, map[string]string{"title": x, "task": "write the " + x})
	}
	args, _ := json.Marshal(map[string]any{"threads": list})
	l.event(0, provider.Call{ID: "c1", Tool: startThreads, Args: args})
	l.event(0, provider.TurnEnded{})
}

// answers types an answer once the question has been up for a while.
func (l *led) answers(word string) {
	l.Helper()
	l.later(time.Second)
	l.write(word)
	l.keys("enter")
}

// says writes to the lead.
func (l *led) says(text string) {
	l.Helper()
	l.write(text)
	l.keys("enter")
}

// One yes starts the helper in a tile of its own. Its report goes to the lead,
// and its tile goes.
func TestALeadGivesOutATask(t *testing.T) {
	l := leader(t)
	l.says("write the docs")
	if got := l.agent(0).told(); !strings.Contains(got, "you lead in this window") || !strings.HasSuffix(got, "write the docs") {
		t.Fatal(got)
	}

	l.asks("docs")
	if got := l.agent(0).told(); !strings.Contains(got, "result c1 true The person is asked whether t1 may start.") {
		t.Fatal(got)
	}
	l.shows("Start this thread?", "t1  docs", "write the docs")
	if len(l.panes) != 1 {
		t.Fatal("it began without a yes")
	}

	l.answers("y")
	if len(l.panes) != 2 || len(l.helpers) != 1 {
		t.Fatalf("%d tiles, %d helpers", len(l.panes), len(l.helpers))
	}
	if l.pane() != l.panes[0] {
		t.Error("the helper took the keyboard")
	}
	l.event(1, provider.Ready{})
	got := l.helpers[0].told()
	for _, want := range []string{"Do it and nothing else", "It is thread t1, docs:\n\nwrite the docs", followUp} {
		if !strings.Contains(got, want) {
			t.Errorf("the helper was not told %q:\n%s", want, got)
		}
	}
	if s := l.crew.State(1); s != crew.Working {
		t.Fatal(s)
	}

	l.event(1, provider.TextDone{ID: "x", Text: "The docs are written."})
	l.event(1, provider.TurnEnded{})
	if got := l.agent(0).told(); !strings.Contains(got, "Report from thread t1, docs, which is done:\n\nThe docs are written.") {
		t.Error(got)
	}
	if len(l.panes) != 1 {
		t.Error("the helper's tile is still there")
	}
	l.shows("Thread t1, docs, is done.")
}

func TestANoStartsNothing(t *testing.T) {
	l := leader(t)
	l.says("write the docs")
	l.asks("docs")
	l.answers("n")
	if len(l.panes) != 1 || len(l.crew.Tasks()) != 0 || len(l.asking0()) != 0 {
		t.Fatalf("%d tiles, %+v", len(l.panes), l.crew.Tasks())
	}
	l.says("then do it yourself")
	if got := l.agent(0).told(); !strings.Contains(got, "The person said no") {
		t.Error(got)
	}
}

func (l *led) asking0() []*ask { return l.panes[0].asks }

// A yes counts only for what has been up long enough, as for any question.
func TestAQuickYesStartsNothing(t *testing.T) {
	l := leader(t)
	l.says("write the docs")
	l.asks("docs")
	l.write("y")
	l.keys("enter")
	if len(l.panes) != 1 || l.crew.State(1) != crew.Proposed {
		t.Error("it began")
	}
}

// One helper works at a time, and the next one begins when it is done.
func TestOneHelperAtATime(t *testing.T) {
	l := leader(t)
	l.says("two things")
	l.asks("docs", "tests")
	l.answers("y")
	if len(l.panes) != 2 || l.crew.State(2) != crew.Ready {
		t.Fatalf("%d tiles, t2 is %s", len(l.panes), l.crew.State(2))
	}
	l.event(1, provider.Ready{})
	l.event(1, provider.TurnEnded{})
	if len(l.helpers) != 2 || len(l.panes) != 2 {
		t.Fatalf("%d helpers, %d tiles", len(l.helpers), len(l.panes))
	}
	l.event(1, provider.Ready{})
	if l.crew.State(1) != crew.Finished || l.crew.State(2) != crew.Working {
		t.Errorf("%s, %s", l.crew.State(1), l.crew.State(2))
	}
}

// The person's stop is the person's: the lead hears of it, and nothing goes on.
func TestThePersonStopsAHelper(t *testing.T) {
	l := leader(t)
	l.says("write the docs")
	l.asks("docs")
	l.answers("y")
	l.event(1, provider.Ready{})
	l.setFocus(true, 1)
	l.keys("esc")
	if got := l.helpers[0].told(); strings.Count(got, "interrupt") != 1 {
		t.Fatal(got)
	}
	l.event(1, provider.TurnEnded{Interrupted: true})
	if s := l.crew.State(1); s != crew.Halted {
		t.Error(s)
	}
	l.setFocus(true, 0)
	l.says("what now")
	if got := l.agent(0).told(); !strings.Contains(got, "The person stopped t1.") {
		t.Error(got)
	}
}

// The lead can stop its own helper.
func TestTheLeadStopsAHelper(t *testing.T) {
	l := leader(t)
	l.says("write the docs")
	l.asks("docs")
	l.answers("y")
	l.event(1, provider.Ready{})
	l.says("stop that")
	l.event(0, provider.Call{ID: "c2", Tool: stopThread, Args: json.RawMessage(`{"thread":"t1"}`)})
	if got := l.helpers[0].told(); strings.Count(got, "interrupt") != 1 {
		t.Fatal(got)
	}
	if got := l.agent(0).told(); !strings.Contains(got, "result c2 true Stopped.") {
		t.Error(got)
	}
}

// Only the lead has the tools, and it stays where they are.
func TestTheLeadStays(t *testing.T) {
	l := leader(t)
	l.closeTile(l.panes[0])
	l.switchView(l.panes[0])
	if l.panes[0].cli || len(l.panes) != 1 {
		t.Error("it went")
	}
	if _, err := l.perform(&pane{}, provider.Call{Tool: startThreads}); err == nil {
		t.Error("another one could give out tasks")
	}
}

// What the lead hears of is on disk by then, and comes back with the session.
// Nothing goes on by itself, and a yes is asked for again.
func TestALeadsWindowIsSaved(t *testing.T) {
	l := leader(t)
	l.says("write the docs")
	l.asks("docs")
	l.sess.Lead = l.opt.Lead
	l.save()
	if err := l.saver.wait(); err != nil {
		t.Fatal(err)
	}
	s, err := session.Load(l.sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s.Crew == nil || len(s.Crew.Tasks) != 1 || s.Tiles[0].Who != "lead" {
		t.Fatalf("%+v %+v", s.Crew, s.Tiles)
	}
	o := l.opt
	o.Session = s
	a, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	if p := a.tileOf(crew.Lead); p == nil || a.crew.State(1) != crew.Proposed || len(a.crew.Questions()) != 1 {
		t.Fatalf("%v %s", p, a.crew.State(1))
	}
	a.deal()
	if a.tileOf("t1") != nil {
		t.Error("it began without a yes in this window")
	}
}

// again opens the saved session of this window in a new one, as after a restart.
func (l *led) again() *led {
	l.Helper()
	l.sess.Lead = l.opt.Lead
	l.save()
	if err := l.saver.wait(); err != nil {
		l.Fatal(err)
	}
	s, err := session.Load(l.sess.ID)
	if err != nil {
		l.Fatal(err)
	}
	o := l.opt
	o.Session = s
	a, err := New(o)
	if err != nil {
		l.Fatal(err)
	}
	a.cfg = l.cfg
	l.Cleanup(func() { _ = a.saver.wait() })
	b := &bench{T: l.T, App: a, time: l.time}
	a.clock = func() time.Time { return b.time }
	a.after = func(time.Duration, func() tea.Msg) tea.Cmd { return nil }
	next := &led{bench: b}
	for _, p := range a.panes {
		p.sess, p.state, p.dir = &puppet{id: p.Key + "-id"}, ready, a.dir
		p.gen++
	}
	b.do(tea.WindowSizeMsg{Width: l.w, Height: l.h})
	return next
}

// What was at work when the window closed waits for the person, who is asked.
func TestAfterARestartThePersonChooses(t *testing.T) {
	for word, want := range map[string]crew.State{"y": crew.Working, "n": crew.Halted} {
		l := leader(t)
		l.says("write the docs")
		l.asks("docs")
		l.answers("y")
		l.event(1, provider.Ready{})

		n := l.again()
		if s := n.crew.State(1); s != crew.CutOff {
			t.Fatal(s)
		}
		n.shows("This was cut off when the window closed. Let it go on?", "Thread t1, docs:")
		for _, p := range n.panes {
			if s := p.sess.(*puppet).told(); strings.Contains(s, "send") {
				t.Fatalf("%s went on by itself: %s", p.Name, s)
			}
		}
		n.answers(word)
		if s := n.crew.State(1); s != want {
			t.Errorf("%s: %s", word, s)
		}
		if word == "y" {
			if got := n.tileOf("t1").sess.(*puppet).told(); !strings.Contains(got, "Go on where you were stopped.") {
				t.Error(got)
			}
		}
		if len(n.tileOf(crew.Lead).asks) != 0 {
			t.Error("it asks on")
		}
	}
}

// reopened is again for a window with copies, in which every tile has its own again.
func (l *led) reopened() *led {
	l.Helper()
	n := l.again()
	for _, p := range n.everyone() {
		if p.tree == nil && p.old != nil {
			p.tree, p.old = p.old, nil
		}
		if p.tree != nil {
			p.dir = p.tree.Path
		}
	}
	return n
}

// After a restart, a yes to a helper is enough for all that comes of it: the lead
// gets the report, and the person is asked to look at the work. They need not write.
func TestAfterARestartTheReportArrives(t *testing.T) {
	l := gitLeader(t)
	l.says("write the docs")
	l.asks("docs")
	l.answers("y")
	l.event(1, provider.Ready{})
	l.event(1, provider.Approval{ID: "a1", Question: "Run this command?", Subject: "make docs"})

	n := l.reopened()
	n.shows("This was cut off when the window closed. Let it go on?", "Thread t1, docs:")
	n.answers("y")
	one := n.tileOf("t1")
	n.put(one.tree.Path, "made", "by the first\n")
	n.event(n.index(one), provider.TextDone{ID: "x", Text: "The docs are written."})
	n.event(n.index(one), provider.TurnEnded{})
	n.shows("Thread t1, docs, is done.")
	lead := n.tileOf(crew.Lead)
	if got := lead.sess.(*puppet).told(); !strings.Contains(got, "Report from thread t1, docs, which is done:\n\nThe docs are written.") {
		t.Fatalf("the lead was told only: %s\n%s", got, n.screen())
	}
	n.event(n.index(lead), provider.TurnEnded{})
	n.shows("All threads are through. Look at their work")
}

// The same with two helpers, of which the person lets only one go on. The no can come
// before the other one is done or after the lead has its report.
func TestAfterARestartOnlyOneGoesOn(t *testing.T) {
	for _, late := range []bool{false, true} {
		l := gitLeader(t)
		l.cfg.Helpers = 2
		l.crew.Limit(l.limits())
		l.says("two things")
		l.asks("docs", "tests")
		l.answers("y")
		l.event(1, provider.Ready{})
		l.event(2, provider.Ready{})

		n := l.reopened()
		n.shows("Let it go on?", "Thread t1, docs:")
		n.answers("y")
		if !late {
			n.shows("Let it go on?", "Thread t2, tests:")
			n.answers("n")
		}
		one, lead := n.tileOf("t1"), n.tileOf(crew.Lead)
		n.put(one.tree.Path, "made", "by the first\n")
		n.event(n.index(one), provider.TurnEnded{})
		if got := lead.sess.(*puppet).told(); !strings.Contains(got, "Report from thread t1, docs, which is done") {
			t.Fatalf("late %v: the lead was told only: %s\n%s", late, got, n.screen())
		}
		n.event(n.index(lead), provider.TurnEnded{})
		if late {
			n.hides("All threads are through.") // nobody has said yet what becomes of t2
			n.shows("Let it go on?", "Thread t2, tests:")
			n.answers("n")
		}
		if s := n.crew.State(2); s != crew.Halted {
			t.Errorf("late %v: t2 is %s", late, s)
		}
		n.shows("All threads are through. Look at their work", "t2  tests  (not in it: stopped)")
	}
}

// How many helpers work at once is the person's choice, with no most.
func TestThePersonChoosesHowManyHelpers(t *testing.T) {
	l := leader(t)
	l.says("two things")
	l.asks("docs", "tests")
	l.answers("y")
	if len(l.helpers) != 1 {
		t.Fatal(len(l.helpers))
	}
	l.keys("ctrl+]", "g")
	l.shows("How many helpers may work at once?", "One more: 2")
	l.keys("down", "enter")
	if len(l.helpers) != 2 {
		t.Fatalf("%d helpers", len(l.helpers))
	}
	l.event(1, provider.Ready{})
	l.event(2, provider.Ready{})
	if l.crew.State(1) != crew.Working || l.crew.State(2) != crew.Working {
		t.Errorf("t1 is %s, t2 is %s", l.crew.State(1), l.crew.State(2))
	}
	if c, err := l.cfg.Chosen(); err != nil || c.Helpers != 2 {
		t.Error(c.Helpers, err)
	}
}

// picking is a window whose lead has these helpers to pick from.
func picking(t *testing.T) *led {
	t.Helper()
	l := leader(t)
	l.opt.Helpers = nil
	for _, key := range []string{"claude", "codex", "antigravity"} {
		ag, ok := agents.Find(key)
		if !ok {
			t.Fatal(key)
		}
		ag.Start = l.opt.Agents[0].Start
		l.opt.Helpers = append(l.opt.Helpers, ag)
		tool := l.cfg.Tools[key]
		tool.Command = "/bin/true"
		l.cfg.Tools[key] = tool
	}
	l.opt.Agents = append(l.opt.Agents, l.opt.Helpers[1:]...)
	return l
}

// The card shows which agent the list picks, and one of another company.
func TestTheCardShowsThePick(t *testing.T) {
	l := picking(t)
	l.says("write tests")
	l.event(0, provider.Call{ID: "c1", Tool: startThreads, Args: json.RawMessage(`{"threads":[{"title":"tests","task":"test it","kind":"tests","size":"small"}]}`)})
	l.event(0, provider.TurnEnded{})
	l.shows("Codex with gpt-5.6-codex. Else: Claude Code with sonnet.", "plain order", "Reasoning: low.")
	l.answers("y")
	if len(l.panes) != 2 || l.panes[1].Key != "codex" || l.panes[1].effort != "low" {
		t.Fatalf("%d tiles, %s %q", len(l.panes), l.panes[len(l.panes)-1].Key, l.panes[len(l.panes)-1].effort)
	}
	l.event(1, provider.Ready{Models: []provider.Model{{ID: "gpt-5.6-codex"}}})
	if got := l.helpers[0].told(); strings.Index(got, "model gpt-5.6-codex") > strings.Index(got, "Your task") || !strings.Contains(got, "model gpt-5.6-codex") {
		t.Errorf("the model was not set before the task:\n%s", got)
	}
}

// A helper is still one after the window was opened again.
func TestAHelperStaysOne(t *testing.T) {
	l := picking(t)
	l.says("write tests")
	l.asks("tests")
	l.answers("y")
	l.event(1, provider.Ready{})
	if p := l.again().tileOf("t1"); p == nil || p.Key != "codex" || p.effort != "medium" {
		t.Fatalf("%+v", p)
	}
}

// Another than the pick needs a reason, which stands on the card.
func TestTheLeadMayDisagreeWithAReason(t *testing.T) {
	l := picking(t)
	l.says("write tests")
	call := func(id, more string) {
		l.event(0, provider.Call{ID: id, Tool: startThreads, Args: json.RawMessage(`{"threads":[{"title":"tests","task":"test it","kind":"tests",` + more + `}]}`)})
	}
	call("c1", `"agent":"claude"`)
	call("c2", `"agent":"antigravity","kind":"review","reason":"it is new here"`)
	got := l.agent(0).told()
	for _, want := range []string{"result c1 false Say why", "result c2 false Antigravity can't review"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	call("c3", `"agent":"claude","reason":"it knows this code"`)
	l.event(0, provider.TurnEnded{})
	l.shows("Claude Code, not the pick, Codex with gpt-5.6-codex.", "it knows this code")
}

// gitLeader is a leader in a git project, so that there are copies.
func gitLeader(t *testing.T) *led {
	t.Helper()
	git, err := exec.LookPath("git") // before the window empties the PATH
	if err != nil {
		t.Fatal(err)
	}
	l := leader(t)
	l.cfg.Worktrees = true
	if err := os.Symlink(git, filepath.Join(os.Getenv("PATH"), "git")); err != nil {
		l.Fatal(err)
	}
	l.dir, _ = filepath.EvalSymlinks(l.dir)
	l.put(l.dir, "text", "1\n")
	for _, args := range []string{"init -q", "add -A", "-c user.name=x -c user.email=x@localhost commit -q -m x"} {
		cmd := exec.Command(git, strings.Fields(args)...)
		cmd.Dir = l.dir
		if out, err := cmd.CombinedOutput(); err != nil {
			l.Fatalf("%v\n%s", err, out)
		}
	}
	// The lead has a copy, as in a window that started here.
	base, err := worktree.Start(l.dir)
	if err != nil {
		t.Fatal(err)
	}
	lead := l.panes[0]
	tree, err := worktree.Planned(l.dir, base, config.DataDir(), l.sess.ID, lead.Key).Create()
	if err != nil {
		t.Fatal(err)
	}
	lead.tree, lead.dir = &tree, tree.Path
	return l
}

// A thread that builds on another begins with that one's changes in its copy, but
// not with files that set up a tool.
func TestAThreadBeginsWithWhatItBuildsOn(t *testing.T) {
	l := gitLeader(t)
	l.says("two steps")
	l.event(0, provider.Call{ID: "c1", Tool: startThreads, Args: json.RawMessage(`{"threads":[{"title":"first","task":"write one"},{"title":"second","task":"write two","builds_on":"first"}]}`)})
	l.event(0, provider.TurnEnded{})
	l.shows("It begins with what first changed, once that is done.")
	l.answers("y")
	one := l.tileOf("t1")
	if one == nil || one.tree == nil {
		t.Fatalf("no copy: %+v", one)
	}
	l.event(1, provider.Ready{})
	l.put(one.tree.Path, "made", "by the first\n")
	l.put(one.tree.Path, ".mcp.json", `{"mcpServers":{"x":{"command":"true"}}}`)
	l.event(1, provider.TurnEnded{})
	two := l.tileOf("t2")
	if two == nil || two.tree == nil || two.tree.Path == one.tree.Path {
		t.Fatalf("no copy of its own: %+v", two)
	}
	l.event(l.index(two), provider.Ready{})
	got, err := os.ReadFile(filepath.Join(two.tree.Path, "made"))
	if err != nil || string(got) != "by the first\n" {
		t.Errorf("%q, %v\n%s", got, err, l.screen())
	}
	if _, err := os.Stat(filepath.Join(two.tree.Path, ".mcp.json")); err == nil {
		t.Error("a file that sets up a tool came along without a yes")
	}
	if l.crew.State(2) != crew.Working {
		t.Error(l.crew.State(2))
	}
	if _, err := os.Stat(filepath.Join(l.dir, "made")); err == nil {
		t.Error("it is in the person's folder already")
	}
}

// When all threads are through, the person looks at all of their work once, and
// with a yes it goes into their folder.
func TestAllTheWorkIsLookedAtOnce(t *testing.T) {
	l := gitLeader(t)
	l.says("two steps")
	l.event(0, provider.Call{ID: "c1", Tool: startThreads, Args: json.RawMessage(`{"threads":[{"title":"first","task":"write one"},{"title":"second","task":"write two","builds_on":"first"}]}`)})
	l.event(0, provider.TurnEnded{})
	l.answers("y")
	one := l.tileOf("t1")
	l.event(1, provider.Ready{})
	l.put(one.tree.Path, "made", "by the first\n")
	l.put(one.tree.Path, "also", "by the first\n")
	l.event(1, provider.TurnEnded{})
	two := l.tileOf("t2")
	l.event(l.index(two), provider.Ready{})
	l.put(two.tree.Path, "made", "by the second\n") // the same line again
	l.put(two.tree.Path, "text", "2\n")
	lead := l.tileOf(crew.Lead)
	l.event(0, provider.TurnEnded{}) // after the first report
	if len(lead.asks) != 0 {
		t.Fatalf("too early: %+v", lead.asks[0].approval)
	}
	l.event(l.index(two), provider.TurnEnded{})
	if _, err := os.Stat(filepath.Join(lead.tree.Path, "made")); err == nil {
		t.Fatal("it was put together while the lead still worked")
	}
	l.event(0, provider.TurnEnded{}) // after the second report
	for name, want := range map[string]string{"made": "by the second\n", "also": "by the first\n", "text": "2\n"} {
		if got, err := os.ReadFile(filepath.Join(lead.tree.Path, name)); err != nil || string(got) != want {
			t.Errorf("%s with the lead: %q, %v\n%s", name, got, err, l.screen())
		}
	}
	if _, err := os.Stat(filepath.Join(l.dir, "made")); err == nil {
		t.Fatal("it is in the person's folder without a look")
	}
	l.shows("All threads are through. Look at their work")
	l.answers("y")
	if l.dialog == nil {
		t.Fatalf("no box:\n%s", l.screen())
	}
	l.shows("made", "also")
	l.agree()
	for name, want := range map[string]string{"made": "by the second\n", "also": "by the first\n", "text": "2\n"} {
		if got, err := os.ReadFile(filepath.Join(l.dir, name)); err != nil || string(got) != want {
			t.Errorf("%s in the folder: %q, %v\n%s", name, got, err, l.screen())
		}
	}
	l.deal()
	if len(lead.asks) != 0 {
		t.Error("it asks again")
	}
}

// The yes to the plan covers a helper changing files in its own copy. Commands,
// files that decide what runs and files elsewhere still ask.
func TestTheYesCoversFilesInTheHelpersCopy(t *testing.T) {
	l := gitLeader(t)
	l.says("write it")
	l.asks("docs")
	l.shows("A yes also lets them change files in their own copies without asking.", "Commands still ask.")
	l.answers("y")
	p := l.tileOf("t1")
	l.event(1, provider.Ready{})
	root := p.tree.Path
	l.put(root, "there", "x\n")
	l.put(root, ".claude-hooks-note", "x\n")
	for name, link := range map[string]string{"out": l.dir, "settings": filepath.Join(root, ".mcp.json")} {
		if err := os.Symlink(link, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	helper := p.sess.(*puppet)
	for i, files := range [][]string{
		{"new"}, {filepath.Join(root, "sub", "new")}, {"there"},
	} {
		id := "ok" + strconv.Itoa(i)
		l.event(1, provider.Approval{ID: id, Question: "Write this file?", Files: files})
		if len(p.asks) != 0 || !strings.Contains(helper.told(), "approve "+id+" "+strconv.Itoa(int(provider.Allow))) {
			t.Errorf("%v was asked about:\n%s", files, helper.told())
		}
	}
	for i, files := range [][]string{
		nil, // a command
		{filepath.Join(l.dir, "there")},
		{"../there"},
		{"/etc/hosts"},
		{"out/there"},
		{"settings"},
		{".git"},
		{"sub/.GIT/config"},
		{".mcp.json"},
		{".claude/settings.json"},
		{"there", ".codex/config.toml"},
		{""},
		{"."},
	} {
		id := "no" + strconv.Itoa(i)
		l.event(1, provider.Approval{ID: id, Question: "May it?", Files: files})
		if len(p.asks) != 1 || strings.Contains(helper.told(), "approve "+id+" ") {
			t.Errorf("%q went through", files)
		}
		p.asks = nil
	}
	// After a stop nothing is allowed by itself, and the lead's own requests are
	// never covered.
	l.setFocus(true, 1)
	l.keys("esc")
	l.event(1, provider.Approval{ID: "late", Question: "Write this file?", Files: []string{"new"}})
	if strings.Contains(helper.told(), "approve late 0") || strings.Contains(helper.told(), "approve late "+strconv.Itoa(int(provider.Allow))) {
		t.Error("it went through after a stop")
	}
	lead := l.tileOf(crew.Lead)
	l.event(0, provider.Approval{ID: "mine", Question: "Write this file?", Files: []string{"new"}})
	if len(lead.asks) != 1 {
		t.Error("the lead was not asked about")
	}
}

// A stuck helper gets one more try by another agent, without a word to the lead
// about the first. After that the person is asked.
func TestAStuckHelperIsTriedByAnother(t *testing.T) {
	l := picking(t)
	l.says("write tests")
	l.asks("tests")
	l.answers("y")
	l.event(1, provider.Ready{})
	first := l.tileOf("t1")
	l.event(1, provider.TurnEnded{Err: "You are out of quota."})
	two := l.tileOf("t1")
	if two == nil || two == first || two.Key != "claude" || first.Key != "codex" {
		t.Fatalf("%+v\n%s", two, l.screen())
	}
	lead := l.tileOf(crew.Lead)
	if got := lead.sess.(*puppet).told(); strings.Contains(got, "Report from thread t1") {
		t.Errorf("the lead heard of the first failure:\n%s", got)
	}
	l.event(l.index(two), provider.Ready{})
	if got := two.sess.(*puppet).told(); !strings.Contains(got, "write the tests") {
		t.Errorf("the second one has no task:\n%s", got)
	}
	l.event(l.index(two), provider.TurnEnded{Err: "It broke."})
	if len(l.helpers) != 2 {
		t.Fatalf("%d helpers: it went on by itself", len(l.helpers))
	}
	if got := lead.sess.(*puppet).told(); !strings.Contains(got, "Report from thread t1, tests, which failed") {
		t.Errorf("the lead did not hear of it:\n%s", got)
	}
	if len(lead.asks) != 1 || lead.asks[0].stuck != 1 {
		t.Fatalf("no question: %+v", lead.asks)
	}
	l.event(0, provider.TurnEnded{})
	l.shows("Thread t1 is stuck. Try it once more?", "It broke.")
	l.answers("y")
	if len(l.helpers) != 3 || l.crew.State(1) == crew.Broken {
		t.Errorf("%d helpers, t1 is %s\n%s", len(l.helpers), l.crew.State(1), l.screen())
	}
}

// Important work gets a second reader of another company, on the same card. It
// begins when the work is done, and its changes get a no.
func TestImportantWorkGetsASecondReader(t *testing.T) {
	l := picking(t)
	l.says("fix the lock")
	l.event(0, provider.Call{ID: "c1", Tool: startThreads, Args: json.RawMessage(`{"threads":[{"title":"lock","task":"fix it","kind":"small change","important":true},{"title":"notes","task":"write notes","builds_on":"lock"}]}`)})
	l.event(0, provider.TurnEnded{})
	l.shows("Start these 3 threads?", "second read of lock", "A second reader of another company")
	if got, _ := l.crew.Task(3); got.Files != "t1" {
		t.Errorf("the notes build on %q", got.Files)
	}
	writer, _ := l.crew.Task(1)
	read, _ := l.crew.Task(2)
	if writer.Agent != "codex" || read.Agent != "claude" || read.Files != "t1" || !read.Needs {
		t.Fatalf("%+v\n%+v", writer, read)
	}
	l.answers("y")
	if len(l.helpers) != 1 || l.crew.State(2) != crew.WaitsFor {
		t.Fatalf("%d helpers, the reader is %s", len(l.helpers), l.crew.State(2))
	}
	l.event(1, provider.Ready{})
	l.event(1, provider.TurnEnded{})
	p := l.tileOf("t2")
	if p == nil || p.Key != "claude" {
		t.Fatalf("no reader\n%s", l.screen())
	}
	l.event(l.index(p), provider.Ready{})
	l.event(l.index(p), provider.Approval{ID: "w", Question: "Write this file?", Files: []string{"x"}})
	if got := p.sess.(*puppet).told(); !strings.Contains(got, "approve w "+strconv.Itoa(int(provider.Deny))) || len(p.asks) != 0 {
		t.Errorf("a reader changed a file:\n%s", got)
	}
	l.event(l.index(p), provider.Approval{ID: "r", Question: "Run this command?"})
	if len(p.asks) != 1 {
		t.Error("its command was not asked about")
	}
}

// No way of closing, replacing or putting aside takes the lead's tile.
func TestTheLeadsTileCantBeReplaced(t *testing.T) {
	l := leader(t)
	lead := l.panes[0]
	other, ok := agents.Find("codex")
	if !ok {
		t.Fatal("codex")
	}
	other.Start = l.opt.Agents[0].Start
	l.pickPlace(other, nil, lead, false)
	if l.dialog == nil || len(l.dialog.items) != 1 {
		t.Fatalf("%+v", l.dialog)
	}
	l.shows("In a new tile")
	l.dialog = nil
	l.closeTile(lead)
	l.putAside(lead, nil)
	l.show(l.newPane(other, 0), lead)
	if !slices.Contains(l.panes, lead) || slices.Contains(l.aside, lead) || len(l.panes) != 2 {
		t.Errorf("%d tiles, %d aside", len(l.panes), len(l.aside))
	}
}
