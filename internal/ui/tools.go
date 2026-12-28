package ui

import (
	"path"
	"slices"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// toolFile is a file of a change that sets up a tool, or a script that such a file
// names. Tools read these by themselves. So they are no usual part of an agent's
// work, and the person decides about them alone.
type toolFile struct {
	name string
	says []string // what it makes a tool do
}

// toolFiles finds them in a change that goes into a folder.
func toolFiles(c worktree.Change, into string) ([]toolFile, error) {
	paths := c.Paths()
	if len(paths) == 0 {
		return nil, nil
	}
	named := toolfiles.Named(paths)
	says, scripts := map[string][]string{}, map[string]bool{}
	for _, name := range named {
		text, err := c.Text(name)
		if err != nil {
			return nil, err
		}
		if text == nil {
			says[name] = []string{"goes away"}
			continue
		}
		says[name] = toolfiles.Says(name, text)
		for _, s := range toolfiles.Scripts(name, text) {
			scripts[path.Clean(s)] = true
		}
	}
	// A script can change while the file that names it stays as it is.
	there, err := toolfiles.Look(into)
	if err != nil {
		return nil, err
	}
	for _, f := range there {
		scripts[f.Name] = true
	}
	var list []toolFile
	for _, name := range paths {
		switch {
		case slices.Contains(named, name):
			list = append(list, toolFile{name, says[name]})
		case scripts[name]:
			list = append(list, toolFile{name, []string{"a tool runs this"}})
		}
	}
	return list, nil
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
