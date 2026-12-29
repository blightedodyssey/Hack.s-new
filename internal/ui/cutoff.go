package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// cutOffs says what is half changed in these folders of a project, or in all
// of them, because Border-line ended in the middle of a keep, an undo or a
// hand-off.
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
	return beforeCommand(strings.Join(say, "\n"), "When everything is right again, "+brand.Name+" clean takes this message away.")
}

// beforeCommand puts extra before the final "Run it in that folder:\ngit restore ..."
// lines so the recovery command stays at the bottom of short tiles.
func beforeCommand(text, extra string) string {
	const marker = "Run it in that folder:\n"
	if i := strings.LastIndex(text, marker); i >= 0 {
		head := strings.TrimRight(text[:i], " \n")
		if head != "" {
			head += "\n"
		}
		return head + extra + "\n" + text[i:]
	}
	return text + "\n" + extra
}

// lookForCutOffs says it at the start, before somebody builds on such files.
func (a *App) lookForCutOffs() tea.Cmd {
	dir, p := a.dir, a.reader()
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
