package claude

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// detours are where Claude Code sends its requests with the settings in some
// files. TestDetour asks Border-line, and TestRealDetour the real tool.
var detours = map[string]struct {
	files map[string]string // which address is in there: a, b, "" or "official"
	shell string            // the same for the environment
	dir   string            // where the agent works, and "project" by default
	home  string            // the folder for its settings, if not ~/.claude
	want  string            // the address that counts, or "" for Anthropic
	from  string            // where Border-line says it is
}{
	"nothing at all":        {},
	"the environment":       {shell: "a", want: "a", from: "your environment"},
	"Anthropic's own":       {shell: "official"},
	"the person's settings": {files: map[string]string{user: "a"}, want: "a", from: "~/.claude/settings.json"},
	"the settings before the environment": {
		files: map[string]string{user: "a"}, shell: "b", want: "a", from: "~/.claude/settings.json",
	},
	"an empty one means Anthropic": {files: map[string]string{user: ""}, shell: "a"},
	"the other file of the person": {files: map[string]string{mine: "a"}, shell: "b", want: "a", from: "~/.claude.json"},
	"the settings before that one": {files: map[string]string{mine: "a", user: "b"}, want: "b", from: "~/.claude/settings.json"},
	"another folder for the settings": {
		files: map[string]string{user: "b", "home/work/settings.json": "a"}, home: "home/work", want: "a", from: "~/work/settings.json",
	},
	"the other file in another folder": {
		files: map[string]string{mine: "b", "home/work/.claude.json": "a"}, home: "home/work", want: "a", from: "~/work/.claude.json",
	},
	"the project": {files: map[string]string{shared: "a"}, want: "a", from: "the project's .claude/settings.json"},
	"the project before the person": {
		files: map[string]string{user: "b", shared: "a"}, want: "a", from: "the project's .claude/settings.json",
	},
	"the project after an empty one": {
		files: map[string]string{user: "", shared: "a"}, shell: "b", want: "a", from: "the project's .claude/settings.json",
	},
	"the project can also mean Anthropic": {files: map[string]string{user: "b", shared: "official"}},
	"the person's own settings for the project first": {
		files: map[string]string{user: "b", shared: "b", local: "a"}, want: "a", from: "the project's .claude/settings.local.json",
	},
	"a copy gets those of the project itself": {
		files: map[string]string{local: "a", "copy/.claude/settings.local.json": "b"}, shell: "b", dir: "copy",
		want: "a", from: "the project's .claude/settings.local.json",
	},
	"or its own, without those": {
		files: map[string]string{"copy/.claude/settings.local.json": "a"}, shell: "b", dir: "copy",
		want: "a", from: "the project's .claude/settings.local.json",
	},
	"but not the shared ones": {files: map[string]string{shared: "a"}, shell: "b", dir: "copy", want: "b", from: "your environment"},
	"further down in the project": {
		files: map[string]string{local: "a", shared: "b"}, shell: "b", dir: "project/sub",
		want: "a", from: "the project's .claude/settings.local.json",
	},
	"further down, the shared ones of the project don't count": {
		files: map[string]string{shared: "a"}, shell: "b", dir: "project/sub", want: "b", from: "your environment",
	},
}

const (
	user   = "home/.claude/settings.json"
	mine   = "home/.claude.json"
	shared = "project/.claude/settings.json"
	local  = "project/.claude/settings.local.json"
)

// detourIn makes the files of a case, with a project and a copy of it.
func detourIn(t *testing.T, name string, addresses map[string]string) (dir string, env []string) {
	t.Helper()
	c, root := detours[name], t.TempDir()
	put := func(file, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	project := filepath.Join(root, "project")
	put(filepath.Join(project, "sub", "notes.txt"), "one\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "sub"}, {"-c", "user.name=t", "-c", "user.email=t@localhost", "commit", "-qm", "start"}, {"worktree", "add", "-q", filepath.Join(root, "copy")}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = project
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	for file, a := range c.files {
		put(filepath.Join(root, file), `{"env": {"ANTHROPIC_BASE_URL": "`+addresses[a]+`", "OTHER": 5}}`)
	}
	env = []string{"HOME=" + filepath.Join(root, "home"), "PATH=" + os.Getenv("PATH")}
	if err := os.MkdirAll(filepath.Join(root, "home"), 0o700); err != nil {
		t.Fatal(err)
	}
	if c.home != "" {
		env = append(env, "CLAUDE_CONFIG_DIR="+filepath.Join(root, c.home))
	}
	if c.shell != "" {
		env = append(env, "ANTHROPIC_BASE_URL="+addresses[c.shell])
	}
	return filepath.Join(root, cmp.Or(c.dir, "project")), env
}

func TestDetour(t *testing.T) {
	for name, c := range detours {
		t.Run(name, func(t *testing.T) {
			dir, env := detourIn(t, name, map[string]string{"a": "http://localhost:1/v1", "b": "http://localhost:2", "official": "https://API.Anthropic.com/"})
			want := provider.Detour{}
			if c.want != "" {
				want = provider.Detour{To: map[string]string{"a": "localhost:1", "b": "localhost:2"}[c.want], From: "ANTHROPIC_BASE_URL in " + c.from}
			}
			if got := Detour(dir, env); got != want {
				t.Errorf("%+v, want %+v", got, want)
			}
		})
	}
}

// The settings of a company come before all others. This was tried with the
// real tool as well, but by hand, because their place can't be changed.
func TestDetourOfACompany(t *testing.T) {
	was := managed
	t.Cleanup(func() { managed = was })
	managed = filepath.Join(t.TempDir(), "managed-settings.json")
	more := strings.TrimSuffix(managed, ".json") + ".d"
	if err := os.Mkdir(more, 0o700); err != nil {
		t.Fatal(err)
	}
	dir, env := detourIn(t, "the settings before the environment", map[string]string{"a": "http://localhost:1", "b": "http://localhost:2"})
	for _, f := range []struct{ file, address, want string }{
		{managed, "http://localhost:3", "localhost:3"},
		{filepath.Join(more, "10.json"), "http://localhost:4", "localhost:4"},
		{filepath.Join(more, "20.json"), "http://localhost:5", "localhost:5"},
		{filepath.Join(more, "30.json"), "", ""},
	} {
		if err := os.WriteFile(f.file, []byte(`{"env": {"ANTHROPIC_BASE_URL": "`+f.address+`"}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		want := provider.Detour{}
		if f.want != "" {
			want = provider.Detour{To: f.want, From: "ANTHROPIC_BASE_URL in " + f.file}
		}
		if got := Detour(dir, env); got != want {
			t.Errorf("%+v, want %+v", got, want)
		}
	}
}

func TestDetourOfOddFiles(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, ".claude", "settings.json")
	if err := os.Mkdir(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	const a, inShell = `{"env": {"ANTHROPIC_BASE_URL": "http://localhost:1"}}`, "localhost:2"
	for text, want := range map[string]string{
		a: "localhost:1", "\ufeff" + a: "localhost:1", "// mine\n" + a: inShell, "": inShell, `{"env": {"OTHER": "x"}}`: inShell,
		`{"env": {"ANTHROPIC_BASE_URL": "http://me:made-up@localhost:3/made-up?key=made-up"}}`: "localhost:3",
	} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		// In the home folder the person's settings are not those of a project.
		for _, dir := range []string{t.TempDir(), home} {
			d := Detour(dir, []string{"HOME=" + home, "ANTHROPIC_BASE_URL=http://localhost:2"})
			if d.To != want || strings.Contains(d.From, "project") {
				t.Errorf("%q: %+v, want %s", text, d, want)
			}
		}
	}
}

// Claude says at the start where its requests go, and with each model if it is
// one of its own.
func TestSaysWhoAnswers(t *testing.T) {
	r := open(t, provider.Options{}, "ANTHROPIC_BASE_URL=http://localhost:20128", "CLAUDE_CONFIG_DIR="+t.TempDir())
	if d := faketest.Next[provider.Ready](t, r).Detour; d.To != "localhost:20128" {
		t.Errorf("%+v", d)
	}
	for model, foreign := range map[string]bool{"main": true, "claude-opus-9": false, "haiku": false} {
		_ = r.Send(`raw {"type":"system","subtype":"init","model":"`+model+`"}`, "")
		faketest.Until(t, r, "the model "+model, func(e provider.Event) bool {
			m, ok := e.(provider.ModelChanged)
			if ok = ok && m.Model == model; ok && m.Foreign != foreign {
				t.Errorf("%+v", m)
			}
			return ok
		})
	}
	// Other companies have names of their own for Claude's models.
	r = open(t, provider.Options{}, "FAKE_PROVIDER=bedrock")
	if d := faketest.Next[provider.Ready](t, r).Detour; d.To != "Amazon Bedrock" || !strings.Contains(d.From, "CLAUDE_CODE_USE_BEDROCK") {
		t.Errorf("%+v", d)
	}
	_ = r.Send(`raw {"type":"system","subtype":"init","model":"arn:aws:x"}`, "")
	faketest.Until(t, r, "the model", func(e provider.Event) bool {
		if n, ok := e.(provider.Notice); ok {
			t.Errorf("%q", n.Text)
		}
		m, ok := e.(provider.ModelChanged)
		return ok && m == provider.ModelChanged{Model: "arn:aws:x"}
	})
	r = open(t, provider.Options{}, "ANTHROPIC_BASE_URL=", "CLAUDE_CONFIG_DIR="+t.TempDir())
	if d := faketest.Next[provider.Ready](t, r).Detour; d != (provider.Detour{}) {
		t.Errorf("%+v", d)
	}
}

func TestCloud(t *testing.T) {
	for said, want := range map[string]string{
		`{"apiProvider": "firstParty"}`: "", "": "", "not JSON": "", "{}": "",
		`{"apiProvider": "vertex"}`: "Google Vertex AI", `{"apiProvider": "foundry"}`: "Microsoft Foundry",
		`{"apiProvider": "new\u001b[31m"}`: "“new”",
	} {
		if d := CloudOf(said); d.To != want || (d.From == "") != (want == "") {
			t.Errorf("%q: %+v, want %q", said, d, want)
		}
	}
}
