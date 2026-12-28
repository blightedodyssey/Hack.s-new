// Package session remembers what was open, so it can be opened again. Files
// are only readable by the person, because they hold conversations.
package session

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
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
	Kind   string    `json:"kind"` // you, from (another agent), text, tool, notice, error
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
	Role     string         `json:"role,omitempty"`    // orchestrator, thread, or empty for an agent with a tile of its own
	Thread   *Thread        `json:"thread,omitempty"`
	News     []string       `json:"news,omitempty"` // what harness tells the agent with the next message
}

// Thread is what is remembered about an agent that another one started.
type Thread struct {
	ID    string `json:"id"` // also the name of its copy
	Title string `json:"title"`
	Task  string `json:"task"`
	By    string `json:"by"`             // an agent's key, "orchestrator" or the id of a thread
	From  string `json:"from,omitempty"` // whose files it begins with
	Depth int    `json:"depth"`
	Begun bool   `json:"begun"` // it got its task
	Owes  bool   `json:"owes"`  // it had not reported back

	Stopped bool `json:"stopped,omitempty"` // the person stopped it, so only they can let it go on
}

// Who names whose tile it is.
func (t Tile) Who() string {
	if t.Thread != nil {
		return fmt.Sprintf("%s's thread %s, %s", t.Provider, t.Thread.ID, t.Thread.Title)
	}
	return t.Provider
}

// Empty reports whether nothing was said in the tile. What harness itself
// notes there does not count.
func (t Tile) Empty() bool {
	return t.ID == "" && !t.Used && len(t.Waiting) == 0 && t.Thread == nil &&
		!slices.ContainsFunc(t.Log, func(e Entry) bool { return e.Kind != "notice" && e.Kind != "error" })
}

// These are the formats that this harness writes. Only a session with an
// orchestrator or threads gets the second one, so that an older harness still
// opens all others. Files without a number are from before there was one, and
// read the same.
const (
	version     = 1
	withThreads = 2
)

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

var (
	okID = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[a-z2-7]{4}$`)
	// The tools get their conversation id as an argument, so it must not look
	// like an option.
	okTalk = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)
	// A thread's copy is named after it.
	okThread = regexp.MustCompile(`^t[1-9][0-9]{0,3}$`)
)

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
	if slices.ContainsFunc(s.Tiles, func(t Tile) bool { return t.Role != "" }) {
		s.Version = withThreads
	}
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

// Load reads one session. What would start a tool in another way or in another
// place than harness does is left out: the file can have been edited.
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
	if err := json.Unmarshal(b, &v); err == nil && v.Version > withThreads {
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
	for i := range s.Tiles {
		t := &s.Tiles[i]
		if !okTalk.MatchString(t.ID) {
			t.ID = ""
		}
		if t.Tree != nil && !t.Tree.Below(config.DataDir()) {
			t.Tree = nil
		}
		if t.Thread != nil && !okThread.MatchString(t.Thread.ID) {
			t.Thread = nil
		}
	}
	return &s, nil
}

// Bad is a session file that can't be read. Its copies can still hold work.
type Bad struct {
	Path string
	Err  error
}

// saved returns the ids of all saved sessions, the one written last first.
func saved() ([]string, error) {
	files, err := os.ReadDir(folder())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	at := map[string]time.Time{}
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || !okID.MatchString(id) {
			continue // not a file of harness
		}
		if fi, err := f.Info(); err == nil {
			at[id] = fi.ModTime()
		}
	}
	return slices.SortedFunc(maps.Keys(at), func(a, b string) int { return at[b].Compare(at[a]) }), nil
}

// List returns every session, newest first, and the files it could not read.
func List() ([]*Session, []Bad) {
	ids, err := saved()
	if err != nil {
		return nil, []Bad{{folder(), err}}
	}
	var out []*Session
	var bad []Bad
	for _, id := range ids {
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

// Others returns the sessions that other windows have open. Which ones are
// open comes first, because reading every session can take a while.
func Others(mine string) []*Session {
	ids, _ := saved()
	var out []*Session
	for _, id := range ids {
		if id == mine {
			continue
		}
		held, err := Lock(id)
		held.Release()
		if !errors.Is(err, ErrOpen) {
			continue
		}
		if s, err := Load(id); err == nil {
			out = append(out, s)
		}
	}
	return out
}

// Latest returns the newest session for a folder that has something to come
// back to, or nil. It reads no more files than it has to, because there can be
// hundreds of long ones.
func Latest(dir string) *Session {
	ids, _ := saved()
	for _, id := range ids {
		if s, err := Load(id); err == nil && s.Dir == dir && s.Worth() {
			return s
		}
	}
	return nil
}

// Tidy removes what is left of windows that were killed: files that were only
// half written, and locks without a session.
func Tidy() {
	for _, dir := range []string{config.DataDir(), folder()} {
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			fi, err := f.Info()
			if err == nil && strings.HasPrefix(f.Name(), config.Unfinished) && time.Since(fi.ModTime()) > time.Hour {
				_ = os.Remove(filepath.Join(dir, f.Name()))
			}
			id, ok := strings.CutSuffix(f.Name(), ".lock")
			if !ok {
				continue
			}
			held, err := Lock(id)
			if err != nil {
				continue // a window has just been opened
			}
			if _, err := os.Lstat(path(id)); errors.Is(err, fs.ErrNotExist) {
				_ = os.Remove(lockPath(id))
			}
			held.Release()
		}
	}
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
