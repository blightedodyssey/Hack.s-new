package ui

import (
	"image/color"
	"regexp"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// palette is the few colors the log needs.
type palette struct {
	text, muted, accent, code, good, bad, warn color.Color
}

// wrap breaks styled spans into rows of at most w cells, at spaces where it
// can. Rows after the first start with indent spaces.
func wrap(spans canvas.Line, w, indent int) []canvas.Line {
	w = max(4, w)
	indent = min(indent, w/2)
	pad := strings.Repeat(" ", indent)
	var rows []canvas.Line
	row := canvas.Line{}
	used := 0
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
	fresh := func() bool { return used == 0 || (len(rows) > 0 && used == indent) }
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
				if k == 0 {
					flush()
					if k = cut(s, w-used); k == 0 {
						k = len(s)
					}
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
				if used < w && !(fresh() && len(rows) > 0) {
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

// hard breaks text into rows without changing or dropping a character. It is
// used for commands, where spaces matter.
func hard(s string, w int, st canvas.Style) []canvas.Line {
	w = max(2, w)
	var out []canvas.Line
	for _, l := range strings.Split(s, "\n") {
		for {
			k := cut(l, w)
			if k == 0 {
				k = len(l)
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
	inlineRE  = regexp.MustCompile("`[^`\n]+`|\\*\\*[^*\n]+\\*\\*|__[^_\n]+__|\\[[^\\]\n]+\\]\\([^)\\s]+\\)|\\*[^*\\s][^*\n]*\\*|~~[^~\n]+~~")
	linkRE    = regexp.MustCompile(`^\[([^\]]+)\]\(([^)]+)\)$`)
	bulletRE  = regexp.MustCompile(`^(\s*)([-*+]|\d{1,3}[.)])\s+(.*)$`)
	headingRE = regexp.MustCompile(`^#{1,6}\s+(.*?)\s*#*$`)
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
			add(t[1:len(t)-1], st)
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
		case strings.HasPrefix(t, "**"), strings.HasPrefix(t, "__"):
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
	for i := 0; i < len(lines); i++ {
		l := strings.TrimRight(lines[i], " ")
		t := strings.TrimSpace(l)
		if fence != "" {
			if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
				fence = ""
				continue
			}
			st := canvas.Style{Fg: p.code}
			for _, r := range hard(l, w-2, st) {
				out = append(out, append(canvas.Line{{Text: "│ ", Style: canvas.Style{Fg: p.muted}}}, r...))
			}
			continue
		}
		switch {
		case strings.HasPrefix(t, "```"), strings.HasPrefix(t, "~~~"):
			n := len(t) - len(strings.TrimLeft(t, t[:1]))
			fence = t[:n]
		case t == "":
			blank()
		case ruleRE.MatchString(l):
			out = append(out, canvas.Line{{Text: strings.Repeat("─", min(w, 24)), Style: canvas.Style{Fg: p.muted}}})
		case headingRE.MatchString(t):
			blank()
			h := headingRE.FindStringSubmatch(t)[1]
			out = append(out, wrap(inline(h, canvas.Style{Fg: p.accent, Bold: true}, p), w, 0)...)
		case strings.HasPrefix(t, "|") && strings.HasSuffix(t, "|") && len(t) > 1:
			j := i
			for j < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[j]), "|") {
				j++
			}
			out = append(out, table(lines[i:j], w, p)...)
			i = j - 1
		case strings.HasPrefix(t, ">"):
			q := canvas.Style{Fg: p.muted, Italic: true}
			for _, r := range wrap(inline(strings.TrimSpace(strings.TrimLeft(t, "> ")), q, p), w-2, 0) {
				out = append(out, append(canvas.Line{{Text: "┃ ", Style: canvas.Style{Fg: p.accent}}}, r...))
			}
		case bulletRE.MatchString(l):
			m := bulletRE.FindStringSubmatch(l)
			lead := strings.Repeat(" ", min(len(m[1]), 8))
			mark := m[2]
			if len(mark) == 1 {
				mark = "•"
			}
			body := strings.TrimPrefix(m[3], "[ ] ")
			if body != m[3] {
				mark = "☐"
			} else if strings.HasPrefix(body, "[x] ") {
				body, mark = body[4:], "☑"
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
func table(rows []string, w int, p palette) []canvas.Line {
	var cells [][]string
	for _, r := range rows {
		r = strings.Trim(strings.TrimSpace(r), "|")
		if strings.Trim(r, "|-: ") == "" {
			continue
		}
		var cs []string
		for _, c := range strings.Split(r, "|") {
			cs = append(cs, strings.TrimSpace(c))
		}
		cells = append(cells, cs)
	}
	if len(cells) == 0 {
		return nil
	}
	head := canvas.Style{Fg: p.accent, Bold: true}
	base := canvas.Style{Fg: p.text}
	widths := make([]int, len(cells[0]))
	total := 0
	for _, r := range cells {
		for i, c := range r {
			if i < len(widths) {
				widths[i] = max(widths[i], inline(c, base, p).Width())
			}
		}
	}
	for _, x := range widths {
		total += x + 2
	}
	var out []canvas.Line
	if total <= w+2 {
		for i, r := range cells {
			var l canvas.Line
			for j, c := range r {
				if j >= len(widths) {
					break
				}
				st := base
				if i == 0 {
					st = head
				}
				s := inline(c, st, p)
				l = append(l, s...)
				if j < len(widths)-1 {
					l = append(l, canvas.Span{Text: strings.Repeat(" ", widths[j]-s.Width()+2)})
				}
			}
			out = append(out, l)
		}
		return out
	}
	for _, r := range cells[1:] {
		for j, c := range r {
			lead := "  "
			if j == 0 {
				lead = "• "
			}
			l := canvas.Line{{Text: lead, Style: canvas.Style{Fg: p.accent}}}
			if j < len(cells[0]) && cells[0][j] != "" {
				l = append(l, canvas.Span{Text: cells[0][j] + ": ", Style: canvas.Style{Fg: p.muted}})
			}
			out = append(out, wrap(append(l, inline(c, base, p)...), w, 2)...)
		}
	}
	return out
}

// diffRows colors a diff. limit 0 shows all of it. safe is textsafe.Clean, or
// textsafe.Reveal when the diff is something to approve.
func diffRows(diff string, w, limit int, p palette, safe func(string) string) []canvas.Line {
	if diff == "" {
		return nil
	}
	lines := strings.Split(safe(diff), "\n")
	hidden := 0
	if limit > 0 && len(lines) > limit+1 {
		hidden = len(lines) - limit
		lines = lines[:limit]
	}
	var out []canvas.Line
	for _, l := range lines {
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
