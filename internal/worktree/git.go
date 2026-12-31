package worktree

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/config"
)

// always holds for every git command, whatever the person or the project
// has set.
var always = []string{
	// Programs that a project can name. Border-line only needs git's own work.
	// open and copyAt switch off those that have names of their own.
	"core.fsmonitor=false", "core.hooksPath=/dev/null",
	// Shortcuts that can hide a changed file.
	"core.trustctime=true", "core.checkStat=default", "core.ignoreStat=false",
	// git sets these for a project that was made on a Mac or on Windows. Then
	// readme.md hides README.md, and a link becomes a file with its target.
	"core.ignoreCase=false", "core.symlinks=true",
	// Snapshots work on a copy of the staging area, which must be one file.
	"core.splitIndex=false",
	// Mixed line endings are no reason to stop.
	"core.safecrlf=false",
	// When one side renames a file and the other edits it, the edit follows.
	// Older versions of git do this whatever the setting says.
	"merge.renames=true", "merge.directoryRenames=false", "merge.renormalize=false",
	"core.quotePath=false", "diff.suppressBlankEmpty=false",
	"i18n.commitEncoding=UTF-8", "i18n.logOutputEncoding=UTF-8",
	// What is stored here is the only other copy of somebody's work, so it
	// must survive a power cut.
	"core.fsync=committed,reference", "core.fsyncMethod=batch",
}

// offline keeps git from fetching what a project lacks. It would do so by
// itself, and the project's settings say from where and with which program.
var offline = []string{
	"GIT_NO_LAZY_FETCH=1", // the oldest versions don't know it
	"GIT_ALLOW_PROTOCOL=", // for all of them: there is no way to another repository
}

// foreign are variables that point git at another repository or other settings,
// or change what names and changes mean. Some are set when Border-line is
// started from a hook.
var foreign = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_NAMESPACE",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_QUARANTINE_PATH",
	"GIT_GRAFT_FILE", "GIT_SHALLOW_FILE", "GIT_REPLACE_REF_BASE", "GIT_ATTR_SOURCE",
	"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS",
	"GIT_EXTERNAL_DIFF", "GIT_DIFF_OPTS", "GIT_CONFIG",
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

// git runs one git command and returns what it printed, and which folders it
// left out because it can't read them. It gets a session of its own. So Ctrl+C
// in the terminal does not stop it half way, and nothing that it starts can ask
// something on the terminal, in the middle of the window.
//
// A folder in PATH without its beginning would be one in the copy when git looks for
// git-lfs, and an agent can put a program there. So git doesn't get those.
func git(ctx context.Context, dir string, env []string, stdin string, args ...string) (printed string, unread []string, err error) {
	var all []string
	for _, s := range always {
		all = append(all, "-c", s)
	}
	cmd := exec.CommandContext(ctx, "git", append(all, args...)...)
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return slices.Contains(foreign, k)
	})
	from := slices.DeleteFunc(filepath.SplitList(os.Getenv("PATH")), func(at string) bool { return !filepath.IsAbs(at) })
	cmd.Env = append(cmd.Env, "PATH="+strings.Join(from, ":"))
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	cmd.Env = append(cmd.Env, offline...)
	cmd.Env = append(cmd.Env, env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	switch {
	case err == nil:
		for _, m := range notRead.FindAllStringSubmatch(errb.String(), -1) {
			if m[2] != "No such file or directory" { // it has just been deleted
				unread = append(unread, m[1])
			}
		}
		return out.String(), unread, nil
	case errors.Is(err, exec.ErrNotFound):
		return "", nil, errors.New("git is not installed, or not in your PATH")
	case ctx.Err() != nil:
		return "", nil, errors.New("git did not finish in time")
	}
	return out.String(), nil, &failure{text: cmp.Or(reason(errb.String()), err.Error()), code: cmd.ProcessState.ExitCode()}
}

// notRead finds the warnings about folders. git goes on as if they were empty.
var notRead = regexp.MustCompile(`(?ms)^warning: could not open directory '(.*?)/?': ([^\n]*)$`)

// lacks is said about a project that was cloned with a filter.
const lacks = "git doesn't have all files of this project, and Border-line fetches none. This gets them: git fetch --refetch --no-filter"

// wantedToFetch reports whether git failed because it lacks a file. The oldest versions
// only say what they always do when they may not reach another repository.
func wantedToFetch(said string) bool {
	return strings.Contains(said, "lazy fetching disabled") ||
		strings.Contains(said, "fatal: transport '") && (strings.Contains(said, "unable to read ") || strings.Contains(said, "from promisor remote"))
}

// reason takes the errors out of what git said. There can be one line for
// each file, so it stops after a few.
func reason(said string) string {
	var lines []string
	if wantedToFetch(said) {
		lines = append(lines, lacks)
	}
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

// OldestGit is the first version that has all the copies need.
const OldestGit = "2.40"

// checkVersion reports a git that is too old to make copies and to bring
// their changes back.
func checkVersion() error {
	out, err := repo{}.ask("version")
	if err != nil {
		return err
	}
	var is, needed [2]int
	_, _ = fmt.Sscanf(OldestGit, "%d.%d", &needed[0], &needed[1])
	if n, _ := fmt.Sscanf(out, "git version %d.%d", &is[0], &is[1]); n == 2 && slices.Compare(is[:], needed[:]) < 0 {
		return fmt.Errorf("the copies need git %s or newer, and this is %d.%d", OldestGit, is[0], is[1])
	}
	return nil
}

// repo is a folder and the git repository its files belong to.
type repo struct {
	dir    string
	gitDir string // git's own folder for it
	common string // the same for a project; a copy shares the project's
	copy   bool   // an agent's copy, not a folder of the person
	home   string // for a copy, the folder of the project
	// filtered says that filters are off here which the agent's own git uses.
	filtered bool
	env      []string
	opts     []string // for git, before the command
}

// ask runs a command that only reads.
func (r repo) ask(args ...string) (string, error) {
	out, _, err := r.look(args...)
	return out, err
}

// look is ask for a command that looks into the folders. It also returns those
// that can't be read.
func (r repo) look(args ...string) (out string, unread []string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return git(ctx, r.dir, r.env, "", append(slices.Clip(r.opts), args...)...)
}

// do runs a command that writes. It has no time limit, because stopping it
// half way is worse than waiting.
func (r repo) do(stdin string, args ...string) (string, error) {
	out, _, err := git(context.Background(), r.dir, r.env, stdin, append(slices.Clip(r.opts), args...)...)
	return out, err
}

func (r repo) with(env ...string) repo {
	r.env = append(slices.Clone(r.env), env...)
	return r
}

// set gives git a setting. The option -c would end the name at its first
// equals sign, and the name of a filter can hold one.
func (r repo) set(name, value string) repo {
	env := fmt.Sprintf("BORDERLINE_SETTING_%d", len(r.opts))
	r.opts = append(slices.Clone(r.opts), "--config-env="+name+"="+env)
	return r.with(env + "=" + value)
}

// settings returns git's settings whose name matches.
func (r repo) settings(pattern string) (map[string]string, error) {
	out, err := r.ask("config", "-z", "--get-regexp", pattern)
	if err != nil && code(err) != 1 {
		return nil, err
	}
	found := map[string]string{}
	for s := range strings.SplitSeq(out, "\x00") {
		if name, value, _ := strings.Cut(s, "\n"); name != "" {
			found[name] = value // the last one counts
		}
	}
	return found, nil
}

const (
	hooks   = `^hook\..*\.event$` // git 2.54 and newer, besides the files for core.hooksPath
	filters = `^filter\..*\.(clean|smudge|process|required)$`
)

// helpers are the settings with programs that git-lfs starts, to change a file or to
// fetch it. For some of them it doesn't matter to git-lfs how they are written.
var helpers = regexp.MustCompile(`(?i)^lfs\.(extension|customtransfer)\.|^core\.(sshcommand|askpass)$|^credential\.(.*\.)?helper$`)

// oldestLFS is the first git-lfs that starts no program because of a file in the
// project, or of a line break in a setting.
var oldestLFS = [3]int{3, 8, 1}

// gitLFS are the settings of git-lfs, with all commands that it sets there
// itself. git runs them in a shell, so nothing else may be in them.
var gitLFS = map[string][]string{
	"filter.lfs.clean":    {"git-lfs clean -- %f", "git-lfs clean %f"},
	"filter.lfs.smudge":   {"git-lfs smudge -- %f", "git-lfs smudge %f", "git-lfs smudge --skip -- %f", "git-lfs smudge --skip %f"},
	"filter.lfs.process":  {"git-lfs filter-process", "git-lfs filter-process --skip"},
	"filter.lfs.required": nil, // is no command
}

// isLFS reports whether the filter called lfs is git-lfs, and starts nothing
// that the project names. A project can give that name to any program.
func (r repo) isLFS(set map[string]string) (bool, error) {
	there := false
	for name, commands := range gitLFS {
		is, ok := set[name]
		if ok && commands != nil && !slices.Contains(commands, is) {
			return false, nil
		}
		there = there || ok
	}
	if !there {
		return false, nil
	}
	out, err := r.ask("config", "-z", "--show-scope", "--name-only", "--list")
	if err != nil {
		return false, err
	}
	for list := strings.Split(out, "\x00"); len(list) > 1; list = list[2:] {
		// What the person has set for all projects is their own.
		if scope, name := list[0], list[1]; (scope == "local" || scope == "worktree") && helpers.MatchString(name) {
			return false, nil
		}
	}
	// Not asked in the project, where lfs could be another command of git.
	out, err = repo{dir: "/"}.ask("lfs", "version")
	var is [3]int
	n, _ := fmt.Sscanf(out, "git-lfs/%d.%d.%d", &is[0], &is[1], &is[2])
	return err == nil && n == 3 && slices.Compare(is[:], oldestLFS[:]) >= 0, nil
}

// without empties the settings whose name matches, so that git does not start
// the programs they are about. git-lfs stays, because it is not in the project.
func (r repo) without(pattern string) (repo, error) {
	found, err := r.settings(pattern)
	if err != nil {
		return r, err
	}
	stays, err := r.isLFS(found)
	for name := range found {
		if _, own := gitLFS[name]; !own || !stays {
			r = r.set(name, "")
			r.filtered = r.filtered || strings.HasPrefix(name, "filter.")
		}
	}
	return r, err
}

// open finds the repository of a project.
func open(root string) (repo, error) {
	r, err := found(root)
	if err == nil {
		r, err = r.without(hooks)
	}
	if err != nil {
		return r, err
	}
	// Border-line's own git runs no program that the project names. Filters
	// can't be turned off here, because keep goes by them.
	if name, where, err := r.ownFilter(); err != nil {
		return r, err
	} else if name != "" {
		return r, &FilterError{Setting: name, In: where}
	}
	return r, nil
}

// listing is open for git commands that only list what git keeps, so no filter
// runs and none is needed. It also takes an agent's copy.
func listing(root string) (repo, error) {
	r, err := found(root)
	if err != nil {
		return r, err
	}
	return r.without(hooks + "|" + filters)
}

// found is the repository of a folder, with nothing turned off yet.
func found(root string) (repo, error) {
	if !isProject(root) {
		return repo{}, fmt.Errorf("there is no git project in %s any more", config.Short(root))
	}
	out, err := repo{dir: root}.ask("rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir")
	if err != nil {
		return repo{}, err
	}
	dir, common, _ := strings.Cut(strings.TrimSuffix(out, "\n"), "\n")
	r := repo{dir: root, gitDir: dir, common: common}
	return r.with("GIT_DIR="+dir, "GIT_WORK_TREE="+root), nil
}

// FilterError says that a project's own git settings name a filter program, so
// Border-line makes no copies there and puts nothing into the folder.
type FilterError struct {
	Setting string // such as filter.x.clean
	In      string // the file of the setting, as git says it
}

func (e *FilterError) Error() string {
	return fmt.Sprintf("Border-line makes no copies of this project and puts nothing into it, because %s in the project's own git settings (%s) names a program that git would run. Move that setting to ~/.gitconfig, and it works.", e.Setting, e.In)
}

// ownFilter finds a filter with a program in the project's own git settings,
// with the file that sets it. git-lfs is not one, and neither is what the
// person set for all projects.
func (r repo) ownFilter() (name, where string, err error) {
	out, err := r.ask("config", "-z", "--show-scope", "--show-origin", "--get-regexp", filters)
	if err != nil && code(err) != 1 {
		return "", "", err
	}
	own := map[string]string{}
	for list := strings.Split(out, "\x00"); len(list) > 2; list = list[3:] {
		scope, origin := list[0], list[1]
		setting, _, _ := strings.Cut(list[2], "\n")
		if (scope == "local" || scope == "worktree") && !strings.HasSuffix(setting, ".required") {
			own[setting] = strings.TrimPrefix(origin, "file:")
		}
	}
	if len(own) == 0 {
		return "", "", nil
	}
	all, err := r.settings(filters)
	if err != nil {
		return "", "", err
	}
	lfs, err := r.isLFS(all)
	if err != nil {
		return "", "", err
	}
	names := slices.Sorted(maps.Keys(own))
	for _, n := range names {
		if _, isLFS := gitLFS[n]; !isLFS || !lfs {
			return n, config.Short(own[n]), nil
		}
	}
	return "", "", nil
}

// isProject reports whether the top folder of a git project is there.
func isProject(root string) bool {
	_, err := os.Lstat(filepath.Join(root, ".git"))
	return err == nil && filepath.IsAbs(root)
}

// ErrUnknown means that a project does not have a copy of this name.
var ErrUnknown = errors.New("git does not know this copy any more")

// copyAt finds an agent's copy in the project's own list. The .git file in
// the copy is not asked: the agent can write there, and could name a
// repository whose settings start programs. The project's own filters are off
// too, because they can start a program that is in the project, and here that
// is the agent's version of it.
func (r repo) copyAt(dir string) (repo, error) {
	for _, own := range r.others() {
		at := linked(own)
		if !sameCopy(at, dir) {
			continue
		}
		moved := !samePlace(at, dir)
		if moved {
			// The data folder has another place. After a while git forgets a copy
			// that is not where it looks for it.
			if err := config.WriteFile(filepath.Join(own, "gitdir"), []byte(filepath.Join(dir, ".git")+"\n"), 0o644); err != nil {
				return repo{}, err
			}
		}
		// Asked from the project, because the folder of the copy can be gone.
		c, err := repo{dir: r.dir, gitDir: own, common: r.common, copy: true, home: r.dir}.with("GIT_DIR=" + own).without(hooks + "|" + filters)
		c.dir = dir
		// Projects from Windows have this off. Then git does not see it when
		// an agent makes a file a program.
		c = c.set("core.fileMode", "true").with("GIT_WORK_TREE=" + dir)
		if moved && err == nil {
			err = c.moveLinks(at)
		}
		return c, err
	}
	return repo{}, ErrUnknown
}

// others returns git's own folders for the copies in its list, and for other
// folders of the repository that the person has made.
func (r repo) others() (own []string) {
	list, _ := os.ReadDir(filepath.Join(r.common, "worktrees"))
	for _, e := range list {
		own = append(own, filepath.Join(r.common, "worktrees", e.Name()))
	}
	return own
}

// linked returns the folder that an entry in git's list of copies is for.
func linked(own string) string {
	b, err := os.ReadFile(filepath.Join(own, "gitdir"))
	if err != nil {
		return ""
	}
	return filepath.Dir(seenFrom(own, strings.TrimSpace(string(b))))
}

// seenFrom returns a path that git may have stored relative to a folder.
func seenFrom(dir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(dir, p)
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

// commit stores a tree, or the files of another commit, as a commit that is on
// no branch.
func (r repo) commit(tree, msg string, parents ...string) (string, error) {
	args := []string{"commit-tree", tree + "^{tree}", "-m", msg}
	for i, p := range parents {
		if p != "" && !slices.Contains(parents[:i], p) {
			args = append(args, "-p", p)
		}
	}
	out, err := r.with(
		"GIT_AUTHOR_NAME=Border-line", "GIT_AUTHOR_EMAIL=borderline@localhost",
		"GIT_COMMITTER_NAME=Border-line", "GIT_COMMITTER_EMAIL=borderline@localhost",
	).do("", args...)
	return strings.TrimSpace(out), err
}

// delta is one file that differs between two trees. Modes are git's, and
// all zeros where there is no file.
type delta struct {
	status       byte // A, D, M or T for another kind of file
	path         string
	old, new     string
	oldID, newID string
}

// entry is the old file, as git update-index takes it. Where there was none,
// it takes the new one out.
func (d delta) entry() string { return d.old + " " + d.oldID + "\t" + d.path + "\x00" }

// after is the same for the new file.
func (d delta) after() string { return d.new + " " + d.newID + "\t" + d.path + "\x00" }

const (
	absent  = "000000"
	program = "100755"
	link    = "120000"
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
		ds = append(ds, delta{status: f[4][0], path: parts[i+1], old: f[0], new: f[1], oldID: f[2], newID: f[3]})
	}
	return ds, nil
}

// diff lists the files that differ. Links to repositories of their own are
// left out.
func (r repo) diff(from, to string) ([]delta, error) {
	return raw(r.ask("diff-tree", "-r", "-z", "--raw", "--no-abbrev", "--no-renames", "--ignore-submodules=all", "--end-of-options", from, to))
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
