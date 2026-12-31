package ui

import (
	"cmp"
	"image/color"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// palette is the few colors the log needs.
type palette struct {
	text, muted, accent, code, good, bad, warn color.Color
}

// wrap breaks styled spans into rows of at most w cells, at spaces where it
// can. Rows after the first start with indent spaces. Only a character wider
// than the whole row, such as a wide letter in a tile one cell wide, makes a
// row wider than w.
func wrap(spans canvas.Line, w, indent int) []canvas.Line {
	return wrapping(spans, w, indent, false)
}

// wrapping is wrap, but with all set the first row starts with the indent too.
func wrapping(spans canvas.Line, w, indent int, all bool) []canvas.Line {
	w = max(1, w)
	indent = min(indent, w/2)
	pad := strings.Repeat(" ", indent)
	var rows []canvas.Line
	row := canvas.Line{}
	used := 0
	if all && indent > 0 {
		row = append(row, canvas.Span{Text: pad})
		used = indent
	}
	flush := func() {
		rows = append(rows, row)
		row = canvas.Line{}
		used = 0
		if indent > 0 {
			row = append(row, canvas.Span{Text: pad})
			used = indent
		}
	}
	put := func(s string, st canvas.Style) {
		if n := len(row); n > 0 && row[n-1].Style == st {
			row[n-1].Text += s
		} else {
			row = append(row, canvas.Span{Text: s, Style: st})
		}
		used += canvas.Width(s)
	}
	// A row is fresh when nothing but its indent is on it yet.
	fresh := func() bool { return used == 0 || ((len(rows) > 0 || all) && used == indent) }
	// Words can span styles, so gather pieces up to the next space.
	type piece struct {
		s  string
		st canvas.Style
	}
	var word []piece
	wordW := 0
	emit := func() {
		if wordW == 0 {
			return
		}
		if used+wordW > w && !fresh() {
			flush()
		}
		for _, p := range word {
			s, left := p.s, canvas.Width(p.s)
			for left > w-used { // longer than a whole row
				k := cut(s, w-used)
				if k == 0 && !fresh() {
					flush()
					k = cut(s, w-used)
				}
				if k == 0 { // one character is wider than the row
					k = widest(s)
				}
				put(s[:k], p.st)
				left -= canvas.Width(s[:k])
				s = s[k:]
				if s != "" {
					flush()
				}
			}
			if s != "" {
				put(s, p.st)
			}
		}
		word, wordW = nil, 0
	}
	for _, sp := range spans {
		for _, part := range strings.SplitAfter(sp.Text, " ") {
			body := strings.TrimSuffix(part, " ")
			if body != "" {
				word = append(word, piece{body, sp.Style})
				wordW += canvas.Width(body)
			}
			if len(body) != len(part) {
				emit()
				if used < w && !(fresh() && (len(rows) > 0 || all)) {
					put(" ", sp.Style)
				}
			}
		}
	}
	emit()
	return append(rows, row)
}

// cut returns how many bytes of s fit in w cells.
func cut(s string, w int) int {
	n, used := 0, 0
	for i, r := range s {
		rw := canvas.Width(string(r))
		if used+rw > w {
			return i
		}
		used += rw
		n = i + len(string(r))
	}
	return n
}

// widest returns how many bytes the first character of s takes, with the marks
// that go on it. It is for a row too narrow for that character.
func widest(s string) int {
	if k := cut(s, 2); k > 0 { // no character is wider than two cells
		return k
	}
	_, k := utf8.DecodeRuneInString(s)
	return k
}

// prose breaks text that people read, such as what a thread is to do, into rows
// between words, line by line. Only spaces at a break can go. A word longer
// than a row still breaks. A line that starts with spaces, as code does, keeps
// them on all of its rows, so that code still looks like code. In a narrow
// tile they are cut to half the row.
func prose(s string, w int, st canvas.Style) []canvas.Line {
	var out []canvas.Line
	for _, l := range strings.Split(s, "\n") {
		rest := strings.TrimLeft(l, " ")
		if rest == "" || rest == l {
			out = append(out, wrap(canvas.Line{{Text: l, Style: st}}, w, 0)...)
			continue
		}
		out = append(out, wrapping(canvas.Line{{Text: rest, Style: st}}, w, len(l)-len(rest), true)...)
	}
	return out
}

// hard breaks text into rows without changing or dropping a character. It is
// used for commands, where spaces matter.
func hard(s string, w int, st canvas.Style) []canvas.Line {
	w = max(1, w)
	var out []canvas.Line
	for _, l := range strings.Split(s, "\n") {
		for {
			k := cut(l, w)
			if k == 0 && l != "" { // one character is wider than the row
				k = widest(l)
			}
			out = append(out, canvas.Line{{Text: l[:k], Style: st}})
			l = l[k:]
			if l == "" {
				break
			}
		}
	}
	return out
}

var (
	// Marks stand around words. A star in *.go or 2*3, for example, is text.
	inlineRE = regexp.MustCompile("```[^`\n]+```|``[^`\n]+``|`[^`\n]+`" +
		`|\B\[[^\]\n]+\]\([^)\s]+\)` +
		`|\B\*\*[^*\s/)](?:[^*\n]*[^*\s])?\*\*\B` +
		`|\B~~[^~\s/)](?:[^~\n]*[^~\s])?~~\B` +
		"|\\B\\*[\\w\"'(`\\[\\x{80}-\\x{10ffff}](?:[^*\n]*[^*\\s])?\\*\\B")
	linkRE    = regexp.MustCompile(`^\[([^\]]+)\]\(([^)]+)\)$`)
	fenceRE   = regexp.MustCompile("^(?:`{3,}[^`]*|~{3,}[^~]*)$")
	bulletRE  = regexp.MustCompile(`^(\s*)([-*+]|\d{1,3}[.)])\s+(.*)$`)
	headingRE = regexp.MustCompile(`^#{1,6}\s+(.*?)(?:\s+#+)?$`)
	columnsRE = regexp.MustCompile(`^\s*\|[|: ]*-[|:\- ]*$`) // the row under the headings of a table
	ruleRE    = regexp.MustCompile(`^\s*([-*_])(\s*[-*_]){2,}\s*$`)
)

func inline(s string, base canvas.Style, p palette) canvas.Line {
	var out canvas.Line
	add := func(t string, st canvas.Style) {
		if t != "" {
			out = append(out, canvas.Span{Text: t, Style: st})
		}
	}
	last := 0
	for _, m := range inlineRE.FindAllStringIndex(s, -1) {
		add(s[last:m[0]], base)
		t := s[m[0]:m[1]]
		st := base
		switch {
		case t[0] == '`':
			st.Fg = p.code
			add(strings.Trim(t, "`"), st)
		case m[0] > 0 && strings.IndexByte(`*/\])`, s[m[0]-1]) >= 0, m[1] < len(s) && strings.IndexByte("*/", s[m[1]]) >= 0:
			add(t, base) // part of a path or of code
		case t[0] == '[':
			l := linkRE.FindStringSubmatch(t)
			if l == nil {
				add(t, base)
				break
			}
			st.Under = true
			add(l[1], st)
			if l[1] != l[2] { // always show where a link goes
				add(" ("+l[2]+")", canvas.Style{Fg: p.muted})
			}
		case strings.HasPrefix(t, "**"):
			st.Bold = true
			add(t[2:len(t)-2], st)
		case strings.HasPrefix(t, "~~"):
			st.Strike = true
			add(t[2:len(t)-2], st)
		default:
			st.Italic = true
			add(t[1:len(t)-1], st)
		}
		last = m[1]
	}
	add(s[last:], base)
	return out
}

// markdown lays out an agent's message.
func markdown(src string, w int, p palette) []canvas.Line {
	base := canvas.Style{Fg: p.text}
	var out []canvas.Line
	fence := ""
	lines := strings.Split(strings.Trim(textsafe.Clean(src), "\n"), "\n")
	blank := func() {
		if n := len(out); n > 0 && len(out[n-1]) > 0 {
			out = append(out, canvas.Line{})
		}
	}
	code := func(l string) {
		for _, r := range hard(l, w-2, canvas.Style{Fg: p.code}) {
			out = append(out, append(canvas.Line{{Text: "│ ", Style: canvas.Style{Fg: p.muted}}}, r...))
		}
	}
	for i := 0; i < len(lines); i++ {
		l := strings.TrimRight(lines[i], " ")
		t := strings.TrimSpace(l)
		if fence != "" {
			if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
				fence = ""
			} else {
				code(l)
			}
			continue
		}
		switch {
		case fenceRE.MatchString(t):
			about := strings.TrimLeft(t, t[:1])
			fence = t[:len(t)-len(about)]
			if about = strings.TrimSpace(about); strings.Contains(about, " ") {
				code(about) // it says more than the language
			}
		case t == "":
			blank()
		case ruleRE.MatchString(l):
			out = append(out, canvas.Line{{Text: strings.Repeat("─", min(w, 24)), Style: canvas.Style{Fg: p.muted}}})
		case headingRE.MatchString(t):
			blank()
			h := headingRE.FindStringSubmatch(t)[1]
			out = append(out, wrap(inline(h, canvas.Style{Fg: p.accent, Bold: true}, p), w, 0)...)
		case strings.HasPrefix(t, "|") && i+1 < len(lines) && columnsRE.MatchString(lines[i+1]):
			j := i + 2
			for j < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[j]), "|") {
				j++
			}
			out = append(out, table(t, lines[i+2:j], w, p)...)
			i = j - 1
		case strings.HasPrefix(t, ">"):
			q := canvas.Style{Fg: p.muted, Italic: true}
			for _, r := range wrap(inline(strings.TrimSpace(t[1:]), q, p), w-2, 0) {
				out = append(out, append(canvas.Line{{Text: "┃ ", Style: canvas.Style{Fg: p.accent}}}, r...))
			}
		case bulletRE.MatchString(l):
			m := bulletRE.FindStringSubmatch(l)
			lead := strings.Repeat(" ", min(len(m[1]), 8))
			mark, box, body := m[2], "", m[3]
			switch {
			case strings.HasPrefix(body, "[ ] "):
				box, body = "☐", body[4:]
			case strings.HasPrefix(body, "[x] "):
				box, body = "☑", body[4:]
			}
			switch {
			case len(mark) == 1: // no number
				mark = cmp.Or(box, "•")
			case box != "":
				mark += " " + box
			}
			ls := append(canvas.Line{{Text: lead + mark + " ", Style: canvas.Style{Fg: p.accent}}}, inline(body, base, p)...)
			out = append(out, wrap(ls, w, canvas.Width(lead+mark)+1)...)
		default:
			out = append(out, wrap(inline(l, base, p), w, 0)...)
		}
	}
	for len(out) > 0 && len(out[len(out)-1]) == 0 {
		out = out[:len(out)-1]
	}
	return out
}

// table lays out a table. One that is too wide becomes a list, because cut
// cells would hide things.
func table(head string, rows []string, w int, p palette) []canvas.Line {
	names := cells(head, 0)
	table := [][]string{names}
	for _, r := range rows {
		table = append(table, cells(r, len(names)))
	}
	bold := canvas.Style{Fg: p.accent, Bold: true}
	base := canvas.Style{Fg: p.text}
	widths := make([]int, len(names))
	for _, r := range table {
		for i, c := range r {
			widths[i] = max(widths[i], inline(c, base, p).Width())
		}
	}
	total := 0
	for _, x := range widths {
		total += x + 2
	}
	var out []canvas.Line
	if total <= w+2 {
		for i, r := range table {
			st := base
			if i == 0 {
				st = bold
			}
			var l canvas.Line
			for j, c := range r {
				s := inline(c, st, p)
				l = append(l, s...)
				if j < len(r)-1 {
					l = append(l, canvas.Span{Text: strings.Repeat(" ", widths[j]-s.Width()+2)})
				}
			}
			out = append(out, l)
		}
		return out
	}
	if len(rows) == 0 { // the headings are all there is
		table, names = append(table, names), make([]string, len(names))
	}
	for _, r := range table[1:] {
		for j, name := range names {
			l := canvas.Line{{Text: "  ", Style: canvas.Style{Fg: p.accent}}}
			if j == 0 {
				l[0].Text = "• "
			}
			if name != "" {
				l = append(l, canvas.Span{Text: name + ": ", Style: canvas.Style{Fg: p.muted}})
			}
			if j < len(r) {
				l = append(l, inline(r[j], base, p)...)
			}
			out = append(out, wrap(l, w, 2)...)
		}
	}
	return out
}

// cells splits a row of a table into at most n cells, or as many as there are
// for 0. A bar inside code or behind a backslash belongs to its cell, and so do
// those that would make too many.
func cells(row string, n int) []string {
	row = strings.TrimPrefix(strings.TrimSpace(row), "|")
	if !strings.HasSuffix(row, `\|`) {
		row = strings.TrimSuffix(row, "|")
	}
	var out []string
	add := func(s string) { out = append(out, strings.ReplaceAll(strings.TrimSpace(s), `\|`, "|")) }
	start, code := 0, false
	for i := 0; i < len(row); i++ {
		switch {
		case row[i] == '\\':
			i++
		case row[i] == '`':
			code = !code && strings.Contains(row[i+1:], "`")
		case row[i] == '|' && !code && len(out) != n-1:
			add(row[start:i])
			start = i + 1
		}
	}
	add(row[start:])
	return out
}

// diffRows colors a diff. limit 0 shows all of it. safe is textsafe.Clean, or
// textsafe.Reveal when the diff is something to approve.
func diffRows(diff string, w, limit int, p palette, safe func(string) string) []canvas.Line {
	if diff == "" {
		return nil
	}
	hidden := 0
	if n := strings.Count(diff, "\n") + 1; limit > 0 && n > limit+1 {
		hidden = n - limit
		diff = strings.Join(strings.SplitN(diff, "\n", limit+1)[:limit], "\n")
	}
	var out []canvas.Line
	for _, l := range strings.Split(safe(diff), "\n") {
		st := canvas.Style{Fg: p.muted}
		switch {
		case strings.HasPrefix(l, "+"):
			st.Fg = p.good
		case strings.HasPrefix(l, "-"):
			st.Fg = p.bad
		}
		out = append(out, hard(l, w, st)...)
	}
	if hidden > 0 {
		out = append(out, canvas.Line{{Text: canvas.Truncate("… "+plural(hidden, "more line"), w), Style: canvas.Style{Fg: p.muted}}})
	}
	return out
}
