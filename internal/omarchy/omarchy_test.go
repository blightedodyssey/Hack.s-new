package omarchy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/edit"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadUsage(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_STATE_HOME", d)
	if _, ok := ReadUsage("claude"); ok {
		t.Error("found usage where there is none")
	}
	write(t, filepath.Join(d, "omarchy/agents/usage/claude.json"), `{"limits":[
		{"label":"Usage over 5-hour window","title":"Session","percent":0.41,"resetsAt":"2026-12-27T18:00:00Z"},
		{"label":"Usage over 7-day window","title":"Weekly","percent":1.7},
		{"label":"One model","title":"Opus","percent":0.2}],"limitsStale":true,"limitsFetchedAt":1798380000000}`)
	u, ok := ReadUsage("claude")
	if !ok || len(u.Windows) != 2 || u.Windows[0].Name != "5h" || u.Windows[0].Used != 0.41 || u.Windows[1].Used != 1 || !u.Stale || u.At.IsZero() {
		t.Errorf("%+v %v", u, ok)
	}
	// As Omarchy 4.6.3 writes it for Codex: the short window has no title, and
	// the allowance of one model has the label of the weekly one.
	write(t, filepath.Join(d, "omarchy/agents/usage/codex.json"), `{"limits":[
		{"label":"5h window","percent":0.9,"resetsAt":"2026-12-27T18:00:00+00:00"},
		{"label":"Weekly (7-day)","percent":0.2,"resetsAt":""},
		{"label":"Spend limit","title":"Spend limit","percent":0.3},
		{"label":"5h window","title":"Small Model Session","percent":0.4},
		{"label":"Weekly (7-day)","title":"Small Model Weekly","percent":0.05}]}`)
	u, ok = ReadUsage("codex")
	if !ok || len(u.Windows) != 2 || u.Windows[0].Name != "5h" || u.Windows[0].Used != 0.9 || u.Windows[0].Resets.IsZero() || u.Windows[1].Name != "7d" || u.Windows[1].Used != 0.2 {
		t.Errorf("%+v %v", u, ok)
	}
	write(t, filepath.Join(d, "omarchy/agents/usage/claude.json"), `{"limits": "none"}`)
	if _, ok := ReadUsage("claude"); ok {
		t.Error("read a damaged record")
	}
}

func TestMenuEdit(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	for _, before := range []string{
		"",
		"{}",
		"{\n  // \"example\": {\"label\": \"x\"},\n}\n",
		"{\n  // mine\n  \"notes\": {\"label\": \"Notes {a}\", \"action\": \"x // y\"}\n  // the end\n}\n",
		"{\n  \"notes\": {\"label\": \"Notes\", \"action\": \"x\"},\n}\n",
	} {
		_ = os.Remove(MenuPath())
		if before != "" {
			write(t, MenuPath(), before)
		}
		e, err := MenuEdit()
		if err != nil || e == nil {
			t.Fatalf("%q: %v", before, err)
		}
		backup, err := e.Apply()
		if err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(MenuPath())
		m, err := parseMenu(string(got))
		if err != nil || !strings.Contains(string(m["borderline"]), launch) {
			t.Errorf("%q became %q: %v", before, got, err)
		}
		for _, l := range strings.Split(before, "\n") {
			if l = strings.TrimSpace(l); len(l) > 2 && !strings.Contains(string(got), strings.TrimSuffix(l, ",")) {
				t.Errorf("lost %q", l)
			}
		}
		if before != "" {
			if b, _ := os.ReadFile(backup); string(b) != before {
				t.Errorf("the backup holds %q", b)
			}
		}
		if e, err := MenuEdit(); e != nil || err != nil {
			t.Errorf("setup is not safe to run twice: %v %v", e, err)
		}
	}
	for _, text := range []string{"{ broken", "null", "[]", "// only a comment }"} {
		write(t, MenuPath(), text)
		if e, err := MenuEdit(); err == nil || e != nil {
			t.Errorf("%q can't be read, but it was edited", text)
		}
	}
}

func TestBindingEdit(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if _, _, err := BindingEdit(""); err == nil {
		t.Error("made up a bindings file")
	}
	write(t, BindingsPath(), "-- o.bind(\"SUPER + SHIFT + P\", \"Old\", \"x\")\no.bind(\"SUPER + CTRL + P\", \"Mine\", \"y\")\n")
	e, key, err := BindingEdit("SUPER + SHIFT + P      → Something")
	if err != nil || key != "SUPER + ALT + P" {
		t.Fatalf("%q %v", key, err)
	}
	write(t, BindingsPath(), "changed meanwhile\n")
	if _, err := e.Apply(); err == nil {
		t.Error("overwrote a change made in the meantime")
	}
	if e, key, _ = BindingEdit(""); key != "SUPER + SHIFT + P" {
		t.Error(key)
	}
	if _, err := e.Apply(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(BindingsPath())
	if !strings.HasPrefix(string(b), "changed meanwhile\n") || !strings.Contains(string(b), `o.bind("SUPER + SHIFT + P", "Border-line", "omarchy-launch-or-focus-tui borderline")`) {
		t.Errorf("%s", b)
	}
	if e, _, err := BindingEdit(""); e != nil || err != nil {
		t.Error("setup is not safe to run twice")
	}
}

// In Lua a return is the last thing in a file.
func TestNothingAfterAReturn(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	for text, ok := range map[string]bool{
		"local o = {}\nreturn o\n":                           false,
		"local o = {}\nreturn o\n\n-- the end\n":             false,
		"local o = {}\nreturn {\n  o,\n}\n":                  false,
		"local o = {}\n  return o":                           false,
		"return":                                             false,
		"local function f()\n  return 1\nend\nf()\n":         true,
		"-- return\nreturned = 1\n":                          true,
		"o.bind(\"SUPER + R\", \"return\", \"return\")\n":    true,
		"local s = 'x'\nif s then\n  o.x()\nend -- return\n": true,
	} {
		write(t, BindingsPath(), text)
		e, _, err := BindingEdit("")
		if ok != (err == nil && e != nil) {
			t.Errorf("%q: %v %v", text, e, err)
		}
		if !ok && (err == nil || !strings.Contains(err.Error(), "return")) {
			t.Errorf("%q: %v", text, err)
		}
	}
}

// Undo gives back the files as they were, and touches nothing of the person.
func TestUndo(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if edits, err := Undo(); len(edits) != 0 || err != nil {
		t.Errorf("there is nothing to undo, but: %v %v", edits, err)
	}
	const menu, bindings = "{\n  // mine\n  \"notes\": {\"label\": \"Notes\"},\n}\n", "o.bind(\"SUPER + N\", \"Notes\", \"notes\")\n"
	setup := func() {
		t.Helper()
		m, err := MenuEdit()
		if err != nil {
			t.Fatal(err)
		}
		b, _, err := BindingEdit("")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range []*edit.Edit{m, b} {
			if _, err := e.Apply(); err != nil {
				t.Fatal(err)
			}
		}
	}
	undo := func(want int) {
		t.Helper()
		edits, err := Undo()
		if err != nil || len(edits) != want {
			t.Fatalf("%d edits, want %d: %v", len(edits), want, err)
		}
		for _, e := range edits {
			if n := strings.Count(e.Removed, "\n"); n != 1 || !strings.Contains(e.Removed, mark) || !strings.Contains(e.Removed, launch) {
				t.Errorf("this is not what setup added:\n%s", e.Removed)
			}
			if _, err := e.Apply(); err != nil {
				t.Fatal(err)
			}
		}
	}
	read := func(path string) string { b, _ := os.ReadFile(path); return string(b) }

	write(t, MenuPath(), menu)
	write(t, BindingsPath(), bindings)
	setup()
	undo(2)
	if m, b := read(MenuPath()), read(BindingsPath()); m != menu || b != bindings {
		t.Errorf("after undo:\n%s\n%s", m, b)
	}
	undo(0)

	// The person changed things around the lines in the meantime.
	setup()
	write(t, MenuPath(), strings.Replace(read(MenuPath()), "\n}\n", ",\n  \"more\": {\"label\": \"More\"}\n}\n", 1))
	write(t, BindingsPath(), strings.Replace(read(BindingsPath()), "SUPER + SHIFT + P", "SUPER + F9", 1)+"more()\n")
	undo(2)
	m, err := parseMenu(read(MenuPath()))
	if err != nil || len(m) != 2 || m["notes"] == nil || m["more"] == nil {
		t.Errorf("%v %v", m, err)
	}
	if b := read(BindingsPath()); b != bindings+"more()\n" {
		t.Errorf("%q", b)
	}

	// An entry spread over several lines can't be taken out by the line.
	write(t, MenuPath(), "{\n  // "+mark+"\n  \"borderline\": {\n    \"label\": \"x\"\n  }\n}\n")
	if edits, err := Undo(); len(edits) != 0 || err == nil {
		t.Errorf("%v %v", edits, err)
	}
}

func TestApplyKeepsLinks(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(d, "config"))
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	real := filepath.Join(d, "dotfiles", "bindings.lua")
	write(t, real, "x\n")
	_ = os.MkdirAll(filepath.Dir(BindingsPath()), 0o755)
	if err := os.Symlink(real, BindingsPath()); err != nil {
		t.Fatal(err)
	}
	e, _, err := BindingEdit("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(BindingsPath()); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("a link into a dotfiles folder was replaced by a file")
	}
	if b, _ := os.ReadFile(real); !strings.Contains(string(b), launch) {
		t.Error("the linked file was not changed")
	}
}

// The link of a dotfiles folder can be there before the file is.
func TestApplyFollowsALinkToNothing(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(d, "config"))
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	// The folder is a link as well, and the file's link counts from there.
	for _, dir := range []string{"config", "dotfiles/omarchy/extensions", "dotfiles/shared"} {
		if err := os.MkdirAll(filepath.Join(d, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	real := filepath.Join(d, "dotfiles", "shared", "menu.jsonc")
	for link, to := range map[string]string{
		filepath.Join(d, "config", "omarchy"):                                       filepath.Join(d, "dotfiles", "omarchy"),
		filepath.Join(d, "dotfiles", "omarchy", "extensions", "omarchy-menu.jsonc"): "../../shared/menu.jsonc",
	} {
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
	}
	e, err := MenuEdit()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(MenuPath()); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced by a file")
	}
	if b, _ := os.ReadFile(real); !strings.Contains(string(b), launch) {
		t.Error("the linked file was not written")
	}
	if err := os.Remove(real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("menu.jsonc", real); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(); err == nil {
		t.Error("a link to itself was written to")
	}
}

// Files as setup left them at the end of 2026. Undo has to find its lines there
// for as long as somebody can have them.
func TestUndoOfBefore(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	left := map[string]string{MenuPath(): "{\n  \"notes\": {\"label\": \"Notes\"},\n}\n", BindingsPath(): "o.bind(\"SUPER + N\", \"Notes\", \"notes\")\n"}
	for path := range left {
		b, err := os.ReadFile(filepath.Join("testdata", filepath.Base(path)))
		if err != nil {
			t.Fatal(err)
		}
		write(t, path, string(b))
	}
	edits, err := Undo()
	if err != nil || len(edits) != 2 {
		t.Fatalf("%v %v", edits, err)
	}
	for _, e := range edits {
		if string(e.Result) != left[e.Path] {
			t.Errorf("%s:\n%s", e.Path, e.Result)
		}
	}
}
