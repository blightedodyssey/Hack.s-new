// Package omarchy fits harness into the Omarchy desktop: the usage numbers
// Omarchy already collects, a menu entry and a keyboard shortcut.
package omarchy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

func stateDir() string {
	if d := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "omarchy")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "omarchy")
}

// Usage is the limits of one provider as Omarchy last saw them.
type Usage struct {
	Windows []provider.Window
	Stale   bool
	At      time.Time
}

// ReadUsage reads Omarchy's record for an agent, by Omarchy's name for it.
// It only reads the file: Omarchy does the asking, on its own schedule.
func ReadUsage(name string) (Usage, bool) {
	path := filepath.Join(stateDir(), "agents", "usage", name+".json")
	b, err := os.ReadFile(path)
	if err != nil {
		return Usage{}, false
	}
	var v struct {
		Limits []struct {
			Label   string  `json:"label"`
			Title   string  `json:"title"`
			Percent float64 `json:"percent"`
			Resets  string  `json:"resetsAt"`
		} `json:"limits"`
		Stale   bool    `json:"limitsStale"`
		Fetched float64 `json:"limitsFetchedAt"`
	}
	if json.Unmarshal(b, &v) != nil {
		return Usage{}, false
	}
	u := Usage{Stale: v.Stale}
	if v.Fetched > 0 {
		u.At = time.UnixMilli(int64(v.Fetched))
	} else if fi, err := os.Stat(path); err == nil {
		u.At = fi.ModTime()
	}
	for _, l := range v.Limits {
		w := provider.Window{Name: window(l.Label, l.Title), Used: min(1, max(0, l.Percent))}
		if w.Name == "" {
			continue
		}
		w.Resets, _ = time.Parse(time.RFC3339, l.Resets)
		u.Windows = append(u.Windows, w)
	}
	return u, len(u.Windows) > 0
}

// window names a limit of the whole plan. The allowance of a single model has
// a title of its own, such as "Opus Weekly", and stays in Omarchy's own panel.
func window(label, title string) string {
	title = strings.ToLower(title)
	if title != "" && title != "session" && title != "weekly" {
		return ""
	}
	var n float64
	var unit string
	switch _, _ = fmt.Sscanf(label, "%f%s window", &n, &unit); {
	case unit == "h": // Codex: "5h window"
		return provider.Span(n * 60)
	case unit == "m":
		return provider.Span(n)
	case strings.Contains(label, "5-hour"), title == "session":
		return provider.Span(5 * 60)
	case strings.Contains(label, "7-day"), title == "weekly":
		return provider.Span(7 * 24 * 60)
	}
	return ""
}

// Installed reports whether this computer runs Omarchy.
func Installed() bool {
	_, err := exec.LookPath("omarchy-launch-or-focus-tui")
	return err == nil
}

const mark = brand.Name + " (added by " + brand.Name + " setup)"

// Edit is a change to one of the person's own files, to show before making.
type Edit struct {
	Path    string
	Added   string // the lines that setup adds
	Removed string // the lines that undoing it takes out
	Result  []byte
	Old     []byte
}

func home(parts ...string) string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(base) {
		h, _ := os.UserHomeDir()
		base = filepath.Join(h, ".config")
	}
	return filepath.Join(append([]string{base}, parts...)...)
}

// MenuPath and BindingsPath are the two files setup may change.
func MenuPath() string     { return home("omarchy", "extensions", "omarchy-menu.jsonc") }
func BindingsPath() string { return home("hypr", "bindings.lua") }

const launch = "omarchy-launch-or-focus-tui " + brand.Name

// MenuEdit adds an entry to Omarchy's menu. It returns nil when the entry is
// already there. Comments and other entries are left as they are.
func MenuEdit() (*Edit, error) {
	path := MenuPath()
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	src := string(old)
	if strings.TrimSpace(src) == "" {
		src = "{\n}\n"
	}
	entries, err := parseMenu(src)
	if err != nil {
		return nil, fmt.Errorf("%s can't be read as it is, so I left it alone: %w", path, err)
	}
	if _, ok := entries[brand.Name]; ok {
		return nil, nil
	}
	entry, _ := json.Marshal(map[string]string{
		"icon": "\U000F0E05", "label": strings.ToUpper(brand.Title[:1]) + brand.Title[1:], "action": launch,
		"description": "Coding agents side by side",
	})
	line := fmt.Sprintf("  %q: %s", brand.Name, entry)
	end := strings.LastIndexByte(src, '}')
	head := strings.TrimRight(src[:end], " \t\n")
	if len(entries) > 0 {
		head = addComma(head)
	}
	out := head + "\n  // " + mark + "\n" + line + "\n" + src[end:]
	got, err := parseMenu(out)
	if err != nil || len(got) != len(entries)+1 {
		return nil, fmt.Errorf("adding to %s would break it, so I left it alone", path)
	}
	return &Edit{Path: path, Added: "  // " + mark + "\n" + line, Result: []byte(out), Old: old}, nil
}

// addComma puts a comma after the last entry, which may be followed by
// comment lines.
func addComma(head string) string {
	lines := strings.Split(head, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		if t == "" || strings.HasPrefix(t, "//") {
			continue
		}
		if !strings.HasSuffix(t, ",") && !strings.HasSuffix(t, "{") {
			lines[i] = strings.TrimRight(lines[i], " \t") + ","
		}
		break
	}
	return strings.Join(lines, "\n")
}

var trailing = regexp.MustCompile(`,(\s*[}\]])`)

// parseMenu reads the menu file the way Omarchy does: lines that start with
// // are comments.
func parseMenu(src string) (map[string]json.RawMessage, error) {
	var keep []string
	for _, l := range strings.Split(src, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "//") {
			keep = append(keep, l)
		}
	}
	var m map[string]json.RawMessage
	err := json.Unmarshal([]byte(trailing.ReplaceAllString(strings.Join(keep, "\n"), "$1")), &m)
	if err == nil && m == nil { // the file says null
		err = errors.New("it has no { } to put an entry in")
	}
	return m, err
}

// Shortcuts to try, in order.
var shortcuts = []string{"SUPER + SHIFT + H", "SUPER + CTRL + H", "SUPER + ALT + H", "SUPER + SHIFT + CTRL + H", "SUPER + SHIFT + ALT + H"}

// FreeShortcut returns the first shortcut nothing else uses. taken is the
// output of `omarchy menu keybindings --print`; own is bindings.lua.
func FreeShortcut(taken, own string) string {
	used := map[string]bool{}
	for _, l := range strings.Split(taken+"\n"+own, "\n") {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "--") {
			continue
		}
		if k := combo(l); k != "" {
			used[k] = true
		}
	}
	for _, s := range shortcuts {
		if !used[combo(s)] {
			return s
		}
	}
	return ""
}

var comboRE = regexp.MustCompile(`(?i)(?:\b(?:SUPER|SHIFT|CTRL|CONTROL|ALT)\b[\s+]*)+[A-Z0-9_]+`)

// combo puts the first key combination in a line into one fixed form.
func combo(l string) string {
	m := strings.ToUpper(comboRE.FindString(l))
	if m == "" {
		return ""
	}
	parts := strings.FieldsFunc(m, func(r rune) bool { return r == '+' || r == ' ' || r == '\t' })
	has := map[string]bool{}
	key := ""
	for _, p := range parts {
		switch p {
		case "SUPER", "SHIFT", "ALT":
			has[p] = true
		case "CTRL", "CONTROL":
			has["CTRL"] = true
		default:
			key = p
		}
	}
	var out []string
	for _, k := range []string{"SUPER", "SHIFT", "CTRL", "ALT"} {
		if has[k] {
			out = append(out, k)
		}
	}
	return strings.Join(append(out, key), "+")
}

// Keybindings asks Omarchy for its shortcuts.
func Keybindings() (string, error) {
	out, err := exec.Command("omarchy", "menu", "keybindings", "--print").Output()
	return string(out), err
}

// BindingEdit adds the shortcut. It returns nil when one is already there.
func BindingEdit(taken string) (*Edit, string, error) {
	path := BindingsPath()
	old, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	for _, l := range strings.Split(string(old), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "--") && strings.Contains(l, launch) {
			return nil, combo(l), nil
		}
	}
	if ends(string(old)) {
		return nil, "", fmt.Errorf("%s ends with a return, and Lua allows nothing after that, so I left it alone", path)
	}
	key := FreeShortcut(taken, string(old))
	if key == "" {
		return nil, "", fmt.Errorf("every shortcut I tried is already used")
	}
	label := strings.ToUpper(brand.Title[:1]) + brand.Title[1:]
	add := fmt.Sprintf("-- %s\no.bind(%q, %q, %q)", mark, key, label, launch)
	src := strings.TrimRight(string(old), "\n")
	if src != "" {
		src += "\n\n"
	}
	return &Edit{Path: path, Added: add, Result: []byte(src + add + "\n"), Old: old}, key, nil
}

var returns = regexp.MustCompile(`^return\b`)

// ends reports whether a Lua file ends with a return of its own. One inside a
// function does not count: it is indented, and more follows.
func ends(src string) bool {
	last := ""
	for _, l := range strings.Split(src, "\n") {
		if returns.MatchString(l) {
			return true
		}
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "--") {
			last = t
		}
	}
	return returns.MatchString(last)
}

// Undo returns the edits that take out again what setup added, and nothing
// else. A comma that setup had to put after the menu entry before its own
// stays, where it does no harm. There is no edit for a file without such
// lines. An error about one file does not keep the other one from being
// returned.
func Undo() ([]*Edit, error) {
	var out []*Edit
	var problems []error
	for _, f := range []struct {
		path, comment, line string
		blank               bool // setup put an empty line before its own
	}{
		{MenuPath(), "//", fmt.Sprintf("%q:", brand.Name), false},
		{BindingsPath(), "--", launch, true},
	} {
		old, err := os.ReadFile(f.path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			problems = append(problems, err)
			continue
		}
		var keep, gone []string
		lines := strings.Split(string(old), "\n")
		for i := 0; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) != f.comment+" "+mark || i+1 == len(lines) || !strings.Contains(lines[i+1], f.line) {
				keep = append(keep, lines[i])
				continue
			}
			if n := len(keep); f.blank && n > 0 && keep[n-1] == "" {
				keep = keep[:n-1]
			}
			gone = append(gone, lines[i], lines[i+1])
			i++
		}
		if len(gone) == 0 {
			continue
		}
		result := strings.Join(keep, "\n")
		if f.path == MenuPath() {
			// The person may have written more into the entry.
			if _, err := parseMenu(result); err != nil {
				problems = append(problems, fmt.Errorf("taking the entry out of %s would break it, so I left it alone", f.path))
				continue
			}
		}
		out = append(out, &Edit{Path: f.path, Removed: strings.Join(gone, "\n"), Result: []byte(result), Old: old})
	}
	return out, errors.Join(problems...)
}

// target follows links to the file they lead to, which may not exist yet. A
// link into a dotfiles folder has to stay a link.
func target(path string) (string, error) {
	for range 40 {
		if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
			path = filepath.Join(dir, filepath.Base(path))
		}
		to, err := os.Readlink(path)
		if err != nil {
			return path, nil // not a link
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(path), to)
		}
		path = to
	}
	return "", fmt.Errorf("%s is a link that leads in a circle", path)
}

// Apply writes an edit and keeps a copy of the old file next to it. It
// refuses if the file changed since the edit was shown.
func (e *Edit) Apply() (backup string, err error) {
	path, err := target(e.Path)
	if err != nil {
		return "", err
	}
	now, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if string(now) != string(e.Old) {
		return "", fmt.Errorf("%s changed in the meantime, so I left it alone", e.Path)
	}
	perm := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		perm = fi.Mode().Perm()
		backup = fmt.Sprintf("%s.%s-backup-%s", path, brand.Name, time.Now().Format("20060102-150405"))
		if err := os.WriteFile(backup, now, perm); err != nil {
			return "", err
		}
	}
	return backup, config.WriteFile(path, e.Result, perm)
}
