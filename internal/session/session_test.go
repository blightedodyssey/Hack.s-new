package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/config"
)

func TestSaveAndLoad(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	s := New("/home/me/app")
	if s.Worth() {
		t.Error("an empty session is not worth keeping")
	}
	s.Tiles = []Tile{{Provider: "claude", ID: "abc"}}
	for range maxLog + 50 {
		s.Tiles[0].Log = append(s.Tiles[0].Log, Entry{Kind: "you", Text: "hi"})
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if len(s.Tiles[0].Log) != maxLog+50 {
		t.Error("saving cut the open session's log")
	}
	fi, err := os.Stat(path(s.ID))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", fi, err)
	}
	got, err := Load(s.ID)
	if err != nil || got.Dir != s.Dir || got.Tiles[0].ID != "abc" || len(got.Tiles[0].Log) != maxLog {
		t.Fatalf("%+v %v", got, err)
	}
	time.Sleep(5 * time.Millisecond)
	n := New("/home/me/app")
	if err := n.Save(); err != nil {
		t.Fatal(err)
	}
	if l := Latest("/home/me/app"); l == nil || l.ID != n.ID {
		t.Errorf("%+v", l)
	}
	if Latest("/elsewhere") != nil {
		t.Error("found a session for another folder")
	}
	// A damaged file, or a stray one, must not get in the way.
	_ = os.WriteFile(path(n.ID), []byte(`{"id": "x", "tiles": [{`), 0o600)
	_ = os.WriteFile(filepath.Join(config.DataDir(), "sessions", "notes.json"), []byte("{}"), 0o600)
	if l := List(); len(l) != 1 || l[0].ID != s.ID {
		t.Errorf("%+v", l)
	}
	if _, err := Load(n.ID); err == nil {
		t.Error("a damaged session loaded")
	}
	for _, bad := range []string{"../../etc/passwd", "", "20261227-120000-abcd/../x"} {
		if _, err := Load(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestTrust(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if Trusted("/a") {
		t.Error("trusted before asking")
	}
	if err := Trust("/a"); err != nil {
		t.Fatal(err)
	}
	if !Trusted("/a") || Trusted("/a/b") || Trusted("/") {
		t.Error("trust must cover exactly the folder that was asked about")
	}
	_ = os.WriteFile(trustPath(), []byte("garbage"), 0o600)
	if Trusted("/a") {
		t.Error("a damaged file must not grant trust")
	}
}
