// Package config finds Border-line's folders and reads its settings.
package config

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/blightedodyssey/hack.s/internal/brand"
)

// Tool is the settings of one agent.
type Tool struct {
	Command string `toml:"command"`
	View    string `toml:"view"` // "built-in" or "cli"
	Model   string `toml:"model"`
	Mode    string `toml:"mode"` // "ask", and "auto" or "own"
}

// Config is the whole settings file.
type Config struct {
	Leader     string            `toml:"leader"`
	Theme      string            `toml:"theme"` // "omarchy" or "own"
	Tiles      []string          `toml:"tiles"`
	UseAPIKeys bool              `toml:"use_api_keys"`
	Worktrees  bool              `toml:"worktrees"`
	Notify     string            `toml:"notify"`  // "all", "needs-you" or "off"
	Helpers    int               `toml:"helpers"` // of an agent that leads: how many work at once
	Modes      string            `toml:"modes"`   // "desktop", "window" or "off": what a mode changes
	Projects   []string          `toml:"projects"`
	Keys       map[string]string `toml:"keys"`
	Tools      map[string]Tool   `toml:"tools"`
	Showdown   Showdown          `toml:"showdown"`
	Night      Night             `toml:"night"`
}

// Night is the settings of a Night shift.
type Night struct {
	End   string `toml:"end"`       // when it is over, such as "07:00"
	Hours int    `toml:"stop_5h"`   // percent of the 5-hour limit from which no new job begins
	Days  int    `toml:"stop_7d"`   // the same for the 7-day limit
	Hot   int    `toml:"hot"`       // degrees above which no new job begins
	Cool  int    `toml:"cool"`      // and below which one does again
	Most  int    `toml:"job_hours"` // that one job may take
}

// Showdown is the settings of that mode.
type Showdown struct {
	// Together has both fighters work at once. Without it they take turns,
	// which is easier on a small computer.
	Together bool `toml:"together"`
}

// Rule is what the settings of one agent may be. The registry of agents
// passes these in, so this package does not need to know any agent by name.
type Rule struct {
	Key     string
	Default Tool
	Open    bool // opens when the settings don't say which tiles to open
	// CLIOnly agents have no built-in view, and their model and mode belong
	// to their own screen.
	CLIOnly bool
	// Own is set for an agent that has no auto mode and whose own CLI is told
	// to ask first. With "own" as its mode it is not.
	Own bool
}

// Sample is a settings file with every setting switched off.
//
//go:embed sample.toml
var Sample string

// Default is what applies without a settings file.
func Default(rules []Rule) Config {
	c := Config{
		Leader: "ctrl+]", Theme: "omarchy", Worktrees: true, Notify: "all", Helpers: 1, Modes: "desktop",
		Night:    Night{End: "07:00", Hours: 90, Days: 80, Hot: 90, Cool: 75, Most: 2},
		Projects: []string{"~/Work", "~/code", "~/projects", "~/src", "~/dev", "~/.agentop"},
		Keys:     map[string]string{}, Tools: map[string]Tool{},
	}
	for _, r := range rules {
		if r.Open {
			c.Tiles = append(c.Tiles, r.Key)
		}
		c.Tools[r.Key] = r.Default
	}
	return c
}

func dir(env, fallback string) string {
	if d := os.Getenv(env); filepath.IsAbs(d) {
		return filepath.Join(d, brand.Name)
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, fallback, brand.Name)
}

// ToolFolder is the folder that a variable such as CLAUDE_CONFIG_DIR in the
// person's shell gives a tool, with its sign-in. It counts only as a full path
// that is not in the project, so that a project never chooses the sign-in. The
// links on the way are followed. project is "" when there is none.
func ToolFolder(name, project string) (string, bool) {
	v := os.Getenv(name)
	if !filepath.IsAbs(v) {
		return "", false
	}
	at := filepath.Clean(v)
	if real, err := filepath.EvalSymlinks(at); err == nil {
		at = real
	}
	if project != "" {
		if real, err := filepath.EvalSymlinks(project); err == nil {
			project = real
		}
		if rel, err := filepath.Rel(project, at); err == nil && filepath.IsLocal(rel) || at == project {
			return "", false
		}
	}
	return at, true
}

// Path is where the settings file is.
func Path() string { return filepath.Join(dir("XDG_CONFIG_HOME", ".config"), "config.toml") }

// DataDir is where sessions and worktrees are kept.
func DataDir() string { return dir("XDG_DATA_HOME", filepath.Join(".local", "share")) }

// Home is an error when there is no home folder. Without one, everything
// Border-line and the tools save would end up in the project.
func Home() error {
	if h := os.Getenv("HOME"); !filepath.IsAbs(h) {
		return fmt.Errorf("there is no home folder: HOME is %q, and it has to be a full path", h)
	}
	return nil
}

var modes = map[string]bool{"desktop": true, "window": true, "off": true}

var themes = map[string]bool{"omarchy": true, "own": true}

// Load reads the settings file. A missing file is fine. A wrong one is an
// error, not ignored: a typo in a safety setting should be noticed.
func Load(path string, rules []Rule) (Config, error) {
	c := Default(rules)
	if err := Home(); err != nil {
		return c, err
	}
	def := c.Tools
	c.Tools = nil // so a partly filled table can be told from a missing one
	wrong := func(name string) (Config, error) {
		return Default(rules), fmt.Errorf("%s: %s has to be %s", path, name, kind(name))
	}
	md, err := toml.DecodeFile(path, &c)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		if m := wrongKind.FindStringSubmatch(err.Error()); m != nil {
			return wrong(m[1])
		}
		if e, ok := errors.AsType[*fs.PathError](err); ok {
			err = e.Err // without the path, which is there already
		}
		return Default(rules), fmt.Errorf("%s: %w", path, err)
	}
	for _, name := range []string{"keys", "tools", "showdown", "night"} {
		// The decoder passes over a plain value here, without an error.
		if k := md.Type(name); k != "" && k != "Hash" {
			return wrong(name)
		}
	}
	if u := md.Undecoded(); len(u) > 0 {
		return Default(rules), fmt.Errorf("%s: there is no setting called %q", path, u[0].String())
	}
	got := c.Tools
	c.Tools = map[string]Tool{}
	for k, d := range def {
		t := got[k]
		delete(got, k)
		if t.Command == "" {
			t.Command = d.Command
		}
		if t.View == "" {
			t.View = d.View
		}
		if t.Mode == "" {
			t.Mode = d.Mode
		}
		c.Tools[k] = t
	}
	for k := range got {
		return Default(rules), fmt.Errorf("%s: there is no agent called %q", path, k)
	}
	if err := c.check(path, rules); err != nil {
		return Default(rules), err
	}
	return c, nil
}

// wrongKind is how the decoder says that a value is of the wrong kind. It names
// the setting nowhere else.
var wrongKind = regexp.MustCompile(`\(last key "(.+)"\): (?:incompatible types|type mismatch)`)

// kind says what a setting has to be.
func kind(name string) string {
	tool, inTools := strings.CutPrefix(name, "tools.")
	switch {
	case name == "use_api_keys" || name == "worktrees" || name == "showdown.together":
		return "true or false"
	case name == "helpers", strings.HasPrefix(name, "night.") && name != "night.end":
		return "a number"
	case name == "tiles" || name == "projects":
		return `a list of texts in quotes, such as ["a", "b"]`
	case name == "keys" || name == "tools" || name == "showdown" || name == "night" || inTools && !strings.Contains(tool, "."):
		return "a part of its own that starts with the line [" + name + "]"
	}
	return "text in quotes"
}

func (c *Config) check(path string, rules []Rule) error {
	bad := func(name, got string, want ...string) error {
		return fmt.Errorf("%s: %s is %q, but it can only be %s", path, name, got, strings.Join(want, " or "))
	}
	if !themes[c.Theme] {
		return bad("theme", c.Theme, "omarchy", "own")
	}
	if !modes[c.Modes] {
		return bad("modes", c.Modes, "desktop", "window", "off")
	}
	if c.Helpers < 1 {
		return fmt.Errorf("%s: helpers is %d, but it has to be 1 or more", path, c.Helpers)
	}
	if c.Notify != "all" && c.Notify != "needs-you" && c.Notify != "off" {
		return bad("notify", c.Notify, "all", "needs-you", "off")
	}
	if _, err := time.Parse("15:04", c.Night.End); err != nil {
		return fmt.Errorf("%s: night.end is %q, but it has to be a time such as 07:00", path, c.Night.End)
	}
	for _, x := range []struct {
		name          string
		is, from, end int
	}{
		{"stop_5h", c.Night.Hours, 1, 100}, {"stop_7d", c.Night.Days, 1, 100}, {"hot", c.Night.Hot, 50, 110},
		{"cool", c.Night.Cool, 30, c.Night.Hot - 1}, {"job_hours", c.Night.Most, 1, 24},
	} {
		if x.is < x.from || x.is > x.end {
			return fmt.Errorf("%s: night.%s is %d, but it has to be from %d to %d", path, x.name, x.is, x.from, x.end)
		}
	}
	var names []string
	for _, r := range rules {
		names = append(names, r.Key)
	}
	seen := map[string]bool{}
	for _, t := range c.Tiles {
		if !slices.Contains(names, t) || seen[t] {
			return bad("tiles", t, "each of "+strings.Join(names, ", ")+", once")
		}
		seen[t] = true
	}
	if len(c.Tiles) == 0 {
		return fmt.Errorf("%s: tiles is empty", path)
	}
	for _, r := range rules {
		t := c.Tools[r.Key]
		// Any other path would be taken from the folder that the tool starts in,
		// which is the project or an agent's copy.
		if command := Expand(t.Command); strings.HasPrefix(command, "-") || strings.Contains(command, "/") && !filepath.IsAbs(command) {
			return fmt.Errorf("%s: tools.%s.command is %q, but it can only be a name to look up in PATH or a full path", path, r.Key, t.Command)
		}
		if r.CLIOnly {
			if t.View != "cli" {
				return fmt.Errorf("%s: tools.%s.view can only be cli, because Border-line never drives this agent", path, r.Key)
			}
			if r.Own && t.Mode != "ask" && t.Mode != "own" {
				return bad("tools."+r.Key+".mode", t.Mode, "ask", "own")
			}
			if t.Model != "" || t.Mode != "" && !r.Own {
				return fmt.Errorf("%s: set the model and mode of %s in its own CLI, not here", path, r.Key)
			}
			continue
		}
		if t.View != "built-in" && t.View != "cli" {
			return bad("tools."+r.Key+".view", t.View, "built-in", "cli")
		}
		other := "auto"
		if r.Own {
			other = "own"
		}
		if t.Mode != "ask" && t.Mode != other {
			return bad("tools."+r.Key+".mode", t.Mode, "ask", other)
		}
	}
	return nil
}

// Expand turns a leading ~ into the home folder.
func Expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return p
}

// Short writes the home folder as ~.
func Short(p string) string {
	home, ok := homeDir()
	if ok && p == home {
		return "~"
	}
	if rest, in := strings.CutPrefix(p, home+"/"); ok && in {
		return "~/" + rest
	}
	return p
}

// patience is how long Locked waits for another command. Each has the lock only
// while it writes, so after that time something is wrong.
var patience = 10 * time.Second

// Locked runs a change to files that several Border-line commands could make at
// the same time. The lock is on Border-line's data folder, so it leaves no
// file.
func Locked(change func() error) error {
	if err := os.MkdirAll(DataDir(), 0o700); err != nil {
		return err
	}
	f, err := os.Open(DataDir())
	if err != nil {
		return err
	}
	defer f.Close()
	for end := time.Now().Add(patience); ; {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			return change()
		case err == syscall.EWOULDBLOCK && time.Now().After(end):
			return errors.New("another Border-line is writing its files, and does not get done with that")
		case err != syscall.EWOULDBLOCK && err != syscall.EINTR:
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Unfinished is what the name of a file begins with until all of it is written.
// Border-line deletes old ones, and another program can use the same folder. So
// it is a name that nobody else gives.
const Unfinished = ".borderline-unfinished-"

// ShortIn writes the home folder as ~ wherever a text names it.
func ShortIn(text string) string {
	home, ok := homeDir()
	if !ok {
		return text
	}
	// Not in the middle of another path, and not another folder that only
	// begins like it.
	is := regexp.MustCompile(`(^|[^\w./~-])` + regexp.QuoteMeta(home) + `($|\.?\s|\.$|[^\w.-])`)
	return is.ReplaceAllString(text, "${1}~${2}")
}

// homeDir returns the home folder, and whether it is one of a person.
func homeDir() (string, bool) {
	home, _ := os.UserHomeDir()
	home = filepath.Clean(home)
	return home, filepath.IsAbs(home) && home != "/"
}

// WriteFile replaces a file in one step, so a crash never leaves half of it.
func WriteFile(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), Unfinished+"*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
