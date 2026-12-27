// Package worktree gives each agent its own copy of a git project, so three
// agents never overwrite each other, and brings a chosen result back.
package worktree

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Tree is one agent's copy.
type Tree struct {
	Root   string `json:"root"` // the person's own project
	Path   string `json:"path"` // the copy
	Branch string `json:"branch"`
	Base   string `json:"base"` // the commit it started from
}

func git(dir string, env []string, stdin []byte, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	// Hooks and the file monitor are programs the project can name. harness
	// only needs git's own work, so they stay off.
	args = append([]string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null"}, args...)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(cleanEnv(), append([]string{"GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"}, env...)...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), errors.New(msg)
	}
	return out.String(), nil
}

// cleanEnv drops settings that point git at another repository, which are
// set when harness is started from a git hook.
func cleanEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_PREFIX", "GIT_OBJECT_DIRECTORY", "GIT_EXTERNAL_DIFF":
		default:
			out = append(out, kv)
		}
	}
	return out
}

// Root returns the top folder of the git project dir is in, or "" when there
// is none or it has no commit yet.
func Root(dir string) string {
	out, err := git(dir, nil, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	root := strings.TrimSuffix(out, "\n")
	if _, err := git(root, nil, nil, "rev-parse", "--verify", "-q", "HEAD^{commit}"); err != nil {
		return ""
	}
	return root
}

// Dirty reports whether the project has changes that are not committed.
func Dirty(root string) bool {
	out, err := git(root, nil, nil, "status", "--porcelain")
	return err == nil && strings.TrimSpace(out) != ""
}

// Start returns the commit the copies begin from. When the project has
// changes that are not committed, that is a new commit on no branch that
// holds them, so the agents see what the person sees. The project itself, its
// staging area and its branches are not touched.
func Start(root string) (string, error) {
	head, err := git(root, nil, nil, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	head = strings.TrimSpace(head)
	if !Dirty(root) {
		return head, nil
	}
	tree, err := snapshot(root, head)
	if err != nil {
		return "", err
	}
	return commit(root, tree, head, "Changes that were not committed when the agents started")
}

// commit stores a tree as a commit that is on no branch.
func commit(dir, tree, parent, msg string) (string, error) {
	id := []string{
		"GIT_AUTHOR_NAME=harness", "GIT_AUTHOR_EMAIL=harness@localhost",
		"GIT_COMMITTER_NAME=harness", "GIT_COMMITTER_EMAIL=harness@localhost",
	}
	out, err := git(dir, id, nil, "-c", "commit.gpgSign=false", "commit-tree", tree, "-p", parent, "-m", msg)
	return strings.TrimSpace(out), err
}

// ref keeps the commit that Kept makes, so git does not clean it up.
func (t Tree) ref() string { return "refs/" + t.Branch }

// Kept notes that everything in the copy so far has been brought back to the
// project, so only newer work counts as a change from now on. It returns the
// copy with its new starting point.
func (t Tree) Kept() (Tree, error) {
	tree, err := snapshot(t.Path, t.Base)
	if err != nil {
		return t, err
	}
	head, err := git(t.Path, nil, nil, "rev-parse", "HEAD")
	if err != nil {
		return t, err
	}
	c, err := commit(t.Path, tree, strings.TrimSpace(head), "Brought back to the project")
	if err != nil {
		return t, err
	}
	if _, err := git(t.Root, nil, nil, "update-ref", t.ref(), c); err != nil {
		return t, err
	}
	t.Base = c
	return t, nil
}

// Create makes a copy of the project for one agent, from a commit that Start
// returned.
func Create(root, base, data, session, name string) (Tree, error) {
	sum := sha256.Sum256([]byte(root))
	project := safe(filepath.Base(root)) + "-" + hex.EncodeToString(sum[:4])
	t := Tree{
		Root:   root,
		Path:   filepath.Join(data, "worktrees", project, session, name),
		Branch: "harness/" + session + "/" + name,
		Base:   base,
	}
	if err := os.MkdirAll(filepath.Dir(t.Path), 0o700); err != nil {
		return Tree{}, err
	}
	if _, err := git(root, nil, nil, "worktree", "add", "-b", t.Branch, t.Path, t.Base); err != nil {
		return Tree{}, fmt.Errorf("git could not make a copy for this agent: %w", err)
	}
	return t, nil
}

func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '-'
	}, s)
}

// Exists reports whether the copy is still there.
func (t Tree) Exists() bool {
	fi, err := os.Stat(t.Path)
	return err == nil && fi.IsDir()
}

// Change is what an agent did in its copy.
type Change struct {
	Files []string // "M path", "A path", "D path"
	Patch []byte
	Lines int // added plus removed
}

// Empty reports whether nothing changed.
func (c Change) Empty() bool { return len(c.Files) == 0 }

// snapshot stores a folder's current files as a git tree without touching
// its own staging area. Files that git ignores are left out.
func snapshot(dir, base string) (string, error) {
	f, err := os.CreateTemp("", "harness-index-*")
	if err != nil {
		return "", err
	}
	idx := f.Name()
	f.Close()
	defer os.Remove(idx)
	defer os.Remove(idx + ".lock")
	env := []string{"GIT_INDEX_FILE=" + idx}
	if _, err := git(dir, env, nil, "read-tree", base); err != nil {
		return "", err
	}
	if _, err := git(dir, env, nil, "add", "-A", "--", "."); err != nil {
		return "", err
	}
	out, err := git(dir, env, nil, "write-tree")
	return strings.TrimSpace(out), err
}

// Changes compares the copy with the commit it started from. It includes
// commits the agent made, edits it did not commit, and new files.
func (t Tree) Changes() (Change, error) {
	tree, err := snapshot(t.Path, t.Base)
	if err != nil {
		return Change{}, err
	}
	diff := func(args ...string) (string, error) {
		a := append([]string{"-c", "core.quotePath=false", "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames"}, args...)
		return git(t.Path, nil, nil, append(a, t.Base, tree)...)
	}
	names, err := diff("--name-status", "-z")
	if err != nil {
		return Change{}, err
	}
	var c Change
	parts := strings.Split(strings.TrimSuffix(names, "\x00"), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		c.Files = append(c.Files, parts[i]+" "+parts[i+1])
	}
	if len(c.Files) == 0 {
		return c, nil
	}
	patch, err := diff("--binary", "--full-index")
	if err != nil {
		return Change{}, err
	}
	c.Patch = []byte(patch)
	for _, l := range strings.Split(patch, "\n") {
		if (strings.HasPrefix(l, "+") && !strings.HasPrefix(l, "+++ ")) || (strings.HasPrefix(l, "-") && !strings.HasPrefix(l, "--- ")) {
			c.Lines++
		}
	}
	return c, nil
}

// Apply puts a change into a folder, as edits that are not committed. It is
// all or nothing: if any part does not fit, nothing is written.
func Apply(dir string, c Change) error {
	if c.Empty() {
		return nil
	}
	if _, err := git(dir, nil, c.Patch, "apply", "--check", "--whitespace=nowarn", "-"); err != nil {
		return err
	}
	_, err := git(dir, nil, c.Patch, "apply", "--whitespace=nowarn", "-")
	return err
}

// Commits counts the commits the agent made in its copy.
func (t Tree) Commits() (int, error) {
	out, err := git(t.Path, nil, nil, "rev-list", "--count", t.Base+"..HEAD")
	if err != nil {
		return 0, err
	}
	n := 0
	_, err = fmt.Sscan(out, &n)
	return n, err
}

// Unsaved reports whether removing the copy would lose anything. It says yes
// whenever it is not sure.
func (t Tree) Unsaved() bool {
	if !t.Exists() {
		return false
	}
	c, err := t.Changes()
	if err != nil || !c.Empty() {
		return true
	}
	n, err := t.Commits()
	return err != nil || n > 0
}

// Remove deletes the copy and its branch. Unless force is set it refuses when
// there is anything in it that would be lost.
func (t Tree) Remove(force bool) error {
	if !force && t.Unsaved() {
		return errors.New("this copy has changes in it")
	}
	if t.Exists() {
		// Forced, because files that git ignores (build results) and work that
		// was already brought back would otherwise stop it. What would be lost
		// was checked above.
		if _, err := git(t.Root, nil, nil, "worktree", "remove", "--force", t.Path); err != nil {
			return err
		}
	} else {
		if n, err := git(t.Root, nil, nil, "rev-list", "--count", t.Base+".."+t.Branch); !force && err == nil && strings.TrimSpace(n) != "0" {
			return fmt.Errorf("the folder is gone, but the branch %s still has work in it", t.Branch)
		}
		_, _ = git(t.Root, nil, nil, "worktree", "prune")
	}
	_, _ = git(t.Root, nil, nil, "update-ref", "-d", t.ref())
	// Checked above, or the person said so.
	_, err := git(t.Root, nil, nil, "branch", "-D", t.Branch)
	_ = os.Remove(filepath.Dir(t.Path)) // only if it is empty
	_ = os.Remove(filepath.Dir(filepath.Dir(t.Path)))
	if err != nil && strings.Contains(err.Error(), "not found") {
		return nil
	}
	return err
}
