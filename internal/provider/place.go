package provider

import (
	"os"
	"path/filepath"
	"strings"
)

// Place writes a file's name the way a person can judge it in an approval:
// short when the file is inside the agent's own folder, and in full, with a
// remark, when it is not. Links are followed first, because a link inside
// the folder can lead anywhere.
func Place(dir, file string) (name, remark string) {
	if file == "" {
		return "", ""
	}
	full := whole(dir, file)
	real, root := follow(full), follow(dir)
	if real == root {
		return real, ""
	}
	if rel, err := filepath.Rel(root, real); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
		if strings.HasPrefix(rel, "~") { // or it would read like the person's home folder
			rel = "./" + rel
		}
		return rel, ""
	}
	if real != filepath.Clean(full) {
		return filepath.Clean(full), "This is a link to " + real + ", outside this agent's folder."
	}
	return real, "This is outside this agent's folder."
}

// Replaced reads the file that a new one would take the place of, if there is
// one. The tools don't mention it when they ask.
func Replaced(dir, file string) (old, remark string) {
	file = whole(dir, file)
	fi, err := os.Stat(file)
	if err != nil {
		return "", ""
	}
	remark = "There is already a file with this name. It would be replaced."
	if fi.Mode().IsRegular() && fi.Size() < 1<<20 {
		if b, err := os.ReadFile(file); err == nil {
			return string(b), remark
		}
	}
	return "", remark + " What is in it now can't be shown."
}

// whole is the full path of a file. Tools name files from the agent's folder,
// or from the home folder with ~.
func whole(dir, file string) string {
	if file == "~" || strings.HasPrefix(file, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, file[1:])
		}
	}
	if filepath.IsAbs(file) {
		return file
	}
	return filepath.Join(dir, file)
}

// follow resolves the links in the part of a path that exists.
func follow(path string) string {
	path = filepath.Clean(path)
	rest := ""
	for p := path; ; {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(r, rest)
		}
		up := filepath.Dir(p)
		if up == p {
			return path
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = up
	}
}
