package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/bottleneck"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

const (
	sizeLine = "/bin/sh size.sh"
	sizeFile = ". ./app.sh\necho \"$size MB\"\n"
	testsRun = "/bin/sh works.sh"
)

// piped is a project with a goal about its size, and the mode on.
func piped(t *testing.T) *scene {
	t.Helper()
	s := bare(t)
	s.sets("the app is under 20 MB")
	return s
}

// bare is that project before the mode is on.
func bare(t *testing.T) *scene {
	t.Helper()
	s := &scene{led: gitLeader(t)}
	s.put(s.dir, "app.sh", "size=40\nworks=yes\n")
	s.put(s.dir, "size.sh", sizeFile)
	s.put(s.dir, "works.sh", ". ./app.sh\n[ \"$works\" = yes ] || { echo it is broken; exit 1; }\n")
	s.git("add", "-A")
	s.git("commit", "-q", "--amend", "-m", "all")
	base, err := worktree.Start(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := worktree.Planned(s.dir, base, config.DataDir(), s.sess.ID, "claude-lead").Create()
	if err != nil {
		t.Fatal(err)
	}
	s.panes[0].tree, s.panes[0].dir = &tree, tree.Path
	s.cfg.MeasureRuns = 3
	s.event(0, provider.Ready{})
	return s
}

// sets turns the mode on with this goal.
func (s *scene) sets(goal string) {
	s.Helper()
	s.keys("ctrl+]", "j")
	s.pick("Bottleneck")
	s.shows("What is the goal?")
	s.write(goal)
	s.pick("Go on")
	s.shows("Work on one bottleneck at a time?", goal, "Who looks:")
	s.reads()
	s.pick("Start")
	if s.modes.on != bottleneckKey {
		s.Fatalf("it is not on:\n%s", s.screen())
	}
}

func (s *scene) nar() *narrow { return s.modes.begun[bottleneckKey].(*narrow) }

func (s *scene) at(want bottleneck.Stage) {
	s.Helper()
	if got := s.nar().f.Stage; got != want {
		b, _ := json.Marshal(s.nar().f)
		s.Fatalf("it is at %s, not %s\n%s\n%s\n%s", got, want, b, s.told(), s.screen())
	}
}

// measures says how to measure the size, and has it done.
func (s *scene) measures() {
	s.Helper()
	s.uses(measureGoal, map[string]any{"kind": "number", "command": sizeLine, "unit": "MB", "target": 20, "others": testsRun})
	s.shows("Measure the goal like this?", sizeLine, testsRun)
	s.reads()
	s.answers("y")
	s.at(bottleneck.Looking)
}

// turn has the lead in a turn.
func (s *scene) turn() {
	if s.panes[0].state != working {
		s.says("go on")
	}
}

// looks has the scout find something out, and end.
func (s *scene) looks() {
	s.Helper()
	i := s.index(s.tileOf(crew.Who(s.nar().f.Scout)))
	s.event(i, provider.Ready{})
	s.event(i, provider.ToolStarted{ID: "r", Title: "Read app.sh"})
	s.event(i, provider.ToolDone{ID: "r", OK: true, Output: "size=40"})
	s.event(i, provider.TextDone{ID: "x", Text: "It is the pictures."})
	s.event(i, provider.TurnEnded{})
}

func (s *scene) names(more map[string]any) string {
	s.Helper()
	args := map[string]any{"squeeze": "make the pictures smaller", "list": []map[string]any{
		{"title": "The pictures", "why": "They are most of the size.", "step": "app.sh"},
		{"title": "A second font", "why": "It is a little of the size.", "step": "app.sh"},
	}}
	for k, v := range more {
		args[k] = v
	}
	got := s.uses(nameBottleneck, args)
	s.idle()
	return got
}

// says1 picks an option of the open question by its number.
func (s *scene) says1(n string) {
	s.Helper()
	s.idle()
	s.reads()
	s.answers(n)
}

// busy1 gives out one thread, and has it do this.
func (s *scene) works1(files map[string]string) {
	s.Helper()
	s.turn()
	got := s.uses(giveWork, map[string]any{"bottleneck": "the pictures", "threads": []map[string]string{{"title": "Smaller pictures", "task": "make them smaller", "helps": "Smaller pictures make the app smaller."}}})
	if !strings.Contains(got, "true The person is asked whether") {
		s.Fatal(got)
	}
	s.shows("Smaller pictures make the app smaller.")
	s.reads()
	s.answers("y")
	list := s.nar().f.Threads
	who := crew.Who(list[len(list)-1])
	s.event(s.index(s.tileOf(who)), provider.Ready{})
	s.ends(who, files)
	s.idle()
}

// toWork is all of a round before the work.
func (s *scene) toWork() {
	s.Helper()
	s.measures()
	s.looks()
	if got := s.names(nil); !strings.Contains(got, "true The person is asked") {
		s.Fatal(got)
	}
	s.shows("This holds up the rest: The pictures.", "Border-line saw")
	s.says1("1")
	s.at(bottleneck.Working)
}

func (s *scene) inFolder(name string) string {
	b, _ := os.ReadFile(filepath.Join(s.dir, name))
	return string(b)
}

// The whole way: goal, before, bottleneck, yes, work, after, into the folder, out
// again, and the question about the next one.
func TestABottleneckTheWholeWay(t *testing.T) {
	s := piped(t)
	if got := s.uses(startThreads, map[string]any{"threads": []map[string]string{{"title": "x", "task": "x"}}}); !strings.Contains(got, "false Nothing is worked on before") {
		t.Error(got)
	}
	s.measures()
	s.heard("The goal is at 40 MB now, and has to be 20 MB or less.")
	if got := s.uses(measureGoal, map[string]any{"kind": "yes_no", "command": "true"}); !strings.Contains(got, "false How to measure the goal is fixed already") {
		t.Error(got)
	}
	s.looks()
	if got := s.names(map[string]any{"list": []map[string]any{{"title": "The cache", "why": "I feel it."}}}); !strings.Contains(got, "false Nothing was done, because of The cache") {
		t.Error(got)
	}
	s.names(nil)
	s.shows("This holds up the rest: The pictures.")
	s.says1("1")
	s.at(bottleneck.Working)
	f := s.nar().f
	if len(f.NotNow) != 1 || f.NotNow[0] != "A second font" {
		t.Errorf("%q", f.NotNow)
	}

	// Only what helps this one starts.
	if got := s.uses(startThreads, map[string]any{"threads": []map[string]string{{"title": "x", "task": "x"}}}); !strings.Contains(got, "false Only the bottleneck is worked on now: The pictures.") {
		t.Error(got)
	}
	other := map[string]any{"bottleneck": "A second font", "threads": []map[string]string{{"title": "x", "task": "x", "helps": "x"}}}
	if got := s.uses(giveWork, other); !strings.Contains(got, "false The bottleneck is The pictures, and nothing else is worked on now.") {
		t.Error(got)
	}
	if got := s.uses(giveWork, map[string]any{"bottleneck": "The pictures", "threads": []map[string]string{{"title": "x", "task": "x"}}}); !strings.Contains(got, "false Each thread has to say in one sentence how it helps this bottleneck") {
		t.Error(got)
	}
	if n := len(s.crew.Tasks()); n != 1 {
		t.Fatalf("%d threads", n)
	}

	s.works1(map[string]string{"app.sh": "size=25\nworks=yes\n"})
	s.shows("Measure again, in the same way?", sizeLine, testsRun)
	if s.inFolder("app.sh") != "size=40\nworks=yes\n" {
		t.Error("it is in the folder already")
	}
	if got := s.nar().refuses(s.panes[0], "keep"); got == "" {
		t.Error("the lead's copy could be kept before it was measured")
	}
	s.reads()
	s.answers("y")
	s.at(bottleneck.Result)
	s.shows("It moved")
	s.keys("enter")
	s.idle()
	s.shows("It moved, from 40 MB to 25 MB.", "BEFORE", "AFTER", "Smaller pictures")
	s.says1("1")
	s.reads()
	s.shows("app.sh")
	s.agree()
	if got := s.inFolder("app.sh"); got != "size=25\nworks=yes\n" {
		t.Fatalf("%s\n%s", got, s.screen())
	}
	s.at(bottleneck.Next)
	s.idle()
	s.shows("The bottleneck is now somewhere else. Look for the next one?")
	s.keys("ctrl+]", "x")
	s.agree()
	if got := s.inFolder("app.sh"); got != "size=40\nworks=yes\n" {
		t.Errorf("it is not out again: %s\n%s", got, s.screen())
	}
	s.says1("1")
	s.shows("Measure the goal like this?")
	if f.Round != 2 || len(f.Done) != 1 {
		t.Errorf("%+v", f)
	}
}

// What did not move, or moved less than the runs differ, is not kept. After two of
// them the person says how it goes on.
func TestWorkThatDoesNotHelp(t *testing.T) {
	s := piped(t)
	s.toWork()
	s.works1(map[string]string{"app.sh": "size=40\nworks=yes\n# neater\n"})
	s.answers("y")
	s.at(bottleneck.Result)
	s.idle()
	s.shows("It did not move.")
	if got := s.nar().open.question.Items[0].Options[0].Label; got != dropIt {
		t.Errorf("the first choice is %q", got)
	}
	s.says1("1")
	s.at(bottleneck.Looking)
	if b, _ := os.ReadFile(filepath.Join(s.panes[0].tree.Path, "app.sh")); string(b) != "size=40\nworks=yes\n" {
		t.Errorf("the work is still in the lead's copy: %s", b)
	}
	if got := s.nar().f.Learned; len(got) != 1 || !strings.Contains(got[0], "The pictures: it did not move") {
		t.Errorf("%q", got)
	}
	s.looks() // a new one looks
	s.names(nil)
	s.says1("1")
	s.works1(map[string]string{"app.sh": "size=10\nworks=no\n"})
	s.answers("y")
	s.idle()
	s.shows("The project's tests passed before, and fail now.")
	for _, o := range s.nar().open.question.Items[0].Options {
		if strings.Contains(o.Label, "Keep it") {
			t.Error("what breaks the tests can be kept")
		}
	}
	s.says1("1")
	s.at(bottleneck.Stuck)
	s.idle()
	s.shows("Two were not the bottleneck.", "What is known now:")
	s.says1("1")
	s.at(bottleneck.Looking)
}

// More work on the same bottleneck is measured again once a thread has worked.
func TestTheyGoOnWithIt(t *testing.T) {
	s := piped(t)
	s.toWork()
	s.works1(map[string]string{"app.sh": "size=40\nworks=yes\n# x\n"})
	s.answers("y")
	s.says1("2")
	s.at(bottleneck.Working)
	s.idle()
	s.deal()
	s.at(bottleneck.Working)
	who := crew.Who(s.nar().f.Threads[0])
	s.turn()
	s.uses(messageThread, map[string]any{"thread": string(who), "message": "smaller still"})
	s.event(s.index(s.tileOf(who)), provider.Ready{})
	s.ends(who, map[string]string{"app.sh": "size=15\nworks=yes\n"})
	s.idle()
	s.shows("Measure again, in the same way?")
	s.answers("y")
	s.keys("enter")
	s.idle()
	s.shows("from 40 MB to 15 MB")
	// The goal is reached, and it stops by itself.
	s.says1("1")
	s.reads()
	s.agree()
	if s.modes.on != "" || s.modes.begun[bottleneckKey] != nil {
		t.Errorf("it is still on\n%s", s.screen())
	}
	s.shows("The goal is reached: 15 MB. Bottleneck stops here.")
}

// Nobody wins by changing how it is measured without the person seeing it.
func TestTheMeasurementWasChanged(t *testing.T) {
	s := piped(t)
	s.toWork()
	s.works1(map[string]string{"size.sh": "echo 5 MB\n"})
	s.shows("What measures the goal has changed. Measure all the same?", "size.sh", "echo 5 MB")
	s.answers("n")
	s.at(bottleneck.Result)
	s.idle()
	s.shows("It could not be measured. Keep the work?")
	s.says1("1")
	if b, _ := os.ReadFile(filepath.Join(s.panes[0].tree.Path, "size.sh")); string(b) != sizeFile {
		t.Errorf("%s", b)
	}
}

// The command can name the very file that gets better, and build what it measures.
func TestACommandThatNamesTheWork(t *testing.T) {
	s := bare(t)
	s.put(s.dir, ".gitignore", "out.bin\n")
	s.sets("the app is under 20 MB")
	const line = ". ./app.sh; echo $size > out.bin; read x < out.bin; echo $x"
	s.uses(measureGoal, map[string]any{"kind": "number", "command": line, "unit": "MB", "target": 20})
	s.reads()
	s.answers("y")
	s.at(bottleneck.Looking)
	s.looks()
	s.names(nil)
	s.says1("1")
	s.works1(map[string]string{"app.sh": "size=25\nworks=yes\n"})
	s.shows("What measures the goal has changed.", "app.sh")
	if strings.Contains(s.screen(), "last time: app.sh, out.bin") {
		t.Error("what a run has made counts as a part of the check")
	}
	s.reads()
	s.answers("y")
	s.at(bottleneck.Result)
	if f := s.nar().f; f.After == nil || f.After.Middle() != 25 {
		t.Fatalf("%+v", f)
	}
	s.keys("enter")
	s.idle()
	s.shows("you said yes to that: app.sh")
}

// Only what was measured goes into the folder.
func TestTheWorkIsTheOneThatWasMeasured(t *testing.T) {
	s := piped(t)
	s.toWork()
	s.works1(map[string]string{"app.sh": "size=25\nworks=yes\n"})
	s.answers("y")
	s.keys("enter")
	s.idle()
	s.put(s.panes[0].tree.Path, "app.sh", "size=99\nworks=no\n")
	s.says1("1")
	s.shows("Measure again, in the same way?")
	s.reads()
	s.answers("y")
	s.idle()
	s.shows("The project's tests passed before, and fail now.")
	if got := s.inFolder("app.sh"); got != "size=40\nworks=yes\n" {
		t.Errorf("%s", got)
	}
}

// The question about all threads' work, open from before, is no way around it.
func TestNoWayAroundTheMeasurement(t *testing.T) {
	s := piped(t)
	s.toWork()
	lead := s.panes[0]
	s.put(lead.tree.Path, "app.sh", "size=1\n")
	k := &ask{id: "look", look: true, approval: &provider.Approval{Question: "All threads are through."}}
	s.asked(lead, k)
	s.run(s.lookAtAll(lead, k, provider.Allow))
	if s.dialog != nil || len(lead.asks) != 1 {
		t.Error("it can go into the folder without a measurement")
	}
	if s.nar().refuses(lead, "gather") == "" {
		t.Error("other work comes into the copy that is measured")
	}
}

// Each round begins with what is in the person's folder: also what they did there
// themselves, and without what they took out again.
func TestARoundBeginsWithTheFolder(t *testing.T) {
	s := piped(t)
	s.toWork()
	s.works1(map[string]string{"app.sh": "size=25\nworks=yes\n"})
	s.answers("y")
	s.keys("enter")
	s.says1("1")
	s.reads()
	s.agree()
	s.at(bottleneck.Next)
	s.keys("ctrl+]", "x")
	s.agree()
	s.put(s.dir, "notes", "mine\n")
	s.says1("1")
	s.reads()
	s.answers("y")
	f := s.nar().f
	if f.Before == nil || f.Before.Middle() != 40 || len(f.Done) != 0 {
		t.Fatalf("%+v\n%s", f, s.screen())
	}
	if b, _ := os.ReadFile(filepath.Join(s.panes[0].tree.Path, "notes")); string(b) != "mine\n" {
		t.Error("what the person did is not measured")
	}
}

// What is only in the lead's copy is not lost without a word.
func TestWorkThatIsOnlyInTheCopy(t *testing.T) {
	s := bare(t)
	s.put(s.panes[0].tree.Path, "draft", "x\n")
	s.sets("the app is under 20 MB")
	s.uses(measureGoal, map[string]any{"kind": "number", "command": sizeLine, "target": 20})
	s.idle()
	s.shows("are not in your folder. Take them out?", "draft")
	if _, err := os.Stat(filepath.Join(s.panes[0].tree.Path, "draft")); err != nil {
		t.Fatal(err)
	}
	s.says1("2")
	s.shows("Measure the goal like this?")
	if _, err := os.Stat(filepath.Join(s.panes[0].tree.Path, "draft")); err == nil {
		t.Error("it is still there")
	}
}

// Kept all the same is no success.
func TestKeptAllTheSame(t *testing.T) {
	s := piped(t)
	s.toWork()
	s.works1(map[string]string{"app.sh": "size=40\nworks=yes\n# x\n"})
	s.answers("y")
	s.says1("3")
	s.reads()
	s.agree()
	s.at(bottleneck.Next)
	if f := s.nar().f; len(f.Done) != 0 || f.Wrong != 1 {
		t.Errorf("%+v", f)
	}
	s.idle()
	s.shows("although it did not move the goal")
}

// Without the thread that looks, the person is asked for another one.
func TestTheOneWhoLooksIsLost(t *testing.T) {
	s := piped(t)
	s.measures()
	who := crew.Who(s.nar().f.Scout)
	s.run(s.stopThread(who))
	s.crew.Stop(who, false)
	s.idle()
	s.do(ranMsg(func() tea.Cmd { return nil }))
	s.idle()
	s.shows("Who looks for the bottleneck now?")
	s.says1("1")
	if now := crew.Who(s.nar().f.Scout); now == who || now == "" {
		t.Errorf("%q looks", now)
	}
}

// When it is the person, nothing starts, and they read what to do.
func TestThePersonIsTheBottleneck(t *testing.T) {
	s := piped(t)
	s.measures()
	s.looks()
	s.names(map[string]any{"list": []map[string]any{{"title": "A name for the app", "why": "Nothing can be built without it.", "you": "Pick one of the three names."}}})
	s.shows("The bottleneck is you: A name for the app.", "Pick one of the three names.")
	s.says1("1")
	s.at(bottleneck.Yours)
	s.idle()
	s.shows("It's you: A name for the app", "Until then nothing starts.")
	n := len(s.crew.Tasks())
	for tool, args := range map[string]map[string]any{
		startThreads: {"threads": []map[string]string{{"title": "x", "task": "x"}}},
		giveWork:     {"bottleneck": "A name for the app", "threads": []map[string]string{{"title": "x", "task": "x", "helps": "x"}}},
	} {
		if got := s.uses(tool, args); !strings.Contains(got, "false ") {
			t.Error(got)
		}
	}
	if len(s.crew.Tasks()) != n {
		t.Error("something started")
	}
	if got := s.nar().says(s.panes[0]); strings.Contains(got, "name for the app") {
		t.Errorf("the words of an agent are in %q", got)
	}
	s.says1("1")
	s.at(bottleneck.Before)
}

// Without a yes nothing is measured, and the lead says another way.
func TestNoToTheMeasurement(t *testing.T) {
	s := piped(t)
	s.uses(measureGoal, map[string]any{"kind": "number", "command": sizeLine, "target": 20})
	s.answers("n")
	s.at(bottleneck.Setting)
	if s.nar().f.Gauge != nil {
		t.Error("it is still the way to measure")
	}
	s.idle()
	s.heard("The goal is not measured:")
}

// A goal that only the person can see.
func TestThePersonMeasures(t *testing.T) {
	s := piped(t)
	s.uses(measureGoal, map[string]any{"kind": "person", "look": "open the first page", "others": testsRun})
	s.answers("y")
	s.at(bottleneck.Looking)
	s.looks()
	s.names(nil)
	s.says1("1")
	s.works1(map[string]string{"app.sh": "size=39\nworks=yes\n"})
	s.answers("y")
	s.shows("Is it better now?", "open the first page")
	s.reads()
	s.answers("y")
	s.keys("enter")
	s.idle()
	s.shows("It moved, you said.")
}

// It comes back with the window, asks again what was open, and takes no yes from
// before. The goal and the list stay with the project when it is over.
func TestABottleneckIsSaved(t *testing.T) {
	s := piped(t)
	s.toWork()
	s.works1(map[string]string{"app.sh": "size=30\nworks=yes\n"})
	s.answers("y")
	s.at(bottleneck.Result)
	was, _ := json.Marshal(s.nar().state())
	n := &scene{led: s.again()}
	if now, _ := json.Marshal(n.nar().state()); string(now) != string(was) {
		t.Errorf("%s\n%s", was, now)
	}
	n.event(0, provider.Ready{})
	n.idle()
	n.deal()
	n.shows("It moved, from 40 MB to 30 MB.")

	n.do(ranMsg(func() tea.Cmd { return n.pauseMode() }))
	if len(n.panes[0].asks) > 0 {
		t.Error("a question is left while it is paused")
	}
	n.do(ranMsg(func() tea.Cmd { return n.modeOn(bottleneckKey, nil) }))
	n.idle()
	n.shows("It moved, from 40 MB to 30 MB.")
	n.do(ranMsg(func() tea.Cmd { return n.endMode(bottleneckKey) }))
	if p := readProject(n.dir); p.Goal != "the app is under 20 MB" || len(p.NotNow) != 1 {
		t.Errorf("%+v", p)
	}
	for _, b := range []string{`{}`, `7`, `{"flow":{"goal":"x","stage":"working"}}`, `{"flow":{"goal":"x","stage":"away"}}`} {
		if (&narrow{clerk: clerk{a: s.App}}).load(json.RawMessage(b)) == nil {
			t.Errorf("it took %s", b)
		}
	}
}

// The person can have something from the list done all the same. It is no part of
// the round.
func TestSomethingFromTheList(t *testing.T) {
	s := piped(t)
	s.toWork()
	s.keys("ctrl+]", "j")
	s.pick("Do something from the list anyway")
	s.pick("A second font")
	s.shows("This is not the bottleneck. Do it all the same?")
	s.reads()
	s.pick("Do it")
	f := s.nar().f
	if n := len(s.crew.Tasks()); n != 2 || len(f.NotNow) != 0 || len(f.Threads) != 0 {
		t.Errorf("%d threads, %+v", n, f)
	}
	s.keys("ctrl+]", "j")
	s.pick("Show the pipe")
	s.shows("Only this now: The pictures", "NOT NOW", "Nothing is on the list.")
}

// A time is only measured while nobody works, and nobody begins meanwhile.
func TestATimeIsMeasuredAlone(t *testing.T) {
	s := piped(t)
	s.uses(measureGoal, map[string]any{"kind": "seconds", "command": testsRun, "target": 0.000001})
	s.event(0, provider.TurnStarted{})
	s.panes[0].state = working
	s.answers("y")
	if s.nar().f.Before != nil {
		t.Fatal("it was measured while an agent worked")
	}
	s.panes[0].state = ready
	s.do(ranMsg(func() tea.Cmd { return nil }))
	s.at(bottleneck.Looking)
	if n := len(s.nar().f.Before.Values); n != 3 {
		t.Errorf("%d runs", n)
	}
}
