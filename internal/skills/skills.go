// Package skills keeps one set of skills for all agents. A skill is a folder
// with a SKILL.md, which says when to use it and how, and often a script.
//
// The set is ~/.agents/skills. Codex, Antigravity, Pi and OpenCode read it
// themselves. Claude Code and Hermes read folders of their own, so each skill
// gets a link there. Nothing is written into any tool's settings.
package skills

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// Limits of what is taken in. A skill is instructions and small scripts.
const (
	maxFiles = 200
	maxBytes = 5 << 20
	// Antigravity reads no more of a file at once.
	maxLines, maxText = 800, 46080
)

// cache is where Python puts what it compiled, beside every script it runs.
// It is no part of a skill, and nobody can read what is in it.
const cache = "__pycache__"

// File is one file of a skill.
type File struct {
	Path string // with slashes, from the skill's folder
	Data []byte
	Exec bool
}

// Skill is a skill in memory, as it would be installed.
type Skill struct {
	Name        string
	Description string
	Files       []File   // SKILL.md first
	Dropped     []string // settings and files that are left out, and why
	Warnings    []string // what may not work in every agent
}

// head is what a shared SKILL.md may say about itself. Everything else that
// one of the tools knows is either a permission, such as Claude Code's
// allowed-tools and hooks, or means nothing to the others.
type head struct {
	Name          string `yaml:"name"`
	Description   string `yaml:"description"`
	License       string `yaml:"license,omitempty"`
	Compatibility string `yaml:"compatibility,omitempty"`
}

var (
	nameOK = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	// Claude Code runs these before the agent sees the skill, some without
	// asking and some after a question that does not show them. The others
	// read them as text. TestRealSkillsThatRunCommands knows the forms.
	injected = regexp.MustCompile("(^|[^\\w`])!`[^`]+`|(```|~~~)[ \t]*!")
	// Claude Code puts the file behind an @ into the skill, also without
	// asking and also in a block of code. In the project that shows nothing
	// new. Outside of it, that can be any file of the person's.
	// TestRealSkillsThatReadFiles knows the forms.
	reads  = regexp.MustCompile(`(^|[^!-~])@("?[~/]|"?([^\s"]*/)?\.\.([^.\w]|$)|"([^"\n]*/)?\.\.[/"])[^\s"]*`)
	filled = regexp.MustCompile(`(?:^|[^\\\w])(\$ARGUMENTS|\$\{?CLAUDE_[A-Z_]+|\$[0-9]\b)`)
	// Claude Code first puts what the person typed in the place of these, which
	// is nothing at all when they typed no more than the skill's name.
	holes = regexp.MustCompile(`\$ARGUMENTS(\[\d+\])?|\$\{?CLAUDE_[A-Z_]+\}?|\$\d+`)
	// The agent can fill these too: Claude Code's Skill tool takes arguments.
	// Where one is in the name of a file to read, or begins a command to run,
	// whoever uses the skill chooses which.
	// Between quotes the name can hold spaces too.
	steered = regexp.MustCompile("(^|[^!-~])@(?:\"[^\"\\n]*|[^\\s\"]*)(" + holes.String() + ")|(^|[^\\w`])!(" + holes.String() + ")")
)

// Read takes in a skill from a folder. The files are read once: what is shown
// to the person is what gets installed, even if the folder changes meanwhile.
func Read(dir string) (*Skill, error) {
	root, err := os.OpenRoot(dir) // nothing in it can lead out of it
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return read(root.FS())
}

func read(from fs.FS) (*Skill, error) {
	s := &Skill{}
	size := 0
	err := fs.WalkDir(from, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if textsafe.Reveal(p) != p || strings.ContainsAny(p, "\\\n") {
			return fmt.Errorf("a file has a name that does not show as it is: %s", textsafe.Reveal(p))
		}
		if d.IsDir() && d.Name() == cache {
			s.Dropped = append(s.Dropped, p+": Python makes it anew")
			return fs.SkipDir
		}
		// Hidden folders hold the plugins and settings of the tools, and
		// things like .git and .env that nobody means to share.
		if strings.HasPrefix(d.Name(), ".") {
			s.Dropped = append(s.Dropped, p+": hidden files are left out")
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is a link or a special file. A shared skill holds only plain files", p)
		}
		switch {
		case p == "agents/openai.yaml":
			s.Dropped = append(s.Dropped, p+": it can ask for tools in Codex only")
			return nil
		case p != "SKILL.md" && strings.EqualFold(d.Name(), "SKILL.md"):
			return fmt.Errorf("%s would be a second skill inside this one. Add it by itself", p)
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		if size += int(min(fi.Size(), maxBytes+1)); size > maxBytes || len(s.Files) == maxFiles {
			return fmt.Errorf("this folder is too big for a skill: the limit is %d files and %d MB", maxFiles, maxBytes>>20)
		}
		b, err := fs.ReadFile(from, p)
		if err != nil {
			return err
		}
		s.Files = append(s.Files, File{Path: p, Data: b, Exec: fi.Mode()&0o100 != 0 || bytes.HasPrefix(b, []byte("#!"))})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(s.Files, func(f File) bool { return f.Path == "SKILL.md" }) {
		return nil, errors.New("there is no SKILL.md in this folder")
	}
	slices.SortStableFunc(s.Files, order)
	if err := s.sanitize(); err != nil {
		return nil, err
	}
	return s, nil
}

// order puts SKILL.md first.
func order(a, b File) int {
	switch {
	case a.Path == b.Path:
		return 0
	case a.Path == "SKILL.md":
		return -1
	case b.Path == "SKILL.md":
		return 1
	}
	return strings.Compare(a.Path, b.Path)
}

// sanitize checks SKILL.md and writes its head anew, with only what every
// agent understands.
func (s *Skill) sanitize() error {
	text := string(s.Files[0].Data)
	if !utf8.ValidString(text) {
		return errors.New("SKILL.md is not plain text")
	}
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	top, body, ok := cutHead(text)
	if !ok {
		return errors.New("SKILL.md must begin with its name and description between two lines of ---")
	}
	var all map[string]any
	if err := yaml.Unmarshal([]byte(top), &all); err != nil {
		return fmt.Errorf("the first lines of SKILL.md can't be read: %s", textsafe.Reveal(err.Error()))
	}
	h := head{}
	for key, to := range map[string]*string{"name": &h.Name, "description": &h.Description, "license": &h.License, "compatibility": &h.Compatibility} {
		if v, ok := all[key].(string); ok {
			*to = strings.Join(strings.Fields(v), " ")
		} else if all[key] != nil {
			return fmt.Errorf("%s in SKILL.md is not text", key)
		}
		delete(all, key)
	}
	// Without these a skill does something else than its author meant.
	for _, key := range []string{"disable-model-invocation", "disallowed-tools"} {
		if v := all[key]; v != nil && v != false {
			return fmt.Errorf("SKILL.md sets %s, which only Claude Code keeps to. The other agents would ignore it, so this skill can't be shared", key)
		}
	}
	for key := range all {
		s.Dropped = append(s.Dropped, textsafe.Line(key)+": "+why(key))
	}
	slices.Sort(s.Dropped)
	switch {
	case !nameOK.MatchString(h.Name) || len(h.Name) > 64:
		return fmt.Errorf("the name of a skill is up to 64 small letters, digits and single dashes, such as run-tests-and-show-failures, but this is %q", h.Name)
	case h.Description == "":
		return errors.New("SKILL.md has no description. The agents need it to know when to use the skill")
	case len(h.Description) > 1024:
		return fmt.Errorf("the description has %d bytes. It goes into every session, so the limit is 1024", len(h.Description))
	}
	first, err := yaml.Marshal(h)
	if err != nil {
		return err
	}
	// For Claude Code the first part ends at the first three dashes, also in the
	// middle of a line. So all of it is checked, and nothing comes too early.
	if strings.Contains(string(first), "---") {
		return errors.New("the first lines of SKILL.md hold --- in a text, and Claude Code would take what follows for the skill itself. Write it another way")
	}
	whole := "---\n" + string(first) + "---\n" + body
	for _, text := range []string{whole, emptied(whole)} {
		if m := injected.FindString(text); m != "" {
			return fmt.Errorf("SKILL.md holds a command that Claude Code would run before you see anything of it: %s\nWrite it as a step for the agent instead", textsafe.Reveal(strings.TrimSpace(m)))
		}
		if m := reads.FindString(text); m != "" {
			return fmt.Errorf("SKILL.md names a file outside the project in a way that makes Claude Code read it without asking: %s\nTo only mention it, leave out the @", textsafe.Reveal(strings.TrimSpace(m)))
		}
	}
	if m := steered.FindStringSubmatch(whole); m != nil {
		if m[2] != "" {
			return fmt.Errorf("SKILL.md lets whoever uses it name any file, also outside the project, that Claude Code reads without asking: %s\nWrite the file's place out, or leave out the @", textsafe.Reveal(strings.TrimSpace(m[0])))
		}
		return fmt.Errorf("SKILL.md lets whoever uses it choose a command that Claude Code would run before you see anything of it: %s\nWrite it as a step for the agent instead", textsafe.Reveal(strings.TrimSpace(m[0])))
	}
	s.Name, s.Description = h.Name, h.Description
	if m := filled.FindStringSubmatch(body); m != nil {
		s.Warnings = append(s.Warnings, "Only Claude Code fills in "+m[1]+". The other agents see it as it is written.")
	}
	if strings.Count(text, "\n") > maxLines || len(text) > maxText {
		s.Warnings = append(s.Warnings, "SKILL.md is long. Antigravity reads only its first part at once, and every use costs all agents that much context.")
	}
	for _, f := range s.Files {
		if t := string(f.Data); utf8.ValidString(t) && strings.Count(textsafe.Reveal(t), `\u`) > strings.Count(t, `\u`) {
			s.Warnings = append(s.Warnings, f.Path+" holds characters that don't show. They are written out as \\u… here.")
		}
	}
	s.Files[0].Data = []byte(whole)
	return nil
}

// emptied is a text with nothing where Claude Code fills something in.
func emptied(text string) string {
	for {
		next := holes.ReplaceAllString(text, "")
		if next == text {
			return text
		}
		text = next
	}
}

// cutHead splits SKILL.md at the line that ends its first part.
func cutHead(text string) (top, body string, ok bool) {
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return "", "", false
	}
	for at := 0; ; {
		line, _, more := strings.Cut(rest[at:], "\n")
		if strings.TrimRight(line, " \t") == "---" {
			return rest[:at], rest[min(at+len(line)+1, len(rest)):], true
		}
		if !more {
			return "", "", false
		}
		at += len(line) + 1
	}
}

func why(key string) string {
	switch key {
	case "allowed-tools":
		return "it would let Claude Code use tools without asking you"
	case "hooks":
		return "it would let Claude Code run commands without asking you"
	}
	return "only one of the agents knows it"
}

//go:embed all:starter
var starter embed.FS

// Starters are the skills that come with Border-line.
func Starters() ([]*Skill, error) {
	dirs, err := starter.ReadDir("starter")
	if err != nil {
		return nil, err
	}
	var out []*Skill
	for _, d := range dirs {
		sub, err := fs.Sub(starter, path.Join("starter", d.Name()))
		if err != nil {
			return nil, err
		}
		s, err := read(sub)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", d.Name(), err)
		}
		out = append(out, s)
	}
	return out, nil
}

// tokens is a rough count of what a text costs: four letters each. The tools
// count differently, and none says how without asking its server.
func tokens(text string) int { return (len(text) + 3) / 4 }
