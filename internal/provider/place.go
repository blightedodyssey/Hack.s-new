package provider

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// signInName is how files are called that hold a sign-in or a key. Rule 2 says
// that nothing opens them, so a question never shows what is in one, also
// inside the agent's folder: the question is on screen before anybody said yes.
var signInName = regexp.MustCompile(`(?i)(^|/)(\.env[^/]*|\.netrc|\.npmrc|\.pypirc|\.git-credentials|\.pgpass|\.?credentials[^/]*|auth\.json|hosts\.yml|id_(rsa|ecdsa|ed25519|dsa)[^/]*|[^/]*oauth[^/]*token[^/]*)$|\.(pem|key|p12|pfx)$|(^|/)\.(ssh|aws|gnupg|password-store|gemini|kube|docker)/`)

// Place writes a file's name the way a person can judge it in an approval:
// short when the file is inside the agent's own folder, and in full, with a
// remark, when it is not. Links are followed first, because a link inside
// the folder can lead anywhere.
//
// After a link, ".." means another folder to the system than in the text of the
// path. A tool can go by either, so a file that depends on it has both named.
func Place(dir, file string) (name, remark string) {
	name, remark, _ = CheckPath(dir, file)
	return name, remark
}

// CheckPath also returns a short warning for the part that stays on screen.
func CheckPath(dir, file string) (name, remark, warning string) {
	if file == "" {
		return "", "", ""
	}
	full := whole(dir, file)
	root, _ := follow(dir)
	real, ok := follow(filepath.Clean(full))
	other, okToo := follow(full)
	switch {
	case !ok && !okToo:
		return filepath.Clean(full), "It leads through too many links to tell which file it means. They may go round in a circle.", "Check the file path"
	case !ok:
		real = other // nothing can be written the other way
	case !okToo:
		other = real
	}
	name, remark = seen(root, filepath.Clean(full), real)
	if remark != "" {
		warning = "Outside this agent's folder"
	}
	if other != real {
		if warning == "" {
			warning = "Check the file path"
		}
		remark = strings.TrimSpace(remark + "\nIt has \"..\" after a link, so it can also mean " + other + ".")
	}
	return name, remark, warning
}

// seen names the file that a path really leads to, as seen from the folder root.
func seen(root, path, real string) (name, remark string) {
	if real == root {
		return real, ""
	}
	if rel, err := filepath.Rel(root, real); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
		if strings.HasPrefix(rel, "~") { // or it would read like the person's home folder
			rel = "./" + rel
		}
		return rel, ""
	}
	if real != path {
		return path, "This is a link to " + real + ", outside this agent's folder."
	}
	return real, "This is outside this agent's folder."
}

// Replaced reads the file that a new one would take the place of, if there is
// one. The tools don't mention it when they ask.
func Replaced(dir, file string) (old, remark string) {
	file = whole(dir, file)
	fi, err := os.Stat(file)
	clean, errToo := os.Stat(filepath.Clean(file)) // see Place
	switch {
	case err != nil && errToo != nil:
		return "", ""
	case err != nil:
		file, fi = filepath.Clean(file), clean
	}
	remark = "There is already a file with this name. It would be replaced."
	two := err == nil && errToo == nil && !os.SameFile(fi, clean)
	if two {
		return "", remark + " What is in it now can't be shown."
	}
	// What lies outside the agent's folder is the person's, such as the sign-ins
	// of the tools, and an agent can ask to write anywhere. So it is never read.
	root, _ := follow(dir)
	if real, ok := follow(file); !ok {
		return "", remark + " What is in it now can't be shown."
	} else if _, outside := seen(root, file, real); outside != "" {
		return "", remark + " It is outside this agent's folder, so what is in it is not shown."
	}
	if signInName.MatchString(filepath.ToSlash(file)) {
		return "", remark + " It can hold a sign-in or a key, so what is in it is not shown."
	}
	if fi.Mode().IsRegular() && fi.Size() < 1<<20 {
		if b, err := os.ReadFile(file); err == nil {
			return string(b), remark
		}
	}
	return "", remark + " What is in it now can't be shown."
}

// whole is the full path of a file. Tools name files from the agent's folder,
// or from the home folder with ~. It is not cleaned, see Place.
func whole(dir, file string) string {
	if file == "~" || strings.HasPrefix(file, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return home + file[1:]
		}
	}
	if filepath.IsAbs(file) {
		return file
	}
	return dir + "/" + file
}

// follow resolves the links in a path. filepath.EvalSymlinks fails when
// something is not there yet, but a link can lead to a file that is only made by
// writing to it. It is false after more links than Linux follows.
func follow(path string) (real string, ok bool) {
	real, left := "/", strings.Split(path, "/")
	for links := 0; len(left) > 0; {
		next := filepath.Join(real, left[0]) // real has no links, so ".." is right too
		left = left[1:]
		to, err := os.Readlink(next)
		if err != nil {
			real = next // no link, or not there
			continue
		}
		if links++; links > 40 {
			return "", false
		}
		if filepath.IsAbs(to) {
			real = "/"
		}
		left = append(strings.Split(to, "/"), left...)
	}
	return real, true
}
