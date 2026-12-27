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

func threeEyes() []Block {
	eye := "#211f1c"
	return []Block{b(eye, 3, 3, 1, 2), {11, 3, 2, 2, Hex(eye)}, b(eye, 8, 3, 1, 2)}
}

func claudeMascot() Art {
	c := "#d97757"
	return Art{
		Blocks: []Block{
			b(c, 2, 1, 8, 5), b(c, 0, 3, 2, 2), b(c, 10, 3, 2, 2),
			b(c, 2, 7, 1, 2), b(c, 5, 7, 2, 2), b(c, 9, 7, 1, 2),
			b("#b85d3f", 2, 6, 8, 1),
		},
		Eyes: threeEyes(),
	}
}

func headerMascot() Art { return claudeMascot() }

func chatgptMascot() Art {
	w, s := "#f3f5f4", "#c4cbc8"
	return Art{
		Blocks: []Block{
			b(w, 3, 1, 6, 1), b(w, 2, 2, 8, 1), b(w, 1, 3, 10, 3),
			b(s, 2, 6, 8, 1), b(s, 3, 7, 6, 1),
			{11, 0, 2, 1, Hex("#3fd0a4")},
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
			b("#f28b82", 3, 6, 1, 1), {11, 6, 2, 1, Hex("#fdd663")}, b("#81c995", 8, 6, 1, 1),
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
	var px [artH][artW]color.Color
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
	for cy := 0; cy < MascotH; cy++ {
		for cx := 0; cx < MascotW; cx++ {
			q := [4]color.Color{px[cy*2][cx*2], px[cy*2][cx*2+1], px[cy*2+1][cx*2], px[cy*2+1][cx*2+1]}
			back, front, mask := split(q)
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

// split picks the two colors of a cell. A cell can only show two, so the
// first two found win; the drawings are made so that this is enough.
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
