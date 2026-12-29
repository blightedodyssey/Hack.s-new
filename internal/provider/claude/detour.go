package claude

import (
	"bytes"
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// address is the variable that sends Claude Code's requests to another address.
// Its settings files can set variables too.
const address = "ANTHROPIC_BASE_URL"

// managed are the settings of a company for all its computers. There can be
// more files in the folder of the same name with .d, and the last one wins.
var managed = "/etc/claude-code/managed-settings.json"

// place is where an address can come from.
type place struct{ file, name string }

// Detour finds out if Claude Code would send its requests somewhere else than
// to Anthropic. It does not say so itself, so this looks where it does, and in
// the same order. TestRealDetour holds it to that. The same files can hold
// keys, so Border-line takes nothing but the address from them.
func Detour(dir string, env []string) provider.Detour {
	home, config, shell := "", "", ""
	for _, v := range env {
		switch k, v, _ := strings.Cut(v, "="); k {
		case "HOME":
			home = v
		case "CLAUDE_CONFIG_DIR":
			config = v
		case address:
			shell = v
		}
	}
	mine := place{filepath.Join(cmp.Or(config, home), ".claude.json"), ""}
	user := place{filepath.Join(cmp.Or(config, filepath.Join(home, ".claude")), "settings.json"), ""}
	for _, p := range []*place{&mine, &user} {
		p.name = p.file
		if in, ok := strings.CutPrefix(p.file, home+"/"); ok && home != "" {
			p.name = "~/" + in
		}
	}

	places := []place{{managed, managed}}
	more, _ := filepath.Glob(filepath.Join(strings.TrimSuffix(managed, ".json")+".d", "*.json"))
	for _, f := range more { // sorted by name
		places = append(places, place{f, f})
	}
	slices.Reverse(places)
	for _, p := range []place{
		{filepath.Join(mainFolder(dir), ".claude", "settings.local.json"), "the project's .claude/settings.local.json"},
		{filepath.Join(dir, ".claude", "settings.local.json"), "the project's .claude/settings.local.json"},
		{filepath.Join(dir, ".claude", "settings.json"), "the project's .claude/settings.json"},
	} {
		if p.file != user.file { // in the home folder it is the same one
			places = append(places, p)
		}
	}
	to, from, ok := first(append(places, user, mine)...)
	if !ok {
		to, from = shell, "your environment"
	}
	host := provider.Elsewhere(to, "anthropic.com")
	if host == "" {
		return provider.Detour{}
	}
	return provider.Detour{To: host, From: address + " in " + textsafe.Line(from)}
}

// first returns the address that the first of these files names. An empty one
// counts as well: it means Anthropic.
func first(places ...place) (to, from string, ok bool) {
	for _, p := range places {
		var set struct {
			Env struct {
				Address *string `json:"ANTHROPIC_BASE_URL"`
			} `json:"env"`
		}
		b, err := os.ReadFile(p.file)
		if err != nil || json.Unmarshal(bytes.TrimPrefix(b, []byte("\ufeff")), &set) != nil || set.Env.Address == nil {
			continue
		}
		return *set.Env.Address, p.name, true
	}
	return "", "", false
}

// mainFolder is the project's own folder when dir is in a copy that git made of
// it, and the top of the project when dir is further down.
func mainFolder(dir string) string {
	for top := dir; ; top = filepath.Dir(top) {
		git := filepath.Join(top, ".git")
		b, err := os.ReadFile(git)
		if err != nil {
			if st, err := os.Stat(git); err == nil && st.IsDir() {
				return top
			}
			if top == filepath.Dir(top) {
				return dir
			}
			continue
		}
		at, _ := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
		if !filepath.IsAbs(at) {
			at = filepath.Join(top, at)
		}
		common, err := os.ReadFile(filepath.Join(at, "commondir"))
		if err != nil {
			return top // it is no copy
		}
		to := strings.TrimSpace(string(common))
		if !filepath.IsAbs(to) {
			to = filepath.Join(at, to)
		}
		if filepath.Base(to) != ".git" {
			return top
		}
		return filepath.Dir(to)
	}
}

// Cloud returns another company that runs Claude's models for the person, by
// the name that Claude Code itself has for it.
func Cloud(name string) provider.Detour {
	const from = " in your settings for Claude Code"
	switch name {
	case "", "firstParty":
		return provider.Detour{}
	case "bedrock":
		return provider.Detour{To: "Amazon Bedrock", From: "CLAUDE_CODE_USE_BEDROCK" + from}
	case "vertex":
		return provider.Detour{To: "Google Vertex AI", From: "CLAUDE_CODE_USE_VERTEX" + from}
	case "foundry":
		return provider.Detour{To: "Microsoft Foundry", From: "CLAUDE_CODE_USE_FOUNDRY" + from}
	}
	return provider.Detour{To: "“" + textsafe.Line(name) + "”", From: "a line that begins with CLAUDE_CODE_USE" + from}
}

// CloudOf finds it in what "claude auth status" prints.
func CloudOf(status string) provider.Detour {
	var v struct {
		Provider string `json:"apiProvider"`
	}
	_ = json.Unmarshal([]byte(status), &v)
	return Cloud(v.Provider)
}
