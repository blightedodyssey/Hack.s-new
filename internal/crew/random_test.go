package crew

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// world plays the agents, the person, the window and the computer around a crew,
// and keeps its own books about what may happen. It only believes what it has seen
// itself. That is how it notices when the crew is wrong.
type world struct {
	*Crew
	t     *testing.T
	r     *rand.Rand
	steps []string

	disk   Saved
	states map[int]State // of the tasks when that was saved

	runs map[Who]int // the turn that a tool works on
	took map[int]bool
	halt map[int]bool // a stop is on its way

	texts    int
	heardOf  map[string]map[string]bool // which conversations have a message
	settled  map[string]string          // why a message of the person need not be there any more
	mailed   map[string]int             // how often a message of an agent reached a conversation
	killed   bool                       // or a tool ended in the middle, so that things can come twice
	may      map[Who]bool               // the person let it work in this window
	cutShort map[Who]bool               // it was at work when the last window closed
	asked    map[Who]bool               // the person was asked about it when this window opened
	unheard  bool                       // reports may rest here, for a reason that no question tells
	freely   map[string]bool            // conversations that may give out tasks without a question
	stopped  map[Who]bool
	quiet    bool         // the person has stopped all
	anew     map[Who]bool // and then had this one begin anew, which gets what is left
	between  int
	owed     map[Who]map[Who]bool // by task, who has to hear of it
	proposed map[int]bool
}

func newWorld(t *testing.T, seed uint64) *world {
	r := rand.New(rand.NewPCG(seed, 7))
	w := &world{
		t: t, r: r, Crew: New(Limits{Working: 1 + r.IntN(3), Tasks: 4 + r.IntN(5), Depth: 1 + r.IntN(2), Alone: 2 + r.IntN(9)}),
		heardOf: map[string]map[string]bool{}, settled: map[string]string{}, mailed: map[string]int{},
		stopped: map[Who]bool{}, owed: map[Who]map[Who]bool{}, proposed: map[int]bool{},
	}
	w.opens()
	w.Seat(Lead)
	w.Seat("tile")
	w.save()
	return w
}

// opens is a new window. Nothing that was allowed in the old one counts.
func (w *world) opens() {
	w.runs, w.took, w.halt = map[Who]int{}, map[int]bool{}, map[int]bool{}
	w.may, w.freely, w.quiet, w.anew = map[Who]bool{}, map[string]bool{}, false, map[Who]bool{}
	w.cutShort, w.asked, w.unheard = map[Who]bool{}, map[Who]bool{}, false
}

func (w *world) fail(format string, v ...any) {
	w.t.Helper()
	b, _ := json.MarshalIndent(w.Save(), "", " ")
	w.t.Fatalf("%s\nlimits %+v\n%s\n%s", fmt.Sprintf(format, v...), w.limits, strings.Join(w.steps, "\n"), b)
}

func (w *world) did(format string, v ...any) { w.steps = append(w.steps, fmt.Sprintf(format, v...)) }

func (w *world) text() string {
	w.texts++
	return "x" + strconv.Itoa(w.texts)
}

func (w *world) talk(who Who) string { return fmt.Sprintf("%s/%d", who, w.party(who).Talk) }

func (w *world) save() {
	b, err := json.Marshal(w.Save())
	if err != nil {
		w.fail("%v", err)
	}
	w.disk = Saved{}
	if err := json.Unmarshal(b, &w.disk); err != nil {
		w.fail("%v", err)
	}
	w.states = map[int]State{}
	for _, t := range w.tasks {
		w.states[t.N] = w.State(t.N)
		switch {
		case t.Stopped != "":
			w.states[t.N] = Halted
		case w.states[t.N] == Ready && w.written(t.Who) && !w.has(t.Who, func(m *Mail) bool { return !m.Human() && m.Kind != Note }) && len(t.Waits) == 0:
			w.states[t.N] = "" // the person gets back what they wrote, and then there is nothing to do
		}
	}
}

func pick[T any](r *rand.Rand, list []T) T { return list[r.IntN(len(list))] }

func (w *world) all() (list []Who) {
	for _, p := range w.everyone() {
		list = append(list, p.Who)
	}
	return list
}

// person is called with whatever the person does.
func (w *world) person() { w.between, w.quiet = 0, false }

func (w *world) lets(who Who) {
	w.may[who] = true
	delete(w.stopped, who)
}

func (w *world) back(list []Mail) {
	for _, m := range list {
		if w.settled[m.Text] != "" {
			w.fail("%s came back, but %s", m.Text, w.settled[m.Text])
		}
		w.settled[m.Text] = "it came back"
	}
}

func (w *world) owes(task, to Who) {
	if w.owed[task] == nil {
		w.owed[task] = map[Who]bool{}
	}
	w.owed[task][to] = true
}

// stops is for one that the person or an agent stops, before the crew hears it.
func (w *world) stops(who Who, below, person bool) {
	if t := w.task(who); t != nil {
		if t.Asked {
			return
		}
		c := *w.Crew // what it asked, and what it has not got yet from the person, is taken back first
		c.asks = slices.DeleteFunc(slices.Clone(c.asks), func(q *Ask) bool { return q.From == who })
		if person {
			c.mail = slices.DeleteFunc(slices.Clone(c.mail), func(m *Mail) bool { return m.To == who && m.Way == Waiting && m.Human() })
		}
		if c.State(t.N) != Finished {
			w.stopped[who] = w.stopped[who] || person
			delete(w.owed, who)
		}
	} else if person {
		w.stopped[who] = true
	}
	if person && w.task(who) == nil { // a task keeps it, for whoever does it next
		for text, in := range w.heardOf {
			if in[w.talk(who)] {
				w.settled[text] = "the person stopped it"
			}
		}
	}
	for _, t := range w.tasks {
		if below && t.By == who {
			w.stops(t.Who, true, person)
		}
	}
}

func (w *world) personActs() {
	r := w.r
	switch n := r.IntN(100); {
	case n < 30:
		who, text := pick(r, w.all()), w.text()
		w.did("person writes %s to %s", text, who)
		if n := w.Write(who, text); n != 0 {
			if m := w.mail[len(w.mail)-1]; m.N != n || m.Text != text {
				w.fail("message %d is %+v", n, *m)
			}
			w.person()
			w.lets(who)
			w.heardOf[text] = map[string]bool{}
		} else if t := w.task(who); t == nil || !t.Asked {
			w.fail("%s can't be written to", who)
		}
	case n < 60 && len(w.asks) > 0:
		q, yes, always := pick(r, w.asks), r.IntN(4) > 0, r.IntN(3) == 0
		from, tasks, to, talk, asked := q.From, slices.Clone(q.Tasks), q.To, q.Talk, w.party(q.From)
		w.did("person says %v (always %v) to question %d of %s", yes, always, q.N, from)
		w.person()
		if !yes {
			w.No(q.N)
			for _, n := range tasks {
				if w.number(n) != nil {
					w.fail("t%d is still there", n)
				}
			}
			return
		}
		w.Yes(q.N, always)
		if asked.Stopped == "" {
			w.may[from] = true
		}
		if to != "" {
			w.lets(to)
			w.owes(to, from)
		} else if always && talk == asked.Talk {
			w.freely[w.talk(from)] = true
		}
		for _, n := range tasks {
			w.lets(named(n))
			w.owes(named(n), from)
		}
	case n < 66:
		who, below := pick(r, w.all()), r.IntN(2) == 0
		w.did("person stops %s, below %v", who, below)
		w.stops(who, below, true)
		w.back(w.Stop(who, below))
	case n < 69:
		w.did("person stops all")
		for _, t := range w.tasks {
			w.stops(t.Who, false, true)
		}
		w.stops(Lead, false, true)
		w.back(w.StopAll())
		w.freely, w.quiet, w.anew, w.unheard = map[string]bool{}, true, map[Who]bool{}, true
		if len(w.asks) > 0 {
			w.fail("a question is left")
		}
	case n < 79:
		if list := w.Open(); len(list) > 0 {
			who := pick(r, list)
			w.goOn(who)
		} else if who := pick(r, w.all()); w.party(who).Turn == 0 && (w.task(who) == nil || !w.task(who).Asked) {
			w.goOn(who)
		}
	case n < 85:
		who := pick(r, []Who{Lead, "tile"})
		w.did("person swaps %s", who)
		w.anew[who] = w.anew[who] || w.begun(who)
		w.Swap(who)
		delete(w.cutShort, who)
		delete(w.freely, w.talk(who))
	case n < 87:
		if who := pick(r, []Who{Lead, "tile"}); w.party(who).Turn == 0 {
			w.did("person begins anew with %s", who)
			for text, in := range w.heardOf {
				if in[w.talk(who)] && w.settled[text] == "" {
					w.settled[text] = "it was left behind"
				}
			}
			w.Fresh(who)
			delete(w.cutShort, who)
			for _, m := range w.mail {
				if m.To == who && m.Way == Unclear {
					delete(w.settled, m.Text) // the person still decides about it
				}
			}
		}
	case n < 91 && len(w.tasks) > 0:
		if t := pick(r, w.tasks); !t.Asked {
			w.did("person hands t%d to another", t.N)
			w.person()
			w.Hand(t.N, "other", "")
			w.lets(t.Who)
			w.owes(t.Who, t.By)
		}
	case n < 93:
		who := pick(r, w.all())
		w.did("person takes back what waits for %s", who)
		w.back(w.TakeBack(who))
	default:
		for _, m := range slices.Clone(w.mail) {
			if m.Way == Unclear {
				w.decides(m)
			}
		}
	}
}

func (w *world) goOn(who Who) {
	w.did("person lets %s go on", who)
	w.person()
	w.lets(who)
	if t := w.task(who); t != nil {
		for _, x := range t.Later {
			if t.Stopped != "" || t.Stuck != "" {
				w.owes(who, x)
			}
		}
	}
	for _, m := range w.mail {
		if m.To == who && w.settled[m.Text] == "the person stopped it" {
			delete(w.settled, m.Text) // it goes on after all
		}
	}
	w.GoOn(who)
}

// decides looks into the conversation, as a person would.
func (w *world) decides(m *Mail) {
	there := w.heardOf[m.Text][w.talk(m.To)]
	w.did("person decides about %s to %s, which is there: %v", m.Text, m.To, there)
	w.person()
	if there {
		w.settled[m.Text] = "it was there"
	}
	w.Decide(m.N, !there)
	if !there {
		w.lets(m.To)
		delete(w.settled, m.Text)
	}
}

func (w *world) agentActs(who Who, turn int) {
	r := w.r
	n := r.IntN(100)
	if n < 42 {
		defer w.save() // before the agent gets the answer
	}
	switch {
	case n < 20:
		var want []Wish
		for range 1 + r.IntN(2) {
			x := Wish{Title: "a", Text: w.text(), Agent: "one"}
			if r.IntN(3) == 0 {
				x.Files = pick(r, w.all())
			}
			want = append(want, x)
		}
		stop := w.stopped[who] || w.quiet
		tasks, asked, err := w.Propose(turn, want, r.IntN(4) == 0)
		w.did("%s proposes %v, files %q: %v, asked %v, %v", who, len(want), want[0].Files, tasks, asked, err)
		if err != nil {
			if asked || len(tasks) > 0 {
				w.fail("it is refused, and still there")
			}
			return
		}
		if stop && !w.may[who] {
			w.fail("%s was stopped, and still gives out work", who)
		}
		if !asked && !w.freely[w.talk(who)] {
			w.fail("nobody was asked")
		}
		for _, n := range tasks {
			w.proposed[n] = true
			if !asked {
				w.lets(named(n))
				w.owes(named(n), who)
			}
		}
	case n < 38 && len(w.tasks) > 0:
		t := pick(r, w.tasks)
		asked, err := w.Tell(turn, t.Who, w.text())
		w.did("%s writes to %s: asked %v, %v", who, t.Who, asked, err)
		if err != nil && asked {
			w.fail("it is refused, and the person is asked")
		}
		if err != nil || asked {
			return
		}
		if who != Lead && t.By != who {
			w.fail("%s has no right to", who)
		}
		if w.stopped[t.Who] || !w.may[t.Who] {
			w.fail("nobody was asked")
		}
		w.owes(t.Who, who)
	case n < 42 && len(w.tasks) > 0:
		t := pick(r, w.tasks)
		if t.Asked || who != Lead && t.By != who {
			if w.StopTask(turn, t.Who) == nil {
				w.fail("%s stops %s", who, t.Who)
			}
			return
		}
		w.did("%s stops %s", who, t.Who)
		w.stops(t.Who, true, false)
		if err := w.StopTask(turn, t.Who); err != nil {
			w.fail("%v", err)
		}
	case n < 48:
		yes := r.IntN(2) == 0
		w.did("%s asks the person in its turn: %v", who, yes)
		w.Asks(turn, yes)
	case n < 53:
		w.did("the tool of %s ends", who)
		delete(w.runs, who)
		w.killed = true
		w.Gone(turn, pick(r, []string{"", "it crashed"}))
	default:
		how := pick(r, []How{Done, Done, Done, Failed, Cut})
		if w.halt[turn] && r.IntN(5) > 0 {
			how = Cut
		}
		w.ends(who, turn, how)
	}
}

func (w *world) ends(who Who, turn int, how How) {
	count := w.r.IntN(3) == 0
	w.did("turn %d of %s ends: %s, counting %v", turn, who, how, count)
	delete(w.runs, who)
	if how == Done {
		delete(w.cutShort, who)
		for text, in := range w.heardOf {
			if in[w.talk(who)] && w.settled[text] == "" {
				w.settled[text] = "it is done"
			}
		}
	}
	w.Ended(turn, Outcome{how, w.text()}, count)
}

// window does one of the things that are due.
func (w *world) window(sure bool) {
	r := w.r
	due := w.Due()
	if w.quiet {
		for _, a := range due {
			// Whoever has a message of the person gets that, after a no to more
			// messages. With a stop of all it is theirs again.
			if a.Give && !w.written(a.To) && !w.anew[a.To] {
				w.fail("the person has stopped all, and %s gets %+v", a.To, a.Mail)
			}
		}
	}
	if len(due) == 0 {
		return
	}
	a := pick(r, due)
	switch {
	case a.Calm:
		if yes := sure || r.IntN(3) > 0; sure || r.IntN(4) == 0 {
			w.did("person says %v to more messages", yes)
			w.person()
			if w.Calm(yes); !yes {
				w.quiet, w.anew, w.unheard = true, map[Who]bool{}, true
			}
		}
	case a.Halt:
		if w.runs[a.To] != a.Turn {
			w.fail("a stop for turn %d of %s, which has %d", a.Turn, a.To, w.runs[a.To])
		}
		w.halt[a.Turn] = true
	case a.Give:
		w.gives(a, sure)
	}
}

func (w *world) gives(a Act, sure bool) {
	r, t := w.r, w.task(a.To)
	if t != nil && w.State(t.N) != Ready {
		w.fail("%s is %s, and gets %+v", a.To, w.State(t.N), a.Mail)
	}
	// A task that the person writes to gets what it is about first.
	wrote := w.has(a.To, func(m *Mail) bool { return m.Human() && m.Way == Waiting })
	turn, err := w.Begin(a.To, a.Mail.N, a.With...)
	if err != nil {
		w.fail("%v: %+v", err, a)
	}
	w.save()
	w.did("turn %d of %s begins with %s %d from %q (%s), and %d more", turn, a.To, a.Mail.Kind, a.Mail.N, a.Mail.From, a.Mail.Text, len(a.With))
	if w.runs[a.To] != 0 {
		w.fail("%s is at work already", a.To)
	}
	if !w.may[a.To] {
		// A yes to a task is also one for its report, and for nothing else.
		for _, m := range append(slices.Clone(a.With), a.Mail) {
			if m.Kind != Note && (m.Kind != Report || !w.may[m.From]) {
				w.fail("the person did not let %s work", a.To)
			}
		}
		if w.cutShort[a.To] {
			w.fail("%s was cut off, and nobody was asked if it goes on", a.To)
		}
		w.may[a.To] = true
	}
	if w.stopped[a.To] {
		w.fail("the person has stopped %s", a.To)
	}
	if !a.Mail.Human() {
		if w.between++; w.between > w.limits.Alone && !wrote {
			w.fail("%d messages without the person", w.between)
		}
		n := 0
		for _, t := range w.tasks {
			if t.Turn != 0 {
				n++
			}
		}
		if t != nil && n > w.limits.Working && !wrote {
			w.fail("%d are at work", n)
		}
	}
	w.runs[a.To] = turn
	n := r.IntN(100)
	switch {
	case sure || n < 75:
	case n < 82:
		w.did("  its tool does not take it")
		delete(w.runs, a.To)
		w.Refused(turn, pick(r, []string{"", "no such tool"}))
		return
	case n < 88:
		w.did("  its tool ends, and has it: %v", n < 85)
		if n < 85 {
			w.reached(a)
		}
		delete(w.runs, a.To)
		w.killed = true
		w.Gone(turn, "")
		return
	case n < 92:
		w.did("  the window is killed before it goes out")
		w.kill()
		return
	case n < 95:
		w.did("  the window is killed after it went out")
		w.reached(a)
		w.kill()
		return
	case n < 97:
		w.did("  its tool has no conversation any more, and this did not go out")
		delete(w.runs, a.To)
		w.Unsent(turn)
		if w.Lost(a.To); r.IntN(2) == 0 {
			w.save()
		}
		return
	case n < 98:
		w.did("  it can't go out for a moment")
		delete(w.runs, a.To)
		w.Unsent(turn)
		if !slices.ContainsFunc(w.Due(), func(x Act) bool { return x.Calm || x.Give && x.To == a.To && x.Mail.N == a.Mail.N }) {
			w.fail("%s is not due again", a.Mail.Text)
		}
		return
	default:
		w.did("  person stops it before it goes out")
		w.stops(a.To, false, true)
		delete(w.runs, a.To)
		w.back(w.Stop(a.To, false))
		w.back(w.Recalled(turn))
		w.save() // as after everything that the person does
		return
	}
	w.reached(a)
	if sure || r.IntN(10) > 0 {
		w.Took(turn)
	}
}

// reached is what really happens when a tool gets messages.
func (w *world) reached(a Act) {
	in := w.talk(a.To)
	for _, m := range append(slices.Clone(a.With), a.Mail) {
		if m.Human() {
			if w.heardOf[m.Text][in] {
				w.fail("%s is in %s already", m.Text, in)
			}
			w.heardOf[m.Text][in] = true
			continue
		}
		key := fmt.Sprintf("%s: %d", in, m.N)
		if w.mailed[key]++; w.mailed[key] > 1 && !w.killed {
			w.fail("%s got message %d twice", in, m.N)
		}
		if m.Kind == Report {
			delete(w.owed[m.From], a.To)
		}
	}
}

func (w *world) kill() {
	before := w.states
	c, back, err := Load(w.disk, w.limits)
	if err != nil {
		w.fail("%v", err)
	}
	w.Crew, w.killed = c, true
	for _, m := range append(back, w.Save().Mail...) {
		if w.settled[m.Text] == "it is done" {
			delete(w.settled, m.Text) // which nobody had saved
		}
	}
	w.back(back)
	w.opens()
	w.did("the window opens again")
	for _, p := range w.disk.Seats {
		w.cutShort[p.Who] = p.Turn != 0
	}
	for _, t := range w.disk.Tasks {
		w.cutShort[t.Who] = t.Turn != 0
	}
	for _, who := range w.Open() {
		w.asked[who] = true
	}
	for _, t := range w.tasks {
		was, is := before[t.N], w.State(t.N)
		switch was {
		case "":
		case Finished, Broken, Halted, Proposed:
			if is != was {
				w.fail("t%d was %s and is %s", t.N, was, is)
			}
		default:
			// One that has reported already only waits for a task that is cut off
			// itself, or for its changes to be counted.
			waits := was == Finishing && (is == Finishing || is == Finished) && len(t.Waits) == 0
			if is != CutOff && is != Paused && is != NeedsYou && is != Broken && !waits {
				w.fail("t%d was %s and is %s", t.N, was, is)
			}
		}
	}
	for _, a := range w.Due() {
		if a.Ask == nil {
			w.fail("%+v is due in a new window", a)
		}
	}
	w.save()
}

// check looks at what has to hold after every fact.
func (w *world) check() {
	open := w.Open()
	for _, t := range w.tasks {
		s := w.State(t.N)
		if (s == CutOff || s == Paused) != slices.Contains(open, t.Who) {
			w.fail("t%d is %s, and open are %v", t.N, s, open)
		}
	}
	// The person is asked about those who were open when the window opened. Later, the
	// report of a task that they let work must not wait for a yes that nobody asks for.
	for _, who := range open {
		if w.unheard || w.asked[who] || w.may[who] {
			continue
		}
		if w.Rests(who) && w.has(who, func(m *Mail) bool { return m.Kind == Report && m.Way == Waiting && w.may[m.From] }) {
			w.fail("%s does not get a report, and nobody is asked about it", who)
		}
	}
	before := fmt.Sprintf("%+v", w.Save())
	if w.settle(); fmt.Sprintf("%+v", w.Save()) != before {
		w.fail("something followed from this that did not happen. Before it was\n%s", before)
	}
	there := map[string]bool{}
	for _, m := range w.mail {
		if m.Human() {
			there[m.Text] = true
		}
	}
	for text := range w.heardOf {
		if !there[text] && w.settled[text] == "" {
			w.fail("%s is lost", text)
		}
	}
	if c, _, err := Load(w.Save(), w.limits); err != nil {
		w.fail("%v", err)
	} else if len(c.tasks) != len(w.tasks) {
		w.fail("tasks are missing")
	}
	w.idle()
}

// idle checks that nothing waits without a reason when nobody works and nobody
// waits for the person.
func (w *world) idle() {
	due := w.Due()
	if len(w.runs)+len(w.asks)+len(w.Open()) > 0 || slices.ContainsFunc(due, func(a Act) bool { return a.Give || a.Calm }) ||
		slices.ContainsFunc(w.mail, func(m *Mail) bool { return m.Way == Unclear }) ||
		slices.ContainsFunc(w.seats, func(p *Party) bool { return !p.up || p.counts > 0 }) {
		return
	}
	for _, t := range w.tasks {
		if s := w.State(t.N); t.counts == 0 && s != Finished && s != Broken && s != Halted && s != Finishing {
			w.fail("t%d is %s, and nothing goes on", t.N, s)
		} else if s == Finishing && !slices.ContainsFunc(w.tasks, func(x *Task) bool { return x.counts > 0 }) {
			w.fail("t%d waits for nothing", t.N)
		}
	}
}

func (w *world) step() {
	r := w.r
	running := []Who{}
	for _, who := range w.all() {
		if w.runs[who] != 0 {
			running = append(running, who)
		}
	}
	switch n := r.IntN(100); {
	case n < 40:
		w.window(false)
	case n < 65 && len(running) > 0:
		who := pick(r, running)
		w.agentActs(who, w.runs[who])
	case n < 80:
		w.personActs()
		w.save()
	case n < 90:
		p := pick(r, w.everyone())
		w.Up(p.Who, true)
		if p.counts > 0 {
			w.did("the changes of %s are counted", p.Who)
			w.Counted(p.Who)
		}
	case n < 92:
		who := pick(r, w.all())
		if turn := w.Woke(who); turn != 0 {
			w.did("the tool of %s begins turn %d by itself", who, turn)
			w.unheard = w.unheard || !w.may[who]
			w.runs[who] = turn
		}
	case n < 94: // what an old turn says counts for nothing
		old := r.IntN(w.turns + 1)
		if w.running(old) == nil {
			before := w.Save()
			w.Ended(old, Outcome{Done, "old"}, false)
			w.Gone(old, "old")
			w.Refused(old, "old")
			w.Recalled(old)
			w.Took(old)
			w.Asks(old, true)
			_, _, err1 := w.Propose(old, []Wish{{Title: "a", Text: "b", Agent: "c"}}, false)
			_, err2 := w.Tell(old, "t1", "x")
			if err1 == nil || err2 == nil || w.StopTask(old, "t1") == nil || fmt.Sprint(before) != fmt.Sprint(w.Save()) {
				w.fail("turn %d is over, and still counts", old)
			}
		}
	case n < 95:
		w.did("the window is killed")
		w.kill()
	}
	if r.IntN(3) > 0 {
		w.save() // otherwise a kill finds something older
	}
}

// ending is a person who says yes to everything that is left, and agents that
// only finish. After that nothing may be open.
func (w *world) ending() {
	w.did("from here on everybody only finishes")
	for range 400 {
		for _, p := range w.everyone() {
			w.Up(p.Who, true)
			w.Counted(p.Who)
			if turn := w.runs[p.Who]; turn != 0 {
				w.ends(p.Who, turn, map[bool]How{true: Cut, false: Done}[p.Stopped != "" || p.New])
				w.Counted(p.Who)
			}
		}
		for len(w.asks) > 0 {
			w.did("person says no to question %d", w.asks[0].N)
			w.person()
			w.No(w.asks[0].N)
		}
		for _, m := range slices.Clone(w.mail) {
			if m.Way == Unclear {
				w.decides(m)
			}
		}
		for _, who := range w.Open() {
			w.goOn(who)
		}
		w.window(true)
		w.check()
	}
	if due := w.Due(); len(due)+len(w.runs) > 0 {
		w.fail("still due: %+v", due)
	}
	for _, t := range w.tasks {
		if s := w.State(t.N); s != Finished && s != Broken && s != Halted {
			w.fail("t%d is %s", t.N, s)
		}
		for who := range w.owed[t.Who] {
			waits := w.has(who, func(m *Mail) bool { return m.Kind == Report && m.From == t.Who && m.Way == Waiting })
			if rests := w.party(who).Stopped != "" || w.task(who) != nil && w.task(who).Stuck != ""; !rests || !waits {
				w.fail("%s never heard of t%d", who, t.N)
			}
		}
	}
	for _, m := range w.mail {
		if m.Kind != Note && w.party(m.To).Stopped == "" && (w.task(m.To) == nil || w.task(m.To).Stuck == "") {
			w.fail("%+v is left", *m)
		}
	}
}

// TestRandom has everybody do things in a random order. BORDERLINE_RANDOM is how
// long, such as 10m, and BORDERLINE_SEED repeats one run.
func TestRandom(t *testing.T) {
	play := func(seed uint64) {
		w := newWorld(t, seed)
		w.did("seed %d", seed)
		for range 20 + w.r.IntN(180) {
			w.step()
			w.check()
		}
		w.ending()
	}
	if s, err := strconv.ParseUint(os.Getenv("BORDERLINE_SEED"), 10, 64); err == nil {
		play(s)
		return
	}
	if d, err := time.ParseDuration(os.Getenv("BORDERLINE_RANDOM")); err == nil {
		n := 0
		for end := time.Now().Add(d); time.Now().Before(end); n++ {
			play(rand.Uint64())
		}
		t.Log(n, "runs")
		return
	}
	for seed := range uint64(400) {
		play(seed)
	}
}
