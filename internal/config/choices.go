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
	Tiles        []string `json:"tiles,omitempty"`
	Orchestrator string   `json:"orchestrator,omitempty"`
	// Models and LeadModels are for each agent by its key, as an agent with a
	// tile of its own and as the orchestrator.
	Models     map[string]string `json:"models,omitempty"`
	LeadModels map[string]string `json:"orchestrator_models,omitempty"`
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
		if c.Models == nil {
			c.Models = map[string]string{}
		}
		if c.LeadModels == nil {
			c.LeadModels = map[string]string{}
		}
		change(&c)
		none := func(_, model string) bool { return model == "" } // then the settings count
		maps.DeleteFunc(c.Models, none)
		maps.DeleteFunc(c.LeadModels, none)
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

// Chosen puts the choices over the settings. What does not fit the agents of
// this version is left out, so nothing in that file can keep a window from
// opening.
func (c Config) Chosen(rules []Rule) (Config, error) {
	was, err := choices()
	if themes[was.Theme] {
		c.Theme = was.Theme
	}
	known := slices.DeleteFunc(was.Tiles, func(key string) bool { _, ok := c.Tools[key]; return !ok })
	if len(known) > 0 {
		c.Tiles = known
	}
	c.Tools, c.LeadModels = maps.Clone(c.Tools), map[string]string{}
	for _, r := range rules {
		if r.CLIOnly {
			continue
		}
		if was.Orchestrator == r.Key {
			c.Orchestrator = r.Key
		}
		t := c.Tools[r.Key]
		c.LeadModels[r.Key] = t.Model
		if m := was.LeadModels[r.Key]; isModel(m) {
			c.LeadModels[r.Key] = m
		}
		if m := was.Models[r.Key]; isModel(m) {
			t.Model = m
			c.Tools[r.Key] = t
		}
	}
	return c, err
}

// isModel reports whether a tool can get this as the name of a model. It goes
// into a command, so it must not look like an option.
func isModel(s string) bool {
	return s != "" && !strings.HasPrefix(s, "-") && !slices.ContainsFunc([]rune(s), func(r rune) bool { return r < ' ' || r == 0x7f })
}
