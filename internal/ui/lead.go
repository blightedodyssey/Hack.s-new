package ui

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/grill"
	"github.com/blightedodyssey/hack.s/internal/pick"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// This file is the window of an agent that leads (Options.Lead). The lead gives
// out tasks with tools of Border-line's own. Each task is done in a tile of its
// own, which appears while it works. What happens is told to the crew, and deal
// does what the crew says is due.

// The names of the lead's tools.
const (
	startThreads  = "start_threads"
	messageThread = "message_thread"
	stopThread    = "stop_thread"
	runCheck      = "run_check"
)

var leadTools = []provider.Tool{
	{
		Name:  startThreads,
		About: "Give out tasks to other agents. Each works by itself in a copy of the project and reports back to you. Describe each task by its kind, size and weight: Border-line picks the agent, the model and how much it thinks. The person sees the tasks and says yes first.",
		Schema: json.RawMessage(`{"type":"object","required":["threads"],"properties":{"threads":{"type":"array","items":{"type":"object","required":["title","task"],"properties":{` +
			`"title":{"type":"string","description":"a few words"},"task":{"type":"string","description":"all that the agent needs to know; it knows nothing of this conversation"},` +
			`"kind":{"type":"string","enum":["plan","small change","large change","tests","review","code questions","web research","documents","pictures","text sorting"]},` +
			`"size":{"type":"string","enum":["small","medium","large"]},"important":{"type":"boolean","description":"true if a mistake would cost much"},` +
			`"ultracode":{"type":"boolean","description":"leave this out. Only for a large, hard task that is worth it: Claude Code then plans a workflow of many agents for it, which uses much more of the person's plan. Only Claude Code has it. Another agent thinks as the size and weight say"},` +
			`"builds_on":{"type":"string","description":"if it needs the changes of another thread: that thread's number such as t1, or the title of one earlier in this list. It then waits for it and begins with its changes"},` +
			`"agent":{"type":"string","description":"leave this out. Only if you disagree with the pick, such as claude or codex"},"reason":{"type":"string","description":"why you disagree with the pick. The person reads it"}}}}}}`),
	},
	{
		Name:   messageThread,
		About:  "Write to one of your threads. What comes of it comes back as a report.",
		Schema: json.RawMessage(`{"type":"object","required":["thread","message"],"properties":{"thread":{"type":"string","description":"such as t1"},"message":{"type":"string"}}}`),
	},
	{
		Name:   stopThread,
		About:  "Stop one of your threads.",
		Schema: json.RawMessage(`{"type":"object","required":["thread"],"properties":{"thread":{"type":"string","description":"such as t1"}}}`),
	},
	{
		Name: runCheck,
		About: "Have Border-line itself run a command that tests something, in the copy of one of your threads or in yours, and write down how each run ended. That receipt is proof. What an agent says about its own tests is not. " +
			"The person sees the command and says yes first. The receipt comes to you by itself.",
		Schema: json.RawMessage(`{"type":"object","required":["command"],"properties":{` +
			`"command":{"type":"string","description":"one line for sh, such as go test ./calc -run TestSum. It passes when its exit code is 0. It gets no input"},` +
			`"thread":{"type":"string","description":"in whose copy, such as t1. It has to be done with its turn. Leave it out for your own copy"},` +
			`"times":{"type":"integer","description":"how many runs, one after the other. 1 if left out"},` +
			`"failure":{"type":"string","description":"if this is about one bug: a piece of a line that the command prints when it fails because of that bug and at no other time, word for word. Other failures then don't count as the bug"},` +
			`"minutes":{"type":"integer","description":"when to stop a run that does not end. 10 if left out"}}}`),
	},
}

// What Border-line tells agents goes along as text that the person did not write.
const (
	leadBrief = "From Border-line, not from the person: you lead in this window. Split what the person wants into tasks, and give them to other agents with start_threads instead of doing them yourself. " +
		"They report back to you by themselves, so end your turn after you have given out work."
	taskBrief = "From Border-line, not from the person: another agent gave you this task. Do it and nothing else. When you are done, say in a few lines what you did. That is your report."
)

// followUp is what stands where the person's words would, when all that goes to
// an agent comes from others.
const followUp = "Go on with what is written above."

// longest is how much of an agent's last words make up its report, in bytes.
const longest = 8000

// leads reports whether this is the window of an agent that leads.
func (a *App) leads() bool { return a.opt.Lead != "" }

func (a *App) isLead(p *pane) bool { return a.leads() && p.who == crew.Lead }

// led reports whether the lead has a part in what this tile does, so that deal
// sends what waits for it.
func (a *App) led(p *pane) bool { return a.isLead(p) || a.leads() && a.number(p.who) > 0 }

// number is that of the task that who does, or 0.
func (a *App) number(who crew.Who) int {
	s, ok := strings.CutPrefix(string(who), "t")
	n, err := strconv.Atoi(s)
	if !ok || err != nil {
		return 0
	}
	return n
}

// tileOf is the tile of one in the crew, or nil.
func (a *App) tileOf(who crew.Who) *pane {
	all := a.everyone()
	if i := slices.IndexFunc(all, func(p *pane) bool { return p.who == who }); i >= 0 {
		return all[i]
	}
	return nil
}

// appoint makes the tile of the agent that is to lead the lead, if no tile is.
func (a *App) appoint() {
	if !a.leads() || a.tileOf(crew.Lead) != nil {
		return
	}
	for _, p := range a.everyone() {
		if p.Key == a.opt.Lead {
			p.who, p.cli = crew.Lead, p.Start == nil
			a.crew.Seat(crew.Lead)
			return
		}
	}
}

// deal does what is due.
func (a *App) deal() tea.Cmd {
	if !a.leads() || a.sess == nil {
		return nil
	}
	for _, p := range a.everyone() {
		p.stands(crew.Outcome{How: crew.Done})
	}
	cmds := []tea.Cmd{a.grillGoesOn()}
	cmds = append(cmds, a.retries()...) // before what a failure would have the lead hear
	due := a.crew.Due()
	a.cards(due)
	for _, act := range due {
		switch {
		case act.Halt:
			cmds = append(cmds, a.halt(act))
		case act.Give:
			cmds = append(cmds, a.hand(act))
		}
	}
	cmds = append(cmds, a.checks.goOn(a), a.lines(), a.gather())
	return tea.Batch(cmds...)
}

// halt stops the turn of one that was stopped, once.
func (a *App) halt(act crew.Act) tea.Cmd {
	p := a.tileOf(act.To)
	if p == nil || p.halted == act.Turn || p.sess == nil {
		return nil
	}
	p.halted, p.halting = act.Turn, p.state == working
	if p.giving != nil && p.giving.stop() {
		return nil
	}
	for _, k := range p.asks {
		k.stopped = k.own == nil
	}
	return refusal(p, "It could not be stopped: ", p.sess.Interrupt)
}

// hand brings a message to one, or gets its tile ready for that.
func (a *App) hand(act crew.Act) tea.Cmd {
	p := a.tileOf(act.To)
	if p != nil && !a.isLead(p) && a.checks.runsIn(p) {
		return nil // what it changes now would spoil the check
	}
	if m := a.play(); m != nil && m.mute(p) {
		return nil
	}
	if n := a.number(act.To); n > 0 && (p == nil || !slices.Contains(a.panes, p)) {
		return a.openTask(n, p)
	}
	if p == nil || p.moving {
		return nil
	}
	cannot := func(why string) tea.Cmd {
		if turn, err := a.crew.Begin(act.To, act.Mail.N, act.With...); err == nil {
			a.crew.Refused(turn, why)
		}
		return func() tea.Msg { return redealMsg{} }
	}
	switch p.state {
	case asleep:
		return a.use(p)
	case signedOut, missing, ended, held:
		if a.isLead(p) {
			return nil // the person sees why, and what waits stays
		}
		return cannot(p.Name + " could not start. " + p.why)
	case ready:
	default:
		return nil // it is on its way
	}
	if p.sess == nil || p.cli {
		return nil
	}
	mails := append([]crew.Mail{act.Mail}, act.With...)
	person := false
	for _, x := range mails {
		if !x.Human() {
			continue
		}
		person = true
		if m := p.mail[x.N]; m.undecided || m.gift != nil && a.halfway() {
			return nil // decided or sendLate does it
		}
	}
	if p.stuck && !person {
		return nil // until the person has written again
	}
	if t, ok := a.crew.Task(a.number(act.To)); ok {
		if from, needs := a.buildsOn(p, t); needs {
			if a.halfway() {
				return nil // one move of files at a time
			}
			return a.base(p, from, t)
		}
	}
	turn, err := a.crew.Begin(act.To, act.Mail.N, act.With...)
	if err != nil {
		return nil
	}
	p.turn, p.stuck = turn, false
	first := p.briefed != p.gen+1
	m := a.compose(p, mails)
	m.turn = turn
	if m := a.griller(); m != nil && a.isLead(p) && m.g.Phase == grill.Given {
		m.given = turn
	}
	if t, ok := a.crew.Task(a.number(act.To)); ok && t.Model != "" {
		switch {
		case p.offers(t.Model):
			p.want, m.model = t.Model, t.Model
		case first:
			p.say(p.Name + " does not offer the model " + t.Model + ", so it uses its own.")
		}
	}
	return a.send(p, m)
}

// compose makes one prompt of what goes out together. What the person wrote is
// the prompt. All else goes along as text that they did not write.
func (a *App) compose(p *pane, mails []crew.Mail) message {
	var m message
	var text, shown, others []string
	if p.briefed != p.gen+1 {
		p.briefed = p.gen + 1
		brief := cmp.Or(a.modeBrief(p), taskBrief)
		if a.isLead(p) {
			brief = leadBrief
		}
		others = append(others, brief)
	}
	if a.isLead(p) {
		if s := a.briefing(p); s != "" {
			others = append(others, s)
		}
		others = append(others, a.fromGrill()...)
	}
	for _, x := range mails {
		if x.Human() {
			kept := p.mail[x.N]
			delete(p.mail, x.N)
			text, shown = append(text, x.Text), append(shown, cmp.Or(kept.shown, x.Text))
			if m.gift == nil {
				m.gift = kept.gift
			} else if kept.gift != nil {
				p.say(noLonger(kept.gift))
			}
			continue
		}
		words := a.words(x)
		others = append(others, words)
		p.say(words)
	}
	m.text, m.shown = strings.Join(text, "\n\n"), strings.Join(shown, "\n\n")
	m.others, m.theirs = strings.Join(others, "\n\n"), len(text) == 0
	if m.theirs {
		m.text = followUp
	}
	return m
}

// words is a message that an agent or Border-line wrote, as its receiver gets it.
func (a *App) words(m crew.Mail) string {
	switch m.Kind {
	case crew.Assignment:
		t, _ := a.crew.Task(a.number(m.To))
		if t.Apart { // two that must not know of each other get the same words
			return "Your job:\n\n" + m.Text
		}
		return "Your task, from the agent that leads. It is thread " + string(m.To) + ", " + t.Title + ":\n\n" + m.Text
	case crew.Report:
		t, _ := a.crew.Task(a.number(m.From))
		how := map[crew.How]string{crew.Done: "is done", crew.Failed: "failed", crew.Cut: "was stopped"}[m.How]
		return "Report from thread " + string(m.From) + ", " + t.Title + ", which " + cmp.Or(how, "has ended") + ":\n\n" + cmp.Or(m.Text, "(It said nothing.)")
	case crew.Message:
		return "The agent that leads writes to you:\n\n" + m.Text
	}
	return m.Text
}

// openTask gets a tile for a task, and brings it back if it was put aside.
// Without room it waits.
func (a *App) openTask(n int, p *pane) tea.Cmd {
	if len(a.panes) >= maxTiles {
		return nil
	}
	t, ok := a.crew.Task(n)
	if !ok {
		return nil
	}
	if p == nil {
		ag, known := a.knows(t.Agent)
		if !known {
			return nil
		}
		p = a.makePane(ag, 0)
		p.who, p.crew, p.mail = t.Who, a.crew, map[int]message{}
		a.thinksAsAHelper(p)
		p.cli = p.Start == nil
	} else {
		a.aside = slices.DeleteFunc(a.aside, func(x *pane) bool { return x == p })
	}
	a.insert(p, len(a.panes), 1)
	a.dress(p)
	p.dir, p.why, p.requested = a.dir, "", true
	if p.tree == nil {
		p.tree, p.old = p.old, nil
	}
	if p.tree == nil && !p.lost && !a.cfg.Worktrees && !p.needsCopy() {
		p.gen++
		gen := p.gen
		p.direct, p.state = true, waiting
		return func() tea.Msg { return restartMsg{p: p, gen: gen, opening: true} }
	}
	p.state = waiting
	return a.planCopies(p)
}

// called does what the lead asks for with one of its tools.
func (a *App) called(p *pane, c provider.Call) tea.Cmd {
	caller, ok := p.sess.(provider.Caller)
	if !ok {
		return nil
	}
	var begins tea.Cmd
	said, err := "", error(nil)
	why := ""
	if m := a.play(); m != nil {
		why = m.refuses(p, c.Tool)
	}
	switch c.Tool {
	case startThreads, messageThread, stopThread, runCheck:
		if err = crew.Refusal(why); why == "" {
			said, err = a.perform(p, c)
		}
	default:
		switch {
		case a.isLead(p):
			said, begins, err = a.modeCall(c)
		case c.Tool == grill.ReportHoles:
			said, err = a.reportHoles(p, c)
		default:
			err = crew.Refusal("Only the agent that leads can do this.")
		}
	}
	a.save()
	gen := p.gen
	return tea.Batch(begins, func() tea.Msg {
		// What the agent hears of has to be on disk, or it could believe in
		// something that is gone when the window opens again.
		if failed := a.saver.wait(); failed != nil && err == nil {
			err = crew.Refusal("Border-line could not save this: " + failed.Error())
		}
		ok := err == nil
		if !ok {
			said = err.Error()
		}
		if err := caller.Result(c.ID, said, ok); err != nil && !errors.Is(err, provider.ErrStale) {
			return refusedMsg{p, gen, "Its tool got no answer: ", err}
		}
		return nil
	})
}

func (a *App) perform(p *pane, c provider.Call) (said string, err error) {
	if a.grilling(p) {
		return "", errors.New("Not before the person has said yes to the answer sheet. Until then you only ask.")
	}
	if !a.isLead(p) {
		return "", crew.Refusal("Only the agent that leads can do this.")
	}
	var in struct {
		Threads []wished
		Thread  string
		Message string
		wantedCheck
	}
	if json.Unmarshal(c.Args, &in) != nil {
		return "", crew.Refusal("Border-line could not read this.")
	}
	if m := a.play(); m != nil {
		if why := m.stops(c.Tool, crew.Who(in.Thread)); why != "" {
			return "", crew.Refusal(why)
		}
	}
	switch c.Tool {
	case startThreads:
		var want []crew.Wish
		at := make([]int, len(in.Threads)) // where each of them is in want
		for i, t := range in.Threads {
			w, err := a.wish(p, t)
			if err != nil {
				return "", err
			}
			if on := strings.TrimSpace(t.BuildsOn); on != "" {
				j := slices.IndexFunc(in.Threads[:i], func(x wished) bool { return strings.EqualFold(strings.TrimSpace(x.Title), on) })
				if j >= 0 {
					w.After = at[j] + 1
					w.Note += "\nIt begins with what " + want[at[j]].Title + " changed, once that is done."
				} else {
					w.Files = crew.Who(on)
					w.Note += "\nIt begins with what " + textsafe.Line(on) + " changed."
				}
			}
			at[i] = len(want)
			want = append(want, w)
			if t.Important && w.Kind != string(pick.Review) {
				if r, ok := a.readerFor(w, len(want)); ok {
					want = append(want, r)
				} else {
					want[at[i]].Note += "\nThere is no agent of another company here to read it a second time."
				}
			}
		}
		tasks, asked, err := a.crew.Propose(p.turn, want, false)
		if err != nil {
			return "", err
		}
		var names []string
		for _, n := range tasks {
			names = append(names, "t"+strconv.Itoa(n))
		}
		if asked {
			return "The person is asked whether " + and(names) + " may start. End your turn. The reports come to you by themselves.", nil
		}
		return and(names) + " started. End your turn. The reports come to you by themselves.", nil
	case messageThread:
		asked, err := a.crew.Tell(p.turn, crew.Who(in.Thread), in.Message)
		switch {
		case err != nil:
			return "", err
		case asked:
			return "The person is asked first. End your turn.", nil
		}
		return "Sent. The report comes to you by itself.", nil
	case stopThread:
		if err := a.crew.StopTask(p.turn, crew.Who(in.Thread)); err != nil {
			return "", err
		}
		return "Stopped.", nil
	case runCheck:
		if err := a.wantCheck(p, crew.Who(in.Thread), in.wantedCheck); err != nil {
			return "", err
		}
		return "The person is asked whether this may run. End your turn. The receipt comes to you by itself.", nil
	}
	return "", crew.Refusal("Border-line has no such tool.")
}

// cards puts the crew's questions before the person, and takes away those that
// are over. They are questions like a tool's, with the same rules for a yes.
func (a *App) cards(due []crew.Act) {
	calm := slices.ContainsFunc(due, func(x crew.Act) bool { return x.Calm })
	open := a.crew.Questions()
	for _, p := range a.everyone() {
		p.asks = slices.DeleteFunc(p.asks, func(k *ask) bool {
			return k.crew > 0 && !slices.ContainsFunc(open, func(q crew.Ask) bool { return q.N == k.crew }) || k.crew < 0 && !calm ||
				k.cut != "" && !slices.Contains(a.cutOff, k.cut) || k.unsure != 0 && !a.unsure(p.who, k.unsure) ||
				k.stuck != 0 && a.crew.State(k.stuck) != crew.Broken
		})
	}
	a.afterRestart()
	put := func(who crew.Who, n int, q provider.Approval) {
		p := a.tileOf(who)
		if p == nil || slices.ContainsFunc(p.asks, func(k *ask) bool { return k.crew == n }) {
			return
		}
		a.asked(p, &ask{id: "crew " + strconv.Itoa(n), crew: n, approval: &q})
		p.asks[len(p.asks)-1].stopped = false
	}
	for _, q := range open {
		put(q.From, q.N, a.cardFor(q))
	}
	if calm {
		put(crew.Lead, -1, provider.Approval{Question: "The agents have kept each other busy for a long time. Let them go on?", Subject: "What they write to each other waits after a no, until you write to them."})
	}
}

// afterRestart asks about what was cut off when the session was closed, one
// question for each, in the lead's tile. Nothing of it goes on by itself.
func (a *App) afterRestart() {
	lead := a.tileOf(crew.Lead)
	if lead == nil {
		return
	}
	open := a.crew.Open()
	a.cutOff = slices.DeleteFunc(a.cutOff, func(who crew.Who) bool { return !slices.Contains(open, who) })
	add := func(k *ask) {
		if !slices.ContainsFunc(lead.asks, func(x *ask) bool { return x.cut == k.cut && x.unsure == k.unsure && x.crew == 0 && x.id == k.id }) {
			a.asked(lead, k)
			k.stopped = false
		}
	}
	for _, who := range a.cutOff {
		q := provider.Approval{Question: "This was cut off when the window closed. Let it go on?", Subject: "What you asked the agent that leads for."}
		if t, ok := a.crew.Task(a.number(who)); ok {
			q.Subject = "Thread " + string(who) + ", " + t.Title + ":\n" + t.Text
		}
		add(&ask{id: "cut " + string(who), cut: who, approval: &q})
	}
	for _, p := range a.everyone() {
		if !a.led(p) {
			continue
		}
		for _, m := range a.crew.Mail(p.who) {
			if m.Way != crew.Unclear {
				continue
			}
			q := provider.Approval{Question: "The window closed while this was on its way to " + p.Name + ". Send it again?", Subject: m.Text,
				Warning: "It may have arrived the first time."}
			add(&ask{id: "unsure " + strconv.Itoa(m.N), unsure: m.N, approval: &q})
		}
	}
}

// unsure reports whether the person still has to say what becomes of message n.
// The question about it is in the lead's tile, whoever it is for.
func (a *App) unsure(at crew.Who, n int) bool {
	return at == crew.Lead && slices.ContainsFunc(a.everyone(), func(p *pane) bool {
		return a.led(p) && slices.ContainsFunc(a.crew.Mail(p.who), func(m crew.Mail) bool { return m.N == n && m.Way == crew.Unclear })
	})
}

// cardFor says what a question of the crew is about.
func (a *App) cardFor(q crew.Ask) provider.Approval {
	if q.To != "" {
		return provider.Approval{Question: "Let thread " + string(q.To) + " go on?", Subject: q.Text}
	}
	var about []string
	for _, n := range q.Tasks {
		t, _ := a.crew.Task(n)
		name := t.Agent
		if ag, ok := a.knows(t.Agent); ok {
			name = ag.Name
		}
		if t.Note != "" {
			name = t.Note
		}
		about = append(about, string(t.Who)+"  "+t.Title+"  ("+name+")\n"+a.reasoning(t)+t.Text)
	}
	title := "Start this thread?"
	if len(q.Tasks) > 1 {
		title = "Start these " + strconv.Itoa(len(q.Tasks)) + " threads?"
	}
	out := provider.Approval{Question: title, Subject: strings.Join(about, "\n\n"), Session: "further threads without a question, in this window"}
	if a.cfg.Worktrees {
		out.Reason = covers
	}
	return out
}

// decideCrew gives the crew the answer to one of its questions.
func (a *App) decideCrew(p *pane, k *ask, d provider.Decision) {
	p.answered(k)
	said := map[provider.Decision]string{provider.Allow: "You said yes: ", provider.Deny: "You said no: ", provider.AllowSession: "You said yes, also to further threads: "}[d]
	p.say(said + canvas.Truncate(textsafe.RevealLine(k.approval.Question), 200))
	switch {
	case k.unsure != 0:
		a.crew.Decide(k.unsure, d != provider.Deny)
	case k.cut != "":
		a.cutOff = slices.DeleteFunc(a.cutOff, func(who crew.Who) bool { return who == k.cut })
		switch {
		case d != provider.Deny:
			a.crew.GoOn(k.cut)
		case a.number(k.cut) > 0:
			a.crew.Stop(k.cut, false) // and the lead hears of it
		}
	case k.crew < 0:
		a.crew.Calm(d != provider.Deny)
	case d == provider.Deny:
		a.crew.No(k.crew)
	default:
		a.crew.Yes(k.crew, d == provider.AllowSession)
	}
	a.save()
}

// lines tells the lead's tile what became of each task, once, and puts the tiles
// of those that are through aside.
func (a *App) lines() (cmd tea.Cmd) {
	lead := a.tileOf(crew.Lead)
	var cmds []tea.Cmd
	for _, t := range a.crew.Tasks() {
		s := a.crew.State(t.N)
		if t.Apart || a.told[t.N] == s {
			continue
		}
		a.told[t.N] = s
		var line string
		switch s {
		case crew.Finished:
			line = "is done."
		case crew.Broken:
			line = "failed: " + canvas.Truncate(textsafe.Line(t.Stuck), 200)
		case crew.Halted:
			line = "was stopped."
		default:
			continue
		}
		if lead != nil {
			lead.say("Thread " + string(t.Who) + ", " + t.Title + ", " + line)
		}
		// Not while the person is in it.
		if p := a.tileOf(t.Who); p != nil && lead != nil && p != a.pane() && slices.Contains(a.panes, p) && s != crew.Broken {
			cmds = append(cmds, a.putAside(p, a.pane()))
		}
	}
	return tea.Batch(cmds...)
}

// lastWords are what the agent said last in the turn that has just ended.
func (p *pane) lastWords() string {
	for _, e := range slices.Backward(p.log[min(p.logStart, len(p.log)):]) {
		switch e.Kind {
		case "text":
			s := e.Text
			if len(s) > longest {
				s = strings.ToValidUTF8(s[len(s)-longest:], "")
			}
			return s
		case "you":
			return ""
		}
	}
	return ""
}

// recall takes up the crew of a saved session. Nothing in it goes on by itself,
// and no yes from before counts (see crew.Load).
func (a *App) recall() {
	if !a.leads() || a.sess.Crew == nil {
		return
	}
	// What the person wrote and did not go out is in the tiles' Waiting.
	c, _, err := crew.Load(*a.sess.Crew, a.limits())
	if err != nil {
		a.opt.Notices = append(a.opt.Notices, "The threads of this session are gone: "+textsafe.Line(err.Error()))
	}
	a.crew = c
	a.checks.recall(a)
	for _, t := range c.Tasks() {
		a.told[t.N] = c.State(t.N) // that was said before
	}
	a.cutOff = c.Open()
}

// place gives a saved tile the place that it had in the crew.
func (a *App) place(p *pane, who crew.Who) {
	if who != crew.Lead && a.number(who) == 0 || !a.leads() || a.tileOf(who) != nil {
		a.seat(p)
		return
	}
	p.who, p.crew, p.mail = who, a.crew, map[int]message{}
	a.crew.Seat(who) // which does nothing for a task
	if who != crew.Lead {
		a.thinksAsAHelper(p)
	}
}

// limits are those of the crew in this window. How many helpers work at once is
// the person's choice.
func (a *App) limits() crew.Limits {
	l := limits
	l.Working = max(1, a.cfg.Helpers)
	return l
}

// chooseHelpers asks how many helpers may work at once. There is no most.
func (a *App) chooseHelpers() {
	if !a.leads() {
		a.flash("Only the window of an agent that leads has helpers.")
		return
	}
	n := a.limits().Working
	items := []choice{{label: "Keep " + strconv.Itoa(n)}, {label: "One more: " + strconv.Itoa(n+1), value: "more"}}
	if n > 1 {
		items = append(items, choice{label: "One less: " + strconv.Itoa(n-1), value: "less"})
	}
	a.open(&dialog{
		title: "How many helpers may work at once?",
		body:  a.para("Each one uses memory and your plan while it works. Those at work now go on."),
		items: items,
		pick: func(c choice) tea.Cmd {
			to := n
			switch c.value {
			case "more":
				to++
			case "less":
				to--
			default:
				return nil
			}
			a.cfg.Helpers = to
			a.crew.Limit(a.limits())
			return a.forLater(func(c *config.Choices) { c.Helpers = to })
		},
	})
}

// thinksAsAHelper has a helper think as much as its task needs, whatever the
// person uses for themselves. Only the helper's own tile is told: the person's
// tiles keep their settings.
func (a *App) thinksAsAHelper(p *pane) {
	t, _ := a.crew.Task(a.number(p.who))
	p.effort = effortOf(p.Agent, t)
}

// effortOf is how much the agent is to think for the task. Ultracode only goes
// to one that has it. A task saved before tasks had a level has none, and then
// only Codex is told: medium, as before.
func effortOf(ag agents.Agent, t crew.Task) string {
	switch {
	case ag.Thinks == agents.NoLevel:
		return ""
	case t.Ultracode && ag.Ultracode:
		return provider.Ultracode
	case t.Effort == "" && ag.Key == "codex":
		return "medium"
	}
	return t.Effort
}

// reasoning says on the plan how much the agent of a task is to think.
func (a *App) reasoning(t crew.Task) string {
	ag, ok := a.knows(t.Agent)
	level := effortOf(ag, t)
	switch {
	case !ok || t.Effort == "":
		return ""
	case ag.Thinks == agents.NoLevel:
		return "Reasoning: " + ag.Name + " can't be told how much to think, so it goes by itself.\n"
	case level == provider.Ultracode:
		return "Reasoning: ultracode, at xhigh. Claude Code plans a workflow of many agents for it, which uses much more of your plan.\n"
	}
	line := "Reasoning: " + level
	if ag.Thinks == agents.Offered {
		line += ", if " + ag.Name + " offers that choice"
	}
	if t.Ultracode {
		line += ". The agent that leads asked for ultracode, which only Claude Code has"
	}
	return line + ".\n"
}
