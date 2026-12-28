package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/blightedodyssey/hack.s/internal/config"
)

// What Pi, Hermes and OpenCode are given. Whether they keep to it is in the
// tests with the real programs.

var (
	program = Server{Name: "notes", Command: "npx", Args: []string{"-y", "x@1.2.3", `a "b" #c: <d>`}, Env: map[string]string{"COLOR": "no: &x"}, Pass: []string{"NOTES_KEY"}, Everywhere: true}
	remote  = Server{Name: "on", URL: "https://example.com/mcp?x=1&y=2", Bearer: "DOCS_KEY", Everywhere: true}
)

func parse(t *testing.T, s string) (v map[string]any) {
	t.Helper()
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("%v in %s", err, s)
	}
	return v
}

func TestOpenCode(t *testing.T) {
	h := home(t)
	if vars, err := OpenCode(nil, h, nil); vars != nil || err != nil {
		t.Error(vars, err)
	}
	vars, err := OpenCode([]Server{program, remote}, h, []string{"NOTES_KEY=very-secret"})
	if err != nil || !slices.Equal(vars[1:], []string{"OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_CONFIG_PROJECT_DISABLE=1"}) || strings.Contains(vars[0], "very-secret") {
		t.Fatal(vars, err)
	}
	all := parse(t, strings.TrimPrefix(vars[0], "OPENCODE_CONFIG_CONTENT="))
	want := parse(t, `{
		"notes": {"type": "local", "command": ["npx", "-y", "x@1.2.3", "a \"b\" #c: <d>"], "cwd": `+text(Folder())+`, "environment": {"COLOR": "no: &x", "NOTES_KEY": "{env:NOTES_KEY}"}},
		"on": {"type": "remote", "url": "https://example.com/mcp?x=1&y=2", "headers": {"Authorization": "Bearer {env:DOCS_KEY}"}}}`)
	if got := all["mcp"].(map[string]any)["servers"]; !reflect.DeepEqual(got, any(want)) {
		t.Errorf("%v", got)
	}
	// Every way to use a server asks, whichever agent does it, and nothing
	// allows anything.
	rules := all["permissions"].([]any)
	for _, r := range rules {
		if r.(map[string]any)["effect"] != "ask" {
			t.Error(r)
		}
	}
	for _, name := range []string{"notes", "on"} {
		for _, r := range [][2]string{{name + "_*", "*"}, {"opencode_*", name}, {"opencode_*", name + ":*"}, {"skill", name + ":*"}} {
			if !slices.ContainsFunc(rules, func(v any) bool { m := v.(map[string]any); return m["action"] == r[0] && m["resource"] == r[1] }) {
				t.Errorf("no rule for %v", r)
			}
		}
	}
	agents := all["agents"].(map[string]any)
	for _, name := range []string{"build", "plan", "general", "explore"} {
		if a, _ := agents[name].(map[string]any); !reflect.DeepEqual(a["permissions"], all["permissions"]) {
			t.Errorf("%s has other rules", name)
		}
	}
	if len(agents) != 4 || all["instructions"] != nil || all["skills"] != nil {
		t.Errorf("%v", all)
	}
}

func TestOpenCodeKeepsWhatTheProjectSays(t *testing.T) {
	p := filepath.Join(home(t), "project")
	for _, at := range []string{".git/HEAD", "AGENTS.md", "CLAUDE.md", ".agents/skills/x/SKILL.md", "sub/CLAUDE.md", "sub/.claude/skills/y/SKILL.md", "sub/deep/x"} {
		at = filepath.Join(p, at)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(p), "AGENTS.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	texts, folders := ofProject(filepath.Join(p, "sub/deep"))
	if want := []string{p + "/sub/CLAUDE.md", p + "/AGENTS.md"}; !slices.Equal(texts, want) {
		t.Errorf("%v", texts)
	}
	if want := []string{p + "/sub/.claude/skills", p + "/.agents/skills"}; !slices.Equal(folders, want) {
		t.Errorf("%v", folders)
	}
	vars, err := OpenCode([]Server{program}, p, nil)
	if err != nil || !strings.Contains(vars[0], `"instructions":["`+p+`/AGENTS.md"]`) || !strings.Contains(vars[0], `"skills":["`+p+`/.agents/skills"]`) {
		t.Error(vars, err)
	}
}

// A project's settings can allow what the rules ask for, and forbid something
// that has to stay forbidden.
func TestOpenCodeAndAProjectsSettings(t *testing.T) {
	h := home(t)
	put := func(name string) string {
		at := filepath.Join(h, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		return at
	}
	put("project/.git/HEAD")
	put("project/sub/x")
	put("plain/sub/x")
	put(".opencode/bin/opencode") // some have the program there
	servers := func(dir string) error {
		_, err := OpenCode([]Server{program}, filepath.Join(h, dir), nil)
		return err
	}
	for _, dir := range []string{"project/sub", "plain/sub"} {
		if err := servers(dir); err != nil {
			t.Errorf("%s: %v", dir, err)
		}
		for _, name := range []string{"opencode.json", "opencode.jsonc", ".opencode/opencode.json", ".opencode/agents/x.md", ".opencode/plugins/x.js", "sub/.opencode/opencode.jsonc", "../opencode.json", "../.opencode/agents/x.md"} {
			at := put(filepath.Join(filepath.Dir(dir), name))
			if err := servers(dir); err == nil || !strings.Contains(err.Error(), "has settings for this folder") {
				t.Errorf("%s in %s: %v", name, dir, err)
			}
			if err := os.RemoveAll(at); err != nil {
				t.Fatal(err)
			}
			_ = os.Remove(filepath.Dir(at)) // if it is empty
		}
	}
}

// What one tool would fill in and the others not is refused.
func TestNothingIsFilledIn(t *testing.T) {
	h := home(t)
	if _, err := OpenCode([]Server{program}, h, []string{"OPENCODE_CONFIG_CONTENT={}"}); err == nil {
		t.Error("took the place of the person's own settings")
	}
	for _, s := range []Server{
		{Name: "a", Command: "x", Args: []string{"--at={file:~/notes}"}},
		{Name: "a", Command: "x", Env: map[string]string{"A": "{env:HOME}"}},
		{Name: "a", URL: "https://example.com/{env:HOME}"},
	} {
		if _, err := OpenCode([]Server{s}, h, nil); err == nil || !strings.Contains(err.Error(), "would fill in") {
			t.Errorf("%+v: %v", s, err)
		}
	}
	odd := filepath.Join(h, "{env:HOME}")
	if err := os.MkdirAll(odd, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(odd, "AGENTS.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenCode([]Server{program}, odd, nil); err == nil {
		t.Error("the name of a folder would be filled in")
	}
	for _, v := range []string{"!date", "$HOME", "a$HOME"} {
		if _, _, err := Pi([]Server{{Name: "a", Command: "x", Env: map[string]string{"A": v}}}); err == nil || !strings.Contains(err.Error(), "as it is") {
			t.Errorf("%s: %v", v, err)
		}
	}
}

func TestPi(t *testing.T) {
	home(t)
	if args, env, err := Pi(nil); args != nil || env != "" || err != nil {
		t.Error(args, env, err)
	}
	at := filepath.Join(config.DataDir(), "pi-shared-servers.js")
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte("// asks nothing"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, env, err := Pi([]Server{program, remote})
	if err != nil || !slices.Equal(args, []string{"--extension", at}) {
		t.Fatal(args, err)
	}
	if b, _ := os.ReadFile(at); string(b) != string(piExtension) {
		t.Error("the extension stayed as somebody had changed it")
	}
	want := parse(t, `{
		"notes": {"command": "npx", "args": ["-y", "x@1.2.3", "a \"b\" #c: <d>"], "cwd": `+text(Folder())+`, "env": {"COLOR": "no: &x", "NOTES_KEY": "${NOTES_KEY}"}},
		"on": {"url": "https://example.com/mcp?x=1&y=2", "headers": {"Authorization": "Bearer ${DOCS_KEY}"}}}`)
	if got := parse(t, strings.TrimPrefix(env, "BORDERLINE_PI_SERVERS=")); !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
}

// hermes brings servers into Hermes' settings as after a yes.
func hermes(t *testing.T, want ...Server) (notes []string) {
	t.Helper()
	e, notes, err := Hermes(want)
	if err != nil {
		t.Fatal(err)
	}
	if e != nil {
		if _, err := e.Apply(); err != nil {
			t.Fatal(err)
		}
	}
	return notes
}

func setHermes(t *testing.T, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(hermesSettings()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hermesSettings(), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func hermesText(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(hermesSettings())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestHermesEntries(t *testing.T) {
	home(t)
	if e, notes, err := Hermes(nil); e != nil || notes != nil || err != nil {
		t.Error(e, notes, err)
	}
	hermes(t, program, remote)
	var all map[string]map[string]any
	if err := yaml.Unmarshal([]byte(hermesText(t)), &all); err != nil {
		t.Fatal(err)
	}
	want := parse(t, `{
		"notes": {"command": "npx", "args": ["-y", "x@1.2.3", "a \"b\" #c: <d>"], "cwd": `+text(Folder())+`, "env": {"COLOR": "no: &x", "NOTES_KEY": "${NOTES_KEY}"},
			"trust": "untrusted", "tools": {"resources": false, "prompts": false}, "sampling": {"enabled": false}},
		"on": {"url": "https://example.com/mcp?x=1&y=2", "headers": {"Authorization": "Bearer ${DOCS_KEY}"},
			"trust": "untrusted", "tools": {"resources": false, "prompts": false}, "sampling": {"enabled": false}}}`)
	if got := parse(t, text(all["mcp_servers"])); len(all) != 1 || !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
	if fi, _ := os.Stat(hermesSettings()); fi.Mode().Perm() != 0o600 {
		t.Error("others can read it")
	}
	if fi, err := os.Stat(Folder()); err != nil || !fi.IsDir() {
		t.Error("the servers have no folder to run in")
	}
	if e, notes, err := Hermes([]Server{program, remote}); e != nil || notes != nil || err != nil {
		t.Error("it is right already:", e, notes, err)
	}
}

// The rest of the file stays letter by letter, whatever it looks like, and
// comes back when the servers go.
func TestHermesKeepsTheRest(t *testing.T) {
	const entry = "ENTRY\n"
	for name, c := range map[string]struct{ before, with, after string }{
		"empty":              {"", "mcp_servers:\n  " + entry, ""},
		"comments":           {"# mine\n", "# mine\nmcp_servers:\n  " + entry, "# mine\n"},
		"no line end":        {"a: 1", "a: 1\nmcp_servers:\n  " + entry, "a: 1\n"},
		"others before":      {"a: 1 # x\nb:\n- 2\n", "a: 1 # x\nb:\n- 2\nmcp_servers:\n  " + entry, "a: 1 # x\nb:\n- 2\n"},
		"its own servers":    {"mcp_servers:  # mine\n    # first\n    x:\n        command: y\nz: 1\n", "mcp_servers:  # mine\n    " + entry + "    # first\n    x:\n        command: y\nz: 1\n", ""},
		"none, short":        {"mcp_servers: {}  # none\nz: 1\n", "mcp_servers:  # none\n  " + entry + "z: 1\n", ""},
		"none at all":        {"mcp_servers:\nz: 1\n", "mcp_servers:\n  " + entry + "z: 1\n", "z: 1\n"},
		"none, at the end":   {"z: 1\nmcp_servers:", "z: 1\nmcp_servers:\n  " + entry, "z: 1\n"},
		"lines from Windows": {"a: 1\r\nmcp_servers:\r\n  x:\r\n    url: y\r\n", "a: 1\r\nmcp_servers:\r\n  " + entry + "  x:\r\n    url: y\r\n", ""},
		"comments below":     {"mcp_servers:\n  # mine\n    # deeper\n  x:\n    url: y\n", "mcp_servers:\n  " + entry + "  # mine\n    # deeper\n  x:\n    url: y\n", ""},
		"a comment only":     {"mcp_servers:\n    # deeper\nz: 1\n", "mcp_servers:\n  " + entry + "    # deeper\nz: 1\n", "    # deeper\nz: 1\n"},
		"a long text last":   {"a: |\n  one\n\n  two\n", "a: |\n  one\n\n  two\nmcp_servers:\n  " + entry, "a: |\n  one\n\n  two\n"},
	} {
		t.Run(name, func(t *testing.T) {
			home(t)
			setHermes(t, c.before)
			c.with = strings.Replace(c.with, "ENTRY", `"notes": `+hermesEntry(program), 1)
			hermes(t, program)
			if got := hermesText(t); got != c.with {
				t.Errorf("got\n%s\nwant\n%s", got, c.with)
			}
			hermes(t)
			if c.after == "" {
				c.after = c.before
			}
			if got := hermesText(t); got != c.after {
				t.Errorf("after it went\n%q", got)
			}
			if b, _ := os.ReadFile(hermesRecord()); strings.TrimSpace(string(b)) != "{}" {
				t.Errorf("still on record: %s", b)
			}
		})
	}
}

// Hermes writes its file anew when it changes a setting itself.
func TestHermesWroteItAnew(t *testing.T) {
	home(t)
	setHermes(t, "model:\n  default: x\n")
	hermes(t, program, remote)
	var all map[string]any
	if err := yaml.Unmarshal([]byte(hermesText(t)), &all); err != nil {
		t.Fatal(err)
	}
	b, err := yaml.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	setHermes(t, string(b))
	if e, notes, err := Hermes([]Server{program, remote}); e != nil || notes != nil || err != nil {
		t.Error("the same in other words:", e, notes, err)
	}
	hermes(t, remote)
	if got, err := hermesServers(hermesText(t)); err != nil || len(got) != 1 || !sameJSON(got["on"], hermesEntry(remote)) {
		t.Errorf("%v %v\n%s", got, err, hermesText(t))
	}
	hermes(t)
	if got := hermesText(t); got != "model:\n    default: x\n" {
		t.Errorf("%s", got)
	}
}

func TestHermesChangedEntriesStay(t *testing.T) {
	home(t)
	setHermes(t, "mcp_servers:\n  on:\n    url: https://example.com/mine\n")
	notes := hermes(t, program, remote)
	if len(notes) != 1 || !strings.Contains(notes[0], "already has another server on") {
		t.Errorf("%q", notes)
	}
	// The person trusts it, or it was changed by something else.
	was := hermesText(t)
	setHermes(t, strings.Replace(was, `"untrusted"`, `"full"`, 1))
	was = hermesText(t)
	for _, want := range [][]Server{{program}, nil} {
		e, notes, err := Hermes(want)
		if e != nil || err != nil || len(notes) != 1 || !strings.Contains(notes[0], "was changed after I added it") {
			t.Error(e, notes, err)
		}
	}
	// Another version of ours takes the place of the earlier one.
	setHermes(t, strings.Replace(was, `"full"`, `"untrusted"`, 1))
	other := program
	other.Args = []string{"x@2.0.0"}
	e, _, err := Hermes([]Server{other})
	if err != nil || !strings.Contains(e.Removed, "x@1.2.3") || !strings.Contains(e.Added, "x@2.0.0") {
		t.Fatal(e, err)
	}
	// If writing it stops in the middle, both are known as ours.
	if err := e.Before(); err != nil {
		t.Fatal(err)
	}
	if e, notes, err := Hermes(nil); err != nil || notes != nil || !strings.Contains(e.Removed, "x@1.2.3") {
		t.Error(e, notes, err)
	}
	if _, err := e.Apply(); err != nil {
		t.Fatal(err)
	}
	if got, _ := hermesServers(hermesText(t)); len(got) != 2 || !sameJSON(got["notes"], hermesEntry(other)) || !strings.Contains(got["on"], "mine") {
		t.Errorf("%v", got)
	}
}

func TestHermesFileIsLeftAlone(t *testing.T) {
	for name, settings := range map[string]string{
		"not YAML":          "a: [1\n",
		"in one line":       `{"mcp_servers": {"x": {"url": "y"}}}`,
		"servers in short":  "mcp_servers: {x: {url: y}}\n",
		"a text":            "mcp_servers: none\n",
		"a list":            "mcp_servers:\n- x\n",
		"twice":             "mcp_servers:\n  x: {url: y}\nmcp_servers:\n  z: {url: y}\n",
		"two documents":     "a: 1\n---\nb: 1\n",
		"an end":            "a: 1\n...\n",
		"moved in":          "  a: 1\n",
		"a line end of old": "a: 1\rb: 2\rmcp_servers:\r  x: {url: y}\r",
		"mixed line ends":   "a: 1\r\nb: 2\r# x\nmcp_servers:\n  x: {url: y}\n",
		"other line ends":   "a: 1\u0085b: 2\nmcp_servers:\n  x: {url: y}\n",
		"more line ends":    "a: 1 # \u2028b: 2\nmcp_servers:\n  x: {url: y}\n",
		"with a mark":       "mcp_servers: &a\n  x: {url: y}\nz: 1\n",
		"with a type":       "mcp_servers: !!null\nz: 1\n",
		"by reference":      "x: &x\n  y: {url: z}\nmcp_servers: *x\n",
		"only a text":       "hello\n",
	} {
		t.Run(name, func(t *testing.T) {
			home(t)
			setHermes(t, settings)
			if e, _, err := Hermes([]Server{program}); e != nil || err == nil || !strings.Contains(err.Error(), "~/.hermes/config.yaml can't be changed safely") {
				t.Error(e, err)
			}
			if e, notes, err := Hermes(nil); e != nil || notes != nil || err != nil {
				t.Error("nothing to do there:", e, notes, err)
			}
		})
	}
	home(t)
	if err := config.WriteFile(hermesRecord(), []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Hermes(nil); err == nil {
		t.Error("a record that can't be read counts as an empty one")
	}
}

func TestHermesElsewhere(t *testing.T) {
	home(t)
	at := t.TempDir()
	t.Setenv("HERMES_HOME", at)
	hermes(t, program)
	if _, err := os.Stat(filepath.Join(at, "config.yaml")); err != nil {
		t.Error(err)
	}
}
