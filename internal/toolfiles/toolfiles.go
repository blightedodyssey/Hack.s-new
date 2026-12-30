// Package toolfiles knows the files of a project that set up the agents' tools
// and the editor: hooks, servers, helpers and permissions. A tool starts what
// such a file names by itself, so the person gets to see it first.
//
// toolfiles.go says which files count, says.go puts into words what one does,
// and look.go finds all of them in a folder.
package toolfiles

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strings"
)

// names are the files and folders that count, in every folder of a project.
// All that lies in such a folder counts too: scripts, skills and helpers of a
// tool are started just like what its settings name.
var names = []string{
	".claude", ".mcp.json", // Claude Code
	".codex",                       // Codex
	".agents", ".agent", ".gemini", // Antigravity, and skills for all of them
	"_agents", "_agent", // Antigravity takes these for the same
	".opencode", "opencode.json", "opencode.jsonc", "tui.json", "tui.jsonc", // OpenCode
	".pi",                         // Pi
	".vscode", ".envrc", ".husky", // the editor, direnv and git
}

// Named returns those of the paths that set up a tool. They are relative to the
// top folder of the project, with slashes.
func Named(paths []string) []string {
	return slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return top(p) < 0 })
}

// top is where in a path the first name that counts begins, or -1. Some disks
// don't tell upper from lower case, and Windows drops dots and spaces at the
// end, so for them other spellings are the same file.
func top(p string) int {
	at := 0
	for part := range strings.SplitSeq(p, "/") {
		for _, n := range names {
			if strings.EqualFold(strings.TrimRight(part, ". "), n) {
				return at
			}
		}
		at += len(part) + 1
	}
	return -1
}

// Scripts returns the files that such a file may name, relative to the top
// folder of the project: a change to one of them changes what is started too.
// Not all of them have to exist, because in a command every word can be a file,
// and Runs says which of those that do can be run. Scripts that are only named
// by another script outside of the tools' folders are not followed.
func Scripts(name string, content []byte) []string {
	all, _ := read(name, content).scripts(name)
	return all
}

// AllGo stands for all Go files of a folder in what Scripts returns, because
// "go run" gets a folder and takes all of them.
const AllGo = "*.go"

// Plugins reports whether one of these files is a list of plugins for Antigravity.
// Such a list can name any folder of the project, and in more ways than are known
// here. So with one of them each file that Plugin knows counts, wherever it lies.
func Plugins(paths []string) bool {
	return slices.ContainsFunc(paths, func(p string) bool { return top(p) >= 0 && called(p, "plugins.json") })
}

// plugin are the files by which a plugin starts something.
var plugin = []string{"hooks.json", "mcp_config.json", "mcp.json", "sidecars.json", "sidecar.json", "plugin.json"}

// Plugin reports whether a file is one of these.
func Plugin(p string) bool { return called(p, plugin...) }

// called reports whether a file has one of these names, see top.
func called(p string, names ...string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(strings.TrimRight(path.Base(p), ". "), n) })
}

// scripts returns them by their shortest names. up are those that go up on the
// way, as they stand there: after a link, that leads somewhere else.
func (f *found) scripts(name string) (all, up []string) {
	home := "" // where the tool runs that reads this file
	if i := top(name); i > 0 {
		home = path.Clean(name[:i])
	}
	seen := map[string]bool{}
	add := func(folder, word string) {
		if word == "" || strings.HasPrefix(word, "-") || strings.HasPrefix(word, "/") || strings.HasPrefix(word, "~") {
			return
		}
		if p := path.Join(folder, word); p != "." && p != ".." && !strings.HasPrefix(p, "../") && !seen[p] {
			seen[p] = true
			all = append(all, p)
		}
		if p := asWritten(folder, word); strings.Contains(p, "/../") && !seen[p] {
			seen[p] = true
			up = append(up, p)
		}
	}
	for _, v := range f.files {
		for _, folder := range []string{"", home, path.Dir(name)} {
			add(folder, here.ReplaceAllString(v, "."))
		}
	}
	for _, c := range f.commands {
		text := writes.ReplaceAllString(here.ReplaceAllString(c.text, "."), " ")
		for _, m := range modules.FindAllStringSubmatch(text, -1) {
			text += " " + strings.ReplaceAll(m[1], ".", "/")
		}
		dir, from := here.ReplaceAllString(c.dir, "."), []string{home}
		if Plugin(name) { // it has a way to name its own folder, which we don't know
			text = someFolder.ReplaceAllString(text, "./")
			if dir != "" {
				dir = someFolder.ReplaceAllString(dir+"/", "./")
			}
			from = append(from, path.Dir(name))
		}
		folders := append([]string{""}, from...)
		for _, at := range from {
			on := asWritten(at, dir) // from one to the next
			folders = append(folders, on)
			for i, m := range moves.FindAllStringSubmatch(text, -1) {
				to := strings.Trim(m[1], `"'`)
				folders = append(folders, asWritten(at, dir, to), asWritten(at, to))
				if i < 50 { // these names get longer and longer
					on = asWritten(on, to)
					folders = append(folders, on)
				}
			}
		}
		slices.Sort(folders)
		list := words(text)
		runner := slices.ContainsFunc(list, func(word string) bool { return runners[path.Base(word)] })
		for _, folder := range slices.Compact(folders) {
			for _, word := range list {
				if c.loose && !program(word) {
					continue
				}
				add(folder, word)
				if c.loose || !runner {
					continue
				}
				for _, name := range stands[word] {
					add(folder, name)
				}
				// It also takes a folder, and a name without its end.
				if path.Ext(word) == "" {
					for _, end := range []string{".js", ".mjs", ".cjs", ".ts", ".py"} {
						add(folder, word+end)
					}
				}
				for _, name := range inFolder {
					add(folder, word+"/"+name)
				}
				if slices.Contains(list, "go") {
					add(folder, word+"/"+AllGo)
				}
			}
		}
	}
	slices.Sort(all)
	return all, up
}

// asWritten is path.Join without making ".." shorter.
func asWritten(parts ...string) string {
	all := strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), "/")
	names := slices.DeleteFunc(strings.Split(all, "/"), func(p string) bool { return p == "" || p == "." })
	if strings.HasPrefix(all, "/") {
		return "/" + strings.Join(names, "/")
	}
	return strings.Join(names, "/")
}

// whole are the files that are named by their full path.
func (f *found) whole() (all []string) {
	for _, c := range f.commands {
		for _, w := range words(c.text) {
			if !c.loose || program(w) {
				all = append(all, w)
			}
		}
	}
	return slices.DeleteFunc(append(all, f.files...), func(s string) bool { return !path.IsAbs(s) })
}

// change does something with every text that can name a file.
func (f *found) change(do func(string) string) {
	for i, c := range f.commands {
		f.commands[i].text, f.commands[i].dir = do(c.text), do(c.dir)
	}
	for i, name := range f.files {
		f.files[i] = do(name)
	}
}

// Runs reports whether a file that a command names can be a program, or can name
// one itself. The rest is data, such as the database of a server. That changes
// all the time, and a question about each change of it would soon be answered
// without a look.
func Runs(name string, content []byte, exec bool) bool {
	if exec || bytes.HasPrefix(content, []byte("#!")) {
		return true
	}
	base := strings.ToLower(path.Base(name))
	switch path.Ext(base) {
	case ".db", ".db3", ".sqlite", ".sqlite3", ".log", ".out", ".txt", ".md", ".csv", ".tsv", ".jsonl", ".ndjson",
		".pid", ".lock", ".html", ".css", ".svg", ".png", ".jpg":
		return false
	case ".json", ".jsonc", ".toml", ".yaml", ".yml":
		return base == "package.json" || strings.HasPrefix(base, "deno.") || stood(base) || len(read(name, content).commands) > 0 || top(name) >= 0
	}
	return true
}

const folder = `(?:\$\{?(?:CLAUDE_PROJECT_DIR|workspaceFolder|PWD)(?::-[^}]*)?\}?|\$\(pwd\)|\$\(git rev-parse --show-toplevel\))`

var (
	// here are the ways to write the folder of the project.
	here = regexp.MustCompile(`"` + folder + `"|` + folder)
	// someFolder is one that a variable stands for.
	someFolder = regexp.MustCompile(`"?\$\{?\w+\}?"?/`)
	// moves is a change of the folder within a command.
	moves = regexp.MustCompile(`\b(?:cd|pushd)\s+("[^"]+"|'[^']+'|[^\s;&|]+)`)
	// modules are how Python names a file in a folder.
	modules = regexp.MustCompile(`\s-m\s+([\w.]+)`)
	// writes are the files that a command only fills.
	writes = regexp.MustCompile(`>+\s*(?:"[^"]+"|'[^']+'|[^\s;&|()]+)`)
	quoted = regexp.MustCompile(`"([^"]+)"|'([^']+)'`)
)

var (
	makefiles = []string{"GNUmakefile", "makefile", "Makefile"}
	// stands are the files that a program reads without being told their name.
	stands = map[string][]string{
		"make": makefiles, "gmake": makefiles, "just": {"justfile", "Justfile", ".justfile"},
		"npm": {"package.json", ".npmrc"}, "pnpm": {"package.json", ".npmrc"}, "yarn": {"package.json", ".npmrc", ".yarnrc.yml"},
		"bun": {"package.json", "bunfig.toml"}, "deno": {"deno.json", "deno.jsonc"},
		// It installs what these name and builds the project, which runs its setup.py.
		"uv": {"pyproject.toml", "uv.toml", "setup.py"},
	}
	// runners take a folder, or a file without its end.
	runners = map[string]bool{
		"node": true, "bun": true, "deno": true, "tsx": true, "ts-node": true, "npm": true, "pnpm": true, "yarn": true,
		"python": true, "python3": true, "uv": true, "go": true, "make": true, "gmake": true, "just": true,
	}
	// inFolder are the files that stand for the folder they are in.
	inFolder = append([]string{"__main__.py", "__init__.py", "package.json", "index.js", "index.mjs", "index.cjs", "index.ts"}, makefiles...)
)

// stood reports whether a program reads a file of this name without being told it.
func stood(base string) bool {
	for _, all := range stands {
		if slices.ContainsFunc(all, func(n string) bool { return strings.EqualFold(n, base) }) {
			return true
		}
	}
	return false
}

// words are the parts of a command that can be a file. One in quotes counts as
// a whole and in its parts, because it can be a command itself.
func words(s string) []string {
	all := strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" \t\r\n\"'`;|&()<>=,:$[]{}", r) })
	for _, m := range quoted.FindAllStringSubmatch(s, -1) {
		all = append(all, m[1]+m[2])
	}
	return all
}

// program reports whether a word looks like a script and not like data. In a
// script most names are data, and those change all the time.
func program(word string) bool {
	switch strings.ToLower(path.Ext(word)) {
	case ".sh", ".bash", ".zsh", ".fish", ".py", ".js", ".mjs", ".cjs", ".ts", ".mts", ".rb", ".pl", ".lua", ".php", ".ps1", ".bat", ".cmd", ".exe":
		return true
	case "":
		return strings.Contains(word, "/")
	}
	return false
}
