package ui

import (
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// odd is text that tends to break layouts.
var odd = []string{"a", "word", " ", "  ", "\n", "\n\n", "日本語", "é", "e\u0301", "👩‍👩‍👧", "🇫🇷", "❤️", "**", "*", "`", "```\n", "~~~", "|", "| a | b |\n|---|---|\n| 1 | 2 |\n",
	"# ", "> ", "- ", "1. ", "[x](http://y)", "[ ] ", "-", "+", "\t", "https://example.com/a/very/long/address/that/does/not/break", "\u200b", "\u202e", "\x1b[31m", "—"}

func jumble(r *rand.Rand, n int) string {
	var b strings.Builder
	for range n {
		b.WriteString(odd[r.IntN(len(odd))])
	}
	return b.String()
}

// language is the one thing a message may say that is not shown: what its code
// is written in.
var language = regexp.MustCompile("(?m)^ *(`{3,}|~{3,}) *\\S* *$")

func squeeze(s string) string { return strings.Join(strings.Fields(s), "") }

func plain(l canvas.Line) (s string) {
	for _, x := range l {
		s += x.Text
	}
	return s
}

func textOf(rows []canvas.Line) string {
	var out []string
	for _, r := range rows {
		out = append(out, plain(r))
	}
	return strings.Join(out, "\n")
}

func TestTextFitsAndNothingIsLost(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := range 4000 {
		src := textsafe.Clean(jumble(r, 1+r.IntN(30)))
		w := 6 + r.IntN(60)
		line := strings.ReplaceAll(src, "\n", " ")
		wrapped := wrap(canvas.Line{{Text: line}}, w, r.IntN(4))
		if squeeze(textOf(wrapped)) != squeeze(line) {
			t.Fatalf("wrap %d lost something:\n%q\n%q", i, line, textOf(wrapped))
		}
		var kept strings.Builder
		for _, l := range hard(line, w, canvas.Style{}) {
			kept.WriteString(plain(l))
		}
		if kept.String() != line {
			t.Fatalf("hard %d changed the text:\n%q\n%q", i, line, kept.String())
		}
		shown, said := textOf(markdown(src, w, palette{})), language.ReplaceAllString(src, "")
		for _, c := range said {
			if (unicode.IsLetter(c) || unicode.IsDigit(c)) && strings.Count(shown, string(c)) < strings.Count(said, string(c)) {
				t.Fatalf("markdown %d lost a %q:\n%q\n%q", i, c, src, shown)
			}
		}
		for name, rows := range map[string][]canvas.Line{
			"wrap": wrapped, "hard": hard(line, w, canvas.Style{}), "markdown": markdown(src, w, palette{}),
			"diff": diffRows(src, w, 0, palette{}, textsafe.Reveal), "output": outputRows(src, w, i%2 == 0, canvas.Style{}),
		} {
			for _, l := range rows {
				if l.Width() > w {
					t.Fatalf("%s %d: a row of %d cells for %d:\n%q\nfrom %q", name, i, l.Width(), w, plain(l), src)
				}
			}
		}
	}
}

// Whatever is in a command, all of it can be seen before a yes: it is on the
// screen as it is, or written out.
func TestEveryCharacterOfACommandShows(t *testing.T) {
	const w = 40
	check := func(s string) {
		s = textsafe.Reveal(s)
		rows := hard(s, w, canvas.Style{})
		c := canvas.New(w, len(rows), nil, nil)
		for y, l := range rows {
			c.Line(0, y, w, l)
		}
		for y, got := range strings.Split(c.Plain(canvas.Rect{W: w, H: len(rows)}), "\n") {
			if want := strings.TrimRight(plain(rows[y]), " "); got != want {
				t.Fatalf("%q is on the screen as %q", want, got)
			}
		}
	}
	for from := rune(0); from < 0xe1000; from += 512 {
		if from >= 0x40000 && from < 0xe0000 {
			continue // there are no characters yet
		}
		var b strings.Builder
		for r := from; r < from+512; r++ {
			b.WriteString("a" + string(r) + "b")
		}
		check(b.String())
	}
	r := rand.New(rand.NewPCG(5, 6))
	for range 4000 {
		check(jumble(r, 1+r.IntN(30)))
	}
}

// The sign that turns must not move what stands behind it, and in a narrow tile
// that also has to have room for the time and the key to stop.
func TestWhatAnAgentIsDoing(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range slices.Concat(spin, words) {
		if seen[s] {
			t.Errorf("%q is there twice", s)
		}
		seen[s] = true
	}
	for _, s := range spin {
		if canvas.Width(s) != 1 {
			t.Errorf("%q is %d wide", s, canvas.Width(s))
		}
	}
	for _, w := range words {
		if canvas.Width(w) > 21 {
			t.Errorf("%q is too long", w)
		}
	}
}

func TestMarkdown(t *testing.T) {
	for src, want := range map[string]string{
		"# Title\ntext **bold** `code`":         "Title\ntext bold code",
		"- one\n- two\n  - three":               "• one\n• two\n  • three",
		"3. x\n- [ ] todo\n- [x] done":          "3. x\n☐ todo\n☑ done",
		"```go\nfunc a() {}\n  b\n```\nafter":   "│ func a() {}\n│   b\nafter",
		"see [here](https://a.b)":               "see here (https://a.b)",
		"[https://bank.com](https://evil.com)":  "https://bank.com (https://evil.com)",
		"> quote":                               "┃ quote",
		"| a | b |\n|---|---|\n| 1 | two |":     "a  b\n1  two",
		"a\n\n\n\nb":                            "a\n\nb",
		"snake_case_name and 2 * 3 * 4 and a*b": "snake_case_name and 2 * 3 * 4 and a*b",
		"```\nnever closed":                     "│ never closed",
		"a \x1b]0;title\x07b\x1b[2Jc":           "a bc",

		// Signs that look like marks are part of the text.
		"I deleted *.go and *.md, and *that* is *all*.":     "I deleted *.go and *.md, and that is all.",
		"foo__bar__baz, __init__ and 2**3**4":               "foo__bar__baz, __init__ and 2**3**4",
		"count(*) + sum(*), src/*/a/*/b, **/x/** and **b**": "count(*) + sum(*), src/*/a/*/b, **/x/** and b",
		"**one:** _two_, ~~three~~ and a~~b~~c":             "one: _two_, three and a~~b~~c",
		"\\*so* call[i](x), f[0][i](x) (see [a](b))":        "\\*so* call[i](x), f[0][i](x) (see a (b))",
		"## C#\n## Go ##":           "C#\n\nGo",
		"> >= 5\n>>> print(1)":      "┃ >= 5\n┃ >> print(1)",
		"```rm -r x```\n*after*":    "rm -r x\nafter",
		"```sh {\"a\": 1}\nls\n```": "│ sh {\"a\": 1}\n│ ls",

		// A table needs its second row, and shows all of the others.
		"| only a line |": "| only a line |",
		"| a |\n| b |":    "| a |\n| b |",
		"| f | do |\n|:-|-:|\n| a | `x | y` | z || q |":      "f  do\na  x | y | z || q",
		"| a | b |\n|---|---|\n| 1 |\n| x \\| y | \\|\n|--|": "a      b\n1\nx | y  |\n--",
	} {
		if got := textOf(markdown(src, 60, palette{})); got != want {
			t.Errorf("%q:\n%q, want\n%q", src, got, want)
		}
	}
	if got, want := textOf(markdown("| name | an explanation |\n|-|-|", 16, palette{})), "• name\n  an explanation"; got != want {
		t.Errorf("a wide table without rows is %q, want %q", got, want)
	}
	if got := textOf(markdown("| name | what |\n|---|---|\n| x | "+strings.Repeat("long ", 10)+"|", 24, palette{})); !strings.Contains(got, "• name: x") || strings.Count(got, "long") != 10 {
		t.Errorf("a wide table hides something:\n%s", got)
	}
}

func press(s string) tea.KeyPressMsg {
	k := tea.Key{}
	for {
		mod, rest, ok := strings.Cut(s, "+")
		if !ok || rest == "" {
			break
		}
		switch mod {
		case "ctrl":
			k.Mod |= tea.ModCtrl
		case "alt":
			k.Mod |= tea.ModAlt
		case "shift":
			k.Mod |= tea.ModShift
		}
		s = rest
	}
	named := map[string]rune{"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp, "down": tea.KeyDown, "home": tea.KeyHome,
		"end": tea.KeyEnd, "esc": tea.KeyEscape, "backspace": tea.KeyBackspace, "delete": tea.KeyDelete, "enter": tea.KeyEnter}
	if c, ok := named[s]; ok {
		k.Code = c
		return tea.KeyPressMsg(k)
	}
	k.Code = []rune(s)[0]
	if k.Mod == 0 {
		k.Text = s
	}
	return tea.KeyPressMsg(k)
}

func TestEditor(t *testing.T) {
	for _, c := range []struct{ start, keys, want string }{
		{"hello world", "ctrl+w x", "hello x|"},
		{"hello world", "ctrl+left backspace -", "hello-|world"},
		{"one\ntwo", "home up x", "x|one\ntwo"},
		{"one\ntwo", "up end down home ctrl+k", "one\n|"},
		{"a👩‍👩‍👧b", "left backspace", "a|b"},
		{"e\u0301x", "left backspace", "|x"},
		{"abc", "home delete right ctrl+u", "|c"},
		{"abc", "shift+enter d", "abc\nd|"},
		{"日本", "left alt+left z", "z|日本"},
		{"abcd", "ctrl+a ctrl+f ctrl+f ctrl+d", "ab|d"},
		{"می", "\u200c خ", "می\u200cخ|"},
		{"می", "\u200c خ backspace backspace", "م|"},
		{"xe", "\u0301 left", "x|e\u0301"},
		{"👩💻", "left \u200d", "👩\u200d💻|"},
		{"e\n\u0301x", "home backspace", "e\u0301|x"},
	} {
		e := &editor{}
		e.Set(c.start)
		for _, k := range strings.Fields(c.keys) {
			e.Key(press(k))
		}
		got := strings.Join(e.text[:e.cur], "") + "|" + strings.Join(e.text[e.cur:], "")
		if got != c.want {
			t.Errorf("%q + %s = %q, want %q", c.start, c.keys, got, c.want)
		}
	}
}

func TestEditorHistory(t *testing.T) {
	e := &editor{}
	for _, s := range []string{"first", "second", "second", ""} {
		e.Remember(s)
	}
	e.Set("draft")
	var got []string
	for _, k := range []string{"up", "up", "up", "down", "down", "down"} {
		e.Key(press(k))
		got = append(got, e.String())
	}
	if s := strings.Join(got, " "); s != "second first first second draft draft" {
		t.Error(s)
	}
}

func TestEditorNeverBreaks(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	keys := []string{"left", "right", "up", "down", "home", "end", "backspace", "delete", "ctrl+w", "ctrl+u", "ctrl+k", "alt+left", "alt+right", "shift+enter", "ctrl+p", "ctrl+n", "x", "é", "日", "\u0301", "\u200d", "👩", "🇫"}
	e, w := &editor{}, 2
	for i := range 20000 {
		if r.IntN(12) == 0 {
			e.Insert(jumble(r, 3))
		} else {
			e.Key(press(keys[r.IntN(len(keys))]))
		}
		if r.IntN(200) == 0 {
			e.Remember(e.String())
			e.Clear()
		}
		if e.cur < 0 || e.cur > len(e.text) {
			t.Fatalf("step %d: the cursor is at %d of %d", i, e.cur, len(e.text))
		}
		if r.IntN(4) == 0 {
			w = 2 + r.IntN(40)
		}
		rows, x, y := e.Rows(w)
		if now, nx, ny := (&editor{text: e.text, cur: e.cur}).Rows(w); !slices.Equal(rows, now) || x != nx || y != ny {
			t.Fatalf("step %d: it still shows an earlier text or place of the cursor", i)
		}
		if y < 0 || y >= len(rows) || x < 0 || x > w {
			t.Fatalf("step %d: the cursor is drawn at %d,%d in %d rows of %d", i, x, y, len(rows), w)
		}
		if strings.Join(rows, "") != strings.ReplaceAll(textsafe.Typed(e.String()), "\n", "") {
			t.Fatalf("step %d: the prompt shows something else than its text", i)
		}
		if !slices.Equal(e.text, chars(e.String())) {
			t.Fatalf("step %d: %q are not the characters a person sees", i, e.text)
		}
		for _, l := range rows {
			if canvas.Width(l) > w {
				t.Fatalf("step %d: a row of %d for %d: %q", i, canvas.Width(l), w, l)
			}
		}
	}
}

// The cursor stands where the text goes on, also behind something that is drawn
// in another way than it is written.
func TestWhereTheCursorIs(t *testing.T) {
	for _, c := range []struct {
		text string
		w    int
		rows string
		x, y int
	}{
		{"\tif", 40, "    if", 6, 0},
		{"a👩\u200d💻", 40, "a👩💻", 5, 0},
		{"می\u200cخ", 40, "میخ", 3, 0},
		{"\u202e", 40, `\u202e`, 6, 0},
		{"\u202e", 4, `\u20|2e`, 2, 1},
		{"abc👩\u200d💻", 4, "abc|👩💻|", 0, 2},
		{"\t\t", 6, "    |    ", 4, 1},
	} {
		e := &editor{}
		e.Insert(c.text)
		rows, x, y := e.Rows(c.w)
		if got := strings.Join(rows, "|"); got != c.rows || x != c.x || y != c.y {
			t.Errorf("%q in %d cells is %q with the cursor at %d,%d, want %q and %d,%d", c.text, c.w, got, x, y, c.rows, c.x, c.y)
		}
	}
}

func TestSecretsAreNotDrawn(t *testing.T) {
	e := &editor{secret: true}
	e.Insert("hunter2")
	for _, want := range []string{"•••••••", "hunter2", "•••••••"} {
		if rows, _, _ := e.Rows(40); strings.Join(rows, "") != want {
			t.Errorf("%q, want %q", rows, want)
		}
		e.secret = !e.secret
	}
}
