package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var rules = []Rule{
	{Key: "claude", Open: true, Default: Tool{Command: "claude", View: "built-in", Mode: "ask"}},
	{Key: "antigravity", Open: true, Default: Tool{Command: "agy", View: "cli"}, CLIOnly: true},
	{Key: "extra", Default: Tool{Command: "extra", View: "cli"}, CLIOnly: true},
	{Key: "told", Default: Tool{Command: "told", View: "cli", Mode: "ask"}, CLIOnly: true, Own: true},
}

func load(t *testing.T, text string) (Config, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(p, rules)
}

func TestLoad(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "none.toml"), rules)
	if err != nil || c.Leader != "ctrl+]" || c.Tools["claude"].Mode != "ask" || strings.Join(c.Tiles, " ") != "claude antigravity" || !c.Worktrees || c.UseAPIKeys || c.Notify != "all" || c.Theme != "omarchy" {
		t.Fatalf("%+v %v", c, err)
	}
	c, err = load(t, "theme = \"own\"\ntiles = [\"claude\"]\n[tools.claude]\nmodel = \"opus\"\n")
	if err != nil || c.Theme != "own" || len(c.Tiles) != 1 {
		t.Fatalf("%+v %v", c, err)
	}
	if x := c.Tools["claude"]; x.Model != "opus" || x.Command != "claude" || x.View != "built-in" || x.Mode != "ask" {
		t.Errorf("a partly filled table lost its defaults: %+v", x)
	}
}

// A tile that does not open by itself can still be chosen.
func TestTilesCanBeAnyAgent(t *testing.T) {
	if c, err := load(t, `tiles = ["extra"]`); err != nil || len(c.Tiles) != 1 || c.Tiles[0] != "extra" {
		t.Errorf("%v %v", c.Tiles, err)
	}
}

func TestNoHomeIsAnError(t *testing.T) {
	for _, home := range []string{"", "me", "./me"} {
		t.Setenv("HOME", home)
		if _, err := Load(Path(), rules); err == nil || !strings.Contains(err.Error(), "home folder") {
			t.Errorf("HOME=%q: %v", home, err)
		}
	}
}

func TestWrongSettingsAreErrors(t *testing.T) {
	for text, want := range map[string]string{
		"modee = 1":                                "modee",
		"theme = \"pink\"":                         "theme",
		"notify = \"loud\"":                        "notify",
		"tiles = [\"claude\", \"claude\"]":         "tiles",
		"tiles = [\"gemini\"]":                     "tiles",
		"tiles = []":                               "tiles",
		"[tools.claude]\nmode = \"yolo\"":          "mode",
		"[tools.claude]\nview = \"window\"":        "view",
		"[tools.antigravity]\nview = \"built-in\"": "never drives",
		"[tools.antigravity]\nmode = \"auto\"":     "own CLI",
		"[tools.told]\nmode = \"auto\"":            `tools.told.mode is "auto", but it can only be ask or own`,
		"[tools.told]\nmodel = \"x\"":              "own CLI",
		"[tools.claude]\nmode = \"own\"":           "ask or auto",
		"[tools.other]\ncommand = \"x\"":           "other",
		"[tools.claude]\ncommand = \"bin/claude\"": "tools.claude.command",
		"[tools.claude]\ncommand = \"./claude\"":   "tools.claude.command",
		"[tools.extra]\ncommand = \"../x/extra\"":  "tools.extra.command",
		"[tools.claude]\ncommand = \"-c\"":         "tools.claude.command",
		"this is not toml":                         "config.toml",
	} {
		c, err := load(t, text)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", text, err)
		}
		if c.Tools["claude"].Mode != "ask" {
			t.Errorf("%q: a wrong file changed the settings", text)
		}
	}
}

// A command is a name that is looked up in PATH, or a full path. Any other
// path would be taken from the folder that the tool starts in, which is the
// project or an agent's copy.
func TestCommandIsANameOrAFullPath(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	for _, command := range []string{"claude", "claude-2", "/usr/local/bin/claude", "~/bin/claude", "~/.local/bin/claude"} {
		if c, err := load(t, "[tools.claude]\ncommand = \""+command+"\"\n"); err != nil || c.Tools["claude"].Command != command {
			t.Errorf("%s: %v", command, err)
		}
	}
}

// Such a tool asks first, until the person wants something else.
func TestAToolThatIsToldToAsk(t *testing.T) {
	for text, want := range map[string]string{"": "ask", "[tools.told]\nmode = \"ask\"": "ask", "[tools.told]\nmode = \"own\"": "own"} {
		if c, err := load(t, text); err != nil || c.Tools["told"].Mode != want || c.Tools["antigravity"].Mode != "" {
			t.Errorf("%q: %+v, %v", text, c.Tools, err)
		}
	}
}

// A value of the wrong kind is said like every other mistake.
func TestWrongKinds(t *testing.T) {
	const text, list = "text in quotes", `a list of texts in quotes, such as ["a", "b"]`
	for setting, want := range map[string]string{
		"theme = 5":                          "theme has to be " + text,
		"leader = [\"ctrl+g\"]":              "leader has to be " + text,
		"worktrees = \"yes\"":                "worktrees has to be true or false",
		"use_api_keys = 1":                   "use_api_keys has to be true or false",
		"tiles = \"claude\"":                 "tiles has to be " + list,
		"projects = [1, 2]":                  "projects has to be " + list,
		"keys = \"f\"":                       "keys has to be a part of its own that starts with the line [keys]",
		"[[keys]]\nzoom = \"f\"":             "keys has to be a part of its own that starts with the line [keys]",
		"tools = 1":                          "tools has to be a part of its own that starts with the line [tools]",
		"[tools]\nclaude = \"opus\"":         "tools.claude has to be a part of its own that starts with the line [tools.claude]",
		"[tools.claude]\nmodel = 5":          "tools.claude.model has to be " + text,
		"[tools.claude]\nmode = true":        "tools.claude.mode has to be " + text,
		"[keys]\nzoom = 1979-05-27T07:32:00": "keys.zoom has to be " + text,
	} {
		_, err := load(t, setting)
		if err == nil || !strings.HasSuffix(err.Error(), "/config.toml: "+want) {
			t.Errorf("%q: %v", setting, err)
		}
	}
}

func TestWriteFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "b")
	for _, s := range []string{"one", "two"} {
		if err := WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(p); string(b) != s {
			t.Errorf("%q", b)
		}
	}
	if l, _ := os.ReadDir(filepath.Dir(p)); len(l) != 1 {
		t.Error("a temporary file was left behind")
	}
}

// One that hangs with the lock must not stop all others for ever.
func TestLockedByOneThatHangs(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	defer func(d time.Duration) { patience = d }(patience)
	patience = 10 * time.Millisecond
	ran := false
	err := Locked(func() error {
		if err := Locked(func() error { ran = true; return nil }); err == nil || !strings.Contains(err.Error(), "another Border-line") {
			t.Error(err)
		}
		return errors.New("its own")
	})
	if err == nil || err.Error() != "its own" || ran {
		t.Error(ran, err)
	}
	if err := Locked(func() error { ran = true; return nil }); err != nil || !ran {
		t.Errorf("the lock is still held: %v", err)
	}
}

func TestShortAndExpand(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	for in, want := range map[string]string{"/home/me": "~", "/home/me/x": "~/x", "/home/melon": "/home/melon"} {
		if got := Short(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
		if Expand(want) != in {
			t.Errorf("%s does not go back", want)
		}
	}
	for in, want := range map[string]string{
		"open /home/me/a b: no such file":          "open ~/a b: no such file",
		"/home/me/x.toml: in \"/home/me\", line 1": "~/x.toml: in \"~\", line 1",
		"/home/me":                         "~",
		"in /home/me. Or in /home/me.":     "in ~. Or in ~.",
		"/home/me.old/x /home/me-2":        "/home/me.old/x /home/me-2",
		"/mnt/home/me/x and /home/melon/x": "/mnt/home/me/x and /home/melon/x",
	} {
		if got := ShortIn(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
	// A home folder that is the whole disk, or none, is in every path.
	for _, home := range []string{"/", "", "x"} {
		t.Setenv("HOME", home)
		if got := Short("/a/x") + ShortIn("open /a/x"); got != "/a/xopen /a/x" {
			t.Errorf("%q: %s", home, got)
		}
	}
	t.Setenv("HOME", "/home/me/")
	if got := Short("/home/me/x"); got != "~/x" {
		t.Error(got)
	}
}

// The settings file that setup offers holds what the documentation shows, and
// changes nothing.
func TestSample(t *testing.T) {
	b, err := os.ReadFile("../../docs/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(b), "```toml\n")
	example, _, _ := strings.Cut(rest, "```")
	var off strings.Builder
	for line := range strings.Lines(example) {
		if !strings.ContainsAny(line[:1], "[#\n") {
			off.WriteString("#")
		}
		off.WriteString(line)
	}
	if !strings.HasSuffix(Sample, "\n\n"+off.String()) {
		t.Errorf("sample.toml is not the example of docs/settings.md with every setting switched off:\n%s", off.String())
	}
	all := []Rule{{Key: "claude", Open: true, Default: Tool{Command: "claude", View: "built-in", Mode: "ask"}}, {Key: "codex", Default: Tool{Command: "codex", View: "built-in", Mode: "ask"}},
		{Key: "antigravity", CLIOnly: true, Default: Tool{Command: "agy", View: "cli"}}}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(Sample), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, err := Load(path, all); err != nil || !reflect.DeepEqual(c, Default(all)) {
		t.Errorf("%+v %v", c, err)
	}
}

// What a mode changes, and the settings of the Showdown.
func TestModes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if c := Default(nil); c.Modes != "desktop" || c.Showdown.Together {
		t.Errorf("%+v", c)
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	for text, want := range map[string]string{
		"modes = \"off\"\n":             "",
		"[showdown]\ntogether = true\n": "",
		"modes = \"fights\"\n":          `modes is "fights", but it can only be desktop or window or off`,
		"[showdown]\ntogether = 1\n":    "showdown.together has to be true or false",
		"showdown = true\n":             "showdown has to be a part of its own",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		c, err := Load(path, []Rule{{Key: "claude", Open: true, Default: Tool{Command: "claude", View: "built-in", Mode: "ask"}}})
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
		if strings.Contains(text, "= true\n") && want == "" && !c.Showdown.Together {
			t.Error("together is not read")
		}
	}
	// A choice made in a window does not switch modes on that the settings switch off.
	if err := Choose(func(c *Choices) { c.Modes = "window" }); err != nil {
		t.Fatal(err)
	}
	for was, want := range map[string]string{"desktop": "window", "off": "off"} {
		if c, err := (Config{Modes: was}).Chosen(); err != nil || c.Modes != want {
			t.Errorf("%s: %q %v", was, c.Modes, err)
		}
	}
}

// The small models for the mode Broke are only for agents that Border-line drives.
// One that was chosen in a window wins.
func TestBroke(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "config.toml")
	rules := []Rule{{Key: "claude", Open: true, Default: Tool{Command: "claude", View: "built-in", Mode: "ask"}}}
	for text, want := range map[string]string{
		"[broke]\nclaude = \"little\"\n": "",
		"[broke]\nnobody = \"little\"\n": `a small model for "nobody"`,
		"[broke]\nclaude = 1\n":          "broke.claude has to be text in quotes",
		"broke = true\n":                 "broke has to be a part of its own",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		c, err := Load(path, rules)
		if want == "" && (err != nil || c.Broke["claude"] != "little") || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: %v %v, want %q", text, c.Broke, err, want)
		}
	}
	if err := Choose(func(c *Choices) { c.Broke = map[string]string{"claude": "less"} }); err != nil {
		t.Fatal(err)
	}
	was := map[string]string{"claude": "little", "codex": "tiny"}
	if c, err := (Config{Broke: was}).Chosen(); err != nil || c.Broke["claude"] != "less" || c.Broke["codex"] != "tiny" || was["claude"] != "little" {
		t.Errorf("%v %v %v", c.Broke, was, err)
	}
}
