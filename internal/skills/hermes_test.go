package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// hermes gives the test a Hermes that was started before.
func hermes(t *testing.T) (skills string) {
	t.Helper()
	h := home(t)
	t.Setenv("HERMES_HOME", "")
	skills = filepath.Join(h, ".hermes", "skills")
	put(t, filepath.Join(h, ".hermes", "config.yaml"), "{}\n")
	return skills
}

func put(t *testing.T, at, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func text(t *testing.T, at string) string {
	t.Helper()
	b, err := os.ReadFile(at)
	if err != nil {
		t.Error(err)
	}
	return string(b)
}

func TestHermesGetsALink(t *testing.T) {
	dir := hermes(t)
	from := folder(t, map[string]string{"SKILL.md": good})
	if p, _ := add(t, from); !p.Hermes || p.HermesMoves != "" || p.HermesKeeps != "" {
		t.Errorf("%+v", p)
	}
	at := filepath.Join(dir, "say-hello")
	if to, err := os.Readlink(at); err != nil || to != filepath.Join(Pool(), "say-hello") {
		t.Fatal(to, err)
	}
	if list, err := List(); err != nil || len(list) != 1 || !list[0].Hermes || list[0].HermesSwapped {
		t.Errorf("%+v %v", list, err)
	}
	// The same again changes nothing.
	if p, _ := add(t, from); !p.Same || p.Hermes {
		t.Errorf("%+v", p)
	}
	// A link that leads nowhere for a while is ours too.
	if err := os.RemoveAll(filepath.Join(Pool(), "say-hello")); err != nil {
		t.Fatal(err)
	}
	add(t, from)
	if text(t, filepath.Join(at, "SKILL.md")) != good {
		t.Error("not there again")
	}
	if _, err := Remove("say-hello"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(at); !os.IsNotExist(err) {
		t.Error("the link is still there")
	}
}

// A link that somebody made is watched as if it was made here.
func TestHermesHasTheLinkAlready(t *testing.T) {
	mine := filepath.Join(hermes(t), "say-hello")
	if err := os.MkdirAll(filepath.Dir(mine), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(Pool(), "say-hello"), mine); err != nil {
		t.Fatal(err)
	}
	if p, _ := add(t, folder(t, map[string]string{"SKILL.md": good})); p.Hermes {
		t.Errorf("%+v", p)
	}
	if err := os.Remove(mine); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(mine, "SKILL.md"), good+"More.\n")
	if l := others(t); len(l) != 1 || !l[0].HermesSwapped {
		t.Errorf("not noticed: %+v", l)
	}
}

// What Hermes has put away does not count.
func TestHermesArchive(t *testing.T) {
	dir := hermes(t)
	put(t, filepath.Join(dir, ".archive/say-hello/SKILL.md"), "old")
	put(t, filepath.Join(dir, "talking/.old/say-hello/SKILL.md"), "old")
	if p, _ := add(t, folder(t, map[string]string{"SKILL.md": good})); !p.Hermes || p.HermesKeeps != "" {
		t.Errorf("%+v", p)
	}
}

func TestClaudeAndHermesShareAFolder(t *testing.T) {
	dir := hermes(t)
	if err := os.MkdirAll(filepath.Dir(ClaudeDir()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, ClaudeDir()); err != nil {
		t.Fatal(err)
	}
	add(t, folder(t, map[string]string{"SKILL.md": good}))
	if l, err := List(); err != nil || len(l) != 1 || !l[0].Claude || !l[0].Hermes {
		t.Errorf("%+v %v", l, err)
	}
	if _, err := Remove("say-hello"); err != nil {
		t.Error(err)
	}
}

func TestHermesComesLater(t *testing.T) {
	h := home(t)
	t.Setenv("HERMES_HOME", "")
	from := folder(t, map[string]string{"SKILL.md": good})
	if p, _ := add(t, from); p.Hermes {
		t.Errorf("%+v", p)
	}
	if _, err := os.Lstat(filepath.Join(h, ".hermes")); !os.IsNotExist(err) {
		t.Error("made a folder for a Hermes that is not there")
	}
	// It may be somewhere else.
	t.Setenv("HERMES_HOME", t.TempDir())
	if p, _ := add(t, from); !p.Same || !p.Hermes {
		t.Errorf("%+v", p)
	}
	if text(t, filepath.Join(os.Getenv("HERMES_HOME"), "skills/say-hello/SKILL.md")) != good {
		t.Error("Hermes does not have it")
	}
}

func TestHermesKeepsItsOwn(t *testing.T) {
	for _, place := range []string{"say-hello", "talking/say-hello", "talking/politely/say-hello"} {
		mine := filepath.Join(hermes(t), place, "SKILL.md")
		put(t, mine, "mine")
		p, old := add(t, folder(t, map[string]string{"SKILL.md": good}))
		if p.Hermes || p.HermesKeeps != filepath.Dir(mine) || old != nil || text(t, mine) != "mine" {
			t.Errorf("%s: %+v %v", place, p, old)
		}
		if l := others(t); len(l) != 0 {
			t.Errorf("%s: its own skill is taken for a change: %+v", place, l)
		}
		if _, err := Remove("say-hello"); err != nil || text(t, mine) != "mine" {
			t.Errorf("%s: %v", place, err)
		}
	}
}

func TestHermesOwnIsShared(t *testing.T) {
	for _, place := range []string{"say-hello", "talking/say-hello"} {
		dir := hermes(t)
		mine := filepath.Join(dir, place)
		put(t, filepath.Join(mine, "SKILL.md"), good)
		p, old := add(t, mine)
		if p.HermesMoves != mine || len(old) != 1 || text(t, filepath.Join(old[0], "SKILL.md")) != good {
			t.Errorf("%s: %+v %v", place, p, old)
		}
		if filed(dir, "say-hello") != "" || !same(filepath.Join(dir, "say-hello"), filepath.Join(Pool(), "say-hello")) {
			t.Errorf("%s: two of them, which can differ later", place)
		}
	}
}

func TestHermesLinkIsReplaced(t *testing.T) {
	mine := filepath.Join(hermes(t), "say-hello")
	from := folder(t, map[string]string{"SKILL.md": good})
	add(t, from)
	swap := func() {
		t.Helper()
		if err := os.Remove(mine); err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(mine, "SKILL.md"), good+"More.\n")
		if l := others(t); len(l) != 1 || !l[0].HermesSwapped || l[0].Changed || l[0].Swapped {
			t.Fatalf("not noticed: %+v", l)
		}
	}
	// The shared one again, or the other one for all.
	for _, from := range []string{from, mine} {
		swap()
		want := text(t, filepath.Join(from, "SKILL.md"))
		p, old := add(t, from)
		if p.HermesMoves != mine || len(old) == 0 || len(others(t)) != 0 || text(t, filepath.Join(Pool(), "say-hello/SKILL.md")) != want {
			t.Errorf("%s: %+v %v", from, p, old)
		}
	}
	// It is not taken out with the shared one, and there is still a way to
	// forget that one.
	swap()
	if err := os.RemoveAll(filepath.Join(Pool(), "say-hello")); err != nil {
		t.Fatal(err)
	}
	if l := others(t); len(l) != 1 || !l[0].Gone || !l[0].HermesSwapped {
		t.Errorf("%+v", l)
	}
	if _, err := Remove("say-hello"); err != nil || text(t, filepath.Join(mine, "SKILL.md")) != good+"More.\n" || len(others(t)) != 0 {
		t.Error(err)
	}
}

// Hermes changes skills that it learned something for. Through the link that
// is the shared one, for all agents.
func TestHermesChangesTheSharedOne(t *testing.T) {
	dir := hermes(t)
	add(t, folder(t, map[string]string{"SKILL.md": good}))
	put(t, filepath.Join(dir, "say-hello/SKILL.md"), good+"More.\n")
	if l := others(t); len(l) != 1 || !l[0].Changed || l[0].HermesSwapped {
		t.Errorf("%+v", l)
	}
}

// Some people link whole folders.
func TestHermesReadsTheSetItself(t *testing.T) {
	dir := hermes(t)
	if err := os.MkdirAll(Pool(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(Pool(), dir); err != nil {
		t.Fatal(err)
	}
	if p, _ := add(t, folder(t, map[string]string{"SKILL.md": good})); p.Hermes {
		t.Errorf("%+v", p)
	}
	if l, err := List(); err != nil || len(l) != 1 || !l[0].Hermes || len(others(t)) != 0 {
		t.Errorf("%+v %v", l, err)
	}
	if _, err := Remove("say-hello"); err != nil {
		t.Error(err)
	}
}
