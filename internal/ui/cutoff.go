package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// cutOffs says what is half changed in these folders of a project, or in all
// of them, because harness ended in the middle of a keep, an undo or a hand-off.
func cutOffs(root string, in ...string) string {
	list, _ := worktree.CutOffs(root) // an error of git shows up elsewhere too
	var say []string
	for _, c := range list {
		if c.Ref != "" && (len(in) == 0 || slices.ContainsFunc(in, c.In)) {
			say = append(say, c.Error())
		}
	}
	if len(say) == 0 {
		return ""
	}
	return strings.Join(say, "\n") + "\nWhen everything is right again, " + brand.Name + " clean takes this message away."
}

// lookForCutOffs says it at the start, before somebody builds on such files.
func (a *App) lookForCutOffs() tea.Cmd {
	builtIn := slices.IndexFunc(a.panes, func(p *pane) bool { return !p.cli }) // the others don't show it
	dir, p := a.dir, a.panes[max(0, builtIn)]
	return func() tea.Msg {
		root, err := worktree.Root(dir)
		if err != nil {
			return nil
		}
		if s := cutOffs(root); s != "" {
			return noteMsg{p, s, true}
		}
		return nil
	}
}
