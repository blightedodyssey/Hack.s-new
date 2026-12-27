// Package session remembers what was open, so it can be opened again. Files
// are only readable by the person, because they hold conversations.
package session

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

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
	Mode     string         `json:"mode,omitempty"`
	Used     bool           `json:"used,omitempty"` // the CLI view ran here
	Tree     *worktree.Tree `json:"tree,omitempty"`
	Log      []Entry        `json:"log,omitempty"`
}

// Session is one window of tiles in one folder.
type Session struct {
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
	return &Session{ID: now.Format("20060102-150405-") + string(b[:]), Dir: dir, Created: now, Updated: now}
}

func path(id string) string { return filepath.Join(config.DataDir(), "sessions", id+".json") }

// Save writes the session.
func (s *Session) Save() error {
	s.Updated = time.Now()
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

// Delete forgets the session.
func (s *Session) Delete() error { return os.Remove(path(s.ID)) }

// Worth reports whether there is anything in the session to come back to.
func (s *Session) Worth() bool {
	for _, t := range s.Tiles {
		if t.ID != "" || t.Used || t.Tree != nil || len(t.Log) > 0 {
			return true
		}
	}
	return false
}

// Load reads one session.
func Load(id string) (*Session, error) {
	if !okID.MatchString(id) {
		return nil, errors.New("that is not a session id")
	}
	b, err := os.ReadFile(path(id))
	if err != nil {
		return nil, err
	}
	var s Session
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	s.ID = id
	return &s, nil
}

// List returns every session, newest first.
func List() []*Session {
	files, _ := os.ReadDir(filepath.Join(config.DataDir(), "sessions"))
	var out []*Session
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok {
			continue
		}
		if s, err := Load(id); err == nil {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out
}

// Latest returns the newest session for a folder, or nil.
func Latest(dir string) *Session {
	for _, s := range List() {
		if s.Dir == dir {
			return s
		}
	}
	return nil
}

func trustPath() string { return filepath.Join(config.DataDir(), "trusted.json") }

func trusted() map[string]time.Time {
	m := map[string]time.Time{}
	if b, err := os.ReadFile(trustPath()); err == nil {
		_ = json.Unmarshal(b, &m)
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
