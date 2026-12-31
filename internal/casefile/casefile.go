// Package casefile is the file of a Detective case: a bug, who is suspected of it,
// the clues, and the three proofs that have to be there before anybody fixes it. It
// knows nothing of the window. Agents can only ask for a card or a proof. Whether
// there is one follows from the receipts, and only Border-line writes those.
package casefile

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/blightedodyssey/hack.s/internal/check"
)

// Step is where a case is.
type Step string

const (
	Opening Step = "opening" // the person is asked whether it opens
	Looking Step = "looking" // for the cause
	Asking  Step = "asking"  // the person is asked whether to fix it
	Fixing  Step = "fixing"
	Held    Step = "held" // the fix holds, and waits to go into the person's folder
	Closed  Step = "closed"
)

// Case is one. It is part of the file of a session, so a change to its fields is a
// new version of that file, see package session.
type Case struct {
	Words     string `json:"words"`           // the bug, as the person told it
	Detective string `json:"detective"`       // the thread that looks, such as t1
	Fixer     string `json:"fixer,omitempty"` // the thread that fixes it
	Step      Step   `json:"step"`
	End       string `json:"end,omitempty"` // how it closed

	Test   *Test `json:"test,omitempty"`
	Fails  Proof `json:"fails"`  // the test shows the bug
	Began  Proof `json:"began"`  // since when
	Undone Proof `json:"undone"` // without the cause it passes, and with it fails again
	// Cause is what was switched off for the last proof.
	Cause *Cause `json:"cause,omitempty"`

	Suspects []Suspect `json:"suspects,omitempty"`
	Clues    []Clue    `json:"clues,omitempty"`
	Tried    []string  `json:"tried,omitempty"`  // tests that did not show it
	Failed   int       `json:"failed,omitempty"` // fixes that did not hold

	Tested string `json:"tested,omitempty"` // the version of the fix that the last result is about
	// Away is the version that the fix's copy goes back to, while the files from before
	// the fix are in it.
	Away string `json:"away,omitempty"`
}

// Test is what shows the bug. Without a command, the person looks at it.
type Test struct {
	Line    string   `json:"line,omitempty"`
	Shows   string   `json:"shows,omitempty"`
	Look    string   `json:"look,omitempty"` // what the person is to look at
	Sub     string   `json:"sub,omitempty"`
	Minutes int      `json:"minutes,omitempty"`
	Version string   `json:"version"`         // the files with the test, and nothing switched off
	Files   []string `json:"files,omitempty"` // those that the detective has made or changed for it
	Failed  int      `json:"failed"`          // of the runs that showed the bug
	Runs    int      `json:"runs"`
}

// Need is how many runs have to pass before it counts as gone. usual is for a bug
// that shows every time.
func (t *Test) Need(usual int) int {
	if t.Failed < t.Runs {
		return max(usual, check.Enough(t.Failed, t.Runs))
	}
	return usual
}

// Sometimes reports whether the bug shows only in some runs.
func (t *Test) Sometimes() bool { return t.Failed < t.Runs }

// Proof is one of the three.
type Proof struct {
	Done bool `json:"done,omitempty"`
	// Cannot says that it can't be had here, and Says why.
	Cannot bool   `json:"cannot,omitempty"`
	Says   string `json:"says,omitempty"`
	Seen   []Seen `json:"seen,omitempty"`
}

// Seen is what stands behind a card or a proof: something that Border-line ran or
// saw itself, or that the person has looked at.
type Seen struct {
	What   string `json:"what"` // such as "check 3 failed 7 of 7", or "seen by you"
	Line   string `json:"line,omitempty"`
	Output string `json:"output,omitempty"`
}

// Cause is what was switched off.
type Cause struct {
	Where   string `json:"where"`            // such as calc.go:12
	Says    string `json:"says"`             // why, in the words of the agent that leads
	Version string `json:"version"`          // the files without it
	Patch   string `json:"patch"`            // what was switched off
	Others  string `json:"others,omitempty"` // the command for the project's other tests
}

// Suspect is something that could cause the bug.
type Suspect struct {
	Title string `json:"title"`
	Out   string `json:"out,omitempty"` // why it is ruled out
}

// Clue is a card on the board.
type Clue struct {
	Text    string `json:"text"`
	Suspect int    `json:"suspect,omitempty"` // which, from 1 on
	Against bool   `json:"against,omitempty"` // it speaks against that one being the cause
	Seen    Seen   `json:"seen"`
	Out     string `json:"out,omitempty"` // why it turned out wrong
}

const (
	mostCards = 60
	mostWords = 200  // characters on a card
	mostKept  = 3000 // bytes of an output
)

// New is a case that the person has not opened yet.
func New(words, detective string) *Case {
	return &Case{Words: words, Detective: detective, Step: Opening}
}

// On reports whether there is one that is not closed.
func (c *Case) On() bool { return c != nil && c.Step != Closed }

// MayFix reports whether the person has said yes to a fix.
func (c *Case) MayFix() bool { return c.Step == Fixing || c.Step == Held }

func short(what, s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	switch {
	case s == "":
		return "", errors.New("say " + what + " in a few words")
	case utf8.RuneCountInString(s) > mostWords:
		return "", fmt.Errorf("a card has room for %d characters", mostWords)
	}
	return s, nil
}

// Trim keeps the end of an output.
func Trim(s string) string {
	if len(s) > mostKept {
		s = "…" + strings.ToValidUTF8(s[len(s)-mostKept:], "")
	}
	return s
}

func (c *Case) open() error {
	switch c.Step {
	case Opening:
		return errors.New("the person has not opened the case yet")
	case Closed:
		return errors.New("the case is closed")
	}
	return nil
}

// Suspect puts up a new one, or finds the one with this title. It returns its number.
func (c *Case) Suspect(title string) (int, error) {
	if err := c.open(); err != nil {
		return 0, err
	}
	title, err := short("whom or what you suspect", title)
	if err != nil {
		return 0, err
	}
	for i, s := range c.Suspects {
		if strings.EqualFold(s.Title, title) {
			return i + 1, nil
		}
	}
	if len(c.Suspects) >= mostCards {
		return 0, errors.New("the board is full")
	}
	c.Suspects = append(c.Suspects, Suspect{Title: title})
	return len(c.Suspects), nil
}

// Pin puts a card on the board. It needs something that Border-line saw.
func (c *Case) Pin(x Clue) (int, error) {
	if err := c.open(); err != nil {
		return 0, err
	}
	text, err := short("what the clue is", x.Text)
	switch {
	case err != nil:
		return 0, err
	case x.Seen.What == "":
		return 0, errors.New("there is no receipt behind this")
	case x.Suspect < 0 || x.Suspect > len(c.Suspects):
		return 0, errors.New("there is no such suspect")
	case len(c.Clues) >= mostCards:
		return 0, errors.New("the board is full")
	}
	x.Text, x.Out, x.Seen.Output = text, "", Trim(x.Seen.Output)
	c.Clues = append(c.Clues, x)
	return len(c.Clues), nil
}

// CrossClue crosses out a clue that turned out wrong. It stays on the board.
func (c *Case) CrossClue(n int, why string) error {
	why, err := short("why", why)
	switch {
	case c.open() != nil:
		return c.open()
	case err != nil:
		return err
	case n < 1 || n > len(c.Clues):
		return errors.New("there is no such clue")
	case c.Clues[n-1].Out != "":
		return errors.New("it is crossed out already")
	}
	c.Clues[n-1].Out = why
	return nil
}

// RuleOut crosses out a suspect. A clue has to speak against it.
func (c *Case) RuleOut(n int, why string) error {
	why, err := short("why", why)
	switch {
	case c.open() != nil:
		return c.open()
	case err != nil:
		return err
	case n < 1 || n > len(c.Suspects):
		return errors.New("there is no such suspect")
	case c.Suspects[n-1].Out != "":
		return errors.New("it is ruled out already")
	case !slices.ContainsFunc(c.Clues, func(x Clue) bool { return x.Suspect == n && x.Against && x.Out == "" }):
		return errors.New("no clue on the board speaks against it. Pin one first")
	}
	c.Suspects[n-1].Out = why
	return nil
}

// Standing is how many clues are not crossed out.
func (c *Case) Standing() (n int) {
	for _, x := range c.Clues {
		if x.Out == "" {
			n++
		}
	}
	return n
}

// Took is what a receipt says for the board.
func Took(r check.Receipt) Seen {
	out := ""
	for _, x := range r.Runs {
		if out = x.Output; !x.Passed() && out != "" {
			break // one that failed says more
		}
	}
	return Seen{What: fmt.Sprintf("Check %d %s", r.N, r.Says()), Line: r.Line, Output: Trim(out)}
}

// Verdict is what the runs of a test say about the first proof.
type Verdict int

const (
	NotSeen Verdict = iota // it never failed
	Every                  // each run showed the bug in the same way
	Some                   // only some did
	Mixed                  // it failed in different ways, or the runs don't count
)

// Judge reads a receipt for the first proof.
func Judge(r check.Receipt) Verdict {
	switch {
	case !r.Counts(), !r.Alike(), r.Passed()+r.Failed() < len(r.Runs):
		return Mixed
	case r.Failed() == 0:
		return NotSeen
	case r.Passed() == 0:
		return Every
	}
	return Some
}

// Shown takes the first proof. All that was proven with another test before is gone.
func (c *Case) Shown(t Test, says string, seen ...Seen) {
	c.Step, c.Test = Looking, &t
	c.Fails = Proof{Done: true, Says: says, Seen: seen}
	c.Began, c.Undone, c.Cause = Proof{}, Proof{}, nil
}

// NotShown notes a test that did not show the bug.
func (c *Case) NotShown(what string) { c.Tried = append(c.Tried, what) }

// Since takes the second proof, or that it can't be had.
func (c *Case) Since(says string, cannot bool, seen ...Seen) {
	c.Began = Proof{Done: !cannot, Cannot: cannot, Says: says, Seen: seen}
	c.judge()
}

// Gone takes the third proof.
func (c *Case) Gone(x Cause, says string, seen ...Seen) {
	c.Cause = &x
	c.Undone = Proof{Done: true, Says: says, Seen: seen}
	c.judge()
}

// judge asks the person once all is there that can be.
func (c *Case) judge() {
	if c.Step == Looking && c.Fails.Done && c.Undone.Done && (c.Began.Done || c.Began.Cannot) {
		c.Step = Asking
	}
}

// Proven reports whether all three are there.
func (c *Case) Proven() bool { return c.Fails.Done && c.Began.Done && c.Undone.Done }

// Suspected reports whether only what can't be checked here is missing.
func (c *Case) Suspected() bool { return c.Fails.Done && c.Began.Cannot && c.Undone.Done }

// Stamp is the word over the board.
func (c *Case) Stamp() string {
	switch {
	case c.Proven():
		return "PROVEN"
	case c.Suspected():
		return "STRONG SUSPICION"
	case c.Test == nil && len(c.Tried) > 0:
		return "NOT SEEN YET"
	}
	return "OPEN"
}

// KeepLooking goes back to the board. What was proven about the test stays, but the
// cause has to be proven again.
func (c *Case) KeepLooking() {
	c.Step, c.Undone, c.Cause, c.Fixer, c.Tested, c.Away = Looking, Proof{}, nil, "", "", ""
}

// Fix begins the fix that the person has said yes to.
func (c *Case) Fix(who string) {
	c.Step, c.Fixer, c.Failed, c.Tested, c.Away = Fixing, who, 0, "", ""
}

// Lost goes back to the question about the fix, because its thread or its copy is gone.
func (c *Case) Lost() { c.Step, c.Fixer, c.Tested, c.Away = Asking, "", "", "" }

// Again gives the case to another detective. The board stays, the proofs were made in
// the copy of the one before.
func (c *Case) Again(who string) {
	c.KeepLooking()
	c.Detective, c.Test, c.Fails, c.Began = who, nil, Proof{}, Proof{}
}

// Holds notes how this version of the fix did.
func (c *Case) Holds(ok bool, version string, seen Seen) {
	c.Tested = version
	if ok {
		c.Step = Held
		return
	}
	c.Failed++
	_, _ = c.Pin(Clue{Text: fmt.Sprintf("Fix %d did not hold", c.Failed), Seen: seen})
}

// Close ends it.
func (c *Case) Close(how string) { c.Step, c.End = Closed, how }

// Number is that of the suspect with this title, or 0.
func (c *Case) Number(title string) int {
	title = strings.Join(strings.Fields(title), " ")
	return 1 + slices.IndexFunc(c.Suspects, func(s Suspect) bool { return strings.EqualFold(s.Title, title) })
}

var (
	isVersion = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	isThread  = regexp.MustCompile(`^t[1-9][0-9]{0,5}$`)
)

// fits reports whether a test from a file could have been made here. Its words become
// commands, versions for git and folders.
func (t *Test) fits() bool {
	switch {
	case !isVersion.MatchString(t.Version), t.Sub != "" && !filepath.IsLocal(t.Sub),
		t.Minutes < 1 || t.Minutes > 120, t.Runs < 1 || t.Runs > 100, t.Failed < 1 || t.Failed > t.Runs,
		t.Sometimes() && t.Failed < 2:
		return false
	case t.Look != "":
		return t.Line == ""
	}
	return check.Bad(t.Line, t.Shows) == "" && t.Shows != ""
}

// Check says what is wrong with one from a file, which anybody could have changed.
func (c *Case) Check() error {
	bad := errors.New("the case doesn't fit together")
	switch c.Step {
	case Looking:
	case Asking:
		if !c.Proven() && !c.Suspected() {
			return bad
		}
	case Fixing, Held:
		if c.Fixer == "" || !c.Proven() && !c.Suspected() {
			return bad
		}
	default:
		return bad
	}
	if c.Detective == "" || c.Fails.Done && c.Test == nil || c.Undone.Done && c.Cause == nil || len(c.Clues) > mostCards || len(c.Suspects) > mostCards {
		return bad
	}
	version := func(s string) bool { return s == "" || isVersion.MatchString(s) }
	switch {
	case !isThread.MatchString(c.Detective), c.Fixer != "" && !isThread.MatchString(c.Fixer), c.Fixer == c.Detective,
		c.Test != nil && !c.Test.fits(), !version(c.Tested), !version(c.Away), c.Step == Held && c.Tested == "", c.Failed < 0,
		c.Cause != nil && (!version(c.Cause.Version) || c.Cause.Others != "" && check.Bad(c.Cause.Others, "") != ""):
		return bad
	}
	for _, x := range c.Clues {
		if x.Suspect < 0 || x.Suspect > len(c.Suspects) || x.Seen.What == "" {
			return bad
		}
	}
	return nil
}
