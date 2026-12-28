package toolfiles

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// File is a file that sets up a tool, or a script that such a file names.
type File struct {
	Name string   // relative to the folder, with slashes, and with ../ for one above it
	Hash string   // of what is in it now
	Says []string // see Says. Empty for a script that lies elsewhere in the project
}

// most is how many files are looked at. Potluck looks before every prompt.
const most = 5000

// ErrTooMany says that a folder holds more than Look goes through.
var ErrTooMany = fmt.Errorf("there are more than %d files in it that set up tools", most)

// Look finds all files that set up a tool that is started in this folder: those
// in it and in the folders above, as far as the tools go up themselves, and the
// scripts that they name. Folders below are not looked at, because a tool only
// takes them when it is started there. What lies beside the settings and starts
// nothing, such as a log or a plain text for agents, is left out.
//
// The result is good to compare with an earlier one. With an error it is not
// complete.
func Look(dir string) ([]File, error) {
	l := looker{dir: dir, seen: map[string]bool{}, kept: map[string]bool{}}
	home, _ := os.UserHomeDir()
	top := repository(dir)
	for at, up, inside := filepath.Clean(dir), "", true; ; at, up = filepath.Dir(at), up+"../" {
		for _, n := range names {
			switch {
			case n == ".mcp.json":
				// Claude Code takes the servers of every folder above.
			case !inside, at == home && !slices.Contains([]string{".envrc", ".husky"}, n):
				// The home folder holds the person's own settings there.
				continue
			}
			l.add(up + n)
		}
		inside = inside && at != top
		if at == filepath.Dir(at) {
			break
		}
	}
	for _, s := range l.named {
		l.script(s)
	}
	slices.SortFunc(l.files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	return l.files, l.err
}

// repository is the top folder of the repository that this one is in, or the
// folder itself.
func repository(dir string) string {
	dir = filepath.Clean(dir)
	for at := dir; ; at = filepath.Dir(at) {
		if _, err := os.Lstat(filepath.Join(at, ".git")); err == nil {
			return at
		}
		if at == filepath.Dir(at) {
			return dir
		}
	}
}

type looker struct {
	dir   string
	seen  map[string]bool
	kept  map[string]bool // the names in files
	named []string        // what these files name, see scripts
	files []File
	err   error
}

func (l *looker) fail(err error) {
	if l.err == nil {
		l.err = err
	}
}

// add takes in a file, or all that is in a folder.
func (l *looker) add(name string) {
	if l.err == ErrTooMany || l.seen[name] {
		return
	}
	l.seen[name] = true
	at := filepath.Join(l.dir, filepath.FromSlash(name))
	fi, err := os.Stat(at) // follows links, as the tools do
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return
	case err != nil:
		l.fail(err)
	case fi.IsDir():
		if path.Base(name) == "worktrees" && path.Base(path.Dir(name)) == ".claude" {
			return // whole copies of the project, where Claude Code starts nothing
		}
		// A link to a folder above would go round for ever.
		if real, err := filepath.EvalSymlinks(at); err != nil || l.seen["in "+real] {
			return
		} else {
			l.seen["in "+real] = true
		}
		in, err := os.ReadDir(at)
		if err != nil {
			l.fail(err)
		}
		for _, e := range in {
			l.add(name + "/" + e.Name())
		}
	case fi.Mode().IsRegular():
		l.file(name, at, fi.Mode()&0o111 != 0)
	}
}

func (l *looker) file(name, at string, exec bool) {
	var f *found
	sum, err := peek(at, func(b []byte) bool { f = read(name, b); return counts(name, b, exec, f) })
	if err != nil {
		l.fail(err)
	}
	if sum == "" {
		return
	}
	l.keep(File{Name: name, Hash: sum, Says: f.lines()})
	// The names in it are relative to the folder that it was found in.
	up, below := "", name
	for strings.HasPrefix(below, "../") {
		up, below = up+"../", below[3:]
	}
	for _, s := range f.scripts(below) {
		l.named = append(l.named, path.Join(up, s))
	}
}

// script takes in a file that a command names, if it is there. It can also lie
// next to the settings, where nothing else shows that it is started.
func (l *looker) script(name string) {
	at := filepath.Join(l.dir, filepath.FromSlash(name))
	if path.Base(name) == AllGo {
		in, _ := os.ReadDir(filepath.Dir(at))
		for _, e := range in {
			if path.Ext(e.Name()) == ".go" {
				l.script(path.Join(path.Dir(name), e.Name()))
			}
		}
		return
	}
	fi, err := os.Stat(at)
	if l.kept[name] || err != nil || !fi.Mode().IsRegular() {
		return
	}
	runs := func(b []byte) bool { return Runs(name, b, fi.Mode()&0o111 != 0) }
	if sum, err := peek(at, runs); err != nil {
		l.fail(err)
	} else if sum != "" {
		l.keep(File{Name: name, Hash: sum})
	}
}

func (l *looker) keep(f File) {
	if len(l.files) >= most {
		l.err = ErrTooMany
		return
	}
	l.kept[f.Name] = true
	l.files = append(l.files, f)
}

// counts reports whether a file next to the settings can start something. Hooks
// and tools also keep their logs and notes there, which change all the time.
func counts(name string, content []byte, exec bool, f *found) bool {
	base := strings.ToLower(path.Base(name))
	switch path.Ext(base) {
	case ".json", ".jsonc", ".toml", ".yaml", ".yml", ".md", ".mdc":
		return len(f.says) > 0 || base == ".mcp.json" || strings.HasPrefix(base, "settings.") && !strings.Contains(name, ".vscode/")
	}
	return exec || bytes.HasPrefix(content, []byte("#!")) || program("./"+base) && path.Ext(base) != "" ||
		base == ".envrc" || strings.Contains(name, ".husky/")
}

// peek returns a hash of a file if its first part counts, or nothing. What
// doesn't count can be a database that is very big.
func peek(at string, counts func([]byte) bool) (string, error) {
	f, err := os.Open(at)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	b, err := io.ReadAll(io.TeeReader(io.LimitReader(f, maxBytes+1), h))
	if err != nil || !counts(b) {
		return "", err
	}
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
