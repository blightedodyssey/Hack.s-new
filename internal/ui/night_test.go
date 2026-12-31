package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/laptop"
	"github.com/blightedodyssey/hack.s/internal/night"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// These tests play whole nights in seconds: the tools and the laptop are
// stand-ins, the clock is the test's own, and the copies are real ones.

// owl is a window whose lead can have a Night shift.
type owl struct {
	*led
	facts laptop.Facts
	beat  func() tea.Msg // what the clock of the night does next
	awake int            // how often the computer was kept awake, less the releases
}

// evening is an owl in a git project at 23:30, on the charger, with two agents.
func evening(t *testing.T) *owl {
	t.Helper()
	l := gitLeader(t)
	codex, _ := agents.Find("codex")
	codex.Start = l.opt.Agents[0].Start
	l.opt.Helpers = []agents.Agent{l.opt.Agents[0], codex}
	l.opt.Agents = append(l.opt.Agents, codex)
	for _, k := range []string{"claude", "codex"} {
		tool := l.cfg.Tools[k]
		tool.Command, tool.Mode = "/bin/true", "auto"
		l.cfg.Tools[k] = tool
	}
	o := &owl{led: l, facts: laptop.Facts{Battery: true, Charger: true, Charge: 100, Heat: 55, Free: 1 << 40}}
	l.time = time.Date(2026, 12, 30, 23, 30, 0, 0, time.Local)
	read, stay := readLaptop, stayAwake
	readLaptop = func(string) laptop.Facts { return o.facts }
	stayAwake = func(string) (func(), error) { o.awake++; return func() { o.awake-- }, nil }
	t.Cleanup(func() { readLaptop, stayAwake = read, stay })
	o.winds()
	return o
}

// winds has the clock of the night go when the test says so.
func (o *owl) winds() {
	o.after = func(d time.Duration, f func() tea.Msg) tea.Cmd {
		if d == beatEvery {
			o.beat = f
		}
		return nil
	}
}

// pick takes a choice as a person does, with an arrow first: a box that came late
// does not take an Enter that was meant for the prompt.
func (o *owl) pick(label string) {
	o.Helper()
	o.later(answer.Pause)
	o.keys("down")
	o.led.pick(label)
}

type job struct {
	Title    string `json:"title"`
	Task     string `json:"task"`
	Done     string `json:"done"`
	Agent    string `json:"agent,omitempty"`
	Reason   string `json:"reason,omitempty"`
	BuildsOn string `json:"builds_on,omitempty"`
}

// on asks for the jobs with these names, all for Claude Code.
func on(titles ...string) (list []job) {
	for _, x := range titles {
		list = append(list, job{Title: x, Task: "do the " + x, Done: "go test ./... passes", Agent: "claude", Reason: "the person likes it"})
	}
	return list
}

// plans turns the mode on and has the lead hand in these jobs.
func (o *owl) plans(list ...job) {
	o.Helper()
	if o.shift() == nil {
		o.keys("ctrl+]", "j")
		o.pick("Night shift")
		o.shows("Turn on Night shift?", "A question is never answered for you.")
		o.pick("Turn it on")
	}
	o.says("tonight: all of these")
	args, _ := json.Marshal(map[string]any{"jobs": list})
	o.event(0, provider.Call{ID: "n1", Tool: planNight, Args: args})
	if got := o.agent(0).told(); !strings.Contains(got, "result n1 true") {
		o.Fatal(got)
	}
	o.event(0, provider.TurnEnded{})
	if o.dialog == nil {
		o.Fatalf("no start box:\n%s", o.screen())
	}
}

// agrees reads the start box to its end, and says yes.
func (o *owl) agrees() {
	o.Helper()
	o.shows("Start this night?")
	for range 60 {
		o.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	o.pick("Start")
	if !o.nightOn() {
		o.Fatalf("the night is not on:\n%s", o.screen())
	}
}

// passes lets time go by, little by little, as a real night does.
func (o *owl) passes(d time.Duration) {
	o.Helper()
	for ; d > 0; d -= 2 * time.Minute {
		o.stands(min(d, 2*time.Minute))
		o.beats()
	}
}

func (o *owl) beats() {
	if f := o.beat; f != nil {
		o.do(f())
	} else {
		o.do(redealMsg{})
	}
}

func (o *owl) job(i int) night.Job { return o.shift().n.Jobs[i-1] }

func (o *owl) is(i int, want night.State) {
	o.Helper()
	if j := o.job(i); j.State != want {
		o.Fatalf("job %d is %q and not %q: %s\n%s", i, j.State, want, j.Why, o.screen())
	}
}

// helper is the stand-in of a job's tile, once it has said that it is ready.
func (o *owl) helper(i int) *puppet {
	o.Helper()
	p := o.shift().tile(i - 1)
	if p == nil || p.sess == nil {
		o.Fatalf("job %d has no agent:\n%s", i, o.screen())
	}
	if p.state == starting {
		o.tells(i, provider.Ready{})
	}
	return p.sess.(*puppet)
}

func (o *owl) tells(i int, ev ...provider.Event) {
	o.Helper()
	p := o.shift().tile(i - 1)
	o.do(eventsMsg{p: p, gen: p.gen, sess: p.sess, events: ev})
}

// works has a job change a file, run a test if there is one, and end its turn.
func (o *owl) works(i int, file, test string, passed bool) {
	o.Helper()
	o.helper(i)
	o.put(o.shift().tile(i-1).tree.Path, file, "one\ntwo\n")
	ev := []provider.Event{provider.TurnStarted{}}
	if test != "" {
		ev = append(ev, provider.ToolStarted{ID: "t", Title: "Run " + test}, provider.ToolDone{ID: "t", OK: passed, Output: "ok  x  0.1s"})
	}
	o.tells(i, append(ev, provider.TextDone{ID: "m", Text: "I did " + file + ", all tests pass."}, provider.TurnEnded{})...)
}

// neverAnswered fails when an agent got an answer that nobody gave.
func (o *owl) neverAnswered() {
	o.Helper()
	for _, h := range o.helpers {
		if got := h.told(); strings.Contains(got, "approve ") || strings.Contains(got, "reply ") {
			o.Errorf("a question was answered at night:\n%s", got)
		}
	}
}

// The whole night: one job passes, one asks and is parked, one fails twice, one
// reaches a limit and goes on after it, one has no tests. The report says so, and
// the folder is as it was. Then one is kept, and that is undone.
func TestAWholeNight(t *testing.T) {
	o := evening(t)
	o.plans(on("parser", "release", "flaky", "docs", "sounds")...)
	o.shows("1. parser", "Done means: go test ./... passes", "do the parser", "End at another time")
	if len(o.helpers) != 0 {
		t.Fatal("something began before the yes")
	}
	o.pick("Not now")
	if o.nightOn() {
		t.Fatal("it began without a yes")
	}
	o.keys("ctrl+]", "j")
	o.pick("Show the start box")
	o.agrees()
	if o.awake != 1 {
		t.Errorf("kept awake %d times", o.awake)
	}

	// 1 passes.
	o.is(1, night.Running)
	if got := o.helper(1).told(); !strings.Contains(got, "do the parser\n\nDone means: go test ./... passes") || !strings.Contains(got, "it is night") {
		t.Fatal(got)
	}
	o.passes(20 * time.Minute)
	o.works(1, "parser.go", "go test ./...", true)
	o.is(1, night.Done)

	// 2 asks. It is parked, and the next begins.
	o.is(2, night.Running)
	o.helper(2)
	o.passes(3 * time.Minute)
	o.tells(2, provider.TurnStarted{}, provider.Approval{ID: "a1", Question: "Run this command?", Subject: "make release"})
	o.is(2, night.Parked)
	o.is(3, night.Running)

	// 3 fails with both agents.
	o.passes(4 * time.Minute)
	o.works(3, "flaky.go", "go test ./flaky", false)
	o.is(3, night.Running)
	if j := o.job(3); j.Agent != "codex" || !j.Tried {
		t.Fatalf("%+v", j)
	}
	o.passes(4 * time.Minute)
	o.works(3, "flaky.go", "go test ./flaky", false)
	o.is(3, night.Failed)

	// 4 reaches a limit. That is a pause. 5 would need the same agent, so it waits.
	o.is(4, night.Running)
	o.helper(4)
	o.passes(5 * time.Minute)
	resets := o.time.Add(90 * time.Minute)
	o.tells(4, provider.TurnStarted{}, provider.Limits{Windows: []provider.Window{{Name: "5h", Used: 1, Resets: resets}}}, provider.TurnEnded{Err: "You've hit your usage limit"})
	o.is(4, night.Pausing)
	before := len(o.helpers)
	o.passes(80 * time.Minute)
	o.is(5, night.Waiting)
	if len(o.helpers) != before {
		t.Error("another job began with an agent at its limit")
	}
	o.passes(13 * time.Minute)
	o.is(4, night.Running)
	if o.job(4).Tried {
		t.Error("a limit counted as a try")
	}
	if got := o.helper(4).told(); !strings.Contains(got, "Go on where you were stopped.") {
		t.Errorf("it did not go on in the same conversation:\n%s", got)
	}
	o.works(4, "docs.md", "go test ./...", true)
	o.is(4, night.Done)

	// 5 has no tests, whatever it says.
	o.works(5, "sounds.go", "", false)
	o.is(5, night.Untested)

	// The list is through: the report is there, and the folder is as it was.
	if o.nightOn() || o.awake != 0 {
		t.Fatalf("on: %v, awake: %d", o.nightOn(), o.awake)
	}
	o.shows("Morning report")
	page := o.report()
	for _, want := range []string{
		"DONE, TESTS PASSED 1. parser", "Tests passed: go test ./...", "4. docs", "FINISHED, NOT TESTED 5. sounds", "It ran no tests",
		"PARKED FOR YOU 2. release", "It has a question for you.", "FAILED 3. flaky", "This was the second try.", "It changed 1 file, +2 −0 lines.",
		"In its own words: I did parser.go", "The list was through.", "Nothing went into your folder overnight.",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("no %q in the report:\n%s", want, page)
		}
	}
	for _, f := range []string{"parser.go", "flaky.go", "docs.md", "sounds.go"} {
		if o.has(f) {
			t.Errorf("%s got into the folder at night", f)
		}
	}
	o.neverAnswered()
	if got := o.agent(0).told(); strings.Contains(got, "Report from thread") {
		t.Errorf("the lead was woken:\n%s", got)
	}

	// The morning: the first job goes into the folder in the usual box, and out again.
	o.pick("Go through the jobs one by one")
	o.shows("Job 1 of 5: parser", "Done.")
	o.pick("Look at its work")
	o.shows("changes into", "parser.go")
	o.agree()
	if !o.has("parser.go") || !o.job(1).Kept {
		t.Fatalf("it was not kept:\n%s", o.screen())
	}
	o.shows("Job 2 of 5: release")
	o.pick("Stop here")
	o.setFocus(o.focused, o.index(o.shift().tile(0)))
	o.yes("x")
	if o.has("parser.go") || o.job(1).Kept {
		t.Fatalf("it was not undone:\n%s", o.screen())
	}

	// The question is still open, and only the person answers it.
	o.keys("ctrl+]", "j")
	o.pick("Show the morning report")
	o.pick("Go through the jobs one by one")
	o.pick("Leave it")
	o.pick("Go to its question")
	o.shows("make release")
	o.answers("y")
	if got := o.helper(2).told(); !strings.Contains(got, "approve a1") {
		t.Fatalf("%s\n%s", got, o.screen())
	}
	o.works(2, "release.sh", "go test ./...", true)
	o.is(2, night.Done)
}

// report is the text of it on one line, whatever its width is.
func (o *owl) report() string {
	var out []string
	for _, l := range o.shift().paper(100) {
		var s strings.Builder
		for _, x := range l {
			s.WriteString(x.Text)
		}
		out = append(out, strings.Fields(s.String())...)
	}
	return strings.Join(out, " ")
}

// Out of the charger, too hot, asleep or without a disk: what runs may finish, and
// nothing begins.
func TestWhatHoldsTheNight(t *testing.T) {
	o := evening(t)
	o.plans(on("one", "two", "three", "four", "five")...)
	o.agrees()
	o.helper(1)
	o.facts.Charger = false
	o.facts.Charge = 60
	o.passes(time.Minute)
	o.works(1, "1.go", "go test ./...", true)
	o.is(1, night.Done)
	o.is(2, night.Waiting)
	o.passes(10 * time.Minute)
	o.is(2, night.Waiting)
	o.facts.Charger = true
	o.passes(time.Minute)
	o.is(2, night.Running)

	// A short peak counts for nothing, two minutes do, and then it has to get cool.
	o.facts.Heat = 95
	o.passes(6 * time.Minute)
	o.works(2, "2.go", "go test ./...", true)
	o.is(3, night.Waiting)
	o.facts.Heat = 80
	o.passes(5 * time.Minute)
	o.is(3, night.Waiting)
	o.facts.Heat = 70
	o.passes(time.Minute)
	o.is(3, night.Running)

	// It slept for two hours. The report says so, and the job didn't work then.
	o.helper(3)
	worked := o.job(3).Worked
	o.stands(2 * time.Hour)
	o.beats()
	if j := o.job(3); j.Worked != worked || j.State != night.Running {
		t.Errorf("%+v", j)
	}
	if n := len(o.shift().n.Slept); n != 1 {
		t.Errorf("slept %d times", n)
	}

	// Unknown heat: a rest between two jobs.
	o.facts.Heat = 0
	o.passes(time.Minute)
	o.works(3, "3.go", "go test ./...", true)
	o.is(4, night.Waiting)
	o.passes(2 * time.Minute)
	o.is(4, night.Running)

	// The disk is nearly full: no other copy.
	o.helper(4)
	o.facts.Free = 1 << 30
	o.facts.Heat = 50
	o.passes(time.Minute)
	o.works(4, "4.go", "go test ./...", true)
	if o.nightOn() || !strings.Contains(o.shift().n.Why, "disk") {
		t.Errorf("%+v", o.shift().n)
	}
	if page := o.report(); !strings.Contains(page, "The computer slept from") || !strings.Contains(page, "NOT STARTED 5. five") {
		t.Error(page)
	}
}

// An empty battery ends the night, and what runs is stopped and parked.
func TestTheBatteryEndsTheNight(t *testing.T) {
	o := evening(t)
	o.facts.Charger = false
	o.plans(on("one", "two")...)
	o.shows("Start once the charger is in")
	o.agrees()
	if len(o.helpers) != 0 {
		t.Fatal("it began on the battery")
	}
	o.facts.Charger = true
	o.passes(time.Minute)
	h := o.helper(1)
	o.facts.Charger, o.facts.Charge = false, 29
	o.passes(time.Minute)
	if o.nightOn() || !strings.Contains(h.told(), "interrupt") || o.awake != 0 {
		t.Fatalf("%v %d\n%s", o.nightOn(), o.awake, h.told())
	}
	o.is(1, night.Parked)
	o.tells(1, provider.TurnEnded{Interrupted: true})
	o.is(1, night.Parked)
	o.is(2, night.Waiting)
	o.shows("Morning report", "battery at 29%")

	// What is left can be the next night.
	o.facts.Charger = true
	o.pick("Plan another night with the 1 job")
	o.shows("Start this night?", "1. two")
}

// The end time is the end, also for what runs. A job that takes too long is parked.
func TestTheTimesOfANight(t *testing.T) {
	o := evening(t)
	o.plans(on("long", "next", "last")...)
	o.pick("End at another time")
	for range 5 {
		o.keys("backspace")
	}
	o.write("+200")
	o.later(answer.Pause)
	o.keys("enter")
	o.shows("Start this night?")
	o.agrees()
	h := o.helper(1)
	o.passes(120 * time.Minute)
	o.is(1, night.Parked)
	if !strings.Contains(h.told(), "interrupt") || !strings.Contains(o.job(1).Why, "taking too long") {
		t.Errorf("%s\n%s", o.job(1).Why, h.told())
	}
	o.tells(1, provider.TurnEnded{Interrupted: true})
	o.is(1, night.Parked)
	o.is(2, night.Running)
	o.helper(2)
	o.passes(80 * time.Minute)
	o.is(2, night.Parked)
	o.is(3, night.Waiting)
	if n := o.shift().n; n.On() || n.Why != "The end time came." {
		t.Errorf("%+v", n)
	}
}

// After a restart there is the report, and nothing goes on without the person. The
// question from before is gone, and the job asks again.
func TestARestartInTheNight(t *testing.T) {
	o := evening(t)
	o.plans(on("asks", "works", "waits")...)
	o.agrees()
	o.helper(1)
	o.tells(1, provider.TurnStarted{}, provider.Approval{ID: "a1", Question: "Run this command?", Subject: "make x"})
	o.helper(2)
	o.passes(3 * time.Minute)
	o.led = o.reopened()
	o.winds()
	o.stands(6 * time.Hour)
	o.beat = nil
	o.passes(3 * time.Minute)
	if o.nightOn() {
		t.Fatal("the night went on by itself")
	}
	o.is(1, night.Parked)
	o.is(2, night.Parked)
	o.is(3, night.Waiting)
	for _, p := range o.everyone() {
		if s, ok := p.sess.(*puppet); ok && strings.Contains(s.told(), "send") {
			t.Fatalf("%s went on by itself: %s", p.Name, s.told())
		}
	}
	o.shows("Morning report", "The window closed, or the computer restarted, at")
	if len(o.tileOf(crew.Lead).asks) != 0 {
		t.Error("the lead asks the same as the report")
	}
	o.pick("Go through the jobs one by one")
	o.hides("Go to its question")
	o.shows("so it has to ask again")
	o.pick("Let it go on")
	if s := o.crew.State(o.job(1).Task); s != crew.Working && s != crew.Ready {
		t.Errorf("%s", s)
	}
}

// Six jobs with a question don't fit beside each other. The oldest makes room and
// keeps its copy, and none is answered.
func TestSixParkedJobs(t *testing.T) {
	o := evening(t)
	o.plans(on("a", "b", "c", "d", "e", "f", "g")...)
	o.agrees()
	for i := 1; i <= 6; i++ {
		o.is(i, night.Running)
		o.helper(i)
		o.passes(time.Minute)
		o.put(o.shift().tile(i-1).tree.Path, "half", "x\n")
		o.tells(i, provider.TurnStarted{}, provider.Question{ID: "q", Items: []provider.QuestionItem{{ID: "1", Text: "Which one?"}}})
		o.is(i, night.Parked)
	}
	o.is(7, night.Running)
	if len(o.panes) > maxTiles {
		t.Errorf("%d tiles", len(o.panes))
	}
	first := o.shift().tile(0)
	if o.job(1).Asks || first == nil || first.tree == nil && first.old == nil {
		t.Fatalf("%+v", o.job(1))
	}
	o.neverAnswered()
	o.works(7, "g.go", "go test ./...", true)
	if o.nightOn() {
		t.Error("it goes on although all is parked")
	}
	if page := o.report(); !strings.Contains(page, "asks again once you let it go on") || strings.Count(page, "It has a question for you.") != 4 {
		t.Error(page)
	}
}

// A long list needs more turns than the lead's helpers may have by themselves, and
// more threads than one window can have.
func TestALongNight(t *testing.T) {
	o := evening(t)
	var names []string
	for i := range 21 {
		names = append(names, fmt.Sprint("job", i+1))
	}
	o.plans(on(names...)...)
	o.agrees()
	for i := range names {
		o.passes(time.Minute)
		o.works(i+1, fmt.Sprint(i, ".go"), "go test ./...", true)
		o.is(i+1, night.Done)
	}
	if o.nightOn() || o.shift().n.Why != night.Through {
		t.Errorf("%+v", o.shift().n)
	}
}

// Three failures in a row end the night. So does a connection that stays away,
// after 1, 5 and 15 minutes, and that is no failure of the job.
func TestWhatEndsANightEarly(t *testing.T) {
	o := evening(t)
	o.opt.Helpers = o.opt.Helpers[:1] // no second try
	o.plans(on("a", "b", "c", "d")...)
	o.agrees()
	for i := 1; i <= 3; i++ {
		o.passes(time.Minute)
		o.works(i, "x.go", "go test ./...", false)
		o.is(i, night.Failed)
	}
	if o.nightOn() || !strings.Contains(o.shift().n.Why, "in a row") {
		t.Errorf("%+v", o.shift().n)
	}

	o = evening(t)
	o.plans(on("a", "b")...)
	o.agrees()
	for _, wait := range []int{1, 5, 15, 0} {
		o.helper(1)
		o.tells(1, provider.TurnStarted{}, provider.TurnEnded{Err: "connection refused"})
		if wait == 0 {
			break
		}
		o.is(1, night.Pausing)
		o.is(2, night.Waiting)
		if wait > 1 {
			o.passes(time.Duration(wait-1) * time.Minute)
			o.is(1, night.Pausing)
		}
		o.passes(time.Minute)
		o.is(1, night.Running)
	}
	if o.nightOn() || o.job(1).State != night.Parked || o.job(1).Tried {
		t.Errorf("%+v", o.shift().n)
	}
}

// What builds on a job that is not finished waits, and says so.
func TestWhatBuildsOnAParkedJobWaits(t *testing.T) {
	o := evening(t)
	list := on("base", "other", "roof")
	list[2].BuildsOn = "base"
	o.plans(list...)
	o.agrees()
	o.helper(1)
	o.tells(1, provider.TurnStarted{}, provider.Approval{ID: "a", Question: "May it?"})
	o.passes(time.Minute)
	o.works(2, "x.go", "go test ./...", true)
	o.is(3, night.Waiting)
	if o.nightOn() || !strings.Contains(o.job(3).Why, "builds on job 1, which is parked") {
		t.Errorf("%+v", o.job(3))
	}
}

// The start box says what will probably be parked and what nobody knows. While
// another thread works, no night begins. The list is fixed once it is on.
func TestTheStartBoxOfANight(t *testing.T) {
	o := evening(t)
	tool := o.cfg.Tools["claude"]
	tool.Mode = "ask"
	o.cfg.Tools["claude"] = tool
	o.facts.Charger = false
	o.plans(on("a", "b")...)
	var all strings.Builder
	for range 12 {
		all.WriteString(o.screen())
		o.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	for _, want := range []string{"Jobs 1 and 2 will probably get parked", "Leave the lid open and the laptop on something hard.", "5h unknown, 7d unknown", "can't see extra paid usage", "The night ends at 07:00", "runs on its battery now"} {
		if !strings.Contains(all.String(), want) {
			t.Errorf("no %q in the box:\n%s", want, all.String())
		}
	}
	o.agrees()
	o.says("one more please")
	o.event(0, provider.Call{ID: "n2", Tool: planNight, Args: json.RawMessage(`{"jobs":[{"title":"x","task":"x","done":"x"}]}`)})
	if got := o.agent(0).told(); !strings.Contains(got, "result n2 false The night is on, and its list is fixed.") {
		t.Error(got)
	}
	o.event(0, provider.TurnEnded{})
	o.keys("ctrl+]", "j")
	o.pick("End the night")
	if o.nightOn() || o.shift().n.Why != "You ended it." {
		t.Error("it goes on")
	}
	o.shows("Morning report")
}

// A pause of the mode stops the job that runs, and it goes on with the mode. What
// was parked for being too slow does not.
func TestAPauseOfTheNight(t *testing.T) {
	o := evening(t)
	o.plans(on("slow", "b")...)
	o.agrees()
	o.helper(1)
	o.passes(120 * time.Minute)
	o.tells(1, provider.TurnEnded{Interrupted: true})
	o.helper(2)
	o.keys("ctrl+]", "j")
	o.pick("Pause Night shift")
	o.do(redealMsg{})
	if o.awake != 0 {
		t.Error("the computer is still kept awake")
	}
	o.do(eventsMsg{p: o.tileOf("t2"), gen: o.tileOf("t2").gen, sess: o.tileOf("t2").sess, events: []provider.Event{provider.TurnEnded{Interrupted: true}}})
	o.passes(2 * time.Minute)
	o.keys("ctrl+]", "j")
	o.pick("Go on with Night shift")
	o.passes(2 * time.Minute)
	o.is(1, night.Parked)
	o.is(2, night.Running)
	if o.awake != 1 || o.crew.State(2) != crew.Working {
		t.Errorf("awake %d, t2 is %s", o.awake, o.crew.State(2))
	}
}

// With nobody there, the picture is drawn once a minute at most. A key brings it
// back at once.
func TestThePictureRestsAtNight(t *testing.T) {
	o := evening(t)
	o.plans(on("a", "b")...)
	o.agrees()
	o.helper(1)
	o.shows("0 of 2 finished", "until 07:00", "● running", "1. a", "not started", "Job 1 of 2")
	o.passes(3 * time.Minute)
	if o.tickIfNeeded() != nil {
		t.Error("something moves")
	}
	o.drew = o.clock()
	o.dirty = true
	was := o.view
	o.stands(20 * time.Second)
	o.tells(1, provider.TextDone{ID: "z", Text: "a new line"})
	if o.view.Content != was.Content {
		t.Error("it was drawn")
	}
	o.keys("ctrl+]")
	if o.view.Content == was.Content {
		t.Error("a key did not bring it back")
	}
	o.keys("esc")
}

// A laptop that can't be kept awake is no reason not to begin. The report says it.
func TestTheLaptopCanFallAsleep(t *testing.T) {
	o := evening(t)
	stayAwake = func(string) (func(), error) { return nil, errors.New("there is no systemd-inhibit") }
	o.plans(on("a")...)
	o.agrees()
	o.works(1, "a.go", "go test ./...", true)
	if page := o.report(); !strings.Contains(page, "could have fallen asleep by itself") {
		t.Error(page)
	}
}

// Without a git project there is no night, because a job needs a copy of its own.
func TestNoNightWithoutGit(t *testing.T) {
	o := evening(t)
	if err := os.RemoveAll(filepath.Join(o.dir, ".git")); err != nil {
		t.Fatal(err)
	}
	o.plans(on("a")...)
	o.shows("needs a git project")
	if len(o.dialog.items) != 0 && o.dialog.items[0].value != "" {
		t.Errorf("%+v", o.dialog.items)
	}
}

// A night that was paused when the window closed is over. Going on with the mode
// shows the report, and starts nobody.
func TestARestartOfAPausedNight(t *testing.T) {
	o := evening(t)
	o.plans(on("a", "b")...)
	o.agrees()
	o.helper(1)
	o.keys("ctrl+]", "j")
	o.pick("Pause Night shift")
	o.tellsTile("t1", provider.TurnEnded{Interrupted: true})
	o.led = o.reopened()
	o.winds()
	o.keys("ctrl+]", "j")
	o.pick("Go on with Night shift")
	o.passes(4 * time.Minute)
	o.is(1, night.Parked)
	if s := o.crew.State(1); o.nightOn() || s == crew.Working || s == crew.Ready {
		t.Errorf("t1 is %s", s)
	}
	o.shows("Morning report")
}

func (o *owl) tellsTile(who crew.Who, ev ...provider.Event) {
	o.Helper()
	p := o.tileOf(who)
	o.do(eventsMsg{p: p, gen: p.gen, sess: p.sess, events: ev})
}

// A job that doesn't stop when it is told to can't keep the place of the others.
func TestAJobThatDoesNotStop(t *testing.T) {
	o := evening(t)
	o.plans(on("hangs", "next")...)
	o.agrees()
	h := o.helper(1)
	o.passes(122 * time.Minute)
	o.is(1, night.Parked)
	o.passes(4 * time.Minute)
	if !strings.Contains(h.told(), "close") {
		t.Errorf("its tool was not ended:\n%s", h.told())
	}
	o.is(2, night.Running)
	o.works(2, "x.go", "go test ./...", true)
	o.is(2, night.Done)
}

// The last report stays until the person starts the next night.
func TestTheLastReportStays(t *testing.T) {
	o := evening(t)
	o.plans(on("a")...)
	o.agrees()
	o.works(1, "a.go", "go test ./...", true)
	o.pick("Later")
	o.plans(on("b")...)
	o.shows("Start this night?", "The report of the last night goes when you start this one.")
	o.pick("Not now")
	if o.job(1).Title != "a" {
		t.Fatal("the report is gone")
	}
	o.led = o.reopened()
	o.winds()
	o.keys("ctrl+]", "j")
	o.shows("Show the start box", "Show the morning report")
	o.pick("Show the start box")
	o.agrees()
	if o.job(1).Title != "b" {
		t.Error("the wrong list began")
	}
}

// A window without room for a job starts no night. A battery that is nearly empty
// doesn't either.
func TestWhatKeepsANightFromStarting(t *testing.T) {
	o := evening(t)
	for len(o.panes) < maxTiles {
		o.insert(o.newPane(o.opt.Agents[1], 0), len(o.panes), 1)
	}
	o.relayout()
	o.plans(on("a")...)
	for range 60 {
		o.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	o.pick("Start")
	o.shows("There is no room for the tile of a job.")
	if o.nightOn() {
		t.Fatal("it is on")
	}
	o.facts.Charger, o.facts.Charge = false, 25
	o.keys("ctrl+]", "j")
	o.pick("Show the start box")
	o.shows("The battery is nearly empty.")
	if len(o.dialog.items) != 1 {
		t.Errorf("%+v", o.dialog.items)
	}
}

// Work that nobody can look at is not the same as no work.
func TestACopyThatCanNotBeRead(t *testing.T) {
	o := evening(t)
	o.plans(on("a")...)
	o.agrees()
	o.helper(1)
	dir := o.shift().tile(0).tree.Path
	o.works(1, "a.go", "go test ./...", true)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	o.pick("Later")
	o.keys("ctrl+]", "j")
	o.pick("Show the morning report")
	if page := o.report(); !strings.Contains(page, "nobody knows what it changed") || strings.Contains(page, "changed no files") {
		t.Error(page)
	}
}
