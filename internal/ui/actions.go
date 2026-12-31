package ui

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

func baseName(p string) string { return filepath.Base(p) }

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// submit sends what is in the prompt.
func (a *App) submit() tea.Cmd {
	text := strings.TrimSpace(a.edit.String())
	p := a.pane()
	if k := a.asking(); k != nil {
		if cmd, ok := a.answerWith(p, k, text); ok {
			return cmd
		}
	}
	if a.duel != nil && a.duel.typing != "" {
		return a.typed(text)
	}
	if !a.all && (text != "" || p.gift != nil) && a.holdsWords(p) {
		a.flash(p.Name + onlyItsWords)
		return nil
	}
	if !a.all && !p.usable() {
		return a.wakeUp(p) // and what is in the prompt stays there
	}
	if a.strayAnswer(text) {
		a.replyTo = nil
		a.flash("This was typed as an answer. Press Enter again to send it as a message.")
		return nil
	}
	if a.oldText && text != "" {
		a.oldText = false
		to := p.Name
		if a.all {
			to = "all"
		}
		a.flash("This is from before the window closed. Press Enter again to send it to " + to + ".")
		return nil
	}
	if a.all {
		return a.submitAll(text)
	}
	if text == "" && p.gift == nil || a.notNow(p, "send") {
		return nil
	}
	if p.gift != nil && p.gift.coming {
		a.flash(p.gift.name + "'s work is still being collected. Press Enter again in a moment.")
		return nil
	}
	a.edit.Remember(text)
	a.edit.Clear()
	return a.give(p, message{shown: text, text: text, gift: p.gift})
}

// give sends a message, or lets it wait when the agent is not ready.
func (a *App) give(p *pane, m message) tea.Cmd {
	p.unsent = nil // the person has gone on
	if m.gift != nil {
		p.gift = nil
		if m.shown == "" {
			m.shown = "Continue from here."
			m.text = m.shown
		}
		m.shown += "\n⤷ " + m.gift.label
	}
	now := p.state == ready && p.sess != nil && len(p.waits()) == 0 && (m.gift == nil || !a.halfway())
	p.queue(m)
	if !now {
		p.scroll = 0
		return tea.Batch(a.use(p), a.lookAgain(p))
	}
	return tea.Sequence(a.lookAgain(p), a.next(p))
}

// submitAll sends to every built-in view. A tool's own CLI never gets
// anything from Border-line, so for those the text goes to the clipboard and
// the person pastes it.
func (a *App) submitAll(text string) tea.Cmd {
	if text == "" {
		return nil
	}
	var cmds []tea.Cmd
	var got *pane
	to := a.reach()
	for _, p := range to.sent {
		if a.notNow(p, "send") {
			continue
		}
		cmds = append(cmds, a.give(p, message{shown: text, text: text}))
		got = p
	}
	a.edit.Remember(text)
	a.edit.Clear()
	a.setAll(false)
	var say []string
	if len(to.paste) > 0 {
		var targets, waitingFor []*pane
		for _, p := range to.paste {
			cmds = append(cmds, a.use(p))
			switch {
			case p.state == missing: // nobody had looked for it yet
				to.not = append(to.not, p)
			case p.canPaste():
				targets = append(targets, p)
			default:
				waitingFor = append(waitingFor, p)
			}
		}
		if there := slices.Concat(targets, waitingFor); len(there) > 0 {
			cmds = append(cmds, a.copyText(text))
			a.setFocus(a.focused, a.index(there[0]))
		}
		if len(targets) > 0 {
			say = append(say, "Copied. Paste it into "+and(paneNames(targets))+" with Ctrl+Shift+V and press Enter there.")
		}
		if len(waitingFor) > 0 {
			say = append(say, waitToPaste(and(paneNames(waitingFor))))
		}
	}
	if len(to.fight) > 0 {
		say = append(say, and(paneNames(to.fight))+" did not get this, because a fighter in the Showdown gets only the same words as the other one.")
	}
	if len(to.not) > 0 {
		it := ", because it is not running."
		if len(to.not) > 1 {
			it = ", because they are not running."
		}
		s := and(paneNames(to.not)) + " did not get this" + it
		if got != nil {
			got.say(s)
		}
		say = append(say, s)
	}
	if len(say) > 0 {
		a.flash(strings.Join(say, " "))
	}
	return tea.Batch(cmds...)
}

// reach says whom a message to all gets to: the built-in views, the tools'
// own screens where the person has to paste it, and those that don't run.
func (a *App) reach() (to struct{ sent, paste, not, fight []*pane }) {
	for _, p := range a.panes {
		switch {
		case a.holdsWords(p):
			to.fight = append(to.fight, p)
		case p.cli && (p.state == asleep || p.state == starting || p.state == waiting || p.runsCLI()):
			to.paste = append(to.paste, p)
		case !p.cli && p.usable():
			to.sent = append(to.sent, p)
		default:
			to.not = append(to.not, p)
		}
	}
	return to
}

func paneNames(panes []*pane) []string {
	var out []string
	for _, p := range panes {
		out = append(out, p.Name)
	}
	return out
}

func (a *App) interrupt(p *pane) tea.Cmd {
	if p.cli {
		a.flash("Stop it with its own key, usually Esc.")
		return nil
	}
	if a.led(p) {
		a.unqueue(p)
		a.crew.Stop(p.who, false) // it goes on only when the person says so
		p.halted = p.turn
	}
	if p.state != working && len(p.waits()) > 0 {
		a.unqueue(p) // it would begin with that in a moment
		return nil
	}
	if p.sess == nil {
		a.flash(p.Name + " is not running.")
		return nil
	}
	// It is told to stop whatever Border-line believes it is doing.
	switch {
	case p.state == working:
		if p.stopAt.IsZero() {
			p.stopAt = time.Now()
		}
	case p.unfinished() != "":
		a.flash("Told " + p.Name + " to stop everything.")
	default:
		a.flash("Told " + p.Name + " to stop, though it does not seem to be working.")
	}
	if p.giving != nil && p.giving.stop() {
		return nil
	}
	for _, k := range p.asks {
		k.stopped = k.own == nil // a yes could reach the tool before the stop does
	}
	p.halting = p.state == working
	a.syncSecret()
	return refusal(p, "It could not be stopped: ", p.sess.Interrupt)
}

// refusedMsg says that a tool could not even be told something. One that has
// been stopped since then says nothing about the one that runs now.
type refusedMsg struct {
	p    *pane
	gen  int
	what string // could not be done
	err  error
}

const (
	noMode  = "The mode did not change: "
	noModel = "The model did not change: "
)

func refusal(p *pane, what string, do func() error) tea.Cmd {
	gen := p.gen
	return func() tea.Msg {
		if err := do(); err != nil {
			return refusedMsg{p, gen, what, err}
		}
		return nil
	}
}

func (a *App) onRefused(m refusedMsg) {
	p := m.p
	switch {
	case m.gen != p.gen:
	case m.what == noModel:
		p.refused("", m.err.Error())
	default:
		if m.what == noMode {
			p.chosen = ""
		}
		p.fail(m.what + m.err.Error())
	}
}

// inTheWay reports whether something would be cut off if the tool ended now,
// and says what.
func (a *App) inTheWay(p *pane) bool {
	if p.unfinished() == "" {
		return false
	}
	first := "Stop it first: " + a.leaderName() + " " + a.keyFor("stop") + "."
	if p.cli {
		first = "Stop it first with its own key, usually Esc."
	}
	a.flash(p.inTheMiddle(first))
	return true
}

// wakeUp does what the card in a tile that is not running offers.
func (a *App) wakeUp(p *pane) tea.Cmd {
	switch p.state {
	case asleep, waiting:
		return a.use(p)
	case held:
		// Files may be on their way into the folder that would be copied, and an
		// undo can be changing what the old copy counts from.
		if a.halfway() {
			a.flash(onTheWay)
			return nil
		}
		// What was in the way of a copy can be gone by now.
		p.state, p.requested = waiting, true
		p.tree, p.old = p.old, nil
		return a.planCopies(p)
	case missing, ended:
		if p.tile != nil || p.sess != nil { // it can say that it can't work, and still run
			return a.again(p)
		}
		return a.start(p)
	case signedOut:
		if p.SignInHelp != "" && !p.cli {
			return a.again(p) // after a sign-in somewhere else
		}
		if p.Login == nil || p.login {
			return nil
		}
		p.login = true
		cmd := exec.Command(p.command, p.Login...)
		// The browser that a sign-in opens is the person's. And the project's
		// own settings have no say in it.
		home, _ := os.UserHomeDir()
		cmd.Dir, cmd.Env = cmp.Or(home, p.dir), procs.Unmarked(a.env)
		stop := a.stop(p)
		gen := p.gen
		// While the tool has the terminal, and when that is over, nobody says
		// if the person is in a browser. What other agents do meanwhile comes
		// in at the end. A notification too many is better than none.
		away := func() tea.Msg { return awayMsg{} }
		return tea.Sequence(stop, away, a.handOver(cmd, func(err error) tea.Msg {
			// Whatever happened, starting it again shows the real state.
			return restartMsg{p: p, gen: gen}
		}))
	}
	return nil
}

// again stops the tool and starts it once it has ended.
func (a *App) again(p *pane) tea.Cmd {
	stop := a.stop(p)
	gen := p.gen
	p.loading()
	return tea.Sequence(stop, func() tea.Msg { return restartMsg{p: p, gen: gen} })
}

// keepID notes the conversation, so the next start opens it again. It
// reports whether that is news.
func (a *App) keepID(p *pane) bool {
	if p.sess == nil {
		return false
	}
	id := p.sess.ID()
	if id == "" || id == p.id {
		return false
	}
	p.id = id
	return true
}

func (a *App) restart(p *pane) tea.Cmd {
	if p.state == asleep || p.state == waiting || p.state == held {
		return a.wakeUp(p)
	}
	a.unqueue(p)
	p.once = nil // the person may have mended what it was about
	return a.again(p)
}

func (a *App) newConversation(p *pane) tea.Cmd {
	if p.state == waiting || p.state == held {
		return nil
	}
	if a.inTheWay(p) {
		return nil
	}
	a.unqueue(p)
	if a.isLead(p) {
		a.crew.Fresh(p.who)
	}
	stop := a.stop(p)
	gen := p.gen
	a.leaves(p)
	p.id, p.newID, p.latest, p.used = "", false, false, false
	p.loading()
	p.startOver()
	a.save()
	return tea.Sequence(stop, func() tea.Msg { return restartMsg{p: p, gen: gen} })
}

// startOver marks in the log where a new conversation begins.
func (p *pane) startOver() {
	p.say("New conversation. The earlier one stays in " + p.Name + "'s own history.")
	p.log[len(p.log)-1].State = fromHere
	p.context = nil
}

func (a *App) switchView(p *pane) tea.Cmd {
	if a.isLead(p) {
		a.flash("The agent that leads stays in this view, because its tools are only here.")
		return nil
	}
	if p.Start == nil {
		a.flash(p.Name + " only runs in its own CLI. Border-line never drives it.")
		return nil
	}
	// A tile that is held for want of a copy can change to the view that needs
	// none. That goes the way of Enter, so two agents don't share the folder
	// without a yes.
	if p.state == held && p.needsCopy() {
		if a.halfway() {
			a.flash(onTheWay)
			return nil
		}
		a.unqueue(p)
		p.cli, p.why, p.state, p.requested = true, "", waiting, true
		p.tree, p.old = p.old, nil
		a.save()
		return a.planCopies(p)
	}
	if p.state == waiting || p.state == held {
		a.flash("Start it first.")
		return nil
	}
	if a.inTheWay(p) {
		return nil
	}
	// A view that needs a copy gets one first.
	needsCopy := p.Locked && p.cli && p.tree == nil
	if needsCopy {
		if a.halfway() {
			a.flash(onTheWay)
			return nil
		}
		p.tree, p.old = p.old, nil
	}
	a.keepID(p)
	a.unqueue(p)
	if p.cli {
		if p.newID && !p.used {
			p.id = "" // nothing was said in it
		}
		p.newID = false
		p.latest = p.id == "" && p.used && !p.Locked
		switch {
		case p.Locked && p.used:
			p.say("Back in the built-in view. It can't see what you said in " + p.Name + "'s own CLI.")
		case p.used:
			p.say("Back in the built-in view. Anything you said in " + p.Name + "'s own CLI is remembered, but not shown here.")
		}
	}
	if p.gift != nil {
		// Backspace, which takes it back, goes to the tool there.
		a.flash(p.gift.name + "'s work is no longer waiting here. Hand it over again to copy it for this CLI.")
		p.gift = nil
	}
	if p.state == asleep {
		p.cli = !p.cli
		a.save()
		if needsCopy {
			p.state = waiting
			return a.planCopies(p)
		}
		return nil
	}
	stop := a.stop(p)
	gen := p.gen
	p.cli = !p.cli
	p.loading()
	if needsCopy {
		p.state = waiting
		return tea.Sequence(stop, a.planCopies(p))
	}
	return tea.Sequence(stop, func() tea.Msg { return restartMsg{p: p, gen: gen} })
}

// nextMode is the mode the person chose last. A tool can take it on later
// than that, at the end of its turn. Until then the tile shows the real one.
func (p *pane) nextMode() provider.Mode {
	return cmp.Or(p.chosen, p.mode)
}

func (a *App) switchMode(p *pane) tea.Cmd {
	if a.bringsSnow(p) {
		a.flash(p.Name + " only brings one round, so it asks first.")
		return nil
	}
	if a.readsSheet(p) {
		a.flash(p.Name + " only reads the answer sheet, so it asks first.")
		return nil
	}
	if p.cli {
		a.flash("Change this inside " + p.Name + "'s own CLI.")
		return nil
	}
	if p.Locked {
		a.flash(p.Name + " has no auto mode here. It asks first, and works in its own copy.")
		return nil
	}
	if p.sess == nil {
		a.flash("Start " + p.Name + " first.")
		return nil
	}
	set := func(m provider.Mode) tea.Cmd {
		s := p.sess
		p.chosen = m
		return refusal(p, noMode, func() error { return s.SetMode(m) })
	}
	if p.nextMode() == provider.Auto {
		return set(provider.Ask)
	}
	a.open(&dialog{
		title: "Let " + p.Name + " work without asking you?",
		body: a.para(p.AutoMeans, "",
			"It is faster, and it can let something through that you would have refused. It lasts until you switch back or close this window."),
		items: []choice{{label: "Keep asking me"}, {label: "Turn on auto for " + p.Name, value: "auto"}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" || p.sess == nil {
				return nil
			}
			return set(provider.Auto)
		},
	})
	return nil
}

// patience is how long a tool may take to answer about a model before the person
// can choose again.
const patience = 10 * time.Second

// refused goes back to the model from before, so neither the screen nor the
// next start claims one that is not in use.
func (p *pane) refused(model, why string) {
	p.want, p.model, p.choosing = p.wanted, p.had, time.Time{}
	if model != "" {
		p.model = model
	}
	p.fail(noModel + textsafe.Line(why))
}

// modelChanged notes which model is in use. An answer can come so late that the
// person has chosen another one meanwhile. That choice stays, and what the answer
// is about holds if the tool refuses it.
func (p *pane) modelChanged(e provider.ModelChanged) {
	older := e.For != p.want
	switch {
	case !e.Answer:
		p.model = e.Model
	case e.Refused != "" && older:
		p.fail(noModel + textsafe.Line(e.Refused))
	case e.Refused != "":
		p.refused(e.Model, e.Refused)
	case older && !p.choosing.IsZero():
		p.wanted, p.had = e.For, e.Model
	default:
		p.want, p.model, p.choosing = e.For, e.Model, time.Time{}
	}
}

func (a *App) pickModel(p *pane) {
	if p.cli {
		a.flash("Choose the model inside " + p.Name + "'s own CLI, usually with /model.")
		return
	}
	if len(p.models) == 0 || p.sess == nil {
		a.flash(p.Name + " has not said which models it has.")
		return
	}
	// One choice at a time is easier to follow. But an answer can get lost.
	if a.clock().Sub(p.choosing) < patience {
		a.flash("One moment, " + p.Name + " has not answered about the last choice yet.")
		return
	}
	now := p.modelNow()
	d := &dialog{title: "Model for " + p.Name}
	for i, m := range p.models {
		c := choice{label: textsafe.Line(m.Name), about: textsafe.Line(m.About), value: m.ID}
		if now != nil && m.ID == now.ID {
			c.label += "  (now)"
			d.sel = i
		}
		d.items = append(d.items, c)
	}
	d.pick = func(c choice) tea.Cmd {
		s := p.sess
		if s == nil {
			return nil
		}
		if p.choosing.IsZero() { // or nobody knows if the last one holds
			p.wanted, p.had = p.want, p.model
		}
		p.want, p.model, p.choosing, p.picked = c.value, c.value, a.clock(), c.value
		return refusal(p, noModel, func() error { return s.SetModel(c.value) })
	}
	a.open(d)
}

// foldersMsg brings the projects Border-line knows of.
type foldersMsg struct {
	d     *dialog
	known []choice
}

// folders looks for projects: the ones from before, and those in the folders
// the settings name. It can take a moment, so it runs in the background.
func folders(roots []string) []choice {
	var known []choice
	seen := map[string]bool{}
	add := func(dir, about string) {
		if !seen[dir] && isDir(dir) {
			seen[dir] = true
			known = append(known, choice{label: config.Short(dir), about: about, value: dir})
		}
	}
	all, _ := session.List()
	for _, s := range all {
		add(s.Dir, "Last open "+ago(s.Updated, time.Now()))
	}
	for _, root := range roots {
		root = config.Expand(root)
		for _, pat := range []string{"*", "*/*"} {
			found, _ := filepath.Glob(filepath.Join(root, pat, ".git"))
			for _, g := range found {
				add(filepath.Dir(g), "")
			}
		}
	}
	return known
}

func (a *App) onFolders(m foldersMsg) {
	if a.dialog == m.d {
		m.d.known = m.known
		m.d.items = m.d.find(m.d.text.String())
	}
}

// pickFolder asks which project to open.
func (a *App) pickFolder() tea.Cmd {
	d := &dialog{title: "Which project?", cancel: func() tea.Cmd { return tea.Quit }}
	d.find = func(text string) []choice {
		text = strings.TrimSpace(text)
		var out []choice
		if strings.HasPrefix(text, "/") || strings.HasPrefix(text, "~") {
			if dir := config.Expand(text); isDir(dir) {
				dir, _ = filepath.Abs(dir)
				out = append(out, choice{label: "Open " + config.Short(dir), value: dir})
			}
		}
		for _, c := range d.known {
			if strings.Contains(strings.ToLower(c.label), strings.ToLower(text)) {
				out = append(out, c)
			}
		}
		return out
	}
	d.pick = func(c choice) tea.Cmd {
		dir, err := filepath.EvalSymlinks(c.value)
		if err != nil {
			again := a.pickFolder()
			a.flash(err.Error())
			return again
		}
		a.dir = dir
		return a.enter()
	}
	a.open(d)
	roots := a.cfg.Projects
	return func() tea.Msg { return foldersMsg{d, folders(roots)} }
}

func ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Hour:
		return plural(max(1, int(d.Minutes())), "minute") + " ago"
	case d < 24*time.Hour:
		return plural(int(d.Hours()), "hour") + " ago"
	default:
		return plural(int(d.Hours()/24), "day") + " ago"
	}
}

// runsCLI reports whether the tool's own screen has a process, also one that
// has not drawn anything yet.
func (p *pane) runsCLI() bool {
	return p.tile != nil && p.state != ended && !p.tile.Exited()
}

// canPaste reports whether it also looks ready for a paste.
func (p *pane) canPaste() bool {
	return p.runsCLI() && (p.tile.Bracketed() || strings.TrimSpace(p.tile.Text()) != "")
}

func waitToPaste(name string) string {
	return "Copied. Wait for " + name + " to show a prompt before pasting."
}
