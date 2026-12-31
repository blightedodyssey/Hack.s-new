package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// This file is the mode Broke: one agent with a small model and short answers,
// for a person with little usage left. It has four stages, by how much the
// agent's tool says is used. In the last one, NOBOT, nothing goes out to any
// agent (mute), and nobot.go shows the person what is left for them to do.
//
// The numbers are only those that the tools report (provider.Limits and Omarchy's
// record). One that nobody knows moves nothing, and neither does an old one.

func init() { plays[brokeKey] = func(a *App) play { return &broke{a: a} } }

const brokeKey = "broke"

// The stages.
const (
	pocket = iota
	counting
	lastCoin
	nobot
)

var (
	stageNames = []string{"Pocket money", "Counting coins", "Last coin", "NOBOT"}
	stageLines = []string{"pocket", "counting", "last", "nobot"} // in the pack
	coins      = []string{"●●●", "●●○", "●○○", "○○○"}
)

// stageOf is the stage for a number, by what the tile shows of it.
func stageOf(used float64) int {
	switch n := percent(used); {
	case used >= 1:
		return nobot
	case n >= almost:
		return lastCoin
	case n >= nearly:
		return counting
	}
	return pocket
}

// broke is that mode in this window. What has a capital letter is saved.
type broke struct {
	plainMode
	a *App

	Tile  string // the tag of the tile with the one agent
	Stage int
	Hand  int // the stage that the person chose. The numbers can only go further
	// Small is its small model, or "" for its own. Was is the model from before, and
	// Applied says that the tile has been changed.
	Small, Was string
	Bigger     string // the model that the person chose for as long as Broke is on
	Applied    bool
	Chose      bool   // the person was asked for the small model
	Job        string // the first line of the last message to it
	Undone     bool   // which did not come to an end
	Notes      []note // for the agents, from while they were on strike

	Auto   bool      // the numbers began the strike, and not the person
	Asked  bool      // the person knows that the bots are back
	Since  time.Time // when the strike began
	Base   string    // the folder then, as a commit, or "" without git
	NoGit  bool
	Before []worktree.Edit // of the folder, before the last keep or undo
	Quiet  bool            // no bubbles
	Said   int             // how many there were

	pending string // the tool has to start again: "new" or "keep"
	due     string // a box that waits until no other one is open
	told    string // the conversation and stage that its agent last heard of
	job     job
	fails   int    // in a row
	stuck   bool   // two of them, and the person has not decided yet
	same    bool   // the person said that they go on with the last job
	again   string // the message that needs a second Enter
	againAt time.Time

	finishing map[*pane]bool // who is at work in the strike, and whether they may end that
	log       bool           // the tile shows its log in place of the board
	began     time.Time      // for the sign, which flickers once
	edits     []worktree.Edit
	look      int  // the watch over the folder that counts
	watching  bool // one does
	busy      bool // a keep or an undo changes the folder
	bubble    string
	bubbleAt  time.Time
}

// note is a message that was not sent.
type note struct{ To, Text string }

// job is the last message to the agent.
type job struct {
	at      time.Time
	before  []provider.Window
	runs    bool
	awaited bool // the number after it
}

// The boxes that can wait for their turn.
const (
	dueModel  = "model"
	dueStuck  = "stuck"
	dueOther  = "other"
	dueReturn = "back"
	dueFresh  = "fresh"
)

func (m *broke) needsLead() bool { return false }
func (m *broke) pack() *modes.Pack {
	return modes.Find(brokeKey)
}

// tile is that of the one agent, or nil when it was closed for good.
func (m *broke) tile() *pane {
	all := m.a.everyone()
	if i := slices.IndexFunc(all, func(p *pane) bool { return p.tag() == m.Tile }); i >= 0 {
		return all[i]
	}
	return nil
}

func (m *broke) over() bool { return m.tile() == nil }

// reading is what the numbers of a tile say.
type reading struct {
	known   bool
	old     bool
	used    float64 // of the limit that is fullest
	name    string  // of that limit
	full    bool    // one is used up
	resets  time.Time
	refuses bool // its time is over, and the tool still says that it is used up
}

// startedAgain reports whether a limit has begun anew since its number was read.
func (p *pane) startedAgain(w provider.Window, now time.Time) bool {
	return !w.Resets.IsZero() && !now.Before(w.Resets) && p.limitsAt.Before(w.Resets)
}

func (p *pane) reading(now time.Time) reading {
	r := reading{known: len(p.limits) > 0}
	for _, w := range p.limits {
		used, resets := w.Used, w.Resets
		if p.startedAgain(w, now) {
			used, resets = 0, time.Time{}
		}
		if used >= 1 {
			// Of two that are used up, the one that lasts longer counts.
			if r.full && (r.resets.IsZero() || !resets.IsZero() && !resets.After(r.resets)) {
				continue
			}
			r.full, r.used, r.name, r.resets = true, used, w.Name, resets
			r.refuses = !resets.IsZero() && !now.Before(resets)
			continue
		}
		if !r.full && (r.name == "" || used > r.used) {
			r.used, r.name, r.resets = used, w.Name, resets
		}
	}
	r.old = r.known && r.used > 0 && p.oldLimits(now)
	return r
}

// usageOf is the number in words, the same ones everywhere.
func (a *App) usageOf(p *pane) string {
	now := a.clock()
	r := p.reading(now)
	if !r.known {
		return "usage unknown"
	}
	s := fmt.Sprintf("%s %d%% used", r.name, percent(r.used))
	switch {
	case r.old:
		return s + " (" + ago(p.limitsAt, now) + ")"
	case r.refuses:
		return s + ", waiting for the next number"
	case !r.resets.IsZero():
		return s + ", resets " + clockTime(r.resets, now)
	}
	return s
}

func (m *broke) title() string {
	p := m.tile()
	if p == nil {
		return ""
	}
	return coins[m.Stage] + " " + stageNames[m.Stage] + " · " + m.a.usageOf(p)
}

// bar is the same number and stage for the panel.
func (m *broke) bar(p *pane, state, why string) (string, string) {
	if p != m.tile() {
		return state, why
	}
	s := "Broke, " + stageNames[m.Stage] + ": " + m.a.usageOf(p)
	if why != "" {
		s += ". " + why
	}
	return state, s
}

// begin shows what Broke would do, for one yes.
func (m *broke) begin(from opening) tea.Cmd {
	p := m.a.pane()
	if lead := m.a.tileOf(crew.Lead); lead != nil {
		p = lead
	}
	if from.byLead && m.a.edit.Empty() {
		m.a.edit.Set(from.text)
		m.a.begins(nil)
	}
	return m.ask(p, from.reason)
}

// ask asks for the small model if nobody has chosen one, and then for the yes.
// The mode can be on already, with another agent.
func (m *broke) ask(p *pane, reason string) tea.Cmd {
	a := m.a
	if p.cli || p.Start == nil {
		a.flash("Broke needs an agent in the built-in view, because Border-line never types into a tool's own CLI.")
		return nil
	}
	if len(p.models) > 0 && !p.offers(a.cfg.Broke[p.Key]) {
		a.open(m.modelBox(p, func(string) tea.Cmd { return m.startBox(p, reason) }))
		return nil
	}
	return m.startBox(p, reason)
}

// modelBox asks once which model of a tool is the small one, from the tool's own
// list. The answer counts for later windows too.
func (m *broke) modelBox(p *pane, then func(model string) tea.Cmd) *dialog {
	a := m.a
	say := p.Name + " lists these models. Border-line doesn't know which one is small, so you say it once."
	if was := a.cfg.Broke[p.Key]; was != "" {
		say = p.Name + " doesn't list the small model " + textsafe.Line(was) + ". Choose another one."
	}
	d := &dialog{title: "Which small model should Broke use?", body: a.para(say), items: []choice{{label: "Leave its model as it is"}}, from: a.clock().Add(answer.Pause)}
	for _, x := range p.models {
		d.items = append(d.items, choice{label: textsafe.Line(orElse(x.Name, x.ID)), about: textsafe.Line(x.About), value: x.ID})
	}
	d.pick = func(c choice) tea.Cmd {
		m.Chose = true
		if c.value == "" {
			return then("")
		}
		small := map[string]string{}
		for k, v := range a.cfg.Broke {
			small[k] = v
		}
		small[p.Key] = c.value
		a.cfg.Broke = small
		key := p.Key
		return tea.Batch(then(c.value), a.forLater(func(x *config.Choices) {
			if x.Broke == nil {
				x.Broke = map[string]string{}
			}
			x.Broke[key] = c.value
		}))
	}
	return d
}

// needsModel reports whether the tool has started, and nobody has said yet which of
// its models is the small one.
func (m *broke) needsModel(p *pane) bool {
	return m.Applied && !m.Chose && p.state == ready && len(p.models) > 0 && !p.offers(m.a.cfg.Broke[p.Key])
}

// small is the model that the tile gets, or "" for its own.
func (m *broke) small(p *pane) string {
	s := m.a.cfg.Broke[p.Key]
	if len(p.models) > 0 && !p.offers(s) {
		return ""
	}
	return s
}

func (m *broke) startBox(p *pane, reason string) tea.Cmd {
	a := m.a
	var body []string
	if reason != "" {
		body = append(body, "The agent that leads says: "+reason, "")
	}
	where := "in a copy of its own"
	if p.tree == nil && p.state != asleep && p.state != waiting {
		where = "in your folder itself"
	}
	body = append(body, "Agent: "+p.Name+", "+where)
	model := m.small(p)
	switch {
	case model != "":
		body = append(body, "Model: "+textsafe.Line(model)+", which thinks little. Its model from before comes back when Broke is paused or ends.")
	case len(p.models) == 0 && !m.Chose:
		body = append(body, "Model: you choose the small one once "+p.Name+" has started, because only then it lists them.")
	default:
		body = append(body, "Model: its own, which thinks little")
	}
	body = append(body, "Now: "+a.usageOf(p))
	if !p.reading(a.clock()).known {
		body = append(body, p.Name+" has not said how much is used. Until it does, the stages don't move by themselves, and you choose them.")
	}
	var others []string
	for _, x := range a.panes {
		if x != p && x.atWork() {
			others = append(others, x.Name)
		}
	}
	if len(others) > 0 {
		body = append(body, "Still at work, and Broke doesn't stop it: "+and(others))
	}
	body = append(append(body, ""), m.pack().Rules...)
	items := []choice{{label: "Not now"},
		{label: "Start with a new conversation", about: "A long one goes along with every message, and costs more.", value: "new", read: true},
		{label: "Start and keep this conversation", value: "keep", read: true},
		{label: "Start with NOBOT", about: "No agent gets anything. You do the work.", value: "nobot", read: true}}
	if !p.talked() {
		items = append([]choice{items[0]}, choice{label: "Start", value: "keep", read: true}, items[3])
	}
	a.open(&dialog{title: "Turn on Broke?", body: a.para(body...), items: items, pick: func(c choice) tea.Cmd {
		if c.value == "" {
			return nil
		}
		return m.turnOn(p, c.value)
	}})
	return nil
}

// talked reports whether anything was said in the conversation of now.
func (p *pane) talked() bool {
	for _, e := range slices.Backward(p.log) {
		switch {
		case e.State == fromHere:
			return false
		case e.Kind == "you" && e.State != notGiven:
			return true
		}
	}
	return false
}

// turnOn begins the mode with this tile, or goes on with it.
func (m *broke) turnOn(p *pane, how string) tea.Cmd {
	a := m.a
	var cmds []tea.Cmd
	if m.Tile != "" && m.tile() != nil && m.tile() != p {
		cmds = append(cmds, m.restore())
	}
	m.Tile, m.Stage, m.Hand, m.Undone, m.Job = p.tag(), pocket, pocket, false, ""
	m.Chose, m.told, m.job, m.fails, m.stuck, m.due = m.Chose && len(p.models) > 0, "", job{}, 0, false, ""
	m.leave()
	m.pending = how
	a.setAll(false)
	if a.play() != play(m) {
		cmds = append(cmds, a.modeOn(brokeKey, m))
	}
	if i := slices.Index(a.panes, p); i >= 0 {
		a.setFocus(a.focused, i)
	}
	if how == "nobot" {
		m.pending, m.Hand = "", nobot
		cmds = append(cmds, m.strike(false))
	} else if r := p.reading(a.clock()); !r.known || r.old || stageOf(r.used) == pocket {
		m.speaks(p, pocket) // a later stage speaks for itself
	}
	a.save()
	return tea.Batch(cmds...)
}

// speaks puts a line of the pack into a tile and at the bottom.
func (m *broke) speaks(p *pane, stage int) {
	s := "Broke: " + stageNames[stage] + ". " + m.pack().Line(stageLines[stage], 0)
	p.say(s)
	m.a.flash(s)
}

// littleThinking has a tool think as little as it can be told to.
func littleThinking(p *pane) string {
	if p.Thinks == agents.NoLevel {
		return ""
	}
	return "low"
}

// apply gives the tile its small model, with a new start of the tool. Messages
// that wait go out after that.
func (m *broke) apply(p *pane) tea.Cmd {
	a, fresh := m.a, m.pending == "new"
	m.pending = ""
	if !m.Applied {
		m.Applied, m.Was = true, p.want
	}
	if m.Small = m.small(p); m.Small != "" {
		p.want, p.model, p.picked, p.choosing = m.Small, m.Small, "", time.Time{}
	}
	p.effort, m.told = littleThinking(p), ""
	a.save()
	switch {
	case fresh && p.state != waiting && p.state != held:
		wait := p.unwait()
		cmd := a.newConversation(p)
		p.queue(wait...)
		return cmd
	case p.sess == nil && p.state != starting:
		return nil // its next start does it
	}
	return a.again(p)
}

// restore gives the tile back what it had before. What the person has chosen
// meanwhile stays.
func (m *broke) restore() tea.Cmd {
	p := m.tile()
	m.pending = ""
	if p == nil || !m.Applied {
		return nil
	}
	m.Applied = false
	if p.want != "" && (p.want == m.Small || p.want == m.Bigger) {
		p.want, p.model = m.Was, m.Was
	}
	m.Bigger = ""
	p.effort = ""
	if m.told != "" && !m.a.isLead(p) { // the lead hears of it by itself
		p.parting = "From Border-line, not from the person: the mode Broke is off. Work as you did before it."
	}
	m.told = ""
	if p.cli || p.sess == nil && p.state != starting {
		return nil // its next start does it
	}
	m.a.unqueue(p)
	if p.unfinished() != "" {
		p.changing = true
		p.say("Its model from before comes back when it is done. " + m.a.leaderName() + " " + m.a.keyFor("restart") + " does that now, and stops it.")
		return nil
	}
	return m.a.again(p)
}

func (m *broke) rests() tea.Cmd {
	m.leave()
	m.due, m.again = "", ""
	return m.restore()
}

func (m *broke) wakes() tea.Cmd {
	m.a.setAll(false)
	if m.Stage == nobot {
		m.began = m.a.clock()
		m.mayFinish()
		return nil
	}
	m.pending = "keep"
	return nil
}

func (m *broke) ends() {
	p := m.tile()
	if p == nil {
		p = m.a.reader()
	}
	if len(m.Notes) > 0 {
		var all []string
		for _, n := range m.Notes {
			all = append(all, n.Text)
		}
		m.a.giveBack(p, strings.Join(all, "\n\n"), false)
	}
}

// step does what is due.
func (m *broke) step() tea.Cmd {
	a, p := m.a, m.tile()
	if p == nil {
		a.flash("Broke is over, because the tile of its agent was closed.")
		return nil
	}
	if m.Applied && p.effort == "" { // it came back with the session
		p.effort = littleThinking(p)
	}
	m.settled(p)
	cmds := []tea.Cmd{m.move(p)}
	if m.Stage == nobot {
		cmds = append(cmds, m.onStrike())
	} else if m.pending != "" && p.state != working && p.unfinished() == "" && !a.halfway() {
		cmds = append(cmds, m.apply(p))
	}
	if m.Stage != nobot && a.dialog == nil && m.needsModel(p) {
		m.due = dueModel
	}
	return tea.Batch(append(cmds, m.boxes(p))...)
}

// settled notes how a job has ended, and what it used once the tool says so.
func (m *broke) settled(p *pane) {
	if m.job.runs && p.state != working {
		m.job.runs, m.job.awaited = false, true
		switch {
		case p.over.why == notGot:
			m.job.awaited = false
		case p.over.failed || p.state == ended:
			m.Undone = true
			if m.fails++; m.fails >= 2 && !p.reading(m.a.clock()).full {
				m.stuck, m.due = true, dueStuck
			}
		case p.over.why == "": // it was stopped
			m.Undone = true
		default:
			m.Undone, m.fails = false, 0
		}
		m.a.save()
	}
	if !m.job.awaited || !p.limitsAt.After(m.job.at) || len(p.limits) == 0 {
		return
	}
	m.job.awaited = false
	var say []string
	for _, w := range p.limits {
		if i := slices.IndexFunc(m.job.before, func(x provider.Window) bool { return x.Name == w.Name }); i >= 0 {
			say = append(say, fmt.Sprintf("%s limit: %d%% before, %d%% after.", w.Name, percent(m.job.before[i].Used), percent(w.Used)))
		} else {
			say = append(say, fmt.Sprintf("%s limit: unknown before, %d%% after.", w.Name, percent(w.Used)))
		}
	}
	p.say(strings.Join(say, " ") + " Other programs on the same plan count too.")
}

// move goes to the stage that the numbers say.
func (m *broke) move(p *pane) tea.Cmd {
	r := p.reading(m.a.clock())
	if m.Stage == nobot {
		if m.Auto && !m.Asked && r.known && !r.full {
			m.Asked, m.due = true, dueReturn
			m.a.tell(p, true, "can work again", "Its limit has started again")
		}
		return nil
	}
	if !r.known || r.old {
		m.Stage = max(m.Stage, m.Hand)
		return nil
	}
	to := max(stageOf(r.used), m.Hand)
	if to == nobot && p.state == working {
		return nil // it can still get to its end
	}
	if to == m.Stage {
		return nil
	}
	if to == nobot {
		return m.strike(true)
	}
	m.Stage, m.again = to, ""
	m.speaks(p, to)
	m.a.save()
	return nil
}

// boxes opens the one that is due, once no other is open and nobody types.
func (m *broke) boxes(p *pane) tea.Cmd {
	a := m.a
	if m.due == "" || a.dialog != nil || a.leader || a.asking() != nil {
		return nil
	}
	due := m.due
	if due == dueFresh && (p.state != ready && p.state != asleep || m.pending != "" || a.unsettled()) {
		return nil
	}
	m.due = ""
	from := a.clock().Add(answer.Pause) // nobody asked for this box
	switch due {
	case dueModel:
		d := m.modelBox(p, func(model string) tea.Cmd {
			if model != "" && m.Applied && m.tile() == p {
				m.pending = "keep"
				return nil
			}
			return a.next(p) // what waited for this answer
		})
		d.cancel = func() tea.Cmd { m.Chose = true; return a.next(p) }
		a.open(d)
	case dueFresh:
		return a.fresh(p)
	case dueStuck:
		a.open(&dialog{title: "It failed twice. What now?", from: from,
			body: a.para(p.Name + " with its small model has failed twice in a row. A third try of the same would only use more."),
			items: []choice{{label: "Leave it for now"},
				{label: "Use a bigger model", about: "It can do more, and uses much more of your plan.", value: "bigger"},
				{label: "Try once more with this one", value: "again"}},
			pick: func(c choice) tea.Cmd {
				switch c.value {
				case "bigger":
					m.biggerModel(p)
				case "again":
					m.stuck, m.fails = false, 1
				}
				return nil
			}})
	case dueOther:
		q, ok := m.other(p)
		if !ok {
			return nil
		}
		a.open(&dialog{title: p.Name + " is used up. Go on with " + q.Name + "?", from: from,
			body:  a.para(p.Name+": "+a.usageOf(p), q.Name+": "+a.usageOf(q), "", "Until you choose, no agent gets anything."),
			items: []choice{{label: "Stay in NOBOT", about: "No agent gets anything. You do the work."}, {label: "Go on with " + q.Name, value: "other"}},
			pick: func(c choice) tea.Cmd {
				if c.value == "" {
					return nil
				}
				return m.ask(q, "")
			}})
	case dueReturn:
		a.open(&dialog{title: m.pack().Line("back", 0), from: from,
			body: a.para(p.Name+": "+a.usageOf(p), "", "Nothing starts by itself. What waited between the agents goes on when you go back or leave."),
			items: []choice{{label: "Stay in NOBOT"}, {label: "Go back to Pocket money", value: "work"},
				{label: "Leave Broke", about: "The agent gets its model from before.", value: "leave"}},
			pick: func(c choice) tea.Cmd {
				switch c.value {
				case "work":
					return m.work()
				case "leave":
					return a.endMode(brokeKey)
				}
				m.Auto, m.Hand = false, nobot
				a.save()
				return nil
			}})
	}
	return nil
}

// other is another agent of this window that has something left, by a number that
// is not old.
func (m *broke) other(p *pane) (*pane, bool) {
	for _, q := range m.a.panes {
		if q == p || q.Key == p.Key || q.cli || q.Start == nil || !q.usable() {
			continue
		}
		if r := q.reading(m.a.clock()); r.known && !r.old && !r.full {
			return q, true
		}
	}
	return nil, false
}

// biggerModel asks which one, for as long as Broke is on.
func (m *broke) biggerModel(p *pane) {
	a := m.a
	d := &dialog{title: "Which model for " + p.Name + "?", body: a.para("This is for Broke only. A bigger model uses more of your plan."), items: []choice{{label: "Leave it as it is"}}}
	for _, x := range p.models {
		if x.ID != p.want {
			d.items = append(d.items, choice{label: textsafe.Line(orElse(x.Name, x.ID)), about: textsafe.Line(x.About), value: x.ID})
		}
	}
	d.pick = func(c choice) tea.Cmd {
		if c.value == "" || p.sess == nil || m.tile() != p {
			return nil
		}
		s := p.sess
		p.wanted, p.had = p.want, p.model
		p.want, p.model, p.choosing, m.Bigger = c.value, c.value, a.clock(), c.value
		m.stuck, m.fails = false, 0
		return refusal(p, noModel, func() error { return s.SetModel(c.value) })
	}
	a.open(d)
}

func (m *broke) items() []choice {
	a, p := m.a, m.tile()
	var out []choice
	if m.Stage == nobot {
		out = append(out, choice{label: "Go back to Pocket money", about: "The agent works again. Now: " + a.usageOf(p), value: "work"})
		if m.log {
			out = append(out, choice{label: "Show the strike", value: "log"})
		} else {
			out = append(out, choice{label: "Show the conversation", about: "What " + p.Name + " said before the strike.", value: "log"})
		}
		if m.Quiet {
			out = append(out, choice{label: "Let the creatures talk", value: "quiet"})
		} else {
			out = append(out, choice{label: "No more bubbles", about: "The creatures stay, and say nothing.", value: "quiet"})
		}
	} else {
		for i := m.Stage + 1; i <= nobot; i++ {
			about := []string{"", "Its agent asks before a big job.", "Each message needs a second Enter.", "No agent gets anything. You do the work."}[i]
			out = append(out, choice{label: "Go to " + stageNames[i], about: about, value: fmt.Sprint("stage ", i)})
		}
		if m.Hand > pocket {
			out = append(out, choice{label: "Go by the numbers again", about: "Now: " + a.usageOf(p), value: "stage 0"})
		}
		if q := a.pane(); q != p && !q.cli && q.Start != nil && !a.leads() {
			out = append(out, choice{label: "Work with " + q.Name + " instead", value: "tile"})
		}
	}
	if len(m.Notes) > 0 {
		out = append(out, choice{label: "Take back a note", about: canvas.Truncate(textsafe.Line(m.Notes[0].Text), 60), value: "note"})
	}
	return out
}

func (m *broke) picked(value string) tea.Cmd {
	a, p := m.a, m.tile()
	if p == nil {
		return nil
	}
	switch value {
	case "work":
		return m.work()
	case "log":
		m.log = !m.log
	case "quiet":
		m.Quiet, m.bubble = !m.Quiet, ""
	case "tile":
		return m.ask(a.pane(), "")
	case "note":
		if !a.edit.Empty() {
			a.flash("Empty the prompt first. The note takes its place.")
			return nil
		}
		a.edit.Set(m.Notes[0].Text)
		a.begins(nil)
		m.Notes = m.Notes[1:]
	default:
		var to int
		if _, err := fmt.Sscanf(value, "stage %d", &to); err != nil || to < pocket || to > nobot {
			return nil
		}
		if to == nobot {
			return m.askStrike()
		}
		m.Hand, m.Stage = to, to // and move goes on from there
		if r := p.reading(a.clock()); r.known && !r.old {
			m.Stage = min(max(to, stageOf(r.used)), lastCoin)
		}
		m.speaks(p, m.Stage)
	}
	a.save()
	return nil
}

// mute is the one place that decides whether an agent gets anything.
func (m *broke) mute(p *pane) bool {
	if p == nil { // the tile of a task that has none yet
		return m.Stage == nobot
	}
	if p.cli {
		return false // that is between the person and the tool
	}
	if m.Stage == nobot {
		return true
	}
	// At a used up limit the strike begins in a moment, and what waits becomes notes.
	r := p.reading(m.a.clock())
	return p == m.tile() && (m.pending != "" || m.needsModel(p) || r.full && !r.old)
}

// refuses keeps the person's message when it is not for now.
func (m *broke) refuses(p *pane, action string) string {
	a := m.a
	switch action {
	case startThreads, messageThread:
		return "The mode Broke is on: one agent does the work, so do it yourself. The person can end the mode."
	case "all":
		return "Broke works with one agent, so there is nobody else to write to."
	case "send":
	default:
		return ""
	}
	text := strings.TrimSpace(a.edit.String())
	switch {
	case p.cli:
		return ""
	case m.Stage == nobot:
		if text != "" {
			m.keepNote(p, text)
			a.edit.Remember(text)
			a.edit.Clear()
			a.save()
		}
		return m.pack().Line("kept-note", 0)
	case p != m.tile():
		return "Broke works with one agent, " + m.tile().Name + ". " + a.leaderName() + " " + a.keyFor("modes") + " can change that."
	case text == "":
		return ""
	case m.stuck:
		m.due = dueStuck
		return "It failed twice. Decide about that first."
	case !a.all && !m.same && p.gift == nil && p.state == ready && p.files == 0 && p.talked():
		m.jobBox(p, text)
		return "Is this a new job?"
	case m.Stage == lastCoin && (m.again != text || a.clock().Sub(m.againAt) < answer.Pause):
		if m.again != text {
			m.again, m.againAt = text, a.clock()
		}
		return "This may be the last one. Press Enter again to send it."
	}
	return ""
}

// jobBox offers a new conversation, because a long one costs more with every
// message.
func (m *broke) jobBox(p *pane, text string) {
	a := m.a
	body := []string{"A long conversation goes along with every message, and costs more. The earlier one stays in " + p.Name + "'s own history."}
	if m.Stage == lastCoin {
		body = append(body, "", "This may be the last message that it can answer.")
	}
	gives := func() tea.Cmd {
		a.edit.Remember(text)
		a.edit.Clear()
		m.same = true
		return a.give(p, message{shown: text, text: text})
	}
	a.open(&dialog{title: "Is this a new job?", body: a.para(body...),
		items: []choice{{label: "Not yet", about: "The message stays in the prompt."},
			{label: "New job, new conversation", value: "new"},
			{label: "It belongs to the last one", about: "Keeps this conversation.", value: "same"}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			if m.mute(p) || strings.TrimSpace(a.edit.String()) != text {
				a.flash(meanwhile)
				return nil
			}
			if c.value == "same" {
				return gives()
			}
			if a.inTheWay(p) {
				return nil
			}
			cmd := a.newConversation(p)
			return tea.Batch(cmd, gives())
		}})
}

// kept ends a job: its work is in the person's folder.
func (m *broke) kept(p *pane) tea.Cmd {
	if p == m.tile() {
		m.same = false
	}
	return nil
}

// sends tells the agent the rules of the stage, once in each conversation.
func (m *broke) sends(p *pane) string {
	if p != m.tile() {
		return ""
	}
	m.job = job{at: m.a.clock(), before: slices.Clone(p.limits), runs: true}
	m.again = ""
	for _, e := range slices.Backward(p.log) {
		if e.Kind == "you" {
			m.Job, _, _ = strings.Cut(e.Text, "\n")
			break
		}
	}
	talks := 0
	for _, e := range p.log {
		if e.State == fromHere {
			talks++
		}
	}
	talk := fmt.Sprint(talks)
	now := talk + " " + stageLines[m.Stage]
	if m.told == now {
		return ""
	}
	var say []string
	if before, _, _ := strings.Cut(m.told, " "); before != talk && !m.a.isLead(p) {
		say = append(say, m.pack().Helper) // the lead has it from briefing
	}
	m.told = now
	return strings.TrimSpace(strings.Join(append(say, m.pack().Skill(stageLines[m.Stage])), "\n\n"))
}

// notSent has the agent hear the rules again, because a message with them did not
// reach it.
func (m *broke) notSent(p *pane) {
	if p == m.tile() {
		m.told, m.job = "", job{}
	}
}

// offerBroke says once that there is such a mode, when a limit is nearly used up.
// It never turns it on.
func (a *App) offerBroke() {
	if !a.hasModes() || plays[brokeKey] == nil || a.modes.begun[brokeKey] != nil {
		return
	}
	for _, p := range a.panes {
		if p.cli || p.Start == nil || len(p.limits) == 0 || a.modes.offered[p.Key] {
			continue
		}
		if r := p.reading(a.clock()); r.old || percent(r.used) < nearly {
			continue
		}
		if a.modes.offered == nil {
			a.modes.offered = map[string]bool{}
		}
		a.modes.offered[p.Key] = true
		p.say("Little is left of a limit. The mode Broke gets more out of it: " + a.leaderName() + " " + a.keyFor("modes") + ".")
	}
}

func (m *broke) state() any { return m }

var okCommit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})?$`)

func (m *broke) load(b json.RawMessage) error {
	if err := json.Unmarshal(b, m); err != nil {
		return err
	}
	if m.Stage < pocket || m.Stage > nobot || m.Hand < pocket || m.Hand > nobot || m.Said < 0 || !okCommit.MatchString(m.Base) {
		return errors.New("its file has values that can't be")
	}
	if m.tile() == nil {
		return errors.New("the tile of its agent is not there")
	}
	return nil
}
