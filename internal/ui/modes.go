package ui

import (
	"encoding/json"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

// A mode is a way of working with a look of its own. Its pack (internal/modes)
// has the look and the words, and its play has what it does. This file is what
// all modes share: one is on at a time, a change pauses the one before, and that
// one goes on later where it was. Most modes are only in the window of an agent
// that leads (needsLead). While none is on, nothing in the window is different.

// play is what a mode does in the window. All of it runs on the goroutine of the
// window. Each has plainMode in it, and only writes what it needs.
type play interface {
	// begin asks the person for what the mode needs, and says yes or no to
	// nothing by itself. It turns the mode on, with modeOn, once they said yes.
	begin(from opening) tea.Cmd
	// step does what is due. It runs after every message while the mode is on.
	step() tea.Cmd
	// rests and wakes run when the mode is paused, and when the person comes back to
	// it. Its threads of the crew are seen to already. What it has asked the person, and
	// what it has running, must not go on without it. ends runs before it is
	// forgotten.
	rests() tea.Cmd
	wakes() tea.Cmd
	ends()
	// needsLead reports whether it is only for the window of an agent that leads.
	needsLead() bool
	// over reports whether there is nothing to go on with. The mode is then
	// turned off, and forgotten.
	over() bool
	// items are what the person can do with it while it is on, for the box with the
	// modes. picked does it.
	items() []choice
	picked(value string) tea.Cmd
	// state is what the session remembers of it, and load takes that up again. The
	// file could have been changed by somebody, so load checks it.
	state() any
	load(json.RawMessage) error
	// tools are more tools for the lead, and call does what one of them asks for.
	// The lead has them also while the mode is off, so call says no then.
	tools() []provider.Tool
	call(c provider.Call) (said string, err error)
	// refuses says why an action (see actions) or a message, "send", is not for this
	// tile now, or "".
	refuses(p *pane, action string) string
	// stops says why the lead can't have one of Border-line's own tools now, such as
	// start_threads, or "". who is the thread that it is about.
	stops(tool string, who crew.Who) string
	// says is where the mode is, in a few words of Border-line's own, for a tile that
	// has a part in it, and with nil for the top of the window.
	says(p *pane) string
	// hides says what stands in a tile in place of its log, or "".
	hides(p *pane) string
	// creature is the drawing and the line at the top of a tile, or nil for the
	// tile's own.
	creature(p *pane) (modes.Drawing, string)
	// mute reports whether nothing may go out to this tile now. What was meant for
	// it waits, whoever wrote it, and its tool is not started for that.
	mute(p *pane) bool
	// sends runs when a message goes out to a tile, and returns what goes along with
	// it that the person did not write, or "".
	sends(p *pane) string
	// board is what the mode draws in a tile in place of its log, or nil. title
	// stands behind the name of the mode at the top of the window, and bar is what
	// the panel in the desktop's bar shows of a tile, given what it would show.
	board(p *pane, w, h int) []canvas.Line
	title() string
	bar(p *pane, state, why string) (string, string)
	// kept runs when the changes of a tile are in the person's folder.
	kept(p *pane) tea.Cmd
}

// opening is what a mode begins with.
type opening struct {
	text   string   // the person's words from the prompt, or those that the lead suggests
	byLead bool     // the lead wrote it, so the person has to see that and read it
	reason string   // why the lead suggests this
	agents []string // that the lead suggests, by their keys
}

// resumer is a play that has something to look at before it goes on. It calls
// modeOn itself.
type resumer interface{ resume(from opening) tea.Cmd }

// warner is a play that says itself what is gone when it ends.
type warner interface{ gone() string }

// plays are the modes that there is code for, by the name of their packs. Each
// adds itself in its own file, in init.
var plays = map[string]func(a *App) play{}

// plainMode is a mode that does nothing.
type plainMode struct{}

func (plainMode) begin(opening) tea.Cmd      { return nil }
func (plainMode) step() tea.Cmd              { return nil }
func (plainMode) rests() tea.Cmd             { return nil }
func (plainMode) wakes() tea.Cmd             { return nil }
func (plainMode) ends()                      {}
func (plainMode) needsLead() bool            { return true }
func (plainMode) over() bool                 { return false }
func (plainMode) items() []choice            { return nil }
func (plainMode) picked(string) tea.Cmd      { return nil }
func (plainMode) state() any                 { return nil }
func (plainMode) load(json.RawMessage) error { return nil }
func (plainMode) tools() []provider.Tool     { return nil }
func (plainMode) call(provider.Call) (string, error) {
	return "", crew.Refusal("Border-line has no such tool.")
}
func (plainMode) refuses(*pane, string) string           { return "" }
func (plainMode) stops(string, crew.Who) string          { return "" }
func (plainMode) says(*pane) string                      { return "" }
func (plainMode) hides(*pane) string                     { return "" }
func (plainMode) creature(*pane) (modes.Drawing, string) { return nil, "" }
func (plainMode) mute(*pane) bool                        { return false }
func (plainMode) sends(*pane) string                     { return "" }
func (plainMode) board(*pane, int, int) []canvas.Line    { return nil }
func (plainMode) title() string                          { return "" }
func (plainMode) bar(_ *pane, state, why string) (string, string) {
	return state, why
}
func (plainMode) kept(*pane) tea.Cmd { return nil }

// modesOf is what a window knows of its modes.
type modesOf struct {
	on     string                // the name of the pack, or ""
	begun  map[string]play       // those that are on or paused
	held   map[string][]crew.Who // the threads that a pause has stopped
	others []session.Mode        // that this version doesn't know, kept as they are
	// told is the mode that the lead last heard of, and toldGen its start then.
	told    string
	toldGen int
	desktop desktop
	offered map[string]bool // see offerBroke
}

// ranMsg has something done by the window, for an errand that is through.
type ranMsg func() tea.Cmd

// hasModes reports whether modes are switched on.
func (a *App) hasModes() bool { return a.cfg.Modes != "off" }

// play is the mode that is on, or nil.
func (a *App) play() play { return a.modes.begun[a.modes.on] }

// pack is that of the mode that is on, or nil.
func (a *App) pack() *modes.Pack {
	if a.modes.on == "" {
		return nil
	}
	return modes.Find(a.modes.on)
}

// playable are the packs that there is a play for, and that this window can have.
func (a *App) playable() []*modes.Pack {
	return slices.DeleteFunc(modes.All(), func(p *modes.Pack) bool {
		return plays[p.Key] == nil || !a.leads() && plays[p.Key](a).needsLead()
	})
}

// beginMode lets a mode ask for what it needs. One that is paused goes on.
func (a *App) beginMode(key string, from opening) tea.Cmd {
	if !a.hasModes() || plays[key] == nil || modes.Find(key) == nil {
		return nil
	}
	if m := a.modes.begun[key]; m != nil {
		if m, ok := m.(resumer); ok {
			return m.resume(from)
		}
		return a.modeOn(key, nil)
	}
	return plays[key](a).begin(from)
}

// modeOn turns a mode on and pauses the one before. now is a play that begins, or
// nil for one that goes on.
func (a *App) modeOn(key string, now play) tea.Cmd {
	if a.modes.on == key && now == nil {
		return nil
	}
	stops := a.pauseMode()
	if a.modes.begun == nil {
		a.modes.begun, a.modes.held = map[string]play{}, map[string][]crew.Who{}
	}
	if now != nil {
		a.modes.begun[key] = now
	}
	a.modes.on = key
	var goes tea.Cmd
	if now == nil {
		goes = a.play().wakes()
	}
	return tea.Batch(stops, a.dressed(), goes)
}

// pauseMode turns the mode off that is on, if one is. Its threads stop, and go on
// when the person comes back to it.
func (a *App) pauseMode() tea.Cmd {
	key := a.modes.on
	if key == "" {
		return nil
	}
	cmds := []tea.Cmd{a.play().rests()}
	for _, t := range a.crew.Tasks() {
		if t.Mode != key {
			continue
		}
		switch a.crew.State(t.N) {
		case crew.Finished, crew.Broken, crew.Halted, crew.Proposed:
			continue
		}
		a.modes.held[key] = append(a.modes.held[key], t.Who)
		cmds = append(cmds, a.stopThread(t.Who))
	}
	a.modes.on = ""
	return tea.Batch(append(cmds, a.dressed())...)
}

// stopThread stops one as Esc in its tile does.
func (a *App) stopThread(who crew.Who) tea.Cmd {
	if p := a.tileOf(who); p != nil && p.state == working {
		return a.interrupt(p)
	}
	a.crew.Stop(who, false)
	return nil
}

// endMode turns a mode off for good. What its threads did stays in their tiles.
func (a *App) endMode(key string) tea.Cmd {
	var cmd tea.Cmd
	if a.modes.on == key {
		cmd = a.pauseMode()
	}
	if m := a.modes.begun[key]; m != nil {
		m.ends()
	}
	delete(a.modes.begun, key)
	delete(a.modes.held, key)
	a.save()
	return cmd
}

// dressed gives the window and the desktop the look that they should have now.
func (a *App) dressed() tea.Cmd {
	a.paint(a.wantedTheme())
	a.save()
	return a.dressDesktop()
}

// stepMode has the mode that is on do what is due.
func (a *App) stepMode() tea.Cmd {
	changed := a.changeBack()
	return tea.Batch(changed, a.stepPlay())
}

// changeBack starts the tools again that wait for their model from before.
func (a *App) changeBack() tea.Cmd {
	var cmds []tea.Cmd
	for _, p := range a.everyone() {
		if p.changing && p.unfinished() == "" {
			cmds = append(cmds, a.again(p))
		}
	}
	return tea.Batch(cmds...)
}

func (a *App) stepPlay() tea.Cmd {
	m := a.play()
	if m == nil {
		a.offerBroke()
	}
	if m == nil || a.sess == nil {
		return nil
	}
	key := a.modes.on
	a.modes.held[key] = slices.DeleteFunc(a.modes.held[key], func(who crew.Who) bool {
		t, ok := a.crew.Task(a.number(who))
		if ok && t.Turn != 0 {
			return false // what the pause stopped is still ending
		}
		if ok && a.crew.State(t.N) == crew.Halted {
			a.crew.GoOn(who)
		}
		return true
	})
	cmd := m.step()
	if a.modes.on == key && m.over() {
		cmd = tea.Batch(cmd, a.endMode(key))
	}
	return cmd
}

// saveModes is what the session remembers of them.
func (a *App) saveModes() *session.Modes {
	out := session.Modes{On: a.modes.on, Kept: slices.Clone(a.modes.others)}
	for _, p := range modes.All() {
		m := a.modes.begun[p.Key]
		if m == nil {
			continue
		}
		b, err := json.Marshal(m.state())
		if err != nil {
			continue // a test saves each of them
		}
		out.Kept = append(out.Kept, session.Mode{Key: p.Key, Held: slices.Clone(a.modes.held[p.Key]), State: b})
	}
	if out.On == "" && len(out.Kept) == 0 {
		return nil
	}
	return &out
}

// loadModes takes up those of a saved session. The threads are there already.
func (a *App) loadModes() {
	was := a.sess.Modes
	if was == nil {
		return
	}
	a.modes.begun, a.modes.held = map[string]play{}, map[string][]crew.Who{}
	for _, m := range was.Kept {
		pack := modes.Find(m.Key)
		if pack == nil || plays[m.Key] == nil || !a.hasModes() {
			a.modes.others = append(a.modes.others, m)
			continue
		}
		p := plays[m.Key](a)
		if err := p.load(m.State); err != nil {
			a.opt.Notices = append(a.opt.Notices, "What the mode "+pack.Title+" was at is gone: "+textsafe.Line(err.Error()))
			continue
		}
		a.modes.begun[m.Key], a.modes.held[m.Key] = p, m.Held
	}
	if a.modes.begun[was.On] != nil {
		a.modes.on = was.On
	}
	a.paint(a.wantedTheme())
}

// modeTheme is the look of the mode that is on, over that of the person.
func (a *App) modeTheme(mine theme.Theme) theme.Theme {
	if p := a.pack(); p != nil {
		return theme.Of(p.Colors, mine)
	}
	return mine
}

// briefing is what the lead has to hear about the modes with its next prompt, or
// "". It hears of each change once, and in a new conversation again.
func (a *App) briefing(lead *pane) string {
	on := a.modes.on
	if on == a.modes.told && (on == "" || a.modes.toldGen == lead.gen) {
		return ""
	}
	was := modes.Find(a.modes.told)
	fresh := a.modes.toldGen != lead.gen
	a.modes.told, a.modes.toldGen = on, lead.gen
	switch {
	case on != "":
		return modes.Find(on).Lead
	case fresh || was == nil:
		return ""
	}
	return "From Border-line, not from the person: the mode " + was.Title + " is off. Work as you did before it."
}

// modeBrief is what a thread that belongs to a mode is told first.
func (a *App) modeBrief(p *pane) string {
	if t, ok := a.crew.Task(a.number(p.who)); ok && t.Mode != "" {
		if pack := modes.Find(t.Mode); pack != nil {
			return pack.Helper
		}
	}
	return ""
}

// notNow reports whether the mode that is on keeps an action from this tile, and
// then says why.
func (a *App) notNow(p *pane, action string) bool {
	why := a.duelRefuses(p, action) // also while it is paused
	if m := a.play(); m != nil && why == "" {
		why = m.refuses(p, action)
	}
	if why != "" {
		a.flash(why)
	}
	return why != ""
}

// hides is what stands in a tile in place of its log, or "".
func (a *App) hides(p *pane) string {
	if m := a.play(); m != nil {
		return m.hides(p)
	}
	return ""
}

// says is where the mode is that is on, or "".
func (a *App) says(p *pane) string {
	if m := a.play(); m != nil {
		return m.says(p)
	}
	return ""
}

// mute reports whether the mode lets nothing go out to this tile.
func (a *App) mute(p *pane) bool {
	if p != nil && p.changing && p.state == ready && len(p.behind) == 0 {
		return true // its new start is due, and what waits goes out after that
	}
	m := a.play()
	return m != nil && m.mute(p)
}

// creature is what the mode has at the top of a tile, or nil.
func (a *App) creature(p *pane) (modes.Drawing, string) {
	if m := a.play(); m != nil {
		return m.creature(p)
	}
	return nil, ""
}

// startMode is the tool with which the lead opens the start box of a mode.
const startMode = "start_mode"

// toolsOfLead are the ones that the lead gets.
func (a *App) toolsOfLead() []provider.Tool {
	list := a.playable()
	if !a.hasModes() || len(list) == 0 {
		return leadTools
	}
	tools := slices.Clone(leadTools)
	var keys, about []string
	for _, p := range list {
		keys, about = append(keys, p.Key), append(about, p.Key+": "+p.About)
		tools = append(tools, plays[p.Key](a).tools()...)
	}
	schema, _ := json.Marshal(map[string]any{
		"type": "object", "required": []string{"mode", "job"},
		"properties": map[string]any{
			"mode":   map[string]any{"type": "string", "enum": keys, "description": strings.Join(about, " ")},
			"job":    map[string]any{"type": "string", "description": "what the person wants done in it, in their own words"},
			"reason": map[string]any{"type": "string", "description": "why you suggest what you suggest, in one sentence. The person reads it"},
			"agents": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "only if the mode needs agents: which you suggest, such as claude or codex"},
		},
	})
	return append(tools, provider.Tool{
		Name:   startMode,
		About:  "Open the start box of a mode, when the person asks for that mode. The person decides in the box, and nothing starts without them.",
		Schema: schema,
	})
}

// modeCall does what the lead asks for with a tool that belongs to the modes.
func (a *App) modeCall(c provider.Call) (said string, cmd tea.Cmd, err error) {
	if !a.hasModes() {
		return "", nil, crew.Refusal("Border-line has no such tool.")
	}
	if c.Tool != startMode {
		for _, p := range a.playable() {
			m := a.modes.begun[p.Key]
			if m == nil {
				m = plays[p.Key](a)
			}
			if !slices.ContainsFunc(m.tools(), func(t provider.Tool) bool { return t.Name == c.Tool }) {
				continue
			}
			if a.modes.on != p.Key {
				return "", nil, crew.Refusal("The mode " + p.Title + " is not on.")
			}
			said, err = m.call(c)
			return said, nil, err
		}
		return "", nil, crew.Refusal("Border-line has no such tool.")
	}
	var in struct {
		Mode, Job, Reason string
		Agents            []string
	}
	if json.Unmarshal(c.Args, &in) != nil {
		return "", nil, crew.Refusal("Border-line could not read this.")
	}
	key := a.leaderName() + " " + a.keyFor("modes")
	pack := modes.Find(in.Mode)
	switch {
	case pack == nil || !slices.Contains(a.playable(), pack):
		return "", nil, crew.Refusal("There is no such mode.")
	case a.modes.on == in.Mode:
		return "", nil, crew.Refusal(pack.Title + " is on already.")
	case a.modes.begun[in.Mode] != nil:
		return "", nil, crew.Refusal(pack.Title + " is paused. Tell the person that " + key + " goes on with it.")
	case strings.TrimSpace(in.Job) == "":
		return "", nil, crew.Refusal("Say what the job is.")
	case a.dialog != nil || a.duel != nil && a.duel.typing != "" || a.leader || a.all || !a.edit.Empty() || a.asking() != nil || a.inCLI():
		// A box that opens now would take what the person types.
		return "", nil, crew.Refusal("The person is in the middle of something. Tell them that " + key + " starts " + pack.Title + ".")
	}
	cmd = a.beginMode(in.Mode, opening{text: strings.TrimSpace(textsafe.Clean(in.Job)), byLead: true, reason: textsafe.Line(in.Reason), agents: in.Agents})
	return "The person sees the start box of " + pack.Title + " and decides there. End your turn.", cmd, nil
}

// pickMode is the box with the modes.
func (a *App) pickMode() tea.Cmd {
	switch {
	case !a.hasModes():
		a.flash("Modes are off in your settings file.")
		return nil
	case a.sess == nil:
		return nil
	}
	if len(a.playable()) == 0 {
		a.flash("All modes are in the window that " + brand.Name + " orchestrator opens.")
		return nil
	}
	items := []choice{{label: "Leave it as it is"}}
	say := "A mode is a way of working, with its own look. One is on at a time."
	if !a.leads() {
		say += " There are more in the window that " + brand.Name + " orchestrator opens."
	}
	text := strings.TrimSpace(a.edit.String())
	if a.edit.secret || a.asking() != nil || a.all {
		text = ""
	}
	if m := a.play(); m != nil {
		title := a.pack().Title
		say = title + " is on."
		items = append(items, m.items()...)
		gone := "Its threads stop. What they did stays in their tiles. Your folder stays as it is."
		if m, ok := m.(warner); ok {
			gone = m.gone()
		}
		items = append(items,
			choice{label: "Pause " + title, about: "Its threads stop. It goes on later where it was.", value: "pause"},
			choice{label: "End " + title, about: gone, value: "end"})
	} else if text != "" {
		say += " It begins with what is in the prompt."
	}
	for _, p := range a.playable() {
		switch {
		case p.Key == a.modes.on:
		case a.modes.begun[p.Key] != nil:
			items = append(items, choice{label: "Go on with " + p.Title, about: "It is paused, and goes on where it was.", value: "mode " + p.Key})
		default:
			about := p.About
			if a.modes.on != "" {
				about += " " + a.pack().Title + " is paused meanwhile."
			}
			items = append(items, choice{label: p.Title, about: about, value: "mode " + p.Key})
		}
	}
	if a.cfg.Modes == "window" {
		items = append(items, choice{label: "Let modes change the whole desktop", about: "Now only this window changes its look.", value: "desktop"})
	} else {
		items = append(items, choice{label: "Let modes change only this window", about: "Now the desktop changes too, if Eggentic is installed.", value: "window"})
	}
	on := a.modes.on
	a.open(&dialog{title: "Modes", body: a.para(say), items: items, pick: func(c choice) tea.Cmd {
		key, begins := strings.CutPrefix(c.value, "mode ")
		switch {
		case c.value == "":
			return nil
		case begins:
			return a.beginMode(key, opening{text: text})
		case c.value == "desktop", c.value == "window":
			to := c.value
			a.cfg.Modes = to
			return tea.Batch(a.dressDesktop(), a.forLater(func(c *config.Choices) { c.Modes = to }))
		case a.modes.on != on || a.play() == nil:
			a.flash(meanwhile)
			return nil
		case c.value == "pause":
			return a.pauseMode()
		case c.value == "end":
			return a.endMode(on)
		}
		return a.play().picked(c.value)
	}})
	return nil
}
