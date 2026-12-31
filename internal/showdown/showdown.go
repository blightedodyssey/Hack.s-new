// Package showdown is the referee of a Showdown: two agents get the same job,
// each in its own copy of the project, and the person picks the winner. It
// knows nothing of the window or the tools. The window tells it what happened
// and asks it what is due, as with the crew.
//
// What never bends: both get the same words from the same start, neither one's
// result is shown before both are done, and only the person picks.
package showdown

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Side is a fighter's place: Left or Right.
type Side int

const (
	Left Side = iota
	Right
)

// Other is the side across.
func (s Side) Other() Side { return 1 - s }

func (s Side) String() string { return [...]string{"left", "right"}[s] }

// State is where a fighter is.
type State string

const (
	Waiting State = "waiting" // its turn has not come
	Working State = "working"
	Done    State = "done"
	Failed  State = "failed"  // the tool said that something went wrong, or it ended
	Stopped State = "stopped" // the person stopped it, closed its tile or the window
)

// Over reports whether a fighter has nothing more to do in this round.
func (s State) Over() bool { return s == Done || s == Failed || s == Stopped }

// Fighter is one of the two.
type Fighter struct {
	Agent  string `json:"agent"`           // the key of its tool
	Number int    `json:"number"`          // of its tile, among those with the same tool
	Model  string `json:"model,omitempty"` // empty: the tool's own default
	State  State  `json:"state"`
	Why    string `json:"why,omitempty"`  // why it failed or stopped
	Said   string `json:"said,omitempty"` // its last words, which say what it did
	// Tests is the last test command that it ran in this round and how that
	// ended, as its tool reported it.
	Tests  string    `json:"tests,omitempty"`
	Passed bool      `json:"passed,omitempty"`
	Unsure bool      `json:"unsure,omitempty"` // the command hides how they ended
	Began  time.Time `json:"began,omitzero"`
	// Spent is how long it worked before it was held, and Held that it was, so it
	// goes on with what it had begun.
	Spent time.Duration `json:"spent,omitempty"`
	Held  bool          `json:"held,omitempty"`
	Ended time.Time     `json:"ended,omitzero"`
}

// Took is how long its round took, or 0 while it is not over.
func (f Fighter) Took() time.Duration {
	if f.Began.IsZero() || f.Ended.IsZero() {
		return 0
	}
	return f.Spent + f.Ended.Sub(f.Began)
}

// Stage is where the whole fight is.
type Stage string

const (
	Fighting Stage = "fighting"
	Judging  Stage = "judging" // both are over and the person picks
	Keeping  Stage = "keeping" // the winner's work goes through the keep box
	Over     Stage = "over"
)

// Fight is one Showdown. It is saved with the session.
type Fight struct {
	Job      string     `json:"job"`
	Extra    []string   `json:"extra,omitempty"` // one sentence for each rematch
	Together bool       `json:"together"`        // both work at once, not one after the other
	Fighters [2]Fighter `json:"fighters"`
	Stage    Stage      `json:"stage"`
	Winner   Side       `json:"winner"` // while keeping
}

// New is a fight about to start. Nothing is due before Start.
func New(job string, together bool, left, right Fighter) *Fight {
	f := &Fight{Job: strings.TrimSpace(job), Together: together, Stage: Fighting}
	for i, x := range []Fighter{left, right} {
		f.Fighters[i] = Fighter{Agent: x.Agent, Number: x.Number, Model: x.Model, State: Waiting}
	}
	return f
}

// Round counts from 1. Each rematch is one more.
func (f *Fight) Round() int { return 1 + len(f.Extra) }

// Words are what both get in this round: the job, and after a rematch the
// person's one extra sentence, which goes on in the same conversation.
func (f *Fight) Words() string {
	if n := len(f.Extra); n > 0 {
		return f.Extra[n-1]
	}
	return f.Job
}

// Start gives the fighters whose turn has come their words. One after the other,
// the right one starts once the left one is over.
func (f *Fight) Start(now time.Time) []Side {
	if f.Stage != Fighting {
		return nil
	}
	var out []Side
	for _, s := range []Side{Left, Right} {
		x := &f.Fighters[s]
		if x.State != Waiting {
			continue
		}
		if !f.Together && s == Right && !f.Fighters[Left].State.Over() {
			continue
		}
		x.State, x.Began, x.Ended = Working, now, time.Time{}
		out = append(out, s)
	}
	return out
}

// End says how a fighter's round ended. Once both are over, the person judges.
// The result of one that is not working counts no more: a stop that comes
// after the end changes nothing.
func (f *Fight) End(s Side, how State, said, why string, now time.Time) {
	x := &f.Fighters[s]
	if f.Stage != Fighting || x.State != Working || !how.Over() {
		return
	}
	x.State, x.Said, x.Why, x.Ended = how, said, why, now
	f.settle()
}

// Gone is for a fighter whose tile was closed, or that can't go on for another
// reason before its turn. One that is over keeps its result.
func (f *Fight) Gone(s Side, why string, now time.Time) {
	x := &f.Fighters[s]
	if f.Stage != Fighting || x.State.Over() {
		return
	}
	if x.Began.IsZero() {
		x.Began = now
	}
	x.State, x.Why, x.Ended = Stopped, why, now
	f.settle()
}

func (f *Fight) settle() {
	if f.Fighters[Left].State.Over() && f.Fighters[Right].State.Over() {
		f.Stage = Judging
	}
}

// Tested notes a test command that a fighter ran, and whether it passed. The
// last one counts.
func (f *Fight) Tested(s Side, command string, passed bool) {
	if x := &f.Fighters[s]; x.State == Working {
		x.Tests, x.Passed, x.Unsure = command, passed && Tells(command), !Tells(command) || !passed && strings.Contains(command, "&&")
	}
}

// Hidden reports whether a fighter's result is hidden from the person: it is
// over and the other one is not.
func (f *Fight) Hidden(s Side) bool {
	return f.Stage == Fighting && f.Fighters[s].State.Over() && !f.Fighters[s.Other()].State.Over()
}

// Hold is a pause of the fight, or the end of the window. One that works waits, and
// goes on later with what it had begun. now is when it last worked.
func (f *Fight) Hold(now time.Time) {
	for s := range f.Fighters {
		if x := &f.Fighters[s]; x.State == Working {
			x.Spent += max(0, now.Sub(x.Began))
			x.State, x.Held, x.Began = Waiting, true, time.Time{}
		}
	}
}

// Asked takes the time out that a fighter waited for the person's answer.
func (f *Fight) Asked(s Side, waited time.Duration) {
	if x := &f.Fighters[s]; x.State == Working {
		x.Spent -= waited
	}
}

// Check says what is wrong with a fight that comes from a file, if anything.
func (f *Fight) Check() error {
	states := map[State]bool{Waiting: true, Working: true, Done: true, Failed: true, Stopped: true}
	over := true
	for _, x := range f.Fighters {
		if x.Agent == "" || x.Number < 0 || !states[x.State] {
			return errors.New("a fighter is damaged")
		}
		over = over && x.State.Over()
	}
	switch {
	case f.Fighters[Left].Agent == f.Fighters[Right].Agent && f.Fighters[Left].Number == f.Fighters[Right].Number,
		f.Job == "" || f.Stage != Fighting && f.Stage != Judging && f.Stage != Keeping,
		over != (f.Stage != Fighting), f.Winner != Left && f.Winner != Right,
		f.Stage == Keeping && f.Fighters[f.Winner].State != Done:
		return errors.New("the fight does not fit together")
	}
	return nil
}

// Waits reports whether a fighter's turn has not come yet.
func (f *Fight) Waits() bool {
	return f.Stage == Fighting && (f.Fighters[Left].State == Waiting || f.Fighters[Right].State == Waiting)
}

// Choice is what the person can pick once both are over.
type Choice string

const (
	LeftWins  Choice = "left"
	RightWins Choice = "right"
	Neither   Choice = "neither"
	Rematch   Choice = "rematch"
)

// Choices are those that make sense now. A fighter that failed or was stopped
// can't win, but the other one can, and a rematch is always there.
func (f *Fight) Choices() []Choice {
	if f.Stage != Judging {
		return nil
	}
	var out []Choice
	if f.Fighters[Left].State == Done {
		out = append(out, LeftWins)
	}
	if f.Fighters[Right].State == Done {
		out = append(out, RightWins)
	}
	return append(out, Neither, Rematch)
}

var errNotNow = errors.New("that can't be picked now")

// Pick is the person's decision. A rematch needs their one extra sentence.
func (f *Fight) Pick(c Choice, sentence string) error {
	switch {
	case f.Stage != Judging:
		return errNotNow
	case c == LeftWins && f.Fighters[Left].State == Done:
		f.Stage, f.Winner = Keeping, Left
	case c == RightWins && f.Fighters[Right].State == Done:
		f.Stage, f.Winner = Keeping, Right
	case c == Neither:
		f.Stage = Over
	case c == Rematch:
		s := strings.TrimSpace(sentence)
		if s == "" {
			return errors.New("a rematch needs one more sentence from you")
		}
		f.Extra = append(f.Extra, s)
		for i := range f.Fighters {
			x := &f.Fighters[i]
			*x = Fighter{Agent: x.Agent, Number: x.Number, Model: x.Model, State: Waiting}
		}
		f.Stage = Fighting
	default:
		return errNotNow
	}
	return nil
}

// Back takes the pick of a winner back, so the person can pick again.
func (f *Fight) Back() {
	if f.Stage == Keeping {
		f.Stage, f.Winner = Judging, Left
	}
}

// Kept ends the fight once the winner's work is in the person's folder.
func (f *Fight) Kept() {
	if f.Stage == Keeping {
		f.Stage = Over
	}
}

// Stats are what can be counted of one fighter's work. The window gets them
// from its copy.
type Stats struct {
	Files, Added, Removed int
	Took                  time.Duration
	Tests                 string // the command, or ""
	Passed, Unsure        bool
	Done                  bool // it finished, so it can win
}

// Count reads the lines a patch adds and takes out.
func Count(patch []byte) (added, removed int) {
	inside := false // a part of a file, and not the lines above it, such as +++ b/file
	for l := range strings.SplitSeq(string(patch), "\n") {
		switch {
		case strings.HasPrefix(l, "@@"):
			inside = true
		case strings.HasPrefix(l, "diff --git "):
			inside = false
		case !inside:
		case strings.HasPrefix(l, "+"):
			added++
		case strings.HasPrefix(l, "-"):
			removed++
		}
	}
	return added, removed
}

// tests matches the commands that run a project's tests.
var tests = regexp.MustCompile(`(?i)(^|[\s;&|(/'"])(go test|cargo test|cargo nextest|npm (run )?test|pnpm (run )?test|yarn test|bun test|deno test|pytest|python3? -m (pytest|unittest)|tox|make (check|test)|ctest|mvn( -\S+)* (test|verify)|gradle(w)? test|\./gradlew test|rspec|bundle exec rspec|rake test|mix test|dotnet test|jest|vitest|phpunit|swift test|zig build test)(\s|$|;|&|\|)`)

// IsTest reports whether a step that a tool showed runs tests.
func IsTest(title string) bool { return tests.MatchString(title + " ") }

// Tells reports whether how such a command ended is how its tests ended. After a
// pipe or a semicolon it is only how the last part did.
func Tells(command string) bool {
	at := tests.FindStringIndex(command + " ")
	if at == nil {
		return false
	}
	rest := strings.ReplaceAll((command + " ")[at[0]+1:], "2>&1", "")
	return !strings.ContainsAny(strings.ReplaceAll(rest, "&&", ""), "|;&\n")
}

// Difference says what really sets the two results apart, in plain facts. It
// never says which one is better: only the person picks.
func Difference(names [2]string, s [2]Stats) string {
	var out []string
	for i, x := range s {
		if !x.Done {
			out = append(out, names[i]+" did not finish.")
		}
	}
	if s[0].Tests != "" || s[1].Tests != "" {
		for i := range s {
			o := 1 - i
			switch {
			case s[i].Tests == "" && s[o].Tests != "":
				out = append(out, "Only "+names[o]+" ran tests.")
			case s[i].Tests != "" && s[o].Tests != "" && s[i].Passed && !s[o].Passed && !s[o].Unsure:
				out = append(out, "Only "+names[i]+"'s tests passed.")
			}
		}
	}
	switch {
	case s[0].Files == 0 && s[1].Files == 0:
		out = append(out, "Neither changed a file.")
	case s[0].Files == 0 || s[1].Files == 0:
		i := 0
		if s[0].Files == 0 {
			i = 1
		}
		out = append(out, "Only "+names[i]+" changed files.")
	default:
		a, b := s[0].Added+s[0].Removed, s[1].Added+s[1].Removed
		if lo, hi := min(a, b), max(a, b); hi > 0 && (lo == 0 || float64(hi)/float64(lo) >= 2) && hi-lo >= 10 {
			i := 0
			if b > a {
				i = 1
			}
			out = append(out, fmt.Sprintf("%s changed %d lines, %s %d.", names[i], max(a, b), names[1-i], min(a, b)))
		}
	}
	if len(out) == 0 {
		return "Both did about the same amount of work. The difference is in what they wrote."
	}
	return strings.Join(out, " ")
}
