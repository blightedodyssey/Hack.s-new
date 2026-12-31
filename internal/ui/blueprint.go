package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/blueprint"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/check"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/grill"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/sheet"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// Blueprint is a living map of the project. The agent that leads draws it, the person
// says yes to it, and then picks a part to have built. internal/blueprint has the map
// and says how each part stands. This file has what goes on around it, blueprint_map.go
// draws it, and blueprint_part.go is what the person can do with a part.
//
// The lead only draws: as long as the mode is on it changes no file and gives out no
// work. The map is the project's and has a file of its own. What only this window has
// to remember, such as a map that has no yes yet, is in the session.

const mapKey = "blueprint"

func init() { plays[mapKey] = func(a *App) play { return &mapMode{a: a} } }

// The steps of a map.
const (
	drawing = "drawing" // the agent is at it
	looks   = "looks"   // the person looks at it, and has not said yes
	living  = "living"  // it is the map of the project
)

// mapState is what the session remembers.
type mapState struct {
	Root  string         `json:"root"`
	Step  string         `json:"step"`
	From  string         `json:"from,omitempty"`  // what it begins from, for the agent
	Draft *blueprint.Map `json:"draft,omitempty"` // until the yes
	// Wants is a change that the agent has drawn up, and waits for a yes.
	Wants *blueprint.Map `json:"wants,omitempty"`
	Why   string         `json:"why,omitempty"`
	For   string         `json:"for,omitempty"` // the mark of the map that it was drawn up for
	// Known is the map that the project had when this one was begun. The person has
	// been told that it goes.
	Known string `json:"known,omitempty"`
}

type mapMode struct {
	plainMode
	a *App
	s mapState

	m      *blueprint.Map // the one of the project, once it is open here
	lock   *blueprint.Lock
	shut   string // why it can't be opened here now
	viewed bool   // another window has it, and this one only looks

	files  map[string]string      // in the person's folder, when it was last looked at
	copies map[int]blueprint.Copy // the same for the copies of threads that are done
	due    bool                   // somebody has to look again
	busy   bool                   // it is being looked at
	noLook string                 // why that failed

	trials map[int]*checking // the check of a thread's work
	proves int               // proofs on their way

	later []tea.Cmd
	gen   int // goes up with each pause: what was begun before is void
	told  string
	toldN int // the start of the lead that was told

	box   *dialog // the map on the screen
	on    int     // the part whose smaller map that is, or 0
	from  time.Time
	drawn bool         // the paper was drawn once
	fills map[int]bool // parts that were built since the person last saw the map
	was   map[int]blueprint.Is
}

// The names of the tools that the lead has.
const (
	changeMap = "change_map"
	doneMap   = "done_drawing"
	nextPart  = "suggest_part"
	sayWhy    = "explain_light"
)

var mapTools = []provider.Tool{
	{
		Name: changeMap,
		About: "Put parts on the map of the project, change them or take them out. All of it is done or nothing. While you draw the map for the first time it is done at once. " +
			"After that the person sees each change as before and after, and says yes or no. End your turn then.",
		Schema: json.RawMessage(`{"type":"object","properties":{"why":{"type":"string","description":"why, in one sentence. The person reads it"},` +
			`"set":{"type":"array","items":{"type":"object","properties":{"part":{"type":"integer","description":"the number of a part that is there. Leave it out for a new one. What you leave out of a part that is there stays as it is"},` +
			`"name":{"type":"string","description":"a few plain words, no coder words"},"for":{"type":"string","description":"what it is for, in one sentence that somebody who can't read code understands"},` +
			`"files":{"type":"array","items":{"type":"string"},"description":"files and folders that belong to it, from the top of the project, also those that are still to be made. No two parts have the same one"},` +
			`"needs":{"type":"array","items":{"type":"string"},"description":"names of the parts that have to be there first"},` +
			`"done_when":{"type":"string","description":"how we know that it is done: something that can be checked"},` +
			`"check":{"type":"string","description":"one line for sh that checks that, from the opened folder. It passes when its exit code is 0. Leave it out when only the person can see it"},` +
			`"follows":{"type":"array","items":{"type":"integer"},"description":"the numbers of the decisions on the answer sheet that it follows, if there is one"},` +
			`"not_sure":{"type":"string","description":"if you can't tell what old code is for: why. Don't make up a purpose"},` +
			`"inside":{"type":"string","description":"the name of the part whose smaller map it is on. One map has at most 12 boxes"}}}},` +
			`"take_out":{"type":"array","items":{"type":"integer"},"description":"numbers of parts"}}}`),
	},
	{
		Name:  doneMap,
		About: "Say that the map is drawn. Border-line checks it, and shows it to the person. End your turn after it.",
		Schema: json.RawMessage(`{"type":"object","properties":{"not_covered":{"type":"array","items":{"type":"integer"},"description":"the numbers of decisions on the answer sheet that no part follows"},` +
			`"next":{"type":"string","description":"the name of the part that you would build first"},"why":{"type":"string","description":"why that one, in one sentence"}}}`),
	},
	{
		Name:   nextPart,
		About:  "Say which part you would build next, and why. The person sees it on the map, and may pick another one.",
		Schema: json.RawMessage(`{"type":"object","required":["part","why"],"properties":{"part":{"type":"integer"},"why":{"type":"string","description":"one sentence"}}}`),
	},
	{
		Name:   sayWhy,
		About:  "Explain to the person why something on the map doesn't fit. The light stays on: only they decide what becomes of it.",
		Schema: json.RawMessage(`{"type":"object","required":["part","text"],"properties":{"part":{"type":"integer","description":"the number of the part, or 0 for files that belong to no part"},"text":{"type":"string","description":"one or two plain sentences"}}}`),
	},
}

func (m *mapMode) tools() []provider.Tool { return mapTools }
func (m *mapMode) keepsOwn() bool         { return true }
func (m *mapMode) close()                 { m.lock.Release(); m.lock = nil }
func (m *mapMode) ends()                  { m.close() }

func (m *mapMode) gone() string {
	if m.s.Step != living {
		return "The map that has no yes yet is gone then. Your folder stays as it is."
	}
	return "The map of your project stays. What its threads did stays in their tiles."
}

// theMap is the one that everything is about now: the draft, or that of the project. It
// is nil while another window has it.
func (m *mapMode) theMap() *blueprint.Map {
	if m.s.Step == living {
		return m.m
	}
	return m.s.Draft
}

// drawsMap reports whether this is the tile of the lead while the mode is on.
func (a *App) drawsMap(p *pane) bool { return p != nil && a.isLead(p) && a.mapper() != nil }

// mapper is the play while it is on, or nil.
func (a *App) mapper() *mapMode {
	if m, ok := a.play().(*mapMode); ok {
		return m
	}
	return nil
}

const onlyParts = "The agent that leads only draws the map, so nothing goes from here into your folder. The work of a part goes there from its box on the map."

// begin asks what the map begins from, unless that is clear.
func (m *mapMode) begin(o opening) tea.Cmd {
	a := m.a
	if a.cantDraw(o) {
		return nil
	}
	d := &dialog{title: "Blueprint", body: a.para("Looking at your folder…"), late: true}
	a.open(d)
	dir := a.dir
	return a.errands.do(func() tea.Msg {
		root, err := worktree.Root(dir)
		return ranMsg(func() tea.Cmd {
			if err != nil {
				a.found(d, dialog{body: a.para("A map needs a git project, because each part is built in a copy of its own: " + err.Error() + ".")})
				return nil
			}
			if a.dialog == d {
				a.dialog = nil
				m.s.Root = root
				m.choose(o)
			}
			return nil
		})
	})
}

// cantDraw reports, and says, what keeps the lead from drawing now.
func (a *App) cantDraw(o opening) bool {
	p := a.tileOf(crew.Lead)
	switch {
	case p == nil:
	case p.NoReview || p.cli:
		a.flash(p.Name + " can't draw a map, because it can't be kept from writing.")
	case !p.usable():
		a.flash("Start " + p.Name + " first.")
	case !o.byLead && !onlyAModeAsks(p) && a.inTheWay(p):
	case a.threadsGoOn():
		a.flash(threadsFirst)
	case !a.cfg.Worktrees:
		a.flash("A map needs copies of your project. They are off in your settings file.")
	default:
		return false
	}
	return true
}

// onlyAModeAsks reports whether nothing goes on in a tile but a question of a mode,
// which goes when the mode does and cuts nothing off.
func onlyAModeAsks(p *pane) bool {
	return !p.busy() && len(p.behind) == 0 && !slices.ContainsFunc(p.asks, func(k *ask) bool {
		return !strings.HasPrefix(k.id, "map ") && !strings.HasPrefix(k.id, "grill ")
	})
}

// choose is the box with what a map can begin from.
func (m *mapMode) choose(o opening) {
	a := m.a
	old, err := blueprint.Read(m.s.Root)
	switch {
	case errors.Is(err, blueprint.ErrBroken):
		m.broken(o)
		return
	case err != nil:
		a.open(&dialog{title: "Blueprint", body: a.para("The map of this project can't be opened: " + err.Error() + "."), items: []choice{{label: "Close"}}})
		return
	case o.text != "" || o.sheet != nil:
		m.startBox(o, old != nil)
		return
	}
	items := []choice{{label: "Not now"}}
	if old != nil {
		items = append(items, choice{label: "Open the map of this project", about: plural(len(old.Parts), "part") + ". The agent does nothing for that.", value: "open"})
	}
	from := a.lastSheet()
	if from != nil {
		items = append(items, choice{label: "Draw one from the answer sheet of Grill", value: "sheet"})
	}
	items = append(items, choice{label: "Draw one of the project as it is", value: "project"}, choice{label: "Draw one from my own words", value: "words"})
	a.open(&dialog{title: "What does the map begin from?", body: a.para("A map shows the parts of your project, what each one needs, and how you know that it is done. Nothing is built before you say yes to it."), items: items, pick: func(c choice) tea.Cmd {
		switch c.value {
		case "open":
			return m.openOld()
		case "sheet":
			o.sheet = from
			m.startBox(o, old != nil)
		case "project":
			m.startBox(o, old != nil)
		case "words":
			a.open(a.writing("What do you want to build?", "Say it in your own words. Messy is fine.", "What it is, and what it has to do", "Go on", "", func(text string) tea.Cmd {
				o.text = text
				m.startBox(o, old != nil)
				return nil
			}))
		}
		return nil
	}})
}

// lastSheet is the answer sheet that Grill has, or nil.
func (a *App) lastSheet() *sheet.Sheet {
	if g, ok := a.modes.begun["grill"].(*grillMode); ok && (g.g.Phase == grill.Ready || g.g.Phase == grill.Given) {
		s := g.g.Sheet()
		return &s
	}
	return nil
}

const toMap = "Blueprint then draws the parts of it, and you pick what is built first."

// sheetToMap begins a map with an answer sheet.
func (a *App) sheetToMap(s sheet.Sheet) tea.Cmd { return a.beginMode(mapKey, opening{sheet: &s}) }

// resume goes on after a pause, or begins a new map with what there is now.
func (m *mapMode) resume(o opening) tea.Cmd {
	switch {
	case m.a.cantDraw(o):
		return nil
	case o.text != "" || o.sheet != nil:
		next := &mapMode{a: m.a}
		return next.begin(o)
	}
	return m.a.modeOn(mapKey, nil)
}

// startBox shows what the map begins from, who draws it, and what never happens.
func (m *mapMode) startBox(o opening, had bool) {
	a := m.a
	p := a.tileOf(crew.Lead)
	if p == nil {
		return
	}
	var say []string
	switch {
	case o.sheet != nil:
		say = append(say, "The map begins from your answer sheet: "+orThis(textsafe.Line(o.sheet.What)))
		if u := o.sheet.Unfinished(); u != "" {
			say = append(say, "The sheet is not finished: "+u+".")
		}
	case o.byLead:
		say = append(say, "The map begins from what the agent that leads wrote down for you:", indent(textsafe.Clean(o.text)))
		if o.reason != "" {
			say = append(say, "It says why: "+o.reason)
		}
	case o.text != "":
		say = append(say, "The map begins from your words:", indent(textsafe.Typed(o.text)))
	default:
		say = append(say, "The map begins from the project as it is.")
	}
	say = append(say, "", p.Name+" draws it. It reads the project and asks you nothing it can find there.")
	if had || a.modes.begun[mapKey] != nil {
		say = append(say, "The map that this project has stays until you say yes to the new one.")
	}
	say = append(append(say, ""), modes.Find(mapKey).Rules...)
	a.open(&dialog{
		title: "Draw a map of this project?",
		body:  a.para(say...),
		items: []choice{{label: "Not now"}, {label: "Draw the map", value: "yes", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" || a.cantDraw(opening{}) {
				return nil
			}
			return m.draw(p, o)
		},
	})
}

func orThis(s string) string {
	if s == "" {
		return "it doesn't say in one sentence what it is."
	}
	return s
}

// draw turns the mode on and has the lead begin.
func (m *mapMode) draw(p *pane, o opening) tea.Cmd {
	a := m.a
	m.s = mapState{Root: m.s.Root, Step: drawing, Draft: blueprint.New(m.s.Root, o.sheet)}
	if old, _ := blueprint.Read(m.s.Root); old != nil {
		m.s.Known = old.ID
	}
	words := "Draw the map of this project."
	switch {
	case o.sheet != nil:
		m.s.From = "The person said yes to this answer sheet. The map has to follow it:\n\n" + o.sheet.Markdown()
		words = "Draw a map from my answer sheet."
	case o.byLead:
		m.s.From = "What the person wants, as you wrote it down and they said yes to it:\n\n" + o.text
		words = "Draw the map of what you wrote down for me."
	case o.text != "":
		m.s.From = "What the person wants, in their own words:\n\n" + o.text
		words = o.text
		if strings.TrimSpace(a.edit.String()) == words {
			a.edit.Clear()
		}
		a.edit.Remember(words)
	default:
		m.s.From = "The map is of the project as it is now. Every part has to be there already, unless the project itself says that it is still to come."
	}
	if old, ok := a.modes.begun[mapKey].(*mapMode); ok && old != m {
		if cmd := a.endMode(mapKey); cmd != nil {
			m.later = append(m.later, cmd)
		}
	}
	on := a.modeOn(mapKey, m)
	p.say(a.pack().Line("start", 0))
	return tea.Batch(on, a.tellAsker(p, words))
}

// openOld opens the map that the project has.
func (m *mapMode) openOld() tea.Cmd {
	m.s = mapState{Root: m.s.Root, Step: living}
	if m.openMap(); m.m == nil {
		return m.onlyView()
	}
	cmd := m.a.modeOn(mapKey, m)
	m.show(0, 0)
	return cmd
}

// onlyView shows the map while another window has it.
func (m *mapMode) onlyView() tea.Cmd {
	x, err := blueprint.Read(m.s.Root)
	if err != nil || x == nil {
		m.a.flash("The map can't be opened: " + m.shut)
		return nil
	}
	m.m, m.viewed, m.due = x, true, true
	m.show(0, 0)
	return m.look()
}

// openMap takes the map of the project for this window, and says in shut why not.
func (m *mapMode) openMap() {
	if m.m != nil && m.lock != nil {
		return
	}
	lock, err := blueprint.Take(m.s.Root)
	if err == nil {
		m.m, err = blueprint.Read(m.s.Root)
		if err == nil && m.m == nil {
			err = errors.New("its file is gone")
		}
		if err != nil {
			lock.Release()
			lock = nil
		}
	}
	m.lock, m.shut = lock, ""
	if err != nil {
		m.m, m.shut = nil, err.Error()+"."
	}
	m.due, m.was = true, nil
}

// broken asks what becomes of a file that can't be read.
func (m *mapMode) broken(o opening) {
	a := m.a
	a.open(&dialog{
		title: "The map of this project is broken",
		body:  a.para("Its file can't be read. Border-line keeps it beside the others, whatever you choose."),
		items: []choice{{label: "Not now"}, {label: "Take the last good one", value: "good"}, {label: "Draw a new one", value: "new"}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			lock, err := blueprint.Take(m.s.Root)
			if err != nil {
				a.flash("The map can't be opened: " + err.Error() + ".")
				return nil
			}
			at, good, err := blueprint.Rescue(m.s.Root, a.clock())
			if err == nil && good != nil && c.value == "good" {
				err = good.Save()
			}
			lock.Release()
			switch {
			case err != nil:
				a.flash("The broken file could not be put aside: " + err.Error())
				return nil
			case c.value == "good" && good == nil:
				a.flash("There is no good one. The broken file is " + filepath.Base(at) + " in Border-line's data folder.")
				m.startBox(o, false)
				return nil
			case c.value == "good" && a.mapper() == m:
				m.openMap()
				m.show(0, 0)
				return nil
			case c.value == "good":
				return m.openOld()
			}
			m.startBox(o, false)
			return nil
		},
	})
}

func (m *mapMode) state() any { return m.s }

func (m *mapMode) load(b json.RawMessage) error {
	if json.Unmarshal(b, &m.s) != nil || !filepath.IsAbs(m.s.Root) {
		return errors.New("it can't be read")
	}
	for _, x := range []*blueprint.Map{m.s.Draft, m.s.Wants} {
		if x != nil {
			if err := x.Valid(); err != nil {
				return err
			}
		}
	}
	switch m.s.Step {
	case drawing, looks:
		if m.s.Draft == nil {
			return errors.New("there is no map in it")
		}
	case living:
	default:
		return errors.New("it can't be read")
	}
	m.due = true
	return nil
}

func (m *mapMode) rests() tea.Cmd {
	m.gen++
	if lead := m.a.tileOf(crew.Lead); lead != nil {
		lead.asks = slices.DeleteFunc(lead.asks, func(k *ask) bool { return strings.HasPrefix(k.id, "map ") })
	}
	m.a.checks.drop(m.a)
	m.close()
	m.m, m.files, m.trials, m.busy, m.proves, m.due, m.told = nil, nil, nil, false, 0, true, ""
	return nil
}

// says is Border-line's own words only, because the bar shows them too.
func (m *mapMode) says(p *pane) string {
	if m.s.Step != living {
		if p != nil && !m.a.isLead(p) {
			return ""
		}
		return "drawing the map"
	}
	if m.m == nil {
		return "the map is not open"
	}
	if m.files == nil {
		return "the folder is not looked at yet"
	}
	built, of, off := m.m.Count(m.a.sess.ID, m.facts())
	s := fmt.Sprintf("%d of %d built", built, of)
	if off > 0 {
		s += fmt.Sprintf(", %d not fitting", off)
	}
	if p != nil && !m.a.isLead(p) {
		w := m.workOf(p)
		switch {
		case w == nil:
			return ""
		case w.Part != 0:
			s = "Part " + strconv.Itoa(w.Part) + ", " + s
		}
	}
	return s
}

// workOf is the work that this tile does, or nil.
func (m *mapMode) workOf(p *pane) *blueprint.Work {
	if m.m == nil || m.a.sess == nil {
		return nil
	}
	n := m.a.number(p.who)
	i := slices.IndexFunc(m.m.Works, func(w blueprint.Work) bool { return n > 0 && w.Thread == n && w.Session == m.a.sess.ID })
	if i < 0 {
		return nil
	}
	return &m.m.Works[i]
}

// forPart names the part that a tile works on, for the box in which the person looks
// at the work.
func (a *App) forPart(p *pane) string {
	if m := a.mapper(); m != nil {
		if w := m.workOf(p); w != nil {
			if x := m.m.Part(w.Part); x != nil {
				return " for part " + strconv.Itoa(x.N) + ", " + x.Name + ","
			}
		}
	}
	return ""
}

func (m *mapMode) creature(p *pane) (modes.Drawing, string) {
	pack := modes.Find(mapKey)
	if m.a.isLead(p) {
		event, n := "waits", 0
		switch {
		case p.state == working && m.s.Step == drawing:
			event = "draws"
		case m.s.Wants != nil, m.s.Step == looks:
			event = "asks"
		case m.m != nil && m.files != nil:
			built, of, off := m.m.Count(m.a.sess.ID, m.facts())
			switch n = built; {
			case off > 0:
				event = "off"
			case of > 0 && built == of:
				event = "done"
			}
		}
		return pack.Drawing("architect", "small"), pack.Line(event, n)
	}
	w := m.workOf(p)
	if w == nil {
		return nil, ""
	}
	if x := m.m.Part(w.Part); x != nil {
		return pack.Drawing("builder", "small"), "Part " + strconv.Itoa(x.N) + ", " + x.Name
	}
	return pack.Drawing("builder", "small"), pack.Line("builds", w.Thread)
}

func (m *mapMode) refuses(p *pane, action string) string {
	if !m.a.isLead(p) {
		return ""
	}
	switch action {
	case "mode", "view":
		return p.Name + " asks first and stays in the built-in view as long as the map is open."
	case "keep", "handoff":
		return onlyParts
	}
	return ""
}

func (m *mapMode) stops(tool string, _ crew.Who) string {
	switch tool {
	case startThreads:
		return "In Blueprint the person starts the work, from a part of the map. Say with suggest_part which one you would build next."
	case messageThread, stopThread:
		return "In Blueprint only the person talks to the helpers and stops them. Tell them what you would do."
	}
	return ""
}

func (m *mapMode) items() []choice {
	switch {
	case m.theMap() == nil:
		return []choice{{label: "Open the map again", about: "It is not open here: " + m.shut, value: "again"}}
	case m.s.Step == drawing:
		return []choice{{label: "Look at what is drawn so far", value: "map"}}
	}
	return []choice{{label: "Show the map", about: m.says(nil) + ".", value: "map"}}
}

func (m *mapMode) picked(value string) tea.Cmd {
	if value == "again" {
		if _, err := blueprint.Read(m.s.Root); errors.Is(err, blueprint.ErrBroken) {
			m.broken(opening{})
			return nil
		}
		m.openMap()
	}
	if m.theMap() == nil {
		return m.onlyLook()
	}
	m.due = true
	m.show(0, 0)
	return nil
}

// onlyLook shows the map of another window, from a play of its own: this one stays as
// it is.
func (m *mapMode) onlyLook() tea.Cmd {
	x := &mapMode{a: m.a, s: mapState{Root: m.s.Root, Step: living}, shut: m.shut}
	return x.onlyView()
}

func (m *mapMode) kept(*pane) tea.Cmd { m.due = true; return nil }

func (m *mapMode) undone(p *pane) tea.Cmd {
	if w := m.workOf(p); w != nil {
		m.m.TakenOut(w.Part)
	}
	m.due = true
	return nil
}

// save writes the map of the project. The rest is in the session.
func (m *mapMode) save() {
	if m.s.Step == living && m.m != nil && m.lock != nil {
		if err := m.m.Save(); err != nil {
			m.a.flash("The map could not be saved: " + err.Error())
		}
	}
	m.a.save()
}

// facts are what is known now of the folder and of the copies.
func (m *mapMode) facts() blueprint.Facts {
	f := blueprint.Facts{Files: m.files, Copies: map[int]blueprint.Copy{}}
	if m.m == nil || m.viewed || m.a.sess == nil {
		return f
	}
	for _, w := range m.m.Works {
		if w.Session != m.a.sess.ID {
			continue
		}
		t, ok := m.a.crew.Task(w.Thread)
		if !ok {
			continue
		}
		c, seen := m.copies[w.Thread]
		switch m.a.crew.State(w.Thread) {
		case crew.Finished:
			if p := m.a.tileOf(t.Who); p == nil || p.tree == nil {
				continue // it is gone, with its copy
			}
			c.Unknown = !seen
		case crew.Broken:
			c = blueprint.Copy{Failed: "Its helper failed: " + canvas.Truncate(textsafe.Line(t.Stuck), 160)}
		case crew.Halted:
			c = blueprint.Copy{Failed: "Its helper was stopped."}
		default:
			c = blueprint.Copy{Busy: true}
		}
		f.Copies[w.Thread] = c
	}
	return f
}

type seenCopy struct {
	n       int
	tree    worktree.Tree
	waits   []string
	touched []string
	err     error
}

// look reads the folder, and the copies of the threads that are done. It runs in the
// background, and only when something can have changed: nobody watches the disk.
func (m *mapMode) look() tea.Cmd {
	if m.busy || !m.due || m.a.halfway() && !m.viewed {
		return nil
	}
	m.busy, m.due = true, false
	var list []seenCopy
	if m.m != nil && !m.viewed {
		for _, w := range m.m.Works {
			if t, ok := m.a.crew.Task(w.Thread); ok && w.Session == m.a.sess.ID && m.m.Work(w.Part).Thread == w.Thread && m.a.crew.State(w.Thread) == crew.Finished {
				if p := m.a.tileOf(t.Who); p != nil && p.tree != nil {
					list = append(list, seenCopy{n: w.Thread, tree: *p.tree})
				}
			}
		}
	}
	root, gen := m.s.Root, m.gen
	return m.a.errands.do(func() tea.Msg {
		files, err := worktree.Files(root)
		for i := range list {
			c := &list[i]
			if c.waits, c.err = c.tree.Waiting(); c.err == nil {
				c.touched, c.err = c.tree.Touched()
			}
		}
		return ranMsg(func() tea.Cmd {
			if gen == m.gen {
				m.looked(files, list, err)
			}
			return nil
		})
	})
}

func (m *mapMode) looked(files map[string]string, list []seenCopy, err error) {
	m.busy = false
	if m.noLook = ""; err != nil {
		m.files = nil // what it was before says nothing about now
		m.noLook = "Your folder could not be looked at: " + err.Error()
		m.a.flash(m.noLook)
		m.refresh()
		return
	}
	m.files = files
	if m.files == nil {
		m.files = map[string]string{}
	}
	if x := m.m; x != nil && !m.viewed {
		if m.copies == nil {
			m.copies = map[int]blueprint.Copy{}
		}
		for _, c := range list {
			if m.a.crew.State(c.n) != crew.Finished {
				continue // it has gone on meanwhile
			}
			if c.err != nil { // the others can be looked at all the same
				m.copies[c.n] = blueprint.Copy{Failed: "Its copy can't be read: " + textsafe.Line(c.err.Error())}
				continue
			}
			m.copies[c.n] = blueprint.Copy{Waits: c.waits}
			for i := range x.Works {
				if w := &x.Works[i]; w.Thread == c.n && w.Session == m.a.sess.ID {
					w.Touched = c.touched
				}
			}
		}
		x.Look(m.a.sess.ID, m.facts())
		m.noteBuilt()
		m.save()
	}
	m.refresh()
}

// noteBuilt remembers which parts are newly built, so that the map can show it once.
func (m *mapMode) noteBuilt() {
	if m.files == nil {
		return
	}
	now := map[int]blueprint.Is{}
	for _, p := range m.m.Parts {
		now[p.N] = m.m.State(p.N, m.a.sess.ID, m.facts()).Is
		if was, ok := m.was[p.N]; ok && now[p.N] == blueprint.Built && was != blueprint.Built {
			if m.fills == nil {
				m.fills = map[int]bool{}
			}
			m.fills[p.N] = true
		}
	}
	m.was = now
}

// step does what is due.
func (m *mapMode) step() tea.Cmd {
	if m.s.Step == living && m.m == nil && m.shut == "" {
		if m.openMap(); m.shut != "" {
			m.a.flash("The map can't be opened: " + m.shut)
		}
	}
	m.goOn()
	m.put()
	cmds := append(m.later, m.look())
	m.later = nil
	return tea.Batch(cmds...)
}

// What comes after a thread is done, in Work.Step.
const (
	toCheck = "check" // Border-line runs its command, after a yes
	toLook  = "look"  // the person is asked to look at it
	said    = "said"  // they were
)

// goOn follows the threads: when one is through, its command is run, and then the
// person is asked to look at its work.
func (m *mapMode) goOn() {
	x := m.m
	if x == nil || m.s.Step != living {
		return
	}
	changed := false
	facts := m.facts()
	for i := range x.Works {
		w := &x.Works[i]
		c, ok := facts.Copies[w.Thread]
		if !ok || w.Session != m.a.sess.ID || x.Work(w.Part) != w {
			continue
		}
		part := x.Part(w.Part)
		fail := func(why string) {
			if part != nil && part.Failed != why {
				part.Failed, changed = why, true
			}
		}
		was := w.Step
		switch {
		case c.Busy:
			w.Step = ""
			if k := m.trials[w.Thread]; k == nil || k.step == through {
				delete(m.trials, w.Thread)
			}
			delete(m.copies, w.Thread)
			w.Passed = false
			if part != nil && part.Failed != "" { // that was about what it did before
				part.Failed, changed = "", true
			}
		case c.Failed != "":
			fail(c.Failed)
		case c.Unknown:
			// After a look that failed only something new has it looked at again.
			m.due = m.due || m.noLook == ""
		case len(c.Waits) == 0 && w.Step != said:
			if w.Step == "" && len(w.Touched) == 0 {
				fail("Its helper changed nothing.")
			}
			w.Step = said
		case w.Step == "" && part != nil && part.Check != "":
			w.Step = toCheck
		case w.Step == "":
			w.Step = toLook
		case w.Step == toCheck:
			k := m.trials[w.Thread]
			switch {
			case part == nil || part.Check == "" || k != nil && k.step == through && m.proves == 0:
				w.Step = toLook
			case k == nil:
				m.checkCopy(w.Thread, *part)
			}
		}
		changed = changed || was != w.Step
	}
	if changed {
		m.save()
		m.refresh()
	}
}

// checkCopy has the command of a part run in the copy where it was built.
func (m *mapMode) checkCopy(thread int, part blueprint.Part) {
	p := m.a.tileOf(crew.Who("t" + strconv.Itoa(thread)))
	if p == nil {
		return
	}
	k := m.trial(p, part, &trial{
		title: "Run the check of part " + strconv.Itoa(part.N) + ", " + part.Name + "?",
		about: "Part " + strconv.Itoa(part.N) + " is done when: " + part.Done + "\nThis command is to show that. The part only counts as built when it passes, or when you say so.",
	})
	if m.trials == nil {
		m.trials = map[int]*checking{}
	}
	m.trials[thread] = k
	gen := m.gen
	k.proof.done = func(r check.Receipt) tea.Cmd {
		if gen == m.gen {
			if w := m.m.Work(part.N); w != nil && w.Thread == thread {
				w.Passed = r.AllPass()
			}
		}
		return m.prove(part.N, r)
	}
}

func (m *mapMode) trial(p *pane, part blueprint.Part, t *trial) *checking {
	k := &checking{in: p, who: p.who, line: part.Check, times: 1, limit: usualLimit * time.Minute, proof: t}
	m.a.wantTrial(k)
	return k
}

// checkHere has it run on the files of the person's folder.
func (m *mapMode) checkHere(part blueprint.Part) {
	lead := m.a.tileOf(crew.Lead)
	switch {
	case lead == nil:
		return
	case lead.tree == nil:
		m.a.flash("This needs the copy of " + lead.Name + ", which is not there.")
		return
	case len(m.a.checks.list) > 0:
		m.a.flash("Another check is not through yet. Wait for it first.")
		return
	}
	k := m.trial(lead, part, &trial{
		here:  true,
		title: "Run the check of part " + strconv.Itoa(part.N) + ", " + part.Name + "?",
		about: "Part " + strconv.Itoa(part.N) + " is done when: " + part.Done + "\nThis command is to show that. Files that git ignores, such as installed packages, are not there.",
	})
	k.proof.done = func(r check.Receipt) tea.Cmd { return m.prove(part.N, r) }
}

// prove notes what a receipt says about a part. It holds for just the files that the
// command ran on.
func (m *mapMode) prove(part int, r check.Receipt) tea.Cmd {
	x := m.m
	if x == nil || x.Part(part) == nil {
		return nil
	}
	if !r.AllPass() {
		x.Part(part).Failed = "Its check did not pass: " + r.Line
		m.save()
		m.refresh()
		return nil
	}
	root, gen := m.s.Root, m.gen
	m.proves++
	return m.a.errands.do(func() tea.Msg {
		files, err := worktree.FilesOf(root, r.Version)
		return ranMsg(func() tea.Cmd {
			if gen != m.gen {
				return nil
			}
			m.proves--
			switch p := x.Part(part); {
			case err != nil:
				m.a.flash("What was checked can't be read: " + err.Error())
			case p != nil && p.Check == r.Line:
				p.Failed = ""
				x.Prove(part, blueprint.Proof{Line: r.Line, At: r.At, Print: x.Print(part, files)})
				m.due = true
				m.save()
			}
			return nil
		})
	})
}

// put shows the question that has to be open now, and takes away one that is over. It
// works that out from what is saved, so the question is back after the window was
// closed.
func (m *mapMode) put() {
	lead := m.a.tileOf(crew.Lead)
	if lead == nil {
		return
	}
	want, there := m.question(lead), false
	lead.asks = slices.DeleteFunc(lead.asks, func(k *ask) bool {
		if !strings.HasPrefix(k.id, "map ") {
			return false
		}
		if want != nil && k.id == want.id {
			there, k.stopped = true, false
			return false
		}
		return true
	})
	if want == nil || there {
		return
	}
	m.a.asked(lead, want)
	want.stopped = false
	m.a.save()
	if m.s.Step == looks && m.s.Wants == nil && lead == m.a.pane() && !m.a.all && m.a.dialog == nil && m.a.edit.Empty() {
		m.show(0, 0)
		m.box.from = m.a.clock().Add(answer.Pause) // it opens by itself, and they may be about to type
	}
}

func (m *mapMode) question(lead *pane) *ask {
	a := m.a
	pick := func(id, text string, own func(int, string) tea.Cmd, options ...provider.Option) *ask {
		return &ask{id: "map " + id, own: own, question: &provider.Question{Items: []provider.QuestionItem{{ID: id, Text: text, Options: options}}}}
	}
	yesOrNo := func(id string, q provider.Approval, then func(yes bool) tea.Cmd) *ask {
		return &ask{id: "map " + id, approval: &q, ours: func(d provider.Decision, _ map[string][]string) tea.Cmd {
			said := "You said yes: "
			if d == provider.Deny {
				said = "You said no: "
			}
			lead.say(said + textsafe.RevealLine(q.Question))
			cmd := then(d != provider.Deny)
			m.save()
			return cmd
		}}
	}
	base := m.theMap()
	if base != nil && m.s.Wants != nil && base.Mark() != m.s.For {
		// Another window has changed the map since. A yes would take that back.
		m.s.Wants, m.s.Why = nil, ""
		a.crew.Note(crew.Lead, "The map has changed since you drew up your change, so that is dropped. Look at the map, and draw it up again if it is still needed.")
	}
	switch {
	case base == nil:
	case m.s.Wants != nil:
		wants := m.s.Wants
		subject := base.Difference(wants)
		if m.s.Why != "" {
			subject = "It says why: " + m.s.Why + "\n\n" + subject
		}
		return yesOrNo("change", provider.Approval{Question: "Change the map like this?", Subject: subject, Reason: "Only the map changes. No file does."}, func(yes bool) tea.Cmd {
			m.s.Wants, m.s.Why = nil, ""
			if yes {
				base.Take(wants)
				m.due = true
				a.crew.Note(crew.Lead, "The person said yes to your change of the map.")
			} else {
				a.crew.Note(crew.Lead, "The person said no to your change of the map. It stays as it was.")
			}
			m.refresh()
			return nil
		})
	case m.s.Step == drawing && m.quiet(lead):
		return pick("stopped", "The agent stopped, and the map is not done. Go on?", func(choice int, words string) tea.Cmd {
			switch choice {
			case 0:
				return a.tellAsker(lead, words)
			case 2:
				return a.pauseMode()
			}
			return a.tellAsker(lead, "Go on with the map.")
		}, provider.Option{Label: "Go on"}, provider.Option{Label: "Pause Blueprint"})
	case m.s.Step == looks:
		if lead.turn != 0 {
			return nil
		}
		return pick("ready", "The map is drawn: "+plural(len(base.Parts), "part")+". Nothing is built before you say yes to it.", func(choice int, words string) tea.Cmd {
			if choice == 0 {
				return a.tellAsker(lead, words)
			}
			m.show(0, 0)
			return nil
		}, provider.Option{Label: "Look at it"})
	case m.s.Step == living:
		return m.askToLook(yesOrNo)
	}
	return nil
}

// askToLook is the question about the first work that waits for the person's look.
func (m *mapMode) askToLook(yesOrNo func(string, provider.Approval, func(bool) tea.Cmd) *ask) *ask {
	for i := range m.m.Works {
		w := m.m.Works[i]
		if w.Step != toLook || w.Session != m.a.sess.ID || m.m.Work(w.Part).Thread != w.Thread {
			continue
		}
		name, about := "The work on the files of no part", ""
		if x := m.m.Part(w.Part); x != nil {
			name = "Part " + strconv.Itoa(x.N) + ", " + x.Name + ","
			switch {
			case w.Passed:
				about = "Its check has passed."
			case x.Failed != "":
				about = x.Failed
			default:
				about = "Nothing has checked it yet."
			}
			about = "Done when: " + x.Done + "\n" + about
		}
		return yesOrNo("look "+strconv.Itoa(w.Thread), provider.Approval{Question: name + " is done in a copy. Look at it, to put it into your folder?", Subject: strings.TrimSpace(about)}, func(yes bool) tea.Cmd {
			if x := m.m.Work(w.Part); x != nil && x.Thread == w.Thread {
				x.Step = said
			}
			if p := m.a.tileOf(crew.Who("t" + strconv.Itoa(w.Thread))); yes && p != nil {
				return m.a.keep(p)
			}
			return nil
		})
	}
	return nil
}

// quiet reports whether nothing goes on in the lead's tile any more.
func (m *mapMode) quiet(p *pane) bool {
	return p.turn == 0 && p.state != working && p.state != starting && p.state != waiting &&
		!slices.ContainsFunc(p.asks, func(k *ask) bool { return !strings.HasPrefix(k.id, "map ") }) &&
		!slices.ContainsFunc(m.a.crew.Mail(crew.Lead), func(x crew.Mail) bool { return x.Kind != crew.Note && x.Way != crew.Taken })
}

// fromMap is what goes along with a message to the lead: the map as it is, if it has
// changed since it was last told.
func (a *App) fromMap(p *pane) []string {
	m := a.mapper()
	if m == nil || m.theMap() == nil {
		return nil
	}
	x := m.theMap()
	var b strings.Builder
	b.WriteString("From Border-line, not from the person: ")
	switch m.s.Step {
	case drawing:
		b.WriteString("you draw a new map. " + m.s.From + "\n\nWhat is on it so far:\n\n")
	case looks:
		b.WriteString("the person looks at your map, and has not said yes yet. Each change needs change_map and their yes. " + m.s.From + "\n\n")
	default:
		b.WriteString("the map of the project as it is now. Border-line worked out how each part stands.\n\n")
	}
	if len(x.Parts) == 0 {
		b.WriteString("Nothing yet.")
	}
	facts := m.facts()
	b.WriteString(x.Text(func(n int) string {
		if m.s.Step != living {
			return ""
		}
		s := x.State(n, a.sess.ID, facts)
		says := []string{string(s.Is)}
		for _, l := range s.Lights {
			says = append(says, "doesn't fit: "+l.Why+" "+names(l.Files))
		}
		if s.Failed != "" {
			says = append(says, s.Failed)
		}
		return strings.Join(says, ". ")
	}))
	if m.s.Step == living {
		for _, l := range x.LooseFiles(a.sess.ID, facts).Lights {
			b.WriteString("\n\nPart 0, no part: " + l.Why + " " + plainNames(l.Files[:min(len(l.Files), 40)]))
		}
	}
	text := b.String()
	if text == m.told && m.toldN == p.gen {
		return nil
	}
	m.told, m.toldN = text, p.gen
	return []string{text}
}

// plainNames lists files in one line, whatever is in their names.
func plainNames(list []string) string {
	var s []string
	for _, f := range list {
		s = append(s, textsafe.Line(f))
	}
	return strings.Join(s, ", ")
}

var noMap = crew.Refusal("The map is not open in this window. End your turn.")

func (m *mapMode) call(c provider.Call) (string, error) {
	var in struct {
		Why, Next, Text string
		Set             []blueprint.Edit
		TakeOut         []int `json:"take_out"`
		NotCovered      []int `json:"not_covered"`
		Part            int
	}
	if err := readCall(c, &in); err != nil {
		return "", err
	}
	x := m.theMap()
	if x == nil {
		return "", noMap
	}
	why := textsafe.Line(in.Why)
	if len([]rune(why)) > mostWhy {
		return "", crew.Refusal(fmt.Sprintf("Say why in %d characters or fewer.", mostWhy))
	}
	switch c.Tool {
	case changeMap:
		return m.changed(x, in.Set, in.TakeOut, why)
	case doneMap:
		if m.s.Step != drawing {
			return "", crew.Refusal("The person has the map already. End your turn.")
		}
		list := x.Errors()
		var open []int
		for _, d := range x.Uncovered() {
			if !slices.Contains(in.NotCovered, d.N) {
				open = append(open, d.N)
			}
		}
		if len(open) > 0 {
			list = append(list, "No part follows decision "+blueprint.Numbers(open)+". Give each a part, or name it in not_covered.")
		}
		if len(list) > 0 {
			return "", crew.Refusal("The map is not whole yet. " + strings.Join(list, " "))
		}
		m.s.Step, m.due = looks, true
		if p := partNamed(x, in.Next); p != nil && !x.Holds(p.N) {
			x.Next, x.Why = p.N, why
		}
		return "The person looks at the map now. End your turn.", nil
	case nextPart:
		p := x.Part(in.Part)
		switch {
		case p == nil || x.Holds(p.N):
			return "", crew.Refusal("Name a part that can be built: one without a smaller map in it.")
		case why == "":
			return "", crew.Refusal("Say why, in one sentence.")
		}
		x.Next, x.Why = p.N, why
		m.save()
		m.refresh()
		return "It is on the map. The person picks.", nil
	case sayWhy:
		text := textsafe.Line(in.Text)
		if text == "" || len([]rune(text)) > mostWhy {
			return "", crew.Refusal(fmt.Sprintf("Say it in 1 to %d characters.", mostWhy))
		}
		lights := x.LooseFiles(m.a.sess.ID, m.facts()).Lights
		if in.Part != 0 {
			lights = x.State(in.Part, m.a.sess.ID, m.facts()).Lights
		}
		if m.s.Step != living || len(lights) == 0 {
			return "", crew.Refusal("No light is on there.")
		}
		x.Explain(lights, text)
		m.save()
		m.refresh()
		return "The person can read it there. The light stays on until they decide.", nil
	}
	return "", crew.Refusal("Border-line has no such tool.")
}

// mostWhy is how many characters a reason of the agent has at most.
const mostWhy = 300

func partNamed(x *blueprint.Map, name string) *blueprint.Part {
	for i := range x.Parts {
		if strings.EqualFold(x.Parts[i].Name, textsafe.Line(name)) {
			return &x.Parts[i]
		}
	}
	return nil
}

// changed takes a change of the agent. Only while it draws the map for the first time
// is it done at once.
func (m *mapMode) changed(x *blueprint.Map, set []blueprint.Edit, out []int, why string) (string, error) {
	if m.s.Wants != nil {
		return "", crew.Refusal("The person is asked about a change already. End your turn.")
	}
	next, err := x.Change(set, out, func(line string) string { return check.Bad(line, "") })
	if err != nil {
		return "", crew.Refusal("Nothing was changed. " + err.Error())
	}
	if m.s.Step == drawing {
		m.s.Draft = next
		m.a.save()
		m.refresh()
		var list []string
		for _, p := range next.Parts {
			list = append(list, strconv.Itoa(p.N)+" "+p.Name)
		}
		return "On the map now: " + strings.Join(list, ", ") + ".", nil
	}
	if list := next.Errors(); len(list) > 0 {
		return "", crew.Refusal("Nothing was changed. " + strings.Join(list, " "))
	}
	for _, p := range x.Parts {
		if next.Part(p.N) == nil && x.State(p.N, m.a.sess.ID, m.facts()).Is == blueprint.Building {
			return "", crew.Refusal("Nothing was changed. A helper is at work on part " + strconv.Itoa(p.N) + ", so it can't be taken out now.")
		}
	}
	if x.Difference(next) == "" {
		return "", crew.Refusal("That changes nothing.")
	}
	m.s.Wants, m.s.Why, m.s.For = next, why, x.Mark()
	m.a.save()
	return "The person sees it as before and after, and is asked. End your turn.", nil
}
