package ui

import (
	"encoding/json"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/feed"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/pick"
	"github.com/blightedodyssey/hack.s/internal/showdown"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/theme"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// This file is a Showdown: two agents get the same job, each in a copy of its
// own, and the person picks the winner. internal/showdown is the referee, and
// the pack in internal/modes says how it looks and sounds. The fighters are
// ordinary tiles with their copies, questions and keep. Only the referee's
// rules are added: both get the same words and nothing else from the person
// while the fight is on, a result stays hidden until both are done, and only
// the winner's work can go through the keep.
//
// The mode itself is turned on, paused and ended in modes.go. A paused fight
// still keeps its secrets: what is hidden stays hidden, and a fighter gets no
// other words.

func init() { plays["showdown"] = func(a *App) play { return &duel{a: a} } }

// title is the name of the mode in its boxes.
const title = "Showdown"

// duel is the Showdown of this window.
type duel struct {
	plainMode
	a       *App
	from    opening
	fight   *showdown.Fight // nil while it is being set up
	typing  string          // what the prompt takes now: duelJob or duelSentence
	job     string
	corners []fighter // the left one, then the right one
	// paused is a fight that came back with the session. Nobody gets words
	// before the person says to go on.
	paused bool
	due    string       // a box that waits until no other one is open
	asked  [2]time.Time // since when each waits for the person's answer
	stats  [2]showdown.Stats
	seen   showdown.Stage // where the referee last found the fight
}

// What the prompt takes for a Showdown.
const (
	duelJob      = "job"
	duelSentence = "sentence"
)

// fighter is an agent and model that can fight.
type fighter struct {
	agent agents.Agent
	model string // "" for the tool's own default
	label string
}

var sides = []showdown.Side{showdown.Left, showdown.Right}

// duelRefuses says why an action is not for a fighter now, or "". The fight has to
// stay fair: neither one sees the other's work, a result stays hidden until both are
// done, both have the same start, and only the winner's work goes into the folder.
func (a *App) duelRefuses(p *pane, action string) string {
	s, ok := a.sideOf(p)
	if !ok {
		return ""
	}
	f := a.duel.fight
	switch action {
	case "handoff", "new", "fresh", "view", "model":
	case "keep":
		if f.Stage == showdown.Keeping && s == f.Winner {
			return ""
		}
	case "undo":
		if f.Stage == showdown.Keeping {
			return ""
		}
	case "copy":
		if !f.Hidden(s) {
			return ""
		}
	default:
		return ""
	}
	return p.Name + " is in the Showdown, so that has to wait until the Showdown is over."
}

// The boxes that can wait for their turn.
const (
	dueResult = "result"
	dueBack   = "back"
)

// on reports whether a fight is set up and not over.
func (d *duel) on() bool { return d != nil && d.fight != nil && d.fight.Stage != showdown.Over }

// begin asks for the job, unless there is one already, and then for the fighters.
func (d *duel) begin(from opening) tea.Cmd {
	a := d.a
	if len(a.panes) > maxTiles-2 {
		a.flash("A Showdown needs room for two more tiles. Close one first.")
		return nil
	}
	a.duel, d.from, d.job = d, from, from.text
	if d.job != "" {
		if !from.byLead {
			a.edit.Remember(a.edit.String())
			a.edit.Clear()
		}
		a.pickFighter()
		return nil
	}
	d.typing = duelJob
	a.setAll(false) // which takes the keyboard from a tool's own CLI now
	a.flash("Type the job for both fighters, then press Enter. Esc takes it back.")
	return nil
}

func (d *duel) needsLead() bool { return false }
func (d *duel) step() tea.Cmd   { return d.a.referee() }
func (d *duel) over() bool      { return d.a.duel != d || !d.on() }
func (d *duel) state() any      { return d.fight }

// load takes up a fight that the session had. Who worked when the window closed
// goes on once the person says so.
func (d *duel) load(b json.RawMessage) error {
	var f showdown.Fight
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}
	if err := f.Check(); err != nil {
		return err
	}
	f.Hold(d.a.sess.Updated)
	d.fight, d.paused, d.due, d.seen = &f, true, dueBack, f.Stage
	d.a.duel = d
	for _, p := range d.a.everyone() {
		if _, ok := d.a.sideOf(p); ok {
			p.fighter = true
		}
	}
	return nil
}

func (d *duel) items() []choice {
	switch {
	case d.paused || d.fight.Stage == showdown.Fighting:
		return []choice{{label: "Show the fight", value: "show"}}
	case d.fight.Stage == showdown.Judging:
		return []choice{{label: "See both results and pick", value: "show"}}
	}
	return []choice{{label: "Put the winner's work into your folder", value: "show"}, {label: backToPick, value: "back"}}
}

const backToPick = "Back to the pick"

func (d *duel) picked(value string) tea.Cmd {
	if value == "back" {
		return d.a.pickAgain()
	}
	return d.a.duelBox()
}

// pickAgain takes the pick back, as long as nothing of the winner is on its way into
// the folder.
func (a *App) pickAgain() tea.Cmd {
	if !a.duel.on() || a.moving() {
		return nil
	}
	a.duel.fight.Back()
	a.save()
	return a.duelBox()
}

// nothingWon are the choices for a winner that has nothing for the folder.
func (a *App) nothingWon(p *pane) ([]choice, func(choice) tea.Cmd) {
	d := a.duel
	return []choice{{label: "Not now"}, {label: backToPick, value: "back"}, {label: "End the Showdown", value: "end"}}, func(c choice) tea.Cmd {
		switch {
		case a.duel != d || c.value == "":
			return nil
		case c.value == "back":
			return a.pickAgain()
		}
		return d.kept(p)
	}
}

// rests stops the fighters that work. They go on later with what they had begun.
func (d *duel) rests() tea.Cmd {
	if !d.on() {
		return nil
	}
	a := d.a
	var cmds []tea.Cmd
	for _, s := range sides {
		if p := a.fighterOf(s); p != nil && d.fight.Fighters[s].State == showdown.Working {
			d.answered(s)
			p.unwait() // the words that did not go out yet
			if p.state == working {
				cmds = append(cmds, a.interrupt(p))
			}
		}
	}
	if d.typing == duelSentence { // it is for both, so it must not go to one now
		a.edit.Remember(a.edit.String())
		a.edit.Clear()
	}
	d.fight.Hold(a.clock())
	d.paused, d.typing = true, ""
	return tea.Batch(cmds...)
}

func (d *duel) wakes() tea.Cmd {
	d.paused, d.due = false, ""
	if d.fight.Stage == showdown.Judging {
		d.due = dueResult
	}
	return nil
}

func (d *duel) ends() {
	if d.a.duel == d {
		d.a.duel = nil
	}
}

func (d *duel) creature(p *pane) (modes.Drawing, string) {
	s, ok := d.a.sideOf(p)
	if !ok {
		return nil, ""
	}
	return d.pack().Drawing(s.String(), "small"), d.a.corner(p)
}

// pack is that of the mode, also while it is not on yet.
func (d *duel) pack() *modes.Pack { return modes.Find("showdown") }

// answered ends the time that a fighter waited for the person. It is not part of
// how long it took.
func (d *duel) answered(s showdown.Side) {
	if !d.asked[s].IsZero() {
		d.fight.Asked(s, d.a.clock().Sub(d.asked[s]))
		d.asked[s] = time.Time{}
	}
}

// typed takes what the prompt had for the Showdown.
func (a *App) typed(text string) tea.Cmd {
	d := a.duel
	if text == "" {
		return nil
	}
	a.edit.Remember(text)
	a.edit.Clear()
	defer a.setAll(false) // the tile has the keyboard again
	switch d.typing {
	case duelJob:
		d.typing, d.job, d.corners = "", textsafe.Clean(text), nil
		a.pickFighter()
	case duelSentence:
		d.typing = ""
		if err := d.fight.Pick(showdown.Rematch, textsafe.Clean(text)); err != nil {
			a.flash(err.Error())
			return nil
		}
		a.save()
		a.vs()
		return a.referee()
	}
	return nil
}

// dropTyping ends what the prompt took for the Showdown. A fight that was not
// set up yet is gone with it.
func (a *App) dropTyping() {
	if a.duel == nil {
		return
	}
	if a.duel.typing == duelSentence {
		a.duel.due = dueResult
	}
	a.duel.typing = ""
	if a.duel.fight == nil {
		a.duel = nil
	}
	a.setAll(false)
	a.flash("No Showdown for now.")
}

// fighters are the agents and models that can fight: every tool with a
// built-in view, with the model of the settings or its own default, and the
// models that an open tile of it has named. A tool's own CLI can't get the
// job from Border-line, so it can't fight.
func (a *App) fighters() []fighter {
	var out []fighter
	all := slices.Clone(a.opt.Agents)
	for _, ag := range a.opt.Helpers {
		if !slices.ContainsFunc(all, func(x agents.Agent) bool { return x.Key == ag.Key }) {
			all = append(all, ag)
		}
	}
	for _, ag := range all {
		if ag.Start == nil {
			continue
		}
		named := a.set(ag).Name
		def := a.cfg.Tools[ag.Key].Model
		out = append(out, fighter{agent: ag, model: def, label: named + ", " + orElse(def, "its own default model")})
		seen := map[string]bool{def: true}
		for _, p := range a.everyone() {
			if p.Key != ag.Key {
				continue
			}
			for _, m := range p.models {
				if !seen[m.ID] && m.ID != "" {
					seen[m.ID] = true
					out = append(out, fighter{agent: ag, model: m.ID, label: named + ", " + textsafe.Line(orElse(m.Name, m.ID))})
				}
			}
		}
	}
	return out
}

func orElse(s, or string) string {
	if strings.TrimSpace(s) == "" {
		return or
	}
	return s
}

// suggested are the two fighters that the referee would put up: by default
// two different tools, from different companies where it can. It never picks
// the winner.
func (a *App) suggested(list []fighter) (left, right int) {
	have := map[string]pick.Plan{}
	for _, f := range list {
		have[f.agent.Key] = pick.Plan{}
	}
	left, right = 0, min(1, len(list)-1)
	r, ok := pick.Choose(pick.Task{Kind: pick.LargeChange, Size: pick.Medium}, have)
	if !ok {
		return left, right
	}
	first := func(key string) int {
		return slices.IndexFunc(list, func(f fighter) bool { return f.agent.Key == key })
	}
	if i := first(r.Best.Agent); i >= 0 {
		left = i
	}
	right = slices.IndexFunc(list, func(f fighter) bool { return f.agent.Key != list[left].agent.Key })
	if i := first(r.Other.Agent); i >= 0 && i != left {
		right = i
	}
	if right < 0 {
		right = left // there is only one tool: it fights itself
	}
	return left, right
}

// pickFighter asks for the next fighter.
func (a *App) pickFighter() {
	d := a.duel
	list := a.fighters()
	if len(list) == 0 {
		a.duel = nil
		a.flash("No tool here has a built-in view, so none can fight.")
		return
	}
	side := showdown.Side(len(d.corners))
	left, right := a.suggested(list)
	sel := []int{left, right}[side]
	byLead := false
	if len(d.from.agents) > int(side) {
		if i := slices.IndexFunc(list, func(f fighter) bool { return f.agent.Key == d.from.agents[side] }); i >= 0 {
			sel, byLead = i, true
		}
	}
	box := &dialog{title: title + ": who fights on the " + side.String() + "?"}
	if d.from.byLead {
		box.from = a.clock().Add(answer.Pause)
	}
	for i, f := range list {
		c := choice{label: f.label, value: fmt.Sprint(i)}
		if i == sel {
			c.about = "Suggested, because it is another tool than the other fighter."
			if side == showdown.Left {
				c.about = "Suggested for this kind of work."
			}
			if byLead {
				c.about = "Suggested by the agent that leads."
			}
		}
		if i == sel {
			box.items = slices.Insert(box.items, 0, c) // the first one is marked, also after a key that came too early
			continue
		}
		box.items = append(box.items, c)
	}
	say := []string{"The job: " + d.job}
	if d.from.reason != "" {
		say = append(say, "", "The agent that leads says: "+d.from.reason)
	}
	box.body = a.para(say...)
	box.pick = func(c choice) tea.Cmd {
		var i int
		if _, err := fmt.Sscan(c.value, &i); err != nil || a.duel != d {
			return nil
		}
		d.corners = append(d.corners, list[i])
		if len(d.corners) < 2 {
			a.pickFighter()
			return nil
		}
		return a.startBox()
	}
	box.cancel = func() tea.Cmd {
		a.duel = nil
		a.flash("No Showdown for now.")
		return nil
	}
	a.open(box)
}

// startBox shows the job and both fighters, and starts both with one yes.
// Each fighter needs a copy, so it looks first whether the project has git.
func (a *App) startBox() tea.Cmd {
	d := a.duel
	box := &dialog{title: "Start the " + title + "?", body: a.para("Looking at your folder…"), late: true}
	box.cancel = func() tea.Cmd {
		if a.duel == d && d.fight == nil {
			a.duel = nil
		}
		return nil
	}
	a.open(box)
	dir := a.dir
	return a.errands.do(func() tea.Msg {
		_, err := worktree.Root(dir)
		return duelReadyMsg{box, err}
	})
}

type duelReadyMsg struct {
	d   *dialog
	err error
}

func (a *App) onDuelReady(m duelReadyMsg) {
	d := a.duel
	if d == nil || d.fight != nil || len(d.corners) < 2 {
		return
	}
	if m.err != nil {
		a.duel = nil
		a.found(m.d, dialog{body: a.para("A Showdown needs a git project, because each fighter works in a copy of its own: " + sentence(m.err))})
		return
	}
	l, r := d.corners[0], d.corners[1]
	how := "They take turns: the right one starts when the left one is done. With together = true under [showdown] in the settings, both work at once."
	if a.cfg.Showdown.Together {
		how = "Both work at once. With together = false under [showdown] in the settings, they take turns."
	}
	body := []string{
		"The job, word for word for both:", d.job, "",
		"Left: " + l.label,
		"Right: " + r.label, "",
		"This uses about double the usage, because both do the whole job.",
		how, "",
	}
	body = append(body, d.pack().Rules...)
	a.found(m.d, dialog{
		body:  a.para(body...),
		items: []choice{{label: "Not now"}, {label: "Start both", about: "Each gets a copy of your folder as it is now, and the job.", value: "yes", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" || a.duel != d || len(a.panes) > maxTiles-2 {
				if a.duel == d {
					a.duel = nil
				}
				return nil
			}
			return a.beginFight()
		},
	})
	m.d.cancel = func() tea.Cmd {
		if a.duel == d && d.fight == nil {
			a.duel = nil
		}
		return nil
	}
}

// beginFight opens a tile for each fighter, with a copy of its own, and the
// referee gives the job to the one whose turn it is.
func (a *App) beginFight() tea.Cmd {
	d := a.duel
	var tiles [2]*pane
	var ones [2]showdown.Fighter
	for i, f := range d.corners {
		p := a.newPane(f.agent, 0)
		p.cli, p.fighter = false, true
		p.want, p.model = f.model, f.model
		a.insert(p, len(a.panes), 1)
		a.dress(p)
		p.dir, p.state, p.requested = a.dir, waiting, true
		tiles[i] = p
		ones[i] = showdown.Fighter{Agent: p.Key, Number: p.number, Model: f.model}
	}
	d.fight = showdown.New(d.job, a.cfg.Showdown.Together, ones[0], ones[1])
	d.corners = nil
	on := a.modeOn("showdown", d)
	a.vs()
	a.save()
	// Planned together, both begin from the same state of the folder.
	return tea.Batch(on, a.planCopies(tiles[:]...))
}

// fighterOf is the tile of a side, or nil.
func (a *App) fighterOf(s showdown.Side) *pane {
	if !a.duel.on() {
		return nil
	}
	x := a.duel.fight.Fighters[s]
	for _, p := range a.everyone() {
		if p.Key == x.Agent && p.number == x.Number {
			return p
		}
	}
	return nil
}

// sideOf is the side of a tile that fights.
func (a *App) sideOf(p *pane) (showdown.Side, bool) {
	if !a.duel.on() {
		return 0, false
	}
	for _, s := range sides {
		if x := a.duel.fight.Fighters[s]; p.Key == x.Agent && p.number == x.Number {
			return s, true
		}
	}
	return 0, false
}

// holdsWords reports whether a tile only takes the Showdown's words now. The
// person's answers to its questions still go to it.
func (a *App) holdsWords(p *pane) bool {
	_, ok := a.sideOf(p)
	return ok && (a.duel.fight.Stage == showdown.Fighting || a.duel.fight.Stage == showdown.Judging)
}

const onlyItsWords = " is in the Showdown, so it gets only the same words as the other one. Pick a winner first, or a rematch with one more sentence."

// referee does what is due in the fight after every message: it notes what
// happened to the fighters, gives the words to one whose turn has come, and
// opens the box that waits.
func (a *App) referee() tea.Cmd {
	d := a.duel
	if !d.on() {
		return nil
	}
	f, now := d.fight, a.clock()
	before := d.seen
	var cmds []tea.Cmd
	if f.Stage == showdown.Fighting {
		for _, s := range sides {
			x, p := f.Fighters[s], a.fighterOf(s)
			if x.State == showdown.Working && p != nil {
				if len(p.asks) == 0 {
					d.answered(s)
				} else if d.asked[s].IsZero() {
					d.asked[s] = now
				}
			}
			switch {
			case d.paused:
			case x.State.Over():
			case p == nil || !slices.Contains(a.panes, p):
				f.Gone(s, "Its tile was closed.", now)
			case x.State != showdown.Working:
			case p.state == missing || p.state == signedOut || p.state == held || p.state == ended:
				p.unwait()
				f.End(s, showdown.Failed, "", textsafe.Line(orElse(p.why, p.about())), now)
			case p.state == ready && len(p.waits()) == 0 && p.sess != nil && !p.busy() && !p.halting:
				f.End(s, showdown.Stopped, "", "The job did not get to it.", now)
			}
		}
		if !d.paused && !d.halting() {
			for _, s := range f.Start(now) {
				p, w := a.fighterOf(s), f.Words()
				if f.Fighters[s].Held && p.got(w) {
					w = goOn
				}
				cmds = append(cmds, a.give(p, message{shown: w, text: w}))
				if p.state == ended || p.state == missing {
					cmds = append(cmds, a.wakeUp(p)) // it ended before its turn came
				}
			}
		}
	}
	if f.Stage == showdown.Judging && before != showdown.Judging {
		d.due = dueResult
		for _, s := range sides {
			if p := a.fighterOf(s); p != nil {
				a.tell(p, true, "needs you", "Pick the winner of the Showdown")
			}
		}
	}
	if f.Stage != before {
		d.seen = f.Stage
		a.save()
	}
	// Not over what the person types. The last line says that a pick is due.
	if d.due != "" && a.dialog == nil && d.typing == "" && a.edit.Empty() && !a.leader && a.asking() == nil && !a.inCLI() {
		cmds = append(cmds, a.duelBox())
	}
	return tea.Batch(cmds...)
}

// inCLI reports whether the person was just typing in a tool's own CLI. A box that
// opens then would take the keys.
func (a *App) inCLI() bool {
	p := a.pane()
	return p.cli && a.focused && !p.lastKey.IsZero() && time.Since(p.lastKey) < 5*time.Second
}

// goOn is what one gets that had begun with its words when it was held.
const goOn = "Go on where you were stopped."

// got reports whether the tool has these words already, as the last job.
func (p *pane) got(words string) bool {
	return slices.ContainsFunc(p.log, func(e *entry) bool { return e.Kind == "you" && e.Text == words })
}

// halting reports whether a turn that the pause has stopped still ends. New words
// would be taken back with it.
func (d *duel) halting() bool {
	return slices.ContainsFunc(sides, func(s showdown.Side) bool {
		p := d.a.fighterOf(s)
		return p != nil && d.fight.Fighters[s].State == showdown.Waiting && p.state == working
	})
}

// fought notes how a fighter's turn ended, and the last test that it ran.
func (a *App) fought(p *pane, how showdown.State, why string) {
	s, ok := a.sideOf(p)
	if !ok {
		return
	}
	f := a.duel.fight
	if f.Fighters[s].State != showdown.Working {
		return
	}
	a.duel.answered(s)
	for _, e := range slices.Backward(p.log) {
		if e.Kind == "you" && e.Text == f.Words() {
			break
		}
		if e.Kind == "tool" && e.State != "running" && showdown.IsTest(e.Text) {
			f.Tested(s, textsafe.Line(e.Text), e.State == "ok")
			break
		}
	}
	said := ""
	if how == showdown.Done {
		said = p.lastWords()
	}
	f.End(s, how, said, why, a.clock())
}

// turnOver is fought for the end of a turn.
func (a *App) turnOver(p *pane, interrupted bool, err string) {
	switch {
	case interrupted:
		a.fought(p, showdown.Stopped, "You stopped it.")
	case err != "":
		a.fought(p, showdown.Failed, textsafe.Line(err))
	default:
		a.fought(p, showdown.Done, "")
	}
}

// duelBox opens the box for where the fight is.
func (a *App) duelBox() tea.Cmd {
	d := a.duel
	d.due = ""
	switch f := d.fight; {
	case d.paused:
		a.backBox()
	case f.Stage == showdown.Fighting:
		a.vs()
	case f.Stage == showdown.Judging:
		return a.resultBox()
	case f.Stage == showdown.Keeping:
		if p := a.fighterOf(f.Winner); p != nil && p.tree != nil {
			return a.keep(p)
		}
		a.flash("The copy of the winner is gone. Pick again.")
		return a.pickAgain()
	}
	return nil
}

// backBox is what a fight that came back with the session asks first.
func (a *App) backBox() {
	d := a.duel
	f := d.fight
	var body []string
	for _, s := range sides {
		body = append(body, a.nameOf(s)+": "+a.stateOf(s))
	}
	items := []choice{{label: "Not now", about: a.leaderName() + " " + a.keyFor("modes") + " brings this back."}}
	switch {
	case f.Waits():
		items = append(items, choice{label: "Go on", about: "One that was cut off goes on where it was. One whose turn has come gets the same job.", value: "on"})
	default:
		items = append(items, choice{label: "Go on to the result", value: "on"})
	}
	a.open(&dialog{
		title: "The " + title + " came back",
		body:  a.para(body...),
		items: items,
		from:  a.clock().Add(answer.Pause),
		pick: func(c choice) tea.Cmd {
			if c.value == "" || a.duel != d {
				return nil
			}
			return d.wakes()
		},
	})
}

// nameOf is the name of a fighter's tile, as the person sees it.
func (a *App) nameOf(s showdown.Side) string {
	if p := a.fighterOf(s); p != nil {
		return p.Name
	}
	x := a.duel.fight.Fighters[s]
	if ag, ok := a.knows(x.Agent); ok {
		return ag.Name
	}
	return textsafe.Line(x.Agent)
}

// stateOf says where a fighter is, in a few words. The same words are in its
// tile, in the boxes and in the bar.
func (a *App) stateOf(s showdown.Side) string {
	f := a.duel.fight
	x := f.Fighters[s]
	switch {
	case f.Hidden(s) && x.State == showdown.Done:
		return "done, hidden until the other one is done"
	case x.State == showdown.Waiting && a.duel.paused:
		return "waits for you to go on"
	case x.State == showdown.Waiting:
		return "waits for its turn"
	case x.State == showdown.Working:
		return "works"
	case x.State == showdown.Done:
		return "done"
	case x.State == showdown.Failed:
		return "failed: " + x.Why
	}
	return "stopped: " + x.Why
}

// line is what the bar says about the fight.
func (a *App) duelLine() string {
	if !a.duel.on() {
		return ""
	}
	f := a.duel.fight
	switch {
	case a.duel.paused:
		return title + " is paused · " + a.leaderName() + " " + a.keyFor("modes")
	}
	switch f.Stage {
	case showdown.Judging:
		return title + ": pick the winner · " + a.leaderName() + " " + a.keyFor("modes")
	case showdown.Keeping:
		return title + ": " + a.nameOf(f.Winner) + " won · " + a.leaderName() + " " + a.keyFor("modes") + " puts its work in"
	}
	return title + ": " + a.nameOf(showdown.Left) + " " + a.stateOf(showdown.Left) + " · " + a.nameOf(showdown.Right) + " " + a.stateOf(showdown.Right)
}

// corner is what a fighter's tile says about its place in the fight.
func (a *App) corner(p *pane) string {
	s, ok := a.sideOf(p)
	if !ok {
		return ""
	}
	return title + " · " + strings.ToUpper(s.String()[:1]) + s.String()[1:] + " · " + a.stateOf(s)
}

// covering says what covers a fighter's tile: its result that is hidden until
// the other one is done, or that it waits for its turn. A question of its own
// is never covered, because only the person can answer it.
func (a *App) covering(p *pane) string {
	s, ok := a.sideOf(p)
	switch f := a.duel; {
	case !ok || len(p.asks) > 0:
	case f.fight.Hidden(s) && f.fight.Fighters[s].State == showdown.Done:
		return "hidden"
	case f.fight.Fighters[s].State == showdown.Waiting && f.fight.Stage == showdown.Fighting && !f.fight.Fighters[s].Held && f.fight.Round() == 1:
		return "waiting"
	}
	return ""
}

// drawCovering draws the card over a fighter's tile.
func (a *App) drawCovering(c *canvas.Canvas, p *pane, r canvas.Rect, moment string) {
	k := p.look
	c.Fill(r, k.Text, k.Bg)
	side, _ := a.sideOf(p)
	art := a.figure(side.String(), "stand", p, k.Bg)
	y := r.Y + max(0, (r.H-len(art)-3)/2)
	x := r.X + max(0, (r.W-figureW)/2)
	for i, l := range art {
		if y+i < r.Y+r.H {
			c.Line(x, y+i, r.W, l)
		}
	}
	y += len(art) + 1
	for _, l := range wrap(canvas.Line{{Text: a.duel.pack().Line(moment, a.duel.fight.Round()), Style: canvas.Style{Fg: k.Muted}}}, r.W-2, 0) {
		if y < r.Y+r.H {
			c.Line(r.X+1, y, r.W-2, l)
			y++
		}
	}
}

// figure is a drawing of the pack in the color of this tile's agent, as lines on
// this background.
func (a *App) figure(name, pose string, p *pane, bg color.Color) []canvas.Line {
	pack := a.duel.pack()
	return drawn(pack, pack.Drawing(name, pose), lookOf(p, a).Accent, bg)
}

// figureW is how wide a drawing in a box is.
const figureW = 16

// vs is the screen at the start of each round: both creatures, the names and
// the job. It is still: nothing on it moves.
func (a *App) vs() {
	d := a.duel
	f := d.fight
	left, right := a.fighterOf(showdown.Left), a.fighterOf(showdown.Right)
	body := func(w int) []canvas.Line {
		bg := a.theme.BgHi
		l, star, r := a.figure("left", "stand", left, bg), a.figure("star", "vs", nil, bg), a.figure("right", "stand", right, bg)
		gap := max(1, min(8, (w-3*figureW)/2))
		blank := canvas.Span{Text: strings.Repeat(" ", gap)}
		pad := canvas.Span{Text: strings.Repeat(" ", max(0, (w-3*figureW-2*gap)/2))}
		var out []canvas.Line
		for i := range l {
			out = append(out, slices.Concat(canvas.Line{pad}, l[i], canvas.Line{blank}, star[i], canvas.Line{blank}, r[i]))
		}
		side := figureW + gap
		out = append(out, nil, canvas.Line{
			pad,
			{Text: center(canvas.Truncate(a.nameOf(showdown.Left), side), figureW), Style: canvas.Style{Fg: lookOf(left, a).Accent, Bold: true}},
			{Text: center("VS", 2*gap+figureW), Style: canvas.Style{Fg: a.theme.Text, Bold: true}},
			{Text: center(canvas.Truncate(a.nameOf(showdown.Right), side), figureW), Style: canvas.Style{Fg: lookOf(right, a).Accent, Bold: true}},
		}, nil)
		if f.Round() > 1 {
			out = append(out, a.para(fmt.Sprintf("Rematch, round %d. One more sentence for both: %s", f.Round(), f.Words()))(w)...)
		} else {
			out = append(out, a.para("The job: "+f.Job)(w)...)
		}
		return append(append(out, nil), a.para(d.pack().Line("start", f.Round()))(w)...)
	}
	a.open(&dialog{title: title, body: body, items: []choice{{label: "Let them work"}}})
}

// lookOf is a tile's look, or the window's for a tile that is gone.
func lookOf(p *pane, a *App) theme.Pane {
	if p != nil {
		return p.look
	}
	return theme.Pane{Accent: a.theme.Accent, Text: a.theme.Text, Bg: a.theme.Bg}
}

func center(s string, w int) string {
	n := canvas.Width(s)
	if n >= w {
		return s
	}
	left := (w - n) / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", w-n-left)
}

func fit(s string, w int) string {
	s = canvas.Truncate(s, w)
	return s + strings.Repeat(" ", max(0, w-canvas.Width(s)))
}

// countedMsg is what both fighters did, counted in their copies.
type countedMsg struct {
	d       *dialog
	changes [2]worktree.Change
	errs    [2]error
}

// resultBox shows both results side by side and takes the person's pick.
func (a *App) resultBox() tea.Cmd {
	d := a.duel
	box := &dialog{title: title + ": " + a.duel.pack().Line("judge", d.fight.Round()), body: a.para("Counting what both did…"), late: true}
	box.cancel = func() tea.Cmd { return nil }
	a.open(box)
	var trees [2]*worktree.Tree
	for _, s := range sides {
		if p := a.fighterOf(s); p != nil && p.tree != nil {
			t := *p.tree
			trees[s] = &t
		}
	}
	return a.errands.do(func() tea.Msg {
		m := countedMsg{d: box}
		for _, s := range sides {
			if trees[s] == nil {
				m.errs[s] = errNoCopy
				continue
			}
			m.changes[s], m.errs[s] = trees[s].Changes()
		}
		return m
	})
}

var errNoCopy = fmt.Errorf("its copy is gone")

func (a *App) onCounted(m countedMsg) {
	d := a.duel
	if !d.on() || d.fight.Stage != showdown.Judging {
		return
	}
	f := d.fight
	var names [2]string
	for _, s := range sides {
		x := f.Fighters[s]
		added, removed := showdown.Count(m.changes[s].Patch)
		d.stats[s] = showdown.Stats{
			Files: len(m.changes[s].Files), Added: added, Removed: removed, Took: x.Took(),
			Tests: x.Tests, Passed: x.Passed, Unsure: x.Unsure, Done: x.State == showdown.Done,
		}
		names[s] = a.nameOf(s)
	}
	body := func(w int) []canvas.Line {
		col := max(20, (w-3)/2)
		var cols [2][]canvas.Line
		for _, s := range sides {
			cols[s] = a.column(s, m.errs[s], col)
		}
		var out []canvas.Line
		for i := range max(len(cols[0]), len(cols[1])) {
			var row canvas.Line
			if i < len(cols[0]) {
				row = append(row, cols[0][i]...)
			}
			row = append(row, canvas.Span{Text: strings.Repeat(" ", max(0, col-row.Width())) + " │ ", Style: canvas.Style{Fg: a.theme.Edge}})
			if i < len(cols[1]) {
				row = append(row, cols[1][i]...)
			}
			out = append(out, row)
		}
		out = append(out, nil)
		return append(out, a.para("The difference: "+showdown.Difference(names, d.stats))(w)...)
	}
	items := []choice{{label: "Not now", about: a.leaderName() + " " + a.keyFor("modes") + " brings this back."}}
	for _, c := range f.Choices() {
		if c == showdown.LeftWins && m.errs[0] != nil || c == showdown.RightWins && m.errs[1] != nil {
			continue // its work can't be put into the folder
		}
		switch c {
		case showdown.LeftWins:
			items = append(items, choice{label: "Left wins: " + names[0], about: "Its work goes through the box that puts work into your folder.", value: string(c)})
		case showdown.RightWins:
			items = append(items, choice{label: "Right wins: " + names[1], about: "Its work goes through the box that puts work into your folder.", value: string(c)})
		case showdown.Neither:
			items = append(items, choice{label: "Neither", about: "Nothing goes into your folder. Both copies stay until you close their tiles.", value: string(c)})
		case showdown.Rematch:
			items = append(items, choice{label: "Rematch", about: "You type one more sentence, and both get it, each in its own conversation and copy.", value: string(c)})
		}
	}
	for _, s := range sides {
		if m.errs[s] == nil && len(m.changes[s].Files) > 0 {
			items = append(items, choice{label: "Show all of " + names[s] + "'s changes", value: "show-" + s.String()})
		}
	}
	a.found(m.d, dialog{
		body:  body,
		items: items,
		pick: func(c choice) tea.Cmd {
			if a.duel != d || f.Stage != showdown.Judging {
				return nil
			}
			switch c.value {
			case "":
				return nil
			case "show-left", "show-right":
				s := showdown.Left
				if c.value == "show-right" {
					s = showdown.Right
				}
				a.changesBox(s, m.changes[s])
				return nil
			case string(showdown.Rematch):
				d.typing = duelSentence
				a.setAll(false)
				a.flash("Type one more sentence for both, then press Enter. Esc takes it back.")
				return nil
			}
			if err := f.Pick(showdown.Choice(c.value), ""); err != nil {
				a.flash(err.Error())
				return nil
			}
			a.save()
			if f.Stage == showdown.Over {
				for _, s := range sides {
					if p := a.fighterOf(s); p != nil {
						p.say(a.duel.pack().Line("neither", f.Round()))
					}
				}
				a.flash(a.duel.pack().Line("neither", f.Round()))
				a.duel = nil
				return nil
			}
			a.winner()
			return nil
		},
	})
}

// column is one fighter's side of the result: what it says it did, what
// changed, how long it took and its tests. Nothing is left out or made
// prettier: a failure says why.
func (a *App) column(s showdown.Side, err error, w int) []canvas.Line {
	f, p := a.duel.fight, a.fighterOf(s)
	x, st := f.Fighters[s], a.duel.stats[s]
	k := lookOf(p, a)
	muted, text := canvas.Style{Fg: a.theme.Muted}, canvas.Style{Fg: a.theme.Text}
	var out []canvas.Line
	add := func(l canvas.Line) { out = append(out, wrap(l, w, 2)...) }
	add(canvas.Line{{Text: strings.ToUpper(s.String()[:1]) + s.String()[1:] + ": " + a.nameOf(s), Style: canvas.Style{Fg: k.Accent, Bold: true}}})
	if x.Model != "" {
		add(canvas.Line{{Text: "Model: " + textsafe.Line(x.Model), Style: muted}})
	}
	switch x.State {
	case showdown.Done:
		add(canvas.Line{{Text: "Done", Style: canvas.Style{Fg: a.theme.Good, Bold: true}}})
	default:
		add(canvas.Line{{Text: strings.ToUpper(string(x.State[:1])) + string(x.State[1:]) + ": " + x.Why, Style: canvas.Style{Fg: a.theme.Bad, Bold: true}}})
	}
	said := strings.TrimSpace(textsafe.Clean(x.Said))
	if said == "" {
		said = "It said nothing about what it did."
	}
	if lines := strings.Split(said, "\n"); len(lines) > 6 {
		said = strings.Join(lines[:6], "\n") + "\n…"
	}
	add(canvas.Line{{Text: "What it says it did:", Style: muted}})
	for _, l := range strings.Split(said, "\n") {
		add(canvas.Line{{Text: "  " + l, Style: text}})
	}
	if err != nil {
		add(canvas.Line{{Text: "Its changes can't be read: " + sentence(err), Style: canvas.Style{Fg: a.theme.Warn}}})
	} else {
		add(canvas.Line{{Text: "Files changed: " + fmt.Sprint(st.Files), Style: text}})
		add(canvas.Line{{Text: fmt.Sprintf("Lines: +%d −%d", st.Added, st.Removed), Style: text}})
	}
	add(canvas.Line{{Text: "Time: " + lasted(st.Took), Style: text}})
	switch {
	case st.Tests == "":
		add(canvas.Line{{Text: "Tests: it ran none", Style: muted}})
	case st.Unsure:
		add(canvas.Line{{Text: "Tests: it ran " + st.Tests + ", and that does not tell how they ended", Style: muted}})
	case st.Passed:
		add(canvas.Line{{Text: "Tests passed: " + st.Tests, Style: canvas.Style{Fg: a.theme.Good}}})
	default:
		add(canvas.Line{{Text: "Tests failed: " + st.Tests, Style: canvas.Style{Fg: a.theme.Bad}}})
	}
	return out
}

// lasted says how long a round took.
func lasted(d time.Duration) string {
	if d <= 0 {
		return "not known"
	}
	return took(d)
}

// changesBox shows all that a fighter changed, and goes back to the result.
func (a *App) changesBox(s showdown.Side, c worktree.Change) {
	d := a.duel
	path := ""
	if p := a.fighterOf(s); p != nil && p.tree != nil {
		path = p.tree.Path
	}
	a.open(&dialog{
		title: a.nameOf(s) + "'s changes",
		body:  a.listed(listing{files: c.Files, patch: c.Patch, path: path}),
		items: []choice{{label: "Back to the result"}},
		pick: func(choice) tea.Cmd {
			if a.duel != d || !d.on() {
				return nil
			}
			return a.resultBox()
		},
	})
}

// winner is the screen for the winner. From it, the winner's work goes through
// the usual box that puts work into the person's folder.
func (a *App) winner() {
	d := a.duel
	f := d.fight
	p := a.fighterOf(f.Winner)
	body := func(w int) []canvas.Line {
		var out []canvas.Line
		bg := a.theme.BgHi
		pad := canvas.Span{Text: strings.Repeat(" ", max(0, (w-3*figureW-2)/2))}
		star, sheriff := a.figure("star", "win", nil, bg), a.figure("sheriff", "stand", nil, bg)
		for i, l := range a.figure(f.Winner.String(), "stand", p, bg) {
			out = append(out, slices.Concat(canvas.Line{pad}, l, canvas.Line{{Text: " "}}, star[i], canvas.Line{{Text: " "}}, sheriff[i]))
		}
		out = append(out, nil)
		name := a.nameOf(f.Winner) + " " + d.pack().Line("win", f.Round())
		out = append(out, canvas.Line{{Text: center(name, w), Style: canvas.Style{Fg: a.theme.Good, Bold: true}}})
		return append(append(out, nil), a.para("Next comes the usual box that puts its work into your folder, with keep and undo as always. The other copy stays until that is done.")(w)...)
	}
	a.open(&dialog{
		title: title,
		body:  body,
		items: []choice{{label: "Look at what goes into your folder"}},
		pick: func(choice) tea.Cmd {
			if a.duel != d || f.Stage != showdown.Keeping {
				return nil
			}
			return a.duelBox()
		},
	})
}

// kept is told of every keep. When the winner's work is in the person's
// folder, the fight is over, and the loser's tile can be closed with its copy:
// the usual box says what that would delete.
func (d *duel) kept(p *pane) tea.Cmd {
	a := d.a
	loser, won := a.won(p)
	if !won {
		return nil
	}
	a.save()
	if loser == nil || !slices.Contains(a.panes, loser) || len(a.panes) == 1 {
		return nil
	}
	loser.say("The Showdown is over, and " + p.Name + " won.")
	return a.closeTile(loser)
}

// won ends the fight if this tile has won it. It returns the tile of the other one.
func (a *App) won(p *pane) (loser *pane, won bool) {
	s, ok := a.sideOf(p)
	if !ok || a.duel.fight.Stage != showdown.Keeping || s != a.duel.fight.Winner {
		return nil, false
	}
	loser = a.fighterOf(s.Other())
	a.duel.fight.Kept()
	a.duel = nil // so the mode turns off
	return loser, true
}

// fallen is for a fighter whose tool ended or did not start.
func (a *App) fallen(p *pane, why string) {
	a.fought(p, showdown.Failed, textsafe.Line(why))
}

// duelFeed is what the bar's panel says of a fighter: its state in the fight,
// in the app's own words.
func (a *App) duelFeed(p *pane, state, why string) (string, string) {
	s, ok := a.sideOf(p)
	if !ok {
		return state, why
	}
	f := a.duel.fight
	switch {
	case f.Stage == showdown.Judging:
		return feed.Blocked, "Showdown: pick the winner"
	case f.Stage == showdown.Keeping:
		return feed.Blocked, "Showdown: " + a.nameOf(f.Winner) + " won"
	case f.Fighters[s].State == showdown.Waiting:
		return feed.Idle, "Showdown: waits for its turn"
	case f.Hidden(s):
		return feed.Done, "Showdown: done, hidden until the other one is done"
	}
	if why == "" {
		return state, "Showdown"
	}
	return state, "Showdown: " + why
}

// onlyCopyIn says why a fighter needs a copy of its own.
const onlyCopyIn = "In a Showdown each fighter works only in a copy of its own, so that neither one sees the other's work."
