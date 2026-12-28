package ui

import (
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
)

func overlap(a, b canvas.Rect) bool {
	return a.W > 0 && a.H > 0 && b.W > 0 && b.H > 0 && a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// Every size of window: all parts lie inside it and never cover each other.
func TestLayoutEverySize(t *testing.T) {
	shares := [][]float64{{1, 1, 1, 1, 1, 1}, {3, 0.4, 0.4, 1, 3, 0.4}, {0.4, 3, 1, 0.4, 0.4, 3}}
	for w := 1; w <= 260; w += 3 {
		for h := 1; h <= 90; h++ {
			for n := 1; n <= 6; n++ {
				for _, zoom := range []bool{false, true} {
					share := shares[(w+h)%3]
					focus := (w + h) % n
					// The prompt takes a quarter of the window at most, and a
					// row more with a hand-over attached.
					l := arrange(w, h, n, focus, zoom, 1+w%(h/4+1), share)
					if l.small {
						if w >= minW && h >= minH {
							t.Fatalf("%dx%d counts as too small", w, h)
						}
						continue
					}
					apart(t, l, w, h)
					for i, p := range l.panes {
						hidden := p.W == 0
						if hidden != (l.how == single && i != focus) {
							t.Fatalf("%dx%d: tile %d of %d is hidden: %v", w, h, i, n, hidden)
						}
						if hidden {
							continue
						}
						title, intro, body, foot := inside(p, i%2 == 0)
						for _, q := range []canvas.Rect{title, intro, body, foot} {
							if q.W < 0 || q.H < 0 || (q.W > 0 && q.H > 0 && (q.X < p.X || q.Y < p.Y || q.X+q.W > p.X+p.W || q.Y+q.H > p.Y+p.H)) {
								t.Fatalf("%dx%d: %+v is outside its tile %+v", w, h, q, p)
							}
						}
						if body.W < 1 || body.H < 1 {
							t.Fatalf("%dx%d, %d tiles, zoom %v: the tile %+v has no room for its content", w, h, n, zoom, p)
						}
					}
				}
			}
		}
	}
}

// apart checks that the parts of the window are in it, and next to each other.
func apart(t *testing.T, l layout, w, h int) {
	t.Helper()
	parts := append([]canvas.Rect{l.header, l.prompt, l.hint, l.strip}, l.panes...)
	for i, a := range parts {
		if a.X < 0 || a.Y < 0 || a.X+a.W > w || a.Y+a.H > h || a.W < 0 || a.H < 0 {
			t.Fatalf("%dx%d, %d tiles: %+v is outside", w, h, len(l.panes), a)
		}
		for _, b := range parts[i+1:] {
			if overlap(a, b) {
				t.Fatalf("%dx%d, %d tiles: %+v covers %+v", w, h, len(l.panes), a, b)
			}
		}
	}
}

// With an orchestrator in the centre, every tile is large enough to use, or
// the window goes back to one at a time.
func TestCircleEverySize(t *testing.T) {
	shares := [][]float64{{1, 1, 1, 1, 1}, {3, 0.4, 0.4, 1, 0.4}, {0.4, 3, 1, 0.4, 3}}
	fit := 0
	for w := 1; w <= 260; w += 3 {
		for h := 1; h <= 90; h++ {
			for n := 1; n <= 6; n++ {
				for focus := range n {
					l, ok := around(w, h, n, focus, 1+w%(h/4+1), append(shares[(w+h)%3], 1))
					if !ok {
						if w >= 200 && h >= 50 && n > 1 && n < 6 {
							t.Fatalf("%dx%d has no room for %d tiles", w, h, n)
						}
						continue
					}
					fit++
					apart(t, l, w, h)
					sum := 0
					for i, p := range l.panes {
						if p.W < minCol || p.H < minRow {
							t.Fatalf("%dx%d: tile %d of %d is only %+v", w, h, i, n, p)
						}
						sum += (p.W + 1) * p.H
					}
					if all := (w - 1) * (l.prompt.Y - 1); sum != all {
						t.Fatalf("%dx%d, %d tiles: %d cells of %d are used", w, h, n, sum, all)
					}
				}
			}
		}
	}
	if fit == 0 {
		t.Error("it never fits")
	}
}

// On a 13 inch laptop: three columns full screen, and rows
// in a half-width window.
func TestLayoutOnTheLaptop(t *testing.T) {
	even := []float64{1, 1, 1}
	if l := arrange(200, 50, 3, 0, false, 1, even); l.how != columns || l.panes[0].W < 60 {
		t.Errorf("full screen: %+v", l)
	}
	if l := arrange(98, 50, 3, 0, false, 1, even); l.how != rows {
		t.Errorf("half width: %+v", l)
	}
	if l := arrange(80, 24, 3, 1, false, 1, even); l.how != single || l.panes[1].W == 0 || l.strip.W == 0 {
		t.Errorf("small window: %+v", l)
	}
	// Five tiles are three above two, and each row shares its own width.
	l := arrange(166, 50, 5, 0, false, 1, []float64{1, 1, 1, 3, 1})
	if p := l.panes; l.how != grid || p[0].Y != p[2].Y || p[3].Y != p[4].Y || p[3].Y <= p[0].Y || p[3].X != p[0].X || p[0].W < 50 || p[3].W < 2*p[4].W {
		t.Errorf("five tiles: %+v", l)
	}
	if l := arrange(166, 50, 4, 0, false, 1, []float64{1, 1, 1, 1}); l.how != columns {
		t.Errorf("four tiles: %+v", l)
	}
}

func TestBindings(t *testing.T) {
	if k, err := bindings(config.Config{}); err != nil || k["z"] != "zoom" {
		t.Fatal(k, err)
	}
	for _, c := range []map[string]string{
		{"zoom": "a"}, {"zoom": "3"}, {"zooom": "x"}, {"zoom": "ff"}, {"zoom": "ctl+x"}, {"zoom": "ctrl+"}, {"zoom": "ctrl+ctrl+x"},
	} {
		if _, err := bindings(config.Config{Keys: c}); err == nil {
			t.Errorf("%v was taken", c)
		}
	}
	if _, err := New(Options{Config: config.Config{Leader: "Ctrl+G", Keys: map[string]string{"zoom": "ctrl+g"}}}); err == nil || !strings.Contains(err.Error(), "ctrl+g for zoom, but that is the leader key") {
		t.Errorf("zoom would never work: %v", err)
	}
	k, err := bindings(config.Config{Keys: map[string]string{"zoom": "F5", "keep": "Shift+Ctrl+X", "mode": "+", "help": "é"}})
	if err != nil || k["f5"] != "zoom" || k["ctrl+shift+x"] != "keep" || k["+"] != "mode" || k["é"] != "help" {
		t.Error(k, err)
	}
}

func TestLeader(t *testing.T) {
	for name, want := range map[string]string{
		"ctrl+]": "ctrl+]", "Ctrl+]": "ctrl+]", " CTRL+G ": "ctrl+g", "alt+space": "alt+space", "Shift+Ctrl+a": "ctrl+shift+a", "f12": "f12", "ctrl++": "ctrl++",
	} {
		if got, err := leaderKey(name); err != nil || got != want {
			t.Errorf("%q is %q, %v", name, got, err)
		}
	}
	for _, name := range []string{"", "a", "f", "shift+a", "ctl+x", "ctrl+", "ctrl", "ctrl+c", "Ctrl+C", "ctrl+xy", "tab", "ctrl+ ", "+"} {
		if got, err := leaderKey(name); err == nil {
			t.Errorf("%q was taken as %q", name, got)
		}
	}
}
