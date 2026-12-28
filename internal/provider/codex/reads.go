package codex

import (
	"cmp"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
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

// mayRead is all that Codex may read, as the settings for its sandbox. All else
// isn't there for it, and it has to ask. The list is short and nearly the same
// for everybody, because Codex tells it to the model.
//
// What is closed is not named, because Codex keeps a command that got a yes in
// its sandbox, without a network, as soon as there is a "deny". Only a project
// that holds keys itself needs it.
func mayRead(o provider.Options) string {
	shut := closed(o.Dir)
	work := place(o.Dir)
	out := `":minimal"="read"`
	named := map[string]string{"/bin": "", "/sbin": "", "/lib": "", "/lib64": ""} // they come with it
	read := func(always bool, paths ...string) {
		for _, p := range paths {
			at := place(p)
			if at == "" && always {
				at = p
			}
			known := false
			for name, is := range named {
				known = known || holds(name, p) && (is == "" || holds(is, at))
			}
			switch {
			case known, at == "", !filepath.IsAbs(p), p == "/":
			case holds(work, at): // the mode says what it may do in the project
			// A folder with keys in it is left out as a whole.
			case slices.ContainsFunc(shut, func(s string) bool { return holds(s, at) || holds(at, s) }):
			// Codex takes these characters for a pattern, and reads none.
			case strings.ContainsAny(p, "*?[]"), !utf8.ValidString(p), strings.ContainsFunc(p, unicode.IsControl):
			default:
				named[p] = at
				out += "," + quote(p) + `="read"`
			}
		}
	}
	read(false, "/etc", "/usr", "/opt", "/var", "/srv", "/sys", "/tmp", "/nix", "/snap", "/run/systemd", "/run/current-system", "/home/linuxbrew", os.TempDir())
	// Codex begins its sandbox by starting itself in there, and leaves files for it.
	read(false, program(cmp.Or(o.Command, "codex")))
	read(true, in("CODEX_HOME", ".codex", "shell_snapshots", "skills")...)
	read(false, toolfiles.Repository(o.Dir)...)
	for _, p := range o.Projects {
		read(false, config.Expand(p))
	}
	read(false, filepath.Join(config.DataDir(), "worktrees"))
	read(false, tools()...)
	if len(closedIn(o.Dir)) > 0 {
		for _, p := range shut {
			out += "," + quote(p) + `="deny"`
		}
	}
	return out
}

// tools are the places in a home folder where programming tools keep
// themselves, what they have fetched and how they are set up. None of these is
// where one keeps a sign-in.
func tools() []string {
	var all []string
	for _, k := range []string{"PATH", "GOROOT", "GOPATH", "GOMODCACHE", "GOCACHE", "RUSTUP_HOME", "NVM_DIR", "FNM_DIR", "VOLTA_HOME", "BUN_INSTALL", "PNPM_HOME",
		"DENO_DIR", "MISE_DATA_DIR", "ASDF_DATA_DIR", "PYENV_ROOT", "VIRTUAL_ENV", "CONDA_PREFIX", "RBENV_ROOT", "JAVA_HOME", "SDKMAN_DIR", "ANDROID_HOME"} {
		all = append(all, filepath.SplitList(os.Getenv(k))...)
	}
	return slices.Concat(all,
		in("", "", "go", ".rustup", ".npm", ".npm-global", ".nvm", ".fnm", ".volta", ".bun", ".deno", ".yarn", ".pyenv", ".virtualenvs", ".rbenv", ".rvm",
			".asdf", ".sdkman", ".jdks", ".m2/repository", ".m2/wrapper", ".gradle/caches", ".gradle/wrapper", ".gradle/jdks", ".local/bin", ".local/lib"),
		in("CARGO_HOME", ".cargo", "bin", "env", "config.toml", "registry", "git"),
		in("XDG_DATA_HOME", ".local/share", "mise", "pnpm", "fnm", "uv/python", "uv/tools", "pipx", "virtualenvs", "gem/ruby", "omarchy"),
		in("XDG_STATE_HOME", ".local/state", "mise"),
		in("XDG_CACHE_HOME", ".cache", "go-build", "gopls", "goimports", "golangci-lint", "staticcheck", "sccache", "ccache", "node", "pnpm", "yarn", "deno",
			"ms-playwright", "uv", "pip", "pypoetry", "mise"),
		in("", "", ".gitconfig"),
		in("XDG_CONFIG_HOME", ".config", "git/config", "git/ignore", "git/attributes", "go", "mise",
			// How the desktop looks, for work on it.
			"omarchy", "hypr", "waybar", "walker", "mako", "alacritty", "ghostty", "kitty", "nvim"),
		// Skills, and what the person tells every agent.
		in("", "", ".agents/skills"),
		in("CLAUDE_CONFIG_DIR", ".claude", "skills", "CLAUDE.md"),
		in("CODEX_HOME", ".codex", "AGENTS.md", "prompts", "plugins", "packages"),
		in("", "", "Pictures"),
	)
}

// program is the folder that a tool is in, with all that belongs to it.
func program(command string) string {
	found, err := exec.LookPath(command)
	if err != nil {
		return ""
	}
	at := place(found)
	if before, _, ok := strings.Cut(at, "/node_modules/"); ok {
		return before + "/node_modules"
	}
	return filepath.Dir(at)
}

// signIns are the files and folders with the person's keys and sign-ins that
// the app knows. Codex can't open them where it could read all else, which is in
// a project that holds some of them, such as a home folder. A folder counts with
// all that is in it.
func signIns() []string {
	return slices.Concat(
		in("", "", ".ssh", ".password-store", ".age", ".netrc", ".git-credentials", ".npmrc", ".yarnrc.yml", ".pypirc", ".aws", ".azure", ".kube", ".oci",
			".docker/config.json", ".terraform.d/credentials.tfrc.json", ".gem/credentials", ".bundle/config", ".m2/settings.xml", ".gradle/gradle.properties",
			".pgpass", ".my.cnf", ".vault-token", ".bash_history", ".zsh_history"),
		in("GNUPGHOME", ".gnupg", ""),
		in("CARGO_HOME", ".cargo", "credentials.toml", "credentials"),
		// The agents.
		in("CODEX_HOME", ".codex", "auth.json", ".credentials.json", ".env", "config.toml"),
		in("CLAUDE_CONFIG_DIR", ".claude", ".credentials.json", ".claude.json", "settings.json", "backups"),
		in("", "", ".claude.json", ".gemini", ".pi/agent/auth.json", ".hermes/auth.json", ".hermes/.env", ".copilot", ".cursor"),
		in("XDG_DATA_HOME", ".local/share", "opencode/auth.json", "opencode/mcp-auth.json", "keyrings", "kwalletd", "uv/credentials", "gem/credentials", "atuin", "fish/fish_history"),
		in("XDG_CACHE_HOME", ".cache", "huggingface/token", "huggingface/stored_tokens"),
		in("XDG_CONFIG_HOME", ".config", "git/credentials", "gh/hosts.yml", "glab-cli", "github-copilot", "containers/auth.json", "gcloud", "sops", "rclone", "doctl", "hub",
			"Antigravity", "Antigravity IDE", "Code/User/globalStorage", "Cursor", "VSCodium/User/globalStorage",
			// Password managers, browsers and mail, where the person is signed in.
			"1Password", "op", "Bitwarden", "Bitwarden CLI", "keepassxc", "mozilla", "zen", "chromium", "google-chrome",
			"BraveSoftware", "microsoft-edge", "vivaldi", "opera", "discord", "Slack", "Signal"),
		in("", "", ".mozilla", ".zen", ".librewolf", ".thunderbird", ".var/app"),
		// The list of shared servers can hold their keys.
		[]string{filepath.Join(filepath.Dir(config.Path()), "mcp.json")},
	)
}

// in names files in the folder that a variable leads to, and in the one of the
// home folder that is meant without it.
func in(env, or string, names ...string) []string {
	var at, all []string
	if set := os.Getenv(env); filepath.IsAbs(set) {
		at = append(at, set)
	}
	if home, err := os.UserHomeDir(); err == nil {
		at = append(at, filepath.Join(home, or))
	}
	for _, folder := range at {
		for _, name := range names {
			all = append(all, filepath.Join(folder, name))
		}
	}
	return all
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
	work := place(dir)
	for _, p := range all {
		// The person has opened a folder in there, so that is what they want.
		if at := place(p); at != "" && !slices.Contains(out, at) && !holds(at, work) {
			out = append(out, at)
		}
	}
	return out
}

// closedIn are the closed ones that lie in the project, such as in a home folder.
func closedIn(dir string) []string {
	work := place(dir)
	return slices.DeleteFunc(closed(dir), func(p string) bool { return !holds(work, p) })
}

// place is where something really is, or "" when it isn't there.
func place(p string) string {
	at, _ := filepath.EvalSymlinks(p)
	return at
}

// holds reports whether p is in folder or is that folder.
func holds(folder, p string) bool {
	rel, err := filepath.Rel(folder, p)
	return err == nil && filepath.IsLocal(rel)
}

// profiles tells Codex what its sandbox allows in each mode, and with which one
// it starts. They win over what the person's or the project's own settings for
// Codex say. With --sandbox beside them they would not count.
func profiles(r rules, o provider.Options) []string {
	read := mayRead(o)
	args := []string{
		"-c", "permissions={" + AskProfile + "={filesystem={" + read + `,":workspace_roots"={"."="read"}},network={enabled=false}},` +
			AutoProfile + "={filesystem={" + read + `,":tmpdir"="write",":slash_tmp"="write",":workspace_roots"={"."="write",".git"="read",".codex"="read",".agents"="read"}},network={enabled=false}}}`,
		"-c", "default_permissions=" + quote(r.profile),
	}
	// With such a list Codex takes the folder that it works in for the top of the
	// project, and leaves out an AGENTS.md above. This name leads to a repository
	// only from its real top.
	if top := toolfiles.Top(o.Dir); top != "" && top != filepath.Clean(o.Dir) {
		args = append(args, "-c", "project_root_markers=["+quote("../"+filepath.Base(top)+"/.git")+"]")
	}
	return args
}
