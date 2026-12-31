package page

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/config"
)

// Page is one on the shelf. Its versions are files beside what is written here,
// and only the person can read any of it.
type Page struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Form  string `json:"form"`
	Dir   string `json:"dir"`  // the project
	From  string `json:"from"` // what it was made from, in a few words
	// Name is the file or folder that it was made from, and Text what the agent
	// got besides. With them it can be made again.
	Name string `json:"name,omitempty"`
	Text string `json:"text,omitempty"`
	Wish string `json:"wish,omitempty"`
	// ByLead says that the wish and the text are words of the agent that leads.
	ByLead bool `json:"by_lead,omitempty"`

	Versions []Version `json:"versions"`
	Now      int       `json:"now"` // the number of the version that counts
}

// Version is one try of a page.
type Version struct {
	N     int               `json:"n"`
	Made  time.Time         `json:"made"`
	Wrong []string          `json:"wrong,omitempty"`
	Keys  []string          `json:"keys,omitempty"`
	Files map[string]string `json:"files,omitempty"` // see Report
}

// keeps is how many versions of a page stay.
const keeps = 5

var okID = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[a-z0-9]{6}$`)

// ErrGone is for a page that is not on the shelf.
var ErrGone = errors.New("the page is not there any more")

func shelf() string { return filepath.Join(config.DataDir(), "pages") }

// New is a page without a version. It is on the shelf once it has one.
func New(now time.Time) *Page {
	return &Page{ID: now.Format("20060102-150405-") + strings.ToLower(rand.Text()[:6])}
}

func (p *Page) folder() string { return filepath.Join(shelf(), p.ID) }

// Path is the file of a version, as the person opens it.
func (p *Page) Path(n int) string { return filepath.Join(p.folder(), fmt.Sprintf("v%d.html", n)) }

func (p *Page) rawPath(n int) string { return filepath.Join(p.folder(), fmt.Sprintf("v%d.agent", n)) }

// Current is the version that counts.
func (p *Page) Current() Version {
	for _, v := range p.Versions {
		if v.N == p.Now {
			return v
		}
	}
	return Version{}
}

// Add puts a new version on the shelf: what the agent wrote, and the same behind
// the wall. The oldest ones go.
func (p *Page) Add(raw, wrapped []byte, v Version) error {
	v.N = 1
	if n := len(p.Versions); n > 0 {
		v.N = p.Versions[n-1].N + 1
	}
	if err := config.WriteFile(p.rawPath(v.N), raw, 0o600); err != nil {
		return err
	}
	if err := config.WriteFile(p.Path(v.N), wrapped, 0o600); err != nil {
		return err
	}
	was, now := p.Versions, p.Now
	p.Versions, p.Now = append(slices.Clone(was), v), v.N
	var old []Version
	if n := len(p.Versions) - keeps; n > 0 {
		old, p.Versions = p.Versions[:n], p.Versions[n:]
	}
	if err := p.Save(); err != nil {
		p.Versions, p.Now = was, now
		return err
	}
	for _, o := range old {
		_ = os.Remove(p.Path(o.N))
		_ = os.Remove(p.rawPath(o.N))
	}
	return nil
}

// Raw is what the agent wrote for a version.
func (p *Page) Raw(n int) ([]byte, error) { return os.ReadFile(p.rawPath(n)) }

// Save writes what is known about the page.
func (p *Page) Save() error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return config.WriteFile(filepath.Join(p.folder(), "page.json"), b, 0o600)
}

// Load reads one.
func Load(id string) (*Page, error) {
	if !okID.MatchString(id) {
		return nil, ErrGone
	}
	b, err := os.ReadFile(filepath.Join(shelf(), id, "page.json"))
	if err != nil {
		return nil, ErrGone
	}
	var p Page
	if json.Unmarshal(b, &p) != nil || p.ID != id || len(p.Versions) == 0 || p.Current().N == 0 ||
		slices.ContainsFunc(p.Versions, func(v Version) bool { return v.N < 1 }) {
		return nil, errors.New("what is known about the page is damaged")
	}
	return &p, nil
}

// List is the whole shelf, the newest first. One that can't be read is left out.
func List() (all []*Page) {
	dirs, _ := os.ReadDir(shelf())
	for _, d := range dirs {
		if p, err := Load(d.Name()); err == nil {
			all = append(all, p)
		}
	}
	slices.SortFunc(all, func(a, b *Page) int { return b.Current().Made.Compare(a.Current().Made) })
	return all
}

// ErrInUse is for a page that somebody is working on.
var ErrInUse = errors.New("the page is being worked on in another window")

// Hold keeps other windows from throwing the page away until let is called, or
// Border-line ends.
func (p *Page) Hold() (let func(), err error) {
	if !okID.MatchString(p.ID) {
		return nil, ErrGone
	}
	d, err := os.Open(p.folder())
	if err != nil {
		return nil, ErrGone
	}
	if err := syscall.Flock(int(d.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		d.Close()
		return nil, ErrInUse
	}
	return func() { d.Close() }, nil
}

// Drop throws a page away, with all its versions, unless somebody holds it.
func (p *Page) Drop() error {
	let, err := p.Hold()
	if err != nil {
		return err
	}
	defer let()
	return os.RemoveAll(p.folder())
}

// Stale names the files that are not as they were when the page was made.
func (p *Page) Stale() (files []string) {
	read, done := Reader(p.Dir)
	defer done()
	for name, was := range p.Current().Files {
		if text, err := read(name); err != nil || sum(text) != was {
			files = append(files, name)
		}
	}
	slices.Sort(files)
	return files
}

// Reader reads files of a project, and none outside of it, whatever a link says.
// done has to be called after it.
func Reader(dir string) (read func(name string) ([]byte, error), done func()) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return func(string) ([]byte, error) { return nil, err }, func() {}
	}
	return func(name string) ([]byte, error) { return ReadFrom(root, name) }, func() { root.Close() }
}

// ReadFrom reads a plain file that is not too large, or the names in a folder.
// Opening something else, such as a pipe, could wait for ever.
func ReadFrom(root *os.Root, name string) ([]byte, error) {
	name = path.Clean(name)
	fi, err := root.Stat(filepath.FromSlash(name))
	switch {
	case err != nil:
		return nil, err
	case fi.IsDir():
		list, err := fs.ReadDir(root.FS(), name)
		var names []string
		for _, e := range list {
			names = append(names, e.Name())
		}
		return []byte(strings.Join(names, "\n")), err
	case !fi.Mode().IsRegular():
		return nil, fmt.Errorf("%s is no plain file", name)
	case fi.Size() > 2*Largest:
		return nil, fmt.Errorf("%s is too large", name)
	}
	return root.ReadFile(filepath.FromSlash(name))
}
