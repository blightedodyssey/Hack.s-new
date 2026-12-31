package acp

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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
		return nil, errors.New("Border-line can't make Antigravity ask before it writes. It needs its own copy of the project.")
	}
	if err := approved(dir, agreed); err != nil {
		return nil, err
	}
	servers, err := mcpServers(o)
	if err != nil {
		return nil, err
	}
	o.Dir, o.Mode, o.Command = dir, provider.Ask, cmp.Or(o.Command, "agy")
	p, own, err := lock(o, data)
	if errors.Is(err, provider.ErrSignedOut) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("Antigravity is not started, because it can't be locked into its copy: %w", err)
	}
	s, err := startACP(o, p, servers, "Antigravity")
	if err != nil {
		return nil, err
	}
	s.look = func() error { return stillClosed(dir, own) }
	return s, nil
}

// stillClosed looks again, before each message, for what the window can't see
// among the files that it asks about.
func stillClosed(dir, own string) error {
	err := noLinks(dir)
	if err == nil {
		err = noOtherFolder(dir)
	}
	if err == nil {
		err = noWayTo(own, dir)
	}
	if err == nil {
		return nil
	}
	// It runs already, so these words would not be true.
	why := strings.TrimSuffix(err.Error(), ", so Antigravity is not started")
	for _, start := range []string{"Antigravity is not started, because ", "Antigravity is not started because of "} {
		why = strings.TrimPrefix(why, start)
	}
	return errors.New(why)
}

// approved makes sure that Antigravity finds nothing in its copy that it would
// run by itself and that the person has not said yes to. Which files those can
// be is for toolfiles to say, as for every other tool.
func approved(dir string, agreed []toolfiles.File) error {
	if err := noLinks(dir); err != nil {
		return err
	}
	if err := noOtherFolder(dir); err != nil {
		return err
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
		if err == nil && real != at {
			return isLink(dir, at)
		}
		if err != nil || !yes {
			return fmt.Errorf("Antigravity can run what is in %s by itself. Review and approve that file first.", f.Name)
		}
	}
	return nil
}

// noLinks makes sure that there is no link in any folder of the copy that
// Antigravity takes for its own. A link can lead to what is only there inside
// the lock, where nobody could look at it before saying yes.
func noLinks(dir string) error {
	for _, name := range toolfiles.AntigravityFolders() {
		top := filepath.Join(dir, name)
		err := filepath.WalkDir(top, func(at string, e fs.DirEntry, err error) error {
			switch {
			case at == top && errors.Is(err, fs.ErrNotExist):
				return nil
			case err != nil:
				return fmt.Errorf("Antigravity is not started, because the files that set up a tool can't all be looked at: %w", err)
			case at == top && !e.IsDir():
				return fmt.Errorf("%s in the copy is not a plain folder, so Antigravity is not started", name)
			case e.Type()&fs.ModeSymlink != 0:
				return isLink(dir, at)
			case !e.IsDir() && !e.Type().IsRegular(): // a pipe would never end
				return fmt.Errorf("%s in the copy is not a plain file, so Antigravity is not started", inCopy(dir, at))
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func isLink(dir, at string) error {
	return fmt.Errorf("%s in the copy is a link, so Antigravity is not started", inCopy(dir, at))
}

// inCopy is what a file is called in the copy.
func inCopy(dir, at string) string {
	rel, _ := filepath.Rel(dir, at)
	return filepath.ToSlash(rel)
}

// noOtherFolder makes sure that the project's settings don't name one more
// folder with hooks and servers, because nobody has looked into that one.
func noOtherFolder(dir string) error {
	const most = 1 << 20
	at := filepath.Join(dir, ".gemini", "config.json")
	info, err := os.Stat(at)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var content []byte
	if err == nil && info.Size() > most {
		err = errors.New("it is too big")
	}
	if err == nil {
		content, err = os.ReadFile(at)
	}
	var keys map[string]json.RawMessage
	if err == nil {
		err = json.Unmarshal(content, &keys)
	}
	for key := range keys {
		if strings.EqualFold(strings.ReplaceAll(key, "_", ""), "personalCustomizationDir") {
			err = errors.New("it names a folder of its own for each person")
		}
	}
	if err != nil {
		return fmt.Errorf("Antigravity is not started because of .gemini/config.json in the copy: %w", err)
	}
	return nil
}
