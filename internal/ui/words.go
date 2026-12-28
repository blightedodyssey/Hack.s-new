package ui

import (
	"fmt"
	"strings"
	"time"
)

// What an agent is doing while it works, for fun: a walk along a border.
var words = []string{
	"Walking the fence", "Reading the signposts", "Folding the map", "Crossing the bridge", "Stacking stones",
	"Lighting a lantern", "Opening the gate", "Marking the trail", "Following the river", "Counting steps",
	"Painting a stripe", "Climbing the stile", "Packing a lunch", "Tying a bootlace", "Skirting the meadow",
	"Looking over the hill", "Checking the compass", "Ringing the gate bell", "Sharpening a pencil", "Drawing the line",
}

// spin turns like a border that is being drawn.
var spin = []string{"┤", "┘", "┴", "└", "├", "┌", "┬", "┐"}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

// and joins names the way a sentence does.
func and(names []string) string {
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return strings.Join(names, "")
}

func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "Up late"
	case h < 12:
		return "Good morning"
	case h < 18:
		return "Good afternoon"
	default:
		return "Good evening"
	}
}

// took is a duration in the shortest form that says enough.
func took(d time.Duration) string {
	s := int(d.Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm %02ds", s/60, s%60)
	default:
		return fmt.Sprintf("%dh %02dm", s/3600, s/60%60)
	}
}
