// Package answer decides what a typed answer means, and whether it counts.
//
// It is apart from the window on purpose. Whoever draws an approval only
// reports which rows of it were on the screen. Everything that keeps a person
// from approving something by accident, or unread, is in here and tested alone.
package answer

import (
	"strconv"
	"strings"
	"time"
)

// Answer is what the person said to an approval.
type Answer int

const (
	None    Answer = iota // not an answer, but a message or part of one
	No                    //
	Yes                   //
	Session               // yes, and don't ask again for this in this session
)

// Read returns the answer that text is. Only the whole text counts, so a
// sentence is never an answer because of the letter it begins with.
func Read(text string) Answer {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "y", "yes":
		return Yes
	case "n", "no":
		return No
	case "s":
		return Session
	}
	return None
}

// Pick returns the choices text names by their numbers, counted from 0, or
// nothing when it is an answer in words. With many, several numbers may follow
// each other, with spaces or commas between them or, up to nine choices,
// without.
func Pick(text string, choices int, many bool) []int {
	parts := strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == ',' || r == '\n' || r == '\t' })
	if many && choices <= 9 {
		parts = strings.Split(strings.Join(parts, ""), "")
	}
	if len(parts) == 0 || (!many && len(parts) > 1) {
		return nil
	}
	named := make([]bool, choices)
	for _, s := range parts {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > choices || s[0] == '+' || s[0] == '0' {
			return nil
		}
		named[n-1] = true
	}
	var out []int
	for i, yes := range named {
		if yes {
			out = append(out, i)
		}
	}
	return out
}

// Pause is how long a question must have been in front of the person before
// they begin to answer it. Without it, the end of a sentence they were typing
// could answer a question they have not seen.
const Pause = 600 * time.Millisecond

// Refusal is why an answer does not count.
type Refusal int

const (
	Fine   Refusal = iota // it counts
	Early                 // they began to type before they can have read the question
	Unread                // what it says yes to, or takes, was never all on the screen
)

// Gate watches one question and lets an answer through, or not.
type Gate struct {
	since  time.Time // in front of the person since then; zero while it is not
	warned time.Time // the last answer that came too early

	width, rows int
	upTo        int // all rows above this one were on the screen
}

// Shown reports that the question is in front of the person now, laid out in
// rows of width cells, of which the rows from up to, but not including, to are
// on the screen. Call it every time it is drawn.
func (g *Gate) Shown(now time.Time, width, rows, from, to int) {
	switch {
	case rows > 0 && to <= from:
		g.since = time.Time{} // there is only its title, or not even that
		return
	case g.since.IsZero():
		g.since = now
	}
	if width != g.width || rows != g.rows {
		// These are other rows, so nobody can say which of them were read.
		g.width, g.rows, g.upTo = width, rows, 0
	}
	if from <= g.upTo {
		g.upTo = max(g.upTo, to)
	}
}

// Away reports that the question is not in front of the person, for example
// because another tile has the keyboard. When it comes back, the pause begins
// again.
func (g *Gate) Away() { g.since, g.warned = time.Time{}, time.Time{} }

// Seen reports whether every row was on the screen.
func (g *Gate) Seen() bool { return g.rows > 0 && g.upTo >= g.rows }

// SeenTo reports whether the first rows were on the screen, as many as that.
func (g *Gate) SeenTo(rows int) bool { return g.upTo >= rows }

// Unseen is how many rows were not on the screen yet.
func (g *Gate) Unseen() int { return max(0, g.rows-g.upTo) }

// Early reports whether an answer that was begun at that time is from before the
// person can have read the question. It stays so, however often they press Enter:
// an answer that counts is typed anew.
func (g *Gate) Early(begun time.Time) bool {
	return g.since.IsZero() || begun.Sub(g.since) < Pause
}

// Enter is called when the person presses Enter on an answer they began to
// type at begun, and says whether it counts. A no does no harm, so an early one
// counts when they press Enter again after a pause.
func (g *Gate) Enter(now, begun time.Time, x Answer) Refusal {
	if g.Early(begun) {
		if x == No && !g.warned.IsZero() && now.Sub(g.warned) >= Pause {
			return Fine
		}
		g.warned = now
		return Early
	}
	if (x == Yes || x == Session) && !g.Seen() {
		return Unread
	}
	return Fine
}

// Choose is Enter for options that are taken by their numbers. rows is how
// many rows, counted from the first, have to be seen to know them all.
func (g *Gate) Choose(begun time.Time, rows int) Refusal {
	if g.Early(begun) {
		return Early
	}
	if !g.SeenTo(rows) {
		return Unread
	}
	return Fine
}

// Words is Enter for an answer in the person's own words, which they last
// changed at edited. Words from before the question can be long, so they count
// as well when the person was told, and changed them a pause or more after that.
func (g *Gate) Words(now, begun, edited time.Time, rows int) Refusal {
	if g.Early(begun) && (g.warned.IsZero() || edited.Sub(g.warned) < Pause) {
		g.warned = now
		return Early
	}
	if !g.SeenTo(rows) {
		return Unread
	}
	return Fine
}
