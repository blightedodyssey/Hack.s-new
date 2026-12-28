// Package toolfiles knows the files of a project that set up the agents' tools
// and the editor: hooks, servers, helpers and permissions. A tool starts what
// such a file names by itself, so the person gets to see it first.
//
// toolfiles.go says which files count, says.go puts into words what one does,
// and look.go finds all of them in a folder.
package toolfiles

import (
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
// Not all of them have to exist, because in a command every word can be a file.
// Scripts that are only named by another script outside of the tools' folders
// are not followed.
func Scripts(name string, content []byte) []string {
	return read(name, content).scripts(name)
}

func (f *found) scripts(name string) []string {
	home := "" // where the tool runs that reads this file
	if i := top(name); i > 0 {
		home = path.Clean(name[:i])
	}
	var all []string
	add := func(folder, word string) {
		if word == "" || strings.HasPrefix(word, "-") || strings.HasPrefix(word, "/") || strings.HasPrefix(word, "~") {
			return
		}
		if p := path.Join(folder, word); p != "." && p != ".." && !strings.HasPrefix(p, "../") && !slices.Contains(all, p) {
			all = append(all, p)
		}
	}
	for _, c := range f.commands {
		text := here.ReplaceAllString(c.text, ".")
		folders := []string{"", home, path.Join(home, here.ReplaceAllString(c.dir, "."))}
		for _, m := range moves.FindAllStringSubmatch(text, -1) {
			folders = append(folders, path.Join(home, strings.Trim(m[1], `"'`)))
		}
		slices.Sort(folders)
		for _, folder := range slices.Compact(folders) {
			for _, word := range words(text) {
				if !c.loose || program(word) {
					add(folder, word)
				}
			}
		}
	}
	slices.Sort(all)
	return all
}

const folder = `(?:\$\{?(?:CLAUDE_PROJECT_DIR|workspaceFolder|PWD)(?::-[^}]*)?\}?|\$\(pwd\)|\$\(git rev-parse --show-toplevel\))`

var (
	// here are the ways to write the folder of the project.
	here = regexp.MustCompile(`"` + folder + `"|` + folder)
	// moves is a change of the folder within a command.
	moves  = regexp.MustCompile(`\b(?:cd|pushd)\s+("[^"]+"|'[^']+'|[^\s;&|]+)`)
	quoted = regexp.MustCompile(`"([^"]+)"|'([^']+)'`)
)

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
