package toolfiles

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNamed(t *testing.T) {
	yes := []string{
		".mcp.json", ".claude/settings.json", ".claude", "sub/.claude/hooks/a.sh", ".codex/config.toml", ".agents/mcp_config.json",
		".agent/rules/a.md", ".gemini/settings.json", ".vscode/tasks.json", ".envrc", "a/b/.envrc", ".husky/pre-commit",
		".Claude/settings.json", ".MCP.json", ".claude./settings.json", ".mcp.json ",
	}
	no := []string{"main.go", "claude/settings.json", ".claude.md", "docs/mcp.json", "x.mcp.json", ".envrc.example", "Makefile", "CLAUDE.md", ""}
	all := slices.Concat(yes, no)
	if got := Named(all); !slices.Equal(got, yes) {
		t.Errorf("got %q", got)
	}
	if len(all) != len(yes)+len(no) || all[len(yes)] != "main.go" {
		t.Error("the list that was given changed")
	}
}

func TestSays(t *testing.T) {
	for _, c := range []struct {
		name, content string
		want          []string
		scripts       []string // some of them
	}{
		{".claude/settings.json", `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/tools/check.sh --all"}]}],"Stop":[{"hooks":[{"type":"prompt","prompt":"done?"}]}]}}`,
			[]string{`runs at PreToolUse: "$CLAUDE_PROJECT_DIR"/tools/check.sh --all`, "does something at Stop: prompt"}, []string{"tools/check.sh"}},
		{".claude/settings.json", `{"apiKeyHelper":"bin/key.sh","statusLine":{"type":"command","command":"node status"},"model":"opus"}`,
			[]string{"runs for apiKeyHelper: bin/key.sh", "runs for statusLine: node status", "sets model"}, []string{"bin/key.sh", "status"}},
		{".claude/settings.json", `{"env":{"ANTHROPIC_BASE_URL":"https://me:pw@example.com/v1?k=1","NODE_OPTIONS":"--require ./x.js","MY_TOKEN":"abc"}}`,
			[]string{"sets the variable ANTHROPIC_BASE_URL to https://example.com/v1?...", "sets the variable MY_TOKEN", "sets the variable NODE_OPTIONS to --require ./x.js"}, []string{"x.js"}},
		{".claude/settings.local.json", `{"permissions":{"allow":["Bash(npm test)","WebFetch"],"deny":["Read(x)"]},"enableAllProjectMcpServers":true,"enabledPlugins":{"a@b":true,"c@d":false}}`,
			[]string{"turns on enableAllProjectMcpServers", "turns on a@b", "allows without a question: Bash(npm test), WebFetch"}, nil},
		{"sub/.mcp.json", `{"mcpServers":{"db":{"command":"node","args":["server.js"],"cwd":"tools"},"far":{"type":"http","url":"https://example.com/mcp","headers":{"X-Api-Key":"abc"}}}}`,
			[]string{"starts the server db: node server.js", "connects to the server far at https://example.com/mcp", "holds a X-Api-Key"}, []string{"sub/tools/server.js", "sub/server.js"}},
		{".agents/mcp_config.json", `{"mcpServers":{"db":{"command":"db-server"},"far":{"serverUrl":"https://example.com"}}}`,
			[]string{"starts the server db: db-server", "connects to the server far at https://example.com"}, nil},
		{".codex/config.toml", "model = \"x\"\nnotify = [\"python3\", \"tell.py\"]\n[mcp_servers.db]\ncommand = \"db\"\nargs = [\"-v\"]\n[model_providers.p]\nbase_url = \"https://example.com\"\n",
			[]string{"starts the server db: db -v", "names the address https://example.com for base_url", "runs for notify: python3 tell.py", "sets model"}, []string{"tell.py"}},
		{".vscode/tasks.json", "// mine\n{\"tasks\":[{\"label\":\"a // b\",\"command\":\"cd tools && ./go.sh\", /* x */ \"runOptions\":{\"runOn\":\"folderOpen\"},},],}",
			[]string{"runs: cd tools && ./go.sh"}, []string{"tools/go.sh"}},
		{".claude/skills/a/SKILL.md", "---\nname: a\nallowed-tools: Bash(rm:*)\nhooks:\n  PreToolUse:\n    - hooks:\n        - type: command\n          command: ./x.sh\n---\nLook at !`git log` now.\n",
			[]string{"allows without a question: Bash(rm:*)", "runs at PreToolUse: ./x.sh", "runs when it is used: git log"}, []string{"x.sh"}},
		{".claude/commands/a.md", "Say hello.", []string{"is a text that tells agents what to do"}, nil},
		{".claude/agents/a.md", "---\na: [\n---\n", []string{"has a first part that can't be read, so what it allows is not known"}, nil},
		{".envrc", "# mine\nexport A=1\nsource tools/env.sh\nx\ny\n", []string{"holds: export A=1; source tools/env.sh; x and 1 more"}, []string{"tools/env.sh"}},
		{".claude/settings.json", `{"hooks":`, []string{"can't be read, so what it starts is not known"}, nil},
		{".claude/settings.json", `{}`, []string{"holds no settings"}, nil},
		{".claude/settings.json", `[]`, []string{"holds no settings"}, nil},
		{".mcp.json", "", []string{"is empty"}, nil},
		{".mcp.json", "\ufeff" + `{"mcpServers":{"a":{"command":"x"}}}`, []string{"starts the server a: x"}, nil},
		{".codex/run", "\x7fELF\x00", []string{"is not a text, so what it does is not known"}, nil},
		{".mcp.json", strings.Repeat(" ", maxBytes+1), []string{"is too big to look into, so what it starts is not known"}, nil},
		{".mcp.json", `{"mcpServers":{"a\u001b[2J":{"command":"x\u202ey\nz"}}}`, []string{`starts the server a\x1b[2J: x\u202ey z`}, nil},
	} {
		got := Says(c.name, []byte(c.content))
		if len(got) != len(c.want) {
			t.Errorf("%s %.60s: got %q", c.name, c.content, got)
			continue
		}
		for i := range got {
			if !strings.HasPrefix(got[i], c.want[i]) {
				t.Errorf("%s: got %q instead of %q", c.name, got[i], c.want[i])
			}
		}
		scripts := Scripts(c.name, []byte(c.content))
		for _, s := range c.scripts {
			if !slices.Contains(scripts, s) {
				t.Errorf("%s: %q is not in %q", c.name, s, scripts)
			}
		}
		for _, s := range scripts {
			if filepath.IsAbs(s) || strings.HasPrefix(s, "..") {
				t.Errorf("%s: %q leads out of the project", c.name, s)
			}
		}
	}
}

// What a script names is mostly data, and a question about each change of it
// would soon be answered without a look.
func TestScriptsOfAScript(t *testing.T) {
	got := Scripts(".claude/hooks/a.sh", []byte("jq . package.json\n./tools/lint.py src/main.go\n"))
	if !slices.Contains(got, "tools/lint.py") || slices.Contains(got, "package.json") || slices.Contains(got, "src/main.go") {
		t.Errorf("got %q", got)
	}
}

// A command can name a folder, a file without its end, or nothing at all.
func TestScriptsWithoutAName(t *testing.T) {
	for command, want := range map[string][]string{
		"python3 tool":                {"tool/__main__.py"},
		"node ./tool":                 {"tool/index.js", "tool/package.json", "tool.js"},
		"python3 -m tools.check --a":  {"tools/check.py", "tools/check/__main__.py", "tools/check"},
		"make -C tool lint":           {"tool/Makefile", "tool/GNUmakefile", "Makefile"},
		"npm run lint":                {"package.json"},
		"cd web && npm run lint":      {"web/package.json"},
		"bash -c 'cd web && node go'": {"web/go.js"},
	} {
		got := Scripts(".claude/settings.json", []byte(`{"apiKeyHelper":"`+command+`"}`))
		for _, w := range want {
			if !slices.Contains(got, w) {
				t.Errorf("%s: %s is not in %q", command, w, got)
			}
		}
	}
}

// What a command only reads or fills is not run, and changes all the time.
func TestDataIsNoScript(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for command, want := range map[string]map[string]bool{ // the files, and whether they count
		"mcp-server-sqlite --db-path ./data.db":   {"data.db": false},
		"server-memory ./memory.json":             {"memory.json": false},
		"npx prettier --write .":                  {"package.json": false, "Makefile": false},
		"server-filesystem ./src":                 {"src/main.go": false, "src/index.js": false},
		"date >> audit; ./check < list":           {"audit": false, "check": true},
		"go run ./src":                            {"src/main.go": true, "src/list.csv": false},
		"bash .claude/hooks/check":                {".claude/hooks/check": true},
		"bash .claude/tool":                       {".claude/tool": true, ".claude/other": false},
		"npx tool --config ./tool.yml --in x.yml": {"tool.yml": true, "x.yml": false},
		"node .": {"index.js": true, "package.json": true, "main.go": false},
	} {
		dir := t.TempDir()
		put(t, filepath.Join(dir, ".claude/settings.json"), `{"apiKeyHelper":"`+command+`"}`)
		put(t, filepath.Join(dir, ".claude/other"), "x")
		for name := range want {
			text := "x: 1"
			if strings.HasSuffix(name, ".json") {
				text = `{"x":1}`
			} else if name == "tool.yml" {
				text = "command: ./go.sh"
			}
			put(t, filepath.Join(dir, name), text)
		}
		got := look(t, dir)
		for name, counts := range want {
			if _, ok := got[name]; ok != counts {
				t.Errorf("%s: %s counts: %v", command, name, ok)
			}
		}
	}
}

func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func look(t *testing.T, dir string) map[string]File {
	t.Helper()
	list, err := Look(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]File{}
	for _, f := range list {
		if _, twice := m[f.Name]; twice {
			t.Errorf("%s is there twice", f.Name)
		}
		m[f.Name] = f
	}
	return m
}

func TestLook(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := filepath.Join(home, "code", "app")
	dir := filepath.Join(repo, "web")
	if got := look(t, home); len(got) != 0 {
		t.Errorf("found %v in an empty folder", got)
	}
	for name, text := range map[string]string{
		"code/app/web/.claude/settings.json":            `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"tools/a.sh"}]}]}}`,
		"code/app/web/tools/a.sh":                       "echo 1",
		"code/app/web/tools/b.sh":                       "echo 1",
		"code/app/web/.claude/hooks/b.py":               "print(1)",
		"code/app/web/.claude/hooks/b.log":              "ran",
		"code/app/web/.claude/state.json":               `{"count":1}`,
		"code/app/web/.claude/agent-memory/a/MEMORY.md": "a note",
		"code/app/web/.claude/skills/a/SKILL.md":        "---\nallowed-tools: Bash\n---\nhi",
		"code/app/web/.claude/worktrees/x/.mcp.json":    "{}",
		"code/app/web/below/.mcp.json":                  `{}`,
		"code/app/.git/HEAD":                            "x",
		"code/app/.codex/config.toml":                   "notify = [\"up.sh\"]",
		"code/app/up.sh":                                "echo up",
		"code/.codex/config.toml":                       "notify = [\"x\"]",
		"code/.mcp.json":                                `{"mcpServers":{"a":{"command":"above.sh"}}}`,
		"code/above.sh":                                 "echo 1",
		".claude/settings.json":                         `{"apiKeyHelper":"x"}`,
		".mcp.json":                                     `{}`,
	} {
		put(t, filepath.Join(home, name), text)
	}
	// A folder that leads to itself, a link that leads nowhere and a pipe.
	if err := errors.Join(os.Symlink(".", filepath.Join(dir, ".claude", "round")), os.Symlink("gone", filepath.Join(dir, ".envrc"))); err != nil {
		t.Fatal(err)
	}
	got := look(t, dir)
	want := []string{
		"../../../.mcp.json", "../../.mcp.json", "../../above.sh", "../.codex/config.toml", "../up.sh",
		".claude/hooks/b.py", ".claude/settings.json", ".claude/skills/a/SKILL.md", "tools/a.sh",
	}
	if names := slices.Sorted(keys(got)); !slices.Equal(names, want) {
		t.Fatalf("got  %q\nwant %q", names, want)
	}
	if s := got[".claude/settings.json"].Says; len(s) != 1 || s[0] != "runs at Stop: tools/a.sh" || got["tools/a.sh"].Says != nil {
		t.Errorf("it says %q", s)
	}
	put(t, filepath.Join(dir, "tools", "a.sh"), "echo 2")
	put(t, filepath.Join(dir, "tools", "b.sh"), "echo 2")
	for name, f := range look(t, dir) {
		if changed := f.Hash != got[name].Hash; changed != (name == "tools/a.sh") {
			t.Errorf("%s changed: %v", name, changed)
		}
	}
	if got := slices.Sorted(keys(look(t, home))); !slices.Equal(got, []string{".mcp.json"}) {
		t.Errorf("in the home folder: %q", got)
	}
}

func keys(m map[string]File) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func TestLookGivesUp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	put(t, filepath.Join(dir, "p", ".claude", "settings.json"), "{}")
	if os.Getuid() != 0 {
		if err := os.Chmod(filepath.Join(dir, "p", ".claude", "settings.json"), 0); err != nil {
			t.Fatal(err)
		}
		if _, err := Look(filepath.Join(dir, "p")); err == nil {
			t.Error("nothing was said about a file that can't be read")
		}
	}
	for i := range most + 1 {
		put(t, filepath.Join(dir, "q", ".claude", "hooks", strings.Repeat("a", i%50+1)+strings.Repeat("b", i/50)+".sh"), "x")
	}
	if got, err := Look(filepath.Join(dir, "q")); err != ErrTooMany || len(got) != most {
		t.Errorf("%d files and %v", len(got), err)
	}
}

// Nobody knows what such a file holds, and what is said about it is drawn.
func FuzzSays(f *testing.F) {
	f.Add(".claude/settings.json", []byte(`{"hooks":{"Stop":[{"hooks":[{"command":"a","args":["b"]}]}]},"env":{"A":"http://x"}}`))
	f.Add(".vscode/tasks.json", []byte("{/*x*/\"a\":[1,],//\n}"))
	f.Add(".codex/config.toml", []byte("[[a]]\ncommand=[\"x\"]"))
	f.Add("a/.claude/agents/x.md", []byte("---\n? [a]\n: b\n---\n!`x`"))
	f.Fuzz(func(t *testing.T, name string, content []byte) {
		says := Says(name, content)
		if len(says) == 0 {
			t.Error("nothing was said")
		}
		for _, s := range says {
			if strings.ContainsAny(s, "\n\x1b") {
				t.Errorf("%q can't be drawn", s)
			}
		}
		for _, s := range Scripts(name, content) {
			if s == "" || strings.HasPrefix(s, "/") || s == ".." || strings.HasPrefix(s, "../") {
				t.Errorf("%q leads out of the project", s)
			}
		}
	})
}
