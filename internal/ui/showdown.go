package ui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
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
// With the mode switched off (config.Config.Modes), App.pack is nil and none
// of this runs.

// duel is the Showdown of this window.
type duel struct {
	fight  *showdown.Fight // nil while it is being set up
	typing string          // what the prompt takes now: duelJob or duelSentence
	job    string
	picked []fighter // the left one, then the right one
	// paused is a fight that came back with the session. Nobody gets words
	// before the person says to go on.
	paused bool
	due    string // a box that waits until no other one is open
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

// The boxes that can wait for their turn.
const (
	dueResult = "result"
	dueBack   = "back"
)

// on reports whether a fight is set up and not over.
func (d *duel) on() bool { return d != nil && d.fight != nil && d.fight.Stage != showdown.Over }

// showdownKey is the key of the mode. It starts a Showdown, or shows the one
// that goes on.
func (a *App) showdownKey() tea.Cmd {
	switch d := a.duel; {
	case a.leads():
		a.flash("A Showdown can't run in the orchestrator's window.")
	case d.on():
		return a.duelBox()
	case len(a.panes) > maxTiles-2:
		a.flash("A Showdown needs room for two more tiles. Close one first.")
	default:
		a.setAll(false)
		a.duel = &duel{typing: duelJob}
		if t := a.pane().tile; t != nil {
			t.Focus(false)
		}
		a.flash("Type the job for both fighters, then press Enter. Esc takes it back.")
	}
	return nil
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
		d.typing, d.job, d.picked = "", text, nil
		a.pickFighter()
	case duelSentence:
		d.typing = ""
		if err := d.fight.Pick(showdown.Rematch, text); err != nil {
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
	for _, ag := range a.opt.Agents {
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
	side := showdown.Side(len(d.picked))
	left, right := a.suggested(list)
	sel := []int{left, right}[side]
	box := &dialog{title: a.pack.Title + ": who fights on the " + side.String() + "?", sel: sel}
	for i, f := range list {
		c := choice{label: f.label, value: fmt.Sprint(i)}
		if i == sel {
			c.about = "Suggested, because it is another tool than the other fighter."
			if side == showdown.Left {
				c.about = "Suggested for this kind of work."
			}
		}
		box.items = append(box.items, c)
	}
	box.body = a.para("The job: " + d.job)
	box.pick = func(c choice) tea.Cmd {
		var i int
		if _, err := fmt.Sscan(c.value, &i); err != nil || a.duel != d {
			return nil
		}
		d.picked = append(d.picked, list[i])
		if len(d.picked) < 2 {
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
	box := &dialog{title: "Start the " + a.pack.Title + "?", body: a.para("Looking at your folder…"), late: true}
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
	if d == nil || d.fight != nil || len(d.picked) < 2 {
		return
	}
	if m.err != nil {
		a.duel = nil
		a.found(m.d, dialog{body: a.para("A Showdown needs a git project, because each fighter works in a copy of its own: " + sentence(m.err))})
		return
	}
	l, r := d.picked[0], d.picked[1]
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
	body = append(body, a.pack.Rules...)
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
	var cmds []tea.Cmd
	var ones [2]showdown.Fighter
	for i, f := range d.picked {
		p := a.newPane(f.agent, 0)
		p.cli, p.fighter = false, true
		p.want, p.model = f.model, f.model
		cmds = append(cmds, a.show(p, nil))
		ones[i] = showdown.Fighter{Agent: p.Key, Number: p.number, Model: f.model}
	}
	d.fight = showdown.New(d.job, a.cfg.Showdown.Together, ones[0], ones[1])
	d.picked = nil
	a.vs()
	a.save()
	return tea.Batch(append(cmds, a.referee())...)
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
	if !d.on() || a.sess == nil {
		return nil
	}
	f, now := d.fight, a.clock()
	before := d.seen
	var cmds []tea.Cmd
	if f.Stage == showdown.Fighting {
		for _, s := range sides {
			x, p := f.Fighters[s], a.fighterOf(s)
			switch {
			case x.State.Over():
			case p == nil || !slices.Contains(a.panes, p):
				f.Gone(s, "Its tile was closed.", now)
			case x.State != showdown.Working:
			case p.state == missing || p.state == signedOut || p.state == held:
				p.unwait()
				f.End(s, showdown.Failed, "", textsafe.Line(orElse(p.why, p.about())), now)
			case p.state == ready && len(p.waits()) == 0 && p.sess != nil && !p.busy() && !p.halting:
				f.End(s, showdown.Stopped, "", "The job did not get to it.", now)
			}
		}
		if !d.paused {
			for _, s := range f.Start(now) {
				p, w := a.fighterOf(s), f.Words()
				cmds = append(cmds, a.give(p, message{shown: w, text: w}))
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
	if d.due != "" && a.dialog == nil && d.typing == "" {
		cmds = append(cmds, a.duelBox())
	}
	return tea.Batch(cmds...)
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
		if p := a.fighterOf(f.Winner); p != nil {
			return a.keep(p)
		}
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
	items := []choice{{label: "Not now", about: a.leaderName() + " " + a.keyFor("showdown") + " brings this back."}}
	if f.Waits() {
		items = append(items, choice{label: "Go on", about: "The one whose turn has come gets the same job.", value: "on"})
	} else {
		items = append(items, choice{label: "Go on to the result", value: "on"})
	}
	a.open(&dialog{
		title: "The " + a.pack.Title + " came back",
		body:  a.para(body...),
		items: items,
		pick: func(c choice) tea.Cmd {
			if c.value == "" || a.duel != d {
				return nil
			}
			d.paused = false
			if f.Stage == showdown.Judging {
				d.due = dueResult
			}
			return a.referee()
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
	switch f.Stage {
	case showdown.Judging:
		return a.pack.Title + ": pick the winner · " + a.leaderName() + " " + a.keyFor("showdown")
	case showdown.Keeping:
		return a.pack.Title + ": " + a.nameOf(f.Winner) + " won · " + a.leaderName() + " " + a.keyFor("showdown") + " puts its work in"
	}
	return a.pack.Title + ": " + a.nameOf(showdown.Left) + " " + a.stateOf(showdown.Left) + " · " + a.nameOf(showdown.Right) + " " + a.stateOf(showdown.Right)
}

// corner is what a fighter's tile says about its place in the fight.
func (a *App) corner(p *pane) string {
	s, ok := a.sideOf(p)
	if !ok {
		return ""
	}
	return a.pack.Title + " · " + strings.ToUpper(s.String()[:1]) + s.String()[1:] + " · " + a.stateOf(s)
}

// hides says what covers a fighter's tile: its result that is hidden until
// the other one is done, or that it waits for its turn. A question of its own
// is never covered, because only the person can answer it.
func (a *App) hides(p *pane) string {
	s, ok := a.sideOf(p)
	switch f := a.duel; {
	case !ok || len(p.asks) > 0:
	case f.fight.Hidden(s) && f.fight.Fighters[s].State == showdown.Done:
		return "hidden"
	case f.fight.Fighters[s].State == showdown.Waiting && f.fight.Stage == showdown.Fighting && len(p.log) == p.logStart:
		return "waiting"
	}
	return ""
}

// drawHidden draws the card over a fighter's tile.
func (a *App) drawHidden(c *canvas.Canvas, p *pane, r canvas.Rect, moment string) {
	k := p.look
	c.Fill(r, k.Text, k.Bg)
	art := a.creature("fighter", p, false)
	y := r.Y + max(0, (r.H-len(art)-3)/2)
	x := r.X + max(0, (r.W-modes.W)/2)
	for i, l := range art {
		if y+i < r.Y+r.H {
			c.Line(x, y+i, r.W, l)
		}
	}
	y += len(art) + 1
	for _, l := range wrap(canvas.Line{{Text: a.pack.Line(moment, a.duel.fight.Round()), Style: canvas.Style{Fg: a.packColor("hidden", p)}}}, r.W-2, 0) {
		if y < r.Y+r.H {
			c.Line(r.X+1, y, r.W-2, l)
			y++
		}
	}
}

// creature is a creature of the pack in the colors of this tile's agent and
// the theme, as lines that a box can hold.
func (a *App) creature(name string, p *pane, mirrored bool) []canvas.Line {
	t := a.theme
	k := theme.Pane{Accent: t.Accent, Text: t.Text, Bg: t.BgHi}
	if p != nil {
		k = p.look
	}
	cells := a.pack.Cells(name, a.packTheme(k), mirrored)
	var out []canvas.Line
	for _, row := range cells {
		var l canvas.Line
		for _, c := range row {
			l = append(l, canvas.Span{Text: c.Text, Style: canvas.Style{Fg: c.Fg, Bg: c.Bg}})
		}
		out = append(out, l)
	}
	return out
}

func (a *App) packTheme(k theme.Pane) modes.Theme {
	t := a.theme
	return modes.Theme{
		Fighter: k.Accent, Shade: theme.Mix(k.Accent, k.Bg, 0.45), Eye: k.Text,
		Accent: t.Accent, Good: t.Good, Bad: t.Bad, Warn: t.Warn, Muted: t.Muted, Text: t.Text, Bg: t.Bg,
	}
}

// packColor is the theme's color for a role of the pack.
func (a *App) packColor(role string, p *pane) color.Color {
	k := theme.Pane{Accent: a.theme.Accent, Text: a.theme.Text, Bg: a.theme.Bg}
	if p != nil {
		k = p.look
	}
	return a.pack.Color(role, a.packTheme(k))
}

// vs is the screen at the start of each round: both creatures, the names and
// the job. It is still: nothing on it moves.
func (a *App) vs() {
	f := a.duel.fight
	left, right := a.fighterOf(showdown.Left), a.fighterOf(showdown.Right)
	body := func(w int) []canvas.Line {
		l, r := a.creature("fighter", left, false), a.creature("fighter", right, true)
		gap := max(4, min(20, w-2*modes.W))
		vs := canvas.Span{Text: center("VS", gap), Style: canvas.Style{Fg: a.packColor("vs", nil), Bold: true}}
		blank := canvas.Span{Text: strings.Repeat(" ", gap)}
		var out []canvas.Line
		for i := range l {
			mid := blank
			if i == len(l)/2 {
				mid = vs
			}
			row := slices.Concat(l[i], canvas.Line{mid}, r[i])
			out = append(out, row)
		}
		names := canvas.Line{
			{Text: fit(a.nameOf(showdown.Left), modes.W+gap/2), Style: canvas.Style{Fg: lookOf(left, a).Accent, Bold: true}},
			{Text: fit(a.nameOf(showdown.Right), modes.W+gap/2), Style: canvas.Style{Fg: lookOf(right, a).Accent, Bold: true}},
		}
		out = append(out, nil, names, nil)
		if f.Round() > 1 {
			out = append(out, a.para(fmt.Sprintf("Rematch, round %d. One more sentence for both: %s", f.Round(), f.Words()))(w)...)
		} else {
			out = append(out, a.para("The job: "+f.Job)(w)...)
		}
		return append(out, append([]canvas.Line{nil}, a.para(a.pack.Line("vs", f.Round()))(w)...)...)
	}
	a.open(&dialog{title: a.pack.Title, body: body, items: []choice{{label: "Let them work"}}})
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
	box := &dialog{title: a.pack.Title + ": " + a.pack.Line("judge", d.fight.Round()), body: a.para("Counting what both did…"), late: true}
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
			Tests: x.Tests, Passed: x.Passed, Done: x.State == showdown.Done,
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
	items := []choice{{label: "Not now", about: a.leaderName() + " " + a.keyFor("showdown") + " brings this back."}}
	for _, c := range f.Choices() {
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
				a.setAll(false)
				d.typing = duelSentence
				if t := a.pane().tile; t != nil {
					t.Focus(false)
				}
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
						p.say(a.pack.Line("neither", f.Round()))
					}
				}
				a.flash(a.pack.Line("neither", f.Round()))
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
		add(canvas.Line{{Text: strings.ToUpper(string(x.State[:1])) + string(x.State[1:]) + ": " + x.Why, Style: canvas.Style{Fg: a.packColor("out", p), Bold: true}}})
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
		pad := canvas.Span{Text: strings.Repeat(" ", max(0, (w-modes.W)/2))}
		for _, l := range a.creature("winner", p, false) {
			out = append(out, append(canvas.Line{pad}, l...))
		}
		out = append(out, nil)
		name := a.nameOf(f.Winner) + " " + a.pack.Line("winner", f.Round())
		out = append(out, canvas.Line{{Text: center(name, w), Style: canvas.Style{Fg: a.packColor("winner", p), Bold: true}}})
		return append(append(out, nil), a.para("Next comes the usual box that puts its work into your folder, with keep and undo as always. The other copy stays until that is done.")(w)...)
	}
	a.open(&dialog{
		title: a.pack.Title,
		body:  body,
		items: []choice{{label: "Look at what goes into your folder"}},
		pick: func(choice) tea.Cmd {
			if a.duel != d || f.Stage != showdown.Keeping || p == nil {
				return nil
			}
			return a.keep(p)
		},
	})
}

// keptFor is told of every keep. When the winner's work is in the person's
// folder, the fight is over, and the loser's tile can be closed with its copy:
// the usual box says what that would delete.
func (a *App) keptFor(p *pane) tea.Cmd {
	d := a.duel
	if !d.on() || d.fight.Stage != showdown.Keeping {
		return nil
	}
	s, ok := a.sideOf(p)
	if !ok || s != d.fight.Winner {
		return nil
	}
	loser := a.fighterOf(s.Other())
	d.fight.Kept()
	a.duel = nil
	a.save()
	if loser == nil || !slices.Contains(a.panes, loser) || len(a.panes) == 1 {
		return nil
	}
	loser.say("The Showdown is over, and " + p.Name + " won.")
	return a.closeTile(loser)
}

// fallen is for a fighter whose tool ended or did not start.
func (a *App) fallen(p *pane, why string) {
	a.fought(p, showdown.Failed, textsafe.Line(why))
}

// restoreDuel brings back a fight that the session had. Who was working when
// the window closed was stopped by that, and the person says when it goes on.
func (a *App) restoreDuel() {
	f := a.sess.Showdown
	if f == nil {
		return
	}
	if a.pack == nil {
		a.offFight = f // the mode is off. The fight stays in the session, untouched
		return
	}
	x := *f
	x.Reopened(a.clock())
	if x.Stage == showdown.Over {
		return
	}
	a.duel = &duel{fight: &x, paused: true, due: dueBack, seen: x.Stage}
	for _, p := range a.everyone() {
		if _, ok := a.sideOf(p); ok {
			p.fighter = true
		}
	}
}

// savedFight is the fight as the session keeps it.
func (a *App) savedFight() *showdown.Fight {
	if a.duel.on() {
		f := *a.duel.fight
		return &f
	}
	return a.offFight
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
