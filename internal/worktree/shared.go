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
	given int64  // by another agent right after the moment before. It is when that one had it
}

func filesOf(all []moment) (trees []string) {
	for _, m := range all {
		trees = append(trees, m.files)
	}
	return trees
}

// lastShared returns some files as two copies had them the last time they had the
// same, line by line. Both sides are in the order of time. What is not in both of
// them stays as it is in the files.
//
// The time matters. When a line goes to another agent, which takes it out and
// hands that back, both had the line and both had none. Then no line is what they
// have in common, and the same line is new the next time.
//
// What a copy had while a hand-over was on its way to it is no such time, as the
// other one had it by then.
func (r repo) lastShared(files string, mine, theirs []moment) (string, error) {
	mine, theirs = withoutBefore(mine, theirs), withoutBefore(theirs, mine)
	b, err := r.versions(files, filesOf(theirs))
	if err != nil || len(b) == 0 {
		return files, err
	}
	a, err := r.versions(files, filesOf(mine))
	if err != nil {
		return "", err
	}
	var both []string
	for path := range a {
		if b[path] != nil {
			both = append(both, path)
		}
	}
	return r.each(files, both, func(know *reader, path string) delta { return know.lastIn(a[path], b[path], mine, theirs) })
}

// withoutBefore leaves out what a copy had between the moment when another agent
// had a hand-over, and the one when it came. What it handed to the other one in
// that time stays.
func withoutBefore(all, others []moment) (list []moment) {
	for i, m := range all {
		onItsWay := slices.ContainsFunc(all[i+1:], func(later moment) bool { return later.given > 0 && later.given <= m.at })
		if !onItsWay || slices.ContainsFunc(others, func(o moment) bool { return o.given == m.at }) {
			list = append(list, m)
		}
	}
	return list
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

// each works out some files of a tree, and returns it with these changes.
func (r repo) each(files string, paths []string, f func(know *reader, path string) delta) (string, error) {
	know := &reader{repo: r}
	now := make([]delta, len(paths))
	err := know.all(len(paths), func(i int) {
		delete(know.made, paths[i])
		now[i] = f(know, paths[i])
	})
	if err != nil {
		return "", err
	}
	ids, err := r.store(know.made)
	if err != nil {
		return "", err
	}
	var fix strings.Builder
	for _, d := range now {
		if id, ok := ids[d.path]; ok {
			d.newID = id
		}
		if d.new != d.old || d.newID != d.oldID {
			fix.WriteString(d.after())
		}
	}
	if fix.Len() == 0 {
		return files, nil
	}
	return r.edited(files, fix.String())
}

// version is what a file is after a change.
func (d delta) version() string { return d.new + " " + d.newID }

// from returns the change that leads from the result of another one to this one.
func (d delta) from(x delta) delta {
	d.old, d.oldID = x.new, x.newID
	return d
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
	known  map[string]compare // by the ids of two versions
	texts  map[string]string  // by id
	pairs  map[string]delta   // to ask about
	ids    map[string]bool    // to ask for
	lacked bool               // something since this was last set to false
	made   map[string]string  // new texts, by the name of the file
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
			r.known = map[string]compare{}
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

func (r *reader) edits(d delta) edits {
	if !lined(d) {
		return nil
	}
	lines := edits{}
	if d.newID != d.oldID {
		both, ok := r.compare(d)
		if !ok {
			return nil
		}
		lines = both.edits
	}
	if d.new != d.old {
		lines = maps.Clone(lines)
		lines[permission] = d.new
	}
	return lines
}

// compare is what git says about two versions of a file. Without places the file is
// not text.
type compare struct {
	edits  edits
	places []place
	noEnd  bool // a line without an end is among these edits
}

func (r *reader) compare(d delta) (both compare, ok bool) {
	if both, ok = r.known[d.pair()]; !ok {
		if r.pairs == nil {
			r.pairs = map[string]delta{}
		}
		r.pairs[d.pair()], r.lacked = d, true
	}
	return both, ok
}

// text returns a version of a file.
func (r *reader) text(id string) (text string, ok bool) {
	if text, ok = r.texts[id]; !ok {
		if r.ids == nil {
			r.ids = map[string]bool{}
		}
		r.ids[id], r.lacked = true, true
	}
	return text, ok
}

// pair is a name for two versions of a file.
func (d delta) pair() string { return d.oldID + "-" + d.newID }

// compared returns the edits between many pairs of versions. One git reads them all,
// as the files of two trees that are made for this. A file that is not text has no
// lines.
func (r repo) compared(pairs map[string]delta) (map[string]compare, error) {
	all := map[string]compare{}
	var old, new strings.Builder // there can be many thousands
	for name, d := range pairs {
		all[name] = compare{}
		old.WriteString("100644 blob " + d.oldID + "\t" + name + "\n")
		new.WriteString("100644 blob " + d.newID + "\t" + name + "\n")
	}
	from, err := r.do(old.String(), "mktree")
	if err != nil {
		return nil, err
	}
	to, err := r.do(new.String(), "mktree")
	if err != nil {
		return nil, err
	}
	out, err := r.ask("diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames", "--no-relative", "--src-prefix=", "--dst-prefix=",
		"--diff-algorithm=default", "--unified=0", "--inter-hunk-context=0", strings.TrimSpace(from), strings.TrimSpace(to), "--")
	if err != nil {
		return nil, err
	}
	// No line of a file begins like this one, because each has a sign before it.
	const begins = "diff --git "
	for part := range strings.SplitSeq("\n"+out, "\n"+begins) {
		name, _, _ := strings.Cut(part, " ")
		if _, ours := pairs[name]; !ours {
			continue
		}
		if all[name], err = placesIn(part + "\n"); err != nil { // the split took it
			return nil, err
		}
	}
	return all, nil
}

// placesIn reads what git says about one file.
//
// git shows lines that are next to each other as one change. Among the edits each
// line counts for itself, because the other side may have only a part of it.
func placesIn(patch string) (both compare, err error) {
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
			p, err := placeIn(l)
			if err != nil {
				return compare{}, err
			}
			both.places = append(both.places, p)
			at = p.old
			if p.olds > 0 {
				at++
			}
		case !in:
		case l[0] == '-':
			old, last = append(old, l[1:]), &old
		case l[0] == '+':
			new, last = append(new, l[1:]), &new
		case l[0] == '\\' && len(*last) > 0: // the line before it has no end
			both.noEnd = true
			end := &(*last)[len(*last)-1]
			*end = strings.TrimSuffix(*end, "\n")
		}
	}
	flush()
	both.edits = all
	return both, nil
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
	text, ok := r.text(d.newID)
	if !ok {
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
	r.make(d.path, out)
	return d
}

// make gives a file new lines.
func (r *reader) make(path string, lines []string) {
	if r.made == nil {
		r.made = map[string]string{}
	}
	r.made[path] = strings.Join(lines, "")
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
	dir, err := os.MkdirTemp("", "borderline-lines-*")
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
