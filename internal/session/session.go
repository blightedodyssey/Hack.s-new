// Package session remembers what was open, so it can be opened again. Files
// are only readable by the person, because they hold conversations.
package session

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/blightedodyssey/hack.s/internal/check"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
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
	Provider string `json:"provider"`
	Who      string `json:"who,omitempty"`    // its name in Crew, for the lead and for a task
	Number   int    `json:"number,omitempty"` // among the tiles with the same tool, from 2 on
	Aside    bool   `json:"aside,omitempty"`  // the person has put it aside
	View     string `json:"view"`
	ID       string `json:"id,omitempty"` // the tool's own conversation id
	Model    string `json:"model,omitempty"`
	Used     bool   `json:"used,omitempty"` // the CLI view ran here
	// Direct says that the person wants it to work in their folder itself.
	Direct  bool           `json:"direct,omitempty"`
	Tree    *worktree.Tree `json:"tree,omitempty"`
	Log     []Entry        `json:"log,omitempty"`
	Waiting []string       `json:"waiting,omitempty"` // messages that were not sent yet

	// Dropped says what Load has left out and why, for the person.
	Dropped []string `json:"-"`
}

// Empty reports whether nothing was said in the tile. What Border-line itself
// notes there does not count.
func (t Tile) Empty() bool {
	return t.ID == "" && !t.Used && len(t.Waiting) == 0 && len(t.Dropped) == 0 &&
		!slices.ContainsFunc(t.Log, func(e Entry) bool { return e.Kind != "notice" && e.Kind != "error" })
}

// version is the format that this Border-line writes. It goes up with every
// change to what is saved, worktree.Tree included, also when a field is only
// added. An older Border-line would lose that field when it saves the session
// again, and with a higher number it does not open the file. testdata has a
// session of each version. Files without a number are from before there was
// one, and read the same.
const version = 5

// Session is one window of tiles in one folder.
type Session struct {
	Version int       `json:"version"`
	ID      string    `json:"id"`
	Dir     string    `json:"dir"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
	Title   string    `json:"title,omitempty"`
	Draft   string    `json:"draft,omitempty"` // what was in the prompt and not sent
	Tiles   []Tile    `json:"tiles"`
	// Lead marks the orchestrator's window, and names the agent that leads it.
	Lead string `json:"lead,omitempty"`
	// Crew is what the orchestrator's window has given out: the tasks, what
	// waits for whom, and what the person was asked.
	Crew *crew.Saved `json:"crew,omitempty"`
	// Checks are the receipts of what Border-line ran itself, the oldest first.
	Checks []check.Receipt `json:"checks,omitempty"`
	// Unchecked are the commands of checks that were not through yet. None of them
	// goes on by itself.
	Unchecked []string `json:"unchecked,omitempty"`
	// Modes is which mode is on, and what each one has to remember.
	Modes *Modes `json:"modes,omitempty"`
	// Closed has the highest number of a tile that was closed for good, for each
	// tool. A new one with that number would find the old conversation.
	Closed map[string]int `json:"closed,omitempty"`
	// Left has the numbers of the tiles that had a conversation in the folder
	// itself and don't have it any more, for each tool. Many tools only find the
	// newest one of a folder, and that can be one of these.
	Left map[string][]int `json:"left,omitempty"`
}

// Modes are those of a window. A new mode needs no other version of the format,
// because what it remembers is its own: this package never looks into State, and
// a Border-line that doesn't know a mode keeps it as it is.
type Modes struct {
	On   string `json:"on,omitempty"` // or "" when none is
	Kept []Mode `json:"kept,omitempty"`
}

// Mode is what is remembered of one that is on or paused.
type Mode struct {
	Key string `json:"key"`
	// Held are the threads that the pause has stopped. They go on when the person
	// comes back to it.
	Held  []crew.Who      `json:"held,omitempty"`
	State json.RawMessage `json:"state,omitempty"`
}

// maxNumber is more tiles with the same tool than anybody opens in a session.
const maxNumber = 9999

const maxLog = 400

var (
	okID   = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[a-z2-7]{4}$`)
	okTalk = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)
)

// Resumable reports whether a tool can get this conversation id back. It is an
// argument then, so it must not look like an option.
func Resumable(id string) bool { return okTalk.MatchString(id) }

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
	if s.Draft != "" {
		return true
	}
	for _, t := range s.Tiles {
		if t.Tree != nil || !t.Empty() {
			return true
		}
	}
	return false
}

var errID = errors.New("that is not a session id")

// Load reads one session. What would start a tool in another way or in another
// place than Border-line does is left out, because the file can have been
// edited. Each Tile says what that was.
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
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("the file is damaged: %w", err)
	}
	if v.Version > version {
		return nil, errors.New("it was saved by a newer version of Border-line. Update Border-line to open it")
	}
	var s Session
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("the file is damaged: %w", err)
	}
	// What is not read here would be gone with the next save. A Border-line
	// from another branch can write such a file, with a number that is not
	// newer.
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(new(Session)); err != nil && v.Version > 0 {
		return nil, fmt.Errorf("another version of Border-line saved it, with something that this one would lose (%w). Open it with that version", err)
	}
	if s.Dir == "" {
		return nil, errors.New("the file is damaged: it names no folder")
	}
	s.ID = id
	s.older(v.Version)
	maps.DeleteFunc(s.Closed, func(_ string, n int) bool { return n < 1 || n > maxNumber })
	for key, list := range s.Left {
		if list = slices.DeleteFunc(list, func(n int) bool { return n < 1 || n > maxNumber }); len(list) == 0 {
			delete(s.Left, key)
		} else {
			s.Left[key] = list
		}
	}
	talks, copies := map[string]bool{}, map[string]bool{}
	for i := range s.Tiles {
		t := &s.Tiles[i]
		if t.Tree != nil {
			t.Direct = false
		}
		if t.Number < 2 || t.Number > maxNumber {
			t.Number = 0
		}
		if t.ID != "" && !Resumable(t.ID) {
			t.Dropped = append(t.Dropped, fmt.Sprintf("The agent may not remember what was said here, because Border-line can't give its tool the conversation id %q.", t.ID))
			t.ID = ""
		}
		if talk := t.Provider + " " + t.ID; t.ID != "" && talks[talk] {
			t.Dropped = append(t.Dropped, "Its conversation is the one of another tile, so this one begins a new one.")
			t.ID, t.Used = "", false
		} else {
			talks[talk] = true
		}
		if t.Tree == nil {
			continue
		}
		at, err := t.Tree.In(config.DataDir())
		if err == nil && copies[at.Path] {
			err = errors.New("another tile has it")
		}
		if err == nil {
			t.Tree = &at
			copies[at.Path] = true
		} else {
			t.Dropped = append(t.Dropped, fmt.Sprintf("The copy %s is not used, because %v. Nothing in it was changed.", config.Short(t.Tree.Path), err))
			t.Tree = nil
		}
	}
	return &s, nil
}

// older adds what an earlier version did not write down: an agent that was alone
// in the window had no copy.
func (s *Session) older(version int) {
	if version < 3 && len(s.Tiles) == 1 {
		s.Tiles[0].Direct = s.Tiles[0].Tree == nil
	}
}

// Bad is a session file that can't be read. Its copies can still hold work.
type Bad struct {
	ID   string // "" when it is the folder of all sessions
	Path string
	Err  error
}

// saved returns the ids of all saved sessions, and when each file was written.
func saved() (map[string]time.Time, error) {
	files, err := os.ReadDir(folder())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	at := map[string]time.Time{}
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || !okID.MatchString(id) {
			continue // not a file of Border-line
		}
		if fi, err := f.Info(); err == nil {
			at[id] = fi.ModTime()
		}
	}
	return at, nil
}

// List returns every session, newest first, and the files it could not read.
func List() ([]*Session, []Bad) {
	ids, err := saved()
	if err != nil {
		return nil, []Bad{{"", folder(), err}}
	}
	var out []*Session
	var bad []Bad
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		s, err := Load(id)
		switch {
		case err == nil:
			out = append(out, s)
		case !errors.Is(err, fs.ErrNotExist): // another window has just deleted it
			bad = append(bad, Bad{id, path(id), err})
		}
	}
	slices.SortFunc(out, func(a, b *Session) int { return b.Updated.Compare(a.Updated) })
	return out, bad
}

// glance reads as much of a session as it can, also of one that Load does not
// open. It is only for looking at. Of a file that was cut off it only finds the
// folder.
func glance(id string) *Session {
	b, _ := os.ReadFile(path(id))
	s := &Session{}
	_, cut := errors.AsType[*json.SyntaxError](json.Unmarshal(b, s))
	if m := ofDir.FindSubmatch(b); cut && m != nil {
		_ = json.Unmarshal(m[1], &s.Dir)
	}
	s.ID = id
	return s
}

// ofDir finds the folder in the file of a session. It comes before all text
// that somebody wrote.
var ofDir = regexp.MustCompile(`"dir"\s*:\s*("(?:[^"\\]|\\.)*")`)

// ofTime finds the time of the last save, which comes right after that.
var ofTime = regexp.MustCompile(`"updated"\s*:\s*("[^"\\]*")`)

// top reads the folder and the time of a session from the beginning of its file.
func top(id string) (dir string, updated time.Time) {
	f, err := os.Open(path(id))
	if err != nil {
		return "", updated
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 1<<16)) // no path is longer
	if m := ofDir.FindSubmatch(b); m != nil {
		_ = json.Unmarshal(m[1], &dir)
	}
	if m := ofTime.FindSubmatch(b); m != nil {
		_ = json.Unmarshal(m[1], &updated)
	}
	return dir, updated
}

// Others returns the sessions that other windows have open, which can be of
// another version of Border-line. Which ones are open comes first, because
// reading every session can take a while.
func Others(mine string) []*Session {
	ids, _ := saved()
	var out []*Session
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		if id != mine && Open(id) {
			out = append(out, glance(id))
		}
	}
	return out
}

// Latest returns the id of the newest session for a folder that has something
// to come back to, or "". When Load does not open that one, the person has to
// know, and not get an older one instead. Like List it goes by the time in the
// file. The file's own time can be another one, for example after a backup was
// brought back. It reads no more than it has to, because there can be hundreds of
// long files. Unsure means that a newer file does not even say its folder.
func Latest(dir string) (id string, unsure bool) {
	ids, updated, lost := ofFolder(dir)
	for _, id := range ids {
		// What is in a file that this Border-line can't read may be worth it.
		if s, err := Load(id); err == nil && s.Worth() || err != nil && !errors.Is(err, fs.ErrNotExist) {
			return id, lost.After(updated[id])
		}
	}
	return "", !lost.IsZero()
}

// LatestLead returns the newest session of an orchestrator's window in this
// folder that there is something to come back to in, and the agent that led it.
func LatestLead(dir string) (id, lead string) {
	ids, _, _ := ofFolder(dir)
	for _, id := range ids {
		if s, err := Load(id); err == nil && s.Lead != "" && s.Worth() {
			return id, s.Lead
		}
	}
	return "", ""
}

// ofFolder returns the sessions of a folder, the last saved first, and when
// each was. lost is the time of the newest file that does not say its folder.
func ofFolder(dir string) (ids []string, updated map[string]time.Time, lost time.Time) {
	at, _ := saved()
	for id, wrote := range at {
		of, updated := top(id)
		if of == "" || updated.IsZero() { // damaged, or in the words of another program
			s := glance(id)
			of, updated = s.Dir, s.Updated
		}
		if of == "" && wrote.After(lost) {
			if _, err := os.Lstat(path(id)); !errors.Is(err, fs.ErrNotExist) { // or another window has just deleted it
				lost = wrote
			}
		}
		if of != dir {
			delete(at, id)
		} else if !updated.IsZero() {
			at[id] = updated
		}
	}
	return slices.SortedFunc(maps.Keys(at), func(a, b string) int { return at[b].Compare(at[a]) }), at, lost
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
			gone := func() bool {
				_, err := os.Lstat(path(id))
				return errors.Is(err, fs.ErrNotExist)
			}
			// Don't lock what is there: it would look open to somebody else.
			if !gone() {
				continue
			}
			held, err := Lock(id)
			if err != nil {
				continue // a window has it
			}
			if gone() {
				_ = os.Remove(lockPath(id))
			}
			held.Release()
		}
	}
}

func trustPath() string { return filepath.Join(config.DataDir(), "trusted.json") }

// Trust is what the person said about a folder.
type Trust struct {
	At time.Time `json:"at"`
	// Limited is a yes to the agents, but not to what the project's own files
	// make their tools run.
	Limited bool `json:"limited,omitempty"`
	// Files are the files that set up the tools, as the person agreed to them:
	// for each name the hashes of all that it held. An earlier one still counts,
	// because branches differ and an agent's copy can be behind.
	Files map[string][]string `json:"files,omitempty"`
}

// UnmarshalJSON also takes what was saved before there was more than a time.
// Nobody saw then what the files do, so none of them is agreed to.
func (t *Trust) UnmarshalJSON(b []byte) error {
	type plain Trust
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &t.At)
	}
	return json.Unmarshal(b, (*plain)(t))
}

// Agreed reports whether the person has seen a file as it is now.
func (t Trust) Agreed(name, hash string) bool { return slices.Contains(t.Files[name], hash) }

// Agree adds a file to those the person agreed to. It changes nothing that an
// earlier copy of this Trust refers to.
func (t *Trust) Agree(name, hash string) {
	if t.Agreed(name, hash) {
		return
	}
	t.Files = maps.Clone(t.Files)
	if t.Files == nil {
		t.Files = map[string][]string{}
	}
	t.Files[name] = append(slices.Clone(t.Files[name]), hash)
}

func trusted() map[string]Trust {
	var m map[string]Trust
	b, err := os.ReadFile(trustPath())
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err != nil || m == nil { // also when the file holds null
		return map[string]Trust{}
	}
	return m
}

// Trusted returns what the person said about this exact folder, and whether
// they said yes to it at all.
func Trusted(dir string) (Trust, bool) {
	t, ok := trusted()[dir]
	return t, ok
}

// Remember keeps what the person said about a folder. Files that another window
// has added meanwhile stay, unless the answer has changed.
func Remember(dir string, t Trust) error { return remember(dir, t, false) }

// RememberMore keeps the files that the person has agreed to since. If they have
// said in another window that the project's programs must not run, that stays.
func RememberMore(dir string, t Trust) error { return remember(dir, t, true) }

func remember(dir string, t Trust, more bool) error {
	return config.Locked(func() error {
		m := trusted()
		was, known := m[dir]
		if more && known && was.Limited != t.Limited {
			return nil
		}
		if was.Limited == t.Limited {
			for name, all := range was.Files {
				for _, hash := range all {
					t.Agree(name, hash)
				}
			}
		}
		m[dir] = t
		b, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return err
		}
		return config.WriteFile(trustPath(), b, 0o600)
	})
}
