// Package antigravity fits the shared MCP servers into Antigravity's own
// settings. It never starts Antigravity, talks to it or reads a sign-in:
// Google suspends accounts for driving it from other programs. A settings
// file for such servers is what Google documents for this.
//
// Antigravity takes these servers nowhere else, not from its command line and
// not from a second file. So this is the one place where Border-line changes a
// settings file of an agent.
package antigravity

import (
	"bytes"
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

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/edit"
	"github.com/blightedodyssey/hack.s/internal/mcp"
)

// settings is Antigravity's file for MCP servers that are on in every project.
func settings() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".gemini", "config", "mcp_config.json")
}

// record is what Border-line wrote there, by name. Only that is ever taken out.
// While the file is being changed, it holds the old and the new entry, so
// Border-line knows its own whatever happens in between.
func record() string { return filepath.Join(config.DataDir(), "antigravity-servers.json") }

// entry is a server in Antigravity's words.
func entry(s mcp.Server) json.RawMessage {
	command, args := "", []string(nil)
	if s.URL == "" {
		command, args = s.Within()
	}
	v := struct {
		Command string            `json:"command,omitempty"`
		Args    []string          `json:"args,omitempty"`
		Env     map[string]string `json:"env,omitempty"`
		URL     string            `json:"serverUrl,omitempty"`
	}{command, args, s.Env, s.URL}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v) // plain texts can't fail
	return bytes.TrimSpace(b.Bytes())
}

// Shared is the change that makes Antigravity's file hold these servers, and
// no others of Border-line's. It is nil if the file is right already. notes say
// what is left out or left alone. Without anything of Border-line's to put in
// or take out, the file is not even read, whatever is wrong with it.
func Shared(want []mcp.Server) (e *edit.Edit, notes []string, err error) {
	ours := map[string][]json.RawMessage{}
	if b, err := os.ReadFile(record()); err == nil {
		err := json.Unmarshal(b, &ours)
		if err == nil && ours == nil { // the file says null
			err = errors.New("there is no list in it")
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%s can't be read: %w", config.Short(record()), err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	entries := map[string]json.RawMessage{}
	for _, s := range want {
		if len(s.Pass) > 0 || s.Bearer != "" {
			notes = append(notes, "Antigravity does not get "+s.Name+": its key would have to be written into Antigravity's file.")
			continue
		}
		entries[s.Name] = entry(s)
	}
	if len(entries)+len(ours) == 0 {
		return nil, notes, nil
	}
	old, err := os.ReadFile(settings())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, notes, err
	}
	now := old
	if len(bytes.TrimSpace(now)) == 0 {
		now = []byte("{}\n")
	}
	doc, err := parse(now)
	if err != nil {
		return nil, notes, fmt.Errorf("Antigravity's file %s is not plain JSON, so I leave it alone: %w", config.Short(settings()), err)
	}
	var added, removed []string
	meanwhile, after := map[string][]json.RawMessage{}, map[string][]json.RawMessage{}
	for _, name := range slices.Sorted(maps.Keys(ours)) {
		at, there := doc.find(name)
		if !there {
			continue
		}
		mine := func(v json.RawMessage) bool { return same(at.value, v) }
		switch {
		case mine(entries[name]):
			after[name] = []json.RawMessage{at.value}
			meanwhile[name] = after[name]
		case !slices.ContainsFunc(ours[name], mine):
			notes = append(notes, "Antigravity's entry "+name+" was changed after I added it, so I leave it alone. To take it out, edit "+config.Short(settings())+".")
			delete(entries, name)
		default:
			meanwhile[name] = []json.RawMessage{at.value}
			removed = append(removed, pair(name, at.value, ""))
			if doc, err = parse(doc.cut(name)); err != nil {
				return nil, notes, err
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		if at, there := doc.find(name); there {
			if !same(at.value, entries[name]) {
				notes = append(notes, "Antigravity already has another server "+name+", so I leave that one alone.")
			}
			continue
		}
		added = append(added, pair(name, entries[name], ""))
		meanwhile[name] = append(meanwhile[name], entries[name])
		after[name] = []json.RawMessage{entries[name]}
		if doc, err = parse(doc.put(name, entries[name])); err != nil {
			return nil, notes, err
		}
	}
	if len(added)+len(removed) == 0 {
		return nil, notes, nil
	}
	return &edit.Edit{
		Path: settings(), Old: old, Result: doc.text, Perm: 0o600,
		Added: strings.Join(added, "\n"), Removed: strings.Join(removed, "\n"),
		Before: func() error {
			if err := os.MkdirAll(mcp.Folder(), 0o700); err != nil {
				return err
			}
			return remember(meanwhile)
		},
		Done: func() error { return remember(after) },
	}, notes, nil
}

func remember(ours map[string][]json.RawMessage) error {
	b, err := json.MarshalIndent(ours, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFile(record(), append(b, '\n'), 0o600)
}

func same(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}
