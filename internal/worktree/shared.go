package worktree

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// moment is all files of a copy or the project at a moment.
type moment struct {
	files string // a tree or a commit
	at    int64  // when it was
}

func filesOf(all []moment) (trees []string) {
	for _, m := range all {
		trees = append(trees, m.files)
	}
	return trees
}

// shared returns some files with every change to them that is in one of mine and
// also in one of theirs. The last of mine wins. If there is a not, a change that
// these files have as well is left out.
//
// So a line that it adds is always one that both sides have. What only one side
// knows never gets in, and is still a change afterwards.
//
// Mine are in the order of time. What they have only from before they first had
// that of these files is no change of theirs: a copy that began without a line,
// and got it later, has not taken it out.
func (r repo) shared(files string, mine, theirs []string, not string) (string, error) {
	b, err := r.versions(files, theirs)
	if err != nil || len(b) == 0 {
		return files, err
	}
	a, err := r.versions(files, mine)
	if err != nil {
		return "", err
	}
	var never map[string][]delta
	if not != "" {
		if never, err = r.versions(files, []string{not}); err != nil {
			return "", err
		}
	}
	return r.each(files, a, b, func(a, b []delta) (delta, error) {
		return r.sharedIn(a, b, never[a[0].path])
	})
}

// lastShared returns some files as two copies had them the last time they had the
// same, line by line. Both sides are in the order of time. What is not in both of
// them stays as it is in the files.
//
// The time matters. When a line goes to another agent, which takes it out and
// hands that back, both had the line and both had none. Then no line is what they
// have in common, and the same line is new the next time.
func (r repo) lastShared(files string, mine, theirs []moment) (string, error) {
	b, err := r.versions(files, filesOf(theirs))
	if err != nil || len(b) == 0 {
		return files, err
	}
	a, err := r.versions(files, filesOf(mine))
	if err != nil {
		return "", err
	}
	return r.each(files, a, b, func(a, b []delta) (delta, error) { return r.lastIn(a, b, mine, theirs) })
}

// versions returns the versions of each file that is not the same in all of these
// trees. There is one for each tree, in the same order.
func (r repo) versions(files string, trees []string) (map[string][]delta, error) {
	all := map[string][]delta{}
	for i, t := range trees {
		ds, err := r.diff(files, t)
		if err != nil {
			return nil, err
		}
		for _, d := range ds {
			if all[d.path] == nil {
				same := d
				same.new, same.newID = d.old, d.oldID
				all[d.path] = slices.Repeat([]delta{same}, len(trees))
			}
			all[d.path][i] = d
		}
	}
	return all, nil
}

// each works out every file that both sides have changed.
func (r repo) each(files string, a, b map[string][]delta, f func(a, b []delta) (delta, error)) (string, error) {
	fix := ""
	for path, ds := range a {
		if b[path] == nil {
			continue
		}
		d, err := f(ds, b[path])
		if err != nil {
			return "", err
		}
		if d.new != d.old || d.newID != d.oldID {
			fix += d.after()
		}
	}
	if fix == "" {
		return files, nil
	}
	return r.edited(files, fix)
}

// version is what a file is after a change.
func (d delta) version() string { return d.new + " " + d.newID }

// from returns the change that leads from the result of another one to this one.
func (d delta) from(x delta) delta {
	d.old, d.oldID = x.new, x.newID
	return d
}

// sharedIn is shared for one file. It returns the change to it.
func (r repo) sharedIn(mine, theirs, not []delta) (delta, error) {
	know := reader{repo: r}
	in := func(all []delta, d delta) bool {
		return slices.ContainsFunc(all, func(x delta) bool { return know.within(d, x) })
	}
	same := mine[0]
	same.new, same.newID = same.old, same.oldID
	since := slices.IndexFunc(mine, func(x delta) bool { return x.version() == same.version() })
	lines := slices.IndexFunc(mine, know.lined)
	for i, d := range slices.Backward(mine) {
		if i <= since || i < len(mine)-1 && (know.lined(d) || i < lines) {
			continue
		}
		if in(theirs, d) && !in(not, d) {
			return d, know.err
		}
	}
	knows := func(all []delta, at, text string) bool {
		return slices.ContainsFunc(all, func(x delta) bool { t, ok := know.edits(x)[at]; return ok && t == text })
	}
	fix := edits{}
	for i, d := range mine {
		for at, text := range know.edits(d) {
			since := slices.IndexFunc(mine, func(x delta) bool { _, other := know.edits(x)[at]; return know.lined(x) && !other })
			if i > since && knows(theirs, at, text) && !knows(not, at, text) {
				fix[at] = text
			}
		}
	}
	if know.err != nil {
		return same, know.err
	}
	return r.rewritten(same, fix)
}

// lastIn is lastShared for one file.
func (r repo) lastIn(a, b []delta, mine, theirs []moment) (delta, error) {
	// latest finds what both sides had, and says since when they no longer did.
	latest := func(a, b map[string]int64) (value string, at int64) {
		at = -1
		for v, x := range a {
			if y, ok := b[v]; ok && min(x, y) > at {
				value, at = v, min(x, y)
			}
		}
		return value, at
	}
	when := func(ds []delta, all []moment, value func(delta) (string, bool)) map[string]int64 {
		last := map[string]int64{}
		for i, d := range ds {
			if v, ok := value(d); ok {
				last[v] = max(last[v], all[i].at)
			}
		}
		return last
	}

	whole := func(d delta) (string, bool) { return d.version(), true }
	now := a[0]
	now.new, now.newID = now.old, now.oldID
	if v, at := latest(when(a, mine, whole), when(b, theirs, whole)); at >= 0 {
		now.new, now.newID, _ = strings.Cut(v, " ")
	}

	// From there on, each line by itself.
	know := reader{repo: r}
	places := map[string]bool{}
	for _, d := range b {
		for at := range know.edits(d.from(now)) {
			places[at] = true
		}
	}
	fix := edits{}
	for p := range places {
		line := func(d delta) (string, bool) {
			d = d.from(now)
			text, changed := know.edits(d)[p]
			if !changed {
				return "", lined(d)
			}
			return "+" + text, true
		}
		if v, _ := latest(when(a, mine, line), when(b, theirs, line)); v != "" {
			fix[p] = v[1:]
		}
	}
	if know.err != nil {
		return now, know.err
	}
	return r.rewritten(now, fix)
}

// edits is what a change does to the lines of a file. Under the number of a line
// is what it becomes, which is nothing for one that goes. Under the number with a
// plus is what comes after it. The permission has a place too.
type edits map[string]string

const permission = "permission"

// leaving returns some files without what goes away between two states of the
// project. There it has the older version, of what the copy began with.
func (r repo) leaving(files, older, before, after string) (string, error) {
	goes, err := r.versions(files, []string{before, after})
	if err != nil {
		return "", err
	}
	back, err := r.versions(files, []string{older})
	if err != nil {
		return "", err
	}
	return r.each(files, goes, back, func(goes, back []delta) (delta, error) {
		know := reader{repo: r}
		was, is, d := know.lacks(goes[0]), know.lacks(goes[1]), back[0]
		// A new file that has more lines now still has these.
		maps.DeleteFunc(is, func(at string, _ bool) bool { return was[at] || !lined(d) && strings.HasSuffix(at, "+") })
		same := d
		same.new, same.newID = d.old, d.oldID
		lines := know.edits(d)
		switch {
		case know.err != nil || len(is) == 0:
			return same, know.err
		case is[whole] || !lined(d) || len(lines) == 0:
			return d, nil
		}
		fix := edits{}
		for at, text := range lines {
			if is[at] {
				fix[at] = text
			}
		}
		return r.rewritten(same, fix)
	})
}

// whole is the place of all lines at once.
const whole = "all"

// lacks returns the places of a file whose lines are not in another version.
func (r *reader) lacks(x delta) map[string]bool {
	at := map[string]bool{}
	switch lines := r.edits(x); {
	case x.old == x.new && x.oldID == x.newID:
	case !lined(x) || len(lines) == 0:
		at[whole] = true
	default:
		for p := range lines {
			at[p] = true
		}
	}
	return at
}

// lined reports whether both sides of a change are usual files. Others have no
// lines that could be compared.
func lined(d delta) bool {
	return strings.HasPrefix(d.old, "100") && strings.HasPrefix(d.new, "100")
}

// reader keeps what it has found out, because the same versions come again.
type reader struct {
	repo repo
	all  map[string]edits
	err  error
}

// within reports whether one version of a file is another one, or a new file that
// has more lines there.
func (r *reader) within(d, x delta) bool {
	if d.version() == x.version() {
		return true
	}
	if more := x.from(d); d.old == absent && r.lined(more) {
		for at := range r.edits(more) {
			if !strings.HasSuffix(at, "+") {
				return false
			}
		}
		return r.err == nil
	}
	return false
}

// contains reports whether a change to a file has all of another one to the same
// version of it.
func (r *reader) contains(x, d delta) bool {
	if r.within(d, x) {
		return true
	}
	if !r.lined(d) || !r.lined(x) {
		return false
	}
	has := r.edits(x)
	for at, text := range r.edits(d) {
		if now, ok := has[at]; !ok || now != text {
			return false
		}
	}
	return true
}

// lined reports whether a change can be told line by line.
func (r *reader) lined(d delta) bool {
	return lined(d) && (d.oldID == d.newID || len(r.edits(d)) > 0)
}

func (r *reader) edits(d delta) edits {
	if !lined(d) || r.err != nil {
		return nil
	}
	key := d.oldID + d.version()
	e, ok := r.all[key]
	if !ok {
		e, r.err = r.repo.edits(d)
		if r.all == nil {
			r.all = map[string]edits{}
		}
		r.all[key] = e
	}
	return e
}

// edits reads one. A file that is not text has no lines.
//
// git shows lines that are next to each other as one change. Here each line
// counts for itself, because the other side may have only a part of it.
func (r repo) edits(d delta) (edits, error) {
	all := edits{}
	if d.new != d.old {
		all[permission] = d.new
	}
	if d.newID == d.oldID {
		return all, nil
	}
	out, err := r.ask("diff", "--no-ext-diff", "--no-textconv", "--no-color", "--unified=0", "--inter-hunk-context=0", d.oldID, d.newID)
	if err != nil {
		return nil, err
	}
	var old, new []string
	at := 0
	flush := func() {
		for i := range old {
			all[strconv.Itoa(at+i)] = ""
			if i < len(new) {
				all[strconv.Itoa(at+i)] = new[i]
			}
		}
		if len(new) > len(old) {
			all[strconv.Itoa(at+max(len(old)-1, 0))+"+"] = strings.Join(new[len(old):], "")
		}
		old, new = nil, nil
	}
	in := false
	last := &old
	for l := range strings.Lines(out) {
		switch {
		case strings.HasPrefix(l, "@@ -"):
			flush()
			in = true
			n, _, _ := strings.Cut(l[4:], " ")
			n, _, _ = strings.Cut(n, ",")
			if at, err = strconv.Atoi(n); err != nil {
				return nil, err
			}
		case !in:
		case l[0] == '-':
			old, last = append(old, l[1:]), &old
		case l[0] == '+':
			new, last = append(new, l[1:]), &new
		case l[0] == '\\' && len(*last) > 0: // the line before it has no end
			end := &(*last)[len(*last)-1]
			*end = strings.TrimSuffix(*end, "\n")
		}
	}
	flush()
	return all, nil
}

// rewritten returns a change with more edits to its result. When a line without
// an end would come before another one, it leaves the lines as they are.
func (r repo) rewritten(d delta, fix edits) (delta, error) {
	if mode, ok := fix[permission]; ok {
		d.new = mode
		delete(fix, permission)
	}
	if len(fix) == 0 {
		return d, nil
	}
	text, err := r.ask("cat-file", "blob", d.newID)
	if err != nil {
		return d, err
	}
	out := []string{fix["0+"]}
	n := 0
	for l := range strings.Lines(text) {
		n++
		at := strconv.Itoa(n)
		if now, ok := fix[at]; ok {
			l = now
		}
		out = append(out, l, fix[at+"+"])
	}
	out = slices.DeleteFunc(out, func(l string) bool { return l == "" })
	for i, l := range out {
		if i < len(out)-1 && !strings.HasSuffix(l, "\n") {
			return d, nil
		}
	}
	id, err := r.do(strings.Join(out, ""), "hash-object", "-w", "--no-filters", "--stdin")
	d.newID = strings.TrimSpace(id)
	return d, err
}
