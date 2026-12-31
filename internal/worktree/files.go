package worktree

import "strings"

// Now is git's id of all files in the project as they are now, also what is not
// committed, but for those that git ignores. The same files have the same one.
func Now(root string) (string, error) {
	id, err := Start(root)
	if err != nil {
		return "", err
	}
	r, err := open(root)
	if err != nil {
		return "", err
	}
	return r.resolve(id + "^{tree}")
}

// Files returns these files: each with an id that is the same as long as its contents
// are.
func Files(root string) (map[string]string, error) {
	id, err := Now(root)
	if err != nil {
		return nil, err
	}
	return FilesOf(root, id)
}

// FilesOf returns the same for a version of the project or of a copy.
func FilesOf(root, version string) (map[string]string, error) {
	r, err := listing(root)
	if err != nil {
		return nil, err
	}
	out, err := r.ask("ls-tree", "-r", "-z", version)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for l := range strings.SplitSeq(out, "\x00") {
		if id, path, ok := strings.Cut(l, "\t"); ok {
			files[path] = id
		}
	}
	return files, nil
}

// Touched names the files that differ in the copy from what it began with.
func (t Tree) Touched() ([]string, error) {
	now, err := t.Version()
	if err != nil {
		return nil, err
	}
	first := t.First
	if first == "" {
		first = t.Base
	}
	added, others, err := t.Between(first, now)
	return append(added, others...), err
}
