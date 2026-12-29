package skills

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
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

// What is only linked into the folder of Hermes is somewhere else, so it stays
// where it is.
func TestHermesHasLinksToFolders(t *testing.T) {
	name := filepath.Join("say-hello", "SKILL.md")
	link := func(to, at string) {
		t.Helper()
		if err := errors.Join(os.MkdirAll(to, 0o755), os.MkdirAll(filepath.Dir(at), 0o755), os.Symlink(to, at)); err != nil {
			t.Fatal(err)
		}
	}
	// To the whole set, or to all that Claude Code has.
	for _, set := range []func() string{Pool, ClaudeDir} {
		dir := hermes(t)
		link(set(), filepath.Join(dir, "shared"))
		from := folder(t, map[string]string{"SKILL.md": good})
		add(t, from)
		if l, err := List(); err != nil || len(l) != 1 || !l[0].Hermes || !l[0].Claude {
			t.Errorf("%+v %v", l, err)
		}
		put(t, filepath.Join(Pool(), name), good+"More.\n")
		if p, old := add(t, filepath.Join(Pool(), "say-hello")); p.Hermes || !p.HermesReads || p.HermesMoves != "" || p.HermesKeeps != "" || len(old) != 0 {
			t.Errorf("%+v %v", p, old)
		}
		if _, err := os.Lstat(filepath.Join(dir, "say-hello")); err == nil {
			t.Error("Hermes has two of them")
		}
		for _, at := range []string{Pool(), ClaudeDir(), filepath.Join(dir, "shared")} {
			if text(t, filepath.Join(at, name)) != good+"More.\n" {
				t.Errorf("not in %s", at)
			}
		}
	}

	// One of its own stays one, also beside such a link.
	dir := hermes(t)
	link(Pool(), filepath.Join(dir, "shared"))
	put(t, filepath.Join(dir, "talk", name), "mine")
	if p, _ := add(t, folder(t, map[string]string{"SKILL.md": good})); p.Hermes || p.HermesReads || p.HermesKeeps != filepath.Join(dir, "talk", "say-hello") {
		t.Errorf("%+v", p)
	}

	// To a folder of the person's, which they share a skill from.
	work := t.TempDir()
	dir = hermes(t)
	put(t, filepath.Join(work, name), good)
	link(work, filepath.Join(dir, "mine"))
	if p, old := add(t, filepath.Join(work, "say-hello")); p.Hermes || p.HermesKeeps != filepath.Join(dir, "mine", "say-hello") || len(old) != 0 || text(t, filepath.Join(work, name)) != good {
		t.Errorf("%+v %v", p, old)
	}

	// Claude Code's own becomes the shared one.
	dir = hermes(t)
	link(ClaudeDir(), filepath.Join(dir, "claude"))
	put(t, filepath.Join(ClaudeDir(), name), good)
	add(t, filepath.Join(ClaudeDir(), "say-hello"))
	if l, err := List(); err != nil || len(l) != 1 || !l[0].Hermes || !l[0].Claude || len(others(t)) != 0 {
		t.Errorf("%+v %v", l, err)
	}
}

// Hermes can have several homes. Each has skills of its own.
func TestHermesHasTwoHomes(t *testing.T) {
	first := hermes(t)
	add(t, folder(t, map[string]string{"SKILL.md": good}))
	second := filepath.Join(t.TempDir(), "[2]")
	t.Setenv("HERMES_HOME", second)
	mine := filepath.Join(second, "skills/say-hello/SKILL.md")
	put(t, mine, "mine")
	if l := others(t); len(l) != 0 {
		t.Errorf("its own skill is taken for a change: %+v", l)
	}
	if _, err := Remove("say-hello"); err != nil || text(t, mine) != "mine" {
		t.Error(err)
	}
	if _, err := os.Lstat(filepath.Join(first, "say-hello")); !os.IsNotExist(err) {
		t.Error("the first home still has a link")
	}
}

// A link that can't be taken out doesn't keep the skill in the list.
func TestHermesHomeCantBeWritten(t *testing.T) {
	dir := hermes(t)
	add(t, folder(t, map[string]string{"SKILL.md": good}))
	link := filepath.Join(dir, "say-hello")
	before := removeLink
	removeLink = func(at string) error {
		if at == link {
			return os.ErrPermission
		}
		return before(at)
	}
	defer func() { removeLink = before }()
	if _, err := Remove("say-hello"); !errors.Is(err, os.ErrPermission) {
		t.Error(err)
	}
	if l, err := List(); err != nil || len(l) != 0 {
		t.Errorf("%+v %v", l, err)
	}
}

// Claude Code's own can be a link to the one of Hermes. When both are moved
// away, a link says nothing any more about what it had.
func TestClaudesOwnIsALinkToHermes(t *testing.T) {
	r := rename
	t.Cleanup(func() { rename = r })
	const mine, newer = good + "Mine.\n", good + "Newer.\n"
	for _, place := range []string{"say-hello", "talking/say-hello"} {
		for _, late := range []bool{false, true} { // Hermes was somewhere else at first
			for _, far := range []bool{false, true} { // on another disk
				at, claude := filepath.Join(hermes(t), place), filepath.Join(ClaudeDir(), "say-hello")
				put(t, filepath.Join(at, "SKILL.md"), mine)
				if err := errors.Join(os.MkdirAll(ClaudeDir(), 0o755), os.Symlink(at, claude)); err != nil {
					t.Fatal(err)
				}
				rename = func(from, to string) error {
					if far && from == at {
						return syscall.EXDEV
					}
					return r(from, to)
				}
				if late {
					t.Setenv("HERMES_HOME", t.TempDir())
				}
				add(t, claude)
				if late {
					t.Setenv("HERMES_HOME", "")
					add(t, at)
				}
				add(t, folder(t, map[string]string{"SKILL.md": newer}))
				before := Before("say-hello")
				if text(t, filepath.Join(claude, "SKILL.md")) != newer || text(t, filepath.Join(before, "SKILL.md")) != mine {
					t.Errorf("%s, late %v, far %v: not in %s", place, late, far, before)
				}
				if _, err := Remove("say-hello"); err != nil || text(t, filepath.Join(before, "SKILL.md")) != mine {
					t.Errorf("%s, late %v, far %v: gone with the shared one: %v", place, late, far, err)
				}
			}
		}
	}
}

// Each has one of its own in place of the link. Only Claude Code's counts.
func TestWhatClaudeHadIsNotWhatHermesHad(t *testing.T) {
	dir := hermes(t)
	claude, its := filepath.Join(ClaudeDir(), "say-hello"), filepath.Join(dir, "say-hello")
	had := func() string { return text(t, filepath.Join(Before("say-hello"), "SKILL.md")) }
	both := func(gone ...string) {
		t.Helper()
		for _, at := range append(gone, claude, its) {
			if err := os.RemoveAll(at); err != nil {
				t.Fatal(err)
			}
		}
		put(t, filepath.Join(claude, "SKILL.md"), good+"Claude Code's.\n")
		put(t, filepath.Join(its, "SKILL.md"), good+"Hermes's.\n")
	}
	put(t, filepath.Join(claude, "SKILL.md"), good+"First.\n")
	add(t, claude)
	both()
	if l := others(t); len(l) != 1 || !l[0].Swapped || !l[0].HermesSwapped || l[0].New {
		t.Errorf("%+v", l)
	}
	from := filepath.Join(Pool(), "say-hello")
	if _, old := add(t, from); len(old) != 2 || had() != good+"First.\n" || len(others(t)) != 0 {
		t.Errorf("%v, and it had %q", old, had())
	}
	// Without that first one it is the next, also when Hermes can't be served.
	both(Before("say-hello"))
	r := rename
	t.Cleanup(func() { rename = r })
	rename = func(from, to string) error {
		if from == its {
			return os.ErrPermission
		}
		return r(from, to)
	}
	s, err := Read(from)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Prepare(s, from)
	if err != nil {
		t.Fatal(err)
	}
	if old, err := p.Apply(); !errors.Is(err, os.ErrPermission) || len(old) != 1 || had() != good+"Claude Code's.\n" {
		t.Errorf("%v %v, and it had %q", old, err, had())
	}
	if l := others(t); len(l) != 1 || l[0].Swapped || !l[0].HermesSwapped {
		t.Errorf("%+v", l)
	}
}

// A link that stays is told once, also when it is in the list of links too.
func TestALinkThatStaysIsToldOnce(t *testing.T) {
	hermes(t)
	add(t, folder(t, map[string]string{"SKILL.md": good}))
	r := removeLink
	t.Cleanup(func() { removeLink = r })
	n := 0
	removeLink = func(string) error { n++; return os.ErrPermission }
	if _, err := Remove("say-hello"); !errors.Is(err, os.ErrPermission) || n != 2 {
		t.Errorf("%d times: %v", n, err)
	}
}
