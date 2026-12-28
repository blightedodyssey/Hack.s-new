package toolfiles

import (
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// Skill puts into words what a skill or command makes Claude Code do as soon as
// it is used, one thing in a line. Claude Code's question has only its name. The
// folder is the one it works in, or empty when the project's skills are left
// out, and own is the person's .claude folder. There can be more than one,
// because a skill goes by its folder and by the name that it gives itself. Then
// all are named, whichever Claude Code takes.
func Skill(dir, own string, names ...string) []string {
	places := []string{own}
	if dir != "" {
		dir = filepath.Clean(dir)
		_, main := repository(dir)
		for at := dir; ; at = filepath.Dir(at) {
			places = append(places, filepath.Join(at, ".claude"))
			if at == filepath.Dir(at) {
				break
			}
		}
		if main != "" {
			places = append(places, filepath.Join(main, ".claude"))
		}
	}
	files := map[string]string{} // and what is in them
	add := func(at string, fits func(text string) bool) {
		if fi, err := os.Stat(at); err != nil || !fi.Mode().IsRegular() {
			return
		}
		f, err := os.Open(at)
		if err != nil {
			return
		}
		defer f.Close()
		if b, err := io.ReadAll(io.LimitReader(f, maxBytes+1)); err == nil && fits(string(b)) {
			files[at] = string(b)
		}
	}
	any := func(string) bool { return true }
	for _, at := range places {
		for _, n := range names {
			n = strings.TrimPrefix(strings.TrimSpace(n), "/")
			if !filepath.IsLocal(n) {
				continue
			}
			below := filepath.FromSlash(strings.ReplaceAll(n, ":", "/"))
			add(filepath.Join(at, "commands", below+".md"), any)
			add(filepath.Join(at, "commands", below, "SKILL.md"), any)
			add(filepath.Join(at, "skills", n, "SKILL.md"), any)
		}
		in, _ := os.ReadDir(filepath.Join(at, "skills"))
		for _, e := range in[:min(len(in), most)] {
			add(filepath.Join(at, "skills", e.Name(), "SKILL.md"), func(text string) bool { return calls(text, names) })
		}
	}
	var lines []string
	for _, at := range slices.Sorted(maps.Keys(files)) {
		name := config.Short(at)
		if rel, err := filepath.Rel(dir, at); err == nil && dir != "" && filepath.IsLocal(rel) {
			name = rel
		}
		for _, s := range Says(path.Base(filepath.ToSlash(at)), []byte(files[at])) {
			lines = append(lines, textsafe.RevealLine(name)+" "+s)
		}
	}
	if len(lines) == 0 {
		return []string{"Border-line did not find the file of this skill, so what it runs is not known."}
	}
	return lines
}

// calls reports whether a skill gives itself one of these names, or can't be
// read.
func calls(text string, names []string) bool {
	head, _, ok := split(text)
	if !ok {
		return false
	}
	var is struct{ Name any }
	if yaml.Unmarshal([]byte(head), &is) != nil {
		return true
	}
	name, _ := is.Name.(string)
	return name != "" && slices.ContainsFunc(names, func(n string) bool { return strings.TrimPrefix(strings.TrimSpace(n), "/") == strings.TrimSpace(name) })
}
