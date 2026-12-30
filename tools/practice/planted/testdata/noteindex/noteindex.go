package main

import (
	"bufio"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// Note summarizes one Markdown file.
type Note struct {
	Path  string   `json:"path"`
	Title string   `json:"title"`
	Tags  []string `json:"tags,omitempty"`
	Words int      `json:"words"`
}

// Index holds parsed metadata for a directory of Markdown notes.
type Index struct {
	Notes []Note
}

// Build scans root recursively for .md files, skipping hidden directories.
func Build(root string) (*Index, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fs.ErrInvalid
	}

	var notes []Note
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".md") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()

		note, err := ParseNote(filepath.ToSlash(rel), f)
		if err != nil {
			return err
		}
		notes = append(notes, note)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(notes, func(a, b Note) int {
		return strings.Compare(a.Path, b.Path)
	})
	return &Index{Notes: notes}, nil
}

// ParseNote extracts the first heading, inline #tags, and word count from r.
func ParseNote(relPath string, r io.Reader) (Note, error) {
	n := Note{Path: relPath}
	tagSet := map[string]struct{}{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		if n.Title == "" && strings.HasPrefix(trimmed, "# ") {
			n.Title = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}
		for _, tok := range strings.Fields(line) {
			n.Words++
			if tag, ok := parseTag(tok); ok {
				tagSet[tag] = struct{}{}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return Note{}, err
	}
	if n.Title == "" {
		base := filepath.Base(relPath)
		n.Title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	for tag := range tagSet {
		n.Tags = append(n.Tags, tag)
	}
	slices.Sort(n.Tags)
	return n, nil
}

func parseTag(tok string) (string, bool) {
	if !strings.HasPrefix(tok, "#") || len(tok) < 2 {
		return "", false
	}
	body := strings.TrimRight(tok[1:], ".,;:!?)\"'")
	if body == "" {
		return "", false
	}
	for _, r := range body {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return "", false
		}
	}
	return strings.ToLower(body), true
}

// ByTag returns all notes carrying the given tag (case-insensitive).
func (idx *Index) ByTag(tag string) []Note {
	want := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(tag), "#"))
	var out []Note
	for _, n := range idx.Notes {
		if slices.Contains(n.Tags, want) {
			out = append(out, n)
		}
	}
	return out
}

// Search returns all notes whose title or path contains query (case-insensitive).
func (idx *Index) Search(query string) []Note {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var out []Note
	for _, n := range idx.Notes {
		if strings.Contains(strings.ToLower(n.Title), q) ||
			strings.Contains(strings.ToLower(n.Path), q) {
			out = append(out, n)
		}
	}
	return out
}
