package main

import (
	"fmt"
	"image/color"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

const (
	svgCellW = 8.4
	svgCellH = 18.0
)

var (
	svgSizeRe = regexp.MustCompile(`width="([0-9.]+)" height="([0-9.]+)"`)
	svgBoxRe  = regexp.MustCompile(`<path shape-rendering="crispEdges" fill="(#[0-9a-fA-F]{6})" d="M([0-9.]+) ([0-9.]+)h([0-9.]+)v([0-9.]+)h-[0-9.]+z"/>`)
)

// TestHandbookPicturesShowCurrentMascot fails when a handbook SVG still shows a
// header mascot that does not match the current code in internal/theme.
func TestHandbookPicturesShowCurrentMascot(t *testing.T) {
	handbook := filepath.Join("..", "..", "docs", "handbook")
	big := currentHeaderGrids(true)
	tiny := currentHeaderGrids(false)
	count := 0
	err := filepath.WalkDir(handbook, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".svg") {
			return err
		}
		count++
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			return nil
		}
		cols, rows, ok := svgDimensions(string(raw))
		if !ok {
			t.Errorf("%s: missing SVG dimensions", path)
			return nil
		}
		rel, _ := filepath.Rel(handbook, path)
		if rows >= 36 && cols >= 60 {
			got := rasterizeSVG(string(raw), 3, 1, theme.MascotW, theme.MascotH)
			if !big[got] {
				t.Errorf("%s: header mascot does not match the current code (update with tools/shot/handbook.sh)", rel)
			}
		} else {
			got := rasterizeSVG(string(raw), 2, 0, 3, 1)
			if !tiny[got] {
				t.Errorf("%s: small header mascot does not match the current code (update with tools/shot/handbook.sh)", rel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("found no SVG pictures under docs/handbook")
	}
}

// TestCurrentMascotMatcher verifies that freshly rendered Aurora headers match
// and an altered pixel fails.
func TestCurrentMascotMatcher(t *testing.T) {
	th := theme.Warm()
	big := currentHeaderGrids(true)
	tiny := currentHeaderGrids(false)

	for _, blink := range []bool{false, true} {
		c := canvas.New(160, 45, th.Text, th.Bg)
		theme.Aurora(th.Panes["claude"].Accent).Draw(c, 3, 1, th.Bg, blink)
		svg := renderCanvasSVG(c, 160, 45)
		if !big[rasterizeSVG(svg, 3, 1, theme.MascotW, theme.MascotH)] {
			t.Fatalf("fresh Aurora SVG (blink=%v) did not match", blink)
		}
		stale := strings.Replace(svg, "#f53b9e", "#b0607c", 1)
		if big[rasterizeSVG(stale, 3, 1, theme.MascotW, theme.MascotH)] {
			t.Fatalf("altered Aurora SVG (blink=%v) unexpectedly matched", blink)
		}
	}

	small := canvas.New(50, 20, th.Text, th.Bg)
	theme.DrawTinyAurora(small, 2, 0, th.Bg, th.Accent)
	if !tiny[rasterizeSVG(renderCanvasSVG(small, 50, 20), 2, 0, 3, 1)] {
		t.Fatal("fresh tiny Aurora SVG did not match")
	}
}

// currentHeaderGrids are the mascots that a picture can have: in the look without a
// mode, and in that of each mode.
func currentHeaderGrids(big bool) map[string]bool {
	want := headerGrids(theme.Warm(), big)
	for _, p := range modes.All() {
		maps.Copy(want, headerGrids(theme.Of(p.Colors, theme.Warm()), big))
	}
	return want
}

func headerGrids(th theme.Theme, big bool) map[string]bool {
	hands := []color.Color{th.Accent}
	for _, p := range th.Panes {
		hands = append(hands, p.Accent)
	}
	want := map[string]bool{}
	for _, h := range hands {
		if big {
			for _, blink := range []bool{false, true} {
				c := canvas.New(theme.MascotW, theme.MascotH, th.Text, th.Bg)
				theme.Aurora(h).Draw(c, 0, 0, th.Bg, blink)
				want[canvasGrid(c, 0, 0, theme.MascotW, theme.MascotH)] = true
			}
		} else {
			c := canvas.New(3, 1, th.Text, th.Bg)
			theme.DrawTinyAurora(c, 0, 0, th.Bg, h)
			want[canvasGrid(c, 0, 0, 3, 1)] = true
		}
	}
	return want
}

func svgDimensions(svg string) (cols, rows int, ok bool) {
	m := svgSizeRe.FindStringSubmatch(svg)
	if m == nil {
		return 0, 0, false
	}
	w, err1 := strconv.ParseFloat(m[1], 64)
	h, err2 := strconv.ParseFloat(m[2], 64)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return int(math.Round(w / svgCellW)), int(math.Round(h / svgCellH)), true
}

func rasterizeSVG(svg string, cellX, cellY, cellCols, cellRows int) string {
	pw, ph := cellCols*2, cellRows*2
	grid := make([]string, pw*ph)
	x0, y0 := float64(cellX)*svgCellW, float64(cellY)*svgCellH
	hw, hh := svgCellW/2, svgCellH/2
	x1, y1 := x0+float64(pw)*hw, y0+float64(ph)*hh
	for _, m := range svgBoxRe.FindAllStringSubmatch(svg, -1) {
		fill := strings.ToLower(m[1])
		x, _ := strconv.ParseFloat(m[2], 64)
		y, _ := strconv.ParseFloat(m[3], 64)
		w, _ := strconv.ParseFloat(m[4], 64)
		h, _ := strconv.ParseFloat(m[5], 64)
		if x >= x1 || y >= y1 || x+w <= x0 || y+h <= y0 {
			continue
		}
		for r := range ph {
			cy := y0 + (float64(r)+0.5)*hh
			if cy < y || cy > y+h {
				continue
			}
			for col := range pw {
				cx := x0 + (float64(col)+0.5)*hw
				if cx >= x && cx <= x+w {
					grid[r*pw+col] = fill
				}
			}
		}
	}
	return strings.Join(grid, ",")
}

var quadrantMask = map[rune]int{
	' ': 0, '▗': 1, '▖': 2, '▄': 3, '▝': 4, '▐': 5, '▞': 6, '▟': 7,
	'▘': 8, '▚': 9, '▌': 10, '▙': 11, '▀': 12, '▜': 13, '▛': 14, '█': 15,
}

func hexColor(c color.Color) string {
	if c == nil {
		return "#000000"
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

func canvasGrid(c *canvas.Canvas, cellX, cellY, cellCols, cellRows int) string {
	pw, ph := cellCols*2, cellRows*2
	grid := make([]string, pw*ph)
	for cy := range cellRows {
		for cx := range cellCols {
			cell := c.At(cellX+cx, cellY+cy)
			bg, fg := "#000000", "#ffffff"
			mask := 0
			if cell != nil {
				bg = hexColor(cell.Style.Bg)
				fg = hexColor(cell.Style.Fg)
				if cell.Content != "" {
					mask = quadrantMask[[]rune(cell.Content)[0]]
				}
			}
			for i := range 4 {
				col := bg
				if mask&(8>>i) != 0 {
					col = fg
				}
				grid[(cy*2+i/2)*pw+(cx*2+i%2)] = col
			}
		}
	}
	return strings.Join(grid, ",")
}

func renderCanvasSVG(c *canvas.Canvas, cols, rows int) string {
	w, h := float64(cols)*svgCellW, float64(rows)*svgCellH
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.1f" height="%.1f">`, w, h)
	box := func(x, y, bw, bh float64, fill string) {
		fmt.Fprintf(&b, `<path shape-rendering="crispEdges" fill="%s" d="M%.2f %.2fh%.2fv%.2fh-%.2fz"/>`, fill, x, y, bw, bh, bw)
	}
	for y := range rows {
		for x := range cols {
			cell := c.At(x, y)
			if cell == nil {
				continue
			}
			px, py := float64(x)*svgCellW, float64(y)*svgCellH
			box(px, py, svgCellW, svgCellH, hexColor(cell.Style.Bg))
			if cell.Content == "" {
				continue
			}
			mask := quadrantMask[[]rune(cell.Content)[0]]
			fg := hexColor(cell.Style.Fg)
			for i := range 4 {
				if mask&(8>>i) != 0 {
					box(px+float64(i%2)*svgCellW/2, py+float64(i/2)*svgCellH/2, svgCellW/2, svgCellH/2, fg)
				}
			}
		}
	}
	b.WriteString("</svg>")
	return b.String()
}
