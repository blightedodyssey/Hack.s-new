package snowball

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// round is one with three offers that no other round has.
func round(n int) Round {
	o := func(s string) Offer { return Offer{Text: fmt.Sprintf("%s%d", s, n), About: "what it means"} }
	return Round{Sentence: "An idea.", Useful: o("lamp"), Stranger: o("whale"), Simpler: o("button"), Pick: 2}
}

func rolls(t *testing.T, s *Snowball, n int) {
	t.Helper()
	if _, err := s.NewRound("Claude Code", round(n)); err != nil {
		t.Fatal(err)
	}
}

func texts(list []Snow) string {
	var out []string
	for _, x := range list {
		out = append(out, x.Text)
	}
	return strings.Join(out, ",")
}

// saved takes it through a file, as a quit does.
func saved(t *testing.T, s *Snowball) *Snowball {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var out Snowball
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if err := out.Valid(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return &out
}

func TestALayerForEachRound(t *testing.T) {
	s := New("a lamp", false, true)
	rolls(t, s, 1)
	if got := s.Take(false, 1); got != "Round 1: offer 1 sticks." {
		t.Error(got)
	}
	rolls(t, s, 2)
	s.Take(false, 1, 3)
	rolls(t, s, 3)
	s.YouPick()
	rolls(t, s, 4)
	if got := s.Say(" it glows  "); got != "Round 4, in my own words: it glows" {
		t.Error(got)
	}
	s = saved(t, s)
	if got := texts(s.Layers()); got != "lamp1,lamp2,button2,whale3,it glows" {
		t.Error(got)
	}
	if got := s.Count(); got != "Round 5 · 5 layers" {
		t.Error(got)
	}
	var whose []string
	for _, x := range s.Layers() {
		whose = append(whose, x.Whose())
	}
	if got := strings.Join(whose, "|"); got != "Claude Code|Claude Code|Claude Code|Claude Code, its own pick|you" {
		t.Error(got)
	}
	if got := len(s.Pile()) + len(s.Layers()); got != 13 {
		t.Errorf("%d of 13 are there", got)
	}
}

func TestNothingIsOfferedTwice(t *testing.T) {
	s := New("a lamp", false, false)
	rolls(t, s, 1)
	if got := s.None(); !strings.Contains(got, "none of them") || s.Ball().Round != 1 {
		t.Error(got)
	}
	if got := s.Brief(); !strings.Contains(got, "- whale1 (the person said no to it)") {
		t.Error(got)
	}
	if _, err := s.NewRound("x", round(1)); err == nil {
		t.Error("the same three again")
	}
	r := round(2)
	r.Useful.Text, r.Stranger.Text = "it sings when it rains", "It sings, when it rains!"
	if _, err := s.NewRound("x", r); err == nil || !strings.Contains(err.Error(), "nearly the same") {
		t.Error(err)
	}
	rolls(t, s, 3)
	if _, err := s.NewRound("x", round(4)); err == nil {
		t.Error("a second round while one is open")
	}
	s.More(2)
	if got := s.Brief(); !strings.Contains(got, "more like this one: whale3") {
		t.Error(got)
	}
	rolls(t, s, 5)
	if s.Like != 0 {
		t.Error("it still wants more of it")
	}
}

func TestOffAndBack(t *testing.T) {
	s := New("a lamp", false, false)
	rolls(t, s, 1)
	s.Take(false, 1)
	rolls(t, s, 2)
	if told, ok := s.Knock(1); !ok || told != "" {
		t.Error(told, ok)
	}
	if _, ok := s.Knock(1); ok {
		t.Error("it came off twice")
	}
	if got := texts(s.Pile()); got != "button1,whale1,lamp1" || len(s.Offers) != 3 {
		t.Error(got)
	}
	if _, ok := s.Back(s.Offers[0]); ok {
		t.Error("what is offered is not on the pile")
	}
	for _, n := range []int{1, 2} {
		if _, ok := s.Back(n); !ok {
			t.Error("not back:", n)
		}
	}
	if got := texts(s.Layers()); got != "lamp1,whale1" {
		t.Error(got)
	}
	s = saved(t, s)
}

// The simpler offer can take layers off. They are on the pile then.
func TestSimplerTakesOff(t *testing.T) {
	s := New("a lamp", false, false)
	rolls(t, s, 1)
	s.Take(false, 1, 2)
	r := round(2)
	r.Useful.Takes = []int{1}
	if _, err := s.NewRound("x", r); err == nil {
		t.Error("only simpler takes off")
	}
	r.Useful.Takes, r.Simpler.Takes = nil, []int{1, 2}
	if _, err := s.NewRound("x", r); err != nil {
		t.Fatal(err)
	}
	s.Take(false, 3)
	if got := texts(s.Layers()); got != "button2" || s.Find(1).State != Off {
		t.Error(got)
	}
}

func TestAQuestionAfterFiveRounds(t *testing.T) {
	s := New("a lamp", false, false)
	for n := 1; n <= 5; n++ {
		if s.Check {
			t.Fatal("too early", n)
		}
		rolls(t, s, n)
		s.Take(false, 1)
	}
	if !s.Check {
		t.Fatal("it does not ask")
	}
	if _, err := s.NewRound("x", round(6)); err == nil {
		t.Error("it goes on without an answer")
	}
	if got := s.Earlier(1); got != "I go back to the ball as it was after round 2. Go on from there." || s.Check {
		t.Error(got)
	}
	if got := texts(s.Layers()); got != "lamp1,lamp2" || s.Find(5*3-2).State != Off || s.Ball().Round != 6 {
		t.Error(got)
	}
	rolls(t, s, 6)
	saved(t, s)
}

func TestSplit(t *testing.T) {
	s := New("a lamp", false, false)
	if s.CanSplit() {
		t.Error("nothing to split")
	}
	rolls(t, s, 1)
	s.Take(false, 1, 2)
	rolls(t, s, 2)
	s.Split()
	if _, err := s.NewRound("x", round(3)); err == nil {
		t.Error("it rolls on")
	}
	if err := s.Halve(Half{"One.", []int{1}}, Half{"Other.", []int{1}}); err == nil || !strings.Contains(err.Error(), "Layer 2 is on neither") {
		t.Error(err)
	}
	if err := s.Halve(Half{"One.", []int{1}}, Half{"Other.", []int{1, 2}}); err != nil {
		t.Fatal(err)
	}
	s = saved(t, s)
	s.Roll(2)
	if got := texts(s.Layers()); got != "lamp1,whale1" || s.Ball().Sentence != "Other." {
		t.Error(got)
	}
	s.Knock(1)
	if s.Find(1).State != Stuck {
		t.Error("the other ball still has it")
	}
	if s.CanSplit() {
		t.Error("two at most")
	}
	s = saved(t, s)
	s.Swap()
	if got := texts(s.Layers()); got != "lamp1" {
		t.Error(got)
	}
}

func TestTooBig(t *testing.T) {
	s := New("a lamp", false, false)
	rolls(t, s, 1)
	s.Take(false, 1, 2)
	r := round(2)
	r.Sentence = strings.Repeat("and ", 70)
	if _, err := s.NewRound("x", r); err == nil || !strings.Contains(err.Error(), "too_big") {
		t.Fatal(err)
	}
	if err := s.Big("A lamp and a whale."); err != nil {
		t.Fatal(err)
	}
	s = saved(t, s)
	s.KeepWhole()
	if _, err := s.NewRound("x", r); err != nil {
		t.Error(err)
	}
	if len(s.Ball().Layers) != 2 {
		t.Error("a layer is gone")
	}
}

// What the person types can be a question. The agent says so, and the words are on
// the pile.
func TestTypedWordsThatAreNoLayer(t *testing.T) {
	s := New("a lamp", false, false)
	r := round(1)
	r.NoLayer = true
	if _, err := s.NewRound("x", r); err == nil {
		t.Error("nothing was typed")
	}
	rolls(t, s, 1)
	s.Say("what is a whale?")
	if got := s.Brief(); !strings.Contains(got, "Layer 4 is what the person has just typed.") {
		t.Error(got)
	}
	r = round(2)
	r.NoLayer = true
	words, err := s.NewRound("x", r)
	if err != nil || words != "what is a whale?" || s.Count() != "Round 1 · 0 layers" || texts(s.Pile()[:1]) != "what is a whale?" {
		t.Error(words, err, s.Count())
	}
	if len(s.Ball().Was) != 0 {
		t.Error("that was no ball")
	}
}

func TestFreshSnow(t *testing.T) {
	s := New("a lamp", false, false)
	rolls(t, s, 1)
	s.None()
	rolls(t, s, 2)
	s.Take(false, 1)
	rolls(t, s, 3)
	s.Fresh()
	if got := s.ForVisitor(); !strings.Contains(got, "lamp2") || strings.Contains(got, "whale1") {
		t.Error(got)
	}
	if _, err := s.NewRound("Claude Code", round(4)); err == nil {
		t.Error("the first one goes on meanwhile")
	}
	if err := s.Visit("Codex", round(5)); err != nil {
		t.Fatal(err)
	}
	s.Take(false, 1)
	if got := s.Layers()[1]; got.By != "Codex" || s.Visit("Codex", round(6)) == nil {
		t.Error(got)
	}
}

func TestThePage(t *testing.T) {
	s := New("a lamp", false, false)
	page := Page{Who: "Me.", Strange: "It sings.", Smallest: "A bulb.", Doubt: "Nobody needs it."}
	if err := s.Write("A lamp.", page); err == nil {
		t.Error("a page while it rolls")
	}
	for n := 1; n <= 10; n++ {
		rolls(t, s, n)
		s.Take(false, 1, 2)
		s.Check = false
	}
	for _, x := range s.Layers()[:8] {
		s.Knock(x.N)
	}
	s.Stop()
	if err := s.Write("A lamp that sings.\n# x", page); err != nil {
		t.Fatal(err)
	}
	got := saved(t, s).Finished()
	for _, want := range []string{"# A lamp that sings.", "**Who would love it:** Me.", "- lamp5 (Claude Code)", "**The biggest doubt:** Nobody needs it.", "and 2 more"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if told, _ := s.Knock(s.Ball().Layers[0]); !strings.HasSuffix(told, "Write the page again.") || s.Phase != Paging {
		t.Error(told)
	}
	if err := s.Write("A lamp.", page); err != nil {
		t.Error(err)
	}
	s.GoOn()
	rolls(t, s, 11)
}

func TestASavedOneIsChecked(t *testing.T) {
	good := New("a lamp", false, false)
	rolls(t, good, 1)
	good.Take(false, 1)
	rolls(t, good, 2)
	for name, breaks := range map[string]func(*Snowball){
		"phase":  func(s *Snowball) { s.Phase = "gone" },
		"ball":   func(s *Snowball) { s.At = 1 },
		"none":   func(s *Snowball) { s.Balls = nil },
		"layer":  func(s *Snowball) { s.Balls[0].Layers = []int{99} },
		"twice":  func(s *Snowball) { s.Balls[0].Layers = []int{1, 1} },
		"offers": func(s *Snowball) { s.Offers = s.Offers[:2] },
		"pick":   func(s *Snowball) { s.Pick = 0 },
		"number": func(s *Snowball) { s.Snow[0].N = 5 },
		"page":   func(s *Snowball) { s.Offers, s.Phase = nil, Ready },
		"was":    func(s *Snowball) { s.Balls[0].Was[0].Layers = []int{-1} },
	} {
		s := saved(t, good)
		breaks(s)
		if s.Valid() == nil {
			t.Error("that is taken up:", name)
		}
	}
	for _, x := range append(RollerTools(), VisitorTools()...) {
		if !json.Valid(x.Schema) {
			t.Error("no JSON:", x.Name)
		}
	}
}

// A page whose ball has changed is gone, also when the other ball rolls meanwhile.
func TestAnOldPageDoesNotComeBack(t *testing.T) {
	s := New("a lamp", false, false)
	rolls(t, s, 1)
	s.Take(false, 1, 2)
	rolls(t, s, 2)
	s.Split()
	if err := s.Halve(Half{"One.", []int{1, 2}}, Half{"Other.", []int{2}}); err != nil {
		t.Fatal(err)
	}
	s.Roll(1)
	s.Stop()
	if err := s.Write("One.", Page{Who: "Me.", Strange: "It.", Smallest: "A.", Doubt: "No."}); err != nil {
		t.Fatal(err)
	}
	s.Knock(1)
	s.Swap()
	s.Swap()
	if s.Phase == Ready || s.Finished() != "" {
		t.Error("the old page is back:", s.Finished())
	}
}

// What was no layer is on no earlier ball, and not on the page. The knock that came
// after it is still there to go back to.
func TestAQuestionLeavesNoTrace(t *testing.T) {
	s := New("a lamp", false, false)
	rolls(t, s, 1)
	s.Take(false, 1, 2)
	rolls(t, s, 2)
	s.Say("what?")
	s.Knock(1)
	if got := s.ForVisitor(); strings.Contains(got, "In one sentence") {
		t.Error("the sentence is from before:", got)
	}
	r := round(3)
	r.NoLayer = true
	if _, err := s.NewRound("x", r); err != nil {
		t.Fatal(err)
	}
	for _, x := range s.Ball().Was {
		if strings.Contains(fmt.Sprint(x.Layers), "7") {
			t.Errorf("%+v", s.Ball().Was)
		}
	}
	if n := len(s.Ball().Was); n != 2 {
		t.Errorf("%+v", s.Ball().Was)
	}
	s.Stop()
	if err := s.Write("One.", Page{Who: "Me.", Strange: "It.", Smallest: "A.", Doubt: "No."}); err != nil {
		t.Fatal(err)
	}
	if got := saved(t, s).Finished(); strings.Contains(got, "what?") || !strings.Contains(got, "What fell off:** lamp1") {
		t.Error(got)
	}
}
