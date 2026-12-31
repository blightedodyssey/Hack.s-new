// Package crew keeps what agents do for the person and for each other: the tasks,
// who works, and the messages between them. It knows no window, no tool, no git
// and no disk. The window tells it what happened, one fact after the other, and
// Due says what is to be done now. It works that out anew each time. So nothing
// is lost when the window can't act at once, and nothing rests on something that
// was only said once.
//
// What holds after every fact is tested in random_test.go:
//
//   - Nothing begins without a yes that the person gave in this window. A yes from
//     a saved file never counts.
//   - What the person stopped goes on only when the person says so.
//   - Agents don't keep each other busy for long without the person.
//   - Every report reaches all who wait for it. After a kill it can come twice.
//   - What the person wrote is never lost, and never sent twice in the same
//     conversation. When nobody knows if it has arrived, the person decides.
//   - No task is worked on twice at the same time.
package crew

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
)

// Who names one that writes or gets messages: a tile with an agent, or a task.
type Who string

const (
	Person Who = ""
	Lead   Who = "lead" // hands out the work
)

// Limits are settings. Every one of them can be 1.
type Limits struct {
	Working int // tasks at work at the same time. What the person writes goes beyond it
	Tasks   int // in one window, also those that are done
	Depth   int // with 1, only agents with a tile give out tasks. With 2, theirs can too
	Alone   int // turns that agents gave each other since the person last did something
}

// Stop says who has stopped someone.
type Stop string

const (
	ByAgent  Stop = "agent"  // goes on when an agent or the person says so
	ByPerson Stop = "person" // goes on only when the person says so
)

// Party is one that works: an agent with a tile, or whoever does a task.
type Party struct {
	Who     Who  `json:"who"`
	Talk    int  `json:"talk"`           // its conversation. A new one has the next number
	Turn    int  `json:"turn,omitempty"` // the number of the start that runs. What an older one says counts for nothing
	Stopped Stop `json:"stopped,omitempty"`
	Cut     bool `json:"cut,omitempty"` // the window closed before its work was done
	New     bool `json:"new,omitempty"` // begins a new conversation once this turn is over

	// None of these is ever saved (see saved). Whatever a file says, nobody works in a window
	// before the person has said so there.
	agreed bool // the person let it work in this window
	awake  bool // and what agents write may wake it
	always bool // it may give out tasks without a question
	up     bool // the tool of a tile can take a message
	asks   bool // it waits for the person's answer in the middle of its turn
	counts int  // turns that are over, of which not known yet is what they changed
}

// Task is a piece of work that an agent gave out. Its files belong to it, whoever
// does it.
type Task struct {
	Party
	N     int    `json:"n"`
	Title string `json:"title"`
	Text  string `json:"text"`
	By    Who    `json:"by"`
	Files Who    `json:"files,omitempty"` // whose files it begins with. "" is the person's
	Needs bool   `json:"needs,omitempty"` // only what that one has finished will do
	In    bool   `json:"in,omitempty"`    // its files were put together with the others'
	Kind  string `json:"kind,omitempty"`  // what sort of work it is
	Tried bool   `json:"tried,omitempty"` // a second agent has had it after a failure
	Agent string `json:"agent"`
	Model string `json:"model,omitempty"`
	Note  string `json:"note,omitempty"` // about the pick of the agent
	// Effort and Ultracode are as in Wish. They stay when another agent gets
	// the task. A task saved before they were has neither.
	Effort    string `json:"effort,omitempty"`
	Ultracode bool   `json:"ultracode,omitempty"`
	// Mode names the mode that it belongs to, or "" for one that the lead gave out
	// by itself. Apart is for one that only that mode has to do with: nobody
	// waits for its report, and the lead can't write to it or stop it.
	Mode  string `json:"mode,omitempty"`
	Apart bool   `json:"apart,omitempty"`

	Asked bool    `json:"asked,omitempty"` // it waits for the person's yes to begin at all
	Has   bool    `json:"has,omitempty"`   // the files that it begins with
	Waits []Who   `json:"waits,omitempty"` // who gets the report
	Later []Who   `json:"later,omitempty"` // who gets one if it goes on by itself, or after a stop or a failure
	Stuck string  `json:"stuck,omitempty"` // why it can't go on by itself
	Last  Outcome `json:"last,omitzero"`   // how its last turn ended

	depth int
}

// How says how a turn ended.
type How string

const (
	Done   How = "done"
	Failed How = "failed"
	Cut    How = "cut" // stopped in the middle
)

// Outcome is what came of a turn.
type Outcome struct {
	How  How    `json:"how"`
	Text string `json:"text,omitempty"` // the last words, or what went wrong
}

// Kind says what a message is.
type Kind string

const (
	Message    Kind = "message"
	Assignment Kind = "task"
	Report     Kind = "report"
	GoOn       Kind = "go on"  // with what was cut short
	Note       Kind = "note"   // wakes nobody, and goes along with the next message
	Result     Kind = "result" // what came of something that Border-line did for its receiver
)

// Way says how far a message is, in the conversation that its receiver has now.
type Way string

const (
	Waiting Way = "waiting"
	Sent    Way = "sent"    // on its way to the tool. Saved before it goes out
	Taken   Way = "taken"   // the tool has it, and the work on it is not done
	Unclear Way = "unclear" // the person's, and nobody knows if the tool has it. They decide
)

// Mail is a message. One that its receiver is through with is forgotten.
type Mail struct {
	N    int    `json:"n"`
	From Who    `json:"from"`
	App  bool   `json:"app,omitempty"` // Border-line itself wrote it
	To   Who    `json:"to"`
	Kind Kind   `json:"kind"`
	How  How    `json:"how,omitempty"` // of a report
	Way  Way    `json:"way"`
	Text string `json:"text"`
	Turn int    `json:"turn,omitempty"` // that it went out with

	// Held is for one of the person that the tool did not take, or that an earlier
	// conversation had and was not through with. It waits for the same reasons as
	// what agents write, so that it does not go out again and again.
	Held bool `json:"held,omitempty"`
}

// Human reports whether the person wrote it.
func (m *Mail) Human() bool { return m.From == Person && !m.App }

// Ask is a question to the person. What it is about waits for the answer.
type Ask struct {
	N     int    `json:"n"`
	From  Who    `json:"from"`
	Talk  int    `json:"talk"`            // the conversation in which it was asked
	Tasks []int  `json:"tasks,omitempty"` // to begin with
	To    Who    `json:"to,omitempty"`    // or who is to go on
	Text  string `json:"text,omitempty"`  // with this message

	live bool // the agent still waits for the answer in its turn
}

func (q *Ask) copy() *Ask {
	x := *q
	x.Tasks = slices.Clone(q.Tasks)
	return &x
}

// Crew is everybody in one window.
type Crew struct {
	limits Limits
	seats  []*Party // agents with a tile
	tasks  []*Task
	mail   []*Mail
	asks   []*Ask
	turns  int // the last number of each kind
	mails  int
	made   int
	asked  int
	alone  int
	// hushed says that the person said no to more messages in this window. Like awake,
	// it is never saved.
	hushed bool
}

// New makes a crew without tasks.
func New(l Limits) *Crew { return &Crew{limits: l} }

// Seat adds an agent with a tile.
// The empty name belongs to the person and t1, t2 and so on belong to tasks.
func (c *Crew) Seat(who Who) {
	if who == Person {
		return
	}
	if who[0] == 't' {
		if n, err := strconv.Atoi(string(who[1:])); err == nil && n > 0 && named(n) == who {
			return
		}
	}
	if c.party(who) == nil {
		c.seats = append(c.seats, &Party{Who: who, Talk: 1})
	}
}

// Limit changes the settings. Who is at work already stays at it.
func (c *Crew) Limit(l Limits) { c.limits = l }

func named(n int) Who { return Who("t" + strconv.Itoa(n)) }

func (c *Crew) number(n int) *Task { return c.task(named(n)) }

func (c *Crew) task(who Who) *Task {
	for _, t := range c.tasks {
		if t.Who == who {
			return t
		}
	}
	return nil
}

func (c *Crew) party(who Who) *Party {
	for _, p := range c.everyone() {
		if p.Who == who {
			return p
		}
	}
	return nil
}

func (c *Crew) everyone() []*Party {
	all := slices.Clone(c.seats)
	for _, t := range c.tasks {
		all = append(all, &t.Party)
	}
	return all
}

func (c *Crew) running(turn int) *Party {
	for _, p := range c.everyone() {
		if turn != 0 && p.Turn == turn {
			return p
		}
	}
	return nil
}

func (c *Crew) post(m Mail) {
	c.mails++
	m.N, m.Way = c.mails, Waiting
	c.mail = append(c.mail, &m)
}

func (c *Crew) note(to Who, text string) {
	c.post(Mail{App: true, To: to, Kind: Note, Text: text})
}

// Note leaves a line for one. It wakes nobody, and goes along with the next message.
func (c *Crew) Note(to Who, text string) {
	if c.party(to) != nil && !c.proposed(to) {
		c.note(to, text)
	}
}

// Result tells one what came of something that Border-line did for it, such as a
// check. Like a report it gives it a turn, as far as the person lets it have one.
func (c *Crew) Result(to Who, text string) {
	if c.party(to) != nil && !c.proposed(to) {
		c.post(Mail{App: true, To: to, Kind: Result, Text: text})
	}
}

// proposed reports whether this is a task that the person has not said yes to yet.
func (c *Crew) proposed(who Who) bool {
	t := c.task(who)
	return t != nil && t.Asked
}

func (c *Crew) drop(out func(m *Mail) bool) { c.mail = slices.DeleteFunc(c.mail, out) }

// has reports whether there is a message like this for one.
func (c *Crew) has(who Who, like func(m *Mail) bool) bool {
	return slices.ContainsFunc(c.mail, func(m *Mail) bool { return m.To == who && like(m) })
}

// written reports whether something new that the person wrote waits for one.
func (c *Crew) written(who Who) bool {
	return c.has(who, (*Mail).fresh)
}

func (m *Mail) fresh() bool { return m.Way == Waiting && m.Human() && !m.Held }

// begun reports whether one has work in its conversation that is not done.
func (c *Crew) begun(who Who) bool {
	return c.has(who, func(m *Mail) bool { return m.Way == Taken && m.Kind != Note })
}

// awaits reports whether tasks still have to report to one.
func (c *Crew) awaits(who Who) bool { return len(c.Awaits(who)) > 0 }

// asking reports whether the person has not answered yet what one asked.
func (c *Crew) asking(who Who) bool {
	return slices.ContainsFunc(c.asks, func(q *Ask) bool { return q.From == who })
}

// next is the message that one gets first: what it is to do at all, then what the
// person writes, then what agents write.
func (c *Crew) next(who Who) *Mail {
	rank := func(m *Mail) int {
		switch {
		case m.Kind == Assignment:
			return 0
		case m.Human():
			return 1
		}
		return 2
	}
	var first *Mail
	for _, m := range c.mail {
		if m.To == who && m.Way == Waiting && m.Kind != Note && (first == nil || rank(m) < rank(first)) {
			first = m
		}
	}
	return first
}

// along are the messages that go out together with m: notes, and all reports. So
// the agent knows them when it answers, and needs no turn for each. The lead also
// gets at once all that the person wrote, because what they wrote last can change
// the rest.
func (c *Crew) along(m *Mail) (with []*Mail) {
	for _, x := range c.mail {
		if x == m || x.To != m.To || x.Way != Waiting {
			continue
		}
		if x.Kind == Note || (x.Kind == Report || x.Kind == Result) && m.Kind != Assignment || x.Human() && m.Human() && m.To == Lead {
			with = append(with, x)
		}
	}
	return with
}

// unclear reports whether the person has to say if a message goes out again.
func (c *Crew) unclear(who Who) bool {
	return c.has(who, func(m *Mail) bool { return m.Way == Unclear })
}

// cut reports whether the work of one was cut short, and nobody has said yet that
// it goes on.
func (c *Crew) cut(p *Party) bool {
	if p.Turn != 0 || p.Stopped != "" || c.written(p.Who) {
		return false
	}
	return p.Cut || c.next(p.Who) == nil && c.begun(p.Who)
}

// State is what a task is at. It is always exactly one.
type State string

const (
	Proposed  State = "proposed"  // waits for the yes to begin at all
	WaitsFor  State = "waiting"   // for the files that it begins with
	Ready     State = "ready"     // waits for its turn
	Working   State = "working"   //
	NeedsYou  State = "needs you" // it has asked something
	Finishing State = "finishing" // its turn is over, and its own tasks still work
	Paused    State = "paused"    // goes on when someone says so
	CutOff    State = "cut off"   // in the middle of its work, and goes on when the person says so
	Halted    State = "stopped"   //
	Broken    State = "failed"    //
	Finished  State = "done"      //
)

// State says what a task is at.
func (c *Crew) State(n int) State {
	t := c.number(n)
	switch {
	case t == nil:
		return ""
	case t.Asked:
		return Proposed
	case t.Turn != 0 && (t.asks || c.asking(t.Who)):
		return NeedsYou
	case t.Turn != 0:
		return Working
	case t.Stuck != "" && !c.written(t.Who):
		return Broken
	case c.cut(&t.Party):
		return CutOff
	}
	next := c.next(t.Who)
	switch {
	case t.Stopped != "" && !c.written(t.Who):
		return Halted
	case next != nil && c.rests(&t.Party):
		return Paused
	case next != nil && !c.ripe(t):
		return WaitsFor
	case next != nil:
		return Ready
	case c.asking(t.Who), c.unclear(t.Who):
		return NeedsYou
	case t.counts > 0 || c.awaits(t.Who):
		return Finishing
	}
	return Finished
}

// rests reports whether what waits for one goes out only when the person says so.
// What they have written in this window does anyway.
func (c *Crew) rests(p *Party) bool { return !p.agreed || !p.awake && !c.written(p.Who) }

// Gathered notes that the files of a task were put together with the others'.
func (c *Crew) Gathered(n int) {
	if t := c.number(n); t != nil {
		t.In = true
	}
}

// Blocked reports whether a task waits for one that will not be done by itself.
func (c *Crew) Blocked(n int) bool {
	t := c.number(n)
	if t == nil || t.Asked || !t.Needs || c.ripe(t) {
		return false
	}
	from := c.task(t.Files)
	s := c.State(from.N)
	return s == Broken || s == Halted || c.Blocked(from.N)
}

// ripe reports whether the files are there that a task begins with. Those of
// another task are, once nobody works on them. For one that was planned to build
// on it, they are only once it is done.
func (c *Crew) ripe(t *Task) bool {
	from := c.task(t.Files)
	if t.Has || from == nil || from.Who == t.By {
		return true
	}
	switch c.State(from.N) {
	case Finished:
		return true
	case Broken, Halted:
		return !t.Needs
	}
	return false
}

// Act is something to be done now.
type Act struct {
	// One of these.
	Give bool // the message Mail to To, with the messages With. Begin comes first
	Halt bool // the turn Turn of To
	Calm bool // ask the person if the agents may keep each other busy
	Ask  *Ask // ask the person this

	To   Who
	Turn int
	Mail Mail
	With []Mail
}

// Due is what is to be done now. It changes nothing: the same comes again until a
// fact says that it was done.
func (c *Crew) Due() []Act {
	var due []Act
	for _, p := range c.everyone() {
		if p.Turn != 0 && (p.Stopped != "" || p.New) {
			due = append(due, Act{Halt: true, To: p.Who, Turn: p.Turn})
		}
	}
	for _, q := range c.asks {
		due = append(due, Act{Ask: q.copy(), To: q.From})
	}
	places := c.limits.Working
	for _, t := range c.tasks {
		if t.Turn != 0 {
			places--
		}
	}
	// Those who have waited longest come first, so that nobody waits forever.
	var list []*Mail
	for _, p := range c.everyone() {
		if m := c.next(p.Who); m != nil && p.Turn == 0 {
			list = append(list, m)
		}
	}
	slices.SortFunc(list, func(a, b *Mail) int { return cmp.Compare(a.N, b.N) })
	alone, calm := c.alone, false
	for _, m := range list {
		p, t := c.party(m.To), c.task(m.To)
		if t == nil && !p.up || c.rests(p) {
			continue
		}
		if t != nil && !c.ripe(t) {
			continue
		}
		if !c.written(p.Who) { // what the person writes goes at once
			switch {
			case p.Stopped != "", p.Cut, t != nil && (t.Stuck != "" || places <= 0):
				continue
			case alone >= c.limits.Alone:
				calm = true
				continue
			}
		}
		if t != nil {
			places--
		}
		if !m.Human() {
			alone++
		}
		act := Act{Give: true, To: p.Who, Mail: *m}
		for _, x := range c.along(m) {
			act.With = append(act.With, *x)
		}
		due = append(due, act)
	}
	if calm {
		due = append(due, Act{Calm: true})
	}
	return due
}

// ErrNotDue means that a message must not go out now.
var ErrNotDue = errors.New("not now")

// Pass Mail.N and With from the same Give. If the batch changed, read Due again.
// Begin says that a message goes out now, and returns the number of the turn that
// begins with it. This has to be saved before the tool gets the message. Otherwise
// it could go out a second time after the window was killed.
func (c *Crew) Begin(to Who, mail int, with ...Mail) (turn int, err error) {
	if !slices.ContainsFunc(c.Due(), func(a Act) bool { return a.Give && a.To == to && a.Mail.N == mail && slices.Equal(a.With, with) }) {
		return 0, ErrNotDue
	}
	m := c.next(to)
	c.turns++
	for _, x := range append(c.along(m), m) {
		x.Way, x.Turn = Sent, c.turns
	}
	if !m.Human() {
		c.alone++
	}
	p := c.party(to)
	c.moveOn(p)
	c.resume(p)
	if t := c.task(to); t != nil {
		t.Later = nil
	}
	p.Turn, p.asks = c.turns, false
	return c.turns, nil
}

// moveOn is for one that gets something new from the person after they stopped it.
// What they had written before is over then, also for a new conversation.
func (c *Crew) moveOn(p *Party) {
	if p.Stopped == ByPerson && c.task(p.Who) == nil {
		c.drop(func(m *Mail) bool { return m.To == p.Who && m.Way == Taken && m.Human() })
	}
}

// resume ends what keeps one from going on. Who waited for a task before it was
// stopped or failed waits again.
func (c *Crew) resume(p *Party) {
	if t := c.task(p.Who); t != nil && (t.Stopped != "" || t.Stuck != "") {
		t.wait(t.Later...)
		t.Later, t.Stuck = nil, ""
	}
	p.Stopped, p.Cut = "", false
}

// Woke says that a tool has begun a turn by itself, for example because a command
// is done that ran in the background. The turn gets a number like all others.
func (c *Crew) Woke(who Who) (turn int) {
	p, t := c.party(who), c.task(who)
	if p == nil || p.Turn != 0 || c.proposed(who) {
		return 0
	}
	c.turns++
	p.Turn, p.asks = c.turns, false
	if t != nil && t.Stopped == "" {
		t.wait(t.Later...)
		t.Later = nil
		t.Last = Outcome{}
	}
	return c.turns
}

// Took says that the tool has the message.
func (c *Crew) Took(turn int) {
	p := c.running(turn)
	if p == nil {
		return
	}
	for _, m := range c.mail {
		if m.Turn == turn && m.Way == Sent {
			m.Way = Taken
		}
	}
	if t := c.task(p.Who); t != nil {
		t.Has = true
	}
}

// Unsent says that the message did not go out after all, for a reason that is over in
// a moment. So it is due again.
func (c *Crew) Unsent(turn int) { c.over(turn, "", true) }

// Recalled says that the message did not go out after all, because a stop came
// first. What the person wrote is theirs again.
func (c *Crew) Recalled(turn int) (back []Mail) {
	if c.running(turn) == nil {
		return nil
	}
	back = c.takeBack(func(m *Mail) bool { return m.Turn == turn && m.Way == Sent })
	c.Unsent(turn)
	return back
}

// takeBack returns messages of the person and forgets them.
func (c *Crew) takeBack(which func(m *Mail) bool) (back []Mail) {
	c.drop(func(m *Mail) bool {
		if !m.Human() || !which(m) {
			return false
		}
		back = append(back, *m)
		return true
	})
	return back
}

// Refused says that the tool did not take the message, or did not even start.
func (c *Crew) Refused(turn int, why string) { c.over(turn, cmp.Or(why, "It did not start."), true) }

// over ends a turn that has not begun. sure says that the tool has not got the
// message. Otherwise nobody knows, and the person decides about what they wrote.
// All else goes out again, because twice is better than never.
func (c *Crew) over(turn int, why string, sure bool) {
	p := c.running(turn)
	if p == nil {
		return
	}
	c.unsend(turn, sure)
	for _, m := range c.mail {
		m.Held = m.Held || m.To == p.Who && m.fresh() && why != ""
	}
	p.Turn = 0
	if why != "" {
		p.up = false
		if t := c.task(p.Who); t != nil {
			t.Last = Outcome{Failed, why}
			t.stick()
		}
	}
	c.settle()
}

func (c *Crew) unsend(turn int, sure bool) {
	for _, m := range c.mail {
		if m.Turn == turn && m.Way == Sent {
			if m.Way, m.Turn = Waiting, 0; m.Human() && !sure {
				m.Way = Unclear
			}
		}
	}
}

// Asks says whether an agent waits for the person in the middle of a turn.
func (c *Crew) Asks(turn int, yes bool) {
	if p := c.running(turn); p != nil {
		p.asks = yes
	}
}

// Ended says that a turn is over. With counting, what it changed is not known yet,
// and Counted follows, once for this turn.
func (c *Crew) Ended(turn int, out Outcome, counting bool) {
	c.Took(turn) // or there would have been no turn
	p := c.running(turn)
	if p == nil {
		return
	}
	p.Turn = 0
	if counting {
		p.counts++ // an earlier turn may still be counted. Each is counted on its own
	}
	t := c.task(p.Who)
	if t != nil {
		t.Last = out
	}
	switch out.How {
	case Done:
		// It is also through with what was cut short before, because that is in its
		// conversation, and it went on after it.
		c.drop(func(m *Mail) bool { return m.To == p.Who && m.Way == Taken })
		p.Cut = false
		if t != nil {
			t.Stuck = ""
		}
	case Failed:
		// What other agents want would most likely fail as well. What the person
		// has written meanwhile is tried.
		if t == nil {
			p.awake = false
		} else if !c.written(p.Who) {
			t.stick()
		}
	case Cut:
		// A turn the tool started by itself has no Taken message to mark it cut off.
		// When a new conversation was already asked for (Hand/Swap/Lost), renew takes over.
		if p.Stopped == "" && !p.New && !c.begun(p.Who) {
			p.Cut = true
		}
	}
	c.settle()
}

// stick keeps a task from going on after a failure. When it was stopped before,
// that already does.
func (t *Task) stick() {
	if t.Stopped == "" {
		t.Stuck = cmp.Or(t.Last.Text, "It failed.")
	}
}

// Counted says that it is known what one turn of a task has changed. It comes once
// for each turn that ended with counting.
func (c *Crew) Counted(who Who) {
	if p := c.party(who); p != nil && p.counts > 0 {
		p.counts--
		c.settle()
	}
}

// Up says that the tool of a tile can take a message, or that it can't.
func (c *Crew) Up(who Who, up bool) {
	if p := c.party(who); p != nil {
		p.up = up
	}
}

// Gone says that a tool ended in the middle of a turn.
func (c *Crew) Gone(turn int, why string) {
	p := c.running(turn)
	if p == nil {
		return
	}
	p.up, why = false, cmp.Or(why, "It ended.")
	if c.has(p.Who, func(m *Mail) bool { return m.Turn == turn && m.Way == Sent }) {
		c.over(turn, why, false)
		return
	}
	c.Ended(turn, Outcome{Failed, why}, false)
}

// settle goes on with what follows from a fact.
func (c *Crew) settle() {
	for _, p := range c.everyone() {
		if p.Turn != 0 {
			continue
		}
		for _, q := range c.asks {
			if q.From == p.Who {
				q.live = false
			}
		}
		if p.New {
			c.renew(p)
		}
		if t := c.task(p.Who); t != nil && t.Stopped != "" {
			c.lay(t)
		}
	}
	for _, t := range c.tasks {
		c.report(t)
	}
}

// lay takes away what agents wanted from a task that was stopped. What the task
// is stays, in case that it goes on.
func (c *Crew) lay(t *Task) {
	c.drop(func(m *Mail) bool {
		return m.To == t.Who && m.Way == Waiting && !m.Human() && (m.Kind == Message || m.Kind == GoOn)
	})
}

// report brings what came of a task to everyone who waits for it, once there is
// nothing left to do for it.
func (c *Crew) report(t *Task) {
	switch {
	case t.Turn != 0, t.counts > 0:
		return
	case t.Stuck == "" && (c.cut(&t.Party) || c.next(t.Who) != nil || c.awaits(t.Who) || c.asking(t.Who) || c.unclear(t.Who)):
		return
	}
	for _, w := range t.Waits {
		c.listen(w, t)
		c.post(Mail{From: t.Who, To: w, Kind: Report, How: t.Last.How, Text: t.Last.Text})
	}
	if len(t.Waits) > 0 {
		t.Waits, t.Later = nil, t.Waits
	}
}

// listen lets one hear of a task that the person let go on after the window was
// opened again. Their yes to the task is also one for its report. Whoever was cut off
// or has something else that waits goes on only with a yes of its own. After a no to
// more messages, nobody wakes by this: as in a window that stayed open, the report
// waits until the person writes to who gets it.
func (c *Crew) listen(who Who, t *Task) {
	p := c.party(who)
	if t.awake && !c.hushed && !p.agreed && p.Stopped == "" && !c.cut(p) && c.next(who) == nil {
		c.wake(who)
	}
}

func (t *Task) wait(who ...Who) {
	for _, w := range who {
		if !slices.Contains(t.Waits, w) {
			t.Waits = append(t.Waits, w)
		}
	}
}
