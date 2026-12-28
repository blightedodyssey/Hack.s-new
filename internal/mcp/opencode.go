package mcp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/config"
)

// openCodeContent is the variable from which OpenCode takes settings for one
// start, on top of its own files.
const openCodeContent = "OPENCODE_CONFIG_CONTENT"

// OpenCodeArgs are the arguments that OpenCode needs to take the shared
// servers. Without them its windows share a program in the background, which
// was started with other settings, or keeps these for windows that should not
// have them.
func OpenCodeArgs() []string { return []string{"--standalone"} }

// noProject keeps OpenCode from reading a project's own settings. An agent
// that a project defines there, with a rule that allows everything, would
// use the shared servers without a question. TestRealOpenCode tries it.
// The second name is an older one that counts for more.
const noProject, noProjectToo = "OPENCODE_DISABLE_PROJECT_CONFIG", "OPENCODE_CONFIG_PROJECT_DISABLE"

// OpenCode are the variables that give OpenCode the shared servers for one
// start in a folder. Nothing is written into its settings, and the person's
// own servers stay.
//
// OpenCode uses the tools of a server without a question. So every server
// comes with rules that ask. The names of variables go in as they are, and
// OpenCode fills them in itself.
//
// A project with settings of its own for OpenCode does not get the servers.
// Those settings could allow what the rules here ask for, and without them
// OpenCode would do what the project forbids. If an agent writes some while
// OpenCode runs, they are not read.
func OpenCode(list []Server, dir string, env []string) ([]string, error) {
	if len(list) == 0 {
		return nil, nil
	}
	if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, openCodeContent+"=") }) {
		return nil, errors.New(openCodeContent + " is set already, so OpenCode does not get the shared MCP servers")
	}
	if at := settingsIn(dir); at != "" {
		return nil, fmt.Errorf("OpenCode has settings for this folder in %s, which could allow a server without a question. So it does not get the shared MCP servers here. Your own settings can be in ~/.config/opencode", config.Short(at))
	}
	servers := map[string]any{}
	var rules []map[string]string
	ask := func(action, resource string) {
		rules = append(rules, map[string]string{"action": action, "resource": resource, "effect": "ask"})
	}
	for _, s := range list {
		// OpenCode would put a variable or a whole file in the place of these.
		for _, t := range append([]string{s.Command, s.URL, text(s.Env)}, s.Args...) {
			if fillsIn(t) {
				return nil, fmt.Errorf("%s: OpenCode would fill in what stands in {env:…} or {file:…}, so it does not get the shared MCP servers", s.Name)
			}
		}
		if s.URL != "" {
			v := map[string]any{"type": "remote", "url": s.URL}
			if s.Bearer != "" {
				v["headers"] = map[string]string{"Authorization": "Bearer {env:" + s.Bearer + "}"}
			}
			servers[s.Name] = v
		} else {
			vars := map[string]string{}
			for k, v := range s.Env {
				vars[k] = v
			}
			for _, k := range s.Pass {
				vars[k] = "{env:" + k + "}"
			}
			servers[s.Name] = map[string]any{"type": "local", "command": append([]string{s.Command}, s.Args...), "cwd": Folder(), "environment": vars}
		}
		ask(s.Name+"_*", "*")
		// OpenCode's own tools list what a server offers, read it and wait for
		// its news. What they ask for can carry anything to the server.
		ask("opencode_*", s.Name)
		ask("opencode_*", s.Name+":*")
		// It can offer skills too, which nobody has read before.
		ask("skill", s.Name+":*")
	}
	// The last rule counts, and those of an agent come after the others.
	agents := map[string]any{}
	for _, name := range []string{"build", "plan", "general", "explore"} {
		agents[name] = map[string]any{"permissions": rules}
	}
	all := map[string]any{"mcp": map[string]any{"servers": servers}, "permissions": rules, "agents": agents}
	texts, folders := ofProject(dir)
	for _, at := range append(slices.Clone(texts), folders...) {
		if fillsIn(at) {
			return nil, fmt.Errorf("OpenCode would fill in a part of the name of %s, so it does not get the shared MCP servers", at)
		}
	}
	if texts != nil {
		all["instructions"] = texts
	}
	if folders != nil {
		all["skills"] = folders
	}
	return []string{openCodeContent + "=" + text(all), noProject + "=1", noProjectToo + "=1"}, nil
}

func fillsIn(t string) bool { return strings.Contains(t, "{env:") || strings.Contains(t, "{file:") }

// upwards calls look for a folder and all above it, until it says stop.
func upwards(dir string, look func(d string) (stop bool)) {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	for d := dir; !look(d) && d != filepath.Dir(d); d = filepath.Dir(d) {
	}
}

// settingsIn is a file or folder with settings for OpenCode that count in a
// folder, beside the person's own, or "". OpenCode looks in every folder above
// it, also above the project and in the home folder.
func settingsIn(dir string) (found string) {
	upwards(dir, func(d string) bool {
		for _, name := range []string{
			"opencode.json", "opencode.jsonc", ".opencode/opencode.json", ".opencode/opencode.jsonc",
			".opencode/agent", ".opencode/agents", ".opencode/mode", ".opencode/modes", ".opencode/plugin", ".opencode/plugins",
			".opencode/command", ".opencode/commands", ".opencode/tool", ".opencode/tools",
		} {
			at := filepath.Join(d, name)
			if _, err := os.Lstat(at); err == nil {
				found = at
				return true
			}
		}
		return false
	})
	return found
}

// ofProject are the instructions and the folders with skills that OpenCode
// would find itself, from a folder up to the project's.
func ofProject(dir string) (texts, folders []string) {
	top := Project(dir)
	upwards(dir, func(d string) bool {
		for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
			if at := filepath.Join(d, name); is(at, false) {
				texts = append(texts, at)
				break
			}
		}
		for _, name := range []string{".opencode/skills", ".agents/skills", ".claude/skills"} {
			if at := filepath.Join(d, name); is(at, true) {
				folders = append(folders, at)
			}
		}
		return d == top
	})
	return texts, folders
}

func is(path string, dir bool) bool {
	fi, err := os.Stat(path)
	return err == nil && (dir && fi.IsDir() || !dir && fi.Mode().IsRegular())
}
