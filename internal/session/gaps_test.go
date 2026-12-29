package session

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// RememberMore must not overwrite a stricter trust choice saved by another
// window, while still adding agreed files when the trust level matches.
func TestRememberMoreRespectsRestrictionFromOtherWindow(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "proj")

	if err := Remember(dir, Trust{At: time.Now(), Limited: false}); err != nil {
		t.Fatal(err)
	}
	// Another window restricts the folder to "don't run its programs".
	if err := Remember(dir, Trust{At: time.Now(), Limited: true}); err != nil {
		t.Fatal(err)
	}

	// The first window still holds Limited=false and tries to add an agreed file.
	stale := Trust{At: time.Now(), Limited: false}
	stale.Agree(".mcp.json", "h1")
	if err := RememberMore(dir, stale); err != nil {
		t.Fatal(err)
	}
	got, ok := Trusted(dir)
	if !ok {
		t.Fatal("folder trust vanished")
	}
	if !got.Limited {
		t.Fatal("RememberMore overwrote Limited=true back to Limited=false")
	}
	if got.Agreed(".mcp.json", "h1") {
		t.Fatal("RememberMore recorded file approval from a mismatched trust level")
	}

	// Matching trust level must still persist newly agreed files.
	matching := Trust{At: time.Now(), Limited: true}
	matching.Agree("Makefile", "h2")
	if err := RememberMore(dir, matching); err != nil {
		t.Fatal(err)
	}
	got, _ = Trusted(dir)
	if !got.Limited || !got.Agreed("Makefile", "h2") {
		t.Fatalf("RememberMore with matching trust level did not save agreed file: %+v", got)
	}
}

// Tile.Empty must treat a saved conversation id, unsent waiting messages, or
// Load drop notices as non-empty so Close does not delete the session.
func TestTileEmptyAndWorthPreserveIDWaitingAndDropped(t *testing.T) {
	cases := []struct {
		name  string
		tile  Tile
		empty bool
	}{
		{"notice only", Tile{Log: []Entry{{Kind: "notice", Text: "info"}}}, true},
		{"conversation id only", Tile{ID: "conv-123"}, false},
		{"waiting message only", Tile{Waiting: []string{"unsent prompt"}}, false},
		{"dropped notice only", Tile{Dropped: []string{"copy was left out"}}, false},
		{"user log entry only", Tile{Log: []Entry{{Kind: "you", Text: "hello"}}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.tile.Empty(); got != tc.empty {
				t.Fatalf("Tile.Empty() = %v, want %v", got, tc.empty)
			}
			s := Session{Tiles: []Tile{tc.tile}}
			if got := s.Worth(); got != !tc.empty {
				t.Fatalf("Session.Worth() = %v, want %v", got, !tc.empty)
			}
		})
	}
}

// Load must reject non-id paths even if a valid JSON file exists outside the
// sessions folder.
func TestLoadRejectsPathTraversalID(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	s := New("/tmp/proj")
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(folder(), 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(config.DataDir(), "outside.json")
	if err := os.WriteFile(outside, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load("../outside"); !errors.Is(err, errID) {
		t.Fatalf("Load(\"../outside\") err = %v, want %v", err, errID)
	}
}

// A tile without a copy must not stop Load from checking copies on later tiles.
func TestLoadChecksCopiesAfterTileWithoutCopy(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	s := New("/tmp/proj")
	s.Tiles = []Tile{
		{Provider: "claude", View: "built-in", Direct: true},
		{
			Provider: "codex",
			View:     "built-in",
			Tree:     &worktree.Tree{Root: "/tmp/proj", Path: "/tmp/outside-worktree"},
		},
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := Load(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Tiles[1].Tree != nil {
		t.Fatalf("Load kept outside copy on tile after direct tile: %+v", got.Tiles[1].Tree)
	}
	if len(got.Tiles[1].Dropped) == 0 {
		t.Fatal("Load did not record drop notice for outside copy")
	}
}

// Latest must fall back to full parsing when dir is near the top of the file
// but updated appears later than top()'s prefix window.
func TestLatestFallsBackWhenUpdatedIsPastTopPrefix(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(folder(), 0o700); err != nil {
		t.Fatal(err)
	}

	older := "20260101-010101-aaaa"
	newer := "20260101-010102-bbbb"

	tOld := time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)
	tNew := time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC)

	// Older session: standard layout, Updated is 1 minute newer than the
	// newer session's file mtime so dropping the glance fallback always picks
	// the wrong session rather than tying.
	sOld := &Session{
		Version: version, ID: older, Dir: dir, Created: tOld, Updated: tOld.Add(time.Minute),
		Tiles: []Tile{{Provider: "claude", ID: "c1"}},
	}
	bOld, err := json.Marshal(sOld)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path(older), bOld, 0o600); err != nil {
		t.Fatal(err)
	}

	// Newer session: dir at top, large title pushes updated past top()'s 64 KiB
	// read prefix, and file mtime is set older (like after a backup restore).
	pad := strings.Repeat("x", 70000)
	rawNew := `{"version":3,"id":"` + newer + `","dir":` + mustJSON(t, dir) + `,"title":"` + pad + `","created":"` + tNew.Format(time.RFC3339) + `","updated":"` + tNew.Format(time.RFC3339) + `","tiles":[{"provider":"claude","id":"c2"}]}`
	if err := os.WriteFile(path(newer), []byte(rawNew), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path(newer), tOld, tOld); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path(older), tNew, tNew); err != nil {
		t.Fatal(err)
	}

	got, unsure := Latest(dir)
	if got != newer || unsure {
		t.Fatalf("Latest(%q) = (%q, %v), want (%q, false)", dir, got, unsure, newer)
	}
}

// Tidy must keep scanning and remove stale locks that sort after a live session.
func TestTidyRemovesStaleLockAfterLiveSession(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if err := os.MkdirAll(folder(), 0o700); err != nil {
		t.Fatal(err)
	}
	liveID := "20260101-000001-aaaa"
	staleID := "20260101-000002-bbbb"

	if err := os.WriteFile(path(liveID), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath(liveID), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath(staleID), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	Tidy()

	if _, err := os.Stat(lockPath(liveID)); err != nil {
		t.Fatalf("Tidy removed live session lock: %v", err)
	}
	if _, err := os.Stat(lockPath(staleID)); !os.IsNotExist(err) {
		t.Fatalf("Tidy left stale lock behind: err=%v", err)
	}
}

// Lock must give up with ErrOpen rather than retrying forever when a shared
// lock is held continuously.
func TestLockGivesUpWhenSharedLockHeld(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	orig := aMoment
	aMoment = time.Millisecond
	t.Cleanup(func() { aMoment = orig })

	if err := os.MkdirAll(folder(), 0o700); err != nil {
		t.Fatal(err)
	}
	id := "20260101-000003-cccc"
	f, err := os.OpenFile(lockPath(id), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		h, err := Lock(id)
		if h != nil {
			h.Release()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrOpen) {
			t.Fatalf("Lock err = %v, want %v", err, ErrOpen)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Lock retried forever while shared lock was held")
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
