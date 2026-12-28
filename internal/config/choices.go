package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Choices are what the person chose in a window, for the windows after it.
// They have a file of their own, because the settings file belongs to the
// person: Potluck never writes to that. What was chosen last counts, so
// choices win over the settings.
type Choices struct {
	Theme string `json:"theme,omitempty"` // as in Config
}

// ChoicesPath is where they are kept.
func ChoicesPath() string { return filepath.Join(DataDir(), "choices.json") }

func choices() (Choices, error) {
	var c Choices
	b, err := os.ReadFile(ChoicesPath())
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &c)
	}
	if err != nil {
		return Choices{}, fmt.Errorf("What you chose in earlier windows can't be read, so the settings file counts, and a new choice replaces it. %s: %w", Short(ChoicesPath()), err)
	}
	return c, nil
}

// Choose changes the choices. A file that can't be read is replaced, because
// it holds nothing else.
func Choose(change func(*Choices)) error {
	return Locked(func() error {
		c, _ := choices()
		change(&c)
		b, err := json.MarshalIndent(c, "", "  ")
		if err != nil {
			return err
		}
		return WriteFile(ChoicesPath(), b, 0o600)
	})
}

// Chosen puts the choices over the settings. What this version doesn't know is
// left out, so nothing in that file can keep a window from opening.
func (c Config) Chosen() (Config, error) {
	was, err := choices()
	if themes[was.Theme] {
		c.Theme = was.Theme
	}
	return c, err
}
