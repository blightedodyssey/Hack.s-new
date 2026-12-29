package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
)

// The world around the rules: plans with limits, tools that work or are
// refused, a person who looks in now and then, a laptop that sleeps, a clock
// that jumps, and a window that closes at the worst moment. It knows the truth
// and checks after every minute that the rules did not break a promise.

// server is a plan as its maker counts it.
type server struct {
	used, size int // in minutes of work
	reset      int // the true time, or 0 before the first message
	week, most int
	weekly     int // the true time of the weekly reset

	says    int  // what it announces, in minutes after the truth. Usually below zero
	silent  bool // it does not say when the limit ends
	soon    int  // it always says that the limit ends in so many minutes
	lag     int  // for so long after a reset it still tells the old numbers
	stale   int  // until then
	wasEnd  int  // the reset that the old numbers name
	clear   bool // it answers yes or no, and never with an old number
	mute    int  // so many looks get no answer at all
	errors  int  // so many looks end in an error
	yes     int  // when the person let one task try although it can cost money, or -1
	far     int  // the person said yes to a wait until then
	stuck   int  // minutes in which nobody could use the first try, although one was free to
	credits bool // it goes on, for money
	lifted  int  // the limit ends early at this time
	hit     bool // it refused a task and has not answered one since
	refused int  // times since it last answered
	paid    int
	woke    int // when a sleep ended in which it was time to look
}

func (s *server) full() bool { return s.used >= s.size || s.week >= s.most }

func (s *server) pass(now int) {
	was, end := s.full(), s.until()
	if s.reset > 0 && now >= s.reset || s.lifted > 0 && now >= s.lifted {
		s.used, s.reset = 0, 0
		if s.lifted > 0 && now >= s.lifted {
			s.lifted, s.week = 0, 0
		}
	}
	if now >= s.weekly {
		s.week = 0
		s.weekly += 7 * 24 * 60
	}
	if was && !s.full() {
		s.stale, s.wasEnd = now+s.lag, end
	}
}

// until is the true end of the limit.
func (s *server) until() int {
	if s.week >= s.most {
		return s.weekly
	}
	return s.reset
}

// turn is what a tool really does for a task.
type turn struct {
	number int
	age    int
	report bool
	hangs  bool // it never says anything again
	fails  bool // it ends before the model says a word
}

// truth is what really became of a task.
type truth struct {
	left    int  // minutes of work
	has     bool // the tool has the task
	forgets bool // the tool drops a prompt that was refused
	toldEnd int  // the latest end that a report really brought
	run     *turn
	sent    map[int]bool
	heard   bool // the model has answered it
	refused bool // the last turn ended at a limit
	alone   int  // times it got further after a limit since the person's last word
	cut     bool // the window closed while it worked
	fails   bool // it will fail once for another reason
	early   bool // the same, before the model says a word
	over    bool // it got done
}

type event struct {
	at int
	do func()
}

type world struct {
	r       *rand.Rand
	b       *Book
	now     int   // the truth
	set     int   // how wrong the wall clock is
	was     int   // the same, a minute ago
	changed int   // when that was
	slept   int   // minutes since the start
	asleep  int   // until when
	closed  int   // until when, or -1 when it is open
	saved   *Book // as a file would hold it
	plans   map[string]*server
	truth   map[string]*truth
	news    []event
	yes     int // the last time the person said go on
	die     int // 1: before the next send, 2: after it, 3: before the next end is saved
	ended   bool
	lead    *turn
	deaf    bool     // the next report gets no answer
	cutOff  bool     // the next report fails for another reason
	sent    []string // what the report on its way is about
	sentEnd []int
	unsure  []string // what the orchestrator may have heard of already
	reports int      // that arrived
	ends    int      // of tasks
	refused int      // turns that a limit ended
	off     string

	log    []string
	loud   bool
	kind   bool // the person stops nothing that asks
	broken string
}

const dayLen = 24 * 60

// loud makes random worlds write down what happens.
var loud bool

func newWorld(r *rand.Rand, off string) *world {
	w := &world{r: r, loud: loud, closed: -1, plans: map[string]*server{}, truth: map[string]*truth{}, off: off, yes: -1}
	w.b = newBook("claude", w.clock())
	w.b.off = off
	return w
}

func (w *world) plan(name string, size int) *server {
	s := &server{size: size, most: 1 << 40, weekly: 1 << 40, clear: name == "codex", yes: -1}
	w.plans[name] = s
	return s
}

func (w *world) add(t Task, work int) {
	if err := w.b.Add(t); err != nil {
		panic(err)
	}
	w.truth[t.ID] = &truth{left: work, sent: map[int]bool{}}
	w.save()
}

func (w *world) clock() Clock {
	return Clock{Wall: w.now + w.set, Boot: w.now, Awake: w.now - w.slept}
}

func (w *world) note(f string, a ...any) {
	if w.loud {
		w.log = append(w.log, fmt.Sprintf("%s  %s", stamp(w.now), fmt.Sprintf(f, a...)))
	}
}

func stamp(n int) string { return fmt.Sprintf("day %d %02d:%02d", n/dayLen+1, n/60%24, n%60) }

func (w *world) breaks(f string, a ...any) {
	if w.broken == "" {
		w.broken = stamp(w.now) + ": " + fmt.Sprintf(f, a...)
	}
}

// save copies the book into the one that stands for the file.
func (w *world) save() {
	if w.saved == nil {
		w.saved = &Book{Gates: map[string]*Gate{}}
	}
	old, tasks := *w.saved, w.saved.Tasks
	*w.saved = *w.b
	w.saved.Gates, w.saved.Post, w.saved.Tasks = old.Gates, nil, tasks
	for i, t := range w.b.Tasks {
		if i == len(w.saved.Tasks) {
			w.saved.Tasks = append(w.saved.Tasks, &Task{})
		}
		*w.saved.Tasks[i] = *t
	}
	for p, g := range w.b.Gates {
		if old.Gates[p] == nil {
			old.Gates[p] = &Gate{}
		}
		*old.Gates[p] = *g
	}
	if w.b.Post != nil {
		x := *w.b.Post
		w.saved.Post = &x
	}
}

// close ends the window and all tools, as a kill would. Only what was saved is
// left.
func (w *world) close(minutes int) {
	w.note("the window closes for %d minutes", minutes)
	if w.lead != nil {
		w.unsure = append(w.unsure, w.sent...)
	}
	w.closed, w.die, w.lead = w.now+minutes, 0, nil
	for _, t := range w.truth {
		t.cut = t.cut || t.run != nil
		t.run = nil
	}
	w.news = nil
	for name, s := range w.plans { // what was not saved, nobody knows
		g := w.saved.Gates[name]
		s.hit = s.hit && g != nil && g.Shut
	}
}

func (w *world) reopen() {
	raw, err := json.Marshal(w.saved) // what is not in the file is gone
	b := &Book{off: w.off}
	if err == nil {
		err = json.Unmarshal(raw, b)
	}
	if err != nil {
		panic(err)
	}
	w.b, w.closed = b, -1
	w.b.Reopen(w.clock())
	w.save()
	w.note("the window opens again")
	w.yes = -1
}

func (w *world) sleep(minutes int) {
	w.note("the laptop sleeps for %d minutes", minutes)
	w.asleep = w.now + minutes
	for name, s := range w.plans {
		g := w.b.gate(name)
		if minutes > longSleep+1 && w.closed < 0 && w.b.wanted(name) && s.hit && g.Asks == "" && g.Shut && !g.New && !w.b.trying(g) &&
			(w.asleep >= g.Boot || w.asleep+w.set >= g.Until) {
			s.woke = w.asleep
		}
	}
}

// minute is one minute of everything.
func (w *world) minute() {
	w.now++
	for _, s := range w.plans {
		s.pass(w.now)
	}
	if w.now < w.asleep {
		w.slept++
		return
	}
	if w.closed >= 0 {
		if w.now >= w.closed {
			w.reopen()
		}
		return
	}
	if w.set != w.was {
		w.note("the clock is %d minutes wrong", w.set)
		w.was, w.changed = w.set, w.now
	}
	due := w.news
	w.news = nil
	for _, e := range due {
		if e.at > w.now {
			w.news = append(w.news, e)
			continue
		}
		e.do()
	}
	w.work()
	if w.die == 3 && w.ended {
		w.note("killed before the end was saved")
		w.close(1 + w.r.IntN(600))
		return
	}
	w.save()
	w.act()
	w.check()
}

// work lets every tool do a minute of work.
func (w *world) work() {
	w.ended = false
	for _, id := range slices.Sorted(maps.Keys(w.truth)) {
		t := w.truth[id]
		if t.run == nil {
			continue
		}
		if t.run.age++; t.run.hangs && t.run.age > 1 {
			continue
		}
		n := t.run.number
		if t.run.age == 1 {
			t.has = true
			w.b.Began(id, n)
			if t.run.fails {
				w.note("%s fails before the model says a word", id)
				t.has = t.heard || !t.forgets
				t.run = nil
				w.ends++
				w.b.Ended(id, n, "no connection")
			}
			continue
		}
		plan, ok, until := w.ask(w.b.task(id).Plans)
		if !ok {
			w.note("%s: %s is refused, reset %s", id, plan, told(until, w.set))
			t.has = t.has && (t.heard || !t.forgets)
			t.run, t.refused = nil, true
			w.refused++
			w.b.Hit(id, n, plan, until, w.clock())
			continue
		}
		if t.run.age == 2 {
			t.heard = true
			w.b.Answered(id, n)
			if t.refused {
				if t.alone++; t.alone > maxAlone {
					w.breaks("%s went on for the fourth time without a word from the person", id)
				}
			}
			t.refused = false
		}
		t.left--
		if t.left <= 0 || t.fails && t.left < 5 {
			t.run, w.ended = nil, true
			w.ends++
			t.cut = w.die == 3 // then nobody will know
			err := ""
			if t.fails {
				err, t.fails = "something else went wrong", false
			}
			t.over = err == ""
			w.note("%s", strings.TrimSpace(id+" ends. "+err))
			w.b.Ended(id, n, err)
		}
	}
	if w.lead == nil {
		return
	}
	if w.lead.age++; w.lead.age < 2 || w.lead.hangs {
		return
	}
	n := w.lead.number
	if w.lead.fails {
		w.note("the report fails for another reason")
		w.lead = nil
		w.unsure = append(w.unsure, w.sent...)
		w.b.Reported(n, false, "no connection", noTime, w.clock())
		return
	}
	_, ok, until := w.ask([]string{w.b.Lead})
	w.lead = nil
	if !ok {
		w.note("the orchestrator is refused, reset %s", told(until, w.set))
		w.unsure = append(w.unsure, w.sent...)
	} else {
		w.reports++
		w.unsure = nil
		for i, id := range w.sent {
			w.truth[id].toldEnd = w.sentEnd[i]
		}
	}
	w.b.Reported(n, ok, "", until, w.clock())
}

func told(until, set int) string {
	if until == noTime {
		return "unknown"
	}
	return "said to be " + stamp(until-set)
}

// ask is a request to a model. It uses up all limits of the task, or is
// refused by one of them.
func (w *world) ask(plans []string) (by string, ok bool, until int) {
	for _, p := range plans {
		s := w.plans[p]
		if s.reset == 0 {
			s.reset = w.now + 300
		}
		if !s.full() {
			continue
		}
		if s.credits {
			s.paid++
			w.b.Spent(p, true, true, w.says(s), w.clock()) // the tool says so with every request
			continue
		}
		s.hit = true
		if s.refused++; s.refused > 12 {
			w.breaks("%s was tried again and again", p)
		}
		return p, false, w.says(s)
	}
	for _, p := range plans {
		s := w.plans[p]
		was := s.full()
		s.used++
		s.week++
		s.hit, s.refused, s.woke, s.yes = false, 0, 0, -1 // the yes was for one try
		if s.full() && !was && s.credits {
			w.b.Spent(p, true, true, w.says(s), w.clock())
			w.note("%s is used up, and credits pay from here", p)
		}
	}
	return "", true, 0
}

// says is the reset as the tool tells it: on the clock of the maker, which is
// right even when the one of the laptop is not.
func (w *world) says(s *server) int {
	if s.silent {
		return noTime
	}
	if s.soon > 0 {
		return w.now + s.soon
	}
	return s.until() + s.says
}

// act does what the rules say, and dies at the worst moment when it has to.
func (w *world) act() {
	do := w.b.Tick(w.clock())
	if w.off != "intent" { // that one sends first and saves later
		w.save()
	}
	real := slices.ContainsFunc(do, func(a Action) bool { return a.Do != "look" })
	if real && w.die == 1 {
		w.note("killed before the send")
		w.close(1 + w.r.IntN(600))
		return
	}
	for _, a := range do {
		switch a.Do {
		case "look":
			w.look(a.Plan, a.Number)
		case "report":
			if w.lead != nil {
				w.breaks("two reports at once")
			}
			w.lead = &turn{number: a.Number, report: true, hangs: w.deaf || !w.kind && w.r.IntN(60) == 0, fails: w.cutOff || !w.kind && w.r.IntN(60) == 0}
			w.deaf, w.cutOff = false, false
			w.note("report: %s", strings.Join(a.Tasks, ", "))
			w.sent, w.sentEnd = a.Tasks, nil
			for _, id := range a.Tasks {
				w.together(id)
				w.sentEnd = append(w.sentEnd, w.b.task(id).End)
				if slices.Contains(w.unsure, id) && !a.Unsure {
					w.breaks("%s was reported again as if it were new", id)
				}
			}
		case "start":
			w.start(a)
			for _, t := range w.b.Tasks { // what was cut off comes before what is new
				if a.Number == 1 && t.State == Limited && !slices.ContainsFunc(t.Plans, func(p string) bool { return w.b.gate(p).Shut }) &&
					!slices.ContainsFunc(w.b.task(a.Task).Plans, func(p string) bool { return w.b.gate(p).Shut }) {
					w.breaks("%s started before %s, which was cut off", a.Task, t.ID)
				}
			}
		}
	}
	if real && w.die == 2 {
		w.note("killed after the send")
		w.close(1 + w.r.IntN(600))
		return
	}
	w.save()
}

// together checks that a report did not go out while another task of its group
// was about to end by itself.
func (w *world) together(id string) {
	group := w.b.task(id).Group
	for _, t := range w.b.Tasks {
		if t.Group == group && !t.State.over() && !w.b.asks(t) {
			w.breaks("%s was reported without %s, which is still going on", id, t.ID)
		}
	}
}

func (w *world) look(plan string, n int) {
	s := w.plans[plan]
	a, until, credits := Free, w.says(s), s.credits
	switch {
	case s.full() && s.clear:
		a = Full
	case s.full():
		a = Maybe
	case !s.clear && w.now < s.stale:
		a, until = Maybe, s.wasEnd
	}
	switch n := w.r.IntN(40); {
	case w.kind:
	case n == 0:
		a = Silent
	case n == 1:
		a = -1 // nothing at all, not even an error
	}
	if s.errors > 0 {
		s.errors--
		a = Silent
	}
	if s.mute > 0 {
		s.mute--
		a = -1
	}
	if a < 0 {
		return
	}
	slow := 1
	if !w.kind && w.r.IntN(40) == 0 {
		slow = 1 + w.r.IntN(30) // it comes after Border-line gave up on it
	}
	w.news = append(w.news, event{w.now + slow, func() {
		w.note("%s: %s", map[bool]string{true: "the first look at " + plan, false: "a look at " + plan}[w.b.gate(plan).New],
			map[Answer]string{Free: "free", Full: "used up", Maybe: "100%, which can be old", Silent: "no answer"}[a])
		w.b.Look(plan, n, a, until, credits, w.clock())
	}})
}

func (w *world) start(a Action) {
	t, task := w.truth[a.Task], w.b.task(a.Task)
	w.note("start %d of %s (go on: %v, unsure: %v)", a.Number, a.Task, a.GoOn, a.Unsure)
	switch {
	case t.run != nil:
		w.breaks("%s runs twice at the same time", a.Task)
	case t.sent[a.Number]:
		w.breaks("start %d of %s was sent twice", a.Number, a.Task)
	case t.over && !t.cut:
		w.breaks("%s was started again after its end", a.Task)
	case t.has && !a.GoOn && !a.Unsure:
		w.breaks("%s got its whole task again as if it were new", a.Task)
	case !t.has && a.GoOn:
		w.breaks("%s was told to go on, but its tool does not have the task", a.Task)
	case t.cut && w.yes < 0:
		w.breaks("%s went on by itself after the window was closed", a.Task)
	}
	for _, id := range task.After {
		if w.b.task(id).State != Done {
			w.breaks("%s started before %s was done", a.Task, id)
		}
	}
	for _, p := range task.Plans {
		s := w.plans[p]
		if s.woke > 0 && w.yes < s.woke {
			w.breaks("%s went on by itself after a long sleep", a.Task)
		}
		if s.full() && s.credits && s.yes < 0 {
			w.breaks("%s was started on credits of %s", a.Task, p)
		}
		if !s.hit {
			continue
		}
		for _, x := range w.b.Tasks {
			if o := w.truth[x.ID]; x.ID != a.Task && slices.Contains(x.Plans, p) && o.run != nil && o.run.age == 0 {
				w.breaks("%s and %s both tried a limit that may still be there", a.Task, x.ID)
			}
		}
		if s.full() && w.now < s.until()+min(s.says, 0) && w.yes < w.now-3 && (w.changed == 0 || w.now-w.changed > dayLen) &&
			w.set == 0 && !s.silent && s.lifted == 0 && s.soon == 0 {
			w.breaks("%s started before the limit was announced to end", a.Task)
		}
	}
	t.sent[a.Number], t.over, t.cut = true, false, false
	t.run = &turn{number: a.Number, hangs: !w.kind && w.r.IntN(150) == 0, fails: t.early || !w.kind && w.r.IntN(150) == 0}
	t.early = false
}

// check is what has to be true after every minute.
func (w *world) check() {
	running := 0
	for id, t := range w.truth {
		if t.run != nil {
			running++
		}
		if s := w.b.task(id).State; (t.run != nil) != (s == Working) && w.closed < 0 {
			w.breaks("%s is %s in the book, but that is not so", id, s)
		}
	}
	if running > places {
		w.breaks("%d tasks work at the same time", running)
	}
	if w.closed >= 0 || w.b.Held {
		return
	}
	// Nothing may stand still without a reason that ends by itself or that the
	// person can see.
	awake := w.clock().Awake
	for p, g := range w.b.Gates {
		if !g.Shut || g.Asks != "" || !w.b.wanted(p) {
			continue
		}
		if s := w.plans[p]; running < places && w.idle(p, g) {
			if s.stuck++; s.stuck > 5 {
				w.breaks("%s has the first try for %s and can't use it, and others stand still", g.Probe, p)
			}
		} else {
			s.stuck = 0
		}
		wait := min(g.Until-w.clock().Wall, g.Boot-w.clock().Boot)
		switch {
		case g.Looking > 0 && awake-g.Since > 10:
			w.breaks("a look at %s waits for ever", p)
		case w.b.trying(g) && awake-g.Since > 70 && (g.Probe != reportID || !w.b.Post.Asks):
			w.breaks("the first try for %s never ends, and nobody was asked", p)
		case g.Looking == 0 && g.Probe == "" && wait > farAway && g.Until > w.plans[p].far+60:
			w.breaks("%s waits for %d minutes, and nobody was asked", p, wait)
		}
	}
}

// idle reports whether the one that may try first is held back by another limit,
// while a task that is held back by nothing else stands still.
func (w *world) idle(plan string, g *Gate) bool {
	if g.Probe == "" || g.Probe == reportID || w.b.trying(g) {
		return false
	}
	held := func(t *Task) bool {
		return slices.ContainsFunc(t.Plans, func(p string) bool { return p != plan && !w.b.lets(p, t.ID) })
	}
	return held(w.b.task(g.Probe)) && slices.ContainsFunc(w.b.Tasks, func(t *Task) bool {
		return (t.State == Limited || t.State == Ready) && slices.Contains(t.Plans, plan) && !held(t)
	})
}

// finished reports whether every task has its end and every end was reported.
func (w *world) finished() bool {
	if w.closed >= 0 || slices.ContainsFunc(w.b.Tasks, func(t *Task) bool { return !t.State.over() || t.Told < t.End }) {
		return false
	}
	for _, t := range w.b.Tasks {
		if w.truth[t.ID].toldEnd != t.End {
			w.breaks("the orchestrator never heard of the last end of %s", t.ID)
		}
	}
	return true
}

// person answers all that is open.
func (w *world) person() {
	if w.closed >= 0 || w.now < w.asleep {
		return
	}
	if w.b.Held {
		w.note("the person says go on")
		for p, g := range w.b.Gates {
			if g.Asks != "" && g.Asks != asksFar {
				w.plans[p].refused = 0 // this yes answers that question too
			}
		}
		w.b.Resume(w.clock())
		w.yes = w.now
		for _, t := range w.truth {
			t.alone, t.refused = 0, false
		}
	}
	for _, p := range slices.Sorted(maps.Keys(w.b.Gates)) {
		if g := w.b.Gates[p]; g.Asks != "" {
			w.note("the person says yes to: %s", g.question())
			s := w.plans[p]
			s.refused = 0
			if g.Asks == asksFar {
				s.far = g.Until
			}
			if strings.Contains(g.question(), "can cost credits") {
				s.yes = w.now
			}
			w.b.Yes(p, w.clock())
			w.yes = w.now
		}
	}
	if p := w.b.Post; p != nil && p.Asks {
		w.note("the person says yes to: %s", asksPost)
		if w.lead != nil && w.r.IntN(2) == 0 { // the old answer comes after all
			n := w.lead.number
			w.news = append(w.news, event{w.now + 2, func() { w.b.Reported(n, true, "", 0, w.clock()) }})
		}
		if w.lead != nil {
			w.unsure = append(w.unsure, w.sent...)
		}
		w.lead = nil
		w.b.SendAgain()
	}
	for _, t := range w.b.Tasks {
		if x := w.truth[t.ID]; x.run != nil && x.run.hangs && x.run.age > 300 {
			w.stop(t.ID)
			w.letsGoOn(t.ID)
		}
		if t.State != Paused {
			continue
		}
		if !w.kind && w.r.IntN(8) == 0 {
			w.stop(t.ID)
			continue
		}
		w.note("the person lets %s go on: %s", t.ID, t.Why)
		w.letsGoOn(t.ID)
	}
	w.save()
}

func (w *world) letsGoOn(id string) {
	w.truth[id].alone, w.truth[id].refused = 0, false
	w.b.GoOn(id)
	w.yes = max(w.yes, 0) // a yes for this one, and not for a plan
	w.save()
}

// stop is the person's, and ends the tool's turn too. What the tool had said
// before can still arrive after that.
func (w *world) stop(id string) {
	w.note("the person stops %s", id)
	if t := w.truth[id]; t.run != nil {
		n, plan := t.run.number, w.b.task(id).Plans[0]
		w.news = append(w.news, []event{
			{w.now + 1, func() { w.b.Ended(id, n, "") }},
			{w.now + 2, func() { w.b.Answered(id, n) }},
			{w.now + 1, func() { w.b.Hit(id, n, plan, w.now+500, w.clock()) }},
			{w.now + 1, func() {}},
		}[w.r.IntN(4)])
		t.run, t.over = nil, false
	}
	w.b.Stop(id)
	w.save()
}
