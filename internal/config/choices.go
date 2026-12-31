package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

// Choices are what the person chose in a window, for the windows after it.
// They have a file of their own, because the settings file belongs to the
// person: Border-line never writes to that. What was chosen last counts, so
// choices win over the settings.
type Choices struct {
	Theme string `json:"theme,omitempty"` // as in Config
	// Tiles are the tools of the window in which tiles were opened or closed
	// last. The same one can be there twice.
	Tiles []string `json:"tiles,omitempty"`
	// Helpers is how many of them work at once for an agent that leads.
	Helpers int `json:"helpers,omitempty"`
	// Modes is whether a mode changes the whole desktop or only the window. "off"
	// is only for the settings file, and stays off.
	Modes string `json:"modes,omitempty"`
	// Models are the models chosen with the key for it, by tool. A tool's own
	// settings may name one that the person's account can't use.
	Models map[string]string `json:"models,omitempty"`
	// Broke are the small models chosen for the mode Broke, by tool.
	Broke map[string]string `json:"broke,omitempty"`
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
// it holds nothing else. What a newer version of Border-line has written there
// stays.
func Choose(change func(*Choices)) error {
	return Locked(func() error {
		c, err := choices()
		all := map[string]any{}
		if b, e := os.ReadFile(ChoicesPath()); err == nil && e == nil {
			_ = json.Unmarshal(b, &all)
		}
		for f := range reflect.TypeFor[Choices]().Fields() {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			delete(all, name)
		}
		change(&c)
		b, err := json.Marshal(c)
		if err == nil {
			err = json.Unmarshal(b, &all)
		}
		if err == nil {
			b, err = json.MarshalIndent(all, "", "  ")
		}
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
	if c.Modes != "off" && modes[was.Modes] && was.Modes != "off" {
		c.Modes = was.Modes
	}
	if len(was.Broke) > 0 {
		small := maps.Clone(c.Broke)
		if small == nil {
			small = map[string]string{}
		}
		maps.Copy(small, was.Broke)
		c.Broke = small
	}
	if was.Helpers > 0 {
		c.Helpers = was.Helpers
	}
	known := slices.DeleteFunc(was.Tiles, func(key string) bool { _, ok := c.Tools[key]; return !ok })
	if len(known) > 0 {
		c.Tiles = known
	}
	tools := maps.Clone(c.Tools)
	for key, model := range was.Models {
		if tool, ok := tools[key]; ok && aModel(model) {
			tool.Model = model
			tools[key] = tool
		}
	}
	c.Tools = tools
	return c, err
}

// aModel reports whether a chosen model can be the name of one. The file could
// have been changed by hand.
func aModel(name string) bool {
	return name != "" && len(name) <= 200 && !strings.ContainsFunc(name, func(r rune) bool { return r <= ' ' || r == 0x7f || r > 0x7e })
}
