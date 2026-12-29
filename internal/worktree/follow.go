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
// and got it later, has not taken it out. And when it got two versions of a line
// one after the other, and the project goes back to the first, this copy has not.
// Neither has it when what another agent handed over took the line out again, or put
// it back: that one may think again.
//
// was are the files of the project before that, if only what has changed since then
// counts. now are those it has.
//
// out are all that the copy counted from until now, if an undo is among that. When a
// line comes back that the copy began with, and that an undo was the last to take
// out, it counts as before. Otherwise nobody would hear that the agent had taken it
// out. When a keep had taken it out, the person has seen that.
//
// An undo also has first, what the copy began with. Then every line that left the
// project is out, except for those, and every line that came back is in if the copy
// began with it, or ever had it and no hand-over took it out. So nothing counts as in
// the project that has left it. And when an undo follows a keep, each copy offers what
// it did before, also what it got from another one.
func (r repo) follow(base string, had []moment, was, now, first string, out ...start) (string, error) {
	changed, err := r.diff(base, now)
	if err != nil || len(changed) == 0 {
		return base, err
	}
	trees := append([]string{now}, filesOf(had)...)
	for _, more := range []string{was, first} {
		if more != "" {
			trees = append(trees, more)
		}
	}
	for _, o := range out {
		trees = append(trees, o.files)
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
		s := turn{base: version{same.old, same.oldID}, now: vs[0], had: vs[1 : 1+len(had)], given: make([]bool, len(had))}
		for i, m := range had {
			s.given[i] = m.given > 0
		}
		vs = vs[1+len(had):]
		if was != "" {
			s.was, vs = &vs[0], vs[1:]
		}
		if first != "" {
			s.first, vs = &vs[0], vs[1:]
		}
		s.out = vs
		for _, o := range out {
			s.lost = append(s.lost, o.undone)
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
	given      []bool   // by a hand-over, right after the one before
	was, first *version // or nil
	now        version
	out        []version // the starting points until now, see start
	lost       []bool    // an undo came after that one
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
			return version{s.mode(), s.now.id}, l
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
	if v.usual() && s.now.usual() {
		v.mode = s.mode()
	}
	return v, nil
}

func (s turn) each(f func(version) version) turn {
	s.base, s.now = f(s.base), f(s.now)
	for _, list := range []*[]version{&s.had, &s.out} {
		*list = slices.Clone(*list)
		for i, v := range *list {
			(*list)[i] = f(v)
		}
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
	isNow := func(v version) bool { return v == s.now }
	switch {
	case s.now == s.base, s.was != nil && *s.was == s.now:
		return s.base
	case s.did(isNow), s.again(isNow):
		return s.now
	case s.first == nil:
		return s.base
	case s.base.mode == absent && *s.first != s.now && undone(s.had, s.given, isNow):
		return s.base
	case s.ever(isNow):
		return s.now
	case s.was.mode != absent:
		return *s.first
	}
	return s.base
}

// mode decides whether a file can be run, no matter what is in it.
func (s turn) mode() string {
	if s.about(func(v version) bool { return v.mode == program }) {
		return program
	}
	return "100644"
}

// about decides something that is so for a file or not. That is like a line that is
// in the file or not.
func (s turn) about(is func(version) bool) bool {
	so := is(s.now)
	asNow := func(v version) bool { return is(v) == so }
	changed := !asNow(s.base) && (s.was == nil || !s.was.usual() || !asNow(*s.was))
	if changed && (s.did(asNow) || s.ever(asNow) && (!so || asNow(*s.first) || !undone(s.had, s.given, asNow))) {
		return so
	}
	return is(s.base)
}

// did reports whether the copy has changed something to what the project has now,
// and no hand-over has changed that back.
func (s turn) did(asNow func(version) bool) bool {
	return did(s.had, asNow) && !undone(s.had, s.given, asNow)
}

// ever reports, for an undo, whether the copy ever had what the project has now.
func (s turn) ever(asNow func(version) bool) bool {
	return s.first != nil && (asNow(*s.first) || slices.ContainsFunc(s.had, asNow))
}

// again reports whether something is back that the copy began with, and that an
// undo had taken out of the project.
func (s turn) again(asNow func(version) bool) bool {
	if s.now.mode == absent || !asNow(s.had[0]) || undone(s.had, s.given, asNow) {
		return false
	}
	for i, v := range slices.Backward(s.out) {
		if asNow(v) {
			return s.lost[i]
		}
	}
	return false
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
	since := f.since()
	stays := f.stays(s.first != nil, since)
	comes := f.comes(s.first != nil, since, stays)
	after := f.after()

	some := false // of them are in both
	ends := false // the last one is only in the project, where it has an end
	i, k := 0, 0
	for i < len(f.base) || k < len(f.now) {
		switch {
		case i < len(f.base) && !stays[i]:
			i++
		case k < len(f.now) && f.nowBase[k] < 0 && !comes[k]:
			k++
		case i < len(f.base) && k < len(f.now) && f.baseNow[i] == k:
			lines, some, ends = append(lines, f.base[i]), some || says(f.base[i]), false
			i, k = i+1, k+1
		case k == len(f.now) || f.nowBase[k] >= 0 || i < len(f.base) && f.baseNow[i] < 0 && after[i] < k:
			lines, ends = append(lines, f.base[i]), false
			i++
		default:
			lines, some, ends = append(lines, f.now[k]), some || says(f.now[k]), strings.HasSuffix(f.now[k], "\n")
			k++
		}
	}
	// Two files are not the same one because of their name, or of a bracket.
	none := s.base.mode == absent || s.first != nil && s.first.mode == absent
	if !some && none && (len(lines) == 0 || !slices.Equal(lines, f.now)) {
		return nil, true
	}
	if lines == nil {
		return []string{}, true
	}
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\n") + "\n"
	}
	if last := len(lines) - 1; last >= 0 && !ends && s.about(know.noEnd) {
		lines[last] = strings.TrimSuffix(lines[last], "\n")
	}
	return lines, true
}

// noEnd reports whether the last line of a file has no end.
func (know *reader) noEnd(v version) bool {
	lines := know.split(v)
	return len(lines) > 0 && !strings.HasSuffix(lines[len(lines)-1], "\n")
}

// sides has the lines of a file in the base and in the project. The other numbers
// say for each of them where it is in another version, or -1.
type sides struct {
	base, now        []string
	places           []place // where these two differ
	baseNow, nowBase []int
	baseWas, nowWas  []int // in the project before, if that matters
	had              []held
	given            []bool // see turn
	again            []bool // lines of the project that turn.again is true for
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
	given := s.given
	if s.first != nil {
		given = append([]bool{false}, given...)
	}
	type matches struct{ base, now, before match }
	var all []matches
	before := version{mode: absent}
	for i, v := range had {
		inBase, ok1 := know.match(s.base, v)
		inNow, ok2 := know.match(v, s.now)
		if ok1 && ok2 {
			m, _ := know.match(before, v)
			all, before, f.given = append(all, matches{inBase, inNow, m}), v, append(f.given, given[i])
		} else if i == 0 && s.first != nil {
			isText = false
		}
	}
	if !isText {
		return f, false
	}
	f.base, f.now, f.places = know.split(s.base), know.split(s.now), inNow.places
	if inNow.none {
		f.places = []place{{0, len(f.base), 0, len(f.now)}}
	}
	if know.lacked {
		return f, true
	}

	f.baseNow, f.nowBase = inNow.of(len(f.base)), inNow.flip().of(len(f.now))
	if s.was != nil {
		f.baseWas, f.nowWas = inWas.of(len(f.base)), wasNow.flip().of(len(f.now))
	}
	in := func(v version) []int {
		m, ok := know.match(v, s.now)
		m.none = m.none || !ok
		return m.flip().of(len(f.now))
	}
	f.again = make([]bool, len(f.now))
	if len(s.out) > 0 {
		began, known := in(s.had[0]), make([]bool, len(f.now))
		for n, v := range slices.Backward(s.out) {
			was := in(v)
			for i := range f.again {
				if !known[i] && was[i] >= 0 {
					known[i], f.again[i] = true, s.lost[n] && began[i] >= 0
				}
			}
		}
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

// did reports whether the copy has changed a line at one of these moments. What it
// had before it first was as in the base does not count.
func did[T any](had []T, changed func(T) bool) bool {
	since := slices.IndexFunc(had, func(h T) bool { return !changed(h) })
	return slices.ContainsFunc(had[since+1:], changed)
}

// undone reports whether a hand-over has changed back what the copy had changed.
// given says for each moment if it is what a hand-over made of the one before.
func undone[T any](had []T, given []bool, changed func(T) bool) bool {
	last := -1
	for i, h := range had {
		if changed(h) {
			last = i
		}
	}
	return last >= 0 && last+1 < len(had) && given[last+1]
}

func (f sides) out(i int) func(held) bool { return func(h held) bool { return h.base[i] < 0 } }
func (f sides) in(k int) func(held) bool  { return func(h held) bool { return h.now[k] >= 0 } }

// left and came report whether a line changed in the project just now.
func (f sides) left(i int) bool { return f.baseNow[i] < 0 && (f.baseWas == nil || f.baseWas[i] >= 0) }
func (f sides) came(k int) bool { return f.nowBase[k] < 0 && (f.nowWas == nil || f.nowWas[k] < 0) }

// since returns for each line of the base, and of the project, the moment from
// which on it matters what the copy had. Lines in the same place belong together:
// when the copy never changed one of them after it got that of the base, then the
// others matter since that moment too.
func (f sides) since() (since struct{ base, now []int }) {
	since.base, since.now = make([]int, len(f.base)), make([]int, len(f.now))
	for _, p := range f.places {
		from := 0
		look := func(changed func(held) bool) {
			if !did(f.had, changed) {
				from = max(from, slices.IndexFunc(f.had, func(h held) bool { return !changed(h) }))
			}
		}
		for i := p.old; i < p.old+p.olds; i++ {
			if f.left(i) {
				look(f.out(i))
			}
		}
		for k := p.new; k < p.new+p.news; k++ {
			if f.came(k) {
				look(f.in(k))
			}
		}
		for i := p.old; i < p.old+p.olds; i++ {
			since.base[i] = from
		}
		for k := p.new; k < p.new+p.news; k++ {
			since.now[k] = from
		}
	}
	return since
}

// stays decides about each line of the base.
func (f sides) stays(undo bool, since struct{ base, now []int }) []bool {
	stays := make([]bool, len(f.base))
	for i := range stays {
		switch {
		case !f.left(i):
			stays[i] = true
		case undo:
			stays[i] = !slices.ContainsFunc(f.had, f.out(i))
		default:
			stays[i] = !did(f.had[since.base[i]:], f.out(i)) || undone(f.had, f.given, f.out(i))
		}
	}
	return stays
}

// comes decides about each line of the project that is not in the base. A line that
// the copy had is only one of those that look alike.
func (f sides) comes(undo bool, since struct{ base, now []int }, stays []bool) []bool {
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
			began := undo && f.had[0].now[i] >= 0
			switch {
			case at < 0 || comes[i] || used[h.number[at]] || !f.came(i) || !began && undone(f.had, f.given, f.in(i)):
			case undo || f.again[i] || did(f.had[since.now[i]:], f.in(i)):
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
	return know.noEnd(out) == know.noEnd(was) || know.noEnd(now) == know.noEnd(was)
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
	if both.noEnd {
		return match{places: sameEnd(both.places, know.split(old), know.split(new))}, true
	}
	return match{places: both.places}, true
}

// sameEnd takes a line out of the last place where two versions differ, if the only
// difference is that it has no end in one of them. For git these are two lines.
func sameEnd(places []place, old, new []string) []place {
	last := places[len(places)-1]
	if last.old+last.olds > len(old) || last.new+last.news > len(new) {
		return places // the texts are not there yet
	}
	a, b := old[last.old:last.old+last.olds], new[last.new:last.new+last.news]
	if len(a) == 0 || len(b) == 0 {
		return places
	}
	i, k := len(a)-1, len(b)-1
	if at := slices.Index(b, a[i]+"\n"); at >= 0 {
		k = at
	} else if i = slices.Index(a, b[k]+"\n"); i < 0 {
		return places
	}
	places = slices.Clone(places[:len(places)-1])
	for _, p := range []place{
		{last.old, i, last.new, k},
		{last.old + i + 1, last.olds - i - 1, last.new + k + 1, last.news - k - 1},
	} {
		if p.olds > 0 || p.news > 0 {
			places = append(places, p)
		}
	}
	return places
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
