package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const source = "../.."

func TestTheNoticesAreUpToDate(t *testing.T) {
	// Go keeps the result of a test until a file changes that it has read.
	for _, name := range []string{"go.mod", "go.sum"} {
		if _, err := os.ReadFile(filepath.Join(source, name)); err != nil {
			t.Fatal(err)
		}
	}
	want, err := notices(source)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(source, file))
	if err != nil || string(got) != want {
		t.Errorf("%s is not up to date (%v). Run: go run ./tools/notices", file, err)
	}
	// The short file beside it, which Apache's licence asks others to keep.
	notice, err := os.ReadFile(filepath.Join(source, "NOTICE"))
	if err != nil || !strings.Contains(string(notice), file) {
		t.Errorf("NOTICE does not lead to %s (%v)", file, err)
	}
}

func TestALicenceThatNobodyHasLookedAt(t *testing.T) {
	for name, text := range map[string]string{
		"no file": "", "words of its own": "Ask me first.",
		"GPL": "GNU GENERAL PUBLIC LICENSE\n   Version 3, 29 June 2007",
		"two": "Permission is hereby granted, free of charge, to any person\n\nMozilla Public License Version 2.0",
	} {
		dir := t.TempDir()
		if text != "" {
			if err := os.WriteFile(filepath.Join(dir, "COPYING"), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if p, err := (module{"example.com/x", "v1.0.0", dir}).licences(); err == nil {
			t.Errorf("%s: took %q", name, p.text)
		}
	}
}
