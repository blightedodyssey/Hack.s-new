package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/edit"
	"github.com/blightedodyssey/hack.s/internal/grill"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/sheet"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// This file is Grill: the agent that leads asks the person about a plan, one hole
// at a time, until none is left. Nothing is built before that. The list of holes
// is in internal/grill. grillGoesOn runs after every message and works out from
// that list which box has to be open. So a box comes back by itself, also after
// the window was closed.

// grillMode is the play of it.
type grillMode struct {
	plainMode
	a     *App
	g     *grill.Grill
	given int // the turn that the answer sheet went out with
}

func init() { plays["grill"] = func(a *App) play { return &grillMode{a: a} } }

func (m *grillMode) gone() string {
	return "The list of holes, your answers and the answer sheet are gone then. The conversation stays."
}
func (m *grillMode) begin(o opening) tea.Cmd { return m.a.openGrill(o) }
func (m *grillMode) state() any              { return m.g }
func (m *grillMode) tools() []provider.Tool  { return toolsOf(grill.AskerTools()) }
func (m *grillMode) call(c provider.Call) (string, error) {
	return m.a.grillCall(m.a.tileOf(crew.Lead), c)
}

func (m *grillMode) load(b json.RawMessage) error {
	g := &grill.Grill{}
	if json.Unmarshal(b, g) != nil {
		return grill.ErrSaved
	}
	if err := g.Check(); err != nil {
		return err
	}
	m.g = g
	return nil
}

func (m *grillMode) items() []choice {
	if !m.a.isLead(m.a.tileOf(crew.Lead)) {
		return nil
	}
	var list []choice
	switch m.g.Phase {
	case grill.Given: // and the message with it did not go out yet
		return []choice{{label: "Go back to the answer sheet", value: "back"}}
	case grill.Asking, grill.Reading:
		list = append(list, choice{label: "Stop the questions", about: "You get the answer sheet, and it says what is still open.", value: "stop"})
	}
	if m.g.Phase != grill.Reading && slices.ContainsFunc(m.g.Holes, func(h grill.Hole) bool { return h.State != grill.Open }) {
		list = append(list, choice{label: "Answer a hole again", about: "Also one that the agent closed itself.", value: "again"})
	}
	return list
}

func (m *grillMode) picked(value string) tea.Cmd {
	switch {
	case value == "stop" && (m.g.Phase == grill.Asking || m.g.Phase == grill.Reading):
		return m.a.stopGrill()
	case value == "again" && m.g.Phase != grill.Reading:
		m.a.answerAgain()
	case value == "back" && m.g.Phase == grill.Given:
		m.g.Phase, m.given = grill.Ready, 0
	}
	return nil
}

// resume goes on after a pause. What was begun in the meantime would go on under
// it and build, so that has to be over first. A plan that was given on is kept:
// its answer sheet can be read, and a new plan takes its place.
func (m *grillMode) resume(from opening) tea.Cmd {
	a, p := m.a, m.a.tileOf(crew.Lead)
	given := m.g.Phase == grill.Given
	switch {
	case p == nil:
		return nil
	case given && from.text != "":
		return m.begin(from)
	case given:
		a.readSheet(m, p)
		return nil
	}
	return m.goOn(p)
}

func (m *grillMode) goOn(p *pane) tea.Cmd {
	a := m.a
	switch {
	case p.cli:
		a.flash("Grill needs " + p.Name + " in the built-in view.")
		return nil
	case a.inTheWay(p):
		return nil
	case a.threadsGoOn():
		a.flash(threadsFirst)
		return nil
	}
	if m.g.Phase == grill.Given {
		m.g.Phase = grill.Ready
	}
	return a.modeOn("grill", nil)
}

// readSheet shows the answer sheet of a plan that was given on.
func (a *App) readSheet(m *grillMode, p *pane) {
	page := m.g.Sheet().Markdown()
	a.open(&dialog{
		title: "The answer sheet, as you gave it on",
		body:  func(w int) []canvas.Line { return markdown(page, w, a.colors()) },
		items: []choice{{label: "Close"}, {label: "Save it as a file in your project", value: "file", read: true},
			{label: "Draw a map from it", about: toMap, value: "map"},
			{label: "Go on with this plan", about: "You can keep grilling it, or give it on once more. A new plan in the prompt takes its place.", value: "on"}},
		pick: func(c choice) tea.Cmd {
			switch c.value {
			case "file":
				a.saveSheet(p, page)
			case "map":
				return a.sheetToMap(m.g.Sheet())
			case "on":
				return m.goOn(p)
			}
			return nil
		},
	})
}

// answerAgain lets the person take an answer back.
func (a *App) answerAgain() {
	g := a.theGrill()
	items := []choice{{label: "Not now"}}
	for _, h := range g.Holes {
		if h.State == grill.Open {
			continue
		}
		answer := h.Answer
		if h.State == grill.Out {
			answer = "not in this version"
		}
		items = append(items, choice{label: "Hole " + strconv.Itoa(h.N) + ", " + textsafe.Line(h.Name), about: textsafe.Line(answer), value: strconv.Itoa(h.N)})
	}
	a.open(&dialog{title: "Which hole?", body: a.para("It is open again then, and you are asked about it once more."), items: items, pick: func(c choice) tea.Cmd {
		p := a.tileOf(crew.Lead)
		n, _ := strconv.Atoi(c.value)
		if n == 0 || p == nil || g != a.theGrill() {
			return nil
		}
		words := g.Reopen(n)
		if words == "" {
			a.flash(meanwhile)
			return nil
		}
		return a.tellAsker(p, words)
	}})
}

// refuses keeps auto and the tool's own CLI away. There its tool would change
// files without a question, and nobody could say no.
func (m *grillMode) refuses(p *pane, action string) string {
	if m.a.mustAsk(p) && (action == "mode" || action == "view") {
		return p.Name + " asks first and stays in the built-in view as long as the plan is grilled."
	}
	return ""
}

// creature is the cook, or the critic who reads the answer sheet. It stands
// still: only a hole that closes gives it another pose.
func (m *grillMode) creature(p *pane) (modes.Drawing, string) {
	pack, g := m.a.pack(), m.g
	switch {
	case pack == nil || g == nil:
		return nil, ""
	case m.a.readsSheet(p):
		return pack.Drawing("critic", "small"), pack.Line("reading", 0)
	case !m.a.grilling(p):
		return nil, ""
	}
	closed := len(g.Holes) - g.Left()
	pose, says := "small", "looking"
	if closed%2 == 1 {
		pose = "flip"
	}
	switch {
	case g.Phase == grill.Reading:
		says = "reading"
	case g.Whole():
		says = "done"
	case g.Phase == grill.Ready:
		says = "stopped"
	case g.Asked != 0:
		says = "asked"
	case closed > 0:
		says = "closed"
	}
	n := g.Asked
	if n == 0 {
		n = closed
	}
	return pack.Drawing("cook", pose), pack.Line(says, n)
}

// griller is the grill while it is on, or nil.
func (a *App) griller() *grillMode {
	if m, ok := a.play().(*grillMode); ok {
		return m
	}
	return nil
}

// theGrill is its list of holes while it is on, or nil.
func (a *App) theGrill() *grill.Grill {
	if m := a.griller(); m != nil {
		return m.g
	}
	return nil
}

// grilling reports whether this is the tile of the agent that asks.
func (a *App) grilling(p *pane) bool {
	g := a.theGrill()
	return p != nil && g != nil && a.isLead(p) && g.Phase != grill.Given
}

// readsSheet reports whether this is the tile of one that reads an answer sheet.
func (a *App) readsSheet(p *pane) bool {
	t, ok := a.crew.Task(a.number(p.who))
	return ok && a.leads() && t.Kind == sheetRead
}

// mustAsk reports whether a tile has no auto mode now.
func (a *App) mustAsk(p *pane) bool { return a.grilling(p) || a.readsSheet(p) || a.drawsMap(p) }

func toolsOf(list []grill.Tool) (out []provider.Tool) {
	for _, t := range list {
		out = append(out, provider.Tool{Name: t.Name, About: t.About, Schema: t.Schema})
	}
	return out
}

// openGrill asks whether this plan is to be grilled.
func (a *App) openGrill(o opening) tea.Cmd {
	p := a.tileOf(crew.Lead)
	switch {
	case p == nil:
	case p.NoReview || p.cli:
		a.flash(p.Name + " can't grill a plan, because it can't be kept from writing.")
	case !p.usable():
		a.flash("Start " + p.Name + " first.")
	case !o.byLead && a.inTheWay(p): // the lead itself is just ending its turn
	case a.threadsGoOn():
		a.flash(threadsFirst)
	case o.text == "":
		a.open(a.writing("Which plan?", "Say in your own words what you want to build. Messy is fine. If it is in a file of the project, name the file.",
			"What do you want to build?", "Go on", "", func(text string) tea.Cmd {
				o.text = text
				a.askGrill(p, o)
				return nil
			}))
	default:
		a.askGrill(p, o)
	}
	return nil
}

const threadsFirst = "Threads are still at work. Let them finish first, or stop them."

// threadsGoOn reports whether anything is being built, or would be.
func (a *App) threadsGoOn() bool {
	return slices.ContainsFunc(a.crew.Tasks(), func(t crew.Task) bool {
		s := a.crew.State(t.N)
		return t.Kind != sheetRead && s != crew.Finished && s != crew.Halted && s != crew.Broken
	})
}

func (a *App) askGrill(p *pane, o opening) {
	second := "At the end another conversation of " + p.Name + " reads the answer sheet once, because no agent of another company is here."
	if agent, model, ok := a.reader2(p.Key); ok {
		second = "At the end " + a.named(agent, model) + " reads the answer sheet once."
	}
	say := []string{textsafe.Typed(o.text), ""}
	if a.modes.begun["grill"] != nil {
		say = append(say, "The answer sheet of the plan before this one is gone then, unless you saved it.", "")
	}
	if o.byLead {
		say = append([]string{p.Name + " wrote this down as your plan:", ""}, say...)
		if o.reason != "" {
			say = append(say, "Why it suggests Grill: "+o.reason, "")
		}
	}
	say = append(say, p.Name+" asks you hard questions about it, one at a time, until it has no holes left. "+second+" What comes out is one answer sheet.", "")
	say = append(say, modes.Find("grill").Rules...)
	a.open(&dialog{
		title: "Grill this plan?",
		body:  a.para(say...),
		items: []choice{{label: "Not now"}, {label: "Light the grill", value: "yes", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			return a.startGrill(p, o)
		},
	})
}

func (a *App) startGrill(p *pane, o opening) tea.Cmd {
	// The lead can have begun something since the box opened. The box stays, so
	// that the yes can be given again.
	wait := !p.usable() || a.inTheWay(p)
	if !wait && a.threadsGoOn() {
		wait = true
		a.flash(threadsFirst)
	}
	if wait {
		a.askGrill(p, o)
		return nil
	}
	words := o.text
	if o.byLead {
		words = "Grill the plan that you wrote down for me."
	} else {
		if strings.TrimSpace(a.edit.String()) == words {
			a.edit.Clear()
		}
		a.edit.Remember(words)
	}
	on := a.modeOn("grill", &grillMode{a: a, g: grill.New(o.text, o.byLead)})
	p.say(a.pack().Line("start", 0))
	return tea.Batch(on, a.tellAsker(p, words))
}

// asksFirst has the lead ask before it changes anything as long as the plan is
// grilled, and lets it go back to auto after that. Both take a new start of its
// tool: only then is it sure that nothing goes by the old mode any more, or by a
// yes that was for the whole session.
func (a *App) asksFirst(p *pane) tea.Cmd {
	if p.sess == nil || p.cli || p.state == starting || p.busy() || a.mustAsk(p) == p.onlyAsks {
		return nil
	}
	if !a.mustAsk(p) {
		p.onlyAsks = false
		if !a.wasAuto {
			return nil
		}
		p.chosen, a.wasAuto = provider.Auto, false
	}
	return a.again(p)
}

// fromGrill is what goes along with a message to the lead because of it.
func (a *App) fromGrill() []string {
	g := a.theGrill()
	switch {
	case g == nil:
		return nil
	case g.Phase != grill.Given:
		return []string{g.Brief()}
	}
	return []string{"From Border-line, not from the person: they said yes to this answer sheet, which came out of many questions. The questions are over, so you can give out work again. Go by the sheet. A decision has a number: name it in a task that follows from it. What is not in this version is not to be built.\n\n" + g.Sheet().Markdown()}
}

// grillCall does what an agent asks for with one of Grill's tools.
func (a *App) grillCall(p *pane, c provider.Call) (string, error) {
	const over = "End your turn. The answer comes to you."
	if !a.grilling(p) {
		return "", noGrill
	}
	g := a.theGrill()
	read := func(in any) error { return readCall(c, in) }
	switch c.Tool {
	case grill.ChangeHoles:
		var in struct {
			Add   []grill.Finding
			First bool
			Close []grill.Closing
			Order []int
		}
		if err := read(&in); err != nil {
			return "", err
		}
		// All of it or nothing.
		next := g.Copy()
		numbers, err := next.Add(in.Add, in.First)
		if err == nil {
			err = next.Close(in.Close)
		}
		if err == nil {
			err = next.Order(in.Order)
		}
		if err != nil {
			return "", err
		}
		*g = *next
		for _, x := range in.Close {
			h := g.Hole(x.N)
			p.say(fmt.Sprintf("Hole %d, %s, was closed by %s: %s", h.N, h.Name, p.Name, h.Why))
		}
		said := g.Count() + "."
		if len(numbers) > 0 {
			said = fmt.Sprintf("The new ones have the numbers %d to %d. ", numbers[0], numbers[len(numbers)-1]) + said
		}
		return said, nil
	case grill.AskPerson:
		var in grill.Question
		if err := read(&in); err != nil {
			return "", err
		}
		return "The person is asked. " + over, g.Ask(in)
	case grill.WhichOne:
		var in grill.Clash
		if err := read(&in); err != nil {
			return "", err
		}
		return "The person sees both. " + over, g.WhichHolds(in)
	case grill.SettleThings:
		var in struct {
			What   string
			Things []grill.Settled
		}
		if err := read(&in); err != nil {
			return "", err
		}
		if err := g.Settle(in.What, in.Things); err != nil {
			return "", err
		}
		return "Noted. " + g.Count() + ".", nil
	case grill.DoneAsking:
		again, err := g.Done()
		if err != nil {
			return "", err
		}
		if again {
			a.secondRead(p)
		}
		return "Good. End your turn.", nil
	}
	return "", crew.Refusal("Border-line has no such tool.")
}

var noGrill = errors.New("No plan is being grilled any more. End your turn.")

func readCall(c provider.Call, in any) error {
	if json.Unmarshal(c.Args, in) != nil {
		return errors.New("Border-line could not read this.")
	}
	return nil
}

// reportHoles takes what the second agent found.
func (a *App) reportHoles(p *pane, c provider.Call) (string, error) {
	var in struct{ Holes []grill.Finding }
	g, lead := a.theGrill(), a.tileOf(crew.Lead)
	switch {
	case !a.readsSheet(p):
		return "", errors.New("Only the agent that reads the answer sheet can do this.")
	case g == nil || lead == nil || g.Reader != a.number(p.who):
		return "", noGrill
	}
	if err := readCall(c, &in); err != nil {
		return "", err
	}
	if err := g.Report(p.Name, p.Key == lead.Key, in.Holes); err != nil {
		return "", err
	}
	lead.say(p.Name + " has read the answer sheet. It found " + sheet.Holes(len(in.Holes)) + ".")
	return "Noted. End your turn.", nil
}

// secondRead gives the answer sheet to an agent that knows nothing of the
// conversation, from another company if one is here. The person said yes to that
// in the start box.
func (a *App) secondRead(p *pane) {
	agent, model, ok := a.reader2(p.Key)
	if !ok {
		agent, model = p.Key, p.want
	}
	g := a.theGrill()
	tasks := a.crew.Give([]crew.Wish{{
		Title: "second read of the answer sheet", Text: g.ForReader(), Kind: sheetRead,
		Agent: agent, Model: model, Effort: readTask(p.Key).Effort(), Mode: "grill",
	}})
	if len(tasks) == 0 {
		g.NotRead()
		return
	}
	g.Reader = tasks[0]
}

// grillGoesOn puts up the box that the list asks for, takes away one that is over,
// and looks after the second reader.
func (a *App) grillGoesOn() tea.Cmd {
	p := a.tileOf(crew.Lead)
	if p == nil {
		return nil
	}
	cmd := a.asksFirst(p)
	if a.grilling(p) && a.theGrill().Phase == grill.Reading {
		cmd = tea.Batch(cmd, a.lookAfterReader(p))
	}
	want := a.grillBox(p)
	there := false
	p.asks = slices.DeleteFunc(p.asks, func(k *ask) bool {
		if k.own == nil || !strings.HasPrefix(k.id, "grill ") {
			return false
		}
		there = there || want != nil && k.id == want.id
		return want == nil || k.id != want.id
	})
	if want == nil || there {
		return cmd
	}
	a.asked(p, want)
	want.stopped = false
	a.save()
	if a.theGrill().Phase == grill.Ready {
		if len(p.waits()) == 0 {
			a.crew.Stop(crew.Lead, false) // nothing goes on until the person says so
		}
		if p == a.pane() && !a.all && a.dialog == nil && a.edit.Empty() {
			a.showSheet(p)
		}
	}
	return cmd
}

// lookAfterReader notes when the second read comes to nothing. One that failed is
// done once more by the tool that asked, in a fresh conversation.
func (a *App) lookAfterReader(lead *pane) tea.Cmd {
	g := a.theGrill()
	t, ok := a.crew.Task(g.Reader)
	if ok && slices.Contains(a.modes.held["grill"], t.Who) {
		return nil // a pause stopped it, and it goes on
	}
	if ok {
		switch a.crew.State(t.N) {
		case crew.Broken:
			if t.Agent != lead.Key && !t.Tried {
				return a.handOn(lead, t, lead.Key, lead.want)
			}
		case crew.Finished, crew.Halted:
		default:
			return nil
		}
	}
	g.NotRead()
	lead.say("The answer sheet was not read by a second agent.")
	return nil
}

// grillBox is the question that has to be open now, or nil.
func (a *App) grillBox(p *pane) *ask {
	g := a.theGrill()
	if !a.grilling(p) || g.Phase == grill.Reading {
		return nil
	}
	box := func(id, head, text string, own func(int, string) tea.Cmd, options ...provider.Option) *ask {
		return &ask{id: "grill " + id, own: own, question: &provider.Question{Items: []provider.QuestionItem{{ID: id, Header: head, Text: text, Options: options}}}}
	}
	stop := provider.Option{Label: "Stop here", About: "the answer sheet then says what is still open"}
	rest := p.turn == 0 && p.state != working && p.state != starting && p.state != waiting &&
		len(a.crew.Awaits(crew.Lead)) == 0 && !slices.ContainsFunc(p.asks, func(k *ask) bool { return k.own == nil }) &&
		!slices.ContainsFunc(a.crew.Mail(crew.Lead), func(m crew.Mail) bool { return m.Kind != crew.Note && m.Way != crew.Taken })
	switch {
	case g.Phase == grill.Ready:
		if p.turn != 0 {
			return nil // it is just ending its turn
		}
		return box("ready", "", "The answer sheet is ready. "+a.sheetState(), a.sheetAnswer(p),
			provider.Option{Label: "Look at it"}, provider.Option{Label: "Keep grilling"})
	case g.Clash != nil:
		one, other := g.Hole(g.Clash.One), g.Hole(g.Clash.Other)
		say := func(h *grill.Hole) provider.Option {
			answer := h.Answer
			if h.State == grill.Out {
				answer = "not in this version"
			}
			whose := "your answer to hole %d: %s"
			if h.State == grill.Picked {
				whose = "the agent's pick for hole %d, which you left to it: %s"
			}
			return provider.Option{Label: textsafe.Line(answer), About: fmt.Sprintf(whose, h.N, h.Question)}
		}
		k := box("clash", "Two of your answers clash", g.Clash.Why+" Which one holds?", func(choice int, words string) tea.Cmd {
			switch choice {
			case 0:
				return a.tellAsker(p, g.Say(words))
			case 3:
				return a.stopGrill()
			}
			return a.tellAsker(p, g.Holds(choice == 1))
		}, say(one), say(other), stop)
		k.apart = 2
		return k
	case g.Asked != 0:
		return a.holeBox(p, box, stop)
	case rest:
		return box("go on", "", "The agent stopped, and it is not done: "+g.Unready()+". Go on?", func(choice int, words string) tea.Cmd {
			switch choice {
			case 0:
				return a.tellAsker(p, words)
			case 1:
				return a.tellAsker(p, "Go on.")
			}
			return a.stopGrill()
		}, provider.Option{Label: "Go on"}, stop)
	}
	return nil
}

// holeBox is the question about one hole. After the agent's own choices come those
// that are always there.
func (a *App) holeBox(p *pane, box func(string, string, string, func(int, string) tea.Cmd, ...provider.Option) *ask, stop provider.Option) *ask {
	g := a.theGrill()
	h := g.Hole(g.Asked)
	var options []provider.Option
	for i, c := range h.Choices {
		o := provider.Option{Label: c.Label, About: c.About}
		if i+1 == h.Pick {
			o.About = "The agent would take this one: " + h.Why
			if c.About != "" {
				o.About = strings.TrimRight(c.About, ". ") + ". " + o.About
			}
		}
		options = append(options, o)
	}
	n := len(options)
	always := []struct {
		o  provider.Option
		do func() string
	}{
		{provider.Option{Label: "You pick", About: "its choice counts, and is marked as its own"}, g.YouPick},
		{provider.Option{Label: "Not in this version"}, g.LeaveOut},
		{provider.Option{Label: "Explain", About: "it says the same in simpler words, then asks again"}, g.ExplainIt},
		{provider.Option{Label: "You should know this", About: "it looks it up, or drops it"}, g.KnowThis},
	}
	for _, x := range always {
		options = append(options, x.o)
	}
	text := h.Question
	if h.Was != "" {
		text += " (Before, the answer was: " + textsafe.Line(h.Was) + ")"
	}
	k := box("hole "+strconv.Itoa(h.N), "Hole "+strconv.Itoa(h.N), text, func(choice int, words string) tea.Cmd {
		switch {
		case choice == 0:
			return a.tellAsker(p, g.Say(words))
		case choice <= n:
			return a.tellAsker(p, g.Choose(choice))
		case choice <= n+len(always):
			return a.tellAsker(p, always[choice-n-1].do())
		}
		return a.stopGrill()
	}, append(options, stop)...)
	k.apart = n
	return k
}

// tellAsker sends the lead what the person said. The list goes along with it.
func (a *App) tellAsker(p *pane, words string) tea.Cmd {
	p.queue(message{shown: words, text: words})
	a.save()
	if !p.usable() {
		return a.wakeUp(p)
	}
	return a.use(p)
}

func (a *App) stopGrill() tea.Cmd {
	g, p := a.theGrill(), a.tileOf(crew.Lead)
	var cmds []tea.Cmd
	if g.Reader > 0 {
		if t, ok := a.crew.Task(g.Reader); ok {
			cmds = append(cmds, a.stopThread(t.Who))
		}
	}
	g.Stop()
	if p != nil && p.state == working {
		cmds = append(cmds, a.interrupt(p))
	}
	a.save()
	return tea.Batch(cmds...) // grillGoesOn opens the sheet
}

func (a *App) sheetState() string {
	if u := a.theGrill().Sheet().Unfinished(); u != "" {
		return "It is not finished: " + u + "."
	}
	return a.theGrill().Count() + "."
}

func (a *App) sheetAnswer(p *pane) func(int, string) tea.Cmd {
	return func(choice int, words string) tea.Cmd {
		if choice == 1 {
			a.showSheet(p)
			return nil
		}
		a.theGrill().GoOn(false)
		if words == "" {
			words = "Keep grilling. Look for holes that are still in it."
		}
		return a.tellAsker(p, words)
	}
}

// showSheet opens the answer sheet, with what can become of it.
func (a *App) showSheet(p *pane) {
	g := a.theGrill()
	page := g.Sheet().Markdown()
	title := "The answer sheet"
	if u := g.Sheet().Unfinished(); u != "" {
		title += ": " + u
	}
	items := []choice{
		{label: "Not now"},
		{label: "Yes, give it to " + p.Name + " to split into work", about: "It still asks you before any of it begins.", value: "give", read: true},
		{label: "Draw a map from it", about: toMap, value: "map", read: true},
		{label: "Save it as a file in your project", value: "file", read: true},
		{label: "Keep grilling", value: "on"},
	}
	if g.Whole() {
		items = append(items, choice{label: "Have a second agent read it once more", about: "It uses more of your plan.", value: "read"})
	}
	items = append(items, choice{label: "End Grill", about: "The answer sheet is gone then, unless you saved it.", value: "leave"})
	a.open(&dialog{
		title: title,
		body:  func(w int) []canvas.Line { return markdown(page, w, a.colors()) },
		items: items,
		pick: func(c choice) tea.Cmd {
			if g != a.theGrill() || g.Phase != grill.Ready || g.Sheet().Markdown() != page {
				a.flash(meanwhile)
				return nil
			}
			switch c.value {
			case "give":
				g.Phase = grill.Given
				const words = "I say yes to the answer sheet. Split it into work."
				return a.tellAsker(p, words)
			case "map":
				return a.sheetToMap(g.Sheet())
			case "file":
				a.saveSheet(p, page)
			case "on":
				return a.sheetAnswer(p)(2, "")
			case "read":
				g.GoOn(true)
				return a.tellAsker(p, "A second agent is to read the answer sheet once more. If nothing is open, use done_asking.")
			case "leave":
				p.say("The grill is out. Nothing was built.")
				return a.endMode("grill")
			}
			return nil
		},
	})
}

// saveSheet shows the file before it is written into the person's folder.
func (a *App) saveSheet(p *pane, page string) { a.savePage(p, "answer sheet", page) }

// savePage does that for a page of any mode. what names it, and its file.
func (a *App) savePage(p *pane, what, page string) {
	base := strings.ReplaceAll(what, " ", "-")
	name := base + ".md"
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(a.dir, name)); errors.Is(err, fs.ErrNotExist) || n > 999 {
			break
		}
		name = fmt.Sprintf("%s-%d.md", base, n)
	}
	path := filepath.Join(a.dir, name)
	a.open(&dialog{
		title: "Put " + name + " into " + textsafe.Line(config.Short(a.dir)) + "?",
		body: func(w int) []canvas.Line {
			pal := a.colors()
			rows := []canvas.Line{{{Text: "A " + name, Style: canvas.Style{Fg: pal.good}}}, nil}
			return append(rows, diffRows(provider.Diff("", page), w, 0, pal, textsafe.Reveal)...)
		},
		items: []choice{{label: "Not now"}, {label: "Put 1 file there", about: "It is not committed.", value: "yes", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" || a.moving() {
				return nil
			}
			return a.errands.do(func() tea.Msg {
				e := edit.Edit{Path: path, Result: []byte(page)}
				if _, err := e.Apply(); err != nil {
					return noteMsg{p, "The " + what + " could not be saved: " + err.Error(), true}
				}
				return noteMsg{p, "The " + what + " is in " + config.Short(path) + ".", false}
			})
		},
	})
}

// listW is how wide the list of holes is beside the conversation.
const listW = 40

// beside reports whether there is room for that.
func beside(r canvas.Rect) bool { return r.W >= listW+60 }

// drawHoles draws the list beside the conversation, and returns what is left for
// that. In a narrow tile holesLine says it in one row.
func (a *App) drawHoles(c *canvas.Canvas, p *pane, r canvas.Rect) canvas.Rect {
	if !a.grilling(p) || !beside(r) {
		return r
	}
	x := r.X + r.W - listW
	for y, l := range a.holeRows(p, listW-2, r.H) {
		c.Line(x+2, r.Y+y, listW-2, l)
	}
	for y := range r.H {
		c.Text(x, r.Y+y, 1, "│", canvas.Style{Fg: p.look.Edge})
	}
	r.W -= listW + 1
	return r
}

// holesLine is that list in one row, for a tile without room for it.
func (a *App) holesLine(p *pane, r canvas.Rect) canvas.Line {
	if !a.grilling(p) || beside(p.body) {
		return nil
	}
	var open []string
	for _, h := range a.theGrill().Holes {
		if h.State == grill.Open {
			open = append(open, h.Name)
		}
	}
	s := a.theGrill().Count()
	if len(open) > 0 {
		s += ": " + strings.Join(open, " · ")
	}
	return canvas.Line{{Text: canvas.Truncate(s, r.W), Style: canvas.Style{Fg: p.colors.accent}}}
}

// holeRows are the rows of the list: what is open, the seven things, and what is
// closed as far as there is room.
func (a *App) holeRows(p *pane, w, h int) []canvas.Line {
	g, pal := a.theGrill(), p.colors
	text, muted, accent := canvas.Style{Fg: pal.text}, canvas.Style{Fg: pal.muted}, canvas.Style{Fg: pal.accent, Bold: true}
	row := func(mark, s string, st canvas.Style) canvas.Line {
		return canvas.Line{{Text: mark + " ", Style: st}, {Text: canvas.Truncate(s, w-2), Style: st}}
	}
	var open, closed []canvas.Line
	for _, x := range g.Holes {
		name := strconv.Itoa(x.N) + " " + x.Name
		switch {
		case x.N == g.Asked, g.Clash != nil && (x.N == g.Clash.One || x.N == g.Clash.Other):
			open = append(open, row("›", name, accent))
		case x.State == grill.Open:
			open = append(open, row("○", name, text))
		default:
			closed = append(closed, row("●", name, muted))
		}
	}
	things := []canvas.Line{nil}
	for _, t := range sheet.Things {
		if g.Points[t].Text != "" {
			things = append(things, row("✓", t.Title(), muted))
		} else {
			things = append(things, row("·", t.Title(), text))
		}
	}
	fit := func(rows []canvas.Line, n int) []canvas.Line {
		if n <= 0 {
			return nil
		}
		if len(rows) > n {
			rows = append(slices.Clone(rows[:n-1]), row("…", strconv.Itoa(len(rows)-n+1)+" more", muted))
		}
		return rows
	}
	out := []canvas.Line{{{Text: canvas.Truncate(g.Count(), w), Style: accent}}}
	if h < 1 {
		return nil
	}
	out = append(out, fit(open, h-1)...)
	if len(out)+len(things) <= h {
		out = append(out, things...)
	}
	if len(closed) > 0 && len(out)+2 <= h {
		out = append(append(out, nil), fit(closed, h-len(out)-1)...)
	}
	return out
}
