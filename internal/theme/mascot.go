package theme

import (
	"image/color"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/blightedodyssey/hack.s/internal/canvas"
)

// Art is a small pixel drawing, 12 wide and 9 high. X positions are in half
// pixels so an eye can sit between two columns.
type Art struct {
	Blocks []Block
	// Eyes are drawn last and disappear when the mascot blinks.
	Eyes []Block
}

// Block is a filled box of pixels, in half pixels across and whole ones down.
type Block struct {
	X, Y, W, H int
	C          color.Color
}

const (
	artW = 24 // half pixels
	artH = 10 // 9 pixels, plus an empty one to fill the last row
	// MascotW and MascotH are the size of a mascot in cells.
	MascotW = artW / 2
	MascotH = artH / 2
)

func b(c color.Color, x, y, w, h int) Block { return Block{x * 2, y, w * 2, h, c} }

// Aurora keeps her two colours. Only the hands and sparks follow the agent.
func Aurora(h color.Color) Art {
	a, A := Hex("#f53b9e"), Hex("#e82f92")
	b, B := Hex("#0997ac"), Hex("#128b9e")
	w, k := Hex("#ffffff"), Hex("#1a1626")
	return Art{
		Blocks: []Block{
			{12, 0, 1, 1, a}, {10, 1, 5, 1, a},
			{8, 2, 8, 1, a}, {16, 2, 2, 1, A},
			{6, 3, 8, 1, a}, {14, 3, 4, 1, b},
			{4, 4, 7, 1, a}, {11, 4, 7, 1, b}, {18, 4, 2, 2, B},
			{4, 5, 9, 1, a}, {13, 5, 5, 1, b},
			{5, 6, 8, 1, a}, {13, 6, 5, 1, b}, {18, 6, 1, 1, B},
			{7, 7, 3, 1, a}, {10, 7, 6, 1, b}, {16, 7, 2, 1, B},
			{10, 8, 4, 1, b}, {14, 8, 1, 1, B}, {12, 9, 1, 1, b},
			{1, 4, 2, 2, h}, {21, 4, 2, 2, h},
			{3, 2, 1, 1, h}, {19, 1, 1, 1, h}, {2, 7, 1, 1, h}, {21, 7, 1, 1, h},
		},
		Eyes: []Block{{8, 4, 1, 2, w}, {9, 4, 1, 2, k}, {14, 4, 1, 2, w}, {15, 4, 1, 2, k}},
	}
}

// tinyAurora fits two floating hands and a split body in three cells.
func tinyAurora(h color.Color) Art {
	return Art{Blocks: []Block{
		{0, 1, 1, 1, h}, {2, 0, 1, 2, Hex("#f53b9e")}, {3, 0, 1, 2, Hex("#0997ac")}, {5, 1, 1, 1, h},
	}}
}

func DrawTinyAurora(c *canvas.Canvas, x, y int, bg, h color.Color) {
	tinyAurora(h).draw(c, x, y, bg, false, 3, 1)
}

// clayPot is a flowerpot with a sprout, in a cream glaze. It stands for Claude
// Code, and must not look like that tool's own mascot or logo.
func clayPot() Art {
	return pot(Hex("#dcc6a4"), Hex("#efe2cb"), Hex("#b3966f"), Hex("#9dbb74"), Hex("#7d9a58"), Hex("#211f1c"))
}

func potIn(p Pane) Art {
	leaf := p.ANSI[2]
	return pot(p.Accent, Mix(p.Accent, p.Text, 0.3), Mix(p.Accent, p.Bg, 0.25), leaf, Mix(leaf, p.Bg, 0.25), p.Bg)
}

func pot(clay, rim, foot, leaf, shade, eye color.Color) Art {
	return Art{
		Blocks: []Block{
			{6, 0, 4, 1, leaf}, {5, 1, 6, 1, leaf}, {7, 2, 5, 1, leaf}, {11, 3, 1, 1, leaf},
			{15, 0, 3, 1, shade}, {13, 1, 6, 1, shade}, {12, 2, 5, 1, shade}, {12, 3, 1, 1, shade},
			{2, 4, 20, 1, rim}, {4, 5, 16, 3, clay}, {5, 8, 14, 1, foot},
		},
		Eyes: []Block{{8, 6, 2, 2, eye}, {14, 6, 2, 2, eye}},
	}
}

func codexMascot() Art {
	return codex(Hex("#f3f5f4"), Hex("#c4cbc8"), Hex("#3fd0a4"), Hex("#141515"))
}

func codexIn(p Pane) Art { return codex(p.Text, Mix(p.Text, p.Bg, 0.2), p.Accent, p.Bg) }

func codex(body, shade, light, eye color.Color) Art {
	return Art{
		Blocks: []Block{
			b(body, 3, 1, 6, 1), b(body, 2, 2, 8, 1), b(body, 1, 3, 10, 3),
			b(shade, 2, 6, 8, 1), b(shade, 3, 7, 6, 1),
			b(light, 5, 0, 2, 1),
		},
		Eyes: []Block{b(eye, 4, 3, 1, 2), b(eye, 7, 3, 1, 2)},
	}
}

func antigravityMascot() Art {
	return antigravity(Hex("#8ab4f8"), Hex("#b79cf5"), Hex("#6d5fb0"), Hex("#f28b82"), Hex("#fdd663"), Hex("#81c995"), Hex("#3c4670"), Hex("#171b30"))
}

func antigravityIn(p Pane) Art {
	wing := p.ANSI[5]
	return antigravity(p.Accent, wing, Mix(wing, p.Bg, 0.45), p.ANSI[1], p.ANSI[3], p.ANSI[2], p.Edge, p.Bg)
}

func antigravity(body, wing, under, red, yellow, green, shadow, eye color.Color) Art {
	return Art{
		Blocks: []Block{
			b(body, 5, 0, 2, 1), b(body, 4, 1, 4, 2), b(body, 3, 3, 6, 2),
			b(wing, 2, 5, 8, 1), b(under, 2, 6, 8, 1),
			b(red, 3, 6, 1, 1), b(yellow, 5, 6, 2, 1), b(green, 8, 6, 1, 1),
			b(shadow, 3, 8, 6, 1),
		},
		Eyes: []Block{b(eye, 4, 3, 1, 1), b(eye, 7, 3, 1, 1)},
	}
}

// opencodeMascot is a small screen that looks at you.
func opencodeMascot() Art {
	return screen(Hex("#4c6a72"), Hex("#0e1719"), Hex("#33494f"), Hex("#74cfe0"))
}

func opencodeIn(p Pane) Art {
	return screen(Mix(p.Accent, p.Bg, 0.35), p.Bg, Mix(p.Accent, p.Bg, 0.6), p.Accent)
}

func screen(frame, glass, foot, eye color.Color) Art {
	return Art{
		Blocks: []Block{
			b(frame, 1, 0, 10, 8), b(glass, 2, 1, 8, 6), b(foot, 4, 8, 4, 1),
		},
		Eyes: []Block{b(eye, 4, 3, 1, 2), b(eye, 7, 3, 1, 2)},
	}
}

// piMascot is the letter with a face.
func piMascot() Art {
	return letter(Hex("#c3a3f0"), Hex("#8f73bd"), Hex("#1c1826"))
}

func piIn(p Pane) Art { return letter(p.Accent, Mix(p.Accent, p.Bg, 0.35), p.Bg) }

func letter(body, legs, eye color.Color) Art {
	return Art{
		Blocks: []Block{
			b(body, 1, 1, 10, 4), b(body, 0, 2, 1, 2),
			b(legs, 3, 5, 2, 4), b(legs, 7, 5, 2, 4), b(legs, 9, 8, 1, 1),
		},
		Eyes: []Block{b(eye, 4, 2, 1, 2), b(eye, 7, 2, 1, 2)},
	}
}

// hermesMascot is a round messenger with a wing on each side.
func hermesMascot() Art {
	return messenger(Hex("#e8a0b4"), Hex("#b5738a"), Hex("#f7ecef"), Hex("#251a1e"))
}

func hermesIn(p Pane) Art { return messenger(p.Accent, Mix(p.Accent, p.Bg, 0.35), p.Text, p.Bg) }

func messenger(body, shade, wing, eye color.Color) Art {
	return Art{
		Blocks: []Block{
			b(wing, 0, 1, 2, 1), b(wing, 0, 2, 3, 1), b(wing, 1, 3, 2, 1),
			b(wing, 10, 1, 2, 1), b(wing, 9, 2, 3, 1), b(wing, 9, 3, 2, 1),
			b(body, 4, 1, 4, 1), b(body, 3, 2, 6, 5), b(shade, 4, 7, 4, 1),
		},
		Eyes: []Block{b(eye, 4, 3, 1, 2), b(eye, 7, 3, 1, 2)},
	}
}

// quadrants maps which of the four corners are filled (top left 8, top right
// 4, bottom left 2, bottom right 1) to a character.
var quadrants = [16]string{" ", "▗", "▖", "▄", "▝", "▐", "▞", "▟", "▘", "▚", "▌", "▙", "▀", "▜", "▛", "█"}

// Draw paints the mascot at x, y. bg is the color behind it.
func (a Art) Draw(c *canvas.Canvas, x, y int, bg color.Color, blink bool) {
	a.draw(c, x, y, bg, blink, MascotW, MascotH)
}

func (a Art) draw(c *canvas.Canvas, x, y int, bg color.Color, blink bool, width, height int) {
	px := a.pixels(blink)
	for cy := 0; cy < height; cy++ {
		for cx := 0; cx < width; cx++ {
			back, front, mask := split(px.cell(cx, cy))
			if back == nil {
				back = bg
			}
			if front == nil {
				front = bg
			}
			cell := uv.Cell{Content: quadrants[mask], Width: 1, Style: uv.Style{Fg: front, Bg: back}}
			c.Set(x+cx, y+cy, &cell)
		}
	}
}

type pixels [artH][artW]color.Color

// cell returns the four corners of a cell.
func (px *pixels) cell(x, y int) [4]color.Color {
	return [4]color.Color{px[y*2][x*2], px[y*2][x*2+1], px[y*2+1][x*2], px[y*2+1][x*2+1]}
}

func (a Art) pixels(blink bool) *pixels {
	var px pixels
	paint := func(bs []Block) {
		for _, b := range bs {
			for j := b.Y; j < b.Y+b.H && j < artH; j++ {
				for i := b.X; i < b.X+b.W && i < artW; i++ {
					px[j][i] = b.C
				}
			}
		}
	}
	paint(a.Blocks)
	if !blink {
		paint(a.Eyes)
	}
	return &px
}

// split picks the two colors of a cell. A cell can only show two, so the
// first two found win; a test checks that the drawings need no more.
func split(q [4]color.Color) (back, front color.Color, mask int) {
	back = q[0]
	found := false
	for i, p := range q {
		if p == back {
			continue
		}
		if !found {
			front, found = p, true
		}
		mask |= 8 >> i
	}
	if !found {
		return back, back, 0
	}
	return back, front, mask
}
