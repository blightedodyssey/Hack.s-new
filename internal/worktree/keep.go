package worktree

import "errors"

// Kept is what a keep did.
type Kept struct {
	Tree  Tree  // the copy with its new starting point
	Files int   // how many files changed in the project. The rest was like that already
	After error // the files are in place, but the copy could not be marked as kept
}

// Keep puts exactly this change into the project, and notes that. Anything
// the agent did after the change was read still counts as new. The error is
// that of Put.
//
// allow gets what of the change is not in the project yet, as it is now, and with
// an error of its nothing is written.
//
// The files move first. If the computer stops before the copy is marked, its
// work counts as new, and nothing of it gets deleted.
//
// Another copy can have some of this work too, see had.go.
func (t Tree) Keep(c Change, allow func(Change) error) (Kept, error) {
	r, err := open(t.Root)
	if err != nil {
		return Kept{Tree: t}, err
	}
	noting.Lock()
	defer noting.Unlock()
	now, err := t.counts(r)
	if err != nil {
		return Kept{Tree: t}, err
	}
	// What the project had of other agents' work can be out of it by now.
	if now.Base != c.From {
		return Kept{Tree: t}, errors.New("other changes were put into your folder or taken out meanwhile. Look at it again")
	}
	f, err := fit(t.Root, c)
	if err == nil {
		err = f.ask(allow)
	}
	if err != nil {
		return Kept{Tree: t}, err
	}
	w, err := f.write()
	if err != nil {
		return Kept{Tree: t}, err
	}
	k := Kept{Tree: t, Files: w.files}
	if now, err = now.kept(r, c, w); err != nil {
		k.After = err
		return k, nil
	}
	k.Tree = now
	return k, nil
}

// undoes begins the line in a new starting point that names the commit with
// the files from before the keep. The parent of that commit has the files
// from after it.
const undoes = "The files before that: "

const broughtBack = "Brought back to the project"

func (t Tree) kept(r repo, c Change, w written) (Tree, error) {
	msg, was := broughtBack, ""
	if w.files > 0 {
		then, err := r.commit(w.then, "The files after a keep")
		if err != nil {
			return t, err
		}
		if was, err = r.commit(w.was, "The files before a keep", then); err != nil {
			return t, err
		}
		msg += "\n\n" + undoes + was
	}
	// These commits don't count any more. Base as the first of them keeps the
	// whole chain back to First.
	held := []string{t.Base}
	for _, end := range c.ends {
		ok, err := r.brought(c, end, held)
		if err != nil {
			return t, err
		}
		if ok {
			held = append(held, end)
		}
	}
	base, err := r.commit(c.To, msg, append(held, was)...)
	if err != nil {
		return t, err
	}
	now, err := t.movesOn(r, w)
	if err != nil {
		return t, err
	}
	now[t.ref()] = base
	if now[t.hadRef()], err = t.has(r, moment{files: c.To}); err != nil {
		return t, err
	}
	if err := r.update(now); err != nil {
		return t, err
	}
	t.Base = base
	return t, nil
}
