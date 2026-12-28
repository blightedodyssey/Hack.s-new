package toolfiles

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// patience is how long Skill looks. The agent waits that long.
const patience = time.Second

// Skill puts into words what a skill or command makes Claude Code do as soon as
// it is used, one thing in a line. Claude Code's question has only its name. The
// folder is the one it works in, or empty when the project's skills are left
// out, own is the person's .claude folder, and since is when Claude Code was
// started.
//
// A name can stand for more than one file: a skill goes by its folder and by the
// name that it gives itself, and some of them Claude Code skips. So all are named,
// whichever it takes. It has read them before, so one that has changed is named as
// that.
func Skill(dir, own string, since time.Time, names ...string) []string {
	return skill(dir, own, since, time.Now().Add(patience), names)
}

func skill(dir, own string, since, until time.Time, names []string) []string {
	s := search{until: until}
	for _, n := range names {
		if n = strings.TrimPrefix(strings.TrimSpace(n), "/"); n != "" {
			s.names = append(s.names, n)
		}
	}
	places := []string{own}
	add := func(folder string) {
		if at := filepath.Join(folder, ".claude"); !slices.Contains(places, at) {
			places = append(places, at)
		}
	}
	if dir != "" {
		dir = filepath.Clean(dir)
		_, main := repository(dir)
		for at := dir; ; at = filepath.Dir(at) {
			add(at)
			if at == filepath.Dir(at) {
				break
			}
		}
		if main != "" {
			add(main)
		}
	}
	// First the names that the places give, because any number of others can be there.
	for _, s.byPlace = range []bool{true, false} {
		for _, at := range places {
			s.claude(at, "")
		}
	}
	if dir != "" {
		s.below(dir)
	}
	short := func(at string) string {
		name := config.Short(at)
		if rel, err := filepath.Rel(dir, at); err == nil && dir != "" && filepath.IsLocal(rel) {
			name = rel
		}
		return `"` + strings.ReplaceAll(textsafe.RevealLine(name), `"`, `\"`) + `"`
	}
	var lines []string
	for _, f := range append(s.sure, s.named...) {
		name := short(f.at)
		if changed(f.at, f.claude, f.claude != own, since) {
			lines = append(lines, name+" is new or was changed since Claude Code started. It may still go by what was there before, and that is not shown here.")
		}
		for _, l := range Says("SKILL.md", f.text) {
			lines = append(lines, name+" "+l)
		}
	}
	if len(lines) == 0 {
		lines = append(lines, "Border-line did not find the file of this skill, so what it runs is not known.")
	}
	if n := len(s.unread); n > 0 {
		lines = append(lines, fmt.Sprintf("%s can't be read, so it could also be meant.", some(apply(s.unread, short), 3, ", ")))
	}
	if s.short {
		lines = append(lines, "There are too many files to look through all of them, so another one can have this name too.")
	}
	return lines
}

func apply[T, U any](list []T, f func(T) U) (all []U) {
	for _, x := range list {
		all = append(all, f(x))
	}
	return all
}

// search looks for the files of a skill.
type search struct {
	names   []string
	until   time.Time
	byPlace bool     // it looks for those that their place gives the name
	size    int      // of what was read
	short   bool     // it had to stop before the end
	sure    []source // their place gives them the name
	named   []source // they give it to themselves
	unread  []string
}

type source struct {
	at, claude string // the file, and the .claude folder it is in
	text       []byte
}

// goesOn reports whether there is time for more.
func (s *search) goesOn() bool {
	s.short = s.short || s.size > 8*maxBytes || time.Now().After(s.until)
	return !s.short
}

// claude looks into a .claude folder. The skills of one below the project's own
// folder have its name before their own.
func (s *search) claude(at, below string) {
	called := func(name string) bool {
		return slices.Contains(s.names, name) || below != "" && slices.Contains(s.names, below+":"+name)
	}
	in, _ := os.ReadDir(filepath.Join(at, "skills"))
	for _, e := range in {
		if called(e.Name()) != s.byPlace {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(at, "skills", e.Name()))
		for _, f := range files {
			if strings.EqualFold(f.Name(), "SKILL.md") {
				s.file(source{at: filepath.Join(at, "skills", e.Name(), f.Name()), claude: at}, called)
			}
		}
	}
	s.commands(at, "", called)
}

// commands looks into a folder of commands. a/b.md is called a:b there, and so is
// a/b/SKILL.md.
func (s *search) commands(claude, in string, called func(string) bool) {
	if strings.Count(in, "/") > 20 || !s.goesOn() {
		s.short = true // or links that go round
		return
	}
	list, _ := os.ReadDir(filepath.Join(claude, "commands", in))
	for _, e := range list {
		name := filepath.Join(in, e.Name())
		at := filepath.Join(claude, "commands", name)
		if fi, err := os.Stat(at); err != nil {
			continue
		} else if fi.IsDir() {
			s.commands(claude, name, called)
			continue
		}
		base := strings.ToLower(e.Name())
		if !strings.HasSuffix(base, ".md") {
			continue
		}
		is := name[:len(name)-len(".md")]
		if base == "skill.md" {
			if is = in; in == "" {
				is = "commands"
			}
		}
		if called(strings.ReplaceAll(filepath.ToSlash(is), "/", ":")) == s.byPlace {
			s.file(source{at: at, claude: claude}, called)
		}
	}
}

// file takes in one that is called so, by its place or by itself.
func (s *search) file(f source, called func(string) bool) {
	if !s.goesOn() {
		return
	}
	if fi, err := os.Stat(f.at); err != nil || !fi.Mode().IsRegular() {
		return
	}
	r, err := os.Open(f.at)
	if err != nil {
		s.unread = append(s.unread, f.at)
		return
	}
	defer r.Close()
	size := int64(maxBytes + 1)
	if !s.byPlace {
		size = 1 << 16 // the name is in the first part
	}
	if f.text, err = io.ReadAll(io.LimitReader(r, size)); err != nil {
		s.unread = append(s.unread, f.at)
		return
	}
	s.size += len(f.text)
	if s.byPlace {
		s.sure = append(s.sure, f)
		return
	}
	is, ok := ownNames(string(f.text))
	switch {
	case slices.ContainsFunc(is, called):
		if rest, err := io.ReadAll(io.LimitReader(r, maxBytes+1-size)); err == nil {
			f.text = append(f.text, rest...)
		}
		s.named = append(s.named, f)
	case !ok:
		s.unread = append(s.unread, f.at)
	}
}

// ownNames are the names that a skill gives itself. It reports whether its first part
// can be read.
func ownNames(text string) (names []string, ok bool) {
	ok = true
	for _, head := range heads(strings.TrimPrefix(text, "\ufeff")) {
		var is struct{ Name any }
		if len(head) > 1<<14 || yaml.Unmarshal([]byte(head), &is) != nil {
			ok = false
		} else if is.Name != nil {
			names = append(names, strings.TrimSpace(fmt.Sprint(is.Name)))
		}
	}
	return names, ok
}

// below looks for more .claude folders in the project. Claude Code takes one as soon
// as the agent has read a file beside it.
func (s *search) below(dir string) {
	_ = filepath.WalkDir(dir, func(at string, d fs.DirEntry, err error) error {
		switch {
		case !s.goesOn():
			return fs.SkipAll
		case err != nil || d.Name() != ".claude" && (d.Name() != ".git" || !d.IsDir()):
			return nil
		case d.Name() == ".claude":
			if in, err := filepath.Rel(dir, filepath.Dir(at)); err == nil && in != "." {
				for _, s.byPlace = range []bool{true, false} {
					s.claude(at, filepath.ToSlash(in))
				}
			}
		}
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
}

// changed reports whether a file, or the way to it, is not what it was at a time. The
// way begins below the .claude folder, and goes along links. In a project all folders
// on the way count. Others change all the time, such as the person's own .claude.
func changed(at, claude string, project bool, since time.Time) bool {
	type step struct {
		name string
		lead bool // only leads to where it begins
	}
	var way []step
	follow := func(to string, begins int) {
		parts := strings.Split(filepath.ToSlash(to), "/")
		var steps []step
		for i, p := range parts {
			steps = append(steps, step{p, i < begins})
		}
		way = append(steps, way...)
	}
	follow(at, strings.Count(claude, "/")+1)
	above := []string{filepath.Dir(claude), resolved(filepath.Dir(claude))}
	inside := func(at string) bool {
		return slices.ContainsFunc(above, func(a string) bool {
			rel, err := filepath.Rel(a, at)
			return err == nil && rel != "." && filepath.IsLocal(rel)
		})
	}
	for real, links := "/", 0; len(way) > 0; {
		s := way[0]
		way = way[1:]
		if s.name == "" || s.name == "." {
			continue
		}
		next := filepath.Join(real, s.name)
		fi, err := os.Lstat(next)
		if err != nil || links > 40 {
			return true
		}
		if s.name != ".." && (!s.lead || project && inside(next)) {
			// When its name, place or contents changed last. Nobody can set that.
			if st, ok := fi.Sys().(*syscall.Stat_t); !ok || time.Unix(st.Ctim.Unix()).After(since) {
				return true
			}
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			real = next
			continue
		}
		links++
		to, err := os.Readlink(next)
		if err != nil {
			return true
		}
		if filepath.IsAbs(to) {
			real = "/"
		}
		follow(to, strings.Count(strings.TrimRight(to, "/"), "/"))
	}
	return false
}
