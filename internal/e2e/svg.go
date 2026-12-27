package e2e

import (
	"fmt"
	"html"
	"image/color"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
)

const (
	cellW, cellH = 8.4, 18.0
	fontSize     = 14.0
)

func hexOf(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// SVG draws the screen as a picture. Block characters are drawn as boxes, the
// way Alacritty does, so they meet without gaps.
func (s *Screen) SVG() string {
	f := s.T.Frame()
	w, h := float64(f.W)*cellW, float64(f.H)*cellH
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.1f" height="%.1f" viewBox="0 0 %.1f %.1f" font-family="JetBrains Mono" font-size="%.0f" xml:space="preserve">`, w, h, w, h, fontSize)
	box := func(x, y, w, h float64, c string) {
		fmt.Fprintf(&b, `<path shape-rendering="crispEdges" fill="%s" d="M%.2f %.2fh%.2fv%.2fh-%.2fz"/>`, c, x, y, w, h, w)
	}
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; { // join cells with the same background
			_, bg := colors(f.Cells[y*f.W+x])
			e := x + 1
			for e < f.W {
				if c := f.Cells[y*f.W+e]; c.Width != 0 {
					if _, b2 := colors(c); b2 != bg {
						break
					}
				}
				e++
			}
			box(float64(x)*cellW, float64(y)*cellH, float64(e-x)*cellW, cellH, bg)
			x = e
		}
	}
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			c := f.Cells[y*f.W+x]
			if c.Width == 0 || strings.TrimSpace(c.Content) == "" {
				continue
			}
			fg, _ := colors(c)
			px, py := float64(x)*cellW, float64(y)*cellH
			r := []rune(c.Content)[0]
			if drawBlock(box, r, px, py, fg) || drawLine(&b, r, px, py, fg) {
				continue
			}
			attr := ""
			if c.Style.Attrs&uv.AttrBold != 0 {
				attr += ` font-weight="700"`
			}
			if c.Style.Attrs&uv.AttrFaint != 0 {
				attr += ` opacity=".6"`
			}
			if c.Style.Attrs&uv.AttrItalic != 0 {
				attr += ` font-style="italic"`
			}
			if c.Style.Underline != 0 {
				attr += ` text-decoration="underline"`
			}
			if c.Style.Attrs&uv.AttrStrikethrough != 0 {
				attr += ` text-decoration="line-through"`
			}
			fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" fill="%s"%s>%s</text>`, px, py+13.4, fg, attr, html.EscapeString(c.Content))
		}
	}
	if f.CursorShown {
		x, y := float64(f.CurX)*cellW, float64(f.CurY)*cellH
		cw := cellW
		if f.CursorShape != 0 {
			cw = 2
		}
		fmt.Fprintf(&b, `<path fill="#f4efe4" opacity=".85" d="M%.2f %.2fh%.2fv%.2fh-%.2fz"/>`, x, y, cw, cellH, cw)
	}
	b.WriteString("</svg>")
	return b.String()
}

func colors(c uv.Cell) (fg, bg string) {
	f, g := c.Style.Fg, c.Style.Bg
	if f == nil {
		f = color.White
	}
	if g == nil {
		g = color.Black
	}
	if c.Style.Attrs&uv.AttrReverse != 0 {
		f, g = g, f
	}
	return hexOf(f), hexOf(g)
}

func drawBlock(box func(x, y, w, h float64, c string), r rune, x, y float64, c string) bool {
	hw, hh := cellW/2, cellH/2
	masks := map[rune]int{'▗': 1, '▖': 2, '▄': 3, '▝': 4, '▐': 5, '▞': 6, '▟': 7, '▘': 8, '▚': 9, '▌': 10, '▙': 11, '▀': 12, '▜': 13, '▛': 14, '█': 15}
	if m, ok := masks[r]; ok {
		if m == 15 {
			box(x, y, cellW, cellH, c)
			return true
		}
		for i := range 4 {
			if m&(8>>i) != 0 {
				box(x+float64(i%2)*hw, y+float64(i/2)*hh, hw, hh, c)
			}
		}
		return true
	}
	switch {
	case r >= '▁' && r <= '▇':
		k := float64(r-'▁'+1) / 8
		box(x, y+cellH*(1-k), cellW, cellH*k, c)
	case r >= '▉' && r <= '▏':
		box(x, y, cellW*float64('▏'-r+1)/8, cellH, c)
	case r == '▔':
		box(x, y, cellW, cellH/8, c)
	default:
		return false
	}
	return true
}

func drawLine(b *strings.Builder, r rune, x, y float64, c string) bool {
	mx, my := x+cellW/2, y+cellH/2
	var d string
	switch r {
	case '─':
		d = fmt.Sprintf("M%.2f %.2fh%.2f", x, my, cellW)
	case '│':
		d = fmt.Sprintf("M%.2f %.2fv%.2f", mx, y, cellH)
	case '╭':
		d = fmt.Sprintf("M%.2f %.2fv-%.2fq0 -4 4 -4H%.2f", mx, y+cellH, cellH/2-4, x+cellW+.1)
	case '╮':
		d = fmt.Sprintf("M%.2f %.2fv-%.2fq0 -4 -4 -4H%.2f", mx, y+cellH, cellH/2-4, x-.1)
	case '╰':
		d = fmt.Sprintf("M%.2f %.2fv%.2fq0 4 4 4H%.2f", mx, y, cellH/2-4, x+cellW+.1)
	case '╯':
		d = fmt.Sprintf("M%.2f %.2fv%.2fq0 4 -4 4H%.2f", mx, y, cellH/2-4, x-.1)
	default:
		return false
	}
	fmt.Fprintf(b, `<path fill="none" stroke="%s" stroke-width="1.2" d="%s"/>`, c, d)
	return true
}
