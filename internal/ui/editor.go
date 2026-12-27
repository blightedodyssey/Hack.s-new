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
// kept as the characters a person sees, so the cursor never lands inside one.
type editor struct {
	text    []string // one visible character each
	cur     int
	history []string
	at      int // place in history; len(history) is the new prompt
	draft   string
	secret  bool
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
	e.text = chars(s)
	e.cur = len(e.text)
}

func (e *editor) Clear() { e.Set(""); e.at = len(e.history); e.draft = "" }

// Insert adds typed or pasted text at the cursor.
func (e *editor) Insert(s string) {
	g := chars(textsafe.Clean(s))
	e.text = append(e.text[:e.cur:e.cur], append(g, e.text[e.cur:]...)...)
	e.cur += len(g)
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

func (e *editor) cutRange(a, b int) {
	e.text = append(e.text[:a:a], e.text[b:]...)
	e.cur = a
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
			e.cutRange(e.cur-1, e.cur)
		}
	case "delete", "ctrl+d":
		if e.cur < len(e.text) {
			e.cutRange(e.cur, e.cur+1)
		}
	case "ctrl+w", "alt+backspace", "ctrl+backspace":
		e.cutRange(e.wordLeft(), e.cur)
	case "ctrl+u":
		e.cutRange(e.lineStart(), e.cur)
	case "ctrl+k":
		c := e.cur
		e.cutRange(c, e.lineEnd())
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

// Rows lays the text out in rows of w cells and gives the cursor's place.
func (e *editor) Rows(w int) (rows []string, cx, cy int) {
	w = max(2, w)
	row, used := "", 0
	for i := 0; i <= len(e.text); i++ {
		g := ""
		if i < len(e.text) {
			g = e.text[i]
			if e.secret && g != "\n" {
				g = "•"
			}
		}
		gw := canvas.Width(g)
		if g != "\n" && used+max(1, gw) > w {
			rows = append(rows, row)
			row, used = "", 0
		}
		if i == e.cur {
			cx, cy = used, len(rows)
		}
		if g == "\n" {
			rows = append(rows, row)
			row, used = "", 0
			continue
		}
		row += g
		used += gw
	}
	return append(rows, row), cx, cy
}

// keyName is the name of a key without lock keys, such as "ctrl+a".
func keyName(k tea.KeyPressMsg) string {
	k.Mod &= tea.ModShift | tea.ModAlt | tea.ModCtrl | tea.ModMeta | tea.ModSuper
	return tea.Key(k).Keystroke()
}
