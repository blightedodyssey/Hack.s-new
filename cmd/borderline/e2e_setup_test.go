package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/edit"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
)

// installed puts Border-line itself where the shell finds it.
func (w *world) installed() *world {
	w.first(filepath.Dir(w.binary))
	return w
}

// omarchy puts Omarchy's programs where the shell finds them. It returns the
// files with the person's menu and shortcuts.
func (w *world) omarchy() (menu, keys string) {
	bin := filepath.Join(w.home, "omarchy-bin")
	w.program(filepath.Join(bin, "omarchy-launch-or-focus-tui"), "")
	w.program(filepath.Join(bin, "omarchy-version"), "echo 4.6.3")
	w.program(filepath.Join(bin, "omarchy"), "echo 'SUPER + SHIFT + P      → Something else'")
	w.first(bin)
	return filepath.Join(w.home, ".config/omarchy/extensions/omarchy-menu.jsonc"), filepath.Join(w.home, ".config/hypr/bindings.lua")
}

// with runs a command with other variables.
func (w *world) with(env string, args ...string) string {
	w.t.Helper()
	all := w.env
	defer func() { w.env = all }()
	w.env = append(w.env[:len(w.env):len(w.env)], env)
	return w.command(args...)
}

// has checks what a command printed.
func has(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, x := range want {
		if !strings.Contains(out, x) {
			t.Errorf("no %q in:\n%s", x, out)
		}
	}
}

func hasNot(t *testing.T, out string, not ...string) {
	t.Helper()
	for _, x := range not {
		if strings.Contains(out, x) {
			t.Errorf("%q in:\n%s", x, out)
		}
	}
}

const (
	fine  = "\nNothing is missing.\n"
	ready = "\nAll is ready. Go to a project and type: borderline\n"
)

func TestStatus(t *testing.T) {
	w := newWorld(t).project().installed()
	out := w.command("status")
	has(t, out, "xterm-256color, 24-bit color", "claude, 2.1.358\n", "codex, 0.180.0\n", "Border-line does not ask it if you are signed in. Its own CLI shows that.", "Omarchy      Not found.", fine)
	if a := w.sent("agy.args"); a != "" {
		t.Errorf("Border-line ran Antigravity's CLI by itself: %s", a)
	}

	bin := func(name, script string) string {
		dir := filepath.Join(w.home, strings.ReplaceAll(t.Name()+script, "/", "-"))
		w.program(filepath.Join(dir, name), script)
		return "PATH=" + dir + ":" + filepath.Dir(w.binary) + ":" + system
	}
	link := filepath.Join(w.home, "links")
	if err := os.MkdirAll(link, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(w.binary, filepath.Join(link, "borderline")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		env       string
		want, not []string
	}{
		{"COLORTERM=", []string{"without 24-bit color", "1. Use a terminal with 24-bit color"}, nil},
		{"NO_COLOR=1", []string{"NO_COLOR is set, so Border-line shows no colors.", "1. Take NO_COLOR out"}, []string{"Use a terminal"}},
		{"NO_COLOR=", []string{"24-bit color", fine}, nil},
		{"FAKE_VERSION=1.2.3", []string{"1.2.3. That is older than anything Border-line was tested with", "1.2.3. Border-line was last tested with 0.180.0", "1. Update Claude Code."}, nil},
		{"FAKE_VERSION=none", []string{"It does not say its version"}, nil},
		{"PATH=" + system, []string{"Its folder is not in your PATH.", "1. Add ", "not installed", "Install Codex as https://", "Install the Antigravity CLI as https://antigravity.google/docs/getting-started says"}, []string{"omarchy install", "Omarchy menu"}},
		{"PATH=" + link + "/:" + system, []string{"not installed"}, []string{"PATH", "another one"}},
		{bin("borderline", "exit 1"), []string{"The menu and the shell start another one: ~/"}, []string{"PATH"}},
		{bin("git", "echo git version 2.39.5"), []string{"git          2.39.5, which is too old", "Update git to 2.40 or newer."}, nil},
		{bin("git", "exit 1"), []string{"git          it ended with an error, so the agents may get no copies", "Try: git --version"}, nil},
		{bin("git", "exec nothing-has-this-name"), []string{"git          it does not run: exit status 127", "Try: git --version"}, nil},
		{"PATH=" + filepath.Dir(w.binary), []string{"git          Not found", "Install git 2.40 or newer."}, nil},
	} {
		out := w.with(c.env, "status")
		has(t, out, c.want...)
		hasNot(t, out, append(c.not, w.home)...)
	}
}

// What a project sets for a tool must not decide whether somebody is signed in, or
// where a sign-in goes. The person has not said yes to it then.
func TestAProjectHasNoSayInTheSignIn(t *testing.T) {
	w := newWorld(t).project().installed()
	w.program(filepath.Join(w.home, "tools", "claude"), `echo "$* in $PWD" >> "$HOME/ran"`)
	w.config("[tools.claude]\ncommand = \"~/tools/claude\"\n")
	for _, args := range [][]string{{"status"}, {"login", "claude"}, {"logout", "claude"}} {
		w.command(args...)
	}
	ran, err := os.ReadFile(filepath.Join(w.home, "ran"))
	if err != nil {
		t.Fatal(err)
	}
	has(t, string(ran), "auth status in "+w.home+"\n", "auth login --claudeai in "+w.home+"\n", "auth logout in "+w.home+"\n")
	hasNot(t, string(ran), "in "+w.app)
}

// Broken settings are no reason to say nothing else. A mistake in the keys is
// one too: Border-line does not start with it. People show this to others who
// help them, so it never names their home folder.
func TestStatusWithBrokenSettings(t *testing.T) {
	for text, why := range map[string]string{
		"[keys]\nzoom = \"tab\"\n": "uses the key tab for both",
		"nope = 1\n":               "~/.config/borderline/config.toml: there is no setting called \"nope\"",
		"leader = 5\n":             "~/.config/borderline/config.toml: ",
		"":                         "~/.config/borderline/config.toml: is a directory",
	} {
		w := newWorldIn(t).project().installed().config("tiles = [\"claude\"]\n[tools.claude]\ncommand = \"/nowhere/claude\"\n" + text)
		if !strings.HasPrefix(text, "[") {
			w.config(text)
		}
		if text == "" {
			file := filepath.Join(w.home, ".config", "borderline", "config.toml")
			if err := errors.Join(os.Remove(file), os.Mkdir(file, 0o700)); err != nil {
				t.Fatal(err)
			}
		}
		out := w.command("status")
		has(t, out, "There is a mistake in them", "What follows goes by the usual ones", "1. Correct the settings: ", why, "signed in\n")
		hasNot(t, out, w.home, "/nowhere")
		has(t, w.run(200, 50, ".").ended(), strings.TrimPrefix(why, "~"))
	}
}

// The advice has to help: someone who is told to sign in or to install a tool
// that is there comes back to the same line.
func TestStatusOfAToolThatDoesNotWork(t *testing.T) {
	w := newWorld(t, "FAKE_SIGNED_OUT=1").project().installed()
	tool := filepath.Join(w.home, "tools", "claude")
	mine := func(command string) { w.config("[tools.claude]\ncommand = \"" + command + "\"\n") }

	mine("~/tools/clade")
	out := w.command("status")
	has(t, out, "~/tools/clade, from your settings, can't be started", "1. Correct tools.claude.command in the settings.")
	hasNot(t, out, "Install Claude Code")

	mine("~/tools/claude")
	for script, why := range map[string]string{
		"exec nothing-has-this-name": "it does not run: exit status 127",
		"kill -9 $$":                 "it does not run: signal: killed",
	} {
		w.program(tool, script)
		out := w.command("status")
		has(t, out, "Claude Code  "+why, "1. Find out what is wrong with Claude Code. Try: ~/tools/claude auth status")
		hasNot(t, out, "Sign in to Claude Code")
		hasNot(t, w.command("setup"), "Sign in to Claude Code")
	}
	w.put(tool, "#!/nowhere/node\n")
	has(t, w.command("status"), "it does not run: fork/exec ~/tools/claude: no such file or directory")

	// The person does not use it, so there is nothing to do about it.
	w.config("tiles = [\"antigravity\"]\n")
	out = w.command("status")
	has(t, out, "Codex        signed out", fine)
	hasNot(t, w.command("setup"), "[y/N] Sign", "Sign in to Codex")
}

// Work that is left in a copy is counted, but the project is not named.
func TestStatusCountsCopies(t *testing.T) {
	w := newWorld(t).project().installed()
	s := w.open(200, 50)
	s.wait("ready")
	s.say("write made.txt")
	s.wait("I wrote made.txt")
	hasNot(t, w.command("status"), "Copies")
	s.quit()
	one := func() {
		t.Helper()
		out := w.command("status")
		has(t, out, "Copies       1 kept from earlier sessions", "borderline clean")
		hasNot(t, out, "my-app", w.home)
	}
	one()

	files, _ := filepath.Glob(filepath.Join(w.home, ".local/share/borderline/sessions/*.json"))
	if len(files) != 1 {
		t.Fatalf("%v", files)
	}
	// A session that can't be taken is not open in another window.
	lock := strings.TrimSuffix(files[0], "json") + "lock"
	_ = os.Remove(lock)
	one()
	if _, err := os.Stat(lock); err == nil {
		t.Error("status only looks, but made a file")
	}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	one()
	// Its copy is still there when the session can't be read.
	w.put(files[0], "{ half")
	one()
	has(t, w.command("status"), "Saved sessions that can't be read: 1. borderline sessions names them.")
}

func TestStatusOnOmarchy(t *testing.T) {
	w := newWorld(t).project().installed()
	menu, keys := w.omarchy()
	w.put(menu, "{ broken")
	out := w.command("status")
	has(t, out, "Omarchy      4.6.3, without a menu entry and a shortcut\n",
		"1. Look at why borderline setup can't add a menu entry: ~/.config/omarchy/extensions/omarchy-menu.jsonc can't be read as it is: ",
		"2. Look at why borderline setup can't add a shortcut: open ~/.config/hypr/bindings.lua: no such file")
	hasNot(t, out, w.home, "Get a")

	w.put(menu, "{}\n")
	w.put(keys, "return {}\n")
	out = w.command("status")
	has(t, out, "1. Look at why borderline setup can't add a shortcut: ~/.config/hypr/bindings.lua ends with a return", "2. Get a menu entry: borderline setup")

	w.put(keys, "")
	has(t, w.command("status"), "1. Get a menu entry and a shortcut: borderline setup")
	w.commandIn("y\ny\n", "setup")
	has(t, w.command("status"), "Omarchy      4.6.3, with a menu entry and the shortcut SUPER+CTRL+P\n", fine)

	// Someone can bind it in a way of their own.
	w.put(keys, "o.bind(mine, \"Border-line\", \"omarchy-launch-or-focus-tui borderline\")\n")
	has(t, w.command("status"), "with a menu entry and a shortcut\n", fine)
	has(t, w.command("setup"), "There is already a shortcut.\n")
}

// Setup asks only for what is missing, so it can be run again.
func TestSetupStepByStep(t *testing.T) {
	w := newWorld(t, "FAKE_SIGNED_OUT=1").project().installed().withoutSettings()
	settings := filepath.Join(w.home, ".config", "borderline", "config.toml")
	ready := ready
	if _, err := os.Stat(bubblewrap); err != nil {
		// Then Antigravity's built-in view is still missing something.
		ready = "Install Bubblewrap for Antigravity's built-in view"
	}
	out := w.commandIn("n\n\nn\n", "setup")
	has(t, out, "Sign in to Claude Code now?", "Sign in to Codex now?", "Make a settings file", "What is left to do:\n  1. Sign in to Claude Code: borderline login claude\n  2. Sign in to Codex")
	if _, err := os.Stat(settings); err == nil || strings.Contains(out, "Signing in") {
		t.Errorf("it did something after a no:\n%s", out)
	}

	out = w.commandIn("y\ny\ny\n", "setup")
	has(t, out, "Claude Code: opening its own sign-in.", "Codex: opening its own sign-in.", "Done: ~/.config/borderline/config.toml", ready)
	if w.read(settings) != config.Sample {
		t.Errorf("%s", w.read(settings))
	}
	out = w.command("setup")
	has(t, out, ready)
	hasNot(t, out, "[y/N]")
}

// A step that fails does not keep the next ones from being offered, and it is
// not said that all is ready then.
func TestSetupGoesOn(t *testing.T) {
	w := newWorld(t, "FAKE_SIGNED_OUT=1").project().installed()
	w.program(filepath.Join(w.home, "bad-claude"), "exit 1")
	w.config("[tools.claude]\ncommand = \"~/bad-claude\"\n")
	menu, keys := w.omarchy()
	w.put(menu, "{ broken")
	w.put(keys, "")
	out := w.commandIn("y\ny\ny\n", "setup")
	has(t, out, "the sign-in did not work for Claude Code", "Signing in with the stand-in",
		"No menu entry was added: ~/.config/omarchy/extensions/omarchy-menu.jsonc can't be read", "Add the shortcut SUPER + CTRL + P? [y/N] Done.",
		"What is left to do:\n  1. Look at why borderline setup can't add a menu entry", "Sign in to Claude Code: borderline login claude\n", "borderline: not every step worked, see above")

	// The settings file is the last step. Its folder leads nowhere here.
	w = newWorldIn(t).project().installed().withoutSettings()
	if err := os.Symlink("/nowhere/borderline", filepath.Join(w.home, ".config", "borderline")); err != nil {
		t.Fatal(err)
	}
	out = w.commandIn("y\n", "setup")
	has(t, out, "No settings file was made: ", "borderline: not every step worked, see above")
	hasNot(t, out, "All is ready", w.home)
}

// Without a home folder everything would end up in the project.
func TestSetupWithoutAHome(t *testing.T) {
	w := newWorld(t).installed()
	for _, home := range []string{"HOME=", "HOME=relative"} {
		for _, command := range []string{"status", "setup"} {
			out := w.with(home, command)
			has(t, out, "borderline: there is no home folder")
			hasNot(t, out, "[y/N]", "mistake")
		}
	}
	if left := files(t, w.app); len(left) > 0 {
		t.Errorf("it left %v in the project", left)
	}
}

// Ctrl+C in the sign-in of a tool ends that, and not the setup as well.
func TestSetupAfterCtrlC(t *testing.T) {
	w := newWorld(t, "FAKE_SIGNED_OUT=1").project().installed()
	w.program(filepath.Join(w.home, "slow-claude"), `[ "$2" = login ] || exit 1
echo "the browser is open"
sleep 600`)
	w.config("[tools.claude]\ncommand = \"~/slow-claude\"\n")
	s := w.run(200, 50, "setup")
	s.wait("Sign in to Claude Code now?")
	s.say("y")
	s.wait("the browser is open")
	s.Press("ctrl+c")
	s.wait("did not finish", "Sign in to Codex now?")
	s.say("n")
	has(t, s.ended(), "What is left to do:", "borderline: not every step worked, see above")
	w.noneLeft()

	// At a question of its own it ends the setup.
	s = w.run(200, 50, "setup")
	s.wait("Sign in to Claude Code now?")
	s.Press("ctrl+c")
	hasNot(t, s.ended(), "Codex now?")
}

// Ctrl+C while Border-line still waits for a tool ends that too, and what it
// has started.
func TestCheckIsCutShort(t *testing.T) {
	w := newWorld(t).project().installed()
	w.program(filepath.Join(w.home, "slow-claude"), `echo here >> "$FAKE_LOG/asked"
sleep 600
exit 1`)
	w.config("[tools.claude]\ncommand = \"~/slow-claude\"\n")
	for i, command := range []string{"status", "setup"} {
		s := w.run(200, 50, command)
		until(t, "the question to the tool", func() bool { return strings.Count(w.sent("asked"), "here") == i+1 })
		s.Press("ctrl+c")
		s.ended()
		w.noneLeft()
	}
}

// Nor does anything stay behind when a program ends Border-line, or the
// terminal closes. A shell starts what goes on in the background so that it
// ignores Ctrl+C.
func TestCheckIsEnded(t *testing.T) {
	w := newWorld(t).project().installed()
	w.program(filepath.Join(w.home, "slow-claude"), `sleep 600 &
echo here >> "$FAKE_LOG/asked"
wait`)
	w.config("[tools.claude]\ncommand = \"~/slow-claude\"\n")
	asked := 0
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT} {
		if signal.Ignored(sig) {
			continue // these tests run in the background, so Border-line ignores it too
		}
		asked++
		cmd := exec.Command(w.binary, "status")
		cmd.Dir, cmd.Env = w.app, w.env
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		until(t, "the question to the tool", func() bool { return strings.Count(w.sent("asked"), "here") == asked })
		_ = cmd.Process.Signal(sig)
		_ = cmd.Wait()
		if got := cmd.ProcessState.Sys().(syscall.WaitStatus).Signal(); got != sig {
			t.Errorf("it ended with %v, want %v", got, sig)
		}
		w.noneLeft()
	}
}

// Nobody would see the answer any more when Border-line was killed.
func TestCheckIsKilled(t *testing.T) {
	w := newWorld(t).project().installed()
	w.program(filepath.Join(w.home, "slow-claude"), `echo here >> "$FAKE_LOG/asked"
exec sleep 600`)
	w.config("[tools.claude]\ncommand = \"~/slow-claude\"\n")
	for i, how := range []string{ // the second as nohup does it
		`exec "$0" status`, `trap '' HUP; exec "$0" status`, `exec "$0" mcp add docs -- z`,
	} {
		cmd := exec.Command("sh", "-c", how, w.binary)
		cmd.Dir, cmd.Env = w.app, w.env
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		until(t, "the question to the tool", func() bool { return strings.Count(w.sent("asked"), "here") == i+1 })
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		w.noneLeft()
	}
}

// With nohup it is the other way round: the answers have to come, also when the
// terminal closes.
func TestCheckGoesOnWithoutATerminal(t *testing.T) {
	w := newWorld(t).project().installed()
	w.program(filepath.Join(w.home, "slow-claude"), `echo here >> "$FAKE_LOG/asked"
until [ -e "$FAKE_LOG/go" ]; do sleep 0.05; done
echo "the answer"`)
	w.config("[tools.claude]\ncommand = \"~/slow-claude\"\n")
	// The shell ends with the terminal, and then the system tells everything
	// that ran in the foreground.
	cmd := exec.Command("sh", "-c", `(trap '' HUP; exec "$0" status > "$FAKE_LOG/out" 2>&1); exit`, w.binary)
	cmd.Dir, cmd.Env = w.app, w.env
	terminal, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	until(t, "the question to the tool", func() bool { return w.sent("asked") != "" })
	_ = terminal.Close()
	_ = cmd.Wait()
	time.Sleep(200 * time.Millisecond) // a tool that hears of it ends at once
	w.put(filepath.Join(w.log, "go"), "")
	w.noneLeft()
	if out := w.sent("out"); !strings.Contains(out, "signed in") || strings.Contains(out, "does not run") {
		t.Errorf("%s", out)
	}
}

// One file that can't be changed is no reason to leave the other as it is.
func TestUndoGoesOn(t *testing.T) {
	person(t)
	write(t, omarchy.MenuPath(), "{\n}\n")
	write(t, omarchy.BindingsPath(), "-- mine\n")
	menu, err := omarchy.MenuEdit()
	if err != nil {
		t.Fatal(err)
	}
	keys, _, err := omarchy.BindingEdit("")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []*edit.Edit{menu, keys} {
		if _, err := e.Apply(); err != nil {
			t.Fatal(err)
		}
	}
	var out strings.Builder
	err = undoSetup(&meanwhile{do: func() { write(t, omarchy.MenuPath(), "{\n}\n// new\n") }}, &out)
	if err == nil || !strings.Contains(err.Error(), "changed in the meantime") {
		t.Errorf("nobody is told about the menu: %v", err)
	}
	if b, _ := os.ReadFile(omarchy.BindingsPath()); string(b) != "-- mine\n" {
		t.Errorf("the shortcut is still there:\n%s\n%s", b, &out)
	}
}

// When Omarchy does not list its shortcuts, Border-line can't find a free one.
// That does not matter once it has one.
func TestSetupWithoutAListOfShortcuts(t *testing.T) {
	w := newWorld(t).project().installed()
	_, keys := w.omarchy()
	w.put(keys, "")
	list := filepath.Join(w.home, "bin", "omarchy")
	w.program(list, "echo no list >&2; exit 1")
	w.first(filepath.Dir(list))
	out := w.commandIn("y\nn\n", "setup")
	has(t, out, "No shortcut was added: Omarchy did not list its shortcuts: omarchy: no list\n",
		"1. Look at why borderline setup can't add a shortcut: Omarchy did not list its shortcuts: omarchy: no list\n", "not every step worked")
	hasNot(t, out, "Get a shortcut")

	w.put(keys, `o.bind("SUPER + CTRL + P", "Border-line", "omarchy-launch-or-focus-tui borderline")`+"\n")
	out = w.commandIn("n\n", "setup")
	has(t, out, "There is already the shortcut SUPER+CTRL+P.", ready)
	hasNot(t, out, "not every step worked")
}

// What someone types while Border-line still looks around is no answer to a
// question that is not on the screen yet.
func TestSetupTakesNoEarlyAnswers(t *testing.T) {
	w := newWorld(t, "FAKE_SIGNED_OUT=1").project().installed()
	w.program(filepath.Join(w.home, "slow-claude"), `until [ -e "$FAKE_LOG/go" ]; do sleep 0.05; done
exit 1`)
	w.config("[tools.claude]\ncommand = \"~/slow-claude\"\n")
	s := w.run(200, 50, "setup")
	s.wait("Looking at what is there...")
	s.say("yes")
	s.say("yes")
	s.wait("yes\nyes")
	w.put(filepath.Join(w.log, "go"), "")
	s.wait("Sign in to Claude Code now?")
	s.say("n")
	s.wait("Sign in to Codex now?")
	s.say("n")
	hasNot(t, s.ended(), "opening its own sign-in")
}
