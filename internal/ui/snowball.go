package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/grill"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/snowball"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// This file is Snowball: one small idea grows by a layer each round, and ends as
// one page. The ball is in internal/snowball. As with Grill, talkGoesOn works out
// from it which box has to be open.

// snowMode is the play of it.
type snowMode struct {
	plainMode
	a *App
	s *snowball.Snowball
	// sub is the second question about the same offers: "two" for which two, or
	// "like" for more like which one. After a quit it is the first one again.
	sub string
}

func init() { plays["snowball"] = func(a *App) play { return &snowMode{a: a} } }

func (m *snowMode) gone() string {
	return "The ball, its pile and the page are gone then. The conversation stays."
}
func (m *snowMode) begin(o opening) tea.Cmd { return m.a.openSnow(o) }
func (m *snowMode) state() any              { return m.s }
func (m *snowMode) tools() []provider.Tool  { return snowTools(snowball.RollerTools()) }
func (m *snowMode) call(c provider.Call) (string, error) {
	return m.a.snowCall(m.a.tileOf(crew.Lead), c)
}

func (m *snowMode) load(b json.RawMessage) error {
	s := &snowball.Snowball{}
	if json.Unmarshal(b, s) != nil {
		return snowball.ErrSaved
	}
	if err := s.Valid(); err != nil {
		return err
	}
	m.s = s
	return nil
}

func (m *snowMode) items() (list []choice) {
	s := m.s
	if !m.a.isLead(m.a.tileOf(crew.Lead)) {
		return nil
	}
	if s.Phase != snowball.Ready && s.Phase != snowball.Paging {
		list = append(list, choice{label: "Stop rolling", about: "You get the page.", value: "stop"})
	}
	if len(s.Ball().Layers) > 0 {
		list = append(list, choice{label: "Knock a layer off", about: "It goes to the pile, and can come back.", value: "off"})
	}
	if len(s.Pile()) > 0 {
		list = append(list, choice{label: "Bring something back from the pile", about: "Every offer and every layer that came off is there.", value: "back"})
	}
	if s.Phase == snowball.Visiting {
		return list
	}
	if len(s.Ball().Was) > 0 {
		list = append(list, choice{label: "Go back to an earlier ball", value: "earlier"})
	}
	if s.CanSplit() && s.Phase != snowball.Halving {
		list = append(list, choice{label: "Split it into two balls", value: "split"})
	}
	if s.Other() != nil {
		list = append(list, choice{label: "Roll the other ball", about: "This one rests meanwhile.", value: "swap"})
	}
	return list
}

func (m *snowMode) picked(value string) tea.Cmd {
	p := m.a.tileOf(crew.Lead)
	if p == nil {
		return nil
	}
	switch value {
	case "stop":
		return m.stop(p)
	case "off":
		m.pickLayer(p)
	case "back":
		m.pickFromPile(p)
	case "earlier":
		m.pickEarlier(p)
	case "split":
		return m.tell(p, m.s.Split)
	case "swap":
		return m.tell(p, m.s.Swap)
	}
	return nil
}

// resume goes on after a pause. What was begun in the meantime would build under
// it, so that has to be over first. A ball that has its page can make place for a
// new idea.
func (m *snowMode) resume(from opening) tea.Cmd {
	a, p := m.a, m.a.tileOf(crew.Lead)
	switch {
	case p == nil:
		return nil
	case m.s.Phase == snowball.Ready && from.text != "":
		return m.begin(from)
	case p.cli:
		a.flash("Snowball needs " + p.Name + " in the built-in view.")
		return nil
	case a.tooBusy(p):
		return nil
	case a.threadsGoOn():
		a.flash(threadsFirst)
		return nil
	}
	return a.modeOn("snowball", nil)
}

// refuses keeps auto and the tool's own CLI away, as Grill does.
func (m *snowMode) refuses(p *pane, action string) string {
	if m.a.mustAsk(p) && (action == "mode" || action == "view") {
		return p.Name + " asks first and stays in the built-in view as long as the snowball rolls."
	}
	return ""
}

// creature is the one that pushes the ball, the visitor on skis, or the snowman
// at the end. They stand still: only a new layer gives the first one another pose.
func (m *snowMode) creature(p *pane) (modes.Drawing, string) {
	pack, s := m.a.pack(), m.s
	switch {
	case pack == nil || s == nil:
		return nil, ""
	case m.a.bringsSnow(p):
		return pack.Drawing("skier", "small"), pack.Line("fresh", 0)
	case !m.a.rolling(p):
		return nil, ""
	}
	n := len(s.Ball().Layers)
	pose, says := "small", "rolling"
	if n%2 == 1 {
		pose = "push"
	}
	switch {
	case s.Phase == snowball.Ready:
		return pack.Drawing("snowman", "small"), pack.Line("done", 0)
	case s.TooBig != "":
		says = "big"
	case len(s.Offers) > 0:
		says = "offers"
	case n == 0:
		says = "start"
	case n > 0:
		says = "sticks"
	}
	return pack.Drawing("pusher", pose), pack.Line(says, s.Ball().Round)
}

// theBall is the snowball while the mode is on, or nil.
func (a *App) theBall() *snowball.Snowball {
	if m, ok := a.play().(*snowMode); ok {
		return m.s
	}
	return nil
}

// rolling reports whether this is the tile of the agent that offers the rounds.
func (a *App) rolling(p *pane) bool { return p != nil && a.theBall() != nil && a.isLead(p) }

// bringsSnow reports whether this is the tile of another tool that brings one round.
func (a *App) bringsSnow(p *pane) bool {
	t, ok := a.crew.Task(a.number(p.who))
	return ok && a.leads() && t.Kind == snowVisit
}

func snowTools(list []snowball.Tool) (out []provider.Tool) {
	for _, t := range list {
		out = append(out, provider.Tool{Name: t.Name, About: t.About, Schema: t.Schema})
	}
	return out
}

// openSnow asks for the idea, and then whether to roll it.
func (a *App) openSnow(o opening) tea.Cmd {
	p := a.tileOf(crew.Lead)
	switch {
	case p == nil:
	case p.NoReview || p.cli:
		a.flash(p.Name + " can't roll a snowball, because it can't be kept from writing.")
	case !p.usable():
		a.flash("Start " + p.Name + " first.")
	case !o.byLead && a.tooBusy(p): // the lead itself is just ending its turn
	case a.threadsGoOn():
		a.flash(threadsFirst)
	case o.text == "":
		a.open(a.writing("Which idea?", "Throw in one small idea. Half a sentence is enough.", "What if …", "Go on", "", func(text string) tea.Cmd {
			o.text = text
			a.askSnow(p, o)
			return nil
		}))
	default:
		a.askSnow(p, o)
	}
	return nil
}

func (a *App) askSnow(p *pane, o opening) {
	say := []string{textsafe.Typed(o.text), ""}
	if a.modes.begun["snowball"] != nil {
		say = append(say, "The ball before this one is gone then, with its pile and its page, unless you saved the page.", "")
	}
	if o.byLead {
		say = append([]string{p.Name + " wrote this down as your idea:", ""}, say...)
		if o.reason != "" {
			say = append(say, "Why it suggests Snowball: "+o.reason, "")
		}
	}
	say = append(say, p.Name+" rolls it with you. Each round it offers three ways to grow the idea, and you choose what sticks. What comes out is one page.", "")
	say = append(say, modes.Find("snowball").Rules...)
	a.open(&dialog{
		title: "Roll this idea?",
		body:  a.para(say...),
		items: []choice{{label: "Not now"},
			{label: "Roll it, it's about this project", about: p.Name + " may look into the project for it.", value: "project", read: true},
			{label: "Roll it, it's something new", about: p.Name + " leaves the project out of it.", value: "new", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			return a.startSnow(p, o, c.value == "new")
		},
	})
}

func (a *App) startSnow(p *pane, o opening, something bool) tea.Cmd {
	// The lead can have begun something since the box opened. The box stays, so
	// that the yes can be given again.
	wait := !p.usable() || a.tooBusy(p)
	if !wait && a.threadsGoOn() {
		wait = true
		a.flash(threadsFirst)
	}
	if wait {
		a.askSnow(p, o)
		return nil
	}
	words := o.text
	if o.byLead {
		words = "Roll the idea that you wrote down for me."
	} else {
		if strings.TrimSpace(a.edit.String()) == words {
			a.edit.Clear()
		}
		a.edit.Remember(words)
	}
	on := a.modeOn("snowball", &snowMode{a: a, s: snowball.New(o.text, o.byLead, something)})
	return tea.Batch(on, a.tellAsker(p, words))
}

// fromSnow is what goes along with a message to the lead because of it.
func (a *App) fromSnow() []string {
	if s := a.theBall(); s != nil {
		return []string{s.Brief()}
	}
	return nil
}

// tell does something to the ball, says in the conversation what came on and off,
// and gives the agent the words that come back. While the short question is due,
// the agent hears of it only after that.
func (m *snowMode) tell(p *pane, do func() string) tea.Cmd {
	s := m.s
	before := s.Layers()
	words := do()
	after := s.Layers()
	has := func(list []snowball.Snow, n int) bool {
		return slices.ContainsFunc(list, func(x snowball.Snow) bool { return x.N == n })
	}
	for _, x := range before {
		if !has(after, x.N) {
			p.say("Off the ball: " + textsafe.Line(x.Text))
		}
	}
	for _, x := range after {
		if !has(before, x.N) {
			p.say("It sticks: " + textsafe.Line(x.Text) + " (from " + x.Whose() + ")")
		}
	}
	m.sub = ""
	m.a.save()
	if words == "" || s.Check {
		return nil
	}
	return m.a.tellAsker(p, words)
}

// snowCall does what the lead asks for with one of Snowball's tools.
func (a *App) snowCall(p *pane, c provider.Call) (string, error) {
	const over = "End your turn. The answer comes to you."
	if !a.rolling(p) {
		return "", noSnow
	}
	if len(p.waits()) > 0 {
		// It goes by a ball that is not the one that the person has now.
		return "", errors.New("The person has said something new meanwhile. End your turn. It comes to you.")
	}
	s := a.theBall()
	switch c.Tool {
	case snowball.OfferRound:
		var in snowball.Round
		if err := readCall(c, &in); err != nil {
			return "", err
		}
		words, err := s.NewRound(p.Name, in)
		if err != nil {
			return "", err
		}
		if words != "" {
			p.say(p.Name + " took this for no part of the idea, so it is on the pile: " + textsafe.Line(words))
		}
		return "The person sees the round. " + over, nil
	case snowball.TooBig:
		var in struct{ Why string }
		if err := readCall(c, &in); err != nil {
			return "", err
		}
		return "The person decides. " + over, s.Big(in.Why)
	case snowball.SplitBall:
		var in struct{ One, Other snowball.Half }
		if err := readCall(c, &in); err != nil {
			return "", err
		}
		return "The person sees both. " + over, s.Halve(in.One, in.Other)
	case snowball.MakePage:
		var in struct {
			Sentence string
			snowball.Page
		}
		if err := readCall(c, &in); err != nil {
			return "", err
		}
		return "The person has the page. End your turn.", s.Write(in.Sentence, in.Page)
	}
	return "", crew.Refusal("Border-line has no such tool.")
}

var noSnow = errors.New("No snowball is rolling any more. End your turn.")

// freshSnow gives one round to an agent of another company. It gets the ball, and
// nothing of the conversation.
func (m *snowMode) freshSnow(p *pane) tea.Cmd {
	a := m.a
	agent, model, ok := a.reader2(p.Key)
	if !ok {
		p.say("No other tool can bring fresh snow now: none is set up, or its usage is empty. " + p.Name + " goes on.")
		return nil
	}
	if len(a.panes) >= maxTiles {
		p.say("There is no room for another tile, so no fresh snow can come. Close one first.")
		return nil
	}
	m.s.Fresh()
	tasks := a.crew.Give([]crew.Wish{{
		Title: "fresh snow", Text: m.s.ForVisitor(), Kind: snowVisit,
		Agent: agent, Model: model, Effort: readTask(p.Key).Effort(), Mode: "snowball", Apart: true,
	}})
	if len(tasks) == 0 {
		return m.noFreshSnow(p)
	}
	m.s.Visitor = tasks[0]
	p.say(a.named(agent, model) + " brings the next round. It gets only the ball.")
	a.save()
	return nil
}

func (m *snowMode) noFreshSnow(p *pane) tea.Cmd {
	p.say("The fresh snow did not come. " + p.Name + " goes on.")
	return m.tell(p, m.s.NotFresh)
}

// bringSnow takes the round of the other tool.
func (a *App) bringSnow(p *pane, c provider.Call) (string, error) {
	s := a.theBall()
	switch {
	case !a.bringsSnow(p):
		return "", errors.New("Only the agent that brings fresh snow can do this.")
	case s == nil || s.Visitor != a.number(p.who):
		return "", noSnow
	}
	var in snowball.Round
	if err := readCall(c, &in); err != nil {
		return "", err
	}
	if err := s.Visit(p.Name, in); err != nil {
		return "", err
	}
	return "The person sees them. End your turn.", nil
}

// lookAfterVisitor notes when the other tool brings nothing. The first one goes on
// then.
func (a *App) lookAfterVisitor(lead *pane) tea.Cmd {
	m := a.play().(*snowMode)
	if t, ok := a.crew.Task(m.s.Visitor); ok {
		if slices.Contains(a.modes.held["snowball"], t.Who) {
			return nil // a pause stopped it, and it goes on
		}
		switch a.crew.State(t.N) {
		case crew.Broken, crew.Finished, crew.Halted:
		default:
			return nil
		}
	}
	return m.noFreshSnow(lead)
}

// stop ends the rolling, and the page is next.
func (m *snowMode) stop(p *pane) tea.Cmd {
	var cmd tea.Cmd
	if t, ok := m.a.crew.Task(m.s.Visitor); ok && m.s.Phase == snowball.Visiting {
		cmd = m.a.stopThread(t.Who)
	}
	return tea.Batch(cmd, m.tell(p, m.s.Stop))
}

// two is how the person can name two offers in the prompt.
var two = regexp.MustCompile(`^\s*([123])\s*(?:\+|&|,|and)\s*([123])\s*$`)

// snowBox is the question that has to be open now, or nil.
func (a *App) snowBox(p *pane) *ask {
	if !a.rolling(p) || p.turn != 0 {
		return nil // it is still ending its turn, and could do more in it
	}
	m := a.play().(*snowMode)
	s, box := m.s, ownBox("snow")
	option := func(label, about string) provider.Option { return provider.Option{Label: label, About: about} }
	round := strconv.Itoa(s.Ball().Round)
	// said is for what the person types where no layer is asked for.
	said := func(words string) tea.Cmd { return m.tell(p, func() string { return words }) }
	switch {
	case s.Phase == snowball.Visiting:
		return nil
	case s.Phase == snowball.Ready:
		if len(p.waits()) > 0 {
			return nil // it is to change the page
		}
		return box("ready", "", "The page is ready. "+s.Count()+".", func(choice int, words string) tea.Cmd {
			switch choice {
			case 0:
				return said(words)
			case 1:
				a.showPage(p)
				return nil
			}
			return m.tell(p, s.GoOn)
		}, option("Look at it", ""), option("Keep rolling", ""))
	case s.TooBig != "":
		return m.bigBox(p, box, said)
	case s.Check:
		return m.checkBox(p, box, said)
	case len(s.Halves) == 2:
		half := func(name string, h snowball.Half) provider.Option {
			var names []string
			for _, n := range h.Layers {
				names = append(names, textsafe.Line(s.Find(n).Text))
			}
			return option(name, h.Sentence+" Layers: "+strings.Join(names, " · "))
		}
		k := box("halves "+round, "Two balls", "This is how the ball could be split. Which one do you roll first? The other one rests, and you can change over at any time.", func(choice int, words string) tea.Cmd {
			if choice == 0 {
				s.Halves = nil
				return said(words)
			}
			return m.tell(p, func() string { return s.Roll(choice % 3) })
		}, half("The first", s.Halves[0]), half("The second", s.Halves[1]), option("Don't split it", ""))
		k.apart = 2
		return k
	case len(s.Offers) > 0:
		return m.roundBox(p, box)
	case !a.rests(p):
		return nil
	}
	missing, instead, does := "the next round", "Stop rolling", s.Stop
	switch s.Phase {
	case snowball.Halving:
		missing, instead, does = "how to split the ball", "Don't split it", func() string { return s.Roll(0) }
	case snowball.Paging:
		missing, instead, does = "the page", "Keep rolling", s.GoOn
	}
	return box("go on", "", "The agent stopped, and this is still missing: "+missing+". Go on?", func(choice int, words string) tea.Cmd {
		switch choice {
		case 0:
			return said(words)
		case 1:
			return said("Go on.")
		}
		return m.tell(p, does)
	}, option("Go on", ""), option(instead, ""))
}

// roundBox has the three offers, and what is always there.
func (m *snowMode) roundBox(p *pane, box boxes) *ask {
	s := m.s
	offers := s.Offer()
	head := s.Count()
	if by := offers[0].By; by != p.Name {
		head += ", fresh snow from " + by
	}
	id := "round " + strconv.Itoa(offers[0].N) + m.sub + fmt.Sprint(s.Ball().Layers)
	var three []provider.Option
	for _, x := range offers {
		about := x.Way() + ". " + x.About
		if len(x.Takes) > 0 {
			var off []string
			for _, n := range x.Takes {
				if slices.Contains(s.Ball().Layers, n) {
					off = append(off, textsafe.Line(s.Find(n).Text))
				}
			}
			if len(off) > 0 {
				about = strings.TrimRight(about, ".") + ". It takes this off: " + strings.Join(off, " · ")
			}
		}
		three = append(three, provider.Option{Label: x.Text, About: about})
	}
	back := provider.Option{Label: "Back to the round"}
	own := func(words string) tea.Cmd {
		if x := two.FindStringSubmatch(words); x != nil && x[1] != x[2] {
			return m.tell(p, func() string { return s.Take(false, int(x[1][0]-'0'), int(x[2][0]-'0')) })
		}
		return m.tell(p, func() string { return s.Say(words) })
	}
	switch m.sub {
	case "two":
		pairs := [][2]int{{1, 2}, {1, 3}, {2, 3}}
		var options []provider.Option
		for _, x := range pairs {
			options = append(options, provider.Option{Label: offers[x[0]-1].Text + " + " + offers[x[1]-1].Text})
		}
		return box(id, head, "Which two stick together?", func(choice int, words string) tea.Cmd {
			switch choice {
			case 0:
				return own(words)
			case 4:
				m.sub = ""
				return nil
			}
			return m.tell(p, func() string { return s.Take(false, pairs[choice-1][:]...) })
		}, append(options, back)...)
	case "like":
		return box(id, head, "More like which one? You get three new ones.", func(choice int, words string) tea.Cmd {
			switch choice {
			case 0:
				return own(words)
			case 4:
				m.sub = ""
				return nil
			}
			return m.tell(p, func() string { return s.More(choice) })
		}, append(three, back)...)
	}
	k := box(id, head, s.Ball().Sentence+" What sticks?", func(choice int, words string) tea.Cmd {
		switch choice {
		case 0:
			return own(words)
		case 4, 5:
			m.sub = map[int]string{4: "two", 5: "like"}[choice]
			return nil
		case 6:
			return m.tell(p, s.None)
		case 7:
			return m.tell(p, s.YouPick)
		case 8:
			return m.freshSnow(p)
		case 9:
			return m.tell(p, s.Stop)
		}
		return m.tell(p, func() string { return s.Take(false, choice) })
	}, append(three,
		provider.Option{Label: "Two of them together"},
		provider.Option{Label: "More like this", About: "three new ones that go the way of one of these"},
		provider.Option{Label: "None, try again", About: "three new ones, and never these again"},
		provider.Option{Label: "You pick", About: "the agent's pick sticks, and is marked as its own"},
		provider.Option{Label: "Fresh snow", About: "another tool brings one round, and gets only the ball"},
		provider.Option{Label: "Stop rolling", About: "you get the page"})...)
	k.apart = 3
	return k
}

// bigBox is for a ball that is too big for one sentence. Nothing comes off by
// itself.
func (m *snowMode) bigBox(p *pane, box boxes, said func(string) tea.Cmd) *ask {
	s := m.s
	options := []provider.Option{{Label: "Knock a layer off", About: "it goes to the pile"}, {Label: "Keep it whole", About: "the sentence gets longer"}}
	if s.CanSplit() {
		options = append(options, provider.Option{Label: "Split it into two balls"})
	}
	return box("big", "Too much snow", "The ball is too big for one sentence. "+s.TooBig, func(choice int, words string) tea.Cmd {
		switch choice {
		case 0:
			s.TooBig = ""
			return said(words)
		case 1:
			m.pickLayer(p)
			return nil
		case 2:
			return m.tell(p, s.KeepWhole)
		}
		return m.tell(p, s.Split)
	}, options...)
}

// checkBox is the short question after five rounds.
func (m *snowMode) checkBox(p *pane, box boxes, said func(string) tea.Cmd) *ask {
	s := m.s
	options := []provider.Option{{Label: "Yes, keep rolling"}, {Label: "Go back to an earlier ball"}, {Label: "Stop rolling", About: "you get the page"}}
	if s.CanSplit() {
		options = append(options, provider.Option{Label: "Split it into two balls"})
	}
	return box("check "+strconv.Itoa(s.Ball().Round)+fmt.Sprint(s.Ball().Layers), s.Count(), "Is this still the idea that you want? "+s.Ball().Sentence, func(choice int, words string) tea.Cmd {
		switch choice {
		case 0:
			s.Check = false
			return said(words)
		case 1:
			return m.tell(p, s.Yes)
		case 2:
			m.pickEarlier(p)
			return nil
		case 3:
			return m.tell(p, s.Stop)
		}
		return m.tell(p, s.Split)
	}, options...)
}

// pickOne is a box with things to pick one of, by their numbers. The ball can have
// changed when the pick comes.
func (m *snowMode) pickOne(p *pane, title, say string, items []choice, do func(n int) (words string, ok bool)) {
	a := m.a
	a.open(&dialog{title: title, body: a.para(say), items: append([]choice{{label: "Not now"}}, items...), pick: func(c choice) tea.Cmd {
		n, err := strconv.Atoi(c.value)
		if err != nil {
			return nil
		}
		ok := a.theBall() == m.s
		if !ok {
			a.flash(meanwhile)
			return nil
		}
		cmd := m.tell(p, func() (words string) { words, ok = do(n); return words })
		if !ok {
			a.flash(meanwhile)
		}
		return cmd
	}})
}

func snowItem(x snowball.Snow) choice {
	about := "From " + x.Whose() + "."
	if x.About != "" {
		about = textsafe.Line(x.About) + " " + about
	}
	return choice{label: textsafe.Line(x.Text), about: about, value: strconv.Itoa(x.N)}
}

func (m *snowMode) pickLayer(p *pane) {
	var items []choice
	for _, x := range m.s.Layers() {
		items = append(items, snowItem(x))
	}
	m.pickOne(p, "Which layer comes off?", "It goes to the pile beside the ball, and can come back at any time.", items, m.s.Knock)
}

func (m *snowMode) pickFromPile(p *pane) {
	var items []choice
	for _, x := range m.s.Pile() {
		items = append(items, snowItem(x))
	}
	m.pickOne(p, "What comes back?", "It becomes a layer of the ball. The newest is first.", items, m.s.Back)
}

func (m *snowMode) pickEarlier(p *pane) {
	was := m.s.Ball().Was
	var items []choice
	for i, x := range slices.Backward(was) {
		if slices.Equal(x.Layers, m.s.Ball().Layers) {
			continue // that is the one that rolls
		}
		var names []string
		for _, n := range x.Layers {
			names = append(names, textsafe.Line(m.s.Find(n).Text))
		}
		about := "No layers."
		if len(names) > 0 {
			about = "Layers: " + strings.Join(names, " · ")
		}
		items = append(items, choice{label: "After round " + strconv.Itoa(x.Round), about: about, value: strconv.Itoa(i)})
	}
	if len(items) == 0 {
		m.a.flash("There is no other ball to go back to yet.")
		return
	}
	n := len(was)
	m.pickOne(p, "Back to which ball?", "What came after it goes to the pile.", items, func(i int) (string, bool) {
		if len(m.s.Ball().Was) != n {
			return "", false
		}
		words := m.s.Earlier(i)
		return words, words != ""
	})
}

// showPage opens the page, with what can become of it.
func (a *App) showPage(p *pane) {
	m := a.play().(*snowMode)
	s, page := m.s, m.s.Finished()
	a.open(&dialog{
		title: "The page",
		body:  func(w int) []canvas.Line { return markdown(page, w, a.colors()) },
		items: []choice{
			{label: "Not now"},
			{label: "Save it here and pause Snowball", about: "\"Go on with Snowball\" shows it again.", value: "keep"},
			{label: "Send it to Grill", about: "You are asked hard questions about it, before anything is built.", value: "grill", read: true},
			{label: "Keep rolling", value: "on"},
			{label: "Save it as a file in your project", value: "file", read: true},
			{label: "Throw the ball away", about: "The pile and the page are gone then, unless you saved it as a file.", value: "leave"},
		},
		pick: func(c choice) tea.Cmd {
			if a.theBall() != s || s.Phase != snowball.Ready || s.Finished() != page {
				a.flash(meanwhile)
				return nil
			}
			switch c.value {
			case "keep":
				return a.pauseMode()
			case "grill":
				return a.pageToGrill(page)
			case "on":
				return m.tell(p, s.GoOn)
			case "file":
				a.savePage(p, page, "snowball", "The page")
			case "leave":
				p.say("The snowball is gone. Nothing was built.")
				return a.endMode("snowball")
			}
			return nil
		},
	})
}

// pageToGrill opens the start box of Grill with the page. An agent wrote most of
// it, so it goes there as an agent's words. Snowball is paused once the person has
// said yes, and the ball stays.
func (a *App) pageToGrill(page string) tea.Cmd {
	if g, ok := a.modes.begun["grill"].(*grillMode); ok && g.g.Phase != grill.Given {
		a.flash("Grill has another plan open. Finish or end that one first.")
		return nil
	}
	return a.openGrill(opening{text: page, byLead: true})
}

// ballRows are what stands beside the conversation: the ball on its hill, the idea
// in one sentence, the layers and the pile.
func (a *App) ballRows(p *pane, w, h int) []canvas.Line {
	s, pal := a.theBall(), p.colors
	text, muted, accent := canvas.Style{Fg: pal.text}, canvas.Style{Fg: pal.muted}, canvas.Style{Fg: pal.accent, Bold: true}
	var words []canvas.Line
	words = append(words, canvas.Line{{Text: canvas.Truncate(s.Count(), w), Style: accent}})
	idea := s.Ball().Sentence
	if idea == "" {
		idea = textsafe.Line(s.Idea)
	}
	rows := wrap(canvas.Line{{Text: idea, Style: text}}, w, 0)
	words = append(append(words, rows[:min(len(rows), 6)]...), nil)
	for _, x := range s.Layers() {
		whose, _, _ := strings.Cut(x.Whose(), " ")
		if x.Its {
			whose += " picked"
		}
		words = append(words, canvas.Line{{Text: "+ " + canvas.Truncate(textsafe.Line(x.Text), w-5-canvas.Width(whose)), Style: text}, {Text: " · " + whose, Style: muted}})
	}
	pile := "The pile is empty"
	if n := len(s.Pile()); n > 0 {
		pile = strconv.Itoa(n) + " on the pile"
	}
	words = append(words, canvas.Line{{Text: pile, Style: muted}})
	if o := s.Other(); o != nil {
		words = append(words, canvas.Line{{Text: canvas.Truncate("Resting: "+o.Sentence, w), Style: muted}})
	}
	if len(words) > h {
		words = append(words[:max(0, h-1)], canvas.Line{{Text: "…", Style: muted}})
	}
	if pack := a.pack(); pack != nil && h-len(words) > hillH/2 {
		words = append(append(drawn(pack, hill(w, s), p.look.Accent, p.look.Bg), nil), words...)
	}
	return words
}

// hillH is how many pixels high the hill is with the ball on it.
const hillH = 26

// hill draws the ball on the hill. It is one step bigger and further down for each
// layer, and has a mark for each. After the page a snowman stands there.
func hill(w int, s *snowball.Snowball) modes.Drawing {
	rows := make([][]byte, hillH)
	for y := range rows {
		rows[y] = []byte(strings.Repeat(".", w))
	}
	ground := func(x int) int { return hillH - 4 - max(0, x-w/2)/3 }
	for x := range w {
		for y := ground(x); y < hillH; y++ {
			rows[y][x] = 'w'
			if y == ground(x) || (x+y)%7 == 0 && y > ground(x)+1 {
				rows[y][x] = 's'
			}
		}
	}
	put := func(x, y int, c byte) {
		if x >= 0 && x < w && y >= 0 && y < hillH {
			rows[y][x] = c
		}
	}
	// One warm window far away.
	for y, row := range []string{"..kkk..", ".kkkkk.", "kkkkkkk", ".kykyk.", ".kkkkk."} {
		for x := range row {
			if row[x] != '.' {
				put(x+1, ground(0)-5+y, row[x])
			}
		}
	}
	round := func(cx, bottom, r int) {
		for y := -r; y <= r; y++ {
			for x := -r; x <= r; x++ {
				switch d := x*x + y*y; {
				case d > r*r+r:
				case d > (r-1)*(r-1)+r-1:
					put(cx+x, bottom-r+y, 'k')
				case x+y > r/2:
					put(cx+x, bottom-r+y, 's')
				default:
					put(cx+x, bottom-r+y, 'w')
				}
			}
		}
	}
	if s.Phase == snowball.Ready {
		cx := w / 2
		round(cx, ground(cx), 6)
		round(cx, ground(cx)-11, 4)
		for _, x := range []int{-2, 2} {
			put(cx+x, ground(cx)-16, 'k')
		}
		put(cx, ground(cx)-15, 'y')
		for x := 6; x <= 12; x++ { // the page in its hand
			for y := 5; y <= 13; y++ {
				c := byte('w')
				if x == 6 || x == 12 || y == 5 || y == 13 {
					c = 'k'
				} else if y%2 == 1 && x > 7 && x < 11 {
					c = 'b'
				}
				put(cx+x, ground(cx)-y, c)
			}
		}
		return drawing(rows)
	}
	marks := s.Marks()
	r := min(3+len(marks), 10)
	cx := max(w-r-3-2*len(marks), w/2-2)
	bottom := ground(cx) + 1
	round(cx, bottom, r)
	// Where the marks go, from the middle out.
	at := [][2]int{{0, 0}, {-3, -2}, {3, 1}, {-1, 3}, {1, -4}, {-5, 1}, {4, -3}, {4, 4}, {-4, -5}, {-4, 5}, {6, 0}, {0, 6}}
	for i, mine := range marks {
		if i == len(at) {
			break // the list below has all of them
		}
		c := byte('b')
		if mine {
			c = 'p'
		}
		x, y := at[i][0]*(r+3)/10, at[i][1]*(r+3)/10
		if r > 5 {
			put(cx+x+1, bottom-r+y, c)
		}
		put(cx+x, bottom-r+y, c)
	}
	return drawing(rows)
}

func drawing(rows [][]byte) (d modes.Drawing) {
	for _, r := range rows {
		d = append(d, string(r))
	}
	return d
}
