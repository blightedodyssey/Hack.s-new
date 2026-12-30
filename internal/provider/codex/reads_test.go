package codex

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// aHome is a home folder with these files, and links from one name to another.
func aHome(t *testing.T, links map[string]string, names ...string) (at func(string) string) {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); k != "TMPDIR" {
			t.Setenv(k, "")
		}
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	at = func(name string) string { return filepath.Join(home, name) }
	for _, name := range names {
		if err := os.MkdirAll(filepath.Dir(at(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "/") {
			name += "file"
			if err := os.MkdirAll(filepath.Dir(at(name)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(at(name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for from, to := range links {
		if err := os.MkdirAll(filepath.Dir(at(from)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, at(from)); err != nil {
			t.Fatal(err)
		}
	}
	return at
}

// inHome are the names in the home folder that Codex may read, and those that
// are closed.
func inHome(t *testing.T, at func(string) string, o provider.Options) (open, shut []string) {
	t.Helper()
	list := mayRead(o)
	for _, e := range strings.Split(strings.TrimPrefix(list, `":minimal"="read",`), `,"`) {
		p, may, _ := strings.Cut(strings.TrimPrefix(e, `"`), `"=`)
		name, ok := strings.CutPrefix(p, at("")+"/")
		switch {
		case ok && may == `"read"`:
			open = append(open, name)
		case ok && may == `"deny"`:
			shut = append(shut, name)
		case ok:
			t.Errorf("%q in %s", e, list)
		}
	}
	slices.Sort(open)
	slices.Sort(shut)
	return open, shut
}

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n%q, not\n%q", what, got, want)
	}
}

// always are named without being there, because Codex makes them later.
var always = []string{".codex/shell_snapshots", ".codex/skills"}

// Codex reads the project, the folders for projects, the system and what
// programming tools need, and nothing else that is in a home folder.
func TestMayRead(t *testing.T) {
	at := aHome(t, map[string]string{
		".gitconfig": "dotfiles/gitconfig", ".npm": ".ssh", ".rustup": ".ssh/deep", ".cache/uv": "gone", ".deno": "dotfiles/deno", "bin": "keys",
		"work/app/.venv": "../../venvs/app", "work/other/.venv": "../../venvs/other", "work/app/keys": "../../.ssh", ".claude/skills/two": "../../src/two", ".codex/skills/bad": "../../.ssh",
		"work/app/evil/lib": "../../../Documents", "now": "node2",
	}, "work/app/main.go", "work/other/", "more/x/", "plain", "notes/private", ".ssh/deep/id", "dotfiles/gitconfig", "dotfiles/netrc", "dotfiles/deno/bin/deno", "dotfiles/deno/deployctl/credentials.json",
		"go/pkg/mod/x", ".cargo/bin/cargo", ".cargo/credentials.toml", ".cargo/registry/", ".config/git/config", ".config/git/credentials", ".config/gh/hosts.yml",
		".config/someapp/token", ".config/hypr/hyprland.conf", ".local/share/borderline/worktrees/x", ".local/share/borderline/sessions/x", ".local/share/mise/", ".local/share/uv/credentials/",
		".local/share/uv/tools/x", ".codex/auth.json", ".codex/config.toml", ".codex/AGENTS.md", ".codex/sessions/x", ".claude/skills/x", ".claude/projects/x", ".agents/skills/x",
		"tools/lib/node_modules/@openai/codex/bin/codex.js", "a[1]/x", "keys/run", "sdk/x", "Documents/x", "Pictures/x", ".bash_history", ".bashrc",
		"venvs/app/bin/x", "venvs/other/bin/x", "src/two/SKILL.md", "node/bin/npm", "node/lib/x", "node/secret", "node2/bin/npm", "node2/lib/x", "node2/secret", "work/app/evil/bin/x", ".config/mise/config.toml", ".config/mise/age.txt", ".cache/ms-playwright/daemon/x")
	t.Setenv("VIRTUAL_ENV", at("work/app/.venv")+":"+at("work/app/keys"))
	t.Setenv("PATH", at("sdk")+":bin:"+at("bin")+":/usr/bin:/bin:"+at("sdk/x")+":"+at("nowhere")+":"+at("notes/*")+"::"+at("a[1]")+":"+at("node/bin")+":"+at("work/other/.venv/bin")+":"+at("work/app/evil/bin")+":"+at("now/bin"))
	o := provider.Options{Command: at("tools/lib/node_modules/@openai/codex/bin/codex.js"), Dir: at("work/app"), Projects: []string{"~/work", "~/gone", at("more"), "~/.config", "~", "/"}}
	open, shut := inHome(t, at, o)
	// The folders with projects are not among them: only the open project is.
	same(t, "it may read", open, append(always, "bin", "sdk", "go", ".cargo/bin", ".cargo/registry", ".config/git/config", ".config/hypr", ".gitconfig",
		".local/share/mise", ".local/share/uv/tools", ".codex/AGENTS.md", ".claude/skills", ".agents/skills", ".deno/bin",
		"venvs/app", "venvs/other/bin", "src/two", "node/bin", "node/lib", "now/bin", "now/lib", ".config/mise/config.toml",
		"tools/lib/node_modules", "Pictures")...)
	same(t, "closed by name", shut)
	list := mayRead(o)
	for _, part := range []string{`":minimal"="read",`, `,"/usr"="read"`, `,"/etc"="read"`, `,"/opt"="read"`, `,"/var"="read"`} {
		if !strings.Contains(list, part) {
			t.Errorf("%s is not in %s", part, list)
		}
	}
	for _, part := range []string{`"/"`, `"/usr/bin"`, `"/bin"`, `"/home"`, `"/run"`, `"/run/user"`, `"/mnt"`, `"/root"`, `""`} {
		if strings.Contains(list, part+"=") {
			t.Errorf("%s is in %s", part, list)
		}
	}

	// Characters that Codex or a terminal takes for something else.
	for _, name := range []string{"a*b", "a\x1bb", "a\xffb"} {
		if err := os.MkdirAll(at(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if open, _ := inHome(t, at, provider.Options{Dir: at("work/app"), Projects: []string{at(name)}}); slices.Contains(open, name) {
			t.Errorf("%q is in %q", name, open)
		}
	}

	// A variable moves such a place. One that is no full path counts for nothing.
	t.Setenv("CODEX_HOME", at("notes"))
	t.Setenv("CARGO_HOME", "notes")
	t.Setenv("GOPATH", at("keys")+":"+at("plain"))
	open, _ = inHome(t, at, o)
	for name, want := range map[string]bool{"notes/skills": true, "notes": false, ".cargo/bin": true, "keys": true, "plain": true, "notes/bin": false} {
		if slices.Contains(open, name) != want {
			t.Errorf("%s: %v in %q", name, !want, open)
		}
	}
}

// The names of the two lists are others at each start.
func TestProfileNames(t *testing.T) {
	for _, name := range []string{AskProfile, AutoProfile} {
		if _, end, _ := strings.Cut(strings.TrimPrefix(name, "borderline-"), "-"); len(end) < 10 {
			t.Errorf("a project could know the name %q", name)
		}
	}
}

// All of the home folder is too much, also before the first sign-in is there.
// So is a folder with other projects.
func TestMayNotReadTheHome(t *testing.T) {
	t.Setenv("TMPDIR", "/dev/shm") // the usual one may be read, with all that is in it
	at := aHome(t, nil, "code/app/x", ".git/HEAD", ".git/objects/")
	t.Setenv("TMPDIR", "/tmp")
	t.Setenv("PATH", at(""))
	if list := mayRead(provider.Options{Dir: at("code/app"), Projects: []string{"~", at("code")}}); strings.Contains(list, `"`+at("")+`"`) || strings.Contains(list, `"`+at("code")+`"`) || !strings.Contains(list, `,"/tmp"="read"`) {
		t.Error(list)
	}
}

// Git works in a folder below the top, in a copy and in a submodule.
func TestMayReadTheRepository(t *testing.T) {
	at := aHome(t, map[string]string{"linked/.git": "../store", "linked2/.git": "../copy/.git", "fake/other": "../main/.git", "bad3/.git": "../secret", "bad4/AGENTS.md": "../secret/x",
		"bent/a/b/m": "../../../main/.git/modules/part", "bent/part": ".", "bent2/d/e": "../../bare.git", "bent2/d/two": ".."}, "main/.git/HEAD", "main/.git/objects/", "main/.git/worktrees/copy/", "main/sub/deep/x", "main/.git/modules/part/HEAD", "main/.git/modules/part/objects/",
		"main/part/x", "copy/x", "bare.git/HEAD", "bare.git/objects/", "bare.git/worktrees/two/", "two/x", "secret/x", "bad/x", "bad2/x", "bad3/x", "bad4/.git/HEAD", "bad4/sub/x", "store/HEAD", "store/objects/", "linked/x", ".git/HEAD", ".git/objects/", "loose/x", ".ssh/id", "AGENTS.md",
		"linked2/x", "fake/worktrees/f/x", "fake2/x", "fake3/x", "fake4/git/HEAD", "fake4/git/objects/", "fake5/x")
	for name, text := range map[string]string{
		"copy/.git": "gitdir: " + at("main/.git/worktrees/copy") + "\n", "main/.git/worktrees/copy/gitdir": at("copy/.git") + "\n",
		"main/part/.git": "gitdir: ../.git/modules/part\n", "main/.git/modules/part/config": "[core]\n\tbare = false\n\tworktree = ../../../part\n",
		"two/.git": "gitdir: " + at("bare.git/worktrees/two"), "bare.git/worktrees/two/gitdir": "../../../two/.git",
		// These name a repository that doesn't know them.
		"fake/.git": "gitdir: worktrees/f", "fake/worktrees/f/gitdir": at("fake/.git"), "fake/worktrees/f/commondir": "../../../main/.git",
		"fake2/.git": "gitdir: ../main/.git/worktrees/copy", "fake3/.git": "gitdir: ../main/.git", "fake5/.git": "gitdir: ../main/.git/modules/part",
		"fake4/.git": "gitdir: git", "fake4/git/commondir": "../../main/.git", "fake4/git/config": "[core]\nworktree = ..\n",
		// And these bend what it says with links.
		"bent/.git": "gitdir: a/b/m", "bent2/.git": "gitdir: d/e/worktrees/two",
		"bad/.git": "gitdir: " + at("secret"), "bad2/.git": "gitdir: " + at("secret/.git/worktrees/x"),
	} {
		if err := os.WriteFile(at(name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for dir, want := range map[string][]string{
		"main": nil, "main/sub/deep": {"main"}, "copy": {"main"}, "main/part": {"main/.git/modules/part"}, "two": {"bare.git"},
		"bad": nil, "bad2": nil, "bad3": nil, "bad4/sub": {"bad4"}, "linked": nil, "linked2": nil, "fake": nil, "fake2": nil, "fake3": nil, "fake4": nil, "fake5": nil, "bent": nil, "bent2": nil,
		"loose": {"AGENTS.md"}, // the home folder is the repository
	} {
		open, _ := inHome(t, at, provider.Options{Dir: at(dir)})
		same(t, dir, open, append(want, always...)...)
		below := slices.Contains([]string{"main/sub/deep", "bad4/sub", "loose"}, dir)
		if p := strings.Join(profiles(rulesFor(provider.Ask), provider.Options{Dir: at(dir)}), " "); strings.Contains(p, "project_root_markers") != below {
			t.Errorf("in %s it is told where the project begins: %v", dir, !below)
		}
	}
}

// When the home folder is the project, only the list of sign-ins protects them.
func TestSignIns(t *testing.T) {
	names := []string{".ssh", ".gnupg", ".password-store", ".netrc", ".git-credentials", ".npmrc", ".pypirc", ".aws", ".azure", ".kube", ".docker/config.json", ".cargo/credentials.toml",
		".codex/auth.json", ".claude/.credentials.json", ".claude.json", ".gemini", ".pi/agent/auth.json", ".hermes/auth.json", ".hermes/.env", ".local/share/opencode/auth.json",
		".local/share/keyrings", ".config/git/credentials", ".config/gh/hosts.yml", ".config/gcloud", ".config/1Password", ".config/Bitwarden", ".config/chromium", ".config/google-chrome",
		".config/BraveSoftware", ".mozilla", ".bash_history", ".config/borderline/mcp.json"}
	files := make([]string, len(names))
	for i, name := range names {
		files[i] = name
		if !strings.Contains(filepath.Base(name)[1:], ".") && !strings.HasSuffix(name, "rc") && !strings.HasSuffix(name, "-credentials") && !strings.HasSuffix(name, "_history") {
			files[i] += "/"
		}
	}
	at := aHome(t, nil, files...)
	_, shut := inHome(t, at, provider.Options{Dir: at("")})
	same(t, "closed", shut, names...)
}

// A project can hold keys itself. Then Codex can read all of it but them, and
// those elsewhere stay closed after a yes too.
func TestKeysInTheProject(t *testing.T) {
	at := aHome(t, map[string]string{".npmrc": "dotfiles/npmrc", ".netrc": "gone", ".aws": ".aws", "id": ".ssh/id"},
		".ssh/id", ".ssh-old/id", ".sshfs", "dotfiles/npmrc", ".npmrc.bak", "code/x", ".codex/auth.json", "elsewhere/auth.json", ".config/borderline/mcp.json", ".config/gh/hosts.yml", ".config/gh/config.yml", "go/x")
	t.Setenv("CODEX_HOME", at("elsewhere"))
	all := []string{".ssh", ".ssh-old", "dotfiles/npmrc", ".npmrc.bak", ".codex/auth.json", "elsewhere/auth.json", ".config/borderline/mcp.json", ".config/gh/hosts.yml"}
	for dir, holds := range map[string]bool{"": true, ".config": true, "dotfiles": true, "code": false, ".ssh": false} {
		o := provider.Options{Dir: at(dir)}
		open, shut := inHome(t, at, o)
		want := all
		if !holds {
			want = nil
		}
		same(t, "closed in "+cmp.Or(dir, "the home folder"), shut, want...)
		if dir == "" && len(open) > 0 {
			t.Errorf("the mode says what it may do in the project, not %q", open)
		}
		if newSession(o).shut != holds {
			t.Errorf("%s: it says that it holds keys: %v", dir, !holds)
		}
	}
}
