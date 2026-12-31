// Package night keeps the list of a Night shift: jobs that agents work through
// while the person sleeps. It says which job may begin, when the night is over and
// what came of each job. Like the crew, it knows no window, no tool and no disk:
// the window tells it what happened, and asks it what is due.
//
// What always holds:
//
//   - The list is the one that the person said yes to. Nothing is added to it.
//   - A question is never answered. A job with one is parked, and the next begins.
//   - A job is done only when a test command passed, as its tool reported it. What
//     an agent says about that counts for nothing.
//   - After a restart nothing goes on without the person.
package night

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/blightedodyssey/hack.s/internal/laptop"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// State is what a job is at. The window, the bar and the report all go by it.
type State string

const (
	Waiting  State = "not started"
	Running  State = "running"
	Pausing  State = "paused" // goes on by itself at Until
	Parked   State = "parked" // until the person sees to it
	Done     State = "done"   // and its tests passed
	Untested State = "finished, not tested"
	Failed   State = "failed"
)

// Over reports whether nothing more comes of a job in this night.
func (s State) Over() bool { return s == Parked || s.Finished() || s == Failed }

// Finished reports whether it got to its end.
func (s State) Finished() bool { return s == Done || s == Untested }

// Job is one of the list.
type Job struct {
	Title string `json:"title"`
	Text  string `json:"text"`            // what the helper is told
	Goal  string `json:"goal"`            // what done means
	Kind  string `json:"kind,omitempty"`  // of work, for whoever picks an agent
	After int    `json:"after,omitempty"` // the number of the job whose work it begins with, from 1 on
	Agent string `json:"agent"`
	Model string `json:"model,omitempty"`
	// Other is the agent for the second try, and for when the first one has reached
	// its limit. The start box names it. "" is for none.
	Other      string `json:"other,omitempty"`
	OtherModel string `json:"other_model,omitempty"`
	Effort     string `json:"effort,omitempty"`
	Note       string `json:"note,omitempty"` // about the pick

	State State  `json:"state"`
	Task  int    `json:"task,omitempty"` // its number in the crew, once it has begun
	Tried bool   `json:"tried,omitempty"`
	Why   string `json:"why,omitempty"`  // it is not done, or not begun
	Asks  bool   `json:"asks,omitempty"` // its question is still open, and can be answered

	Began  time.Time     `json:"began,omitzero"`
	Until  time.Time     `json:"until,omitzero"`
	Worked time.Duration `json:"worked,omitempty"`
	Said   string        `json:"said,omitempty"` // its own last words
	Test   string        `json:"test,omitempty"` // the last command that ran tests
	Files  int           `json:"files,omitempty"`
	Added  int           `json:"added,omitempty"`
	Gone   int           `json:"gone,omitempty"`  // lines that it took out
	Blind  bool          `json:"blind,omitempty"` // nobody could look what it changed
	Kept   bool          `json:"kept,omitempty"`  // its work is in the person's folder
}

// Rules are the person's settings.
type Rules struct {
	Hours, Days int // percent of the 5-hour and the 7-day limit from which no new job begins
	Hot, Cool   int // degrees
	Longest     time.Duration
	Together    int // jobs at once
}

// What is not a setting.
const (
	hotFor   = 2 * time.Minute // before heat counts
	rest     = 2 * time.Minute // between jobs when nobody knows the heat
	gap      = 5 * time.Minute // a clock that jumps this far has slept
	lowest   = 30              // percent of the battery
	leastRun = int64(2 << 30)  // bytes for another copy
	inARow   = 3               // failures
	slack    = time.Minute     // after a limit starts again
	// Most is how many jobs a list can have.
	Most = 50
	// each is how many turns the yes covers for each job: two tries, and going on
	// after a limit or a lost connection. some are on top, for a short list.
	each, some = 4, 6
)

var patience = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

// Span is some time.
type Span struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// Night is the whole list and what came of it.
type Night struct {
	Jobs  []Job     `json:"jobs"`
	End   time.Time `json:"end"`
	Began time.Time `json:"began,omitzero"` // zero until the person has said yes
	Over  time.Time `json:"over,omitzero"`
	Why   string    `json:"why,omitempty"`   // it was over
	Bound int       `json:"bound,omitempty"` // turns that the yes covers
	Turns int       `json:"turns,omitempty"`
	Slept []Span    `json:"slept,omitempty"`
	Last  time.Time `json:"last,omitzero"`   // when the clock was last looked at
	Seen  bool      `json:"seen,omitempty"`  // the person has had the report before them
	Spent []string  `json:"spent,omitempty"` // agents that reached a limit of which nobody knows the end
	Note  string    `json:"note,omitempty"`  // something about the whole night that the report has to say

	Lost    int       `json:"lost,omitempty"`   // connections in a row
	Offline time.Time `json:"offline,omitzero"` // nothing begins before that
	Row     int       `json:"row,omitempty"`    // failures in a row

	// What only this window knows.
	hot    time.Time // since when it is too hot
	cools  bool      // it was too hot, and is not cool yet
	rested time.Time // when the last job was over
	facts  laptop.Facts
}

// Nights and what came of them end up in a file that somebody can change.
var errOdd = errors.New("the saved list doesn't fit together")

// Check reports whether this is a night that this package can have written.
func (n *Night) Check() error {
	if len(n.Jobs) > Most || min(n.Bound, n.Turns, n.Lost, n.Row) < 0 {
		return errOdd
	}
	for i, j := range n.Jobs {
		known := slices.Contains([]State{Waiting, Running, Pausing, Parked, Done, Untested, Failed}, j.State)
		if !known || j.After < 0 || j.After > i || j.Title == "" || j.Text == "" || j.Agent == "" ||
			min(j.Task, j.Files, j.Added, j.Gone, int(j.Worked)) < 0 || j.State != Waiting && j.State != Failed && j.Task == 0 {
			return errOdd
		}
	}
	return nil
}

// On reports whether the night goes on now.
func (n *Night) On() bool { return !n.Began.IsZero() && n.Over.IsZero() }

// Begin starts the night.
func (n *Night) Begin(now time.Time) {
	now = now.Round(0)
	n.Began, n.Last, n.Bound = now, now, each*len(n.Jobs)+some
	for i := range n.Jobs {
		n.Jobs[i].State = Waiting
	}
}

// Pass has the time go on. slept is what the computer slept through just now, or
// zero. works says whether an agent is really at a job, which counts its time.
//
// Go's own clock stands still while the computer sleeps, and Round(0) leaves only
// the one on the wall.
func (n *Night) Pass(now time.Time, works func(i int) bool) (slept time.Duration) {
	now = now.Round(0)
	d := now.Sub(n.Last)
	switch {
	case d <= 0:
	case d >= gap:
		n.Slept, slept = append(n.Slept, Span{n.Last, now}), d
	default:
		for i := range n.Jobs {
			if n.Jobs[i].State == Running && works(i) {
				n.Jobs[i].Worked += d
			}
		}
	}
	n.Last = now
	return slept
}

// Feel takes in how the computer is doing.
func (n *Night) Feel(f laptop.Facts, r Rules, now time.Time) {
	n.facts = f
	switch {
	case f.Heat > r.Hot:
		if n.hot.IsZero() {
			n.hot = now
		}
		n.cools = n.cools || now.Sub(n.hot) >= hotFor
	default:
		n.hot = time.Time{}
		n.cools = n.cools && f.Heat >= r.Cool
	}
}

// Stop says why the whole night has to end now, or "".
func (n *Night) Stop(now time.Time) string {
	busy := false
	for _, j := range n.Jobs {
		busy = busy || !j.State.Over()
	}
	switch {
	case !busy:
		return Through
	case !now.Before(n.End):
		return "The end time came."
	case Empty(n.facts):
		return fmt.Sprintf("The charger was out and the battery at %d%%.", n.facts.Charge)
	case n.Row >= inARow:
		return fmt.Sprintf("%d jobs in a row failed, so something bigger is wrong.", inARow)
	case n.Lost > len(patience):
		return "The connection, or the service of the agent, was gone, also after three more tries."
	case n.Turns > n.Bound, n.Turns == n.Bound && !n.running():
		return "The agents have used all the turns that your yes covered."
	}
	return ""
}

// Through and Nothing are why a night ends that did all it could.
const (
	Through = "The list was through."
	Nothing = "Nothing that was left could begin."
)

func (n *Night) running() bool {
	return slices.ContainsFunc(n.Jobs, func(j Job) bool { return j.State == Running })
}

// Hold says why nothing begins now although the night goes on, or "".
func (n *Night) Hold(r Rules, now time.Time) string {
	working := 0
	for _, j := range n.Jobs {
		if j.State == Running {
			working++
		}
	}
	switch {
	case working >= max(1, r.Together):
		return "Another job is at work."
	case n.facts.Battery && !n.facts.Charger:
		return "The charger is out."
	case n.cools:
		return fmt.Sprintf("The laptop is too hot, at %d degrees.", n.facts.Heat)
	case n.facts.Heat == 0 && now.Before(n.rested.Add(rest)):
		return "The laptop rests between two jobs."
	case now.Before(n.Offline):
		return "The agents can't be reached."
	case n.Turns >= n.Bound:
		return "The turns that your yes covered are used up."
	}
	return ""
}

// Empty reports whether a battery is too low to even begin with.
func Empty(f laptop.Facts) bool {
	return f.Battery && !f.Charger && f.Charge >= 0 && f.Charge < lowest
}

// Full reports whether there is no room on the disk for another copy.
func (n *Night) Full() bool { return n.facts.Free >= 0 && n.facts.Free < leastRun }

// Limit says until when no new job may begin with an agent whose plan is like
// this, and which limit that is. until is zero when nobody knows, and why "" when
// one may begin.
func Limit(plan []provider.Window, r Rules, now time.Time) (until time.Time, why string) {
	unknown := false
	for _, w := range plan {
		most := map[string]int{"5h": r.Hours, "7d": r.Days}[w.Name]
		if most == 0 || w.Used*100 < float64(most) || !w.Resets.IsZero() && !w.Resets.Add(slack).After(now) {
			continue
		}
		if w.Resets.IsZero() {
			unknown = true
		}
		if why == "" || w.Resets.After(until) {
			until, why = w.Resets, "the "+w.Name+" limit is "+fmt.Sprint(int(w.Used*100+0.5))+"% used"
		}
	}
	if unknown {
		until = time.Time{}
	}
	return until, why
}

// Next is the job that begins now, by its place in the list, or -1. It is the first
// one that can. plan is what is known of an agent's limits. Why a job waits is
// noted in it, so the report can say so.
func (n *Night) Next(plan func(agent string) []provider.Window, r Rules, now time.Time) (at int, agent, model string) {
	for i := range n.Jobs {
		j := &n.Jobs[i]
		if j.State != Waiting {
			continue
		}
		if j.After > 0 {
			if why := n.waitsFor(i); why != "" {
				j.Why = why
				continue
			}
		}
		until, why := Limit(plan(j.Agent), r, now)
		if why == "" {
			return i, j.Agent, j.Model
		}
		j.Why = "Its agent was not started, because " + why + "."
		if !until.IsZero() && until.Add(slack).Before(n.End) {
			continue // it starts again in time
		}
		if j.Other != "" {
			if _, why := Limit(plan(j.Other), r, now); why == "" {
				return i, j.Other, j.OtherModel
			}
		}
	}
	return -1, "", ""
}

// Stuck reports whether nothing runs, goes on or can begin any more in this night:
// all that is left waits for a limit that lasts longer, or builds on something that
// is not finished and won't be.
func (n *Night) Stuck(plan func(agent string) []provider.Window, r Rules, now time.Time) bool {
	comes := make([]bool, len(n.Jobs)) // a job can still get finished, or is
	for i, j := range n.Jobs {         // each builds only on one before it
		switch j.State {
		case Running, Pausing:
			return false
		case Done, Untested:
			comes[i] = true
		case Waiting:
			if j.After > 0 && !comes[j.After-1] {
				continue
			}
			for _, agent := range []string{j.Agent, j.Other} {
				until, why := Limit(plan(agent), r, now)
				if agent != "" && (why == "" || !until.IsZero() && until.Add(slack).Before(n.End)) {
					return false
				}
			}
		}
	}
	return true
}

// waitsFor says on which unfinished job another one builds, or "".
func (n *Night) waitsFor(i int) string {
	after := n.Jobs[i].After
	if after == 0 || n.Jobs[after-1].State.Finished() {
		return ""
	}
	if s := n.Jobs[after-1].State; s != Failed {
		return fmt.Sprintf("It builds on job %d, which is %s.", after, s)
	}
	return fmt.Sprintf("It builds on job %d, which failed.", after)
}

// Start notes that a job has begun, as a task of the crew.
func (n *Night) Start(i, task int, agent, model string, now time.Time) {
	j := &n.Jobs[i]
	if agent != j.Agent { // the one that the start box named for this
		j.Agent, j.Model, j.Other, j.OtherModel = agent, model, j.Agent, j.Model
	}
	j.State, j.Task, j.Why, j.Began = Running, task, "", now
}

// Ask parks a job because of its open question, and Answered lets it go on.
func (n *Night) Ask(i int) {
	n.Jobs[i].State, n.Jobs[i].Asks, n.Jobs[i].Why = Parked, true, "It has a question for you."
	n.quiet()
}

func (n *Night) Answered(i int) {
	n.Jobs[i].State, n.Jobs[i].Asks, n.Jobs[i].Why = Running, false, ""
}

// Park sets a job aside until the person sees to it.
func (n *Night) Park(i int, why string) {
	j := &n.Jobs[i]
	j.State, j.Asks, j.Why, j.Until = Parked, false, why, time.Time{}
	n.quiet()
}

func (n *Night) quiet() { n.rested = n.Last }

// Finish notes the end of a job. passed is whether the last command that ran tests
// did well, and sure whether that can be told at all.
func (n *Night) Finish(i int, said, test string, passed, sure bool) {
	j := &n.Jobs[i]
	j.Said, j.Test, j.State, j.Why, j.Asks = said, test, Untested, "", false
	switch {
	case test == "":
		j.Why = "It ran no tests that its tool told of."
	case !sure:
		j.Why = "It ran tests, but they prove nothing: nobody knows how they ended, others had failed before, or something came after them."
	case passed:
		j.State = Done
	}
	n.Row, n.Lost, n.Offline = 0, 0, time.Time{}
	n.quiet()
}

// Fail notes that a try went wrong. again says that the other agent may have it
// once more.
func (n *Night) Fail(i int, why string) (again bool) {
	j := &n.Jobs[i]
	j.Why, j.Asks = why, false
	n.quiet()
	if !j.Tried && j.Other != "" && n.On() {
		return true
	}
	j.State = Failed
	n.Row++
	return false
}

// Again has the other agent begin a job anew.
func (n *Night) Again(i int) {
	j := &n.Jobs[i]
	j.Agent, j.Model, j.Other, j.OtherModel = j.Other, j.OtherModel, j.Agent, j.Model
	j.State, j.Tried, j.Said, j.Test, j.Files, j.Added, j.Gone = Running, true, "", "", 0, 0, 0
}

// Limited notes that a limit was reached in the middle of a job. That is a pause
// and no failure. until is when it starts again, or zero.
func (n *Night) Limited(i int, until time.Time) {
	j := &n.Jobs[i]
	if until.IsZero() || !until.Add(slack).Before(n.End) {
		why := "Its agent has reached a limit, and nobody knows until when."
		if !until.IsZero() {
			why = "Its agent has reached a limit that lasts until " + until.Local().Format("Mon 15:04") + "."
		}
		n.Park(i, why)
		return
	}
	j.State, j.Until, j.Why = Pausing, until.Add(slack), "Its agent has reached a limit."
	n.quiet()
}

// Dropped notes that the connection was lost in the middle of a job.
func (n *Night) Dropped(i int, now time.Time) {
	if now = now.Round(0); !now.Before(n.Offline) {
		n.Lost++ // and not once for each job that the same outage hits
	}
	if n.Lost > len(patience) {
		n.Park(i, "Its agent could not be reached.")
		return
	}
	if !now.Before(n.Offline) {
		n.Offline = now.Add(patience[n.Lost-1])
	}
	j := &n.Jobs[i]
	j.State, j.Until, j.Why = Pausing, n.Offline, "Its agent could not be reached."
}

// GoesOn is the job whose pause is over, or -1.
func (n *Night) GoesOn(now time.Time) int {
	return slices.IndexFunc(n.Jobs, func(j Job) bool { return j.State == Pausing && !now.Before(j.Until) })
}

// Resume lets one go on in the same conversation.
func (n *Night) Resume(i int) {
	n.Jobs[i].State, n.Jobs[i].Why, n.Jobs[i].Until, n.Jobs[i].Asks = Running, "", time.Time{}, false
}

// Close ends the night. running are the jobs that have to be stopped now.
func (n *Night) Close(why string, now time.Time) (running []int) {
	n.Over, n.Why, n.Offline = now, why, time.Time{}
	for i := range n.Jobs {
		switch j := &n.Jobs[i]; j.State {
		case Running:
			running = append(running, i)
			n.Park(i, "The night was over while it worked.")
		case Pausing:
			n.Park(i, cmp.Or(j.Why, "It was paused.")+" Then the night was over.")
		case Waiting:
			j.Why = cmp.Or(n.waitsFor(i), j.Why, "The night was over before its turn.")
		}
	}
	return running
}

// Reopen is for a night that comes back with the session. What ran was cut off, and
// no question from before can be answered. saved is when the file was written last.
func (n *Night) Reopen(saved time.Time) {
	for i := range n.Jobs {
		if j := &n.Jobs[i]; j.Asks {
			n.Park(i, "It had a question. The window has closed since then, so it has to ask again.")
		} else if j.State == Running && !n.On() {
			n.Park(i, "The window closed while it worked.")
		}
	}
	if n.On() {
		if saved.Before(n.Last) {
			saved = n.Last
		}
		n.Close("The window closed, or the computer restarted, at about "+saved.Local().Format("15:04")+".", saved)
	}
}

// Rest is a new list of what has not begun, for another night. Jobs that build on
// one that is not in it are left out.
func (n *Night) Rest() (jobs []Job) {
	at := map[int]int{} // old number to new one
	for i, j := range n.Jobs {
		if j.State != Waiting || j.After > 0 && at[j.After] == 0 {
			continue
		}
		j.After, j.Why = at[j.After], ""
		jobs = append(jobs, j)
		at[i+1] = len(jobs)
	}
	return jobs
}

// Count is how many jobs are in one of these states.
func (n *Night) Count(in ...State) (c int) {
	for _, j := range n.Jobs {
		if slices.Contains(in, j.State) {
			c++
		}
	}
	return c
}

// Part is how much of the night is over, from 0 to 1.
func (n *Night) Part(now time.Time) float64 {
	all := n.End.Sub(n.Began)
	if n.Began.IsZero() || all <= 0 {
		return 0
	}
	return min(1, max(0, float64(now.Sub(n.Began))/float64(all)))
}

// Ends is the next time that a clock shows this, such as 07:00, or so many minutes
// from now, such as +30.
func Ends(clock string, now time.Time) (time.Time, error) {
	now = now.Round(0) // see Pass
	bad := fmt.Errorf("%q is no time such as 07:00 or +30", clock)
	if more, ok := strings.CutPrefix(clock, "+"); ok {
		n, err := strconv.Atoi(more)
		if err != nil || n < 1 || n > 24*60 {
			return time.Time{}, bad
		}
		return now.Add(time.Duration(n) * time.Minute), nil
	}
	t, err := time.Parse("15:04", clock)
	if err != nil {
		return time.Time{}, bad
	}
	end := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if !end.After(now) {
		end = time.Date(now.Year(), now.Month(), now.Day()+1, t.Hour(), t.Minute(), 0, 0, now.Location())
	}
	return end, nil
}
