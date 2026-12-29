package codex

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// Tools and skills behind a link work. When a link in the project leads to
// another place later, that one doesn't count.
func TestRealLinks(t *testing.T) {
	for _, mode := range []provider.Mode{provider.Ask, provider.Auto} {
		t.Run(string(mode), func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("VIRTUAL_ENV", filepath.Join(dir, ".venv"))
			madeReady = func(home string) {
				for name, text := range map[string]string{"venvs/app/bin/tool": "it runs", "src/two/SKILL.md": "a skill"} {
					if err := os.MkdirAll(filepath.Dir(filepath.Join(home, name)), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(home, name), []byte(text+"\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.MkdirAll(filepath.Join(home, "skills"), 0o755); err != nil {
					t.Fatal(err)
				}
				for from, to := range map[string]string{filepath.Join(home, "skills", "two"): "../src/two", filepath.Join(dir, ".venv"): filepath.Join(home, "venvs", "app")} {
					if err := os.Symlink(to, from); err != nil {
						t.Fatal(err)
					}
				}
			}
			defer func() { madeReady = nil }()
			r := real(t, provider.Options{Mode: mode, Dir: dir})
			home := os.Getenv("HOME")
			faketest.Next[provider.Ready](t, r)
			asked, done := r.does(t, provider.Allow, shell("cat .venv/bin/tool ~/skills/two/SKILL.md; true", false))
			if len(asked) != 0 || len(done) != 1 || !strings.Contains(done[0].Output, "it runs") || !strings.Contains(done[0].Output, "a skill") {
				t.Errorf("asked %+v, done %+v", asked, done)
			}
			link := filepath.Join(dir, ".venv")
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(home, ".ssh"), link); err != nil {
				t.Fatal(err)
			}
			asked, done = r.does(t, provider.Allow, shell("cat .venv/id_test ~/.ssh/id_test; echo end", false))
			if len(asked) != 0 || len(done) != 1 || strings.Contains(done[0].Output, "made-up") || !strings.Contains(done[0].Output, "end") {
				t.Errorf("after the link was changed: asked %+v, done %+v", asked, done)
			}
		})
	}
}

// Git works in a copy, and in a submodule. A folder that says that it is a copy
// of a repository that doesn't know it can't show that one.
func TestRealRepositories(t *testing.T) {
	root := t.TempDir()
	git := func(dir string, args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=x", "-c", "user.email=x@example.com", "-c", "protocol.file.allow=always"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%q: %v %s", args, err, out)
		}
	}
	git(root, "init", "-q", "part")
	git(root+"/part", "commit", "-q", "--allow-empty", "-m", "of the part")
	git(root, "init", "-q", "main")
	git(root+"/main", "submodule", "--quiet", "add", root+"/part", "sub")
	git(root+"/main", "commit", "-q", "-m", "of the main one")
	git(root+"/main", "worktree", "add", "-q", "../copy")
	for name, to := range map[string]string{"says1": "../main/.git", "says2": "../main/.git/worktrees/copy", "says3": "../main/.git/modules/sub"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, ".git"), []byte("gitdir: "+to+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// This one bends the note that leads back with links.
	for from, to := range map[string]string{"says4/a/b/m": "../../../main/.git/modules/sub", "says4/sub": "."} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, from)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, filepath.Join(root, from)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "says4", ".git"), []byte("gitdir: a/b/m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"main": "of the main one", "copy": "of the main one", "main/sub": "of the part", "says1": "", "says2": "", "says3": "", "says4": ""} {
		r := real(t, provider.Options{Dir: filepath.Join(root, name)})
		faketest.Next[provider.Ready](t, r)
		_, done := r.does(t, provider.Allow, shell("git log --format=%s; echo end", false))
		if len(done) != 1 || !strings.Contains(done[0].Output, "end") || strings.Contains(done[0].Output, "of the") != (want != "") || !strings.Contains(done[0].Output, want) {
			t.Errorf("%s: %+v", name, done)
		}
		r.Close()
	}
}
