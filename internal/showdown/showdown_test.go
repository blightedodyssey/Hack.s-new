package showdown

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)

func fight(together bool) *Fight {
	return New("  add a test  ", together, Fighter{Agent: "claude", Number: 2}, Fighter{Agent: "codex", Number: 2, Model: "x"})
}

// One after the other, the right one gets the job only once the left one is
// over, and the left one's result stays hidden until then.
func TestOneAfterTheOther(t *testing.T) {
	f := fight(false)
	if got := f.Start(t0); !slices.Equal(got, []Side{Left}) {
		t.Fatalf("first %v", got)
	}
	if got := f.Start(t0); len(got) != 0 {
		t.Fatalf("again %v", got)
	}
	if f.Words() != "add a test" {
		t.Errorf("%q", f.Words())
	}
	f.End(Left, Done, "I added it", "", t0.Add(time.Minute))
	if !f.Hidden(Left) || f.Hidden(Right) {
		t.Error("the first result is not hidden")
	}
	if got := f.Start(t0.Add(time.Minute)); !slices.Equal(got, []Side{Right}) {
		t.Fatalf("then %v", got)
	}
	f.End(Right, Done, "Me too", "", t0.Add(3*time.Minute))
	if f.Stage != Judging || f.Hidden(Left) {
		t.Errorf("%s", f.Stage)
	}
	if f.Fighters[Right].Took() != 2*time.Minute {
		t.Errorf("took %v", f.Fighters[Right].Took())
	}
	if c := f.Choices(); !slices.Equal(c, []Choice{LeftWins, RightWins, Neither, Rematch}) {
		t.Errorf("%v", c)
	}
}

func TestTogether(t *testing.T) {
	f := fight(true)
	if got := f.Start(t0); !slices.Equal(got, []Side{Left, Right}) {
		t.Fatalf("%v", got)
	}
	f.End(Right, Done, "", "", t0)
	if !f.Hidden(Right) {
		t.Error("whichever is first is hidden")
	}
}

// One that fails can't win, the other one can, and a rematch is there.
func TestOneFails(t *testing.T) {
	f := fight(false)
	f.Start(t0)
	f.End(Left, Failed, "", "The limit is used up", t0)
	f.Start(t0)
	f.End(Right, Done, "ok", "", t0)
	if c := f.Choices(); !slices.Equal(c, []Choice{RightWins, Neither, Rematch}) {
		t.Errorf("%v", c)
	}
	if err := f.Pick(LeftWins, ""); err == nil {
		t.Error("the one that failed won")
	}
	if err := f.Pick(RightWins, ""); err != nil || f.Stage != Keeping || f.Winner != Right {
		t.Errorf("%v %s %v", err, f.Stage, f.Winner)
	}
	f.Kept()
	if f.Stage != Over {
		t.Error(f.Stage)
	}
}

// A stop or a closed tile counts, but not after the end.
func TestStoppedAndGone(t *testing.T) {
	f := fight(true)
	f.Start(t0)
	f.End(Left, Stopped, "", "You stopped it.", t0)
	f.End(Left, Done, "late", "", t0) // a turn that ends after the stop
	if f.Fighters[Left].State != Stopped {
		t.Error("the end after a stop counted")
	}
	f.Gone(Right, "Its tile was closed.", t0)
	if f.Stage != Judging || f.Fighters[Right].Why != "Its tile was closed." {
		t.Errorf("%s %+v", f.Stage, f.Fighters[Right])
	}
	if c := f.Choices(); !slices.Equal(c, []Choice{Neither, Rematch}) {
		t.Errorf("%v", c)
	}
}

func TestNeither(t *testing.T) {
	f := fight(true)
	f.Start(t0)
	f.End(Left, Done, "", "", t0)
	f.End(Right, Done, "", "", t0)
	if err := f.Pick(Neither, ""); err != nil || f.Stage != Over {
		t.Fatal(err, f.Stage)
	}
	if err := f.Pick(Rematch, "x"); err == nil {
		t.Error("a pick after the end")
	}
}

// A rematch sends both the same one sentence, and starts over as before.
func TestRematch(t *testing.T) {
	f := fight(false)
	f.Start(t0)
	f.Tested(Left, "go test ./...", false)
	f.End(Left, Done, "a", "", t0)
	f.Start(t0)
	f.End(Right, Done, "b", "", t0)
	if err := f.Pick(Rematch, "  "); err == nil {
		t.Error("a rematch without a sentence")
	}
	if err := f.Pick(Rematch, "Keep it short."); err != nil {
		t.Fatal(err)
	}
	if f.Round() != 2 || f.Words() != "Keep it short." || f.Stage != Fighting {
		t.Errorf("%d %q %s", f.Round(), f.Words(), f.Stage)
	}
	for _, x := range f.Fighters {
		if x.State != Waiting || x.Said != "" || x.Tests != "" {
			t.Errorf("%+v", x)
		}
	}
	if x := f.Fighters[Right]; x.Agent != "codex" || x.Number != 2 || x.Model != "x" {
		t.Errorf("the fighter changed: %+v", x)
	}
	if got := f.Start(t0); !slices.Equal(got, []Side{Left}) {
		t.Errorf("%v", got)
	}
}

// One that worked when the window closed or the fight was paused waits, and goes on
// later. Only the time in which it worked counts.
func TestHold(t *testing.T) {
	f := fight(false)
	f.Start(t0)
	f.Asked(Left, 20*time.Second)
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	var g Fight
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	if err := g.Check(); err != nil {
		t.Fatal(err)
	}
	g.Hold(t0.Add(time.Minute))
	if x := g.Fighters[Left]; x.State != Waiting || !x.Held {
		t.Errorf("%+v", x)
	}
	g.End(Left, Stopped, "", "the turn that the pause stopped", t0)
	later := t0.Add(time.Hour)
	if got := g.Start(later); !slices.Equal(got, []Side{Left}) {
		t.Errorf("%v", got)
	}
	g.End(Left, Done, "x", "", later.Add(10*time.Second))
	if got := g.Fighters[Left].Took(); got != 50*time.Second {
		t.Error(got)
	}
}

// A fight from a file that somebody changed is not taken up.
func TestCheck(t *testing.T) {
	for name, change := range map[string]func(*Fight){
		"no job":             func(f *Fight) { f.Job = "" },
		"no stage":           func(f *Fight) { f.Stage = "x" },
		"over":               func(f *Fight) { f.Stage = Over },
		"nobody":             func(f *Fight) { f.Fighters[0].Agent = "" },
		"no state":           func(f *Fight) { f.Fighters[1].State = "x" },
		"judged too early":   func(f *Fight) { f.Stage = Judging },
		"a winner that lost": func(f *Fight) { f.Fighters[0].State, f.Fighters[1].State, f.Stage = Failed, Done, Keeping },
		"no such side":       func(f *Fight) { f.Winner = 2 },
	} {
		f := fight(false)
		change(f)
		if f.Check() == nil {
			t.Error(name)
		}
	}
}

func TestCountAndTests(t *testing.T) {
	a, r := Count([]byte("--- a/x\n+++ b/x\n@@\n-old\n+new\n+more\n same\n"))
	if a != 2 || r != 1 {
		t.Errorf("%d %d", a, r)
	}
	for _, s := range []string{"go test ./...", "$ cd x && go test -run X", "Run: npm test", "pytest -q", "cargo test", "make test"} {
		if !IsTest(s) {
			t.Errorf("%q is a test", s)
		}
	}
	for _, s := range []string{"go build", "cat testdata/x", "Edit tests.go", "gotest"} {
		if IsTest(s) {
			t.Errorf("%q is no test", s)
		}
	}
}

// What comes after the tests in a command can hide how they ended.
func TestTells(t *testing.T) {
	for s, want := range map[string]bool{
		"go test ./...": true, "cd x && go test ./...": true, "Run go test ./... 2>&1": true, "go test ./... | tail -5": false,
		"go test ./... || true": false, "go test ./...; echo done": false, "go test ./...\necho done": false, "make test && echo ok": true, "make test &": false,
	} {
		if Tells(s) != want {
			t.Errorf("%q", s)
		}
	}
}

func TestDifferenceNamesFactsOnly(t *testing.T) {
	n := [2]string{"Claude Code", "Codex"}
	s := [2]Stats{{Files: 3, Added: 60, Removed: 2, Tests: "go test", Passed: true, Done: true}, {Files: 1, Added: 4, Done: true}}
	d := Difference(n, s)
	for _, w := range []string{"Only Claude Code ran tests.", "Claude Code changed 62 lines, Codex 4."} {
		if !strings.Contains(d, w) {
			t.Errorf("%q has no %q", d, w)
		}
	}
	if strings.Contains(strings.ToLower(d), "better") || strings.Contains(strings.ToLower(d), "win") {
		t.Errorf("it judges: %q", d)
	}
	if d := Difference(n, [2]Stats{{Done: true}, {Done: false}}); !strings.Contains(d, "Codex did not finish.") || !strings.Contains(d, "Neither changed a file.") {
		t.Errorf("%q", d)
	}
}

// Lines that begin like a header count too, once they are inside the changed part.
func TestCountLinesLikeHeaders(t *testing.T) {
	a, r := Count([]byte("diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1,2 +1 @@\n--- old comment\n----\n+++i;\ndiff --git a/y b/y\n--- a/y\n+++ b/y\n@@ -0,0 +1 @@\n+y\n"))
	if a != 2 || r != 2 {
		t.Errorf("+%d -%d", a, r)
	}
}

// After && nobody can tell from a failure which part failed.
func TestTestsBeforeMore(t *testing.T) {
	for _, passed := range []bool{true, false} {
		f := New("x", false, Fighter{Agent: "a"}, Fighter{Agent: "b"})
		f.Start(time.Now())
		f.Tested(Left, "go test ./... && npm run build", passed)
		if x := f.Fighters[Left]; x.Passed != passed || x.Unsure == passed {
			t.Errorf("%+v", x)
		}
	}
}

// A pick can be taken back until the work is in the folder.
func TestBack(t *testing.T) {
	now := time.Now()
	f := New("x", true, Fighter{Agent: "a"}, Fighter{Agent: "b"})
	f.Start(now)
	f.End(Left, Done, "", "", now)
	f.End(Right, Done, "", "", now)
	if err := f.Pick(RightWins, ""); err != nil {
		t.Fatal(err)
	}
	f.Back()
	if f.Stage != Judging || f.Pick(LeftWins, "") != nil || f.Winner != Left {
		t.Errorf("%+v", f)
	}
}
