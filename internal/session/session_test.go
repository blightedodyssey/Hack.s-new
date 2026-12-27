package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	for _, bad := range []string{"../../etc/passwd", "", "20261227-120000-abcd/../x"} {
		if _, err := Load(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// What can't be read is named, because its copies can hold work. It must not
// get in the way of the others.
func TestFilesThatCannotBeRead(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if l, bad := List(); len(l) != 0 || len(bad) != 0 {
		t.Errorf("%v %v", l, bad)
	}
	good := New("/home/me/app")
	if err := good.Save(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path(good.ID)); !strings.HasPrefix(string(b), `{"version":1,`) {
		t.Errorf("%s", b)
	}
	put := func(name, text string) {
		if err := os.WriteFile(filepath.Join(folder(), name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("20250101-000000-aaaa.json", `{"dir": "/old", "tiles": [{"provider": "claude", "mode": "ask"}]}`) // before there was a number
	put("20250101-000000-bbbb.json", `{"version": 2, "dir": {"path": "/new"}, "tiles": "others"}`)
	put("20250101-000000-cccc.json", `{"dir": "/cut", "tiles": [{`)
	put("20250101-000000-dddd.json", `null`)
	put("20250101-000000-eeee.json", `{"dir": 5}`)
	put("notes.json", `{}`)
	list, bad := List()
	if len(list) != 2 || list[0].ID != good.ID || list[1].Dir != "/old" {
		t.Errorf("%+v", list)
	}
	want := map[string]string{"bbbb": "newer version of harness", "cccc": "damaged", "dddd": "names no folder", "eeee": "damaged"}
	for _, b := range bad {
		id := strings.TrimSuffix(filepath.Base(b.Path), ".json")
		if w := want[id[len(id)-4:]]; w == "" || !strings.Contains(b.Err.Error(), w) {
			t.Errorf("%s: %v, want %q", b.Path, b.Err, w)
		}
		if _, err := Load(id); err == nil {
			t.Errorf("%s loaded", id)
		}
	}
	if len(bad) != len(want) {
		t.Errorf("%+v", bad)
	}
	// JSON can't hold this name, so opening it again would never work.
	if err := New("/home/me/caf\xe9").Save(); err == nil || !strings.Contains(err.Error(), "Rename it") {
		t.Errorf("%v", err)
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
	for _, text := range []string{"garbage", "null", "", `{"/a": 5}`} {
		_ = os.WriteFile(trustPath(), []byte(text), 0o600)
		if Trusted("/a") {
			t.Errorf("a file with %q must not grant trust", text)
		}
		if err := Trust("/b"); err != nil || !Trusted("/b") {
			t.Errorf("a file with %q is in the way: %v", text, err)
		}
	}
}
