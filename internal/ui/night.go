package ui

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/laptop"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/night"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// This file is a Night shift: a list of jobs that helpers work through while the
// person sleeps. internal/night keeps the list and says what is due, and this
// tells it what happens in the tiles and does what it says. The jobs are ordinary
// tasks of the crew that only this mode has to do with. So the agent that leads
// sleeps too: it hears of none of them. night_box.go has the boxes and the report,
// and night_draw.go the picture.

// nightShift is the name of the pack.
const nightShift = "night-shift"

// planNight is the tool with which the lead hands in the list.
const planNight = "plan_night"

func init() { plays[nightShift] = func(a *App) play { return &shift{a: a} } }

// What a test has something else for.
var (
	readLaptop = laptop.Read
	stayAwake  = laptop.Awake
)

const (
	// beatEvery is how often a night looks at the laptop and the clock.
	beatEvery = 30 * time.Second
	// alone is how long nobody has done anything before the picture rests.
	alone = 2 * time.Minute
	// tailEnd is how long a job may leave something running after its last turn.
	tailEnd = 10 * time.Minute
	// patient is how long a job that was told to stop has for that.
	patient = time.Minute
)

// shift is the Night shift of this window.
type shift struct {
	plainMode
	a *App
	n *night.Night // the night that is on, or the last one with its report, or nil

	next *night.Night // a list that waits for the person's yes, or nil

	due   string // a box that waits until no other one is open
	power laptop.Facts
	old   bool // power is from before the computer slept

	release func()            // lets the computer sleep again, or nil
	beats   int               // the number of the clock that counts
	turns   map[int]int       // the turn that a job was last seen in
	ended   map[int]time.Time // when its last turn ended while something still ran
	told    map[int]time.Time // since when a job that was stopped goes on all the same
	leads   int               // the turn of the lead when the night began
	talked  bool              // the lead has worked since then, so its tile shows that

	walk int   // the job that the person is at in the report
	look *pane // whose work they look at
	sees bool  // its box has opened
}

// The boxes that can wait for their turn.
const (
	dueList   = "list"
	dueReport = "report"
)

// shift is the Night shift that this window has on, or nil.
func (a *App) shift() *shift {
	s, _ := a.play().(*shift)
	return s
}

// nightOn reports whether a night goes on now.
func (a *App) nightOn() bool {
	s := a.shift()
	return s != nil && s.on()
}

// now is the time on the wall. Go's own clock stands still while the computer sleeps.
func (s *shift) now() time.Time { return s.a.clock().Round(0) }

func (s *shift) on() bool { return s.n != nil && s.n.On() }

// begin asks whether to turn it on. The list itself is made after that.
func (s *shift) begin(from opening) tea.Cmd {
	a := s.a
	say := []string{s.pack().About, ""}
	for _, r := range s.pack().Rules {
		say = append(say, r)
	}
	say = append(say, "")
	if from.text != "" {
		say = append(say, "Your list:", from.text, "")
	}
	say = append(say, a.leadName()+" makes jobs of your list and asks you about unclear ones. Then you see all of it in one box. Only your yes there starts the night.")
	a.open(&dialog{
		title: "Turn on " + s.pack().Title + "?",
		body:  a.para(say...),
		items: []choice{{label: "Not now"}, {label: "Turn it on", value: "yes"}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			cmd := a.modeOn(nightShift, s)
			lead := a.tileOf(crew.Lead)
			switch {
			case from.byLead:
				a.crew.Prompt(crew.Lead, "The person has turned Night shift on. Make the jobs out of their list now.")
			case from.text != "" && lead != nil:
				a.edit.Remember(a.edit.String())
				a.edit.Clear()
				lead.queue(message{shown: from.text, text: from.text})
			default:
				a.flash("Write your list to " + a.leadName() + ", then press Enter.")
			}
			a.save()
			return cmd
		},
		from: a.clock().Add(answer.Pause), // the lead can have asked for it
	})
	return nil
}

func (a *App) leadName() string {
	if p := a.tileOf(crew.Lead); p != nil {
		return p.Name
	}
	return "The agent that leads"
}

func (s *shift) pack() *modes.Pack { return modes.Find(nightShift) }

// saved is what the session keeps, with the report in it.
type saved struct {
	Night *night.Night `json:"night,omitempty"`
	Next  *night.Night `json:"next,omitempty"`
}

func (s *shift) state() any { return saved{s.n, s.next} }

func (s *shift) load(b json.RawMessage) error {
	var was saved
	if err := json.Unmarshal(b, &was); err != nil {
		return err
	}
	for _, n := range []*night.Night{was.Night, was.Next} {
		if n == nil {
			continue
		}
		if err := n.Check(); err != nil {
			return err
		}
	}
	s.next = was.Next // its box comes only when the person asks for it
	if was.Night == nil || was.Night.Began.IsZero() {
		return nil
	}
	s.n = was.Night
	s.n.Reopen(s.a.sess.Updated)
	if !s.n.Seen {
		s.due = dueReport
	}
	return nil
}

func (s *shift) items() (list []choice) {
	if s.on() {
		return []choice{
			{label: "Show the list", value: "report"},
			{label: "End the night", about: "Running work gets a normal stop and keeps its copy. Then comes the report.", value: "night over"},
		}
	}
	if s.next != nil {
		list = append(list, choice{label: "Show the start box", value: "list"})
	}
	if s.n != nil {
		list = append(list, choice{label: "Show the morning report", value: "report"})
	}
	return list
}

func (s *shift) picked(value string) tea.Cmd {
	switch value {
	case "night over": // "end" is for the mode itself
		if s.on() {
			return s.close("You ended it.")
		}
	case "list":
		return s.startBox()
	case "report":
		return s.report()
	}
	return nil
}

// rests is for a pause of the mode. Its threads are stopped in modes.go.
func (s *shift) rests() tea.Cmd {
	s.beats++
	s.look = nil
	return s.letGo()
}

func (s *shift) wakes() tea.Cmd {
	if !s.on() {
		// What the pause has stopped is parked by now, and only the person lets it go on.
		delete(s.a.modes.held, nightShift)
		return nil
	}
	s.n.Last, s.old = s.now(), true
	// What was parked stays so. The rest goes on with what the pause has stopped.
	s.a.modes.held[nightShift] = slices.DeleteFunc(s.a.modes.held[nightShift], func(who crew.Who) bool {
		i := slices.IndexFunc(s.n.Jobs, func(j night.Job) bool { return j.Task == s.a.number(who) })
		return i >= 0 && s.n.Jobs[i].State == night.Parked && !s.n.Jobs[i].Asks
	})
	return tea.Batch(s.hold(), s.beat())
}

func (s *shift) ends() {
	s.beats++
	if s.release != nil {
		go s.release()
		s.release = nil
	}
}

// tools and call: the lead can only hand in a list. It starts nothing.
func (s *shift) tools() []provider.Tool {
	return []provider.Tool{{
		Name: planNight,
		About: "Only while the mode Night shift is on: hand in the list of jobs for the night, in the order in which they run. " +
			"The person sees all of it in one box, and only their yes starts it. Nobody can answer questions at night, so clear up unclear jobs with the person before you hand it in.",
		Schema: json.RawMessage(`{"type":"object","required":["jobs"],"properties":{"jobs":{"type":"array","items":{"type":"object","required":["title","task","done"],"properties":{` +
			`"title":{"type":"string","description":"a few words"},"task":{"type":"string","description":"all that the agent needs to know; it knows nothing of this conversation"},` +
			`"done":{"type":"string","description":"what done means, with the command that runs the tests which prove it"},` +
			`"kind":{"type":"string","enum":["plan","small change","large change","tests","review","code questions","web research","documents","pictures","text sorting"]},` +
			`"size":{"type":"string","enum":["small","medium","large"]},` +
			`"builds_on":{"type":"string","description":"only if it needs the changes of an earlier job: the title of that job"},` +
			`"agent":{"type":"string","description":"leave this out. Only if the person wants another agent than the pick, such as claude or codex"},"reason":{"type":"string","description":"why another agent. The person reads it"}}}},` +
			`"ends":{"type":"string","description":"only if the person named a time: when the night ends, such as 06:30, or +30 for 30 minutes from now"}}}`),
	}}
}

func (s *shift) call(c provider.Call) (string, error) {
	a := s.a
	var in struct {
		Jobs []struct {
			Title, Task, Done, Kind, Size, Agent, Reason string
			BuildsOn                                     string `json:"builds_on"`
		}
		Ends string
	}
	if json.Unmarshal(c.Args, &in) != nil {
		return "", crew.Refusal("Border-line could not read this.")
	}
	lead := a.tileOf(crew.Lead)
	switch {
	case lead == nil:
		return "", crew.Refusal("Border-line has no such tool.")
	case s.on():
		return "", crew.Refusal("The night is on, and its list is fixed. Nothing can be added.")
	case s.n != nil && !s.n.Over.IsZero() && !s.n.Seen:
		return "", crew.Refusal("The person has not seen the report of the last night yet.")
	case len(in.Jobs) == 0 || len(in.Jobs) > night.Most:
		return "", crew.Refusal(fmt.Sprintf("A night has 1 to %d jobs.", night.Most))
	}
	end, err := night.Ends(cmp.Or(strings.TrimSpace(in.Ends), a.cfg.Night.End), s.now())
	if err != nil {
		return "", crew.Refusal(sentence(err))
	}
	n := &night.Night{End: end}
	for i, x := range in.Jobs {
		title, text, goal := textsafe.Line(x.Title), strings.TrimSpace(textsafe.Clean(x.Task)), strings.TrimSpace(textsafe.Clean(x.Done))
		if title == "" || text == "" || goal == "" {
			return "", crew.Refusal(fmt.Sprintf("Job %d needs a title, a task and what done means.", i+1))
		}
		w, err := a.wish(lead, wished{Title: title, Task: text, Kind: x.Kind, Size: x.Size, Agent: x.Agent, Reason: x.Reason})
		if err != nil {
			return "", err
		}
		j := night.Job{Title: title, Text: text, Goal: goal, Kind: w.Kind, Agent: w.Agent, Model: w.Model, Effort: w.Effort, Note: textsafe.Clean(w.Note), State: night.Waiting}
		if other, model, ok := a.another(crew.Task{Agent: w.Agent, Kind: w.Kind}); ok {
			j.Other, j.OtherModel = other, model
		}
		if on := strings.TrimSpace(x.BuildsOn); on != "" {
			at := slices.IndexFunc(n.Jobs, func(b night.Job) bool { return strings.EqualFold(b.Title, textsafe.Line(on)) })
			if k, err := strconv.Atoi(on); err == nil && at < 0 {
				at = k - 1
			}
			if at < 0 || at >= i {
				return "", crew.Refusal(fmt.Sprintf("Job %d can only build on one before it in this list.", i+1))
			}
			j.After = at + 1
		}
		n.Jobs = append(n.Jobs, j)
	}
	s.next, s.due = n, dueList
	return "The person sees the list in one box and decides there. End your turn. You hear nothing of these jobs, and there is nothing to do for you until the person writes.", nil
}

// rules are the person's settings.
func (s *shift) rules() night.Rules {
	c := s.a.cfg.Night
	return night.Rules{Hours: c.Hours, Days: c.Days, Hot: c.Hot, Cool: c.Cool, Longest: time.Duration(c.Most) * time.Hour, Together: s.a.limits().Working}
}

// plan is what is known of an agent's limits: what its tiles or Omarchy said last.
func (s *shift) plan(agent string) []provider.Window {
	a := s.a
	if s.n != nil && slices.Contains(s.n.Spent, agent) {
		return []provider.Window{{Name: "5h", Used: 1}}
	}
	var list []provider.Window
	var at time.Time
	if u, ok := a.used[agent]; ok && !u.Stale {
		list, at = u.Windows, u.At
	}
	for _, p := range a.everyone() {
		if p.Key == agent && len(p.limits) > 0 && !p.oldLimits(s.now()) && p.limitsAt.After(at) {
			list, at = p.limits, p.limitsAt
		}
	}
	return list
}

// start begins the night. The person has said yes to just this list.
func (s *shift) start() tea.Cmd {
	a := s.a
	now := s.now()
	s.n, s.next = s.next, nil
	s.n.Begin(now)
	s.n.Feel(s.power, s.rules(), now)
	s.told = map[int]time.Time{}
	s.turns, s.ended, s.old, s.talked, s.walk, s.due = map[int]int{}, map[int]time.Time{}, false, false, 0, ""
	s.leads = 0
	if lead := a.tileOf(crew.Lead); lead != nil {
		s.leads = lead.turn
	}
	a.looks = now
	a.save()
	return tea.Batch(s.hold(), s.beat())
}

// hold keeps the computer from falling asleep by itself.
func (s *shift) hold() tea.Cmd {
	n := s.n
	return func() tea.Msg {
		release, err := stayAwake("A Night shift works through its list")
		return ranMsg(func() tea.Cmd {
			switch {
			case err != nil:
				n.Note = "The laptop could have fallen asleep by itself: " + sentence(err)
			case s.a.shift() != s || s.n != n || !n.On() || s.release != nil:
				return func() tea.Msg { release(); return nil }
			default:
				s.release = release
			}
			return nil
		})
	}
}

// letGo lets it sleep again.
func (s *shift) letGo() tea.Cmd {
	r := s.release
	if s.release = nil; r == nil {
		return nil
	}
	return func() tea.Msg { r(); return nil }
}

// letSleep is letGo for a window that closes.
func (a *App) letSleep() {
	for _, m := range a.modes.begun {
		if s, ok := m.(*shift); ok && s.release != nil {
			s.release()
			s.release = nil
		}
	}
}

// beat looks at the laptop every now and then for as long as the night is on. It
// is also the clock of the night: what is due is done after each message.
func (s *shift) beat() tea.Cmd {
	s.beats++
	return s.beatOf(s.beats)
}

func (s *shift) beatOf(id int) tea.Cmd {
	return s.a.after(beatEvery, func() tea.Msg {
		f := readLaptop(config.DataDir())
		return ranMsg(func() tea.Cmd {
			if id != s.beats || !s.on() {
				return nil
			}
			s.power, s.old = f, false
			s.n.Feel(f, s.rules(), s.now())
			return s.beatOf(id)
		})
	})
}

// step does what is due.
func (s *shift) step() tea.Cmd {
	var cmds []tea.Cmd
	if s.n != nil && !s.n.Began.IsZero() {
		if s.on() && s.n.Pass(s.now(), s.works) > 0 {
			s.old = true // the charger can be out by now
		}
		for i := range s.n.Jobs {
			cmds = append(cmds, s.follow(i))
		}
		if s.on() {
			cmds = append(cmds, s.goesOn())
		}
	}
	return tea.Batch(append(cmds, s.boxes())...)
}

// works reports whether an agent is at a job now, and not still on its way to it.
func (s *shift) works(i int) bool {
	t, _ := s.a.crew.Task(s.n.Jobs[i].Task)
	return t.Turn != 0
}

// goesOn ends the night, or lets the next job begin.
func (s *shift) goesOn() tea.Cmd {
	n, r, now := s.n, s.rules(), s.now()
	if lead := s.a.tileOf(crew.Lead); lead != nil && lead.turn != 0 && lead.turn != s.leads {
		s.talked = true
	}
	if why := n.Stop(now); why != "" {
		return s.close(why)
	}
	if n.Stuck(s.plan, r, now) {
		return s.close(night.Nothing)
	}
	var cmds []tea.Cmd
	began := false
	for !s.old && n.Hold(r, now) == "" {
		if i := n.GoesOn(now); i >= 0 {
			cmds = append(cmds, s.resume(i))
			continue
		}
		i, agent, model := n.Next(s.plan, r, now)
		if i < 0 {
			break
		}
		if n.Full() {
			return tea.Batch(append(cmds, s.close("The disk was nearly full, so there was no room for another copy."))...)
		}
		room, cmd := s.room()
		cmds = append(cmds, cmd)
		if !room {
			n.Jobs[i].Why = "There was no room for its tile."
			if n.Count(night.Running, night.Pausing) == 0 { // nobody makes any before the morning
				return tea.Batch(append(cmds, s.close("There was no room for another tile."))...)
			}
			break
		}
		s.give(i, agent, model)
		began = true
	}
	if began {
		s.a.save()
		cmds = append(cmds, func() tea.Msg { return redealMsg{} })
	}
	return tea.Batch(cmds...)
}

// give lets a job begin.
func (s *shift) give(i int, agent, model string) {
	a, j := s.a, s.n.Jobs[i]
	w := crew.Wish{
		Title: j.Title, Text: j.Text + "\n\nDone means: " + j.Goal, Agent: agent, Model: model, Kind: j.Kind, Effort: j.Effort,
		Note: j.Note, Mode: nightShift, Apart: true,
	}
	if j.After > 0 {
		w.Files = s.who(j.After - 1)
	}
	if n := a.crew.Give([]crew.Wish{w}); len(n) == 1 {
		s.n.Start(i, n[0], agent, model, s.now())
	} else {
		s.n.Fail(i, "It could not begin.")
	}
}

// who is the name of a job in the crew.
func (s *shift) who(i int) crew.Who { return crew.Who("t" + strconv.Itoa(s.n.Jobs[i].Task)) }

// tile is the one of a job, or nil.
func (s *shift) tile(i int) *pane {
	if s.n.Jobs[i].Task == 0 {
		return nil
	}
	return s.a.tileOf(s.who(i))
}

// jobOf is the place in the list of the job of a tile, or -1.
func (s *shift) jobOf(p *pane) int {
	t := s.a.number(p.who)
	if s.n == nil || t == 0 {
		return -1
	}
	return slices.IndexFunc(s.n.Jobs, func(j night.Job) bool { return j.Task == t })
}

// room makes room for one more tile. Work that is over goes first, then the job
// that has been parked longest: its question can't be answered any more then.
func (s *shift) room() (ok bool, cmd tea.Cmd) {
	a := s.a
	if len(a.panes) < maxTiles {
		return true, nil
	}
	best, rank := -1, 0
	for i, j := range s.n.Jobs {
		p := s.tile(i)
		if p == nil || !slices.Contains(a.panes, p) || !j.State.Over() || p == s.look {
			continue
		}
		r := 4
		if j.State == night.Parked {
			r = 2
		}
		if p != a.pane() {
			r++
		}
		if r > rank || r == rank && j.Began.Before(s.n.Jobs[best].Began) {
			best, rank = i, r
		}
	}
	if best < 0 {
		return false, nil
	}
	p := s.tile(best)
	if s.n.Jobs[best].Asks {
		s.n.Park(best, "It had a question. Its tile had to make room, so it asks again once you let it go on.")
	}
	return true, s.aside(p)
}

func (s *shift) aside(p *pane) tea.Cmd {
	a := s.a
	now := a.pane()
	if now == p {
		now = a.tileOf(crew.Lead)
	}
	return a.putAside(p, now)
}

// waitsForPerson reports whether a tile needs an answer that only the person can
// give.
func waitsForPerson(p *pane) bool { return p != nil && p.needsYou() }

// follow takes in what became of a job.
func (s *shift) follow(i int) tea.Cmd {
	a, j := s.a, &s.n.Jobs[i]
	if j.Task == 0 || j.State == night.Waiting || slices.Contains(a.modes.held[nightShift], s.who(i)) {
		return nil
	}
	t, there := a.crew.Task(j.Task)
	p := s.tile(i)
	if s.turns == nil {
		s.turns, s.ended = map[int]int{}, map[int]time.Time{}
	}
	if t.Turn != 0 && t.Turn != s.turns[j.Task] {
		s.turns[j.Task] = t.Turn
		s.n.Turns++
		delete(s.ended, j.Task)
	}
	works := t.Turn != 0 && t.Stopped == ""
	if cmd := s.insists(i, p, t); cmd != nil {
		return cmd
	}
	if j.State == night.Parked && works && !waitsForPerson(p) {
		s.n.Answered(i) // or the person wrote to it
		a.crew.Park(t.Who, false)
		a.save()
	} else if j.State == night.Parked && j.Asks && !waitsForPerson(p) {
		s.n.Answered(i) // and its turn is over already
	}
	if j.State != night.Running {
		return nil
	}
	if !there {
		s.n.Fail(i, "Its thread is gone.")
		s.n.Jobs[i].State = night.Failed
		return nil
	}
	if waitsForPerson(p) {
		s.n.Ask(i)
		a.crew.Park(t.Who, true)
		a.save()
		return nil
	}
	switch a.crew.State(j.Task) {
	case crew.Broken:
		return s.broken(i, p, t)
	case crew.Halted:
		s.n.Park(i, "You stopped it.")
	case crew.CutOff:
		s.n.Park(i, "It was cut off, because its tile was put aside.")
	case crew.Finished:
		return s.finished(i, p, t)
	default:
		most := s.rules().Longest
		if s.on() && j.Worked >= most {
			s.n.Park(i, "It was taking too long. It was stopped after "+took(most)+".")
			a.save()
			return a.stopThread(t.Who)
		}
		return nil
	}
	a.save()
	return nil
}

// insists ends the tool of a job that was stopped and doesn't stop. It would keep
// its place at work, and nothing else could begin.
func (s *shift) insists(i int, p *pane, t crew.Task) tea.Cmd {
	j := s.n.Jobs[i]
	if s.told == nil {
		s.told = map[int]time.Time{}
	}
	if j.State != night.Parked || t.Turn == 0 || t.Stopped == "" || p == nil || !slices.Contains(s.a.panes, p) {
		delete(s.told, j.Task)
		return nil
	}
	since, known := s.told[j.Task]
	if !known {
		s.told[j.Task] = s.now()
	}
	if !known || s.now().Sub(since) < patient {
		return nil
	}
	delete(s.told, j.Task)
	return s.aside(p)
}

// atLimit is what tools say when a limit of the plan is reached and they don't tell
// the numbers. Too many requests at once is not one, and neither is a full
// conversation.
var atLimit = regexp.MustCompile(`(?i)(usage|session|weekly|5-hour|7-day|quota)[ -]limit|hit your limit|out of (extra )?(credits|usage|quota)|quota exceeded|insufficient_quota`)

// broken is for a job whose turn failed: it was a limit, the connection, or the job.
func (s *shift) broken(i int, p *pane, t crew.Task) tea.Cmd {
	a, j := s.a, &s.n.Jobs[i]
	defer a.save()
	why := textsafe.Line(t.Stuck)
	if !s.on() { // the person let it go on in the morning
		s.n.Fail(i, sentenceOf(why))
		return nil
	}
	until, full := night.Limit(s.plan(j.Agent), night.Rules{Hours: 100, Days: 100}, s.now())
	switch {
	case full != "" || atLimit.MatchString(why):
		if full == "" || until.IsZero() {
			s.n.Spent = append(s.n.Spent, j.Agent) // until the person looks
		}
		s.n.Limited(i, until)
		return nil
	case night.Offline(why):
		s.n.Dropped(i, s.now())
		return nil
	}
	return s.failed(i, t, sentenceOf(why))
}

// failed gives a job to the other agent once, if that one can take it.
func (s *shift) failed(i int, t crew.Task, why string) tea.Cmd {
	a, j := s.a, &s.n.Jobs[i]
	if _, full := night.Limit(s.plan(j.Other), s.rules(), s.now()); j.Other != "" && !j.Tried && full != "" {
		why += " The other agent could not try it, because " + full + "."
		j.Other = ""
	}
	if s.n.Turns >= s.n.Bound {
		j.Other = ""
	}
	if !s.n.Fail(i, why) {
		return nil
	}
	lead := a.tileOf(crew.Lead)
	if lead == nil {
		return nil
	}
	t.Stuck = strings.TrimRight(why, ".")
	cmd := a.handOn(lead, t, j.Other, j.OtherModel)
	if now, _ := a.crew.Task(j.Task); now.Agent != j.Other {
		j.State = night.Failed
		return cmd
	}
	s.n.Again(i)
	delete(s.ended, j.Task)
	return tea.Batch(cmd, func() tea.Msg { return redealMsg{} })
}

// finished is for a job whose turn ended well. Whether it is done is up to its
// tests.
func (s *shift) finished(i int, p *pane, t crew.Task) tea.Cmd {
	a := s.a
	var log []session.Entry
	if p != nil {
		if len(p.behind) > 0 { // it can go on by itself when that ends
			since, known := s.ended[t.N]
			if !known {
				s.ended[t.N] = s.now()
				return nil
			}
			if s.now().Sub(since) < tailEnd {
				return nil
			}
		}
		for _, e := range p.log {
			log = append(log, e.Entry)
		}
	}
	defer a.save()
	said := textsafe.Clean(t.Last.Text)
	test, passed, sure := night.Tests(log)
	test = textsafe.RevealLine(test)
	if p != nil && p.Locked {
		sure = false // it doesn't tell how a command ended
	}
	if test != "" && sure && !passed {
		s.n.Jobs[i].Said, s.n.Jobs[i].Test = said, test
		return s.failed(i, t, "Its tests failed: "+test)
	}
	s.n.Finish(i, said, test, passed, sure)
	if p == nil || p == a.pane() || !slices.Contains(a.panes, p) || !s.on() {
		return nil
	}
	return s.aside(p)
}

// resume lets a job go on in the same conversation.
func (s *shift) resume(i int) tea.Cmd {
	a, p := s.a, s.tile(i)
	var cmds []tea.Cmd
	if p == nil || !slices.Contains(a.panes, p) {
		room, cmd := s.room()
		cmds = append(cmds, cmd)
		if !room {
			s.n.Park(i, "There was no room for its tile.")
			a.flash("There is no room for its tile. Close one first.")
			return tea.Batch(cmds...)
		}
	} else if slices.Contains([]state{ended, held, missing, signedOut}, p.state) {
		cmds = append(cmds, s.aside(p)) // and the crew brings it back with a new start
	}
	if p != nil {
		p.stuck = false
	}
	s.n.Resume(i)
	a.crew.GoOn(s.who(i))
	a.save()
	return tea.Batch(append(cmds, func() tea.Msg { return redealMsg{} })...)
}

// close ends the night. What runs gets a normal stop.
func (s *shift) close(why string) tea.Cmd {
	a := s.a
	cmds := []tea.Cmd{s.letGo()}
	for _, i := range s.n.Close(why, s.now()) {
		cmds = append(cmds, a.stopThread(s.who(i)))
	}
	s.beats++
	s.due, s.walk = dueReport, 0
	a.save()
	if lead := a.tileOf(crew.Lead); lead != nil {
		a.tell(lead, true, "has the report of the night", why)
	}
	return tea.Batch(cmds...)
}

// kept and nightUndone note whether the work of a job is in the person's folder.
func (s *shift) kept(p *pane) tea.Cmd {
	if i := s.jobOf(p); i >= 0 {
		s.n.Jobs[i].Kept = true
		s.a.save()
	}
	return nil
}

func (a *App) nightUndone(p *pane) {
	for _, m := range a.modes.begun {
		if s, ok := m.(*shift); ok {
			if i := s.jobOf(p); i >= 0 {
				s.n.Jobs[i].Kept = false
			}
		}
	}
}

// sentenceOf makes a sentence of what a tool said went wrong.
func sentenceOf(why string) string {
	why = strings.TrimSpace(why)
	if why == "" {
		return "It failed, and its tool didn't say why."
	}
	if r := []rune(why); len(r) > 200 {
		why = string(r[:199]) + "…"
	}
	if !strings.ContainsAny(why[len(why)-1:], ".!?") && !strings.HasSuffix(why, "…") {
		why += "."
	}
	return why
}
