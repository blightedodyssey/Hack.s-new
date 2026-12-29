package canvas

import (
	"image/color"
	"math/rand/v2"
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

// Fill goes the short way for most cells. It has to come out as if each one had
// been set, also where a wide character lies half in the area.
func TestFill(t *testing.T) {
	const w, h = 12, 4
	fg, bg, other := color.White, color.Black, color.Gray{99}
	c := New(w, h, fg, bg)
	for seed := range uint64(3000) {
		r := rand.New(rand.NewPCG(seed, 1))
		c = c.Again(w, h, fg, bg)
		if got, want := c.Render(), New(w, h, fg, bg).Render(); got != want {
			t.Fatalf("one used before gives %q, a new one %q", got, want)
		}
		each := New(w, h, fg, bg)
		for range 6 {
			x, y := r.IntN(w+2)-1, r.IntN(h)
			text := []string{"日本語", "a", "👍👍👍👍"}[r.IntN(3)]
			c.Text(x, y, w, text, Style{Fg: other})
			each.Text(x, y, w, text, Style{Fg: other})
		}
		area := Rect{r.IntN(w+4) - 2, r.IntN(h+2) - 1, r.IntN(w), r.IntN(h)}
		c.Fill(area, bg, other)
		cell := space(bg, other)
		for y := area.Y; y < area.Y+area.H; y++ {
			for x := area.X; x < area.X+area.W; x++ {
				each.Set(x, y, &cell)
			}
		}
		if got, want := c.Render(), each.Render(); got != want {
			t.Fatalf("%d: %+v gives\n%q, not\n%q", seed, area, got, want)
		}
	}
	if d := c.Again(w+1, h, fg, bg); d == c || d.W != w+1 || d.At(w, h-1) == nil {
		t.Error("another size gives the old one")
	}
}
