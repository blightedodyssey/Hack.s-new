package ui

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// patchFile is what git says about one file before its lines.
type patchFile struct {
	name             string
	oldMode, newMode string // "" for a file that is not there on that side
	binary, lines    bool
	odd              []string // what this does not know, to show as it is
}

// These are the modes of what is not a usual file.
const (
	modeRun  = "100755"
	modeLink = "120000"
	modeRepo = "160000"
)

// says is what happened to the file, in a few words.
func (f patchFile) says() string {
	kind := func(mode string) string {
		switch mode {
		case modeLink:
			return "link"
		case modeRepo:
			return "link to another repository"
		}
		return "file"
	}
	var s string
	switch {
	case f.oldMode == "" && f.newMode != "":
		s = "new " + kind(f.newMode)
		if f.newMode == modeRun {
			s += ", executable"
		}
	case f.newMode == "" && f.oldMode != "":
		s = "deleted " + kind(f.oldMode)
	default:
		if s = "edited"; kind(f.newMode) != "file" {
			s += " " + kind(f.newMode)
		}
		if f.oldMode != f.newMode {
			now := "permission changed from " + f.oldMode + " to " + f.newMode
			switch {
			case f.newMode == modeRun:
				now = "now executable"
			case f.oldMode == modeRun:
				now = "no longer executable"
			}
			if s += ", " + now; !f.lines && !f.binary {
				s = now
			}
		}
	}
	switch {
	case f.binary:
		s += ", binary, so its content is not shown"
	case !f.lines && (f.oldMode == "" || f.newMode == ""):
		s += ", empty"
	}
	return s
}

// patchName reads the name from the first line git writes about a file. Both
// sides have the same one, because git is told not to look for renames.
func patchName(l string) (string, bool) {
	l = strings.TrimPrefix(l, "diff --git ")
	a, b := l[:len(l)/2], l[(len(l)+1)/2:]
	if strings.HasPrefix(a, `"`) { // it has odd characters
		var errA, errB error
		a, errA = strconv.Unquote(a)
		b, errB = strconv.Unquote(b)
		if errA != nil || errB != nil {
			return "", false
		}
	}
	a, okA := strings.CutPrefix(a, "a/")
	b, okB := strings.CutPrefix(b, "b/")
	return a, okA && okB && a == b
}

// revealName is textsafe.Reveal for what can hold the name of a file, which
// stays on one row even if there is a line break in it.
func revealName(s string) string {
	return textsafe.Reveal(strings.ReplaceAll(s, "\n", `\x0a`))
}

// patchRows lays out git's diff of whole files for a person who decides about
// it: one line for each file, in words, and then what changed in it. Hidden
// characters are shown. The changed lines get at most limit rows. After that
// they are only counted, but every file gets its line. rest says where to read
// the others.
func patchRows(patch string, w, limit int, rest string, p palette) []canvas.Line {
	var out []canvas.Line
	muted := canvas.Style{Fg: p.muted}
	rows := func(s string, st canvas.Style) []canvas.Line { return hard(revealName(s), w, st) }
	add := func(s string, st canvas.Style) { out = append(out, rows(s, st)...) }
	shown, hidden := 0, 0
	line := func(s string, st canvas.Style) {
		if hidden == 0 {
			if r := rows(s, st); shown+len(r) <= limit {
				shown, out = shown+len(r), append(out, r...)
				return
			}
		}
		hidden++
	}

	all := strings.Split(strings.TrimSuffix(patch, "\n"), "\n")
	for i := 0; i < len(all) && patch != ""; {
		if !strings.HasPrefix(all[i], "diff --git ") { // git writes nothing else here
			add(all[i], muted)
			i++
			continue
		}
		f := patchFile{}
		var ok bool
		if f.name, ok = patchName(all[i]); !ok {
			f.name = all[i]
		}
		for i++; i < len(all) && !strings.HasPrefix(all[i], "diff --git ") && !strings.HasPrefix(all[i], "@@ "); i++ {
			key, mode := all[i], ""
			if at := strings.LastIndex(key, " "); at > 0 {
				key, mode = key[:at], key[at+1:]
			}
			switch {
			case key == "old mode", key == "deleted file mode":
				f.oldMode = mode
			case key == "new mode", key == "new file mode":
				f.newMode = mode
			case strings.HasPrefix(key, "index "):
				f.oldMode, f.newMode = mode, mode
			case strings.HasPrefix(key, "index"), strings.HasPrefix(key, "---"), strings.HasPrefix(key, "+++"):
			case strings.HasPrefix(all[i], "Binary files "):
				f.binary = true
			default:
				f.odd = append(f.odd, all[i])
			}
		}
		f.lines = i < len(all) && strings.HasPrefix(all[i], "@@ ")
		// The words come first, so no name can add to them.
		add("● "+f.says()+": "+f.name, canvas.Style{Fg: p.text, Bold: true})
		for _, l := range f.odd {
			add(l, muted)
		}
		for i < len(all) && strings.HasPrefix(all[i], "@@ ") {
			old, now, from := hunk(all[i])
			if from > 1 {
				line(fmt.Sprintf("⋯ line %d", from), muted)
			}
			side := byte(' ')
			for i++; i < len(all) && (old > 0 || now > 0 || strings.HasPrefix(all[i], `\`)); i++ {
				l, st := all[i], muted
				if strings.HasPrefix(l, `\`) {
					// A link never has a newline at its end.
					if f.oldMode != modeLink && f.newMode != modeLink {
						what := "⋯ no newline at the end"
						if side == '-' {
							what += " before"
						}
						line(what, muted)
					}
					continue
				}
				side = ' '
				if l != "" {
					side = l[0]
				}
				switch side {
				case '+':
					st.Fg = p.good
					now--
				case '-':
					st.Fg = p.bad
					old--
				default:
					old--
					now--
				}
				line(l, st)
			}
		}
	}
	if hidden > 0 {
		s := "⋯ " + plural(hidden, "more line") + " of this can't be shown here. " + rest
		out = append(out, wrap(canvas.Line{{Text: s, Style: canvas.Style{Fg: p.warn}}}, w, 0)...)
	}
	return out
}

// hunk reads how many lines a part has before and after the change, and the
// line it begins at.
func hunk(l string) (old, now, from int) {
	f := strings.Fields(l)
	if len(f) < 3 {
		return 0, 0, 0
	}
	side := func(s string) (at, n int) {
		first, count, some := strings.Cut(s[1:], ",")
		at, _ = strconv.Atoi(first)
		if n = 1; some {
			n, _ = strconv.Atoi(count)
		}
		return at, n
	}
	was, old := side(f[1])
	from, now = side(f[2])
	return old, now, cmp.Or(from, was)
}
