package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/check"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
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
	if l, _ := Latest("/home/me/app"); l != n.ID {
		t.Errorf("%+v", l)
	}
	// Nobody gets an older one without a word when the newest can't be opened.
	time.Sleep(5 * time.Millisecond)
	const newer = "20990101-000000-aaaa"
	if err := os.WriteFile(path(newer), fmt.Appendf(nil, `{"version": %d, "new": 1, "dir": "/home/me/app", "tiles": [{"provider": "codex", "used": true}]}`, version+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if l, _ := Latest("/home/me/app"); l != newer {
		t.Error(l)
	}
	time.Sleep(5 * time.Millisecond)
	const cut = "20990101-000000-bbbb"
	if err := os.WriteFile(path(cut), []byte(`{"version":2,"id":"x","dir":"/home/me/a \"b\"","tiles":[{"prov`), 0o600); err != nil {
		t.Fatal(err)
	}
	if l, _ := Latest(`/home/me/a "b"`); l != cut {
		t.Error(l)
	}
	if l, _ := Latest("/home/me/app"); l != newer {
		t.Error(l)
	}
	if l, _ := Latest("/elsewhere"); l != "" {
		t.Error("found a session for another folder")
	}
	for _, bad := range []string{"../../etc/passwd", "", "20261227-120000-abcd/../x"} {
		if _, err := Load(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// A session that was saved by an earlier Border-line opens with all it holds.
// The files stay as they are when the format changes, and the new version gets
// one. They say borderline where they once had the old name of the program.
// Nothing looks for sessions under that.
func TestVersions(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	const id, root = "20261227-120000-abcd", "/home/me/code/my-app"
	at := func(minute int) time.Time { return time.Date(2026, 12, 27, 12, minute, 0, 0, time.UTC) }
	copies := filepath.Join(config.DataDir(), "worktrees", "my-app-1d936584", id)
	base, first := strings.Repeat("a1", 20), strings.Repeat("b2", 20)
	want := Session{
		Version: 1, ID: id, Dir: root, Created: at(0), Updated: at(30), Title: "Add a greeting",
		Tiles: []Tile{{
			Provider: "claude", View: "built-in", ID: "0a1b2c3d-0000-4000-8000-0123456789ab", Model: "opus",
			Tree: &worktree.Tree{Root: root, Path: copies + "/claude", Branch: "borderline/" + id + "/claude", Base: base, First: first},
			Log: []Entry{
				{Kind: "you", Text: "Add a greeting", At: at(1)},
				{Kind: "text", Text: "I add it to main.go.", At: at(2)},
				{Kind: "tool", Text: "Edit main.go", Output: "Done", Diff: "+hello", State: "ok", Nested: true, At: at(3)},
				{Kind: "error", Text: "The tool ended.", At: at(4)},
			},
			Waiting: []string{"Now test it", "And commit"},
		}, {
			Provider: "codex", View: "cli", Used: true,
			Tree: &worktree.Tree{Root: root, Path: copies + "/codex", Branch: "borderline-copy/" + id + "/codex", Base: base},
		}},
	}
	two := want
	two.Version, two.Draft = 2, "Say it in\n\tDanish"
	three := two
	three.Version, three.Closed = 3, map[string]int{"claude": 3}
	three.Left = map[string][]int{"codex": {1, 3}}
	three.Tiles = append(slices.Clone(two.Tiles), Tile{Provider: "codex", View: "cli", Number: 2, Aside: true, Direct: true})
	four := three
	four.Version, four.Lead = 4, "claude"
	four.Tiles = slices.Clone(three.Tiles)
	four.Tiles[0].Who = "lead"
	four.Crew = &crew.Saved{
		Seats: []crew.Party{{Who: crew.Lead, Talk: 1}},
		Tasks: []crew.Task{{Party: crew.Party{Who: "t1", Talk: 1}, N: 1, Title: "docs", Text: "write them", By: crew.Lead, Agent: "claude", Asked: true}},
		Asks:  []crew.Ask{{N: 1, From: crew.Lead, Talk: 1, Tasks: []int{1}}},
		Made:  1, Asked: 1,
	}
	five := four
	five.Version, five.Unchecked = 5, []string{"make test"}
	five.Checks = []check.Receipt{{N: 1, Line: "go test ./x", Shows: "want 4, got 5", Where: "t1", Sub: "x", Version: base, At: at(5), Asked: 2,
		Runs: []check.Run{{Exit: 1, Found: true, Took: time.Second, Output: "want 4, got 5"}, {Cut: "It was stopped."}}, Cut: "It was stopped.", New: []string{"x/out"}}}
	five.Version, five.Modes = 5, &Modes{On: "showdown", Kept: []Mode{
		{Key: "showdown", Held: []crew.Who{"t1"}, State: json.RawMessage(`{"job":"Add a greeting"}`)}, {Key: "from-later", State: json.RawMessage("7")},
	}}
	all := []Session{want, two, three, four, five}
	if len(all) != version {
		t.Fatalf("version %d has no session here", version)
	}
	for _, want := range all {
		b, err := os.ReadFile(fmt.Sprintf("testdata/version%d.json", want.Version))
		if err != nil {
			t.Fatal(err)
		}
		if err := config.WriteFile(path(id), b, 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := Load(id); err != nil || !reflect.DeepEqual(got, &want) {
			t.Errorf("version %d: %v\n%+v\nwant\n%+v", want.Version, err, got, want)
		}
		if want.Version != version {
			continue
		}
		used := map[string]bool{}
		fields(reflect.ValueOf(want), used)
		for _, kind := range []any{Session{}, Tile{}, Entry{}, Modes{}, Mode{}, worktree.Tree{}} {
			for _, f := range reflect.VisibleFields(reflect.TypeOf(kind)) {
				if name := fmt.Sprintf("%T.%s", kind, f.Name); f.Tag.Get("json") != "-" && !used[name] {
					t.Errorf("%s is new. It needs another version, and a session of that here", name)
				}
			}
		}
	}
}

// fields notes which fields of the structs in v hold something.
func fields(v reflect.Value, used map[string]bool) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			fields(v.Elem(), used)
		}
	case reflect.Slice:
		for i := range v.Len() {
			fields(v.Index(i), used)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Field(i); !f.IsZero() {
				used[v.Type().String()+"."+v.Type().Field(i).Name] = true
				fields(f, used)
			}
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
	for _, f := range []string{filepath.Join(config.DataDir(), config.Unfinished+"1"), filepath.Join(folder(), config.Unfinished+"2"), filepath.Join(folder(), config.Unfinished+"new"),
		filepath.Join(config.DataDir(), ".tmp-other"), filepath.Join(config.DataDir(), "auth.lock")} {
		if err := os.WriteFile(f, []byte("half"), 0o600); err != nil {
			t.Fatal(err)
		}
		if old := time.Now().Add(-2 * time.Hour); !strings.HasSuffix(f, "new") {
			_ = os.Chtimes(f, old, old)
		}
	}
	// It does not even lock the ones that are there. Another window could take
	// that for a window that has them, and this waits for somebody who looks.
	defer func(d time.Duration) { aMoment = d }(aMoment)
	aMoment = time.Hour
	looks, err := os.Open(lockPath(kept.ID))
	if err != nil {
		t.Fatal(err)
	}
	defer looks.Close()
	if err := syscall.Flock(int(looks.Fd()), syscall.LOCK_SH); err != nil {
		t.Fatal(err)
	}
	Tidy()
	var left []string
	for _, dir := range []string{config.DataDir(), folder()} {
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			left = append(left, f.Name())
		}
	}
	// The last two are of another program that is called Border-line too.
	want := []string{"sessions", config.Unfinished + "new", ".tmp-other", "auth.lock", kept.ID + ".json", kept.ID + ".lock", open.ID + ".lock"}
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
	if b, _ := os.ReadFile(path(good.ID)); !strings.HasPrefix(string(b), fmt.Sprintf(`{"version":%d,`, version)) {
		t.Errorf("%s", b)
	}
	put := func(name, text string) {
		if err := os.WriteFile(filepath.Join(folder(), name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("20250101-000000-aaaa.json", `{"dir": "/old", "tiles": [{"provider": "claude", "mode": "ask"}]}`) // before there was a number
	put("20250101-000000-bbbb.json", fmt.Sprintf(`{"version": %d, "dir": {"path": "/new"}, "tiles": "others"}`, version+1))
	put("20250101-000000-cccc.json", `{"dir": "/cut", "tiles": [{`)
	put("20250101-000000-dddd.json", `null`)
	put("20250101-000000-eeee.json", `{"dir": 5}`)
	put("20250101-000000-ffff.json", `{"version": 2, "dir": "/x", "tiles": [{"provider": "claude", "role": "thread"}]}`)
	put("20250101-000000-gggg.json", `{"version": 2, "dir": "/x", "tiles": [{"provider": "claude", "tree": {"other": "x"}}]}`)
	put("20250101-000000-hhhh.json", `{"dir": "/x"} {"dir": "/y"}`)
	put("notes.json", `{}`)
	list, bad := List()
	if len(list) != 2 || list[0].ID != good.ID || list[1].Dir != "/old" {
		t.Errorf("%+v", list)
	}
	want := map[string]string{"bbbb": "newer version of Border-line", "cccc": "damaged", "dddd": "names no folder", "eeee": "damaged",
		"ffff": `something that this one would lose (json: unknown field "role")`, "gggg": `unknown field "other"`, "hhhh": "damaged"}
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
// What is left out is said.
func TestEditedSessions(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	id := strings.Repeat("a1", 20)
	good := worktree.Planned("/home/me/app", id, config.DataDir(), "20261227-120000-abcd", "claude")
	old := good // from before there was a First
	old.First = ""
	change := func(f func(tr *worktree.Tree)) worktree.Tree { tr := good; f(&tr); return tr }
	below := func(dir string) worktree.Tree {
		return change(func(tr *worktree.Tree) { tr.Path = dir + strings.TrimPrefix(tr.Path, config.DataDir()) })
	}
	outside := below(t.TempDir())
	if err := os.MkdirAll(outside.Path, 0o700); err != nil {
		t.Fatal(err)
	}
	no := worktree.Tree{}
	for name, c := range map[string]struct{ tree, want worktree.Tree }{
		"as made":              {good, good},
		"of a first one":       {old, old},
		"another folder":       {change(func(tr *worktree.Tree) { tr.Path = "/home/me/private" }), no},
		"where the data was":   {below("/home/old/data"), good},
		"still in that folder": {outside, no},
		"a way out": {change(func(tr *worktree.Tree) {
			tr.Path = config.DataDir() + "/worktrees/../../../x/worktrees/app/20261227-120000-abcd/claude"
		}), no},
		"another branch":   {change(func(tr *worktree.Tree) { tr.Branch = "main" }), no},
		"an option":        {change(func(tr *worktree.Tree) { tr.Base = "--output=/home/me/.bashrc" }), no},
		"an option before": {change(func(tr *worktree.Tree) { tr.First = "--output=/home/me/.bashrc" }), no},
	} {
		s := New("/home/me/app")
		s.Tiles = []Tile{{Provider: "claude", Tree: &c.tree, Direct: true}}
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		got, err := Load(s.ID)
		if err != nil {
			t.Fatal(err)
		}
		tr, said := got.Tiles[0].Tree, strings.Join(got.Tiles[0].Dropped, "|")
		if (tr != nil) != (c.want != no) || tr != nil && *tr != c.want {
			t.Errorf("%s: %+v", name, tr)
		}
		if got.Tiles[0].Direct {
			t.Errorf("%s: it had a copy, and gets into the folder itself", name)
		}
		if lost := strings.HasPrefix(said, "The copy "+c.tree.Path+" is not used, because "); lost != (tr == nil) || !got.Worth() {
			t.Errorf("%s: %q", name, said)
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
		if got, err := Load(s.ID); err != nil || (got.Tiles[0].ID == talk) != want || !want && got.Tiles[0].ID != "" || !got.Tiles[0].Used || (len(got.Tiles[0].Dropped) == 0) != want {
			t.Errorf("%q: %+v %v", talk, got, err)
		}
	}
}

// Two tiles never share a conversation or a copy, and a number is one that Border-line
// can have given.
func TestTheSameTwice(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	plan := func(tag string) *worktree.Tree {
		tr := worktree.Planned("/home/me/app", strings.Repeat("a1", 20), config.DataDir(), "20261227-120000-abcd", tag)
		return &tr
	}
	s := New("/home/me/app")
	s.Closed = map[string]int{"claude": 7, "codex": -1, "pi": 1 << 40}
	s.Left = map[string][]int{"claude": {-1, 3, 1 << 40}, "pi": {0}}
	s.Tiles = []Tile{
		{Provider: "claude", ID: "one", Tree: plan("claude")},
		{Provider: "claude", ID: "one", Used: true, Tree: plan("claude"), Number: 1 << 62},
		{Provider: "codex", ID: "one", Tree: plan("codex"), Number: -5}, // another tool's
		{Provider: "codex", ID: "two", Tree: plan("codex"), Number: 2},
		{Provider: "codex", Used: true, Number: 3},
		{Provider: "codex", Used: true, Number: 4},
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := Load(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	var is []string
	for _, x := range got.Tiles {
		is = append(is, fmt.Sprintln(x.Number, x.ID, x.Used, x.Tree != nil, len(x.Dropped)))
	}
	want := []string{"0 one false true 0\n", "0  false false 2\n", "0 one false true 0\n", "2 two false false 1\n", "3  true false 0\n", "4  true false 0\n"}
	if !slices.Equal(is, want) || !maps.Equal(got.Closed, map[string]int{"claude": 7}) {
		t.Errorf("%q %v", is, got.Closed)
	}
	if !reflect.DeepEqual(got.Left, map[string][]int{"claude": {3}}) {
		t.Errorf("%v", got.Left)
	}
}

// Before there was a word for it, an agent that was alone in its window worked in
// the person's folder itself.
func TestAloneInAnOlderSession(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	const id = "20261227-120000-abcd"
	for text, want := range map[string]bool{
		`{"version":2,"dir":"/x","tiles":[{"provider":"claude"}]}`:                         true,
		`{"dir":"/x","tiles":[{"provider":"claude"}]}`:                                     true,
		`{"version":2,"dir":"/x","tiles":[{"provider":"claude"},{"provider":"codex"}]}`:    false,
		`{"version":2,"dir":"/x","tiles":[{"provider":"claude","tree":{"path":"/gone"}}]}`: false,
		`{"version":3,"dir":"/x","tiles":[{"provider":"claude"}]}`:                         false,
	} {
		if err := config.WriteFile(path(id), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if s, err := Load(id); err != nil || s.Tiles[0].Direct != want {
			t.Errorf("%s: %+v %v", text, s, err)
		}
	}
}

// Another program can give a file another time, for example when it brings back a
// backup.
func TestLatestGoesByTheSession(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var ids []string
	for i := range 3 {
		s := New("/home/me/app")
		s.Draft = strings.Repeat("a long text ", 1000)
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path(s.ID), time.Time{}, time.Now().Add(-time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.ID)
		time.Sleep(time.Millisecond)
	}
	is := func(want string, sure bool) {
		t.Helper()
		if l, unsure := Latest("/home/me/app"); l != want || unsure == sure {
			t.Errorf("the last one is %s, and resume opens %s, unsure: %v", want, l, unsure)
		}
		if list, _ := List(); len(list) == 0 || list[0].ID != want {
			t.Errorf("the last one is not the first in the list: %+v", list)
		}
	}
	is(ids[2], true)
	// Another program can also write the same in other words.
	write := func(id, text string) {
		t.Helper()
		if err := os.WriteFile(path(id), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now().Add(time.Hour).Format(time.RFC3339)
	for i, form := range []string{`{"version" : 2, "dir" : %[1]q, "updated" : %[2]q, "draft" : "x"}`, `{"Draft":"x","Updated":%[2]q,"DIR":%[1]q,"Version":2}`} {
		write(ids[i], fmt.Sprintf(form, "/home/me/app", at))
		is(ids[i], true)
		write(ids[i], fmt.Sprintf(form, "/home/me/app", "2020-01-01T00:00:00Z"))
	}
	// Nobody can tell the folder of these. The person has to know that they are there.
	const newest = "20990101-000000-aaaa"
	for _, damaged := range []string{"", "null", strings.Repeat("\x00", 5000)} {
		write(newest, damaged)
		is(ids[2], false)
	}
	for _, id := range ids {
		if err := os.Remove(path(id)); err != nil {
			t.Fatal(err)
		}
	}
	if l, unsure := Latest("/home/me/app"); l != "" || !unsure {
		t.Errorf("only that one is left: %q, unsure: %v", l, unsure)
	}
}

// Another window can delete a session after Latest has seen its name. That one is
// not lost.
func TestLatestWhileOthersDelete(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	s := New("/home/me/app")
	s.Draft = "words"
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	const id = "20990101-000000-aaaa"
	if err := syscall.Mkfifo(path(id), 0o600); err != nil { // whoever reads it waits for the other end
		t.Fatal(err)
	}
	go func() {
		f, err := os.OpenFile(path(id), os.O_WRONLY, 0)
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		if err := os.Remove(path(id)); err != nil {
			t.Error(err)
		}
	}()
	if l, unsure := Latest("/home/me/app"); l != s.ID || unsure {
		t.Errorf("it is %q, unsure: %v", l, unsure)
	}
}

// A newer Border-line can write its sessions in another way. What is in them
// can't be told here, so one is not passed over without a word.
func TestLatestIsOfANewerBorderline(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	old := New("/home/me/app")
	old.Draft = "words"
	if err := old.Save(); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(time.Hour).Format(time.RFC3339)
	for _, rest := range []string{`"tiles":{"claude":{}}`, `"panes":[{"log":["words"]}]`} {
		if err := os.WriteFile(path("20990101-000000-aaaa"), fmt.Appendf(nil, `{"version":%d,"dir":"/home/me/app","updated":%q,%s}`, version+1, at, rest), 0o600); err != nil {
			t.Fatal(err)
		}
		if l, unsure := Latest("/home/me/app"); l != "20990101-000000-aaaa" || unsure {
			t.Errorf("with %s it is %s, unsure: %v", rest, l, unsure)
		}
	}
}

func TestTop(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if err := New("/home/me/app").Save(); err != nil { // makes the folder
		t.Fatal(err)
	}
	const id, at = "20260102-150405-aaaa", "2026-01-02T15:04:05Z"
	for _, text := range []string{`{"dir":"/a \"b\"","updated":"` + at + `"`, "{\n  \"dir\" :\t\"/a \\u0022b\\u0022\",\n  \"updated\" : \"" + at + `"`} {
		if err := os.WriteFile(path(id), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if dir, updated := top(id); dir != `/a "b"` || updated.Format(time.RFC3339) != at {
			t.Errorf("of %s it reads %q and %v", text, dir, updated)
		}
	}
}

// Two windows can ask at the same moment.
func TestTrustAtOnce(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var wg sync.WaitGroup
	// Another window has read the list, and has not written it yet.
	err := config.Locked(func() error {
		wg.Go(func() {
			if err := Remember("/here", Trust{}); err != nil {
				t.Error(err)
			}
		})
		time.Sleep(100 * time.Millisecond)
		return os.WriteFile(trustPath(), []byte(`{"/there":"2026-01-02T15:04:05Z"}`), 0o600)
	})
	wg.Wait()
	if err != nil || !yes("/here") || !yes("/there") {
		t.Errorf("one of the two is lost: %v %v", trusted(), err)
	}
	if err := os.Remove(trustPath()); err != nil {
		t.Fatal(err)
	}
	const windows, times = 16, 4
	for i := range windows {
		wg.Go(func() {
			for n := range times {
				if err := Remember(fmt.Sprint("/", i, "/", n), Trust{}); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if n := len(trusted()); n != windows*times {
		t.Errorf("%d of %d are left", n, windows*times)
	}
}

func yes(dir string) bool { _, ok := Trusted(dir); return ok }

// A yes covers the files as the person saw them, and what two windows agreed to.
func TestTrustCoversFiles(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if err := config.WriteFile(trustPath(), []byte(`{"/a":"2026-01-02T15:04:05Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	old, ok := Trusted("/a")
	if !ok || old.At.Year() != 2026 || old.Limited || old.Agreed("x", "1") {
		t.Errorf("an answer from before is read as %+v, %v", old, ok)
	}
	one, two := old, old
	one.Agree("x", "1")
	two.Agree("x", "2")
	two.Agree("x", "2")
	if err := errors.Join(Remember("/a", one), Remember("/a", two)); err != nil {
		t.Fatal(err)
	}
	now, _ := Trusted("/a")
	if !now.Agreed("x", "1") || !now.Agreed("x", "2") || now.Agreed("x", "3") || now.Agreed("y", "1") || len(now.Files["x"]) != 2 {
		t.Errorf("%+v", now)
	}
	if one.Agreed("x", "2") || old.Files != nil {
		t.Error("an earlier copy changed too")
	}
	if err := Remember("/a", Trust{Limited: true}); err != nil {
		t.Fatal(err)
	}
	if now, _ := Trusted("/a"); !now.Limited || len(now.Files) != 0 {
		t.Errorf("after the other answer: %+v", now)
	}
}

func TestTrust(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if yes("/a") {
		t.Error("trusted before asking")
	}
	if err := Remember("/a", Trust{}); err != nil {
		t.Fatal(err)
	}
	if !yes("/a") || yes("/a/b") || yes("/") {
		t.Error("trust must cover exactly the folder that was asked about")
	}
	for _, text := range []string{"garbage", "null", "", `{"/a": 5}`} {
		_ = os.WriteFile(trustPath(), []byte(text), 0o600)
		if yes("/a") {
			t.Errorf("a file with %q must not grant trust", text)
		}
		if err := Remember("/b", Trust{}); err != nil || !yes("/b") {
			t.Errorf("a file with %q is in the way: %v", text, err)
		}
	}
}
