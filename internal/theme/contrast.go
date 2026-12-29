package theme

import (
	"image/color"
	"math"
)

// legible is the contrast that text needs on its background, from the Web
// Content Accessibility Guidelines (level AA). Black on white has 21. A border
// needs less, but that of a tile without the keyboard still has to be seen.
const (
	legible = 4.5
	visible = 3
)

// similar is how close two colors can be, by distance, before they look like
// one. The orange and the red of most themes are a little further apart.
const similar = 0.06

// faded is the least color that red, yellow or green needs to still look like
// it. Making a weak one lighter or darker can take that away.
const faded = 0.05

// sameHue is how many degrees apart two agents' colors can be and still pass
// for one, such as a lighter and a darker purple.
const sameHue = 25

var black, white = Hex("#000000"), Hex("#ffffff")

// linear is a color's red, green and blue as amounts of light, 0 to 1.
func linear(c color.Color) [3]float64 {
	r, g, b, _ := c.RGBA()
	var out [3]float64
	for i, v := range [3]uint32{r, g, b} {
		f := float64(v) / 0xffff
		if f <= 0.04045 {
			out[i] = f / 12.92
		} else {
			out[i] = math.Pow((f+0.055)/1.055, 2.4)
		}
	}
	return out
}

// contrast is how well one color can be read on the other, from 1 to 21.
func contrast(a, b color.Color) float64 {
	light := func(c color.Color) float64 {
		l := linear(c)
		return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
	}
	x, y := light(a), light(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// worst is the contrast of c on the background where it is hardest to read.
func worst(c color.Color, on []color.Color) float64 {
	w := math.Inf(1)
	for _, b := range on {
		w = min(w, contrast(c, b))
	}
	return w
}

// clearer is c, made lighter or darker only as far as it takes to have this
// contrast on every one of these backgrounds.
func clearer(c color.Color, least float64, on []color.Color) color.Color {
	const steps = 40
	for i := range steps {
		for _, to := range [2]color.Color{white, black} {
			if m := Mix(c, to, float64(i)/steps); worst(m, on) >= least {
				return m
			}
		}
	}
	return strongest(on)
}

// strongest is black or white, whichever is easier to read on all of these.
func strongest(on []color.Color) color.Color {
	if worst(black, on) > worst(white, on) {
		return black
	}
	return white
}

// oklab is a color as lightness, green to red, and blue to yellow. In it, equal
// steps look equal.
func oklab(c color.Color) [3]float64 {
	v := linear(c)
	l := math.Cbrt(0.4122214708*v[0] + 0.5363325363*v[1] + 0.0514459929*v[2])
	m := math.Cbrt(0.2119034982*v[0] + 0.6806995451*v[1] + 0.1073969566*v[2])
	s := math.Cbrt(0.0883024619*v[0] + 0.2817188376*v[1] + 0.6299787005*v[2])
	return [3]float64{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

// distance is how different two colors look, about 0 to 1.
func distance(a, b color.Color) float64 {
	x, y := oklab(a), oklab(b)
	return math.Hypot(math.Hypot(x[0]-y[0], x[1]-y[1]), x[2]-y[2])
}

// chroma is how far a color is from gray.
func chroma(c color.Color) float64 {
	x := oklab(c)
	return math.Hypot(x[1], x[2])
}

// meaning is c if it is the same sort of color as ours, and else ours. Red,
// yellow and green say what is wrong, what needs care and what is fine, and no
// theme may change that, such as one that has a blue for its red.
func meaning(c, ours color.Color) color.Color {
	if c == nil {
		return ours
	}
	if gray := chroma(c) < 0.04; gray || turn(c, ours) > 40 {
		return ours
	}
	return c
}

// turn is how far apart the hues of two colors are, in degrees.
func turn(a, b color.Color) float64 {
	x, y := oklab(a), oklab(b)
	d := math.Abs(math.Atan2(x[2], x[1])-math.Atan2(y[2], y[1])) * 180 / math.Pi
	return min(d, 360-d)
}

// alike reports whether two agents' colors would pass for one: they are close,
// or they have one hue.
func alike(a, b color.Color) bool {
	return distance(a, b) < similar || chroma(a) >= faded && chroma(b) >= faded && turn(a, b) < sameHue
}

// nearest is the distance from c to the closest of these colors.
func nearest(c color.Color, taken []color.Color) float64 {
	n := math.Inf(1)
	for _, t := range taken {
		n = min(n, distance(c, t))
	}
	return n
}

// closest is the distance between the two of these colors that look most alike.
func closest(all []color.Color) float64 {
	n := math.Inf(1)
	for i, c := range all {
		n = min(n, nearest(c, all[i+1:]))
	}
	return n
}

// apart is want, unless it looks like a color that is taken. Then it is the
// one of the others that looks least like any of those.
func apart(want color.Color, others, taken []color.Color) color.Color {
	if want != nil && nearest(want, taken) >= similar {
		return want
	}
	best := want
	for _, c := range others {
		if best == nil || nearest(c, taken) > nearest(best, taken) {
			best = c
		}
	}
	return best
}
