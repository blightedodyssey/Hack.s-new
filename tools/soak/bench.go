package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/e2e"
)

// profiler is a file that only exists while soak builds Border-line with -profile.
//
//go:embed profiler.txt
var profiler []byte

const module = "github.com/blightedodyssey/hack.s"

// build makes Border-line and the stand-ins in a new folder.
func build(o options) (string, error) {
	dir, err := os.MkdirTemp("", "borderline-soak-bin-")
	if err != nil {
		return "", err
	}
	args := []string{"build", "-o", filepath.Join(dir, "borderline")}
	if o.profile {
		src, err := exec.Command("go", "list", "-f", "{{.Dir}}", module+"/cmd/borderline").Output()
		if err != nil {
			return dir, fmt.Errorf("run this inside the source of Border-line: %w", err)
		}
		at := filepath.Join(dir, "profiler.go")
		overlay, _ := json.Marshal(map[string]any{"Replace": map[string]string{
			filepath.Join(string(bytes.TrimSpace(src)), "soak_profiler.go"): at,
		}})
		if err := errors.Join(os.WriteFile(at, profiler, 0o600), os.WriteFile(filepath.Join(dir, "overlay"), overlay, 0o600)); err != nil {
			return dir, err
		}
		args = append(args, "-overlay", filepath.Join(dir, "overlay"))
	}
	jobs := [][]string{append(args, module+"/cmd/borderline"), {"build", "-o", filepath.Join(dir, "fake"), module + "/tools/fake"}}
	if o.program != "" {
		if o.profile {
			return dir, errors.New("-profile needs a Border-line that soak builds itself, so leave out -borderline")
		}
		p, err := filepath.Abs(o.program)
		if err != nil {
			return dir, err
		}
		if err := os.Symlink(p, filepath.Join(dir, "borderline")); err != nil {
			return dir, err
		}
		jobs = jobs[1:]
	}
	for _, j := range jobs {
		if out, err := exec.Command("go", j...).CombinedOutput(); err != nil {
			return dir, fmt.Errorf("go %s: %w\n%s", strings.Join(j, " "), err, out)
		}
	}
	return dir, nil
}

var (
	errGone    = errors.New("Border-line has ended by itself")
	errStopped = errors.New("stopped. What was measured until then is in the folder for the results")

	stopped atomic.Bool // the person pressed Ctrl+C
)

// bench is one case: a home folder, a project, and Border-line in a terminal.
type bench struct {
	options
	name, bin string
	home, app string
	env       []string
	log       io.Writer
	begun     time.Time
	s         *e2e.Screen
	cmd       *exec.Cmd
	drew      atomic.Int64 // bytes that the window wrote to the terminal
	ear       ear
	meter     *meter
	profiles  int
	photos    sync.WaitGroup // profiles that are not finished
}

// one runs a case, from the empty home folder to the look at what is left.
func one(o options, bin, name string, run func(*bench) error) error {
	home, err := os.MkdirTemp("", "borderline-soak-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	if home, err = filepath.EvalSymlinks(home); err != nil {
		return err
	}
	logs, err := os.Create(filepath.Join(o.out, name+".log"))
	if err != nil {
		return err
	}
	defer logs.Close()
	b := &bench{
		options: o, name: name, bin: bin, home: home, app: filepath.Join(home, "code", "my-app"),
		log: io.MultiWriter(os.Stdout, logs), begun: time.Now(),
	}
	tools, tmp := filepath.Join(home, "tools"), filepath.Join(home, "tmp")
	for _, d := range []string{b.app, tools, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	for _, n := range []string{"claude", "codex", "agy"} {
		if err := os.Symlink(filepath.Join(bin, "fake"), filepath.Join(tools, n)); err != nil {
			return err
		}
	}
	// Border-line gets no other programs, so it can't find the real tools.
	for _, n := range []string{"cat", "git", "sh", "sleep"} {
		at, err := exec.LookPath(n)
		if err != nil {
			return err
		}
		if err := os.Symlink(at, filepath.Join(tools, n)); err != nil {
			return err
		}
	}
	// The cases that have the third tile are about a tool's own CLI.
	settings := filepath.Join(home, ".config", "borderline")
	if err := errors.Join(os.MkdirAll(settings, 0o755), os.WriteFile(filepath.Join(settings, "config.toml"), []byte("[tools.antigravity]\nview = \"cli\"\n"), 0o600)); err != nil {
		return err
	}
	mark := fmt.Sprintf("BORDERLINE_SOAK=%s", home)
	b.env = []string{
		"HOME=" + home, "PATH=" + tools, "TMPDIR=" + tmp, "TERM=xterm-256color", "COLORTERM=truecolor", "LANG=C.UTF-8", mark,
	}
	if o.word > 0 {
		b.env = append(b.env, "FAKE_PACE="+o.word.String())
	}
	if o.profile {
		at, err := filepath.Abs(filepath.Join(o.out, name))
		if err != nil {
			return err
		}
		b.env = append(b.env, "SOAK_PROFILES="+at, "SOAK_PROFILES_FOR="+o.look.String())
	}
	b.meter = newMeter(mark, filepath.Join(o.out, name+".csv"), &b.drew)
	// The window closes like one whose terminal was closed, which every case
	// notices. Then the rest is written and tidied up as always.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer func() { signal.Stop(signals); close(signals) }()
	go func() {
		for range signals {
			stopped.Store(true)
			b.meter.end()
		}
	}()
	b.say("begin, %d columns, %d rows", o.w, o.h)
	err = run(b)
	if stopped.Load() {
		err = errStopped
	}
	if err == nil && b.s != nil {
		err = b.quit()
	}
	if b.s != nil {
		b.s.Close()
	}
	left := b.meter.left()
	for _, p := range left {
		b.say("LEFT BEHIND: %d %s", p.pid, p.line)
		_ = syscall.Kill(p.pid, syscall.SIGKILL)
	}
	if err2 := b.meter.close(); err == nil {
		err = err2
	}
	if err != nil {
		return err
	}
	b.say("done, %d programs left behind", len(left))
	return summarize(filepath.Join(o.out, "summary.csv"), name, b.meter, len(left))
}

func (b *bench) say(format string, args ...any) {
	fmt.Fprintf(b.log, "%8.1fs %-8s %s\n", time.Since(b.begun).Seconds(), b.name, fmt.Sprintf(format, args...))
}

func (b *bench) git(args ...string) error {
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@localhost"}, args...)...)
	cmd.Dir, cmd.Env = b.app, b.env
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %v: %w\n%s", args, err, out)
	}
	return nil
}

// project commits what is in the folder, and notes.txt.
func (b *bench) project() error {
	if err := os.WriteFile(filepath.Join(b.app, "notes.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-qm", "start"}} {
		if err := b.git(args...); err != nil {
			return err
		}
	}
	return nil
}

// start opens the window.
func (b *bench) start(args ...string) error {
	if stopped.Load() {
		return errStopped
	}
	b.cmd = exec.Command(filepath.Join(b.bin, "borderline"), args...)
	b.cmd.Dir, b.cmd.Env = b.app, append(slices.Clip(b.env), fmt.Sprintf("SOAK_PROFILES_FROM=%d", b.profiles+1))
	s, err := e2e.OpenTap(b.cmd, b.w, b.h, func(p []byte) { b.drew.Add(int64(len(p))); b.ear.hear(p) })
	if err != nil {
		return err
	}
	b.s = s
	b.meter.watch(b.cmd.Process.Pid)
	return nil
}

// open starts Border-line in the project and waits until all three tiles are there.
// The third one is there when it shows a text.
func (b *bench) open(third string) error {
	if err := b.start(); err != nil {
		return err
	}
	if err := b.s.Wait(time.Minute, "Do you trust this folder?"); err != nil {
		return err
	}
	if err := b.pick("Do you trust this folder?"); err != nil {
		return err
	}
	from := time.Now()
	if err := b.here(third); err != nil {
		return err
	}
	b.say("the tiles are ready, %s after the yes", took(from))
	return nil
}

// pick takes the second choice of a box, which is the yes. Border-line doesn't
// count an answer that comes before the box can have been read, or while a busy
// computer holds up the window. Then the number is in the prompt.
func (b *bench) pick(title string) error {
	for end := time.Now().Add(time.Minute); ; {
		time.Sleep(time.Second)
		b.s.Press("2", "enter")
		if b.s.Gone(2*time.Second, title) == nil || b.s.T.Exited() {
			return nil
		}
		if time.Now().After(end) {
			return fmt.Errorf("no answer to %q counts:\n%s", title, b.s.Text())
		}
		b.s.Press("backspace")
	}
}

// here waits for the three tiles. Claude Code and Codex say that they are ready.
func (b *bench) here(third string) error {
	// Exercise all three tools, including when opening a saved session.
	if err := b.s.Wait(time.Minute, "asleep"); err != nil {
		return err
	}
	for _, tile := range []string{"1", "2", "3"} {
		b.s.Press("ctrl+]", tile, "ctrl+]", "r")
	}
	b.s.Press("ctrl+]", "1")
	for end := time.Now().Add(30 * time.Minute); ; time.Sleep(50 * time.Millisecond) {
		text := b.s.Text()
		if strings.Count(text, " ready ") >= 2 && strings.Contains(text, third) {
			return nil
		}
		if b.s.T.Exited() || time.Now().After(end) {
			return fmt.Errorf("the tiles did not come up:\n%s", text)
		}
	}
}

// quit leaves the way a person does, and says how long that took.
func (b *bench) quit() error {
	b.photos.Wait()
	from := time.Now()
	b.meter.closing()
	b.s.Press("ctrl+]", "q")
	for ; !b.s.T.Exited(); time.Sleep(20 * time.Millisecond) {
		if time.Since(from) > 10*time.Minute {
			return fmt.Errorf("it does not end:\n%s", b.s.Text())
		}
		// Border-line asks when an agent still works, or has files that are
		// not in the folder.
		if text := b.s.Text(); strings.Contains(text, "Quit now?") && !strings.Contains(text, "Looking at the copies") {
			if err := b.pick("Quit now?"); err != nil {
				return err
			}
			from = time.Now() // the answer is no work of Border-line
		}
	}
	b.say("closed with code %d after %s", b.s.T.ExitCode(), took(from))
	b.meter.unwatch()
	b.s.Close()
	return nil
}

// watch looks on for a while. It fails when the window has closed.
func (b *bench) watch(d time.Duration) error {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(min(100*time.Millisecond, time.Until(end))) {
		if b.s.T.Exited() {
			return errGone
		}
	}
	return nil
}

// picture has Border-line write profiles: first the memory, then what it does for
// a while. It does not wait for them, so that the work goes on.
func (b *bench) picture(what string) {
	if !b.profile {
		return
	}
	b.photos.Wait() // one after the other
	b.profiles++
	n := b.profiles
	b.say("profile %d: %s", n, what)
	_ = b.cmd.Process.Signal(syscall.SIGUSR1)
	names := []string{b.name}
	for _, p := range marked(b.meter.mark) {
		if p.name == "borderline" && strings.HasSuffix(p.line, " service") {
			_ = syscall.Kill(p.pid, syscall.SIGUSR1)
			names = append(names, b.name+"-service")
		}
	}
	for _, name := range names {
		b.photos.Go(func() {
			done := filepath.Join(b.out, fmt.Sprintf("%s-%d.done", name, n))
			for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				if os.Remove(done) == nil {
					return
				}
			}
			b.say("profile %d of %s did not come", n, name)
		})
	}
}

func took(from time.Time) time.Duration { return time.Since(from).Round(time.Millisecond) }
