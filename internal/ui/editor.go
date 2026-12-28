package ui

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/rivo/uniseg"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// editor is the prompt: several lines, a cursor and a history. The text is
// kept as it was written, because that is what the agent gets, and only made
// safe when it is drawn. It is split into the characters a person sees, so the
// cursor never lands inside one.
type editor struct {
	text    []string // one visible character each
	cur     int
	history []string
	at      int // place in history; len(history) is the new prompt
	draft   string
	secret  bool
	laid    *laidText // the last result of Rows, until the text changes
}

// laidText is a text laid out for one width and one place of the cursor.
type laidText struct {
	w, cur int
	secret bool
	text   []string
	cx, cy int
}

func (e *editor) String() string { return strings.Join(e.text, "") }
func (e *editor) Empty() bool    { return len(e.text) == 0 }

func chars(s string) []string {
	var out []string
	state := -1
	for s != "" {
		var g string
		g, s, _, state = uniseg.FirstGraphemeClusterInString(s, state)
		out = append(out, g)
	}
	return out
}

func (e *editor) Set(s string) {
	e.text, e.laid = chars(s), nil
	e.cur = len(e.text)
}

func (e *editor) Clear() { e.Set(""); e.at = len(e.history); e.draft = "" }

// Insert adds typed or pasted text at the cursor.
func (e *editor) Insert(s string) { e.replace(e.cur, e.cur, textsafe.Input(s)) }

// replace puts s in the place of the characters from a to b, and the cursor
// behind it. It can become one with the character before it, such as an accent
// that is typed after its letter, and change where those after it begin.
func (e *editor) replace(a, b int, s string) {
	from := max(0, a-1)
	s = strings.Join(e.text[from:a], "") + s
	e.text = append(e.text[:from:from], chars(s+strings.Join(e.text[b:], ""))...)
	e.cur, e.laid = from, nil
	for n := 0; n < len(s); e.cur++ {
		n += len(e.text[e.cur])
	}
}

// Remember adds a sent prompt to the history.
func (e *editor) Remember(s string) {
	if s != "" && (len(e.history) == 0 || e.history[len(e.history)-1] != s) {
		e.history = append(e.history, s)
	}
	e.at = len(e.history)
}

func (e *editor) lineStart() int {
	i := e.cur
	for i > 0 && e.text[i-1] != "\n" {
		i--
	}
	return i
}

func (e *editor) lineEnd() int {
	i := e.cur
	for i < len(e.text) && e.text[i] != "\n" {
		i++
	}
	return i
}

func space(g string) bool { return strings.TrimFunc(g, unicode.IsSpace) == "" }

func (e *editor) wordLeft() int {
	i := e.cur
	for i > 0 && space(e.text[i-1]) {
		i--
	}
	for i > 0 && !space(e.text[i-1]) {
		i--
	}
	return i
}

func (e *editor) wordRight() int {
	i := e.cur
	for i < len(e.text) && space(e.text[i]) {
		i++
	}
	for i < len(e.text) && !space(e.text[i]) {
		i++
	}
	return i
}

// Key handles a key press and reports whether it used it.
func (e *editor) Key(k tea.KeyPressMsg) bool {
	switch keyName(k) {
	case "left", "ctrl+b":
		e.cur = max(0, e.cur-1)
	case "right", "ctrl+f":
		e.cur = min(len(e.text), e.cur+1)
	case "ctrl+left", "alt+left", "alt+b":
		e.cur = e.wordLeft()
	case "ctrl+right", "alt+right", "alt+f":
		e.cur = e.wordRight()
	case "home", "ctrl+a":
		e.cur = e.lineStart()
	case "end", "ctrl+e":
		e.cur = e.lineEnd()
	case "backspace", "ctrl+h", "shift+backspace":
		if e.cur > 0 {
			e.replace(e.cur-1, e.cur, "")
		}
	case "delete", "ctrl+d":
		if e.cur < len(e.text) {
			e.replace(e.cur, e.cur+1, "")
		}
	case "ctrl+w", "alt+backspace", "ctrl+backspace":
		e.replace(e.wordLeft(), e.cur, "")
	case "ctrl+u":
		e.replace(e.lineStart(), e.cur, "")
	case "ctrl+k":
		c := e.cur
		e.replace(c, e.lineEnd(), "")
	case "shift+enter", "alt+enter", "ctrl+j", "ctrl+enter":
		e.Insert("\n")
	case "up", "ctrl+p":
		return e.vertical(-1)
	case "down", "ctrl+n":
		return e.vertical(1)
	default:
		if k.Text == "" || k.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModMeta|tea.ModSuper) != 0 {
			return false
		}
		e.Insert(k.Text)
	}
	return true
}

// vertical moves a line up or down, and through the history at the edges.
func (e *editor) vertical(d int) bool {
	start := e.lineStart()
	col := e.cur - start
	if d < 0 && start > 0 {
		e.cur = start - 1
		s := e.lineStart()
		e.cur = min(s+col, e.cur)
		return true
	}
	if end := e.lineEnd(); d > 0 && end < len(e.text) {
		e.cur = end + 1
		e.cur = min(e.cur+col, e.lineEnd())
		return true
	}
	next := e.at + d
	if next < 0 || next > len(e.history) {
		return false
	}
	if e.at == len(e.history) {
		e.draft = e.String()
	}
	e.at = next
	if next == len(e.history) {
		e.Set(e.draft)
	} else {
		e.Set(e.history[next])
	}
	return true
}

// Rows lays the text out in rows of w cells and gives the cursor's place. It is
// called several times for each key and for every picture of the spinner, and a
// long paste takes a while.
func (e *editor) Rows(w int) (text []string, cx, cy int) {
	if l := e.laid; l == nil || l.w != w || l.cur != e.cur || l.secret != e.secret {
		e.laid = &laidText{w: w, cur: e.cur, secret: e.secret}
		e.laid.text, e.laid.cx, e.laid.cy = e.layOut(max(2, w))
	}
	return e.laid.text, e.laid.cx, e.laid.cy
}

func (e *editor) layOut(w int) (rows []string, cx, cy int) {
	row, used := "", 0
	next := func() {
		rows = append(rows, row)
		row, used = "", 0
	}
	for i := 0; i <= len(e.text); i++ {
		g := ""
		if i < len(e.text) {
			g = textsafe.Typed(e.text[i])
			if e.secret && g != "\n" {
				g = "•"
			}
		}
		if g != "\n" && used > 0 && used+max(1, canvas.Width(g)) > w {
			next()
		}
		if i == e.cur {
			cx, cy = used, len(rows)
		}
		if g == "\n" {
			next()
			continue
		}
		for _, r := range g { // one that is written out can be wider than a row
			rw := canvas.Width(string(r))
			if used+rw > w {
				next()
			}
			row += string(r)
			used += rw
		}
	}
	return append(rows, row), cx, cy
}

// keyName is the name of a key without lock keys, such as "ctrl+a".
func keyName(k tea.KeyPressMsg) string {
	k.Mod &= tea.ModShift | tea.ModAlt | tea.ModCtrl | tea.ModMeta | tea.ModSuper
	return tea.Key(k).Keystroke()
}
