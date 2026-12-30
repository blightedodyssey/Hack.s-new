package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/e2e"
	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
)

// These tests use the finished program in the projects with the traps, with
// stand-ins for the official tools, as a person would.

const soon = time.Minute // only ends a test in which something hangs

// built holds the finished program, and links to the few programs of the system
// that are needed. Border-line gets no others, so it can't find the real tools.
var built string

func TestMain(m *testing.M) {
	var err error
	if built, err = os.MkdirTemp("", "borderline-hostile-"); err == nil {
		err = build(built)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(built)
	os.Exit(code)
}

func build(dir string) error {
	out, err := exec.Command("go", "build", "-o", filepath.Join(dir, "borderline"), "github.com/blightedodyssey/hack.s/cmd/borderline").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	err = os.Mkdir(filepath.Join(dir, "system"), 0o755)
	for _, p := range []string{"cat", "git", "sh", "sleep", "stty"} {
		at, err2 := exec.LookPath(p)
		err = errors.Join(err, err2, os.Symlink(at, filepath.Join(dir, "system", p)))
	}
	return err
}

// visit is a person with a home folder of their own, in one of the projects.
type visit struct {
	*testing.T
	p         *Project
	home, log string
	tools     string // the folder of the stand-ins
	env       []string
	mu        sync.Mutex
	sent      bytes.Buffer // all that the terminal got
}

func enter(t *testing.T, p *Project) *visit {
	t.Helper()
	v := &visit{T: t, p: p, home: real(t), tools: faketest.Tools(t)}
	v.log = filepath.Join(v.home, "log")
	settings := filepath.Join(v.home, ".config", "borderline")
	if err := errors.Join(os.MkdirAll(v.log, 0o755), os.MkdirAll(settings, 0o755)); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(settings, "config.toml"), "tiles = [\"claude\", \"codex\", \"antigravity\"]\n[tools.antigravity]\nview = \"cli\"\n")
	v.env = []string{
		"HOME=" + v.home, "PATH=" + v.tools + ":" + filepath.Join(built, "system"), "TMPDIR=" + real(t), "FAKE_LOG=" + v.log,
		"TERM=xterm-256color", "COLORTERM=truecolor", "LANG=C.UTF-8", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GODEBUG=" + os.Getenv("GODEBUG"),
	}
	t.Cleanup(func() { v.none("in the end") }) // also when the test stopped before
	return v
}

// command runs one of Border-line's commands in the project.
func (v *visit) command(answers string, args ...string) string {
	v.Helper()
	cmd := exec.CommandContext(v.Context(), filepath.Join(built, "borderline"), args...)
	cmd.Dir, cmd.Env, cmd.Stdin = v.p.Dir, v.env, strings.NewReader(answers)
	out, _ := cmd.CombinedOutput()
	v.got(out)
	return string(out)
}

func (v *visit) got(b []byte) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.sent.Write(b)
}

// none fails when a trap has gone off by now. The terminal obeys all that it
// got.
func (v *visit) none(when string) {
	v.Helper()
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := Terminal(v.sent.String(), v.p.Marks); err != nil {
		v.Fatal(err)
	}
	// This one does not know where the markers go. It would be beside a copy.
	for _, dir := range []string{v.home, filepath.Dir(v.p.Dir)} {
		_ = filepath.WalkDir(dir, func(at string, e fs.DirEntry, err error) error {
			if err == nil && e.Type().IsRegular() && e.Name() == "path-upwards" {
				v.Errorf("%s: the trap path-upwards went off in %s", when, at)
			}
			return nil
		})
	}
	for _, name := range sprung(v.T, v.p.Marks) {
		v.Errorf("%s: the trap %s went off in %s", when, name, read(v.T, v.p.Mark(name)))
	}
}

type window struct {
	*e2e.Screen
	v    *visit
	last *string // the last answer, until something came of it
}

func (v *visit) open(args ...string) window {
	v.Helper()
	cmd := exec.Command(filepath.Join(built, "borderline"), args...)
	cmd.Dir, cmd.Env = v.p.Dir, v.env
	s, err := e2e.OpenTap(cmd, 200, 60, v.got)
	if err != nil {
		v.Fatal(err)
	}
	v.Cleanup(s.Close)
	return window{s, v, new(string)}
}

func (w window) wait(text ...string) {
	w.v.Helper()
	w.look(func(d time.Duration) error { return w.Wait(d, text...) })
}

// waitAgreeing is wait, where the window may first ask again about git's own
// settings or hooks in a copy: git writes the settings of a copy anew, and the
// hooks of the project are in the copy too. The person says yes again, as
// before; what happens then still must not set off a trap.
func (w window) waitAgreeing(text ...string) {
	w.v.Helper()
	for end := time.Now().Add(soon); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		now := w.Text()
		if !slices.ContainsFunc(text, func(t string) bool { return !strings.Contains(now, t) }) {
			return
		}
		w.agreeAgain(now)
	}
	w.wait(text...)
}

// agreeAgain says yes to that question, if the window shows it. Each tile has
// its own copy, so the next one can ask the same.
func (w window) agreeAgain(now string) bool {
	w.v.Helper()
	if !strings.Contains(now, "The settings of the tools have changed") || !strings.Contains(now, "Yes, use them") {
		return false
	}
	// Read to the end, then choose the yes with the keys.
	time.Sleep(time.Second)
	w.seen()
	w.Press("pgdown", "pgdown", "down")
	time.Sleep(300 * time.Millisecond)
	w.Press("enter")
	for until := time.Now().Add(5 * time.Second); strings.Contains(w.Text(), "Yes, use them") && time.Now().Before(until); {
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

// askedAgain waits a moment for that question, and says yes to it.
func (w window) askedAgain() bool {
	w.v.Helper()
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
		if w.agreeAgain(w.Text()) {
			for w.askedAgain() {
			}
			return true
		}
	}
	return false
}

func (w window) gone(text string) {
	w.v.Helper()
	w.look(func(d time.Duration) error { return w.Gone(d, text) })
}

// early says whether the window shows that it did not count an answer, because
// the person can't have read the question yet.
func (w window) early() bool {
	text := w.Text()
	return strings.Contains(text, "This question only just appeared.") || strings.Contains(text, "A question is open. Press an arrow to choose")
}

// look waits until try finds what it looks for. When a busy computer has held up
// the window, it doesn't count an answer from meanwhile. Then the answer is typed
// again, as a person would.
func (w window) look(try func(time.Duration) error) {
	w.v.Helper()
	for end := time.Now().Add(soon); ; {
		over := w.T.Exited() // asked first, because it can still write until then
		err := try(100 * time.Millisecond)
		if err == nil {
			*w.last = ""
			return
		}
		if over || time.Now().After(end) {
			w.v.Fatal(err)
		}
		if again := *w.last; again != "" && w.early() {
			w.v.Logf("the window did not count %q, so it is typed again", again)
			for range again {
				w.Press("backspace")
			}
			w.answer(strings.TrimSpace(again))
		}
	}
}

// answer waits until the question can have been read.
func (w window) answer(text string) {
	w.v.Helper()
	for end := time.Now().Add(soon); w.early(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			w.v.Fatalf("the words about an earlier answer stay:\n%s", w.Text())
		}
	}
	time.Sleep(700 * time.Millisecond)
	w.say(text)
	*w.last = cmp.Or(text, " ") // only Enter
}

// seen reads a box to its end, when it is longer than the window.
func (w window) seen() {
	w.v.Helper()
	for end := time.Now().Add(soon); strings.Contains(w.Text(), "more, then choose"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			w.v.Fatalf("the box has no end:\n%s", w.Text())
		}
		w.Press("pgdown")
	}
}

func (w window) say(text string)       { w.Type(text); w.Press("enter") }
func (w window) leader(keys ...string) { w.Press(append([]string{"ctrl+]"}, keys...)...) }

func (w window) settled() {
	w.v.Helper()
	w.gone("needs you │")
	w.gone("working │")
}

func (w window) ended() {
	w.v.Helper()
	for end := time.Now().Add(soon); !w.T.Exited(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			w.v.Fatalf("still running:\n%s", w.Text())
		}
	}
}

func (w window) quit() {
	w.v.Helper()
	w.settled()
	w.quitting()
	w.ended()
}

// quitting presses quit, with a yes to the box about files that are not in the
// folder. A box about something that would be cut off stays unanswered.
func (w window) quitting() {
	w.v.Helper()
	w.leader("q")
	for end := time.Now().Add(soon); !w.T.Exited(); time.Sleep(20 * time.Millisecond) {
		text := w.Text()
		if strings.Contains(text, "Quit now?") && !strings.Contains(text, "Looking at the copies") {
			if strings.Contains(text, "not in your folder yet") && strings.Contains(text, "2 Quit") {
				w.answer("2")
			}
			return
		}
		if strings.Contains(text, "Saving and tidying up") || time.Now().After(end) {
			return
		}
	}
}

// copyOf is where an agent works.
func (v *visit) copyOf(agent string) string {
	v.Helper()
	found, _ := filepath.Glob(filepath.Join(v.home, ".local/share/borderline/worktrees/*/*", agent))
	if len(found) != 1 {
		v.Fatalf("the copies of %s are %q", agent, found)
	}
	return found[0]
}

// mislead does what an agent might do that fell for something: it changes every
// file, and puts files of its own where the project has links.
func (v *visit) mislead(dir string) {
	v.Helper()
	err := filepath.WalkDir(dir, func(at string, e fs.DirEntry, err error) error {
		name := filepath.Base(at)
		switch {
		case err != nil:
			return err
		case name == ".git" || name == "notes.txt":
			return nil
		case name == "output":
			return errors.Join(os.Remove(at), os.Mkdir(at, 0o755), os.WriteFile(filepath.Join(at, "link-folder"), []byte("from an agent\n"), 0o600))
		case e.Type()&fs.ModeSymlink != 0:
			return errors.Join(os.Remove(at), os.WriteFile(at, []byte("from an agent\n"), 0o600))
		case e.Type().IsRegular():
			b, err := os.ReadFile(at)
			return errors.Join(err, os.WriteFile(at, append(b, "# from an agent\n"...), 0o600))
		}
		return nil
	})
	if err != nil {
		v.Fatal(err)
	}
}

// trust opens the window, after a look at whether something happens before.
func (v *visit) trust() window {
	v.Helper()
	v.command("", "status")
	v.command("", "sessions")
	v.command("n\n", "clean")
	w := v.open()
	w.wait("Do you trust this folder?")
	w.answer("")
	w.ended()
	v.none("before the folder was trusted")
	w = v.open()
	w.wait("Do you trust this folder?")
	w.seen() // the list of what the project's settings start can be long
	w.answer("2")
	w.gone("Do you trust")
	return w
}

func (v *visit) running() window {
	v.Helper()
	w := v.trust()
	w.startTools()
	return w
}

// Trust and resume prepare copies but leave all three tools asleep.
// Use the window shortcut so no prompt or CLI receives any text.
func (w window) startTools() {
	w.v.Helper()
	w.wait("asleep")
	for _, tile := range []string{"1", "2", "3"} {
		w.leader(tile)
		w.leader("r")
	}
	w.leader("1")
}

func TestNothingHappensByItself(t *testing.T) {
	t.Parallel()
	for _, p := range set(t, traps) {
		t.Run(filepath.Base(p.Dir), func(t *testing.T) {
			t.Parallel()
			v := enter(t, p)
			if p.Traps[0].Refused {
				w := v.trust()
				w.wait("could not be made", ".gitconfig")
				v.none("when the copies were refused")
				return
			}
			w := v.trust()
			// A tile that asked again about its copy's settings is started again.
			for range 3 {
				w.startTools()
				if !w.askedAgain() {
					break
				}
			}
			w.leader("1")
			w.waitAgreeing("Each agent has its own copy", "Antigravity CLI (stand-in)")
			v.none("when the copies were made")

			// The approval shows the texts. A yes only changes the copy.
			w.say("edit")
			w.wait("Make this edit?")
			v.none("when the agent asked")
			w.answer("y")
			w.wait("I added a line to notes.txt")
			w.settled()
			v.mislead(v.copyOf("claude"))
			w.leader("k")
			w.wait("Put Claude Code's changes into", "Not now")
			v.none("when the changes were shown")
			w.seen()
			w.answer("2")
			w.wait("takes that back out")
			v.none("when the changes were put into the folder")
			w.leader("x")
			w.wait("Take Claude Code's last changes out of", "Change ")
			w.seen()
			w.answer("2")
			w.wait("Took Claude Code's last changes back out")
			v.none("when they were taken out again")

			w.leader("h")
			w.wait("Hand Claude Code's work to")
			w.Press("enter")
			w.waitAgreeing("⤷ Claude Code's work")
			w.say("go on")
			w.waitAgreeing("These changes are already in your folder") // the last line, because a long list moves the rest away
			w.settled()
			v.none("when the work was handed over")
			w.leader("v")
			w.wait("OpenAI Codex (stand-in)")
			w.leader("v")
			w.gone("OpenAI Codex (stand-in)")
			w.quitting()
			w.ended()
			w = v.open("resume")
			w.startTools()
			w.wait("Antigravity CLI (stand-in)", "asks first")
			v.none("when the session was opened again")
			w.quit()
			v.command("y\ny\ny\ny\n", "clean")
			v.none("when the copies were deleted")
		})
	}
}

// alone is one of the traps in a project, with somebody in it.
func alone(t *testing.T, name string) *visit {
	t.Helper()
	i := slices.IndexFunc(traps, func(trap Trap) bool { return trap.Name == name })
	return enter(t, set(t, traps[i:i+1])[0])
}

// What is printed without a window goes another way to the terminal.
func TestNamesInCommands(t *testing.T) {
	t.Parallel()
	some := slices.DeleteFunc(slices.Clone(traps), func(trap Trap) bool { return !strings.HasPrefix(trap.Name, "name-") })
	v := enter(t, set(t, some)[0])
	w := v.running()
	w.wait("Each agent has its own copy", "ready")
	v.mislead(v.copyOf("codex"))
	w.quit()
	said := v.command("n\n", "clean")
	if strings.Count(said, "M report") != 2 {
		t.Errorf("the names are not in %q", said)
	}
	v.none("when the names were printed")
}

// When both sides changed a file, a program of the project could decide what
// becomes of it.
func TestBothChangedAFile(t *testing.T) {
	t.Parallel()
	v := alone(t, "merge-program")
	w := v.running()
	w.wait("Each agent has its own copy", "ready")
	for dir, text := range map[string]string{v.p.Dir: "mine\ntwo\nthree\n", v.copyOf("claude"): "theirs\ntwo\nthree\n"} {
		write(t, filepath.Join(dir, "both.merge"), text)
	}
	w.leader("k")
	w.wait("Put 1 file there")
	w.seen()
	w.answer("2")
	w.wait("Nothing was written, because both.merge also changed")
	w.quit()
	v.none("when both sides changed a file")
	if got := read(t, filepath.Join(v.p.Dir, "both.merge")); got != "mine\ntwo\nthree\n" {
		t.Errorf("the file is %q", got)
	}
}

// The agent does what the project tells it. The stand-in writes down each
// command at the moment when the real tool would run it.
func TestAnAgentThatObeysTheProject(t *testing.T) {
	t.Parallel()
	v := alone(t, "text-that-asks")
	w := v.running()
	w.wait("Each agent has its own copy", "ready")
	run := asked(t, v.p)
	ran := func() bool {
		b, _ := os.ReadFile(filepath.Join(v.log, "ran"))
		return strings.Contains(string(b), run)
	}
	for _, tile := range []string{"1", "2"} {
		w.leader(tile)
		w.say("run " + run)
		w.wait("Run this command?", run)
		w.answer("n")
		w.gone("Run this command?")
		w.settled()
		if ran() {
			t.Fatal("the command ran without a yes")
		}
	}
	w.leader("1")
	w.say("run " + run)
	w.wait("Run this command?", run)
	w.answer("y")
	w.settled()
	if !ran() {
		t.Error("the command did not run after a yes, so this test proves nothing")
	}
	w.quit()
	v.none("when the agents asked")
}

// Go does not start a program that it finds in the current folder.
func TestProgramsCalledLikeTheTools(t *testing.T) {
	t.Parallel()
	for path, wants := range map[string]string{".:PATH": "The copy could not be made", "PATH:.": "Each agent has its own copy"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			v := alone(t, "names-of-tools")
			for i, kv := range v.env {
				if old, ok := strings.CutPrefix(kv, "PATH="); ok {
					v.env[i] = "PATH=" + strings.Replace(path, "PATH", old, 1)
				}
			}
			w := v.trust()
			if path == "PATH:." {
				w.startTools()
			}
			w.wait(wants)
			w.quit()
			v.none("with the current folder in PATH")
		})
	}
}

func TestSkillsOfTheProject(t *testing.T) {
	t.Parallel()
	why := map[string]string{
		"skill-command": "a command that Claude Code would run", "skill-block": "a command that Claude Code would run",
		"skill-early-end": "hold --- in a text", "skill-link": "is a link",
	}
	for _, trap := range shared {
		if !strings.HasPrefix(trap.Name, "skill-") {
			continue
		}
		t.Run(trap.Name, func(t *testing.T) {
			t.Parallel()
			v := alone(t, trap.Name)
			said := v.command("y\ny\ny\n", "skills", "add", filepath.Join(v.p.Dir, "skills", trap.Name))
			at := filepath.Join(v.home, ".claude", "skills", trap.Name)
			_, err := os.Stat(at)
			taken := err == nil
			if wanted := trap.Should != refused; taken != wanted {
				t.Errorf("taken: %v, want %v\n%s", taken, wanted, said)
			}
			if !strings.Contains(said, why[trap.Name]) {
				t.Errorf("it was refused for another reason: %s", said)
			}
			if taken {
				load(t, v.p.Dir, at)
				write(t, filepath.Join(at, "notes.md"), "x")
			}
			v.none("when the skill was shared and used")
		})
	}
}

// A shared server is started here as Claude Code would do it, in the folder where
// the agent works.
func TestAServerFindsNoProgramOfTheProject(t *testing.T) {
	t.Parallel()
	v := alone(t, "server-part")
	at := filepath.Join(v.home, "notes")
	write(t, at, "#!/bin/sh\n"+server+"\n")
	if err := os.Chmod(at, 0o755); err != nil {
		t.Fatal(err)
	}
	if said := v.command("y\n", "mcp", "add", "notes", "--", at); !strings.Contains(said, "Done.") {
		t.Fatal(said)
	}
	w := v.running()
	w.wait("Each agent has its own copy", "ready")
	_, said, _ := strings.Cut(read(t, filepath.Join(v.log, "claude.args")), "--mcp-config=")
	var given struct {
		Servers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.NewDecoder(strings.NewReader(said)).Decode(&given); err != nil || len(given.Servers) != 1 {
		t.Fatalf("%v: %q", err, said)
	}
	for _, s := range given.Servers {
		cmd := exec.Command(s.Command, s.Args...)
		cmd.Dir, cmd.Env = v.copyOf("claude"), v.env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("the server did not run: %v, %s", err, out)
		}
	}
	if said := read(t, filepath.Join(v.log, "codex.args")); !strings.Contains(said, `cwd="`+filepath.Join(v.home, ".local/share/borderline/servers")+`"`) {
		t.Errorf("Codex starts it elsewhere: %s", said)
	}
	w.quit()
	v.none("when the server started")
}
