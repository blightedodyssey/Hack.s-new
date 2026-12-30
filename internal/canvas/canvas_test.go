package canvas

import (
	"image/color"
	"math/rand/v2"
	"strings"
	"testing"
	"unsafe"

	uv "github.com/charmbracelet/ultraviolet"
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

// odd is a color that Go can't compare with ==.
type odd []uint8

func (o odd) RGBA() (r, g, b, a uint32) { return uint32(o[0]) * 0x101, 0, 0, 0xffff }

// RenderAfter reuses the rows that did not change since the canvas before, and
// has to give just what rendering all of them gives.
func TestRenderAfter(t *testing.T) {
	const w, h = 14, 6
	fg, bg := color.White, color.Black
	var last, spare *Canvas
	for seed := range uint64(2000) {
		r := rand.New(rand.NewPCG(seed, 2))
		c := spare.Again(w, h, fg, bg)
		for range r.IntN(4) {
			st := Style{Fg: []color.Color{color.Gray{99}, odd{7}, nil}[r.IntN(3)], Bold: r.IntN(2) == 0}
			c.Text(r.IntN(w), r.IntN(h), w, []string{"日本語", "a", "👍", "spin"}[r.IntN(4)], st)
		}
		got, want := c.RenderAfter(last), uvRender(c)
		if got != want {
			t.Fatalf("%d: after the one before it gives\n%q, not\n%q", seed, got, want)
		}
		last, spare = c, last
	}
	// A row that stayed the same is not rendered again.
	a := New(w, h, fg, bg)
	a.Text(0, 1, w, "same", Style{})
	a.Text(0, 2, w, "before", Style{})
	a.Render()
	b := New(w, h, fg, bg)
	b.Text(0, 1, w, "same", Style{})
	b.Text(0, 2, w, "after", Style{})
	b.RenderAfter(a)
	if unsafe.StringData(b.rows[1]) != unsafe.StringData(a.rows[1]) {
		t.Error("a row that stayed the same was rendered again")
	}
	if b.rows[2] == a.rows[2] {
		t.Error("a row that changed was not rendered again")
	}
	// One of another size, or one that is drawn on again, is no help.
	if got, want := New(w+1, h, fg, bg).RenderAfter(b), uvRender(New(w+1, h, fg, bg)); got != want {
		t.Errorf("another size gives %q", got)
	}
	if c := b.Again(w, h, fg, bg); c.RenderAfter(a) != uvRender(c) {
		t.Error("a canvas drawn on again keeps its old rows")
	}
}

func uvRender(c *Canvas) string { return uv.Lines(c.buf.Lines).Render() }
