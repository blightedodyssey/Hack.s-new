package codex

import (
	"cmp"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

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
// Codex can't open by itself. Work in a project does without them, and what a
// page or a file talks an agent into can't take them along unseen. A command
// that got a yes runs without the sandbox, so git can use a key then. A folder
// counts with all that is in it.
func signIns() []string {
	return slices.Concat(
		in("", "", ".ssh", ".password-store", ".age", ".netrc", ".git-credentials", ".npmrc", ".pypirc", ".aws", ".azure", ".kube",
			".docker/config.json", ".terraform.d/credentials.tfrc.json"),
		in("GNUPGHOME", ".gnupg", ""),
		in("CARGO_HOME", ".cargo", "credentials.toml", "credentials"),
		// The agents.
		in("CODEX_HOME", ".codex", "auth.json", ".credentials.json"),
		in("CLAUDE_CONFIG_DIR", ".claude", ".credentials.json", ".claude.json", "backups"),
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
}

// in names files in the folder that a variable leads to, or in one of the home
// folder.
func in(env, or string, names ...string) []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	at := cmp.Or(os.Getenv(env), filepath.Join(home, or))
	for i, name := range names {
		names[i] = filepath.Join(at, name)
	}
	return names
}

// closed are those of signIns that are there, by the place where they really
// are, and their copies, such as ".npmrc.bak" and ".ssh-old".
func closed(dir string) []string {
	var all, out []string
	for _, p := range signIns() {
		all = append(all, p)
		beside, _ := os.ReadDir(filepath.Dir(p))
		for _, e := range beside {
			if more, ok := strings.CutPrefix(e.Name(), filepath.Base(p)); ok && more != "" && strings.Contains(".-_~ ", more[:1]) {
				all = append(all, filepath.Join(filepath.Dir(p), e.Name()))
			}
		}
	}
	for _, p := range all {
		real, err := filepath.EvalSymlinks(p)
		if err != nil || slices.Contains(out, real) {
			continue
		}
		// The person has opened a folder in there, so that is what they want.
		if at, err := filepath.EvalSymlinks(dir); err != nil || !holds(real, at) {
			out = append(out, real)
		}
	}
	return out
}

// holds reports whether p is in folder or is that folder.
func holds(folder, p string) bool {
	rel, err := filepath.Rel(folder, p)
	return err == nil && filepath.IsLocal(rel)
}

// longest is about how much Codex can be told. Linux takes 128 KB in one
// argument, and there are two of these lists in it.
const longest = 50_000

// mayRead is all that Codex may read, as the settings for its sandbox: what
// lies beside the closed ones, from the top down. They are not named with
// "deny" instead, because Codex then keeps a command that got a yes in its
// sandbox, where it has no network. Only those in the project have to be.
func mayRead(dir string) string {
	shut := closed(dir)
	work, err := filepath.EvalSymlinks(dir)
	if err != nil {
		work = dir
	}
	var folders, files []string
	var list func(at string, above []string)
	list = func(at string, above []string) {
		entries, _ := os.ReadDir(at)
		for _, e := range entries {
			p := filepath.Join(at, e.Name())
			switch p {
			case "/dev", "/proc", "/bin", "/sbin", "/lib", "/lib64":
				continue // they come with :minimal
			}
			real, err := filepath.EvalSymlinks(p)
			switch {
			case err != nil, holds(work, real): // the mode says what it may do in the project
			case slices.ContainsFunc(shut, func(s string) bool { return holds(s, real) }):
			case slices.ContainsFunc(shut, func(s string) bool { return holds(real, s) }):
				if !slices.Contains(above, real) { // a link can lead back up
					list(p, append(slices.Clip(above), real))
				}
			case isDir(real):
				folders = append(folders, p)
			default:
				files = append(files, p)
			}
		}
	}
	list("/", []string{"/"})
	out := `":minimal"="read"`
	for _, p := range slices.Concat(later(), folders, files) {
		// Codex takes these characters for a pattern, and reads none.
		if holds(work, p) || strings.ContainsAny(p, "*?[]") || !utf8.ValidString(p) || strings.ContainsFunc(p, unicode.IsControl) {
			continue
		}
		if len(out)+len(p) > longest {
			break
		}
		out += "," + quote(p) + `="read"`
	}
	for _, p := range closedIn(dir) {
		out += "," + quote(p) + `="deny"`
	}
	return out
}

// closedIn are the closed ones that lie in the project, such as in a home folder.
func closedIn(dir string) []string {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(closed(dir), func(p string) bool { return !holds(real, p) })
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// later are folders beside closed ones that need not be there yet. A command
// can make them after a yes, and the next ones look for them.
func later() []string {
	return slices.DeleteFunc(slices.Concat(
		in("", "", ".cache", ".npm", ".bun", ".rustup", ".gradle", ".m2", ".local/bin", ".local/lib", "go"),
		in("CARGO_HOME", ".cargo", "bin", "git", "registry"),
		in("CODEX_HOME", ".codex", "skills", "shell_snapshots"),
		in("XDG_DATA_HOME", ".local/share", "mise", "pnpm", "uv"),
	), func(p string) bool { _, err := os.Lstat(p); return err == nil })
}

// profiles tells Codex what its sandbox allows in each mode, and with which one
// it starts. They win over what the person's or the project's own settings for
// Codex say. With --sandbox beside them they would not count.
func profiles(r rules, dir string) []string {
	read := mayRead(dir)
	args := []string{
		"-c", "permissions={" + AskProfile + "={filesystem={" + read + `,":workspace_roots"={"."="read"}},network={enabled=false}},` +
			AutoProfile + "={filesystem={" + read + `,":tmpdir"="write",":slash_tmp"="write",":workspace_roots"={"."="write",".git"="read",".codex"="read",".agents"="read"}},network={enabled=false}}}`,
		"-c", "default_permissions=" + quote(r.profile),
	}
	// With such a list Codex takes the folder that it works in for the top of the
	// project, and leaves out an AGENTS.md above. This name leads to a repository
	// only from its real top.
	if top := toolfiles.Top(dir); top != "" && top != filepath.Clean(dir) {
		args = append(args, "-c", "project_root_markers=["+quote("../"+filepath.Base(top)+"/.git")+"]")
	}
	return args
}
