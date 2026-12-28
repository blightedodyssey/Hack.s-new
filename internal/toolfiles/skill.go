package toolfiles

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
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

const (
	// patience is how long it looks for skills. The agent waits that long.
	patience = time.Second
	// firstPart is how much of a file is read to know its name.
	firstPart = 1 << 16
)

// Skills are the files of skills and commands that Claude Code finds, as they are at
// one time.
type Skills struct {
	dir, own string
	files    []skill
	// folders are those of the project in which files can come and go.
	folders map[string]stamp
	short   bool // there are more
}

type skill struct {
	at     string
	person bool     // it is the person's own
	names  []string // that its place gives it
	own    []string // that it gives itself
	known  bool     // whether own is known
	broken bool     // it can't be read
	stamp  stamp
}

// stamp tells one state of a file from any other. Nobody can set the time in it, which
// is when its contents, its name or its rights changed last.
type stamp struct {
	dev, ino uint64
	changed  syscall.Timespec
}

func stampOf(fi fs.FileInfo) (s stamp) {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		s = stamp{uint64(st.Dev), st.Ino, st.Ctim}
	}
	return s
}

// SkillsOf looks for them. The folder is the one that Claude Code works in, or empty
// when the project's skills are left out, and own is the person's .claude folder.
func SkillsOf(dir, own string) Skills {
	l := looking{until: time.Now().Add(patience)}
	s := l.skills(dir, own)
	for i := range s.files {
		l.name(&s.files[i])
	}
	return s
}

// Says puts into words what a skill or command makes Claude Code do as soon as it is
// used, one thing in a line. Claude Code's question has only its name. s is what there
// was when Claude Code started.
//
// A name can stand for more than one file: a skill goes by its folder and by the
// name that it gives itself, and some of them Claude Code skips. So all are named,
// whichever it takes. It has read them before, so when one is not as it was, it says
// that.
func (s Skills) Says(names ...string) []string {
	return s.says(looking{until: time.Now().Add(patience)}, names)
}

func (s Skills) says(l looking, names []string) (lines []string) {
	called := map[string]bool{}
	for _, n := range names {
		if n = strings.TrimPrefix(strings.TrimSpace(n), "/"); n != "" {
			called[n] = true
		}
	}
	meant := func(list []string) bool {
		return slices.ContainsFunc(list, func(n string) bool { return called[n] })
	}
	before := map[string]skill{}
	for _, f := range s.files {
		before[f.at] = f
	}
	now := l.skills(s.dir, s.own)

	changed := false
	var unread []skill
	about := func(f skill) {
		name := s.called(f.at)
		if before[f.at].stamp != f.stamp {
			changed = true
			lines = append(lines, name+" is new or was changed since Claude Code started. It may still go by what was there before, and that is not shown here.")
		}
		delete(before, f.at)
		if !l.goesOn() {
			unread = append(unread, f)
			return
		}
		text, err := readUpTo(f.at, maxBytes+1)
		if l.size += len(text); err != nil {
			unread = append(unread, f)
			return
		}
		if strings.Contains(f.at, "`") {
			lines = append(lines, name+" has a ` in its path. Claude Code can run what comes after it.")
		}
		for _, says := range Says("SKILL.md", text) {
			lines = append(lines, name+" "+says)
		}
	}
	// First those whose place gives them the name, because any number of others can be
	// there.
	for _, byPlace := range []bool{true, false} {
		for _, f := range now.files {
			if meant(f.names) != byPlace {
				continue
			}
			if !byPlace {
				if was := before[f.at]; was.known && was.stamp == f.stamp {
					f.own, f.known, f.broken = was.own, true, was.broken
				}
				l.name(&f)
			}
			if byPlace || meant(f.own) {
				about(f)
			} else if f.broken {
				unread = append(unread, f)
			}
		}
	}
	for _, at := range slices.Sorted(maps.Keys(before)) {
		if f := before[at]; meant(f.names) || meant(f.own) {
			changed = true
			lines = append(lines, s.called(at)+" had this name when Claude Code started, and is gone or was changed. It may still go by what was there, and that is not shown here.")
		}
	}
	if len(lines) == 0 {
		lines = append(lines, "Border-line did not find the file of this skill, so what it runs is not known.")
	}
	if !changed && !same(s, now) {
		lines = append(lines, "Skills or commands of this project came, went or were changed since Claude Code started. If one of them had this name, it may still go by that one.")
	}
	if n := len(unread); n > 0 {
		var ats []string
		for _, f := range unread {
			ats = append(ats, s.called(f.at))
		}
		lines = append(lines, some(ats, 3, ", ")+" can't be read, so it could also be meant.")
	}
	if s.short || l.short {
		lines = append(lines, "There are too many files to look through all of them, so another one can have this name too.")
	}
	return lines
}

// called is how a line names a file.
func (s Skills) called(at string) string {
	name := config.Short(at)
	if rel, err := filepath.Rel(s.dir, at); err == nil && s.dir != "" && filepath.IsLocal(rel) {
		name = rel
	}
	return `"` + strings.ReplaceAll(textsafe.RevealLine(name), `"`, `\"`) + `"`
}

// same reports whether the project has the same skills and commands at two times. The
// person's own change with every one that they add or share, and no agent does that
// without a question.
func same(a, b Skills) bool {
	of := func(s Skills) map[string]stamp {
		all := maps.Clone(s.folders)
		for _, f := range s.files {
			if !f.person {
				all[f.at] = f.stamp
			}
		}
		return all
	}
	return maps.Equal(of(a), of(b))
}

// looking is one look for skills.
type looking struct {
	until time.Time
	size  int  // of what was read
	short bool // it had to stop before the end
}

// goesOn reports whether there is time for more.
func (l *looking) goesOn() bool {
	l.short = l.short || l.size > 8*maxBytes || time.Now().After(l.until)
	return !l.short
}

// skills finds the files, without reading them.
func (l *looking) skills(dir, own string) Skills {
	s := Skills{dir: dir, own: own, folders: map[string]stamp{}}
	var places []string
	if own != "" {
		places = append(places, own)
	}
	add := func(folder string) {
		if at := filepath.Join(folder, ".claude"); !slices.Contains(places, at) {
			places = append(places, at)
		}
	}
	if dir != "" {
		s.dir = filepath.Clean(dir)
		_, main := repository(s.dir)
		for at := s.dir; ; at = filepath.Dir(at) {
			add(at)
			if at == filepath.Dir(at) {
				break
			}
		}
		if main != "" {
			add(main)
		}
	}
	for _, at := range places {
		l.claude(&s, at, "")
	}
	if dir != "" {
		l.below(&s)
	}
	s.short = l.short
	return s
}

// claude looks into a .claude folder. The skills of one below the project's own
// folder have its name before their own.
func (l *looking) claude(s *Skills, at, below string) {
	person := at == s.own
	take := func(file, is string) {
		fi, err := os.Stat(file)
		if err != nil || !fi.Mode().IsRegular() {
			return
		}
		names := []string{is}
		if below != "" {
			names = append(names, below+":"+is)
		}
		s.files = append(s.files, skill{at: file, person: person, names: names, stamp: stampOf(fi)})
	}
	folder := func(at string) (fs.FileInfo, []fs.DirEntry) {
		fi, err := os.Stat(at)
		if err != nil || !fi.IsDir() {
			return nil, nil
		}
		in, _ := os.ReadDir(at)
		return fi, in
	}
	note := func(at string, fi fs.FileInfo) {
		if fi != nil && !person {
			s.folders[at] = stampOf(fi)
		}
	}

	fi, in := folder(filepath.Join(at, "skills"))
	note(filepath.Join(at, "skills"), fi)
	for _, e := range in {
		if !l.goesOn() {
			return
		}
		one := filepath.Join(at, "skills", e.Name())
		fi, files := folder(one)
		before := len(s.files)
		for _, f := range files {
			if strings.EqualFold(f.Name(), "SKILL.md") {
				take(filepath.Join(one, f.Name()), e.Name())
			}
		}
		if len(s.files) == before { // a skill can write into its own folder
			note(one, fi)
		}
	}

	// a/b.md is called a:b there, and so is a/b/SKILL.md.
	var commands func(in string, above []fs.FileInfo)
	commands = func(in string, above []fs.FileInfo) {
		here := filepath.Join(at, "commands", in)
		fi, list := folder(here)
		if fi == nil || slices.ContainsFunc(above, func(a fs.FileInfo) bool { return os.SameFile(a, fi) }) {
			return // the last is a link that goes round
		}
		note(here, fi)
		above = append(slices.Clone(above), fi)
		for _, e := range list {
			if !l.goesOn() {
				return
			}
			name := filepath.Join(in, e.Name())
			base := strings.ToLower(e.Name())
			if e.IsDir() || e.Type()&fs.ModeSymlink != 0 && !strings.HasSuffix(base, ".md") {
				commands(name, above)
				continue
			}
			if !strings.HasSuffix(base, ".md") {
				continue
			}
			is := name[:len(name)-len(".md")]
			if base == "skill.md" {
				if is = in; in == "" {
					is = "commands"
				}
			}
			take(filepath.Join(here, e.Name()), strings.ReplaceAll(filepath.ToSlash(is), "/", ":"))
			if e.Type()&fs.ModeSymlink != 0 {
				commands(name, above) // it can also lead to a folder
			}
		}
	}
	commands("", nil)
}

// below looks for more .claude folders in the project. Claude Code takes one as soon
// as the agent has read a file beside it.
func (l *looking) below(s *Skills) {
	_ = filepath.WalkDir(s.dir, func(at string, d fs.DirEntry, err error) error {
		switch {
		case !l.goesOn():
			return fs.SkipAll
		case err != nil || d.Name() != ".claude" && (d.Name() != ".git" || !d.IsDir()):
			return nil
		case d.Name() == ".claude":
			if in, err := filepath.Rel(s.dir, filepath.Dir(at)); err == nil && in != "." && at != s.own {
				l.claude(s, at, filepath.ToSlash(in))
			}
		}
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
}

// name reads the names that a file gives itself.
func (l *looking) name(f *skill) {
	if f.known || !l.goesOn() {
		return
	}
	text, err := readUpTo(f.at, firstPart)
	l.size += len(text)
	f.known, f.broken = true, err != nil
	for _, head := range heads(strings.TrimPrefix(string(text), "\ufeff")) {
		var is struct{ Name any }
		if len(head) > 1<<14 || yaml.Unmarshal([]byte(head), &is) != nil {
			f.broken = true
		} else if is.Name != nil {
			f.own = append(f.own, strings.TrimSpace(fmt.Sprint(is.Name)))
		}
	}
}

func readUpTo(at string, size int64) ([]byte, error) {
	r, err := os.Open(at)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, size))
}
