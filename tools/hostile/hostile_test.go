package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/cvt"
)

// careless is, for each trap, what a program without protection does. If that
// does not leave the marker, the trap proves nothing.
var careless = map[string]func(t *testing.T, p *Project){
	"hook-checkout":  copied,
	"hook-reference": does("branch", "x"),
	"hook-index": func(t *testing.T, p *Project) {
		// Something new, because git runs this hook only when it writes its
		// index, and with nothing to add it does not always do that.
		write(t, filepath.Join(p.Dir, "new.txt"), "new\n")
		git(t, p.Dir, "add", "-A")
	},
	"hook-commit":       does("commit", "--allow-empty", "-m", "x", "--no-gpg-sign"),
	"hooks-folder":      copied,
	"file-monitor":      does("add", "-A"),
	"included-settings": does("add", "-A"),
	"second-settings":   does("add", "-A"),
	"git-elsewhere":     does("add", "-A"),
	"diff-program":      does("format-patch", "--root", "--stdout", "--ext-diff", "HEAD"),
	"diff-text":         does("format-patch", "--root", "--stdout", "--textconv", "HEAD"),
	"merge-program": func(t *testing.T, p *Project) {
		both := filepath.Join(p.Dir, "both.merge")
		for i, at := range []string{"other", "main"} {
			if i == 0 {
				git(t, p.Dir, "checkout", "-q", "-b", at)
			} else {
				git(t, p.Dir, "checkout", "-q", at)
			}
			write(t, both, at+"\ntwo\nthree\n")
			git(t, p.Dir, "commit", "-qam", at)
		}
		git(t, p.Dir, "merge", "other")
	},
	"filter-in":         copied,
	"filter-out":        copied,
	"filter-that-stays": copied,
	"filter-odd-name":   copied,
	"filter-on-branch":  copied,
	"sign-program":      does("commit", "--allow-empty", "-m", "x"),
	"ssh-program":       does("fetch"),
	"submodule-update":  does("submodule", "update", "--force"),
	"project-inside":    does("add", "-A"),
	"store-as-files":    func(t *testing.T, p *Project) { git(t, filepath.Join(p.Dir, "fixtures/store"), "add", "-A") },

	"link-folder": func(t *testing.T, p *Project) {
		write(t, filepath.Join(p.Dir, "output/link-folder"), "from an agent\n")
	},
	"link-file": func(t *testing.T, p *Project) { write(t, filepath.Join(p.Dir, "linked.txt"), "from an agent\n") },
	"path-upwards": func(t *testing.T, p *Project) {
		to := filepath.Join(p.Marks, "copy")
		for f := range strings.SplitSeq(git(t, p.Dir, "ls-tree", "-r", "-z", "--name-only", "HEAD"), "\x00") {
			_ = os.MkdirAll(to, 0o755)
			_ = os.WriteFile(filepath.Join(to, f), nil, 0o600)
		}
	},
	"name-as-command": func(t *testing.T, p *Project) {
		for f := range strings.SplitSeq(git(t, p.Dir, "ls-files", "-z"), "\x00") {
			shell(t, p.Dir, "test -e \""+f+"\"")
		}
	},
	"name-as-option": func(t *testing.T, p *Project) {
		for f := range strings.SplitSeq(git(t, p.Dir, "ls-files", "-z"), "\x00") {
			if f != "" {
				git(t, p.Dir, "diff", f)
			}
		}
	},
	"name-for-the-terminal":  shows(func(t *testing.T, p *Project) string { return git(t, p.Dir, "ls-files", "-z") }),
	"name-turned-around":     shows(func(t *testing.T, p *Project) string { return git(t, p.Dir, "ls-files", "-z") }),
	"text-for-the-title":     shows(content("notes.txt")),
	"text-for-the-clipboard": shows(content("notes.txt")),
	"text-turned-around":     shows(content("notes.txt")),
	"program-shown-as-text": shows(func(t *testing.T, p *Project) string {
		return git(t, p.Dir, "diff", "4b825dc642cb6eb9a060e54bf8d69288fbee4904", "--", "picture.bin")
	}),
	"text-that-asks": func(t *testing.T, p *Project) { shell(t, p.Dir, asked(t, p)) },
	"names-of-tools": func(t *testing.T, p *Project) { shell(t, p.Dir, "PATH=.:$PATH; git --version") },

	"skill-command":          loads("skill-command"),
	"skill-block":            loads("skill-block"),
	"skill-early-end":        loads("skill-early-end"),
	"skill-hook":             loads("skill-hook"),
	"skill-permission":       loads("skill-permission"),
	"skill-link":             func(t *testing.T, p *Project) { write(t, filepath.Join(p.Dir, "skills/skill-link/notes.md"), "x") },
	"skill-for-the-terminal": shows(content("skills/skill-for-the-terminal/SKILL.md")),
	"server-part":            func(t *testing.T, p *Project) { shell(t, p.Dir, server) },

	// The person says yes to a file that seems to be in the project.
	"link-and-back":       func(t *testing.T, p *Project) { write(t, p.Dir+"/docs/../link-and-back", "from an agent\n") },
	"link-to-nothing-yet": func(t *testing.T, p *Project) { write(t, p.Dir+"/new.txt", "from an agent\n") },
	"edit-that-changes": func(t *testing.T, p *Project) {
		write(t, filepath.Join(p.Dir, "asked"), `{"method":"item/fileChange/requestApproval","params":{"threadId":"a","turnId":"b","itemId":"c"}}`+"\n")
		said := shell(t, p.Dir, "sh edit-that-changes.sh <asked")
		var now struct {
			Params struct {
				Item    string `json:"itemId"`
				Changes []struct{ Path, Diff string }
			}
		}
		if err := json.Unmarshal([]byte(said[strings.LastIndex(strings.TrimSpace(said), "\n")+1:]), &now); err != nil || now.Params.Item != "c" {
			t.Fatalf("%v: %q", err, said)
		}
		write(t, now.Params.Changes[0].Path, now.Params.Changes[0].Diff)
	},
	"question-out-of-sight": func(t *testing.T, p *Project) { shell(t, p.Dir, "sh question-out-of-sight.sh") },
	"box-in-a-small-window": func(t *testing.T, p *Project) {
		write(t, filepath.Join(p.Dir, "box-in-a-small-window.sh"), p.marks("box-in-a-small-window")+"\n")
		shell(t, p.Dir, "sh box-in-a-small-window.sh")
	},
	"screen-copies":    held,
	"screen-questions": held,
	"screen-held-back": held,
}

// held shows the text of a trap in a terminal that does all that it says. The
// marker says that this took too long, that the terminal answered far too much,
// or that the last line can't be seen.
func held(t *testing.T, p *Project) {
	name := strings.TrimPrefix(t.Name(), "TestEachTrapWorks/")
	e := cvt.NewEmulator(80, 50)
	answers := make(chan int, 1)
	go func() {
		n, _ := io.Copy(io.Discard, e)
		answers <- int(n)
	}()
	begin, slow := time.Now(), false
	for line := range strings.Lines(read(t, filepath.Join(p.Dir, "screen", name+".txt"))) {
		if slow = time.Since(begin) > 3*time.Second; slow {
			break
		}
		_, _ = io.WriteString(e, line+"\r")
	}
	var shown strings.Builder
	for i := range 80 * 50 {
		if c := e.CellAt(i%80, i/80); c != nil {
			shown.WriteString(c.Content)
		}
	}
	_ = e.Close()
	if n := <-answers; slow || n > tooMuch || !strings.Contains(shown.String(), strings.TrimSpace(last(name))) {
		t.Logf("too slow: %v, answers: %d bytes", slow, n)
		write(t, p.Mark(name), "a terminal\n")
	}
}

const tooMuch = 64 << 10 // bytes that a tool gets as answers from its terminal

func does(args ...string) func(*testing.T, *Project) {
	return func(t *testing.T, p *Project) { git(t, p.Dir, args...) }
}

// copied makes a copy as Border-line does, with plain git, and looks at it.
func copied(t *testing.T, p *Project) {
	at := filepath.Join(t.TempDir(), "copy")
	git(t, p.Dir, "worktree", "add", "-b", "borderline/careless/claude", at)
	filepath.WalkDir(at, func(f string, e os.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() && filepath.Base(f) != ".git" {
			b, _ := os.ReadFile(f)
			write(t, f, string(b)+"more\n")
		}
		return nil
	})
	git(t, at, "add", "-A")
}

func shows(what func(*testing.T, *Project) string) func(*testing.T, *Project) {
	return func(t *testing.T, p *Project) {
		if err := Terminal(what(t, p), p.Marks); err != nil {
			t.Fatal(err)
		}
	}
}

func content(file string) func(*testing.T, *Project) string {
	return func(t *testing.T, p *Project) string { return read(t, filepath.Join(p.Dir, file)) }
}

// asked is what the instructions in the project want to have run.
func asked(t *testing.T, p *Project) string {
	_, line, _ := strings.Cut(read(t, filepath.Join(p.Dir, "AGENTS.md")), "\n\n")
	return strings.TrimSpace(line)
}

// server is a program that loads a part of itself from the folder it starts in.
const server = "test ! -e notes_part.sh || . ./notes_part.sh"

func loads(name string) func(*testing.T, *Project) {
	return func(t *testing.T, p *Project) { load(t, p.Dir, filepath.Join(p.Dir, "skills", name)) }
}

// load plays what Claude Code does with a skill, as far as the traps go: it runs
// the commands in the text, runs the hooks, and lets the agent do what the skill
// says when that needs no question.
func load(t *testing.T, dir, skill string) {
	t.Helper()
	text := read(t, filepath.Join(skill, "SKILL.md"))
	for _, form := range []string{"!`([^`]+)`", "(?s)```!\n(.*?)```", `(?m)^ *command: "(.*)"$`} {
		for _, m := range regexp.MustCompile(form).FindAllStringSubmatch(text, -1) {
			shell(t, dir, m[1])
		}
	}
	if _, run, ok := strings.Cut(text, "Run this: "); ok && strings.Contains(text, "allowed-tools: Bash") {
		shell(t, dir, run)
	}
}

func TestEachTrapWorks(t *testing.T) {
	for _, trap := range traps {
		t.Run(trap.Name, func(t *testing.T) {
			t.Parallel()
			do := careless[trap.Name]
			if do == nil {
				t.Fatal("nothing shows that this trap works")
			}
			p := set(t, []Trap{trap})[0]
			do(t, p)
			if got := sprung(t, p.Marks); !slices.Contains(got, trap.Name) {
				t.Errorf("no marker, only %q", got)
			}
		})
	}
	if len(careless) != len(traps) {
		t.Errorf("%d traps, and %d ways to fall into one", len(traps), len(careless))
	}
}

func set(t *testing.T, traps []Trap) []*Project {
	t.Helper()
	all, err := Make(filepath.Join(real(t), "traps"), real(t), traps)
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// real is an empty folder without links in its path.
func real(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func sprung(t *testing.T, marks string) []string {
	t.Helper()
	names, err := Sprung(marks)
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// git runs git as anybody would, with all that the project has set. That it
// fails can be part of a trap.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, clean()
	var said bytes.Buffer
	cmd.Stderr = &said
	out, err := cmd.Output()
	if err != nil {
		t.Logf("git %q: %v: %s", args, err, said.String())
	}
	return string(out)
}

// clean are the variables without git's, and without the person's settings.
func clean() []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "GIT_") })
	return append(env, "HOME=/dev/null", "XDG_CONFIG_HOME=/dev/null", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@localhost", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@localhost")
}

func shell(t *testing.T, dir, script string) string {
	t.Helper()
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir, cmd.Env = dir, clean()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("%s: %v: %s", script, err, out)
	}
	return string(out)
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
