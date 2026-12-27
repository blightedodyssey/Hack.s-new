// Package session remembers what was open, so it can be opened again. Files
// are only readable by the person, because they hold conversations.
package session

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// Entry is one thing in a tile's log.
type Entry struct {
	Kind   string    `json:"kind"` // you, text, tool, notice, error
	Text   string    `json:"text,omitempty"`
	Output string    `json:"output,omitempty"`
	Diff   string    `json:"diff,omitempty"`
	State  string    `json:"state,omitempty"` // for tools: running, ok, failed
	Nested bool      `json:"nested,omitempty"`
	At     time.Time `json:"at"`
}

// Tile is what is remembered about one tile.
type Tile struct {
	Provider string         `json:"provider"`
	View     string         `json:"view"`
	ID       string         `json:"id,omitempty"` // the tool's own conversation id
	Model    string         `json:"model,omitempty"`
	Used     bool           `json:"used,omitempty"` // the CLI view ran here
	Tree     *worktree.Tree `json:"tree,omitempty"`
	Log      []Entry        `json:"log,omitempty"`
	Waiting  []string       `json:"waiting,omitempty"` // messages that were not sent yet
}

// Empty reports whether nothing was said in the tile.
func (t Tile) Empty() bool {
	return t.ID == "" && !t.Used && len(t.Log) == 0 && len(t.Waiting) == 0
}

// version is the format that this harness writes. Files without a number are
// from before there was one, and read the same.
const version = 1

// Session is one window of tiles in one folder.
type Session struct {
	Version int       `json:"version"`
	ID      string    `json:"id"`
	Dir     string    `json:"dir"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
	Title   string    `json:"title,omitempty"`
	Tiles   []Tile    `json:"tiles"`
}

const maxLog = 400

var okID = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[a-z2-7]{4}$`)

// New starts a session for a folder.
func New(dir string) *Session {
	now := time.Now()
	var b [4]byte
	_, _ = rand.Read(b[:])
	const letters = "abcdefghijklmnopqrstuvwxyz234567"
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return &Session{Version: version, ID: now.Format("20060102-150405-") + string(b[:]), Dir: dir, Created: now, Updated: now}
}

func folder() string { return filepath.Join(config.DataDir(), "sessions") }

func path(id string) string { return filepath.Join(folder(), id+".json") }

// Save writes the session.
func (s *Session) Save() error {
	if !utf8.ValidString(s.Dir) {
		return fmt.Errorf("the name of the folder %q can't be saved. Rename it to open this again later", s.Dir)
	}
	s.Version, s.Updated = version, time.Now()
	c := *s
	c.Tiles = slices.Clone(s.Tiles)
	for i := range c.Tiles {
		if n := len(c.Tiles[i].Log); n > maxLog {
			c.Tiles[i].Log = c.Tiles[i].Log[n-maxLog:]
		}
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return config.WriteFile(path(s.ID), b, 0o600)
}

// Delete forgets the session. Whoever calls it holds the lock, which goes
// with it.
func (s *Session) Delete() error {
	err := os.Remove(path(s.ID))
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		_ = os.Remove(lockPath(s.ID))
	}
	return err
}

// Worth reports whether there is anything in the session to come back to.
func (s *Session) Worth() bool {
	for _, t := range s.Tiles {
		if t.Tree != nil || !t.Empty() {
			return true
		}
	}
	return false
}

var errID = errors.New("that is not a session id")

// Load reads one session.
func Load(id string) (*Session, error) {
	if !okID.MatchString(id) {
		return nil, errID
	}
	b, err := os.ReadFile(path(id))
	if err != nil {
		return nil, err
	}
	// The number first: a newer format can differ in everything else.
	var v struct{ Version int }
	if err := json.Unmarshal(b, &v); err == nil && v.Version > version {
		return nil, errors.New("it was saved by a newer version of harness. Update harness to open it")
	}
	var s Session
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("the file is damaged: %w", err)
	}
	if s.Dir == "" {
		return nil, errors.New("the file is damaged: it names no folder")
	}
	s.ID = id
	return &s, nil
}

// Bad is a session file that can't be read. Its copies can still hold work.
type Bad struct {
	Path string
	Err  error
}

// List returns every session, newest first, and the files it could not read.
func List() ([]*Session, []Bad) {
	files, err := os.ReadDir(folder())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, []Bad{{folder(), err}}
	}
	var out []*Session
	var bad []Bad
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || !okID.MatchString(id) {
			continue // not a file of harness
		}
		s, err := Load(id)
		switch {
		case err == nil:
			out = append(out, s)
		case !errors.Is(err, fs.ErrNotExist): // another window has just deleted it
			bad = append(bad, Bad{path(id), err})
		}
	}
	slices.SortFunc(out, func(a, b *Session) int { return b.Updated.Compare(a.Updated) })
	return out, bad
}

// Latest returns the newest session for a folder, or nil.
func Latest(dir string) *Session {
	list, _ := List()
	for _, s := range list {
		if s.Dir == dir {
			return s
		}
	}
	return nil
}

func trustPath() string { return filepath.Join(config.DataDir(), "trusted.json") }

func trusted() map[string]time.Time {
	var m map[string]time.Time
	b, err := os.ReadFile(trustPath())
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err != nil || m == nil { // also when the file holds null
		return map[string]time.Time{}
	}
	return m
}

// Trusted reports whether the person said they trust this exact folder.
func Trusted(dir string) bool {
	_, ok := trusted()[dir]
	return ok
}

// Trust remembers that the person trusts a folder.
func Trust(dir string) error {
	m := trusted()
	m[dir] = time.Now()
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFile(trustPath(), b, 0o600)
}
