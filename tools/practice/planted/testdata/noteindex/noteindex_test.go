package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseNote(t *testing.T) {
	src := "# Weekly Plan\n\nFinish #Go-tests and review #backend, then ship #go-tests.\n"
	got, err := ParseNote("plans/week.md", strings.NewReader(src))
	if err != nil {
		t.Fatalf("ParseNote: %v", err)
	}
	if got.Title != "Weekly Plan" {
		t.Fatalf("Title = %q, want Weekly Plan", got.Title)
	}
	if !slices.Equal(got.Tags, []string{"backend", "go-tests"}) {
		t.Fatalf("Tags = %v, want [backend go-tests]", got.Tags)
	}
	if got.Words != 11 {
		t.Fatalf("Words = %d, want 11", got.Words)
	}
}

func TestBuildAndQuery(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("inbox.md", "# Inbox\nCheck #todo items.\n")
	write("sub/guide.md", "No heading here, only #docs.\n")
	write(".hidden/secret.md", "# Ignored\n#todo\n")
	write("notes.txt", "plain text ignored\n")

	idx, err := Build(dir)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(idx.Notes) != 2 {
		t.Fatalf("got %d notes, want 2: %+v", len(idx.Notes), idx.Notes)
	}
	if idx.Notes[0].Path != "inbox.md" || idx.Notes[1].Title != "guide" {
		t.Fatalf("unexpected notes: %+v", idx.Notes)
	}
	if got := idx.ByTag("TODO"); len(got) != 1 || got[0].Path != "inbox.md" {
		t.Fatalf("ByTag(TODO) = %+v", got)
	}
	if got := idx.Search("guide"); len(got) != 1 || got[0].Path != "sub/guide.md" {
		t.Fatalf("Search(guide) = %+v", got)
	}
}

func TestBuildMissingDir(t *testing.T) {
	if _, err := Build(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error for missing directory")
	}
}
