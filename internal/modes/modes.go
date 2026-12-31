// Package modes reads the packs of the modes. A mode is a way of working: a
// skill, and a look that goes with it. A pack holds everything about one that is
// not code, as plain files in a folder:
//
//	mode.json        its title, what it does in one line, and the look it builds on
//	skin.json        which letter in a drawing stands for which color
//	colors.json      the colors, by what they are for
//	drawings/*.txt   small drawings, one letter for each pixel: NAME-POSE.txt
//	lines/en.json    what the creatures say, by what happens
//	skill/lead.md    what the agent that leads is told while the mode is on
//	skill/helper.md  what an agent is told that works for the mode
//	skill/*.md       if there are more, what an agent is told later on
//
// The desktop's part of a mode (the project Eggentic) reads the same files, and
// so may another system. So nothing in a pack is about one desktop or system: no
// path, no command, no name of a program. What a mode does in the window is code,
// in internal/ui. This package draws nothing and knows no window.
package modes

import (
	"embed"
	"encoding/json"
	"fmt"
	"image/color"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// format is the one of the packs that this package reads.
const format = 1

// Roles are what a color can be for. A drawing never says a color, only a role.
var Roles = []string{
	"ink", "paper", "wall", "wall2", "wood", "wood2", "screen", "text", "accent", "good", "alert",
	"skinA", "skinB", "skinC", "skinD", "skinE", "skinF",
}

// Own is the letter for a creature's own color, which whoever draws it chooses.
// Nothing is the one for a pixel that is not there.
const (
	Own     = 'o'
	Nothing = '.'
)

// Drawing is a small picture. All its rows have the same length.
type Drawing []string

// Pack is a mode as its files say it.
type Pack struct {
	Key   string // the name of its folder
	Title string
	About string // what it does, in one line
	// Rules are what never bends in it. The start box shows them.
	Rules []string
	// Colors are those of the roles that the pack has a color for.
	Colors map[string]color.RGBA
	// Lead and Helper are what agents are told.
	Lead, Helper string

	letters  map[rune]string
	drawings map[string]Drawing
	lines    map[string][]string
	skills   map[string]string
}

// Skill is what the file skill/NAME.md tells an agent, or "".
func (p *Pack) Skill(name string) string { return p.skills[name] }

// Lines is how many lines there are for an event.
func (p *Pack) Lines(event string) int { return len(p.lines[event]) }

// Drawing returns the one of a creature in a pose, or nil.
func (p *Pack) Drawing(name, pose string) Drawing { return p.drawings[name+"-"+pose] }

// Color is the one of a letter in a drawing. own is that of the creature itself.
// ok is false where nothing is drawn.
func (p *Pack) Color(letter rune, own color.Color) (c color.Color, ok bool) {
	switch letter {
	case Nothing:
		return nil, false
	case Own:
		return own, true
	}
	c, ok = p.Colors[p.letters[letter]]
	return c, ok
}

// Line is what a creature says when something happens, or "". The same n gives
// the same line.
func (p *Pack) Line(event string, n int) string {
	list := p.lines[event]
	if len(list) == 0 {
		return ""
	}
	return list[max(0, n)%len(list)]
}

//go:embed packs
var own embed.FS

var all = func() []*Pack {
	dirs, err := own.ReadDir("packs")
	if err != nil {
		panic(err)
	}
	var list []*Pack
	for _, d := range dirs {
		sub, err := fs.Sub(own, "packs/"+d.Name())
		if err != nil {
			panic(err)
		}
		p, err := Read(sub, d.Name())
		if err != nil {
			panic(err) // a test reads them all
		}
		list = append(list, p)
	}
	return list
}()

// All returns the packs that come with Border-line, in the order of their names.
func All() []*Pack { return slices.Clone(all) }

// Find returns one of them, or nil.
func Find(key string) *Pack {
	for _, p := range all {
		if p.Key == key {
			return p
		}
	}
	return nil
}

var (
	okKey = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)
	okHex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// The most that a pack may have. Its files are small.
const (
	maxFile  = 1 << 20
	maxSide  = 32  // pixels of a drawing
	maxWords = 100 // characters of a line that a creature says
	maxAbout = 160 // and of what the pack says about itself
)

// Read reads a pack. It is strict: with anything that doesn't fit, there is an
// error in one sentence, and no pack.
func Read(from fs.FS, key string) (*Pack, error) {
	p := &Pack{Key: key, Colors: map[string]color.RGBA{}, letters: map[rune]string{}, drawings: map[string]Drawing{}, lines: map[string][]string{}, skills: map[string]string{}}
	bad := func(file, why string, v ...any) error {
		return fmt.Errorf("the pack %s can't be used: %s %s", key, file, fmt.Sprintf(why, v...))
	}
	if !okKey.MatchString(key) {
		return nil, fmt.Errorf("%q can't be the name of a pack", key)
	}
	read := func(file string) (string, error) {
		fi, err := fs.Lstat(from, file)
		switch {
		case err != nil:
			return "", bad(file, "is missing")
		case !fi.Mode().IsRegular():
			return "", bad(file, "is not a plain file")
		case fi.Size() > maxFile:
			return "", bad(file, "is too large")
		}
		b, err := fs.ReadFile(from, file)
		if err != nil {
			return "", bad(file, "can't be read")
		}
		return string(b), nil
	}
	parse := func(file string, into any) error {
		text, err := read(file)
		if err != nil {
			return err
		}
		if json.Unmarshal([]byte(text), into) != nil {
			return bad(file, "is damaged")
		}
		return nil
	}

	var mode struct {
		Format              int
		Skill, Title, About string
		Rules               []string
	}
	if err := parse("mode.json", &mode); err != nil {
		return nil, err
	}
	p.Title, p.About, p.Rules = mode.Title, mode.About, mode.Rules
	switch {
	case mode.Format != format:
		return nil, bad("mode.json", "has the format %d, and only %d is known", mode.Format, format)
	case mode.Skill != key:
		return nil, bad("mode.json", "names the skill %q", mode.Skill)
	case !short(p.Title, 24) || !short(p.About, maxAbout) || slices.ContainsFunc(p.Rules, func(r string) bool { return !short(r, maxAbout) }):
		return nil, bad("mode.json", "needs a short title, a short line about it and short rules")
	}

	var colors map[string]string
	if err := parse("colors.json", &colors); err != nil {
		return nil, err
	}
	for role, hex := range colors {
		if !slices.Contains(Roles, role) || !okHex.MatchString(hex) {
			return nil, bad("colors.json", "has %q as the color of %q", hex, role)
		}
		n, _ := strconv.ParseUint(hex[1:], 16, 32)
		p.Colors[role] = color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 0xff}
	}
	for _, role := range []string{"screen", "text", "accent", "good"} {
		if _, ok := p.Colors[role]; !ok {
			return nil, bad("colors.json", "has no color for %s", role)
		}
	}

	var skin struct {
		Format  int
		Letters map[string]string
	}
	if err := parse("skin.json", &skin); err != nil {
		return nil, err
	}
	if skin.Format != format {
		return nil, bad("skin.json", "has the format %d, and only %d is known", skin.Format, format)
	}
	for letter, role := range skin.Letters {
		r := []rune(letter)
		if _, ok := p.Colors[role]; !ok || len(r) != 1 || r[0] == Own || r[0] == Nothing || r[0] == '#' || r[0] <= ' ' {
			return nil, bad("skin.json", "has %q as the letter for %q", letter, role)
		}
		p.letters[r[0]] = role
	}

	files, _ := fs.Glob(from, "drawings/*.txt")
	for _, file := range files {
		text, err := read(file)
		if err != nil {
			return nil, err
		}
		d, why := p.drawing(text)
		if why != "" {
			return nil, bad(file, "%s", why)
		}
		p.drawings[strings.TrimSuffix(path.Base(file), ".txt")] = d
	}

	if err := parse("lines/en.json", &p.lines); err != nil {
		return nil, err
	}
	for event, list := range p.lines {
		for _, l := range list {
			if !short(l, maxWords) {
				return nil, bad("lines/en.json", "has a line for %q that is empty, too long or has hidden characters", event)
			}
		}
	}

	var err error
	if p.Lead, err = read("skill/lead.md"); err != nil {
		return nil, err
	}
	if p.Helper, err = read("skill/helper.md"); err != nil {
		return nil, err
	}
	p.Lead, p.Helper = strings.TrimSpace(p.Lead), strings.TrimSpace(p.Helper)
	files, _ = fs.Glob(from, "skill/*.md")
	for _, file := range files {
		text, err := read(file)
		if err != nil {
			return nil, err
		}
		p.skills[strings.TrimSuffix(path.Base(file), ".md")] = strings.TrimSpace(text)
	}
	return p, nil
}

// drawing reads one. Rows that begin with # say what it is.
func (p *Pack) drawing(text string) (d Drawing, why string) {
	for row := range strings.Lines(text) {
		if row = strings.TrimSpace(row); row != "" && row[0] != '#' {
			d = append(d, row)
		}
	}
	if len(d) == 0 || len(d) > maxSide || len(d[0]) > maxSide {
		return nil, fmt.Sprintf("has to be 1 to %d pixels wide and high", maxSide)
	}
	for i, row := range d {
		if len(row) != len(d[0]) {
			return nil, fmt.Sprintf("has another length in row %d", i+1)
		}
		for _, r := range row {
			if _, ok := p.letters[r]; !ok && r != Own && r != Nothing {
				return nil, fmt.Sprintf("has the letter %q, which stands for nothing", r)
			}
		}
	}
	return d, ""
}

// short reports whether a text is there, on one row, and not longer than this.
func short(s string, most int) bool {
	return strings.TrimSpace(s) != "" && len([]rune(s)) <= most &&
		!strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || !strconv.IsPrint(r) })
}

// With adds a pack for as long as a test runs. undo takes it out again.
func With(p *Pack) (undo func()) {
	was := all
	all = append(slices.Clone(all), p)
	return func() { all = was }
}
