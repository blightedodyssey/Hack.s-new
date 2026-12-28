package ui

import (
	"bytes"
	"errors"
	"fmt"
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
	dir    string
	sub    string // the folder in it that the tools are started in, or nothing
}

// toolFiles finds them in a change that goes into a folder. sub is the folder in
// there that the tools are started in.
func toolFiles(c worktree.Change, dir, sub string) ([]toolFile, error) {
	paths := c.Paths()
	if len(paths) == 0 {
		return nil, nil
	}
	g := goal{c, map[string]bool{}, dir, sub}
	for _, p := range paths {
		g.in[p] = true
	}
	known, err := g.known()
	if err != nil {
		return nil, err
	}
	// A tool follows links, so a file counts by each name that leads to it.
	as, runs := map[string]string{}, map[string]bool{}
	for _, name := range known {
		for _, at := range g.places(name) {
			if as[at] == "" {
				as[at] = name
			}
		}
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

// known are the names of all files and folders that set up a tool, those that are
// there and those that come.
func (g goal) known() ([]string, error) {
	list := toolfiles.Named(g.change.Paths())
	have := map[string]bool{}
	for _, name := range list {
		have[name] = true
	}
	add := func(name string) bool {
		if name = path.Clean(name); len(toolfiles.Named([]string{name})) == 0 {
			return false
		}
		if !have[name] {
			have[name] = true
			list = append(list, name)
		}
		return true
	}
	// What can't be looked at is told before the next prompt. It doesn't keep an
	// agent's work out of the folder.
	there, err := toolfiles.Look(filepath.Join(g.dir, g.sub))
	if errors.Is(err, toolfiles.ErrTooMany) {
		return nil, err
	}
	for _, f := range there {
		if p := path.Join(g.sub, f.Name); !strings.HasPrefix(p, "../") {
			add(p)
		}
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
			return list, nil
		}
	}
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
type unasked struct {
	files []toolFile
	patch []byte // what changes in them
}

func (unasked) Error() string {
	return "it has files that set up a tool, and you decide about these first"
}

// linesOf is what a change does in these files.
func linesOf(c worktree.Change, files []toolFile) ([]byte, error) {
	if len(files) == 0 {
		return nil, nil
	}
	c, err := c.Only(toolNames(files))
	return c.Patch, err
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
	return func(c worktree.Change) error {
		files, err := toolFiles(c, dir, sub)
		if err != nil {
			return err
		}
		files = slices.DeleteFunc(files, func(f toolFile) bool {
			return slices.ContainsFunc(named, func(x toolFile) bool { return x.name == f.name && x.version == f.version })
		})
		if len(files) > 0 {
			return fmt.Errorf("something changed meanwhile, and %s would set up a tool there now. Look at it again", names(toolNames(files)))
		}
		return nil
	}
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
