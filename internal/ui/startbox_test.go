package ui

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// longTask is what a lead may well write for a thread: plain words, more than
// fit on a row of a narrow tile.
const longTask = "Write the docs for the new settings page, with a short example for every setting and a note about what changes when the person turns it off again."

// The box that asks whether a thread may start breaks its rows between words,
// so no word is cut in two. A tool's command still breaks anywhere (see
// TestEveryCharacterOfACommandShows), because there every character counts.
func TestTheStartBoxWrapsBetweenWords(t *testing.T) {
	l := leader(t)
	l.do(tea.WindowSizeMsg{Width: 52, Height: 40})
	l.says("write the docs")
	args, _ := json.Marshal(map[string]any{"threads": []map[string]string{{"title": "docs", "task": longTask}}})
	l.event(0, provider.Call{ID: "c1", Tool: startThreads, Args: args})
	l.event(0, provider.TurnEnded{})
	l.shows("Start this thread?")

	k := l.asking0()[0]
	title, body, _, _ := l.askRows(l.panes[0], k, 40)
	if len(title) == 0 {
		t.Fatal("no title")
	}
	var rows []string
	for _, r := range body {
		rows = append(rows, plain(r))
	}
	got := strings.Join(rows, "\n")
	if strings.Count(got, "\n") < 2 {
		t.Fatalf("the text is not long enough for the test:\n%s", got)
	}
	for _, r := range body {
		if r.Width() > 40 {
			t.Fatalf("a row of %d cells for 40: %q", r.Width(), plain(r))
		}
	}
	// Each word of the task is whole on one row.
	words := map[string]bool{}
	for _, row := range rows {
		for _, w := range strings.Fields(row) {
			words[w] = true
		}
	}
	for _, w := range strings.Fields(longTask) {
		if !words[w] {
			t.Errorf("%q is cut between rows:\n%s", w, got)
		}
	}
	// Nothing but spaces at the breaks is lost.
	if !strings.Contains(squeeze(got), squeeze(longTask)) {
		t.Errorf("the text changed:\n%s", got)
	}

	// And on the screen, in the narrow tile.
	screen := l.screen()
	for _, w := range []string{"settings", "example", "setting", "changes", "person"} {
		if !strings.Contains(screen, w) {
			t.Errorf("%q is not whole on the screen:\n%s", w, screen)
		}
	}
}

// A word longer than a whole row still has to break, and nothing of it is lost.
func TestTheStartBoxBreaksAWordLongerThanARow(t *testing.T) {
	long := strings.Repeat("x", 90)
	rows := prose("see "+long+" here\n\nand then", 30, canvas.Style{})
	var all []string
	for _, r := range rows {
		if r.Width() > 30 {
			t.Fatalf("a row of %d cells for 30: %q", r.Width(), plain(r))
		}
		all = append(all, plain(r))
	}
	got := strings.Join(all, "\n")
	if squeeze(got) != squeeze("see "+long+" here and then") {
		t.Fatalf("something was lost:\n%s", got)
	}
	if !strings.Contains(got, "\n\n") {
		t.Errorf("the empty line between the paragraphs went:\n%s", got)
	}
}
