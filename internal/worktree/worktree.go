// Package worktree gives each agent its own copy of a git project, so three
// agents never overwrite each other, and brings a chosen result back.
//
// Two rules decide everything here: work is never lost without a yes, and
// what git can't tell counts as work.
package worktree

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/blightedodyssey/hack.s/internal/config"
)

// Reasons why a folder can't be copied for each agent.
var (
	ErrNoRepo   = errors.New("this is not a git project")
	ErrNoCommit = errors.New("this git project has no commit yet")
)

// Tree is one agent's copy.
type Tree struct {
	Root   string `json:"root"` // the person's own project
	Path   string `json:"path"` // the copy
	Branch string `json:"branch"`
	Base   string `json:"base"` // the commit that new work is compared with; a keep moves it
	// First is the commit the copy began from. Sessions saved by the first
	// versions don't have it.
	First string `json:"first,omitempty"`
}

// Root returns the top folder of the git project dir is in. The error is
// ErrNoRepo, ErrNoCommit, or what is wrong with git, in plain words.
func Root(dir string) (string, error) {
	if err := checkVersion(); err != nil {
		return "", err
	}
	r := repo{dir: dir}
	out, err := r.ask("rev-parse", "--show-toplevel")
	if err != nil {
		text := err.Error()
		switch {
		case strings.Contains(text, "not a git repository (or any"), strings.Contains(text, "must be run in a work tree"):
			return "", ErrNoRepo
		case strings.Contains(text, "dubious ownership"):
			_, how, _ := strings.Cut(text, "call:")
			return "", fmt.Errorf("this project belongs to another user, so git does not open it. If you trust it, run: %s", strings.TrimSpace(how))
		}
		return "", err
	}
	root := strings.TrimSuffix(out, "\n")
	head, err := r.resolve("HEAD^{commit}")
	if err != nil {
		return "", err
	}
	if head == "" {
		return "", ErrNoCommit
	}
	return root, nil
}

// Ignored reports whether the project ignores this folder. A copy would not
// have it then.
func Ignored(root, dir string) bool {
	_, err := repo{dir: root}.ask("check-ignore", "-q", "--", dir)
	return err == nil
}

// Repos lists the folders in a project that are git repositories of their
// own, such as submodules, and hold something. They are empty in the copies.
func Repos(root string) ([]string, error) {
	r, err := open(root)
	if err != nil {
		return nil, err
	}
	files, err := r.tracked()
	if err != nil {
		return nil, err
	}
	dirs, err := r.nested(files)
	return r.holding(dirs), err
}

// Start returns the commit the copies begin from. When the project has
// changes that are not committed, that is a new commit on no branch that
// holds them, so the agents see what the person sees. The project itself, its
// staging area and its branches are not touched.
func Start(root string) (string, error) {
	r, err := open(root)
	if err != nil {
		return "", err
	}
	head, err := r.resolve("HEAD")
	if err != nil {
		return "", err
	}
	s, err := r.snapshot(head)
	if err != nil {
		return "", fmt.Errorf("the files of this project could not be read: %w", err)
	}
	if old, err := r.resolve(head + "^{tree}"); err != nil || old == s.tree {
		return head, err
	}
	return r.commit(s.tree, "Changes that were not committed when the agents started", head)
}

// prefixes are what the branches of the copies begin with. The second one is
// for projects that have a branch called "harness", because git can't have
// both that and "harness/...".
var prefixes = []string{"harness", "harness-copy"}

// Planned returns the copy that Create would make. A session that is saved
// with it first can find the copy again, whatever happens while it is made.
func Planned(root, base, data, session, name string) Tree {
	prefix := prefixes[0]
	if taken, _ := (repo{dir: root}).resolve("refs/heads/" + prefix); taken != "" {
		prefix = prefixes[1]
	}
	return Tree{
		Root:   root,
		Path:   filepath.Join(real(data), "worktrees", slug(root), session, name),
		Branch: prefix + "/" + session + "/" + name,
		Base:   base,
		First:  base,
	}
}

// InPlaceOf returns the planned copy in the folder of an earlier one. That is
// where the agent looks for its conversation, also after the project moved.
func (t Tree) InPlaceOf(old Tree) Tree {
	at := t
	at.Path = old.Path
	if !at.made() {
		return t
	}
	return at
}

// slug names the folder that holds all copies of one project.
func slug(root string) string {
	sum := sha256.Sum256([]byte(root))
	name := strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '-'
	}, filepath.Base(root))
	return name + "-" + hex.EncodeToString(sum[:4])
}

// real follows the links in a path, as git does. The end of the path does not
// have to exist yet.
func real(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if up := filepath.Dir(p); up != p {
		return filepath.Join(real(up), filepath.Base(p))
	}
	return p
}

// Create makes a copy of the project for one agent, from a commit that Start
// returned. When it fails, it leaves nothing behind.
func Create(root, base, data, session, name string) (Tree, error) {
	return Planned(root, base, data, session, name).Create()
}

// Create makes a planned copy.
func (t Tree) Create() (Tree, error) {
	if both := t.Root + t.Path; !utf8.ValidString(both) || strings.Contains(both, "\n") {
		return Tree{}, fmt.Errorf("the name of a folder in %q can't be saved, so there can't be a copy of it. Rename it to use copies", both)
	}
	r, err := open(t.Root)
	if err != nil {
		return Tree{}, err
	}
	if t.Exists() {
		return Tree{}, fmt.Errorf("there is already something at %s", t.Path)
	}
	// Making this copy may have been cut off before.
	if err := t.Remove(false); err != nil {
		return Tree{}, fmt.Errorf("an earlier copy at %s is in the way: %w", t.Path, err)
	}
	err = os.MkdirAll(t.top(), 0o700)
	if err == nil {
		release := hold(t.top(), syscall.LOCK_SH)
		err = os.MkdirAll(filepath.Dir(t.Path), 0o700)
		if err == nil {
			_, err = r.do("", "worktree", "add", "-b", t.Branch, t.Path, t.Base)
		}
		release()
	}
	if err == nil {
		// Without this, git could clean up the commit after the agent has
		// rewritten its branch.
		_, err = r.do("", "update-ref", t.ref(), t.Base)
	}
	if err != nil {
		_ = t.discard()
		return Tree{}, fmt.Errorf("git could not make a copy for this agent: %w", err)
	}
	return t, nil
}

// top is the folder that all copies are in, by project and then by session.
func (t Tree) top() string { return filepath.Dir(filepath.Dir(filepath.Dir(t.Path))) }

// hold keeps the folders in top as they are while copies are made there
// (LOCK_SH), or waits until none is being made (LOCK_EX). Otherwise removing
// one copy could take away the empty folder that the next one is about to go
// into, also when that is another harness. On a disk without locks, making
// the copy fails and says so.
func hold(top string, how int) (release func()) {
	d, err := os.Open(top)
	if err != nil {
		return func() {}
	}
	for {
		if err = syscall.Flock(int(d.Fd()), how); !errors.Is(err, syscall.EINTR) {
			return func() { _ = d.Close() }
		}
	}
}

// ref protects Base, and through its parents First, from git's clean-up. It
// must not end like the branch, or git takes one for the other.
func (t Tree) ref() string {
	_, name, _ := strings.Cut(t.Branch, "/")
	return "refs/harness/base/" + name
}

// open finds the copy in the project it was made from.
func (t Tree) open() (repo, error) {
	r, err := open(t.Root)
	if err != nil {
		return r, err
	}
	return r.copyAt(t.Path)
}

// Exists reports whether the copy is there. One that git was still making
// when it was stopped is not.
func (t Tree) Exists() bool {
	return isDir(t.Path) && lockedBy(gitFile(t.Path)) != unfinished
}

// Left reports whether anything of the copy is there. Without a folder that
// can still be its branch, when git was stopped or the folder was deleted.
func (t Tree) Left() bool {
	if isDir(t.Path) {
		return true
	}
	r, err := open(t.Root)
	if err != nil {
		return false
	}
	for _, ref := range []string{"refs/heads/" + t.Branch, t.ref()} {
		if at, _ := r.resolve(ref); at != "" {
			return true
		}
	}
	return false
}

// unfinished is the reason git gives for locking a copy it is still making.
const unfinished = "initializing"

// lockedBy returns why git may not remove a copy, from git's folder for it.
func lockedBy(own string) string {
	b, err := os.ReadFile(filepath.Join(own, "locked"))
	if err != nil {
		return ""
	}
	return cmp.Or(strings.TrimSpace(string(b)), "locked")
}

// gitFile returns the folder that the .git file of a copy names, or "".
func gitFile(dir string) string {
	b, _ := os.ReadFile(filepath.Join(dir, ".git"))
	own, _ := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
	return own
}

// Moved connects the copy with its project again, after the person moved the
// project to another folder. A copy that is not there now only gets the new
// name, so that it can be made again.
func (t Tree) Moved(root string) (Tree, error) {
	root, err := Root(root)
	if err != nil {
		return t, err
	}
	moved := t
	moved.Root = root
	if !isDir(t.Path) {
		return moved, nil
	}
	c, err := moved.open()
	if err != nil {
		return t, fmt.Errorf("the copy at %s does not belong to %s: %w", t.Path, root, err)
	}
	// The copy still names the old place. Writing it replaces the file, so a
	// link there is not followed.
	return moved, config.WriteFile(filepath.Join(t.Path, ".git"), []byte("gitdir: "+c.gitDir+"\n"), 0o644)
}

// Strays returns the copies below data that are not among the known ones. One
// that git can't read has no Root.
func Strays(data string, known []Tree) []Tree {
	top := filepath.Join(real(data), "worktrees")
	dirs, _ := fs.Glob(os.DirFS(top), "*/*/*")
	var out []Tree
	for _, d := range dirs {
		path := filepath.Join(top, d)
		if isDir(path) && !slices.ContainsFunc(known, func(t Tree) bool { return t.Path == path }) {
			project, name, _ := strings.Cut(d, "/")
			out = append(out, stray(top, project, name))
		}
	}
	return out
}

// stray asks git about a copy that no session knows. The name is that of the
// session and that of the agent.
func stray(top, project, name string) Tree {
	t := Tree{Path: filepath.Join(top, project, name), Branch: prefixes[0] + "/" + name}
	root := projectOf(t.Path, project)
	r, err := open(root)
	if err == nil {
		_, err = r.copyAt(t.Path)
	}
	if err != nil || within(root, []string{top}) { // no project is in there, but an agent can write there
		return t
	}
	t.Root = root
	t.Base, _ = r.resolve(t.ref())
	for _, p := range prefixes {
		if tip, _ := r.resolve("refs/heads/" + p + "/" + name); tip != "" {
			t.Branch = p + "/" + name
		}
	}
	return t
}

// projectOf finds the project a copy was made from. The copy's .git file
// leads there, but the agent can change it, so the project must also be the
// one that the folder above is named after.
func projectOf(copy, project string) string {
	own := gitFile(copy)
	b, err := os.ReadFile(filepath.Join(own, "commondir"))
	if err != nil {
		return ""
	}
	common := filepath.Join(own, strings.TrimSpace(string(b)))
	roots := []string{filepath.Dir(common)}
	// The project can itself be a second folder of a repository.
	list, _ := os.ReadDir(filepath.Join(common, "worktrees"))
	for _, e := range list {
		roots = append(roots, linked(filepath.Join(common, "worktrees", e.Name())))
	}
	for _, r := range roots {
		if slug(r) == project {
			return r
		}
	}
	return ""
}
