package ui

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// toolFile is a file of a change that sets up a tool, or a script that such a file
// names. Tools read these by themselves. So they are no usual part of an agent's
// work, and the person decides about them alone.
type toolFile struct {
	name    string
	says    []string // what it makes a tool do
	version string   // of the file, see worktree.Change
}

// goal is a folder that a change goes into, as it is with the change.
type goal struct {
	change worktree.Change
	in     map[string]bool // the paths of the change
	there  []string        // the files in the folder that set up a tool now
	dir    string
	sub    string // the folder in it that the tools are started in, or nothing

	plugins bool // there is a list of plugins, see toolfiles.Plugins
}

// toolFiles finds them in a change that goes into a folder. sub is the folder in
// there that the tools are started in.
func toolFiles(c worktree.Change, dir, sub string) ([]toolFile, error) {
	paths := c.Paths()
	if len(paths) == 0 {
		return nil, nil
	}
	g := goal{change: c, in: map[string]bool{}, dir: dir, sub: sub}
	for _, p := range paths {
		g.in[p] = true
	}
	// What can't be looked at is told before the next prompt. It doesn't keep an
	// agent's work out of the folder.
	if err := g.look(toolfiles.Look); err != nil {
		return nil, err
	}
	known, runs := g.known(), map[string]bool{}
	as := g.names(known)
	// A list of plugins can come with the change, also by another name, or a link to
	// one that is there.
	names := slices.Clone(known)
	for _, p := range paths {
		names = append(names, under(as, p))
	}
	for at, name := range as {
		if _, err := os.Stat(filepath.Join(dir, at, "plugins.json")); err == nil {
			names = append(names, name+"/plugins.json")
		}
	}
	if g.plugins = toolfiles.Plugins(names); g.plugins {
		// What is there without a list has been left out.
		if err := g.look(toolfiles.LookForPlugins); err != nil {
			return nil, err
		}
		known = g.known()
		as = g.names(known)
	}
	list := map[string]toolFile{}
	setting := func(p, name string) error {
		text, err := c.Text(p)
		if err != nil {
			return err
		}
		f := toolFile{p, toolfiles.Says(name, text), c.Version(p)}
		if text == nil {
			f.says = []string{"goes away"}
		}
		if p != name {
			f.says = append([]string{"a tool reads this as " + name}, f.says...)
		}
		list[p] = f
		g.scripts(name, text, runs)
		return nil
	}
	for _, p := range paths {
		if name := under(as, p); name != "" {
			if err := setting(p, name); err != nil {
				return nil, err
			}
		}
	}
	// A script can change while the file that names it stays as it is. What is
	// there now counts also for a file that changes: it can be left out, or the
	// two versions are put together.
	for _, name := range known {
		file := filepath.Join(dir, name)
		if fi, err := os.Stat(file); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		text, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		g.scripts(name, text, runs)
	}
	var out []toolFile
	for _, p := range paths {
		f, ok := list[p]
		if !ok && (runs[p] || path.Ext(p) == ".go" && runs[path.Join(path.Dir(p), toolfiles.AllGo)]) {
			text, err := c.Text(p)
			if err != nil {
				return nil, err
			}
			ok = toolfiles.Runs(p, text, c.IsProgram(p))
			f = toolFile{p, []string{"a tool runs this"}, c.Version(p)}
		}
		if ok {
			out = append(out, f)
		}
	}
	return out, nil
}

// look finds the files in the folder that set up a tool now.
func (g *goal) look(find func(string) ([]toolfiles.File, error)) error {
	there, err := find(filepath.Join(g.dir, g.sub))
	if errors.Is(err, toolfiles.ErrTooMany) {
		return err
	}
	g.there = nil
	for _, f := range there {
		if p := path.Join(g.sub, f.Name); !strings.HasPrefix(p, "../") {
			g.there = append(g.there, p)
		}
	}
	return nil
}

// known are the names of all files and folders that set up a tool, those that are
// there and those that come.
func (g goal) known() (list []string) {
	have := map[string]bool{}
	add := func(name string) bool {
		if name = path.Clean(name); len(toolfiles.Named([]string{name})) == 0 && !(g.plugins && toolfiles.Plugin(name)) {
			return false
		}
		if !have[name] {
			have[name] = true
			list = append(list, name)
		}
		return true
	}
	for _, name := range slices.Concat(g.change.Paths(), g.there) {
		add(name)
	}
	// Look leaves out what starts nothing now. A link can lead to such a file, so all
	// of them count, however deep they are.
	seen := map[string]bool{}
	var links func(name string)
	links = func(name string) {
		full := filepath.Join(g.dir, name)
		real, err := filepath.EvalSymlinks(full)
		if err != nil || seen[real] || path.Base(name) == "worktrees" { // those are whole copies of the project
			return
		}
		seen[real] = true
		in, _ := os.ReadDir(full)
		for _, e := range in {
			p := path.Join(name, e.Name())
			if e.Type()&os.ModeSymlink != 0 {
				add(p)
			}
			links(p)
		}
	}
	// What is new in a folder can only be known by the folder.
	for at := g.sub; ; at = path.Dir(at) {
		in, _ := os.ReadDir(filepath.Join(g.dir, at)) // it may only come with the change
		for _, e := range in {
			if p := path.Join(at, e.Name()); add(p) {
				links(p)
			}
		}
		if at == "" || at == "." {
			return list
		}
	}
}

// names has for each place the name by which a tool gets there. It follows links,
// so a file counts by each name that leads to it.
func (g goal) names(known []string) map[string]string {
	as := map[string]string{}
	for _, name := range known {
		for _, at := range g.places(name) {
			if as[at] == "" {
				as[at] = name
			}
		}
	}
	return as
}

// under returns the name of what a path is, or is in, by the places of these.
func under(as map[string]string, p string) string {
	for at := p; at != "."; at = path.Dir(at) {
		if name := as[at]; name != "" {
			return name + p[len(at):]
		}
	}
	if name := as[""]; name != "" { // a link to the top folder
		return name + "/" + p
	}
	return ""
}

// scripts adds the places of all that a file makes a tool run.
func (g goal) scripts(name string, text []byte, runs map[string]bool) {
	text = g.relative(text)
	all := toolfiles.Scripts(name, text)
	if g.sub != "" {
		// A tool that is started in a folder also runs there what a file above says.
		all = append(all, toolfiles.Scripts(path.Join(g.sub, name), text)...)
		if rel, err := filepath.Rel(g.sub, name); err == nil && toolfiles.Plugin(name) {
			for _, s := range toolfiles.Scripts(rel, text) {
				all = append(all, path.Join(g.sub, s))
			}
		}
	}
	for _, s := range all {
		for _, at := range g.places(s) {
			runs[at] = true
		}
	}
}

// relative shortens each full path into the folder.
func (g goal) relative(text []byte) []byte {
	all := []string{g.dir}
	if real, err := filepath.EvalSymlinks(g.dir); err == nil {
		all = append(all, real)
	}
	home, _ := os.UserHomeDir()
	for _, dir := range slices.Clone(all) {
		if in, ok := strings.CutPrefix(dir+"/", home+"/"); ok && home != "" {
			for _, h := range []string{"~/", "$HOME/", "${HOME}/"} {
				all = append(all, strings.TrimSuffix(h+in, "/"))
			}
		}
	}
	for _, dir := range all {
		text = bytes.ReplaceAll(text, []byte(dir+"/"), []byte("./"))
	}
	return text
}

// places returns the links on the way to a file, and as the last one where it
// really is.
func (g goal) places(name string) (list []string) {
	at, rest := "", strings.Split(name, "/")
	for steps := 0; len(rest) > 0 && steps < 1000; steps++ { // links can go round
		at, rest = path.Join(at, rest[0]), rest[1:]
		if at == "." || strings.HasPrefix(at, "../") {
			at = g.inside(filepath.Join(g.dir, at)) // it can come back in
		}
		to, ok := g.link(at)
		if !ok {
			continue
		}
		list = append(list, at)
		if at = path.Dir(at); filepath.IsAbs(to) {
			at, to = "", g.inside(to)
		}
		rest = append(strings.Split(filepath.ToSlash(to), "/"), rest...)
	}
	return append(list, at)
}

// inside is a full path as seen from the folder, with nothing for the folder.
func (g goal) inside(full string) string {
	outside := func(rel string, err error) bool { return err != nil || rel == ".." || strings.HasPrefix(rel, "../") }
	rel, err := filepath.Rel(g.dir, full)
	if outside(rel, err) {
		// The folder can have another name too.
		dir, errA := filepath.EvalSymlinks(g.dir)
		real, errB := filepath.EvalSymlinks(full)
		if r, err := filepath.Rel(dir, real); errA == nil && errB == nil && !outside(r, err) {
			rel = r
		}
	}
	if rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

func (g goal) link(p string) (to string, ok bool) {
	switch {
	case p == "" || p == ".." || strings.HasPrefix(p, "../"):
		return "", false // what lies outside is in no change
	case !g.in[p]:
		to, err := os.Readlink(filepath.Join(g.dir, p))
		return to, err == nil
	case !g.change.IsLink(p):
		return "", false
	}
	text, err := g.change.Text(p)
	return string(text), err == nil
}

// startsIn is the folder of a copy that the tools are started in, or nothing for
// its top folder.
func (p *pane) startsIn() string {
	if p.tree == nil {
		return ""
	}
	sub, err := filepath.Rel(p.tree.Path, p.dir)
	if err != nil || sub == "." || sub == ".." || strings.HasPrefix(sub, "../") {
		return ""
	}
	return filepath.ToSlash(sub)
}

// unasked says that nobody has said yes to these files yet.
type unasked struct{ setUp }

func (unasked) Error() string {
	return "it has files that set up a tool, and you decide about these first"
}

// setUp is what a change does to files that set up a tool.
type setUp struct {
	files []toolFile
	patch []byte // all that changes in them
}

// setsUp finds that out, without the versions of files that have a yes already. c is
// the change as it goes into dir, see worktree.Change.Into.
//
// When some of these files are left out, others can set up a tool that did not
// before, for instance behind a link that stays. So they belong to them.
func setsUp(c worktree.Change, dir, sub string, yes map[string]string) (s setUp, err error) {
	seen := map[string]string{}
	maps.Copy(seen, yes)
	for rest := c; ; {
		files, err := toolFiles(rest, dir, sub)
		if err != nil {
			return s, err
		}
		if files = without(files, seen); len(files) == 0 {
			break
		}
		maps.Copy(seen, versions(files))
		s.files = append(s.files, files...)
		if rest, err = rest.Without(toolNames(files)); err != nil {
			return s, err
		}
	}
	if len(s.files) == 0 {
		return s, nil
	}
	s.patch, err = c.Shown(toolNames(s.files), true)
	if n := bytes.Count(append([]byte("\n"), s.patch...), []byte("\ndiff --git ")); err == nil && n < len(s.files) {
		// Nobody can say yes to what they have not seen.
		err = errors.New("git does not show all of what sets up a tool")
	}
	return s, err
}

// apart is what a change does to files that set up a tool, as it goes into dir, and
// the patch of all the others as they are in the change.
func apart(c, goes worktree.Change, dir, sub string) (s setUp, others []byte, err error) {
	if s, err = setsUp(goes, dir, sub, nil); err != nil || len(s.files) == 0 {
		return s, c.Patch, err
	}
	tools := toolNames(s.files)
	others, err = c.Shown(slices.DeleteFunc(c.Paths(), func(p string) bool { return slices.Contains(tools, p) }), false)
	return s, others, err
}

// tooLong reports whether that is more than a dialog can show. Nobody can say yes to
// what they have not seen.
func tooLong(patch []byte) bool {
	return len(patch) > 100_000 || bytes.Count(patch, []byte("\n")) > maxPatch
}

// toolRows shows such a patch, all of it unless it is too long.
func toolRows(patch []byte, w int, rest string, p palette) []canvas.Line {
	limit := maxPatch
	if !tooLong(patch) {
		limit = math.MaxInt
	}
	return patchRows(string(patch), w, limit, rest, p)
}

// onlyAsked is for changes to the person's folder: what sets up a tool there now
// has to be what the box had named, in just that version. sub is as in toolFiles.
func onlyAsked(named []toolFile, dir, sub string) func(worktree.Change) error {
	yes := versions(named)
	return func(c worktree.Change) error {
		files, err := toolFiles(c, dir, sub)
		if err != nil {
			return err
		}
		if files = without(files, yes); len(files) > 0 {
			return fmt.Errorf("something changed meanwhile, and %s would set up a tool there now. Look at it again", names(toolNames(files)))
		}
		return nil
	}
}

// versions are the files by name, as a yes to them is noted.
func versions(files []toolFile) map[string]string {
	yes := map[string]string{}
	for _, f := range files {
		yes[f.name] = f.version
	}
	return yes
}

func without(files []toolFile, yes map[string]string) []toolFile {
	return slices.DeleteFunc(files, func(f toolFile) bool { return yes[f.name] == f.version })
}

func toolNames(files []toolFile) (list []string) {
	for _, f := range files {
		list = append(list, f.name)
	}
	return list
}

// aboutTools shows these files with what they say, all of it.
func (a *App) aboutTools(files []toolFile) func(w int) []canvas.Line {
	return func(w int) []canvas.Line {
		var out []canvas.Line
		for _, f := range files {
			out = append(out, hard(textsafe.Reveal(f.name), w, canvas.Style{Fg: a.theme.Warn})...)
			for _, s := range f.says {
				out = append(out, wrap(canvas.Line{{Text: "  " + textsafe.Reveal(s), Style: canvas.Style{Fg: a.theme.Text}}}, w, 2)...)
			}
		}
		return out
	}
}

const byItself = "A tool reads such files by itself and runs what they name, without a question."
