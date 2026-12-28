package codex

import (
	"cmp"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
)

// The names of what Codex's sandbox allows in each mode, see profiles. They are
// others each time the app starts, because a project's settings can add to what a
// name allows when they know it.
var (
	started     = strings.ToLower(rand.Text()[:10])
	AskProfile  = brand.Name + "-ask-" + started
	AutoProfile = brand.Name + "-auto-" + started
)

// signIns are the files and folders with the person's keys and sign-ins, which
// Codex can't open: neither by itself nor after a yes. Work in a project does
// without them, and what a page or a file talks an agent into can't take them
// along. A folder counts with all that is in it.
func signIns() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	in := func(env, or string, names ...string) []string {
		at := cmp.Or(os.Getenv(env), filepath.Join(home, or))
		for i, name := range names {
			names[i] = filepath.Join(at, name)
		}
		return names
	}
	all := slices.Concat(
		in("", "", ".ssh", ".password-store", ".age", ".netrc", ".git-credentials", ".npmrc", ".pypirc", ".aws", ".azure", ".kube",
			".docker/config.json", ".terraform.d/credentials.tfrc.json"),
		in("GNUPGHOME", ".gnupg", ""),
		in("CARGO_HOME", ".cargo", "credentials.toml", "credentials"),
		// The agents.
		in("CODEX_HOME", ".codex", "auth.json", ".credentials.json"),
		in("CLAUDE_CONFIG_DIR", ".claude", ".credentials.json", ".claude.json"),
		in("", "", ".claude.json", ".gemini/oauth_creds.json", ".pi/agent/auth.json", ".hermes/auth.json", ".hermes/.env"),
		in("XDG_DATA_HOME", ".local/share", "opencode/auth.json", "keyrings", "kwalletd"),
		in("XDG_CONFIG_HOME", ".config", "git/credentials", "gh/hosts.yml", "glab-cli/config.yml", "containers/auth.json", "gcloud", "sops",
			"Antigravity/User/globalStorage/state.vscdb", "Antigravity IDE/User/globalStorage/state.vscdb",
			// Password managers and browsers, where the person is signed in.
			"1Password", "op", "Bitwarden", "Bitwarden CLI", "keepassxc", "mozilla", "zen", "chromium", "google-chrome",
			"BraveSoftware", "microsoft-edge", "vivaldi", "opera"),
		in("", "", ".mozilla", ".zen", ".librewolf"),
		// The list of shared servers can hold their keys.
		[]string{filepath.Join(filepath.Dir(config.Path()), "mcp.json")},
	)
	return all
}

// closed are those of signIns that are there when Codex starts. For one that is
// not, Codex would leave an empty file in its place. And it can't run anything
// when one is a link to a file, so what the link leads to is named instead.
func closed(dir string) []string {
	var out []string
	for _, p := range signIns() {
		real, err := filepath.EvalSymlinks(p)
		if err != nil || slices.Contains(out, real) {
			continue
		}
		// The person has opened a folder in there, so that is what they want.
		if rel, err := filepath.Rel(real, dir); err == nil && filepath.IsLocal(rel) {
			continue
		}
		out = append(out, real)
	}
	return out
}

// profiles tells Codex what its sandbox allows in each mode, and with which one
// it starts. They win over what the person's or the project's own settings for
// Codex say. With --sandbox beside them they would not count.
func profiles(r rules, dir string) []string {
	files := ""
	for i, p := range closed(dir) {
		files += cmp.Or(strings.Repeat(",", min(i, 1)), ",filesystem={") + quote(p) + `="deny"`
	}
	if files != "" {
		files += "}"
	}
	args := []string{
		"-c", "permissions={" + AskProfile + `={extends=":read-only",network={enabled=false}` + files + "}," +
			AutoProfile + `={extends=":workspace",network={enabled=false}` + files + "}}",
		"-c", "default_permissions=" + quote(r.profile),
	}
	// When something is closed, Codex takes the folder that it works in for the
	// top of the project, and leaves out an AGENTS.md above. This name leads to a
	// repository only from its real top.
	if top := toolfiles.Top(dir); top != "" && top != filepath.Clean(dir) {
		args = append(args, "-c", "project_root_markers=["+quote("../"+filepath.Base(top)+"/.git")+"]")
	}
	return args
}
