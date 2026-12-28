// Package textsafe makes text from outside (agents, tools, files) safe to put
// on the screen. Agent output is untrusted: it can hold terminal escape
// sequences, and it can hold invisible or direction-changing characters that
// make a command look like a different one.
package textsafe

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

const tabWidth = 4

// Clean removes escape sequences and control characters, keeps newlines, and
// turns tabs into spaces. An escape sequence that does not end is written out,
// so that it can't hide the rest. Use it for ordinary output.
func Clean(s string) string {
	if isPlain(s) {
		return s
	}
	s = strip(s)
	var b strings.Builder
	b.Grow(len(s))
	col := 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n <= 1 {
			b.WriteRune('\uFFFD')
			i++
			col++
			continue
		}
		i += n
		switch {
		case r == '\n':
			b.WriteByte('\n')
			col = 0
		case r == '\r':
			// A lone carriage return would redraw the line in a terminal.
			// Progress bars use it, so start a new line instead.
			if i < len(s) && s[i] != '\n' {
				b.WriteByte('\n')
				col = 0
			}
		case r == '\t':
			k := tabWidth - col%tabWidth
			b.WriteString(strings.Repeat(" ", k))
			col += k
		case hidden(r):
		default:
			b.WriteRune(r)
			col++
		}
	}
	return b.String()
}

// starts are the bytes an escape sequence can begin with. All but the first can
// also be inside a character, but no character begins with them.
const starts = "\x1b\x90\x98\x9b\x9d\x9e\x9f"

// strip removes the escape sequences that end, and writes out the beginning of
// the others.
func strip(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	endless := false // what began last has no end, so neither has the rest
	for s != "" {
		if strings.IndexByte(starts, s[0]) < 0 {
			_, n := utf8.DecodeRuneInString(s)
			b.WriteString(s[:n])
			s = s[n:]
			continue
		}
		if !endless {
			seq, _, _, state := ansi.DecodeSequence(s, ansi.NormalState, nil)
			endless = state != ansi.NormalState
			// One that something else cut off is only whole up to there.
			if _, _, _, state = ansi.DecodeSequence(seq, ansi.NormalState, nil); state == ansi.NormalState {
				s = s[len(seq):]
				continue
			}
		}
		fmt.Fprintf(&b, "\\x%02x", s[0])
		s = s[1:]
	}
	return b.String()
}

// Reveal is Clean for text a person is about to approve. Nothing is dropped:
// what would not be seen, or looks like something else, is written out. So
// what is shown is what would run.
func Reveal(s string) string {
	if isPlain(s) {
		return s
	}
	var b strings.Builder
	state := -1
	for s != "" {
		var g string // what a person sees as one character
		g, s, _, state = uniseg.FirstGraphemeClusterInString(s, state)
		letter := false // before r, for an accent to stand on
		for g != "" {
			r, n := utf8.DecodeRuneInString(g)
			alone := !letter && ansi.StringWidthWc(g[:n]) == 0
			letter = false
			switch {
			case r == utf8.RuneError && n <= 1:
				fmt.Fprintf(&b, "\\x%02x", g[0])
			case r == '\n':
				b.WriteByte('\n')
			case r == '\t':
				b.WriteString("    ")
			case r == '\r':
				b.WriteString("\\r")
			case r < 0x20 || r == 0x7f:
				fmt.Fprintf(&b, "\\x%02x", r)
			case hidden(r), alone, blank(r) && r != ' ':
				fmt.Fprintf(&b, "\\u%04x", r)
			default:
				b.WriteRune(r)
				letter = !blank(r)
			}
			g = g[n:]
		}
	}
	return b.String()
}

// blank reports characters that look like a space.
func blank(r rune) bool { return unicode.IsSpace(r) || r == 0x2800 }

// Line is Clean for text that must stay on one row.
func Line(s string) string {
	return strings.Join(strings.Fields(Clean(s)), " ")
}

// RevealLine is Reveal for text that must stay on one row.
func RevealLine(s string) string {
	return strings.Join(strings.Fields(Reveal(s)), " ")
}

func isPlain(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < 0x20 && c != '\n') || c >= 0x7f {
			return false
		}
	}
	return true
}

// hidden reports characters that show nothing or change the order of the
// characters around them. Joiners inside emoji are hidden too, which only
// splits the emoji.
func hidden(r rune) bool {
	switch {
	case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp, unicode.Noncharacter_Code_Point, unicode.Other_Default_Ignorable_Code_Point):
		return true
	case unicode.Is(unicode.Cf, r): // formatting, without the few signs among them that can be seen
		return !unicode.Is(unicode.Prepended_Concatenation_Mark, r)
	}
	// Variants of emoji and others. Terminals disagree about their width.
	return unicode.Is(unicode.Variation_Selector, r) || r >= 0x1f3fb && r <= 0x1f3ff
}
