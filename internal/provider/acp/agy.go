package acp

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// Antigravity runs only in the helper's assigned Border-line worktree.
// agreed are the files of that copy that set up a tool and that the person has
// said yes to, named as toolfiles.Look(tree.Path) names them. lock says what it
// can still reach from there.
func Antigravity(o provider.Options, tree worktree.Tree, data string, agreed []toolfiles.File) (provider.Session, error) {
	if o.Mode != "" && o.Mode != provider.Ask {
		return nil, errors.New("Antigravity cannot enforce read-only work, even in plan mode.")
	}
	if o.Limited {
		return nil, errors.New("Antigravity needs a trusted project")
	}
	if o.Resume != "" && !safeID.MatchString(o.Resume) {
		return nil, errors.New("invalid ACP session id")
	}
	copy, err := tree.In(data)
	dir, resolve := filepath.EvalSymlinks(o.Dir)
	if err != nil || resolve != nil || !filepath.IsAbs(dir) || dir != tree.Path || dir != copy.Path || dir == tree.Root || !tree.Exists() || tree.Known() != nil {
		return nil, errors.New("Antigravity writes without asking. It needs its own copy of the project.")
	}
	if err := approved(dir, agreed); err != nil {
		return nil, err
	}
	servers, err := mcpServers(o)
	if err != nil {
		return nil, err
	}
	o.Dir, o.Mode, o.Command = dir, provider.Ask, cmp.Or(o.Command, "agy")
	p, err := lock(o, data)
	if errors.Is(err, provider.ErrSignedOut) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("Antigravity is not started, because it can't be locked into its copy: %w", err)
	}
	return startACP(o, p, servers, "Antigravity")
}

// approved makes sure that Antigravity finds nothing in its copy that it would
// run by itself and that the person has not said yes to. Which files those can
// be is for toolfiles to say, as for every other tool.
func approved(dir string, agreed []toolfiles.File) error {
	// A link can lead to what is only there inside the lock.
	for _, name := range toolfiles.AntigravityFolders() {
		if info, err := os.Lstat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			return fmt.Errorf("%s in the copy is not a plain folder, so Antigravity is not started", name)
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("Antigravity is not started, because the files that set up a tool can't all be looked at: %w", err)
		}
	}
	files, err := toolfiles.Look(dir)
	if err != nil {
		return fmt.Errorf("Antigravity is not started, because the files that set up a tool can't all be looked at: %w", err)
	}
	for _, f := range files {
		if strings.HasPrefix(f.Name, "../") {
			continue // the lock hides what is above the copy
		}
		at := filepath.Join(dir, filepath.FromSlash(f.Name))
		real, err := filepath.EvalSymlinks(at)
		yes := slices.ContainsFunc(agreed, func(a toolfiles.File) bool { return a.Name == f.Name && a.Hash == f.Hash })
		if err != nil || real != at || !yes {
			return fmt.Errorf("Antigravity can run what is in %s by itself. Review and approve that file first.", f.Name)
		}
	}
	return nil
}
