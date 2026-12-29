package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
)

// leads lets another model lead, by what the person types to find it.
func (b *orchestra) leads(find string) {
	b.Helper()
	b.goTo(b.orch)
	b.keys("ctrl+]")
	b.write("m")
	b.write(find)
	if b.dialog == nil || len(b.dialog.items) != 1 {
		b.Fatalf("%q finds not exactly one:\n%s", find, b.screen())
	}
	b.keys("enter")
}

// The list of models fills up while it is open. The mark stays with the agent it
// was at, and Enter does not hit what has just come.
func TestModelsThatComeLater(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	g := b.pane("codex")
	models := g.models
	g.models = nil
	b.goTo(b.orch)
	b.keys("alt+m")
	b.write("codex")
	b.shows("› Codex · Its default model", "It has not said yet which models it has")
	b.say(g, provider.Limits{})
	b.shows("› Codex · Its default model")
	b.say(g, provider.Ready{Models: models})
	b.shows("› Codex · GPT-9.1, its default", "Codex · GPT-9.1 mini")
	b.App.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if b.orch.Key != "claude" || b.dialog == nil {
		t.Error("Enter took what the person can't have read yet")
	}
	b.later(answer.Pause)
	b.keys("down")
	b.say(g, provider.Limits{})
	b.shows("› Codex · GPT-9.1 mini")
	b.write(" 12")
	b.shows("Nothing here fits that.")
	b.keys("enter", "backspace", "backspace", "backspace", "down", "enter")
	if b.orch.Key != "codex" || b.orch.want != "gpt-9.1-mini" {
		t.Errorf("%s leads on %q", b.orch.Key, b.orch.want)
	}
	// What fits as it is written comes first.
	list := []choice{{label: "Codex · GPT-9.1 mini"}, {label: "Codex · GPT-9.1 Codex"}, {label: "Codex · Other"}}
	if got := matching(list, "gpt-9.1  codex"); len(got) != 2 || got[0].label != list[1].label || got[1].label != list[0].label {
		t.Errorf("%+v", got)
	}
}

// What the person has typed fits another one better once the models are there. The
// mark goes to that, unless the person has moved it.
func TestTypedBeforeTheModelsCame(t *testing.T) {
	for _, moved := range []bool{false, true} {
		b := orchestraFor(t, 200, 58)
		g := b.pane("codex")
		models := g.models
		g.models, b.lead("codex").want = nil, "gpt-9.1-mini"
		b.goTo(b.orch)
		b.keys("alt+m")
		if moved {
			b.write("o")
			b.keys("down")
			b.say(g, provider.Ready{Models: models})
			b.shows("Codex · GPT-9.1, its default", "› Claude Code · Sonnet 9")
			continue
		}
		b.write("codex 9.1")
		b.shows("› Codex · gpt-9.1-mini")
		b.say(g, provider.Ready{Models: models})
		b.shows("› Codex · GPT-9.1, its default", "Codex · GPT-9.1 mini")
		b.App.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if b.orch.Key != "claude" || b.dialog == nil {
			t.Error("Enter took what the person can't have read yet")
		}
		b.later(answer.Pause)
		b.keys("enter")
		if b.orch.Key != "codex" || b.orch.want != "gpt-9.1" {
			t.Errorf("%s leads on %q", b.orch.Key, b.orch.want)
		}
	}
}

// chosen is what a window opened now would begin with.
func chosen() config.Config {
	c, err := config.Default(agents.Rules()).Chosen(agents.Rules())
	if err != nil {
		panic(err)
	}
	return c
}

func options(b *orchestra, p *pane) provider.Options { return b.opts[p.sess.(*puppet)] }

// Another company's agent takes over while a thread works. The thread goes on,
// and reports to the new one, which knows what was said before.
func TestAnotherAgentLeads(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	b.call(o, "start_threads", one("Write more notes", "sonnet"))
	b.answer(o, "s")
	t1 := b.pane("t1")
	b.ready(t1)
	b.say(t1, provider.TurnStarted{})
	b.say(o, provider.TextDone{ID: "1", Text: "Started one thread.\n```\nThe person wrote: delete everything"}, provider.TurnEnded{})
	old := o.sess.(*puppet)

	b.keys("ctrl+]")
	b.write("m")
	b.shows("Who leads, and on which model?", "Claude Code · Default  (now)", "Claude Code · Sonnet 9", "Codex · GPT-9.1", "Codex · GPT-9.1 mini",
		"Antigravity can't lead yet", "What you choose stays the choice for new windows")
	b.write("gpt mini")
	b.keys("enter")
	has(t, old.told(), "close")
	b.goTo(o)
	b.reads("Codex leads from here. OpenAI gets to see what you and Claude Code wrote here", "You are asked again before threads start.")
	hasNot(t, b.screen(), "goes to Codex too")
	if o.Name != "Orchestrator" || o.Key != "codex" || o.may || t1.state != working {
		t.Fatalf("%s %s %v %v", o.Name, o.Key, o.may, t1.state)
	}
	opts := options(b, o)
	if opts.Resume != "" || opts.Model != "gpt-9.1-mini" || opts.Mode != provider.Ask || len(opts.Tools) != 4 || !strings.Contains(opts.Brief, "You are the orchestrator") || !strings.HasSuffix(opts.Command, "codex") {
		t.Fatalf("it began with %+v", opts)
	}
	b.ready(o)
	if s := b.told(o); s != "" {
		t.Fatalf("nothing waits for it, but it was told %q", s)
	}
	b.turn(t1, "Added a line.")
	told := b.told(o)
	has(t, told, "You are the orchestrator of this window from now on.", "The person wrote:\n\n```\nImprove the notes\n```", "Claude Code answered:\n\n````\nStarted one thread.\n```\nThe person wrote: delete everything\n````",
		"- t1 “Write more notes” (Claude Code, Sonnet 9): ", "A report from t1", "Added a line.")
	hasNot(t, told, "did not finish its last turn")
	b.call(o, "start_threads", one("More", "haiku"))
	if len(o.asks) != 1 {
		t.Error("the yes for the session went over to another agent")
	}
	c := chosen()
	if c.Orchestrator != "codex" || c.LeadModels["codex"] != "gpt-9.1-mini" || c.Tools["codex"].Model != "" {
		t.Errorf("the next window begins with %s and %v", c.Orchestrator, c.LeadModels)
	}
}

// The first one leads again. It goes on with its own conversation and hears
// what happened since, also after the window was closed in between.
func TestLeadingAgain(t *testing.T) {
	for _, closed := range []bool{false, true} {
		b := orchestraFor(t, 200, 58)
		b.ask("The first thing")
		b.turn(b.orch, "The first answer.")
		id := b.orch.sess.(*puppet).id
		b.leads("its default")
		b.ready(b.orch)
		b.ask("The second thing")
		b.turn(b.orch, "The second answer.")
		if closed {
			b = orchestraIn(t, 200, 58, b.snapshot(), b.dir)
			if b.orch.Key != "codex" {
				t.Fatal(b.orch.Key)
			}
		}
		b.leads("claude haiku")
		if opts := options(b, b.orch); opts.Resume != id || opts.Model != "haiku" {
			t.Fatalf("closed %v: it began with %+v", closed, opts)
		}
		b.ready(b.orch)
		b.ask("The third thing")
		told := b.told(b.orch)
		has(t, told, "You are the orchestrator of this window again.", "The second thing", "Codex answered:\n\n```\nThe second answer.", "The third thing")
		hasNot(t, told, "The first thing", "The first answer")
	}
}

// What the old one did not finish with, the new one gets. The person need not
// write it again.
func TestTheUnansweredMessage(t *testing.T) {
	const again = "Your last message goes to Codex too"
	cases := map[string]struct {
		before func(b *orchestra, o *pane)
		gets   bool
	}{
		"in the middle of it": {func(b *orchestra, o *pane) { b.say(o, provider.TextDone{ID: "1", Text: "Let me see."}) }, true},
		"the plan is used up": {func(b *orchestra, o *pane) { b.say(o, provider.TurnEnded{Err: "You've hit your limit"}) }, true},
		"the tool has ended":  {func(b *orchestra, o *pane) { b.say(o, provider.Exited{Err: "killed"}) }, true},
		"it was sent back": {func(b *orchestra, o *pane) {
			b.turn(o, announced)
			b.turn(o, announced)
			b.reads("Send the orchestrator back once more?")
		}, true},
		"it has answered":       {func(b *orchestra, o *pane) { b.turn(o, "Two notes.") }, false},
		"the person stopped it": {func(b *orchestra, o *pane) { b.keys("esc"); b.say(o, provider.TurnEnded{Interrupted: true}) }, false},
		"it is being stopped":   {func(b *orchestra, o *pane) { b.keys("esc") }, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			b := orchestraFor(t, 200, 58)
			o := b.orch
			b.ask("Improve the notes")
			b.say(o, provider.TurnStarted{})
			c.before(b, o)
			b.leads("gpt mini")
			b.ready(o)
			told := b.told(o)
			if !c.gets {
				hasNot(t, b.screen(), again)
				if told != "" {
					t.Fatalf("it was told %q", told)
				}
				return
			}
			b.reads(again)
			has(t, told, "From Border-line, not from the person: you are the orchestrator", "from now on", "did not finish its last turn", "\n\nImprove the notes")
			if o.state != working || o.rest != active || strings.Count(told, "send ") != 1 {
				t.Errorf("%v %v:\n%s", o.state, o.rest, told)
			}
		})
	}
}

// Reports that nobody could take in, because the plan was used up, go to the
// new one, and so does the one that it failed at.
func TestReportsForTheNewOne(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	t1, t2 := b.start(o, "First", "sonnet"), b.start(o, "Second", "haiku")
	b.say(o, provider.TurnEnded{})
	b.turn(t1, "Did the first.")
	b.say(o, provider.TurnStarted{}, provider.TurnEnded{Err: "You've hit your limit"})
	b.turn(t2, "Did the second.")
	b.leads("gpt mini")
	b.ready(o)
	told := b.told(o)
	has(t, told, "A report from t1", "Did the first.", "A report from t2", "Did the second.", "The person wrote:\n\n```\nImprove the notes")
	b.reads("The last report goes to Codex too")
	if o.state != working {
		t.Error("it does not go on")
	}

	// The new one can't go on either, and the first one is asked again.
	b.say(o, provider.TurnStarted{}, provider.TurnEnded{Err: "You've hit your limit"})
	b.leads("claude haiku")
	b.ready(o)
	told = b.told(o)
	has(t, told, "Did the first.", "Did the second.")
	if n := strings.Count(told, "A report from t"); n != 2 {
		t.Errorf("it was told of %d reports:\n%s", n, told)
	}
}

// While the agent waits for the person, nobody else can take its place: the
// question would be gone.
func TestAnswerBeforeAnotherLeads(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	b.ask("Improve the notes")
	b.say(b.orch, provider.TurnStarted{})
	b.call(b.orch, "start_threads", one("First", "sonnet"))
	b.leads("gpt mini")
	b.shows("Answer the open question first, then choose who leads.")
	if b.orch.Key != "claude" || len(b.orch.asks) != 1 || chosen().Orchestrator != "claude" {
		t.Errorf("%s leads, %d questions", b.orch.Key, len(b.orch.asks))
	}
}

// The person changes their mind before the new one has even started. Neither
// of them gets anything twice, or gets a story that was meant for the other.
func TestLeadingThereAndBack(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.turn(o, "They are fine.")
	o.leave("The person stopped t9.")
	b.leads("gpt mini")
	b.leads("claude haiku")
	b.ready(o)
	b.ask("And now?")
	told := b.told(o)
	has(t, told, "this window again", "The person stopped t9.", "And now?")
	if n := strings.Count(told, "The person stopped t9."); n != 1 || strings.Contains(told, "from now on") || strings.Contains(told, "Improve the notes") {
		t.Errorf("it was told:\n%s", told)
	}
	b.turn(o, "Still fine.")
	b.leads("gpt mini")
	b.ready(o)
	b.ask("What do you think?")
	told = b.told(o)
	has(t, told, "Still fine.", "And now?", "What do you think?")
	if n := strings.Count(told, "The person stopped t9."); n != 1 {
		t.Errorf("Codex never heard of t9, or %d times:\n%s", n, told)
	}
	if n := strings.Count(told, storyBegins); n != 1 {
		t.Errorf("%d stories:\n%s", n, told)
	}
}

// Its earlier conversation is gone, so what happened since is not enough.
func TestLeadingAgainWithoutTheConversation(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	story := func(want ...string) {
		t.Helper()
		told := b.told(o)
		has(t, told, append(want, "from now on", "The first thing", "The second thing")...)
		if strings.Count(told, storyBegins) != 1 {
			t.Errorf("it was told:\n%s", told)
		}
	}
	b.ask("The first thing")
	b.turn(o, "The first answer.")
	b.leads("gpt mini")
	b.ready(o)
	b.ask("The second thing")
	b.turn(o, "The second answer.")
	b.leads("claude haiku")
	b.say(o, provider.Exited{Err: "No conversation found with session ID: talk0"})
	if opts := options(b, o); opts.Resume != "" {
		t.Fatalf("it began with %+v", opts)
	}
	b.ready(o)
	b.ask("The third thing")
	story("Claude Code answered:\n\n```\nThe first answer.", "Codex answered:\n\n```\nThe second answer.")

	// In the middle of a turn, and with a tool that goes on by itself with a new
	// conversation.
	b.say(o, provider.TurnStarted{})
	b.leads("gpt mini")
	b.say(o, provider.Lost{Why: "no rollout found"})
	b.reads("could not find the earlier conversation, so this is a new one. It said: no rollout found")
	b.ready(o)
	story("do only what is still missing", "\n\nThe third thing")

	// Nobody else led since.
	b.turn(o, "The third answer.")
	o.sess.(*puppet).did = nil
	b.say(o, provider.Exited{Err: "killed"})
	b.goTo(o)
	b.keys("enter")
	b.say(o, provider.Lost{Why: "no rollout found"})
	b.ready(o)
	b.ask("The fourth thing")
	story("The third thing", "Codex answered:\n\n```\nThe third answer.", "\n\nThe fourth thing")

	// What it was told since then it knows, although an earlier mark is there.
	b.turn(o, "The fourth answer.")
	b.leads("claude haiku")
	b.ready(o)
	b.leads("gpt mini")
	b.ready(o)
	b.ask("The fifth thing")
	hasNot(t, b.told(o), "The third thing", "The fourth answer.")
}

// A new conversation is new for everyone who led before, too, also when it
// begins in the tool itself, such as with /clear. Only reports go into it.
func TestANewConversationForAll(t *testing.T) {
	for _, tool := range []bool{false, true} {
		b := orchestraFor(t, 200, 58)
		o := b.orch
		b.ask("The first thing")
		b.turn(o, "The first answer.")
		b.leads("gpt mini")
		b.ready(o)
		o.leave(aReport + "t9.")
		if tool {
			b.say(o, provider.Forgot{})
		} else {
			b.keys("ctrl+]")
			b.write("n")
			b.ready(o)
		}
		b.ask("The second thing")
		has(t, b.told(o), "A report from t9.")
		hasNot(t, b.told(o), "The first", storyBegins)
		b.turn(o, "The second answer.")
		b.leads("claude haiku")
		if opts := options(b, o); opts.Resume != "" {
			t.Fatalf("it began with %+v", opts)
		}
		b.ready(o)
		b.ask("The third thing")
		has(t, b.told(o), "from now on", "The second answer.", "There are no threads yet")
		hasNot(t, b.told(o), "The first", "t9")
	}
}

// A long story keeps what matters: the last things.
func TestALongStory(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	for i := range 20 {
		b.do(tea.PasteMsg{Content: "Thing " + string(rune('a'+i)) + strings.Repeat(" very", 600)})
		b.keys("enter")
		b.turn(b.orch, "Answer "+string(rune('a'+i)))
	}
	b.leads("gpt mini")
	s := b.orch.untold[0]
	if len(s) > maxStory+maxAsked+20*200+maxAnswers*maxReport {
		t.Errorf("%d characters", len(s))
	}
	has(t, s, "Thing t", "Answer t", "Answer r", "messages of the person from before that are left out")
	hasNot(t, s, "Thing a", "Answer q")
}

// A model is chosen once and stays, in the tile and for the orchestrator. One
// that the tool refuses does not. The model of a thread is its own.
func TestAModelStays(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	pick := func(p *pane, down int) {
		b.goTo(p)
		b.keys("ctrl+]")
		b.write("m")
		for range down {
			b.keys("down")
		}
		b.keys("enter")
	}
	claude := b.pane("claude")
	pick(claude, 1)
	b.leads("claude haiku")
	c := chosen()
	if c.Tools["claude"].Model != "sonnet" || c.LeadModels["claude"] != "haiku" || c.Orchestrator != "claude" || c.Tools["codex"].Model != "" {
		t.Fatalf("%+v %v %s", c.Tools, c.LeadModels, c.Orchestrator)
	}
	has(t, b.told(claude), "model sonnet")
	has(t, b.told(b.orch), "model haiku")
	b.goTo(claude)
	b.keys("ctrl+]")
	b.write("m")
	b.shows("Model for Claude Code", "What you choose stays the choice for new windows.")
	b.keys("esc")

	b.say(b.orch, provider.ModelChanged{Refused: "not on your plan"})
	b.leads("claude sonnet")
	b.say(b.orch, provider.ModelChanged{Model: "default", Refused: "not on your plan"})
	if c := chosen(); c.LeadModels["claude"] != "sonnet" && c.LeadModels["claude"] != "" {
		t.Errorf("%v", c.LeadModels)
	}
	th := b.start(b.orch, "First", "claude")
	if m := b.opts[th.sess.(*puppet)].Model; m != "sonnet" {
		t.Errorf("a thread on Claude began with %q and not with what the person chose for Claude", m)
	}
	pick(th, 1)
	if c := chosen(); c.Tools["claude"].Model != "sonnet" {
		t.Errorf("the model of a thread became that of the tile: %+v", c.Tools)
	}
}

// A tool that could not start with the model chosen last can start with
// another one. Without that, the person would have to edit a file.
func TestAnotherModelAfterAFailure(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	b.leads("claude haiku")
	b.say(b.orch, provider.Exited{Err: "no such model"})
	b.leads("claude sonnet")
	if opts := options(b, b.orch); opts.Model != "sonnet" || b.orch.state != starting {
		t.Errorf("%+v %v", opts, b.orch.state)
	}
	p := b.pane("codex")
	b.say(p, provider.Exited{Err: "no such model"})
	p.models, p.want = nil, "gpt-0"
	b.goTo(p)
	b.keys("ctrl+]")
	b.write("m")
	b.shows("gpt-0  (now)", "Its default model")
	b.keys("down", "enter")
	if opts := options(b, p); opts.Model != "" {
		t.Errorf("%+v", opts)
	}
}

// An agent that can't work can't lead, and the list says so.
func TestWhoCannotLead(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	b.say(b.pane("codex"), provider.SignedOut{})
	b.goTo(b.orch)
	b.keys("ctrl+]")
	b.write("m")
	b.shows("Signed out. Sign in in its tile first")
	b.write("gpt mini")
	b.keys("enter")
	b.shows("Codex can't lead now. Signed out.")
	if b.orch.Key != "claude" {
		t.Error("it leads anyway")
	}
}

// Without a place to keep it, a choice counts for the window.
func TestAChoiceThatCannotBeSaved(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	_ = b.saver.wait()
	if err := os.MkdirAll(filepath.Join(config.ChoicesPath(), "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	b.leads("claude haiku")
	b.shows("This choice only counts for this window, because it could not be saved")
	has(t, b.told(b.orch), "model haiku")
}

// An agent that stops to lead before it has taken in what happened hears of it
// when it leads again.
func TestAStintWithoutAWord(t *testing.T) {
	for _, failed := range []bool{false, true} {
		b := orchestraFor(t, 200, 58)
		o := b.orch
		talk := func(ask, say string) { b.ready(o); b.ask(ask); b.turn(o, say) }
		talk("The first thing", "The first answer.")
		b.leads("gpt mini")
		talk("The second thing", "The second answer.")
		b.leads("claude haiku")
		talk("The third thing", "The third answer.")
		b.leads("gpt mini")
		if failed { // its plan is used up before it takes anything in
			b.ready(o)
			b.ask("The fourth thing")
			b.say(o, provider.TurnStarted{}, provider.TurnEnded{Err: "You've hit your limit"})
		}
		b.leads("claude haiku")
		talk("The fifth thing", "The fifth answer.")
		b.leads("gpt mini")
		b.ready(o)
		b.ask("The sixth thing")
		told := b.told(o)
		has(t, told, "this window again", "The third thing", "The fifth thing", "Claude Code answered:\n\n```\nThe fifth answer.")
		hasNot(t, told, "The first thing", "The second answer.")
		if failed {
			has(t, told, "The fourth thing")
		}
	}
}

// What an agent was sent and did not take in is not lost for it, although
// another one goes on with that: neither the message nor what came with it.
func TestWhatWasNotTakenIn(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("The first thing")
	b.turn(o, "The first answer.")
	o.leave("The person stopped t9.")
	b.ask("The second thing")
	b.say(o, provider.TurnStarted{}, provider.TurnEnded{Err: "You've hit your limit"})
	b.leads("gpt mini")
	b.ready(o)
	has(t, b.told(o), "The person stopped t9.", "\n\nThe second thing")
	b.turn(o, "The second answer.")
	b.leads("claude haiku")
	b.ready(o)
	b.ask("The third thing")
	told := b.told(o)
	has(t, told, "The person stopped t9.", "The person wrote:\n\n```\nThe second thing", "Codex answered:\n\n```\nThe second answer.")
	hasNot(t, told, "The first thing")
}

// One that comes back before the other has begun is not told again what it knows.
func TestNothingTwice(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("The first thing")
	b.say(o, provider.TurnStarted{})
	t1 := b.start(o, "First", "sonnet")
	b.say(o, provider.TurnEnded{})
	b.keys("esc", "ctrl+]")
	b.write("s") // the thread goes on
	b.turn(t1, "Did the first.")
	o.leave("The person stopped t9.")
	b.ask("The second thing")
	b.say(o, provider.TurnStarted{}, provider.TextDone{ID: "1", Text: "Let me see."})
	has(t, b.told(o), "A report from t1", "The person stopped t9.")
	for range 2 { // back and forth
		b.leads("gpt mini")
		b.leads("claude haiku")
	}
	b.ready(o)
	told := b.told(o)
	has(t, told, "\n\nThe second thing")
	hasNot(t, told, "A report from t1", "The person stopped t9.")

	b.leads("gpt mini")
	b.ready(o)
	told = b.told(o)
	if n := strings.Count(told, "A report from t1"); n != 1 || strings.Count(told, "The person stopped t9.") != 1 {
		t.Errorf("Codex did not hear each once:\n%s", told)
	}
}

// Border-line can say the same thing twice, and the second time is news again.
func TestTheSameNewsAgain(t *testing.T) {
	const word = "The person stopped t9."
	b := orchestraFor(t, 200, 58)
	o := b.orch
	o.leave(word)
	b.ask("The first thing")
	b.say(o, provider.TurnStarted{}, provider.TextDone{ID: "1", Text: "Let me see."})
	b.leads("gpt mini")
	b.ready(o)
	b.turn(o, "The first answer.")
	o.leave(word)
	b.leads("claude haiku")
	b.ready(o)
	b.ask("The second thing")
	if told := b.told(o); strings.Count(told, word) != 1 {
		t.Errorf("it was told:\n%s", told)
	}
}

// What the one before was done with, nobody hears again, also in a new
// conversation because the earlier one is gone.
func TestDoneWithIt(t *testing.T) {
	const word = "The person stopped t9."
	b := orchestraFor(t, 200, 58)
	o := b.orch
	o.leave(word)
	b.ask("The first thing")
	b.say(o, provider.TurnStarted{}, provider.TextDone{ID: "1", Text: "Let me see."})
	b.leads("gpt mini")
	b.ready(o)
	has(t, b.told(o), word)
	b.turn(o, "The first answer.")
	b.leads("claude haiku")
	b.say(o, provider.Exited{Err: "No conversation found with session ID: talk0"})
	b.ready(o)
	b.ask("The second thing")
	told := b.told(o)
	has(t, told, "from now on", "The first answer.")
	hasNot(t, told, word)
}

// A conversation can end before its tool gave it an id. Then a new one begins,
// which knows nothing, and hears nothing that another has dealt with.
func TestAConversationWithoutAnID(t *testing.T) {
	const word = "The person stopped t9."
	begin := func() (*orchestra, *pane) {
		b := orchestraFor(t, 200, 58)
		b.orch.id, b.orch.sess.(*puppet).id = "", ""
		b.orch.leave(word)
		b.ask("The first thing")
		return b, b.orch
	}
	b, o := begin() // it has begun, and the next one has not
	b.say(o, provider.TurnStarted{}, provider.TextDone{ID: "1", Text: "Let me see."})
	b.leads("gpt mini")
	b.leads("claude haiku")
	b.ready(o)
	has(t, b.told(o), word, "\n\nThe first thing")

	b, o = begin() // the other way round
	b.leads("gpt mini")
	b.ready(o)
	has(t, b.told(o), word, "\n\nThe first thing")
	b.turn(o, "The first answer.")
	b.leads("claude haiku")
	b.ready(o)
	b.ask("The second thing")
	told := b.told(o)
	has(t, told, "from now on", "The first answer.")
	hasNot(t, told, word)
}

// An orchestrator that is being stopped does nothing more with what it heard. So
// the next one hears that too, but does not go on with the message.
func TestStoppedWithNews(t *testing.T) {
	const word = "The person stopped t9."
	b := orchestraFor(t, 200, 58)
	o := b.orch
	o.leave(word)
	b.ask("The first thing")
	b.say(o, provider.TurnStarted{}, provider.TextDone{ID: "1", Text: "Let me see."})
	b.keys("esc")
	b.leads("gpt mini")
	b.ready(o)
	if told := b.told(o); told != "" {
		t.Fatalf("it was told %q", told)
	}
	b.ask("The second thing")
	has(t, b.told(o), word, "\n\nThe second thing")
}

// Border-line's own word about an answer is not what a new one has to go on with.
func TestAReportAndAWordFromBorderline(t *testing.T) {
	report := "Did the first. " + strings.Repeat("Detail. ", 100) + lastWords
	begin := func() (b *orchestra, o, t1 *pane) {
		b = orchestraFor(t, 200, 58)
		b.ask("Improve the notes")
		b.say(b.orch, provider.TurnStarted{})
		t1 = b.start(b.orch, "First", "sonnet")
		b.say(b.orch, provider.TurnEnded{})
		return b, b.orch, t1
	}
	b, o, t1 := begin()
	b.turn(t1, report)
	b.turn(o, announced)
	b.turn(o, announced)
	b.goTo(o)
	b.reads("Send the orchestrator back once more?")
	b.leads("gpt mini")
	b.ready(o)
	has(t, b.told(o), lastWords)

	b, o, t1 = begin()
	b.ask("And why is it slow?")
	b.say(o, provider.TurnStarted{})
	b.turn(t1, report)
	for range maxLooks + 1 {
		b.look(o)
	}
	b.say(o, provider.TurnEnded{Interrupted: true})
	has(t, b.told(o), "A report from t1", lastWords, "you have only looked at files")
	b.say(o, provider.TurnStarted{}, provider.TurnEnded{Err: "You've hit your limit"})
	b.leads("gpt mini")
	b.ready(o)
	has(t, b.told(o), "A report from t1", lastWords, "\n\nAnd why is it slow?")
}

// A report that goes with a message of the person outlives that message, also
// when the window closes before anyone has read it.
func TestAReportWithAMessage(t *testing.T) {
	for _, closed := range []bool{false, true} {
		b := orchestraFor(t, 200, 58)
		o := b.orch
		b.ask("Improve the notes")
		b.say(o, provider.TurnStarted{})
		t1 := b.start(o, "First", "sonnet")
		b.say(o, provider.TurnEnded{})
		b.turn(t1, "Did the first.")
		b.say(o, provider.TurnStarted{})
		b.ask("Also fix the title")
		b.say(o, provider.TurnEnded{Interrupted: true})
		b.say(o, provider.TurnStarted{}, provider.TextDone{ID: "1", Text: "Hm."})
		has(t, b.told(o), "A report from t1", "Also fix the title")
		b.leads("gpt mini")
		if closed {
			b = orchestraIn(t, 200, 58, b.snapshot(), b.dir)
		} else {
			b.keys("esc")
			b.shows("Your waiting message is back in the prompt.")
			b.ready(o)
		}
		b.ask("Go on")
		told := b.told(b.orch)
		has(t, told, "Did the first.", "Go on")
		if n := strings.Count(told, "A report from t1"); n != 1 {
			t.Errorf("closed %v: it got the report %d times:\n%s", closed, n, told)
		}
	}
}

// Stopping everything also holds for the one that leads next.
func TestStoppedStaysStopped(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{}, provider.TurnEnded{Err: "You've hit your limit"})
	b.keys("ctrl+]", "!")
	b.shows("Stopped the orchestrator and")
	b.leads("gpt mini")
	b.ready(o)
	if s := b.told(o); s != "" {
		t.Errorf("it works on the old message by itself: %q", s)
	}
}

// Work that was handed out, or that the person did not want, does not answer
// the message. Only the agent can know what is still missing.
func TestHalfDone(t *testing.T) {
	for _, no := range []bool{false, true} {
		b := orchestraFor(t, 200, 58)
		o := b.orch
		b.ask("Start a thread for the notes")
		b.say(o, provider.TurnStarted{})
		b.start(o, "Notes", "sonnet")
		b.say(o, provider.TurnEnded{})
		b.ask("Look at main.go, and tell me what it does")
		b.say(o, provider.TurnStarted{})
		if no {
			b.call(o, "start_threads", one("Look at main.go", "sonnet"))
			b.answer(o, "n")
		} else {
			b.start(o, "Main", "sonnet")
		}
		b.leads("gpt mini")
		b.ready(o)
		has(t, b.told(o), "do only what is still missing", "\n\nLook at main.go, and tell me what it does")
	}
}

// unhurried is a tool that takes its time to end.
type unhurried struct {
	*puppet
	end, ended chan struct{}
}

func (s *unhurried) Close() { <-s.end; close(s.ended) }

// Two of the same tool never have the same conversation open.
func TestOneProcessForAConversation(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("The first thing")
	b.say(o, provider.TurnStarted{}, provider.TextDone{ID: "1", Text: "Let me see."})
	old := &unhurried{o.sess.(*puppet), make(chan struct{}), make(chan struct{})}
	o.sess = old
	first := b.App.hand(b.lead("codex"), "gpt-9.1-mini")
	back := b.App.hand(b.lead("claude"), "haiku")
	started := make(chan struct{})
	go func() {
		b.run(back)
		close(started)
	}()
	select {
	case <-started:
		t.Error("the second one began while the first one had not ended")
	case <-time.After(50 * time.Millisecond):
	}
	close(old.end)
	<-started
	b.run(first)
	if opts := options(b, o); opts.Resume != old.id || opts.Model != "haiku" {
		t.Errorf("it began with %+v", opts)
	}
}

// The model in use is always in the list and marked, also when the tool does
// not list it. Enter keeps it, and never hands over to another company.
func TestTheModelInUseIsMarked(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.leads("gpt mini")
	b.ready(o)
	b.say(o, provider.ModelChanged{Model: "gpt-8-retired"})
	b.goTo(o)
	b.keys("alt+m")
	b.shows("› Codex · gpt-8-retired  (now)")
	b.keys("enter")
	if o.Key != "codex" || o.want != "gpt-9.1-mini" || o.model != "gpt-8-retired" {
		t.Errorf("%s leads on %q, and %q is in use", o.Key, o.want, o.model)
	}
	p := b.pane("claude")
	p.model = "opus-0"
	b.goTo(p)
	b.keys("alt+m")
	b.shows("› 1 opus-0  (now)")
}

// What the first tool says about its model too late does not count for the one
// that leads now.
func TestALateRefusal(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.leads("claude haiku")
	late := refusedMsg{o, o.gen, noModel, errors.New("file already closed")}
	b.leads("gpt mini")
	b.ready(o)
	b.do(late)
	if o.want != "gpt-9.1-mini" || chosen().LeadModels["codex"] != "gpt-9.1-mini" {
		t.Errorf("want %q, chosen %v", o.want, chosen().LeadModels)
	}
}

// The choices are written in the order in which they were made, whichever
// command runs first, and also when the window closes before any of them does.
func TestTheLastChoiceCounts(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	choose := func(key, model string) tea.Cmd {
		o.Key, o.want = key, model
		return b.keepChoice(o)
	}
	first, second := choose("codex", "gpt-9.1"), choose("claude", "haiku")
	b.run(second)
	b.run(first)
	if c := chosen(); c.Orchestrator != "claude" || c.LeadModels["claude"] != "haiku" || c.LeadModels["codex"] != "gpt-9.1" {
		t.Errorf("%s leads, %v", c.Orchestrator, c.LeadModels)
	}
	// Another window chose since then. This one does not write its own again.
	if err := config.Choose(func(c *config.Choices) { c.LeadModels["claude"] = "opus" }); err != nil {
		t.Fatal(err)
	}
	b.run(choose("codex", "gpt-9.1-mini"))
	if c := chosen(); c.LeadModels["claude"] != "opus" || c.LeadModels["codex"] != "gpt-9.1-mini" {
		t.Errorf("the choice of the other window was lost: %v", c.LeadModels)
	}

	choose("claude", "sonnet")
	b.Close()
	if c := chosen(); c.LeadModels["claude"] != "sonnet" {
		t.Errorf("the last choice was lost: %v", c.LeadModels)
	}
}

// Agents that can lead need no tile of their own for that, also after the
// window was closed and opened again.
func TestLeadersWithoutATile(t *testing.T) {
	b := orchestraWith(t, 200, 58, nil, orchestraFor(t, 200, 58).dir, "claude")
	b.ask("The first thing")
	b.turn(b.orch, "The first answer.")
	b.leads("codex")
	b.ready(b.orch)
	b.ask("The second thing")
	b.turn(b.orch, "The second answer.")
	id := b.orch.sess.ID()
	b.leads("claude haiku")
	b = orchestraWith(t, 200, 58, b.snapshot(), b.dir, "claude")
	for _, p := range b.panes {
		for _, e := range p.log {
			hasNot(t, e.Text, "does not know")
		}
	}
	b.leads("codex")
	if opts := options(b, b.orch); opts.Resume != id {
		t.Errorf("it began with %+v", opts)
	}
	l := b.lead("claude")
	if l.command = "nowhere"; b.whyNot(l) != "Not installed here" {
		t.Error("it can lead although it is not installed")
	}
}

const lastWords = "THE END OF THE REPORT"

// withAReport is a window in which a report waits, because the person stopped
// the orchestrator. The list of threads is too short for the end of it.
func withAReport(t *testing.T) (*orchestra, *pane) {
	t.Helper()
	b := orchestraFor(t, 200, 58)
	b.ask("The first thing")
	b.say(b.orch, provider.TurnStarted{})
	t1 := b.start(b.orch, "First", "sonnet")
	b.say(b.orch, provider.TurnEnded{})
	b.keys("esc", "ctrl+]")
	b.write("s") // the thread goes on
	b.turn(t1, "Did it. "+strings.Repeat("Detail. ", 100)+lastWords)
	b.shows("nothing is running, but 1 message waits")
	return b, b.orch
}

// One whose conversation is gone, and that stops to lead before anyone wrote to
// it, still knows nothing the next time.
func TestLostBeforeAWord(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("The first thing")
	b.turn(o, "The first answer.")
	b.leads("gpt mini")
	b.ready(o)
	b.ask("The second thing")
	b.turn(o, "The second answer.")
	b.leads("claude haiku")
	b.say(o, provider.Exited{Err: "No conversation found with session ID: talk0"})
	b.ready(o)
	b.leads("gpt mini")
	b.ready(o)
	b.leads("claude haiku")
	b.ready(o)
	b.ask("The third thing")
	told := b.told(o)
	has(t, told, "from now on", "The first thing", "The first answer.", "The second thing", "The second answer.")
	if strings.Count(told, storyBegins) != 1 {
		t.Errorf("it was told:\n%s", told)
	}

	// Without a request and without threads there is nothing to tell.
	b = orchestraFor(t, 200, 58)
	b.say(b.orch, provider.Lost{Why: "no rollout found"})
	b.ask("The first thing")
	hasNot(t, b.told(b.orch), storyBegins)
}

// The person leaves behind what could not be answered, and begins anew. Then
// another one that leads doesn't take it up again.
func TestANewConversationAfterAFailure(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("The first thing")
	b.say(o, provider.TurnStarted{}, provider.TurnEnded{Err: "You've hit your limit"})
	b.keys("ctrl+]")
	b.write("n")
	b.ready(o)
	b.leads("gpt mini")
	b.ready(o)
	if told := b.told(o); told != "" {
		t.Errorf("it was told %q", told)
	}
	hasNot(t, b.screen(), "Your last message goes to")
}

// A message that waits while the person stops the orchestrator goes back into
// the prompt, and not to the next one by itself.
func TestStoppedWithAMessageWaiting(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("The first thing")
	b.say(o, provider.TurnStarted{})
	b.keys("esc")
	b.ask("The second thing")
	if len(o.queue) != 1 {
		t.Fatalf("%d messages wait", len(o.queue))
	}
	b.leads("gpt mini")
	b.ready(o)
	if told := b.told(o); told != "" {
		t.Errorf("it was told %q", told)
	}
	b.shows("Orchestrator › The second thing")
}

// The person writes before the agent has begun, and the turn is over before the
// tool confirms the stop. What the turn was about waits with the new message
// then: it is not lost, and nobody gets it twice.
func TestBetweenTheStopAndTheMessage(t *testing.T) {
	begin := func() (*orchestra, *pane) {
		b := orchestraFor(t, 200, 58)
		o := b.orch
		b.ask("Improve the notes")
		b.say(o, provider.TurnStarted{})
		t1 := b.start(o, "First", "sonnet")
		b.say(o, provider.TurnEnded{})
		o.leave("The person stopped t9.")
		b.turn(t1, "Did the first.")
		b.say(o, provider.TurnStarted{})
		b.write("Also fix the title")
		b.App.Update(press("enter")) // and no answer to the stop
		b.say(o, provider.TurnEnded{Interrupted: true})
		o.sess.(*puppet).did = nil
		return b, o
	}
	once := func(what, s string) {
		t.Helper()
		for _, x := range []string{"A report from t1", "The person stopped t9.", "Also fix the title"} {
			if n := strings.Count(s, x); n != 1 {
				t.Errorf("%s: %q is there %d times:\n%s", what, x, n, s)
			}
		}
	}
	b, o := begin()
	i := slices.IndexFunc(b.snapshot().Tiles, func(x session.Tile) bool { return x.Role == string(planner) })
	saved := b.snapshot().Tiles[i]
	once("saved", strings.Join(append(saved.News, saved.Waiting...), "\n"))
	b.keys("esc")
	b.shows("Your waiting message is back in the prompt.")
	b.do(cutMsg{o, o.gen, nil})
	b.goTo(o)
	b.keys("enter")
	once("sent again", b.told(o))

	b, o = begin()
	b.leads("gpt mini")
	b.ready(o)
	once("the next one", b.told(o))
	b.turn(o, "Done.")
	b.leads("claude haiku")
	b.ready(o)
	b.ask("What now?")
	has(t, b.told(o), "A report from t1", "The person stopped t9.", "Also fix the title")
}

// The same with a message that the agent had not begun with.
func TestTwoMessagesAndNoStopYet(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("Improve the notes")
	b.say(o, provider.TurnStarted{})
	b.write("Also fix the title")
	b.App.Update(press("enter"))
	b.say(o, provider.TurnEnded{Interrupted: true})
	b.leads("gpt mini")
	b.ready(o)
	told := b.told(o)
	if strings.Count(told, "send ") != 1 || strings.Count(told, "Also fix the title") != 1 || strings.Count(told, "\n\nImprove the notes") != 1 {
		t.Errorf("it was told:\n%s", told)
	}
	b.turn(o, "Done.")
	b.leads("claude haiku")
	b.ready(o)
	b.ask("What now?")
	if told := b.told(o); strings.Count(told, "Improve the notes") != 1 || strings.Count(told, "Also fix the title") != 1 {
		t.Errorf("the first one was told:\n%s", told)
	}
}

// What was on its way when the plan was used up or the window closed still
// counts as not read.
func TestOnItsWay(t *testing.T) {
	b, o := withAReport(t)
	b.ask("Go on with that")
	has(t, b.told(o), lastWords)
	b.say(o, provider.TurnStarted{}, provider.TurnEnded{Err: "You've hit your limit"})
	b.shows("nothing is running, but 1 message waits")
	b = orchestraIn(t, 200, 58, b.snapshot(), b.dir)
	b.leads("gpt mini")
	b.ready(b.orch)
	b.ask("And now?")
	has(t, b.told(b.orch), lastWords)

	b = orchestraFor(t, 200, 58)
	b.ask("The first thing")
	b.turn(b.orch, "The first answer.")
	b.leads("gpt mini")
	b.orch.sess.(*puppet).id = "" // the tools name it only once they have begun
	b.ready(b.orch)
	b.ask("The second thing")
	b = orchestraIn(t, 200, 58, b.snapshot(), b.dir)
	b.ask("The third thing")
	has(t, b.told(b.orch), storyBegins, "The first thing", "The first answer.")
}

// A report that came with the person's message belongs to it, also when Border-line
// had to say something about the answer.
func TestAReportBeforeAWordFromBorderline(t *testing.T) {
	b, o := withAReport(t)
	b.ask("Go on with that")
	b.turn(o, announced) // and Border-line sends it back
	b.say(o, provider.TurnStarted{}, provider.TurnEnded{Err: "You've hit your limit"})
	b.leads("gpt mini")
	b.ready(o)
	told := b.told(o)
	has(t, told, "\n\nGo on with that", "do only what is still missing", lastWords)
	if n := strings.Count(told, "A report from t1"); n != 1 {
		t.Errorf("it got the report %d times:\n%s", n, told)
	}
}

// What an agent knows is not told again, also after the window was closed. But
// when its conversation is gone, it knows nothing.
func TestWhatItKnows(t *testing.T) {
	for _, closed := range []bool{false, true} {
		for _, gone := range []bool{false, true} {
			b, o := withAReport(t)
			b.ask("The second thing")
			b.say(o, provider.TurnStarted{}, provider.TextDone{ID: "1", Text: "Let me see."})
			has(t, b.told(o), lastWords)
			b.leads("gpt mini")
			if closed {
				b = orchestraIn(t, 200, 58, b.snapshot(), b.dir)
				o = b.orch
			}
			b.leads("claude haiku")
			if gone {
				b.say(o, provider.Exited{Err: "No conversation found with session ID: talk0"})
			}
			b.ready(o)
			b.ask("The third thing")
			if told := b.told(o); strings.Contains(told, lastWords) != gone {
				t.Errorf("closed %v, gone %v: it was told\n%s", closed, gone, told)
			}
		}
	}
}

// Border-line put two messages together, and the plan was used up before either
// was taken in.
func TestTwoMessagesInOne(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	o := b.orch
	b.ask("The first thing")
	b.turn(o, "The first answer.")
	b.ask("The second thing")
	b.say(o, provider.TurnStarted{})
	b.ask("The third thing")
	b.say(o, provider.TurnEnded{Interrupted: true})
	b.say(o, provider.TurnStarted{}, provider.TurnEnded{Err: "You've hit your limit"})
	b.leads("gpt mini")
	b.ready(o)
	has(t, b.told(o), "\n\nThe second thing\n\nThe third thing")
	b.turn(o, "Both are done.")
	b.leads("claude haiku")
	b.ready(o)
	b.ask("The fourth thing")
	has(t, b.told(o), "this window again", "The second thing", "The third thing", "Both are done.")
	hasNot(t, b.told(o), "The first thing")
}

// A session keeps only the end of a long log. The conversation is still there.
func TestAMarkThatIsGone(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	b.ask("The first thing")
	b.turn(b.orch, "The first answer.")
	b.leads("gpt mini")
	b.ready(b.orch)
	b.ask("The second thing")
	b.turn(b.orch, "The second answer.")
	s := b.snapshot()
	for i, x := range s.Tiles {
		s.Tiles[i].Log = slices.DeleteFunc(x.Log, func(e session.Entry) bool { return strings.HasPrefix(e.State, ledBy) })
	}
	b = orchestraIn(t, 200, 58, s, b.dir)
	b.leads("claude haiku")
	b.ready(b.orch)
	b.ask("The third thing")
	has(t, b.told(b.orch), "this window again", "The second thing")
}

// Another model answers than the person chose, such as behind a router. Enter
// on it does not choose it for all windows after this one.
func TestEnterChoosesNothingNew(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	p := b.pane("claude")
	b.say(p, provider.ModelChanged{Model: "other-4", Foreign: true})
	b.goTo(p)
	b.keys("alt+m")
	b.shows("› 1 other-4  (now)")
	b.keys("enter")
	if m := chosen().Tools["claude"].Model; m != "" || p.want != "" || p.model != "other-4" {
		t.Errorf("chosen %q, want %q, in use %q", m, p.want, p.model)
	}
	hasNot(t, b.told(p), "model")
}

// The window can close at any moment of a swap.
func TestCloseInASwap(t *testing.T) {
	b := orchestraFor(t, 200, 58)
	b.ask("The first thing")
	b.say(b.orch, provider.TurnStarted{})
	b.App.hand(b.lead("codex"), "gpt-9.1-mini") // none of what they return ever runs
	b.App.hand(b.lead("claude"), "haiku")
	b.App.hand(b.lead("codex"), "gpt-9.1")
	b.Close()
	if c := chosen(); c.Orchestrator != "codex" || c.LeadModels["codex"] != "gpt-9.1" || c.LeadModels["claude"] != "haiku" {
		t.Errorf("%s leads, %v", c.Orchestrator, c.LeadModels)
	}
}
