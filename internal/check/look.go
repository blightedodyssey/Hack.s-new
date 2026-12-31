package check

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"
)

// File is one in the copy that a command names, so the command may run it.
type File struct {
	Name string // from the top of the copy, or in full when it is outside
	Hash string // of what it held, or "" when nobody has looked
	Text string // what it holds, when that can be shown
	Why  string // why it can't
}

const (
	maxShown = 64 << 10 // of one file, in bytes
	maxNamed = 20       // files
	maxRead  = 256 << 20
)

// readsItself are the files that a program goes by without being told their name.
var readsItself = map[string][]string{
	"make": {"GNUmakefile", "makefile", "Makefile"}, "gmake": {"GNUmakefile", "makefile", "Makefile"},
	"just": {"justfile", "Justfile", ".justfile"}, "task": {"Taskfile.yml", "Taskfile.yaml"}, "rake": {"Rakefile"},
	"npm": {"package.json"}, "npx": {"package.json"}, "pnpm": {"package.json"}, "yarn": {"package.json"}, "bun": {"package.json"},
	"tox": {"tox.ini"}, "nox": {"noxfile.py"}, "gradle": {"build.gradle", "build.gradle.kts"},
	"composer": {"composer.json"}, "deno": {"deno.json", "deno.jsonc"},
}

// Look finds the files that a command names, as they are now. top is the copy, and
// dir the folder in it where the command starts. It can't know what these files
// start in turn, or what a variable or a pattern in the command stands for.
func Look(line, top, dir string) ([]File, error) {
	top, err := filepath.EvalSymlinks(top)
	if err != nil {
		return nil, err
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return nil, err
	}
	words := parts(line)
	bases := []string{dir}
	for _, w := range words { // cd tools && ./run.sh
		at := in(dir, w)
		if fi, err := os.Stat(at); err == nil && fi.IsDir() && !slices.Contains(bases, at) {
			bases = append(bases, at)
		}
	}
	var names []string
	for _, w := range words {
		names = append(names, w)
		names = append(names, readsItself[filepath.Base(w)]...)
	}
	var files []File
	seen := map[string]bool{}
	for _, name := range names {
		for _, base := range bases {
			at := in(base, name)
			real, err := filepath.EvalSymlinks(at)
			if err != nil || seen[real] {
				continue
			}
			fi, err := os.Stat(real)
			if err != nil || fi.IsDir() {
				continue
			}
			rel, err := filepath.Rel(top, real)
			inside := err == nil && filepath.IsLocal(rel)
			seen[real] = true
			if !inside {
				if system(real) || !fi.Mode().IsRegular() { // such as /dev/null
					continue
				}
				// What it holds is not shown, but a change of it is noticed.
				f, err := read(real, fi)
				if err != nil {
					return nil, fmt.Errorf("%s can't be read: %w", real, err)
				}
				files = append(files, File{Name: real, Hash: f.Hash, Why: "is outside of the copy, so it is not shown"})
				continue
			}
			f, err := read(real, fi)
			if err != nil {
				return nil, fmt.Errorf("%s can't be read: %w", rel, err)
			}
			f.Name = rel
			if files = append(files, f); len(files) > maxNamed {
				return nil, fmt.Errorf("the command names more than %d files, which nobody would read", maxNamed)
			}
		}
	}
	slices.SortFunc(files, func(a, b File) int { return cmp.Compare(a.Name, b.Name) })
	return files, nil
}

// system reports whether a file belongs to the system, where no agent can write.
func system(at string) bool {
	return slices.ContainsFunc([]string{"/usr/", "/bin/", "/sbin/", "/lib/", "/lib64/", "/nix/"}, func(d string) bool { return strings.HasPrefix(at, d) })
}

func in(dir, name string) string {
	if rest, ok := strings.CutPrefix(name, "~/"); ok {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, rest)
	}
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	return filepath.Join(dir, name)
}

// parts are the words of a command that can be the name of a file.
func parts(line string) (all []string) {
	split := func(s, at string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(at, r) })
	}
	add := func(list []string) {
		for _, w := range list {
			if w = strings.ReplaceAll(w, `\`, ""); w != "" && w != "." && w != "/" && !slices.Contains(all, w) {
				all = append(all, w)
			}
		}
	}
	add(split(line, " \t'\"`;|&()<>=,:$[]{}"))
	add(split(line, " \t;|&()<>")) // a name can have some of these in it
	for i, w := range strings.Split(line, `"`) {
		if i%2 == 1 {
			add([]string{w})
		}
	}
	for i, w := range strings.Split(line, `'`) {
		if i%2 == 1 {
			add([]string{w})
		}
	}
	return all
}

func read(at string, fi os.FileInfo) (f File, err error) {
	if !fi.Mode().IsRegular() {
		return f, errors.New("it is no plain file")
	}
	if fi.Size() > maxRead {
		return f, errors.New("it is too large")
	}
	// It could have become a pipe since, on which reading would wait forever.
	r, err := os.OpenFile(at, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return f, err
	}
	defer r.Close()
	sum := sha256.New()
	var start bytes.Buffer
	n, err := io.Copy(sum, io.TeeReader(io.LimitReader(r, maxRead), &upTo{&start, maxShown + 1}))
	if err != nil {
		return f, err
	}
	f.Hash = hex.EncodeToString(sum.Sum(nil))
	switch b := start.Bytes(); {
	case bytes.IndexByte(b, 0) >= 0, n <= maxShown && !utf8.Valid(b):
		f.Why = "is no text, so what it does can't be shown"
	case n > maxShown:
		f.Why = fmt.Sprintf("is too long to be shown here (%d KB)", n>>10)
	default:
		f.Text = string(b)
	}
	return f, nil
}

// upTo keeps the first bytes.
type upTo struct {
	b    *bytes.Buffer
	most int
}

func (u *upTo) Write(p []byte) (int, error) {
	if left := u.most - u.b.Len(); left > 0 {
		u.b.Write(p[:min(left, len(p))])
	}
	return len(p), nil
}

// Same reports whether these are the files that the person has seen.
func Same(a, b []File) bool { return slices.Equal(a, b) }
