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
)

const tabWidth = 4

// Clean removes escape sequences and control characters, keeps newlines, and
// turns tabs into spaces. Use it for ordinary output.
func Clean(s string) string {
	if isPlain(s) {
		return s
	}
	s = ansi.Strip(s)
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

// Reveal is Clean for text a person is about to approve. Nothing is dropped:
// control, invisible and direction-changing characters are written out, so
// what is shown is what would run.
func Reveal(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n <= 1 {
			fmt.Fprintf(&b, "\\x%02x", s[i])
			i++
			continue
		}
		i += n
		switch {
		case r == '\n':
			b.WriteByte('\n')
		case r == '\t':
			b.WriteString("    ")
		case r == '\r':
			b.WriteString("\\r")
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, "\\x%02x", r)
		case r != ' ' && (hidden(r) || unicode.IsSpace(r)):
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Line is Clean for text that must stay on one row.
func Line(s string) string {
	return strings.Join(strings.Fields(Clean(s)), " ")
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
	case r < 0x20, r == 0x7f, r >= 0x80 && r < 0xa0:
		return true
	case r == 0xad, r == 0x34f, r == 0x61c, r == 0x115f, r == 0x1160, r == 0x17b4, r == 0x17b5, r == 0x3164, r == 0xffa0:
		return true
	case r >= 0x180b && r <= 0x180f:
		return true
	case r >= 0x200b && r <= 0x200f, r >= 0x2028 && r <= 0x202e, r >= 0x2060 && r <= 0x206f:
		return true
	case r == 0xfeff, r >= 0xfff0 && r <= 0xfffb:
		return true
	case r >= 0xfe00 && r <= 0xfe0f, r >= 0x1f3fb && r <= 0x1f3ff:
		// Emoji variants. Terminals disagree about their width.
		return true
	case r >= 0xe0000 && r <= 0xe0fff:
		return true
	}
	return unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cs, r)
}
