package acp

import (
	"bytes"
	"cmp"
	"errors"
	"os"
	"path/filepath"

	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// Antigravity runs only in the helper's assigned Border-line worktree.
// Pass nil until the person agrees to the exact project MCP file.
// Bubblewrap limits direct file writes to the copy. Network access remains.
func Antigravity(o provider.Options, tree worktree.Tree, data string, agreed []byte) (provider.Session, error) {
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
	if !approvedMCP(dir, agreed) {
		return nil, errors.New("Antigravity starts servers from .agents/mcp_config.json automatically. Review and approve that file first.")
	}
	servers, err := mcpServers(o)
	if err != nil {
		return nil, err
	}
	o.Dir, o.Mode, o.Command = dir, provider.Ask, cmp.Or(o.Command, "agy")
	return startACP(o, servers, "Antigravity")
}

func approvedMCP(dir string, agreed []byte) bool {
	folder := filepath.Join(dir, ".agents")
	info, err := os.Lstat(folder)
	if err != nil {
		return os.IsNotExist(err)
	}
	if !info.IsDir() {
		return false
	}
	path := filepath.Join(folder, "mcp_config.json")
	info, err = os.Lstat(path)
	if err != nil {
		return os.IsNotExist(err)
	}
	if agreed == nil || !info.Mode().IsRegular() || info.Size() != int64(len(agreed)) {
		return false
	}
	content, err := os.ReadFile(path)
	return err == nil && bytes.Equal(content, agreed)
}
