package worktree

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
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
	return r.each(files, a, b, func(know *reader, a, b []delta) delta {
		return know.sharedIn(a, b, never[a[0].path])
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
	return r.each(files, a, b, func(know *reader, a, b []delta) delta { return know.lastIn(a, b, mine, theirs) })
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
func (r repo) each(files string, a, b map[string][]delta, f func(know *reader, a, b []delta) delta) (string, error) {
	var both []string
	for path := range a {
		if b[path] != nil {
			both = append(both, path)
		}
	}
	know := &reader{repo: r}
	now := make([]delta, len(both))
	err := know.all(len(both), func(i int) {
		delete(know.made, both[i])
		now[i] = f(know, a[both[i]], b[both[i]])
	})
	if err != nil {
		return "", err
	}
	ids, err := r.store(know.made)
	if err != nil {
		return "", err
	}
	fix := ""
	for _, d := range now {
		if id, ok := ids[d.path]; ok {
			d.newID = id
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
func (know *reader) sharedIn(mine, theirs, not []delta) delta {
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
			return d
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
	return know.rewritten(same, fix)
}

// lastIn is lastShared for one file.
func (know *reader) lastIn(a, b []delta, mine, theirs []moment) delta {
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
	return know.rewritten(now, fix)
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
	return r.each(files, goes, back, func(know *reader, goes, back []delta) delta {
		was, is, d := know.lacks(goes[0]), know.lacks(goes[1]), back[0]
		// A new file that has more lines now still has these.
		maps.DeleteFunc(is, func(at string, _ bool) bool { return was[at] || !lined(d) && strings.HasSuffix(at, "+") })
		same := d
		same.new, same.newID = d.old, d.oldID
		lines := know.edits(d)
		switch {
		case len(is) == 0:
			return same
		case is[whole] || !lined(d) || len(lines) == 0:
			return d
		}
		fix := edits{}
		for at, text := range lines {
			if is[at] {
				fix[at] = text
			}
		}
		return know.rewritten(same, fix)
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

// reader has what git says about the lines of files. A git for each file would take
// minutes when there are hundreds. So a question without an answer is noted, and
// counts as nothing until all the questions go to one git, see all.
type reader struct {
	repo   repo
	known  map[string]edits  // by the ids of two versions
	texts  map[string]string // by id
	pairs  map[string]delta  // to ask about
	ids    map[string]bool   // to ask for
	lacked bool              // something since this was last set to false
	made   map[string]string // new texts, by the name of the file
}

// all works out n things. It does those again for which something was missing, once
// that is there.
func (r *reader) all(n int, f func(i int)) error {
	var todo []int
	for i := range n {
		todo = append(todo, i)
	}
	for len(todo) > 0 {
		var again []int
		for _, i := range todo {
			r.lacked = false
			if f(i); r.lacked {
				again = append(again, i)
			}
		}
		if err := r.fetch(); err != nil {
			return err
		}
		todo = again
	}
	return nil
}

func (r *reader) fetch() error {
	if len(r.pairs) > 0 {
		found, err := r.repo.compared(r.pairs)
		if err != nil {
			return err
		}
		if r.known == nil {
			r.known = map[string]edits{}
		}
		maps.Copy(r.known, found)
		r.pairs = nil
	}
	if len(r.ids) > 0 {
		found, err := r.repo.blobs(slices.Collect(maps.Keys(r.ids)))
		if err != nil {
			return err
		}
		if r.texts == nil {
			r.texts = map[string]string{}
		}
		maps.Copy(r.texts, found)
		r.ids = nil
	}
	return nil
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
		return !r.lacked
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
	if !lined(d) {
		return nil
	}
	lines := edits{}
	if d.newID != d.oldID {
		var ok bool
		if lines, ok = r.known[d.pair()]; !ok {
			if r.pairs == nil {
				r.pairs = map[string]delta{}
			}
			r.pairs[d.pair()], r.lacked = d, true
			return nil
		}
	}
	if d.new != d.old {
		lines = maps.Clone(lines)
		lines[permission] = d.new
	}
	return lines
}

// pair is a name for two versions of a file.
func (d delta) pair() string { return d.oldID + "-" + d.newID }

// compared returns the edits between many pairs of versions. One git reads them all,
// as the files of two trees that are made for this. A file that is not text has no
// lines.
func (r repo) compared(pairs map[string]delta) (map[string]edits, error) {
	all, old, new := map[string]edits{}, "", ""
	for name, d := range pairs {
		all[name] = edits{}
		old += "100644 blob " + d.oldID + "\t" + name + "\n"
		new += "100644 blob " + d.newID + "\t" + name + "\n"
	}
	from, err := r.do(old, "mktree")
	if err != nil {
		return nil, err
	}
	to, err := r.do(new, "mktree")
	if err != nil {
		return nil, err
	}
	out, err := r.ask("diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames", "--no-relative", "--src-prefix=", "--dst-prefix=",
		"--unified=0", "--inter-hunk-context=0", strings.TrimSpace(from), strings.TrimSpace(to), "--")
	if err != nil {
		return nil, err
	}
	// No line of a file begins like this one, because each has a sign before it.
	const begins = "diff --git "
	for part := range strings.SplitSeq("\n"+out, "\n"+begins) {
		name, _, _ := strings.Cut(part, " ")
		if all[name] == nil {
			continue
		}
		if all[name], err = editsIn(part + "\n"); err != nil { // the split took it
			return nil, err
		}
	}
	return all, nil
}

// editsIn reads what git says about one file.
//
// git shows lines that are next to each other as one change. Here each line
// counts for itself, because the other side may have only a part of it.
func editsIn(patch string) (edits, error) {
	all := edits{}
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
	for l := range strings.Lines(patch) {
		switch {
		case strings.HasPrefix(l, "@@ -"):
			flush()
			in = true
			n, _, _ := strings.Cut(l[4:], " ")
			n, _, _ = strings.Cut(n, ",")
			var err error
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

// rewritten returns a change with more edits to its result, which is in made then.
// When a line without an end would come before another one, it leaves the lines as
// they are.
func (r *reader) rewritten(d delta, fix edits) delta {
	if mode, ok := fix[permission]; ok {
		d.new = mode
		delete(fix, permission)
	}
	if len(fix) == 0 {
		return d
	}
	text, ok := r.texts[d.newID]
	if !ok {
		if r.ids == nil {
			r.ids = map[string]bool{}
		}
		r.ids[d.newID], r.lacked = true, true
		return d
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
			return d
		}
	}
	if r.made == nil {
		r.made = map[string]string{}
	}
	r.made[d.path] = strings.Join(out, "")
	return d
}

// blobs reads many files that git has, by id.
func (r repo) blobs(ids []string) (map[string]string, error) {
	out, err := r.do(strings.Join(ids, "\n")+"\n", "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	all := map[string]string{}
	for range ids {
		about, rest, _ := strings.Cut(out, "\n")
		f := strings.Fields(about) // the id, the kind and the size
		size := -1
		if len(f) == 3 {
			size, _ = strconv.Atoi(f[2])
		}
		if size < 0 || size >= len(rest) {
			return nil, fmt.Errorf("git answered something unexpected: %q", about)
		}
		all[f[0]], out = rest[:size], rest[size+1:]
	}
	return all, nil
}

// store gives git many texts, and returns their ids under the same names.
func (r repo) store(texts map[string]string) (map[string]string, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	dir, err := os.MkdirTemp("", "potluck-lines-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	var names []string
	list := ""
	for name, text := range texts {
		p := filepath.Join(dir, strconv.Itoa(len(names)))
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			return nil, err
		}
		names = append(names, name)
		list += p + "\n"
	}
	out, err := r.do(list, "hash-object", "-w", "--no-filters", "--stdin-paths")
	if err != nil {
		return nil, err
	}
	ids := strings.Fields(out)
	if len(ids) != len(names) {
		return nil, fmt.Errorf("git stored %d of %d files", len(ids), len(names))
	}
	all := map[string]string{}
	for i, name := range names {
		all[name] = ids[i]
	}
	return all, nil
}
