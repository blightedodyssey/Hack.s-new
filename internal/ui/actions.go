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
	if a.all {
		return a.submitAll(text)
	}
	p := a.pane()
	if k := a.asking(); k != nil {
		if cmd, ok := a.answerWith(p, k, text); ok {
			return cmd
		}
	}
	if !p.usable() {
		return a.wakeUp(p) // and what is in the prompt stays there
	}
	if text == "" && p.gift == nil {
		return nil
	}
	if p.gift != nil && p.gift.coming {
		a.flash(p.gift.name + "'s work is still being collected. Press Enter again in a moment.")
		return nil
	}
	a.heardFrom()
	a.edit.Remember(text)
	a.edit.Clear()
	return a.give(p, message{shown: text, text: text, gift: p.gift})
}

// give sends a message, or lets it wait when the agent is not ready.
func (a *App) give(p *pane, m message) tea.Cmd {
	if m.gift != nil {
		p.gift = nil
		if m.shown == "" {
			m.shown = "Continue from here."
			m.text = m.shown
		}
		m.shown += "\n⤷ " + m.gift.label
	}
	if p.role != member || m.from != nil || slices.ContainsFunc(p.queue, func(x message) bool { return x.from != nil }) {
		return tea.Sequence(a.lookAgain(p), a.pass(p, m))
	}
	if p.state != ready || p.sess == nil || len(p.queue) > 0 || m.gift != nil && a.halfway() {
		p.queue = append(p.queue, m)
		p.scroll = 0
		return a.lookAgain(p)
	}
	return tea.Sequence(a.lookAgain(p), a.send(p, m))
}

// submitAll sends to every built-in view. A tool's own CLI never gets
// anything from harness, so for those the text goes to the clipboard and the
// person pastes it.
func (a *App) submitAll(text string) tea.Cmd {
	if text == "" {
		return nil
	}
	var cmds []tea.Cmd
	var got *pane
	to := a.reach()
	for _, p := range to.sent {
		cmds = append(cmds, a.give(p, message{shown: text, text: text}))
		got = p
	}
	a.heardFrom()
	a.edit.Remember(text)
	a.edit.Clear()
	a.setAll(false)
	var say []string
	if len(to.paste) > 0 {
		a.setFocus(a.focused, a.index(to.paste[0]))
		cmds = append(cmds, tea.SetClipboard(text))
		say = append(say, "Copied. Paste it into "+and(paneNames(to.paste))+" with Ctrl+Shift+V and press Enter there.")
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
func (a *App) reach() (to struct{ sent, paste, not []*pane }) {
	for _, p := range a.members() {
		switch {
		case p.cli && p.tile != nil && p.state != ended:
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
	if p.role == worker {
		p.th.halt = false // also when an agent was about to stop it, the person has now
	}
	left, asked := a.leaveIt(p, lastTurnID, goOnID)
	if asked && p.state != working && !a.goesOn(p) && p.unfinished() == "" {
		return left
	}
	if p.state != working && (a.goesOn(p) || p.role != member && len(p.queue) > 0) {
		// It has not begun, or waits for its threads.
		a.unqueue(p)
		a.rests(p)
		if p.role == worker {
			p.say("You stopped this thread. Write to it to let it go on.")
		}
		if p.sess == nil || p.unfinished() == "" {
			return left
		}
	}
	if p.sess == nil {
		a.flash(p.Name + " is not running.")
		return nil
	}
	// It is told to stop whatever harness believes it is doing.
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
	return tea.Batch(left, a.sendStop(p))
}

// inTheWay reports whether something would be cut off if the tool ended now,
// and says what.
func (a *App) inTheWay(p *pane) bool {
	if p.unfinished() == "" {
		return false
	}
	with := a.press("stop")
	if p.cli {
		with = "its own key, usually Esc"
	}
	a.flash(p.inTheMiddle("Stop it first with " + with + "."))
	return true
}

// wakeUp does what the card in a tile that is not running offers.
func (a *App) wakeUp(p *pane) tea.Cmd {
	switch p.state {
	case held:
		// Files may be on their way into the folder that would be copied, and an
		// undo can be changing what the old copy counts from.
		if slices.ContainsFunc(a.panes, func(x *pane) bool { return x.moving }) {
			a.flash(onTheWay)
			return nil
		}
		// What was in the way of a copy can be gone by now.
		p.state = waiting
		p.tree, p.old = p.old, nil
		if p.role == worker {
			return a.prepare(p)
		}
		return a.planCopies(p)
	case missing, ended:
		if p.tile != nil {
			return a.again(p)
		}
		return a.start(p)
	case signedOut:
		if p.Login == nil {
			return nil
		}
		cmd := exec.Command(p.command, p.Login...)
		cmd.Dir, cmd.Env = p.dir, a.env
		stop := a.stop(p)
		gen := p.gen
		// While the tool has the terminal, and when that is over, nobody says
		// if the person is in a browser. What other agents do meanwhile comes
		// in at the end. A notification too many is better than none.
		away := func() tea.Msg { return awayMsg{} }
		return tea.Sequence(stop, away, tea.ExecProcess(cmd, func(err error) tea.Msg {
			// Whatever happened, starting it again shows the real state.
			return restartMsg{p, gen}
		}))
	}
	return nil
}

// again stops the tool and starts it once it has ended.
func (a *App) again(p *pane) tea.Cmd {
	stop := a.stop(p)
	gen := p.gen
	p.loading()
	return tea.Sequence(stop, func() tea.Msg { return restartMsg{p, gen} })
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
	if p.state == waiting || p.state == held {
		return a.wakeUp(p)
	}
	a.unqueue(p)
	p.moveOn()
	if p.role == planner && !p.stopAt.IsZero() {
		a.rests(p) // the person stopped it, and that still holds
	}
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
	stop := a.stop(p)
	gen := p.gen
	p.id, p.newID, p.latest, p.used, p.gift = "", false, false, false, nil
	p.loading()
	a.forget(p)
	a.save()
	return tea.Sequence(stop, func() tea.Msg { return restartMsg{p, gen} })
}

func (a *App) switchView(p *pane) tea.Cmd {
	if p.role != member {
		a.flash("This only works in the built-in view, because harness has to see when it is done.")
		return nil
	}
	if p.Start == nil {
		a.flash(p.Name + " only runs in its own CLI. harness never drives it.")
		return nil
	}
	if p.state == waiting || p.state == held {
		a.flash("Start it first.")
		return nil
	}
	if a.inTheWay(p) {
		return nil
	}
	a.keepID(p)
	a.unqueue(p)
	if p.cli {
		if p.newID && !p.used {
			p.id = "" // nothing was said in it
		}
		p.newID = false
		p.latest = p.id == "" && p.used
		if p.used {
			p.say("Back in the built-in view. Anything you said in " + p.Name + "'s own CLI is remembered, but not shown here.")
		}
	}
	stop := a.stop(p)
	gen := p.gen
	p.cli = !p.cli
	p.loading()
	return tea.Sequence(stop, func() tea.Msg { return restartMsg{p, gen} })
}

// modeMsg says that a tool could not even be told about another mode.
type modeMsg struct {
	p   *pane
	err error
}

// nextMode is the mode the person chose last. A tool can take it on later
// than that, at the end of its turn. Until then the tile shows the real one.
func (p *pane) nextMode() provider.Mode {
	return cmp.Or(p.chosen, p.mode)
}

func (a *App) switchMode(p *pane) tea.Cmd {
	switch p.role {
	case planner:
		a.flash("The orchestrator only reads, so there is nothing it could do without asking.")
		return nil
	case worker:
		a.flash("Threads always ask first.")
		return nil
	}
	if p.cli {
		a.flash("Change this inside " + p.Name + "'s own CLI.")
		return nil
	}
	if p.sess == nil {
		a.flash("Start " + p.Name + " first.")
		return nil
	}
	set := func(m provider.Mode) tea.Cmd {
		s := p.sess
		p.chosen = m
		return func() tea.Msg {
			if err := s.SetMode(m); err != nil {
				return modeMsg{p, err}
			}
			return nil
		}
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

// modelMsg says that asking for another model failed.
type modelMsg struct {
	p   *pane
	gen int
	err error
}

// refused goes back to the model from before, so neither the screen nor the
// next start claims one that is not in use.
func (a *App) refused(p *pane, model, why string) tea.Cmd {
	p.want, p.model = p.wanted, p.had
	if model != "" {
		p.model = model
	}
	p.fail("The model did not change: " + textsafe.Line(why))
	return a.remember(p)
}

const nowIn = "  (now)"

// modelChoices are models to choose from, and which of them p uses now. That one
// is always there, also when the tool does not list it, and stands for what the
// person chose. Without p none is in use.
func modelChoices(models []provider.Model, p *pane) (out []choice, at int) {
	at = -1
	var now *provider.Model
	if p != nil {
		now = p.modelNow()
	}
	for i, m := range models {
		c := choice{label: textsafe.Line(cmp.Or(m.Name, m.ID)), about: textsafe.Line(m.About), value: m.ID}
		if m.Default && m.ID != "default" {
			c.label += ", its default"
		}
		if now != nil && m.ID == now.ID {
			c.label += nowIn
			at = i
		}
		out = append(out, c)
	}
	if p != nil && at < 0 {
		label := cmp.Or(textsafe.Line(p.model), textsafe.Line(p.want), "Its default model") + nowIn
		out = slices.Insert(out, 0, choice{label: label, value: p.want})
	}
	return out, max(0, at)
}

func (a *App) pickModel(p *pane) {
	switch {
	case p.role == planner:
		a.pickLead()
		return
	case p.cli:
		a.flash("Choose the model inside " + p.Name + "'s own CLI, usually with /model.")
		return
	}
	models := a.modelsOf(p.Key)
	if len(models) == 0 && p.want == "" {
		a.flash(p.Name + " has not said which models it has.")
		return
	}
	list, at := modelChoices(models, p)
	if len(models) == 0 { // it may be this model that keeps it from starting
		list = append(list, choice{label: "Its default model"})
	}
	text := staysChosen
	if p.role == worker {
		text = "This is only for this thread."
	}
	a.open(&dialog{
		title: "Model for " + p.Name, body: a.para(text), items: list, sel: at,
		pick: func(c choice) tea.Cmd { return a.picked(p, c, c.value) },
	})
}

// picked takes what the person chose from such a list. A tool that runs keeps
// the model it is on, so Enter changes nothing.
func (a *App) picked(p *pane, c choice, model string) tea.Cmd {
	if strings.HasSuffix(c.label, nowIn) && model == p.want && (p.state == ready || p.state == working) {
		return a.remember(p)
	}
	return a.setModel(p, model)
}

// setModel changes the model of a tile. A tool that does not run gets it with
// its next start. When it could not start, that is now: the last model may have
// been the reason.
func (a *App) setModel(p *pane, model string) tea.Cmd {
	p.wanted, p.had = p.want, p.model
	p.want, p.model = model, model
	keep := a.remember(p)
	switch s, gen := p.sess, p.gen; {
	case p.state == starting, p.state == ended, p.state == missing:
		return tea.Batch(keep, a.again(p))
	case s != nil:
		return tea.Batch(keep, func() tea.Msg {
			if err := s.SetModel(model); err != nil {
				return modelMsg{p, gen, err}
			}
			return nil
		})
	}
	return keep
}

// askQuit quits, after a question when that would cut something off.
func (a *App) askQuit() tea.Cmd {
	open := a.cutOffNow()
	if err := a.saver.trouble(); err != nil {
		open = append(open, "This session could not be saved, so it can't be opened again as it is now: "+err.Error())
	}
	if len(open) == 0 {
		return tea.Quit
	}
	// By itself this is no reason to ask. It would come at every end, and then
	// nobody reads it when it matters. The first row says it all the time.
	for _, p := range a.unseen() {
		open = append(open, "harness can't see if "+p.Name+" is done in its own CLI. Look there first.")
	}
	a.open(&dialog{
		title: "Quit now?",
		body:  a.para(open...),
		items: []choice{{label: "Stay"}, {label: "Stop and quit", about: "The conversation and the changes so far are kept", value: "quit"}},
		pick: func(c choice) tea.Cmd {
			if c.value == "quit" {
				return tea.Quit
			}
			return nil
		},
	})
	return nil
}

// foldersMsg brings the projects harness knows of.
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
	d := &dialog{title: "Which project?", hint: "Type to search, or type a path", cancel: func() tea.Cmd { return tea.Quit }}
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
