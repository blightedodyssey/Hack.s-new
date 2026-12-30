package toolfiles

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// gitSettings takes in git's own settings for the repository that a folder is in,
// when they make git run a program, and the hooks that git runs. The tools use
// git there, so these belong to what the person is shown, like any other file
// that sets up a tool. top is the top of the repository, or "".
func (l *looker) gitSettings(top string) {
	if top == "" {
		return
	}
	common := ""
	var files []string
	if fi, err := os.Lstat(filepath.Join(top, ".git")); err == nil && fi.IsDir() {
		common = filepath.Join(top, ".git")
		files = append(files, filepath.Join(common, "config"), filepath.Join(common, "config.worktree"))
	} else if git := kept(top); git != "" {
		common = git
		if b, err := os.ReadFile(filepath.Join(git, "commondir")); err == nil {
			common = from(git, string(b))
		}
		files = append(files, filepath.Join(common, "config"), filepath.Join(git, "config.worktree"))
	} else {
		return
	}
	hooks := filepath.Join(common, "hooks")
	seen := map[string]bool{}
	for len(files) > 0 {
		at := filepath.Clean(files[0])
		files = files[1:]
		if seen[at] {
			continue
		}
		if seen[at] = true; len(seen) > 20 {
			l.fail(fmt.Errorf("%s: git's settings include too many other files", at))
			return
		}
		b, err := readUpTo(at, maxBytes+1)
		if err != nil {
			l.missing(err)
			continue
		}
		if len(b) > maxBytes {
			l.fail(fmt.Errorf("%s: git's settings are too big to be looked at", at))
			continue
		}
		settings, err := gitConfig(at)
		if err != nil {
			if !errors.Is(err, exec.ErrNotFound) { // without git, nothing reads them
				l.fail(fmt.Errorf("%s: git can't read these settings: %w", at, err))
			}
			continue
		}
		f := &found{}
		for _, s := range settings {
			what, command := gitRuns(s.name, s.value)
			switch what {
			case "":
			case "include":
				f.say("git also goes by the settings in %s (%s)", s.value, s.name)
				to := s.value
				if rest, ok := strings.CutPrefix(to, "~/"); ok {
					to = filepath.Join(l.home, rest)
				}
				files = append(files, from(filepath.Dir(at), to))
			case "hooks":
				f.say("git runs the hooks in %s (core.hooksPath)", s.value)
				hooks = from(top, s.value)
			default:
				f.say("git runs this %s (%s): %s", what, s.name, s.value)
				if command != "" {
					f.runs(command, "")
				}
			}
		}
		if len(f.says) == 0 {
			continue
		}
		name, err := filepath.Rel(l.dir, at)
		if err != nil {
			continue
		}
		l.keep(File{Name: filepath.ToSlash(name), Hash: Hash(b), Says: f.lines()})
		// git starts the program at the top of the repository.
		all, _ := f.scripts("")
		for _, s := range all {
			if rel, err := filepath.Rel(l.dir, filepath.Join(top, filepath.FromSlash(s))); err == nil {
				l.named = append(l.named, filepath.ToSlash(rel))
			}
		}
	}
	// The hooks run when a tool commits, checks out or merges.
	in, err := os.ReadDir(hooks)
	if err != nil {
		l.missing(err)
		return
	}
	for _, e := range in {
		if strings.HasSuffix(e.Name(), ".sample") || e.IsDir() {
			continue
		}
		if rel, err := filepath.Rel(l.dir, filepath.Join(hooks, e.Name())); err == nil {
			l.named = append(l.named, filepath.ToSlash(rel))
		}
	}
}

type gitSetting struct{ name, value string }

// gitConfig reads one file of git's settings as git itself does, without the
// files that it includes: those are read one by one. Only git knows all of its
// ways to write a setting. Reading settings runs no program of theirs.
func gitConfig(at string) ([]gitSetting, error) {
	cmd := exec.Command("git", "config", "--file", at, "--no-includes", "--null", "--list")
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "LC_ALL=C"}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, err
		}
		return nil, errors.New(strings.TrimSpace(errb.String()))
	}
	var all []gitSetting
	for s := range strings.SplitSeq(out.String(), "\x00") {
		if s == "" {
			continue
		}
		name, value, _ := strings.Cut(s, "\n")
		all = append(all, gitSetting{name, value})
	}
	return all, nil
}

// gitRuns says when a setting of git makes git start a program, and the command,
// or "include" and "hooks" for those two, or "" when it starts nothing. Section
// and key come in small letters, as git lists them.
func gitRuns(name, value string) (what, command string) {
	first, rest, _ := strings.Cut(name, ".")
	sub, key := "", rest
	if i := strings.LastIndex(rest, "."); i >= 0 {
		sub, key = rest[:i], rest[i+1:]
	}
	bang := strings.HasPrefix(value, "!")
	cmd := strings.TrimPrefix(value, "!")
	switch {
	case (first == "include" || first == "includeif") && key == "path":
		return "include", ""
	case first == "core" && key == "hookspath":
		return "hooks", ""
	case first == "core" && key == "fsmonitor":
		if isBool(value) {
			return "", ""
		}
		return "when a tool looks at the files", cmd
	case first == "core" && slices.Contains([]string{"sshcommand", "askpass", "editor", "pager", "gitproxy", "alternaterefscommand"}, key),
		first == "sequence" && key == "editor",
		first == "pager" && !isBool(value),
		first == "diff" && sub == "" && key == "external",
		first == "diff" && sub != "" && (key == "textconv" || key == "command"),
		(first == "difftool" || first == "mergetool") && key == "cmd",
		first == "merge" && sub != "" && key == "driver",
		first == "filter" && sub != "" && slices.Contains([]string{"clean", "smudge", "process"}, key),
		first == "gpg" && key == "program",
		first == "credential" && key == "helper",
		first == "hook" && key == "command",
		first == "alias" && bang,
		first == "submodule" && key == "update" && bang,
		first == "remote" && slices.Contains([]string{"vcs", "receivepack", "uploadpack"}, key),
		first == "uploadpack" && key == "packobjectshook",
		first == "sendemail" && (strings.HasSuffix(key, "cmd") || key == "smtpserver" && strings.HasPrefix(value, "/")),
		first == "tar" && key == "command",
		(first == "browser" || first == "man") && (key == "cmd" || key == "path"),
		first == "web" && key == "browser",
		first == "lfs" && (key == "path" || key == "clean" || key == "smudge"):
		return "when a tool uses git", cmd
	}
	return "", ""
}

func isBool(v string) bool {
	switch strings.ToLower(v) {
	case "", "true", "false", "yes", "no", "on", "off", "1", "0":
		return true
	}
	return false
}
