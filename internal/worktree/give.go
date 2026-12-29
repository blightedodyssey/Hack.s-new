package worktree

import (
	"cmp"
	"slices"
	"strings"
)

// Work is what an agent has done since its copy was made, to hand it to another
// one.
type Work struct {
	Change
	had  []moment // what the copy it comes from had until then, see had.go
	stay []string // files that don't go along, see Without
}

// Without returns the work without some of its files.
func (w Work) Without(paths []string) (Work, error) {
	c, err := w.Change.Without(paths)
	return Work{c, w.had, append(slices.Clone(w.stay), paths...)}, err
}

// Fitting is as with a Change.
func (w Work) Fitting(dir string) (Work, []string, error) {
	hidden, err := w.hidden(dir)
	if err != nil || len(hidden) == 0 {
		return w, nil, err
	}
	rest, err := w.Without(hidden)
	return rest, rest.lacks(w.Change), err
}

// Work reads it, and notes that it went out. See had.go.
func (t Tree) Work() (Work, error) {
	r, err := t.open()
	if err != nil {
		return Work{}, err
	}
	if t, err = t.counts(r); err != nil {
		return Work{}, err
	}
	c, err := t.compare(r, cmp.Or(t.First, t.Base))
	if err == nil {
		err = c.read(r)
	}
	if err != nil {
		return Work{Change: c}, err
	}
	project, err := open(t.Root)
	if err != nil {
		return Work{Change: c}, err
	}
	noting.Lock()
	defer noting.Unlock()
	id, err := t.has(project, moment{files: c.To})
	if err != nil {
		return Work{Change: c}, err
	}
	if err := r.update(refs{t.hadRef(): id}); err != nil {
		return Work{Change: c}, err
	}
	had, err := t.had(project)
	return Work{Change: c, had: had}, err
}

// Give puts what another agent handed over into this copy: only what is new here,
// and also what the other one has taken out of the work of this one. It fits or
// not, as with Put.
//
// allow is as with Keep. What it gets can be more or less than Work has shown.
//
// It is noted last. If the computer stops before that, the files are there and
// count as this agent's own work.
func (t Tree) Give(w Work, allow func(Change) error) error {
	r, err := open(t.Root)
	if err != nil {
		return err
	}
	noting.Lock()
	defer noting.Unlock()
	if t, err = t.counts(r); err != nil {
		return err
	}
	f, err := t.fits(r, w)
	if err == nil {
		err = f.ask(allow)
	}
	if err != nil {
		return err
	}
	done, err := f.write()
	if err != nil {
		return err
	}
	if err := t.took(r, w, f.change, done); err != nil {
		return Halfway{err}
	}
	return nil
}

// Gets returns what Give would do in this copy now, as Into does.
func (t Tree) Gets(w Work) (Change, error) {
	r, err := open(t.Root)
	if err != nil {
		return Change{}, err
	}
	noting.Lock()
	defer noting.Unlock()
	if t, err = t.counts(r); err != nil {
		return Change{}, err
	}
	f, err := t.fits(r, w)
	return f.goesOr(w.Change, err)
}

func (t Tree) fits(r repo, w Work) (f fitted, err error) {
	had, err := t.had(r)
	if err != nil {
		return f, err
	}
	common, err := r.lastShared(w.From, w.had, had)
	if err != nil {
		return f, err
	}
	c := w.Change
	if c.From, err = r.commit(common, "What two copies have in common"); err != nil {
		return f, err
	}
	if err := c.list(r); err != nil {
		return f, err
	}
	if c, err = c.without(r, w.stay); err != nil {
		return f, err
	}
	if c.like, err = t.like(r, c.From); err != nil {
		return f, err
	}
	return fit(t.Path, c)
}

// took notes what the copy has after a change of another agent came in. The
// project can have some of it already.
func (t Tree) took(r repo, w Work, c Change, done written) error {
	project, err := r.snapshot(t.Base)
	if err != nil {
		return err
	}
	// This agent may have changed a file that the other one has made. Then it had
	// both: that file as it came, and then with what it did there itself.
	var came strings.Builder
	went := setOf(c.paths())
	for _, d := range w.deltas {
		if d.old == absent && went[d.path] {
			came.WriteString(d.after())
		}
	}
	since := w.had[len(w.had)-1].at
	now := []moment{{files: done.was}, {files: done.then, given: since}}
	if came.Len() > 0 {
		as, err := r.edited(done.then, came.String())
		if err != nil {
			return err
		}
		now = []moment{{files: done.was}, {files: as, given: since}, {files: done.then}}
	}
	base, err := r.onTo(t.Base, now, project.tree, "")
	if err != nil {
		return err
	}
	id, err := t.has(r, now...)
	if err != nil {
		return err
	}
	return r.update(refs{t.ref(): base, t.hadRef(): id})
}
