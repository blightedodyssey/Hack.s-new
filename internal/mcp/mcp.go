// Package mcp keeps one list of MCP servers for all agents. Each server is on
// in some projects or everywhere, and off in all others, so a session only
// carries the tools it needs.
//
// Border-line starts no server itself. The list goes to an agent's tool when
// the tool starts, and the tool runs the servers and asks before it uses them.
package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/edit"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// Server is one MCP server: a program on this computer, or an address.
type Server struct {
	Name    string            `json:"-"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	// Pass and Bearer are names of variables. Their values never get into a
	// file or onto a command line: each tool takes them from its environment.
	Pass   []string `json:"pass,omitempty"`
	URL    string   `json:"url,omitempty"`
	Bearer string   `json:"bearer,omitempty"`

	Everywhere bool     `json:"everywhere,omitempty"`
	Projects   []string `json:"projects,omitempty"`
}

// List is all servers by name.
type List map[string]Server

type file struct {
	Servers List `json:"servers"`
}

// listPath is the file with the list.
func listPath() string { return filepath.Join(filepath.Dir(config.Path()), "mcp.json") }

// Load reads the list. A missing file is an empty list, a wrong one an error.
func Load() (List, error) {
	b, err := os.ReadFile(listPath())
	if errors.Is(err, fs.ErrNotExist) {
		return List{}, nil
	}
	if err != nil {
		return nil, err
	}
	bad := func(err error) error {
		return fmt.Errorf("the list of shared MCP servers, %s: %w", config.Short(listPath()), err)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var f *file
	if err := d.Decode(&f); err != nil {
		return nil, bad(err)
	}
	if f == nil { // the file says null
		return nil, bad(errors.New("there is no list in it"))
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, bad(errors.New("there is something after its end"))
	}
	out := List{}
	for name, s := range f.Servers {
		s.Name = name
		if err := s.Check(); err != nil {
			return nil, bad(fmt.Errorf("%s: %w", textsafe.Line(name), err))
		}
		out[name] = s
	}
	return out, nil
}

// Change makes one change to the list as it is now, which can be another one
// than the person was shown before they answered.
func Change(change func(List) error) (l List, err error) {
	err = config.Locked(func() error {
		if l, err = Load(); err != nil {
			return err
		}
		if err := change(l); err != nil {
			return err
		}
		b, err := json.MarshalIndent(file{l}, "", "  ")
		if err != nil {
			return err
		}
		path, err := edit.Follow(listPath())
		if err != nil {
			return err
		}
		return config.WriteFile(path, append(b, '\n'), 0o600)
	})
	return l, err
}

// Folder is where the servers run. In the agent's own folder, the agent could
// put a file there that a server's command then runs, outside the sandbox.
func Folder() string { return filepath.Join(config.DataDir(), "servers") }

// Within is the command that runs a server in Folder, for a tool that has no
// setting for that.
func (s Server) Within() (command string, args []string) {
	return "/usr/bin/env", append([]string{"-C", Folder(), s.Command}, s.Args...)
}

// Everywhere are the servers that are on in every project.
func (l List) Everywhere() []Server {
	return slices.DeleteFunc(l.Sorted(), func(s Server) bool { return !s.Everywhere })
}

// Sorted is the list by name.
func (l List) Sorted() []Server {
	var out []Server
	for _, s := range l {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Server) int { return strings.Compare(a.Name, b.Name) })
	return out
}

var (
	nameOK = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,29}[a-z0-9])?$`)
	varOK  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// Claude Code has servers of its own with these names, and leaves out
	// others that are called the same without a word.
	taken = []string{"claude-code-remote", "claude-device", "claude-in-chrome", "computer-use", "ide", "remote-devices", "workspace"}
)

// These catch the usual ways to write a key where it does not belong. They
// can't catch all of them.
var (
	// secret names a key, perhaps does so only if the value looks like one, and
	// harmless never does.
	secret   = regexp.MustCompile(`(?i)((token|secret|password|passwd|passphrase|pwd|credentials?|authorization|(api|access|auth|private)keys?)|(^|[_.-])(pass|jwt|cookie|bearer|pat)|[_.-]keys?)([_.-]?[0-9]+|[_.-]base)?$`)
	perhaps  = regexp.MustCompile(`(?i)^(x-)?(key|auth)$`)
	harmless = regexp.MustCompile(`(?i)^(no|ask|min|max)[_.-]|(cache|foreign|partition|primary|public|row|sort)[_.-]?keys?$`)
	// noKey is a value that is none, whatever its name says.
	noKey = regexp.MustCompile(`(?i)^(|true|false|yes|no|on|off|none|null|env:\w+|.+\.(crt|env|json|key|pem|toml|txt|ya?ml))$`)
	// known is how the keys of well-known services begin.
	known = regexp.MustCompile(`(^|[^A-Za-z0-9])(gh[opsur]_[A-Za-z0-9]{20}|github_pat_|glpat-|xox[abeprs]-|xapp-[0-9]|(AKIA|ASIA)[A-Z0-9]{16}|AIza[A-Za-z0-9_-]{30}|(hf|npm|ntn|lin_api|[rs]k_(live|test))_[A-Za-z0-9]{20}|tvly-[A-Za-z0-9-]{20}|eyJ[A-Za-z0-9_-]{10,}\.|-----BEGIN|Bearer +[^$ ])|(^|[^A-Za-z0-9-])sk-([A-Za-z_-]*[0-9]){3}[A-Za-z0-9_-]{4}`)

	pair     = regexp.MustCompile(`(?:^|[\s"'{,;&|(])([A-Za-z0-9_.-]+)["']?(?:=|:\s*)["']?([^\s"',;&|)}]+)`)
	carrier  = regexp.MustCompile(`(?i)^--?(e|env|h|headers?)=`)
	address  = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>]+`)
	password = regexp.MustCompile(`://[^/\s@]*:[^/\s@]+@`)
	long     = regexp.MustCompile(`[A-Za-z0-9+]{16,}`)
)

// Check says what is wrong with an entry.
func (s Server) Check() error {
	if !nameOK.MatchString(s.Name) {
		return fmt.Errorf("a name is up to 31 small letters, digits and dashes, but this is %q", s.Name)
	}
	if slices.Contains(taken, s.Name) {
		return fmt.Errorf("Claude Code keeps the name %s for itself", s.Name)
	}
	if s.Name == "borderline" { // the tools that agents start threads with
		return errors.New("Border-line keeps the name Border-line for its own tools")
	}
	if (s.Command == "") == (s.URL == "") {
		return errors.New("a server needs either a command or an address")
	}
	if strings.HasPrefix(s.Command, "-") || strings.Contains(s.Command, "=") || strings.Contains(s.Command, "/") && !filepath.IsAbs(s.Command) {
		return fmt.Errorf("the command %q is neither a name nor a full path", s.Command)
	}
	if name := key(s.Args); name != "" {
		return fmt.Errorf("%s gives the server a key, and every program here can see the arguments of the others. If the server can take it from a variable, set that in your shell and name it with --pass", name)
	}
	texts := append([]string{s.Command, s.URL}, s.Args...)
	for k, v := range s.Env {
		if !varOK.MatchString(k) {
			return fmt.Errorf("%q can't be the name of a variable", k)
		}
		if given(k, v) {
			return fmt.Errorf("%s looks like a password or key. Set it in your shell and name it with --pass %s, so its value is not written down here", k, k)
		}
		if name := key([]string{v}); name != "" {
			return fmt.Errorf("the value of %s holds a key (%s), and would be written down here. Set %[1]s in your shell and name it with --pass %[1]s", k, name)
		}
		texts = append(texts, v)
	}
	for _, t := range texts {
		if textsafe.Reveal(t) != t || strings.ContainsAny(t, "\n") {
			return fmt.Errorf("%s holds characters that don't show", textsafe.Reveal(t))
		}
		// Claude Code would fill these in, and Codex would not.
		if strings.Contains(t, "${") {
			return fmt.Errorf("%s: ${…} is not filled in here. Name the variable with --pass", t)
		}
		if known.MatchString(t) || password.MatchString(t) {
			return errors.New("this holds what looks like a key. Set it in your shell as a variable and name it with --pass or --bearer")
		}
		if name := inAddress(t); name != "" {
			return fmt.Errorf("the address holds a key (%s). Use --bearer with the name of a variable, or a server you can sign in to", name)
		}
	}
	for _, v := range slices.Concat(s.Pass, []string{s.Bearer}) {
		if v != "" && !varOK.MatchString(v) {
			return fmt.Errorf("%q can't be the name of a variable", v)
		}
	}
	for _, p := range s.Projects {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("the project %q is not a full path", p)
		}
	}
	if s.URL == "" {
		if s.Bearer != "" {
			return errors.New("--bearer is for servers with an address")
		}
		return nil
	}
	if len(s.Args)+len(s.Env)+len(s.Pass) > 0 {
		return errors.New("a server with an address takes no command, --env or --pass")
	}
	u, err := url.Parse(s.URL)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%q is not an address", s.URL)
	}
	local := slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return errors.New("an address begins with https://, or with http:// on this computer")
	}
	if u.User != nil || u.Fragment != "" {
		return errors.New("the address holds a name, a password or a part after #")
	}
	return nil
}

// key is the name under which the words of a command give a server a key:
// --api-key VALUE, --token=VALUE, API_KEY=VALUE or X-Api-Key: VALUE. One word
// can hold others, as for sh -c.
func key(words []string) string {
	for i, w := range words {
		w = carrier.ReplaceAllString(w, "")
		if strings.HasPrefix(w, "-") && i+1 < len(words) && !strings.HasPrefix(words[i+1], "-") && given(w, words[i+1]) {
			return w
		}
		for _, m := range pair.FindAllStringSubmatch(w, -1) {
			if given(m[1], m[2]) {
				return m[1]
			}
		}
		if parts := strings.Fields(w); len(parts) > 1 {
			if name := key(parts); name != "" {
				return name
			}
		}
	}
	return ""
}

// inAddress is what gives away a key in one of the addresses in a text.
func inAddress(text string) string {
	for _, a := range address.FindAllString(text, -1) {
		u, err := url.Parse(a)
		if err != nil {
			continue
		}
		if name := u.User.Username(); strings.HasSuffix(u.Scheme, "http") || strings.HasSuffix(u.Scheme, "https") {
			if name != "" && name != "git" {
				return "before the @"
			}
		}
		for k, all := range u.Query() {
			if slices.ContainsFunc(all, func(v string) bool { return given(k, v) }) {
				return k
			}
		}
	}
	return ""
}

// given reports whether a value with this name looks like a key.
func given(name, value string) bool {
	name = strings.TrimLeft(name, "-")
	switch {
	case harmless.MatchString(name), noKey.MatchString(value), isPath(value):
		return false
	case secret.MatchString(name):
		return true
	}
	return perhaps.MatchString(name) && random(strings.NewReplacer("-", "", "_", "").Replace(value), false)
}

// isPath reports whether a value is a file's place, where a key may well be. A
// key can begin with a slash too.
func isPath(v string) bool {
	return (filepath.IsAbs(v) || strings.HasPrefix(v, "~/")) && !random(v, true)
}

// random reports whether no person would write such a text: it is long, and
// mixes letters with digits, or even small ones, capitals and digits.
func random(v string, capitals bool) bool {
	return slices.ContainsFunc(long.FindAllString(v, -1), func(s string) bool {
		var digits, small, big int
		for _, r := range s {
			switch {
			case unicode.IsDigit(r):
				digits++
			case unicode.IsLower(r):
				small++
			case unicode.IsUpper(r):
				big++
			}
		}
		return digits > 1 && small+big > 1 && (!capitals || small > 1 && big > 1)
	})
}

// Project is the folder that stands for a project: the git project around a
// folder, or the folder itself.
func Project(dir string) string {
	p, _ := project(dir)
	return p
}

// Git is the git project around a folder, or "".
func Git(dir string) string {
	if p, git := project(dir); git {
		return p
	}
	return ""
}

func project(dir string) (path string, git bool) {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	for d := dir; ; d = filepath.Dir(d) {
		// A file in a worktree, a folder with a HEAD elsewhere. Codex's sandbox
		// leaves empty ones behind, in /tmp for example.
		at := filepath.Join(d, ".git")
		fi, err := os.Stat(at)
		if err == nil && fi.IsDir() {
			_, err = os.Lstat(filepath.Join(at, "HEAD"))
		}
		if err == nil {
			return d, true
		}
		if d == filepath.Dir(d) {
			return dir, false
		}
	}
}

// In reports whether a server is on for a folder.
func (s Server) In(dir string) bool {
	return s.Everywhere || slices.ContainsFunc(s.Projects, func(p string) bool { return Covers(p, dir) })
}

// Covers reports whether a folder belongs to a project. A git project inside
// another folder is a project of its own.
func Covers(p, dir string) bool {
	here, git := project(dir)
	if git {
		return here == p
	}
	rel, err := filepath.Rel(p, here)
	return err == nil && filepath.IsLocal(rel)
}

// For are the servers that are on in a folder and can start. The others that
// are on come back as reasons.
func (l List) For(dir string, env []string) (on []Server, missing []string) {
	set := func(name string) bool {
		return slices.ContainsFunc(env, func(kv string) bool {
			v, ok := strings.CutPrefix(kv, name+"=")
			return ok && v != ""
		})
	}
	for _, s := range l.Sorted() {
		if !s.In(dir) {
			continue
		}
		need := slices.Concat(s.Pass, []string{s.Bearer})
		if i := slices.IndexFunc(need, func(v string) bool { return v != "" && !set(v) }); i >= 0 {
			missing = append(missing, fmt.Sprintf("The shared MCP server %s is left out: %s is not set where Border-line was started.", s.Name, need[i]))
			continue
		}
		on = append(on, s)
	}
	if len(on) == 0 {
		return nil, missing
	}
	if err := os.MkdirAll(Folder(), 0o700); err != nil {
		return nil, append(missing, "The shared MCP servers are left out, because they have no folder to run in: "+err.Error())
	}
	return on, missing
}
