package grill

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/sheet"
)

// What Border-line tells the agents.

// ForReader is for the agent that reads the sheet. It knows nothing of the
// conversation.
func (g *Grill) ForReader() string {
	return g.plan() + "\n\nThe sheet, which another agent wrote down:\n\n" + g.Sheet().Markdown()
}

// plan is what it began with, and whose words those are.
func (g *Grill) plan() string {
	whose := "The person's plan, in their own words:"
	if g.ByLead {
		whose = "The plan, as the agent that asks wrote it down and the person said yes to it:"
	}
	return whose + "\n\n" + strings.TrimSpace(g.Idea)
}

// Brief is the list as it is now. It goes along with every message, so the agent
// never has to rely on what it remembers.
func (g *Grill) Brief() string {
	var b strings.Builder
	b.WriteString("From Border-line, not from the person: the list as it is now.\n")
	b.WriteString(g.plan() + "\n\n")
	if len(g.Holes) == 0 {
		b.WriteString("No holes are on it yet.\n")
	}
	for _, h := range g.Holes {
		fmt.Fprintf(&b, "%d. %s (%s): %s", h.N, h.Name, h.Thing, h.said())
		b.WriteString("\n")
	}
	s := g.Sheet()
	if g.What == "" {
		b.WriteString("Not said yet: what it is, in one sentence.\n")
	}
	if list := s.Unsettled(); len(list) > 0 {
		var names []string
		for _, t := range list {
			names = append(names, string(t))
		}
		b.WriteString("Not settled yet: " + strings.Join(names, ", ") + ".\n")
	}
	return b.String()
}

func (h Hole) said() string {
	asked := ""
	if h.Question != "" {
		asked = " You asked: " + h.Question
	}
	switch h.State {
	case Answered:
		return "the person decided: " + h.Answer + "." + asked
	case Picked:
		return "the person left it to you, so your choice counts: " + h.Answer + "." + asked
	case Out:
		return "not in this version." + asked
	case Found, Follows:
		return "you settled it: " + h.Answer
	case Dropped:
		return "you dropped it."
	}
	switch {
	case h.LookUp:
		return "OPEN. The person said that you should know this. Look it up and close it, or drop it."
	case h.Explain:
		return "OPEN. Ask it again in simpler words, with an example." + asked
	case h.Reader:
		return "OPEN. The second agent found it, so the person has to answer it."
	}
	return "OPEN."
}

// Tool is one that an agent gets.
type Tool struct {
	Name, About string
	Schema      json.RawMessage
}

// The names of the tools.
const (
	ChangeHoles  = "change_holes"
	AskPerson    = "ask_person"
	WhichOne     = "which_holds"
	SettleThings = "settle_things"
	DoneAsking   = "done_asking"
	ReportHoles  = "report_holes"
)

func things() string {
	b, _ := json.Marshal(sheet.Things)
	return string(b)
}

func finding() string {
	return `{"type":"array","items":{"type":"object","required":["hole","about"],"properties":{"hole":{"type":"string","description":"a few words, such as: what happens without a network"},` +
		`"about":{"type":"string","enum":` + things() + `,"description":"which of the seven things it is about"}}}}`
}

// AskerTools are for the agent that asks.
func AskerTools() []Tool {
	return []Tool{
		{ChangeHoles, "Change the list of holes that the person sees. It adds new ones, closes those that the person need not answer, and puts them in order.", json.RawMessage(`{"type":"object","properties":{"add":` + finding() +
			`,"first":{"type":"boolean","description":"put the new ones in front of the others"},` +
			`"close":{"type":"array","items":{"type":"object","required":["hole","how","why"],"properties":{"hole":{"type":"integer"},` +
			`"how":{"type":"string","enum":["found","follows","dropped"],"description":"found: the project answers it. follows: it follows from an earlier answer. dropped: it doesn't matter any more"},` +
			`"answer":{"type":"string","description":"not needed for dropped"},"why":{"type":"string","description":"where you found it, which decision it follows from, or why it doesn't matter"}}}},` +
			`"order":{"type":"array","items":{"type":"integer"},"description":"the holes that come first, the most important one first"}}}`)},
		{AskPerson, "Ask the person about one hole of the list. They see one question at a time. End your turn after it.", json.RawMessage(`{"type":"object","required":["hole","question","choices","pick","why"],"properties":{"hole":{"type":"integer"},` +
			`"question":{"type":"string"},"choices":{"type":"array","minItems":2,"maxItems":4,"items":{"type":"object","required":["label"],"properties":{"label":{"type":"string"},"about":{"type":"string","description":"what it leads to, if that is not clear"}}}},` +
			`"pick":{"type":"integer","description":"the number of the choice that you would take, from 1 on"},"why":{"type":"string","description":"one line"}}}`)},
		{WhichOne, "Show the person two of their answers that don't fit together, and ask which one holds. End your turn after it.", json.RawMessage(`{"type":"object","required":["one","other","why"],"properties":{"one":{"type":"integer","description":"the number of a hole"},"other":{"type":"integer"},"why":{"type":"string","description":"why both can't hold, in one line"}}}`)},
		{SettleThings, "Note what the plan is, and what was settled about the seven things. It stands on the answer sheet.", json.RawMessage(`{"type":"object","properties":{"what":{"type":"string","description":"what it is, in one sentence"},` +
			`"things":{"type":"array","items":{"type":"object","required":["about","answer"],"properties":{"about":{"type":"string","enum":` + things() + `},"answer":{"type":"string","description":"short, with the numbers of the decisions it rests on"},"does_not_matter":{"type":"boolean","description":"true if it doesn't matter here. The answer then says why"}}}}}}`)},
		{DoneAsking, "Say that no hole is open and the seven things are settled. Border-line checks it. End your turn after it.", json.RawMessage(`{"type":"object","properties":{}}`)},
	}
}

// ReaderTools are for the second agent.
func ReaderTools() []Tool {
	return []Tool{{ReportHoles, "Report the holes that you found in the answer sheet. Use it once, also when you found none.", json.RawMessage(`{"type":"object","required":["holes"],"properties":{"holes":` + finding() + `}}`)}}
}
