package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/grill"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/snowball"
)

const idea = "a theme from my wallpaper"

// rolled is a leader's window in which the person has said yes to rolling an idea.
func rolled(t *testing.T) *led {
	t.Helper()
	return leader(t).rolls()
}

func (l *led) rolls() *led {
	l.Helper()
	l.startsAgain()
	l.write(idea)
	l.keys("ctrl+]", "j")
	l.pick("Snowball")
	l.shows("Roll this idea?", idea, "Nothing is built and no file changes.", "it's something new")
	l.pick("Roll it, it's about this project")
	if l.theBall() == nil || l.dialog != nil || !l.edit.Empty() {
		l.Fatal("it did not begin")
	}
	l.back()
	return l
}

func threeOf(n int, more string) string {
	o := func(s string) string { return fmt.Sprintf(`{"text":"%s%d","about":"means %s"}`, s, n, s) }
	return fmt.Sprintf(`{"sentence":"The idea %d.","useful":%s,"stranger":%s,"simpler":%s,"pick":2%s}`, n, o("lamp"), o("whale"), o("button"), more)
}

// round has the lead offer one, and end its turn.
func (l *led) round(n int) {
	l.Helper()
	if got := l.calls(snowball.OfferRound, threeOf(n, "")); !strings.Contains(got, "true The person sees the round.") {
		l.Fatal(got)
	}
	l.ends()
}

func (l *led) layers() string {
	var out []string
	for _, x := range l.theBall().Layers() {
		out = append(out, x.Text)
	}
	return strings.Join(out, ",")
}

const thePage = `{"sentence":"A desktop that sings.","who":"People who hum.","strange":"It hums back.","smallest":"One note.","doubt":"It gets old in a day."}`

// From half a sentence to a page that goes into Grill, with picks of every kind.
func TestSnowballAllTheWay(t *testing.T) {
	l := rolled(t)
	if got := l.lead().told(); !strings.Contains(got, "one small idea and wants to see it grow") || !strings.HasSuffix(got, idea) {
		t.Fatal(got)
	}
	l.round(1)
	l.shows("Round 1 · 0 layers: The idea 1. What sticks?", "lamp1", "More useful. means lamp", "Stranger. means whale", "Simpler. means button", "Two of them together", "None, try again", "You pick", "Fresh snow", "Stop rolling", "Round 1 · 0 layers", "Border-line · Snowball")

	l.answers("1")
	l.shows("It sticks: lamp1 (from Claude Code)", "Round 2 · 1 layer")
	if got := l.heard(); !strings.Contains(got, "Layer 1 (offered by Claude Code, picked by the person): lamp1.") || !strings.HasSuffix(got, "Round 1: offer 1 sticks.") {
		t.Fatal(got)
	}
	l.round(2)
	l.answers("4")
	l.shows("Which two stick together?", "lamp2 + button2")
	l.answers("4")
	l.shows("What sticks?")
	l.answers("4")
	l.answers("2")
	l.shows("Round 3 · 3 layers")
	l.round(3)
	l.answers("it hums when it rains")
	l.shows("It sticks: it hums when it rains (from you)")
	if got := l.heard(); !strings.HasSuffix(got, "Round 3, in my own words: it hums when it rains") {
		t.Fatal(got)
	}
	l.round(4)
	l.answers("7")
	l.shows("It sticks: whale4 (from Claude Code, its own pick)")

	// None of the three, and more like one.
	l.round(5)
	l.answers("6")
	if got := l.heard(); !strings.Contains(got, "- whale5 (the person said no to it)") || !strings.HasSuffix(got, "none of them. Try again with three new ones.") {
		t.Fatal(got)
	}
	l.shows("Round 5 · 5 layers")
	if got := l.calls(snowball.OfferRound, threeOf(5, "")); !strings.Contains(got, "false") || !strings.Contains(got, "was there before") {
		t.Fatal(got)
	}
	l.round(6)
	l.answers("5")
	l.shows("More like which one?")
	l.answers("2")
	if got := l.heard(); !strings.Contains(got, "They want more like this one: whale6") || !strings.HasSuffix(got, "Round 5: more like offer 2.") {
		t.Fatal(got)
	}

	// The short question after five rounds. The agent hears nothing before.
	l.round(7)
	before := l.heard()
	l.answers("1+3")
	l.shows("Round 6 · 7 layers", "Is this still the idea that you want? The idea 7.")
	if l.heard() != before {
		t.Error("the agent goes on already:", l.heard())
	}
	l.answers("1")
	if got := l.heard(); !strings.HasSuffix(got, "Yes, this is still the idea that I want. Next round.") {
		t.Fatal(got)
	}

	// A layer comes off, and comes back.
	l.round(8)
	l.keys("ctrl+]", "j")
	l.pick("Knock a layer off")
	before = l.heard()
	l.pick("whale4")
	l.shows("Off the ball: whale4", "Round 6 · 6 layers: The idea 8. What sticks?")
	l.keys("ctrl+]", "j")
	l.pick("Bring something back from the pile")
	l.pick("whale4")
	if got := l.layers(); got != "lamp1,lamp2,button2,it hums when it rains,lamp7,button7,whale4" || l.heard() != before {
		t.Fatal(got, l.heard())
	}
	l.keys("ctrl+]", "j")
	l.pick("Knock a layer off")
	l.pick("lamp7")

	l.answers("9")
	if got := l.heard(); !strings.HasSuffix(got, "Stop rolling. Make the page.") {
		t.Fatal(got)
	}
	l.calls(snowball.MakePage, thePage)
	l.ends()
	l.shows("The page", "A desktop that sings.", "Who would love it: People who hum.", "it hums when it rains (you)", "whale4 (Claude Code, its own pick)", "The biggest doubt: It gets old in a day.", "Send it to Grill", "Keep rolling")

	// Into Grill, as an agent's words. The ball stays.
	l.later(time.Second)
	l.reads()
	l.pick("Send it to Grill")
	l.shows("Grill this plan?", "Claude Code wrote this down as your plan:", "A desktop that sings.")
	l.later(time.Second)
	l.reads()
	l.pick("Light the grill")
	g := l.theGrill()
	if g == nil || !g.ByLead || !strings.Contains(g.Idea, "What fell off:** lamp7") {
		t.Fatalf("%+v", g)
	}
	if got := l.heard(); !strings.Contains(got, "wants their plan grilled") || strings.Contains(got, "the ball as it is now") {
		t.Fatal(got)
	}
	l.calls(grill.ChangeHoles, `{"add":[{"hole":"no sound","about":"goes wrong"}]}`)
	l.ends()
	l.shows("1 hole left")
	l.keys("ctrl+]", "j")
	l.pick("Go on with Snowball")
	l.shows("The page is ready.")
}

func TestSnowballBuildsNothing(t *testing.T) {
	l := rolled(t)
	p := l.panes[0]
	if p.mode != provider.Ask || !p.onlyAsks {
		t.Fatal("it is not in ask:", p.mode)
	}
	l.event(0, provider.Approval{ID: "w", Files: []string{"notes.txt"}})
	if got := l.heard(); got != "approve w 0" || len(p.asks) != 0 {
		t.Fatal(got, len(p.asks))
	}
	l.shows("got a no to changing notes.txt")
	l.event(0, approval("run", "ls"))
	if len(p.asks) != 1 {
		t.Fatal("a command has to ask")
	}
	l.answers("n")
	if got := l.calls("start_threads", `{"threads":[{"title":"x","task":"y"}]}`); !strings.Contains(got, "false Nothing is built while the snowball rolls.") {
		t.Fatal(got)
	}
	l.keep(p)
	l.shows("Snowball builds nothing")
	for _, key := range []string{"o", "v"} {
		l.keys("ctrl+]", key)
		l.shows("Claude Code asks first and stays in the built-in view")
	}
	if len(l.crew.Tasks()) != 0 {
		t.Error("it gave out work")
	}
}

// Another tool brings one round. It gets the ball and not the conversation.
func TestSnowballFreshSnow(t *testing.T) {
	l := picking(t).rolls()
	l.round(1)
	l.answers("6")
	l.round(2)
	l.answers("1")
	l.round(3)
	said := l.heard()
	l.answers("8")
	if l.heard() != said {
		t.Error("the first one hears of it:", l.heard())
	}
	l.shows("brings the next round. It gets only the ball.")
	tasks := l.crew.Tasks()
	if len(tasks) != 1 || tasks[0].Agent == "claude" || !strings.Contains(tasks[0].Text, "lamp2") || strings.Contains(tasks[0].Text, "whale1") {
		t.Fatalf("%+v", tasks)
	}
	l.event(1, provider.Ready{})
	v := l.tileOf(tasks[0].Who)
	l.event(1, provider.Approval{ID: "w", Files: []string{"notes.txt"}})
	if len(v.asks) != 0 {
		t.Error("the visitor may write")
	}
	l.event(1, provider.Call{ID: "v", Tool: snowball.BringSnow, Args: []byte(threeOf(4, ""))})
	l.event(1, provider.TurnEnded{})
	l.shows("Round 2 · 1 layer, fresh snow from "+v.Name, "whale4")
	if l.heard() != said {
		t.Error("the first one went on:", l.heard())
	}
	l.answers("2")
	if slices.Contains(l.panes, v) {
		t.Error("the visitor keeps its tile")
	}
	if got := l.theBall().Layers()[1]; got.By != v.Name {
		t.Errorf("%+v", got)
	}
	if got := l.heard(); !strings.HasSuffix(got, "Round 2: offer 2 sticks.") {
		t.Fatal(got)
	}
}

func TestSnowballWithoutFreshSnow(t *testing.T) {
	l := picking(t).rolls()
	l.round(1)
	l.answers("8")
	l.event(1, provider.Ready{})
	l.event(1, provider.TurnEnded{Err: "the limit is used up"})
	l.shows("The fresh snow did not come. Claude Code goes on.")
	if got := l.heard(); !strings.HasSuffix(got, "Go on with the next round.") {
		t.Fatal(got)
	}
	l.hides("is stuck")
	l.round(2)
	l.opt.Helpers = nil
	l.answers("8")
	l.shows("No other tool can bring fresh snow now", "What sticks?")
}

// The ball, the pile and the open round come back, and nothing goes on by itself.
func TestSnowballComesBack(t *testing.T) {
	l := rolled(t)
	l.round(1)
	l.answers("1")
	l.round(2)
	n := l.again()
	n.startsAgain()
	n.shows("Round 2 · 1 layer", "Round 2 · 1 layer: The idea 2. What sticks?", "+ lamp1", "2 on the pile")
	n.hides("The open question was not answered.")
	if got := n.lead().told(); strings.Contains(got, "send") {
		t.Fatal(got)
	}
	n.answers("2")
	n.back()
	if got := n.lead().told(); !strings.Contains(got, "wants to see it grow") || !strings.HasSuffix(got, "Round 2: offer 2 sticks.") {
		t.Fatal(got)
	}
}

func TestSnowballSplits(t *testing.T) {
	l := rolled(t)
	l.round(1)
	l.answers("1+2")
	l.calls(snowball.TooBig, `{"why":"A lamp and a whale don't go together."}`)
	l.ends()
	l.shows("Too much snow: The ball is too big for one sentence. A lamp and a whale don't go together.", "Keep it whole", "Split it into two balls")
	if got := l.layers(); got != "lamp1,whale1" {
		t.Fatal(got)
	}
	l.answers("3")
	if got := l.heard(); !strings.HasSuffix(got, "Say how with split_ball.") {
		t.Fatal(got)
	}
	l.calls(snowball.SplitBall, `{"one":{"sentence":"A lamp.","layers":[1]},"other":{"sentence":"A whale.","layers":[2]}}`)
	l.ends()
	l.shows("Two balls:", "A lamp. Layers: lamp1", "A whale. Layers: whale1", "Don't split it")
	l.answers("2")
	l.shows("Resting: A lamp.")
	if got := l.layers(); got != "whale1" {
		t.Fatal(got)
	}
	l.round(2)
	l.keys("ctrl+]", "j")
	l.pick("Roll the other ball")
	if got := l.layers(); got != "lamp1" || !strings.HasSuffix(l.heard(), "I go on with the other ball now. Next round.") {
		t.Fatal(got, l.heard())
	}
}

// Knocking something off answers the box that says it is too big.
func TestSnowballTooBig(t *testing.T) {
	l := rolled(t)
	l.round(1)
	l.answers("1+2")
	l.calls(snowball.TooBig, `{"why":"Too much."}`)
	l.ends()
	l.answers("1")
	l.shows("Which layer comes off?")
	l.keys("esc")
	l.shows("Too much snow")
	l.answers("1")
	l.pick("lamp1")
	l.hides("Too much snow")
	if got := l.heard(); !strings.HasSuffix(got, "I knocked layer 1 off. Go on with the next round.") {
		t.Fatal(got)
	}
}

func TestSnowballGoesBackToAnEarlierBall(t *testing.T) {
	l := rolled(t)
	for n := 1; n <= 5; n++ {
		l.round(n)
		l.answers("1")
	}
	l.answers("2")
	l.shows("Back to which ball?", "After round 4", "Layers: lamp1 · lamp2 · lamp3 · lamp4")
	l.pick("After round 2")
	if got := l.layers(); got != "lamp1,lamp2" || !strings.HasSuffix(l.heard(), "I go back to the ball as it was after round 2. Go on from there.") {
		t.Fatal(got, l.heard())
	}
	l.hides("Is this still the idea")
}

// What the person types can be a question. Then it is no layer, and it says so.
func TestSnowballWordsThatAreNoLayer(t *testing.T) {
	l := rolled(t)
	l.round(1)
	l.answers("what is a whale here?")
	l.calls(snowball.OfferRound, threeOf(2, `,"their_words_are_no_layer":true`))
	l.ends()
	l.shows("Claude Code took this for no part of the idea, so it is on the pile: what is a whale here?", "Round 1 · 0 layers")
}

// The agent stops without a round.
func TestSnowballGoesOn(t *testing.T) {
	l := rolled(t)
	l.ends()
	l.shows("The agent stopped, and this is still missing: the next round. Go on?")
	l.answers("1")
	if got := l.heard(); !strings.HasSuffix(got, "Go on.") {
		t.Fatal(got)
	}
	l.ends()
	l.answers("2")
	l.ends()
	l.shows("this is still missing: the page")
	l.answers("2")
	l.round(1)
	l.shows("What sticks?")
}

func TestSnowballKeepsThePage(t *testing.T) {
	l := rolled(t)
	l.round(1)
	l.answers("1")
	l.ends()
	l.keys("ctrl+]", "j")
	l.pick("Stop rolling")
	l.calls(snowball.MakePage, thePage)
	l.ends()
	l.later(time.Second)
	l.reads()
	l.pick("Save it as a file in your project")
	l.shows("Put snowball.md into ~/project?")
	l.later(time.Second)
	l.reads()
	l.pick("Put 1 file there")
	got, _ := os.ReadFile(filepath.Join(l.dir, "snowball.md"))
	if string(got) != l.theBall().Finished() {
		t.Errorf("%s", got)
	}
	l.answers("1")
	l.pick("Save it here and pause Snowball")
	if l.theBall() != nil {
		t.Fatal("it is still on")
	}
	n := l.again()
	n.startsAgain()
	n.keys("ctrl+]", "j")
	n.pick("Go on with Snowball")
	n.shows("The page is ready. Round 2 · 1 layer.", "A desktop that sings.")
	n.later(time.Second)
	n.reads()
	n.pick("Keep rolling")
	n.back()
	if got := n.lead().told(); !strings.HasSuffix(got, "Keep rolling. Next round.") {
		t.Fatal(got)
	}
}

func TestSnowballInASmallWindow(t *testing.T) {
	l := rolled(t)
	l.w, l.h = 80, 24
	l.relayout()
	l.round(1)
	l.shows("Round 1 · 0 layers: The idea 1.")
}

// Without room for a tile nothing waits for a visitor that can't come.
func TestSnowballWithoutRoomForAnother(t *testing.T) {
	l := picking(t).rolls()
	l.round(1)
	for len(l.panes) < maxTiles {
		l.panes = append(l.panes, l.panes[0])
	}
	l.play().(*snowMode).freshSnow(l.panes[0])
	l.panes = l.panes[:1]
	l.shows("There is no room for another tile")
	if len(l.crew.Tasks()) != 0 || l.theBall().Phase != snowball.Rolling || len(l.theBall().Offers) != 3 {
		t.Error("it waits for somebody who can't come")
	}
}

// A wish about the page goes out first. The old page does not come up again.
func TestSnowballChangesThePage(t *testing.T) {
	l := rolled(t)
	l.round(1)
	l.answers("1")
	l.ends()
	l.keys("ctrl+]", "j")
	l.pick("Stop rolling")
	l.calls(snowball.MakePage, thePage)
	l.ends()
	l.keys("esc")
	l.answers("make the doubt sharper")
	if l.dialog != nil {
		t.Error("the old page is up")
	}
	l.answersNothing()
	l.calls(snowball.MakePage, strings.Replace(thePage, "It gets old in a day.", "It is noise.", 1))
	l.ends()
	l.shows("The biggest doubt: It is noise.")
}

// answersNothing has the person say something more while the agent works. What it
// does then is for a ball that is not there any more.
func (l *led) answersNothing() {
	l.Helper()
	l.keys("ctrl+]", "j")
	l.pick("Knock a layer off")
	l.pick("lamp1")
	if got := l.calls(snowball.MakePage, thePage); !strings.Contains(got, "false The person has said something new meanwhile.") {
		l.Fatal(got)
	}
	l.ends()
}
