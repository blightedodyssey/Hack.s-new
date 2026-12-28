package session

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/worktree"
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
	n.Tiles = []Tile{{Provider: "codex", Used: true}}
	if err := n.Save(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	unused := New("/home/me/app") // by a window that is open right now
	unused.Tiles = []Tile{{Provider: "codex", Log: []Entry{{Kind: "notice", Text: "a tip"}, {Kind: "error", Text: "a warning"}}}}
	if err := unused.Save(); err != nil {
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

// A window that was killed leaves files behind. One that is open now needs its
// own.
func TestTidy(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	kept, open := New("/x"), New("/x")
	if err := kept.Save(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{kept.ID, New("/x").ID} {
		held, err := Lock(id)
		if err != nil {
			t.Fatal(err)
		}
		held.Release()
	}
	held, err := Lock(open.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	for _, f := range []string{filepath.Join(config.DataDir(), ".tmp-1"), filepath.Join(folder(), ".tmp-2"), filepath.Join(folder(), ".tmp-new")} {
		if err := os.WriteFile(f, []byte("half"), 0o600); err != nil {
			t.Fatal(err)
		}
		if old := time.Now().Add(-2 * time.Hour); !strings.HasSuffix(f, "new") {
			_ = os.Chtimes(f, old, old)
		}
	}
	Tidy()
	var left []string
	for _, dir := range []string{config.DataDir(), folder()} {
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			left = append(left, f.Name())
		}
	}
	want := []string{"sessions", ".tmp-new", kept.ID + ".json", kept.ID + ".lock", open.ID + ".lock"}
	slices.Sort(want)
	slices.Sort(left)
	if !slices.Equal(left, want) {
		t.Errorf("%q", left)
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
	put("20250101-000000-bbbb.json", `{"version": 3, "dir": {"path": "/new"}, "tiles": "others"}`)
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

// Sessions decide with which conversation and in which folder a tool starts.
func TestEditedSessions(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	id := strings.Repeat("a1", 20)
	good := worktree.Planned("/home/me/app", id, config.DataDir(), "20261227-120000-abcd", "claude")
	old := good // from before there was a First
	old.First = ""
	change := func(f func(tr *worktree.Tree)) worktree.Tree { tr := good; f(&tr); return tr }
	for name, c := range map[string]struct {
		tree worktree.Tree
		want bool
	}{
		"as made":        {good, true},
		"of a first one": {old, true},
		"another folder": {change(func(tr *worktree.Tree) { tr.Path = "/home/me/private" }), false},
		"another place":  {change(func(tr *worktree.Tree) { tr.Path = "/tmp" + strings.TrimPrefix(tr.Path, config.DataDir()) }), false},
		"a way out": {change(func(tr *worktree.Tree) {
			tr.Path = config.DataDir() + "/worktrees/../../../x/worktrees/app/20261227-120000-abcd/claude"
		}), false},
		"another branch":   {change(func(tr *worktree.Tree) { tr.Branch = "main" }), false},
		"an option":        {change(func(tr *worktree.Tree) { tr.Base = "--output=/home/me/.bashrc" }), false},
		"an option before": {change(func(tr *worktree.Tree) { tr.First = "--output=/home/me/.bashrc" }), false},
	} {
		s := New("/home/me/app")
		s.Tiles = []Tile{{Provider: "claude", ID: "abc", Tree: &c.tree}}
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		got, err := Load(s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if tr := got.Tiles[0].Tree; (tr != nil) != c.want || c.want && *tr != c.tree {
			t.Errorf("%s: %+v", name, tr)
		}
	}
	for talk, want := range map[string]bool{
		"0a1b2c3d-0000-4000-8000-0123456789ab": true, "thread_1": true, "": true,
		"--dangerously-skip-permissions": false, "-c": false, "a b": false, "../x": false, "a\n": false,
	} {
		s := New("/home/me/app")
		s.Tiles = []Tile{{Provider: "claude", ID: talk, Used: true}}
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		if got, err := Load(s.ID); err != nil || (got.Tiles[0].ID == talk) != want || !want && got.Tiles[0].ID != "" || !got.Tiles[0].Used {
			t.Errorf("%q: %+v %v", talk, got, err)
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
