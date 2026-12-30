package codex

import (
	"cmp"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
	"github.com/blightedodyssey/hack.s/internal/worktree"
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
	repository, worktrees := toolfiles.Repository(o.Dir), filepath.Join(config.DataDir(), "worktrees")
	var projects []string
	for _, p := range o.Projects {
		projects = append(projects, config.Expand(p))
	}
	home, _ := os.UserHomeDir()
	home = place(home)
	wide := func(at string) bool { return home != "" && holds(at, home) } // with all of the home folder
	// Here an agent can put another link in the place of one. So what one leads to
	// now is named, and not the link. In auto Codex wouldn't even start with it.
	links := []string{o.Dir, work}
	for _, p := range slices.Concat(repository, projects, []string{worktrees, os.TempDir(), "/tmp"}) {
		if !wide(place(p)) {
			links = append(links, p)
		}
	}
	system := true
	read := func(always bool, paths ...string) {
		for _, p := range paths {
			at := place(p)
			if at == "" && always {
				at = p
			}
			if at != "" && slices.ContainsFunc(links, func(f string) bool { return p != f && holds(f, p) }) {
				p = at
			}
			known := false
			for name, is := range named {
				known = known || holds(name, p) && (is == "" || holds(is, at))
			}
			switch {
			case known, at == "", !filepath.IsAbs(p), p == "/":
			case holds(work, at): // the mode says what it may do in the project
			case !system && wide(at): // also when no keys are in there yet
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
	system = false
	// Codex begins its sandbox by starting itself in there, and leaves files for it.
	read(false, program(cmp.Or(o.Command, "codex")))
	read(true, in("CODEX_HOME", ".codex", "shell_snapshots", "skills")...)
	read(false, repository...)
	// Of the folders with projects, only the open one: another project can hold
	// keys of its own, such as a .env that git ignores. Its folder is still
	// named among the links above, so a link into it is followed.
	read(false, copiesOf(work, worktrees))
	read(false, slices.DeleteFunc(tools(), holdsKey)...)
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
	// What stands in a bin folder is often a small start for what lies beside it.
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		lib := filepath.Join(filepath.Dir(p), "lib")
		if at := place(p); filepath.Base(at) == "bin" && place(lib) == filepath.Join(filepath.Dir(at), "lib") { // no link to anywhere else
			all = append(all, lib)
		}
	}
	// Skills, and what the person tells every agent.
	skills := slices.Concat(in("", "", ".agents/skills"), in("CLAUDE_CONFIG_DIR", ".claude", "skills"), in("CODEX_HOME", ".codex", "skills"))
	for _, folder := range skills {
		found, _ := os.ReadDir(folder)
		for _, e := range found {
			if e.Type() == os.ModeSymlink {
				all = append(all, place(filepath.Join(folder, e.Name())))
			}
		}
	}
	return slices.Concat(all, skills,
		in("", "", "go", "sdk", ".rustup", ".npm", ".npm-global", ".nvm", ".fnm", ".volta", ".bun", ".deno/bin", ".yarn", ".pyenv", ".virtualenvs", ".rbenv", ".rvm",
			".asdf", ".sdkman", ".jdks", ".m2/repository", ".m2/wrapper", ".gradle/caches", ".gradle/wrapper", ".gradle/jdks", ".nuget/packages", ".opam", ".local/bin", ".local/lib"),
		in("CARGO_HOME", ".cargo", "bin", "env", "config.toml", "registry", "git"),
		in("XDG_DATA_HOME", ".local/share", "mise", "pnpm", "fnm", "uv/python", "uv/tools", "pipx", "virtualenvs", "gem/ruby", "omarchy"),
		in("XDG_STATE_HOME", ".local/state", "mise"),
		in("XDG_CACHE_HOME", ".cache", "go-build", "gopls", "goimports", "golangci-lint", "staticcheck", "sccache", "ccache", "node", "pnpm", "yarn", "deno",
			"uv", "pip", "pypoetry", "mise"),
		in("", "", ".gitconfig", ".gitignore_global", ".gitignore"),
		in("XDG_CONFIG_HOME", ".config", "git/config", "git/ignore", "git/attributes", "go", "mise/config.toml",
			// How the desktop looks, for work on it.
			"omarchy", "hypr", "waybar", "walker", "mako", "alacritty", "ghostty", "kitty", "nvim", "tmux", "starship.toml"),
		in("CLAUDE_CONFIG_DIR", ".claude", "CLAUDE.md"),
		in("CODEX_HOME", ".codex", "AGENTS.md", "prompts", "plugins", "packages"),
		in("", "", "Pictures"),
	)
}

// copiesOf is the folder with the agents' copies of the open project, or "".
// The copies of other projects are left out with those projects.
func copiesOf(work, worktrees string) string {
	all := place(worktrees)
	if all == "" {
		return ""
	}
	if rel, err := filepath.Rel(all, work); err == nil && filepath.IsLocal(rel) {
		first, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		return filepath.Join(all, first)
	}
	if top := place(toolfiles.Top(work)); top != "" {
		return worktree.CopiesOf(top, filepath.Dir(worktrees))
	}
	return ""
}

// keyIn is how a key is written into a settings file that tools lists: git's
// url.insteadOf or http.extraHeader, Cargo's token, and mise's [env] with keys.
var keyIn = regexp.MustCompile(`(?im)^\s*(extraheader|token|password)\s*=|://[^/\s@:]+:[^/\s@]+@|://(gh[opsu]_|github_pat_|glpat-|x-access-token|oauth2)[^/\s@]*@|^\s*[a-z0-9_]*(_key|_token|_secret|password)\s*=`)

// holdsKey reports whether a settings file holds a key. Such a file is not read
// without a question, also when it is one that a tool needs.
func holdsKey(p string) bool {
	info, err := os.Stat(p)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if info.Size() > 1<<20 {
		return true
	}
	b, err := os.ReadFile(p)
	return err != nil || keyIn.Match(b)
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
	read, tmp := mayRead(o), `,":slash_tmp"="write"`
	if slices.ContainsFunc(closed(o.Dir), func(p string) bool { return holds("/tmp", p) }) {
		tmp = "" // such as for a home folder in there
	}
	args := []string{
		"-c", "permissions={" + AskProfile + "={filesystem={" + read + `,":workspace_roots"={"."="read"}},network={enabled=false}},` +
			AutoProfile + "={filesystem={" + read + `,":tmpdir"="write"` + tmp + `,":workspace_roots"={"."="write",".git"="read",".codex"="read",".agents"="read"}},network={enabled=false}}}`,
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
