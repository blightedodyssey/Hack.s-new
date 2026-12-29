package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
)

// These are the rules for tasks that wait: for a plan's limit, for another
// task, or for the person. They know no tool, no window and no real clock.
// Whoever uses them tells them what happened, saves the book, and only then
// does what they say. All times are in minutes.

// State is where a task stands.
type State string

const (
	Waiting State = "waiting" // for other tasks
	Ready   State = "ready"   // in line, for a place and for its plan
	Working State = "working" // its tool has a turn
	Limited State = "limited" // it began and was cut off, and goes on by itself
	Paused  State = "paused"  // only the person can let it go on
	Done    State = "done"
	Failed  State = "failed"
	Stopped State = "stopped"
)

func (s State) over() bool { return s == Done || s == Failed || s == Stopped }

const (
	places    = 3       // tasks that work at the same time
	margin    = 2       // after the announced reset, because it can be rounded
	longSleep = 30      // when the reset passed in a sleep longer than this, the person is asked
	farAway   = 24 * 60 // a reset further away than this needs a yes
	maxAlone  = 3       // times a task goes on without a word from the person
	noTime    = -1      // the tool did not say when the limit ends
	answerIn  = 5       // a look without an answer counts as failed
	tryFor    = 60      // a first try without an answer is asked about
)

// backoff is how long to wait after each look or try that found the limit
// still there. After the last one the person is asked.
var backoff = []int{5, 15, 30, 60, 60, 60}

// Clock is one moment, read from three clocks of Linux.
type Clock struct {
	Wall  int // CLOCK_REALTIME: anyone can set it
	Boot  int // CLOCK_BOOTTIME: nobody can set it, and it runs on in a sleep
	Awake int // CLOCK_MONOTONIC: stands still in a sleep
}

// What a plan can ask. Each is one question for all of its tasks.
const (
	asksSleep = "The limit started again while the computer was asleep. Go on?"
	asksFar   = "The limit lasts for more than a day. Wait for it?"
	asksTime  = "Nobody says when the limit starts again. Try now?"
	asksLate  = "The limit did not start again when it should have. Look again?"
	asksHang  = "The first try has had no answer for an hour. Let another task try?"
	asksBlind = "The tool does not say if the plan is free. Try now?"
	asksPost  = "The orchestrator did not take the report. Send it again?"
)

// question is what the person reads. A yes that can cost money says so.
func (g *Gate) question() string {
	if g.Asks == asksBlind || g.Credits && (g.Asks == asksTime || g.Asks == asksHang) {
		return g.Asks + " If the plan is used up, this can cost credits."
	}
	return g.Asks
}

// Answer is what a tool says when it is asked if its plan is free.
type Answer int

const (
	Free   Answer = iota
	Full          // a clear no
	Maybe         // the numbers say no, but they can be old ones
	Silent        // no answer
)

// Task is one piece of work. All of it is saved.
type Task struct {
	ID    string
	Plans []string // the limits it uses up, the one of the whole plan first: "claude", "claude opus"
	After []string // tasks that have to be done first
	Group string   // its report goes out together with the others in here

	State State
	Why   string // for the person
	Known bool   // the model has answered, so the tool surely has the task
	Sent  int    // the number of its latest start, saved before it is sent
	Heard int    // the number of the latest start that the tool has confirmed
	Word  bool   // the next start has the person's yes
	Lacks bool   // it is paused because a task it waits for did not get done
	Auto  bool   // the latest start was one without the person
	Moved bool   // the model has answered since the latest start
	Alone int    // times it went on after a limit since the person's last word
	End   int    // how often it came to an end
	Told  int    // the latest end that was in a report that arrived
}

// Gate is what is known about one limit. It belongs to the plan and not to a
// task, because all tasks of a plan run into the same limit.
type Gate struct {
	Shut    bool
	New     bool   // nobody has looked in this window
	Until   int    // when to look, by the wall clock
	Boot    int    // the same moment by the clock that nobody can set
	Tries   int    // looks and tries that found the limit still there
	Rounds  int    // times in a row that it was not over and got a new time instead
	Looking int    // the number of the look that has no answer yet, or 0
	Probe   string // the one that may try first
	Since   int    // when the look or the try began, in minutes awake
	Far     int    // the person said yes to a wait until then
	Asks    string // what the person has to decide, or ""
	Credits bool   // more use would cost money
}

// Post is a report that waits for the orchestrator or is on its way.
type Post struct {
	Tasks  []string
	Ends   []int // which end of each
	Number int
	Sent   bool // saved before it is sent
	Since  int  // when that was, in minutes awake
	Asks   bool // it failed or has no answer, and the person decides
}

// Book is everything that is kept when the window closes.
type Book struct {
	Tasks []*Task
	Gates map[string]*Gate
	Post  *Post
	Again bool   // the next report may have arrived before, and says so
	Count int    // of looks and reports. Each gets a number, so that a late answer is not taken for a new one
	Lead  string // the orchestrator's plan
	Held  bool   // the window was closed, so nothing goes on without a yes

	last Clock
	nap  int    // minutes of sleep, until it was awake for longSleep
	up   int    // when the last sleep ended, in minutes awake
	off  string // the one rule that is switched off, to see if the simulation notices
}

// Action is something to do after the book was saved.
type Action struct {
	Do     string // start, look, report
	Task   string
	Number int    // of the start, the look or the report
	GoOn   bool   // "go on" instead of the whole task, because the tool has that
	Unsure bool   // the tool may have it already, and is told so
	Plan   string // to look at
	Tasks  []string
}

func newBook(lead string, now Clock) *Book {
	return &Book{Lead: lead, Gates: map[string]*Gate{}, last: now}
}

func (b *Book) task(id string) *Task {
	for _, t := range b.Tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (b *Book) gate(plan string) *Gate {
	if b.Gates[plan] == nil {
		b.Gates[plan] = &Gate{Shut: true, New: true} // look before the first start
		if b.off == "first" {
			b.Gates[plan] = &Gate{}
		}
	}
	return b.Gates[plan]
}

// Add puts a task into the book. It can only wait for tasks that are there
// already, so no two tasks can wait for each other.
func (b *Book) Add(t Task) error {
	if b.task(t.ID) != nil {
		return fmt.Errorf("there is already a task %s", t.ID)
	}
	for _, id := range t.After {
		if b.task(id) == nil {
			return fmt.Errorf("%s can't wait for %s, which does not exist", t.ID, id)
		}
	}
	t.State = Waiting
	for _, p := range t.Plans {
		b.gate(p)
	}
	b.Tasks = append(b.Tasks, &t)
	return nil
}

// Tick looks at the clocks and says what is to be done now. It is called once
// a minute and after everything that happens. There is no long timer, because
// one that stands still in a sleep comes too late.
func (b *Book) Tick(now Clock) (do []Action) {
	b.wake(now)
	b.unblock()
	if b.Held {
		return nil
	}
	for _, p := range slices.Sorted(maps.Keys(b.Gates)) {
		g := b.Gates[p]
		switch {
		case !g.Shut || g.Asks != "":
		case g.Looking > 0:
			if now.Awake-g.Since > answerIn && b.off != "hang" {
				b.Look(p, g.Looking, Silent, noTime, false, now)
			}
		case g.Probe != "":
			switch {
			case g.Probe == reportID: // asks for itself
			case !b.trying(g) && !b.could(b.task(g.Probe), p) && b.off != "pass":
				b.probe(p) // the limit of its model came in between
			case b.trying(g) && now.Awake-g.Since > tryFor && b.off != "hang":
				g.Asks = asksHang
			}
		case g.due(now) && b.wanted(p) && (b.off != "clock" || now.Wall >= g.Until):
			b.Count++
			g.Looking, g.Since = b.Count, now.Awake
			do = append(do, Action{Do: "look", Plan: p, Number: b.Count})
		}
	}
	return append(append(do, b.report()...), b.starts()...)
}

// wake finds out if the computer slept since the last time. Whatever comes
// first after a sleep has to go through here, also the answer to an old look.
// Sleeps with less than longSleep between them count as one.
func (b *Book) wake(now Clock) {
	slept := (now.Boot - b.last.Boot) - (now.Awake - b.last.Awake)
	b.last = now
	if slept <= 0 {
		return
	}
	if now.Awake-b.up > longSleep {
		b.nap = 0
	}
	b.nap, b.up = b.nap+slept, now.Awake
	if b.nap <= longSleep || b.off == "sleep" {
		return
	}
	for p, g := range b.Gates {
		if g.Shut && !g.New && g.Asks == "" && !b.trying(g) && (g.due(now) || g.Looking > 0 || g.Probe != "") && b.wanted(p) {
			g.Asks, g.Looking, g.Probe = asksSleep, 0, ""
		}
	}
}

// trying reports whether the first try is under way, and not only allowed.
func (b *Book) trying(g *Gate) bool {
	switch g.Probe {
	case "":
		return false
	case reportID:
		return b.Post != nil && b.Post.Sent
	}
	return b.task(g.Probe).State == Working
}

// due reports whether it is time to look. One of the two clocks is enough,
// because a look is free and starts nothing.
func (g *Gate) due(now Clock) bool { return now.Wall >= g.Until || now.Boot >= g.Boot }

func (g *Gate) in(minutes int, now Clock) { g.Until, g.Boot = now.Wall+minutes, now.Boot+minutes }

// wanted reports whether anything waits for this plan. When nothing does,
// nobody looks and nobody is asked.
func (b *Book) wanted(plan string) bool {
	return b.Lead == plan && b.Post != nil && !b.Post.Sent ||
		slices.ContainsFunc(b.Tasks, func(t *Task) bool { return b.could(t, plan) })
}

// could reports whether a task waits for this limit now. One that waits for
// the limit of its model comes later: its own model is tried first.
func (b *Book) could(t *Task, plan string) bool {
	i := slices.Index(t.Plans, plan)
	return i >= 0 && (t.State == Limited || t.State == Ready) &&
		!slices.ContainsFunc(t.Plans[i+1:], func(p string) bool { return !b.lets(p, t.ID) })
}

// lets reports whether a limit lets this one start.
func (b *Book) lets(plan, id string) bool {
	g := b.gate(plan)
	return !g.Shut || g.Probe == id && g.Asks == ""
}

// unblock moves tasks into the line when those before them are done, and tells
// the person when one of those will not get done.
func (b *Book) unblock() {
	for _, t := range b.Tasks {
		if t.State != Waiting && !(t.State == Paused && t.Lacks) {
			continue
		}
		left, lacks := 0, ""
		for _, id := range t.After {
			switch s := b.task(id).State; {
			case s == Failed || s == Stopped:
				lacks = id
			case s != Done:
				left++
			}
		}
		t.State, t.Why, t.Lacks = Waiting, "", false
		switch {
		case b.off == "order":
			t.State = Ready
		case lacks != "":
			t.State, t.Why, t.Lacks = Paused, lacks+" did not get done", true
		case left == 0:
			t.State = Ready
		}
	}
}

// starts gives out the free places: first to the one that may try, then to
// what was cut off, then in the order in which the tasks were made.
func (b *Book) starts() (do []Action) {
	used := 0
	var line []*Task
	for _, t := range b.Tasks {
		switch t.State {
		case Working:
			used++
		case Limited, Ready:
			line = append(line, t)
		}
	}
	rank := func(t *Task) int {
		switch {
		case slices.ContainsFunc(t.Plans, func(p string) bool { return b.gate(p).Probe == t.ID }):
			return 0
		case t.State == Limited && b.off != "line":
			return 1
		}
		return 2
	}
	slices.SortStableFunc(line, func(x, y *Task) int { return cmp.Compare(rank(x), rank(y)) })
	for _, t := range line {
		if used >= places && b.off != "places" {
			break
		}
		plans := t.Plans
		if b.off == "whole" {
			plans = plans[len(plans)-1:]
		}
		if b.off != "gate" && slices.ContainsFunc(plans, func(p string) bool { return !b.lets(p, t.ID) }) {
			continue
		}
		for _, p := range t.Plans {
			if g := b.gate(p); g.Probe == t.ID {
				g.Since = b.last.Awake
			}
		}
		used++
		unsure := t.Heard != t.Sent || t.Sent > 0 && !t.Known
		t.Auto = t.State == Limited && !t.Word
		t.State, t.Why, t.Word, t.Moved = Working, "", false, false
		t.Sent++
		do = append(do, Action{Do: "start", Task: t.ID, Number: t.Sent, GoOn: t.Known && b.off != "text", Unsure: unsure})
	}
	return do
}

// at finds the task of a message from a tool. A message about an older turn,
// or about one that the person has stopped, counts for nothing.
func (b *Book) at(id string, n int) *Task {
	if t := b.task(id); t.State == Working && (t.Sent == n || b.off == "number") {
		return t
	}
	return nil
}

// Began is the tool's word that it has taken in start n.
func (b *Book) Began(id string, n int) {
	if t := b.at(id, n); t != nil {
		t.Heard = n
	}
}

// Answered is the first word of the model after a start. It proves that the
// limit is over, and lets the others in.
func (b *Book) Answered(id string, n int) {
	if t := b.at(id, n); t != nil {
		t.Heard, t.Moved, t.Known = n, true, true
		b.open(id)
	}
}

func (b *Book) open(id string) {
	for _, g := range b.Gates {
		if g.Probe == id {
			*g = Gate{Credits: g.Credits}
		}
	}
}

// Hit is a turn that ended because a limit is used up. plan says which one,
// and until is the announced reset, or noTime.
func (b *Book) Hit(id string, n int, plan string, until int, now Clock) {
	b.wake(now)
	t := b.at(id, n)
	if t == nil {
		return
	}
	b.shut(plan, id, until, now)
	t.State, t.Heard = Limited, n
	if t.Auto && t.Moved {
		t.Alone++
	}
	if t.Alone >= maxAlone && b.off != "count" {
		t.State, t.Why = Paused, "it went on three times and is still not done"
	}
	b.gives(id) // the try for its other limits
}

// shut closes a plan for all of its tasks. by is who found out: a task, the
// report, or "" for a look.
func (b *Book) shut(plan, by string, until int, now Clock) {
	g := b.gate(plan)
	known := g.Shut && g.Probe != by
	if known && (until == noTime || until+margin <= g.Until) {
		return // another task found out before
	}
	first := !g.Shut || g.New
	late := !first && !known && now.Wall >= g.Until && now.Boot >= g.Boot
	g.Shut, g.New, g.Looking = true, false, 0
	if !known || !b.trying(g) {
		g.Probe = ""
	}
	if until != noTime && g.Asks != asksSleep && g.Asks != asksFar && b.off != "old" {
		g.Asks = "" // asked before this time was known
	}
	switch {
	case until == noTime && first:
		g.in(0, now) // the tool may know more when it is asked
	case until == noTime || until+margin <= now.Wall:
		if first {
			g.in(0, now)
		}
		b.later(g, now)
	default:
		wait := until + margin - now.Wall
		if wait > 60 {
			g.Tries = 0
			if late {
				g.Rounds++
			}
			if g.Rounds >= len(backoff) && b.off != "rounds" {
				g.Rounds, g.Asks = 0, asksLate
			}
		} else if !first && !known {
			b.later(g, now) // counts, so that small steps do not go on for ever
			if g.Asks != "" {
				return
			}
			wait = max(wait, g.Until-now.Wall)
		}
		g.in(wait, now)
		if wait > farAway && g.Until > g.Far+60 && b.off != "far" {
			g.Asks = asksFar
		}
	}
}

// later puts off the next look. A clock that has not come to the announced
// time keeps it, because the other one may have been set.
func (b *Book) later(g *Gate, now Clock) {
	g.Looking = 0
	wall, boot := now.Wall >= g.Until, now.Boot >= g.Boot
	if g.Tries >= len(backoff) {
		g.Tries, g.Asks = 0, asksLate
		return
	}
	in := backoff[g.Tries]
	switch b.off {
	case "retry":
		in = 1 << 40
	case "backoff":
		in, g.Tries = 1, -1
	}
	if g.Tries++; !boot {
		g.Tries = min(g.Tries, 3)
	}
	if wall {
		g.Until = now.Wall + in
	}
	if boot {
		g.Boot = now.Boot + in
	}
}

// Look is what a tool says when it is asked if its plan is free. It asks no
// model for that, so it costs nothing.
func (b *Book) Look(plan string, n int, a Answer, until int, credits bool, now Clock) {
	b.wake(now)
	g := b.gate(plan)
	if g.Looking == 0 || g.Looking != n && b.off != "number" {
		return // meanwhile a task found out, or the answer came too late
	}
	first := g.New
	g.Looking, g.New = 0, false
	if a != Silent {
		g.Credits = credits
	}
	both := now.Wall >= g.Until && now.Boot >= g.Boot
	switch {
	case a == Free && first:
		*g = Gate{Credits: g.Credits}
	case a == Free:
		b.probe(plan)
	case a == Silent && first && b.off != "money":
		g.Asks = asksBlind
	case a == Silent && first:
		b.probe(plan)
	case a == Silent:
		b.later(g, now)
	case until != noTime && until+margin > now.Wall && both:
		b.shut(plan, "", until, now)
	case until == noTime && g.Tries == 0:
		g.Asks = asksTime
	case a == Full, g.Credits && b.off != "money", !both:
		// A try would show if the number is an old one, but with credits it
		// could cost money.
		b.later(g, now)
	default:
		b.probe(plan)
	}
}

// probe lets one try first. The others follow when the model has answered it.
func (b *Book) probe(plan string) {
	g := b.gate(plan)
	if b.off == "probe" {
		*g = Gate{Credits: g.Credits}
		return
	}
	g.Probe = ""
	if b.Lead == plan && b.Post != nil && !b.Post.Sent {
		g.Probe = reportID
		return
	}
	for _, s := range []State{Limited, Ready} {
		for _, t := range b.Tasks {
			if t.State == s && b.could(t, plan) {
				g.Probe = t.ID
				return
			}
		}
	}
}

// Spent is news about a plan in between. When it is used up, nothing new
// starts, also when no task was refused: then credits pay for what goes on.
func (b *Book) Spent(plan string, full, credits bool, until int, now Clock) {
	b.wake(now)
	g := b.gate(plan)
	g.Credits = credits
	switch {
	case full && b.off != "money" && (!g.Shut || g.Probe != "" || g.Looking > 0):
		b.shut(plan, g.Probe, until, now) // also when one is trying: credits would let that succeed
	case !full && g.Shut && !g.New && g.Probe == "" && g.Looking == 0 && g.Asks != asksSleep && b.off != "early":
		g.in(0, now) // it was lifted early, so look
		g.Asks = ""
	}
}

// Ended is the end of a turn that no limit cut off.
func (b *Book) Ended(id string, n int, err string) {
	t := b.at(id, n)
	if t == nil {
		return
	}
	// One that failed before the model said a word may not have the task.
	t.State, t.Heard, t.Known = Done, n, t.Known || err == "" || b.off == "known"
	if t.End++; err != "" {
		t.State, t.Why = Failed, err
	}
	b.gives(id)
}

// gives passes the first try on, when its owner ends without an answer.
func (b *Book) gives(id string) {
	for _, p := range slices.Sorted(maps.Keys(b.Gates)) {
		if g := b.Gates[p]; g.Probe == id {
			if g.Asks == asksHang {
				g.Asks = ""
			}
			b.probe(p)
		}
	}
}

// Stop is the person's. It also ends a wait.
func (b *Book) Stop(id string) {
	if t := b.task(id); !t.State.over() {
		t.State, t.Why, t.Lacks = Stopped, "you stopped it", false
		t.End++
		b.gives(id)
	}
}

// GoOn is the person's yes for one task that is paused, failed or stopped. If
// it waits for a task that did not get done, it now starts without that.
func (b *Book) GoOn(id string) {
	t := b.task(id)
	if t.State != Paused && t.State != Failed && t.State != Stopped {
		return
	}
	if t.Lacks {
		t.After = slices.DeleteFunc(slices.Clone(t.After), func(id string) bool { s := b.task(id).State; return s == Failed || s == Stopped })
	}
	t.Alone, t.Why, t.Lacks, t.Word = 0, "", false, true
	if t.State = Waiting; t.Sent > 0 {
		t.State = Limited
	}
}

// Yes is the person's answer to what a plan asks.
func (b *Book) Yes(plan string, now Clock) {
	g := b.gate(plan)
	asks := g.Asks
	if asks == "" {
		return
	}
	g.Asks, g.Tries, g.Rounds = "", 0, 0
	if asks == asksFar {
		g.Far = g.Until
	}
	switch asks {
	case asksTime, asksHang, asksBlind:
		b.probe(plan)
	case asksFar:
	default:
		g.in(0, now)
	}
}

// Reopen is a new window with a saved book. What worked was cut off. Nothing
// goes on by itself, because the person may have closed the window to end it.
func (b *Book) Reopen(now Clock) {
	b.last = now
	for _, t := range b.Tasks {
		if t.State == Working {
			t.State, t.Why = Limited, "the window closed while it worked"
		}
		b.Held = b.Held || !t.State.over() || t.Told < t.End
	}
	for _, g := range b.Gates {
		if !g.Shut {
			*g = Gate{Shut: true, New: b.off != "first", Credits: g.Credits}
		}
		g.Looking, g.Probe = 0, ""
		if g.Asks == asksHang {
			g.Asks = ""
		}
		g.Boot = now.Boot + max(0, g.Until-now.Wall) // this clock began again if the computer did
	}
	if b.Post != nil && b.Post.Sent {
		b.Post, b.Again = nil, b.off != "again"
	}
	if b.off == "reopen" {
		b.Held = false
	}
}

// Resume is the person's yes after Reopen, one for everything. Only a wait of
// more than a day keeps its own question.
func (b *Book) Resume(now Clock) {
	b.Held = false
	for _, g := range b.Gates {
		if g.Asks != "" && g.Asks != asksFar {
			g.Asks, g.Tries, g.Rounds = "", 0, 0
			g.in(0, now)
		}
	}
	for _, t := range b.Tasks {
		t.Alone, t.Word = 0, true
	}
}

const reportID = "the report"

// report sends in one message what belongs together, because every message
// costs the orchestrator a turn. All that is complete goes along.
func (b *Book) report() []Action {
	if b.Post != nil && b.Post.Sent { // the orchestrator is at the last one
		if b.last.Awake-b.Post.Since > tryFor && b.off != "post" {
			b.Post.Asks = true
		}
		return nil
	}
	b.Post = nil
	var ids []string
	var ends []int
	for _, t := range b.Tasks {
		if t.State.over() && t.Told < t.End && (b.settled(t.Group) || b.off == "together") {
			ids, ends = append(ids, t.ID), append(ends, t.End)
		}
	}
	if len(ids) == 0 {
		b.gives(reportID)
		return nil
	}
	b.Post = &Post{Tasks: ids, Ends: ends}
	if !b.lets(b.Lead, reportID) && b.off != "gate" {
		return nil
	}
	b.Count++
	b.Post.Sent, b.Post.Since, b.gate(b.Lead).Since = true, b.last.Awake, b.last.Awake
	b.Post.Number = b.Count
	return []Action{{Do: "report", Tasks: ids, Number: b.Count, Unsure: b.Again}}
}

// SendAgain is the person's yes to asksPost.
func (b *Book) SendAgain() {
	if b.Post != nil && b.Post.Asks {
		b.Post.Sent, b.Post.Asks, b.Again = false, false, b.off != "again"
	}
}

// settled reports whether nothing in a group goes on soon without the person.
func (b *Book) settled(group string) bool {
	return !slices.ContainsFunc(b.Tasks, func(t *Task) bool { return t.Group == group && !t.State.over() && !b.asks(t) })
}

// asks reports whether a task stands still until the person says something, or
// for longer than a day.
func (b *Book) asks(t *Task) bool {
	switch t.State {
	case Paused:
		return true
	case Limited, Ready:
		return slices.ContainsFunc(t.Plans, func(p string) bool {
			g := b.gate(p)
			return g.Shut && (g.Asks != "" || g.Until-b.last.Wall > farAway)
		})
	case Waiting:
		return slices.ContainsFunc(t.After, func(id string) bool { return b.asks(b.task(id)) })
	}
	return false
}

// Reported is what became of a report. A limit sends it back, and it goes out
// again after the reset, together with what has come in since. With any other
// error the person decides, because the next one could fail as well.
func (b *Book) Reported(n int, ok bool, err string, until int, now Clock) {
	b.wake(now)
	if b.Post == nil || !b.Post.Sent || b.Post.Number != n {
		return
	}
	if err != "" {
		b.Post.Asks = b.off != "post"
		return
	}
	if !ok {
		b.Post.Sent = false
		b.Again = b.off != "again" // the refused prompt may still be in the conversation
		b.shut(b.Lead, reportID, until, now)
		return
	}
	for i, id := range b.Post.Tasks { // it can have gone on since, and end again
		b.task(id).Told = b.Post.Ends[i]
	}
	b.Post, b.Again = nil, false
	b.open(reportID)
}
