package fake

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// talk is a conversation in the screen of a tool that lists its own.
type talk struct {
	name, ID, Dir string
	noted         bool
}

func talksFile(name string) string { return filepath.Join(os.Getenv("FAKE_LOG"), name+".talks") }

// noted returns the conversations of a tool, the oldest first.
func noted(name string) (all []talk) {
	b, _ := os.ReadFile(talksFile(name))
	for line := range strings.Lines(string(b)) {
		var t talk
		if json.Unmarshal([]byte(line), &t) == nil {
			all = append(all, t)
		}
	}
	return all
}

// open begins a conversation, or goes on with the one that the arguments name.
func open(name string, args []string) (*talk, error) {
	option := map[string]string{"opencode": "--session", "hermes": "--resume"}[name]
	if option == "" || os.Getenv("FAKE_LOG") == "" {
		return nil, nil
	}
	if i := slices.Index(args, option); i >= 0 && i+1 < len(args) {
		if !slices.ContainsFunc(noted(name), func(t talk) bool { return t.ID == args[i+1] }) {
			return nil, errors.New("Session not found")
		}
		return nil, nil
	}
	dir, err := os.Getwd()
	return &talk{name: name, Dir: dir}, err
}

// say notes the conversation at its first message, as the real tools do.
func (t *talk) say(text string) {
	if t == nil || t.noted || text == "" {
		return
	}
	t.noted = true
	t.ID = fmt.Sprintf(map[string]string{"opencode": "ses_%d", "hermes": "20261228_184156_%06x"}[t.name], len(noted(t.name))+1)
	b, _ := json.Marshal(t)
	note(t.name+".talks", string(b)+"\n")
}

// talks answers when a tool is asked for its conversations.
func talks(name string, args []string) (code int, ok bool) {
	after := func(option string) string {
		if i := slices.Index(args, option); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	all := noted(name)
	slices.Reverse(all)
	switch what := strings.Join(args[:min(2, len(args))], " "); name + " " + what {
	case "opencode session list":
		list := []obj{}
		for i, t := range all {
			list = append(list, obj{"id": t.ID, "directory": t.Dir, "updated": len(all) - i})
		}
		b, _ := json.Marshal(list)
		fmt.Println(string(b))
	case "hermes sessions list":
		for _, t := range all {
			if strings.Contains(t.Dir, after("--workspace")) {
				fmt.Printf("%-28s %-18s 1m ago        %s\n", "Tea", filepath.Base(t.Dir), t.ID)
			}
		}
	case "hermes sessions export":
		for _, t := range all {
			if t.ID == after("--session-id") {
				fmt.Printf("{\"id\": %q, \"cwd\": %q}\n", t.ID, t.Dir)
			}
		}
	default:
		return 0, false
	}
	return 0, true
}
