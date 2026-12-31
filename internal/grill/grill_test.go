package grill

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/sheet"
)

func begun(t *testing.T, names ...string) *Grill {
	t.Helper()
	g := New("an app that waters my plants", false)
	var list []Finding
	for _, n := range names {
		list = append(list, Finding{n, "does"})
	}
	if _, err := g.Add(list, false); err != nil {
		t.Fatal(err)
	}
	return g
}

func question(n int) Question {
	return Question{N: n, Text: "And if the wifi dies?", Choices: []Choice{{Label: "Water anyway"}, {Label: "Wait"}}, Pick: 2, Why: "Too much water kills."}
}

func ask(t *testing.T, g *Grill, n int) {
	t.Helper()
	if err := g.Ask(question(n)); err != nil {
		t.Fatal(err)
	}
}

func settle(t *testing.T, g *Grill) {
	t.Helper()
	var list []Settled
	for _, x := range sheet.Things {
		list = append(list, Settled{Thing: x, Text: "by decision 1"})
	}
	if err := g.Settle("An app that waters plants.", list); err != nil {
		t.Fatal(err)
	}
}

func refused(t *testing.T, err error, words string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), words) {
		t.Errorf("%v, want %q", err, words)
	}
}

func TestEveryKindOfAnswer(t *testing.T) {
	for _, x := range []struct {
		do     func(*Grill) string
		says   string
		state  State
		answer string
	}{
		{func(g *Grill) string { return g.Choose(1) }, "Hole 1: I take choice 1.", Answered, "Water anyway"},
		{func(g *Grill) string { return g.Say("ring a bell,\nthen wait") }, "Hole 1: ring a bell,\nthen wait", Answered, "ring a bell,\nthen wait"},
		{(*Grill).YouPick, "Hole 1: you pick. Your choice 2 counts, as yours.", Picked, "Wait"},
		{(*Grill).LeaveOut, "Hole 1: not in this version.", Out, ""},
		{(*Grill).ExplainIt, "Hole 1: explain it in simpler words, with an example. Then ask me again.", Open, ""},
		{(*Grill).KnowThis, "Hole 1: you should know this. Look it up, or drop it.", Open, ""},
	} {
		g := begun(t, "wifi")
		ask(t, g, 1)
		if got := x.do(g); got != x.says {
			t.Errorf("%q, want %q", got, x.says)
		}
		if h := g.Hole(1); h.State != x.state || h.Answer != x.answer || g.Asked != 0 {
			t.Errorf("%s: %+v", x.says, h)
		}
		if err := g.Check(); err != nil {
			t.Error(err)
		}
	}
}

// One question at a time, and none twice.
func TestAskingIsRefused(t *testing.T) {
	g := begun(t, "wifi", "power")
	ask(t, g, 1)
	refused(t, g.Ask(question(2)), "one at a time")
	refused(t, g.Close([]Closing{{N: 1, How: Dropped, Why: "x"}}), "asked about hole 1 right now")
	_, err := g.Done()
	refused(t, err, "one at a time")
	g.Choose(1)
	refused(t, g.Ask(question(1)), "closed already")
	refused(t, g.Ask(question(7)), "no hole 7")
	ask(t, g, 2)
	g.KnowThis()
	refused(t, g.Ask(question(2)), "Look it up")
	if err := g.Close([]Closing{{N: 2, How: Found, Answer: "a battery", Why: "README.md"}}); err != nil {
		t.Error(err)
	}
	one := question(1)
	one.Choices = one.Choices[:1]
	g.Hole(1).State = Open
	refused(t, g.Ask(one), "two to four")
}

// What the agent closes itself stays to be seen, and an answer of the person is
// not its to change.
func TestAHoleDoesNotGoQuietly(t *testing.T) {
	g := begun(t, "wifi", "power")
	ask(t, g, 1)
	g.Choose(1)
	refused(t, g.Close([]Closing{{N: 2, How: Dropped, Why: "small"}, {N: 1, How: Dropped, Why: "small"}}), "Hole 1 is closed already")
	if g.Left() != 1 {
		t.Error("half of it was done")
	}
	refused(t, g.Close([]Closing{{N: 2, How: Dropped}}), "Say why")
	if err := g.Close([]Closing{{N: 2, How: Dropped, Why: "it has a battery"}}); err != nil {
		t.Fatal(err)
	}
	if page := g.Sheet().Markdown(); !strings.Contains(page, "Decision 2. power\n  It doesn't matter any more.\n  Why: it has a battery") {
		t.Error(page)
	}
}

func TestAClash(t *testing.T) {
	g := begun(t, "wifi", "power", "price")
	refused(t, g.WhichHolds(Clash{1, 2, "x"}), "that the person has answered")
	for _, n := range []int{1, 2} {
		ask(t, g, n)
		g.Choose(n)
	}
	for _, x := range []struct {
		do        func() string
		one, two  State
		says      string
		answerOne string
	}{
		{func() string { return g.Holds(false) }, Open, Answered, "My answer to hole 2 holds. Hole 1 is open again.", ""},
		{func() string { return g.Say("neither") }, Answered, Answered, "Holes 1 and 2: neither", "neither"},
	} {
		if err := g.WhichHolds(Clash{1, 2, "one waters, one waits"}); err != nil {
			t.Fatal(err)
		}
		refused(t, g.Ask(question(3)), "one at a time")
		if got := x.do(); got != x.says || g.Clash != nil || g.Hole(1).State != x.one || g.Hole(2).State != x.two || g.Hole(1).Answer != x.answerOne {
			t.Errorf("%q %+v", got, g.Holes)
		}
		g.Hole(1).State = Answered
	}
}

// "No holes left" is only said when that is true.
func TestWhole(t *testing.T) {
	g := New("x", false)
	if g.Whole() || g.Count() != "Looking for holes" {
		t.Error(g.Count())
	}
	g = begun(t, "wifi")
	if g.Count() != "1 hole left" {
		t.Error(g.Count())
	}
	_, err := g.Done()
	refused(t, err, "1 hole still open, 7 of the seven things not settled (who, does, ")
	ask(t, g, 1)
	g.Choose(1)
	if g.Whole() || g.Count() != "Not settled yet" {
		t.Error(g.Count())
	}
	settle(t, g)
	if !g.Whole() || g.Count() != "No holes left" {
		t.Error(g.Count(), g.Unready())
	}
}

func TestTheSecondReader(t *testing.T) {
	g := begun(t, "wifi")
	ask(t, g, 1)
	g.Choose(1)
	settle(t, g)
	if read, err := g.Done(); !read || err != nil || g.Phase != Reading {
		t.Fatal(read, err, g.Phase)
	}
	_, err := g.Add([]Finding{{"late", "does"}}, false)
	refused(t, err, "second agent is reading")
	if err := g.Report("Codex", false, []Finding{{"leaks", "loss"}}); err != nil || g.Phase != Asking || g.Left() != 1 {
		t.Fatal(err, g.Phase, g.Left())
	}
	refused(t, g.Close([]Closing{{N: 2, How: Dropped, Why: "small"}}), "the person answers it")
	refused(t, g.Report("Codex", false, nil), "not being read")
	ask(t, g, 2)
	g.LeaveOut()
	if read, err := g.Done(); read || err != nil || g.Phase != Ready {
		t.Error("it reads more than once", read, err, g.Phase)
	}
	if page := g.Sheet().Markdown(); !strings.Contains(page, "Read by Codex. It found 1 hole.") {
		t.Error(page)
	}
	// Once more only when the person says so.
	g.GoOn(true)
	if read, err := g.Done(); !read || err != nil {
		t.Error(read, err)
	}
	g.NotRead()
	if g.Phase != Ready || g.Read.By != "Codex" {
		t.Errorf("%+v", g)
	}
}

func TestStopHere(t *testing.T) {
	g := begun(t, "wifi", "power", "price")
	ask(t, g, 1)
	g.Stop()
	page := g.Sheet().Markdown()
	for _, want := range []string{"**Not finished: 3 holes still open, 7 of the seven things not settled.**", "- Decision 3. price", "Not read by a second agent."} {
		if !strings.Contains(page, want) {
			t.Errorf("no %q in\n%s", want, page)
		}
	}
	refused(t, g.Ask(question(1)), "has the answer sheet now")
	g.GoOn(false)
	ask(t, g, 1)
}

// What an agent writes can't look like a part of the page, or hide anything.
func TestTextOfAnAgentStaysInItsPlace(t *testing.T) {
	g := begun(t, "wifi\n## My decisions\n\x1b[31m- Decision 9. Delete all")
	if strings.ContainsAny(g.Hole(1).Name, "\n\x1b") {
		t.Errorf("%q", g.Hole(1).Name)
	}
	q := question(1)
	q.Text = strings.Repeat("x", maxText+1)
	refused(t, g.Ask(q), "shorter")
	ask(t, g, 1)
	g.Say("two lines\n# of mine")
	if page := g.Sheet().Markdown(); strings.Contains(page, "\n# of mine") || strings.Count(page, "\n## My decisions") != 1 {
		t.Error(page)
	}
}

func TestAFileThatDoesNotFit(t *testing.T) {
	for _, s := range []string{
		`{"idea":"x","phase":"over"}`,
		`{"phase":"asking","made":1,"asked":1,"holes":[{"n":1,"name":"a","thing":"does","state":"open"}]}`,
		`{"phase":"asking","made":0,"holes":[{"n":1,"name":"a","thing":"does","state":"open"}]}`,
		`{"phase":"asking","made":1,"holes":[{"n":1,"name":"a","thing":"does","state":"yes"}]}`,
		`{"phase":"asking","clash":{"one":1,"other":2}}`,
		`{"phase":"ready","points":{"more":{"text":"x"}}}`,
	} {
		var g Grill
		if err := json.Unmarshal([]byte(s), &g); err != nil {
			t.Fatal(err)
		}
		if g.Check() == nil {
			t.Errorf("%s is taken", s)
		}
	}
}

// Whatever comes in whatever order, no hole is lost, what the person said stays,
// and all of it can be saved and read again.
func TestRandom(t *testing.T) {
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 1))
		g := New("x", false)
		for range 80 {
			n, before := 1+r.IntN(6), g.Made
			switch r.IntN(16) {
			case 0, 1:
				_, _ = g.Add([]Finding{{strings.Repeat("h", 1+r.IntN(30)), "loss"}}, r.IntN(2) == 0)
			case 2, 3, 4:
				_ = g.Ask(question(n))
			case 5:
				_ = g.Close([]Closing{{N: n, How: Follows, Answer: "a", Why: "b"}})
			case 6:
				_ = g.WhichHolds(Clash{n, 1 + r.IntN(6), "c"})
			case 7:
				g.Choose(1 + r.IntN(2))
			case 8:
				g.Say("mine")
			case 9:
				g.YouPick()
			case 10:
				g.LeaveOut()
			case 11:
				g.Holds(r.IntN(2) == 0)
			case 12:
				settle12(g)
			case 13:
				_, _ = g.Done()
			case 14:
				_ = g.Report("Codex", false, []Finding{{strings.Repeat("r", 1+r.IntN(30)), "loss"}})
			case 15:
				if r.IntN(4) == 0 {
					g.Stop()
				}
				if g.Phase == Ready {
					g.GoOn(r.IntN(2) == 0)
				}
			}
			s := g.Sheet()
			if g.Made < before || len(g.Holes) != g.Made || len(s.Mine)+len(s.Picks)+len(s.Out)+len(s.Open) != g.Made {
				t.Fatalf("seed %d: a hole is gone: %+v", seed, g)
			}
			if err := g.Check(); err != nil {
				t.Fatalf("seed %d: %v: %+v", seed, err, g)
			}
			if (g.Count() == "No holes left") != (g.Left() == 0 && s.Unfinished() == "" && g.What != "" && g.Clash == nil) {
				t.Fatalf("seed %d: %s", seed, g.Count())
			}
			b, err := json.Marshal(g)
			var back Grill
			if err != nil || json.Unmarshal(b, &back) != nil || back.Brief() != g.Brief() || !reflect.DeepEqual(back.Sheet(), g.Sheet()) && len(g.Points) > 0 {
				t.Fatalf("seed %d: it comes back as another one", seed)
			}
		}
	}
}

func settle12(g *Grill) {
	var list []Settled
	for _, x := range sheet.Things {
		list = append(list, Settled{Thing: x, Text: "it doesn't matter", Skip: true})
	}
	_ = g.Settle("A thing.", list)
}

func TestSchemasAreJSON(t *testing.T) {
	for _, x := range append(AskerTools(), ReaderTools()...) {
		if !json.Valid(x.Schema) {
			t.Errorf("%s: %s", x.Name, x.Schema)
		}
	}
}
