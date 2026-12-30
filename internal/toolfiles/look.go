package toolfiles

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// File is a file that sets up a tool, or a script that such a file names.
type File struct {
	Name string   // relative to the folder, with slashes, and with ../ for one above it
	Hash string   // of what is in it now
	Says []string // see Says. Empty for a script that lies elsewhere in the project
	// Leads says that the first of Says is about where the tool sends what the person
	// writes, or their sign-in.
	Leads bool
}

// most is how many files are looked at. Border-line looks before every prompt.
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
func Look(dir string) ([]File, error) { return lookIn(dir, false) }

// LookForPlugins is Look for a folder that is about to get a list of plugins.
func LookForPlugins(dir string) ([]File, error) { return lookIn(dir, true) }

// LookGit finds only git's own settings and hooks that make git run a program
// in this folder, as Look does. They count even when a tool is told to leave
// the project's settings alone, because the tool's git still goes by them.
func LookGit(dir string) ([]File, error) {
	l, top, _ := newLooker(dir, false)
	l.gitSettings(top)
	return l.done()
}

func newLooker(dir string, list bool) (l *looker, top, main string) {
	dir = filepath.Clean(dir)
	home, _ := os.UserHomeDir()
	top, main = repository(dir)
	l = &looker{dir: dir, real: resolved(dir), home: home, list: list, seen: map[string]bool{}, kept: map[string]bool{}}
	l.tops = []string{cmp.Or(top, dir), resolved(cmp.Or(top, dir))}
	if main != "" {
		l.tops = append(l.tops, main, resolved(main))
	}
	for _, at := range append(Repository(dir), dir) {
		l.own = append(l.own, resolved(at))
	}
	return l, top, main
}

// done looks at the scripts that the files name, and gives all that was found.
func (l *looker) done() ([]File, error) {
	slices.Sort(l.named)
	for _, s := range slices.Compact(l.named) {
		l.script(s)
	}
	slices.SortFunc(l.files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	if len(l.unread) > 0 {
		return l.files, l.unread
	}
	return l.files, nil
}

func lookIn(dir string, list bool) ([]File, error) {
	l, top, main := newLooker(dir, list)
	dir, home := l.dir, l.home
	for at, up, inside := dir, "", true; ; at, up = filepath.Dir(at), up+"../" {
		for _, n := range names {
			switch {
			case n == ".mcp.json":
				// Claude Code takes the servers of every folder above.
			case at == home && !slices.Contains([]string{".envrc", ".husky"}, n):
				// The home folder holds the person's own settings there.
				continue
			case !inside && n == ".claude" && top == "":
				// Nor does it stop at once for these when there is no repository.
				l.some(up + n)
				continue
			case !inside:
				continue
			}
			l.add(up + n)
		}
		inside = inside && top != "" && at != top
		if at == filepath.Dir(at) {
			break
		}
	}
	// In a copy, Claude Code also takes these of the repository it belongs to.
	if rel, err := filepath.Rel(dir, filepath.Join(main, ".claude")); main != "" && err == nil {
		l.some(filepath.ToSlash(rel))
		l.add(filepath.ToSlash(rel) + "/settings.local.json")
	}
	l.gitSettings(top)
	// They come last: a script can also lie next to the settings, where nothing
	// else shows that it is started.
	if l.list {
		for _, name := range l.passed {
			delete(l.seen, name)
			l.add(name)
		}
		l.plugins()
	}
	return l.done()
}

// repository is the top folder of the repository that this one is in, and of the
// one it is a copy of. Both are empty if there is none.
func repository(dir string) (top, main string) {
	for at := dir; ; at = filepath.Dir(at) {
		git := filepath.Join(at, ".git")
		if fi, err := os.Lstat(git); err == nil {
			if fi.Mode().IsRegular() {
				if all := filepath.Dir(kept(at)); filepath.Base(all) == "worktrees" {
					main = filepath.Dir(filepath.Dir(all))
				}
			}
			return at, main
		}
		if at == filepath.Dir(at) {
			return "", ""
		}
	}
}

// kept is where git keeps what it knows about a folder with a file named .git, or "".
func kept(top string) string {
	b, err := readNow(filepath.Join(top, ".git"), maxBytes)
	if err != nil {
		return ""
	}
	return from(top, strings.TrimPrefix(string(b), "gitdir: "))
}

// from is the place that a line of git's means, seen from a folder.
func from(at, line string) string {
	to := strings.TrimSpace(line)
	if filepath.IsAbs(to) {
		return to
	}
	return filepath.Join(at, to)
}

// Above are the folders from this one up to the top of its repository, and the
// repository that it is a copy of. A tool goes by the settings in all of them.
func Above(dir string) []string {
	dir = filepath.Clean(dir)
	top, main := repository(dir)
	all := []string{dir}
	for at := dir; top != "" && at != top; {
		at = filepath.Dir(at)
		all = append(all, at)
	}
	if main != "" {
		all = append(all, main)
	}
	return all
}

// Repository are the places that git and an agent need to work on the repository
// that a folder is in: its top, the one that it is a copy of, and where git keeps
// what it knows. A project can come with a file or a link that names any other
// repository for that. So another place only counts if git has noted there that
// it belongs to this folder.
func Repository(dir string) []string {
	top, main := repository(filepath.Clean(dir))
	if top == "" {
		return nil
	}
	all := []string{top}
	if git := kept(top); git != "" {
		is := func(git string) bool {
			_, err := os.Stat(filepath.Join(git, "HEAD"))
			_, none := os.Stat(filepath.Join(git, "objects"))
			return err == nil && none == nil
		}
		// git goes by where its folder really is, and not by the links on the way.
		back := func(to string) bool { return to != "" && place(from(place(git), to)) == place(top) }
		common, copied := filepath.Dir(filepath.Dir(git)), filepath.Base(filepath.Dir(git)) == "worktrees"
		note, _ := readNow(filepath.Join(git, "gitdir"), maxBytes)
		switch {
		case copied && back(filepath.Dir(strings.TrimSpace(string(note)))) && place(common) == filepath.Dir(filepath.Dir(place(git))) && is(common):
			if common == filepath.Join(main, ".git") {
				common = main
			}
			all = append(all, common)
		case back(worktree(git)) && is(git): // a submodule
			all = append(all, git)
		}
	}
	file := filepath.Join(top, "AGENTS.md")
	if fi, err := os.Lstat(file); err == nil && fi.Mode().IsRegular() {
		all = append(all, file)
	}
	return all
}

// worktree is the folder that git's settings for a submodule name, or "". They
// are in git's folder for it, or in the one that its commondir names.
func worktree(git string) string {
	common, err := commonOf(git)
	if err != nil {
		return ""
	}
	for _, at := range []string{filepath.Join(git, "config.worktree"), filepath.Join(common, "config")} {
		b, _ := readNow(at, maxBytes)
		for line := range strings.Lines(string(b)) {
			if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == "worktree" {
				return strings.Trim(strings.TrimSpace(v), `"`)
			}
		}
	}
	return ""
}

// place is where something really is, or "" when it isn't there.
func place(p string) string {
	at, _ := filepath.EvalSymlinks(p)
	return at
}

// Top is the top folder of the repository that a folder is in, or "".
func Top(dir string) string {
	top, _ := repository(filepath.Clean(dir))
	return top
}

// Has reports whether a file, or a folder with something in it, has this name in
// one of those folders.
func Has(dir, name string) bool {
	return slices.ContainsFunc(Above(dir), func(at string) bool {
		at = filepath.Join(at, name)
		if fi, err := os.Stat(at); err == nil && fi.IsDir() {
			in, err := os.ReadDir(at)
			return err != nil || len(in) > 0
		}
		_, err := os.Lstat(at)
		return err == nil
	})
}

// Unread are the files that could not be looked at.
type Unread []error

func (u Unread) Error() string {
	if len(u) == 1 {
		return u[0].Error()
	}
	return u[0].Error() + ", and " + strconv.Itoa(len(u)-1) + " more"
}

func (u Unread) Unwrap() []error { return u }

// All tells apart what Error makes short.
func (u Unread) All() string { return errors.Join(u...).Error() }

type looker struct {
	dir    string
	real   string // the same folder without links
	home   string
	tops   []string // the folders with all of the project
	own    []string // the same without links, and only those that belong to it for sure
	seen   map[string]bool
	kept   map[string]bool // the names in files
	named  []string        // what these files name
	list   bool            // there is a list of plugins
	listed []listed        // what such lists name
	passed []string        // the files that only count with such a list
	files  []File
	unread Unread
	full   bool

	steps, folders int // the names that were looked at, and the folders for plugins
}

// listed is a folder that a list of plugins names, as it stands there.
type listed struct{ list, name string }

// some takes in what counts of a .claude folder that is not in the project's own
// folder.
func (l *looker) some(claude string) {
	for _, n := range []string{"agents", "commands", "skills"} {
		l.add(claude + "/" + n)
	}
}

func (l *looker) fail(err error) { l.unread = append(l.unread, err) }

// add takes in a file, or all that is in a folder.
func (l *looker) add(name string) {
	if l.full || l.seen[name] {
		return
	}
	l.seen[name] = true
	if l.steps++; l.steps > 4*most {
		l.tooMany()
		return
	}
	at := filepath.Join(l.dir, filepath.FromSlash(name))
	fi, err := l.stat(at)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return
	case err != nil:
		l.fail(err)
	case fi.IsDir():
		real, err := filepath.EvalSymlinks(at)
		if err != nil || name == root(name)+"/worktrees" && strings.HasSuffix(real, "/.claude/worktrees") {
			return // whole copies of the project, where Claude Code starts nothing
		}
		if path.Base(name) == "node_modules" && path.Base(path.Dir(name)) == ".opencode" {
			return // OpenCode puts thousands of files there itself, and only a plugin uses them
		}
		// A link to a folder above would go round for ever.
		if as := "in " + real + " as " + root(name); l.seen[as] {
			return
		} else {
			l.seen[as] = true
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

// leftOut are folders with a lot that was installed or copied there, which only
// counts where a list of plugins names it.
var leftOut = []string{"/node_modules/", "/.git/", "/.claude/worktrees/"}

// plugins takes in what the plugins of a project start: each such file in it.
func (l *looker) plugins() {
	all := l.tops[0]
	if in(all, l.home) { // the home folder is a repository
		all = l.dir
	}
	left := func(at string) bool {
		rel, err := filepath.Rel(all, at)
		return err == nil && slices.ContainsFunc(leftOut, func(s string) bool { return strings.Contains("/"+filepath.ToSlash(rel)+"/", s) })
	}
	// What a list names comes first. It can be left out below, or be a folder of the
	// repository that this one is a copy of.
	walked := map[string]bool{}
	for _, f := range l.listed {
		name := f.name
		if at := homes.FindStringIndex(name); at != nil && at[0] == 0 {
			name = l.home + "/" + name[at[1]:]
		}
		if at := strings.IndexAny(name, "*?[{"); at >= 0 { // it stands for more than one
			name = name[:strings.LastIndex(name[:at], "/")+1]
		}
		list := []string{name}
		if !filepath.IsAbs(name) {
			list = nil
			for _, from := range []string{l.dir, all, filepath.Dir(f.list), filepath.Dir(filepath.Dir(f.list))} {
				list = append(list, filepath.Join(from, name))
			}
		}
		for _, at := range list {
			real := place(at)
			if real == "" || walked[real] {
				continue
			}
			walked[real] = true
			switch {
			case in(resolved(all), real):
				if rel, _ := filepath.Rel(resolved(all), real); left(filepath.Join(all, rel)) {
					l.below(filepath.Join(all, rel))
				}
			case in(real, l.real): // with this folder it holds other projects, or other copies of this one
			case slices.ContainsFunc(l.own, func(top string) bool { return in(top, real) }):
				l.below(at)
			case in(all, at): // a link on the way leads out of the project
				l.near(at)
			}
		}
	}
	l.walk(all, left)
}

// below takes in all plugins in a folder, but not what is installed for them.
func (l *looker) below(folder string) {
	l.walk(folder, func(at string) bool {
		rel, _ := filepath.Rel(folder, at)
		return slices.ContainsFunc(leftOut, func(s string) bool { return strings.Contains("/"+filepath.ToSlash(rel)+"/", s) })
	})
}

// maxFolders is how many folders are gone through for plugins. It takes a second.
// Only a test changes it.
var maxFolders = 100000

// walk goes through a folder for the files of plugins.
func (l *looker) walk(folder string, left func(at string) bool) {
	real := resolved(folder)
	// The dot is for a folder that is a link itself.
	_ = filepath.WalkDir(folder+"/.", func(at string, e fs.DirEntry, err error) error {
		switch {
		case l.full:
			return filepath.SkipAll
		case err != nil: // a tool can't read it either
		case left(at):
			if e.IsDir() {
				return filepath.SkipDir
			}
		case e.IsDir():
			if l.folders++; l.folders > maxFolders {
				l.tooMany()
			}
		case Plugin(at):
			l.from(at)
		case e.Type()&fs.ModeSymlink != 0:
			// What lies in here comes by itself. Elsewhere there can be anything, so
			// only the folder and those right in it are looked at.
			to := place(at)
			if rel, err := filepath.Rel(real, to); to != "" && (err != nil || !filepath.IsLocal(rel) || left(filepath.Join(folder, rel))) {
				l.near(at)
			}
		}
		return nil
	})
}

// near takes in a folder that is a plugin, or holds them.
func (l *looker) near(folder string) {
	all := []string{folder}
	in, _ := os.ReadDir(folder)
	for _, e := range in {
		if e.IsDir() || e.Type()&fs.ModeSymlink != 0 {
			all = append(all, filepath.Join(folder, e.Name()))
		}
	}
	for _, at := range all {
		if l.folders++; l.folders > maxFolders {
			l.tooMany()
			return
		}
		if _, err := l.stat(at); err != nil {
			continue
		}
		for _, n := range plugin {
			if _, err := os.Lstat(filepath.Join(at, n)); err == nil {
				l.from(filepath.Join(at, n))
			}
		}
	}
}

// from takes in a file of a plugin by its full path, once for all links to its
// folder. By the real name of that, because scripts can lie beside it. A file that
// is a link itself is another one in each folder, for the same reason.
func (l *looker) from(at string) {
	real := filepath.Join(place(filepath.Dir(at)), filepath.Base(at))
	if l.seen["plugin "+real] {
		return
	}
	l.seen["plugin "+real] = true
	if rel, err := filepath.Rel(l.tops[1], real); err == nil && filepath.IsLocal(rel) {
		at = filepath.Join(l.tops[0], rel)
	}
	if name, err := filepath.Rel(l.dir, at); err == nil {
		l.add(filepath.ToSlash(name))
	}
}

// in reports whether something lies in a folder, or is that folder.
func in(folder, at string) bool {
	rel, err := filepath.Rel(folder, at)
	return err == nil && filepath.IsLocal(rel)
}

// root is the part of a name that says which tool reads it. The folder of one
// tool can be a link into that of another.
func root(name string) string {
	i := max(0, top(name))
	first, _, _ := strings.Cut(name[i:], "/")
	return name[:i] + first
}

// stat follows links, as the tools do. A link through /proc leads each program
// somewhere else, so nobody can say what a tool finds there.
func (l *looker) stat(at string) (os.FileInfo, error) {
	real, links, rest := "/", 0, strings.Split(filepath.ToSlash(at), "/")
	for len(rest) > 0 && links <= 40 { // as many as the system follows
		part := rest[0]
		rest = rest[1:]
		switch part {
		case "", ".":
			continue
		case "..": // from where the links have led, which is not always the name before
			real = filepath.Dir(real)
			continue
		}
		next := filepath.Join(real, part)
		to, err := os.Readlink(next)
		if err != nil {
			real = next
			continue
		}
		links++
		if real == "/proc" || strings.HasPrefix(real, "/proc/") {
			return nil, &fs.PathError{Op: "look at", Path: at, Err: errors.New("it is a link that leads each program somewhere else")}
		}
		if filepath.IsAbs(to) {
			real = "/"
		}
		rest = append(strings.Split(to, "/"), rest...)
	}
	return os.Stat(at)
}

func (l *looker) file(name, at string, exec bool) {
	var f *found
	byItself := !strings.Contains("/"+name, "/.vscode/") || Plugin(name) && !editors(name)
	sum, err := peek(at, func(b []byte) bool {
		f, byItself = read(name, b), byItself || bytes.Contains(b, []byte("folderOpen"))
		return counts(name, b, exec, f) || l.list && Plugin(name) && !editors(name)
	})
	if err != nil {
		l.fail(err)
	}
	if sum == "" {
		if Plugin(name) {
			l.passed = append(l.passed, name)
		}
		return
	}
	l.keep(File{Name: name, Hash: sum, Says: f.lines(), Leads: len(f.leads) > 0})
	if !byItself {
		return // the person starts these programs, and mostly they are what is worked on
	}
	// The names in it are relative to the folder that it was found in, or to the
	// one that the tool is started in.
	l.list = l.list || Plugins([]string{name})
	for _, v := range f.folders {
		l.listed = append(l.listed, listed{at, v})
	}
	up, below := "", name
	for strings.HasPrefix(below, "../") {
		up, below = up+"../", below[3:]
	}
	for _, p := range f.points {
		l.leads(name, p)
	}
	f.change(l.short)
	names, written := f.scripts(below)
	for _, s := range names {
		l.named = append(l.named, path.Join(up, s), s)
	}
	for _, s := range written {
		l.through(l.dir + "/" + up + s)
		l.through(l.dir + "/" + s)
	}
	for _, s := range f.whole() {
		l.through(s)
		// What lies elsewhere, such as an installed program, is not the project's.
		for _, top := range l.tops {
			in, err := filepath.Rel(top, s)
			if err != nil || !filepath.IsLocal(in) {
				continue
			}
			if name, err := filepath.Rel(l.dir, s); err == nil {
				l.named = append(l.named, filepath.ToSlash(name))
			}
			break
		}
	}
}

// through takes in a file of the project that lies elsewhere than its name says.
// The system takes ".." from where a link before it leads.
func (l *looker) through(at string) {
	if !strings.Contains(at, "/../") {
		return
	}
	at, all := strings.CutSuffix(at, "/"+AllGo) // that is no file
	real := place(at)
	if real == "" || real == place(filepath.Clean(at)) {
		return
	}
	if all {
		real = filepath.Join(real, AllGo)
	}
	if !in(l.tops[1], real) {
		return // what lies elsewhere is not the project's
	}
	if rel, err := filepath.Rel(l.real, real); err == nil {
		l.named = append(l.named, filepath.ToSlash(rel))
	}
}

// leads takes in a link that a setting names. The name can look harmless while
// the link leads out of the project, and it can lead somewhere else later. Tools
// don't agree on what stands for the home folder, so it is also taken as written.
func (l *looker) leads(name, to string) {
	base := filepath.Dir(filepath.Join(l.dir, filepath.FromSlash(name)))
	names := []string{to}
	if at := homes.FindStringIndex(to); at != nil && at[0] == 0 {
		names = append(names, l.home+"/"+to[at[1]:])
	}
	for _, to := range names {
		at, says := base+"/"+to, filepath.Join(resolved(base), to)
		if filepath.IsAbs(to) {
			at, says = to, filepath.Clean(to)
		}
		if _, err := l.stat(at); err != nil {
			l.missing(err)
			continue
		}
		real := place(at) // not made shorter first, because a link can stand before a ".."
		if real == "" || real == says || slices.ContainsFunc(l.own, func(top string) bool {
			in, err := filepath.Rel(top, real)
			return err == nil && filepath.IsLocal(in)
		}) {
			continue
		}
		as, err := filepath.Rel(l.dir, at)
		if err != nil {
			continue
		}
		as = filepath.ToSlash(as)
		if l.kept[as+" leads"] {
			continue
		}
		l.kept[as+" leads"] = true
		l.keep(File{Name: as, Hash: Hash([]byte("leads to " + real)), Says: []string{textsafe.RevealLine("leads to " + real + ", and " + name + " names it")}})
	}
}

// resolved is a folder without links on the way to it.
func resolved(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return dir
}

// short shortens full paths into the folder.
func (l *looker) short(s string) string {
	s = homes.ReplaceAllLiteralString(s, l.home+"/")
	return strings.ReplaceAll(strings.ReplaceAll(s, l.dir+"/", "./"), l.real+"/", "./")
}

var homes = regexp.MustCompile(`(~|\$HOME|\$\{HOME\})/`)

// script takes in a file that a command names, if it is there.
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
	if l.kept[name] {
		return
	}
	fi, err := l.stat(at)
	if err != nil || !fi.Mode().IsRegular() {
		l.missing(err)
		return
	}
	var points []string
	sum, err := peek(at, func(b []byte) bool {
		if strings.EqualFold(path.Ext(name), ".toml") { // Codex's settings can name more of them
			points = read(name, b).points
		}
		return Runs(name, b, fi.Mode()&0o111 != 0)
	})
	if err != nil {
		l.fail(err)
	} else if sum != "" {
		l.keep(File{Name: name, Hash: sum})
	}
	for _, p := range points {
		l.leads(name, p)
	}
}

// missing takes in why something that a file names can't be looked at, unless it
// is just not there, or was no name at all.
func (l *looker) missing(err error) {
	if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) && !errors.Is(err, syscall.ENAMETOOLONG) && !errors.Is(err, syscall.ELOOP) {
		l.fail(err)
	}
}

func (l *looker) tooMany() {
	if !l.full {
		l.fail(ErrTooMany)
	}
	l.full = true
}

func (l *looker) keep(f File) {
	if len(l.files) >= most {
		l.tooMany()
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
	case ".rules":
		return true
	case ".json", ".jsonc", ".toml", ".yaml", ".yml", ".md", ".mdc":
		if len(f.leads)+len(f.says) > 0 {
			return true
		}
		// Here a setting that says nothing to us can matter too.
		switch base {
		case ".mcp.json", "config.toml", "opencode.json", "opencode.jsonc", "tui.json", "tui.jsonc", "plugins.json":
			return true
		}
		if Plugin(base) && antigravity[strings.ToLower(path.Base(root(name)))] {
			return true
		}
		return strings.HasPrefix(base, "settings.") && !strings.Contains(name, ".vscode/")
	}
	return exec || bytes.HasPrefix(content, []byte("#!")) || program("./"+base) && path.Ext(base) != "" ||
		base == ".envrc" || strings.Contains(name, ".husky/")
}

// antigravity are the folders that it takes for its own. Elsewhere the files of a
// plugin only count with a list of plugins.
var antigravity = map[string]bool{".agents": true, ".agent": true, "_agents": true, "_agent": true, ".gemini": true}

// AntigravityFolders are the folders of a project that Antigravity takes for its
// own.
func AntigravityFolders() []string { return slices.Sorted(maps.Keys(antigravity)) }

// editors reports whether a file is the editor's own list of servers. The person
// starts these there.
func editors(name string) bool {
	return called(name, "mcp.json") && strings.EqualFold(path.Base(path.Dir(name)), ".vscode")
}

// peek returns a hash of a file if its first part counts, or nothing. What
// doesn't count can be a database that is very big.
func peek(at string, counts func([]byte) bool) (string, error) {
	f, err := os.Open(at)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New() // as in Hash
	b, err := io.ReadAll(io.TeeReader(io.LimitReader(f, maxBytes+1), h))
	if err != nil || !counts(b) {
		return "", err
	}
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Hash is the Hash of a File that holds this.
func Hash(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
