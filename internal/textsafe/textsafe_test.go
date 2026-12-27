package textsafe

import (
	"strings"
	"testing"
	"unicode"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"plain\ntext":               "plain\ntext",
		"\x1b[31mred\x1b[0m":        "red",
		"\x1b]0;title\x07x":         "x",
		"\x1b]52;c;ZXZpbA==\x1b\\x": "x",
		"a\tb":                      "a   b",
		"10%\r20%\r\ndone":          "10%\n20%\ndone",
		"abc\u202edcba":             "abcdcba",
		"bell\x07 \x9b31m c1":       "bell  c1",
		"héllo ✓ 日本":                "héllo ✓ 日本",
	} {
		if got := Clean(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestReveal(t *testing.T) {
	for in, want := range map[string]string{
		"ls -la":            "ls -la",
		"echo a\x1b[2K\rrm": `echo a\x1b[2K\rrm`,
		"x \u202egnp.exe":   `x \u202egnp.exe`,
		"a\u00a0b":          `a\u00a0b`,
		"zero\u200bwidth":   `zero\u200bwidth`,
		"bad \xff byte":     `bad \xff byte`,
	} {
		if got := Reveal(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func FuzzSafe(f *testing.F) {
	for _, s := range []string{"\x1b[31m", "\x9b", "\u202e", "\xff\xfe", "\x1b]52;c;x", "\x1bP+q\x1b\\", "a\r\nb\tc"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for name, got := range map[string]string{"Clean": Clean(s), "Reveal": Reveal(s), "Line": Line(s)} {
			for _, r := range got {
				if r != '\n' && (unicode.IsControl(r) || hidden(r)) {
					t.Fatalf("%s(%q) let %U through", name, s, r)
				}
			}
		}
		if strings.Contains(Line(s), "\n") {
			t.Fatalf("Line(%q) has more than one line", s)
		}
	})
}
