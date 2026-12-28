package worktree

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
// The files move first. If the computer stops before the copy is marked, its
// work counts as new, and nothing of it gets deleted.
func (t Tree) Keep(c Change) (Kept, error) {
	w, err := deliver(t.Root, c)
	if err != nil {
		return Kept{Tree: t}, err
	}
	k := Kept{Files: w.files}
	k.Tree, k.After = t.kept(c, w)
	return k, nil
}

// undoes begins the line in a new starting point that names the commit with
// the files from before the keep. The parent of that commit has the files
// from after it.
const undoes = "The files before that: "

// took begins the line after it, with what Given was until then.
const took = "With the work of others: "

func (t Tree) kept(c Change, w written) (Tree, error) {
	r, err := open(t.Root)
	if err != nil {
		return t, err
	}
	msg, was := "Brought back to the project", ""
	if w.files > 0 {
		then, err := r.commit(w.then, "The files after a keep")
		if err != nil {
			return t, err
		}
		if was, err = r.commit(w.was, "The files before a keep", then); err != nil {
			return t, err
		}
		msg += "\n\n" + undoes + was
		if t.Given != "" {
			msg += "\n" + took + t.Given
		}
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
	base, err := r.commit(c.To, msg, append(held, was, t.Given)...)
	if err != nil {
		return t, err
	}
	if _, err := r.do("", "update-ref", t.ref(), base); err != nil {
		return t, err
	}
	t.Base = base
	if t.Given != "" { // all of that is in Base now
		t.Given = ""
		_, _ = r.do("", "update-ref", "-d", t.givenRef())
	}
	return t, nil
}
