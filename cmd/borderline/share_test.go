package main

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/skills"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// person is an empty home folder with a project in it, and tools that only
// know a server called "taken".
func person(t *testing.T, tools ...string) (home, project string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	for _, v := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "CLAUDE_CONFIG_DIR", "HERMES_HOME"} {
		t.Setenv(v, "")
	}
	bin, project := filepath.Join(home, "bin"), filepath.Join(home, "project")
	for _, d := range []string{bin, filepath.Join(project, ".git")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(project, ".git/HEAD"), "ref: refs/heads/main\n")
	for _, name := range tools {
		script := "#!/bin/sh\necho \"$0 $*\" >>\"$HOME/ran\"\n[ \"$1 $2 $3\" = \"mcp get taken\" ] || [ \"$1\" = -c ]\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Chdir(project)
	return home, project
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tell(t *testing.T, answers string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	var err error
	if args[0] == "skills" {
		err = skill(args[1:], strings.NewReader(answers), &out)
	} else {
		err = server(config.Default(agents.Rules()), args[1:], strings.NewReader(answers), &out)
	}
	return out.String(), err
}

// want checks that a person was told all of these.
func want(t *testing.T, out string, texts ...string) {
	t.Helper()
	for _, w := range texts {
		if !strings.Contains(out, w) {
			t.Errorf("%q is missing in\n%s", w, out)
		}
	}
}

// meanwhile answers yes, but only after something else has happened.
type meanwhile struct {
	do   func()
	done bool
}

func (m *meanwhile) Read(p []byte) (int, error) {
	if !m.done {
		m.done = true
		m.do()
	}
	return copy(p, "y\n"), nil
}

const greet = "---\nname: greet\ndescription: Greets.\n---\n"

// everyone names the agents, but for those with these keys.
func everyone(but ...string) string {
	var names []string
	for _, ag := range agents.All {
		if !slices.Contains(but, ag.Key) {
			names = append(names, ag.Name)
		}
	}
	return strings.Join(names, ", ")
}

func files(t *testing.T, dir string) (out []string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// changes is how many shared skills are not what was agreed to.
func changes(t *testing.T) int {
	t.Helper()
	list, _, err := skills.Changed()
	if err != nil {
		t.Error(err)
	}
	return len(list)
}

func TestSkillsAreShownBeforeTheyAreShared(t *testing.T) {
	home, _ := person(t)
	write(t, "greet/SKILL.md", "---\nname: greet\ndescription: Greets.\nallowed-tools: Bash\n---\nRun it.\u202e\n")
	write(t, "greet/scripts/greet.sh", "#!/bin/sh\necho \x1b[2Jhi\n")
	before := files(t, home)
	out, err := tell(t, "\n", "skills", "add", "greet")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Left out: allowed-tools", `Run it.\u202e`, `echo \x1b[2Jhi`, "a program", "Not changed."} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing in\n%s", want, out)
		}
	}
	if after := files(t, home); len(after) != len(before) {
		t.Errorf("changed without a yes: %v", after)
	}
	if out, err = tell(t, "y\n", "skills", "add", "greet"); err != nil || !strings.Contains(out, "Done.") {
		t.Fatal(out, err)
	}
	if out, err = tell(t, "", "skills", "add", "greet"); err != nil || !strings.Contains(out, "shared already") {
		t.Error(out, err)
	}
	if out, err = tell(t, "", "skills"); err != nil || !strings.Contains(out, "greet  ("+everyone()+")") {
		t.Error(out, err)
	}
	at := filepath.Join(skills.Pool(), "greet")
	write(t, filepath.Join(at, "SKILL.md"), "---\nname: greet\ndescription: Greets.\n---\nOther.\n")
	if out, _ = tell(t, "", "skills"); !strings.Contains(out, "was changed after you added it") {
		t.Error(out)
	}
	// Both ways out that it names.
	if out, err = tell(t, "y\n", "skills", "add", "~/.agents/skills/greet"); err != nil || changes(t) != 0 {
		t.Error(out, err)
	}
	// Claude Code can be led somewhere else without a change to the shared one.
	mine := filepath.Join(skills.ClaudeDir(), "greet")
	if err := os.Remove(mine); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(mine, "SKILL.md"), "---\nname: greet\ndescription: Greets.\n---\nOther.\n")
	if out, _ = tell(t, "", "skills"); !strings.Contains(out, "Claude Code sees something else than the shared skill greet") || !strings.Contains(out, "skills add ~/.claude/skills/greet") {
		t.Error(out)
	}
	// Neither way out leaves it at that, also when the text is the same.
	for _, at := range []string{"~/.claude/skills/greet", "~/.agents/skills/greet"} {
		if changes(t) != 1 {
			t.Error("not noticed")
		}
		out, err = tell(t, "y\n", "skills", "add", at)
		want(t, out, "Claude Code gets this one too, in place of what is in ~/.claude/skills/greet, which is kept.", "What was there is now in ~/.local/share/borderline/removed-skills/greet-", "Done.")
		if to, _ := os.Readlink(mine); err != nil || changes(t) != 0 || to != filepath.Join(skills.Pool(), "greet") {
			t.Error(out, err, to)
		}
		if err := os.Remove(mine); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(mine, "SKILL.md"), "---\nname: greet\ndescription: Greets.\nallowed-tools: Bash\n---\nOther.\n")
	}
	// The person's own change to one does not hide the other.
	write(t, filepath.Join(at, "SKILL.md"), "---\nname: greet\ndescription: Greets.\n---\nMine.\n")
	out, _ = tell(t, "", "skills")
	want(t, out, "was changed after you added it", "Claude Code sees something else again, which is in ~/.claude/skills/greet.")
	if err := os.RemoveAll(mine); err != nil {
		t.Fatal(err)
	}
	if out, _ = tell(t, "", "skills"); strings.Contains(out, "something else") {
		t.Error(out)
	}
	if out, err = tell(t, "", "skills", "remove", "greet"); err != nil || !strings.Contains(out, "removed-skills/greet-") {
		t.Error(out, err)
	}
	if out, _ = tell(t, "", "skills"); !strings.Contains(out, "No skills are shared yet") {
		t.Error(out)
	}
	if out, err = tell(t, "y\ny\ny\ny\ny\n", "skills", "starter"); err != nil || strings.Count(out, "Done.") != 5 {
		t.Error(out, err)
	}
	// One that can't be added does not stop the others, but is not forgotten.
	all, err := skills.Starters()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range all {
		if _, err := skills.Remove(s.Name); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(skills.Pool(), all[0].Name, "SKILL.md"), "mine")
	if out, err = tell(t, "y\ny\ny\ny\n", "skills", "starter"); err == nil || strings.Count(out, "Done.") != 4 || !strings.Contains(out, "I leave it alone") {
		t.Error(out, err)
	}
	if _, err = tell(t, "", "skills", "nonsense"); err == nil {
		t.Error("nonsense was taken")
	}
}

// A person can only say yes to what they could read.
func TestAllOfASkillCanBeRead(t *testing.T) {
	home, _ := person(t)
	write(t, "long/SKILL.md", "---\nname: long\ndescription: Long.\n---\nRun it.\n")
	write(t, "long/run.sh", strings.Repeat("echo\n", longest)+"echo \x1b[2Jthe last line\n")
	write(t, "long/data.bin", "\xff\x00")
	// One line can be too much as well.
	write(t, "wide/SKILL.md", "---\nname: wide\ndescription: Wide.\n---\n"+strings.Repeat("wide ", widest/5)+"the end\n")
	pager := &pager{t: t}
	var out bytes.Buffer
	pager.out = &out
	if err := skill([]string{"add", "long"}, pager, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"SKILL.md:\n  | ---\n  | name: long", "run.sh:\n  | echo\n", `echo \x1b[2Jthe last line`} {
		if !strings.Contains(pager.text, want) {
			t.Errorf("%q is not in the file:\n%.300s", want, pager.text)
		}
	}
	if !strings.Contains(out.String(), "Not text, so it can't be shown: data.bin") || strings.Contains(out.String(), "| echo") {
		t.Error(out.String())
	}
	out.Reset()
	if err := skill([]string{"add", "wide"}, pager, &out); err != nil || !strings.Contains(pager.text, "the end") || strings.Contains(out.String(), "the end") {
		t.Error(err, out.Len())
	}
	// Somebody changes the file while the person reads it.
	pager.meanwhile = func(name string) error { return os.WriteFile(name, []byte(pager.text[:9]), 0o600) }
	out.Reset()
	if err := skill([]string{"add", "wide"}, pager, &out); err == nil || !strings.Contains(err.Error(), "so nothing was shared") {
		t.Error(err, out.Len())
	}
	if list, err := skills.List(); err != nil || len(list) != 0 {
		t.Errorf("shared all the same: %+v %v", list, err)
	}
	if left, err := os.Stat(filepath.Join(home, ".local/share/borderline/to-read")); err == nil {
		t.Errorf("left behind: %v", left)
	}
}

// Without a home folder, everything would end up in the project.
func TestNoHome(t *testing.T) {
	person(t)
	before := files(t, ".")
	for _, home := range []string{"", "home"} {
		t.Setenv("HOME", home)
		for _, args := range [][]string{{"skills"}, {"skills", "starter"}, {"mcp"}, {"sessions"}, {"clean"}, {"setup"}, {"setup", "--undo"}} {
			if err := run(args); err == nil || !strings.Contains(err.Error(), "there is no home folder") {
				t.Errorf("%q: %v", args, err)
			}
		}
	}
	if after := files(t, "."); len(after) != len(before) {
		t.Error(after)
	}
}

func TestStartersAreShownWhole(t *testing.T) {
	person(t)
	out, err := tell(t, "n\nn\nn\nn\nn\n", "skills", "starter")
	if err != nil {
		t.Fatal(err)
	}
	all, err := skills.Starters()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range all {
		for _, f := range s.Files {
			for line := range strings.Lines(textsafe.Reveal(string(f.Data))) {
				if !strings.Contains(out, "  | "+line) {
					t.Fatalf("%s: %q is not shown", f.Path, line)
				}
			}
		}
	}
}

func TestWhatIsSaidOfASkill(t *testing.T) {
	home, _ := person(t)
	write(t, "greet/SKILL.md", greet+"Look at $ARGUMENTS\n")
	out, err := tell(t, "y\n", "skills", "add", "greet")
	if err != nil {
		t.Fatal(err)
	}
	want(t, out, "Note: Only Claude Code fills in $ARGUMENTS")
	// A link that was lost comes back.
	if err := os.Remove(filepath.Join(home, ".claude/skills/greet")); err != nil {
		t.Fatal(err)
	}
	if out, _ = tell(t, "", "skills"); !strings.Contains(out, "greet  ("+everyone("claude")+")") {
		t.Error(out)
	}
	if out, err = tell(t, "y\n", "skills", "add", "greet"); err != nil || !strings.Contains(out, "Done.") {
		t.Error(out, err)
	}
	// Others put skills there too, with names and texts of their choice.
	write(t, filepath.Join(skills.Pool(), "greet/more.md"), "x")
	write(t, filepath.Join(skills.Pool(), "od\x1b[2Jd/SKILL.md"), "---\nname: x\ndescription: \"a\\u001b[2Jb\"\n---\n")
	out, _ = tell(t, "", "skills")
	want(t, out, "so it was not checked", "skills add ~/.agents/skills/greet", "take it out with: borderline skills remove greet")
	if strings.Contains(out, "\x1b") {
		t.Errorf("%q", out)
	}
	out, _ = tell(t, "y\n", "skills", "add", "greet")
	want(t, out, "was changed after it was added", "takes the place of the one that is there", "What was there is now in ~/.local/share/borderline/removed-skills/greet-")
	if err := os.RemoveAll(filepath.Join(skills.Pool(), "greet")); err != nil {
		t.Fatal(err)
	}
	out, _ = tell(t, "", "skills")
	want(t, out, "greet  (nobody)\n  Its folder is gone", "skills remove greet")
	// Claude Code can be led somewhere else then too.
	mine := filepath.Join(skills.ClaudeDir(), "greet")
	if err := os.Remove(mine); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(mine, "SKILL.md"), greet+"Other.\n")
	out, _ = tell(t, "", "skills")
	want(t, out, "greet  (Claude Code)\n  Claude Code sees something else than the shared skill greet", "take it out with: borderline skills remove greet, and delete what is there")
	out, err = tell(t, "", "skills", "remove", "greet")
	want(t, out, "greet is not shared any more", "Claude Code still has one with this name, which Border-line did not put there: ~/.claude/skills/greet")
	if err != nil {
		t.Error(err)
	}
	out, _ = tell(t, "y\n", "skills", "add", "~/.claude/skills/greet")
	want(t, out, "Claude Code gets this one too, in place of what is in ~/.claude/skills/greet", "Done.")
}

func TestWhatIsSaidOfHermes(t *testing.T) {
	home, _ := person(t)
	mine := filepath.Join(home, ".hermes/skills/greet")
	write(t, filepath.Join(mine, "SKILL.md"), "mine")
	write(t, "greet/SKILL.md", greet)
	out, err := tell(t, "y\n", "skills", "add", "greet")
	want(t, out, "Hermes does not get it, because it has another one of its own in ~/.hermes/skills/greet.", "Done. New sessions of every agent but Hermes see it.")
	if out, _ = tell(t, "", "skills"); err != nil || !strings.Contains(out, "greet  (Claude Code, Codex, Antigravity)") {
		t.Error(out, err)
	}
	if out, err = tell(t, "", "skills", "add", "greet"); err != nil || !strings.Contains(out, "shared already") {
		t.Error(out, err)
	}
	if err := os.RemoveAll(mine); err != nil {
		t.Fatal(err)
	}
	out, err = tell(t, "y\n", "skills", "add", "greet")
	want(t, out, "Hermes gets a link to it in ~/.hermes/skills.", "Hermes changes skills by itself", "Done. New sessions of every agent see it.")
	if err != nil {
		t.Error(err)
	}
	if out, _ = tell(t, "", "skills"); !strings.Contains(out, "greet  (Claude Code, Codex, Antigravity, Hermes)") {
		t.Error(out)
	}
	// Both ways out that it names.
	for _, from := range []string{"~/.hermes/skills/greet", "~/.agents/skills/greet"} {
		if err := os.Remove(mine); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(mine, "SKILL.md"), greet+"Other.\n")
		out, _ = tell(t, "", "skills")
		want(t, out, "Hermes sees something else than the shared skill greet", "in ~/.hermes/skills/greet.", "skills add ~/.hermes/skills/greet", "skills add ~/.agents/skills/greet")
		out, err = tell(t, "y\n", "skills", "add", from)
		want(t, out, "Hermes gets this one too, in place of what is in ~/.hermes/skills/greet, which is kept.", "Done.")
		if err != nil || changes(t) != 0 {
			t.Error(err)
		}
	}
	// With everything wrong at once, each is named.
	write(t, filepath.Join(skills.Pool(), "greet/SKILL.md"), greet+"Third.\n")
	for _, at := range []string{mine, filepath.Join(skills.ClaudeDir(), "greet")} {
		if err := os.Remove(at); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(at, "SKILL.md"), greet+"More.\n")
	}
	out, _ = tell(t, "", "skills")
	want(t, out, "was changed after you added it", "Claude Code sees something else again", "Hermes has something else in place of its link, in ~/.hermes/skills/greet.")
	out, err = tell(t, "", "skills", "remove", "greet")
	want(t, out, "Claude Code still has one", "Hermes still has one with this name: ~/.hermes/skills/greet")
	if err != nil {
		t.Error(err)
	}
}

func TestNotDone(t *testing.T) {
	home, _ := person(t)
	write(t, "greet/SKILL.md", greet)
	if err := os.WriteFile(filepath.Join(home, ".claude"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := tell(t, "y\n", "skills", "add", "greet"); err == nil || strings.Contains(out, "Done.") {
		t.Errorf("Claude Code has no link, but: %s", out)
	}
}

// What the person agreed to can be out of date when they answer.
func TestChangedWhileAsked(t *testing.T) {
	home, _ := person(t, "agy")
	do := func(args ...string) {
		if out, err := tell(t, "y\ny\n", args...); err != nil {
			t.Error(out, err)
		}
	}
	var out bytes.Buffer
	cfg := config.Default(agents.Rules())

	write(t, "greet/SKILL.md", greet)
	do("skills", "add", "greet")
	if err := os.Remove(filepath.Join(skills.ClaudeDir(), "greet")); err != nil {
		t.Fatal(err)
	}
	if err := skill([]string{"add", "greet"}, &meanwhile{do: func() { do("skills", "remove", "greet") }}, &out); err == nil || !strings.Contains(err.Error(), "changed meanwhile") {
		t.Errorf("only the link was shown as missing, and now the skill is: %v %s", err, &out)
	}

	add := []string{"add", "files", "--", "mine"}
	if err := server(cfg, add, &meanwhile{do: func() { do("mcp", "add", "files", "--", "theirs"); do("mcp", "add", "more", "--", "x") }}, &out); err == nil {
		t.Errorf("written over: %s", &out)
	}
	add[1] = "other"
	if err := server(cfg, add, &meanwhile{do: func() { do("mcp", "remove", "more") }}, &out); err != nil {
		t.Error(err)
	}
	if l, _ := mcp.Load(); len(l) != 2 || l["files"].Command != "theirs" {
		t.Errorf("a change by somebody else is lost: %+v", l)
	}

	do("mcp", "add", "docs", "--everywhere", "https://example.com/one")
	agy := filepath.Join(home, ".gemini/config/mcp_config.json")
	before, err := os.ReadFile(agy)
	if err != nil || !strings.Contains(string(before), "example.com/one") {
		t.Fatal(string(before), err)
	}
	do("mcp", "off", "files", "--everywhere")
	if _, err := tell(t, "n\n", "mcp", "remove", "docs"); err != nil {
		t.Fatal(err)
	}
	if err := server(cfg, []string{"update"}, &meanwhile{do: func() { do("mcp", "add", "new", "--everywhere", "https://example.com/two") }}, &out); err == nil {
		t.Errorf("Antigravity's file was changed to an old list: %s", &out)
	}
	if after, _ := os.ReadFile(agy); !strings.Contains(string(after), "example.com/two") {
		t.Errorf("Antigravity lost a new server:\n%s", after)
	}
}

// pager reads the file that Border-line names, and then says no, or yes after
// something happened to it.
type pager struct {
	t         *testing.T
	out       *bytes.Buffer
	text      string
	meanwhile func(name string) error
}

func (r *pager) Read(p []byte) (int, error) {
	_, name, ok := strings.Cut(r.out.String(), "read it in ")
	name, _, _ = strings.Cut(name, "\n")
	name = config.Expand(name)
	b, err := os.ReadFile(name)
	if !ok || err != nil {
		r.t.Errorf("no file to read: %v\n%s", err, r.out)
	}
	if fi, err := os.Stat(name); err == nil && fi.Mode().Perm() != 0o600 {
		r.t.Errorf("others can read it: %v", fi.Mode())
	}
	r.text = string(b)
	if r.meanwhile == nil {
		return copy(p, "n\n"), nil
	}
	if err := r.meanwhile(name); err != nil {
		r.t.Error(err)
	}
	return copy(p, "y\n"), nil
}

func TestServersPerProject(t *testing.T) {
	home, project := person(t, "claude", "codex", "agy")
	theirs := `{"mcpServers":{"mine":{"command":"m"}}}`
	agy := filepath.Join(home, ".gemini/config/mcp_config.json")
	if err := config.WriteFile(agy, []byte(theirs), 0o600); err != nil {
		t.Fatal(err)
	}
	now := func() string {
		b, _ := os.ReadFile(agy)
		return string(b)
	}
	for _, args := range [][]string{
		{"mcp", "add"}, {"mcp", "add", "x"}, {"mcp", "add", "x", "--"}, {"mcp", "add", "x", "y", "--", "z"}, {"mcp", "add", "x", "--odd", "1", "--", "z"},
		{"mcp", "on", "x"}, {"mcp", "remove"}, {"mcp", "nonsense", "x"}, {"mcp", "add", "x", "--pass", "OPENAI_API_KEY", "--", "z"}, {"mcp", "add", "x", "--bearer", "OPENAI_API_KEY", "https://x"},
		{"mcp", "add", "x", "--env", "MY_TOKEN=1", "--", "z"}, {"mcp", "add", "taken", "--", "z"}, {"mcp", "add", "x", "--", "z", "--api-key", "1"}, {"mcp", "login", "x"}, {"mcp", "update", "x"},
	} {
		if out, err := tell(t, "y\ny\n", args...); err == nil {
			t.Errorf("%q was taken: %s", args, out)
		}
	}
	if out, err := tell(t, "n\n", "mcp", "add", "files", "--", "npx", "-y", "files-server", "--help", "a b"); err != nil ||
		!strings.Contains(out, "runs npx -y files-server --help 'a b'") || !strings.Contains(out, "Name an exact one") || !strings.Contains(out, "Not changed") {
		t.Fatal(out, err)
	}
	if l, _ := mcp.Load(); len(l) != 0 {
		t.Fatal("added without a yes")
	}
	if out, err := tell(t, "y\n", "mcp", "add", "files", "--env", "ROOT=/x", "--pass", "GH", "--", "files-server"); err != nil || !strings.Contains(out, "on in ~/project") {
		t.Fatal(out, err)
	}
	if now() != theirs {
		t.Error("Antigravity got a server of one project")
	}
	l, err := mcp.Load()
	if err != nil || !l["files"].In(project) || l["files"].In(home) || l["files"].Env["ROOT"] != "/x" || l["files"].Pass[0] != "GH" {
		t.Fatalf("%+v %v", l, err)
	}
	if out, err := tell(t, "", "mcp", "off", "files"); err != nil || !strings.Contains(out, "files: off") {
		t.Error(out, err)
	}
	if out, err := tell(t, "", "mcp", "on", "files"); err != nil || !strings.Contains(out, "on in ~/project") {
		t.Error(out, err)
	}
	t.Chdir(home)
	if _, err := tell(t, "", "mcp", "on", "files"); err == nil {
		t.Error("on in the whole home folder")
	}
	if out, _ := tell(t, "", "mcp"); !strings.Contains(out, "off here, on in ~/project") {
		t.Error(out)
	}
	t.Chdir(project)

	// Everywhere means Antigravity too, after a yes of its own.
	if out, err := tell(t, "y\nn\n", "mcp", "add", "docs", "--everywhere", "https://example.com/mcp"); err != nil || !strings.Contains(out, "This adds to ~/.gemini") || now() != theirs {
		t.Fatal(out, err)
	}
	if out, _ := tell(t, "", "mcp"); !strings.Contains(out, "Antigravity's settings differ from this list") {
		t.Error(out)
	}
	if out, err := tell(t, "y\n", "mcp", "update"); err != nil || !strings.Contains(now(), `"serverUrl": "https://example.com/mcp"`) {
		t.Fatal(out, err)
	}
	if out, _ := tell(t, "", "mcp"); strings.Contains(out, "differ") {
		t.Error(out)
	}
	if out, err := tell(t, "", "mcp", "update"); err != nil || !strings.Contains(out, "nothing to change") {
		t.Error(out, err)
	}
	if _, err := tell(t, "", "mcp", "off", "docs"); err == nil {
		t.Error("off here, while it is on everywhere")
	}
	if out, err := tell(t, "", "mcp", "login", "docs"); err != nil || !strings.Contains(out, "Claude Code: in a tile with its own CLI") || !strings.Contains(out, "Antigravity: in a tile") {
		t.Error(out, err)
	}
	if _, err := tell(t, "", "mcp", "login", "files"); err == nil {
		t.Error("a sign-in for a program")
	}
	// What stays in Antigravity's file after a no is not forgotten, also when
	// the list is empty.
	for _, name := range []string{"files", "docs"} {
		if out, err := tell(t, "n\n", "mcp", "remove", name); err != nil {
			t.Error(out, err)
		}
	}
	if now() == theirs {
		t.Error("taken out without a yes")
	}
	if out, _ := tell(t, "", "mcp"); !strings.Contains(out, "No MCP servers are shared") || !strings.Contains(out, "Antigravity's settings differ from this list") {
		t.Error(out)
	}
	if out, err := tell(t, "y\n", "mcp", "update"); err != nil || !strings.Contains(out, "This takes out of ~/.gemini") || now() != theirs {
		t.Error(out, err, now())
	}
	ran, _ := os.ReadFile(filepath.Join(home, "ran"))
	if strings.Contains(string(ran), "agy") {
		t.Errorf("Antigravity was started:\n%s", ran)
	}
	if !strings.Contains(string(ran), "mcp login docs") {
		t.Errorf("no sign-in:\n%s", ran)
	}
}

func TestNoAntigravityNoSettings(t *testing.T) {
	home, _ := person(t)
	out, err := tell(t, "y\n", "mcp", "add", "docs", "--everywhere", "https://example.com/mcp")
	if err != nil || !strings.Contains(out, "Antigravity is not installed") {
		t.Error(out, err)
	}
	if out, _ = tell(t, "", "mcp"); !strings.Contains(out, "Antigravity is not installed") || strings.Contains(out, "differ") {
		t.Error(out)
	}
	if _, err := os.Stat(filepath.Join(home, ".gemini")); err == nil {
		t.Error("a folder for a tool that is not there")
	}
}

func TestServersAreShownWhole(t *testing.T) {
	_, project := person(t)
	args := []string{"mcp", "add", "files", "--env", "ROOT=./data", "--env", "A=b c", "--pass", "GH", "--", "files-server", "a b"}
	whole := []string{"runs files-server 'a b'", "with ROOT=" + project + "/data", "with A=b c", "gets the value of GH"}
	out, err := tell(t, "y\n", args...)
	want(t, out, append(whole, "outside any sandbox")...)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := tell(t, "y\n", args...); err == nil || strings.Contains(out, "?") {
		t.Errorf("added twice: %s", out)
	}
	out, _ = tell(t, "", "mcp")
	want(t, out, whole...)
	out, _ = tell(t, "n\n", "mcp", "add", "docs", "--bearer", "DOCS", "https://example.com")
	want(t, out, "at https://example.com", "gets the value of DOCS as its key", "Whoever runs this address sees what the agents send to it")
	// With use_api_keys a server may get one of those too.
	cfg := config.Default(agents.Rules())
	cfg.UseAPIKeys = true
	if err := server(cfg, []string{"add", "x", "--pass", "OPENAI_API_KEY", "--", "z"}, strings.NewReader("n\n"), io.Discard); err != nil {
		t.Error(err)
	}
}

// A server that is off must not go on running somewhere.
func TestOff(t *testing.T) {
	home, one := person(t, "agy")
	agy := filepath.Join(home, ".gemini/config/mcp_config.json")
	do := func(answers string, args ...string) string {
		t.Helper()
		out, err := tell(t, answers, append([]string{"mcp"}, args...)...)
		if err != nil {
			t.Fatal(out, err)
		}
		return out
	}
	deep := filepath.Join(one, "deep/er")
	two := filepath.Join(home, "two")
	for _, d := range []string{deep, two} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(deep)
	want(t, do("y\n", "add", "docs", "https://example.com"), "on in ~/project\n")
	if l, _ := mcp.Load(); !l["docs"].In(one) {
		t.Errorf("%+v", l)
	}
	want(t, do("", "off", "docs"), "docs: off\n")
	do("", "on", "docs")
	t.Chdir(two)
	do("", "on", "docs")
	do("y\n", "on", "docs", "--everywhere")
	want(t, do("y\n", "off", "docs", "--everywhere"), "docs: off\n", "This takes out of ~/.gemini")
	if l, _ := mcp.Load(); l["docs"].Everywhere || l["docs"].In(one) || l["docs"].In(two) {
		t.Errorf("still on: %+v", l)
	}
	if b, _ := os.ReadFile(agy); strings.Contains(string(b), "docs") {
		t.Errorf("Antigravity still has it: %s", b)
	}
	// Also once Antigravity itself is gone: it could come back.
	do("y\n", "on", "docs", "--everywhere")
	if err := os.Remove(filepath.Join(home, "bin/agy")); err != nil {
		t.Fatal(err)
	}
	do("y\n", "add", "other", "--everywhere", "https://example.com/other")
	want(t, do("y\n", "remove", "docs"), "This takes out of ~/.gemini")
	if b, _ := os.ReadFile(agy); strings.Contains(string(b), "docs") {
		t.Errorf("Antigravity still has it: %s", b)
	}
	do("y\n", "remove", "other")
	t.Chdir("/")
	do("y\n", "add", "docs", "--everywhere", "https://example.com")
	do("", "off", "docs", "--everywhere")
	if out, err := tell(t, "", "mcp", "on", "docs"); err == nil {
		t.Errorf("on in every folder there is: %s", out)
	}
}

func TestAntigravitysFile(t *testing.T) {
	home, _ := person(t, "agy")
	agy := filepath.Join(home, ".gemini/config/mcp_config.json")
	write(t, agy, "{}")
	out, err := tell(t, "y\ny\n", "mcp", "add", "docs", "--everywhere", "https://example.com/one")
	want(t, out, `"serverUrl": "https://example.com/one"`, "The file as it was: ~/.gemini/config/mcp_config.json.borderline-backup-")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tell(t, "n\n", "mcp", "remove", "docs"); err != nil {
		t.Fatal(err)
	}
	out, _ = tell(t, "y\nn\n", "mcp", "add", "docs", "--everywhere", "https://example.com/two")
	want(t, out, "This takes out of ~/.gemini", "https://example.com/one", "This adds to ~/.gemini", `"serverUrl": "https://example.com/two"`)
	out, _ = tell(t, "y\nn\n", "mcp", "add", "keyed", "--everywhere", "--bearer", "K", "https://example.com/three")
	want(t, out, "Antigravity does not get keyed")
	write(t, agy, "// mine\n{}")
	if _, err := tell(t, "", "mcp", "remove", "keyed"); err == nil || !strings.Contains(err.Error(), "is not plain JSON") {
		t.Error(err)
	}
	out, _ = tell(t, "", "mcp")
	want(t, out, "is not plain JSON, so I leave it alone")
}

// The same name twice would mix both. Each tool is asked by itself.
func TestTheirOwnServers(t *testing.T) {
	for _, one := range []string{"claude", "codex"} {
		person(t, one)
		if out, err := tell(t, "y\n", "mcp", "add", "taken", "--", "z"); err == nil || !strings.Contains(err.Error(), "already has a server taken") {
			t.Errorf("%s has one, but: %s %v", one, out, err)
		}
	}
	home, _ := person(t, "claude")
	write(t, filepath.Join(home, "bin/claude"), "#!/bin/sh\nexec /bin/sleep 60\n")
	patience = 10 * time.Millisecond
	defer func() { patience = 30 * time.Second }()
	if out, err := tell(t, "y\n", "mcp", "add", "x", "--", "z"); err == nil || !strings.Contains(err.Error(), "did not say") {
		t.Errorf("no answer is taken for a no: %s %v", out, err)
	}
	write(t, filepath.Join(home, "bin/claude"), "#!/bin/sh\nkill -9 $$\n")
	patience = 30 * time.Second
	if out, err := tell(t, "y\n", "mcp", "add", "x", "--", "z"); err == nil || !strings.Contains(err.Error(), "could not say") {
		t.Errorf("a crash is taken for a no: %s %v", out, err)
	}
}

// A server runs in a folder of its own, so its command has to say where things
// are. And the person has to know when an agent can change what it runs.
func TestPlacesAreWrittenOut(t *testing.T) {
	home, project := person(t)
	write(t, "tools/server.js", "x")
	write(t, "server.js", "x")
	write(t, "a-package", "x")
	write(t, ".venv/bin/mine", "x")
	if err := os.Chmod(".venv/bin/mine", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(home, filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", os.Getenv("PATH")+":"+filepath.Join(project, ".venv/bin"))
	places := strings.NewReplacer("PROJECT", project, "HOME", home)
	add := func(args ...string) string {
		t.Helper()
		for i := range args {
			args[i] = places.Replace(args[i])
		}
		out, err := tell(t, "n\n", append([]string{"mcp", "add", "x"}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for text, args := range map[string][]string{
		"runs node PROJECT/tools/server.js --root=PROJECT .git":   {"--", "node", "./tools/server.js", "--root=.", ".git"},
		"runs node PROJECT/server.js --config=PROJECT/server.js":  {"--", "node", "server.js", "--config=server.js"},
		"runs node x --require=PROJECT/server.js":                 {"--", "node", "x", "--require=./server.js"},
		"runs PROJECT/tools/server.js HOME":                       {"--", "tools/server.js", ".."},
		"runs npx -y tools/other@1 a=./b owner/repo":              {"--", "npx", "-y", "tools/other@1", "a=./b", "owner/repo"},
		"runs uvx --python 3.12 a-package PROJECT/server.js":      {"--", "uvx", "--python", "3.12", "a-package", "server.js"},
		"runs npx --package=PROJECT/tools a-package":              {"--", "npx", "--package=./tools", "a-package"},
		"runs docker run -v PROJECT/tools:/x -i a/b server.js":    {"--", "docker", "run", "-v", "./tools:/x", "-i", "a/b", "server.js"},
		"runs node HOME/link/project/server.js":                   {"--", "node", "HOME/link/project/server.js"},
		"runs node /PROJECT/server.js":                            {"--", "node", "/PROJECT/server.js"},
		"runs node -rPROJECT/server.js x":                         {"--", "node", "-rPROJECT/server.js", "x"},
		"runs sh -c 'cd PROJECT && node server.js'":               {"--", "sh", "-c", "cd PROJECT && node server.js"},
		"runs sh -c 'exec node \"~/project/server.js\"'":          {"--", "sh", "-c", `exec node "~/project/server.js"`},
		"runs node x\n  with NODE_OPTIONS=--require=PROJECT/a.js": {"--env", "NODE_OPTIONS=--require=./a.js", "--", "node", "x"},
		"runs node x\n  with PATH=/usr/bin:PROJECT/.venv/bin":     {"--env", "PATH=/usr/bin:PROJECT/.venv/bin", "--", "node", "x"},
		"runs mine --help": {"--", "mine", "--help"},
		"runs node HOME/other/server.js --data=HOME/project-2/data": {"--", "node", "HOME/other/server.js", "--data=HOME/project-2/data"},
	} {
		out := add(args...)
		want(t, out, places.Replace(text)+"\n")
		if inside := strings.Contains(out, "An agent can change what is in ~/"); inside != (strings.Contains(strings.ReplaceAll(text, "~/project", "PROJECT"), "PROJECT") || strings.Contains(text, "link/project") || strings.Contains(text, "mine")) {
			t.Errorf("a wrong note, or none:\n%s", out)
		}
	}
	for args, same := range map[string]bool{
		"npx -y pkg@1.2.3": true, "npx -y @scope/pkg@1.0.0-beta.1 --port=3000": true, "npx --package=pkg@1.2.3 cmd": true, "npx --package pkg@1.2.3 cmd": true,
		"npx -y -p pkg@1.2.3 cmd": true, "uvx -p 3.12 pkg==1.2.3": true,
		"npm exec pkg@1.2.3": true, "uvx --from pkg[cli]==1.2 cmd": true, "uvx --python 3.12 pkg==1.2.3": true, "uvx --directory src x==1.0": true,
		"uvx git+https://example.com/x@0123456789abcdef0123456789abcdef01234567": true, "node x": true, "npm start": true, "npx ./tools": true,
		"docker run --user 1000 -w /app --env-file ./x --pull always img@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef": true,
		"uvx --index-url https://example.com/simple pkg==1.2.3":                                                                                   true, "npx --registry https://example.com/ pkg@1.2.3": true,
		"docker run -i --rm -e X img@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef": true,

		"npx -p pkg cmd@1.2.3": false, "npx -y pkg --port=3000": false, "npx -y @scope/pkg": false, "npx pkg@latest": false, "npx pkg@1": false, "npx pkg@1.2": false, "npx pkg@1.2.x": false,
		"uvx pkg me@1.2.3": false, "uvx --with dep==1.2.3 pkg": false, "npm exec pkg": false, "pnpm dlx pkg": false, "yarn dlx pkg": false, "bun x pkg": false,
		"uv tool run pkg": false, "pipx run pkg": false, "docker run -i --rm -e X img": false, "docker run img:1.2.3": false, "docker run -w /app img": false,
	} {
		if out := add(append([]string{"--"}, strings.Fields(args)...)...); strings.Contains(out, "Name an exact one") == same {
			t.Errorf("%s:\n%s", args, out)
		}
	}
}

// What is found in the words of a command. A place counts for who can change
// it, or a link on the way there, also when nothing is there yet.
func TestInside(t *testing.T) {
	home, project := person(t)
	for _, name := range []string{"other", "my app", "a,b (1)", ".nvm"} {
		write(t, filepath.Join(home, name, ".git/HEAD"), "x")
		write(t, filepath.Join(home, name, "s.js"), "x")
	}
	write(t, filepath.Join(home, "other notes/s.js"), "x")
	write(t, filepath.Join(home, "other/tools/s.js"), "x")
	for at, to := range map[string]string{
		"other/python": "/bin/sh", "tools": "other/tools", "first": "second", "second": "other/python",
		"other/out": "../plain", "round": "round", "work": project,
	} {
		if err := os.Symlink(to, filepath.Join(home, at)); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(home, "plain/s.js"), "x")
	for text, want := range map[string]string{
		// All of it is a name.
		"~/other/s.js":       "~/other/s.js",
		"~/other":            "~/other",
		"~/my app/new/s.js":  "~/my app/new/s.js",
		"~/a,b (1)/new.js":   "~/a,b (1)/new.js",
		"~/other notes/s.js": "",
		"~/plain/s.js":       "",
		"/bin/sh":            "",
		"~/other/../plain":   "",
		// Links.
		"~/other/python":   "~/other/python",
		"~/first":          "~/first",
		"~/tools/new.js":   "~/tools/new.js",
		"~/other/out/s.js": "~/other/out/s.js",
		"~/round":          "",
		"~/work/new.js":    "~/work/new.js",
		"~/.nvm/s.js":      "",
		// For a shell.
		"cd ~/other&&node s.js":                 "~/other",
		"cd ~/other|cat":                        "~/other",
		"(cd $HOME/other; node s.js)":           "~/other",
		`node "$HOME/my app/s.js" >/dev/null`:   "~/my app/s.js",
		`cd "$HOME"/other && node s.js`:         "~/other",
		`cd ~/my\ app && node s.js`:             "~/my app",
		`bash -c "cd \"$HOME/other\" && ls"`:    "~/other",
		"$HOMER/other":                          "",
		"~/other/run.sh --all":                  "~/other/run.sh",
		"node ~/plain/s.js ~/other/s.js ~/work": "~/other/s.js ~/work",
		// Options and lists.
		"--dir=~/other":                         "~/other",
		"--config=~/my app/s.js":                "~/my app/s.js",
		"type=bind,source=~/other,target=/work": "~/other",
		"~/plain:~/other/lib":                   "~/other/lib",
		"-I$HOME/other":                         "~/other",
		"file://$HOME/other/x":                  "~/other/x",
		`{"path": "$HOME/other/x"}`:             "~/other/x",
		"https://example.com/other/s.js":        "",
		"@other/s.js":                           "",
	} {
		text = strings.ReplaceAll(text, "~/", home+"/")
		var got []string
		for _, p := range inside([]string{text}, project) {
			got = append(got, config.Short(p))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %q, not %q", config.Short(text), got, want)
		}
	}
}

// An agent can work in another project than the one where a server is added.
func TestServersInOtherProjects(t *testing.T) {
	home, _ := person(t)
	write(t, filepath.Join(home, "my clone/.git/HEAD"), "x")
	write(t, filepath.Join(home, "my clone/server.js"), "x")
	const note = "An agent can change what is in ~/my clone"
	for _, args := range [][]string{
		{"node", home + "/my clone/server.js"},
		{"sh", "-c", "cd '" + home + "/my clone' && node server.js"},
		{"sh", "-c", "cd " + home + `/my\ clone && node server.js`},
	} {
		out, err := tell(t, "n\n", append([]string{"mcp", "add", "x", "--"}, args...)...)
		if want(t, out, note); err != nil {
			t.Error(err)
		}
	}
	// A command by its name. nvm and others keep theirs in a clone.
	for _, name := range []string{".nvm/bin/npx", "my clone/server"} {
		at := filepath.Join(home, name)
		write(t, at, "#!/bin/sh\n")
		if err := os.Chmod(at, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", filepath.Dir(at)+":"+os.Getenv("PATH"))
	}
	write(t, filepath.Join(home, ".nvm/.git/HEAD"), "x")
	if out, err := tell(t, "n\n", "mcp", "add", "x", "--", "npx", "-y", "a@1.2.3"); err != nil || strings.Contains(out, "An agent can change") {
		t.Error(out, err)
	}
	if out, err := tell(t, "n\n", "mcp", "add", "x", "--", "server"); err != nil || !strings.Contains(out, note+"/server") {
		t.Error(out, err)
	}
	// A folder without git is only a project for who works in it.
	write(t, filepath.Join(home, "plain/server.js"), "x")
	out, err := tell(t, "y\n", "mcp", "add", "x", "--", "node", home+"/plain/server.js")
	if err != nil || strings.Contains(out, "An agent can change") {
		t.Error(out, err)
	}
	t.Chdir(filepath.Join(home, "plain"))
	out, err = tell(t, "", "mcp", "on", "x")
	if want(t, out, "x: on in ~/plain", "An agent can change what is in ~/plain/server.js"); err != nil {
		t.Error(err)
	}
	// Some keep their home folder in git, which makes it no project.
	write(t, filepath.Join(home, ".git/HEAD"), "x")
	t.Chdir(filepath.Join(home, "project"))
	if out, err = tell(t, "n\n", "mcp", "add", "y", "--", "node", home+"/plain/server.js"); err != nil || strings.Contains(out, "An agent can change") {
		t.Error(out, err)
	}
}

func TestSignInOnlyWhereItHelps(t *testing.T) {
	home, _ := person(t, "claude", "codex", "agy")
	for _, args := range [][]string{{"docs", "https://example.com/mcp"}, {"keyed", "--bearer", "DOCS", "https://example.com/mcp"}} {
		if out, err := tell(t, "y\n", append([]string{"mcp", "add"}, args...)...); err != nil {
			t.Fatal(out, err)
		}
	}
	if out, err := tell(t, "", "mcp", "login", "docs"); err != nil || !strings.Contains(out, "Antigravity does not get it") {
		t.Error(out, err)
	}
	if _, err := tell(t, "", "mcp", "login", "keyed"); err == nil || !strings.Contains(err.Error(), "takes its key from DOCS") {
		t.Error(err)
	}
	if err := os.Remove(filepath.Join(home, "bin/claude")); err != nil {
		t.Fatal(err)
	}
	if out, err := tell(t, "", "mcp", "login", "docs"); err != nil || !strings.Contains(out, "Claude Code is not installed") {
		t.Error(out, err)
	}
	write(t, filepath.Join(home, "bin/codex"), "#!/bin/sh\nexit 1\n")
	if out, err := tell(t, "", "mcp", "login", "docs"); err == nil || !strings.Contains(err.Error(), "did not finish") {
		t.Error(out, err)
	}
}

// Another project can have a server of its own with this name.
func TestOnBesideTheirOwn(t *testing.T) {
	home, _ := person(t, "codex")
	if out, err := tell(t, "y\n", "mcp", "add", "docs", "https://example.com/mcp"); err != nil {
		t.Fatal(out, err)
	}
	other := filepath.Join(home, "other")
	write(t, filepath.Join(other, ".git/HEAD"), "ref: refs/heads/main\n")
	t.Chdir(other)
	write(t, filepath.Join(home, "bin/codex"), "#!/bin/sh\n[ \"$PWD $1 $2 $3\" = \"$HOME/other mcp get docs\" ]\n")
	for _, more := range [][]string{nil, {"--everywhere"}} {
		if out, err := tell(t, "", append([]string{"mcp", "on", "docs"}, more...)...); err == nil || !strings.Contains(err.Error(), "already has a server docs") {
			t.Errorf("%s %v", out, err)
		}
	}
	if l, err := mcp.Load(); err != nil || l["docs"].In(other) {
		t.Errorf("it is on: %+v %v", l, err)
	}
	if out, err := tell(t, "", "mcp", "off", "docs"); err != nil {
		t.Error("off needs no such question:", out, err)
	}
}

func TestProjectThatCantBeSaved(t *testing.T) {
	home, _ := person(t)
	if out, err := tell(t, "y\n", "mcp", "add", "docs", "https://example.com/mcp"); err != nil {
		t.Fatal(out, err)
	}
	odd := filepath.Join(home, "caf\xe9")
	write(t, filepath.Join(odd, ".git/HEAD"), "ref: refs/heads/main\n")
	t.Chdir(odd)
	for _, args := range [][]string{{"mcp", "add", "x", "--", "z"}, {"mcp", "on", "docs"}} {
		if out, err := tell(t, "y\n", args...); err == nil || !strings.Contains(err.Error(), `caf\xe9" can't be saved`) {
			t.Errorf("%q: %s %v", args, out, err)
		}
	}
	if out, err := tell(t, "", "mcp", "on", "docs", "--everywhere"); err != nil {
		t.Error(out, err)
	}
}

func TestWhatClaudeHadBefore(t *testing.T) {
	home, _ := person(t)
	own := filepath.Join(home, ".claude/skills/greet")
	write(t, filepath.Join(own, "SKILL.md"), greet)
	if out, err := tell(t, "y\n", "skills", "add", own); err != nil {
		t.Fatal(out, err)
	}
	at := skills.Before("greet")
	if out, err := tell(t, "", "skills", "remove", "greet"); err != nil || at == "" || !strings.Contains(out, "What Claude Code had under this name before is in "+config.Short(at)+"\n") {
		t.Errorf("%q: %s %v", at, out, err)
	}
}

// At the start of a window.
func TestNewSkillsAreNamed(t *testing.T) {
	home, _ := person(t)
	changes(t)
	write(t, filepath.Join(home, ".agents/skills/x\x1b[2J/SKILL.md"), greet)
	list, _, err := skills.Changed()
	if err != nil || len(list) != 1 {
		t.Fatalf("%+v %v", list, err)
	}
	if text := changed(list[0]); strings.Contains(text, "\x1b") {
		t.Errorf("%q", text)
	} else {
		want(t, text, "a new skill x", "~/.agents/skills", "Border-line did not add")
	}
}

// Only a yes to a new skill counts, and not that the window has asked.
func TestANewSkillNeedsAYes(t *testing.T) {
	const box, skill = "Start the agents anyway?", "a new skill planted"
	w := newWorld(t).project()
	s := w.open(200, 50)
	s.wait("ready")
	s.quit()
	started := w.sent("claude.args")
	w.put(filepath.Join(w.home, ".agents/skills/planted/SKILL.md"), greet)
	other := filepath.Join(w.home, "other")
	w.put(filepath.Join(other, "a"), "a")
	// It is closed at the question before that one.
	s = w.run(200, 50, "claude", other)
	s.wait("Do you trust this folder?")
	s.Press("esc")
	s.ended()
	for _, no := range []string{"enter", "esc"} {
		s = w.run(200, 50, "claude")
		s.wait(box, skill)
		s.Press(no)
		s.ended()
	}
	if w.sent("claude.args") != started {
		t.Error("Claude Code was started after a no")
	}
	s = w.run(200, 50, "claude")
	s.wait(box, skill)
	s.Press("2", "enter")
	s.startTools("1")
	s.wait("ready")
	s.quit()
	s = w.run(200, 50, "claude")
	s.startTools("1")
	s.wait("ready")
	if strings.Contains(s.Text(), skill) {
		t.Error("asked again after a yes")
	}
	s.quit()
}
