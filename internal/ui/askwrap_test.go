package ui

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// rowsOf is the plain text of each row.
func rowsOf(rows []canvas.Line) []string {
	var out []string
	for _, r := range rows {
		out = append(out, plain(r))
	}
	return out
}

// No row is wider than the tile, even in a tile of one to three cells, where
// there is no room for a word. Only a wide letter in a tile one cell wide has
// to stick out, because it cannot be cut.
func TestNoRowIsWiderThanANarrowTile(t *testing.T) {
	const wide = "日本語のテキスト と ä́ ok"
	for w := 1; w <= 6; w++ {
		for _, s := range []string{longTask, wide, "  a\n\n" + strings.Repeat("x", 9)} {
			most := w
			if s == wide {
				most = max(w, 2)
			}
			for name, rows := range map[string][]canvas.Line{"prose": prose(s, w, canvas.Style{}), "hard": hard(s, w, canvas.Style{})} {
				for _, r := range rows {
					if r.Width() > most {
						t.Errorf("%s, %d cells: a row of %d: %q", name, w, r.Width(), plain(r))
					}
				}
				got := strings.Join(rowsOf(rows), "")
				if squeeze(got) != squeeze(s) {
					t.Errorf("%s, %d cells: something was lost: %q", name, w, got)
				}
			}
			// A command keeps every character, spaces too.
			if got := strings.Join(rowsOf(hard(s, w, canvas.Style{})), ""); got != strings.ReplaceAll(s, "\n", "") {
				t.Errorf("hard, %d cells, changed the command: %q", w, got)
			}
		}
	}

	// And so in the box, in a tile that narrow.
	l := leader(t)
	l.says("write the docs")
	l.asks("docs")
	for w := 1; w <= 3; w++ {
		title, body, _, _ := l.askRows(l.panes[0], l.asking0()[0], w)
		for _, r := range append(title, body...) {
			if r.Width() > w {
				t.Errorf("%d cells: a row of %d in the box: %q", w, r.Width(), plain(r))
			}
		}
	}
}

// A task can hold code. Its lines keep their spaces at the start on every row,
// so the code keeps its shape, and no row is left with nothing but spaces.
func TestIndentedLinesKeepTheirIndent(t *testing.T) {
	task := "Change it like this:\n    if err := check(path, options); err != nil {\n        return fmt.Errorf(\"check %s: %w\", path, err)\n    }"
	rows := rowsOf(prose(task, 24, canvas.Style{}))
	got := strings.Join(rows, "\n")
	if squeeze(got) != squeeze(task) {
		t.Fatalf("the text changed:\n%s", got)
	}
	// Which source line each row is of, by the words on it.
	in := 0 // the source line of the row before
	lines := strings.Split(task, "\n")
	for i, r := range rows {
		if strings.TrimSpace(r) == "" {
			t.Fatalf("row %d holds nothing but spaces:\n%s", i, got)
		}
		if width := canvas.Width(r); width > 24 {
			t.Fatalf("row %d is %d wide:\n%s", i, width, got)
		}
		first := strings.Fields(r)[0]
		for in < len(lines)-1 && !strings.Contains(lines[in], first) {
			in++
		}
		want := len(lines[in]) - len(strings.TrimLeft(lines[in], " "))
		if lead := len(r) - len(strings.TrimLeft(r, " ")); lead != want {
			t.Errorf("row %d starts with %d spaces, its line with %d:\n%s", i, lead, want, got)
		}
	}
	if !strings.HasPrefix(rows[1], "    if err") {
		t.Errorf("the code does not start on its own row:\n%s", got)
	}

	// Deep in a narrow tile the indent is cut to half the row, and each word
	// stays on a row with it.
	rows = rowsOf(prose("                    deep", 10, canvas.Style{}))
	if len(rows) != 1 || rows[0] != "     deep" {
		t.Errorf("%q", rows)
	}
}

// Each of Border-line's own questions about its threads breaks between words,
// like the box that asks whether a thread may start. A tool's command does not.
func TestEveryQuestionOfBorderLineWrapsBetweenWords(t *testing.T) {
	l := leader(t)
	p := l.panes[0]
	q := func(question string) *provider.Approval {
		return &provider.Approval{Question: question, Subject: longTask}
	}
	for name, k := range map[string]*ask{
		"a thread's question":        {crew: 3, approval: q("Let thread t2 go on?")},
		"the agents kept busy":       {crew: -1, approval: q("The agents have kept each other busy for a long time. Let them go on?")},
		"cut off by a restart":       {cut: crew.Who("t1"), approval: q("This was cut off when the window closed. Let it go on?")},
		"a message that may be lost": {unsure: 4, approval: q("The window closed while this was on its way to t1. Send it again?")},
		"a stuck thread":             {stuck: 2, approval: q("Thread t2 is stuck. Try it once more?")},
		"all threads are through":    {look: true, approval: q("All threads are through. Look at their work, to put it into your folder?")},
	} {
		if !k.ours() {
			t.Errorf("%s: not taken as Border-line's own", name)
			continue
		}
		_, body, _, _ := l.askRows(p, k, 40)
		rows := rowsOf(body)
		words := map[string]bool{}
		for i, r := range body {
			if r.Width() > 40 {
				t.Errorf("%s: a row of %d cells for 40: %q", name, r.Width(), rows[i])
			}
			for _, w := range strings.Fields(rows[i]) {
				words[w] = true
			}
		}
		for _, w := range strings.Fields(longTask) {
			if !words[w] {
				t.Errorf("%s: %q is cut between rows:\n%s", name, w, strings.Join(rows, "\n"))
			}
		}
	}

	// A tool's command still breaks anywhere and keeps every character.
	k := &ask{approval: q("Run this?")}
	if k.ours() {
		t.Fatal("a tool's question taken as Border-line's own")
	}
	_, body, _, _ := l.askRows(p, k, 40)
	if got := strings.Join(rowsOf(body), ""); got != longTask {
		t.Errorf("the command changed: %q", got)
	}
}

// After a restart, the question about a thread that was cut off shows its task
// with whole words, in a narrow tile.
func TestTheQuestionAfterARestartWrapsBetweenWords(t *testing.T) {
	l := leader(t)
	l.says("write the docs")
	args, _ := json.Marshal(map[string]any{"threads": []map[string]string{{"title": "docs", "task": longTask}}})
	l.event(0, provider.Call{ID: "c1", Tool: startThreads, Args: args})
	l.event(0, provider.TurnEnded{})
	l.answers("y")
	l.event(1, provider.Ready{})

	n := l.again()
	n.do(tea.WindowSizeMsg{Width: 52, Height: 40})
	n.shows("This was cut off when the window closed.")
	screen := n.screen()
	for _, w := range []string{"settings", "example", "setting", "changes", "person"} {
		if !strings.Contains(screen, w) {
			t.Errorf("%q is not whole on the screen:\n%s", w, screen)
		}
	}
}
