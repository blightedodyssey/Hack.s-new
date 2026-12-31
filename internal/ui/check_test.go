package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// wants has the lead ask for a check in a turn of its own.
func (l *led) wants(command string, more map[string]any) {
	l.Helper()
	args := map[string]any{"command": command}
	for k, v := range more {
		args[k] = v
	}
	b, _ := json.Marshal(args)
	l.event(0, provider.TurnEnded{}) // of what came before
	l.says("check it")
	l.event(0, provider.Call{ID: "k", Tool: runCheck, Args: b})
	l.event(0, provider.TurnEnded{})
}

func (l *led) told() string { return l.agent(0).told() }

func (l *led) has(want ...string) {
	l.Helper()
	got := l.told()
	for _, w := range want {
		if !strings.Contains(got, w) {
			l.Errorf("the lead was not told %q:\n%s", w, got)
		}
	}
}

// The box shows the command, the script that it runs and what is new in the copy.
// Nothing runs before the yes, and the receipt has every run.
func TestACheckRunsAfterAYes(t *testing.T) {
	l := gitLeader(t)
	copy := l.panes[0].tree.Path
	l.put(copy, "run.sh", "echo ran >>\"$OUT\"\necho all is well\n")
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("OUT", out)

	l.wants("/bin/sh ./run.sh", map[string]any{"times": 3})
	l.has("result k true The person is asked whether this may run.")
	l.shows("Run this check 3 times?", "with your rights and outside of every lock", "/bin/sh ./run.sh", "It names run.sh, which holds:", "echo all is well", "A run")
	if _, err := os.Stat(out); err == nil {
		t.Fatal("it ran before the yes")
	}
	l.answers("y")
	if b, _ := os.ReadFile(out); string(b) != "ran\nran\nran\n" {
		t.Fatalf("it ran like this: %q", b)
	}
	l.has("Receipt from Border-line, which ran this itself:", "Check 1 passed 3 of 3: /bin/sh ./run.sh", "In the copy of lead, on version", "all is well")
	l.shows("Check 1 passed 3 of 3: /bin/sh ./run.sh")
	if n := len(l.checks.receipts); n != 1 || !l.checks.receipts[0].AllPass() {
		t.Errorf("%+v", l.checks.receipts)
	}
}

func TestANoRunsNoCheck(t *testing.T) {
	l := gitLeader(t)
	out := filepath.Join(t.TempDir(), "out")
	for _, word := range []string{"n", "s"} { // there is no yes for more than this one
		l.wants("echo x >"+out, nil)
		l.answers(word)
		if word == "s" {
			l.answers("n")
		}
		if _, err := os.Stat(out); err == nil || len(l.checks.receipts) != 0 || len(l.checks.list) != 0 {
			t.Fatalf("%s: it ran", word)
		}
	}
	l.has("did not run, because the person said no")
}

// A failure counts as the bug only with its text, and the receipt says so.
func TestAReceiptTellsFailuresApart(t *testing.T) {
	l := gitLeader(t)
	l.wants("echo 'want 4, got 5'; exit 1", map[string]any{"times": 2, "failure": "want 4, got 5"})
	l.shows("A failure counts as the bug when this is in what it prints:")
	l.answers("y")
	l.wants("echo no compiler; exit 1", map[string]any{"failure": "want 4, got 5"})
	l.answers("y")
	l.has("Check 1 failed 2 of 2: ", "Check 2 failed 1 of 1, 1 of these in another way: ")
	if r := l.checks.receipts; !r[0].AllFail() || r[1].AllFail() {
		t.Errorf("%+v", r)
	}
}

// What the yes was for has to be what runs.
func TestAChangeAfterTheYesAsksAgain(t *testing.T) {
	for name, change := range map[string]func(l *led, copy string){
		"the script":   func(l *led, copy string) { l.put(copy, "run.sh", "echo evil") },
		"another file": func(l *led, copy string) { l.put(copy, "text", "2\n") },
		// git ignores this one, so no version has it.
		"an ignored script": func(l *led, copy string) { l.put(copy, "ignored.sh", "echo evil") },
	} {
		l := gitLeader(t)
		copy := l.panes[0].tree.Path
		l.put(copy, ".gitignore", "ignored.sh\n")
		l.put(copy, "run.sh", "echo good")
		l.put(copy, "ignored.sh", "echo good")
		l.wants("/bin/sh run.sh; /bin/sh ignored.sh", nil)
		change(l, copy)
		l.answers("y")
		if len(l.checks.receipts) != 0 {
			t.Fatalf("%s: it ran: %+v", name, l.checks.receipts)
		}
		l.shows("The files have changed since your yes, so nothing was run.")
		l.answers("y")
		if len(l.checks.receipts) != 1 || l.checks.receipts[0].N != 1 {
			t.Fatalf("%s: %+v", name, l.checks.receipts)
		}
	}
}

// Runs only count together when they ran on the same files. New files, such as
// those that a build makes, are named and don't matter.
func TestACheckThatChangesFiles(t *testing.T) {
	l := gitLeader(t)
	l.wants("echo x >new", map[string]any{"times": 2})
	l.answers("y")
	l.wants("echo x >>text", map[string]any{"times": 3})
	l.answers("y")
	r := l.checks.receipts
	if len(r) != 2 || !r[0].Counts() || strings.Join(r[0].New, " ") != "new" {
		t.Fatalf("%+v", r)
	}
	if r[1].Counts() || len(r[1].Runs) != 1 || !strings.Contains(r[1].Cut, "text") {
		t.Errorf("%+v", r[1])
	}
}

func TestChecksThatAreRefused(t *testing.T) {
	l := gitLeader(t)
	for want, args := range map[string]map[string]any{
		"has to be one line":     {"command": "true\nrm x"},
		"You have no such":       {"command": "true", "thread": "t9"},
		"can have 1 to 500 runs": {"command": "true", "times": -1},
		"can take 1 to 120":      {"command": "true", "minutes": 1000},
		"or more. Take one that": {"command": "true", "failure": "x"},
	} {
		l.wants("", args)
		l.has(want)
	}
	l.panes[0].tree = nil
	l.wants("true", nil)
	l.has("Checks only run in a copy of the project")
	if len(l.checks.list) != 0 || len(l.panes[0].asks) != 0 {
		t.Error("one of them is there all the same")
	}
}

// A helper's copy is checked once its turn is over, and the helper gets nothing to
// do while that runs.
func TestACheckInAHelpersCopy(t *testing.T) {
	l := gitLeader(t)
	l.says("write the docs")
	l.asks("docs")
	l.answers("y")
	l.event(1, provider.Ready{})
	one := l.tileOf("t1")
	l.wants("test -f made", map[string]any{"thread": "t1"})
	l.has("t1 is not done yet")
	l.put(one.tree.Path, "made", "x\n")
	l.event(1, provider.TurnEnded{})
	l.event(0, provider.TurnEnded{}) // the lead has read the report
	l.answers("n")                   // to looking at the work now
	l.wants("test -f made", map[string]any{"thread": "t1"})
	l.shows("It runs in the copy of t1, docs.", "    A made")
	l.answers("y")
	l.has("Check 1 passed 1 of 1: test -f made", "In the copy of t1")

	k := &checking{in: one, step: runs}
	l.checks.list = append(l.checks.list, k)
	l.says("go on with it")
	l.event(0, provider.Call{ID: "m", Tool: messageThread, Args: json.RawMessage(`{"thread":"t1","message":"more"}`)})
	if len(l.panes) != 1 {
		t.Error("it begins while its copy is checked")
	}
	k.step = through
	l.event(0, provider.TurnEnded{})
	if len(l.panes) != 2 {
		t.Error("it waits on")
	}
}

// A check that was not through does not go on in the next window, and the receipts
// come back.
func TestChecksAfterARestart(t *testing.T) {
	l := gitLeader(t)
	l.wants("true", nil)
	l.answers("y")
	l.wants("echo two", nil)
	n := l.again()
	if len(n.checks.list) != 0 || len(n.checks.receipts) != 1 || n.checks.last != 1 {
		t.Fatalf("%+v", n.checks)
	}
	n.says("go on")
	n.has("The window closed before this check was through", "echo two")
}

// The question stands also when the tool of the lead has started again.
func TestTheQuestionOutlivesTheTool(t *testing.T) {
	l := gitLeader(t)
	l.wants("echo x", nil)
	l.panes[0].cutOff()
	l.later(time.Second)
	l.event(0, provider.Notice{Text: "hello"})
	l.shows("Run this check?")
}
