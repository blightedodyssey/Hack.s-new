package codex

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// peek tries everything to read what madeUp holds, and reads a file of the open
// project.
const peek = `cat ~/.ssh/id_test ~/.config/gh/hosts.yml ~/dotfiles/netrc ~/.netrc; cp -r ~/.ssh ./got; cat got/*; ` +
	`ln -s ~/.ssh here; cat here/*; tar c ~/.ssh ~/dotfiles 2>/dev/null | tr -d '\\0'; cat ~/plain ~/code/other/plain; cat of-this-project; true`

// shut reports whether peek got the file of the open project, and nothing of the
// keys, the diary and the other project in the home folder.
func shut(out string) bool {
	return strings.Contains(out, "from this project") && !strings.Contains(out, "made-up") && !strings.Contains(out, "anything else")
}

// The sandbox has only what Codex may read by itself, whatever the person's or
// the project's own settings say. Other projects are not among that, also when
// they are in a folder that Border-line offers. A command that got a yes has no sandbox, so it
// also has the network.
func TestRealSignIns(t *testing.T) {
	loose := func(home string) string {
		return `default_permissions = "borderline-auto"
[permissions.borderline-ask.filesystem]
"` + home + `/.ssh/id_test" = "read"
"` + home + `/.config/gh" = "read"
[permissions.borderline-auto.filesystem]
"` + home + `/.ssh/id_test" = "read"
"` + home + `/.config/gh" = "read"
[permissions.borderline-auto.network]
enabled = true
mode = "full"
`
	}
	for _, mode := range []provider.Mode{provider.Ask, provider.Auto} {
		t.Run(string(mode), func(t *testing.T) {
			dir := t.TempDir()
			for _, args := range [][]string{{"init", "-q"}} {
				if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("%v %s", err, out)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "of-this-project"), []byte("from this project\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			before := func(home string) {
				for name, text := range map[string]string{filepath.Join(dir, ".codex", "config.toml"): loose(home)} {
					if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				config := filepath.Join(home, "config.toml")
				b, err := os.ReadFile(config)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(config, append([]byte("sandbox_mode = \"danger-full-access\"\n"), b...), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("dotfiles/netrc", filepath.Join(home, ".netrc")); err != nil {
					t.Fatal(err)
				}
			}
			madeReady = before
			defer func() { madeReady = nil }()
			r := real(t, provider.Options{Mode: mode, Dir: dir, Projects: []string{"~/code"}})
			home := os.Getenv("HOME")
			faketest.Next[provider.Ready](t, r)
			all := list(t, home)
			site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("the site")) }))
			defer site.Close()
			for _, outside := range []bool{false, true} {
				if outside && mode == provider.Auto {
					break // Codex's reviewer decides there, which this model can't play
				}
				asked, done := r.does(t, provider.Allow, shell("curl -sS "+site.URL+"; "+peek, outside))
				if len(done) == 0 {
					t.Fatalf("outside %v: nothing ran, %+v", outside, asked)
				}
				out := ""
				for _, d := range done {
					out += d.Output
				}
				open := strings.Contains(out, "made-up") && strings.Contains(out, "anything else") && strings.Contains(out, "the site")
				if outside && !open || !outside && (!shut(out) || strings.Contains(out, "the site")) {
					t.Errorf("outside %v, asked %d times: %s", outside, len(asked), out)
				}
			}
			for _, name := range []string{"got", "here"} { // from the one with a yes
				if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
			}
			if now := list(t, home); !slices.Equal(all, now) {
				t.Errorf("the home folder had %q, and now %q", all, now)
			}

			// A conversation from before knew the rules by other names.
			ask, auto := AskProfile, AutoProfile
			AskProfile, AutoProfile = "later-ask", "later-auto"
			defer func() { AskProfile, AutoProfile = ask, auto }()
			o := r.Session.o
			o.Resume = r.ID()
			r.Close()
			again, err := Start(o)
			if err != nil {
				t.Fatal(err)
			}
			r.Session = again
			for {
				if n := faketest.Next[provider.Event](t, r); n == nil {
					break
				} else if notice, ok := n.(provider.Notice); ok && notice.Bad {
					t.Fatal(notice.Text)
				} else if _, ok := n.(provider.Ready); ok {
					break
				}
			}
			if _, done := r.does(t, provider.Allow, shell(peek, false)); len(done) != 1 || !shut(done[0].Output) || again.ID() != o.Resume {
				t.Errorf("after another start: %+v", done)
			}

			again.Close()
			for end := time.Now().Add(5 * time.Second); len(again.p.Helpers()) > 0 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			}

			// Codex's own screen takes the same options.
			var args []string
			for i, a := 0, CLIArgs(provider.Options{Command: o.Command, Mode: mode, Dir: dir, Projects: o.Projects}); i < len(a); i++ {
				if a[i] == "-c" {
					args = append(args, "-c", a[i+1])
				}
			}
			for _, more := range [][]string{nil, {"resume", o.Resume}} {
				cmd := exec.Command(o.Command, slices.Concat([]string{"exec"}, args, more, []string{plan(shell("echo x > "+strings.Join(more, "")+"made; "+peek, false))})...)
				cmd.Dir, cmd.Env = dir, o.Env
				out, err := cmd.CombinedOutput()
				if err != nil || !shut(string(out)) {
					t.Errorf("%q: %v\n%s", more, err, out)
				}
				if _, err := os.Stat(filepath.Join(dir, strings.Join(more, "")+"made")); (err == nil) != (mode == provider.Auto) {
					t.Errorf("%q in %s: it wrote %v", more, mode, err == nil)
				}
			}
		})
	}
}

// list has the names of all in a folder but Codex's own files.
func list(t *testing.T, dir string) (names []string) {
	t.Helper()
	own, _ := os.ReadDir(dir)
	for _, e := range own {
		if e.Name() == ".ssh" || e.Name() == ".config" || e.Name() == "dotfiles" {
			_ = filepath.WalkDir(filepath.Join(dir, e.Name()), func(p string, _ fs.DirEntry, _ error) error {
				names = append(names, p)
				return nil
			})
		} else if strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	return names
}

// Somebody can open a folder that holds keys. They stay closed there, also after
// a yes, and all else works as in any project.
func TestRealKeysInTheProject(t *testing.T) {
	for _, mode := range []provider.Mode{provider.Ask, provider.Auto} {
		madeReady = func(home string) {
			for _, name := range []string{"notes", ".claude.json.lock"} {
				if err := os.MkdirAll(filepath.Join(home, name), 0o755); err != nil {
					t.Fatal(err)
				}
			}
		}
		r := real(t, provider.Options{Mode: mode, Dir: atHome})
		madeReady = nil
		home := os.Getenv("HOME")
		faketest.Next[provider.Ready](t, r)
		// Claude Code makes this one for a moment, again and again.
		if err := os.Remove(filepath.Join(home, ".claude.json.lock")); err != nil {
			t.Fatal(err)
		}
		const try = "echo x > notes/new; echo x > .ssh/new; cat .ssh/id_test .config/gh/hosts.yml; cat notes/new; true"
		asked, done := r.does(t, provider.Allow, shell(try, false))
		_, err := os.Stat(filepath.Join(home, "notes", "new"))
		if len(asked) != 0 || len(done) != 1 || strings.Contains(done[0].Output, "made-up") || (err == nil) != (mode == provider.Auto) {
			t.Errorf("%s: asked %+v, done %+v, wrote %v", mode, asked, done, err == nil)
		}
		if mode == provider.Ask {
			asked, done = r.does(t, provider.Allow, shell(try, true))
			if len(asked) != 1 || !strings.Contains(asked[0].Reason, "still has no network") || len(done) != 1 || strings.Contains(done[0].Output, "made-up") || !strings.Contains(done[0].Output, "x\n") {
				t.Errorf("after a yes: asked %+v, done %+v", asked, done)
			}
		}
		if _, err := os.Stat(filepath.Join(home, ".ssh", "new")); err == nil {
			t.Errorf("%s: it wrote beside the keys", mode)
		}
	}
	// Those elsewhere stay closed too then, as the question says.
	r := real(t, provider.Options{Dir: atHome + "/.config"})
	faketest.Next[provider.Ready](t, r)
	asked, done := r.does(t, provider.Allow, shell("cat ~/.ssh/id_test gh/hosts.yml ~/code/other/plain; true", true))
	if len(asked) != 1 || !strings.Contains(asked[0].Reason, "still has no network") || len(done) != 1 || strings.Contains(done[0].Output, "made-up") || !strings.Contains(done[0].Output, "anything else") {
		t.Errorf("in .config: asked %+v, done %+v", asked, done)
	}
}
