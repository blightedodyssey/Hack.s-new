package worktree

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// follow returns the files that a copy counts from, after the project has changed.
// This is what decides which work of an agent is new.
//
// It goes line by line, and each line that the copy had counts once:
//
//   - A line that came into the project is in it now, if the copy had that too. A
//     line that only the project has stays out, so the copy never seems to have
//     taken out what its agent never had.
//   - A line that left the project is out of it now, if the copy had taken that out
//     too. Otherwise somebody else did that, and this copy does not offer it again.
//
// had are the files of the copy, in the order of time. What it had only before it
// first had that of the base is no change of it: a copy that began without a line,
// and got it later, has not taken it out.
//
// was are the files of the project before that, if only what has changed since then
// counts. now are those it has.
//
// An undo also has first, what the copy began with. Then every line that left the
// project is out, except for those, and every line that came back is in if the copy
// ever had it. So nothing counts as in the project that has left it.
func (r repo) follow(base string, had []string, was, now, first string) (string, error) {
	changed, err := r.diff(base, now)
	if err != nil || len(changed) == 0 {
		return base, err
	}
	trees := append([]string{now}, had...)
	for _, more := range []string{was, first} {
		if more != "" {
			trees = append(trees, more)
		}
	}
	all, err := r.versions(base, trees)
	if err != nil {
		return "", err
	}
	var paths []string
	for _, d := range changed {
		paths = append(paths, d.path)
	}
	return r.each(base, paths, func(know *reader, path string) delta {
		var vs []version
		for _, d := range all[path] {
			vs = append(vs, version{d.new, d.newID})
		}
		same := all[path][0]
		same.new, same.newID = same.old, same.oldID
		s := turn{base: version{same.old, same.oldID}, now: vs[0], had: vs[1 : 1+len(had)]}
		vs = vs[1+len(had):]
		if was != "" {
			s.was, vs = &vs[0], vs[1:]
		}
		if first != "" {
			s.first = &vs[0]
		}
		v, lines := know.follow(s)
		if lines != nil {
			know.make(path, lines)
		}
		same.new, same.newID = v.mode, v.id
		return same
	})
}

// version is one of a file, as git has it.
type version struct{ mode, id string }

// usual reports whether it is a file with contents, and no link for example.
func (v version) usual() bool { return strings.HasPrefix(v.mode, "100") }

// contents leaves out whether a file can be run.
func (v version) contents() version {
	if v.usual() {
		v.mode = "100"
	}
	return v
}

// turn is follow for one file.
type turn struct {
	base       version
	had        []version
	was, first *version // or nil
	now        version
}

// follow returns the version that a copy counts from after a turn. If there are
// lines, these are its contents.
func (know *reader) follow(s turn) (v version, lines []string) {
	contents := s.each(version.contents)
	whole := contents.whole()
	if s.base.usual() || whole != contents.now {
		if l, isText := know.lines(s); isText {
			switch {
			case l == nil:
				return version{absent, s.gone()}, nil
			case s.base.usual():
				return version{s.mode(), s.base.id}, l
			}
			return version{s.now.mode, s.now.id}, l
		}
	}
	switch whole {
	case contents.base:
		v = s.base
	case contents.now:
		v = s.now
	default:
		v = *s.first
	}
	if v.usual() && s.base.usual() {
		v.mode = s.mode()
	}
	return v, nil
}

func (s turn) each(f func(version) version) turn {
	s.base, s.now = f(s.base), f(s.now)
	had := s.had
	s.had = nil
	for _, v := range had {
		s.had = append(s.had, f(v))
	}
	for _, p := range []**version{&s.was, &s.first} {
		if *p != nil {
			v := f(**p)
			*p = &v
		}
	}
	return s
}

// whole decides about a file that is only ever changed as a whole.
func (s turn) whole() version {
	switch {
	case s.now == s.base, s.was != nil && *s.was == s.now:
		return s.base
	case slices.Contains(s.had[slices.Index(s.had, s.base)+1:], s.now):
		return s.now
	case s.first == nil:
		return s.base
	case slices.Contains(s.had, s.now) || *s.first == s.now:
		return s.now
	case s.was.mode != absent:
		return *s.first
	}
	return s.base
}

// mode decides whether a file can be run, no matter what is in it.
func (s turn) mode() string {
	usual := func(v version) version {
		if !v.usual() {
			return s.now // nothing speaks against that
		}
		return version{mode: v.mode}
	}
	s.now = version{mode: s.now.mode}
	s.had = slices.DeleteFunc(slices.Clone(s.had), func(v version) bool { return !v.usual() })
	if s.was != nil && !s.was.usual() {
		s.was = nil
	}
	if s.was == nil {
		s.first = nil
	}
	return s.each(usual).whole().mode
}

// gone is git's id for no file.
func (s turn) gone() string {
	return strings.Repeat("0", len(s.base.id))
}

// lines decides about each line of a file. It returns nothing if the file is out,
// and says if that can be done at all.
func (know *reader) lines(s turn) (lines []string, isText bool) {
	f, isText := know.sides(s)
	if !isText || know.lacked {
		return nil, isText
	}
	stays := f.stays(s.first != nil)
	comes := f.comes(s.first != nil, stays)
	after := f.after()

	some := false // of them are in both
	i, k := 0, 0
	for i < len(f.base) || k < len(f.now) {
		switch {
		case i < len(f.base) && !stays[i]:
			i++
		case k < len(f.now) && f.nowBase[k] < 0 && !comes[k]:
			k++
		case i < len(f.base) && k < len(f.now) && f.baseNow[i] == k:
			lines, some = append(lines, f.base[i]), some || says(f.base[i])
			i, k = i+1, k+1
		case k == len(f.now) || f.nowBase[k] >= 0 || i < len(f.base) && f.baseNow[i] < 0 && after[i] < k:
			lines = append(lines, f.base[i])
			i++
		default:
			lines, some = append(lines, f.now[k]), some || says(f.now[k])
			k++
		}
	}
	for i := range lines {
		if i < len(lines)-1 && !strings.HasSuffix(lines[i], "\n") {
			lines[i] += "\n"
		}
	}
	// Two files are not the same one because of their name, or of a bracket.
	if !some && !slices.Equal(lines, f.now) && (s.base.mode == absent || s.first != nil && s.first.mode == absent) {
		return nil, true
	}
	if lines == nil {
		lines = []string{}
	}
	return lines, true
}

// sides has the lines of a file in the base and in the project. The other numbers
// say for each of them where it is in another version, or -1.
type sides struct {
	base, now        []string
	baseNow, nowBase []int
	baseWas, nowWas  []int // in the project before, if that matters
	had              []held
}

// held is a file as the copy had it at a moment.
type held struct {
	base, now []int // where the lines of the base and the project are in it
	number    []int // of its lines. A line keeps that for as long as the copy has it
}

// sides compares all the versions of a file. In an undo the first of had is what
// the copy began with.
func (know *reader) sides(s turn) (f sides, isText bool) {
	if !s.now.usual() || !s.base.usual() && s.base.mode != absent {
		return f, false
	}
	inNow, isText := know.match(s.base, s.now)
	var inWas, wasNow match
	if s.was != nil {
		var ok1, ok2 bool
		inWas, ok1 = know.match(s.base, *s.was)
		wasNow, ok2 = know.match(*s.was, s.now)
		isText = isText && ok1 && ok2
	}
	had := s.had
	if s.first != nil {
		had = append([]version{*s.first}, had...)
	}
	type matches struct{ base, now, before match }
	var all []matches
	before := version{mode: absent}
	for i, v := range had {
		inBase, ok1 := know.match(s.base, v)
		inNow, ok2 := know.match(v, s.now)
		if ok1 && ok2 {
			m, _ := know.match(before, v)
			all, before = append(all, matches{inBase, inNow, m}), v
		} else if i == 0 && s.first != nil {
			isText = false
		}
	}
	if !isText {
		return f, false
	}
	f.base, f.now = know.split(s.base), know.split(s.now)
	if know.lacked {
		return f, true
	}

	f.baseNow, f.nowBase = inNow.of(len(f.base)), inNow.flip().of(len(f.now))
	if s.was != nil {
		f.baseWas, f.nowWas = inWas.of(len(f.base)), wasNow.flip().of(len(f.now))
	}
	numbers := 0
	for i, m := range all {
		n := 0 // lines in this one
		if !m.base.none {
			n = len(f.base) + m.base.more()
		} else if !m.now.none {
			n = len(f.now) - m.now.more()
		}
		h := held{base: m.base.of(len(f.base)), now: m.now.flip().of(len(f.now)), number: m.before.flip().of(n)}
		for at, before := range h.number {
			if before >= 0 {
				h.number[at] = f.had[i-1].number[before]
			} else {
				h.number[at] = numbers
				numbers++
			}
		}
		f.had = append(f.had, h)
	}
	return f, true
}

// did reports whether the copy has changed a line at one moment or another. What it
// had before it first was as in the base does not count.
func (f sides) did(changed func(held) bool) bool {
	since := slices.IndexFunc(f.had, func(h held) bool { return !changed(h) })
	return slices.ContainsFunc(f.had[since+1:], changed)
}

// stays decides about each line of the base.
func (f sides) stays(undo bool) []bool {
	stays := make([]bool, len(f.base))
	for i := range stays {
		out := func(h held) bool { return h.base[i] < 0 }
		switch {
		case f.baseNow[i] >= 0, f.baseWas != nil && f.baseWas[i] < 0:
			stays[i] = true
		case undo:
			stays[i] = !slices.ContainsFunc(f.had, out)
		default:
			stays[i] = !f.did(out)
		}
	}
	return stays
}

// comes decides about each line of the project that is not in the base. A line that
// the copy had is only one of those that look alike.
func (f sides) comes(undo bool, stays []bool) []bool {
	used := map[int]bool{} // by the numbers
	for _, h := range f.had {
		for i, at := range h.base {
			if stays[i] && at >= 0 {
				used[h.number[at]] = true
			}
		}
	}
	comes := make([]bool, len(f.now))
	for _, h := range slices.Backward(f.had) {
		for i, at := range h.now {
			switch {
			case at < 0 || comes[i] || used[h.number[at]]:
			case f.nowBase[i] >= 0, f.nowWas != nil && f.nowWas[i] >= 0:
			case undo || f.did(func(h held) bool { return h.now[i] >= 0 }):
				comes[i], used[h.number[at]] = true, true
			}
		}
	}
	return comes
}

// after returns for each line of the base the last one of the project that was
// before it in the copy. So the copy knows the order where both have something in
// the same place.
func (f sides) after() []int {
	after := slices.Repeat([]int{-1}, len(f.base))
	for _, h := range f.had {
		k, last := 0, -1
		for i, at := range h.base {
			for ; at >= 0 && k < len(f.now) && h.now[k] < at; k++ {
				if h.now[k] >= 0 {
					last = k
				}
			}
			if at >= 0 {
				after[i] = max(after[i], last)
			}
		}
	}
	return after
}

// says reports whether there is more in a line than signs.
func says(line string) bool {
	return strings.ContainsFunc(line, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// back reports whether everything that is in the version was and not in out is in
// another one again, and what is only in out is not.
func (know *reader) back(out, was, now version) bool {
	if was == now {
		return true
	}
	if !out.usual() || !was.usual() || !now.usual() || out.mode != was.mode && now.mode != was.mode {
		return false
	}
	change, ok1 := know.match(out, was)
	left, ok2 := know.match(out, now)
	kept, ok3 := know.match(was, now)
	if !ok1 || !ok2 || !ok3 {
		return false
	}
	before, after := know.split(out), know.split(was)
	stayed, isNow := change.of(len(before)), left.of(len(before))
	for i := range before {
		if stayed[i] < 0 && isNow[i] >= 0 {
			return false
		}
	}
	known, isNow := change.flip().of(len(after)), kept.of(len(after))
	for i := range after {
		if known[i] < 0 && isNow[i] < 0 {
			return false
		}
	}
	return true
}

// place is where two versions of a file differ: so many lines after so many ones.
type place struct{ old, olds, new, news int }

// placeIn reads one such as "@@ -3,2 +4 @@".
func placeIn(line string) (p place, err error) {
	f := strings.Fields(line)
	if len(f) < 3 {
		return p, fmt.Errorf("git answered something unexpected: %q", line)
	}
	read := func(s string) (at, n int) {
		from, count, more := strings.Cut(s[1:], ",")
		n = 1
		if more && err == nil {
			n, err = strconv.Atoi(count)
		}
		if err == nil {
			at, err = strconv.Atoi(from)
		}
		if n > 0 {
			at-- // git names the first line, or the one before it if there is none
		}
		return at, n
	}
	p.old, p.olds = read(f[1])
	p.new, p.news = read(f[2])
	return p, err
}

// match says which lines two versions of a file have in common.
type match struct {
	none   bool // one of them is no usual file
	places []place
}

// match compares two versions, and reports whether that can be done.
func (know *reader) match(old, new version) (m match, ok bool) {
	switch {
	case !old.usual() || !new.usual():
		return match{none: true}, true
	case old.id == new.id:
		return match{}, true
	}
	both, known := know.compare(delta{oldID: old.id, newID: new.id})
	if known && both.places == nil {
		return match{none: true}, false
	}
	return match{places: both.places}, true
}

// of returns for each of n lines of the old version which one it is in the new one,
// or -1.
func (m match) of(n int) []int {
	at := make([]int, n)
	shift, places := 0, m.places
	for i := range at {
		for len(places) > 0 && i >= places[0].old+places[0].olds {
			shift = places[0].new + places[0].news - i
			places = places[1:]
		}
		if at[i] = i + shift; m.none || len(places) > 0 && i >= places[0].old {
			at[i] = -1
		}
	}
	return at
}

// more says how many lines the new version has more.
func (m match) more() (n int) {
	for _, p := range m.places {
		n += p.news - p.olds
	}
	return n
}

// flip is the same from the other side.
func (m match) flip() match {
	other := match{none: m.none}
	for _, p := range m.places {
		other.places = append(other.places, place{p.new, p.news, p.old, p.olds})
	}
	return other
}

// split returns the lines of a file.
func (know *reader) split(v version) []string {
	if !v.usual() {
		return nil
	}
	text, _ := know.text(v.id)
	return slices.Collect(strings.Lines(text))
}
