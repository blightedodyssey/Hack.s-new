package theme

import (
	"fmt"
	"image/color"
	"strings"
)

// Of is the look of a mode, from the colors that its pack has for each role. It
// is checked like a theme of Omarchy's, so everything can be read. What warns or
// went wrong keeps the colors that the person knows from mine, their own theme:
// no mode decides how loud a warning is.
func Of(roles map[string]color.RGBA, mine Theme) Theme {
	var text strings.Builder
	set := func(name string, c color.Color) {
		r, g, b, _ := c.RGBA()
		fmt.Fprintf(&text, "%s = \"#%02x%02x%02x\"\n", name, r>>8, g>>8, b>>8)
	}
	set("red", mine.Bad)
	set("yellow", mine.Warn)
	for _, x := range [][2]string{
		{"background", "screen"}, {"foreground", "text"}, {"accent", "accent"}, {"green", "good"},
		{"magenta", "skinA"}, {"bright_magenta", "skinB"}, {"blue", "skinC"}, {"cyan", "accent"}, {"bright_green", "skinD"}, {"orange", "skinE"}, {"bright_cyan", "skinF"},
	} {
		if c, ok := roles[x[1]]; ok {
			set(x[0], c)
		}
	}
	t, ok := omarchy(text.String())
	if !ok {
		return mine
	}
	return t
}
