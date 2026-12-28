package main

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/skills"
)

// hurry makes Border-line wait for a tool only this long.
func hurry(t *testing.T, d time.Duration) {
	was := moment
	t.Cleanup(func() { moment = was })
	moment = d
}

func running(pid string) bool {
	b, err := os.ReadFile("/proc/" + pid + "/stat")
	return err == nil && !strings.Contains(string(b), ") Z ")
}

// A tool that hangs ends, together with what it started, such as the real
// program when the tool is only a script that starts it.
func TestAskGivesUp(t *testing.T) {
	note := filepath.Join(t.TempDir(), "child")
	var child []byte
	for d := 100 * time.Millisecond; len(child) == 0; d *= 2 {
		if d > 10*time.Second {
			t.Fatal("the script never ran")
		}
		hurry(t, d)
		out, err := ask(exec.Command("sh", "-c", `sleep 600 & echo $! > "$0"; wait`, note), moment)
		if out != "" || !errors.Is(err, errSlow) {
			t.Fatalf("%q %v", out, err)
		}
		child, _ = os.ReadFile(note) // not there if the time was too short for that
	}
	if pid := strings.TrimSpace(string(child)); running(pid) {
		t.Errorf("%s is still running", pid)
	}
}

func TestAsk(t *testing.T) {
	for script, want := range map[string]struct {
		out string
		err string
	}{
		"echo '2.1.358 (Claude Code)'":          {"2.1.358 (Claude Code)", ""},
		"echo out; exit 1":                      {"out", errNo.Error()},
		"exit 126":                              {"", "it does not run: exit status 126"},
		"exec nothing-has-this-name":            {"", "it does not run: exit status 127"},
		"kill -9 $$":                            {"", "it does not run: signal: killed"},
		"head -c 100000 /dev/zero | tr '\\0' x": {strings.Repeat("x", 4096), ""},
	} {
		out, err := ask(exec.Command("sh", "-c", script), moment)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if out != want.out || got != want.err {
			t.Errorf("%s: %q %v", script, out, err)
		}
	}
	if _, err := ask(exec.Command("nothing-has-this-name"), moment); !errors.Is(err, exec.ErrNotFound) {
		t.Error(err)
	}
	// It has answered, and what it started goes on. That can be meant so.
	out, err := ask(exec.Command("sh", "-c", "sleep 600 & echo $!"), moment)
	pid, _ := strconv.Atoi(out)
	if pid == 0 || err != nil || !running(out) {
		t.Fatalf("%q %v", out, err)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
}

// A tool that hangs is something to do, and not "Nothing is missing". It is
// not asked a second question.
func TestCheckOfAToolThatHangs(t *testing.T) {
	hurry(t, 50*time.Millisecond)
	dir := t.TempDir()
	tool := filepath.Join(dir, "claude")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\necho \"$1\" >> '"+dir+"/asked'\nexec sleep 600\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default(agents.Rules())
	cfg.Tools["claude"] = config.Tool{Command: tool}
	var f finding
	checkTool(&f, cfg, agents.All[0])
	if f.out || strings.Join(f.say, "|") != "it does not answer|"+tool || len(f.todo) != 1 || !strings.Contains(f.todo[0], "Try: "+tool+" auth status") {
		t.Errorf("%+v", f)
	}
	if asked, _ := os.ReadFile(filepath.Join(dir, "asked")); strings.Contains(string(asked), "version") {
		t.Errorf("it was asked: %q", asked)
	}
}

// Someone whose requests go to another company should find that out here.
func TestStatusSaysWhereRequestsGo(t *testing.T) {
	home, project := person(t, "claude")
	t.Setenv("ANTHROPIC_BASE_URL", "")
	write(t, filepath.Join(home, "bin", "claude"), "#!/bin/sh\necho 2.1.358\n")
	look := func() string {
		var f finding
		checkTool(&f, config.Default(agents.Rules()), agents.All[0])
		return strings.Join(append(f.say, f.todo...), "\n")
	}
	if s := look(); !strings.Contains(s, "signed in") || strings.Contains(s, "requests") {
		t.Errorf("without such a setting: %s", s)
	}
	write(t, filepath.Join(home, ".claude", "settings.json"), `{"env": {"ANTHROPIC_BASE_URL": "http://localhost:20128", "ANTHROPIC_AUTH_TOKEN": "made-up"}}`)
	s := look()
	for _, want := range []string{"Its requests go to localhost:20128 and not to Anthropic.", "If you did not want Claude Code's requests to go to localhost:20128, take out ANTHROPIC_BASE_URL in ~/.claude/settings.json."} {
		if !strings.Contains(s, want) || strings.Contains(s, "made-up") {
			t.Errorf("%q is not in, or a key is:\n%s", want, s)
		}
	}
	// The same file is not one of a project, and the project has its own.
	write(t, filepath.Join(project, ".claude", "settings.json"), `{"env": {"ANTHROPIC_BASE_URL": "http://localhost:1"}}`)
	if s := look(); !strings.Contains(s, "take out ANTHROPIC_BASE_URL in the project's .claude/settings.json.") {
		t.Errorf("in a project:\n%s", s)
	}
	t.Chdir(home)
	if s := look(); !strings.Contains(s, "take out ANTHROPIC_BASE_URL in ~/.claude/settings.json.") {
		t.Errorf("in the home folder:\n%s", s)
	}
	// Claude itself knows when another company runs its models.
	write(t, filepath.Join(home, "bin", "claude"), "#!/bin/sh\necho '{\"loggedIn\": true, \"apiProvider\": \"bedrock\"}'\n")
	if s := look(); !strings.Contains(s, "Its requests go to Amazon Bedrock and not to Anthropic.") {
		t.Errorf("with Bedrock:\n%s", s)
	}
}

// Not every check has a time limit of its own. One that hangs does not keep
// the others from being shown.
func TestLookGivesUp(t *testing.T) {
	hurry(t, 50*time.Millisecond)
	home := t.TempDir()
	hold := filepath.Join(home, "hold")
	if err := os.WriteFile(hold, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(hold) })
	// The colors of a terminal in tmux are asked from tmux.
	if err := os.WriteFile(filepath.Join(home, "tmux"), []byte("#!/bin/sh\nwhile [ -e '"+hold+"' ]; do /bin/sleep 0.05; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"HOME": home, "PATH": home, "TERM": "xterm-256color", "COLORTERM": "", "TMUX": "yes", "XDG_DATA_HOME": "", "XDG_CONFIG_HOME": ""} {
		t.Setenv(k, v)
	}
	found := look(readSettings())
	if len(found) != 7+len(agents.All) {
		t.Errorf("%+v", found)
	}
	for _, f := range found {
		if f.about == "Terminal" && (strings.Join(f.say, "") != "This took too long to find out." || len(f.todo) != 1) {
			t.Errorf("%+v", f)
		}
	}
}

// What the agents share only gets a line when something is wrong with it.
func TestStatusOfWhatIsShared(t *testing.T) {
	home, project := person(t, "agy")
	says := func(want ...string) {
		t.Helper()
		f := finding{}
		cfg, _ := readSettings()
		shared(&f, cfg)
		if len(f.say) != len(want) || len(f.todo) != len(want) {
			t.Fatalf("%+v", f)
		}
		for i, w := range want {
			if all := f.say[i] + " " + f.todo[i]; !strings.Contains(all, w) || strings.Contains(all, home) || strings.Contains(all, "acme") {
				t.Errorf("%q is not about %q", all, w)
			}
		}
	}
	do := func(answers string, args ...string) {
		t.Helper()
		if out, err := tell(t, answers, args...); err != nil {
			t.Fatal(out, err)
		}
	}
	settings := filepath.Join(home, ".gemini/config/mcp_config.json")
	says()
	write(t, "greet/SKILL.md", greet)
	write(t, "greet/greet.py", "pass\n")
	do("y\n", "skills", "add", "greet")
	do("y\ny\n", "mcp", "add", "docs", "--everywhere", "https://example.com/mcp")
	do("y\n", "mcp", "add", "here", "https://example.com/here")
	compiled := filepath.Join(skills.Pool(), "greet/__pycache__/greet.pyc")
	write(t, compiled, "")
	says()
	if _, err := os.Stat(compiled); err != nil {
		t.Error("it does more than to look:", err)
	}
	do("n\n", "mcp", "remove", "docs")
	do("n\n", "mcp", "remove", "here")
	says("Antigravity's settings differ")
	write(t, filepath.Join(skills.Pool(), "greet/SKILL.md"), greet+"more\n")
	says("not what you added any more: 1", "borderline mcp update")
	if err := os.RemoveAll(filepath.Join(skills.Pool(), "greet")); err != nil {
		t.Fatal(err)
	}
	// The one that was removed is still in there.
	write(t, settings, "// mine\n{}")
	says("folder is gone: 1", "is not plain JSON")
	// What is wrong with the list can be private.
	for _, bad := range []string{`"command": "x", "projects": ["~/Work/acme"]`, `"command": "KEY=acme npx"`, `"url": "example.com/?key=acme"`} {
		write(t, filepath.Join(home, ".config/borderline/mcp.json"), `{"servers": {"docs": {`+bad+`}}}`)
		says("borderline skills", "This says what is wrong with it: borderline mcp")
		if _, err := tell(t, "", "mcp"); err == nil || !strings.Contains(err.Error(), "acme") {
			t.Error(err)
		}
	}
	if left := files(t, filepath.Join(project, ".git")); len(left) != 1 {
		t.Error(left)
	}
}

// The settings of an agent that the person does not use are no matter, unless
// something is in there that should not be.
func TestStatusOfAnAgentThatIsNotUsed(t *testing.T) {
	const comment = "// mine\n{}" // which is not plain JSON
	for _, c := range []struct{ why, tool, config string }{
		{"not installed", "claude", ""},
		{"not among the tiles", "agy", "tiles = [\"claude\"]\n"},
	} {
		t.Run(c.why, func(t *testing.T) {
			home, _ := person(t, c.tool)
			write(t, filepath.Join(home, ".config/borderline/config.toml"), c.config)
			settings := filepath.Join(home, ".gemini/config/mcp_config.json")
			check := func(want string) {
				t.Helper()
				f := finding{}
				cfg, err := readSettings()
				if err != nil {
					t.Fatal(err)
				}
				if shared(&f, cfg); len(f.todo) > 1 || !strings.Contains(strings.Join(append(f.say, f.todo...), " "), want) || want == "" && len(f.say) > 0 {
					t.Errorf("%q: %+v", want, f)
				}
			}
			if _, err := tell(t, "y\nn\n", "mcp", "add", "docs", "--everywhere", "https://example.com/mcp"); err != nil {
				t.Fatal(err)
			}
			check("") // it is not in there, and need not be
			write(t, settings, comment)
			check("")

			if err := os.Remove(settings); err != nil {
				t.Fatal(err)
			}
			agy := filepath.Join(home, "bin/agy")
			write(t, agy, "#!/bin/sh\n")
			if err := os.Chmod(agy, 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := tell(t, "y\n", "mcp", "update"); err != nil {
				t.Fatal(err)
			}
			if c.config == "" {
				if err := os.Remove(agy); err != nil {
					t.Fatal(err)
				}
			}
			check("") // it is in there, and right
			if _, err := tell(t, "n\n", "mcp", "remove", "docs"); err != nil {
				t.Fatal(err)
			}
			check("Antigravity's settings differ")
			write(t, settings, comment)
			check("is not plain JSON")
		})
	}
}

func TestOlder(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"2.39.5", "2.40", true}, {"2.40", "2.40", false}, {"2.40.1", "2.40", false}, {"2.9.0", "2.10", true}, {"3.0", "2.40", false}} {
		if older(c.a, c.b) != c.want {
			t.Errorf("%s older than %s: %v", c.a, c.b, !c.want)
		}
	}
}

// The question can stay open for long.
func TestSetupLeavesAFileThatCameMeanwhile(t *testing.T) {
	home, _ := person(t)
	path := filepath.Join(home, ".config/borderline/config.toml")
	const theirs = "worktrees = false\n"
	var out strings.Builder
	in := bufio.NewReader(&meanwhile{do: func() { write(t, path, theirs) }})
	if offerSettings(in, &out) || !strings.Contains(out.String(), "No settings file was made: ~/.config/borderline/config.toml changed in the meantime") {
		t.Error(out.String())
	}
	if b, _ := os.ReadFile(path); string(b) != theirs {
		t.Errorf("%s", b)
	}
}
