package agents

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// These run in their own screen only. What they do there without a question,
// what of a project they start by themselves and how they find a conversation
// again was tried with the versions in Tested.

var opencode = Agent{
	Key: "opencode", Name: "OpenCode", Command: "opencode", AnyKey: true,
	Args: func(c CLI) []string {
		var a []string
		if c.Resume != "" {
			a = append(a, "--session", c.Resume)
		}
		return a
	},
	// Its --continue takes the newest conversation of all copies of a project,
	// and then works in the copy that one belongs to.
	Last: func(dir string, ask func(...string) (string, error)) (string, error) {
		text, err := ask("session", "list", "--format", "json")
		if err != nil || strings.TrimSpace(text) == "" { // it says nothing when there is none
			return "", err
		}
		var all []struct {
			ID, Directory string
			Updated       float64
		}
		if err := json.Unmarshal([]byte(text), &all); err != nil {
			return "", err
		}
		id, at := "", -1.0
		for _, s := range all {
			if s.Directory == dir && s.Updated > at {
				id, at = s.ID, s.Updated
			}
		}
		return id, nil
	},
	// By itself it changes files and runs commands without a question. Its
	// agents that only look around keep their own rules for files, because this
	// would loosen them. One that a project brings could ask for nothing, so it
	// doesn't begin with that.
	Env: []string{`OPENCODE_CONFIG_CONTENT={"default_agent":"build","agent":{` +
		`"build":{"permission":{"edit":"ask","bash":"ask","webfetch":"ask"}},` +
		`"general":{"permission":{"edit":"ask","bash":"ask","webfetch":"ask"}},` +
		`"plan":{"permission":{"bash":"ask","webfetch":"ask"}},` +
		`"explore":{"permission":{"bash":"ask","webfetch":"ask"}}}}`},
	Asks:      "asks first",
	Unlimited: []string{".opencode", "opencode.json", "opencode.jsonc"},
	Gone:      "Session not found",
	Missing:   "Install OpenCode from the Omarchy menu (Install > AI > CLI), or see https://opencode.ai",
	Tested:    []string{"1.19.6"},
}

var pi = Agent{
	Key: "pi", Name: "Pi", Command: "pi", AnyKey: true,
	Args: func(c CLI) []string {
		var a []string
		if id := c.Resume + c.New; id != "" { // it makes one that isn't there
			a = append(a, "--session-id", id)
		}
		if c.Limited {
			a = append(a, "--no-approve")
		}
		return a
	},
	NewID:   newID,
	Env:     []string{"PI_PROGRAM_STATUS=1"}, // it then says whether it works, waits or is done
	Asks:    "never asks before it acts",
	Unasked: true,
	Missing: "Install Pi with: npm install -g @earendil-works/pi-coding-agent",
	Tested:  []string{"1.12.0"},
}

var hermes = Agent{
	Key: "hermes", Name: "Hermes", Command: "hermes", AnyKey: true,
	Args: func(c CLI) []string {
		if c.Resume != "" {
			return []string{"--resume", c.Resume}
		}
		return nil
	},
	// Its --continue is like OpenCode's. The list takes any folder whose path
	// holds these letters, and only an export says which one it was.
	Last: func(dir string, ask func(...string) (string, error)) (string, error) {
		text, err := ask("sessions", "list", "--workspace", dir, "--limit", "20")
		if err != nil {
			return "", err
		}
		for _, m := range hermesID.FindAllStringSubmatch(text, 5) { // the newest comes first
			said, err := ask("sessions", "export", "--session-id", m[1], "-")
			if err != nil {
				return "", err
			}
			var s struct{ Cwd string }
			if json.Unmarshal([]byte(said), &s) == nil && s.Cwd == dir {
				return m[1], nil
			}
		}
		return "", nil
	},
	// A project can bring plugins that run at the start, if this is on.
	Env:     []string{"HERMES_ENABLE_PROJECT_PLUGINS=0"},
	Asks:    "asks only before commands it finds dangerous",
	Unasked: true,
	Gone:    "Session not found",
	Missing: "Install Hermes as https://hermes-agent.nousresearch.com/docs says",
	Tested:  []string{"0.19.0"},
}

// hermesID is the end of a row in its list.
var hermesID = regexp.MustCompile(`(?m)\s(\d{8}_\d{6}_[0-9a-f]+)\s*$`)

// newID makes an id in the form of a UUID.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
