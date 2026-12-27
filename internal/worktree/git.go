package worktree

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// settings hold for every git command, whatever the person or the project
// has set.
var settings = []string{
	// Programs that a project can name. harness only needs git's own work.
	// Filters stay on, because git-lfs is one.
	"core.fsmonitor=false", "core.hooksPath=/dev/null",
	// Shortcuts that can hide a changed file.
	"core.trustctime=true", "core.checkStat=default",
	// Snapshots work on a copy of the staging area, which must be one file.
	"core.splitIndex=false",
	// Mixed line endings are no reason to stop.
	"core.safecrlf=false",
	// When one side renames a file and the other edits it, the edit follows.
	// Older versions of git do this whatever the setting says.
	"merge.renames=true", "merge.directoryRenames=false", "merge.renormalize=false",
	"core.quotePath=false", "diff.suppressBlankEmpty=false",
	// What is stored here is the only other copy of somebody's work, so it
	// must survive a power cut.
	"core.fsync=committed,reference", "core.fsyncMethod=batch",
}

// foreign are variables that point git at another repository or change what
// names and changes mean. Some are set when harness is started from a hook.
var foreign = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_NAMESPACE",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_QUARANTINE_PATH",
	"GIT_GRAFT_FILE", "GIT_SHALLOW_FILE", "GIT_REPLACE_REF_BASE", "GIT_ATTR_SOURCE",
	"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS",
	"GIT_EXTERNAL_DIFF", "GIT_DIFF_OPTS",
}

// failure is a git command that ended with an error, in git's own words.
type failure struct {
	text string
	code int
}

func (f *failure) Error() string { return f.text }

// code is the exit code of a git command that failed, or 0.
func code(err error) int {
	if f, ok := errors.AsType[*failure](err); ok {
		return f.code
	}
	return 0
}

// git runs one git command and returns what it printed. It gets a process
// group of its own, so Ctrl+C in the terminal does not stop it half way.
func git(ctx context.Context, dir string, env []string, stdin string, args ...string) (string, error) {
	var all []string
	for _, s := range settings {
		all = append(all, "-c", s)
	}
	cmd := exec.CommandContext(ctx, "git", append(all, args...)...)
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return slices.Contains(foreign, k)
	})
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	cmd.Env = append(cmd.Env, env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	switch {
	case err == nil:
		return out.String(), nil
	case errors.Is(err, exec.ErrNotFound):
		return "", errors.New("git is not installed, or not in your PATH")
	case ctx.Err() != nil:
		return "", errors.New("git did not finish in time")
	}
	return out.String(), &failure{text: cmp.Or(reason(errb.String()), err.Error()), code: cmd.ProcessState.ExitCode()}
}

// reason takes the errors out of what git said. There can be one line for
// each file, so it stops after a few.
func reason(said string) string {
	var lines []string
	for l := range strings.Lines(said) {
		if !strings.HasPrefix(l, "warning: ") && !strings.HasPrefix(l, "hint: ") {
			lines = append(lines, strings.TrimSpace(l))
		}
	}
	if len(lines) > 8 {
		lines = append(lines[:7:7], fmt.Sprintf("and %d more lines like this", len(lines)-7))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// checkVersion reports a git that is too old to make copies and to bring
// their changes back.
func checkVersion() error {
	out, err := repo{}.ask("version")
	if err != nil {
		return err
	}
	var major, minor int
	if n, _ := fmt.Sscanf(out, "git version %d.%d", &major, &minor); n == 2 && (major < 2 || major == 2 && minor < 40) {
		return fmt.Errorf("the copies need git 2.40 or newer, and this is %d.%d", major, minor)
	}
	return nil
}

// repo is a folder and the git repository its files belong to.
type repo struct {
	dir    string
	gitDir string // git's own folder for it
	common string // the same for a project; a copy shares the project's
	copy   bool   // an agent's copy, not a folder of the person
	env    []string
}

// ask runs a command that only reads.
func (r repo) ask(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return git(ctx, r.dir, r.env, "", args...)
}

// do runs a command that writes. It has no time limit, because stopping it
// half way is worse than waiting.
func (r repo) do(stdin string, args ...string) (string, error) {
	return git(context.Background(), r.dir, r.env, stdin, args...)
}

func (r repo) with(env ...string) repo {
	r.env = append(slices.Clone(r.env), env...)
	return r
}

// open finds the repository of a project.
func open(root string) (repo, error) {
	if !isDir(root) {
		return repo{}, fmt.Errorf("the folder of the project is gone: %s", root)
	}
	out, err := repo{dir: root}.ask("rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir")
	if err != nil {
		return repo{}, err
	}
	dir, common, _ := strings.Cut(strings.TrimSuffix(out, "\n"), "\n")
	r := repo{dir: root, gitDir: dir, common: common}
	return r.with("GIT_DIR="+dir, "GIT_WORK_TREE="+root), nil
}

var errUnknown = errors.New("git does not know this copy any more")

// copyAt finds an agent's copy in the project's own list. The .git file in
// the copy is not asked: the agent can write there, and could name a
// repository whose settings start programs.
func (r repo) copyAt(dir string) (repo, error) {
	list, _ := os.ReadDir(filepath.Join(r.common, "worktrees"))
	for _, e := range list {
		own := filepath.Join(r.common, "worktrees", e.Name())
		if linked(own) == dir {
			c := repo{dir: dir, gitDir: own, common: r.common, copy: true}
			return c.with("GIT_DIR="+own, "GIT_WORK_TREE="+dir), nil
		}
	}
	return repo{}, errUnknown
}

// linked returns the folder that an entry in git's list of copies is for.
func linked(own string) string {
	b, err := os.ReadFile(filepath.Join(own, "gitdir"))
	if err != nil {
		return ""
	}
	p := strings.TrimSpace(string(b))
	if !filepath.IsAbs(p) {
		p = filepath.Join(own, p)
	}
	return filepath.Dir(p)
}

// resolve returns the id something stands for, or "" when there is no such
// thing.
func (r repo) resolve(name string) (string, error) {
	out, err := r.ask("rev-parse", "-q", "--verify", name)
	if code(err) == 1 {
		return "", nil
	}
	return strings.TrimSpace(out), err
}

// commit stores a tree as a commit that is on no branch.
func (r repo) commit(tree, msg string, parents ...string) (string, error) {
	args := []string{"commit-tree", tree, "-m", msg}
	for i, p := range parents {
		if p != "" && !slices.Contains(parents[:i], p) {
			args = append(args, "-p", p)
		}
	}
	out, err := r.with(
		"GIT_AUTHOR_NAME=harness", "GIT_AUTHOR_EMAIL=harness@localhost",
		"GIT_COMMITTER_NAME=harness", "GIT_COMMITTER_EMAIL=harness@localhost",
	).do("", args...)
	return strings.TrimSpace(out), err
}

// delta is one file that differs between two trees. Modes are git's, and
// all zeros where there is no file.
type delta struct {
	status   byte // A, D, M or T for another kind of file
	path     string
	old, new string
	oldID    string
}

const (
	absent  = "000000"
	program = "100755"
	ownRepo = "160000" // a link to a repository of its own, such as a submodule
)

// raw reads the output of git's --raw -z.
func raw(out string, err error) ([]delta, error) {
	if err != nil {
		return nil, err
	}
	var ds []delta
	parts := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		f := strings.Fields(strings.TrimPrefix(parts[i], ":"))
		if len(f) != 5 {
			return nil, fmt.Errorf("git answered something unexpected: %q", parts[i])
		}
		ds = append(ds, delta{status: f[4][0], path: parts[i+1], old: f[0], new: f[1], oldID: f[2]})
	}
	return ds, nil
}

// diff lists the files that differ. Links to repositories of their own are
// left out.
func (r repo) diff(from, to string) ([]delta, error) {
	return raw(r.ask("diff-tree", "-r", "-z", "--raw", "--no-abbrev", "--no-renames", "--ignore-submodules=all", from, to))
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
