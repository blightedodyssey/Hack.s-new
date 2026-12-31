package bottleneck

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/check"
)

var seconds = Gauge{Kind: Seconds, Line: "sh start.sh", Target: 1, Others: "go test ./..."}

func took(list ...float64) (runs []check.Run) {
	for _, x := range list {
		runs = append(runs, check.Run{Took: time.Duration(x * float64(time.Second))})
	}
	return runs
}

// A change that is smaller than what the runs differ by is none.
func TestItMovedOnlyWhenItMovedMoreThanItWobbles(t *testing.T) {
	was := &Measure{Values: []float64{4, 4.1, 3.9, 4.2, 4}, Others: "ok"}
	for name, x := range map[string]struct {
		now  Measure
		want Verdict
	}{
		"much faster":  {Measure{Values: []float64{1, 1.1, 1, 1.2, 1}, Others: "ok"}, Better},
		"a little":     {Measure{Values: []float64{3.9, 3.8, 4, 3.9, 3.9}, Others: "ok"}, Same},
		"it wobbles":   {Measure{Values: []float64{1, 5, 3, 1, 1}, Others: "ok"}, Same},
		"slower":       {Measure{Values: []float64{6, 6, 6, 6, 6}, Others: "ok"}, Worse},
		"faster, but":  {Measure{Values: []float64{1, 1, 1, 1, 1}, Others: "failed"}, Broke},
		"not measured": {Measure{}, Same},
	} {
		if got := seconds.Compare(was, &x.now); got != x.want {
			t.Errorf("%s: %d, not %d", name, got, x.want)
		}
	}
	more := Gauge{Kind: Number, Line: "x", Target: 100, Higher: true}
	if more.Compare(&Measure{Values: []float64{10, 10}}, &Measure{Values: []float64{20, 20}}) != Better {
		t.Error("more is better, and it says no")
	}
	steps := Gauge{Kind: Steps, Steps: []Part{{"a", "a"}, {"b", "b"}, {"c", "c"}}}
	if steps.Compare(&Measure{Passed: []bool{true, false, false}}, &Measure{Passed: []bool{false, true, true}}) != Worse {
		t.Error("a step that passed is lost, and it calls that better")
	}
}

func TestAMeasurement(t *testing.T) {
	var m Measure
	if err := seconds.Add(&m, 0, took(3, 1, 2)); err != nil || m.Middle() != 2 || m.Wobble() != 2 {
		t.Errorf("%+v, %v", m, err)
	}
	if err := seconds.Add(&m, 1, []check.Run{{Exit: 1, Output: "no"}}); err != nil || m.Others != "failed" || m.Output != "no" {
		t.Errorf("%+v, %v", m, err)
	}
	if seconds.Reached(&Measure{Values: []float64{0.5}, Others: "failed"}) {
		t.Error("the goal is reached with tests that fail")
	}
	if seconds.Add(&Measure{}, 0, []check.Run{{Exit: 1}}) == nil || seconds.Add(&Measure{}, 0, []check.Run{{Cut: "stopped"}}) == nil {
		t.Error("the time of a command that failed counts")
	}
	for out, want := range map[string]float64{"building 3 files\n12.5 MB\n\n": 12.5, "-3": -3} {
		if got, err := Value(out); err != nil || got != want {
			t.Errorf("%q: %v, %v", out, got, err)
		}
	}
	for _, out := range []string{"", "none", "3 of 7"} {
		if _, err := Value(out); err == nil {
			t.Errorf("%q has a number", out)
		}
	}
}

func working() *Flow {
	f := New("it opens in under a second", []string{"dark mode"})
	g := seconds
	f.Gauge = &g
	f.Begin()
	f.Measured(Measure{Values: []float64{4}, Others: "ok", Version: strings.Repeat("a", 40)})
	if err := f.Name([]Card{{Title: "the cache", Why: "it waits", Seen: "check 1"}, {Title: "the fonts", Why: "slow", Seen: "check 2"}}, false, "leave it out"); err != nil {
		panic(err)
	}
	f.Pick(0)
	return f
}

func TestOneBottleneckAtATime(t *testing.T) {
	f := working()
	if f.Stage != Working || f.The().Title != "the cache" || strings.Join(f.NotNow, ",") != "dark mode,the fonts" {
		t.Fatalf("%+v", f)
	}
	f.After = &Measure{Values: []float64{2}, Others: "ok", Version: strings.Repeat("b", 40)}
	f.Kept()
	if f.Stage != Next || len(f.Done) != 1 || f.Done[0].From != "4.00 s" {
		t.Errorf("%+v", f)
	}
	f = working()
	f.After = &Measure{Values: []float64{0.5}, Others: "ok", Version: strings.Repeat("b", 40)}
	if f.Kept(); f.Stage != Reached {
		t.Errorf("the goal is reached, and it is at %s", f.Stage)
	}
	f = working()
	if f.Dropped("it did not move"); f.Stage != Looking || len(f.Learned) != 1 {
		t.Errorf("%+v", f)
	}
	f.Cards = []Card{{Title: "the fonts", Why: "x", Seen: "x"}}
	if f.Dropped("it did not move"); f.Stage != Stuck {
		t.Errorf("after two wrong ones: %s", f.Stage)
	}
}

// Kept is not the same as moved, and what was taken out again is not gone.
func TestOnlyWhatMovedIsGone(t *testing.T) {
	same := func(v float64) *Measure {
		return &Measure{Values: []float64{v}, Others: "ok", Version: strings.Repeat("b", 40)}
	}
	f := working()
	f.After = same(4)
	if f.Kept(); f.Stage != Next || len(f.Done) != 0 || f.Wrong != 1 {
		t.Errorf("%+v", f)
	}
	if err := f.Check(); err != nil {
		t.Error(err)
	}
	f = working()
	f.After = same(2)
	f.Kept()
	f.Begin()
	f.Measured(*same(4))
	if len(f.Done) != 0 || !slices.Contains(f.NotNow, "the cache") {
		t.Errorf("%+v", f)
	}
	f = working()
	f.After = same(2)
	f.Stage = Next
	if f.Check() == nil {
		t.Error("the next one is due, and nothing is gone")
	}
}

func TestACardNeedsSomethingBehindIt(t *testing.T) {
	f := working()
	f.Stage = Looking
	if f.Name([]Card{{Title: "a", Why: "I feel it"}}, false, "x") == nil {
		t.Error("a feeling counts")
	}
	if f.Name([]Card{{Title: "a", Why: "b", Seen: "c"}}, false, "") == nil {
		t.Error("nobody has to say how to squeeze first")
	}
	if err := f.Name([]Card{{Title: "the sign-in", Why: "only you can", You: "Sign in"}}, false, ""); err != nil {
		t.Fatal(err)
	}
	if f.Pick(0); f.Stage != Yours {
		t.Error(f.Stage)
	}
}

func TestAFlowFromAFile(t *testing.T) {
	if err := working().Check(); err != nil {
		t.Fatal(err)
	}
	for name, spoil := range map[string]func(*Flow){
		"version": func(f *Flow) { f.Before.Version = "--output=x" },
		"line":    func(f *Flow) { f.Gauge.Line = "a\nb" },
		"others":  func(f *Flow) { f.Gauge.Others = "a\nb" },
		"thread":  func(f *Flow) { f.Threads = []string{"lead"} },
		"cards":   func(f *Flow) { f.Cards = nil },
		"stage":   func(f *Flow) { f.Stage = "x" },
		"result":  func(f *Flow) { f.Stage = Result },
		"gauge":   func(f *Flow) { f.Gauge = nil },
	} {
		f := working()
		if spoil(f); f.Check() == nil {
			t.Errorf("%s: it took it", name)
		}
	}
	if got := Changed([]string{"a.sh 1", "b.sh 2"}, []string{"a.sh 1", "b.sh 3"}); len(got) != 1 || got[0] != "b.sh" {
		t.Error(got)
	}
}
