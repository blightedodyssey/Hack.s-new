package snowball

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// What Border-line tells the agents, and the page.

// Brief is the ball as it is now, with the pile. It goes along with every message,
// so the agent never has to rely on what it remembers.
func (s *Snowball) Brief() string {
	var b strings.Builder
	b.WriteString("From Border-line, not from the person: the ball as it is now. " + s.Count() + ".\n")
	whose := "It began with this, in the person's own words:"
	if s.ByLead {
		whose = "It began with this, as you wrote it down and the person said yes to it:"
	}
	b.WriteString(whose + " " + strings.TrimSpace(s.Idea) + "\n")
	if s.New {
		b.WriteString("It is about something new, and not about the project that is open. Don't look into the project.\n")
	} else {
		b.WriteString("It is about the project that is open.\n")
	}
	b.WriteString(s.ball())
	if s.Typed != 0 {
		fmt.Fprintf(&b, "Layer %d is what the person has just typed. If that was a question or a wish about the round, and no part of the idea, answer it in a line or two, do as it says, and set their_words_are_no_layer.\n", s.Typed)
	}
	if x := s.Find(s.Like); x != nil {
		fmt.Fprintf(&b, "They want more like this one: %s\n", x.Text)
	}
	var told []string
	pile := s.Pile()
	for _, x := range pile[:min(len(pile), maxTold)] {
		told = append(told, fmt.Sprintf("- %s (%s)", textsafe.Line(x.Text), x.fate()))
	}
	if len(told) > 0 {
		b.WriteString("On the pile, so not these again, and nothing that is nearly the same. Learn from it what the person likes:\n" + strings.Join(told, "\n") + "\n")
	}
	switch s.Phase {
	case Halving:
		b.WriteString("The person wants the ball split into two. Use split_ball.\n")
	case Paging, Ready:
		b.WriteString("The person has stopped rolling. Use make_page.\n")
	}
	return b.String()
}

// ForVisitor is for the other tool. It gets the ball, and nothing of what was
// said or refused, so that it brings something of its own.
func (s *Snowball) ForVisitor() string {
	about := "It is about the project in this folder."
	if s.New {
		about = "It is about something new, and not about the project in this folder. Don't look into the project."
	}
	return "The ball as it is now. " + about + "\nIt began with this: " + strings.TrimSpace(s.Idea) + "\n" + s.ball()
}

func (s *Snowball) ball() string {
	var b strings.Builder
	if x := s.Ball().Sentence; x != "" && !s.Ball().Old {
		b.WriteString("In one sentence: " + x + "\n")
	}
	if len(s.Ball().Layers) == 0 {
		b.WriteString("It has no layers yet.\n")
	}
	for _, x := range s.Layers() {
		whose := "from the person"
		if x.By != "" {
			whose = "offered by " + x.By + ", picked by the person"
			if x.Its {
				whose = x.By + "'s own pick"
			}
		}
		about := ""
		if x.About != "" {
			about = " " + x.About
		}
		fmt.Fprintf(&b, "Layer %d (%s): %s.%s\n", x.N, whose, strings.TrimRight(textsafe.Line(x.Text), "."), about)
	}
	return b.String()
}

func (x Snow) fate() string {
	switch x.State {
	case Refused:
		return "the person said no to it"
	case NoPart:
		return "the person typed it, and it was no part of the idea"
	case Off:
		return "it was a layer, and came off"
	}
	return "the person took something else"
}

// Finished is the page of the ball that rolls, always in the same order, or "".
// What is in it and what fell off come from the ball and not from the agent.
func (s *Snowball) Finished() string {
	b := s.Ball()
	if b.Page == nil {
		return ""
	}
	var out strings.Builder
	out.WriteString("# " + plain(b.Sentence) + "\n")
	part := func(title, text string) { fmt.Fprintf(&out, "\n**%s:** %s\n", title, text) }
	part("Who would love it", plain(b.Page.Who))
	out.WriteString("\n**What's in it:**\n\n")
	if len(b.Layers) == 0 {
		out.WriteString("- Only the idea itself: " + plain(s.Idea) + "\n")
	}
	for _, x := range s.Layers() {
		fmt.Fprintf(&out, "- %s (%s)\n", plain(x.Text), plain(x.Whose()))
	}
	part("The strange part", plain(b.Page.Strange))
	part("The smallest thing to try first", plain(b.Page.Smallest))
	part("The biggest doubt", plain(b.Page.Doubt))
	var fell []string
	for _, x := range s.Pile() {
		if x.State == Off {
			fell = append(fell, plain(x.Text))
		}
	}
	text := "Nothing."
	if n := len(fell); n > maxFell {
		text = strings.Join(fell[:maxFell], " · ") + fmt.Sprintf(" · and %d more", n-maxFell)
	} else if n > 0 {
		text = strings.Join(fell, " · ")
	}
	part("What fell off", text)
	return out.String()
}

// plain keeps a text on its row of the page, whatever is in it.
func plain(s string) string {
	s = strings.TrimSpace(textsafe.Line(s))
	return strings.NewReplacer("\\", "\\\\", "*", "\\*", "`", "\\`", "#", "\\#", "_", "\\_").Replace(s)
}

// Tool is one that an agent gets.
type Tool struct {
	Name, About string
	Schema      json.RawMessage
}

// The names of the tools.
const (
	OfferRound = "offer_round"
	TooBig     = "too_big"
	SplitBall  = "split_ball"
	MakePage   = "make_page"
	BringSnow  = "bring_snow"
)

func offer(about string, more string) string {
	return `{"type":"object","required":["text","about"],"properties":{"text":{"type":"string","description":"` + about + `"},"about":{"type":"string","description":"what that means, in one line"}` + more + `}}`
}

func offers() string {
	return `"useful":` + offer("what makes the idea more useful, in a few words", "") +
		`,"stranger":` + offer("what makes it stranger, somewhere the person would not have gone, in a few words", "") +
		`,"simpler":` + offer("what makes it simpler, by taking something away or joining two things, in a few words", `,"takes_off":{"type":"array","items":{"type":"integer"},"description":"the layers that come off the ball if the person takes this one"}`) +
		`,"pick":{"type":"integer","description":"which one you would take: 1 useful, 2 stranger, 3 simpler. Only shown if the person leaves it to you"}`
}

// RollerTools are for the agent that rolls with the person.
func RollerTools() []Tool {
	const sentence = `{"type":"string","description":"the whole idea in one sentence, with every layer in it"}`
	const half = `{"type":"object","required":["sentence","layers"],"properties":{"sentence":{"type":"string"},"layers":{"type":"array","items":{"type":"integer"}}}}`
	return []Tool{
		{OfferRound, "Offer the person the next round: three really different ways to grow the idea. End your turn after it.", json.RawMessage(`{"type":"object","required":["sentence","useful","stranger","simpler","pick"],"properties":{"sentence":` + sentence + `,` + offers() +
			`,"their_words_are_no_layer":{"type":"boolean","description":"true if what the person has just typed was a question or a wish, and no part of the idea"}}}`)},
		{TooBig, "Say that the ball doesn't fit into one sentence any more. The person then splits it, knocks something off or keeps it. End your turn after it.", json.RawMessage(`{"type":"object","required":["why"],"properties":{"why":{"type":"string","description":"in one line, for the person"}}}`)},
		{SplitBall, "Say how the ball could become two, after the person asked for that. End your turn after it.", json.RawMessage(`{"type":"object","required":["one","other"],"properties":{"one":` + half + `,"other":` + half + `}}`)},
		{MakePage, "Write the page, after the person stopped rolling. Border-line adds the layers and what fell off. End your turn after it.", json.RawMessage(`{"type":"object","required":["sentence","who","strange","smallest","doubt"],"properties":{"sentence":` + sentence +
			`,"who":{"type":"string","description":"who would love it, and why"},"strange":{"type":"string","description":"the strange part that makes it special"},"smallest":{"type":"string","description":"the smallest thing that the person could try first"},"doubt":{"type":"string","description":"the biggest doubt, honest and without sugar"}}}`)},
	}
}

// VisitorTools are for the other tool.
func VisitorTools() []Tool {
	return []Tool{{BringSnow, "Bring your one round: three really different ways to grow the idea. Use it once, then end your turn.", json.RawMessage(`{"type":"object","required":["useful","stranger","simpler","pick"],"properties":{` + offers() + `}}`)}}
}

// Marks are the layers of the ball as marks on its side, the oldest first: true
// for one of the person's own.
func (s *Snowball) Marks() (out []bool) {
	for _, x := range s.Layers() {
		out = append(out, x.By == "")
	}
	return slices.Clip(out)
}
