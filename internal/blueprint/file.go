package blueprint

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/check"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// The map belongs to the project and not to a session. So it has a file of its own
// in Border-line's data folder, and a copy beside it that is only written after it.
// Only the window with the lock changes them.

// format goes up when what is saved changes.
const format = 1

var (
	// ErrTaken means that another window can change the map now.
	ErrTaken = errors.New("another window has this map open")
	// ErrNewer means that a newer Border-line wrote the file. It is left alone.
	ErrNewer = errors.New("this map is from a newer Border-line")
	// ErrBroken means that the file can't be read as a map.
	ErrBroken = errors.New("the file of the map is broken")
)

func file(root string) string {
	h := sha256.Sum256([]byte(root))
	return filepath.Join(config.DataDir(), "maps", hex.EncodeToString(h[:10])+".json")
}

func lastGood(root string) string { return strings.TrimSuffix(file(root), ".json") + ".good.json" }

// Lock is the right to change the map of a project.
type Lock struct{ f *os.File }

// Take gets that right, or ErrTaken. The system lets go of it when Border-line ends.
func Take(root string) (*Lock, error) {
	at := strings.TrimSuffix(file(root), ".json") + ".lock"
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(at, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		switch err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); {
		case err == nil:
			return &Lock{f}, nil
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EWOULDBLOCK):
			err = ErrTaken
		}
		f.Close()
		return nil, err
	}
}

// Release lets another window have it.
func (l *Lock) Release() {
	if l != nil {
		_ = l.f.Close()
	}
}

// Read returns the map of a project, or nil when it has none.
func Read(root string) (*Map, error) { return read(file(root), root) }

func read(at, root string) (*Map, error) {
	b, err := os.ReadFile(at)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m Map
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, ErrBroken
	}
	switch {
	case m.Format > format:
		return nil, ErrNewer
	case m.Root != root || m.Valid() != nil:
		return nil, ErrBroken
	}
	return &m, nil
}

// Valid checks a map that was saved, because anybody can have edited the file.
func (m *Map) Valid() error {
	if m.Format != format {
		return errors.New("it can't be read")
	}
	for i, p := range m.Parts {
		if p.Name != textsafe.Line(p.Name) || p.Check != "" && check.Bad(p.Check, "") != "" {
			return fmt.Errorf("part %d of it can't be read", i+1)
		}
	}
	for _, w := range m.Works {
		if w.Part != 0 && w.Part < 0 || w.Thread < 1 {
			return errors.New("it can't be read")
		}
	}
	return m.sound()
}

// Save writes the map.
func (m *Map) Save() error {
	b, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		return err
	}
	if err := config.WriteFile(file(m.Root), b, 0o600); err != nil {
		return err
	}
	return config.WriteFile(lastGood(m.Root), b, 0o600)
}

// SetAside keeps a copy of a file that another map takes the place of.
func SetAside(root string, now time.Time) error {
	b, err := os.ReadFile(file(root))
	if err != nil {
		return err
	}
	return config.WriteFile(strings.TrimSuffix(file(root), ".json")+".old-"+now.Format("20060102-150405")+".json", b, 0o600)
}

// Rescue moves a broken file out of the way, says where it is, and returns the last
// good one, or nil when there is none.
func Rescue(root string, now time.Time) (at string, good *Map, err error) {
	good, _ = read(lastGood(root), root)
	at = strings.TrimSuffix(file(root), ".json") + ".broken-" + now.Format("20060102-150405") + ".json"
	return at, good, os.Rename(file(root), at)
}
