package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

type reader func([]byte) (int, error)

func (r reader) Read(p []byte) (int, error) { return r(p) }

// While clean asks about one session, a window can still have written to
// another. What counts is what that one holds now.
func TestCleanForgetsOnlyEmptySessions(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	saved := map[string]*session.Session{}
	save := func(name string, tile session.Tile) *session.Session {
		s := session.New("/gone")
		tile.Provider = "claude"
		s.Tiles = []session.Tile{tile}
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		saved[name] = s
		return s
	}
	file := func(s *session.Session) string {
		return filepath.Join(config.DataDir(), "sessions", s.ID+".json")
	}
	save("empty", session.Tile{})
	save("talked", session.Tile{ID: "abc"})
	unsent := save("holds an unsent message", session.Tile{})
	unsent.Draft = "half a sentence"
	if err := unsent.Save(); err != nil {
		t.Fatal(err)
	}
	busy := save("written to", session.Tile{})
	past := time.Now().Add(-time.Hour)
	for _, s := range saved {
		if err := os.Chtimes(file(s), past, past); err != nil {
			t.Fatal(err)
		}
	}
	// The newest comes first, and nobody can tell what its copy holds.
	s := save("asked about", session.Tile{})
	copied := worktree.Planned("/gone", strings.Repeat("a", 40), config.DataDir(), s.ID, "claude")
	s.Tiles[0].Tree = &copied
	if err := os.MkdirAll(copied.Path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	asked := 0
	err := clean(reader(func(p []byte) (int, error) {
		asked++
		busy.Tiles[0].ID = "def"
		if err := busy.Save(); err != nil {
			t.Error(err)
		}
		return copy(p, "\n"), nil
	}), &out)
	if err != nil || asked != 1 {
		t.Fatalf("%d questions, %v:\n%s", asked, err, &out)
	}
	for name, s := range saved {
		if _, err := os.Stat(file(s)); (err == nil) != (name != "empty") {
			t.Errorf("the session %q: %v", name, err)
		}
	}
}
