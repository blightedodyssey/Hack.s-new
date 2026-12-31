package worktree

// Version is git's id of all files in the copy as they are now, but for those that
// git ignores. The same files have the same one.
func (t Tree) Version() (string, error) {
	r, err := t.open()
	if err != nil {
		return "", err
	}
	if t, err = t.counts(r); err != nil {
		return "", err
	}
	like, err := t.like(r)
	if err != nil {
		return "", err
	}
	s, err := r.snapshot(like)
	return s.tree, err
}

// Between names the files that differ between two versions: those that only the
// second one has, and all others.
func (t Tree) Between(from, to string) (added, others []string, err error) {
	r, err := open(t.Root)
	if err != nil || from == to {
		return nil, nil, err
	}
	ds, err := r.diff(from, to)
	for _, d := range ds {
		if d.status == 'A' {
			added = append(added, d.path)
		} else {
			others = append(others, d.path)
		}
	}
	return added, others, err
}
