package mcp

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

	"go.yaml.in/yaml/v3"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/edit"
)

// hermesKey is the part of Hermes' settings that holds its MCP servers.
const hermesKey = "mcp_servers"

// hermesSettings is Hermes' own settings file. Hermes takes MCP servers from
// nowhere else that is meant for the person: the second folder it knows, for
// the rules of a company, would take the place of those rules.
func hermesSettings() string {
	if d := os.Getenv("HERMES_HOME"); d != "" {
		return filepath.Join(config.Expand(d), "config.yaml")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".hermes", "config.yaml")
}

// hermesRecord is what was written there, by name. Only that is ever taken
// out. While the file is being changed, it holds the old and the new entry.
func hermesRecord() string { return filepath.Join(config.DataDir(), "hermes-servers.json") }

// hermesEntry is a server in Hermes' words.
//
// Hermes uses the tools of a server without a question, unless the server is
// marked as untrusted. That mark does not cover what a server offers to read,
// so this is turned off. Neither may a server use the person's model by itself.
// The names of variables go in as they are, and Hermes fills them in.
func hermesEntry(s Server) string {
	v := map[string]any{
		"trust":    "untrusted",
		"tools":    map[string]bool{"resources": false, "prompts": false},
		"sampling": map[string]bool{"enabled": false},
	}
	if s.URL != "" {
		v["url"] = s.URL
		if s.Bearer != "" {
			v["headers"] = map[string]string{"Authorization": "Bearer ${" + s.Bearer + "}"}
		}
		return text(v)
	}
	vars := map[string]string{}
	for k, x := range s.Env {
		vars[k] = x
	}
	for _, k := range s.Pass {
		vars[k] = "${" + k + "}"
	}
	v["command"], v["args"], v["cwd"], v["env"] = s.Command, append([]string{}, s.Args...), Folder(), vars
	return text(v)
}

// Hermes is the change that makes Hermes' settings hold these servers, and no
// others of ours. It is nil if the file is right already. notes say what is
// left alone. Without anything of ours to put in or take out, the file is not
// even read, whatever is wrong with it.
func Hermes(want []Server) (e *edit.Edit, notes []string, err error) {
	ours := map[string][]string{}
	if b, err := os.ReadFile(hermesRecord()); err == nil {
		err := json.Unmarshal(b, &ours)
		if err == nil && ours == nil { // the file says null
			err = errors.New("there is no list in it")
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%s can't be read: %w", config.Short(hermesRecord()), err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	entries := map[string]string{}
	for _, s := range want {
		entries[s.Name] = hermesEntry(s)
	}
	if len(entries)+len(ours) == 0 {
		return nil, nil, nil
	}
	old, err := os.ReadFile(hermesSettings())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	now := string(old)
	alone := func(err error) error {
		return fmt.Errorf("Hermes' file %s can't be changed safely, so I leave it alone: %w", config.Short(hermesSettings()), err)
	}
	there, err := hermesServers(now)
	if strings.ContainsAny(strings.ReplaceAll(now, "\r\n", "\n"), "\r\u0085\u2028\u2029") {
		err = errors.New("it holds signs that end a line for YAML and not for others")
	}
	if err != nil {
		return nil, nil, alone(err)
	}
	var added, removed []string
	meanwhile, after := map[string][]string{}, map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(ours)) {
		is, ok := there[name]
		if !ok {
			continue
		}
		mine := func(v string) bool { return sameJSON(is, v) }
		switch {
		case mine(entries[name]):
			meanwhile[name], after[name] = []string{entries[name]}, []string{entries[name]}
		case !slices.ContainsFunc(ours[name], mine):
			notes = append(notes, "Hermes' entry "+name+" was changed after I added it, so I leave it alone. To take it out: hermes mcp remove "+name)
			delete(entries, name)
		default:
			meanwhile[name] = []string{is}
			removed = append(removed, name+": "+is)
			if now, err = hermesCut(now, name); err != nil {
				return nil, notes, alone(err)
			}
			delete(there, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		if is, ok := there[name]; ok {
			if !sameJSON(is, entries[name]) {
				notes = append(notes, "Hermes already has another server "+name+", so I leave that one alone.")
			}
			continue
		}
		added = append(added, name+": "+entries[name])
		meanwhile[name] = append(meanwhile[name], entries[name])
		after[name] = []string{entries[name]}
		if now, err = hermesPut(now, name, entries[name]); err != nil {
			return nil, notes, alone(err)
		}
	}
	if len(added)+len(removed) == 0 {
		return nil, notes, nil
	}
	return &edit.Edit{
		Path: hermesSettings(), Old: old, Result: []byte(now), Perm: 0o600,
		Added: strings.Join(added, "\n"), Removed: strings.Join(removed, "\n"),
		Before: func() error {
			if err := os.MkdirAll(Folder(), 0o700); err != nil {
				return err
			}
			return rememberHermes(meanwhile)
		},
		Done: func() error { return rememberHermes(after) },
	}, notes, nil
}

func rememberHermes(ours map[string][]string) error {
	b, err := json.MarshalIndent(ours, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFile(hermesRecord(), append(b, '\n'), 0o600)
}

func sameJSON(a, b string) bool {
	var x, y any
	return json.Unmarshal([]byte(a), &x) == nil && json.Unmarshal([]byte(b), &y) == nil && reflect.DeepEqual(x, y)
}

// hermesAll reads the settings as a whole.
func hermesAll(settings string) (map[string]any, error) {
	var all map[string]any
	d := yaml.NewDecoder(strings.NewReader(settings))
	if err := d.Decode(&all); err != nil && len(strings.TrimSpace(settings)) > 0 && !strings.Contains(err.Error(), "EOF") {
		return nil, err
	}
	if d.Decode(new(any)) == nil {
		return nil, errors.New("it holds more than one document")
	}
	if all == nil {
		all = map[string]any{}
	}
	return all, nil
}

// hermesServers are the servers in the settings, each as JSON.
func hermesServers(settings string) (map[string]string, error) {
	all, err := hermesAll(settings)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	if all[hermesKey] == nil {
		return out, nil
	}
	list, ok := all[hermesKey].(map[string]any)
	if !ok {
		return nil, errors.New(hermesKey + " is no list of servers")
	}
	for name, v := range list {
		if _, err := json.Marshal(v); err != nil {
			return nil, fmt.Errorf("%s in %s can't be read: %w", name, hermesKey, err)
		}
		out[name] = text(v)
	}
	return out, nil
}

// hermesPlace finds the lines of the servers. The text around them stays as it
// is, with all comments, so the file is not written anew from what was read.
func hermesPlace(settings string) (key, value *yaml.Node, err error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(settings), &doc); err != nil {
		return nil, nil, err
	}
	if len(doc.Content) == 0 {
		return nil, nil, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode || root.Style&yaml.FlowStyle != 0 {
		return nil, nil, errors.New("it is not written line by line")
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == hermesKey {
			return root.Content[i], root.Content[i+1], nil
		}
	}
	return nil, nil, nil
}

// hermesPut adds a server in one line. JSON is YAML too. The name is in quotes,
// because Hermes would take one such as on or 12 for something else than text.
func hermesPut(settings, name, entry string) (string, error) {
	key, value, err := hermesPlace(settings)
	if err != nil {
		return "", err
	}
	if value != nil && (value.Anchor != "" || value.Style&yaml.TaggedStyle != 0) {
		return "", errors.New(hermesKey + " has more than servers in its first line")
	}
	lines := strings.SplitAfter(settings, "\n")
	var out string
	switch {
	case key == nil:
		if settings != "" && !strings.HasSuffix(settings, "\n") {
			settings += "\n"
		}
		out = settings + hermesKey + ":\n  " + text(name) + ": " + entry + "\n"
	default:
		at, before := key.Line, "  "
		switch {
		case value.Kind == yaml.MappingNode && len(value.Content) == 0: // it says {}
			line := lines[value.Line-1]
			lines[value.Line-1] = strings.TrimRight(line[:value.Column-1], " ") + strings.TrimPrefix(line[value.Column-1:], "{}")
		case value.Kind == yaml.MappingNode && value.Style&yaml.FlowStyle == 0:
			before = strings.Repeat(" ", value.Content[0].Column-1)
		case value.Kind == yaml.ScalarNode && value.Tag == "!!null" && value.Value == "":
		default:
			return "", errors.New(hermesKey + " is not written line by line")
		}
		if !strings.HasSuffix(lines[at-1], "\n") {
			lines[at-1] += "\n"
		}
		out = strings.Join(lines[:at], "") + before + text(name) + ": " + entry + "\n" + strings.Join(lines[at:], "")
	}
	return out, hermesCheck(settings, out, name, entry)
}

// hermesCut takes a server out, with all lines that belong to it.
func hermesCut(settings, name string) (string, error) {
	key, value, err := hermesPlace(settings)
	if err != nil {
		return "", err
	}
	if key == nil || value.Kind != yaml.MappingNode || value.Style&yaml.FlowStyle != 0 {
		return "", errors.New(hermesKey + " is not written line by line")
	}
	lines := strings.SplitAfter(settings, "\n")
	for i := 0; i+1 < len(value.Content); i += 2 {
		k := value.Content[i]
		if k.Value != name {
			continue
		}
		from, to := k.Line-1, k.Line
		for n := to; n < len(lines); n++ {
			line := strings.TrimRight(lines[n], "\r\n")
			if in := strings.TrimLeft(line, " "); in == "" || strings.HasPrefix(in, "#") && len(line)-len(in) >= k.Column {
				continue // it only belongs to the entry if more of that comes after it
			} else if len(line)-len(in) < k.Column {
				break
			}
			to = n + 1
		}
		if len(value.Content) == 2 { // nothing is left
			line := lines[key.Line-1]
			if strings.TrimSpace(line) == hermesKey+":" { // so the word goes too
				lines[key.Line-1] = ""
			} else { // but not what somebody wrote behind it
				lines[key.Line-1] = strings.Replace(line, hermesKey+":", hermesKey+": {}", 1)
			}
		}
		out := strings.Join(lines[:from], "") + strings.Join(lines[to:], "")
		return out, hermesCheck(settings, out, name, "")
	}
	return "", errors.New("the entry " + name + " is not where I look for it")
}

// hermesCheck reads both texts again: they may differ in this one server only.
func hermesCheck(before, after, name, entry string) error {
	was, err := hermesAll(before)
	if err != nil {
		return err
	}
	is, err := hermesAll(after)
	if err != nil {
		return err
	}
	list := map[string]any{}
	if l, ok := was[hermesKey].(map[string]any); ok {
		list = maps.Clone(l)
	}
	delete(list, name)
	if entry != "" {
		var v any
		if err := yaml.Unmarshal([]byte(entry), &v); err != nil {
			return err
		}
		list[name] = v
	}
	got, _ := is[hermesKey].(map[string]any)
	delete(was, hermesKey)
	delete(is, hermesKey)
	if !reflect.DeepEqual(was, is) || len(got) != len(list) || len(list) > 0 && !reflect.DeepEqual(got, list) {
		return errors.New("the change would also change something else in it")
	}
	return nil
}
