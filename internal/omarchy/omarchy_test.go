package omarchy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	write(t, filepath.Join(d, "omarchy/agents/usage/claude.json"), `{"limits": "none"}`)
	if _, ok := ReadUsage("claude"); ok {
		t.Error("read a damaged record")
	}
}

func TestMenuEdit(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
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
		if err != nil || !strings.Contains(string(m["harness"]), launch) {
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
	write(t, MenuPath(), "{ broken")
	if e, err := MenuEdit(); err == nil || e != nil {
		t.Error("a file that can't be read was edited")
	}
}

func TestBindingEdit(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	if _, _, err := BindingEdit(""); err == nil {
		t.Error("made up a bindings file")
	}
	write(t, BindingsPath(), "-- o.bind(\"SUPER + SHIFT + H\", \"Old\", \"x\")\no.bind(\"SUPER + CTRL + H\", \"Mine\", \"y\")\n")
	e, key, err := BindingEdit("SUPER + SHIFT + H      → Something")
	if err != nil || key != "SUPER + ALT + H" {
		t.Fatalf("%q %v", key, err)
	}
	write(t, BindingsPath(), "changed meanwhile\n")
	if _, err := e.Apply(); err == nil {
		t.Error("overwrote a change made in the meantime")
	}
	if e, key, _ = BindingEdit(""); key != "SUPER + SHIFT + H" {
		t.Error(key)
	}
	if _, err := e.Apply(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(BindingsPath())
	if !strings.HasPrefix(string(b), "changed meanwhile\n") || !strings.Contains(string(b), `o.bind("SUPER + SHIFT + H", "Harness", "omarchy-launch-or-focus-tui harness")`) {
		t.Errorf("%s", b)
	}
	if e, _, err := BindingEdit(""); e != nil || err != nil {
		t.Error("setup is not safe to run twice")
	}
}

func TestApplyKeepsLinks(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(d, "config"))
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
