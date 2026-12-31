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
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/sheet"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// This file is Grill: the agent that leads asks the person about a plan, one hole
// at a time, until none is left. Nothing is built before that. The list of holes
// is in internal/grill. grillGoesOn runs after every message and works out from
// that list which box has to be open. So a box comes back by itself, also after
// the window was closed.

// grilling reports whether this is the tile of the agent that asks.
func (a *App) grilling(p *pane) bool {
	return a.isLead(p) && a.grill != nil && a.grill.Phase != grill.Given
}

// readsSheet reports whether this is the tile of one that reads an answer sheet.
func (a *App) readsSheet(p *pane) bool {
	t, ok := a.crew.Task(a.number(p.who))
	return ok && a.leads() && t.Kind == sheetRead
}

// mustAsk reports whether a tile has no auto mode now. There its tool would change
// files without a question, and nobody could say no.
func (a *App) mustAsk(p *pane) bool { return a.grilling(p) || a.readsSheet(p) }

// toolsFor are Border-line's own tools for the agent of a tile.
func (a *App) toolsFor(p *pane) []provider.Tool {
	var from []grill.Tool
	switch {
	case a.readsSheet(p):
		from = grill.ReaderTools()
	case a.grilling(p):
		from = grill.AskerTools()
	case a.isLead(p):
		return leadTools
	}
	var out []provider.Tool
	for _, t := range from {
		out = append(out, provider.Tool{Name: t.Name, About: t.About, Schema: t.Schema})
	}
	return out
}

// openGrill asks whether the plan in the prompt is to be grilled.
func (a *App) openGrill() tea.Cmd {
	p := a.tileOf(crew.Lead)
	idea := strings.TrimSpace(a.edit.String())
	switch {
	case p == nil:
		a.flash("Grill needs the window of an agent that leads. Start that with: borderline orchestrator")
	case a.grill != nil && a.grill.Phase != grill.Given:
		a.flash("A plan is being grilled already.")
	case p.NoReview || p.cli:
		a.flash(p.Name + " can't grill a plan, because it can't be kept from writing.")
	case idea == "" || a.edit.secret:
		a.flash("Write your plan into the prompt first, in your own words. Messy is fine.")
	case !p.usable():
		a.flash("Start " + p.Name + " first.")
	case a.inTheWay(p):
	case a.threadsGoOn():
		a.flash("Threads are still at work. Let them finish first, or stop them.")
	default:
		a.askGrill(p, idea)
	}
	return nil
}

// threadsGoOn reports whether anything is being built, or would be.
func (a *App) threadsGoOn() bool {
	return slices.ContainsFunc(a.crew.Tasks(), func(t crew.Task) bool {
		s := a.crew.State(t.N)
		return s != crew.Finished && s != crew.Halted && s != crew.Broken
	})
}

func (a *App) askGrill(p *pane, idea string) {
	second := "At the end another conversation of " + p.Name + " reads the answer sheet once, because no agent of another company is here."
	if agent, model, ok := a.reader2(p.Key); ok {
		second = "At the end " + a.named(agent, model) + " reads the answer sheet once."
	}
	a.open(&dialog{
		title: "Grill this plan?",
		body: a.para(textsafe.Typed(idea), "",
			p.Name+" asks you hard questions about it, one at a time, until it has no holes left. "+second, "",
			"Nothing will be built, and no file changes. What comes out is one answer sheet."),
		items: []choice{{label: "Not now"}, {label: "Light the grill", value: "yes", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			return a.startGrill(p, idea)
		},
	})
}

func (a *App) startGrill(p *pane, idea string) tea.Cmd {
	if !p.usable() || a.inTheWay(p) {
		return nil
	}
	a.edit.Remember(idea)
	a.edit.Clear()
	a.grill, a.covers, a.before = grill.New(idea), true, p.nextMode()
	p.queue(message{shown: idea, text: idea})
	a.save()
	return a.otherTools(p)
}

// otherTools starts the lead again with the tools that it is to have now. The
// conversation goes on, and what waits is sent then.
func (a *App) otherTools(p *pane) tea.Cmd {
	if p.sess == nil {
		return a.use(p)
	}
	return a.again(p)
}

// endGrill has the lead work as before.
func (a *App) endGrill(p *pane) tea.Cmd {
	if a.before == provider.Auto {
		p.chosen = a.before
	}
	a.before = ""
	a.save()
	return a.otherTools(p)
}

// leaveGrill ends it without a yes.
func (a *App) leaveGrill() tea.Cmd {
	p := a.tileOf(crew.Lead)
	if p == nil || a.grill == nil || a.inTheMiddleOf(p) {
		return nil
	}
	if n := a.grill.Reader; n > 0 {
		a.crew.Stop(crew.Who("t"+strconv.Itoa(n)), false)
	}
	a.grill = nil
	p.asks = slices.DeleteFunc(p.asks, func(k *ask) bool { return k.own != nil })
	p.say("The grill is out. Nothing was built.")
	return a.endGrill(p)
}

// inTheMiddleOf is inTheWay without Border-line's own question, which nobody
// waits for.
func (a *App) inTheMiddleOf(p *pane) bool {
	if !p.busy() && !slices.ContainsFunc(p.asks, func(k *ask) bool { return k.own == nil }) && len(p.behind) == 0 {
		return false
	}
	return a.inTheWay(p)
}

// recallGrill takes up what was saved. The yes to it does not come back, so the
// second reader asks anew.
func (a *App) recallGrill() {
	g := a.sess.Grill
	if g == nil || !a.leads() {
		return
	}
	if err := g.Check(); err != nil {
		a.opt.Notices = append(a.opt.Notices, "The plan that was grilled here is gone: "+err.Error()+".")
		return
	}
	a.grill = g.Copy()
}

// fromGrill is what goes along with a message to the lead because of it.
func (a *App) fromGrill(p *pane) []string {
	switch {
	case a.grilling(p):
		return []string{a.grill.Brief()}
	case a.isLead(p) && a.grill != nil:
		return []string{"The person said yes to this answer sheet, which came out of many questions. Go by it. A decision has a number: name it in a task that follows from it. What is not in this version is not to be built.\n\n" + a.grill.Sheet().Markdown()}
	}
	return nil
}

// grillCall does what an agent asks for with one of Grill's tools.
func (a *App) grillCall(p *pane, c provider.Call) (string, error) {
	const over = "End your turn. The answer comes to you."
	g := a.grill
	if g == nil {
		return "", errors.New("No plan is being grilled any more. End your turn.")
	}
	read := func(in any) error {
		if json.Unmarshal(c.Args, in) != nil {
			return errors.New("Border-line could not read this.")
		}
		return nil
	}
	if c.Tool == grill.ReportHoles {
		var in struct{ Holes []grill.Finding }
		lead := a.tileOf(crew.Lead)
		if !a.readsSheet(p) || lead == nil || g.Reader != a.number(p.who) {
			return "", errors.New("Only the agent that reads the answer sheet can do this.")
		}
		if err := read(&in); err != nil {
			return "", err
		}
		if err := g.Report(p.Name, p.Key == lead.Key, in.Holes); err != nil {
			return "", err
		}
		lead.say(p.Name + " has read the answer sheet. It found " + sheet.Holes(len(in.Holes)) + ".")
		return "Noted. End your turn.", nil
	}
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
	return "", errors.New("Not before the person has said yes to the answer sheet. Until then you only ask.")
}

// secondRead gives the answer sheet to an agent that knows nothing of the
// conversation, from another company if one is here. The yes to the grill covers
// it. In a window that was opened again the person is asked.
func (a *App) secondRead(p *pane) {
	agent, model, ok := a.reader2(p.Key)
	note := a.named(agent, model) + ", of another company. It changes nothing."
	if !ok {
		agent, model = p.Key, p.want
		note = a.named(agent, model) + ", in a fresh conversation, because no agent of another company is here. It changes nothing."
	}
	tasks, _, err := a.crew.Propose(p.turn, []crew.Wish{{
		Title: "second read of the answer sheet", Text: a.grill.ForReader(), Kind: sheetRead,
		Agent: agent, Model: model, Note: note, Effort: readTask(p.Key).Effort(),
	}}, true)
	if err != nil {
		p.say("No second agent reads the answer sheet: " + err.Error())
		a.grill.NotRead()
		return
	}
	a.grill.Reader = tasks[0]
	if !a.covers {
		return
	}
	for _, q := range a.crew.Questions() {
		if slices.Contains(q.Tasks, tasks[0]) {
			a.crew.Yes(q.N, false)
		}
	}
}

// grillGoesOn puts up the box that the list asks for, takes away one that is over,
// and looks after the second reader.
func (a *App) grillGoesOn() tea.Cmd {
	p := a.tileOf(crew.Lead)
	if p == nil {
		return nil
	}
	var cmd tea.Cmd
	if a.grill != nil && a.grill.Phase == grill.Reading {
		cmd = a.lookAfterReader(p)
	}
	want := a.grillBox(p)
	there := false
	p.asks = slices.DeleteFunc(p.asks, func(k *ask) bool {
		if k.own == nil {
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
	if a.grill.Phase == grill.Ready {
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
	g := a.grill
	t, ok := a.crew.Task(g.Reader)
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
	g := a.grill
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
			return provider.Option{Label: textsafe.Line(answer), About: fmt.Sprintf("your answer to hole %d: %s", h.N, h.Question)}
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
	g := a.grill
	h := g.Hole(g.Asked)
	var options []provider.Option
	for i, c := range h.Choices {
		o := provider.Option{Label: c.Label, About: c.About}
		if i+1 == h.Pick {
			o.About = strings.TrimSpace(c.About + "  The agent would take this one: " + h.Why)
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
	k := box("hole "+strconv.Itoa(h.N), "Hole "+strconv.Itoa(h.N), h.Question, func(choice int, words string) tea.Cmd {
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
	a.grill.Stop()
	a.save()
	return nil // grillGoesOn opens the sheet
}

func (a *App) sheetState() string {
	if u := a.grill.Sheet().Unfinished(); u != "" {
		return "It is not finished: " + u + "."
	}
	return a.grill.Count() + "."
}

func (a *App) sheetAnswer(p *pane) func(int, string) tea.Cmd {
	return func(choice int, words string) tea.Cmd {
		if choice == 1 {
			a.showSheet(p)
			return nil
		}
		a.grill.GoOn(false)
		if words == "" {
			words = "Keep grilling. Look for holes that are still in it."
		}
		return a.tellAsker(p, words)
	}
}

// showSheet opens the answer sheet, with what can become of it.
func (a *App) showSheet(p *pane) {
	page := a.grill.Sheet().Markdown()
	title := "The answer sheet"
	if u := a.grill.Sheet().Unfinished(); u != "" {
		title += ": " + u
	}
	items := []choice{
		{label: "Not now"},
		{label: "Yes, give it to " + p.Name + " to split into work", about: "It still asks you before any of it begins.", value: "give", read: true},
		{label: "Save it as a file in your project", value: "file", read: true},
		{label: "Keep grilling", value: "on"},
	}
	if a.grill.Whole() {
		items = append(items, choice{label: "Have a second agent read it once more", about: "It uses more of your plan.", value: "read"})
	}
	items = append(items, choice{label: "Leave Grill", about: "The answer sheet is gone then, unless you saved it.", value: "leave"})
	a.open(&dialog{
		title: title,
		body:  func(w int) []canvas.Line { return markdown(page, w, a.colors()) },
		items: items,
		pick: func(c choice) tea.Cmd {
			if a.grill == nil || a.grill.Phase != grill.Ready || a.grill.Sheet().Markdown() != page {
				a.flash(meanwhile)
				return nil
			}
			switch c.value {
			case "give":
				a.grill.Phase = grill.Given
				const words = "I say yes to the answer sheet. Split it into work."
				p.queue(message{shown: words, text: words})
				return a.endGrill(p)
			case "file":
				a.saveSheet(p, page)
			case "on":
				return a.sheetAnswer(p)(2, "")
			case "read":
				a.grill.GoOn(true)
				return a.tellAsker(p, "A second agent is to read the answer sheet once more. If nothing is open, use done_asking.")
			case "leave":
				return a.leaveGrill()
			}
			return nil
		},
	})
}

// saveSheet shows the file before it is written into the person's folder.
func (a *App) saveSheet(p *pane, page string) {
	name := "answer-sheet.md"
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(a.dir, name)); errors.Is(err, fs.ErrNotExist) || n > 999 {
			break
		}
		name = fmt.Sprintf("answer-sheet-%d.md", n)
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
					return noteMsg{p, "The answer sheet could not be saved: " + err.Error(), true}
				}
				return noteMsg{p, "The answer sheet is in " + config.Short(path) + ".", false}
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
	for _, h := range a.grill.Holes {
		if h.State == grill.Open {
			open = append(open, h.Name)
		}
	}
	s := a.grill.Count()
	if len(open) > 0 {
		s += ": " + strings.Join(open, " · ")
	}
	return canvas.Line{{Text: canvas.Truncate(s, r.W), Style: canvas.Style{Fg: p.colors.accent}}}
}

// holeRows are the rows of the list: what is open, the seven things, and what is
// closed as far as there is room.
func (a *App) holeRows(p *pane, w, h int) []canvas.Line {
	g, pal := a.grill, p.colors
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
