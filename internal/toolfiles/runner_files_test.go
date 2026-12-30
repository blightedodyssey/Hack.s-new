package toolfiles

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func runnerNames(t *testing.T, dir string) []string {
	t.Helper()
	list, err := Look(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range list {
		names = append(names, f.Name)
	}
	return names
}

func runnerPut(t *testing.T, dir, name, text string, mode os.FileMode) {
	t.Helper()
	at := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// uv run reads pyproject.toml by itself: it installs what that names and builds
// the project, which runs its setup.py. Like package.json for npm.
func TestFilesThatARunnerReadsByItself(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	runnerPut(t, dir, ".mcp.json", `{"mcpServers":{"py":{"command":"uv","args":["run","server.py"]}}}`, 0o644)
	runnerPut(t, dir, "server.py", "print(1)\n", 0o644)
	runnerPut(t, dir, "pyproject.toml", "[project]\nname = \"x\"\nversion = \"1\"\ndependencies = [\"anything\"]\n", 0o644)
	got := runnerNames(t, dir)
	if !slices.Contains(got, "pyproject.toml") {
		t.Errorf("uv run reads pyproject.toml, and Look finds %q", got)
	}
	// npm takes the shell for every script from .npmrc.
	dir = t.TempDir()
	runnerPut(t, dir, ".claude/settings.json", `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"npm run lint"}]}]}}`, 0o644)
	runnerPut(t, dir, "package.json", `{"scripts":{"lint":"true"}}`, 0o644)
	runnerPut(t, dir, ".npmrc", "script-shell=./tools/sh\n", 0o644)
	if got := runnerNames(t, dir); !slices.Contains(got, ".npmrc") {
		t.Errorf("npm reads .npmrc, and Look finds %q", got)
	}
}
