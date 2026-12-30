package toolfiles

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// gitSettings takes in git's own settings for the repository that a folder is in,
// when they make git run a program, and the hooks that git runs. The tools use
// git there, so these belong to what the person is shown, like any other file
// that sets up a tool. top is the top of the repository, or "".
func (l *looker) gitSettings(top string) {
	if top == "" {
		return
	}
	git, err := gitFolder(top)
	if err != nil {
		l.fail(err)
		return
	}
	if git == "" {
		return
	}
	// git takes the settings and hooks that all folders of a repository share
	// from the folder that commondir names, if there is one. The settings of
	// one folder alone stay in its own git folder.
	common, err := commonOf(git)
	if err != nil {
		l.fail(err)
		return
	}
	files := []string{filepath.Join(common, "config"), filepath.Join(git, "config.worktree")}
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
		b, err := readNow(at, maxBytes+1)
		if errors.Is(err, errNotPlain) {
			l.fail(fmt.Errorf("%s: git's settings are not a plain file", at))
			continue
		} else if err != nil {
			l.missing(err)
			continue
		}
		if len(b) > maxBytes {
			l.fail(fmt.Errorf("%s: git's settings are too big to be looked at", at))
			continue
		}
		settings, err := gitConfig(b)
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
	in, err := readDirNow(hooks)
	if errors.Is(err, errNotPlain) {
		l.fail(fmt.Errorf("%s: git's hooks are not in a plain folder", hooks))
		return
	} else if err != nil {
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
// ways to write a setting. It gets what was read here, so it reads the same, and
// reading settings runs no program of theirs.
func gitConfig(content []byte) ([]gitSetting, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "config", "--file", "-", "--no-includes", "--null", "--list")
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "LC_ALL=C"}
	var out, errb bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(content), &out, &errb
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

// gitFolder is the folder in which git keeps what it knows about the repository
// at top, or "" when there is none. The .git there is that folder, or a file
// that names it.
func gitFolder(top string) (string, error) {
	at := filepath.Join(top, ".git")
	fi, err := os.Lstat(at)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", nil
	case err != nil:
		return "", err
	case fi.IsDir():
		return at, nil
	}
	b, err := readNow(at, maxBytes)
	if errors.Is(err, errNotPlain) {
		return "", fmt.Errorf("%s is not a plain file or folder, so git's settings can't be looked at", at)
	} else if err != nil {
		return "", err
	}
	line, ok := strings.CutPrefix(string(b), "gitdir: ")
	if !ok {
		return "", nil
	}
	return from(top, line), nil
}

// commonOf is the folder whose settings and hooks git takes for the one in git:
// the one that its commondir names, or git itself.
func commonOf(git string) (string, error) {
	b, err := readNow(filepath.Join(git, "commondir"), maxBytes)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return git, nil
	case errors.Is(err, errNotPlain):
		return "", fmt.Errorf("%s is not a plain file, so git's settings can't be looked at", filepath.Join(git, "commondir"))
	case err != nil:
		return "", err
	}
	return from(git, string(b)), nil
}

// errNotPlain is a file that is no plain file, or a folder that is none.
var errNotPlain = errors.New("not a plain file")

// readNow reads up to size bytes of a file as it is now. A pipe or a device in
// its place would make the reading wait for ever, or never end, so only a
// plain file is read. Links are followed, as git follows them.
func readNow(at string, size int64) ([]byte, error) {
	f, err := openNow(at, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() {
		return nil, errNotPlain
	}
	return io.ReadAll(io.LimitReader(f, size))
}

// readDirNow lists a folder, and does not wait when something else is there.
func readDirNow(at string) ([]os.DirEntry, error) {
	f, err := openNow(at, syscall.O_DIRECTORY)
	if errors.Is(err, syscall.ENOTDIR) {
		return nil, errNotPlain
	} else if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1)
}

// openNow opens a file for reading without waiting for a writer, as opening a
// pipe would.
func openNow(at string, flags int) (*os.File, error) {
	fd, err := syscall.Open(at, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC|flags, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: at, Err: err}
	}
	return os.NewFile(uintptr(fd), at), nil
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
	// An address of the ext transport is a command that git runs to reach the
	// other repository. A project's settings can allow that transport, and
	// turn an ordinary address into such a one.
	if first == "url" && (key == "insteadof" || key == "pushinsteadof") && isExt(sub) {
		return "when a tool fetches or pushes", extCommand(sub)
	}
	if first == "remote" && (key == "url" || key == "pushurl") && isExt(value) {
		return "when a tool fetches or pushes", extCommand(value)
	}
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
		first == "gpg" && (key == "program" || key == "defaultkeycommand"),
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

// isExt reports whether an address is one of git's ext transport.
func isExt(address string) bool {
	return len(address) >= 5 && strings.EqualFold(address[:5], "ext::")
}

// extCommand is the command of such an address. git writes a space as "% "
// and a % as "%%" there.
func extCommand(address string) string {
	return strings.NewReplacer("% ", " ", "%%", "%").Replace(address[5:])
}

func isBool(v string) bool {
	switch strings.ToLower(v) {
	case "", "true", "false", "yes", "no", "on", "off", "1", "0":
		return true
	}
	return false
}
