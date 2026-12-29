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
	"regexp"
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
	// ErrNewBranch is for a project where only this branch has none, or where
	// git has lost the last one.
	ErrNewBranch = errors.New("this branch has no commit yet")
	// ErrHome is for one that is mostly there because somebody once typed git init
	// in their home folder.
	ErrHome = errors.New("this git project is the whole home folder")
)

// Tree is one agent's copy. It is part of the file of a session, so a change to
// its fields is a new version of that file, see package session.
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
// ErrNoRepo, ErrNoCommit, ErrNewBranch, or what is wrong with git, in plain words.
// Without a commit there is a folder too.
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
	if head != "" {
		return root, nil
	}
	any, err := r.ask("for-each-ref", "--count=1")
	if err != nil {
		return "", err
	}
	log, err := r.ask("rev-parse", "--path-format=absolute", "--git-path", "logs/HEAD")
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(strings.TrimSuffix(log, "\n")); any != "" || err == nil {
		return root, ErrNewBranch
	}
	return root, ErrNoCommit
}

// TakesHome reports whether copies of a project would have all of the person's home
// folder. Some people keep a few of their settings in git there, and let git ignore
// the rest. That is no problem.
func TakesHome(root string) (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, nil
	}
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	if rel, err := filepath.Rel(root, home); err != nil || !filepath.IsLocal(rel) {
		return false, nil
	}
	r, err := open(root)
	if err != nil {
		return false, err
	}
	fresh, err := r.ask("ls-files", "--others", "--exclude-standard", "--directory", "-z", "--", home)
	if fresh != "" || err != nil {
		return fresh != "", err
	}
	// Before the first commit, "git add ." has made nothing of it safe.
	head, err := r.resolve("HEAD^{commit}")
	if head != "" || err != nil {
		return false, err
	}
	staged, err := r.ask("ls-files", "-z", "--", home)
	return staged != "", err
}

// File is one that the copies of a project without a commit would get.
type File struct {
	Path string // from the top of the project
	Size int64
}

// GoesIn lists what Start would store in such a project, so that the person can
// see it before they say yes.
func GoesIn(root string) ([]File, error) {
	r, err := open(root)
	if err != nil {
		return nil, err
	}
	out, err := r.ask("ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	var files []File
	for p := range strings.SplitSeq(out, "\x00") {
		// Repositories of their own end in a slash, and are not copied.
		if p == "" || strings.HasSuffix(p, "/") {
			continue
		}
		if info, err := os.Lstat(filepath.Join(root, p)); err == nil && !info.IsDir() {
			files = append(files, File{p, info.Size()})
		}
	}
	return files, nil
}

// Begin gives a project its first commit. It is empty: the copies get the files
// all the same, see Start, and nothing that should stay out of git, such as a
// password in a file, gets in. What is staged stays staged. When there is a
// commit by now, nothing happens.
func Begin(dir string) error {
	root, err := Root(dir)
	if err != ErrNoCommit {
		return err
	}
	r, err := open(root)
	if err != nil {
		return err
	}
	tree, err := r.do("", "mktree")
	if err != nil {
		return err
	}
	id, err := r.commit(strings.TrimSpace(tree), "Empty first commit, so that agents can have copies")
	if err != nil {
		return err
	}
	// The zeros mean that the branch must not be there yet.
	_, err = r.do("", "update-ref", "-m", "commit (initial): by Border-line", "HEAD", id, strings.Repeat("0", len(id)))
	if err != nil {
		if _, now := Root(dir); now == nil {
			return nil // another window was faster
		}
	}
	return err
}

// Ignored reports whether the project ignores this folder. A copy would not
// have it then.
func Ignored(root, dir string) bool {
	_, err := repo{dir: root}.ask("check-ignore", "-q", "--", dir)
	return err == nil
}

// NotCopied lists the folders in a project whose files are not in the copies:
// git repositories of their own that hold something, such as submodules, and
// folders that can't be read.
func NotCopied(root string) (repos, unread []string, err error) {
	r, err := open(root)
	if err != nil {
		return nil, nil, err
	}
	files, err := r.tracked()
	if err != nil {
		return nil, nil, err
	}
	dirs, unread, _, err := r.nested(files)
	return r.holding(dirs), unread, err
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
// for projects that have a branch called "borderline", because git can't have
// both that and "borderline/...".
var prefixes = []string{"borderline", "borderline-copy"}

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

var commitID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// In returns the copy in Border-line's data folder, or why it can't be one that
// Border-line made there. What a session file says decides where an agent
// works, and git gets the commits as arguments, so they must not look like
// options. When the data folder has another place than before, for example
// because the home folder was renamed, the copy is in the new one.
func (t Tree) In(data string) (Tree, error) {
	if !t.made() || !commitID.MatchString(t.Base) || t.First != "" && !commitID.MatchString(t.First) {
		return t, errors.New("Border-line does not make such copies")
	}
	at := filepath.Join(real(data), copyName(t.Path))
	switch {
	case samePlace(t.Path, at): // under the name that the agent knows
	case isDir(t.Path) && !isDir(at):
		return t, errors.New("it is outside of Border-line's own folder")
	default:
		t.Path = at
	}
	return t, nil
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

// samePlace reports whether two paths lead to one place, where nothing has to be.
// A person who needs room can move Border-line's folder and leave a link, and
// git only knows where that leads. The last name counts as it is, because an
// agent can put a link in the place of its copy.
func samePlace(a, b string) bool {
	return filepath.Base(a) == filepath.Base(b) && real(filepath.Dir(a)) == real(filepath.Dir(b))
}

// sameCopy is samePlace for a path that git has stored. That can be the one
// from before Border-line's data folder got another place.
func sameCopy(stored, now string) bool {
	return samePlace(stored, now) || !isDir(stored) && copyName(stored) != "" && copyName(stored) == copyName(now)
}

// copyName returns the part of a copy's path that Planned gives it in the data
// folder, or "" when the path is not such a one.
func copyName(p string) string {
	parts := strings.Split(p, "/")
	n := len(parts)
	if n < 5 || filepath.Clean(p) != p || !filepath.IsAbs(p) || parts[n-4] != "worktrees" {
		return ""
	}
	return filepath.Join(parts[n-4:]...)
}

// Create makes a planned copy. When it fails, it leaves nothing behind.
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
	if err := t.Remove(Loss{}); err != nil {
		return Tree{}, fmt.Errorf("an earlier copy at %s is in the way: %w", t.Path, err)
	}
	err = os.MkdirAll(t.top(), 0o700)
	if err == nil {
		release := hold(t.top(), syscall.LOCK_SH)
		err = os.MkdirAll(filepath.Dir(t.Path), 0o700)
		if err == nil {
			var c repo
			if c, err = r.add(t.Path, t.Base, "-b", t.Branch); err == nil {
				err = c.fill()
			}
			if err == nil {
				err = c.finish()
			}
		}
		release()
	}
	if err == nil {
		// Without this, git could clean up the commit after the agent has
		// rewritten its branch.
		var had string
		if had, err = r.note("", moment{files: t.Base}); err == nil {
			err = r.update(refs{t.ref(): t.Base, t.hadRef(): had})
		}
	}
	if err != nil {
		_ = t.discard()
		return Tree{}, err
	}
	return t, nil
}

// add has git add a copy at dir to its list, for start, a commit or a branch.
// It has no files yet, and does not count until finish.
func (r repo) add(dir, start string, options ...string) (repo, error) {
	// git goes on with a reflog that is there, whatever the person has set.
	// Some of the agent's commits are only in that.
	args := append([]string{"-c", "core.logAllRefUpdates=true", "worktree", "add", "--quiet", "--no-checkout", "--lock", "--reason=" + unfinished}, options...)
	release := r.list()
	_, err := r.do("", append(args, dir, start)...)
	release()
	if err != nil {
		return repo{}, err
	}
	return r.copyAt(dir)
}

// list waits until nobody else reads or changes git's list of the copies. git
// has no lock for it. A command that goes through the whole list ends with an
// error when it meets an entry that another one is just writing or deleting.
// Adding and removing a copy do that, and so does all that asks which branch is
// in which copy.
func (r repo) list() (release func()) { return hold(r.common, syscall.LOCK_EX) }

// fill writes the files of a copy that git has locked as unfinished: what is
// staged, or for a new copy the last commit. This can take long, and other
// copies can be made meanwhile.
func (r repo) fill() error {
	// Nobody works in it yet. So this is from a git that was killed here before,
	// and the next one would give up because of it.
	_ = os.Remove(filepath.Join(r.gitDir, "index.lock"))
	args := []string{"checkout-index", "--all", "--force", "--index"}
	if !r.hasIndex() {
		args = []string{"reset", "--hard", "--quiet", "--no-recurse-submodules"}
	}
	_, err := r.do("", args...)
	return err
}

// hasIndex reports whether git knows any file of a copy yet.
func (r repo) hasIndex() bool {
	_, err := os.Stat(filepath.Join(r.gitDir, "index"))
	return !errors.Is(err, fs.ErrNotExist)
}

// finish makes a copy count.
func (r repo) finish() error { return os.Remove(filepath.Join(r.gitDir, "locked")) }

// top is the folder that all copies are in, by project and then by session.
func (t Tree) top() string { return filepath.Dir(filepath.Dir(filepath.Dir(t.Path))) }

// hold keeps the folders in top as they are while copies are made there
// (LOCK_SH), or waits until none is being made (LOCK_EX). Otherwise removing
// one copy could take away the empty folder that the next one is about to go
// into, also when that is another Border-line. On a disk without locks, making
// the copy fails and says so. A keep holds its own folder, see CutOff.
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

// open finds the copy in the project it was made from.
func (t Tree) open() (repo, error) {
	r, err := open(t.Root)
	if err != nil {
		return r, err
	}
	if !isDir(t.Path) {
		return r, fmt.Errorf("the folder of this copy is gone: %s. What was committed in it is still on %s. To make the copy again from there, close Border-line and open this session again", config.Short(t.Path), t.branchIn())
	}
	return r.copyAt(t.Path)
}

func (t Tree) branchIn() string { return "the branch " + t.Branch + " in " + config.Short(t.Root) }

// Where says where the work in the copy is, also when somebody deleted its
// folder.
func (t Tree) Where() string {
	if isDir(t.Path) {
		return config.Short(t.Path)
	}
	return t.branchIn() + " (the folder of the copy is gone)"
}

// Known returns an error when the copy is there, but the project does not
// have it. With ErrUnknown, another project stands where its own one was.
func (t Tree) Known() error {
	if !isDir(t.Path) {
		return nil
	}
	_, err := t.open()
	return err
}

// Again makes the folder of a copy again, after somebody deleted it. All that
// the agent committed or staged is in it. Until it is through, the copy counts as
// one without a folder.
func (t Tree) Again() error {
	r, err := open(t.Root)
	if err != nil {
		return err
	}
	defer hold(t.top(), syscall.LOCK_SH)()
	c, err := r.copyAt(t.Path)
	if err != nil { // git has tidied up, and only the branch is left
		if c, err = r.add(t.Path, t.Branch); err != nil {
			return err
		}
	} else {
		// Until it is finished it does not count, as when git makes one.
		if err := os.WriteFile(filepath.Join(c.gitDir, "locked"), []byte(unfinished), 0o600); err != nil {
			return err
		}
		if err := os.MkdirAll(t.Path, 0o700); err != nil {
			return err
		}
		if err := c.connect(); err != nil {
			return err
		}
	}
	if err := c.fill(); err != nil {
		return err
	}
	if err := t.countAgain(r, c); err != nil {
		return err
	}
	return c.finish()
}

// madeAgain is the message of a starting point after that.
const madeAgain = "The copy was made again"

// countAgain finds the starting point for a copy that git has just written again.
// What was kept or came from another agent, and was never committed, is not in the
// copy any more. It must not look as if the agent had taken it out.
func (t Tree) countAgain(r, c repo) error {
	noting.Lock()
	defer noting.Unlock()
	t, err := t.counts(r)
	if err != nil {
		return err
	}
	s, err := c.snapshot(t.Base)
	if err != nil {
		return err
	}
	had, err := t.had(r)
	if err != nil {
		return err
	}
	again, err := r.note("", moment{files: cmp.Or(t.First, t.Base), at: had[0].at}, moment{files: s.tree})
	if err != nil {
		return err
	}
	if t.First != "" {
		files, err := r.follow(t.First, []moment{{files: s.tree}}, "", t.Base, "")
		if err != nil {
			return err
		}
		if t.Base, err = r.counting(files, madeAgain, t.Base); err != nil {
			return err
		}
	}
	return r.update(refs{t.ref(): t.Base, t.hadRef(): again})
}

// connect writes the file in a copy that leads to its project. Writing it
// replaces the file, so a link there is not followed.
func (r repo) connect() error {
	return config.WriteFile(filepath.Join(r.dir, ".git"), []byte("gitdir: "+r.gitDir+"\n"), 0o644)
}

// Exists reports whether the copy is there. One that git was still making
// when it was stopped is not, also when it had only made the empty folder and
// maybe not even noted that.
func (t Tree) Exists() bool {
	if !isDir(t.Path) {
		return false
	}
	own := gitFile(t.Path)
	if own == "" {
		if r, err := open(t.Root); err == nil {
			c, err := r.copyAt(t.Path)
			if errors.Is(err, ErrUnknown) && !holds(t.Path) {
				return false
			}
			own = c.gitDir
		}
	}
	return lockedBy(own) != unfinished
}

// Left reports whether anything of the copy is there.
func (t Tree) Left() bool { return len(Left([]Tree{t})) > 0 }

// Left returns the copies of which anything is there. Without a folder that
// can still be a branch, when git was stopped or the folder was deleted. git
// is asked once for each project, because old sessions name many copies.
func Left(trees []Tree) []Tree {
	refs := map[string][]string{} // of each project
	var left []Tree
	for _, t := range trees {
		if isDir(t.Path) || isDir(t.aside()) {
			left = append(left, t)
			continue
		}
		have, asked := refs[t.Root]
		if !asked {
			if r, err := open(t.Root); err == nil {
				out, _ := r.ask("for-each-ref", "--format=%(refname)", "refs/borderline/base", "refs/heads/"+prefixes[0], "refs/heads/"+prefixes[1])
				have = strings.Split(out, "\n")
			}
			refs[t.Root] = have
		}
		if slices.Contains(have, "refs/heads/"+t.Branch) || slices.Contains(have, t.ref()) {
			left = append(left, t)
		}
	}
	return left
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
	own, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
	if ok && !filepath.IsAbs(own) { // with worktree.useRelativePaths
		own = filepath.Join(dir, own)
	}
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
	return moved, c.connect() // it still names the old place
}

// Strays returns the copies of a session, or of all with "*", that are not
// among the known ones. One that git can't read has no Root, and one that an
// agent made itself has no Base.
func Strays(data, session string, known []Tree) []Tree {
	top := filepath.Join(real(data), "worktrees")
	dirs, _ := fs.Glob(os.DirFS(top), "*/"+session+"/*")
	var out []Tree
	for _, d := range dirs {
		name := filepath.Base(d)
		if !isDir(filepath.Join(top, d)) || strings.HasPrefix(name, stagePrefix) || strings.HasPrefix(name, rubbishPrefix) {
			continue
		}
		d = strings.TrimSuffix(d, asideEnd)
		path := filepath.Join(top, d)
		if !slices.ContainsFunc(slices.Concat(known, out), func(t Tree) bool { return samePlace(t.Path, path) }) {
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
	at := t.Path
	if !isDir(at) {
		at = t.aside()
	}
	root := projectOf(at, project)
	r, err := open(root)
	if err == nil {
		_, err = r.copyAt(t.Path)
	}
	if err != nil || within(real(root), []string{real(top)}) { // no project is in there, but an agent can write there
		return t
	}
	t.Root = root
	t.Base, _ = r.resolve(t.ref())
	t.First = r.first(t.Base)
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
	// A submodule has its repository in that of the project around it.
	if at, err := (repo{}).ask("config", "--file", filepath.Join(common, "config"), "--get", "core.worktree"); err == nil {
		roots = append(roots, seenFrom(common, strings.TrimSuffix(at, "\n")))
	}
	// The project can itself be a second folder of a repository.
	for _, own := range (repo{common: common}).others() {
		roots = append(roots, linked(own))
	}
	for _, r := range roots {
		if slug(r) == project {
			return r
		}
	}
	return ""
}
