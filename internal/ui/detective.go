package ui

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/casefile"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/pick"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// Detective proves what causes a bug before anybody fixes it. internal/casefile
// has the rules: which cards there are, and when a proof is one. This file has what
// the person and the agent that leads see of it. detective_proofs.go has the proofs
// and what comes after them, and detective_board.go draws the clue board.
//
// One thread looks for the cause, in a copy of its own. Nothing of that copy ever
// goes into the person's folder. Another one fixes it, after the person's yes, and
// begins with their files and the test.

const detectiveKey = "detective"

func init() { plays[detectiveKey] = func(a *App) play { return &detective{a: a} } }

type detective struct {
	plainMode
	a *App
	c *casefile.Case

	stuck  bool      // two fixes did not hold, and the person has to say how it goes on
	tested bool      // the fix was looked at since its thread last worked
	open   *ask      // what the person is asked now, if it has to come back
	busy   bool      // something is being looked at, so nothing else begins
	later  []tea.Cmd // what quiet has put up, for the next chance to return it
	handed bool      // the fix is on its way into the lead's copy, or was
	inLead bool      // it is there
	gen    int       // goes up when the mode is paused or over: what was begun before is void
}

// The names of the tools that the lead has in a case.
const (
	pinClue   = "pin_clue"
	crossOut  = "cross_out"
	proveIt   = "prove"
	otherEyes = "second_detective"
)

var caseTools = []provider.Tool{
	{
		Name: pinClue,
		About: "Pin a card to the clue board of the case. It needs something that Border-line has seen itself: the number of a check that it ran, or a command or a file that a thread has run or read. " +
			"Without that there is no card.",
		Schema: json.RawMessage(`{"type":"object","required":["text"],"properties":{` +
			`"text":{"type":"string","description":"the clue, in a few plain words"},` +
			`"check":{"type":"integer","description":"the number of the check whose receipt is behind it"},` +
			`"step":{"type":"string","description":"or a piece of the command or the file name, word for word, as a thread ran or read it"},` +
			`"suspect":{"type":"string","description":"what could cause the bug, in a few words. The same words mean the same suspect"},` +
			`"against":{"type":"boolean","description":"true if the clue speaks against this one being the cause"}}}`),
	},
	{
		Name:  crossOut,
		About: "Rule out a suspect, or cross out a clue that turned out wrong. It stays on the board, with the reason. A suspect needs a clue that speaks against it.",
		Schema: json.RawMessage(`{"type":"object","required":["why"],"properties":{` +
			`"suspect":{"type":"string","description":"the words of the suspect"},"clue":{"type":"integer","description":"or the number of the clue"},` +
			`"why":{"type":"string","description":"the reason, in a few plain words"}}}`),
	},
	{
		Name: proveIt,
		About: "Have Border-line try to prove something about the bug. It runs the test itself and ticks the proof itself. What an agent says never counts. The person says yes to the runs first, and the result comes to you by itself. " +
			"fails: the test shows the bug every time. began: since which version it does. undone: with only the suspect lines switched off in the detective's copy it passes, and with them back it fails again. fix: look at the fix once more.",
		Schema: json.RawMessage(`{"type":"object","required":["proof"],"properties":{` +
			`"proof":{"type":"string","enum":["fails","began","undone","fix"]},` +
			`"command":{"type":"string","description":"for fails: one line for sh that runs only the test. It passes when its exit code is 0"},` +
			`"failure":{"type":"string","description":"for fails: a piece of a line that the test prints because of this bug and at no other time, word for word"},` +
			`"minutes":{"type":"integer","description":"for fails: when to stop a run that does not end. 10 if left out"},` +
			`"look":{"type":"string","description":"for fails, only if no command can show the bug, such as a wrong color: what the person should look at, and how to open it. They then say themselves whether it is wrong"},` +
			`"why":{"type":"string","description":"for undone: why these lines cause the bug, in words that a beginner understands"},` +
			`"others":{"type":"string","description":"for undone: the command that runs the project's other tests. Leave it out if there are none"}}}`),
	},
	{
		Name:   otherEyes,
		About:  "Ask the person whether another agent shall look at the case with fresh eyes, when the detective is stuck. The clues stay, and the proofs begin anew.",
		Schema: json.RawMessage(`{"type":"object","required":["why"],"properties":{"why":{"type":"string","description":"what the first one is stuck on"}}}`),
	},
}

func (m *detective) tools() []provider.Tool { return caseTools }

// title is what the start box is called.
const openIt = "Open a case?"

func (m *detective) begin(o opening) tea.Cmd {
	a := m.a
	if o.text == "" {
		a.open(a.writing("What goes wrong?", "Say it in your own words: what you do, what happens, and what should happen.", "The bug", "Go on", "", func(text string) tea.Cmd {
			o.text = text
			return m.begin(o)
		}))
		return nil
	}
	if !a.cfg.Worktrees {
		a.flash("A case needs copies of your project. They are off in your settings file.")
		return nil
	}
	d := &dialog{title: openIt, body: a.para("Looking at your folder…"), late: true}
	a.open(d)
	dir := a.dir
	return a.errands.do(func() tea.Msg {
		_, err := worktree.Root(dir)
		return ranMsg(func() tea.Cmd { m.startBox(d, o, err); return nil })
	})
}

// startBox shows the case, who looks into it, and what they are told.
func (m *detective) startBox(d *dialog, o opening, err error) {
	a := m.a
	if err != nil {
		a.found(d, dialog{body: a.para("A case needs a git project, because the detective works in a copy of its own: " + err.Error() + ".")})
		return
	}
	w := wished{Title: "Find the cause", Task: detectiveWords(o.text), Kind: string(pick.Tests)}
	if len(o.agents) > 0 {
		w.Agent, w.Reason = o.agents[0], cmp.Or(o.reason, "it fits this case")
	}
	who, err := m.wish(w)
	if err != nil {
		a.found(d, dialog{body: a.para(err.Error())})
		return
	}
	said := "You said:"
	if o.byLead {
		said = "The agent that leads wrote this for you:"
	}
	body := []string{said, indent(o.text), ""}
	if o.reason != "" {
		body = append(body, "It says why: "+o.reason, "")
	}
	body = append(body, "The detective: "+who.Note, "",
		"First comes proof, then the fix:",
		"1. A test shows the bug every time.",
		"2. Since when it is there.",
		"3. Without the cause the test passes, and with it, it fails again.",
		"Only when all three are there does the board say PROVEN, and only then you are asked about a fix. Border-line runs the tests for that itself, and asks you first.", "",
		"The detective is told:", who.Text)
	a.found(d, dialog{
		body:  a.para(body...),
		items: []choice{{label: "Not now"}, {label: "Open the case", about: "The detective works in its own copy. Nothing from there goes into your folder.", value: "yes", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			tasks := a.crew.Give([]crew.Wish{who})
			if len(tasks) == 0 {
				return nil
			}
			m.c = casefile.New(o.text, "t"+strconv.Itoa(tasks[0]))
			m.c.Step = casefile.Looking
			return a.modeOn(detectiveKey, m)
		},
	})
}

// wish is a thread of the case.
func (m *detective) wish(w wished) (crew.Wish, error) {
	lead := m.a.tileOf(crew.Lead)
	if lead == nil {
		return crew.Wish{}, errors.New("There is no agent that leads here.")
	}
	x, err := m.a.wish(lead, w)
	x.Mode = detectiveKey
	x.Note = cmp.Or(x.Note, m.a.named(x.Agent, x.Model))
	return x, err
}

func detectiveWords(bug string) string {
	return "There is a bug. The person says:\n\n" + bug + "\n\n" +
		"You are the detective. Find what causes it. Do not fix anything, not even something small that you see on the way.\n\n" +
		"First write the smallest test that shows the bug, in your copy of the project. It has to fail because of this bug and for no other reason. Put it into a new file, and change no file that is there already.\n\n" +
		"Then end your turn and report: the exact command that runs only this test, a piece of a line that it prints only because of the bug, what could cause it, the most likely first, and the command that runs the project's other tests. " +
		"If you can't show the bug, say what you tried, and the one thing that you would need to know."
}

// over reports whether the case is closed.
func (m *detective) over() bool { return !m.c.On() }

type caseState struct {
	Case  *casefile.Case `json:"case"`
	Stuck bool           `json:"stuck,omitempty"`
	Open  string         `json:"open,omitempty"` // the person was asked to look at something
}

func (m *detective) state() any {
	s := caseState{Case: m.c, Stuck: m.stuck}
	if m.open != nil {
		s.Open = m.open.id
	}
	return s
}

func (m *detective) load(b json.RawMessage) error {
	var s caseState
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New("it can't be read")
	}
	if s.Case == nil {
		return errors.New("there is no case in it")
	}
	if err := s.Case.Check(); err != nil {
		return err
	}
	m.c, m.stuck = s.Case, s.Stuck
	if s.Open == eyes || s.Open == "second" {
		m.a.crew.Note(crew.Lead, "The window closed before the person had answered what you asked them. Ask again.")
	}
	return nil
}

// threadIs reports whether p is the tile of this thread.
func threadIs(p *pane, who string) bool { return p != nil && who != "" && string(p.who) == who }

func (m *detective) refuses(p *pane, action string) string {
	fixer := threadIs(p, m.c.Fixer)
	if action == "send" && fixer {
		switch {
		case m.c.Step == casefile.Held:
			return "This fix was tested as it is now, so nothing changes it any more. Look at it, or end the case first."
		case m.tested && m.checking():
			return "Border-line looks at this fix. Wait for what comes of it."
		}
	}
	if action != "keep" && action != "handoff" {
		return ""
	}
	if m.a.isLead(p) {
		if !m.inLead {
			return "A case is open, so nothing goes from here into your folder before a fix holds. To do it all the same, end the case first."
		}
		return ""
	}
	t, ok := m.a.crew.Task(m.a.number(p.who))
	switch {
	case !ok || t.Mode != detectiveKey:
		return ""
	case !fixer:
		return "This copy is for the detective's experiments, so nothing goes from here into your folder. The fix comes from another one."
	case !m.handed: // Border-line has looked right before that whether it is still the tested one
		return "Nobody knows yet whether this fix holds. Border-line checks it first."
	}
	return ""
}

// checking reports whether something is being looked at, or the person is asked.
func (m *detective) checking() bool {
	return m.busy || m.open != nil || len(m.a.checks.list) > 0
}

// rests takes back all that waits for an answer or runs. With the mode, step asks
// anew for what is still due.
func (m *detective) rests() tea.Cmd {
	m.gen++
	if lead := m.a.tileOf(crew.Lead); lead != nil && m.open != nil {
		lead.answered(m.open)
	}
	if m.open != nil || len(m.a.checks.list) > 0 {
		m.a.crew.Note(crew.Lead, "The mode Detective was paused or ended, so what you had asked Border-line for in the case is off.")
	}
	m.open, m.tested = nil, false
	m.a.checks.drop(m.a)
	return nil
}

func (m *detective) stops(tool string, who crew.Who) string {
	switch tool {
	case startThreads:
		if m.c.MayFix() {
			return "The fix is with " + m.c.Fixer + " already. Other work waits until the case is closed."
		}
		return "The cause is not proven yet, so no other thread can start, and nobody fixes anything. Border-line starts the fix itself when all proofs are there and the person has said yes."
	case messageThread:
		switch {
		case string(who) == m.c.Detective && m.c.MayFix():
			return "The detective is done. The fix builds on its test, so its copy stays as it is."
		case string(who) == m.c.Fixer && m.c.Step == casefile.Held:
			return "The fix holds, and waits for the person to look at it."
		case string(who) == m.c.Fixer && m.tested && !m.stuck && m.checking():
			return "Border-line looks at the fix now. End your turn. The result comes to you by itself."
		case string(who) == m.c.Fixer && m.stuck:
			return "Two fixes did not hold. The person is asked how it goes on. End your turn."
		}
	}
	return ""
}

// says is the same everywhere: in the board, the tiles, the top of the window and
// the bar. All of it is Border-line's own words.
func (m *detective) says(p *pane) string {
	lead := m.a.isLead
	if p != nil && !lead(p) && !threadIs(p, m.c.Detective) && !threadIs(p, m.c.Fixer) {
		return ""
	}
	if p != nil && lead(p) && m.open != nil {
		switch {
		case m.open.id == eyes, m.open.id == "others", m.open.id == "second":
			return "The case needs your eyes. Go to it and answer there."
		case m.stuck:
			return "Two fixes did not hold. Go to it and answer there."
		case m.c.Proven():
			return "Cause proven. Go to it and answer there."
		}
		return "Strong suspicion. Go to it and answer there."
	}
	return m.clues() + ", " + m.at()
}

func (m *detective) clues() string { return plural(m.c.Standing(), "clue") }

func (m *detective) at() string {
	n := 0
	for _, x := range []casefile.Proof{m.c.Fails, m.c.Began, m.c.Undone} {
		if x.Done {
			n++
		}
	}
	switch m.c.Step {
	case casefile.Asking:
		return strings.ToLower(m.c.Stamp())
	case casefile.Fixing:
		return "being fixed"
	case casefile.Held:
		return "the fix holds"
	}
	return fmt.Sprintf("%d of 3 proofs", n)
}

func (m *detective) creature(p *pane) (modes.Drawing, string) {
	pack := modes.Find(detectiveKey)
	name, event := "", "works"
	switch {
	case m.a.isLead(p):
		if name = "duck"; len(p.asks) > 0 {
			event = "asks"
		}
	case threadIs(p, m.c.Detective):
		name = "detective"
	case threadIs(p, m.c.Fixer):
		name = "typist"
	default:
		return nil, ""
	}
	if event == "works" && p.state != working {
		event = "waits"
	}
	return pack.Drawing(name, "small"), pack.Line(event, p.gen+len(m.c.Clues))
}

func (m *detective) items() []choice {
	return []choice{{label: "Show the clue board", about: m.says(nil) + ".", value: "board"}}
}

func (m *detective) picked(value string) tea.Cmd {
	if value == "board" {
		m.showBoard(0)
	}
	return nil
}

// tell says something to the lead that wakes it. The person reads it in its tile.
func (m *detective) tell(text string) {
	m.a.crew.Result(crew.Lead, "From Border-line, about the case: "+text)
}

func (m *detective) call(c provider.Call) (string, error) {
	var in struct {
		Text, Step, Suspect, Why              string
		Check, Clue, Minutes                  int
		Against                               bool
		Proof, Command, Failure, Look, Others string
	}
	if json.Unmarshal(c.Args, &in) != nil {
		return "", crew.Refusal("Border-line could not read this.")
	}
	no := func(err error) (string, error) { return "", crew.Refusal("Nothing was done: " + err.Error() + ".") }
	switch c.Tool {
	case pinClue:
		seen, err := m.seen(in.Check, in.Step)
		if err != nil {
			return no(err)
		}
		x := casefile.Clue{Text: in.Text, Against: in.Against, Seen: seen}
		had := len(m.c.Suspects)
		if strings.TrimSpace(in.Suspect) != "" {
			if x.Suspect, err = m.c.Suspect(in.Suspect); err != nil {
				return no(err)
			}
		}
		n, err := m.c.Pin(x)
		if err != nil {
			m.c.Suspects = m.c.Suspects[:had]
			return no(err)
		}
		return fmt.Sprintf("Clue %d is on the board. Behind it: %s.", n, seen.What), nil
	case crossOut:
		if in.Clue > 0 {
			if err := m.c.CrossClue(in.Clue, in.Why); err != nil {
				return no(err)
			}
			return "The clue is crossed out.", nil
		}
		if err := m.c.RuleOut(m.c.Number(in.Suspect), in.Why); err != nil {
			return no(err)
		}
		return "The suspect is ruled out.", nil
	case proveIt:
		if m.checking() {
			return "", crew.Refusal("Something else is being checked, or the person is asked something. Wait for that first.")
		}
		return m.prove(in.Proof, casefile.Test{Line: strings.TrimSpace(in.Command), Shows: in.Failure, Look: strings.TrimSpace(in.Look), Minutes: in.Minutes}, in.Why, strings.TrimSpace(in.Others))
	case otherEyes:
		return m.second(in.Why)
	}
	return "", crew.Refusal("Border-line has no such tool.")
}

// seen finds what stands behind a card: a receipt, or a step of a thread that is in
// its tile.
func (m *detective) seen(check int, step string) (casefile.Seen, error) {
	if check > 0 {
		for _, r := range m.a.checks.receipts {
			if r.N == check {
				return casefile.Took(r), nil
			}
		}
		return casefile.Seen{}, fmt.Errorf("there is no receipt of a check %d", check)
	}
	step = strings.TrimSpace(step)
	if len(step) < 4 {
		return casefile.Seen{}, errors.New("a card needs a receipt: the number of a check, or a step that a thread took. What an agent says is not enough")
	}
	var last []string
	for _, p := range m.a.everyone() {
		if !m.a.led(p) {
			continue
		}
		for _, e := range slices.Backward(p.log) {
			if e.Kind != "tool" || e.State == "running" || e.Text == "" {
				continue
			}
			if strings.Contains(e.Text, step) {
				how := "went well"
				if e.State == "failed" {
					how = "failed"
				}
				return casefile.Seen{What: "Border-line saw " + string(p.who) + " do this, and it " + how, Line: textsafe.Line(e.Text), Output: casefile.Trim(cmp.Or(e.Output, e.Diff))}, nil
			}
			if len(last) < 8 {
				last = append(last, canvas.Truncate(textsafe.Line(e.Text), 100))
			}
		}
	}
	why := "Border-line has seen no thread do that"
	if len(last) > 0 {
		why += ". The last steps that it saw: " + strings.Join(last, " | ")
	}
	return casefile.Seen{}, errors.New(why)
}

// second asks for another detective.
func (m *detective) second(why string) (string, error) {
	why = textsafe.Line(why)
	switch {
	case m.c.MayFix():
		return "", crew.Refusal("The cause is found. No second detective is needed.")
	case m.checking():
		return "", crew.Refusal("Something else is being checked, or the person is asked something. Wait for that first.")
	case why == "":
		return "", crew.Refusal("Say what the first one is stuck on.")
	}
	text := detectiveWords(m.c.Words) + "\n\nAnother one has looked already, and got stuck. What is known:\n" + m.summary()
	w, err := m.wish(wished{Title: "Look again with fresh eyes", Task: text, Kind: string(pick.Tests)})
	if err != nil {
		return "", err
	}
	m.ask(&ask{id: "second", approval: &provider.Approval{
		Question: "Have another agent look at the case?",
		Subject:  "The first one is stuck, says the agent that leads:\n    " + why + "\n\nThe second detective: " + w.Note + "\n\nIt is told:\n" + text,
		Reason:   "The clues stay on the board. The proofs begin anew, in a new copy.",
	}}, func(d provider.Decision, _ map[string][]string) tea.Cmd {
		if d == provider.Deny {
			m.tell("The person does not want a second detective.")
			return nil
		}
		if n := m.a.crew.Give([]crew.Wish{w}); len(n) > 0 {
			m.c.Again("t" + strconv.Itoa(n[0]))
		}
		return nil
	})
	return "The person is asked. End your turn.", nil
}

// ask puts a question of the case before the person, in the tile of the lead. It
// comes back when that tile starts again.
func (m *detective) ask(k *ask, then func(provider.Decision, map[string][]string) tea.Cmd) {
	k.ours = func(d provider.Decision, answers map[string][]string) tea.Cmd {
		m.open = nil
		if lead := m.a.tileOf(crew.Lead); lead != nil && k.approval != nil {
			said := map[provider.Decision]string{provider.Deny: "You said no: "}[d]
			lead.say(cmp.Or(said, "You said yes: ") + textsafe.RevealLine(k.approval.Question))
		}
		cmd := then(d, answers)
		m.a.save()
		return cmd
	}
	m.open = k
	m.put()
}

// put shows the open question, if it is not there.
func (m *detective) put() {
	lead := m.a.tileOf(crew.Lead)
	if k := m.open; k != nil && lead != nil {
		if !slices.Contains(lead.asks, k) {
			m.a.asked(lead, k)
		}
		k.stopped = false // it is Border-line's question, and a stop of the tool is none of it
	}
}

// summary is the case in plain lines, for an agent and for the log.
func (m *detective) summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "The case: %s\n%s\n", m.c.Words, m.c.Stamp())
	for i, x := range []casefile.Proof{m.c.Fails, m.c.Began, m.c.Undone} {
		fmt.Fprintf(&b, "%s %s %s\n", ticked(x), proofNames[i], x.Says)
	}
	for i, s := range m.c.Suspects {
		line := "Suspect: " + s.Title
		if s.Out != "" {
			line += " (ruled out: " + s.Out + ")"
		}
		b.WriteString(line + "\n")
		for j, x := range m.c.Clues {
			if x.Suspect == i+1 {
				b.WriteString("  " + clueLine(j+1, x) + "\n")
			}
		}
	}
	for j, x := range m.c.Clues {
		if x.Suspect == 0 {
			b.WriteString(clueLine(j+1, x) + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}

func clueLine(n int, x casefile.Clue) string {
	s := fmt.Sprintf("Clue %d: %s [%s]", n, x.Text, x.Seen.What)
	if x.Out != "" {
		s += " (crossed out: " + x.Out + ")"
	}
	return s
}

var proofNames = [3]string{"It fails every time.", "When it started.", "Without the cause it passes, and with it, it fails again."}

func ticked(x casefile.Proof) string {
	switch {
	case x.Done:
		return "[x]"
	case x.Cannot:
		return "[-]"
	}
	return "[ ]"
}

var hunkAt = regexp.MustCompile(`^@@ -(\d+)`)

// places are the files and lines that a patch touches, by the numbers of before.
func places(patch string) (list []string) {
	file, line, fresh := "", 0, false
	for l := range strings.Lines(patch) {
		l = strings.TrimSuffix(l, "\n")
		switch at := hunkAt.FindStringSubmatch(l); {
		case strings.HasPrefix(l, "diff --git "):
			file, fresh = "", false
		case file == "" && strings.HasPrefix(l, "--- "):
			file = strings.TrimPrefix(strings.TrimPrefix(l, "--- "), "a/")
		case strings.HasPrefix(l, "+++ ") && file == "/dev/null":
			file = strings.TrimPrefix(strings.TrimPrefix(l, "+++ "), "b/")
		case at != nil:
			line, _ = strconv.Atoi(at[1])
			fresh = true
		case fresh && (strings.HasPrefix(l, "-") || strings.HasPrefix(l, "+")):
			list = append(list, fmt.Sprintf("%s:%d", file, max(1, line)))
			fresh = false
		case fresh:
			line++
		}
	}
	return list
}

// where names them in a few words.
func where(list []string) string {
	switch len(list) {
	case 0:
		return "a file"
	case 1, 2:
		return strings.Join(list, " and ")
	}
	return fmt.Sprintf("%s and %d more places", list[0], len(list)-1)
}
