// Package toolfiles is a stand-in for the real one, which another branch brings.
package toolfiles

import "strings"

type File struct {
	Name, Hash string
	Says       []string
}

func Named(paths []string) (list []string) {
	for _, p := range paths {
		if strings.HasPrefix(p, ".claude/") || p == ".mcp.json" {
			list = append(list, p)
		}
	}
	return list
}

func Says(name string, content []byte) []string    { return []string{"runs " + string(content)} }
func Scripts(name string, content []byte) []string { return strings.Fields(string(content)) }
func Look(dir string) ([]File, error)              { return nil, nil }
