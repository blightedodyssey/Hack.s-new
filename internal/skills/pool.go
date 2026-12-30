package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
)

// Pool is the folder that holds the shared skills.
func Pool() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".agents", "skills")
}

// ClaudeDir is the only folder where Claude Code looks for the person's skills.
// It follows CLAUDE_CONFIG_DIR as the tools get it, see agents.Folders: a full
// path, and none in the project around the folder that Border-line runs in.
func ClaudeDir() string {
	wd, _ := os.Getwd()
	if d, ok := config.ToolFolder("CLAUDE_CONFIG_DIR", projectAround(wd)); ok {
		return filepath.Join(d, "skills")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude", "skills")
}

// projectAround is the git project that a folder is in, or "". The home folder
// doesn't count, because the person's own settings are there.
func projectAround(dir string) string {
	home, _ := os.UserHomeDir()
	for d := dir; d != ""; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			if d == home {
				return ""
			}
			return d
		}
		if d == filepath.Dir(d) {
			break
		}
	}
	return ""
}

// HermesDir is where Hermes looks for the person's skills, or "" if Hermes was
// never started here. It does not read the set, but follows a link to it.
func HermesDir() string {
	home, _ := os.UserHomeDir()
	at := filepath.Join(home, ".hermes")
	if d := os.Getenv("HERMES_HOME"); d != "" {
		at = config.Expand(d)
	}
	if fi, err := os.Stat(at); err != nil || !fi.IsDir() {
		return ""
	}
	return filepath.Join(at, "skills")
}

// sees is what an agent with a folder of its own sees of a shared skill.
type sees int

const (
	nothing sees = iota
	linked       // through a link, or because both folders are the same
	broken       // a link to a shared skill that is gone
	own          // something else with the same name
)

func seen(name string) sees { return seenIn(ClaudeDir(), name) }

func seenIn(dir, name string) sees {
	if dir == "" {
		return nothing
	}
	at, shared := filepath.Join(dir, name), filepath.Join(Pool(), name)
	if _, err := os.Lstat(at); err != nil {
		return nothing
	}
	if isLink(at, shared) {
		if same(at, shared) {
			return linked
		}
		return broken
	}
	// Another link to the shared one will do, but not one the other way round,
	// from the set to the agent's own.
	_, err := os.Readlink(shared)
	if same(dir, Pool()) || err != nil && same(at, shared) {
		return linked
	}
	return own
}

// Own is where Claude Code has a skill of its own with this name, or "".
func Own(name string) string { return ownIn(ClaudeDir(), name) }

// HermesOwn is the same for Hermes.
func HermesOwn(name string) string { return ownIn(HermesDir(), name) }

func ownIn(dir, name string) string {
	if seenIn(dir, name) != own {
		return ""
	}
	return filepath.Join(dir, name)
}

// manifest says which skills Border-line installed, and what they were.
type manifest map[string]record

type record struct {
	Hash  string    `json:"hash"`
	Added time.Time `json:"added"`
	// The folders where Hermes got a link too, one for each HERMES_HOME. Only
	// there is something else in its place a change, because Hermes comes with
	// skills and writes some itself.
	Hermes []string `json:"hermes_dirs,omitempty"`
	// Own is where the skill went that Claude Code had before this one was
	// shared.
	Own string `json:"own,omitempty"`
}

func manifestPath() string { return filepath.Join(config.DataDir(), "skills.json") }

func load() (manifest, error) {
	b, err := os.ReadFile(manifestPath())
	if errors.Is(err, fs.ErrNotExist) {
		return manifest{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := manifest{}
	err = json.Unmarshal(b, &m)
	if err == nil && m == nil { // the file says null
		err = errors.New("there is no list in it")
	}
	if err != nil {
		return nil, fmt.Errorf("the list of shared skills can't be read: %s: %w", config.Short(manifestPath()), err)
	}
	return m, nil
}

func (m manifest) save() error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFile(manifestPath(), append(b, '\n'), 0o600)
}

func hash(files []File) string {
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintf(h, "%q %t %d\n", f.Path, f.Exec, len(f.Data))
		h.Write(f.Data)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// onDisk is the hash of an installed skill as measure gives it. What Python
// compiled could hide a change, so it is thrown away, but only from a skill
// that is one of the known ones otherwise. Else it may be the person's.
func onDisk(dir string, known ...string) string {
	now, compiled := measure(dir)
	if slices.Contains(known, now) {
		for _, p := range compiled {
			if os.RemoveAll(p) != nil {
				return "" // then it counts
			}
			os.Remove(filepath.Dir(p)) // which fails while more is in it
		}
	}
	return now
}

// measure returns the hash of an installed skill, with every file that is
// there. A file more, a link or anything unreadable makes it a different one.
// What Python compiled does not count, because it comes back when a script
// runs. Those files are returned.
func measure(dir string) (now string, compiled []string) {
	var files []File
	size := int64(0)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Type().IsRegular() && filepath.Ext(p) == ".pyc" && filepath.Base(filepath.Dir(p)) == cache {
			compiled = append(compiled, p)
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		if size += fi.Size(); !d.Type().IsRegular() || size > 2*maxBytes {
			return errors.New("not as installed")
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		files = append(files, File{Path: filepath.ToSlash(rel), Data: b, Exec: fi.Mode()&0o100 != 0})
		return err
	})
	if err != nil {
		return "", nil
	}
	slices.SortStableFunc(files, order)
	return hash(files), compiled
}

// Plan is what adding a skill would do.
type Plan struct {
	*Skill
	Same     bool   // it is installed already, just like this
	Replaces bool   // an older one of Border-line's is moved away
	Edited   bool   // and somebody changed that one after it was added
	Link     bool   // Claude Code gets a link
	Moves    string // what Claude Code has there now, which is moved away for it

	Hermes      bool   // Hermes gets a link
	HermesMoves string // what took the place of an earlier link of ours there, which is moved away
	HermesKeeps string // what Hermes has there of its own, which stays
	HermesReads bool   // Hermes has a link to the whole set, or to all that Claude Code has

	from string
}

// Prepare checks whether a skill from a folder can be added, or a starter
// where from is "". It never takes the place of something Border-line did not
// put there, except when the person shares just that, or when it took the place
// of Border-line's link.
func Prepare(s *Skill, from string) (*Plan, error) {
	m, err := load()
	if err != nil {
		return nil, err
	}
	// The person wants to keep what is there now, but it has another name.
	if was := filepath.Base(from); from != "" && was != s.Name && slices.ContainsFunc([]string{Pool(), ClaudeDir(), HermesDir()}, func(dir string) bool { return same(filepath.Dir(from), dir) }) {
		if _, ours := m[was]; ours {
			return nil, fmt.Errorf("the skill in %[1]s was shared as %[2]s, but calls itself %[3]s now. Change its name back to %[2]s, or copy it to another folder and add it from there", config.Short(from), was, s.Name)
		}
	}
	p := &Plan{Skill: s, from: from}
	at := filepath.Join(Pool(), s.Name)
	r, ours := m[s.Name]
	if _, err := os.Lstat(at); err == nil {
		if !ours {
			return nil, fmt.Errorf("there is already a skill %s in %s. I did not put it there, so I leave it alone", s.Name, config.Short(Pool()))
		}
		want := hash(s.Files)
		now := onDisk(at, want, r.Hash)
		p.Same, p.Edited = now == want, now != r.Hash
		p.Replaces = !p.Same
	}
	switch seen(s.Name) {
	case nothing:
		p.Link = !same(ClaudeDir(), Pool())
	case own:
		p.Link, p.Moves = true, filepath.Join(ClaudeDir(), s.Name)
		if !ours && (from == "" || !same(p.Moves, from)) {
			return nil, fmt.Errorf("Claude Code already has another skill %s in %s. Rename one of them first", s.Name, config.Short(ClaudeDir()))
		}
	}
	dir := HermesDir()
	switch at := filepath.Join(dir, s.Name); seenIn(dir, s.Name) {
	case nothing:
		if dir == "" || same(dir, Pool()) {
			break
		}
		switch at := filed(dir, s.Name); {
		case at == "" && readsAlong(dir):
			p.HermesReads = true
		case at == "":
			p.Hermes = true
		case from != "" && same(at, from) && within(dir, at):
			p.Hermes, p.HermesMoves = true, at
		default:
			p.HermesKeeps = at
		}
	case own:
		if slices.Contains(r.Hermes, dir) || from != "" && same(at, from) {
			p.Hermes, p.HermesMoves = true, at
		} else {
			p.HermesKeeps = at
		}
	}
	return p, nil
}

// filed is where Hermes keeps a skill with this name in a folder for its
// subject, as those that come with it, or "". With two of the same name it
// would use neither. The whole set behind a link is not its own.
func filed(dir, name string) string {
	for _, subject := range subjects(dir) {
		if set(subject) {
			continue
		}
		if _, err := os.Stat(filepath.Join(subject, name, "SKILL.md")); err == nil {
			return filepath.Join(subject, name)
		}
	}
	return ""
}

// subjects are the folders in the one of Hermes, and those in them. Hermes
// follows links, so they can be anywhere. It puts skills away in hidden folders,
// and does not look there.
func subjects(dir string) (all []string) {
	at := []string{dir}
	for range 2 {
		var next []string
		for _, folder := range at {
			found, _ := os.ReadDir(folder)
			for _, e := range found {
				p := filepath.Join(folder, e.Name())
				if fi, err := os.Stat(p); err == nil && fi.IsDir() && !strings.HasPrefix(e.Name(), ".") {
					next = append(next, p)
				}
			}
		}
		all, at = append(all, next...), next
	}
	return all
}

// readsAlong reports whether Hermes has a link to a whole set. Then it finds a
// shared skill there, and a link of its own would be a second one.
func readsAlong(dir string) bool { return slices.ContainsFunc(subjects(dir), set) }

// set reports whether a folder is that of the shared skills, or that of Claude
// Code, which has a link to each.
func set(dir string) bool { return same(dir, Pool()) || same(dir, ClaudeDir()) }

// within reports whether something really lies in a folder. What Hermes only
// has a link to is the person's, so it is never moved.
func within(dir, at string) bool {
	dir, err1 := filepath.EvalSymlinks(dir)
	at, err2 := filepath.EvalSymlinks(at)
	rel, err := filepath.Rel(dir, at)
	return err1 == nil && err2 == nil && err == nil && filepath.IsLocal(rel)
}

// hermesHas reports whether Hermes finds the shared skill.
func hermesHas(name string) bool {
	dir := HermesDir()
	if seenIn(dir, name) == linked {
		return true
	}
	return dir != "" && slices.ContainsFunc(subjects(dir), func(p string) bool { return set(p) && same(filepath.Join(p, name), filepath.Join(Pool(), name)) })
}

// isLink says whether there is a link that leads right to a place, also when
// nothing is there.
func isLink(at, to string) bool {
	is, err := os.Readlink(at)
	return err == nil && is == to
}

func same(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

// Apply installs the skill. What was there before is moved away, not deleted,
// and the folders it went to are returned.
func (p *Plan) Apply() (old []string, err error) {
	err = config.Locked(func() error {
		old, err = p.apply()
		return err
	})
	return old, err
}

func (p *Plan) apply() (old []string, err error) {
	// Something else can have happened while the person was reading.
	if now, err := Prepare(p.Skill, p.from); err != nil {
		return nil, err
	} else if *now != *p {
		return nil, errors.New("the shared skills were changed meanwhile, so nothing was done. Try it again")
	}
	m, err := load()
	if err != nil {
		return nil, err
	}
	// The record comes first. Without one, nobody could remove the skill again
	// or would notice a change to it.
	was, had := m[p.Name]
	links, dir := was.Hermes, HermesDir()
	if p.Hermes || dir != "" && isLink(filepath.Join(dir, p.Name), filepath.Join(Pool(), p.Name)) {
		links = append(slices.DeleteFunc(slices.Clone(links), func(d string) bool { return d == dir }), dir)
	}
	r := record{Hash: hash(p.Files), Added: time.Now().UTC().Truncate(time.Second), Hermes: links, Own: was.Own}
	m[p.Name] = r
	if err := m.save(); err != nil {
		return nil, err
	}
	if old, err = p.install(); err != nil {
		if m[p.Name] = was; !had {
			delete(m, p.Name)
		}
		return old, errors.Join(err, m.save())
	}
	var failed error
	if p.Link {
		to, err := p.link(ClaudeDir(), p.Moves)
		if err != nil {
			failed = fmt.Errorf("Codex and Antigravity have %s now, but Claude Code does not: %w", p.Name, err)
		}
		if to != "" {
			old = append(old, to)
			// A later one only took the place of the link.
			if _, gone := os.Lstat(r.Own); gone != nil {
				r.Own = to
				m[p.Name] = r
				failed = errors.Join(failed, m.save())
			}
		}
	}
	if p.Hermes && seenIn(HermesDir(), p.Name) != linked { // it can be Claude Code's folder too
		its := same(r.Own, p.HermesMoves) // Claude Code had a link to that one
		to, err := p.link(HermesDir(), p.HermesMoves)
		if to != "" {
			old = append(old, to)
			if its && !same(r.Own, to) { // the link leads nowhere now, or to the shared one
				r.Own = to
				m[p.Name] = r
				failed = errors.Join(failed, m.save())
			}
		}
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("Hermes does not have %s: %w", p.Name, err))
		}
	}
	return old, failed
}

// link shows the skill to an agent that looks in a folder of its own, and
// returns where what was there went.
func (p *Plan) link(dir, moves string) (old string, err error) {
	if dir == "" {
		return "", errors.New("its folder is gone")
	}
	if err := makeDir(dir); err != nil {
		return "", err
	}
	if same(dir, Pool()) { // only now, because the set was not there yet
		return "", nil
	}
	if moves != "" {
		if old, err = moveAway(moves); err != nil {
			return old, err
		}
	}
	return old, os.Symlink(filepath.Join(Pool(), p.Name), filepath.Join(dir, p.Name))
}

// makeDir makes a folder, or the one that a link in its place leads to.
func makeDir(dir string) error {
	if to, err := os.Readlink(dir); err == nil {
		if !filepath.IsAbs(to) {
			to = filepath.Dir(dir) + "/" + to // not cleaned: .. counts from the real folder
		}
		dir = to
	}
	return os.MkdirAll(dir, 0o755)
}

// install puts the files where all agents look.
func (p *Plan) install() (old []string, err error) {
	if p.Same {
		return nil, nil
	}
	if err := makeDir(Pool()); err != nil {
		return nil, err
	}
	pool, err := filepath.EvalSymlinks(Pool())
	if err != nil {
		return nil, err
	}
	tmp, err := build(pool, p.Files)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if p.Replaces {
		to, err := moveAway(filepath.Join(Pool(), p.Name))
		if to != "" {
			old = append(old, to)
		}
		if err != nil {
			return old, err
		}
	}
	// This fails if something came there meanwhile.
	return old, os.Rename(tmp, filepath.Join(pool, p.Name))
}

// unfinished begins the name of a skill that is not in its place yet.
const unfinished = "." + brand.Name + "-skill-"

// build writes a skill into the set, under a name that is not its own yet. It
// is made beside the set, so no agent sees half of one. If that folder can't be
// used or is on another disk, it is made in the set.
func build(pool string, files []File) (string, error) {
	places := []string{filepath.Dir(pool), pool}
	// What is there already is from a Border-line that was killed, because of
	// the lock.
	for _, dir := range places {
		left, _ := os.ReadDir(dir)
		for _, d := range left {
			if strings.HasPrefix(d.Name(), unfinished) {
				os.RemoveAll(filepath.Join(dir, d.Name()))
			}
		}
	}
	var err error
	for _, dir := range places {
		var tmp string
		if tmp, err = os.MkdirTemp(dir, unfinished); err != nil {
			continue
		}
		in := filepath.Join(pool, filepath.Base(tmp))
		if err = write(tmp, files); err == nil && in != tmp {
			err = rename(tmp, in)
		}
		if err == nil {
			return in, nil
		}
		os.RemoveAll(tmp)
	}
	return "", err
}

func write(dir string, files []File) error {
	if err := os.Chmod(dir, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		to := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		perm := os.FileMode(0o644)
		if f.Exec {
			perm = 0o755
		}
		if err := os.WriteFile(to, f.Data, perm); err != nil {
			return err
		}
		if err := os.Chmod(to, perm); err != nil { // whatever the umask says
			return err
		}
	}
	return nil
}

// Tests put others in their place.
var rename, removeAll, copyAll = os.Rename, os.RemoveAll, copyTree

// moveAway takes a skill away from the agents and keeps it in Border-line's own
// folder. It can fail and still return a place. Then all of the skill is there,
// and a part of it still where it was.
func moveAway(from string) (string, error) {
	dir := filepath.Join(config.DataDir(), "removed-skills")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	base := filepath.Join(dir, filepath.Base(from)+"-"+time.Now().Format("20060102-150405"))
	to := base
	for n := 2; ; n++ {
		if _, err := os.Lstat(to); errors.Is(err, fs.ErrNotExist) {
			break
		}
		to = fmt.Sprintf("%s-%d", base, n)
	}
	if link, err := os.Readlink(from); err == nil {
		if !filepath.IsAbs(link) { // it counts from where it is
			here, err := filepath.EvalSymlinks(filepath.Dir(from))
			if err != nil {
				return "", err
			}
			link = filepath.Join(here, link)
		}
		if err := os.Symlink(link, to); err != nil {
			return "", err
		}
		if err := os.Remove(from); err != nil {
			return "", errors.Join(err, os.Remove(to))
		}
		return to, nil
	}
	err := rename(from, to)
	if errors.Is(err, syscall.EXDEV) { // another disk
		if err = copyAll(from, to); err == nil {
			return to, removeAll(from)
		}
		err = errors.Join(err, os.RemoveAll(to))
	}
	if err != nil {
		return "", err
	}
	return to, nil
}

// copyTree copies whatever somebody made of a skill. os.CopyFS stops at names
// that are not UTF-8, and at pipes and the like. Those hold nothing, so they are
// left out.
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		at := to + strings.TrimPrefix(p, from)
		fi, err := d.Info()
		if err != nil {
			return err
		}
		switch d.Type() {
		case fs.ModeDir:
			return os.Mkdir(at, 0o700|fi.Mode().Perm())
		case fs.ModeSymlink:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, at)
		case 0:
			return copyFile(p, at, fi.Mode().Perm())
		}
		return nil
	})
}

func copyFile(from, to string, perm fs.FileMode) error {
	r, err := os.Open(from)
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	return errors.Join(err, w.Close())
}

// Before is where the skill is that Claude Code had before the shared one, or
// "".
func Before(name string) string {
	m, err := load()
	if err != nil {
		return ""
	}
	if _, err := os.Lstat(m[name].Own); err != nil {
		return ""
	}
	return m[name].Own
}

// Remove takes a skill out that Border-line added, with the links to it. The
// folder is moved to where it returns.
func Remove(name string) (old string, err error) {
	err = config.Locked(func() error {
		old, err = remove(name)
		return err
	})
	return old, err
}

// removeLink is there for tests, which run as root in some places.
var removeLink = os.Remove

func remove(name string) (old string, err error) {
	m, err := load()
	if err != nil {
		return "", err
	}
	r, ours := m[name]
	if !ours {
		return "", fmt.Errorf("%q is not one of the skills that were added here", name)
	}
	at := filepath.Join(Pool(), name)
	var links []string
	for _, dir := range append([]string{ClaudeDir(), HermesDir()}, r.Hermes...) {
		link := filepath.Join(dir, name)
		if _, err := os.Readlink(link); dir != "" && err == nil && !same(dir, Pool()) && seenIn(dir, name) != own && !slices.Contains(links, link) {
			links = append(links, link)
		}
	}
	if _, err := os.Lstat(at); err == nil {
		if old, err = moveAway(at); err != nil {
			return old, err
		}
	}
	var failed error
	for _, link := range links {
		// Two can be the same place, through a link between the folders. One that
		// stays leads nowhere, so the skill is forgotten all the same.
		if err := removeLink(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = errors.Join(failed, fmt.Errorf("the skill is not shared any more, but its link is still there: %w", err))
		}
	}
	delete(m, name)
	return old, errors.Join(m.save(), failed)
}

// Entry is one skill as the agents see it.
type Entry struct {
	Name, Description string
	Ours              bool // added by Border-line
	Gone              bool // added by Border-line, but not there any more
	Changed           bool // not what it was when it was added
	Swapped           bool // Claude Code sees something else in place of the link it had
	New               bool // came since Changed last looked, and not from Border-line
	Claude            bool // Claude Code sees one with this name too
	Hermes            bool // Hermes sees the shared one too
	HermesSwapped     bool // Hermes sees something else in place of the link it had
	Tokens            int  // roughly what listing it costs a session
}

// List is every skill in the set, and those Border-line added that are gone. It
// throws away what Python compiled.
func List() ([]Entry, error) { return list(onDisk) }

// Look is List for somebody who only looks: it changes nothing.
func Look() ([]Entry, error) {
	return list(func(dir string, _ ...string) string {
		now, _ := measure(dir)
		return now
	})
}

func list(onDisk func(dir string, known ...string) string) ([]Entry, error) {
	m, err := load()
	if err != nil {
		return nil, err
	}
	dirs, err := os.ReadDir(Pool())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var names []string
	known := map[string]bool{real(Pool()): true}
	for _, d := range dirs {
		known[real(filepath.Join(Pool(), d.Name()))] = true
	}
	for _, d := range dirs {
		if strings.HasPrefix(d.Name(), unfinished) {
			continue
		}
		names = append(names, d.Name())
		if _, ours := m[d.Name()]; !ours {
			names = append(names, further(d.Name(), known)...)
		}
	}
	var out []Entry
	for _, name := range names {
		at := filepath.Join(Pool(), name)
		r, ours := m[name]
		text, err := peek(filepath.Join(at, "SKILL.md"))
		if err != nil && !ours {
			continue // not a skill
		}
		e := Entry{Name: name, Ours: ours, Claude: seen(name) != nothing, Hermes: hermesHas(name)}
		if s, err := read(os.DirFS(at)); err == nil {
			e.Description = s.Description
		}
		if ours {
			e.Changed = onDisk(at, r.Hash) != r.Hash
			e.Swapped = Own(e.Name) != ""
			e.HermesSwapped = slices.Contains(r.Hermes, HermesDir()) && HermesOwn(e.Name) != ""
			delete(m, e.Name)
		}
		top, _, _ := cutHead(text)
		e.Tokens = tokens(top)
		out = append(out, e)
	}
	for name, r := range m {
		mine := Own(name) != ""
		out = append(out, Entry{Name: name, Ours: true, Gone: true, Claude: mine, Swapped: mine, HermesSwapped: slices.Contains(r.Hermes, HermesDir()) && HermesOwn(name) != ""})
	}
	slices.SortFunc(out, func(a, b Entry) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// real is where a path leads when all links are followed.
func real(at string) string {
	to, err := filepath.EvalSymlinks(at)
	if err != nil {
		return at
	}
	return to
}

// further lists the folders below one of the set. Codex takes skills from them
// too: six folders down and through links, but not from hidden ones, and from no
// more than 2000. A skill that Border-line added is compared as a whole. known
// are the folders that are listed already, which a link can lead back to.
func further(name string, known map[string]bool) (all []string) {
	if strings.HasPrefix(name, ".") {
		return nil
	}
	all = []string{name}
	for i := 0; i < len(all) && len(all) < 2000; i++ {
		if strings.Count(all[i], "/") == 5 {
			continue
		}
		dirs, _ := os.ReadDir(filepath.Join(Pool(), all[i]))
		for _, d := range dirs {
			sub := all[i] + "/" + d.Name()
			at := filepath.Join(Pool(), sub)
			if fi, err := os.Stat(at); err != nil || !fi.IsDir() || strings.HasPrefix(d.Name(), ".") || known[real(at)] {
				continue
			}
			known[real(at)] = true
			all = append(all, sub)
		}
	}
	return all[1:]
}

// peek reads a text that anyone could have put there. A pipe would let it wait
// forever, and a device never ends.
func peek(path string) (string, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil {
		return "", err
	} else if !fi.Mode().IsRegular() {
		return "", errors.New("not a plain file")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxBytes))
	return string(b), err
}

// Changed are the skills that are not what the person agreed to any more, and
// those that somebody else put there, until the person has agreed to start the
// agents with them. Then agreed has to be called. An agent can write to these
// folders, and what it writes there instructs the others.
func Changed() (list []Entry, agreed func() error, err error) {
	list, err = List()
	agreed = func() error { return nil }
	if err == nil {
		agreed, err = markNew(list)
	}
	return slices.DeleteFunc(list, func(e Entry) bool { return !e.Changed && !e.Swapped && !e.HermesSwapped && !e.New }), agreed, err
}

// markNew finds the skills that Border-line did not add and that were not there
// the last time, and returns what notes the names, one in each line. When there is
// no new one, and also the first time, it does that itself.
func markNew(list []Entry) (note func() error, err error) {
	note = func() error { return nil }
	path := filepath.Join(config.DataDir(), "other-skills")
	b, err := os.ReadFile(path)
	first := errors.Is(err, fs.ErrNotExist)
	if err != nil && !first {
		return note, err
	}
	now, known, isNew := "", strings.Split(string(b), "\n"), false
	for i, e := range list {
		if e.Ours {
			continue
		}
		name := fmt.Sprintf("%q", e.Name)
		list[i].New = !first && !slices.Contains(known, name)
		isNew = isNew || list[i].New
		now += name + "\n"
	}
	if !first && now == string(b) {
		return note, nil
	}
	write := func() error { return config.WriteFile(path, []byte(now), 0o600) }
	if isNew {
		return write, nil
	}
	return note, write()
}
