package ui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/casefile"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// scene is a project with a bug, and a case about it.
type scene struct {
	*led
	calls int
}

const (
	testLine  = "/bin/sh test.sh"
	testFile  = ". ./calc.sh\n[ \"$sum\" = 4 ] && exit 0\necho \"want 4, got $sum\"\nexit 1\n"
	otherLine = "/bin/sh others.sh"
)

func (s *scene) git(args ...string) {
	s.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=x", "-c", "user.email=x@localhost"}, args...)...)
	cmd.Dir = s.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		s.Fatalf("%v\n%s", err, out)
	}
}

func (s *scene) commit(title, calc string) {
	s.Helper()
	s.put(s.dir, "calc.sh", calc)
	s.git("add", "-A")
	s.git("commit", "-qm", title, "--allow-empty")
}

// inCase opens a case in a project with these versions of calc.sh, the oldest first.
func inCase(t *testing.T, versions ...string) *scene {
	t.Helper()
	s := &scene{led: gitLeader(t)}
	s.put(s.dir, "others.sh", ". ./calc.sh\n[ \"$name\" = calc ] || { echo no name; exit 1; }\n")
	if len(versions) == 1 { // there is no history
		s.put(s.dir, "calc.sh", versions[0])
		s.git("add", "-A")
		s.git("commit", "-q", "--amend", "-m", "all")
		versions = nil
	}
	for i, v := range versions {
		s.commit("version "+string(rune('a'+i)), v)
	}
	base, err := worktree.Start(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := worktree.Planned(s.dir, base, config.DataDir(), s.sess.ID, "claude-lead").Create()
	if err != nil {
		t.Fatal(err)
	}
	s.panes[0].tree, s.panes[0].dir = &tree, tree.Path
	s.cfg.ProofRuns = 3
	s.opens("t1")
	return s
}

// opens begins a case, with this thread as the detective.
func (s *scene) opens(who crew.Who) {
	s.Helper()
	s.keys("ctrl+]", "j")
	s.pick("Detective")
	s.shows("What goes wrong?")
	s.write("two and two make five")
	s.pick("Go on")
	s.shows("Open a case?", "two and two make five", "The detective is told:", "Do not fix anything")
	s.reads()
	s.pick("Open the case")
	if s.modes.on != detectiveKey || s.det().c.Detective != string(who) {
		s.Fatalf("no case: %q\n%s", s.modes.on, s.screen())
	}
	s.event(s.index(s.tileOf(who)), provider.Ready{})
}

// reads scrolls a box to its end.
func (s *scene) reads() {
	for range 12 {
		s.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
		s.screen()
	}
	s.later(time.Second)
}

func (s *scene) det() *detective { return s.modes.begun[detectiveKey].(*detective) }

func (s *scene) copyOf(who crew.Who) string { return s.tileOf(who).tree.Path }

// ends has the thread do something in its copy, and end its turn.
func (s *scene) ends(who crew.Who, files map[string]string) {
	s.Helper()
	for name, text := range files {
		s.put(s.copyOf(who), name, text)
	}
	i := s.index(s.tileOf(who))
	s.event(i, provider.TextDone{ID: "x", Text: "I did it."})
	s.event(i, provider.TurnEnded{})
}

// uses has the lead use a tool, in a turn of its own, and returns the answer.
func (s *scene) uses(tool string, args map[string]any) string {
	s.Helper()
	s.calls++
	id := "u" + string(rune('A'+s.calls))
	b, _ := json.Marshal(args)
	s.event(0, provider.Call{ID: id, Tool: tool, Args: b})
	_, got, _ := strings.Cut(s.told(), "result "+id+" ")
	got, _, _ = strings.Cut(got, "\n")
	s.event(0, provider.TurnEnded{})
	return got
}

// idle ends the turns of the lead, until nothing is left to tell it.
func (s *scene) idle() {
	for range 5 {
		if s.panes[0].state != working {
			return
		}
		s.event(0, provider.TurnEnded{})
	}
}

func (s *scene) fails() {
	s.Helper()
	s.ends("t1", map[string]string{"test.sh": testFile})
	s.uses(proveIt, map[string]any{"proof": "fails", "command": testLine, "failure": "want 4, got"})
	s.shows("to see whether it shows the bug every time?", testLine)
	s.answers("y")
}

func (s *scene) undoes(files map[string]string) {
	s.Helper()
	s.uses(messageThread, map[string]any{"thread": "t1", "message": "switch it off"})
	s.event(s.index(s.tileOf("t1")), provider.Ready{})
	s.ends("t1", files)
	s.uses(proveIt, map[string]any{"proof": "undone", "why": "It adds one too many.", "others": otherLine})
}

const (
	good = "name=calc\nsum=4\n"
	bad  = "name=calc\nsum=5\n"
)

// The whole way: a bug, a test, clues, three proofs, the person's yes, the fix, into
// the folder, and out again.
func TestACaseFromTheBugToTheFix(t *testing.T) {
	s := inCase(t, good, good+"# note\n", bad, bad+"# more\n")
	if got := s.uses(startThreads, map[string]any{"threads": []map[string]string{{"title": "fix", "task": "fix it"}}}); !strings.Contains(got, "false The cause is not proven yet") {
		t.Fatal(got)
	}
	s.event(s.index(s.tileOf("t1")), provider.ToolStarted{ID: "r", Title: "Read calc.sh"})
	s.event(s.index(s.tileOf("t1")), provider.ToolDone{ID: "r", OK: true, Output: "sum=5"})
	s.fails()
	if c := s.det().c; !c.Fails.Done || len(c.Test.Files) != 1 || c.Test.Files[0] != "test.sh" {
		t.Fatalf("%+v\n%s", c, s.told())
	}
	s.heard("Proof 1 is there. The test showed the bug in 3 of 3 runs, each time in the same way.")

	if got := s.uses(pinClue, map[string]any{"text": "I know that it is the cache", "suspect": "the cache"}); !strings.Contains(got, "false Nothing was done: a card needs a receipt") {
		t.Error(got)
	}
	if got := s.uses(pinClue, map[string]any{"text": "It says five", "suspect": "the sum", "step": "calc.sh"}); !strings.Contains(got, "true Clue 1 is on the board. Behind it: Border-line saw t1 do this") {
		t.Error(got)
	}
	if got := s.uses(pinClue, map[string]any{"text": "It fails without a cache too", "suspect": "the cache", "against": true, "check": 1}); !strings.Contains(got, "true Clue 2") {
		t.Error(got)
	}
	s.uses(crossOut, map[string]any{"suspect": "the cache", "why": "there is none in the test"})

	s.uses(proveIt, map[string]any{"proof": "began"})
	s.shows("Run the test on older versions?", "test.sh")
	s.answers("y")
	if c := s.det().c; !c.Began.Done || !strings.Contains(c.Began.Says, "“version c”") {
		t.Fatalf("%+v\n%s", c.Began, s.told())
	}
	if left, _ := os.ReadDir(filepath.Join(config.DataDir(), "older")); len(left) > 0 {
		t.Error("older versions were left behind")
	}
	s.keys("ctrl+]", "j")
	s.pick("Show the clue board")
	s.shows("PROOF BEFORE FIX", "[x] It fails every time.", "[x] When it started.", "[ ] Without the cause", "Ruled out", "the cache", "Clue 2, against", "2 clues")
	s.pick("Open clue 1")
	s.shows("Read calc.sh", "sum=5")
	s.keys("esc")
	s.keys("esc")

	s.undoes(map[string]string{"calc.sh": good + "# more\n"})
	s.shows("Run the test without the suspect lines?", "sum=5", "sum=4")
	s.answers("y")
	c := s.det().c
	if !c.Proven() || c.Step != casefile.Asking || c.Cause.Where != "calc.sh:2" {
		t.Fatalf("%+v\n%s", c, s.told())
	}
	if b, _ := os.ReadFile(filepath.Join(s.copyOf("t1"), "calc.sh")); string(b) != bad+"# more\n" {
		t.Errorf("the lines are not back: %s", b)
	}
	s.shows("Cause proven: calc.sh:2. Fix it now?")
	if _, ok := s.crew.Task(2); ok {
		t.Fatal("the fix began without a yes")
	}
	s.reads()
	s.answers("1")
	if c.Step != casefile.Fixing || c.Fixer != "t2" {
		t.Fatalf("%+v\n%s", c, s.screen())
	}
	fixer := s.tileOf("t2")
	s.event(s.index(fixer), provider.Ready{})
	if _, err := os.Stat(filepath.Join(fixer.tree.Path, "test.sh")); err != nil {
		t.Fatal("the fix has no test: ", err)
	}
	s.ends("t2", map[string]string{"calc.sh": good + "# more\n"})
	s.shows("Run the tests on the fix?", testLine, otherLine)
	s.answers("y")
	if c.Step != casefile.Held {
		t.Fatalf("%+v\n%s", c, s.told())
	}
	s.idle()
	s.shows("The fix holds. Look at it, to put it into your folder?")
	s.answers("y")
	s.reads()
	s.shows("calc.sh", "test.sh")
	s.agree()
	if b, _ := os.ReadFile(filepath.Join(s.dir, "calc.sh")); string(b) != good+"# more\n" {
		t.Fatalf("%s\n%s", b, s.screen())
	}
	if s.modes.on != "" {
		t.Error("the case is still open")
	}
	s.keys("ctrl+]", "x")
	s.agree()
	if b, _ := os.ReadFile(filepath.Join(s.dir, "calc.sh")); string(b) != bad+"# more\n" {
		t.Errorf("it is not out again: %s\n%s", b, s.screen())
	}
}

// proven has all three proofs, and the question about the fix is open.
func (s *scene) proven() {
	s.Helper()
	s.fails()
	s.uses(proveIt, map[string]any{"proof": "began"})
	s.answers("y")
	s.undoes(map[string]string{"calc.sh": good})
	s.answers("y")
	if s.det().c.Step != casefile.Asking {
		s.Fatalf("%+v\n%s", s.det().c, s.told())
	}
}

// fixes answers yes to the fix, and has it done like this.
func (s *scene) fixes(files map[string]string) {
	s.Helper()
	s.idle()
	s.reads()
	s.answers("1")
	p := s.tileOf("t2")
	if p == nil {
		s.Fatalf("no fix:\n%s", s.screen())
	}
	s.event(s.index(p), provider.Ready{})
	s.ends("t2", files)
	s.idle()
	s.answers("y")
}

// A bug that is not in the test stays open, and nobody fixes anything.
func TestABugThatNeverShows(t *testing.T) {
	s := inCase(t, good)
	s.fails()
	if c := s.det().c; c.Fails.Done || c.Stamp() != "NOT SEEN YET" || len(c.Tried) != 1 {
		t.Fatalf("%+v", c)
	}
	s.heard("The test did not show the bug, so it is not seen yet.")
	for _, proof := range []string{"began", "undone"} {
		if got := s.uses(proveIt, map[string]any{"proof": proof, "why": "x"}); !strings.Contains(got, "false First a test has to show the bug.") {
			t.Error(got)
		}
	}
}

// A bug that comes only sometimes needs more runs before it counts as gone.
func TestABugThatComesSometimes(t *testing.T) {
	count := filepath.Join(t.TempDir(), "count")
	t.Setenv("COUNT", count)
	if err := os.WriteFile(count, []byte("0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := inCase(t, bad)
	s.ends("t1", map[string]string{"test.sh": "read n <\"$COUNT\"; n=$((n+1)); echo $n >\"$COUNT\"\n. ./calc.sh\n[ \"$sum\" = 4 ] || [ $((n%3)) != 0 ] && exit 0\necho \"want 4, got $sum\"\nexit 1\n"})
	s.uses(proveIt, map[string]any{"proof": "fails", "command": testLine, "failure": "want 4, got"})
	s.answers("y")
	s.shows("It fails only sometimes. Run it 20 times, to see how often?")
	s.answers("y")
	c := s.det().c
	if !c.Fails.Done || c.Test.Failed != 6 || c.Test.Need(3) != 13 {
		t.Fatalf("%+v\n%s", c.Test, s.told())
	}
	s.heard("in 6 of 20 runs, so it comes only sometimes. It counts as gone after 13 runs in a row that pass.")
	s.undoes(map[string]string{"calc.sh": good})
	s.shows("Border-line runs the test 13 times without them")
	s.answers("y")
	if !c.Undone.Done {
		t.Errorf("%s", s.told())
	}
}

// Without history the second proof can't be had. Then it is a strong suspicion, and
// the question about the fix says what is missing.
func TestNoHistoryIsNoProof(t *testing.T) {
	s := inCase(t, bad)
	s.fails()
	s.uses(proveIt, map[string]any{"proof": "began"})
	c := s.det().c
	if c.Began.Done || !c.Began.Cannot {
		t.Fatalf("%+v", c.Began)
	}
	s.undoes(map[string]string{"calc.sh": good})
	s.answers("y")
	if c.Stamp() != "STRONG SUSPICION" || c.Proven() {
		t.Fatal(c.Stamp())
	}
	s.idle()
	s.shows("Strong suspicion: calc.sh:2. Fix it all the same?", "What is missing:", "the project has no older version")
	s.reads()
	s.answers("3")
	if c.Step != casefile.Looking || c.Undone.Done || !c.Fails.Done {
		t.Errorf("%+v", c)
	}
}

func TestABugThatWasAlwaysThere(t *testing.T) {
	s := inCase(t, bad, bad+"# a\n", bad+"# b\n")
	s.fails()
	s.uses(proveIt, map[string]any{"proof": "began"})
	s.answers("y")
	if c := s.det().c; !c.Began.Done || !strings.Contains(c.Began.Says, "It was always there.") || !strings.Contains(c.Began.Says, "“version a”") {
		t.Fatalf("%+v\n%s", c.Began, s.told())
	}
}

// Switching something off that is not the cause proves nothing, and neither does a
// change of the test.
func TestTheWrongSuspect(t *testing.T) {
	s := inCase(t, bad)
	s.fails()
	s.uses(proveIt, map[string]any{"proof": "undone", "why": "x"})
	s.heard("Nothing is switched off in the detective's copy")
	s.undoes(map[string]string{"others.sh": "exit 0\n"})
	s.answers("y")
	c := s.det().c
	if c.Undone.Done || c.Standing() != 1 || !strings.Contains(c.Clues[0].Text, "Without others.sh:1 the bug is still there") {
		t.Fatalf("%+v\n%s", c, s.told())
	}
	s.undoes(map[string]string{"test.sh": "exit 0\n"})
	s.heard("The files of the test were changed too, so this proves nothing: test.sh.")
	if c.Undone.Done || s.det().open != nil || len(s.checks.list) != 0 {
		t.Error("it went on")
	}
}

// A fix that breaks something else does not hold, and after two of them the person
// says how it goes on.
func TestAFixThatDoesNotHold(t *testing.T) {
	s := inCase(t, good, bad)
	s.proven()
	s.fixes(map[string]string{"calc.sh": "sum=4\n"}) // the name is gone
	c := s.det().c
	if c.Step != casefile.Fixing || c.Failed != 1 || c.Clues[len(c.Clues)-1].Text != "Fix 1 did not hold" {
		t.Fatalf("%+v\n%s", c, s.told())
	}
	s.heard("The project's other tests passed before the fix, and fail with it")
	s.uses(messageThread, map[string]any{"thread": "t2", "message": "the name is gone"})
	s.event(s.index(s.tileOf("t2")), provider.Ready{})
	s.ends("t2", map[string]string{"test.sh": "exit 0\n"})
	if c.Failed != 2 {
		t.Fatalf("%+v\n%s", c, s.told())
	}
	s.idle()
	s.shows("2 fixes did not hold. How shall it go on?")
	s.answers("2")
	if c.Step != casefile.Looking || c.Undone.Done {
		t.Errorf("%+v", c)
	}
	if b, _ := os.ReadFile(filepath.Join(s.dir, "calc.sh")); string(b) != bad {
		t.Errorf("the folder has changed: %s", b)
	}
}

// The other tests may fail with the fix when they did before.
func TestOtherTestsThatFailedBefore(t *testing.T) {
	s := inCase(t, "sum=4\n", "sum=5\n")
	s.fails()
	s.uses(proveIt, map[string]any{"proof": "began"})
	s.answers("y")
	s.undoes(map[string]string{"calc.sh": "sum=4\n"})
	s.answers("y")
	s.fixes(map[string]string{"calc.sh": "sum=4\n"})
	c := s.det().c
	if c.Step != casefile.Fixing {
		t.Fatalf("nobody was asked: %+v\n%s", c, s.told())
	}
	if b, _ := os.ReadFile(filepath.Join(s.copyOf("t2"), "calc.sh")); string(b) != "sum=4\n" || c.Away != "" {
		t.Fatalf("the fix is not back: %q", b)
	}
	s.shows("The project's other tests failed before the fix too.", "no name")
	s.reads()
	s.answers("y")
	if c.Step != casefile.Held {
		t.Fatalf("%+v\n%s", c, s.told())
	}
}

// Only new files are the test. A change to the project itself would go over the older
// versions, and into the fix.
func TestTheTestIsInNewFiles(t *testing.T) {
	s := inCase(t, good, bad)
	s.ends("t1", map[string]string{"test.sh": testFile, "calc.sh": bad + "# debug\n"})
	s.uses(proveIt, map[string]any{"proof": "fails", "command": testLine, "failure": "want 4, got"})
	s.heard("Files of the project itself are changed in the detective's copy, so no proof can begin there: calc.sh.")
	if s.det().c.Fails.Done || len(s.checks.list) > 0 {
		t.Error("it went on")
	}
}

// What goes into the folder is what was tested. A copy that changes after that, or
// while the person looks at it, is looked at again.
func TestTheFixIsTheOneThatWasTested(t *testing.T) {
	s := inCase(t, good, bad)
	s.ends("t1", nil)
	s.uses(proveIt, map[string]any{"proof": "fails", "look": "the button is green"})
	s.answers("y")
	s.uses(proveIt, map[string]any{"proof": "began"})
	s.undoes(map[string]string{"calc.sh": good})
	s.answers("n")
	s.answers("y")
	s.idle()
	s.reads()
	s.answers("1")
	s.event(s.index(s.tileOf("t2")), provider.Ready{})
	s.ends("t2", map[string]string{"calc.sh": good})
	s.idle()
	s.shows("With the fix, is it still wrong?")
	s.put(s.copyOf("t2"), "calc.sh", "sum=666\n")
	s.answers("n")
	c := s.det().c
	if c.Step != casefile.Fixing {
		t.Fatalf("it holds, and nobody has looked at it: %+v", c)
	}
	s.heard("The fix changed while the person looked at it")
	for who, act := range map[crew.Who]string{"t2": "keep", crew.Lead: "keep", "t1": "handoff"} {
		if s.det().refuses(s.tileOf(who), act) == "" {
			t.Errorf("%s of %s is allowed", act, who)
		}
	}
}

// The end of the mode takes its questions along, so no fix begins without it.
func TestNothingGoesOnWithoutTheMode(t *testing.T) {
	s := inCase(t, good, bad)
	s.proven()
	s.idle()
	s.shows("Fix it now?")
	s.do(ranMsg(func() tea.Cmd { return s.pauseMode() }))
	if n := len(s.panes[0].asks); n > 0 || s.modes.on != "" {
		t.Fatalf("%d questions are left", n)
	}
	s.do(ranMsg(func() tea.Cmd { return s.modeOn(detectiveKey, nil) }))
	s.idle()
	s.shows("Fix it now?")
	s.do(ranMsg(func() tea.Cmd { return s.endMode(detectiveKey) }))
	if n := len(s.panes[0].asks); n > 0 || len(s.crew.Tasks()) != 1 {
		t.Errorf("%d questions are left", n)
	}
}

// Without the thread that fixes it, the person is asked again.
func TestTheFixIsLost(t *testing.T) {
	s := inCase(t, good, bad)
	s.proven()
	s.idle()
	s.reads()
	s.answers("1")
	s.event(s.index(s.tileOf("t2")), provider.Ready{})
	s.ends("t2", map[string]string{"calc.sh": good})
	s.answers("n") // the tests don't run
	s.tileOf("t2").tree = nil
	s.idle()
	s.deal()
	if c := s.det().c; c.Step != casefile.Asking || c.Fixer != "" {
		t.Fatalf("%+v\n%s", c, s.told())
	}
	s.idle()
	s.shows("Fix it now?")
}

// The case comes back with the window, and the question about the fix is asked again:
// no yes is remembered.
func TestACaseIsSaved(t *testing.T) {
	s := inCase(t, good, bad)
	s.proven()
	was, _ := json.Marshal(s.det().c)
	n := &scene{led: s.again()}
	if n.modes.on != detectiveKey {
		t.Fatal(n.modes.on)
	}
	if now, _ := json.Marshal(n.det().c); string(now) != string(was) {
		t.Errorf("%s\n%s", was, now)
	}
	n.deal()
	if n.det().open == nil || n.det().open.id != "fix" || len(n.crew.Tasks()) != 1 {
		t.Errorf("%+v", n.det().open)
	}
	for _, b := range []string{`{}`, `7`, `{"case":{"words":"x","detective":"t1","step":"fixing"}}`, `{"case":{"words":"x","detective":"t1","step":"looking","undone":{"done":true}}}`} {
		if (&detective{clerk: clerk{a: s.App}}).load(json.RawMessage(b)) == nil {
			t.Errorf("it took %s", b)
		}
	}
}

// What no command can show, the person looks at. It never becomes more than a strong
// suspicion.
func TestThePersonIsTheTest(t *testing.T) {
	s := inCase(t, good, bad)
	s.ends("t1", nil)
	s.uses(proveIt, map[string]any{"proof": "fails", "look": "the button is green"})
	s.shows("Is it wrong?", "the button is green", s.copyOf("t1"))
	s.answers("y")
	s.uses(proveIt, map[string]any{"proof": "began"})
	s.undoes(map[string]string{"calc.sh": good})
	s.shows("Without these lines, is it still wrong?", "sum=4")
	s.answers("n")
	s.shows("The lines are back. Is it wrong again?")
	s.answers("y")
	c := s.det().c
	if c.Stamp() != "STRONG SUSPICION" || c.Fails.Seen[0].What != "Seen by you" {
		t.Fatalf("%+v\n%s", c, s.told())
	}
	s.fixes(map[string]string{"calc.sh": good})
	if c.Step == casefile.Held {
		t.Fatal("it holds although it is still wrong")
	}
}

// A free hand for more threads is none for a fix, and an answer that runs nothing
// leaves the case as it was.
func TestNoFixWithoutTheYes(t *testing.T) {
	s := inCase(t, good, bad)
	s.ends("t1", map[string]string{"test.sh": testFile})
	s.uses(proveIt, map[string]any{"proof": "fails", "command": testLine, "failure": "want 4, got"})
	s.answers("n")
	c := s.det().c
	if c.Fails.Done || len(s.checks.receipts) != 0 {
		t.Fatalf("%+v", c)
	}
	s.idle()
	s.setFocus(true, 0)
	if why := s.det().refuses(s.tileOf("t1"), "keep"); why == "" {
		t.Error("the experiments can go into the folder")
	}
	if got := s.uses(startThreads, map[string]any{"threads": []map[string]string{{"title": "fix", "task": "fix it"}}}); !strings.Contains(got, "false The cause is not proven yet") || len(s.crew.Tasks()) != 1 {
		t.Error(got)
	}
	s.proven()
	s.idle()
	s.reads()
	s.answers("2")
	if s.modes.on != "" || len(s.crew.Tasks()) != 1 {
		t.Errorf("after a no: %q, %d threads", s.modes.on, len(s.crew.Tasks()))
	}
	// Outside of a case the person lets the lead start more without a question. In the
	// next case that starts nothing either.
	s.says("the docs")
	s.asks("docs")
	s.answers("s")
	s.event(s.index(s.tileOf("t2")), provider.Ready{})
	s.event(s.index(s.tileOf("t2")), provider.TurnEnded{})
	s.idle()
	s.opens("t3")
	s.ends("t3", nil)
	if got := s.uses(startThreads, map[string]any{"threads": []map[string]string{{"title": "fix", "task": "fix it"}}}); !strings.Contains(got, "false The cause is not proven yet") || len(s.crew.Tasks()) != 3 {
		t.Errorf("%s, %d threads", got, len(s.crew.Tasks()))
	}
}

// The fix is in the lead's copy when the window closes. In the next one it is still the
// fix, and no change of the lead's own. One that the lead did make is named.
func TestTheFixIsStillTheFixAfterAReopen(t *testing.T) {
	s := inCase(t, good, bad)
	s.proven()
	s.fixes(map[string]string{"calc.sh": good})
	s.idle()
	s.shows("The fix holds. Look at it, to put it into your folder?")
	reopen := func(s *scene) *scene {
		n := &scene{led: s.again()}
		n.event(0, provider.Ready{})
		n.idle()
		n.deal()
		n.shows("The fix holds. Look at it, to put it into your folder?")
		return n
	}
	const own = "had changes of its own before the fix came"
	n := reopen(s)
	if got := n.screen(); strings.Contains(got, own) {
		t.Errorf("the fix counts as a change of the lead's own:\n%s", got)
	}
	n.put(n.panes[0].tree.Path, "mine.txt", "x\n")
	n = reopen(n)
	n.shows(own, "mine.txt")
	if got := n.screen(); strings.Contains(got, "calc.sh, ") {
		t.Errorf("the fix is named too:\n%s", got)
	}
}

// A fix that changed after its test, before it went anywhere, begins anew: no result
// from before is left that could stand for it.
func TestAChangedFixIsTestedAgain(t *testing.T) {
	s := inCase(t, good, bad)
	s.proven()
	s.fixes(map[string]string{"calc.sh": good})
	c := s.det().c
	if c.Step != casefile.Held || c.Tested == "" || s.det().handed {
		t.Fatalf("%s, tested %q", c.Step, c.Tested)
	}
	s.put(s.copyOf("t2"), "calc.sh", good+"# more\n") // while the lead still works
	s.idle()
	if c.Step != casefile.Fixing || c.Tested != "" {
		t.Errorf("%s, tested %q", c.Step, c.Tested)
	}
	s.heard("The fix has changed since it was tested, so Border-line tests it again.")
	s.shows("Run the tests on the fix?")
}
