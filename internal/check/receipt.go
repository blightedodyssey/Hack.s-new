package check

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Receipt is what came of a check. Only Border-line writes one.
type Receipt struct {
	N       int       `json:"n"`
	Line    string    `json:"line"`            // the command
	Shows   string    `json:"shows,omitempty"` // see Command
	Where   string    `json:"where"`           // whose copy, such as t1
	Sub     string    `json:"sub,omitempty"`   // the folder in it, or "" for its top
	Version string    `json:"version"`         // git's id of all files that it ran on
	At      time.Time `json:"at"`              // when the first run began
	Asked   int       `json:"asked"`           // how many runs the person said yes to
	Runs    []Run     `json:"runs,omitempty"`
	// Cut says why there are fewer, or why they don't count together.
	Cut string `json:"cut,omitempty"`
	// New are files that the check has left in the copy.
	New []string `json:"new,omitempty"`
}

// Add notes a run. Only the first of those that went alike keeps its output.
func (r *Receipt) Add(x Run) {
	for _, y := range r.Runs {
		if y.Exit == x.Exit && y.Cut == x.Cut && y.Found == x.Found {
			x.Output = ""
		}
	}
	r.Runs = append(r.Runs, x)
}

// Counts reports whether all runs took place, on the files that it names.
func (r Receipt) Counts() bool { return r.Cut == "" && r.Asked > 0 && len(r.Runs) == r.Asked }

// Passed is how many runs passed.
func (r Receipt) Passed() (n int) {
	for _, x := range r.Runs {
		if x.Passed() {
			n++
		}
	}
	return n
}

// Failed is how many showed the bug: they failed, with its text if there is one.
func (r Receipt) Failed() (n int) {
	for _, x := range r.Runs {
		if r.bug(x) {
			n++
		}
	}
	return n
}

func (r Receipt) bug(x Run) bool {
	return x.Cut == "" && x.Exit != 0 && (r.Shows == "" || x.Found)
}

// Alike reports whether the runs that failed did so in the same way: each showed
// the bug, with one exit code. Without a text of the bug only the exit code
// counts, and that says little.
func (r Receipt) Alike() bool {
	exit := 0
	for _, x := range r.Runs {
		switch {
		case x.Passed():
			if r.Shows != "" && x.Found {
				return false // the text is there also when all is well
			}
		case !r.bug(x), exit != 0 && x.Exit != exit:
			return false
		default:
			exit = x.Exit
		}
	}
	return true
}

// AllPass reports whether it passed every time.
func (r Receipt) AllPass() bool { return r.Counts() && r.Passed() == len(r.Runs) }

// AllFail reports whether it showed the same bug every time.
func (r Receipt) AllFail() bool { return r.Counts() && r.Failed() == len(r.Runs) && r.Alike() }

// Says is the outcome in a few words, such as "passed 7 of 7".
func (r Receipt) Says() string {
	n, passed := len(r.Runs), r.Passed()
	var s string
	switch other := n - passed - r.Failed(); {
	case n == 0:
		s = "did not run"
	case passed == n:
		s = fmt.Sprintf("passed %d of %d", n, n)
	case passed == 0:
		s = fmt.Sprintf("failed %d of %d", n, n)
	default:
		s = fmt.Sprintf("passed %d of %d, failed %d", passed, n, n-passed)
		if other > 0 {
			s += fmt.Sprintf(", %d of these in another way", other)
		}
		return s + r.short()
	}
	if other := n - passed - r.Failed(); other > 0 && n > 0 {
		s += fmt.Sprintf(", %d of these in another way", other)
	}
	return s + r.short()
}

func (r Receipt) short() string {
	if r.Cut != "" {
		return ", which doesn't count"
	}
	if n := r.Asked - len(r.Runs); n > 0 && len(r.Runs) > 0 {
		return fmt.Sprintf(", %d more did not run", n)
	}
	return ""
}

// Text is the whole receipt, for an agent to read or for a person to look at.
func (r Receipt) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Check %d %s: %s\n", r.N, r.Says(), r.Line)
	fmt.Fprintf(&b, "In the copy of %s", r.Where)
	if r.Sub != "" {
		fmt.Fprintf(&b, ", in %s", r.Sub)
	}
	fmt.Fprintf(&b, ", on version %s of its files.\n", r.Version[:min(12, len(r.Version))])
	if r.Shows != "" {
		fmt.Fprintf(&b, "A failure counts as the bug when it prints: %s\n", r.Shows)
	}
	if r.Cut != "" {
		b.WriteString(r.Cut + "\n")
	}
	if len(r.New) > 0 {
		b.WriteString("It left new files in the copy: " + strings.Join(r.New, ", ") + "\n")
	}
	for i, x := range r.Runs {
		how := "passed"
		switch {
		case x.Cut != "":
			how = x.Cut
		case x.Exit != 0:
			how = fmt.Sprintf("failed with exit code %d", x.Exit)
			if r.Shows != "" && !x.Found {
				how += ", without the text of the bug"
			}
		}
		fmt.Fprintf(&b, "Run %d: %s (%s)\n", i+1, how, x.Took.Round(10*time.Millisecond))
		if s := strings.TrimSpace(x.Output); s != "" {
			b.WriteString("  " + strings.ReplaceAll(s, "\n", "\n  ") + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}

// Enough is how many times in a row a command has to pass, until luck is less
// likely than 1 in 100, when it failed in failed of runs.
func Enough(failed, runs int) int {
	if failed <= 0 || runs <= 0 {
		return 0 // it never failed, so passing says nothing
	}
	if failed >= runs {
		return 1
	}
	return int(math.Ceil(math.Log(0.01) / math.Log(1-float64(failed)/float64(runs))))
}
