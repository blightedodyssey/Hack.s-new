package ui

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/bottleneck"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/pick"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// Bottleneck finds the one thing that holds up a goal, has only that worked on, and
// measures before and after. internal/bottleneck has the numbers and the rules. This
// file has what the person and the agent that leads see of it. bottleneck_rounds.go
// has what is due when, and bottleneck_pipe.go draws the pipe.
//
// All is measured in the lead's copy. The work of the threads goes there, and only
// from there into the person's folder.

const bottleneckKey = "bottleneck"

func init() { plays[bottleneckKey] = func(a *App) play { return &narrow{clerk: clerk{a: a}} } }

type narrow struct {
	plainMode
	clerk
	f *bottleneck.Flow

	fresh bool   // the lead's copy has what is in the person's folder, for this round
	idle  bool   // the work was measured, and no thread has worked since
	kept0 string // what was last written to the file of the project
}

// The names of the tools that the lead has in this mode.
const (
	measureGoal    = "measure_goal"
	nameBottleneck = "name_bottleneck"
	giveWork       = "give_work"
	notNowTool     = "not_now"
)

var narrowTools = []provider.Tool{
	{
		Name:   measureGoal,
		About:  "Say how to measure the goal of the mode Bottleneck. Border-line runs the commands itself, in your copy, and the person says yes first. After that yes the way to measure stays as it is.",
		Schema: json.RawMessage(`{"type":"object","required":["kind"],"properties":{"kind":{"type":"string","enum":["seconds","number","yes_no","steps","person"],"description":"seconds: how long the command takes. number: the one number in the last line that it prints. yes_no: whether it passes. steps: a short list, each with its own command. person: they look, and say whether it is better"},"command":{"type":"string","description":"for seconds, number and yes_no: one line for sh. It passes when its exit code is 0"},"target":{"type":"number","description":"for seconds and number: the goal"},"unit":{"type":"string","description":"for number: a short word, such as MB"},"higher":{"type":"boolean","description":"for number: true if more is better"},"steps":{"type":"array","items":{"type":"object","required":["title","line"],"properties":{"title":{"type":"string"},"line":{"type":"string","description":"one line for sh"}}}},"look":{"type":"string","description":"for person: what to look at, and how to open it"},"others":{"type":"string","description":"the command for the project's tests. It runs each time, and new failures mean no. Leave it out if there are none"}}}`),
	},
	{
		Name:   nameBottleneck,
		About:  "Name what holds up the goal, the one that holds up the most first. The person says which one it is. Each needs something that Border-line has seen itself: a check that it ran, or a command or a file that a thread has run or read. When it is the person, such as a decision or a sign-in, say in you the one thing that they have to do.",
		Schema: json.RawMessage(`{"type":"object","required":["list"],"properties":{"list":{"type":"array","items":{"type":"object","required":["title","why"],"properties":{"title":{"type":"string","description":"in a few plain words"},"why":{"type":"string","description":"why this holds up the rest, in one sentence for the person"},"check":{"type":"integer","description":"the number of the check whose receipt is behind it"},"step":{"type":"string","description":"or a piece of the command or the file name, word for word, as a thread ran or read it"},"you":{"type":"string","description":"only if it is the person: what they have to do"}}}},"equal":{"type":"boolean","description":"true if the first two look equally bad"},"squeeze":{"type":"string","description":"how to get more out of what is there, without building something new: turn off, reorder, remove, reuse"}}}`),
	},
	{
		Name:   giveWork,
		About:  "Give out work on the bottleneck of now, instead of start_threads. Each thread says how it helps, and the person reads that sentence. When all are done, Border-line measures again by itself.",
		Schema: json.RawMessage(`{"type":"object","required":["bottleneck","threads"],"properties":{"bottleneck":{"type":"string","description":"its name, word for word"},"threads":{"type":"array","items":{"type":"object","required":["title","task","helps"],"properties":{"title":{"type":"string"},"task":{"type":"string","description":"all that it needs to know"},"helps":{"type":"string","description":"how this helps the bottleneck, in one sentence"},"kind":{"type":"string","description":"as in start_threads"},"size":{"type":"string","enum":["small","medium","large"]},"agent":{"type":"string","description":"only if you disagree with the pick"},"reason":{"type":"string","description":"why"}}}}}}`),
	},
	{
		Name:   notNowTool,
		About:  "Put something on the list of what is not now, because it is not the bottleneck. Nothing on it is started, and nothing is lost.",
		Schema: json.RawMessage(`{"type":"object","required":["text"],"properties":{"text":{"type":"string","description":"one line"}}}`),
	},
}

func (m *narrow) tools() []provider.Tool { return narrowTools }

// project is what stays with a project when the mode is over: the goal and the list.
type project struct {
	Goal   string   `json:"goal"`
	NotNow []string `json:"not_now,omitempty"`
}

func projectFile(dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return filepath.Join(config.DataDir(), "bottleneck", hex.EncodeToString(sum[:12])+".json")
}

func readProject(dir string) (p project) {
	b, err := os.ReadFile(projectFile(dir))
	if err != nil || len(b) > 1<<20 || json.Unmarshal(b, &p) != nil {
		return project{}
	}
	if p.Goal, err = bottleneck.Line("the goal", p.Goal); err != nil {
		p.Goal = ""
	}
	return p
}

// keepProject writes it when something has changed.
func (m *narrow) keepProject() tea.Cmd {
	b, err := json.Marshal(project{Goal: m.f.Goal, NotNow: m.f.NotNow})
	if err != nil || string(b) == m.kept0 {
		return nil
	}
	m.kept0 = string(b)
	name := projectFile(m.a.dir)
	return m.a.errands.do(func() tea.Msg {
		err := os.MkdirAll(filepath.Dir(name), 0o700)
		if err == nil {
			err = config.WriteFile(name, b, 0o600)
		}
		if err == nil {
			return nil
		}
		return ranMsg(func() tea.Cmd {
			m.a.flash("The goal and the list could not be saved for this project: " + textsafe.Line(err.Error()))
			return nil
		})
	})
}

func (m *narrow) begin(o opening) tea.Cmd {
	a := m.a
	was := readProject(a.dir)
	if o.text == "" {
		a.open(a.writing("What is the goal?", "One sentence, such as: the app opens in under a second. Or: a friend can install this.", "The goal", "Go on", was.Goal, func(text string) tea.Cmd {
			o.text = text
			return m.begin(o)
		}))
		return nil
	}
	if !a.cfg.Worktrees {
		a.flash("Bottleneck needs copies of your project. They are off in your settings file.")
		return nil
	}
	goal, err := bottleneck.Line("the goal", o.text)
	if err != nil {
		a.flash("That is too long for a goal. One sentence is enough.")
		return nil
	}
	d := &dialog{title: "Work on one bottleneck at a time?", body: a.para("Looking at your folder…"), late: true}
	a.open(d)
	dir := a.dir
	return a.errands.do(func() tea.Msg {
		_, err := worktree.Root(dir)
		return ranMsg(func() tea.Cmd { m.startBox(d, o, goal, was.NotNow, err); return nil })
	})
}

// startBox shows the goal, how it goes, and who looks for the bottleneck.
func (m *narrow) startBox(d *dialog, o opening, goal string, list []string, err error) {
	a := m.a
	if err != nil {
		a.found(d, dialog{body: a.para("Bottleneck needs a git project, because all work is done in copies: " + err.Error() + ".")})
		return
	}
	f := bottleneck.New(goal, list)
	m.f = f
	who, err := m.scout()
	if err != nil {
		a.found(d, dialog{body: a.para(err.Error())})
		return
	}
	said := "Your goal:"
	if o.byLead {
		said = "The agent that leads wrote this goal for you:"
	}
	body := []string{said, indent(goal), ""}
	if o.reason != "" {
		body = append(body, "It says why: "+textsafe.Line(o.reason), "")
	}
	body = append(body,
		"1. The agent that leads says how to measure it. You say yes, and Border-line measures how it is now.",
		"2. One agent looks for what holds it up. You say which one it is.",
		"3. Only that is worked on. All else goes on the list of what is not now.",
		"4. Border-line measures again. If it didn't move, the work isn't kept.", "")
	if n := len(f.NotNow); n > 0 {
		body = append(body, "On the list from last time: "+plural(n, "thing")+".", "")
	}
	body = append(body, "Who looks: "+who.Note, "", "It is told, with what was measured:", who.Text)
	a.found(d, dialog{
		body:  a.para(body...),
		items: []choice{{label: "Not now"}, {label: "Start", about: "Nothing goes into your folder before you have seen what it did to the goal.", value: "yes", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			cmd := a.modeOn(bottleneckKey, m)
			a.crew.Agreed(crew.Lead)
			m.tell("The goal, in the person's words: " + goal + "\n\nSay with measure_goal how to measure it. If it can't be measured, ask the person, and offer two or three things near it that can be, or take the kind person.")
			return cmd
		},
	})
}

// wish is a thread of this mode.
func (m *narrow) wish(w wished) (crew.Wish, error) {
	lead := m.a.tileOf(crew.Lead)
	if lead == nil {
		return crew.Wish{}, errors.New("There is no agent that leads here.")
	}
	x, err := m.a.wish(lead, w)
	x.Mode = bottleneckKey
	x.Note = cmp.Or(x.Note, m.a.named(x.Agent, x.Model))
	return x, err
}

// scout is the thread that looks for what holds up the goal.
func (m *narrow) scout() (crew.Wish, error) {
	f := m.f
	s := "The goal of the person is:\n\n" + f.Goal + "\n\n"
	if f.Before != nil {
		s += "It is at " + f.Gauge.Says(f.Before) + ", and the goal is " + f.Gauge.Aim() + ".\n"
		for _, x := range f.Gauge.Series(1) {
			s += "Border-line measures it with: " + x.Line + "\n"
		}
		s += "\n"
	}
	s += "Go through the whole way to that goal, from its start to its end, and find what holds it up. Only read and measure. Change nothing and fix nothing, not even something small.\n\n" +
		"Report a short list, the worst first. For each one: what it is in a few plain words, the exact command that you ran or the file that you read, and what that showed. A feeling is not enough. Then the parts that are fine, in one line. " +
		"Say also if it waits for the person, such as for a decision, a sign-in or a test that only they can do. And say how one could get more out of the worst one without building something new."
	if len(f.Learned) > 0 {
		s += "\n\nIt was not this:\n- " + strings.Join(f.Learned, "\n- ")
	}
	if len(f.NotNow) > 0 {
		s += "\n\nThese came up before and were not it. That can be different now:\n- " + strings.Join(f.NotNow, "\n- ")
	}
	return m.wish(wished{Title: "Find what holds it up", Task: s, Kind: string(pick.CodeQuestions)})
}

func (m *narrow) over() bool { return m.f.Stage == bottleneck.Reached }

type narrowState struct {
	Flow *bottleneck.Flow `json:"flow"`
	Idle bool             `json:"idle,omitempty"`
}

func (m *narrow) state() any { return narrowState{m.f, m.idle} }

func (m *narrow) load(b json.RawMessage) error {
	var s narrowState
	if json.Unmarshal(b, &s) != nil || s.Flow == nil {
		return errors.New("it can't be read")
	}
	if err := s.Flow.Check(); err != nil {
		return err
	}
	if m.f, m.idle = s.Flow, s.Idle; m.f.Stage == bottleneck.Keeping {
		m.f.Stage = bottleneck.Result // that box is gone
	}
	return nil
}

func (m *narrow) rests() tea.Cmd { m.clear(); return nil }

// works reports whether this is one of the threads that work on the bottleneck.
func (m *narrow) works(p *pane) bool { return p != nil && slices.Contains(m.f.Threads, string(p.who)) }

func (m *narrow) refuses(p *pane, action string) string {
	if action == "send" && m.works(p) && m.f.Stage != bottleneck.Working {
		return "This work is being measured. Wait for what comes of it."
	}
	if action == "gather" && m.a.isLead(p) {
		return "Other work waits until Bottleneck is over."
	}
	if action != "keep" && action != "handoff" {
		return ""
	}
	switch {
	case threadIs(p, m.f.Scout):
		return "This copy was only for measuring, so nothing goes from here into your folder."
	case m.works(p), m.a.isLead(p) && m.f.Stage != bottleneck.Keeping:
		return "This is measured first, so that only what helps goes into your folder. To do it all the same, end Bottleneck first."
	}
	return ""
}

func (m *narrow) stops(tool string, who crew.Who) string {
	switch {
	case tool == startThreads && m.f.Stage == bottleneck.Working:
		return "Only the bottleneck is worked on now: " + m.f.The().Title + ". Use give_work, and say for each thread how it helps that. Put anything else on the list with not_now."
	case tool == startThreads && m.f.Stage == bottleneck.Yours:
		return "The person is the bottleneck now, so no work starts that only looks busy. Help them with what they have to do: " + m.f.The().You
	case tool == startThreads:
		return "Nothing is worked on before the person has said what the bottleneck is."
	case tool == messageThread && slices.Contains(m.f.Threads, string(who)) && m.f.Stage != bottleneck.Working:
		return "The work is being measured now. End your turn. The result comes to you by itself."
	}
	return ""
}

// says is where it is, all in Border-line's own words: also the bar shows this.
func (m *narrow) says(p *pane) string {
	if p != nil && !m.a.isLead(p) && !m.works(p) && !threadIs(p, m.f.Scout) {
		return ""
	}
	if p != nil && m.a.isLead(p) && m.open != nil {
		switch m.f.Stage {
		case bottleneck.Yours:
			return "It's you. Go to it and answer there."
		case bottleneck.Result:
			return "Before and after are there. Go to it and answer there."
		case bottleneck.Picking:
			return "Which one is the bottleneck? Go to it and answer there."
		}
		return "Bottleneck asks you something. Go to it and answer there."
	}
	s := map[bottleneck.Stage]string{
		bottleneck.Setting: "how to measure the goal", bottleneck.Before: "measuring", bottleneck.Looking: "looking for the bottleneck",
		bottleneck.Picking: "looking for the bottleneck", bottleneck.Yours: "it's you", bottleneck.Working: "only the bottleneck is worked on",
		bottleneck.Joining: "measuring again", bottleneck.After: "measuring again", bottleneck.Result: "before and after are there",
		bottleneck.Keeping: "before and after are there", bottleneck.Next: "looking for the next one", bottleneck.Stuck: "two were not it", bottleneck.Reached: "the goal is reached",
	}[m.f.Stage]
	if g := m.f.Gauge; g != nil && g.Kind != bottleneck.Number && m.f.Now() != nil { // a unit is a word of an agent
		s += ", " + g.Says(m.f.Now())
	}
	return s
}

func (m *narrow) creature(p *pane) (modes.Drawing, string) {
	pack := modes.Find(bottleneckKey)
	name, event := "plumber", "works"
	switch {
	case m.a.isLead(p):
		if m.f.Stage == bottleneck.Yours {
			name = "sign"
		}
		if len(p.asks) > 0 {
			event = "asks"
		}
	case m.works(p):
	case threadIs(p, m.f.Scout):
		name = "sleeper"
	default:
		return nil, ""
	}
	if event == "works" && p.state != working {
		if event = "waits"; name == "plumber" {
			name = "sleeper"
		}
	}
	return pack.Drawing(name, "small"), pack.Line(event, p.gen+m.f.Round)
}

func (m *narrow) items() []choice {
	list := []choice{
		{label: "Show the pipe", about: m.says(nil) + ".", value: "pipe"},
		{label: "Put something on the list", about: "It is not started, and not forgotten.", value: "later"},
	}
	if len(m.f.NotNow) > 0 {
		list = append(list, choice{label: "Do something from the list anyway", about: plural(len(m.f.NotNow), "thing") + " not now.", value: "anyway"})
	}
	return list
}

func (m *narrow) picked(value string) tea.Cmd {
	a := m.a
	switch value {
	case "pipe":
		m.pipe()
	case "later":
		a.open(a.writing("What is not now?", "One line. It goes on the list, and nothing on the list is started.", "Not now", "Put it there", "", func(text string) tea.Cmd {
			if !m.f.Later(text) {
				a.flash("That is on the list already, or too long for one line.")
			}
			a.save()
			return nil
		}))
	case "anyway":
		items := []choice{{label: "Leave them there"}}
		for i, s := range m.f.NotNow {
			items = append(items, choice{label: textsafe.Line(s), value: strconv.Itoa(i)})
		}
		a.open(&dialog{title: "Not now", body: a.para("None of these is the bottleneck."), items: items, pick: func(c choice) tea.Cmd {
			if i, err := strconv.Atoi(c.value); err == nil && i < len(m.f.NotNow) {
				m.anyway(m.f.NotNow[i])
			}
			return nil
		}})
	}
	return nil
}

// anyway starts something from the list, in a thread that has nothing to do with the
// rounds. Its work stays in its own copy until the person takes it.
func (m *narrow) anyway(s string) {
	a := m.a
	w, err := m.wish(wished{Title: s, Task: s, Kind: string(pick.SmallChange)})
	if err != nil {
		a.flash(err.Error())
		return
	}
	w.Apart = true
	a.open(&dialog{
		title: "This is not the bottleneck. Do it all the same?",
		body:  a.para("Who does it: "+w.Note, "", "It is told:", w.Text, "", "It works in its own copy, and you put that into your folder yourself. It also delays measuring, because a time is only measured while nobody works."),
		items: []choice{{label: "Leave it on the list"}, {label: "Do it", value: "yes", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "yes" && len(a.crew.Give([]crew.Wish{w})) > 0 {
				m.f.Off(s)
				a.crew.Note(crew.Lead, "The person has started this from the list themselves, although it is not the bottleneck: "+s)
				a.save()
			}
			return nil
		},
	})
}

// tell says something to the lead that wakes it. The person reads it in its tile.
func (m *narrow) tell(text string) {
	m.a.crew.Result(crew.Lead, "From Border-line, about the bottleneck: "+text)
}

func (m *narrow) call(c provider.Call) (string, error) {
	f := m.f
	unread := crew.Refusal("Border-line could not read this.")
	switch c.Tool {
	case measureGoal:
		var in struct {
			Kind, Command, Unit, Look, Others string
			Target                            float64
			Higher                            bool
			Steps                             []bottleneck.Part
		}
		if json.Unmarshal(c.Args, &in) != nil {
			return "", unread
		}
		if f.Stage != bottleneck.Setting {
			return "", crew.Refusal("How to measure the goal is fixed already, so that before and after fit together.")
		}
		g := bottleneck.Gauge{Kind: bottleneck.Kind(in.Kind), Line: strings.TrimSpace(in.Command), Steps: in.Steps, Unit: textsafe.Line(in.Unit), Target: in.Target, Higher: in.Higher, Look: textsafe.Line(in.Look), Others: strings.TrimSpace(in.Others)}
		if bad := g.Bad(); bad != "" {
			return "", crew.Refusal(bad)
		}
		if g.Kind == bottleneck.Person {
			g.Line = ""
		}
		f.Gauge, f.Round, f.Stage = &g, max(1, f.Round), bottleneck.Before
		return askedFirst, nil
	case nameBottleneck:
		var in struct {
			List []struct {
				Title, Why, Step, You string
				Check                 int
			}
			Equal   bool
			Squeeze string
		}
		if json.Unmarshal(c.Args, &in) != nil {
			return "", unread
		}
		if f.Stage != bottleneck.Looking {
			return "", crew.Refusal("Now is not the time to name one. " + m.where())
		}
		var cards []bottleneck.Card
		for _, x := range in.List {
			y := bottleneck.Card{Title: x.Title, Why: x.Why, You: x.You}
			if seen, err := m.seen(x.Check, x.Step); err == nil {
				if y.Seen = seen.What; seen.Line != "" {
					y.Seen += ": " + seen.Line
				}
			} else if strings.TrimSpace(x.You) == "" {
				return "", crew.Refusal("Nothing was done, because of " + textsafe.Line(x.Title) + ": " + err.Error() + ".")
			}
			cards = append(cards, y)
		}
		if err := f.Name(cards, in.Equal, in.Squeeze); err != nil {
			return "", crew.Refusal("Nothing was done: " + err.Error() + ".")
		}
		return "The person is asked which one it is. End your turn. The answer comes to you by itself.", nil
	case giveWork:
		return m.give(c)
	case notNowTool:
		var in struct{ Text string }
		if json.Unmarshal(c.Args, &in) != nil {
			return "", unread
		}
		if !f.Later(in.Text) {
			return "", crew.Refusal("That is on the list already, or too long for one line.")
		}
		return "It is on the list.", nil
	}
	return "", crew.Refusal("Border-line has no such tool.")
}

// where says to the lead what is due now.
func (m *narrow) where() string {
	switch m.f.Stage {
	case bottleneck.Setting:
		return "Say first how to measure the goal, with measure_goal."
	case bottleneck.Looking:
		return "Find out what holds it up, with the report of the thread that looks or with run_check. Then name it with name_bottleneck."
	case bottleneck.Yours:
		return "The person is the bottleneck: " + m.f.The().You
	case bottleneck.Working:
		return "The bottleneck is " + m.f.The().Title + "."
	}
	return "Something is being measured, or the person is asked. End your turn."
}

// give gives out work, if it is about the bottleneck.
func (m *narrow) give(c provider.Call) (string, error) {
	var in struct {
		Bottleneck string
		Threads    []struct {
			wished
			Helps string
		}
	}
	if json.Unmarshal(c.Args, &in) != nil {
		return "", crew.Refusal("Border-line could not read this.")
	}
	if m.f.Stage != bottleneck.Working {
		return "", crew.Refusal("No work starts now. " + m.where())
	}
	x := m.f.The()
	if !strings.EqualFold(strings.TrimSpace(in.Bottleneck), x.Title) {
		return "", crew.Refusal("The bottleneck is " + x.Title + ", and nothing else is worked on now. Put this on the list with not_now.")
	}
	var want []crew.Wish
	for _, t := range in.Threads {
		helps, err := bottleneck.Line("how it helps", t.Helps)
		if err != nil {
			return "", crew.Refusal("Each thread has to say in one sentence how it helps this bottleneck: " + x.Title + ". If it doesn't, put it on the list with not_now.")
		}
		t.Task += "\n\nThis is for one thing only, which holds up the goal: " + x.Title + ". " + x.Why + "\nThe goal: " + m.f.Goal + "\nLeave alone what else you notice, and say it in one line of your report." + m.untouched()
		w, err := m.wish(t.wished)
		if err != nil {
			return "", err
		}
		w.Note += "\nHow it helps, says the agent that leads: " + textsafe.Line(helps)
		want = append(want, w)
	}
	tasks, asked, err := m.a.crew.Propose(m.a.tileOf(crew.Lead).turn, want, false)
	if err != nil {
		return "", err
	}
	var names []string
	for _, n := range tasks {
		names = append(names, "t"+strconv.Itoa(n))
	}
	m.f.Threads, m.idle = append(m.f.Threads, names...), false
	if asked {
		return "The person is asked whether " + and(names) + " may start. End your turn. When all are done, Border-line measures again.", nil
	}
	return and(names) + " started. End your turn. When all are done, Border-line measures again.", nil
}

// untouched says what measures the goal, so that nobody changes that.
func (m *narrow) untouched() (s string) {
	g := m.f.Gauge
	for _, x := range g.Series(1) {
		s += "\n    " + x.Line
	}
	if s == "" {
		return ""
	}
	return fmt.Sprintf("\nThe goal is measured with these commands. Don't change them, nor the files that they name:%s", s)
}
