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

func b(c string, x, y, w, h int) Block { return Block{x * 2, y, w * 2, h, Hex(c)} }

// borderPost is a striped post on a dashed line. It is Border-line's own
// character, so it must not look like the mascot or logo of one of the tools.
func borderPost() Art {
	cream, berry, line, eye := Hex("#f1e7d6"), Hex("#b0607c"), Hex("#b3aa9b"), Hex("#211f1c")
	return Art{
		Blocks: []Block{
			{8, 0, 8, 1, berry}, {6, 1, 12, 1, berry}, {6, 2, 12, 3, cream},
			{6, 5, 12, 1, berry}, {6, 6, 12, 1, cream}, {6, 7, 12, 1, berry},
			{0, 8, 3, 1, line}, {5, 8, 14, 1, line}, {21, 8, 3, 1, line},
		},
		Eyes: []Block{{8, 2, 2, 2, eye}, {14, 2, 2, 2, eye}},
	}
}

// BorderPostSmall is the same post on its line in three cells, for a window
// without room for it.
const BorderPostSmall = "▁▇▁"

// clayPot is a flowerpot with a sprout, in a cream glaze. It stands for Claude
// Code, and must not look like that tool's own mascot or logo.
func clayPot() Art {
	clay, rim, foot := Hex("#dcc6a4"), Hex("#efe2cb"), Hex("#b3966f")
	leaf, shade, eye := Hex("#9dbb74"), Hex("#7d9a58"), Hex("#211f1c")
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
	w, s := "#f3f5f4", "#c4cbc8"
	return Art{
		Blocks: []Block{
			b(w, 3, 1, 6, 1), b(w, 2, 2, 8, 1), b(w, 1, 3, 10, 3),
			b(s, 2, 6, 8, 1), b(s, 3, 7, 6, 1),
			b("#3fd0a4", 5, 0, 2, 1),
		},
		Eyes: []Block{b("#141515", 4, 3, 1, 2), b("#141515", 7, 3, 1, 2)},
	}
}

func antigravityMascot() Art {
	c := "#8ab4f8"
	return Art{
		Blocks: []Block{
			b(c, 5, 0, 2, 1), b(c, 4, 1, 4, 2), b(c, 3, 3, 6, 2),
			b("#b79cf5", 2, 5, 8, 1), b("#6d5fb0", 2, 6, 8, 1),
			b("#f28b82", 3, 6, 1, 1), b("#fdd663", 5, 6, 2, 1), b("#81c995", 8, 6, 1, 1),
			b("#3c4670", 3, 8, 6, 1),
		},
		Eyes: []Block{b("#171b30", 4, 3, 1, 1), b("#171b30", 7, 3, 1, 1)},
	}
}

// quadrants maps which of the four corners are filled (top left 8, top right
// 4, bottom left 2, bottom right 1) to a character.
var quadrants = [16]string{" ", "▗", "▖", "▄", "▝", "▐", "▞", "▟", "▘", "▚", "▌", "▙", "▀", "▜", "▛", "█"}

// Draw paints the mascot at x, y. bg is the color behind it.
func (a Art) Draw(c *canvas.Canvas, x, y int, bg color.Color, blink bool) {
	px := a.pixels(blink)
	for cy := 0; cy < MascotH; cy++ {
		for cx := 0; cx < MascotW; cx++ {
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
