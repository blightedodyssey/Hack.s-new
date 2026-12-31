// Package bottleneck is what the mode Bottleneck knows: the goal and how it is
// measured, the one thing that holds up the rest, what it was before and after, and
// the list of what is not now. It knows nothing of the window. No number in it comes
// from an agent: they are all from runs that Border-line did, or from the person.
package bottleneck

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/blightedodyssey/hack.s/internal/check"
)

// Kind is how a goal is measured.
type Kind string

const (
	Seconds Kind = "seconds" // how long the command takes
	Number  Kind = "number"  // what the last line of its output says
	YesNo   Kind = "yes_no"  // whether it passes
	Steps   Kind = "steps"   // how many of the steps pass
	Person  Kind = "person"  // the person says it
)

// Stage is where the work is.
type Stage string

const (
	Setting Stage = "setting" // the lead is to say how to measure the goal
	Before  Stage = "before"  // it is measured now
	Looking Stage = "looking" // for what holds up the rest
	Picking Stage = "picking" // the person says which one it is
	Yours   Stage = "yours"   // it is the person
	Working Stage = "working"
	Joining Stage = "joining" // the work goes into the lead's copy
	After   Stage = "after"   // it is measured again
	Result  Stage = "result"  // the person looks at both
	Keeping Stage = "keeping" // they said yes, and the usual box is next
	Next    Stage = "next"    // they are asked whether to look for the next one
	Stuck   Stage = "stuck"   // two wrong ones
	Reached Stage = "reached"
)

// Gauge is how the goal is measured. It is fixed once the person has said yes.
type Gauge struct {
	Kind   Kind     `json:"kind"`
	Line   string   `json:"line,omitempty"`
	Steps  []Part   `json:"steps,omitempty"`
	Unit   string   `json:"unit,omitempty"`
	Target float64  `json:"target,omitempty"`
	Higher bool     `json:"higher,omitempty"` // more is better
	Look   string   `json:"look,omitempty"`   // what the person looks at
	Others string   `json:"others,omitempty"` // the command for the project's tests
	Files  []string `json:"files,omitempty"`  // name and hash of each file that the commands name
}

// Part is one step to the goal.
type Part struct {
	Title string `json:"title"`
	Line  string `json:"line"`
}

// Measure is what came of measuring once.
type Measure struct {
	Values  []float64 `json:"values,omitempty"`
	Passed  []bool    `json:"passed,omitempty"` // of each step
	Others  string    `json:"others,omitempty"` // "ok", "failed" or "" when there are none
	Output  string    `json:"output,omitempty"` // of the project's tests, when they failed
	Version string    `json:"version,omitempty"`
	Better  string    `json:"better,omitempty"`  // what the person said: "yes" or "no"
	Changed []string  `json:"changed,omitempty"` // files of the check that were different, and the person said yes all the same
}

// Card is something that holds up the goal.
type Card struct {
	Title string `json:"title"`
	Why   string `json:"why"`
	Seen  string `json:"seen,omitempty"` // what Border-line saw behind it
	You   string `json:"you,omitempty"`  // the one thing that the person has to do
}

// Moved is a bottleneck that is gone.
type Moved struct {
	Title string `json:"title"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// Flow is all of it. It is part of the file of a session.
type Flow struct {
	Goal    string   `json:"goal"`
	Stage   Stage    `json:"stage"`
	Gauge   *Gauge   `json:"gauge,omitempty"`
	Round   int      `json:"round"`
	Before  *Measure `json:"before,omitempty"`
	After   *Measure `json:"after,omitempty"`
	Cannot  string   `json:"cannot,omitempty"` // why there is no result
	Cards   []Card   `json:"cards,omitempty"`  // the first is the one, or could be
	Equal   bool     `json:"equal,omitempty"`  // two of them look alike
	Squeeze string   `json:"squeeze,omitempty"`
	Threads []string `json:"threads,omitempty"` // that work on it
	Scout   string   `json:"scout,omitempty"`   // the thread that looks for it
	NotNow  []string `json:"not_now,omitempty"`
	Learned []string `json:"learned,omitempty"` // what turned out not to be it
	Wrong   int      `json:"wrong,omitempty"`   // in a row
	Done    []Moved  `json:"done,omitempty"`
	Last    *Measure `json:"last,omitempty"` // the after of the round before, when it moved
}

const (
	mostCards = 8
	mostSteps = 8
	mostList  = 100
	mostWords = 300
	mostRuns  = 50
)

// New begins with a goal, and what was on the list before.
func New(goal string, list []string) *Flow {
	f := &Flow{Goal: goal, Stage: Setting}
	for _, x := range list {
		f.Later(x)
	}
	return f
}

// Line makes one line of words, and says no to too many.
func Line(what, s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	switch {
	case s == "":
		return "", errors.New("say " + what)
	case utf8.RuneCountInString(s) > mostWords:
		return "", fmt.Errorf("say %s in %d characters or fewer", what, mostWords)
	}
	return s, nil
}

// Later puts something on the list. It reports whether it is new there.
func (f *Flow) Later(s string) bool {
	s, err := Line("what", s)
	if err != nil || len(f.NotNow) >= mostList || slices.ContainsFunc(f.NotNow, func(x string) bool { return strings.EqualFold(x, s) }) {
		return false
	}
	f.NotNow = append(f.NotNow, s)
	return true
}

// Off takes something from the list.
func (f *Flow) Off(s string) {
	f.NotNow = slices.DeleteFunc(f.NotNow, func(x string) bool { return strings.EqualFold(x, s) })
}

// Bad says what is wrong with a way to measure, or "".
func (g Gauge) Bad() string {
	line := func(s string) string { return check.Bad(s, "") }
	if g.Others != "" {
		if bad := line(g.Others); bad != "" {
			return bad
		}
	}
	if math.IsNaN(g.Target) || math.IsInf(g.Target, 0) {
		return "The target has to be a number."
	}
	switch g.Kind {
	case Seconds:
		if g.Target <= 0 || g.Higher {
			return "Say how many seconds are the goal. Fewer are better."
		}
		return line(g.Line)
	case Number:
		if utf8.RuneCountInString(g.Unit) > 16 {
			return "The unit has to be a short word, such as MB."
		}
		return line(g.Line)
	case YesNo:
		return line(g.Line)
	case Steps:
		if len(g.Steps) < 2 || len(g.Steps) > mostSteps {
			return fmt.Sprintf("Name 2 to %d steps, each with a title and a command.", mostSteps)
		}
		for _, s := range g.Steps {
			if _, err := Line("what each step is", s.Title); err != nil {
				return "Name 2 to " + strconv.Itoa(mostSteps) + " steps, each with a title and a command."
			}
			if bad := line(s.Line); bad != "" {
				return bad
			}
		}
		return ""
	case Person:
		if _, err := Line("what the person looks at", g.Look); err != nil {
			return "Say in a few words what the person should look at."
		}
		return ""
	}
	return "Say how to measure it: seconds, number, yes_no, steps or person."
}

// Series are the commands for one measurement, with how often each runs.
type Series struct {
	Line  string
	Times int
}

// Series lists them, those for the goal first. times is for what wobbles.
func (g Gauge) Series(times int) (list []Series) {
	switch g.Kind {
	case Seconds, Number:
		list = append(list, Series{g.Line, times})
	case YesNo:
		list = append(list, Series{g.Line, 1})
	case Steps:
		for _, s := range g.Steps {
			list = append(list, Series{s.Line, 1})
		}
	}
	if g.Others != "" {
		list = append(list, Series{g.Others, 1})
	}
	return list
}

var aNumber = regexp.MustCompile(`[-+]?[0-9]+(\.[0-9]+)?`)

// Value reads the number in the last line that a command has printed.
func Value(output string) (float64, error) {
	last := ""
	for l := range strings.Lines(output) {
		if l = strings.TrimSpace(l); l != "" {
			last = l
		}
	}
	all := aNumber.FindAllString(last, 2)
	if len(all) != 1 {
		return 0, errors.New("the last line that the command prints has to have one number in it, and no other")
	}
	return strconv.ParseFloat(all[0], 64)
}

// Add notes the runs of one of the series, the i-th. An error says why the measurement
// can't count.
func (g Gauge) Add(m *Measure, i int, runs []check.Run) error {
	passed := len(runs) > 0
	for _, r := range runs {
		if r.Cut != "" {
			return errors.New("a run did not get to its end: " + r.Cut)
		}
		passed = passed && r.Passed()
	}
	goal := len(g.Series(1))
	if g.Others != "" {
		goal--
	}
	switch {
	case i >= goal:
		if m.Others = "ok"; !passed {
			m.Others, m.Output = "failed", tail(runs[len(runs)-1].Output)
		}
	case g.Kind == YesNo, g.Kind == Steps:
		m.Passed = append(m.Passed, passed)
	case !passed:
		return errors.New("the command failed, so there is nothing to measure")
	default:
		for _, r := range runs {
			v := r.Took.Seconds()
			if g.Kind == Number {
				var err error
				if v, err = Value(r.Output); err != nil {
					return err
				}
			}
			m.Values = append(m.Values, v)
		}
	}
	return nil
}

func tail(s string) string {
	if most := 3000; len(s) > most {
		return "…" + strings.ToValidUTF8(s[len(s)-most:], "")
	}
	return s
}

// Middle is the middle one of the values.
func (m Measure) Middle() float64 {
	if len(m.Values) == 0 {
		return 0
	}
	v := slices.Sorted(slices.Values(m.Values))
	if n := len(v); n%2 == 0 {
		return (v[n/2-1] + v[n/2]) / 2
	}
	return v[len(v)/2]
}

// Wobble is how much the values differ.
func (m Measure) Wobble() float64 {
	if len(m.Values) == 0 {
		return 0
	}
	return slices.Max(m.Values) - slices.Min(m.Values)
}

func (m Measure) steps() (n int) {
	for _, x := range m.Passed {
		if x {
			n++
		}
	}
	return n
}

// Reached reports whether the goal is.
func (g Gauge) Reached(m *Measure) bool {
	switch {
	case m == nil || m.Others == "failed":
		return false
	case g.Kind == Seconds, g.Kind == Number:
		if len(m.Values) == 0 {
			return false
		}
		return m.Middle() == g.Target || m.Middle() > g.Target == g.Higher
	case g.Kind == YesNo, g.Kind == Steps:
		return len(m.Passed) > 0 && m.steps() == len(m.Passed)
	}
	return false
}

// Verdict is what two measurements say together.
type Verdict int

const (
	Same   Verdict = iota // it did not move, or less than it wobbles
	Better                // it moved
	Worse
	Broke // the project's tests passed before and fail now
)

// Compare says whether it moved.
func (g Gauge) Compare(a, b *Measure) Verdict {
	if a == nil || b == nil {
		return Same
	}
	if a.Others != "failed" && b.Others == "failed" {
		return Broke
	}
	d := 0.0
	switch g.Kind {
	case Seconds, Number:
		if len(a.Values) == 0 || len(b.Values) == 0 {
			return Same
		}
		if d = a.Middle() - b.Middle(); g.Higher {
			d = -d
		}
		if math.Abs(d) <= max(a.Wobble(), b.Wobble()) {
			return Same
		}
	case YesNo, Steps:
		// One that passed before and fails now is a loss, whatever else came.
		for i, was := range a.Passed {
			if was && i < len(b.Passed) && !b.Passed[i] {
				return Worse
			}
		}
		d = float64(b.steps() - a.steps())
	case Person:
		if b.Better == "yes" {
			return Better
		}
		return Same
	}
	switch {
	case d > 0:
		return Better
	case d < 0:
		return Worse
	}
	return Same
}

func (g Gauge) number(v float64) string {
	unit := g.Unit
	if g.Kind == Seconds {
		if d := time.Duration(v * float64(time.Second)); d < time.Second {
			return strconv.Itoa(int(d.Milliseconds())) + " ms"
		}
		return strconv.FormatFloat(v, 'f', 2, 64) + " s"
	}
	return strings.TrimSpace(strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) + " " + unit)
}

// Says is a measurement in a few words, such as "4.02 s".
func (g Gauge) Says(m *Measure) string {
	switch {
	case m == nil:
		return "not measured"
	case g.Kind == Person:
		return map[string]string{"yes": "better, you said", "no": "not better, you said"}[m.Better]
	case g.Kind == Steps:
		return fmt.Sprintf("%d of %d steps", m.steps(), len(g.Steps))
	case g.Kind == YesNo && g.Reached(&Measure{Passed: m.Passed}):
		return "yes"
	case g.Kind == YesNo:
		return "no"
	}
	return g.number(m.Middle())
}

// Aim is the goal in the same words.
func (g Gauge) Aim() string {
	switch g.Kind {
	case Person:
		return "you say it"
	case Steps:
		return fmt.Sprintf("%d of %d steps", len(g.Steps), len(g.Steps))
	case YesNo:
		return "yes"
	}
	if g.Higher {
		return g.number(g.Target) + " or more"
	}
	return g.number(g.Target) + " or less"
}

// Spread says how much the runs differed, or "".
func (g Gauge) Spread(m *Measure) string {
	if m == nil || len(m.Values) < 2 {
		return ""
	}
	return "the middle of " + strconv.Itoa(len(m.Values)) + " runs, which differ by " + g.number(m.Wobble())
}

// Now is the last measurement of this round.
func (f *Flow) Now() *Measure {
	if f.After != nil {
		return f.After
	}
	return f.Before
}

// The is the bottleneck of now, or nil.
func (f *Flow) The() *Card {
	switch f.Stage {
	case Yours, Working, Joining, After, Result, Keeping, Next:
		if len(f.Cards) > 0 {
			return &f.Cards[0]
		}
	}
	return nil
}

// Begin starts the next round with a measurement.
func (f *Flow) Begin() {
	f.Round++
	f.Stage = Before
	f.Before, f.After, f.Cannot = nil, nil, ""
	f.Cards, f.Equal, f.Squeeze, f.Threads, f.Scout = nil, false, "", nil, ""
}

// Measured takes the first measurement of a round.
func (f *Flow) Measured(m Measure) {
	if n := len(f.Done); n > 0 && f.Last != nil && f.Gauge.Compare(f.Last, &m) == Worse {
		f.Later(f.Done[n-1].Title) // it was taken out again, so it is not gone
		f.Done = f.Done[:n-1]
	}
	f.Last = nil
	if f.Before = &m; f.Gauge.Reached(&m) {
		f.Stage = Reached
		return
	}
	f.Stage = Looking
}

// Name takes what holds up the goal, the most likely first.
func (f *Flow) Name(cards []Card, equal bool, squeeze string) error {
	if len(cards) == 0 || len(cards) > mostCards {
		return fmt.Errorf("name 1 to %d things", mostCards)
	}
	for i := range cards {
		x := &cards[i]
		var err error
		if x.Title, err = Line("what holds it up", x.Title); err != nil {
			return err
		}
		if x.Why, err = Line("why it is that", x.Why); err != nil {
			return err
		}
		if x.You != "" {
			if x.You, err = Line("what the person has to do", x.You); err != nil {
				return err
			}
		} else if x.Seen == "" {
			return errors.New("each one needs a check or a step behind it, and not a feeling")
		}
		if slices.ContainsFunc(cards[:i], func(y Card) bool { return strings.EqualFold(y.Title, x.Title) }) {
			return errors.New("two of them have the same name")
		}
	}
	if cards[0].You == "" {
		var err error
		if squeeze, err = Line("how to get more out of what is there", squeeze); err != nil {
			return err
		}
	}
	f.Cards, f.Equal, f.Squeeze, f.Stage = cards, equal && len(cards) > 1, squeeze, Picking
	return nil
}

// Pick makes one of them the bottleneck. The others go on the list.
func (f *Flow) Pick(i int) {
	x := f.Cards[i]
	f.Off(x.Title)
	for j, y := range f.Cards {
		if j != i {
			f.Later(y.Title)
		}
	}
	if i > 0 {
		f.Squeeze = "" // that was about the first
	}
	f.Cards, f.Equal, f.Threads = []Card{x}, false, nil
	if f.Stage = Working; x.You != "" {
		f.Stage = Yours
	}
}

// Missed goes back to looking, with a new look.
func (f *Flow) Missed() {
	f.Stage, f.Cards, f.Equal, f.Squeeze, f.Scout = Looking, nil, false, "", ""
}

// Moved reports whether the work of this round has moved the goal.
func (f *Flow) Moved() bool { return f.Cannot == "" && f.Gauge.Compare(f.Before, f.After) == Better }

// Kept notes that the work is in the person's folder. They can want it there although
// it did not help. Then nothing is gone.
func (f *Flow) Kept() {
	if f.Moved() {
		f.Done = append(f.Done, Moved{Title: f.Cards[0].Title, From: f.Gauge.Says(f.Before), To: f.Gauge.Says(f.After)})
		f.Wrong, f.Last = 0, f.After
	} else {
		f.Learned = append(f.Learned, f.Cards[0].Title+": it did not help, and was kept all the same")
		f.Wrong++
	}
	if f.Stage = Next; f.Gauge.Reached(f.After) {
		f.Stage = Reached
	}
}

// Dropped notes a wrong one. After two of them the person says how it goes on.
func (f *Flow) Dropped(why string) {
	f.Learned = append(f.Learned, f.Cards[0].Title+": "+why)
	f.Wrong++
	f.After, f.Cannot, f.Threads = nil, "", nil
	f.Missed()
	if f.Wrong >= 2 {
		f.Stage = Stuck
	}
}

var (
	isVersion = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	isThread  = regexp.MustCompile(`^t[1-9][0-9]{0,5}$`)
)

func (g Gauge) fits(m *Measure) bool {
	switch {
	case m == nil:
		return true
	case !isVersion.MatchString(m.Version), len(m.Values) > mostRuns, m.Others != "" && m.Others != "ok" && m.Others != "failed":
		return false
	case g.Kind == Seconds, g.Kind == Number:
		return len(m.Values) > 0
	case g.Kind == Steps:
		return len(m.Passed) == len(g.Steps)
	case g.Kind == YesNo:
		return len(m.Passed) == 1
	}
	return true
}

// Check says what is wrong with one from a file, which anybody could have changed. Its
// words become commands, and its versions go to git.
func (f *Flow) Check() error {
	bad := errors.New("it doesn't fit together")
	if strings.TrimSpace(f.Goal) == "" || f.Round < 0 || f.Wrong < 0 || len(f.NotNow) > mostList || len(f.Cards) > mostCards {
		return bad
	}
	if g := f.Gauge; g != nil && (g.Bad() != "" || !g.fits(f.Before) || !g.fits(f.After) || !g.fits(f.Last)) || g == nil && f.Stage != Setting {
		return bad
	}
	for _, x := range append(slices.Clone(f.Threads), f.Scout) {
		if x != "" && !isThread.MatchString(x) {
			return bad
		}
	}
	for _, x := range f.Cards {
		if x.Title == "" || x.Seen == "" && x.You == "" {
			return bad
		}
	}
	needs := func(before, cards, after bool) bool {
		return (!before || f.Before != nil) && (!cards || len(f.Cards) > 0) && (!after || f.After != nil || f.Cannot != "")
	}
	ok := false
	switch f.Stage {
	case Setting, Before:
		ok = true
	case Looking, Stuck, Reached:
		ok = needs(true, false, false)
	case Picking, Yours, Working, Joining, After:
		ok = needs(true, true, false)
	case Result, Keeping:
		ok = needs(true, true, true)
	case Next:
		ok = needs(true, true, true) && f.After != nil && (!f.Moved() || len(f.Done) > 0)
	}
	if !ok {
		return bad
	}
	return nil
}

// Marks are the files of a check, to compare them later. Only the names and hashes
// are kept. made are the same files after the runs: what a run itself has written is
// no part of how it measures.
func Marks(files, made []check.File) (list []string) {
	for _, x := range files {
		if made != nil && !slices.ContainsFunc(made, func(y check.File) bool { return y.Name == x.Name && y.Hash == x.Hash }) {
			continue
		}
		list = append(list, filepath.ToSlash(x.Name)+" "+x.Hash)
	}
	slices.Sort(list)
	return list
}

// Changed are the names of those that are not as they were. A file that was not there
// then doesn't count: a run can have made it.
func Changed(was, now []string) (names []string) {
	for _, x := range was {
		if !slices.Contains(now, x) {
			names = append(names, x[:max(0, strings.LastIndex(x, " "))])
		}
	}
	return names
}
