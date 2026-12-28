package canvas

import (
	"strings"
	"testing"
)

func TestTruncate(t *testing.T) {
	for _, c := range []struct {
		text string
		w    int
		want string
	}{
		{"abc", 3, "abc"},
		{"abcd", 3, "ab…"},
		{"abc", 0, ""},
		{"日本語", 5, "日本…"},
		{"日本語", 4, "日…"},
		{"e\u0301e\u0301e\u0301", 2, "e\u0301…"},
		{"नमस्ते", 3, "नम…"}, // four letters, of which two are joined
		{"क्षि", 1, "…"},
	} {
		if got := Truncate(c.text, c.w); got != c.want {
			t.Errorf("%q in %d cells is %q, want %q", c.text, c.w, got, c.want)
		}
	}
	for _, s := range []string{"👨‍👩‍👧 family", "🇩🇪🇫🇷", "নিলাম", strings.Repeat("ก\u0e33", 4)} {
		for w := range 12 {
			if got := Truncate(s, w); Width(got) > w {
				t.Errorf("%q in %d cells is %q, which takes %d", s, w, got, Width(got))
			}
		}
	}
}
